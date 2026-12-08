// Package sendbatchinloop implements the pgx-sendbatch-in-loop rule
// (off-by-default): SendBatch called inside a for loop — each iteration
// performs its own round trip and the batch amortization is lost; all
// queries should be queued into one pgx.Batch before a single
// SendBatch. pgx-exec-in-loop deliberately exempts such loops; this
// rule flags exactly that shape.
package sendbatchinloop

import (
	"go/ast"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-sendbatch-in-loop",
	Severity:     analysis.SeverityInfo,
	Phase:        analysis.Phase1,
	Doc:          "SendBatch called inside a for loop",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.SendBatch",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func upsertAll(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    for _, id := range ids {
        batch := &pgx.Batch{}
        batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
        br := pool.SendBatch(ctx, batch) // ← pgx-sendbatch-in-loop
        if err := br.Close(); err != nil {
            return err
        }
    }
    return nil
}`,
		Diag: "SendBatch inside a loop; queue all queries into one pgx.Batch and send once after the loop",
		Good: `func upsertAll(ctx context.Context, pool *pgxpool.Pool, ids []int) error {
    batch := &pgx.Batch{}
    for _, id := range ids {
        batch.Queue("UPDATE t SET x=1 WHERE id=$1", id)
    }
    return pool.SendBatch(ctx, batch).Close()
}`,
		FalsePositives: "not reported under the default configuration — the rule is off-by-default and must be enabled explicitly\n" +
			"not flagged when a single SendBatch runs once after the loop (queries are queued inside it)\n" +
			"not flagged when the receiver depends on the loop iteration (a per-shard batch)\n" +
			"batches of unbounded size or deliberate chunking are still reported (known false-positive class)",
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
// reports SendBatch calls inside loop bodies.
func run(pass *goa.Pass) {
	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		ast.Walk(&loopWalker{pass: pass}, file)
	}
}

// loopWalker carries the stack of enclosing loops.
type loopWalker struct {
	pass  *goa.Pass
	loops []ast.Node
}

func (w *loopWalker) Visit(n ast.Node) ast.Visitor {
	switch t := n.(type) {
	case *ast.ForStmt, *ast.RangeStmt:
		return w.enterLoop(n)
	case *ast.CallExpr:
		w.checkCall(t)
	}
	return w
}

// enterLoop pushes the loop onto the stack. The stack discipline of
// ast.Walk pops the loop when its subtree traversal ends.
func (w *loopWalker) enterLoop(loop ast.Node) ast.Visitor {
	return &loopWalker{
		pass:  w.pass,
		loops: append(w.loops[:len(w.loops):len(w.loops)], loop),
	}
}

// checkCall reports SendBatch calls on SQL-capable receivers inside a
// loop when the receiver is invariant across the iterations.
func (w *loopWalker) checkCall(call *ast.CallExpr) {
	if len(w.loops) == 0 {
		return
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "SendBatch" {
		return
	}
	recv := analysis.SelectorRecvType(w.pass, sel)
	if recv == nil || !isSendBatchCapable(recv) {
		return
	}
	if rulesutil.ReceiverDependsOnLoop(w.pass, sel.X, w.loops) {
		return
	}
	w.pass.Report(analysis.Diagnosticf(rule, call.Pos(),
		"SendBatch inside a loop; queue all queries into one pgx.Batch and send once after the loop"))
}

// isSendBatchCapable reports whether the type has a SendBatch method:
// *pgxpool.Pool, *pgx.Conn, *pgxpool.Conn, or the pgx.Tx interface.
func isSendBatchCapable(t types.Type) bool {
	return analysis.IsPgxPool(t) || analysis.IsPgxConn(t) ||
		analysis.IsPgxPoolConn(t) || rulesutil.IsPgxTxInterface(t)
}
