// Package placeholdercount implements the pgx-placeholder-count rule:
// the number of $n placeholders in the SQL differs from the number of
// call arguments. At P1 only literal SQL (and literal concatenation) is
// analyzed; SQL containing @name placeholders (pgx.NamedArgs) and
// non-analyzable SQL are silently skipped.
package placeholdercount

import (
	"go/ast"
	"go/types"
	"regexp"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-placeholder-count",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "the number of $n placeholders differs from the number of call arguments",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Query",
	Example: &analysis.RuleExample{
		Bad: `func byID(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "UPDATE users SET name=$1, email=$2 WHERE id=$3", "Ann", "ann@example.com") // ← pgx-placeholder-count
    return err
}`,
		Diag: "SQL contains 3 placeholders but the call passes 2 arguments",
		Good: `func byID(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "UPDATE users SET name=$1, email=$2 WHERE id=$3", "Ann", "ann@example.com", 1)
    return err
}`,
		FalsePositives: "not flagged when the SQL is not a constant string (dynamic concatenation, fmt.Sprintf, Squirrel) — silently skipped\n" +
			"not flagged when the SQL uses @name placeholders with pgx.NamedArgs or the call passes a QueryRewriter argument — pgx rewrites the SQL at execution time, so the count is not statically verifiable at P1\n" +
			"not flagged when repeated $n placeholders map to one argument (distinct placeholders are counted: `SELECT $1 + $1` with one argument)",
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

// placeholderRe matches $n placeholders ($1, $2, ...).
var placeholderRe = regexp.MustCompile(`\$([0-9]+)`)

// namedPlaceholderRe detects @name placeholders (pgx.NamedArgs).
var namedPlaceholderRe = regexp.MustCompile(`@[A-Za-z_][A-Za-z0-9_]*`)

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
				return true // non-analyzable: silent skip
			}
			if namedPlaceholderRe.MatchString(sql) {
				return true // @name placeholders: silent skip at P1
			}
			if hasRewriterArg(pass, call) {
				return true // pgx rewrites the query (NamedArgs, QueryRewriter): the final SQL is unknowable at P1
			}
			placeholders := countPlaceholders(sql)
			// Variadic arguments after ctx and sql.
			args := len(call.Args) - 2
			if placeholders != args {
				pass.Report(analysis.Diagnosticf(rule, call.Pos(),
					"SQL contains %d placeholders but the call passes %d arguments",
					placeholders, args))
			}
			return true
		})
	}
}

// hasRewriterArg reports whether any variadic argument implements the
// pgx QueryRewriter interface (pgx.NamedArgs and StructArgs do): the
// SQL is rewritten at execution time, so the placeholder count cannot
// be verified statically at P1.
func hasRewriterArg(pass *goa.Pass, call *ast.CallExpr) bool {
	if len(call.Args) < 3 {
		return false
	}
	for _, arg := range call.Args[2:] {
		t := pass.TypesInfo.TypeOf(arg)
		if t == nil {
			continue
		}
		if hasMethodNamed(t, "RewriteQuery") {
			return true
		}
	}
	return false
}

// hasMethodNamed reports whether the method set of t (or of *t, for
// addressable values) contains a method with the given name.
func hasMethodNamed(t types.Type, name string) bool {
	for _, mt := range []types.Type{t, types.NewPointer(t)} {
		ms := types.NewMethodSet(mt)
		for i := 0; i < ms.Len(); i++ {
			if ms.At(i).Obj().Name() == name {
				return true
			}
		}
	}
	return false
}

// countPlaceholders counts distinct $n placeholders in literal SQL,
// ignoring dollar-quoted sections ($$...$$) and comments (-- line,
// /* block */).
func countPlaceholders(sql string) int {
	cleaned := rulesutil.StripSQL(sql)
	seen := map[string]bool{}
	for _, m := range placeholderRe.FindAllStringSubmatch(cleaned, -1) {
		seen[m[1]] = true
	}
	return len(seen)
}
