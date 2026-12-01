// Package v4import implements the pgx-v4-import rule: a single package
// imports both pgx/v4 and pgx/v5 (per-package analysis).
package v4import

import (
	"go/ast"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-v4-import",
	Severity: analysis.SeverityMedium,
	Phase:    analysis.Phase1,
	Doc:      "a single package imports both pgx/v4 and pgx/v5",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5",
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
	hasV4 := false
	hasV5 := false
	var v5Spec *ast.ImportSpec

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, spec := range file.Imports {
			path := analysis.PkgOf(spec)
			if analysis.IsPgxV4Import(path) {
				hasV4 = true
			}
			if analysis.IsPgxV5Import(path) {
				hasV5 = true
				if v5Spec == nil {
					v5Spec = spec
				}
			}
		}
	}

	if hasV4 && hasV5 && v5Spec != nil {
		pass.Report(analysis.Diagnosticf(rule, v5Spec.Pos(),
			"package imports both pgx/v4 and pgx/v5; use a single major version"))
	}
}
