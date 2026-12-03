// Package rowsclosemissing implements the pgx-rows-close-missing rule: a
// pgx.Rows value obtained from a call (Conn/Pool/Tx Query or
// BatchResults.Query) must be closed in the same function, otherwise an
// early return leaks the connection until GC. defer rows.Close() and the
// pgx collector helpers (AppendRows, CollectRows, CollectOneRow,
// CollectExactlyOneRow, ForEachRow) count as closed. A rows value that
// escapes the function — returned to the caller, stored into a composite
// value or a field, sent over a channel — has its close duty transferred
// and is not reported, consistent with rulesutil.UnclosedResources
// (batches) and the calibration decision. Passing the rows to a plain
// helper function is still reported (documented false positive). The rule
// does not try to prove loop exhaustion (design decision D2).
package rowsclosemissing

import (
	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-rows-close-missing",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "a pgx.Rows value is never closed in the function that obtained it",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Rows.Close",
	Example: &analysis.RuleExample{
		Bad: `func users(ctx context.Context, pool *pgxpool.Pool) error {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users") // ← pgx-rows-close-missing
    if err != nil {
        return err
    }
    for rows.Next() {
        var v int
        if err := rows.Scan(&v); err != nil {
            return err
        }
    }
    return rows.Err()
}`,
		Diag: "rows from Query are never closed: an early return leaves the connection held; add defer rows.Close()",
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
		FalsePositives: "not flagged when rows.Close() is called in the function, via defer or explicitly\nnot flagged when rows is consumed by a pgx collector (pgx.CollectRows, pgx.CollectOneRow, pgx.CollectExactlyOneRow, pgx.ForEachRow, pgx.AppendRows)\nnot flagged when the close duty is transferred: rows is returned to the caller, stored into a composite value or struct field, or sent over a channel; a close in a same-package helper is a documented false positive — mitigate with defer rows.Close()",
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
			for _, tracked := range rulesutil.RowsFromCalls(pass, fn.Body) {
				if tracked.Call == nil {
					continue
				}
				if rulesutil.RowsMethodCalled(pass, fn.Body, tracked.Recv, "Close") {
					continue
				}
				if rulesutil.RowsPassedToCollector(pass, fn.Body, tracked.Recv) {
					continue
				}
				if rulesutil.RowsEscapes(pass, fn.Body, tracked.Recv) {
					continue // ownership transferred to the caller or a wrapper
				}
				pass.Report(analysis.Diagnosticf(rule, tracked.Call.Pos(),
					"rows from Query are never closed: an early return leaves the connection held; add defer rows.Close()"))
			}
		}
	}
}
