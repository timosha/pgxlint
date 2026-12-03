// Package acquirerelease implements the pgx-acquire-release rule: a
// connection from pool.Acquire() is not released with Release() on
// every path before the end of its lifetime — a pool connection leak.
// It reuses the interval analysis of pgx-batch-close; sqlclosecheck
// does not know *pgxpool.Conn (verified against v0.6.0).
package acquirerelease

import (
	"go/ast"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	"github.com/timosha/pgxlint/internal/ssainfra"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-acquire-release",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase2,
	Doc:      "a connection from pool.Acquire is not released on some path",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Pool.Acquire",
	Example: &analysis.RuleExample{
		Bad: `func fetchUser(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx) // ← pgx-acquire-release
    if err != nil {
        return err
    }
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}`,
		Diag: "connection from pool.Acquire is not released on every path; call Release() or use defer conn.Release()",
		Good: `func fetchUser(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}`,
		FalsePositives: "not flagged when the connection is released on every path: `defer conn.Release()` declared after `Acquire`, or a straight-line `conn.Release()` before every return\n" +
			"not flagged when ownership escapes the function: the conn is returned to the caller, passed to a same-package helper that releases it, or stored into a wrapper struct field",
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

// collectAcquire matches `conn := pool.Acquire(ctx)` where the declared
// type of conn is *pgxpool.Conn.
func collectAcquire(pass *goa.Pass, body *ast.BlockStmt) []rulesutil.ResourceDecl {
	return rulesutil.CollectMethodAssignments("Acquire", analysis.IsPgxPool, analysis.IsPgxPoolConn)(pass, body)
}

func run(pass *goa.Pass) {
	pkg := ssainfra.Pkg(pass)

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		funcDecls := rulesutil.SamePackageFuncDecls(pass, file)
		for _, fn := range rulesutil.FindFuncDecls(file) {
			for _, pos := range rulesutil.UnclosedResources(pass, pkg, fn, funcDecls, collectAcquire, "Release") {
				pass.Report(analysis.Diagnosticf(rule, pos,
					"connection from pool.Acquire is not released on every path; call Release() or use defer conn.Release()"))
			}
		}
	}
}
