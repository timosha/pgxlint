// Package execinloop implements the pgx-exec-in-loop rule: Exec/Query/
// QueryRow called inside a for loop on a loop-invariant pgx receiver
// without Batch/CopyFrom in the same block; retry loops with backoff and
// loop-varying receivers (cross-shard fan-out) are exempt.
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
	Doc:      "Exec/Query/QueryRow inside a for loop on a loop-invariant pgx receiver without Batch/CopyFrom",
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
the exemption is per loop body: an enclosing loop's Batch/retry exemption does not extend to a nested loop whose own body has neither
not flagged when the receiver depends on the loop iteration — manual cross-shard fan-out: a range-value receiver (shard.Query), a range-key index (r.shards[k].Query), a body alias from a loop variable (shard := r.shards[i]), or a container assigned inside the loop (pools[k] = ...); loop-invariant body aliases (shard := r.shards[shardID] with shardID declared before the loop) are still reported
loop dependence is name-based: a receiver produced by calling a closure that captures the loop variable is not recognized, and a name shadowed inside the loop is treated as the outer binding (known limitations)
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

// run walks each file once, tracking the stack of enclosing loops, and
// reports Exec/Query/QueryRow calls on loop-invariant pgx receivers.
func run(pass *goa.Pass) {
	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		ast.Walk(&loopWalker{pass: pass}, file)
	}
}

// loopWalker carries the stack of enclosing loops and the exemptions
// (Batch/CopyFrom usage, retry backoff) aggregated from those loops.
type loopWalker struct {
	pass        *goa.Pass
	loops       []ast.Node
	exemptBatch bool
	exemptRetry bool
}

func (w *loopWalker) Visit(n ast.Node) ast.Visitor {
	switch l := n.(type) {
	case *ast.ForStmt:
		return w.enterLoop(l)
	case *ast.RangeStmt:
		return w.enterLoop(l)
	case *ast.CallExpr:
		w.checkCall(l)
	}
	return w
}

// enterLoop pushes the loop onto the stack and returns a child walker.
// Exemptions are per loop body — the spec scopes them to Batch/CopyFrom
// or retry backoff "in the same block"; an enclosing loop's exemption
// does not extend to nested loops.
func (w *loopWalker) enterLoop(loop ast.Node) ast.Visitor {
	body := rulesutil.LoopBody(loop)
	return &loopWalker{
		pass:        w.pass,
		loops:       append(w.loops[:len(w.loops):len(w.loops)], loop),
		exemptBatch: hasBatchOrCopyFrom(w.pass, body),
		exemptRetry: hasRetryBackoff(w.pass, body),
	}
}

// checkCall reports Exec/Query/QueryRow calls on pgx types when the
// receiver is invariant across the iterations of every enclosing loop.
func (w *loopWalker) checkCall(call *ast.CallExpr) {
	if len(w.loops) == 0 {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	switch sel.Sel.Name {
	case "Exec", "Query", "QueryRow":
	default:
		return
	}
	recv := analysis.SelectorRecvType(w.pass, sel)
	if recv == nil {
		return
	}
	if !isExecCapable(recv) {
		return
	}
	if w.exemptBatch || w.exemptRetry {
		return
	}
	if rulesutil.ReceiverDependsOnLoop(w.pass, sel.X, w.loops) {
		return
	}
	w.pass.Report(analysis.Diagnosticf(rule, call.Pos(),
		"%s inside a loop; use pgx.Batch or CopyFrom for bulk operations", sel.Sel.Name))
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

// isExecCapable reports whether the type is a pgx type with
// Exec/Query methods (*pgxpool.Pool, *pgx.Conn, *pgxpool.Conn, pgx.Tx).
func isExecCapable(t types.Type) bool {
	return analysis.IsPgxPool(t) || analysis.IsPgxConn(t) || analysis.IsPgxPoolConn(t) || rulesutil.IsPgxTxInterface(t)
}
