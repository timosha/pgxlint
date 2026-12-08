// Package poolclosemissing implements the pgx-pool-close-missing rule
// (off-by-default): a pgxpool.Pool is created in a package but no
// expression of the package calls Close() on it — worker processes and
// tests leak connections. Closing in another package is a known
// limitation of the per-package analysis.
package poolclosemissing

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-pool-close-missing",
	Severity:     analysis.SeverityLow,
	Phase:        analysis.Phase1,
	Doc:          "a pgxpool.Pool is created in a package that never calls Close()",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Close",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    return pgxpool.New(ctx, dsn) // ← pgx-pool-close-missing
}`,
		Diag: "pgxpool.Pool created but Close() is never called in the package; close the pool on shutdown",
		Good: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    pool, err := pgxpool.New(ctx, dsn)
    if err != nil {
        return nil, err
    }
    go func() {
        <-ctx.Done()
        pool.Close()
    }()
    return pool, nil
}`,
		FalsePositives: "not reported under the default configuration — the rule is off-by-default and must be enabled explicitly\n" +
			"not flagged when any expression of the package calls pool.Close()\n" +
			"closing the pool in another package is not detected (per-package analysis)",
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
	closed := false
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
			if sel.Sel.Name == "Close" {
				if t := analysis.SelectorRecvType(pass, sel); t != nil && analysis.IsPgxPool(t) {
					closed = true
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

	if closed || len(creations) == 0 {
		return
	}
	for _, pos := range creations {
		pass.Report(analysis.Diagnosticf(rule, pos,
			"pgxpool.Pool created but Close() is never called in the package; close the pool on shutdown"))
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
