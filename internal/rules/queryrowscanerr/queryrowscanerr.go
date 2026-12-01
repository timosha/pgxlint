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
		for _, fn := range rulesutil.FindFuncDecls(file) {
			checkFunc(pass, fn)
		}
	}
}

// scanDecl describes an `err := <pgx>.QueryRow(...).Scan(...)` assignment.
type scanDecl struct {
	errIdent *ast.Ident
	declPos  token.Pos
}

func checkFunc(pass *goa.Pass, fn *ast.FuncDecl) {
	scans := collectScanErrs(pass, fn.Body)
	if len(scans) == 0 {
		return
	}
	for _, sc := range scans {
		if errOverwrittenBeforeCheck(pass, fn.Body, sc.errIdent.Name, sc.declPos) {
			pass.Report(analysis.Diagnosticf(rule, sc.declPos,
				"err from QueryRow(...).Scan is overwritten before its first check; the query error is lost"))
		}
	}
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
			// Only a plain overwrite counts (`err = ...`), not `err = fmt.Errorf(..., err)`
			// where err appears on the RHS (wrapping reads the old value
			// first — check RHS for a use of err).
			rhs := assign.Rhs[i]
			if containsIdent(rhs, errName) {
				// The old err value is consumed: not a blind overwrite.
				// Still check the specific case of wrapping — the check
				// counts as a use only when err is USED, but the wrap
				// discards the check; treat as overwrite (the value is
				// replaced before being checked).
				// Decision at P1: wrapping also counts as an overwrite —
				// the original error text is lost without a check.
			}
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
// declPos is a reassignment rather than a check.
func firstEventIsOverwrite(pass *goa.Pass, body *ast.BlockStmt, errName string, declPos token.Pos) bool {
	firstOverwrite := token.NoPos
	firstCheck := token.NoPos

	ast.Inspect(body, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range e.Lhs {
				if id, ok := lhs.(*ast.Ident); ok && id.Name == errName && e.Pos() > declPos {
					if isCheckContext(e) {
						if firstCheck == token.NoPos || e.Pos() < firstCheck {
							firstCheck = e.Pos()
						}
					} else if firstOverwrite == token.NoPos || e.Pos() < firstOverwrite {
						firstOverwrite = e.Pos()
					}
				}
			}
		case *ast.IfStmt:
			if usesIdentInExpr(e.Cond, errName) && e.Pos() > declPos {
				if firstCheck == token.NoPos || e.Pos() < firstCheck {
					firstCheck = e.Pos()
				}
			}
		case *ast.ReturnStmt:
			for _, res := range e.Results {
				if usesIdentInExpr(res, errName) && e.Pos() > declPos {
					if firstCheck == token.NoPos || e.Pos() < firstCheck {
						firstCheck = e.Pos()
					}
				}
			}
		case *ast.ExprStmt:
			if call, ok := e.X.(*ast.CallExpr); ok && isErrCheckCall(pass, call, errName) && e.Pos() > declPos {
				if firstCheck == token.NoPos || e.Pos() < firstCheck {
					firstCheck = e.Pos()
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

// isCheckContext reports whether the assignment is `err = nil` inside an
// if statement initializer (`if err = ...; err != nil`) — still an
// overwrite of err before a check, but the check is inline. Treated as a
// check because err is tested immediately.
func isCheckContext(assign *ast.AssignStmt) bool {
	// Handled via IfStmt: an assignment in an if initializer is always
	// followed by the condition check in the same statement. Detect by
	// looking at the parent is not possible in Inspect; conservatively,
	// assignments to err with a call RHS that includes err on the LHS of
	// an if are checked inline. Simplification: `err = x` where x is not
	// nil is an overwrite; the IfStmt branch records checks separately.
	return false
}

// isErrCheckCall reports whether the call is a check of err
// (errors.Is/errwrap helpers whose arguments mention errName).
func isErrCheckCall(pass *goa.Pass, call *ast.CallExpr, errName string) bool {
	for _, arg := range call.Args {
		if usesIdentInExpr(arg, errName) {
			return true
		}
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

// containsIdent reports whether the expression references errName.
func containsIdent(expr ast.Expr, errName string) bool {
	return usesIdentInExpr(expr, errName)
}
