// Package beginfunchint implements the pgx-begin-func-hint rule: a
// manually managed linear transaction (Begin + Commit without
// intermediate branching) is a candidate for pgx.BeginFunc.
package beginfunchint

import (
	"go/ast"
	"go/token"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:       "pgx-begin-func-hint",
	Severity: analysis.SeverityInfo,
	Phase:    analysis.Phase1,
	Doc:      "a linear manual transaction is a candidate for pgx.BeginFunc",
	DocURL:   "https://pkg.go.dev/github.com/jackc/pgx/v5#BeginFunc",
	Example: &analysis.RuleExample{
		Bad: `func linear(ctx context.Context, pool *pgxpool.Pool) error {
    tx, err := pool.Begin(ctx) // ← pgx-begin-func-hint
    if err != nil {
        return err
    }
    return tx.Commit(ctx)
}`,
		Diag: "linear manual transaction; consider pgx.BeginFunc which manages Rollback and error propagation",
		Good: `func linear(ctx context.Context, pool *pgxpool.Pool) error {
    return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
        _, err := tx.Exec(ctx, "SELECT 1")
        return err
    })
}`,
		FalsePositives: `not flagged when the manual transaction contains branching (e.g. Rollback in an error branch, a loop, or a deferred Rollback): only a linear Begin/Commit pair is a candidate
not flagged when the transaction is opened via pgx.BeginFunc/pgx.BeginTxFunc`,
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

// checkFunc reports a linear Begin/Commit pair: exactly one tx from
// Begin, a Commit on it, and no branching statements between them (if,
// for, range, switch) other than the err check immediately after Begin.
func checkFunc(pass *goa.Pass, fn *ast.FuncDecl) {
	body := fn.Body

	if rulesutil.UsesBeginFunc(pass, body) {
		return
	}

	txs := rulesutil.BeginTxs(pass, body)
	if len(txs) != 1 {
		return
	}
	tx := txs[0]

	// Find the Commit position and any Rollback usage.
	commitPos, hasCommit := findCommit(body, tx.Ident.Name)
	if !hasCommit {
		return
	}
	if rulesutil.DeferredRollback(body, tx.Ident.Name) {
		return
	}
	if hasAnyRollback(body, tx.Ident.Name) {
		// Rollback in a branch: branching manual transaction — not this
		// rule's domain.
		return
	}

	// No branching between Begin and Commit: the only allowed statements
	// are the err check after Begin and statements without control flow.
	if branchingBetween(body, tx.Assign.Pos(), commitPos) {
		return
	}

	pass.Report(analysis.Diagnosticf(rule, tx.Assign.Pos(),
		"linear manual transaction; consider pgx.BeginFunc which manages Rollback and error propagation"))
}

// findCommit returns the position of `<tx>.Commit(...)` if present.
func findCommit(body *ast.BlockStmt, txName string) (pos token.Pos, ok bool) {
	found := false
	var commitPos token.Pos
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "Commit" {
			return true
		}
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == txName {
			found = true
			commitPos = call.Pos()
		}
		return true
	})
	return commitPos, found
}

// hasAnyRollback reports whether the body contains any Rollback call on
// the named tx.
func hasAnyRollback(body *ast.BlockStmt, txName string) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if rulesutil.IsRollbackOn(call, txName) {
			found = true
		}
		return true
	})
	return found
}

// branchingBetween reports whether any branching statement (if beyond a
// simple err check, for, range, switch, select) or deferred call appears
// between the two positions.
func branchingBetween(body *ast.BlockStmt, from, to token.Pos) bool {
	branching := false
	ast.Inspect(body, func(n ast.Node) bool {
		if branching {
			return false
		}
		switch e := n.(type) {
		case *ast.IfStmt:
			// The immediate `if err != nil { return ... }` after Begin is
			// allowed: plain error propagation.
			if isPlainErrCheck(e) && e.Pos() > from && e.Pos() < to {
				return true
			}
			if e.Pos() > from && e.Pos() < to {
				branching = true
			}
		case *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			if n.Pos() > from && n.Pos() < to {
				branching = true
			}
		case *ast.DeferStmt:
			if e.Pos() > from && e.Pos() < to {
				branching = true
			}
		}
		return !branching
	})
	return branching
}

// isPlainErrCheck reports whether the if statement is `if err != nil {
// return ... }` — allowed error propagation in a linear transaction.
func isPlainErrCheck(e *ast.IfStmt) bool {
	bin, ok := e.Cond.(*ast.BinaryExpr)
	if !ok || bin.Op != token.NEQ {
		return false
	}
	id, ok := bin.X.(*ast.Ident)
	if !ok || id.Name != "err" {
		return false
	}
	if id, ok := bin.Y.(*ast.Ident); !ok || id.Name != "nil" {
		return false
	}
	if e.Else != nil {
		return false
	}
	// Body must contain only return statements.
	for _, stmt := range e.Body.List {
		if _, ok := stmt.(*ast.ReturnStmt); !ok {
			return false
		}
	}
	return true
}
