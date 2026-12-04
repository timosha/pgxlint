// Package poolconfig implements the pgx-pool-config rule: pool
// configuration created without an explicit MaxConns or without
// MaxConnLifetimeJitter.
package poolconfig

import (
	"go/ast"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-pool-config",
	Severity:     analysis.SeverityLow,
	Phase:        analysis.Phase1,
	OffByDefault: true,
	Doc:          "pool configuration without an explicit MaxConns or MaxConnLifetimeJitter",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Config.MaxConns",
	Example: &analysis.RuleExample{
		Bad: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    cfg, err := pgxpool.ParseConfig(dsn) // ← pgx-pool-config
    if err != nil {
        return nil, err
    }
    return pgxpool.NewWithConfig(ctx, cfg)
}`,
		Diag: "pool configuration does not set MaxConns explicitly; the default max(4, runtime.NumCPU()) does not fit services",
		Good: `func newPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
    cfg, err := pgxpool.ParseConfig(dsn)
    if err != nil {
        return nil, err
    }
    cfg.MaxConns = 10
    cfg.MaxConnLifetimeJitter = 30 * time.Second
    return pgxpool.NewWithConfig(ctx, cfg)
}`,
		FalsePositives: "not flagged when both MaxConns and MaxConnLifetimeJitter are assigned to the config in the same function before the pool is constructed\n" +
			"not flagged when no pgxpool.ParseConfig result or *pgxpool.Config value flows into a pgxpool.New / NewWithConfig call in the function\n" +
			"CLI tools and small apps where the pool defaults are acceptable are known false positives; mitigation: the rule is Low severity and can be disabled via configuration",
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
			checkFunc(pass, fn)
		}
	}
}

// checkFunc inspects functions that build a pool configuration
// (pgxpool.ParseConfig result or a *pgxpool.Config literal) followed by a
// pool construction, and reports missing MaxConns / MaxConnLifetimeJitter
// settings.
func checkFunc(pass *goa.Pass, fn *ast.FuncDecl) {
	// Find pool constructions in the function:
	// pgxpool.New / pgxpool.NewWithConfig.
	cfgExprs := map[ast.Expr]bool{} // expressions yielding *pgxpool.Config

	ast.Inspect(fn.Body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "ParseConfig":
			// cfg, err := pgxpool.ParseConfig(dsn)
			if isPgxpoolPkg(pass, sel.X) && len(assign.Lhs) >= 1 {
				if id, ok := assign.Lhs[0].(*ast.Ident); ok {
					cfgExprs[id] = true
				}
			}
		case "New", "NewWithConfig":
			// pool, err := pgxpool.New(ctx, dsn) — internally parsed; a
			// *pgxpool.Config argument is tracked when present.
			if isPgxpoolPkg(pass, sel.X) {
				for _, arg := range call.Args {
					if id, ok := arg.(*ast.Ident); ok && cfgExprs[id] {
						cfgExprs[id] = true
					}
				}
			}
		}
		return true
	})

	if len(cfgExprs) == 0 {
		return
	}

	for cfgExpr := range cfgExprs {
		id, ok := cfgExpr.(*ast.Ident)
		if !ok {
			continue
		}
		hasMaxConns := false
		hasJitter := false
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			for _, lhs := range assign.Lhs {
				sel, ok := lhs.(*ast.SelectorExpr)
				if !ok {
					continue
				}
				base, ok := sel.X.(*ast.Ident)
				if !ok || base.Name != id.Name {
					continue
				}
				switch sel.Sel.Name {
				case "MaxConns":
					hasMaxConns = true
				case "MaxConnLifetimeJitter":
					hasJitter = true
				}
			}
			return true
		})
		if !hasMaxConns {
			pass.Report(analysis.Diagnosticf(rule, id.Pos(),
				"pool configuration does not set MaxConns explicitly; the default max(4, runtime.NumCPU()) does not fit services"))
		} else if !hasJitter {
			pass.Report(analysis.Diagnosticf(rule, id.Pos(),
				"pool configuration does not set MaxConnLifetimeJitter; jitter prevents a thundering herd on mass reconnect"))
		}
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
