// Package tracermissing implements the pgx-tracer-missing rule
// (off-by-default): a connection or pool is created in a package and
// ConnConfig.Tracer is not set anywhere in the package.
package tracermissing

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-tracer-missing",
	Severity:     analysis.SeverityInfo,
	Phase:        analysis.Phase1,
	Doc:          "a connection or pool is created without ConnConfig.Tracer set in the package",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5#ConnConfig",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    return pgxpool.New(ctx, dsn) // ← pgx-tracer-missing
}`,
		Diag: "pool/connection created without ConnConfig.Tracer set in the package; observability is missing (known limitation: configuration may live in another package)",
		Good: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    cfg, err := pgxpool.ParseConfig(dsn)
    if err != nil {
        return nil, err
    }
    cfg.ConnConfig.Tracer = &queryTracer{}
    return pgxpool.NewWithConfig(ctx, cfg)
}`,
		FalsePositives: "not reported under the default configuration — the rule is off-by-default and must be enabled explicitly\nnot flagged when an assignment to a Tracer field (cfg.Tracer or cfg.ConnConfig.Tracer) exists anywhere in the package\nknown limitation: a Tracer configured in another package is invisible to per-package analysis and is still reported",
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
	tracerSet := false
	var creations []token.Pos

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, lhs := range assign.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				// cfg.Tracer = ... (ConnConfig field) or
				// cfg.ConnConfig.Tracer = ... (pgxpool.Config).
				if sel.Sel.Name == "Tracer" {
					tracerSet = true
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
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "New", "NewWithConfig", "Connect", "ConnectConfig":
				if isPgxPkg(pass, sel.X) {
					creations = append(creations, call.Pos())
				}
			}
			return true
		})
	}

	if tracerSet || len(creations) == 0 {
		return
	}
	for _, pos := range creations {
		pass.Report(analysis.Diagnosticf(rule, pos,
			"pool/connection created without ConnConfig.Tracer set in the package; observability is missing (known limitation: configuration may live in another package)"))
	}
}

// isPgxPkg reports whether the expression is the pgx or pgxpool package
// identifier.
func isPgxPkg(pass *goa.Pass, expr ast.Expr) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	obj := pass.TypesInfo.ObjectOf(id)
	if obj == nil {
		return false
	}
	pkgName, ok := obj.(*types.PkgName)
	if !ok {
		return false
	}
	path := pkgName.Imported().Path()
	return path == analysis.PathPgx || path == analysis.PathPgxPool
}
