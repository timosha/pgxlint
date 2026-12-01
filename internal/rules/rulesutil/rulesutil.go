package rulesutil

import (
	"go/ast"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	goa "golang.org/x/tools/go/analysis"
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

// IsRollbackOn reports whether call is `<txName>.Rollback(...)`.
func IsRollbackOn(call *ast.CallExpr, txName string) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Rollback" {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == txName
}

// DeferredRollback reports whether the body defers a Rollback call on
// txName, directly or inside a deferred closure.
func DeferredRollback(body *ast.BlockStmt, txName string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		deferStmt, ok := n.(*ast.DeferStmt)
		if !ok {
			return true
		}
		if IsRollbackOn(deferStmt.Call, txName) {
			found = true
		}
		if closure, ok := deferStmt.Call.Fun.(*ast.FuncLit); ok {
			ast.Inspect(closure.Body, func(cn ast.Node) bool {
				if call, ok := cn.(*ast.CallExpr); ok && IsRollbackOn(call, txName) {
					found = true
				}
				return true
			})
		}
		return true
	})
	return found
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
