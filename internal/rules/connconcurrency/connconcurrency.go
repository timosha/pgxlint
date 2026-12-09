// Package connconcurrency implements the pgx-conn-concurrency rule: a
// *pgx.Conn, *pgxpool.Conn or pgx.Tx value escaping into a goroutine
// while the parent goroutine may still use the value. pgx.Conn is
// documented as not safe for concurrent usage, and pgx.Tx is unsafe by
// construction because every dbTx method delegates to the underlying
// *Conn.
//
// Anchors: a go statement, an errgroup.Group.Go call (the func-literal
// argument body runs asynchronously), and a channel send of a tracked
// value. A deferred closure runs on the parent goroutine and is never
// an anchor. The report fires only when the tracked value has a
// referrer that may run after the anchor (the parent-use refinement),
// and it is suppressed when every such referrer is ordered after
// synchronization the rule recognizes: a WaitGroup Wait tied to a Done
// in the spawned body, an errgroup Wait on the same group, or an
// unconditional receive of a channel the body closes or sends on after
// its last use of the value.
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
	Doc:          "a *pgx.Conn, *pgxpool.Conn or pgx.Tx value escapes into a goroutine (go statement, errgroup Go, channel send) while the parent may still use it",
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
			"not reported when the parent-side use follows synchronization the rule recognizes: a `wg.Wait()` tied to a `Done()` in the goroutine body, an errgroup `Wait()` on the same group, or an unconditional receive of a channel the goroutine closes or sends on after its last use of the value\n" +
			"still reported when synchronization is not recognized: `time.Sleep`/`<-time.After` weak waits, a done channel passed to the goroutine as an argument, or a `select`-arm receive\n" +
			"measured false-positive rate: 0 reports on the riverqueue/river, pressly/goose and jackc/pgx corpus (2026-12-09, including the errgroup and channel-send extension)",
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

// checkFunc scans fn and, recursively, its anonymous functions for
// asynchronous spawn and send anchors (go statements, errgroup Group.Go
// calls, channel sends) that let a tracked pgx value escape.
func checkFunc(pass *goa.Pass, fn *ssa.Function) {
	for _, anon := range fn.AnonFuncs {
		checkFunc(pass, anon)
	}
	syncs := collectSyncs(fn)
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			for _, a := range anchorsAt(instr) {
				if msg := classify(a, syncs); msg != "" {
					pass.Report(analysis.Diagnosticf(rule, instr.Pos(), "%s", msg))
				}
			}
		}
	}
}

// anchorKind distinguishes the asynchronous escape anchors.
type anchorKind int

const (
	anchorGo      anchorKind = iota // go f(...) / go func(){...}()
	anchorGroupGo                   // errgroup g.Go(func(){...}())
	anchorSend                      // ch <- v
)

// anchor is one instruction that can hand a tracked pgx value to
// another goroutine, together with the spawned body when the anchor is
// a spawn of a function literal.
type anchor struct {
	kind    anchorKind
	instr   ssa.Instruction
	spawn   *ssa.Function              // spawned body, nil when unknown
	bind    map[*ssa.FreeVar]ssa.Value // free vars -> parent values
	group   ssa.Value                  // errgroup receiver (anchorGroupGo)
	escapes []escape
}

// anchorsAt returns the escape anchors at instr, or nil.
func anchorsAt(instr ssa.Instruction) []anchor {
	switch t := instr.(type) {
	case *ssa.Go:
		spawn, bind := spawnOf(t.Call.Value)
		return []anchor{{
			kind:    anchorGo,
			instr:   t,
			spawn:   spawn,
			bind:    bind,
			escapes: goEscapes(t),
		}}
	case *ssa.Send:
		root := trackedRoot(t.X)
		if root == nil {
			return nil
		}
		return []anchor{{
			kind:    anchorSend,
			instr:   t,
			escapes: []escape{{root: root}},
		}}
	case *ssa.Call:
		if !isErrgroupGo(t) {
			return nil
		}
		fn, bind := spawnOf(funcArgOf(t))
		return []anchor{{
			kind:    anchorGroupGo,
			instr:   t,
			spawn:   fn,
			bind:    bind,
			group:   staticRecvOf(t.Common()),
			escapes: captureEscapes(fn, bind),
		}}
	}
	return nil
}

// escape is one pgx value reaching another goroutine through an anchor,
// together with the way it got there.
type escape struct {
	root ssa.Value
	// method marks a receiver escape (go conn.Ping(ctx), go tx.Exec(...)).
	method bool
}

