// Package missingrollback implements the pgx-missing-rollback rule (P1
// heuristic): a transaction opened with Begin has no deferred Rollback —
// either no Rollback at all, or Rollback only in a branch without defer.
package missingrollback

import (
	"go/ast"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-missing-rollback",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "no defer tx.Rollback: no Rollback at all, or Rollback only in a branch without defer",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Tx.Rollback",
	Example: &analysis.RuleExample{
		Bad: `func doWork(ctx context.Context, conn *pgx.Conn) error {
    tx, err := conn.Begin(ctx) // ← pgx-missing-rollback
    if err != nil {
        return err
    }
    return tx.Commit(ctx)
}`,
		Diag: "transaction from Begin has no deferred Rollback; a panic or early return leaks the connection",
		Good: `func doWork(ctx context.Context, conn *pgx.Conn) error {
    tx, err := conn.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    return tx.Commit(ctx)
}`,
		FalsePositives: "not flagged when the transaction value is returned from the function (a tx factory) or when it is opened via pgx.BeginFunc / pgx.BeginTxFunc\n" +
			"not flagged when a deferred tx.Rollback(ctx) is present; with the P2 phase active, Rollback reachable on every path also suppresses the report\n" +
			"not flagged in _test.go files (skipped by the default skip-tests configuration)",
	},
}

func init() {
	rule.NewAnalyzer = func(cfg *analysis.Config) *goa.Analyzer {
		// The P2 phase refines the rule with exact reachability; when the
		// P2 phase is active the SSA-based analyzer runs, otherwise the
		// P1 heuristic does (identical analyzer name: the phase picks the
		// engine, not the rule identity).
		if cfg.PhaseEnabled(analysis.Phase2) {
			return newAnalyzerP2(cfg)
		}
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

// checkFunc reports transactions from Begin without a deferred Rollback:
// either no Rollback at all, or Rollback only in a branch without defer.
func checkFunc(pass *goa.Pass, fn *ast.FuncDecl) {
	body := fn.Body

	// BeginFunc/BeginTxFunc transactions are managed by pgx: never flagged.
	if rulesutil.UsesBeginFunc(pass, body) {
		return
	}

	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) == 0 {
		return
	}

	returned := rulesutil.ReturnedIdents(body)

	for _, tx := range txs {
		if returned[tx.Ident.Name] {
			continue // tx factory: not flagged
		}
		if rulesutil.DeferredRollback(body, tx.Ident.Name) {
			continue
		}
		if !hasAnyRollback(body, tx.Ident.Name) {
			pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
				"transaction from Begin has no deferred Rollback; a panic or early return leaks the connection"))
			continue
		}
		// Rollback present but never deferred: a panic unwinds without
		// rolling back and leaks the connection.
		pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
			"Rollback is called only in a branch without defer; a panic leaks the connection — use defer tx.Rollback(ctx)"))
	}
}

// hasAnyRollback reports whether the body contains any Rollback call on
// the named tx (deferred or not).
func hasAnyRollback(body *ast.BlockStmt, txName string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if rulesutil.IsRollbackOn(call, txName) {
			found = true
		}
		return true
	})
	return found
}
