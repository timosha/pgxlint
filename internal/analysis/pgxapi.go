package analysis

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Well-known pgx v5 import paths (pgxlint never imports pgx itself: D9).
const (
	PathPgx      = "github.com/jackc/pgx/v5"
	PathPgxPool  = "github.com/jackc/pgx/v5/pgxpool"
	PathPgxConn  = "github.com/jackc/pgx/v5/pgconn"
	PathPgxType  = "github.com/jackc/pgx/v5/pgtype"
	PathStdlib   = "github.com/jackc/pgx/v5/stdlib"
	PathPgxV4    = "github.com/jackc/pgx/v4"
	PathDatabase = "database/sql"
)

// PkgOf resolves the import path of an ast.ImportSpec, honoring import
// aliases.
func PkgOf(spec *ast.ImportSpec) string {
	path, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return spec.Path.Value
	}
	return path
}

// IsPgxV5Import reports whether the import path belongs to pgx v5.
func IsPgxV5Import(path string) bool {
	return path == PathPgx || strings.HasPrefix(path, PathPgx+"/")
}

// IsPgxV4Import reports whether the import path belongs to pgx v4.
func IsPgxV4Import(path string) bool {
	return path == PathPgxV4 || strings.HasPrefix(path, PathPgxV4+"/")
}

