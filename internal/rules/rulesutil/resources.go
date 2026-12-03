package rulesutil

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

// ResourceDecl describes a resource value assigned from a method call
// that must be paired with a releasing method call (SendBatch→Close,
// Acquire→Release).
type ResourceDecl struct {
	Ident  *ast.Ident
	Assign *ast.AssignStmt
}

// SamePackageFuncDecls maps the function objects of a file to their
// declarations (for the intra-package "released by callee" check).
func SamePackageFuncDecls(pass *goa.Pass, file *ast.File) map[*types.Func]*ast.FuncDecl {
	m := map[*types.Func]*ast.FuncDecl{}
	for _, decl := range file.Decls {
		fd, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		if obj, ok := pass.TypesInfo.ObjectOf(fd.Name).(*types.Func); ok {
			m[obj] = fd
		}
	}
	return m
}

// UnclosedResources reports the positions of resource assignments that
// are not released on every path: the value is neither returned
// (ownership escapes), defer-released, released by a same-package
// callee, nor closed on every SSA control-flow path.
//
// collect finds the assignments: `x := recv.<acquireMethod>(...)` where
// recv passes recvCheck and the declared type of x passes typeCheck.
// releaseMethod is "Close" or "Release".
func UnclosedResources(
	pass *goa.Pass,
	pkg *ssa.Package,
	fn *ast.FuncDecl,
	funcDecls map[*types.Func]*ast.FuncDecl,
	collect func(pass *goa.Pass, body *ast.BlockStmt) []ResourceDecl,
	releaseMethod string,
) []token.Pos {
	body := fn.Body
	if body == nil {
		return nil
	}

	resources := collect(pass, body)
	if len(resources) == 0 {
		return nil
	}

	returned := ReturnedIdents(body)
	var unclosed []token.Pos

	for _, res := range resources {
		names := append([]string{res.Ident.Name}, RenamesOf(body, res.Ident.Name, 2)...)

		// Ownership escapes via return: the caller releases (out of
		// scope for per-package analysis).
		if anyReturned(returned, names) {
			continue
		}

		// Ownership escapes into a composite literal (e.g. a wrapper
		// struct that takes over the release duty): per-package
		// analysis cannot follow the field.
		if storedInComposite(body, names) {
			continue
		}

		// Release via defer (direct or in a deferred closure) covers
		// every exit path.
		if anyDeferred(body, names, releaseMethod) {
			continue
		}

		// Ownership transfer to a same-package function that releases it.
		if releasedByCallee(pass, body, names, releaseMethod, funcDecls) {
			continue
		}

		// Exact path analysis: an exit path avoiding all release calls?
		if pathToExitAvoidingRelease(pass, pkg, fn, res, names, releaseMethod) {
			unclosed = append(unclosed, res.Assign.Pos())
		}
	}
	return unclosed
}

func anyReturned(returned map[string]bool, names []string) bool {
	for _, n := range names {
		if returned[n] {
			return true
		}
	}
	return false
}

