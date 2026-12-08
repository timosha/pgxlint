package rulesutil

import (
	"go/ast"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	goa "golang.org/x/tools/go/analysis"
)

// TrackedRows describes a pgx.Rows value found in a function body: the
// receiver expression, its identity object (for an identifier receiver,
// via pass.TypesInfo.ObjectOf) and the call that produced the value.
type TrackedRows struct {
	Recv ast.Expr      // the rows value as written (identifier or selector)
	Obj  types.Object  // identity of Recv when it is an *ast.Ident; nil otherwise
	Call *ast.CallExpr // the call that produced the value; nil when unknown
}

// RowsNextLoops returns each for statement under body whose condition is
// a `<x>.Next()` call on a pgx.Rows value. Nested func literals included.
func RowsNextLoops(pass *goa.Pass, body *ast.BlockStmt) []*ast.ForStmt {
	var loops []*ast.ForStmt
	ast.Inspect(body, func(n ast.Node) bool {
		forStmt, ok := n.(*ast.ForStmt)
		if !ok {
			return true
		}
		call, ok := forStmt.Cond.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Next" {
			return true
		}
		if !analysis.IsPgxRows(analysis.SelectorRecvType(pass, sel)) {
			return true
		}
		loops = append(loops, forStmt)
		return true
	})
	return loops
}

// RowsFromCalls returns the pgx.Rows values bound in body from a call:
// `rows, err := pool.Query(...)` assignments and var declarations whose
// value is a call. Blank identifiers and non-identifier bindings (fields)
// are not tracked; function parameters are handled by RowsParams.
func RowsFromCalls(pass *goa.Pass, body *ast.BlockStmt) []TrackedRows {
	var rows []TrackedRows
	ast.Inspect(body, func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.AssignStmt:
			for i, rhs := range node.Rhs {
				call, ok := rhs.(*ast.CallExpr)
				if !ok {
					continue
				}
				if id := boundIdent(node.Lhs, node.Rhs, i); id != nil && isPgxRowsIdent(pass, id) {
					rows = append(rows, TrackedRows{
						Recv: id,
						Obj:  pass.TypesInfo.ObjectOf(id),
						Call: call,
					})
				}
			}
		case *ast.ValueSpec:
			for i, rhs := range node.Values {
				call, ok := rhs.(*ast.CallExpr)
				if !ok {
					continue
				}
				if id := boundIdent(node.Names, node.Values, i); id != nil && isPgxRowsIdent(pass, id) {
					rows = append(rows, TrackedRows{
						Recv: id,
						Obj:  pass.TypesInfo.ObjectOf(id),
						Call: call,
					})
				}
			}
		}
		return true
	})
	return rows
}

// RowsParams returns the pgx.Rows values received as parameters of the
// function declaration: a function that accepts pgx.Rows owns closing it.
// Unnamed and blank parameters are not tracked; closure parameters are
// out of scope (only FuncDecls are analyzed).
func RowsParams(pass *goa.Pass, fn *ast.FuncDecl) []TrackedRows {
	var rows []TrackedRows
	if fn.Type == nil || fn.Type.Params == nil {
		return rows
	}
	for _, field := range fn.Type.Params.List {
		if !analysis.IsPgxRows(pass.TypesInfo.TypeOf(field.Type)) {
			continue
		}
		for _, name := range field.Names {
			if name.Name == "_" {
				continue
			}
			rows = append(rows, TrackedRows{
				Recv: name,
				Obj:  pass.TypesInfo.ObjectOf(name),
			})
		}
	}
	return rows
}

// boundIdent returns the identifier receiving the first result of the
// rhs expression at index i, or nil. A single multi-value call
// (`rows, err := call`) binds its first result to the first binding.
func boundIdent[T ast.Expr](lhs []T, rhs []ast.Expr, i int) *ast.Ident {
	var target ast.Expr
	switch {
	case len(rhs) == 1 && i == 0 && len(lhs) >= 1:
		target = lhs[0]
	case i < len(lhs):
		target = lhs[i]
	default:
		return nil
	}
	id, ok := target.(*ast.Ident)
	if !ok || id.Name == "_" {
		return nil
	}
	return id
}

// isPgxRowsIdent reports whether the identifier's type is pgx.Rows.
func isPgxRowsIdent(pass *goa.Pass, id *ast.Ident) bool {
	return analysis.IsPgxRows(pass.TypesInfo.TypeOf(id))
}

// RowsMethodCalled reports whether `<recv>.method(...)` is called
// anywhere under body, including nested func literals and defer
// statements. Identifiers match by type object (scope-aware), other
// expressions by AST node identity. A direct `defer rows.Err()` is not
// counted for "Err": the deferred call discards the error.
func RowsMethodCalled(pass *goa.Pass, body *ast.BlockStmt, recv ast.Expr, method string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if deferStmt, ok := n.(*ast.DeferStmt); ok && method == "Err" {
			if sel, ok := deferStmt.Call.Fun.(*ast.SelectorExpr); ok &&
				sel.Sel.Name == "Err" && sameValue(pass, sel.X, recv) {
				return false // the deferred Err() result is dropped: not a check
			}
		}
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != method {
			return true
		}
		if sameValue(pass, sel.X, recv) {
			found = true
			return false
		}
		return true
	})
	return found
}

// sameValue reports whether a and b denote the same rows value: two
// identifiers match by their type object (so a same-named variable in a
// sibling scope does not alias), anything else by AST node identity.
func sameValue(pass *goa.Pass, a, b ast.Expr) bool {
	ai, aok := a.(*ast.Ident)
	bi, bok := b.(*ast.Ident)
	if aok && bok {
		ao, bo := pass.TypesInfo.ObjectOf(ai), pass.TypesInfo.ObjectOf(bi)
		if ao != nil && bo != nil {
			return ao == bo
		}
		return ai.Name == bi.Name
	}
	return !aok && !bok && a == b
}

