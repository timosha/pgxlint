// Package sqlerrnorows implements the pgx-sql-errnorows rule: a native
// pgx call's error is compared against sql.ErrNoRows — the database/sql
// sentinel never matches a pgx error.
package sqlerrnorows

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-sql-errnorows",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "a native pgx error is compared against sql.ErrNoRows, which never matches",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows",
	Example: &analysis.RuleExample{
		Bad: `func findName(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
    if err == sql.ErrNoRows { // ← pgx-sql-errnorows
        return err
    }
    return err
}`,
		Diag: "comparison with sql.ErrNoRows never matches a pgx error; use pgx.ErrNoRows",
		Good: `func findName(ctx context.Context, pool *pgxpool.Pool) error {
    var name string
    err := pool.QueryRow(ctx, "SELECT name FROM users").Scan(&name)
    if errors.Is(err, pgx.ErrNoRows) {
        return err
    }
    return err
}`,
		FalsePositives: "not flagged when the error is compared with pgx.ErrNoRows (the sentinel that matches native pgx calls)\nnot flagged when the compared error has no native pgx origin (e.g. errors.Is(err, sql.ErrNoRows) on an arbitrary error)",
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
		ast.Inspect(file, func(n ast.Node) bool {
			bin, ok := n.(*ast.BinaryExpr)
			if !ok || (bin.Op != token.EQL && bin.Op != token.NEQ) {
				return true
			}
			for _, pair := range [][2]ast.Expr{{bin.X, bin.Y}, {bin.Y, bin.X}} {
				candidate, other := pair[0], pair[1]
				if !isSQLErrNoRows(pass, candidate) {
					continue
				}
				if isPgxErrorOrigin(pass, other) || tracksPgxOrigin(pass, file, other) {
					pass.Report(analysis.Diagnosticf(rule, bin.Pos(),
						"comparison with sql.ErrNoRows never matches a pgx error; use pgx.ErrNoRows"))
					return false
				}
			}
			return true
		})
	}
}

// tracksPgxErrorOrigin reports whether the identifier was assigned
// directly from a pgx call (QueryRow().Scan(), CollectRows, ...) within
// the file without an intervening check-free transformation. P1 tracks
// simple `err := <pgx call>` assignments in the enclosing function.
func tracksPgxOrigin(pass *goa.Pass, file *ast.File, expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		lhs, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || lhs.Name != id.Name {
			return true
		}
		if isPgxScanOrCollectorCall(pass, assign.Rhs[0]) {
			found = true
		}
		return true
	})
	return found
}

// isSQLErrNoRows reports whether the expression is sql.ErrNoRows.
func isSQLErrNoRows(pass *goa.Pass, expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "ErrNoRows" {
		return false
	}
	pkgIdent, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	obj := pass.TypesInfo.ObjectOf(pkgIdent)
	if obj == nil {
		return false
	}
	pkgName, ok := obj.(*types.PkgName)
	return ok && pkgName.Imported().Path() == analysis.PathDatabase
}

// isPgxErrorOrigin reports whether the expression is an error derived
// from a native pgx call: the direct call result of
// QueryRow(...).Scan(...) or a pgx collector. Variable origins are
// tracked by tracksPgxOrigin.
func isPgxErrorOrigin(pass *goa.Pass, expr ast.Expr) bool {
	return isPgxScanOrCollectorCall(pass, expr)
}

// isPgxScanOrCollectorCall reports whether the expression is a call to
// .Scan on a pgx QueryRow result or one of the pgx collectors.
func isPgxScanOrCollectorCall(pass *goa.Pass, expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	// Collectors: pgx.CollectRows(rows, ...), pgx.CollectExactlyOneRow,
	// pgx.CollectOneRow.
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
		switch sel.Sel.Name {
		case "CollectRows", "CollectExactlyOneRow", "CollectOneRow":
			if pkgIdent, ok := sel.X.(*ast.Ident); ok {
				if obj := pass.TypesInfo.ObjectOf(pkgIdent); obj != nil {
					if pkgName, ok := obj.(*types.PkgName); ok && pkgName.Imported().Path() == analysis.PathPgx {
						return true
					}
				}
			}
		}
		// Fall through: a .Scan(...) on a QueryRow result is also a
		// selector call.
	}
	// Scan on a QueryRow result.
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Scan" {
		return false
	}
	qrCall, ok := sel.X.(*ast.CallExpr)
	if !ok {
		return false
	}
	qrSel, ok := qrCall.Fun.(*ast.SelectorExpr)
	if !ok || qrSel.Sel.Name != "QueryRow" {
		return false
	}
	recv := analysis.SelectorRecvType(pass, qrSel)
	if recv == nil {
		return false
	}
	if analysis.IsPgxPool(recv) || analysis.IsPgxConn(recv) || analysis.IsPgxPoolConn(recv) {
		return true
	}
	if named, ok := recv.(*types.Named); ok {
		if obj := named.Obj(); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == analysis.PathPgx && obj.Name() == "Tx" {
			return true
		}
	}
	return false
}