// storedInComposite reports whether any of the names appears as a value
// inside a composite literal (e.g. `&poolBatchResults{br: br}`) — the
// value is stored into a structure that takes over the release duty.
func storedInComposite(body *ast.BlockStmt, names []string) bool {
	nameSet := map[string]bool{}
	for _, n := range names {
		nameSet[n] = true
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		lit, ok := n.(*ast.CompositeLit)
		if !ok {
			return true
		}
		for _, elt := range lit.Elts {
			if kv, ok := elt.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Value.(*ast.Ident); ok && nameSet[id.Name] {
					found = true
					return false
				}
				continue
			}
			if id, ok := elt.(*ast.Ident); ok && nameSet[id.Name] {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func anyDeferred(body *ast.BlockStmt, names []string, method string) bool {
	for _, n := range names {
		if DeferredSelectorCall(body, n, method) {
			return true
		}
	}
	return false
}

// releasedByCallee reports whether one of the names is passed as an
// argument to a same-package function whose body releases the
// corresponding parameter (intra-package "released by callee").
func releasedByCallee(pass *goa.Pass, body *ast.BlockStmt, names []string, method string, funcDecls map[*types.Func]*ast.FuncDecl) bool {
	nameSet := map[string]bool{}
	for _, n := range names {
		nameSet[n] = true
	}

	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		// Only plain identifier callees (same-package functions).
		id, ok := call.Fun.(*ast.Ident)
		if !ok {
			return true
		}
		obj, ok := pass.TypesInfo.ObjectOf(id).(*types.Func)
		if !ok || obj.Pkg() != pass.Pkg {
			return true
		}
		calleeDecl, ok := funcDecls[obj]
		if !ok || calleeDecl.Body == nil || calleeDecl.Type.Params == nil {
			return true
		}
		// Map argument position to parameter name.
		for argIdx, arg := range call.Args {
			argID, ok := arg.(*ast.Ident)
			if !ok || !nameSet[argID.Name] {
				continue
			}
			params := calleeDecl.Type.Params.List
			pos := 0
			for _, p := range params {
				pnames := p.Names
				if len(pnames) == 0 {
					// Unnamed parameter: cannot match; conservatively
					// assume the value is released by the callee.
					found = true
					return false
				}
				if pos+len(pnames) <= argIdx {
					pos += len(pnames)
					continue
				}
				paramName := pnames[argIdx-pos].Name
				if paramName != "_" && HasSelectorCall(calleeDecl.Body, paramName, method) {
					found = true
				}
				break
			}
		}
		return true
	})
	return found
}

// errGuardReturnLines returns the source lines of return statements
// inside the error guard that immediately follows the acquire
// assignment (`conn, err := pool.Acquire(ctx)` followed by
// `if err != nil { return ... }`): exiting there means the acquire
// failed and no resource was handed out, so no release is owed.
func errGuardReturnLines(fset *token.FileSet, body *ast.BlockStmt, res ResourceDecl, errName string) map[int]bool {
	lines := map[int]bool{}
	if errName == "" {
		return lines
	}
	ast.Inspect(body, func(n ast.Node) bool {
		list, ok := n.(*ast.BlockStmt)
		if !ok {
			return true
		}
		for i, stmt := range list.List {
			if stmt != ast.Stmt(res.Assign) {
				continue
			}
			if i+1 >= len(list.List) {
				continue
			}
			ifStmt, ok := list.List[i+1].(*ast.IfStmt)
			if !ok || ifStmt.Else != nil {
				continue
			}
			bin, ok := ifStmt.Cond.(*ast.BinaryExpr)
			if !ok || bin.Op != token.NEQ {
				continue
			}
			x, ok1 := bin.X.(*ast.Ident)
			y, ok2 := bin.Y.(*ast.Ident)
			if !ok1 || !ok2 || x.Name != errName || y.Name != "nil" {
				continue
			}
			ast.Inspect(ifStmt.Body, func(rn ast.Node) bool {
				if ret, ok := rn.(*ast.ReturnStmt); ok {
					lines[fset.Position(ret.Pos()).Line] = true
				}
				return true
			})
		}
		return true
	})
	return lines
}

// blockLine returns the source line of the block's first positioned
// instruction, or 0.
func blockLine(fset *token.FileSet, b *ssa.BasicBlock) int {
	for _, instr := range b.Instrs {
		if p := instr.Pos(); p != token.NoPos {
			return fset.Position(p).Line
		}
	}
	return 0
}

// pathToExitAvoidingRelease reports whether the SSA control-flow graph
// has a path from the resource definition block to an exit block that
// avoids every block containing a release call on the value (or a
// rename).
func pathToExitAvoidingRelease(
	pass *goa.Pass,
	pkg *ssa.Package,
	fn *ast.FuncDecl,
	res ResourceDecl,
	names []string,
	releaseMethod string,
) bool {
	ssaFn := SsaFuncFor(pkg, fn)
	if ssaFn == nil || len(ssaFn.Blocks) == 0 {
		// No SSA body: fall back to the conservative AST check — any
		// release call anywhere counts as handling.
		for _, n := range names {
			if HasSelectorCall(fn.Body, n, releaseMethod) {
				return false
			}
		}
		return true
	}

	fset := pass.Fset

	// The error guard immediately after the acquire: exits there are not
	// leaks (the acquire failed, nothing was handed out).
	var errName string
	if len(res.Assign.Lhs) == 2 {
		if id, ok := res.Assign.Lhs[1].(*ast.Ident); ok {
			errName = id.Name
		}
	}
	exemptLines := errGuardReturnLines(fset, fn.Body, res, errName)

	// Release call lines (AST), matched against SSA call positions by
	// line.
	releaseLines := map[int]bool{}
	for _, n := range names {
		ast.Inspect(fn.Body, func(nn ast.Node) bool {
			call, ok := nn.(*ast.CallExpr)
			if !ok {
				return true
			}
			if IsSelectorCallOn(call, n, releaseMethod) {
				releaseLines[fset.Position(call.Pos()).Line] = true
			}
			return true
		})
	}

	// Def block: the block of the acquiring call.
	var defBlock *ssa.BasicBlock
	for _, b := range ssaFn.Blocks {
		for _, instr := range b.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}
			if call.Pos() != token.NoPos && fset.Position(call.Pos()).Line == fset.Position(res.Assign.Pos()).Line {
				defBlock = b
			}
		}
	}
	if defBlock == nil {
		defBlock = ssaFn.Blocks[0]
	}

	// Blocks containing a release call.
	releaseBlocks := map[*ssa.BasicBlock]bool{}
	for _, b := range ssaFn.Blocks {
		for _, instr := range b.Instrs {
			call, ok := instr.(*ssa.Call)
			if !ok {
				continue
			}
			if releaseLines[fset.Position(call.Pos()).Line] {
				releaseBlocks[b] = true
			}
		}
	}

	// DFS from the def block to any exit block avoiding release blocks.
	visited := map[*ssa.BasicBlock]bool{}
	var dfs func(b *ssa.BasicBlock) bool
	dfs = func(b *ssa.BasicBlock) bool {
		if b == nil || visited[b] {
			return false
		}
		visited[b] = true
		if releaseBlocks[b] && b != defBlock {
			return false
		}
		if b != defBlock && len(b.Succs) == 0 {
			// An exit reached without a release: a leak, unless this is
			// the acquire-failure guard exit (nothing was handed out).
			return !exemptLines[blockLine(fset, b)]
		}
		for _, succ := range b.Succs {
			if dfs(succ) {
				return true
			}
		}
		return false
	}
	// The def block itself may be an exit (straight-line return right
	// after the acquire without a release).
	if !releaseBlocks[defBlock] {
		for _, succ := range defBlock.Succs {
			if dfs(succ) {
				return true
			}
		}
		if len(defBlock.Succs) == 0 {
			return true
		}
	}
	return false
}

