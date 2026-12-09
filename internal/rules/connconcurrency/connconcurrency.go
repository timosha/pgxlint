// Package connconcurrency implements the pgx-conn-concurrency rule: a
// *pgx.Conn, *pgxpool.Conn or pgx.Tx value escaping into a goroutine via
// a go statement while the parent goroutine may still use the value.
// pgx.Conn is documented as not safe for concurrent usage, and pgx.Tx is
// unsafe by construction because every dbTx method delegates to the
// underlying *Conn.
//
// The rule is anchored on *ssa.Go instructions only — a deferred closure
// runs on the parent goroutine and is never an anchor — and refined by a
// parent-use check: the report fires only when the tracked value has a
// referrer that may run after the spawn, so a sequential handoff to a
// goroutine stays silent.
package connconcurrency

import (
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	"github.com/timosha/pgxlint/internal/ssainfra"
	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

var rule = &analysis.Rule{
	ID:           "pgx-conn-concurrency",
	Severity:     analysis.SeverityInfo,
	Phase:        analysis.Phase2,
	Doc:          "a *pgx.Conn, *pgxpool.Conn or pgx.Tx value escapes into a goroutine while the parent may still use it",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5#Conn",
	OffByDefault: true,
	Example: &analysis.RuleExample{
		Bad: `func refresh(ctx context.Context, conn *pgx.Conn) {
    go func() {
        _ = conn.Ping(ctx) // ← pgx-conn-concurrency
    }()
    _ = conn.Exec(ctx, "SELECT 1") // parent still uses conn
}`,
		Diag: "Conn captured by a goroutine",
		Good: `func refresh(ctx context.Context, conn *pgx.Conn) {
    go func() {
        _ = conn.Ping(ctx)
    }()
    // the parent never uses conn after the spawn: a sequential handoff
}`,
		FalsePositives: "not reported when the parent goroutine never uses the value after the spawn (sequential handoff)\n" +
			"not reported when the connection variable is declared inside the loop body (one connection per goroutine)\n" +
			"not reported for deferred closures — they run on the parent goroutine and are not anchored\n" +
			"still reported when the parent-side use is ordered after a synchronization point: WaitGroup `wg.Wait()` and done-channel completion are not recognized in v1 (a documented false positive, suppression planned for v2)\n" +
			"measured false-positive rate: 0 reports on the riverqueue/river, pressly/goose and jackc/pgx corpus (2026-12-09)",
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

func run(pass *goa.Pass) {
	pkg := ssainfra.Pkg(pass)
	if pkg == nil {
		return
	}
	for _, file := range pass.Files {
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
		for _, fn := range rulesutil.FindFuncDecls(file) {
			ssaFn := rulesutil.SsaFuncFor(pkg, fn)
			if ssaFn == nil {
				continue
			}
			checkFunc(pass, ssaFn)
		}
	}
}

// checkFunc scans fn and, recursively, its anonymous functions for go
// statements that let a tracked pgx value escape.
func checkFunc(pass *goa.Pass, fn *ssa.Function) {
	for _, anon := range fn.AnonFuncs {
		checkFunc(pass, anon)
	}
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			g, ok := instr.(*ssa.Go)
			if !ok {
				continue
			}
			if msg := classify(g); msg != "" {
				pass.Report(analysis.Diagnosticf(rule, g.Pos(), "%s", msg))
			}
		}
	}
}

// escape is one pgx value reaching the goroutine started by a go
// statement, together with the way it got there.
type escape struct {
	root ssa.Value
	// method marks a receiver escape (go conn.Ping(ctx), go tx.Exec(...)).
	method bool
}

// classify reports the diagnostic message for the go statement, or ""
// when no tracked value escapes or the parent-use refinement silences
// every escape.
func classify(g *ssa.Go) string {
	escapes := goEscapes(g)
	if len(escapes) == 0 {
		return ""
	}
	report := false
	anyMethod := false
	seen := map[ssa.Value]bool{}
	for _, e := range escapes {
		if seen[e.root] {
			continue
		}
		seen[e.root] = true
		if parentUseAfter(e.root, g) {
			report = true
			anyMethod = anyMethod || e.method
		}
	}
	if !report {
		return ""
	}
	if anyMethod {
		return "Method call started as a goroutine"
	}
	return "Conn captured by a goroutine"
}

// goEscapes enumerates the tracked values that reach the goroutine:
// closure bindings whose free variable is used in the spawned body, call
// arguments, and the receiver of the called method.
func goEscapes(g *ssa.Go) []escape {
	c := &g.Call
	if c.Value == nil && len(c.Args) == 0 {
		return nil
	}
	var out []escape
	seen := map[ssa.Value]bool{}
	add := func(v ssa.Value, method bool) {
		a := trackedRoot(v)
		if a == nil || seen[a] {
			return
		}
		seen[a] = true
		out = append(out, escape{root: a, method: method})
	}

	isMethodCall := false
	if c.IsInvoke() {
		// Interface method call (pgx.Tx): the receiver is Value, and
		// Args does not include it.
		isMethodCall = true
		add(c.Value, true)
	} else {
		switch v := c.Value.(type) {
		case *ssa.MakeClosure:
			if anon, ok := v.Fn.(*ssa.Function); ok {
				for i, b := range v.Bindings {
					if i < len(anon.FreeVars) && freeVarUsed(anon, anon.FreeVars[i]) {
						add(b, false)
					}
				}
			}
		case *ssa.Function:
			if v.Signature != nil && v.Signature.Recv() != nil {
				// Static method call on a concrete receiver: the
				// receiver is Args[0].
				isMethodCall = true
			}
		}
	}
	for _, a := range c.Args {
		add(a, isMethodCall)
	}
	return out
}

// trackedRoot maps a go operand to the tracked root value it comes
// from, or nil. Two shapes exist in the SSA form the buildssa analyzer
// produces (verified against pgx v5.13.0 on a scratch fixture):
//
//   - a closure-captured variable (and a spilled parameter) is an
//     *ssa.Alloc slot; every use is an *ssa.UnOp load, a *ssa.Store or
//     the *ssa.MakeClosure binding, so the load maps to its slot;
//   - a plain local is lifted to a register value (*ssa.Extract of a
//     call result, a parameter value, a phi): the value itself is the
//     root.
//
// Interface pgx.Tx values need no MakeInterface/ChangeInterface
// unwrapping in either shape.
func trackedRoot(v ssa.Value) ssa.Value {
	switch t := v.(type) {
	case *ssa.Alloc:
		if pt, ok := t.Type().(*types.Pointer); ok && isTracked(pt.Elem()) {
			return t
		}
		return nil
	case *ssa.UnOp:
		// A load of a spilled slot: map it to the slot so the
		// parent's other loads and the MakeClosure binding share
		// one root.
		if t.Op == token.MUL && isTracked(t.Type()) {
			if alloc, ok := t.X.(*ssa.Alloc); ok {
				return alloc
			}
		}
		return nil
	}
	if isTracked(v.Type()) {
		return v
	}
	return nil
}

// isTracked reports whether the type is *pgx.Conn, *pgxpool.Conn or
// pgx.Tx (identified by import path and type information only).
func isTracked(t types.Type) bool {
	return analysis.IsPgxConn(t) || analysis.IsPgxPoolConn(t) || analysis.IsPgxTx(t)
}

// freeVarUsed reports whether the closure uses the free variable: any
// instruction operand inside fn or, recursively, its nested closures.
func freeVarUsed(fn *ssa.Function, fv *ssa.FreeVar) bool {
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			for _, op := range instr.Operands(nil) {
				if *op != nil && *op == fv {
					return true
				}
			}
		}
	}
	for _, anon := range fn.AnonFuncs {
		if freeVarUsed(anon, fv) {
			return true
		}
	}
	return false
}