// isErrgroupGo reports whether the call is (*errgroup.Group).Go: a
// static call named Go whose receiver type is *errgroup.Group. The
// func-literal argument body runs asynchronously, so the call anchors
// escapes like a go statement even though no *ssa.Go exists.
func isErrgroupGo(call *ssa.Call) bool {
	c := call.Common()
	if c.IsInvoke() {
		return false
	}
	fn, ok := c.Value.(*ssa.Function)
	if !ok || fn == nil || fn.Name() != "Go" || len(c.Args) != 2 {
		return false
	}
	recv := staticRecvOf(c)
	return recv != nil && isErrgroupType(recv.Type())
}

// funcArgOf returns the function-literal argument of an errgroup Go
// call.
func funcArgOf(call *ssa.Call) ssa.Value {
	if len(call.Common().Args) < 2 {
		return nil
	}
	return call.Common().Args[1]
}

// spawnOf resolves a func-literal value to the spawned function and the
// free-variable bindings (free var -> captured parent value). A plain
// function spawns with no bindings; anything else (a func-typed
// variable load, an invoke) is an indirect spawn with no body here.
func spawnOf(v ssa.Value) (*ssa.Function, map[*ssa.FreeVar]ssa.Value) {
	switch t := v.(type) {
	case *ssa.MakeClosure:
		if fn, ok := t.Fn.(*ssa.Function); ok && fn != nil {
			bind := make(map[*ssa.FreeVar]ssa.Value, len(t.Bindings))
			for i, b := range t.Bindings {
				if i < len(fn.FreeVars) {
					bind[fn.FreeVars[i]] = b
				}
			}
			return fn, bind
		}
	case *ssa.Function:
		return t, nil
	}
	return nil, nil
}

// classify reports the diagnostic message for the anchor, or "" when no
// tracked value escapes, the parent-use refinement silences every
// escape, or all later parent-side uses are ordered after
// synchronization the rule recognizes.
func classify(a anchor, syncs []syncPoint) string {
	report := false
	anyMethod := false
	seen := map[ssa.Value]bool{}
	for _, e := range a.escapes {
		if seen[e.root] {
			continue
		}
		seen[e.root] = true
		uses := laterUses(e.root, a.instr)
		if len(uses) == 0 {
			continue
		}
		if !allSynchronized(uses, a, e.root, syncs) {
			report = true
			anyMethod = anyMethod || e.method
		}
	}
	if !report {
		return ""
	}
	switch {
	case a.kind == anchorSend:
		return "Conn sent to another goroutine"
	case anyMethod:
		return "Method call started as a goroutine"
	default:
		return "Conn captured by a goroutine"
	}
}

