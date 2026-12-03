// Package txpoolbypass implements the pgx-tx-pool-bypass rule: inside
// the interval of an open transaction, Query/QueryRow/Exec/SendBatch/
// CopyFrom/Begin called on the same pool object, or pgx.BeginFunc/
// pgx.BeginTxFunc on the same pool, is a self-deadlock risk (pgx #2499).
package txpoolbypass

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	"github.com/timosha/pgxlint/internal/ssainfra"
	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

var rule = &analysis.Rule{
	ID:       "pgx-tx-pool-bypass",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase2,
	Doc:      "pool Query/QueryRow/Exec/SendBatch/CopyFrom/Begin on the same pool inside an open transaction (pgx #2499)",
	DocURL:   "https://github.com/jackc/pgx/issues/2499",
	Example: &analysis.RuleExample{
		Bad: `func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if _, err := pool.Exec(ctx, "SELECT 1"); err != nil { // ← pgx-tx-pool-bypass
        return err
    }
    return tx.Commit(ctx)
}`,
		Diag: "Exec on the same pool inside an open transaction: self-deadlock risk when the pool is exhausted (pgx #2499)",
		Good: `func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
        return err
    }
    return tx.Commit(ctx)
}`,
		FalsePositives: "not flagged when the pool call happens before `Begin` or after `Commit`/`Rollback`\n" +
			"not flagged when the query runs on the open transaction itself (`tx.Exec`, `tx.Query`); `tx.Begin` inside the interval is a savepoint and is not flagged\n" +
			"not flagged when the pool is passed to a helper — a bypass through an external handle is the txbypass domain",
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
		Name:     rulesutil.AnalyzerName(rule.ID),
		Doc:      rule.Doc,
		Requires: []*goa.Analyzer{ssainfra.Analyzer},
		Run: func(pass *goa.Pass) (interface{}, error) {
			run(pass)
			return nil, nil
		},
	}
}

// poolMethods are the pool methods flagged inside a tx interval.
var poolMethods = map[string]bool{
	"Query":     true,
	"QueryRow":  true,
	"Exec":      true,
	"SendBatch": true,
	"CopyFrom":  true,
	"Begin":     true,
	"BeginTx":   true,
}

func run(pass *goa.Pass) {
	pkg := ssainfra.Pkg(pass)
	if pkg == nil {
		return
	}

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, fn := range rulesutil.FindFuncDecls(file) {
			checkFunc(pass, pkg, fn)
		}
	}
}

func checkFunc(pass *goa.Pass, pkg *ssa.Package, fn *ast.FuncDecl) {
	body := fn.Body
	if body == nil {
		return
	}
	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) == 0 {
		return
	}

	ssaFn := ssaFuncFor(pkg, fn)
	if ssaFn == nil {
		return
	}

	// beginToPool maps each Begin SSA value to the pool receiver value.
	beginToPool := map[ssa.Value]ssa.Value{}
	for _, b := range ssaFn.Blocks {
		for _, instr := range b.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}
			if !isBeginCall(call) {
				continue
			}
			pool := poolReceiverOf(call)
			if pool == nil {
				continue
			}
			if txVal, ok := callFirstResult(ssaFn, call); ok {
				beginToPool[txVal] = pool
			}
		}
	}
	if len(beginToPool) == 0 {
		return
	}

	// For each tx value, find the closing calls (Commit/Rollback) and
	// flag pool-method calls on the same pool value between Begin and
	// close. Closing calls are matched by the AST call lines of
	// Commit/Rollback on the tx (or renamed) variable: SSA invoke
	// receivers go through local allocs and positions differ slightly
	// between AST and SSA, so lines are the stable join key.
	closeLine := map[int]bool{}
	fset := pass.Fset
	for _, tx := range txs {
		for _, name := range append([]string{tx.Ident.Name}, renamedFrom(body, tx.Ident.Name, 2)...) {
			ast.Inspect(body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "Commit" && sel.Sel.Name != "Rollback") {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
					closeLine[fset.Position(call.Pos()).Line] = true
				}
				return true
			})
		}
	}

	for txVal, poolVal := range beginToPool {
		beginBlock, ok := blockOf(ssaFn, txVal)
		if !ok {
			continue
		}
		closeBlocks := map[*ssa.BasicBlock]bool{}
		for _, b := range ssaFn.Blocks {
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				if closeLine[fset.Position(call.Pos()).Line] {
					closeBlocks[b] = true
				}
			}
		}

		// Flag pool-method calls dominated by the Begin block and not
		// dominated by a close block.
		for _, b := range ssaFn.Blocks {
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				m := poolMethodOf(call)
				if m == "" {
					continue
				}
				// The Begin call that opened this interval does not
				// flag itself (a block dominates itself).
				if cv, ok := callFirstResult(ssaFn, call); ok && cv == txVal {
					continue
				}
				recv := poolReceiverOf(call)
				if recv == nil || !sameValue(recv, poolVal) {
					continue
				}
				if !dominates(beginBlock, b) {
					continue // pool call before Begin: not flagged
				}
				if dominatedByAny(b, closeBlocks) {
					continue // after Commit/Rollback: not flagged
				}
				pass.Report(analysis.Diagnosticf(rule, call.Pos(),
					"%s on the same pool inside an open transaction: self-deadlock risk when the pool is exhausted (pgx #2499)", m))
			}
		}
	}
}

