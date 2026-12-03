// Package queryrowscanerr implements the pgx-queryrow-scan-err rule:
// the err returned by QueryRow(...).Scan(...) is overwritten before its
// first check — the query error is lost.
package queryrowscanerr

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-queryrow-scan-err",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "the err from QueryRow(...).Scan is overwritten before its first check",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Row.Scan",
	Example: &analysis.RuleExample{
		Bad: `func load(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name) // ← pgx-queryrow-scan-err
    err = pool.Ping(ctx)
    return err
}`,
		Diag: "err from QueryRow(...).Scan is overwritten before its first check; the query error is lost",
		Good: `func load(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users WHERE id=$1", 1).Scan(&name)
    if err != nil {
        return err
    }
    return pool.Ping(ctx)
}`,
		FalsePositives: "not flagged when err is checked before any reassignment: an err != nil if, a return of err, errors.Is/errors.As, or a require.NoError/assert.NoError call\n" +
			"not flagged when the function returns error and every overwrite before the first check wraps the original error (fmt.Errorf(\"...: %w\", err)) — the P2 wrapper suppression\n" +
			"not flagged for pool.QueryRow(...).Scan(...) used as a statement without an err assignment (errcheck's domain)",
	},
}

func init() {
	rule.NewAnalyzer = func(cfg *analysis.Config) *goa.Analyzer {
		return newAnalyzer(cfg)
	}
	analysis.RegisterRule(rule)
}

func newAnalyzer(cfg *analysis.Config) *goa.Analyzer {
	// The P2 phase enables the wrapper suppression (design D6): a
	// wrapper whose overwrites preserve the original error and return it
	// is not flagged.
	suppressWrappers := cfg.PhaseEnabled(analysis.Phase2)
	return &goa.Analyzer{
		Name: rulesutil.AnalyzerName(rule.ID),
		Doc:  rule.Doc,
		Run: func(pass *goa.Pass) (interface{}, error) {
			run(pass, suppressWrappers)
			return nil, nil
		},
	}
}

func run(pass *goa.Pass, suppressWrappers bool) {
	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, fn := range rulesutil.FindFuncDecls(file) {
			checkFunc(pass, fn, suppressWrappers)
		}
	}
}

// scanDecl describes an `err := <pgx>.QueryRow(...).Scan(...)` assignment.
type scanDecl struct {
	errIdent *ast.Ident
	declPos  token.Pos
}

func checkFunc(pass *goa.Pass, fn *ast.FuncDecl, suppressWrappers bool) {
	scans := collectScanErrs(pass, fn.Body)
	if len(scans) == 0 {
		return
	}
	for _, sc := range scans {
		if errOverwrittenBeforeCheck(pass, fn.Body, sc.errIdent.Name, sc.declPos) {
			if suppressWrappers && wrapperSuppressed(pass, fn, fn.Body, sc.errIdent.Name, sc.declPos) {
				continue
			}
			pass.Report(analysis.Diagnosticf(rule, sc.declPos,
				"err from QueryRow(...).Scan is overwritten before its first check; the query error is lost"))
		}
	}
}

// wrapperSuppressed reports whether the flag is suppressed by the P2
// wrapper mechanism: the function returns error, the err value (or a
// rename) reaches a return statement, and every overwrite before the
// first check preserves the original error (the RHS references err —
// wrapping like fmt.Errorf("...: %w", err)).
func wrapperSuppressed(pass *goa.Pass, fn *ast.FuncDecl, body *ast.BlockStmt, errName string, declPos token.Pos) bool {
	// 1. The function returns error.
	if !returnsError(fn) {
		return false
	}

	// 2. The err value reaches a return (directly or via renames).
	names := append([]string{errName}, rulesutil.RenamesOf(body, errName, 2)...)
	returned := rulesutil.ReturnedIdents(body)
	reachesReturn := false
	for _, n := range names {
		if returned[n] {
			reachesReturn = true
		}
	}
	if !reachesReturn {
		return false
	}

	// 3. Every overwrite before the first check wraps the old err.
	firstCheck := firstErrCheckPos(body, errName, declPos)
	allWrap := true
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		if assign.Pos() <= declPos {
			return true
		}
		if firstCheck != token.NoPos && assign.Pos() >= firstCheck {
			return true
		}
		for i, lhs := range assign.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok || id.Name != errName {
				continue
			}
			if i >= len(assign.Rhs) || !usesIdentInExpr(assign.Rhs[i], errName) {
				allWrap = false
			}
		}
		return allWrap
	})
	return allWrap
}

