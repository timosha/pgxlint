// Package batchclose implements the pgx-batch-close rule: a
// pgx.BatchResults value obtained from SendBatch is not closed with
// Close() on every path before the end of its lifetime. sqlclosecheck
// tracks Rows/Stmt/NamedStmt only (verified against v0.6.0) —
// BatchResults is the pgxlint domain (golangci-lint #4618).
package batchclose

import (
	"go/ast"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	"github.com/timosha/pgxlint/internal/ssainfra"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-batch-close",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase2,
	Doc:      "a pgx.BatchResults value from SendBatch is not closed on some path",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#BatchResults.Close",
}

func init() {
	rule.NewAnalyzer = func(cfg *analysis.Config) *goa.Analyzer {
		return newAnalyzer(cfg)
	}
	analysis.RegisterRule(rule)
}

func newAnalyzer(cfg *analysis.Config) *goa.Analyzer {
	return &goa.Analyzer{
		Name:     rulesutil.AnalyzerName(rule.ID),
		Doc:      rule.Doc,
		Requires: []*goa.Analyzer{ssainfra.Analyzer},
		Run: func(pass *goa.Pass) (interface{}, error) {
			run(pass)
			return nil, nil
		},
	}
}

// collectSendBatch matches `br := <pgx recv>.SendBatch(ctx, b)` where
// the declared type of br is pgx.BatchResults.
func collectSendBatch(pass *goa.Pass, body *ast.BlockStmt) []rulesutil.ResourceDecl {
	return rulesutil.CollectMethodAssignments("SendBatch", isSendBatchCapable, analysis.IsPgxBatchResults)(pass, body)
}

// isSendBatchCapable reports whether the type is a concrete pgx type
// with a SendBatch method (*pgxpool.Pool, *pgx.Conn, *pgxpool.Conn) or
// the pgx.Tx interface.
func isSendBatchCapable(t types.Type) bool {
	return analysis.IsPgxPool(t) || analysis.IsPgxConn(t) || analysis.IsPgxPoolConn(t) || rulesutil.IsPgxTxInterface(t)
}

func run(pass *goa.Pass) {
	pkg := ssainfra.Pkg(pass)

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		funcDecls := rulesutil.SamePackageFuncDecls(pass, file)
		for _, fn := range rulesutil.FindFuncDecls(file) {
			for _, pos := range rulesutil.UnclosedResources(pass, pkg, fn, funcDecls, collectSendBatch, "Close") {
				pass.Report(analysis.Diagnosticf(rule, pos,
					"BatchResults from SendBatch is not closed on every path; call Close() or use defer br.Close()"))
			}
		}
	}
}
