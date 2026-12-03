// Package rollbacknodefer implements the pgx-rollback-no-defer rule:
// Rollback is called only inside a branch without defer — the connection
// leaks on panic.
package rollbacknodefer

import (
	"go/ast"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-rollback-no-defer",
	Severity: analysis.SeverityInfo,
	Phase:    analysis.Phase1,
	Doc:      "Rollback called only in a branch without defer; the connection leaks on panic",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Tx.Rollback",
	Example: &analysis.RuleExample{
		Bad: `func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx) // ← pgx-rollback-no-defer
    if err != nil {
        return err
    }
    if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
        _ = tx.Rollback(ctx)
        return err
    }
    return tx.Commit(ctx)
}`,
		Diag: "Rollback is called only in a branch without defer; a panic leaks the connection — use defer tx.Rollback(ctx)",
		Good: `func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer tx.Rollback(ctx)
    if _, err := tx.Exec(ctx, "SELECT 1"); err != nil {
        return err
    }
    return tx.Commit(ctx)
}`,
		FalsePositives: "not flagged when the transaction is opened via pgx.BeginFunc/pgx.BeginTxFunc (pgx manages the rollback)\nnot flagged when a deferred tx.Rollback(ctx) is present\nnot flagged when the transaction value is returned from the function (a tx factory)",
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

// checkFunc reports a Rollback that appears in the function but never in
// a defer statement.
func checkFunc(pass *goa.Pass, fn *ast.FuncDecl) {
	body := fn.Body

	// BeginFunc/BeginTxFunc transactions are managed by pgx: not flagged.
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
			continue // deferred Rollback present: compliant
		}
		if !hasAnyRollback(body, tx.Ident.Name) {
			continue // no Rollback at all: pgx-missing-rollback domain
		}
		pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
			"Rollback is called only in a branch without defer; a panic leaks the connection — use defer tx.Rollback(ctx)"))
	}
}

// hasAnyRollback reports whether the body contains any Rollback call on
// the named tx.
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
