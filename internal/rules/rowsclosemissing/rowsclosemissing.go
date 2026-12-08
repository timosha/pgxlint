// Package rowsclosemissing implements the pgx-rows-close-missing rule: a
// pgx.Rows value obtained from a call (Conn/Pool/Tx Query or
// BatchResults.Query) must be closed by its owner, otherwise an early
// return leaks the connection until GC. The owner is the function that
// obtained the rows, or the function that received them as a pgx.Rows
// parameter. defer rows.Close() and the pgx collector helpers (AppendRows,
// CollectRows, CollectOneRow, CollectExactlyOneRow, ForEachRow) count as
// closed. A rows value whose close duty leaves the function — returned to
// the caller, stored into a composite value or a field, sent over a
// channel, or passed as an argument to a helper call — is not reported,
// consistent with rulesutil.UnclosedResources (batches) and the
// calibration decision. The rule does not try to prove loop exhaustion
// (design decision D2).
package rowsclosemissing

import (
	"go/ast"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-rows-close-missing",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "a pgx.Rows value obtained from a Query call or received as a parameter is never closed in its function",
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
		FalsePositives: "not flagged when rows.Close() is called in the function, via defer or explicitly\nnot flagged when rows is consumed by a pgx collector (pgx.CollectRows, pgx.CollectOneRow, pgx.CollectExactlyOneRow, pgx.ForEachRow, pgx.AppendRows)\nnot flagged when the close duty is transferred: rows is returned to the caller, stored into a composite value or struct field, sent over a channel, or passed as an argument to a helper call — the callee owns closing it\na function that receives a pgx.Rows parameter and never closes it (no Close, collector, or re-escape) is reported",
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
				if rowsClosedOrTransferred(pass, fn.Body, tracked.Recv) {
					continue
				}
				pass.Report(analysis.Diagnosticf(rule, tracked.Call.Pos(),
					"rows from Query are never closed: an early return leaves the connection held; add defer rows.Close()"))
			}
			for _, tracked := range rulesutil.RowsParams(pass, fn) {
				if rowsClosedOrTransferred(pass, fn.Body, tracked.Recv) {
					continue
				}
				pass.Report(analysis.Diagnosticf(rule, fn.Name.Pos(),
					"a pgx.Rows parameter is never closed: the function receiving rows owns closing it; add defer rows.Close()"))
			}
		}
	}
}

// rowsClosedOrTransferred reports whether the rows value is closed in the
// body or its close duty has left the function: a collector consumed it,
// or it escaped via return/store/channel/argument pass.
func rowsClosedOrTransferred(pass *goa.Pass, body *ast.BlockStmt, recv ast.Expr) bool {
	if rulesutil.RowsMethodCalled(pass, body, recv, "Close") {
		return true
	}
	if rulesutil.RowsPassedToCollector(pass, body, recv) {
		return true
	}
	return rulesutil.RowsEscapes(pass, body, recv)
}
