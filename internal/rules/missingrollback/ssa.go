// ssa.go implements the P2 refinement of pgx-missing-rollback: exact
// Rollback reachability on all paths and tx rename tracking (design D6),
// built on the SSA infrastructure. The refinement runs only when the P2
// phase is active; the P1 heuristic stays the fallback.
package missingrollback

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	"github.com/timosha/pgxlint/internal/ssainfra"
	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

// newAnalyzerP2 returns the analyzer with the SSA-based refinement: the
// analyzer requires the SSA builder and replaces the P1 same-block
// heuristic with exact reachability analysis.
func newAnalyzerP2(cfg *analysis.Config) *goa.Analyzer {
	return &goa.Analyzer{
		Name:     rulesutil.AnalyzerName(rule.ID),
		Doc:      rule.Doc,
		Requires: []*goa.Analyzer{ssainfra.Analyzer},
		Run: func(pass *goa.Pass) (interface{}, error) {
			runP2(pass)
			return nil, nil
		},
	}
}

// runP2 implements the exact analysis: for each transaction opened by
// Begin, either a deferred Rollback exists (including via a renamed
// variable) or Rollback is reachable on every path from the Begin
// assignment to the function exit.
func runP2(pass *goa.Pass) {
	pkg := ssainfra.Pkg(pass)
	if pkg == nil {
		// SSA unavailable: fall back to the P1 heuristic.
		run(pass)
		return
	}

	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, fn := range rulesutil.FindFuncDecls(file) {
			checkFuncP2(pass, pkg, fn)
		}
	}
}

// checkFuncP2 applies the exact analysis to one function.
func checkFuncP2(pass *goa.Pass, pkg *ssa.Package, fn *ast.FuncDecl) {
	body := fn.Body
	if body == nil {
		return
	}
	if rulesutil.UsesBeginFunc(pass, body) {
		return
	}

	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) == 0 {
		return
	}
	returned := rulesutil.ReturnedIdents(body)

	// Map SSA functions by AST position to find the SSA counterpart.
	ssaFn := ssaFuncFor(pkg, fn)
	if ssaFn == nil {
		// No SSA body (e.g. generic or external function): use the
		// rename-aware heuristic (renames + any Rollback present).
		checkFuncRenames(pass, fn)
		return
	}

	for _, tx := range txs {
		if returned[tx.Ident.Name] {
			continue
		}
		if deferredRollbackRenames(pass, body, tx.Ident.Name) {
			continue
		}
		if ssaFn != nil && rollbackReachableOnAllPaths(ssaFn, tx) {
			continue
		}
		if hasAnyRollbackRenames(pass, body, tx.Ident.Name) {
			// Rollback exists somewhere but not on every path: at P2 this
			// is incomplete handling; report with the P2 message.
			pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
				"transaction from Begin has no Rollback on every path; a path without Rollback leaks the connection"))
			continue
		}
		pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
			"transaction from Begin has no deferred Rollback; a panic or early return leaks the connection"))
	}
}

// checkFuncRenames is the rename-aware fallback for functions without an
// SSA body: it applies the P1 heuristic but honors tx renames.
func checkFuncRenames(pass *goa.Pass, fn *ast.FuncDecl) {
	body := fn.Body
	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) == 0 {
		return
	}
	returned := rulesutil.ReturnedIdents(body)
	for _, tx := range txs {
		if returned[tx.Ident.Name] {
			continue
		}
		if deferredRollbackRenames(pass, body, tx.Ident.Name) {
			continue
		}
		if hasAnyRollbackRenames(pass, body, tx.Ident.Name) {
			// Rollback present but never deferred: a panic unwinds without
			// rolling back and leaks the connection.
			pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
				"Rollback is called only in a branch without defer; a panic leaks the connection — use defer tx.Rollback(ctx)"))
			continue
		}
		pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
			"transaction from Begin has no deferred Rollback; a panic or early return leaks the connection"))
	}
}

// hasAnyRollbackRenames reports whether any Rollback call exists on the
// tx or a renamed variable.
func hasAnyRollbackRenames(pass *goa.Pass, body *ast.BlockStmt, txName string) bool {
	if hasAnyRollback(body, txName) {
		return true
	}
	for _, n := range renamedFrom(body, txName, 2) {
		if hasAnyRollback(body, n) {
			return true
		}
	}
	return false
}

// ssaFuncFor finds the SSA function corresponding to the AST decl.
func ssaFuncFor(pkg *ssa.Package, fn *ast.FuncDecl) *ssa.Function {
	if pkg == nil {
		return nil
	}
	if m := pkg.Members[fn.Name.Name]; m != nil {
		if f, ok := m.(*ssa.Function); ok && f.Pos() == fn.Pos() {
			return f
		}
	}
	// Methods and other members are found by position scan.
	for _, m := range pkg.Members {
		if f, ok := m.(*ssa.Function); ok && f.Pos() == fn.Pos() {
			return f
		}
	}
	return nil
}

