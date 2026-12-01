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
	"strings"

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
			if recv == nil || !isSQLRunner(recv) {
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

// isSQLRunner reports whether the type is a concrete pgx type with
// Query/QueryRow/Exec methods (or the pgx.Tx interface).
func isSQLRunner(t types.Type) bool {
	if analysis.IsPgxPool(t) || analysis.IsPgxConn(t) || analysis.IsPgxPoolConn(t) {
		return true
	}
	if named, ok := t.(*types.Named); ok {
		if obj := named.Obj(); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == analysis.PathPgx && obj.Name() == "Tx" {
			return true
		}
	}
	return false
}

// countPlaceholders counts distinct $n placeholders in literal SQL,
// ignoring dollar-quoted sections ($$...$$) and comments (-- line,
// /* block */).
func countPlaceholders(sql string) int {
	cleaned := stripSQL(sql)
	seen := map[string]bool{}
	for _, m := range placeholderRe.FindAllStringSubmatch(cleaned, -1) {
		seen[m[1]] = true
	}
	return len(seen)
}

// stripSQL removes dollar-quoted sections, string literals, and comments
// from the SQL so placeholders inside them are not counted.
func stripSQL(sql string) string {
	var out []byte
	i := 0
	for i < len(sql) {
		rest := sql[i:]
		switch {
		case strings.HasPrefix(rest, "$$"):
			// Dollar-quoted section: skip until the closing $$.
			end := strings.Index(sql[i+2:], "$$")
			if end < 0 {
				return string(out) // unterminated: treat the rest as quoted
			}
			i += 2 + end + 2
		case strings.HasPrefix(rest, "'"):
			// Single-quoted string literal: skip until the closing '
			// (honoring '' escaping).
			j := i + 1
			closed := false
			for j < len(sql) {
				if sql[j] == '\'' {
					if j+1 < len(sql) && sql[j+1] == '\'' {
						j += 2 // escaped quote
						continue
					}
					closed = true
					break
				}
				j++
			}
			if !closed {
				return string(out) // unterminated: treat the rest as literal
			}
			i = j + 1
		case strings.HasPrefix(rest, "--"):
			// Line comment: skip until newline.
			end := strings.IndexByte(rest, '\n')
			if end < 0 {
				return string(out)
			}
			i += end + 1
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(sql[i+2:], "*/")
			if end < 0 {
				return string(out)
			}
			i += 2 + end + 2
		default:
			out = append(out, sql[i])
			i++
		}
	}
	return string(out)
}
