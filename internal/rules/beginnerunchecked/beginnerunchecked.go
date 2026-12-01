// Package beginnerunchecked implements the pgx-begin-err-unchecked rule:
// a tx value is used (a method is called on it) before the err returned
// by Begin is checked — a nil panic.
package beginnerunchecked

import (
	"go/ast"
	"go/token"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-begin-err-unchecked",
	Severity: analysis.SeverityHigh,
	Phase:    analysis.Phase1,
	Doc:      "a tx value is used before the err returned by Begin is checked",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#Conn.Begin",
}

func init() {
	rule.NewAnalyzer = func(cfg *analysis.Config) *goa.Analyzer {
		return newAnalyzer(cfg)
	}
	analysis.RegisterRule(rule)
}

func newAnalyzer(cfg *analysis.Config) *goa.Analyzer {
	return &goa.Analyzer{
		Name: rulesutil.AnalyzerName(rule.ID),
		Doc:  rule.Doc,
		Run: func(pass *goa.Pass) (interface{}, error) {
			run(pass)
			return nil, nil
		},
	}
}

func run(pass *goa.Pass) {
	for _, file := range pass.Files {
		for _, fn := range rulesutil.FindFuncDecls(file) {
			checkFunc(pass, fn)
		}
	}
}

func checkFunc(pass *goa.Pass, fn *ast.FuncDecl) {
	body := fn.Body
	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) == 0 {
		return
	}
	for _, tx := range txs {
		if txUsedBeforeErrCheck(body, tx) {
			pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
				"tx is used before the err returned by Begin is checked; check err first to avoid a nil panic"))
		}
	}
}

// txUsedBeforeErrCheck reports whether a method call on the tx variable
// occurs before the first check of the err variable paired with it in
// the Begin assignment.
func txUsedBeforeErrCheck(body *ast.BlockStmt, tx rulesutil.TxDecl) bool {
	errName := errNameOf(tx.Assign)
	if errName == "" {
		return false
	}
	firstCheck := firstErrCheckPos(body, errName, tx.Assign.Pos())
	firstUse := firstTxUsePos(body, tx.Ident.Name, tx.Assign.Pos())
	if firstUse == token.NoPos {
		return false
	}
	if firstCheck == token.NoPos {
		return true // used, err never checked
	}
	return firstUse < firstCheck
}

// errNameOf extracts the err identifier of `tx, err := ...`.
func errNameOf(assign *ast.AssignStmt) string {
	if len(assign.Lhs) < 2 {
		return ""
	}
	id, ok := assign.Lhs[1].(*ast.Ident)
	if !ok || id.Name == "_" {
		return ""
	}
	return id.Name
}

// firstErrCheckPos returns the position of the first `if err != nil`-style
// check of errName after declPos (if conditions, return statements).
func firstErrCheckPos(body *ast.BlockStmt, errName string, declPos token.Pos) token.Pos {
	first := token.NoPos
	ast.Inspect(body, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.IfStmt:
			if usesIdent(e.Cond, errName) && e.Pos() > declPos {
				if first == token.NoPos || e.Pos() < first {
					first = e.Pos()
				}
			}
		case *ast.ReturnStmt:
			for _, res := range e.Results {
				if usesIdent(res, errName) && e.Pos() > declPos {
					if first == token.NoPos || e.Pos() < first {
						first = e.Pos()
					}
				}
			}
		}
		return true
	})
	return first
}

// firstTxUsePos returns the position of the first method call on txName
// after declPos.
func firstTxUsePos(body *ast.BlockStmt, txName string, declPos token.Pos) token.Pos {
	first := token.NoPos
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || id.Name != txName {
			return true
		}
		if call.Pos() > declPos {
			if first == token.NoPos || call.Pos() < first {
				first = call.Pos()
			}
		}
		return true
	})
	return first
}

// usesIdent reports whether the expression references name.
func usesIdent(expr ast.Expr, name string) bool {
	found := false
	ast.Inspect(expr, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && id.Name == name {
			found = true
		}
		return !found
	})
	return found
}
