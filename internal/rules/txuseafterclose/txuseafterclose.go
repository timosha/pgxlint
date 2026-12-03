// Package txuseafterclose implements the pgx-tx-use-after-close rule: a
// pgx.Tx method is called after Commit/Rollback of the same transaction
// — every method of a closed transaction returns pgx.ErrTxClosed.
package txuseafterclose

import (
	"go/ast"
	"go/token"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	"github.com/timosha/pgxlint/internal/ssainfra"
	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

var rule = &analysis.Rule{
	ID:       "pgx-tx-use-after-close",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase2,
	Doc:      "a pgx.Tx method is called after Commit/Rollback of the same transaction",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Tx",
	Example: &analysis.RuleExample{
		Bad: `func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if err := tx.Commit(ctx); err != nil {
        return err
    }
    _, err = tx.Exec(ctx, "SELECT 2") // ← pgx-tx-use-after-close
    return err
}`,
		Diag: "Exec on a closed transaction: every method returns pgx.ErrTxClosed after Commit/Rollback",
		Good: `func transfer(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    defer func() { _ = tx.Rollback(ctx) }()
    if _, err := tx.Exec(ctx, "SELECT 2"); err != nil {
        return err
    }
    return tx.Commit(ctx)
}`,
		FalsePositives: "not flagged when all tx methods run before the `Commit`/`Rollback` of the same transaction\n" +
			"not flagged when the tx value is returned to the caller (a transaction factory) — the ownership escapes the function\n" +
			"not flagged for the `Commit`/`Rollback` calls themselves (the close site does not self-flag)",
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
		Name:     rulesutil.AnalyzerName(rule.ID),
		Doc:      rule.Doc,
		Requires: []*goa.Analyzer{ssainfra.Analyzer},
		Run: func(pass *goa.Pass) (interface{}, error) {
			run(pass)
			return nil, nil
		},
	}
}

// txMethods are the transaction methods flagged after Commit/Rollback.
// Commit/Rollback themselves are excluded (a second Commit is still
// ErrTxClosed, but the close site must not self-flag).
var txMethods = map[string]bool{
	"Begin":       true,
	"Exec":        true,
	"Query":       true,
	"QueryRow":    true,
	"Prepare":     true,
	"CopyFrom":    true,
	"SendBatch":   true,
	"LargeObjects": true,
	"Conn":        true,
}

func run(pass *goa.Pass) {
	pkg := ssainfra.Pkg(pass)

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, fn := range rulesutil.FindFuncDecls(file) {
			checkFunc(pass, pkg, fn)
		}
	}
}

func checkFunc(pass *goa.Pass, pkg *ssa.Package, fn *ast.FuncDecl) {
	body := fn.Body
	if body == nil {
		return
	}

	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) == 0 {
		return
	}

	returned := rulesutil.ReturnedIdents(body)
	fset := pass.Fset

	for _, tx := range txs {
		if returned[tx.Ident.Name] {
			continue // tx factory: ownership escapes
		}
		names := append([]string{tx.Ident.Name}, rulesutil.RenamesOf(body, tx.Ident.Name, 2)...)

		// Close sites and tx-method use sites, by AST line.
		closeLines := map[int]bool{}
		useLines := map[int]bool{}
		for _, name := range names {
			ast.Inspect(body, func(nd ast.Node) bool {
				call, ok := nd.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				id, ok := sel.X.(*ast.Ident)
				if !ok || id.Name != name {
					return true
				}
				switch sel.Sel.Name {
				case "Commit", "Rollback":
					closeLines[fset.Position(call.Pos()).Line] = true
				default:
					if txMethods[sel.Sel.Name] {
						useLines[fset.Position(call.Pos()).Line] = true
					}
				}
				return true
			})
		}
		if len(closeLines) == 0 {
			continue // never closed: pgx-missing-rollback domain
		}

		ssaFn := rulesutil.SsaFuncFor(pkg, fn)
		if ssaFn == nil {
			continue
		}

		// Close blocks.
		closeBlocks := map[*ssa.BasicBlock]bool{}
		for _, b := range ssaFn.Blocks {
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				if p := call.Pos(); p != token.NoPos && closeLines[fset.Position(p).Line] {
					closeBlocks[b] = true
				}
			}
		}

		// A tx method call runs after the close when its block is
		// dominated by a close block, or when it appears in the close
		// block itself AFTER the close instruction (instruction order
		// matters for straight-line close+use in one block).
		for _, b := range ssaFn.Blocks {
			dominated := !closeBlocks[b] && dominatedByAny(b, closeBlocks)
			if !dominated && !closeBlocks[b] {
				continue
			}
			seenClose := false
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				p := call.Pos()
				if p == token.NoPos {
					continue
				}
				line := fset.Position(p).Line
				if closeBlocks[b] && closeLines[line] {
					// The close instruction itself; everything after it
					// in this block is post-close.
					seenClose = true
					continue
				}
				if !dominated && !seenClose {
					continue
				}
				if !useLines[line] {
					continue
				}
				m := txMethodOf(call)
				if m == "" {
					continue
				}
				pass.Report(analysis.Diagnosticf(rule, p,
					"%s on a closed transaction: every method returns pgx.ErrTxClosed after Commit/Rollback", m))
			}
		}
	}
}

// txMethodOf returns the flagged tx method name of the call, or "".
func txMethodOf(call *ssa.Call) string {
	var name string
	if call.Common().IsInvoke() {
		name = call.Common().Method.Name()
	} else if fn, ok := call.Common().Value.(*ssa.Function); ok && fn != nil {
		name = fn.Name()
	} else {
		return ""
	}
	if txMethods[name] {
		return name
	}
	return ""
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
