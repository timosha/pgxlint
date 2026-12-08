// Package waitfornotificationhold implements the
// pgx-waitfornotification-hold rule (off-by-default):
// WaitForNotification called on a connection obtained from
// pgxpool.Pool.Acquire(): a LISTEN/notify subscription holds the pooled
// connection for an unbounded time and starves the pool. A dedicated
// connection (pgx.Connect) or a Hijacked one is not flagged.
package waitfornotificationhold

import (
	"go/ast"
	"go/token"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-waitfornotification-hold",
	Severity:     analysis.SeverityMedium,
	Phase:        analysis.Phase2,
	Doc:          "WaitForNotification on a pooled connection holds it indefinitely",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.WaitForNotification",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func subscribe(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx) // ← pgx-waitfornotification-hold
    if err != nil {
        return err
    }
    defer conn.Release()
    _, err = conn.WaitForNotification(ctx)
    return err
}`,
		Diag: "WaitForNotification holds a pooled connection indefinitely; use a dedicated connection (pgx.Connect or Hijack)",
		Good: `func subscribe(ctx context.Context, dsn string) error {
    conn, err := pgx.Connect(ctx, dsn)
    if err != nil {
        return err
    }
    defer conn.Close(ctx)
    _, err = conn.WaitForNotification(ctx)
    return err
}`,
		FalsePositives: "not reported under the default configuration — the rule is off-by-default and must be enabled explicitly\n" +
			"not flagged for *pgx.Conn values from pgx.Connect/pgx.ConnectConfig — they are not pooled\n" +
			"not flagged after conn.Hijack() — the caller owns the connection\n" +
			"short-lived waits on a pooled connection are still reported (known false-positive class)",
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
			for _, pos := range pooledConnWaits(pass, fn) {
				pass.Report(analysis.Diagnosticf(rule, pos,
					"WaitForNotification holds a pooled connection indefinitely; use a dedicated connection (pgx.Connect or Hijack)"))
			}
		}
	}
}

// pooledConnWaits reports the positions of WaitForNotification calls
// whose receiver is a *pgxpool.Conn value.
func pooledConnWaits(pass *goa.Pass, fn *ast.FuncDecl) []token.Pos {
	if fn.Body == nil {
		return nil
	}
	body := fn.Body

	var out []token.Pos
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "WaitForNotification" {
			return true
		}
		t := analysis.SelectorRecvType(pass, sel)
		if t == nil || !analysis.IsPgxPoolConn(t) {
			return true
		}
		if recv, ok := sel.X.(*ast.Ident); ok && hijackBefore(body, recv.Name, call.Pos()) {
			return true
		}
		out = append(out, call.Pos())
		return true
	})
	return out
}

// hijackBefore reports whether the connection was hijacked before the
// given position (the caller owns it afterwards).
func hijackBefore(body *ast.BlockStmt, connName string, pos token.Pos) bool {
	if connName == "_" {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Hijack" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == connName && call.Pos() < pos {
			found = true
		}
		return true
	})
	return found
}
