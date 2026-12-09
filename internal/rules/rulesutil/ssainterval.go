package rulesutil

import (
	"golang.org/x/tools/go/ssa"
)

// Dominates reports whether block a dominates block b in the SSA
// control-flow graph: a is an ancestor of b in the dominator tree,
// including a == b (a block dominates itself).
func Dominates(a, b *ssa.BasicBlock) bool {
	for d := b; d != nil; d = d.Idom() {
		if d == a {
			return true
		}
	}
	return false
}

// DominatedByAny reports whether b is dominated by any of the blocks.
func DominatedByAny(b *ssa.BasicBlock, blocks map[*ssa.BasicBlock]bool) bool {
	for d := b; d != nil; d = d.Idom() {
		if blocks[d] {
			return true
		}
	}
	return false
}

// BlockOf returns the block containing the value's definition. A value
// that is not an instruction (a parameter) belongs to the entry block of
// fn; ok is false when there is no such block.
func BlockOf(fn *ssa.Function, v ssa.Value) (*ssa.BasicBlock, bool) {
	if instr, ok := v.(ssa.Instruction); ok {
		return instr.Block(), true
	}
	if fn == nil || len(fn.Blocks) == 0 {
		return nil, false
	}
	// Parameters belong to the entry block.
	return fn.Blocks[0], true
}

// SameValue reports whether v is target or derived from it (interface
// conversions, address loads). Both sides are normalized through address
// loads (*ssa.UnOp), so a package-level variable used as a receiver in
// one call and as an argument in another compares equal.
func SameValue(v, target ssa.Value) bool {
	return v == target || sameValueFrom(v, target) || sameValueFrom(target, v)
}

// sameValueFrom reports whether v is derived from target.
func sameValueFrom(v, target ssa.Value) bool {
	if v == target {
		return true
	}
	switch c := v.(type) {
	case *ssa.ChangeInterface:
		return sameValueFrom(c.X, target)
	case *ssa.MakeInterface:
		return sameValueFrom(c.X, target)
	case *ssa.UnOp:
		// A load of the same address (e.g. a package-level variable)
		// is the same value: compare the loaded address.
		if t, ok := target.(*ssa.UnOp); ok {
			return sameValueAddr(c.X, t.X)
		}
		return sameValueFrom(c.X, target)
	}
	return false
}

// sameValueAddr reports whether two load addresses are the same value.
func sameValueAddr(a, b ssa.Value) bool {
	if a == b {
		return true
	}
	if au, ok := a.(*ssa.UnOp); ok {
		return sameValueAddr(au.X, b)
	}
	if bu, ok := b.(*ssa.UnOp); ok {
		return sameValueAddr(a, bu.X)
	}
	return false
}