// renamedFrom collects identifiers assigned from srcName (one level of
// `x := srcName`), up to depth levels.
func renamedFrom(body *ast.BlockStmt, srcName string, depth int) []string {
	if depth <= 0 {
		return nil
	}
	var names []string
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		if id, ok := assign.Rhs[0].(*ast.Ident); ok && id.Name == srcName {
			if lhs, ok := assign.Lhs[0].(*ast.Ident); ok && lhs.Name != "_" && lhs.Name != srcName {
				names = append(names, lhs.Name)
				names = append(names, renamedFrom(body, lhs.Name, depth-1)...)
			}
		}
		return true
	})
	return names
}

// isBeginCall reports whether the SSA call starts a transaction on a
// pool: <pool>.Begin(ctx) or <pool>.BeginTx(ctx, opts). Begin calls on
// other receivers (pgx.Conn, pgxpool.Conn, an open pgx.Tx savepoint)
// do not open a pool-transaction interval.
func isBeginCall(call *ssa.Call) bool {
	var name string
	if call.Common().IsInvoke() {
		name = call.Common().Method.Name()
	} else if fn, ok := call.Common().Value.(*ssa.Function); ok && fn != nil {
		name = fn.Name()
	} else {
		return false
	}
	if name != "Begin" && name != "BeginTx" {
		return false
	}
	recv := poolReceiverOf(call)
	if recv == nil {
		return false
	}
	return analysis.IsPgxPool(recv.Type())
}

// poolMethodOf returns the pool method name if the call is one of the
// flagged pool methods, else "".
func poolMethodOf(call *ssa.Call) string {
	if call.Common().IsInvoke() {
		if poolMethods[call.Common().Method.Name()] {
			return call.Common().Method.Name()
		}
		return ""
	}
	fn, ok := call.Common().Value.(*ssa.Function)
	if !ok || fn == nil {
		return ""
	}
	if isPgxPackageFunc(fn) {
		return fn.Name()
	}
	if poolMethods[fn.Name()] {
		return fn.Name()
	}
	return ""
}

// isPgxPackageFunc reports whether fn is the pgx package-level function
// pgx.BeginFunc or pgx.BeginTxFunc. A callee from an imported package is
// a synthetic "from type information" function, so identity is resolved
// through the types.Func object rather than the SSA package.
func isPgxPackageFunc(fn *ssa.Function) bool {
	if fn.Name() != "BeginFunc" && fn.Name() != "BeginTxFunc" {
		return false
	}
	if fn.Signature != nil && fn.Signature.Recv() != nil {
		return false
	}
	if obj := fn.Object(); obj != nil && obj.Pkg() != nil {
		return obj.Pkg().Path() == analysis.PathPgx
	}
	return fn.Pkg != nil && fn.Pkg.Pkg.Path() == analysis.PathPgx
}

