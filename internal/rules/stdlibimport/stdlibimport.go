// Package stdlibimport implements the pgx-stdlib-import rule: a package
// calls sql.Open("pgx"/"pgx/v5", ...) without a blank import of
// github.com/jackc/pgx/v5/stdlib — a runtime "unknown driver" error.
package stdlibimport

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-stdlib-import",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "sql.Open(\"pgx\"/\"pgx/v5\") without a blank import of pgx/v5/stdlib",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5/stdlib",
	Example: &analysis.RuleExample{
		Bad: `import (
    "database/sql"
)

func openDB(dsn string) (*sql.DB, error) {
    return sql.Open("pgx", dsn) // ← pgx-stdlib-import
}`,
		Diag: `sql.Open("pgx") requires a blank import of github.com/jackc/pgx/v5/stdlib; the driver may be registered in another package`,
		Good: `import (
    "database/sql"

    _ "github.com/jackc/pgx/v5/stdlib"
)

func openDB(dsn string) (*sql.DB, error) {
    return sql.Open("pgx", dsn)
}`,
		FalsePositives: "not flagged when the package contains a blank import of github.com/jackc/pgx/v5/stdlib, or when the driver name is not \"pgx\"/\"pgx/v5\"\nknown limitation: the driver may be registered in another package (e.g. in main); registering stdlib centrally suppresses the report\ntest files are skipped under the default skip-tests configuration",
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

// pgxDriverNames lists the driver names stdlib registers in init().
var pgxDriverNames = map[string]bool{"pgx": true, "pgx/v5": true}

func run(pass *goa.Pass) {
	// The blank-import suppression is package-wide: a blank stdlib import
	// in any file of the package — including _test.go files — registers
	// the driver for the whole package.
	hasBlankStdlib := false
	for _, file := range pass.Files {
		for _, spec := range file.Imports {
			path := analysis.PkgOf(spec)
			if path == analysis.PathStdlib && spec.Name != nil && spec.Name.Name == "_" {
				hasBlankStdlib = true
			}
		}
	}
	if hasBlankStdlib {
		return
	}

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
			if !ok || sel.Sel.Name != "Open" {
				return true
			}
			// sql.Open
			pkgIdent, ok := sel.X.(*ast.Ident)
			if !ok {
				return true
			}
			obj := pass.TypesInfo.ObjectOf(pkgIdent)
			if obj == nil {
				return true
			}
			pkgName, ok := obj.(*types.PkgName)
			if !ok || pkgName.Imported().Path() != analysis.PathDatabase {
				return true
			}
			if len(call.Args) < 1 {
				return true
			}
			driver, ok := driverName(call.Args[0])
			if !ok || !pgxDriverNames[driver] {
				return true
			}
			pass.Report(analysis.Diagnosticf(rule, call.Pos(),
				"sql.Open(%q) requires a blank import of github.com/jackc/pgx/v5/stdlib; the driver may be registered in another package",
				driver))
			return true
		})
	}
}

// driverName resolves a constant string argument.
func driverName(expr ast.Expr) (string, bool) {
	lit, ok := expr.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	v, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return v, true
}
