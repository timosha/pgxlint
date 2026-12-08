package rulesutil

import (
	"go/ast"
	"go/types"

	goa "golang.org/x/tools/go/analysis"
)

// ReceiverDependsOnLoop reports whether the receiver expression depends on
// the iteration variables of any enclosing loop: a range key/value, a
// classic for counter, or an identifier assigned inside a loop body from an
// expression that mentions such a variable (transitively, to a fixpoint).
// Such receivers change from iteration to iteration — the cross-shard
// fan-out pattern. Package names are never treated as data identifiers.
func ReceiverDependsOnLoop(pass *goa.Pass, recv ast.Expr, loops []ast.Node) bool {
	if recv == nil || len(loops) == 0 {
		return false
	}
	dep := map[string]bool{}
	for _, loop := range loops {
		for name := range loopVariables(loop) {
			dep[name] = true
		}
	}
	if len(dep) == 0 {
		return false
	}
	for _, loop := range loops {
		collectDependentAssignments(pass, LoopBody(loop), dep)
	}
	return mentions(recv, dep, pass)
}

// loopVariables returns the iteration variables of the loop: the range
// key/value identifiers or the identifiers declared and updated by the for
// header (init and post statements).
func loopVariables(loop ast.Node) map[string]bool {
	base := map[string]bool{}
	switch l := loop.(type) {
	case *ast.RangeStmt:
		addIdent(base, l.Key)
		addIdent(base, l.Value)
	case *ast.ForStmt:
		if init, ok := l.Init.(*ast.AssignStmt); ok {
			addLHSIdents(base, init)
		}
		if inc, ok := l.Post.(*ast.IncDecStmt); ok {
			addIdent(base, inc.X)
		}
		if post, ok := l.Post.(*ast.AssignStmt); ok {
			addLHSIdents(base, post)
		}
	}
	return base
}

func addLHSIdents(m map[string]bool, assign *ast.AssignStmt) {
	for _, lhs := range assign.Lhs {
		addIdent(m, lhs)
	}
}

func addIdent(m map[string]bool, expr ast.Expr) {
	if id, ok := expr.(*ast.Ident); ok && id.Name != "_" {
		m[id.Name] = true
	}
}

// LoopBody returns the body block of a for/range loop node; nil
// otherwise.
func LoopBody(loop ast.Node) *ast.BlockStmt {
	switch l := loop.(type) {
	case *ast.ForStmt:
		return l.Body
	case *ast.RangeStmt:
		return l.Body
	}
	return nil
}

// collectDependentAssignments adds to dep the identifiers assigned inside
// the loop body from expressions that mention identifiers already in dep,
// iterating to a fixpoint. Nested range headers propagate dependence to
// their key/value as well. An assignment to an index expression
// (`m[k] = ...`) propagates the dependence to the base identifier: the
// map contents change per iteration. Function-literal bodies are
// descended into: an assignment inside a closure captures the dependence
// of its free identifiers.
func collectDependentAssignments(pass *goa.Pass, body ast.Node, dep map[string]bool) {
	if body == nil {
		return
	}
	for changed := true; changed; {
		changed = false
		ast.Inspect(body, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.AssignStmt:
				depRhs := false
				for _, rhs := range s.Rhs {
					if mentions(rhs, dep, pass) {
						depRhs = true
						break
					}
				}
				if !depRhs {
					return true
				}
				for _, lhs := range s.Lhs {
					switch t := lhs.(type) {
					case *ast.Ident:
						if t.Name != "_" && !dep[t.Name] {
							dep[t.Name] = true
							changed = true
						}
					case *ast.IndexExpr:
						// `m[k] = ...` changes the contents of m on
						// every iteration: the dependence propagates
						// to the base identifier.
						if id, ok := t.X.(*ast.Ident); ok && id.Name != "_" && !dep[id.Name] {
							dep[id.Name] = true
							changed = true
						}
					}
				}
			case *ast.RangeStmt:
				if !mentions(s.X, dep, pass) {
					return true
				}
				for _, tgt := range []ast.Expr{s.Key, s.Value} {
					if id, ok := tgt.(*ast.Ident); ok && id.Name != "_" && !dep[id.Name] {
						dep[id.Name] = true
						changed = true
					}
				}
			}
			return true
		})
	}
}

// mentions reports whether the expression syntactically references an
// identifier whose name is in the set. Field selectors contribute only
// their base (the Sel identifier is a field name, not a variable
// reference); closure bodies are not descended into.
func mentions(expr ast.Expr, names map[string]bool, pass *goa.Pass) bool {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name != "_" && names[e.Name] && !isPkgName(pass, e)
	case *ast.SelectorExpr:
		return mentions(e.X, names, pass)
	case *ast.IndexExpr:
		return mentions(e.X, names, pass) || mentions(e.Index, names, pass)
	case *ast.IndexListExpr:
		for _, idx := range e.Indices {
			if mentions(idx, names, pass) {
				return true
			}
		}
		return false
	case *ast.CallExpr:
		if mentions(e.Fun, names, pass) {
			return true
		}
		for _, arg := range e.Args {
			if mentions(arg, names, pass) {
				return true
			}
		}
		return false
	case *ast.ParenExpr:
		return mentions(e.X, names, pass)
	case *ast.StarExpr:
		return mentions(e.X, names, pass)
	case *ast.UnaryExpr:
		return mentions(e.X, names, pass)
	case *ast.BinaryExpr:
		return mentions(e.X, names, pass) || mentions(e.Y, names, pass)
	case *ast.SliceExpr:
		return mentions(e.X, names, pass) || mentions(e.Low, names, pass) ||
			mentions(e.High, names, pass) || mentions(e.Max, names, pass)
	case *ast.TypeAssertExpr:
		return mentions(e.X, names, pass)
	case *ast.CompositeLit:
		if mentions(e.Type, names, pass) {
			return true
		}
		for _, elt := range e.Elts {
			if mentions(elt, names, pass) {
				return true
			}
		}
		return false
	case *ast.KeyValueExpr:
		return mentions(e.Key, names, pass) || mentions(e.Value, names, pass)
	case *ast.Ellipsis:
		return mentions(e.Elt, names, pass)
	}
	return false
}

func isPkgName(pass *goa.Pass, id *ast.Ident) bool {
	if pass == nil || pass.TypesInfo == nil {
		return false
	}
	obj := pass.TypesInfo.ObjectOf(id)
	if obj == nil {
		return false
	}
	_, ok := obj.(*types.PkgName)
	return ok
}