// allSynchronized reports whether every later parent-side use is ordered
// after a synchronization point tied to the spawned goroutine (design.md
// D7). Unrecognized patterns (weak waits, a done channel passed as an
// argument, select arms) leave the use unsynchronized and the report
// stands.
func allSynchronized(uses []ssa.Instruction, a anchor, root ssa.Value, syncs []syncPoint) bool {
	for _, u := range uses {
		ok := false
		for _, s := range syncs {
			if !afterAnchor(s.instr, a.instr) {
				continue
			}
			if !beforeUse(s.instr, u) {
				continue
			}
			if s.matches(a, root) {
				ok = true
				break
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// afterAnchor reports whether the synchronization point may run after
// the anchor instruction: later in the same block, or in a block
// reachable from the anchor's successors.
func afterAnchor(s, anchor ssa.Instruction) bool {
	sb, ab := s.Block(), anchor.Block()
	if sb == nil || ab == nil {
		return false
	}
	if sb == ab {
		return instructionIndex(sb, s) > instructionIndex(ab, anchor)
	}
	return reachableAfterSpawn(ab, nil)[sb]
}

// beforeUse reports whether the synchronization point is ordered before
// the use: earlier in the same block, or dominating the use's block (on
// every path to it).
func beforeUse(s, use ssa.Instruction) bool {
	sb, ub := s.Block(), use.Block()
	if sb == nil || ub == nil {
		return false
	}
	if sb == ub {
		return instructionIndex(sb, s) < instructionIndex(ub, use)
	}
	return rulesutil.Dominates(sb, ub)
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
	} else if spawn, bind := spawnOf(c.Value); spawn != nil && bind != nil {
		for _, e := range captureEscapes(spawn, bind) {
			if !seen[e.root] {
				seen[e.root] = true
				out = append(out, e)
			}
		}
	} else if fn, ok := c.Value.(*ssa.Function); ok {
		if fn.Signature != nil && fn.Signature.Recv() != nil {
			// Static method call on a concrete receiver: the
			// receiver is Args[0].
			isMethodCall = true
		}
	}
	for _, a := range c.Args {
		add(a, isMethodCall)
	}
	return out
}

// captureEscapes returns the tracked values the spawned function
// literal captures: MakeClosure bindings whose free variable is used in
// the body (design.md D1 path a).
func captureEscapes(fn *ssa.Function, bind map[*ssa.FreeVar]ssa.Value) []escape {
	if fn == nil || len(bind) == 0 {
		return nil
	}
	var out []escape
	seen := map[ssa.Value]bool{}
	for fv, bound := range bind {
		if !freeVarUsed(fn, fv) {
			continue
		}
		root := trackedRoot(bound)
		if root == nil || seen[root] {
			continue
		}
		seen[root] = true
		out = append(out, escape{root: root})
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

// laterUses implements the parent-use refinement and returns the
// referrers of root that may run after the anchor instruction — a use in
// the anchor's block at a later index, or in a block reachable from the
// anchor's successors without re-entering the block that DEFINES the
// root (reaching a use only through the defining block means the
// definition re-executed first, so the use belongs to the next instance
// of the variable).
func laterUses(root ssa.Value, instr ssa.Instruction) []ssa.Instruction {
	refs := root.Referrers() // *[]Instruction, may be nil
	if refs == nil {
		return nil
	}
	ib := instr.Block()
	if ib == nil {
		return nil
	}
	iIdx := instructionIndex(ib, instr)
	if iIdx < 0 {
		return nil
	}
	defBlock := rootDefBlock(root)
	_, rootIsAlloc := root.(*ssa.Alloc)
	reach := reachableAfterSpawn(ib, defBlock)
	var out []ssa.Instruction
	for _, ref := range *refs {
		// For an Alloc slot only the use shapes that matter count:
		// loads, stores (including re-assignment) and the
		// MakeClosure binding the slot. For a lifted value every
		// referrer is a consumer of the value (call, go, defer,
		// interface conversion, phi, ...).
		var use ssa.Instruction
		switch r := ref.(type) {
		case *ssa.UnOp, *ssa.Store, *ssa.MakeClosure:
			use = r
		default:
			if rootIsAlloc {
				continue
			}
			use = ref
		}
		rb := use.Block()
		if rb == nil {
			continue
		}
		if rb == ib && instructionIndex(rb, ref) > iIdx {
			out = append(out, ref)
			continue
		}
		if rb != defBlock && reach[rb] {
			out = append(out, ref)
		}
	}
	return out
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

// syncKind distinguishes the synchronization points the rule
// recognizes (design.md D7).
type syncKind int

const (
	syncWaitGroup syncKind = iota // WaitGroup.Wait tied to a Done in the body
	syncErrgroup                  // errgroup.Wait on the group that spawned the body
	syncRecv                      // unconditional receive of a done channel
)

// syncPoint is one synchronization instruction in the parent function
// with the address slot it is tied to (the WaitGroup or errgroup
// receiver, or the received channel).
type syncPoint struct {
	kind  syncKind
	instr ssa.Instruction
	slot  ssa.Value
}

// collectSyncs gathers the recognized synchronization points of fn:
// Wait calls on a *sync.WaitGroup or *errgroup.Group receiver, and
// unconditional channel receives. A select-arm receive is an Extract,
// not a plain UnOp receive, so it is never collected.
func collectSyncs(fn *ssa.Function) []syncPoint {
	var out []syncPoint
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			switch t := instr.(type) {
			case *ssa.Call:
				c := t.Common()
				if staticMethodName(c) != "Wait" {
					continue
				}
				recv := staticRecvOf(c)
				if recv == nil {
					continue
				}
				switch {
				case isWaitGroupType(recv.Type()):
					out = append(out, syncPoint{kind: syncWaitGroup, instr: t, slot: addrRoot(recv)})
				case isErrgroupType(recv.Type()):
					out = append(out, syncPoint{kind: syncErrgroup, instr: t, slot: addrRoot(recv)})
				}
			case *ssa.UnOp:
				if t.Op == token.ARROW {
					out = append(out, syncPoint{kind: syncRecv, instr: t, slot: addrRoot(t.X)})
				}
			}
		}
	}
	return out
}

// matches reports whether the synchronization point is tied to the
// anchor's spawn: a WaitGroup Wait needs a Done on the same slot in the
// spawned body, an errgroup Wait needs the spawn to be a Go call on the
// same group, and a receive needs the spawned body to close or send on
// the same channel (after its last use of the tracked value).
func (s syncPoint) matches(a anchor, root ssa.Value) bool {
	switch s.kind {
	case syncErrgroup:
		return a.kind == anchorGroupGo && a.group != nil && addrRoot(a.group) == s.slot
	case syncWaitGroup:
		return bodyCallsDone(a.spawn, bindResolve(a.bind), s.slot)
	case syncRecv:
		return channelSynchronized(a.spawn, bindResolve(a.bind), s.slot, root)
	}
	return false
}

// staticMethodName returns the callee name of a static or invoke call,
// or "" for builtins and func-value calls.
func staticMethodName(c *ssa.CallCommon) string {
	if c.IsInvoke() {
		return c.Method.Name()
	}
	if fn, ok := c.Value.(*ssa.Function); ok && fn != nil {
		return fn.Name()
	}
	return ""
}

// staticRecvOf returns the receiver value of a static method call
// (Args[0]) or an invoke call (Value), or nil when the call is not a
// method call.
func staticRecvOf(c *ssa.CallCommon) ssa.Value {
	if c.IsInvoke() {
		return c.Value
	}
	if fn, ok := c.Value.(*ssa.Function); ok && fn != nil {
		if fn.Signature == nil || fn.Signature.Recv() == nil {
			return nil
		}
	}
	if len(c.Args) > 0 {
		return c.Args[0]
	}
	return nil
}

// namedType reports whether t is a pointer to a named type from the
// given package path with the given name (identified by import path
// and type information only).
func namedType(t types.Type, pkgPath, name string) bool {
	pt, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	named, ok := pt.Elem().(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Name() == name && obj.Pkg() != nil && obj.Pkg().Path() == pkgPath
}

func isWaitGroupType(t types.Type) bool {
	return namedType(t, "sync", "WaitGroup")
}

func isErrgroupType(t types.Type) bool {
	return namedType(t, "golang.org/x/sync/errgroup", "Group")
}

// addrRoot resolves v to the address value backing it: the X of an
// address load, an Alloc slot or a FreeVar; other values map to
// themselves. Slot identity comparisons go through addrRoot.
func addrRoot(v ssa.Value) ssa.Value {
	switch t := v.(type) {
	case *ssa.UnOp:
		if t.Op == token.MUL {
			return addrRoot(t.X)
		}
	case *ssa.Alloc, *ssa.FreeVar:
		return v
	}
	return v
}

// resolveAddr resolves v to its parent-side slot through the
// free-variable bindings of the spawned body.
func resolveAddr(v ssa.Value, resolve map[ssa.Value]ssa.Value) ssa.Value {
	v = addrRoot(v)
	if fv, ok := v.(*ssa.FreeVar); ok {
		if p, found := resolve[fv]; found {
			return resolveAddr(p, resolve)
		}
	}
	return v
}

// bindResolve converts the anchor's free-var bindings to the resolution
// map used by the spawned-body walks.
func bindResolve(bind map[*ssa.FreeVar]ssa.Value) map[ssa.Value]ssa.Value {
	res := make(map[ssa.Value]ssa.Value, len(bind))
	for fv, v := range bind {
		res[fv] = v
	}
	return res
}

// walkSpawn visits every instruction of the spawned body and its nested
// closures, extending resolve through MakeClosure bindings so free
// variables resolve to their parent-side slots.
func walkSpawn(fn *ssa.Function, resolve map[ssa.Value]ssa.Value, visit func(instr ssa.Instruction, resolve map[ssa.Value]ssa.Value)) {
	if fn == nil {
		return
	}
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			visit(instr, resolve)
			if mc, ok := instr.(*ssa.MakeClosure); ok {
				if inner, ok2 := mc.Fn.(*ssa.Function); ok2 && inner != nil {
					for i, bv := range mc.Bindings {
						if i < len(inner.FreeVars) {
							resolve[inner.FreeVars[i]] = bv
						}
					}
				}
			}
		}
	}
	for _, anon := range fn.AnonFuncs {
		walkSpawn(anon, resolve, visit)
	}
}

// bodyCallsDone reports whether the spawned body calls Done on the
// given WaitGroup slot (directly, deferred, or in a nested closure).
func bodyCallsDone(fn *ssa.Function, resolve map[ssa.Value]ssa.Value, slot ssa.Value) bool {
	if fn == nil {
		return false
	}
	found := false
	walkSpawn(fn, resolve, func(instr ssa.Instruction, res map[ssa.Value]ssa.Value) {
		if found {
			return
		}
		ci, ok := instr.(ssa.CallInstruction)
		if !ok {
			return
		}
		c := ci.Common()
		f, isFn := c.Value.(*ssa.Function)
		if !isFn || f == nil || f.Name() != "Done" {
			return
		}
		recv := staticRecvOf(c)
		if recv == nil || !isWaitGroupType(recv.Type()) {
			return
		}
		if resolveAddr(recv, res) == slot {
			found = true
		}
	})
	return found
}

// channelSynchronized reports whether the spawned body signals
// completion on the channel slot: a close or send tied to the slot, and
// — for a non-deferred signal — no further use of the tracked value
// afterwards. A deferred close runs at body exit, after all body code.
func channelSynchronized(fn *ssa.Function, resolve map[ssa.Value]ssa.Value, slot, root ssa.Value) bool {
	if fn == nil {
		return false
	}
	suppressed := false
	walkSpawn(fn, resolve, func(instr ssa.Instruction, res map[ssa.Value]ssa.Value) {
		if suppressed {
			return
		}
		switch t := instr.(type) {
		case *ssa.Defer:
			if isCloseOf(t.Common(), res, slot) {
				suppressed = true
			}
		case *ssa.Call:
			if isCloseOf(t.Common(), res, slot) && !bodyUsesRootAfter(fn, resolve, root, t) {
				suppressed = true
			}
		case *ssa.Send:
			if resolveAddr(t.Chan, res) == slot && !bodyUsesRootAfter(fn, resolve, root, t) {
				suppressed = true
			}
		}
	})
	return suppressed
}

// isCloseOf reports whether the call is the close builtin on the given
// channel slot.
func isCloseOf(c *ssa.CallCommon, resolve map[ssa.Value]ssa.Value, slot ssa.Value) bool {
	bl, ok := c.Value.(*ssa.Builtin)
	if !ok || bl.Name() != "close" || len(c.Args) != 1 {
		return false
	}
	return resolveAddr(c.Args[0], resolve) == slot
}

// bodyUsesRootAfter reports whether the spawned body uses the tracked
// root — through its free-variable aliases, transitively — after the
// feed instruction: later in the feed's block or reachable from the
// feed's successors. A ready-signal body (signal first, uses of the
// value afterwards) keeps the parent use unsynchronized.
func bodyUsesRootAfter(fn *ssa.Function, resolve map[ssa.Value]ssa.Value, root ssa.Value, feed ssa.Instruction) bool {
	if fn == nil || feed == nil {
		return false
	}
	aliases := map[ssa.Value]bool{}
	for fv, v := range resolve {
		if _, isFv := fv.(*ssa.FreeVar); isFv && addrRoot(v) == root {
			aliases[fv] = true
		}
	}
	fb := feed.Block()
	fIdx := instructionIndex(fb, feed)
	reach := reachableAfterSpawn(fb, nil)
	found := false
	var walk func(fn *ssa.Function, aliases map[ssa.Value]bool)
	walk = func(fn *ssa.Function, aliases map[ssa.Value]bool) {
		if fn == nil || found {
			return
		}
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				refs := false
				for _, op := range instr.Operands(nil) {
					if *op != nil && aliases[*op] {
						refs = true
						break
					}
				}
				if refs && instr != feed {
					ub := instr.Block()
					if ub == fb && instructionIndex(ub, instr) > fIdx {
						found = true
						return
					}
					if ub != fb && reach[ub] {
						found = true
						return
					}
				}
			}
		}
		for _, anon := range fn.AnonFuncs {
			sub := map[ssa.Value]bool{}
			for k, v := range aliases {
				sub[k] = v
			}
			for _, b := range fn.Blocks {
				for _, instr := range b.Instrs {
					mc, ok := instr.(*ssa.MakeClosure)
					if !ok {
						continue
					}
					inner, ok2 := mc.Fn.(*ssa.Function)
					if !ok2 || inner != anon {
						continue
					}
					for i, bv := range mc.Bindings {
						if aliases[bv] && i < len(inner.FreeVars) {
							sub[inner.FreeVars[i]] = true
						}
					}
				}
			}
			walk(anon, sub)
		}
	}
	walk(fn, aliases)
	return found
}
