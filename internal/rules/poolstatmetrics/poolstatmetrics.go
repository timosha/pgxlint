// Package poolstatmetrics implements the pgx-pool-stat-metrics rule
// (off-by-default): a pgxpool.Pool is created in a package but no
// expression of the package accesses Stat().
package poolstatmetrics

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-pool-stat-metrics",
	Severity:     analysis.SeverityInfo,
	Phase:        analysis.Phase1,
	Doc:          "a pgxpool.Pool is created in a package that never accesses Stat()",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Stat",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    return pgxpool.New(ctx, dsn) // ← pgx-pool-stat-metrics
}`,
		Diag: "pgxpool.Pool created but Stat() is never accessed in the package; export pool metrics for observability",
		Good: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    pool, err := pgxpool.New(ctx, dsn)
    if err != nil {
        return nil, err
    }
    go func() { _ = pool.Stat() }()
    return pool, nil
}`,
		FalsePositives: "not reported under the default configuration — the rule is off-by-default and must be enabled explicitly\nnot flagged when any expression of the package accesses pool.Stat()",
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
	statAccessed := false
	var creations []token.Pos

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name == "Stat" {
				if t := analysis.SelectorRecvType(pass, sel); t != nil && analysis.IsPgxPool(t) {
					statAccessed = true
				}
			}
			return true
		})
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || (sel.Sel.Name != "New" && sel.Sel.Name != "NewWithConfig") {
				return true
			}
			if !isPgxpoolPkg(pass, sel.X) {
				return true
			}
			creations = append(creations, call.Pos())
			return true
		})
	}

	if statAccessed || len(creations) == 0 {
		return
	}
	for _, pos := range creations {
		pass.Report(analysis.Diagnosticf(rule, pos,
			"pgxpool.Pool created but Stat() is never accessed in the package; export pool metrics for observability"))
	}
}

// isPgxpoolPkg reports whether the expression is the pgxpool package
// identifier.
func isPgxpoolPkg(pass *goa.Pass, expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	obj := pass.TypesInfo.ObjectOf(id)
	if obj == nil {
		return false
	}
	pkgName, ok := obj.(*types.PkgName)
	return ok && pkgName.Imported().Path() == analysis.PathPgxPool
}
