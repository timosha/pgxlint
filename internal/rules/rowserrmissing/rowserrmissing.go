// Package rowserrmissing implements the pgx-rows-err-missing rule: a
// pgx.Rows value iterated with a manual Next() loop must have Err()
// called on it in the same function, otherwise an early network error
// silently truncates the result set. Returning rows.Err() and the pgx
// collector helpers (CollectRows, CollectOneRow, CollectExactlyOneRow,
// ForEachRow) count as a check.
package rowserrmissing

import (
	"go/ast"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-rows-err-missing",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "a manually iterated pgx.Rows value never has Err() checked after the loop",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Err",
	Example: &analysis.RuleExample{
		Bad: `func users(ctx context.Context, pool *pgxpool.Pool) error {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return err
    }
    defer rows.Close()
    for rows.Next() { // ← pgx-rows-err-missing
        var v int
        if err := rows.Scan(&v); err != nil {
            return err
        }
    }
    return nil
}`,
		Diag: "rows.Next() loop never checks rows.Err(): an early network error silently truncates the result set",
		Good: `func users(ctx context.Context, pool *pgxpool.Pool) error {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return err
    }
    defer rows.Close()
    for rows.Next() {
        var v int
        if err := rows.Scan(&v); err != nil {
            return err
        }
    }
    return rows.Err()
}`,
		FalsePositives: "not flagged when rows.Err() is called in the same function after the loop (returning it counts)\nnot flagged when rows is consumed by a pgx collector (pgx.CollectRows, pgx.CollectOneRow, pgx.CollectExactlyOneRow, pgx.ForEachRow, pgx.AppendRows)\na deferred rows.Err() does not count as a check — the deferred result is discarded",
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
			for _, loop := range rulesutil.RowsNextLoops(pass, fn.Body) {
				recv := loopConditionRecv(loop)
				if recv == nil {
					continue
				}
				if rulesutil.RowsMethodCalled(pass, fn.Body, recv, "Err") {
					continue
				}
				if rulesutil.RowsPassedToCollector(pass, fn.Body, recv) {
					continue
				}
				pass.Report(analysis.Diagnosticf(rule, loop.Pos(),
					"rows.Next() loop never checks rows.Err(): an early network error silently truncates the result set"))
			}
		}
	}
}

// loopConditionRecv returns the rows expression the loop condition calls
// Next on, or nil.
func loopConditionRecv(loop *ast.ForStmt) ast.Expr {
	call, ok := loop.Cond.(*ast.CallExpr)
	if !ok {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Next" {
		return nil
	}
	return sel.X
}
