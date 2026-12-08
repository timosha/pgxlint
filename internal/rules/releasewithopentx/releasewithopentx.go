// Package releasewithopentx implements the pgx-release-with-open-tx
// rule: Release() called on a pooled connection while a transaction
// begun from that same connection has not been committed or rolled
// back. pgxpool destroys such a connection instead of returning it to
// the pool (Conn.Release destroys the resource when TxStatus() != 'I'),
// so the transaction is silently rolled back and the connection is
// discarded.
package releasewithopentx

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-release-with-open-tx",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase2,
	Doc:      "Release() called on a pooled connection while a transaction from the same connection is still open",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Conn.Release",
	Example: &analysis.RuleExample{
		Bad: `func fetchAll(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    tx, err := conn.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    defer conn.Release() // ← pgx-release-with-open-tx
    _, err = tx.Exec(ctx, "UPDATE t SET x=1")
    return err
}`,
		Diag: "Release() while a transaction from the same connection is still open; commit or roll back before releasing",
		Good: `func fetchAll(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    tx, err := conn.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    _, err = tx.Exec(ctx, "UPDATE t SET x=1")
    return err
}`,
		FalsePositives: "not flagged when a deferred Rollback/Commit on the transaction is declared after the Release defer (it runs first on unwind, LIFO) or a direct Commit/Rollback runs before the release\n" +
			"path-insensitive: a textually earlier Commit/Rollback inside a branch that does not execute still suppresses the report, and a guard whose condition contains an `err != nil` subexpression shields the release even when the compound condition is false on some paths\n" +
			"not flagged when the Release sits in the error guard immediately after Begin/BeginTx — the begin failed and no transaction is open (measured on the corpus, pgx's own Pool.BeginTx)\n" +
			"not flagged after conn.Hijack() — the caller owns the connection\n" +
			"not flagged for transactions begun from a different connection or pool value\n" +
			"cross-function transaction flow is out of scope (per-package analysis)",
	},
}

func init() {
	rule.NewAnalyzer = func(cfg *analysis.Config) *goa.Analyzer {
		return newAnalyzer(cfg)
	}
	analysis.RegisterRule(rule)
}

func newAnalyzer(cfg *analysis.Config) *goa.Analyzer {
	return &goa.Analyzer{
		Name: rulesutil.AnalyzerName(rule.ID),
		Doc:  rule.Doc,
		Run: func(pass *goa.Pass) (interface{}, error) {
			run(pass)
			return nil, nil
		},
	}
}

func run(pass *goa.Pass) {
	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, fn := range rulesutil.FindFuncDecls(file) {
			for _, pos := range releaseWithOpenTx(pass, fn) {
				pass.Report(analysis.Diagnosticf(rule, pos,
					"Release() while a transaction from the same connection is still open; commit or roll back before releasing"))
			}
		}
	}
}

// callEvent is a method call on a named receiver, either direct or
// deferred (deferIdx is the declaration index among the function's
// defer statements in source order; -1 for direct calls).
type callEvent struct {
	recvName string
	method   string
	pos      token.Pos
	deferIdx int
}

// eventOf extracts an analytically relevant selector call with a plain
// identifier receiver. Only pgx-typed events are collected: Begin/
// BeginTx and Release/Hijack on *pgxpool.Conn receivers, Commit/Rollback
// on pgx.Tx receivers — a same-named variable of another type never
// produces an event.
func eventOf(pass *goa.Pass, call *ast.CallExpr) (callEvent, bool) {
	if call == nil {
		return callEvent{}, false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return callEvent{}, false
	}
	recv, ok := sel.X.(*ast.Ident)
	if !ok || recv.Name == "_" {
		return callEvent{}, false
	}
	if obj := pass.TypesInfo.ObjectOf(recv); obj != nil {
		if _, isPkg := obj.(*types.PkgName); isPkg {
			return callEvent{}, false
		}
	}
	t := analysis.SelectorRecvType(pass, sel)
	if t == nil {
		return callEvent{}, false
	}
	var relevant bool
	switch sel.Sel.Name {
	case "Begin", "BeginTx", "Release", "Hijack":
		relevant = analysis.IsPgxPoolConn(t)
	case "Commit", "Rollback":
		relevant = rulesutil.IsPgxTxInterface(t)
	}
	if !relevant {
		return callEvent{}, false
	}
	return callEvent{recvName: recv.Name, method: sel.Sel.Name, pos: call.Pos(), deferIdx: -1}, true
}

