package rulesutil

import (
	"go/ast"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	goa "golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/ssa"
)

// TxDecl describes a transaction variable opened by Begin in a function.
type TxDecl struct {
	Ident   *ast.Ident // the tx variable
	DeclPos int        // offset of the Begin assignment (assign.Pos())
	Assign  *ast.AssignStmt
}

// BeginTx identifies `x.Begin(ctx)` calls on pgx pool/conn types and
// returns the assignments' first LHS identifiers.
func BeginTxs(pass *goa.Pass, body *ast.BlockStmt) []TxDecl {
	var txs []TxDecl
	ast.Inspect(body, func(n ast.Node) bool {
		assign, ok := n.(*ast.AssignStmt)
		if !ok || len(assign.Lhs) < 1 || len(assign.Rhs) < 1 {
			return true
		}
		call, ok := assign.Rhs[0].(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Begin" {
			return true
		}
		recvType := analysis.SelectorRecvType(pass, sel)
		if recvType == nil {
			return true
		}
		if !IsBeginCapable(recvType) {
			return true
		}
		id, ok := assign.Lhs[0].(*ast.Ident)
		if !ok || id.Name == "_" {
			return true
		}
		txs = append(txs, TxDecl{Ident: id, DeclPos: int(assign.Pos()), Assign: assign})
		return true
	})
	return txs
}

// IsBeginCapable reports whether the type is a pgx type with a Begin
// method: *pgxpool.Pool, *pgx.Conn, *pgxpool.Conn.
func IsBeginCapable(t types.Type) bool {
	return analysis.IsPgxPool(t) || analysis.IsPgxConn(t) || analysis.IsPgxPoolConn(t)
}

// IsSQLRunner reports whether the type is a concrete pgx type with
// Query/QueryRow/Exec methods (or the pgx.Tx interface).
func IsSQLRunner(t types.Type) bool {
	if analysis.IsPgxPool(t) || analysis.IsPgxConn(t) || analysis.IsPgxPoolConn(t) {
		return true
	}
	if named, ok := t.(*types.Named); ok {
		if obj := named.Obj(); obj != nil && obj.Pkg() != nil && obj.Pkg().Path() == analysis.PathPgx && obj.Name() == "Tx" {
			return true
		}
	}
	return false
}

// ReturnedIdents collects identifier names appearing in return statements.
func ReturnedIdents(body *ast.BlockStmt) map[string]bool {
	m := map[string]bool{}
	ast.Inspect(body, func(n ast.Node) bool {
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, res := range ret.Results {
			if id, ok := res.(*ast.Ident); ok && id.Name != "_" {
				m[id.Name] = true
			}
		}
		return true
	})
	return m
}

// IsSelectorCallOn reports whether call is `<recvName>.<method>(...)`.
func IsSelectorCallOn(call *ast.CallExpr, recvName, method string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != method {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == recvName
}

// IsRollbackOn reports whether call is `<txName>.Rollback(...)`.
func IsRollbackOn(call *ast.CallExpr, txName string) bool {
	return IsSelectorCallOn(call, txName, "Rollback")
}

// DeferredSelectorCall reports whether the body defers a call of method
// on recvName, directly or inside a deferred closure.
func DeferredSelectorCall(body *ast.BlockStmt, recvName, method string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		deferStmt, ok := n.(*ast.DeferStmt)
		if !ok {
			return true
		}
		if IsSelectorCallOn(deferStmt.Call, recvName, method) {
			found = true
		}
		if closure, ok := deferStmt.Call.Fun.(*ast.FuncLit); ok {
			ast.Inspect(closure.Body, func(cn ast.Node) bool {
				if call, ok := cn.(*ast.CallExpr); ok && IsSelectorCallOn(call, recvName, method) {
					found = true
				}
				return true
			})
		}
		return true
	})
	return found
}

// DeferredRollback reports whether the body defers a Rollback call on
// txName, directly or inside a deferred closure.
func DeferredRollback(body *ast.BlockStmt, txName string) bool {
	return DeferredSelectorCall(body, txName, "Rollback")
}

// HasSelectorCall reports whether the body contains any call of method
// on recvName (deferred or not).
func HasSelectorCall(body *ast.BlockStmt, recvName, method string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if IsSelectorCallOn(call, recvName, method) {
			found = true
		}
		return !found
	})
	return found
}

// RenamesOf collects identifiers assigned from srcName (one level of
// `x := srcName`), up to depth levels.
func RenamesOf(body *ast.BlockStmt, srcName string, depth int) []string {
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
				names = append(names, RenamesOf(body, lhs.Name, depth-1)...)
			}
		}
		return true
	})
	return names
}

// SsaFuncFor finds the SSA function corresponding to an AST declaration
// by package member name (synthetic functions excluded); nil when the
// function has no SSA body.
func SsaFuncFor(pkg *ssa.Package, fn *ast.FuncDecl) *ssa.Function {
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

// UsesBeginFunc reports whether the body calls pgx.BeginFunc or
// pgx.BeginTxFunc (type-resolved via the pgx root package path).
func UsesBeginFunc(pass *goa.Pass, body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		switch sel.Sel.Name {
		case "BeginFunc", "BeginTxFunc":
		default:
			return true
		}
		if pkgIdent, ok := sel.X.(*ast.Ident); ok {
			if obj := pass.TypesInfo.ObjectOf(pkgIdent); obj != nil {
				if pkg, ok := obj.(*types.PkgName); ok && pkg.Imported().Path() == analysis.PathPgx {
					found = true
				}
			}
		}
		return true
	})
	return found
}

// AnalyzerName converts a rule ID (pgx-missing-rollback) into a valid
// go/analysis flag name (pgx_missing_rollback). The diagnostic message
// carries the canonical hyphenated ID.
func AnalyzerName(id string) string {
	out := []rune(id)
	for i, r := range out {
		if r == '-' {
			out[i] = '_'
		}
	}
	return string(out)
}

// FindFuncDecls returns all function declarations with bodies in a file
// (including methods).
func FindFuncDecls(file *ast.File) []*ast.FuncDecl {
	var fns []*ast.FuncDecl
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
			fns = append(fns, fn)
		}
	}
	return fns
}
