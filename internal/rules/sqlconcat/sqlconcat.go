// Package sqlconcat implements the pgx-sql-concat rule
// (off-by-default): the SQL argument of a pgx query method call is
// built with fmt.Sprintf or + string concatenation involving a
// non-constant operand — a SQL-injection risk. Only base strings
// containing an SQL keyword are flagged; constant expressions are
// skipped, and pgx.Identifier.Sanitize() results count as trusted.
package sqlconcat

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"strings"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var sqlKeyword = regexp.MustCompile(`(?i)\b(select|insert|update|delete|with)\b`)

var rule = &analysis.Rule{
	ID:           "pgx-sql-concat",
	Severity:     analysis.SeverityMedium,
	Phase:        analysis.Phase1,
	Doc:          "SQL argument built with fmt.Sprintf or string concatenation",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Query",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func userByName(ctx context.Context, pool *pgxpool.Pool, name string) error {
    _, err := pool.Query(ctx, fmt.Sprintf("SELECT * FROM users WHERE name = '%s'", name)) // ← pgx-sql-concat
    return err
}`,
		Diag: "SQL built with fmt.Sprintf or string concatenation; use query parameters ($1, $2) instead of interpolation",
		Good: `func userByName(ctx context.Context, pool *pgxpool.Pool, name string) error {
    _, err := pool.Query(ctx, "SELECT * FROM users WHERE name = $1", name)
    return err
}`,
		FalsePositives: "not reported under the default configuration — the rule is off-by-default and must be enabled explicitly\n" +
			"not flagged when the SQL argument is a compile-time constant\n" +
			"not flagged when the base string contains no SQL keyword (log messages and similar)\n" +
			"not flagged when the dynamic fragments are pgx.Identifier.Sanitize() results or variables assigned from them in the same function (the trust is flow-insensitive: a later unsanitized reassignment of the same identifier is not seen)\n" +
			"SQL built with strings.Builder, strings.Join, or query builders (Squirrel) is not detected (known limitation)",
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
			if fn.Body == nil {
				continue
			}
			trusted := trustedIdents(pass, fn.Body)
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				checkCall(pass, call, trusted)
				return true
			})
		}
	}
}

// trustedIdents collects identifiers bound to pgx.Identifier.Sanitize()
// results in the function — directly, or via a rename resolved to a
// fixpoint. These are the wire-safe dynamic fragments the rule trusts
// (the measured teleport pgbk pattern:
// `tableName = pgx.Identifier{tableName}.Sanitize()`).
func trustedIdents(pass *goa.Pass, body *ast.BlockStmt) map[string]bool {
	trusted := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Rhs) != 1 {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok || !isSanitizeCall(pass, call) {
			return true
		}
		for _, lhs := range assign.Lhs {
			if id, ok := lhs.(*ast.Ident); ok && id.Name != "_" {
				trusted[id.Name] = true
			}
		}
		return true
	})
	for changed := true; changed; {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 || len(assign.Lhs) != 1 {
				return true
			}
			src, ok := assign.Rhs[0].(*ast.Ident)
			if !ok || !trusted[src.Name] {
				return true
			}
			if id, ok := assign.Lhs[0].(*ast.Ident); ok && id.Name != "_" && !trusted[id.Name] {
				trusted[id.Name] = true
				changed = true
			}
			return true
		})
	}
	return trusted
}

// checkCall inspects the SQL argument of a pgx query method call: the
// SQL is the second argument of Exec/Query/QueryRow (after ctx) and the
// first argument of Batch.Queue.
func checkCall(pass *goa.Pass, call *ast.CallExpr, trusted map[string]bool) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return
	}
	recv := analysis.SelectorRecvType(pass, sel)
	if recv == nil {
		return
	}
	sqlIdx := -1
	switch sel.Sel.Name {
	case "Exec", "Query", "QueryRow":
		if isSQLRunner(recv) {
			sqlIdx = 1
		}
	case "Queue":
		if isPgxBatch(recv) {
			sqlIdx = 0
		}
	}
	if sqlIdx < 0 || len(call.Args) <= sqlIdx {
		return
	}
	if !dynamicSQL(pass, call.Args[sqlIdx], trusted) {
		return
	}
	pass.Report(analysis.Diagnosticf(rule, call.Pos(),
		"SQL built with fmt.Sprintf or string concatenation; use query parameters ($1, $2) instead of interpolation"))
}

// dynamicSQL reports whether the expression is fmt.Sprintf or a +
// concatenation with a non-constant, untrusted operand and an SQL
// keyword in the constant parts.
func dynamicSQL(pass *goa.Pass, expr ast.Expr, trusted map[string]bool) bool {
	if call, ok := expr.(*ast.CallExpr); ok {
		if isSprintf(pass, call) {
			if len(call.Args) == 0 {
				return false
			}
			format := constString(pass, call.Args[0])
			if format == "" {
				return false
			}
			if !sqlKeyword.MatchString(format) {
				return false
			}
			for _, arg := range call.Args[1:] {
				if !isConstant(pass, arg) && !isTrustedExpr(arg, trusted) {
					return true
				}
			}
			return false
		}
		// A Sanitize() call alone is trusted.
		return false
	}
	if bin, ok := expr.(*ast.BinaryExpr); ok && bin.Op == token.ADD {
		var constParts strings.Builder
		untrusted := false
		var walk func(e ast.Expr)
		walk = func(e ast.Expr) {
			if b, ok := e.(*ast.BinaryExpr); ok && b.Op == token.ADD {
				walk(b.X)
				walk(b.Y)
				return
			}
			if s := constString(pass, e); s != "" {
				constParts.WriteString(s)
				return
			}
			if isConstant(pass, e) {
				return
			}
			if !isSanitizeCall(pass, e) && !isTrustedExpr(e, trusted) {
				untrusted = true
			}
		}
		walk(bin)
		return untrusted && sqlKeyword.MatchString(constParts.String())
	}
	// A plain non-constant variable: the keyword cannot be seen — skip.
	return false
}

// isTrustedExpr reports whether the expression is an identifier bound
// to a pgx.Identifier.Sanitize() result in the same function.
func isTrustedExpr(expr ast.Expr, trusted map[string]bool) bool {
	id, ok := expr.(*ast.Ident)
	return ok && trusted[id.Name]
}

// constString returns the constant string value of the expression, or
// "" when it is not a string constant.
func constString(pass *goa.Pass, expr ast.Expr) string {
	tv, ok := pass.TypesInfo.Types[expr]
	if !ok || tv.Value == nil || tv.Value.Kind() != constant.String {
		return ""
	}
	return constant.StringVal(tv.Value)
}

// isConstant reports whether the expression has a compile-time constant
// value.
func isConstant(pass *goa.Pass, expr ast.Expr) bool {
	tv, ok := pass.TypesInfo.Types[expr]
	return ok && tv.Value != nil
}

// isSprintf reports whether the call is fmt.Sprintf.
func isSprintf(pass *goa.Pass, call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Sprintf" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	obj, ok := pass.TypesInfo.ObjectOf(id).(*types.PkgName)
	return ok && obj.Imported().Path() == "fmt"
}

// isSanitizeCall reports whether the expression is a
// pgx.Identifier.Sanitize() call result (a trusted dynamic fragment).
func isSanitizeCall(pass *goa.Pass, expr ast.Expr) bool {
	call, ok := expr.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Sanitize" {
		return false
	}
	t := analysis.SelectorRecvType(pass, sel)
	if t == nil {
		return false
	}
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == analysis.PathPgx && obj.Name() == "Identifier"
}

// isSQLRunner reports whether the type is a concrete pgx type with
// query methods or the pgx.Tx interface.
func isSQLRunner(t types.Type) bool {
	return analysis.IsPgxPool(t) || analysis.IsPgxConn(t) ||
		analysis.IsPgxPoolConn(t) || rulesutil.IsPgxTxInterface(t)
}

// isPgxBatch reports whether the type is *pgx.Batch (the SQL of a batch
// lives in its Queue calls).
func isPgxBatch(t types.Type) bool {
	pointer, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := pointer.Elem().(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == analysis.PathPgx && obj.Name() == "Batch"
}