// pooledConnNames collects the identifiers bound to *pgxpool.Conn
// values in the function: parameters, Acquire results, typed
// declarations, and one-level renames. It returns the full name set and
// a canonical map resolving every name (renames included) to the
// originally bound connection identifier.
func pooledConnNames(pass *goa.Pass, fn *ast.FuncDecl) (map[string]bool, map[string]string) {
	originals := map[string]bool{}
	if fn.Type != nil && fn.Type.Params != nil {
		for _, field := range fn.Type.Params.List {
			if t := pass.TypesInfo.TypeOf(field.Type); t != nil && analysis.IsPgxPoolConn(t) {
				for _, id := range field.Names {
					if id.Name != "_" {
						originals[id.Name] = true
					}
				}
			}
		}
	}
	if fn.Body != nil {
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) == 0 {
				return true
			}
			id, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || id.Name == "_" {
				return true
			}
			// A plain-identifier RHS is a rename, resolved in the
			// second pass below.
			if _, ok := assign.Rhs[0].(*ast.Ident); ok {
				return true
			}
			if t := pass.TypesInfo.TypeOf(id); t != nil && analysis.IsPgxPoolConn(t) {
				originals[id.Name] = true
			}
			return true
		})
	}
	names := map[string]bool{}
	canonical := map[string]string{}
	for n := range originals {
		names[n] = true
		canonical[n] = n
	}
	if fn.Body == nil {
		return names, canonical
	}
	// Second pass: simple renames `x := conn`, iterated to a fixpoint
	// so chains (c3 := c2 := conn) resolve to the original connection.
	changed := true
	for changed {
		changed = false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) != 1 {
				return true
			}
			id, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || id.Name == "_" {
				return true
			}
			src, ok := assign.Rhs[0].(*ast.Ident)
			if !ok || src.Name == "_" {
				return true
			}
			if t := pass.TypesInfo.TypeOf(id); t == nil || !analysis.IsPgxPoolConn(t) {
				return true
			}
			if c, ok := canonical[src.Name]; ok && !names[id.Name] {
				names[id.Name] = true
				canonical[id.Name] = c
				changed = true
			}
			return true
		})
	}
	return names, canonical
}

// releaseWithOpenTx reports the positions of Release calls on pooled
// connections whose transaction is not committed or rolled back before
// the release.
func releaseWithOpenTx(pass *goa.Pass, fn *ast.FuncDecl) []token.Pos {
	if fn.Body == nil {
		return nil
	}
	body := fn.Body

	conns, canonical := pooledConnNames(pass, fn)
	if len(conns) == 0 {
		return nil
	}
	canon := func(name string) string {
		if c, ok := canonical[name]; ok {
			return c
		}
		return name
	}

	// Transactions begun from the pooled connections of this function.
	txConn := map[string]string{} // tx name -> canonical conn name
	var guards []beginGuard
	ast.Inspect(body, func(n ast.Node) bool {
		list, ok := n.(*ast.BlockStmt)
		if !ok {
			return true
		}
		for i, stmt := range list.List {
			assign, ok := stmt.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) == 0 {
				continue
			}
			id, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || id.Name == "_" {
				continue
			}
			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if !ok {
				continue
			}
			ev, ok := eventOf(pass, call)
			if !ok || (ev.method != "Begin" && ev.method != "BeginTx") {
				continue
			}
			connName := canon(ev.recvName)
			if !conns[connName] {
				continue
			}
			txConn[id.Name] = connName
			if i+1 < len(list.List) {
				if ifStmt, ok := list.List[i+1].(*ast.IfStmt); ok && ifStmt.Else == nil {
					guards = append(guards, beginGuard{connName: connName, cond: ifStmt.Cond, body: ifStmt.Body})
				}
			}
		}
		return true
	})
	if len(txConn) == 0 {
		return nil
	}

	var direct []callEvent
	var defers []callEvent
	ast.Inspect(body, func(n ast.Node) bool {
		deferStmt, ok := n.(*ast.DeferStmt)
		if !ok {
			return true
		}
		idx := len(defers)
		if ev, ok := eventOf(pass, deferStmt.Call); ok {
			ev.deferIdx = idx
			defers = append(defers, ev)
		} else if lit, ok := deferStmt.Call.Fun.(*ast.FuncLit); ok {
			// A deferred closure: calls inside it run at the defer's
			// LIFO position.
			ast.Inspect(lit.Body, func(nn ast.Node) bool {
				call, ok := nn.(*ast.CallExpr)
				if !ok {
					return true
				}
				if ev, ok := eventOf(pass, call); ok {
					ev.deferIdx = idx
					defers = append(defers, ev)
				}
				return true
			})
		}
		return true
	})
	ast.Inspect(body, func(n ast.Node) bool {
		if _, ok := n.(*ast.DeferStmt); ok {
			return false // deferred calls are collected above
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if ev, ok := eventOf(pass, call); ok {
			direct = append(direct, ev)
		}
		return true
	})

	var out []token.Pos
	for _, ev := range direct {
		if ev.method != "Release" {
			continue
		}
		connName := canon(ev.recvName)
		if !conns[connName] || beginErrGuardShields(guards, connName, ev.pos) {
			continue
		}
		if !txClosedBefore(direct, defers, txConn, connName, ev.pos, -1) {
			out = append(out, ev.pos)
		}
	}
	for _, ev := range defers {
		if ev.method != "Release" {
			continue
		}
		connName := canon(ev.recvName)
		if !conns[connName] || beginErrGuardShields(guards, connName, ev.pos) {
			continue
		}
		if !txClosedBefore(direct, defers, txConn, connName, ev.pos, ev.deferIdx) {
			out = append(out, ev.pos)
		}
	}
	return out
}

