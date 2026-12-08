// Package poolconnclose implements the pgx-pool-conn-close rule:
// Close() called on the underlying *pgx.Conn of a pooled connection
// (c.Conn().Close()) destroys the connection instead of returning it
// to the pool; Release() is the correct way to return it. After
// Hijack() the caller owns the connection and may close it.
package poolconnclose

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-pool-conn-close",
	Severity: analysis.SeverityLow,
	Phase:    analysis.Phase2,
	Doc:      "Close() on the underlying *pgx.Conn of a pooled connection",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5/pgxpool#Conn.Release",
	Example: &analysis.RuleExample{
		Bad: `func drop(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    conn.Conn().Close(ctx) // ← pgx-pool-conn-close
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}`,
		Diag: "Close() on the underlying conn of a pooled connection destroys it; use conn.Release() instead",
		Good: `func drop(ctx context.Context, pool *pgxpool.Pool) error {
    conn, err := pool.Acquire(ctx)
    if err != nil {
        return err
    }
    defer conn.Release()
    _, err = conn.Exec(ctx, "SELECT 1")
    return err
}`,
		FalsePositives: "not flagged when the connection is returned with conn.Release() instead of closing the underlying conn\n" +
			"not flagged after conn.Hijack() — the caller owns the returned *pgx.Conn and may close it\n" +
			"not flagged for *pgx.Conn values obtained from pgx.Connect/pgx.ConnectConfig — they are not pooled\n" +
			"cross-function flows are out of scope (per-package analysis)",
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
			for _, pos := range pooledConnCloses(pass, fn) {
				pass.Report(analysis.Diagnosticf(rule, pos,
					"Close() on the underlying conn of a pooled connection destroys it; use conn.Release() instead"))
			}
		}
	}
}

// pooledConnCloses reports the positions of Close calls on the
// underlying *pgx.Conn of pooled connections.
func pooledConnCloses(pass *goa.Pass, fn *ast.FuncDecl) []token.Pos {
	if fn.Body == nil {
		return nil
	}
	body := fn.Body

	// Values bound to the underlying conn of a pooled connection:
	// `pc := c.Conn()` marks "underlying"; `pc := c.Hijack()` marks
	// "hijacked" (the caller owns it and may close it).
	underlying := map[string]bool{}
	hijacked := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) == 0 {
			return true
		}
		id, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || id.Name == "_" {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "Conn":
			if t := analysis.SelectorRecvType(pass, sel); t != nil && analysis.IsPgxPoolConn(t) {
				underlying[id.Name] = true
			}
		case "Hijack":
			hijacked[id.Name] = true
		}
		return true
	})

	var out []token.Pos
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Close" {
			return true
		}
		pos := call.Pos()

		// Direct chain: `c.Conn().Close(...)`.
		if inner, ok := sel.X.(*ast.CallExpr); ok {
			if innerSel, ok := inner.Fun.(*ast.SelectorExpr); ok && innerSel.Sel.Name == "Conn" {
				if t := analysis.SelectorRecvType(pass, innerSel); t != nil && analysis.IsPgxPoolConn(t) {
					if !hijackBefore(pass, body, innerSel, pos) {
						out = append(out, pos)
					}
				}
			}
			return true
		}

		// Rename: `pc := c.Conn(); pc.Close(...)`.
		if id, ok := sel.X.(*ast.Ident); ok && underlying[id.Name] && !hijacked[id.Name] {
			if t := pass.TypesInfo.TypeOf(id); t != nil && isPgxConnPointer(t) {
				out = append(out, pos)
			}
		}
		return true
	})
	return out
}

// hijackBefore reports whether the pooled connection behind the
// .Conn() selector was hijacked before the given position.
func hijackBefore(pass *goa.Pass, body *ast.BlockStmt, connSel *ast.SelectorExpr, pos token.Pos) bool {
	recv, ok := connSel.X.(*ast.Ident)
	if !ok || recv.Name == "_" {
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
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == recv.Name && call.Pos() < pos {
			found = true
		}
		return true
	})
	return found
}

// isPgxConnPointer reports whether the type is *pgx.Conn.
func isPgxConnPointer(t types.Type) bool {
	return analysis.IsPgxConn(t)
}