// returnsError reports whether the function declaration returns an
// error value.
func returnsError(fn *ast.FuncDecl) bool {
	if fn.Type.Results == nil {
		return false
	}
	for _, field := range fn.Type.Results.List {
		t := field.Type
		if id, ok := t.(*ast.Ident); ok && id.Name == "error" {
			return true
		}
	}
	return false
}

// firstErrCheckPos returns the position of the first exact check of
// errName after declPos: an `err != nil` comparison, an
// errors.Is/errors.As call, or a return statement propagating err.
func firstErrCheckPos(body *ast.BlockStmt, errName string, declPos token.Pos) token.Pos {
	first := token.NoPos
	update := func(p token.Pos) {
		if p > declPos && (first == token.NoPos || p < first) {
			first = p
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.IfStmt:
			if isNilComparison(e.Cond, errName) {
				update(e.Pos())
			}
		case *ast.CallExpr:
			if isErrorCheckCall(e, errName) {
				update(e.Pos())
			}
		case *ast.ReturnStmt:
			for _, res := range e.Results {
				if usesIdentInExpr(res, errName) {
					update(e.Pos())
				}
			}
		}
		return true
	})
	return first
}

// collectScanErrs finds assignments of the form
// `err := <expr>.QueryRow(...).Scan(...)` (or `err = ...`) where the
// receiver chain ends in QueryRow on a pgx type.
func collectScanErrs(pass *goa.Pass, body *ast.BlockStmt) []scanDecl {
	var out []scanDecl
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		errID, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || errID.Name == "_" {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		if !isPgxScanCall(pass, call) {
			return true
		}
		out = append(out, scanDecl{errIdent: errID, declPos: assign.Pos()})
		return true
	})
	return out
}

// isPgxScanCall reports whether call is `.Scan(...)` on the result of
// `.QueryRow(...)` on a pgx type (pool, conn, or tx).
func isPgxScanCall(pass *goa.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Scan" {
		return false
	}
	queryRowCall, ok := sel.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	qrSel, ok := queryRowCall.Fun.(*ast.SelectorExpr)
	if !ok || qrSel.Sel.Name != "QueryRow" {
		return false
	}
	recv := analysis.SelectorRecvType(pass, qrSel)
	if recv == nil {
		return false
	}
	// QueryRow exists on pgxpool.Pool, pgx.Conn, pgxpool.Conn, and the
	// pgx.Tx interface; user Querier interfaces must NOT match (D2).
	if analysis.IsPgxPool(recv) || analysis.IsPgxConn(recv) || analysis.IsPgxPoolConn(recv) {
		return true
	}
	// The pgx.Tx interface: a named interface whose package path is pgx.
	if named, ok := recv.(*types.Named); ok {
		if obj := named.Obj(); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == analysis.PathPgx && obj.Name() == "Tx" {
			return true
		}
	}
	return false
}

