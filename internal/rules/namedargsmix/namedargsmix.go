// Package namedargsmix implements the pgx-namedargs-mix rule: the SQL of
// a pgx query call must not mix positional $n placeholders with named
// @name placeholders (pgx.NamedArgs), because pgx rewrites @name to $n
// and the two forms cannot be combined in one query. At P1 only constant
// SQL (a literal or a concatenation of literals) is analyzed;
// placeholders inside string literals, comments, and dollar-quoted
// sections are ignored, and non-constant SQL is silently skipped.
package namedargsmix

import (
	"go/ast"
	"regexp"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-namedargs-mix",
	Severity: analysis.SeverityMedium,
	Phase:    analysis.Phase1,
	Doc:      "constant SQL mixes positional $n and named @name placeholders (pgx.NamedArgs)",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#NamedArgs",
	Example: &analysis.RuleExample{
		Bad: `func query(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Query(ctx, "select * from t where a = $1 and b = @b", pgx.NamedArgs{"b": 2}, 1) // ← pgx-namedargs-mix
    return err
}`,
		Diag: "the query mixes positional $n placeholders with named @name placeholders: pgx.NamedArgs rewrites @name to $n and cannot be combined with positional arguments",
		Good: `func query(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Query(ctx, "select * from t where a = @a and b = @b", pgx.NamedArgs{"a": 1, "b": 2})
    return err
}`,
		FalsePositives: "not flagged when the SQL contains only positional $n or only named @name placeholders\n" +
			"not flagged when the @ sign appears inside a string literal, quoted identifier, comment, or dollar-quoted section of the SQL\n" +
			"not flagged when the SQL is not a compile-time string constant (a variable, fmt.Sprintf) — non-constant SQL is silently skipped",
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

// positionalRe matches positional $n placeholders ($1, $2, ...).
var positionalRe = regexp.MustCompile(`\$[0-9]+`)

// namedRe matches named @name placeholders (pgx.NamedArgs).
var namedRe = regexp.MustCompile(`@[A-Za-z_][A-Za-z0-9_]*`)

func run(pass *goa.Pass) {
	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch sel.Sel.Name {
			case "Query", "QueryRow", "Exec":
			default:
				return true
			}
			recv := analysis.SelectorRecvType(pass, sel)
			if recv == nil || !rulesutil.IsSQLRunner(recv) {
				return true
			}
			// The SQL is the second argument (ctx first).
			if len(call.Args) < 2 {
				return true
			}
			sql, ok := analysis.StringLitValue(call.Args[1])
			if !ok {
				return true // non-constant SQL: silent skip
			}
			cleaned := rulesutil.StripSQL(sql)
			if positionalRe.MatchString(cleaned) && namedRe.MatchString(cleaned) {
				pass.Report(analysis.Diagnosticf(rule, call.Args[1].Pos(),
					"the query mixes positional $n placeholders with named @name placeholders: "+
						"pgx.NamedArgs rewrites @name to $n and cannot be combined with positional arguments"))
			}
			return true
		})
	}
}
