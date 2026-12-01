// Package txpoolbypass implements the pgx-tx-pool-bypass rule: inside
// the interval of an open transaction, Query/QueryRow/Exec/SendBatch/
// CopyFrom called on the same pool object is a self-deadlock risk
// (pgx #2499).
package txpoolbypass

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

var rule = &analysis.Rule{
	ID:       "pgx-tx-pool-bypass",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase2,
	Doc:      "pool Query/QueryRow/Exec/SendBatch/CopyFrom inside an open transaction on the same pool (pgx #2499)",
	DocURL:   "https://github.com/jackc/pgx/issues/2499",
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

// poolMethods are the pool methods flagged inside a tx interval.
var poolMethods = map[string]bool{
	"Query":     true,
	"QueryRow":  true,
	"Exec":      true,
	"SendBatch": true,
	"CopyFrom":  true,
}

func run(pass *goa.Pass) {
	pkg := ssainfra.Pkg(pass)
	if pkg == nil {
		return
	}

	for _, file := range pass.Files {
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

	ssaFn := ssaFuncFor(pkg, fn)
	if ssaFn == nil {
		return
	}

	// beginToPool maps each Begin SSA value to the pool receiver value.
	beginToPool := map[ssa.Value]ssa.Value{}
	for _, b := range ssaFn.Blocks {
		for _, instr := range b.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}
			if !isBeginCall(call) {
				continue
			}
			pool := poolReceiverOf(call)
			if pool == nil {
				continue
			}
			if txVal, ok := callFirstResult(ssaFn, call); ok {
				beginToPool[txVal] = pool
			}
		}
	}
	if len(beginToPool) == 0 {
		return
	}

	// For each tx value, find the closing calls (Commit/Rollback) and
	// flag pool-method calls on the same pool value between Begin and
	// close. Closing calls are matched by the AST call lines of
	// Commit/Rollback on the tx (or renamed) variable: SSA invoke
	// receivers go through local allocs and positions differ slightly
	// between AST and SSA, so lines are the stable join key.
	closeLine := map[int]bool{}
	fset := pass.Fset
	for _, tx := range txs {
		for _, name := range append([]string{tx.Ident.Name}, renamedFrom(body, tx.Ident.Name, 2)...) {
			ast.Inspect(body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || (sel.Sel.Name != "Commit" && sel.Sel.Name != "Rollback") {
					return true
				}
				if id, ok := sel.X.(*ast.Ident); ok && id.Name == name {
					closeLine[fset.Position(call.Pos()).Line] = true
				}
				return true
			})
		}
	}

	for txVal, poolVal := range beginToPool {
		beginBlock, ok := blockOf(ssaFn, txVal)
		if !ok {
			continue
		}
		closeBlocks := map[*ssa.BasicBlock]bool{}
		for _, b := range ssaFn.Blocks {
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				if closeLine[fset.Position(call.Pos()).Line] {
					closeBlocks[b] = true
				}
			}
		}

		// Flag pool-method calls dominated by the Begin block and not
		// dominated by a close block.
		for _, b := range ssaFn.Blocks {
			for _, instr := range b.Instrs {
				call, ok := instr.(*ssa.Call)
				if !ok {
					continue
				}
				m := poolMethodOf(call)
				if m == "" {
					continue
				}
				recv := poolReceiverOf(call)
				if recv == nil || !sameValue(recv, poolVal) {
					continue
				}
				if !dominates(beginBlock, b) {
					continue // pool call before Begin: not flagged
				}
				if dominatedByAny(b, closeBlocks) {
					continue // after Commit/Rollback: not flagged
				}
				pass.Report(analysis.Diagnosticf(rule, call.Pos(),
					"%s on the same pool inside an open transaction: self-deadlock risk when the pool is exhausted (pgx #2499)", m))
			}
		}
	}
}

// renamedFrom collects identifiers assigned from srcName (one level of
// `x := srcName`), up to depth levels.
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
	return names
}

// isBeginCall reports whether the SSA call is <pool>.Begin(ctx).
func isBeginCall(call *ssa.Call) bool {
	if call.Common().IsInvoke() {
		return call.Common().Method.Name() == "Begin"
	}
	if fn, ok := call.Common().Value.(*ssa.Function); ok && fn != nil {
		return fn.Name() == "Begin"
	}
	return false
}

// isTxCloseCall reports whether the call is <tx>.Commit or <tx>.Rollback
// on the given tx value.
func isTxCloseCall(call *ssa.Call, tx ssa.Value) bool {
	var name string
	if call.Common().IsInvoke() {
		name = call.Common().Method.Name()
	} else if fn, ok := call.Common().Value.(*ssa.Function); ok && fn != nil {
		name = fn.Name()
	} else {
		return false
	}
	if name != "Commit" && name != "Rollback" {
		return false
	}
	return sameValue(call.Common().Value, tx)
}

// poolMethodOf returns the pool method name if the call is one of the
// flagged pool methods, else "".
func poolMethodOf(call *ssa.Call) string {
	var name string
	if call.Common().IsInvoke() {
		name = call.Common().Method.Name()
	} else if fn, ok := call.Common().Value.(*ssa.Function); ok && fn != nil {
		name = fn.Name()
	} else {
		return ""
	}
	if poolMethods[name] {
		return name
	}
	return ""
}

// poolReceiverOf returns the receiver value of a Begin call (the pool).
func poolReceiverOf(call *ssa.Call) ssa.Value {
	if call.Common().Value == nil {
		return nil
	}
	// Method call receivers are the Value; static calls on *pgxpool.Pool
	// have the receiver as Args[0].
	if call.Common().IsInvoke() {
		return call.Common().Value
	}
	if len(call.Common().Args) > 0 {
		return call.Common().Args[0]
	}
	return call.Common().Value
}

// callFirstResult finds the Extract instruction taking element 0 of the
// call's tuple result.
func callFirstResult(fn *ssa.Function, call *ssa.Call) (ssa.Value, bool) {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			ex, ok := instr.(*ssa.Extract)
			if ok && ex.Tuple == call && ex.Index == 0 {
				return ex, true
			}
		}
	}
	return nil, false
}

// blockOf returns the block containing the value's definition.
func blockOf(fn *ssa.Function, v ssa.Value) (*ssa.BasicBlock, bool) {
	if instr, ok := v.(ssa.Instruction); ok {
		return instr.Block(), true
	}
	// Parameters belong to the entry block.
	return fn.Blocks[0], true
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

// sameValue reports whether v is begin or derived from it (interface
// conversions).
func sameValue(v, target ssa.Value) bool {
	if v == target {
		return true
	}
	switch c := v.(type) {
	case *ssa.ChangeInterface:
		return sameValue(c.X, target)
	case *ssa.MakeInterface:
		return sameValue(c.X, target)
	case *ssa.UnOp:
		return sameValue(c.X, target)
	}
	return false
}

// ssaFuncFor finds the SSA function corresponding to the AST decl.
func ssaFuncFor(pkg *ssa.Package, fn *ast.FuncDecl) *ssa.Function {
	if pkg == nil {
		return nil
	}
	if m := pkg.Members[fn.Name.Name]; m != nil {
		if f, ok := m.(*ssa.Function); ok && f.Synthetic == "" {
			return f
		}
	}
	return nil
}

var _ = token.NoPos
var _ = types.Universe.Lookup