// beginGuard is an if-statement that immediately follows a Begin/
// BeginTx assignment on a pooled connection.
type beginGuard struct {
	connName string
	cond     ast.Expr
	body     *ast.BlockStmt
}

// beginErrGuardShields reports whether the release at pos sits inside
// the if-statement that immediately follows a Begin/BeginTx of the same
// connection whose condition contains an err != nil subexpression and
// whose body terminates or releases the connection: the begin failed
// there, no transaction is open, and the release is correct.
func beginErrGuardShields(guards []beginGuard, connName string, pos token.Pos) bool {
	for _, g := range guards {
		if g.connName != connName || pos < g.body.Pos() || pos > g.body.End() {
			continue
		}
		if !hasNEQNil(g.cond) {
			continue
		}
		if terminates(g.body) || releasesConn(g.body, connName) {
			return true
		}
	}
	return false
}

// hasNEQNil reports whether the expression contains an `x != nil`
// subexpression.
func hasNEQNil(expr ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found {
			return false
		}
		if bin, ok := n.(*ast.BinaryExpr); ok && bin.Op == token.NEQ {
			if isNilIdent(bin.X) || isNilIdent(bin.Y) {
				found = true
			}
		}
		return true
	})
	return found
}

func isNilIdent(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "nil"
}

// terminates reports whether the block always exits: it contains a
// return statement or a panic call.
func terminates(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch t := n.(type) {
		case *ast.ReturnStmt:
			found = true
		case *ast.CallExpr:
			if id, ok := t.Fun.(*ast.Ident); ok && id.Name == "panic" {
				found = true
			}
		}
		return true
	})
	return found
}

// releasesConn reports whether the block contains a Release call on the
// named connection.
func releasesConn(body *ast.BlockStmt, connName string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Release" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == connName {
			found = true
		}
		return true
	})
	return found
}

// txClosedBefore reports whether every transaction begun from connName
// is committed or rolled back before the release at pos. A direct
// release needs a direct cleanup call earlier in the function; a
// deferred release runs at function exit, so any direct cleanup call in
// the body runs before it, as does a cleanup defer declared after the
// release defer (LIFO).
func txClosedBefore(
	direct, defers []callEvent,
	txConn map[string]string,
	connName string,
	pos token.Pos,
	releaseDeferIdx int,
) bool {
	// Hijack transfers ownership before the release point.
	for _, ev := range direct {
		if ev.method == "Hijack" && ev.recvName == connName && ev.pos < pos {
			return true
		}
	}

	closed := true
	for txName, txConnName := range txConn {
		if txConnName != connName {
			continue
		}
		safe := false
		for _, ev := range direct {
			if ev.recvName != txName || (ev.method != "Commit" && ev.method != "Rollback") {
				continue
			}
			// A direct release needs the cleanup to run before it; a
			// deferred release runs at function exit, after any direct
			// cleanup call in the body.
			if releaseDeferIdx < 0 && ev.pos >= pos {
				continue
			}
			safe = true
			break
		}
		if !safe && releaseDeferIdx >= 0 {
			for _, ev := range defers {
				if ev.recvName == txName && (ev.method == "Commit" || ev.method == "Rollback") && ev.deferIdx > releaseDeferIdx {
					safe = true
					break
				}
			}
		}
		if !safe {
			closed = false
		}
	}
	return closed
}
