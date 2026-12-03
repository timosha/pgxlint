// Package conninservice implements the pgx-conn-in-service rule: a
// *pgx.Conn type declared (struct field, function parameter, return
// value) in a package outside the allowlist.
package conninservice

import (
	"go/ast"
	"go/types"
	"path"
	"strings"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-conn-in-service",
	Severity: analysis.SeverityMedium,
	Phase:    analysis.Phase1,
	Doc:      "a *pgx.Conn declared in a package outside the allowlist",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Conn",
	Example: &analysis.RuleExample{
		Bad: `type Service struct {
    conn *pgx.Conn // ← pgx-conn-in-service
}`,
		Diag: "field conn of type *pgx.Conn in a service package; pgx.Conn is intended for CLI tools and migrations (allowlist: cmd/..., */cmd/...)",
		Good: `type Service struct {
    pool *pgxpool.Pool
}`,
		FalsePositives: `not flagged when the package matches the conn-allowlist (default: cmd/..., */cmd/...); the allowlist is configurable
migration packages are a measured false-positive class on the calibration corpus: the default allowlist does not cover them yet; extending it is a documented follow-up`,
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
			run(pass, cfg)
			return nil, nil
		},
	}
}

func run(pass *goa.Pass, cfg *analysis.Config) {
	allow := cfg.ConnAllowlist
	if len(allow) == 0 {
		allow = analysis.DefaultConnAllowlist()
	}
	if allowed(path.Dir(pass.Pkg.Path()), pass.Pkg.Name(), allow) {
		return
	}

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		// Struct fields.
		ast.Inspect(file, func(n ast.Node) bool {
			st, ok := n.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range st.Fields.List {
				for _, name := range field.Names {
					if isPgxConnType(pass, field.Type) {
						pass.Report(analysis.Diagnosticf(rule, name.Pos(),
							"field %s of type *pgx.Conn in a service package; pgx.Conn is intended for CLI tools and migrations (allowlist: %s)",
							name.Name, strings.Join(allow, ", ")))
					}
				}
			}
			return true
		})

		for _, decl := range file.Decls {
			fd, ok := decl.(*ast.FuncDecl)
			if !ok {
				continue
			}
			// Parameters and results.
			if fd.Type.Params != nil {
				for _, field := range fd.Type.Params.List {
					reportField(pass, field, "parameter", allow)
				}
			}
			if fd.Type.Results != nil {
				for _, field := range fd.Type.Results.List {
					reportField(pass, field, "result", allow)
				}
			}
		}
	}
}

// reportField reports *pgx.Conn fields of function signatures.
func reportField(pass *goa.Pass, field *ast.Field, kind string, allow []string) {
	if !isPgxConnType(pass, field.Type) {
		return
	}
	if len(field.Names) == 0 {
		pass.Report(analysis.Diagnosticf(rule, field.Pos(),
			"anonymous %s of type *pgx.Conn in a service package (allowlist: %s)", kind, joinAllow(allow)))
		return
	}
	for _, name := range field.Names {
		pass.Report(analysis.Diagnosticf(rule, name.Pos(),
			"%s %s of type *pgx.Conn in a service package; pgx.Conn is intended for CLI tools and migrations (allowlist: %s)",
			kind, name.Name, joinAllow(allow)))
	}
}

func joinAllow(allow []string) string { return strings.Join(allow, ", ") }

// isPgxConnType reports whether the expression is a *pgx.Conn type.
func isPgxConnType(pass *goa.Pass, expr ast.Expr) bool {
	t := pass.TypesInfo.TypeOf(expr)
	if t == nil {
		return false
	}
	ptr, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := ptr.Elem().(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	return named.Obj().Pkg().Path() == analysis.PathPgx && named.Obj().Name() == "Conn"
}

// allowed reports whether the package matches the allowlist. A pattern
// ending in "/..." matches the directory subtree; a plain pattern matches
// the package path exactly.
func allowed(pkgDir, pkgName string, allow []string) bool {
	for _, pattern := range allow {
		if pattern == pkgDir {
			return true
		}
		if strings.HasSuffix(pattern, "/...") {
			base := strings.TrimSuffix(pattern, "/...")
			if pkgDir == base || strings.HasPrefix(pkgDir, base+"/") {
				return true
			}
		}
		if pattern == "cmd/..." && pkgName == "main" {
			return true
		}
	}
	return false
}