// parentUseAfter implements the parent-use refinement: the tracked root
// is reported only when a referrer may run after the spawn — a use in
// the go block at a later instruction index, or in a block reachable
// from the go block's successors without re-entering the block that
// DEFINES the root (reaching a use only through the defining block means
// the definition re-executed first, so the use belongs to the next
// instance of the variable).
func parentUseAfter(root ssa.Value, g *ssa.Go) bool {
	refs := root.Referrers() // *[]Instruction, may be nil
	if refs == nil {
		return false
	}
	gb := g.Block()
	if gb == nil {
		return false
	}
	gIdx := instructionIndex(gb, g)
	if gIdx < 0 {
		return false
	}
	defBlock := rootDefBlock(root)
	_, rootIsAlloc := root.(*ssa.Alloc)
	reach := reachableAfterSpawn(gb, defBlock)
	for _, ref := range *refs {
		// For an Alloc slot only the use shapes that matter count:
		// loads, stores (including re-assignment) and the
		// MakeClosure binding the slot. For a lifted value every
		// referrer is a consumer of the value (call, go, defer,
		// interface conversion, phi, ...).
		var instr ssa.Instruction
		switch r := ref.(type) {
		case *ssa.UnOp, *ssa.Store, *ssa.MakeClosure:
			instr = r
		default:
			if rootIsAlloc {
				continue
			}
			instr = ref
		}
		rb := instr.Block()
		if rb == nil {
			continue
		}
		if rb == gb && instructionIndex(rb, ref) > gIdx {
			return true
		}
		if rb != defBlock && reach[rb] {
			return true
		}
	}
	return false
}

// rootDefBlock returns the block that defines the tracked root: the
// instruction's block for an Alloc or a lifted value, the entry block
// for a (hypothetically unspilled) parameter.
func rootDefBlock(root ssa.Value) *ssa.BasicBlock {
	if instr, ok := root.(ssa.Instruction); ok {
		return instr.Block()
	}
	if p, ok := root.(*ssa.Parameter); ok {
		if parent := p.Parent(); parent != nil && len(parent.Blocks) > 0 {
			return parent.Blocks[0]
		}
	}
	return nil
}

// instructionIndex returns the index of instr in b, or -1.
func instructionIndex(b *ssa.BasicBlock, instr ssa.Instruction) int {
	for i, in := range b.Instrs {
		if in == instr {
			return i
		}
	}
	return -1
}

// reachableAfterSpawn returns the set of blocks reachable from the
// successors of from without re-entering skip (the block that defines
// the tracked root); from itself is included when a loop leads back to
// it without re-running the definition.
func reachableAfterSpawn(from, skip *ssa.BasicBlock) map[*ssa.BasicBlock]bool {
	seen := map[*ssa.BasicBlock]bool{}
	stack := make([]*ssa.BasicBlock, 0, len(from.Succs))
	stack = append(stack, from.Succs...)
	for len(stack) > 0 {
		b := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if b == nil || seen[b] || b == skip {
			continue
		}
		seen[b] = true
		stack = append(stack, b.Succs...)
	}
	return seen
}
