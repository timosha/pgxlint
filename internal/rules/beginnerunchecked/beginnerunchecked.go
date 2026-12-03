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
	Example: &analysis.RuleExample{
		Bad: `func work(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx) // ← pgx-begin-err-unchecked
    _, _ = tx.Exec(ctx, "SELECT 1")
    return tx.Commit(ctx)
}`,
		Diag: "tx is used before the err returned by Begin is checked; check err first to avoid a nil panic",
		Good: `func work(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx)
    if err != nil {
        return err
    }
    _, _ = tx.Exec(ctx, "SELECT 1")
    return tx.Commit(ctx)
}`,
		FalsePositives: `not flagged when err is checked before the first tx method call: an if err != nil comparison, errors.Is/errors.As on err, a return propagating err, or a require/assert.NoError-style assert all count as a check
no false positives measured on the calibration corpus (0 findings); mitigation: disable the rule via configuration`,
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
		if analysis.SkipTestFile(pass.Fset, file) {
			continue
		}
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
// (or a rename of it — the P2 refinement) occurs before the first exact
// check of the err variable paired with it in the Begin assignment.
func txUsedBeforeErrCheck(body *ast.BlockStmt, tx rulesutil.TxDecl) bool {
	errName := errNameOf(tx.Assign)
	if errName == "" {
		return false
	}
	firstCheck := firstErrCheckPos(body, errName, tx.Assign.Pos())
	txNames := append([]string{tx.Ident.Name}, rulesutil.RenamesOf(body, tx.Ident.Name, 2)...)
	firstUse := token.NoPos
	for _, name := range txNames {
		if p := firstTxUsePos(body, name, tx.Assign.Pos()); p != token.NoPos && (firstUse == token.NoPos || p < firstUse) {
			firstUse = p
		}
	}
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

// firstErrCheckPos returns the position of the first exact check of
// errName after declPos: an `err != nil` / `err == nil` comparison in an
// if condition, an errors.Is/errors.As call on err, or a return
// statement propagating err. A bare mention (e.g. logging err) does not
// count — the P2 refinement with type information.
func firstErrCheckPos(body *ast.BlockStmt, errName string, declPos token.Pos) token.Pos {
	first := token.NoPos
	update := func(p token.Pos) {
		if p > declPos && (first == token.NoPos || p < first) {
			first = p
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.IfStmt:
			if isNilComparison(e.Cond, errName) {
				update(e.Pos())
			}
		case *ast.CallExpr:
			if isErrorCheckCall(e, errName) {
				update(e.Pos())
			}
		case *ast.ReturnStmt:
			for _, res := range e.Results {
				if usesIdent(res, errName) {
					update(e.Pos())
				}
			}
		}
		return true
	})
	return first
}

// isNilComparison reports whether the expression is
// `errName != nil` / `errName == nil` (or mirrored).
func isNilComparison(expr ast.Expr, errName string) bool {
	bin, ok := expr.(*ast.BinaryExpr)
	if !ok || (bin.Op != token.NEQ && bin.Op != token.EQL) {
		return false
	}
	x, xOK := bin.X.(*ast.Ident)
	y, yOK := bin.Y.(*ast.Ident)
	if xOK && yOK && x.Name == errName && y.Name == "nil" {
		return true
	}
	if xOK && yOK && x.Name == "nil" && y.Name == errName {
		return true
	}
	return false
}

// isErrorCheckCall reports whether the call is errors.Is(errName, ...),
// errors.As(errName, ...), or a test assert helper
// (require/assert.NoError(t, errName)) — the corpus-measured check
// pattern of test suites.
func isErrorCheckCall(call *ast.CallExpr, errName string) bool {
	if len(call.Args) == 0 {
		return false
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if ok && (sel.Sel.Name == "Is" || sel.Sel.Name == "As") {
		if argID, ok := call.Args[0].(*ast.Ident); ok && argID.Name == errName {
			return true
		}
	}
	if isAssertNoErrorCall(call) {
		for _, arg := range call.Args {
			if usesIdent(arg, errName) {
				return true
			}
		}
	}
	return false
}

// isAssertNoErrorCall reports whether the call is a NoError-style assert
// helper (require.NoError, assert.NoError, t.NoError, ...).
func isAssertNoErrorCall(call *ast.CallExpr) bool {
	switch fn := call.Fun.(type) {
	case *ast.SelectorExpr:
		return fn.Sel.Name == "NoError" || fn.Sel.Name == "NoErrorf"
	}
	return false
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
