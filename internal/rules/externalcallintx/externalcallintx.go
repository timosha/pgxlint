// Package externalcallintx implements the pgx-external-call-in-tx rule:
// a method of an HTTP client, a Redis client, or a gRPC client called
// inside the interval of an open transaction — the connection is held
// for the entire duration of the external call.
package externalcallintx

import (
	"go/ast"
	"go/token"
	"go/types"
	"strings"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	"github.com/timosha/pgxlint/internal/ssainfra"
	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

var rule = &analysis.Rule{
	ID:       "pgx-external-call-in-tx",
	Severity: analysis.SeverityMedium,
	Phase:    analysis.Phase2,
	Doc:      "an external client call (net/http, Redis, gRPC) inside an open transaction",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Tx",
	Example: &analysis.RuleExample{
		Bad: `func fetchInTx(ctx context.Context, pool *pgxpool.Pool, url string) error {
    client := &http.Client{}
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    _, err = client.Get(url) // ← pgx-external-call-in-tx
    if err != nil {
        return err
    }
    return tx.Commit(ctx)
}`,
		Diag: "external client call on client inside an open transaction: the connection is held for the entire duration of the call",
		Good: `func fetchInTx(ctx context.Context, pool *pgxpool.Pool, url string) error {
    client := &http.Client{}
    _, err := client.Get(url)
    if err != nil {
        return err
    }
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    return tx.Commit(ctx)
}`,
		FalsePositives: "not flagged when the external call happens before `Begin` or after `Commit`/`Rollback` — outside the open-transaction interval\n" +
			"not flagged when the function has no open transaction\n" +
			"not flagged for client types outside the configured package list (net/http, Redis and gRPC clients by default; the list is configurable)",
	},
}

func init() {
	rule.NewAnalyzer = func(cfg *analysis.Config) *goa.Analyzer {
		return newAnalyzer(cfg)
	}
	analysis.RegisterRule(rule)
}

func newAnalyzer(cfg *analysis.Config) *goa.Analyzer {
	markers := cfg.ExternalCallPackages
	if len(markers) == 0 {
		markers = analysis.DefaultExternalCallPackages()
	}
	return &goa.Analyzer{
		Name:     rulesutil.AnalyzerName(rule.ID),
		Doc:      rule.Doc,
		Requires: []*goa.Analyzer{ssainfra.Analyzer},
		Run: func(pass *goa.Pass) (interface{}, error) {
			run(pass, markers)
			return nil, nil
		},
	}
}

func run(pass *goa.Pass, markers []string) {
	pkg := ssainfra.Pkg(pass)

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, fn := range rulesutil.FindFuncDecls(file) {
			checkFunc(pass, pkg, fn, markers)
		}
	}
}

func checkFunc(pass *goa.Pass, pkg *ssa.Package, fn *ast.FuncDecl, markers []string) {
	body := fn.Body
	if body == nil {
		return
	}

	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) == 0 {
		return
	}

	// External client values: variables whose type comes from a marker
	// package (e.g. *http.Client, a Redis client, a gRPC conn).
	extVars := externalVarNames(pass, body, markers)
	if len(extVars) == 0 {
		return
	}

	fset := pass.Fset

	// External call lines (line -> variable name).
	extLines := map[int]string{}
	for _, name := range extVars {
		ast.Inspect(body, func(nd ast.Node) bool {
			call, ok := nd.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
				extLines[fset.Position(call.Pos()).Line] = name
			}
			return true
		})
	}
	if len(extLines) == 0 {
		return
	}

	returned := rulesutil.ReturnedIdents(body)

	for _, tx := range txs {
		if returned[tx.Ident.Name] {
			continue
		}

		ssaFn := rulesutil.SsaFuncFor(pkg, fn)
		if ssaFn == nil {
			continue
		}

		// Close lines: Commit/Rollback on the tx (or renames).
		txNames := append([]string{tx.Ident.Name}, rulesutil.RenamesOf(body, tx.Ident.Name, 2)...)
		closeLines := map[int]bool{}
		for _, name := range txNames {
			ast.Inspect(body, func(nd ast.Node) bool {
				call, ok := nd.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "Commit" && sel.Sel.Name != "Rollback") {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
					closeLines[fset.Position(call.Pos()).Line] = true
				}
				return true
			})
		}

		beginBlock := blockOfLine(ssaFn, fset, fset.Position(tx.Assign.Pos()).Line)
		if beginBlock == nil {
			continue
		}

		closeBlocks := map[*ssa.BasicBlock]bool{}
		for _, b := range ssaFn.Blocks {
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				p := call.Pos()
				if p == token.NoPos {
					continue
				}
				if closeLines[fset.Position(p).Line] {
					closeBlocks[b] = true
				}
			}
		}

		for _, b := range ssaFn.Blocks {
			if !dominates(beginBlock, b) {
				continue // before Begin
			}
			if dominatedByAny(b, closeBlocks) {
				continue // after Commit/Rollback
			}
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				p := call.Pos()
				if p == token.NoPos {
					continue
				}
				name, ok := extLines[fset.Position(p).Line]
				if !ok {
					continue
				}
				pass.Report(analysis.Diagnosticf(rule, p,
					"external client call on %s inside an open transaction: the connection is held for the entire duration of the call",
					name))
			}
		}
	}
}

// externalVarNames collects variable names whose declared type comes
// from a marker package (matched by import path exact or subpackage).
func externalVarNames(pass *goa.Pass, body *ast.BlockStmt, markers []string) []string {
	var out []string
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Rhs) < 1 {
			return true
		}
		for _, lhs := range assign.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok || id.Name == "_" {
				continue
			}
			t := pass.TypesInfo.TypeOf(id)
			if t == nil {
				continue
			}
			if path := typePackagePath(t); path != "" && isMarkerPath(path, markers) {
				out = append(out, id.Name)
			}
		}
		return true
	})
	return out
}

// typePackagePath returns the import path of the named type underlying
// t (through pointers), or "".
func typePackagePath(t types.Type) string {
	switch v := t.(type) {
	case *types.Pointer:
		return typePackagePath(v.Elem())
	case *types.Named:
		if obj := v.Obj(); obj != nil && obj.Pkg() != nil {
			return obj.Pkg().Path()
		}
	}
	return ""
}

// isMarkerPath reports whether the import path belongs to a marker
// package (exact match or a subpackage of it).
func isMarkerPath(path string, markers []string) bool {
	for _, m := range markers {
		if path == m || strings.HasPrefix(path, m+"/") {
			return true
		}
	}
	return false
}

// blockOfLine returns the SSA block containing an instruction at the
// given line.
func blockOfLine(fn *ssa.Function, fset *token.FileSet, line int) *ssa.BasicBlock {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if p := instr.Pos(); p != token.NoPos && fset.Position(p).Line == line {
				return b
			}
		}
	}
	return nil
}

// dominates reports whether a dominates b.
func dominates(a, b *ssa.BasicBlock) bool {
	for d := b; d != nil; d = d.Idom() {
		if d == a {
			return true
		}
	}
	return false
}

// dominatedByAny reports whether b is dominated by any of the blocks.
func dominatedByAny(b *ssa.BasicBlock, blocks map[*ssa.BasicBlock]bool) bool {
	for d := b; d != nil; d = d.Idom() {
		if blocks[d] {
			return true
		}
	}
	return false
}
