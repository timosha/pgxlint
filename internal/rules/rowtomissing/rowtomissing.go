// Package rowtomissing implements the pgx-rowto-missing rule
// (off-by-default): a manual rows.Next/rows.Scan loop instead of
// pgx.CollectRows with a RowTo* collector.
package rowtomissing

import (
	"go/ast"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-rowto-missing",
	Severity:     analysis.SeverityInfo,
	Phase:        analysis.Phase1,
	Doc:          "a manual rows.Next/rows.Scan loop instead of pgx.CollectRows with a RowTo* collector",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5#CollectRows",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func users(ctx context.Context, pool *pgxpool.Pool) ([]User, error) {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    var users []User
    for rows.Next() { // ← pgx-rowto-missing
        var u User
        if err := rows.Scan(&u.ID, &u.Name); err != nil {
            return nil, err
        }
        users = append(users, u)
    }
    return users, rows.Err()
}`,
		Diag: "manual rows.Next/rows.Scan loop; consider pgx.CollectRows with a RowTo* collector",
		Good: `func users(ctx context.Context, pool *pgxpool.Pool) ([]User, error) {
    rows, err := pool.Query(ctx, "SELECT id, name FROM users")
    if err != nil {
        return nil, err
    }
    defer rows.Close()
    return pgx.CollectRows(rows, pgx.RowToStructByPos[User])
}`,
		FalsePositives: "not reported under the default configuration — the rule is off-by-default and must be enabled explicitly\nnot flagged when the loop condition is not a pgx rows.Next() call or the body does not call rows.Scan on the iterated rows (e.g. pgx.CollectRows is used)",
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
			loop, ok := n.(*ast.ForStmt)
			if !ok {
				return true
			}
			// Condition must be rows.Next().
			cond, ok := loop.Cond.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := cond.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "Next" {
				return true
			}
			if !isPgxRows(pass, sel.X) {
				return true
			}
			// Body must contain rows.Scan(...).
			if !bodyHasScan(loop.Body, scanTargetName(sel.X)) {
				return true
			}
			pass.Report(analysis.Diagnosticf(rule, loop.Pos(),
				"manual rows.Next/rows.Scan loop; consider pgx.CollectRows with a RowTo* collector"))
			return true
		})
	}
}

// isPgxRows reports whether the expression has type pgx.Rows.
func isPgxRows(pass *goa.Pass, expr ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(expr)
	return t != nil && analysis.IsPgxRows(t)
}

// scanTargetName extracts the variable name of the rows expression for
// the Scan lookup.
func scanTargetName(expr ast.Expr) string {
	if id, ok := expr.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// bodyHasScan reports whether the loop body calls <rowsName>.Scan.
func bodyHasScan(body *ast.BlockStmt, rowsName string) bool {
	if body == nil || rowsName == "" {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Scan" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == rowsName {
			found = true
		}
		return !found
	})
	return found
}