// poolReceiverOf returns the pool value a call operates on: the
// receiver for method calls, Args[0] for static pool methods, and
// Args[1] (after ctx) for pgx.BeginFunc/pgx.BeginTxFunc, which take
// the pool as their first non-context argument.
func poolReceiverOf(call *ssa.Call) ssa.Value {
	if call.Common().Value == nil {
		return nil
	}
	if call.Common().IsInvoke() {
		return call.Common().Value
	}
	fn, isStatic := call.Common().Value.(*ssa.Function)
	if isStatic && fn != nil && isPgxPackageFunc(fn) {
		if len(call.Common().Args) > 1 {
			return call.Common().Args[1]
		}
		return nil
	}
	// Static method calls on *pgxpool.Pool have the receiver as
	// Args[0].
	if len(call.Common().Args) > 0 {
		return call.Common().Args[0]
	}
	return call.Common().Value
}

// callFirstResult finds the Extract instruction taking element 0 of the
// call's tuple result.
func callFirstResult(fn *ssa.Function, call *ssa.Call) (ssa.Value, bool) {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			ex, ok := instr.(*ssa.Extract)
			if ok && ex.Tuple == call && ex.Index == 0 {
				return ex, true
			}
		}
	}
	return nil, false
}

// blockOf returns the block containing the value's definition.
func blockOf(fn *ssa.Function, v ssa.Value) (*ssa.BasicBlock, bool) {
	if instr, ok := v.(ssa.Instruction); ok {
		return instr.Block(), true
	}
	// Parameters belong to the entry block.
	return fn.Blocks[0], true
}

// dominates reports whether a dominates b.
func dominates(a, b *ssa.BasicBlock) bool {
	for d := b; d != nil; d = d.Idom() {
		if d == a {
			return true
		}
	}
	return false
}

// dominatedByAny reports whether b is dominated by any of the blocks.
func dominatedByAny(b *ssa.BasicBlock, blocks map[*ssa.BasicBlock]bool) bool {
	for d := b; d != nil; d = d.Idom() {
		if blocks[d] {
			return true
		}
	}
	return false
}

// sameValue reports whether v is begin or derived from it (interface
// conversions). Both sides are normalized through address loads
// (*ssa.UnOp), so a package-level pool variable used as a receiver and
// as a BeginFunc argument compares equal (optional item 7).
func sameValue(v, target ssa.Value) bool {
	return v == target || sameValueFrom(v, target) || sameValueFrom(target, v)
}

// sameValueFrom reports whether v is derived from target.
func sameValueFrom(v, target ssa.Value) bool {
	if v == target {
		return true
	}
	switch c := v.(type) {
	case *ssa.ChangeInterface:
		return sameValueFrom(c.X, target)
	case *ssa.MakeInterface:
		return sameValueFrom(c.X, target)
	case *ssa.UnOp:
		// A load of the same address (e.g. a package-level pool
		// variable) is the same value: compare the loaded address.
		if t, ok := target.(*ssa.UnOp); ok {
			return sameValueAddr(c.X, t.X)
		}
		return sameValueFrom(c.X, target)
	}
	return false
}

// sameValueAddr reports whether two load addresses are the same value.
func sameValueAddr(a, b ssa.Value) bool {
	if a == b {
		return true
	}
	if au, ok := a.(*ssa.UnOp); ok {
		return sameValueAddr(au.X, b)
	}
	if bu, ok := b.(*ssa.UnOp); ok {
		return sameValueAddr(a, bu.X)
	}
	return false
}

// ssaFuncFor finds the SSA function corresponding to the AST decl.
func ssaFuncFor(pkg *ssa.Package, fn *ast.FuncDecl) *ssa.Function {
	if pkg == nil {
		return nil
	}
	if m := pkg.Members[fn.Name.Name]; m != nil {
		if f, ok := m.(*ssa.Function); ok && f.Synthetic == "" {
			return f
		}
	}
	return nil
}

var _ = token.NoPos
var _ = types.Universe.Lookup