// errOverwrittenBeforeCheck reports whether the named err variable is
// reassigned before any use that checks it (if err != nil, return err,
// errors.Is/As, err != nil, err == nil) after declPos.
func errOverwrittenBeforeCheck(pass *goa.Pass, body *ast.BlockStmt, errName string, declPos token.Pos) bool {
	overwritten := false
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		if assign.Pos() <= declPos {
			return true
		}
		for i, lhs := range assign.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok || id.Name != errName {
				continue
			}
			// Multi-value assignments (`conn, err := f()`) have fewer RHS
			// expressions than LHS names — nothing to inspect there.
			if i >= len(assign.Rhs) {
				overwritten = true
				return false
			}
			// Any reassignment before the first check counts; whether the
			// reassignment preserves the original error (wrapping) is
			// decided by the P2 wrapper suppression.
			overwritten = true
			return false
		}
		return true
	})
	if !overwritten {
		return false
	}
	// Find the earliest event after declPos: an overwrite (already found)
	// vs a check. Walk in position order.
	return firstEventIsOverwrite(pass, body, errName, declPos)
}

// firstEventIsOverwrite reports whether the first use of errName after
// declPos is a reassignment rather than a check. A check is exact (the
// P2 refinement with type information): `err != nil` / `err == nil` in
// an if condition, an errors.Is/errors.As call on err, or a return
// statement propagating err. A bare mention (logging err) is a use, not
// a check.
func firstEventIsOverwrite(pass *goa.Pass, body *ast.BlockStmt, errName string, declPos token.Pos) bool {
	firstOverwrite := token.NoPos
	firstCheck := token.NoPos
	updateCheck := func(p token.Pos) {
		if p > declPos && (firstCheck == token.NoPos || p < firstCheck) {
			firstCheck = p
		}
	}

	ast.Inspect(body, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range e.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && id.Name == errName && e.Pos() > declPos {
					if firstOverwrite == token.NoPos || e.Pos() < firstOverwrite {
						firstOverwrite = e.Pos()
					}
				}
			}
		case *ast.IfStmt:
			if isNilComparison(e.Cond, errName) {
				updateCheck(e.Pos())
			}
		case *ast.CallExpr:
			if isErrorCheckCall(e, errName) {
				updateCheck(e.Pos())
			}
		case *ast.ReturnStmt:
			for _, res := range e.Results {
				if usesIdentInExpr(res, errName) && e.Pos() > declPos {
					updateCheck(e.Pos())
				}
			}
		}
		return true
	})

	if firstOverwrite == token.NoPos {
		return false
	}
	if firstCheck == token.NoPos {
		return true
	}
	return firstOverwrite < firstCheck
}

// isNilComparison reports whether the expression is
// `errName != nil` / `errName == nil` (or mirrored).
func isNilComparison(expr ast.Expr, errName string) bool {
	bin, ok := expr.(*ast.BinaryExpr)
	if !ok || (bin.Op != token.NEQ && bin.Op != token.EQL) {
		return false
	}
	x, xOK := bin.X.(*ast.Ident)
	y, yOK := bin.Y.(*ast.Ident)
	if xOK && yOK && x.Name == errName && y.Name == "nil" {
		return true
	}
	if xOK && yOK && x.Name == "nil" && y.Name == errName {
		return true
	}
	return false
}

// isErrorCheckCall reports whether the call is errors.Is(errName, ...),
// errors.As(errName, ...), or a test assert helper
// (require/assert.NoError(t, errName)) — the corpus-measured check
// pattern of test suites.
func isErrorCheckCall(call *ast.CallExpr, errName string) bool {
	if len(call.Args) == 0 {
		return false
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && (sel.Sel.Name == "Is" || sel.Sel.Name == "As") {
		if argID, ok := call.Args[0].(*ast.Ident); ok && argID.Name == errName {
			return true
		}
	}
	if isAssertNoErrorCall(call) {
		for _, arg := range call.Args {
			if usesIdentInExpr(arg, errName) {
				return true
			}
		}
	}
	return false
}

// isAssertNoErrorCall reports whether the call is a NoError-style assert
// helper (require.NoError, assert.NoError, ...).
func isAssertNoErrorCall(call *ast.CallExpr) bool {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name == "NoError" || fn.Sel.Name == "NoErrorf"
	}
	return false
}

// usesIdentInExpr reports whether the expression references errName.
func usesIdentInExpr(expr ast.Expr, errName string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == errName {
			found = true
		}
		return !found
	})
	return found
}