// CollectMethodAssignments builds a collect function for
// UnclosedResources: it matches `x := recv.<method>(...)` or
// `x, err := recv.<method>(...)` where recv passes recvCheck and the
// declared type of x (the first LHS identifier) passes typeCheck.
func CollectMethodAssignments(
	method string,
	recvCheck func(types.Type) bool,
	typeCheck func(types.Type) bool,
) func(pass *goa.Pass, body *ast.BlockStmt) []ResourceDecl {
	return func(pass *goa.Pass, body *ast.BlockStmt) []ResourceDecl {
		var out []ResourceDecl
		ast.Inspect(body, func(n ast.Node) bool {
			assign, ok := n.(*ast.AssignStmt)
			if !ok || len(assign.Rhs) != 1 {
				return true
			}
			// One value (SendBatch) or a (value, err) pair (Acquire).
			if len(assign.Lhs) != 1 && len(assign.Lhs) != 2 {
				return true
			}
			id, ok := assign.Lhs[0].(*ast.Ident)
			if !ok || id.Name == "_" {
				return true
			}
			t := pass.TypesInfo.TypeOf(id)
			if t == nil || !typeCheck(t) {
				return true
			}
			call, ok := assign.Rhs[0].(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != method {
				return true
			}
			recv := analysis.SelectorRecvType(pass, sel)
			if recv == nil || !recvCheck(recv) {
				return true
			}
			out = append(out, ResourceDecl{Ident: id, Assign: assign})
			return true
		})
		return out
	}
}

// IsPgxTxInterface reports whether the type is the pgx.Tx interface from
// the pgx root package.
func IsPgxTxInterface(t types.Type) bool {
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	return obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == analysis.PathPgx && obj.Name() == "Tx"
}