// TypeIsPgxNamed reports whether the type is a named type from the given
// pgx import path (e.g. github.com/jackc/pgx/v5). Import aliases and type
// aliases are resolved by the type-checker, so a check on the package path
// is alias-proof (D2).
func TypeIsPgxNamed(t types.Type, pgxPath, name string) bool {
	if t == nil {
		return false
	}
	named, ok := t.(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	if obj == nil || obj.Pkg() == nil {
		return false
	}
	return obj.Pkg().Path() == pgxPath && obj.Name() == name
}

// TypeIsPgxPtrNamed reports whether the type is *X where X is a named type
// from the given pgx import path.
func TypeIsPgxPtrNamed(t types.Type, pgxPath, name string) bool {
	ptr, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	return TypeIsPgxNamed(ptr.Elem(), pgxPath, name)
}

// IsPgxTx reports whether the type is pgx.Tx (interface) from pgx/v5.
func IsPgxTx(t types.Type) bool { return TypeIsPgxNamed(t, PathPgx, "Tx") }

// IsPgxPool reports whether the type is *pgxpool.Pool.
func IsPgxPool(t types.Type) bool { return TypeIsPgxPtrNamed(t, PathPgxPool, "Pool") }

// IsPgxConn reports whether the type is *pgx.Conn.
func IsPgxConn(t types.Type) bool { return TypeIsPgxPtrNamed(t, PathPgx, "Conn") }

// IsPgxPoolConn reports whether the type is *pgxpool.Conn.
func IsPgxPoolConn(t types.Type) bool { return TypeIsPgxPtrNamed(t, PathPgxPool, "Conn") }

// IsPgxBatch reports whether the type is pgx.Batch.
func IsPgxBatch(t types.Type) bool { return TypeIsPgxNamed(t, PathPgx, "Batch") }

// IsPgxBatchResults reports whether the type is pgx.BatchResults.
func IsPgxBatchResults(t types.Type) bool { return TypeIsPgxNamed(t, PathPgx, "BatchResults") }

// IsPgxRows reports whether the type is pgx.Rows.
func IsPgxRows(t types.Type) bool { return TypeIsPgxNamed(t, PathPgx, "Rows") }

// IsPgxRow reports whether the type is pgx.Row.
func IsPgxRow(t types.Type) bool { return TypeIsPgxNamed(t, PathPgx, "Row") }

// IsPgxIdentifier reports whether the type is pgx.Identifier.
func IsPgxIdentifier(t types.Type) bool { return TypeIsPgxNamed(t, PathPgx, "Identifier") }

// PgxErrorSentinels lists pgx error sentinel objects (path#name).
var PgxErrorSentinels = map[string]bool{
	PathPgx + ".ErrNoRows":       true,
	PathPgx + ".ErrTxClosed":     true,
	PathPgx + ".ErrInvalidDB":    true,
	PathPgx + ".ErrPGXNone":      true,
	PathPgxConn + ".ErrSSLOff":   true,
	PathPgxConn + ".ErrConnBusy": true,
}

// IsPgxErrorSentinelPath reports whether the "import.path.Name" string
// identifies a known pgx error sentinel variable (e.g.
// "github.com/jackc/pgx/v5.ErrNoRows").
func IsPgxErrorSentinelPath(pathDotName string) bool {
	return PgxErrorSentinels[pathDotName]
}

// IsPgxErrorSentinel reports whether the object is a known pgx error
// sentinel variable (e.g. pgx.ErrNoRows).
func IsPgxErrorSentinel(obj types.Object) bool {
	if obj == nil {
		return false
	}
	pkg := obj.Pkg()
	if pkg == nil {
		return false
	}
	return PgxErrorSentinels[pkg.Path()+"."+obj.Name()]
}

// IsPgxSentinelType reports whether the type of an object is one of the pgx
// sentinel error types (error interface implementations declared in pgx).
// Used as a fallback when the object is aliased.
func IsPgxSentinelType(t types.Type) bool {
	if t == nil {
		return false
	}
	named, ok := t.(*types.Named)
	if !ok || named.Obj() == nil || named.Obj().Pkg() == nil {
		return false
	}
	p := named.Obj().Pkg().Path()
	return p == PathPgx || p == PathPgxConn
}

// SelectorRecvType resolves the type of the receiver of a selector
// expression, or nil.
func SelectorRecvType(pass *analysis.Pass, sel *ast.SelectorExpr) types.Type {
	if sel.Sel == nil {
		return nil
	}
	if id, ok := sel.X.(*ast.Ident); ok {
		if obj := pass.TypesInfo.ObjectOf(id); obj != nil {
			return obj.Type()
		}
	}
	return pass.TypesInfo.TypeOf(sel.X)
}

// MethodOnPgxType reports whether sel.X has the given method defined on a
// pgx type (pgx.Tx, *pgxpool.Pool, ...). It resolves through the
// type-checker, so user interfaces (the Querier pattern) that merely embed
// or duplicate pgx methods do not match unless the underlying type is pgx.
func MethodOnPgxType(pass *analysis.Pass, sel *ast.SelectorExpr, pgxPath, typeName, method string) bool {
	t := SelectorRecvType(pass, sel)
	if t == nil {
		return false
	}
	// Resolve pointer receivers transparently.
	obj, _, indirect := types.LookupFieldOrMethod(t, true, pass.Pkg, method)
	if obj == nil {
		return false
	}
	fn, ok := obj.(*types.Func)
	if !ok {
		return false
	}
	_ = indirect
	recvType := fn.Type()
	sig, ok := recvType.(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	recv := sig.Recv().Type()
	if ptr, ok := recv.(*types.Pointer); ok {
		recv = ptr.Elem()
	}
	return TypeIsPgxNamed(recv, pgxPath, typeName)
}

// CallArgs returns the argument expressions of a call.
func CallArgs(call *ast.CallExpr) []ast.Expr { return call.Args }

// StringLitValue resolves a string literal (or identical-type concat chain
// of literals) to its constant value; ok=false when the expression is not a
// string literal or a concatenation of literals.
func StringLitValue(expr ast.Expr) (s string, ok bool) {
	switch e := expr.(type) {
	case *ast.BasicLit:
		if e.Kind != token.STRING {
			return "", false
		}
		v, err := strconv.Unquote(e.Value)
		if err != nil {
			return "", false
		}
		return v, true
	case *ast.BinaryExpr:
		if e.Op != token.ADD {
			return "", false
		}
		l, lok := StringLitValue(e.X)
		r, rok := StringLitValue(e.Y)
		if !lok || !rok {
			return "", false
		}
		return l + r, true
	}
	return "", false
}

// FuncName returns a printable callee description for diagnostics.
func FuncName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.IndexExpr:
		return FuncName(e.X)
	case *ast.IndexListExpr:
		return FuncName(e.X)
	}
	return "<expr>"
}

// Diagnosticf formats a diagnostic message with the rule ID prefix and
// severity, per the severity mechanics of D8 (no severity field exists on
// analysis.Diagnostic).
func Diagnosticf(rule *Rule, pos token.Pos, format string, args ...any) analysis.Diagnostic {
	msg := fmt.Sprintf(format, args...)
	return analysis.Diagnostic{
		Pos:     pos,
		Message: fmt.Sprintf("[%s] %s: %s", rule.ID, rule.Severity, msg),
	}
}