// deferredRollbackRenames reports whether a deferred Rollback exists on
// the tx or any variable the tx was renamed to (`tx2 := tx`).
func deferredRollbackRenames(pass *goa.Pass, body *ast.BlockStmt, txName string) bool {
	names := renamedFrom(body, txName, 2)
	if rulesutil.DeferredRollback(body, txName) {
		return true
	}
	for _, n := range names {
		if rulesutil.DeferredRollback(body, n) {
			return true
		}
	}
	return false
}

// renamedFrom collects identifiers assigned from srcName (one level of
// `x := srcName` or `x := *srcName`), up to depth levels.
func renamedFrom(body *ast.BlockStmt, srcName string, depth int) []string {
	if depth <= 0 {
		return nil
	}
	var names []string
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) != 1 || len(assign.Rhs) != 1 {
			return true
		}
		if id, ok := assign.Rhs[0].(*ast.Ident); ok && id.Name == srcName {
			if lhs, ok := assign.Lhs[0].(*ast.Ident); ok && lhs.Name != "_" && lhs.Name != srcName {
				names = append(names, lhs.Name)
				names = append(names, renamedFrom(body, lhs.Name, depth-1)...)
			}
		}
		return true
	})
	return dedup(names)
}

func dedup(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

// rollbackReachableOnAllPaths reports whether every exit block of the
// function is dominated by a Rollback call on the tx (or a renamed
// variable) — the exact P2 reachability check.
func rollbackReachableOnAllPaths(fn *ssa.Function, tx rulesutil.TxDecl) bool {
	// Collect blocks that call Rollback on the tx value. At the SSA level
	// the tx arrives as the instruction defining it (the Call to Begin);
	// renames are transparent because SSA values are single-assignment.
	beginCall, ok := valueAtPos(fn, tx.Assign.Pos())
	if !ok {
		return false
	}
	rollbackBlocks := map[*ssa.BasicBlock]bool{}
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}
			if callee, ok := call.Common().Value.(*ssa.Function); ok {
				_ = callee
			}
			if isRollbackOnValue(call, beginCall) {
				rollbackBlocks[b] = true
			}
		}
	}
	if len(rollbackBlocks) == 0 {
		return false
	}

	// Every exit path must pass through a Rollback block: each exit block
	// must be dominated by a rollback block (Idom chain walk).
	for _, b := range fn.Blocks {
		if len(b.Succs) == 0 { // exit block
			if !dominatedByAny(b, rollbackBlocks) {
				return false
			}
		}
	}
	return true
}

// valueAtPos finds the SSA value defined at the given position (the
// Begin call result tuple's first element, or the call itself).
func valueAtPos(fn *ssa.Function, pos token.Pos) (ssa.Value, bool) {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			if instr.Pos() != pos {
				continue
			}
			switch v := instr.(type) {
			case *ssa.Call:
				// `tx, err := pool.Begin(ctx)`: the call produces a tuple;
				// the tx is extracted by the subsequent Extract instructions.
				if t, ok := callFirstResult(fn, v); ok {
					return t, true
				}
				return v, true
			case ssa.Value:
				return v, true
			}
		}
	}
	return nil, false
}

// callFirstResult finds the Extract instruction that takes the first
// element of the tuple produced by call.
func callFirstResult(fn *ssa.Function, call *ssa.Call) (ssa.Value, bool) {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			ex, ok := instr.(*ssa.Extract)
			if !ok {
				continue
			}
			if ex.Tuple == call && ex.Index == 0 {
				return ex, true
			}
		}
	}
	return nil, false
}

// isRollbackOnValue reports whether the call is tx.Rollback where tx
// resolves to the same value as the Begin result.
func isRollbackOnValue(call *ssa.Call, begin ssa.Value) bool {
	if call.Common().IsInvoke() {
		m := call.Common().Method
		if m == nil || m.Name() != "Rollback" {
			return false
		}
		return sameValue(call.Common().Value, begin)
	}
	callee, ok := call.Common().Value.(*ssa.Function)
	if !ok || callee == nil || callee.Name() != "Rollback" {
		return false
	}
	return sameValue(call.Common().Value, begin)
}

// sameValue reports whether v is begin or a reference derived from it.
func sameValue(v, begin ssa.Value) bool {
	if v == begin {
		return true
	}
	// Interface boxing: ChangeInterface or MakeInterface of the same value.
	switch c := v.(type) {
	case *ssa.ChangeInterface:
		return sameValue(c.X, begin)
	case *ssa.MakeInterface:
		return sameValue(c.X, begin)
	}
	return false
}

// dominatedByAny reports whether b is dominated by any of the blocks
// (including being one of them), walking the Idom chain.
func dominatedByAny(b *ssa.BasicBlock, blocks map[*ssa.BasicBlock]bool) bool {
	for d := b; d != nil; d = d.Idom() {
		if blocks[d] {
			return true
		}
	}
	return false
}

var _ = types.Universe.Lookup
