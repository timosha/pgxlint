// Package errorischeck implements the pgx-error-is-check rule: pgx
// sentinels compared with == instead of errors.Is, and *pgconn.PgError
// extracted via type assertion instead of errors.As.
package errorischeck

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-error-is-check",
	Severity: analysis.SeverityMedium,
	Phase:    analysis.Phase1,
	Doc:      "pgx sentinels compared with == instead of errors.Is; PgError via type assertion instead of errors.As",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#ErrNoRows",
	Example: &analysis.RuleExample{
		Bad: `func status(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "SELECT 1")
    if err == pgx.ErrTxClosed { // ← pgx-error-is-check
        return err
    }
    return nil
}`,
		Diag: "compare pgx errors with errors.Is instead of == (sentinel comparison)",
		Good: `func status(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "SELECT 1")
    if errors.Is(err, pgx.ErrTxClosed) {
        return err
    }
    return nil
}`,
		FalsePositives: `not flagged when errors.Is/errors.As is already used: only ==/!= on a pgx sentinel and a *pgconn.PgError type assertion are reported
not flagged when the compared sentinel belongs to database/sql (e.g. err == sql.ErrNoRows): that check is the pgx-sql-errnorows domain, not this rule
a *pgconn.PgError type assertion is false-positive-leaning with a pgx-native driver (the error is returned unwrapped there); the errors.As guidance matters for the database/sql path (measured on the calibration corpus)`,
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
			switch e := n.(type) {
			case *ast.BinaryExpr:
				checkBinary(pass, e)
			case *ast.TypeAssertExpr:
				checkTypeAssert(pass, e)
			}
			return true
		})
	}
}

// checkBinary flags `err == pgx.ErrXXX` / `err != pgx.ErrXXX` (and the
// mirrored forms) where the sentinel belongs to pgx. An err ==
// sql.ErrNoRows comparison is the pgx-sql-errnorows domain: skipped here.
func checkBinary(pass *goa.Pass, e *ast.BinaryExpr) {
	if e.Op != token.EQL && e.Op != token.NEQ {
		return
	}
	for _, pair := range [][2]ast.Expr{{e.X, e.Y}, {e.Y, e.X}} {
		candidate, other := pair[0], pair[1]
		if !isPgxSentinelExpr(pass, candidate) {
			continue
		}
		if isSQLSentinelExpr(pass, candidate) {
			continue // pgx-sql-errnorows domain
		}
		_ = other
		pass.Report(analysis.Diagnosticf(rule, e.Pos(),
			"compare pgx errors with errors.Is instead of %s (sentinel comparison)", e.Op.String()))
		return
	}
}

// checkTypeAssert flags `err.(*pgconn.PgError)`.
func checkTypeAssert(pass *goa.Pass, e *ast.TypeAssertExpr) {
	if e.Type == nil {
		return
	}
	t := pass.TypesInfo.TypeOf(e.Type)
	if t == nil {
		return
	}
	if analysis.TypeIsPgxPtrNamed(t, analysis.PathPgxConn, "PgError") {
		pass.Report(analysis.Diagnosticf(rule, e.Pos(),
			"extract *pgconn.PgError with errors.As instead of a type assertion"))
	}
}

// isPgxSentinelExpr reports whether the expression is a pgx sentinel
// variable reference (pgx.ErrNoRows, pgx.ErrTxClosed, pgconn.ErrConnBusy,
// ...), resolved through the type-checker (alias-proof, D2).
func isPgxSentinelExpr(pass *goa.Pass, expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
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
	if !ok {
		return false
	}
	return analysis.IsPgxErrorSentinelPath(pkgName.Imported().Path() + "." + sel.Sel.Name)
}

// isSQLSentinelExpr reports whether the expression is sql.ErrNoRows
// (any database/sql sentinel) — the pgx-sql-errnorows domain.
func isSQLSentinelExpr(pass *goa.Pass, expr ast.Expr) bool {
	sel, ok := expr.(*ast.SelectorExpr)
	if !ok {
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
	if !ok {
		return false
	}
	return pkgName.Imported().Path() == analysis.PathDatabase && sel.Sel.Name == "ErrNoRows"
}
