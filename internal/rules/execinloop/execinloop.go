// Package execinloop implements the pgx-exec-in-loop rule: Exec/Query
// called inside a for loop over a collection without Batch/CopyFrom in
// the same block; retry loops with backoff are exempt.
package execinloop

import (
	"go/ast"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-exec-in-loop",
	Severity: analysis.SeverityMedium,
	Phase:    analysis.Phase1,
	Doc:      "Exec/Query inside a for loop over a collection without Batch/CopyFrom",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Batch",
	Example: &analysis.RuleExample{
		Bad: `func execInRange(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    for _, id := range ids {
        _, _ = pool.Exec(ctx, "UPDATE t SET x=1 WHERE id=$1", id) // ← pgx-exec-in-loop
    }
    return nil
}`,
		Diag: "Exec inside a loop; use pgx.Batch or CopyFrom for bulk operations",
		Good: `func execInRange(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    batch := &pgx.Batch{}
    for _, id := range ids {
        batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
    }
    return pool.SendBatch(ctx, batch).Close()
}`,
		FalsePositives: `not flagged when the loop body uses pgx.Batch or CopyFrom (Queue/SendBatch) for the bulk operation
not flagged when the loop is a retry loop: a time.Sleep or a backoff-library call (e.g. Backoff/Retry) between attempts exempts it
migration packages are a measured false-positive class on the calibration corpus: deliberate row-by-row statements in migrations are reported`,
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
			checkLoop(pass, loop.Body)
			return true
		})
		ast.Inspect(file, func(n ast.Node) bool {
			loop, ok := n.(*ast.RangeStmt)
			if !ok {
				return true
			}
			checkLoop(pass, loop.Body)
			return true
		})
	}
}

// checkLoop reports Exec/Query calls inside the loop body when the body
// has no Batch/CopyFrom usage and no retry backoff (time.Sleep or a
// backoff call between attempts).
func checkLoop(pass *goa.Pass, body *ast.BlockStmt) {
	if body == nil {
		return
	}
	if hasRetryBackoff(pass, body) {
		return
	}
	if hasBatchOrCopyFrom(pass, body) {
		return
	}
	reportExecQuery(pass, body)
}

// hasRetryBackoff reports whether the loop body contains a time.Sleep
// call or a backoff-library call (the retry exemption).
func hasRetryBackoff(pass *goa.Pass, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			switch sel.Sel.Name {
			case "Sleep":
				// time.Sleep
				if pkgIdent, ok := sel.X.(*ast.Ident); ok {
					if obj := pass.TypesInfo.ObjectOf(pkgIdent); obj != nil {
						if pkgName, ok := obj.(*types.PkgName); ok && pkgName.Imported().Path() == "time" {
							found = true
						}
					}
				}
			case "Backoff", "Retry", "ForAttempt", "NextBackOff":
				found = true
			}
		}
		return !found
	})
	return found
}

// hasBatchOrCopyFrom reports whether the body uses Batch or CopyFrom.
func hasBatchOrCopyFrom(pass *goa.Pass, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
			switch sel.Sel.Name {
			case "SendBatch", "CopyFrom", "Queue":
				found = true
			}
		}
		return !found
	})
	return found
}

// reportExecQuery reports Exec/Query calls on pgx types in the body.
func reportExecQuery(pass *goa.Pass, body *ast.BlockStmt) {
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "Exec", "Query", "QueryRow":
		default:
			return true
		}
		recv := analysis.SelectorRecvType(pass, sel)
		if recv == nil {
			return true
		}
		if !isExecCapable(recv) {
			return true
		}
		pass.Report(analysis.Diagnosticf(rule, call.Pos(),
			"%s inside a loop; use pgx.Batch or CopyFrom for bulk operations", sel.Sel.Name))
		return true
	})
}

// isExecCapable reports whether the type is a concrete pgx type with
// Exec/Query methods (*pgxpool.Pool, *pgx.Conn, *pgxpool.Conn).
func isExecCapable(t types.Type) bool {
	return analysis.IsPgxPool(t) || analysis.IsPgxConn(t) || analysis.IsPgxPoolConn(t)
}