// collectorNames lists the pgx collector helpers that consume a Rows
// value and close it themselves (corpus/pgx/rows.go: ForEachRow,
// AppendRows, CollectRows, CollectOneRow, CollectExactlyOneRow all close
// the rows and check rows.Err() internally).
var collectorNames = map[string]bool{
	"AppendRows":           true,
	"CollectRows":          true,
	"CollectOneRow":        true,
	"CollectExactlyOneRow": true,
	"ForEachRow":           true,
}

// collectorRowsArg resolves the callee of call to a package-level function
// of the pgx package named in collectorNames and returns the index of its
// pgx.Rows parameter (the argument that receives the rows value), or -1.
// Resolution goes through types.Info, so import aliases, dot imports and
// in-package calls all resolve; methods and foreign namesakes are rejected.
func collectorRowsArg(pass *goa.Pass, call *ast.CallExpr) int {
	fun := call.Fun
	switch f := fun.(type) {
	case *ast.IndexExpr: // pgx.CollectRows[int](...)
		fun = f.X
	case *ast.IndexListExpr: // pgx.AppendRows[int, []int](...)
		fun = f.X
	}
	var obj types.Object
	switch f := fun.(type) {
	case *ast.SelectorExpr:
		obj = pass.TypesInfo.ObjectOf(f.Sel)
	case *ast.Ident:
		obj = pass.TypesInfo.ObjectOf(f)
	default:
		return -1
	}
	fn, ok := obj.(*types.Func)
	if !ok || fn.Pkg() == nil || fn.Pkg().Path() != analysis.PathPgx {
		return -1
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() != nil || !collectorNames[fn.Name()] {
		return -1
	}
	params := sig.Params()
	for i := 0; i < params.Len(); i++ {
		if analysis.IsPgxRows(params.At(i).Type()) {
			return i
		}
	}
	return -1
}

// IsCollectorCall reports whether call invokes a pgx collector helper
// (AppendRows, CollectRows, CollectOneRow, CollectExactlyOneRow,
// ForEachRow). Resolution is type-based, so qualified calls, explicit
// generic instantiation, dot imports and in-package calls all match.
func IsCollectorCall(pass *goa.Pass, call *ast.CallExpr) bool {
	return collectorRowsArg(pass, call) >= 0
}

// RowsPassedToCollector reports whether recv is passed as the rows
// argument of a pgx collector call anywhere under body.
func RowsPassedToCollector(pass *goa.Pass, body *ast.BlockStmt, recv ast.Expr) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		rowsIdx := collectorRowsArg(pass, call)
		if rowsIdx >= 0 && rowsIdx < len(call.Args) && sameValue(pass, call.Args[rowsIdx], recv) {
			found = true
			return false
		}
		return true
	})
	return found
}

// RowsEscapes reports whether the rows value leaves the function: it is
// referenced in a return statement (the close duty passes to the caller),
// stored into a composite literal, assigned to a field or index element,
// sent over a channel, or passed as an argument to a call (the callee
// owns closing it). A method call on the rows value (rows.Err(),
// rows.Scan(...)) is not a value use: only its arguments are.
func RowsEscapes(pass *goa.Pass, body *ast.BlockStmt, recv ast.Expr) bool {
	escapes := false
	ast.Inspect(body, func(n ast.Node) bool {
		if escapes {
			return false
		}
		switch node := n.(type) {
		case *ast.ReturnStmt:
			for _, res := range node.Results {
				if referencesRowsValue(pass, res, recv) {
					escapes = true
					return false
				}
			}
		case *ast.CompositeLit:
			if referencesRowsValue(pass, node, recv) {
				escapes = true
				return false
			}
		case *ast.AssignStmt:
			if !storesIntoElement(node.Lhs) {
				return true // a plain local alias is not an escape
			}
			for _, rhs := range node.Rhs {
				if referencesRowsValue(pass, rhs, recv) {
					escapes = true
					return false
				}
			}
		case *ast.SendStmt:
			if referencesRowsValue(pass, node.Value, recv) {
				escapes = true
				return false
			}
		case *ast.CallExpr:
			// Passing the rows as a call argument transfers the close
			// duty to the callee — a plain statement call helper(rows)
			// included. A method call on the rows value itself is a use,
			// not a transfer: referencesRowsValue skips the receiver
			// position.
			for _, arg := range node.Args {
				if referencesRowsValue(pass, arg, recv) {
					escapes = true
					return false
				}
			}
		}
		return true
	})
	return escapes
}

// storesIntoElement reports whether any assignment target is a selector
// or index expression, i.e. a field or element store rather than a plain
// local variable.
func storesIntoElement(lhs []ast.Expr) bool {
	for _, target := range lhs {
		switch target.(type) {
		case *ast.SelectorExpr, *ast.IndexExpr:
			return true
		}
	}
	return false
}

// referencesRowsValue reports whether expr references the rows value
// recv. A method call on the rows value (rows.Err(), rows.Scan(...))
// uses its result, not the value itself: the receiver position is
// skipped, the arguments are still walked.
func referencesRowsValue(pass *goa.Pass, expr ast.Expr, recv ast.Expr) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if found {
			return false
		}
		switch node := n.(type) {
		case *ast.Ident:
			if sameValue(pass, node, recv) {
				found = true
				return false
			}
		case *ast.CallExpr:
			if sel, ok := node.Fun.(*ast.SelectorExpr); ok && sameValue(pass, sel.X, recv) {
				for _, arg := range node.Args {
					if referencesRowsValue(pass, arg, recv) {
						found = true
						return false
					}
				}
				return false // the receiver position is not a value use
			}
		}
		return true
	})
	return found
}
