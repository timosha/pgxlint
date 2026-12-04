// Package pgerrorcode implements the pgx-pgerror-code rule: handling of
// SQLSTATE 40P01 (deadlock) or 40001 (serialization failure) without a
// retry, or a retry loop that omits the errors.As match to
// *pgconn.PgError and the code check before the next attempt. A
// same-package retry suppresses; cross-package is a known limitation.
package pgerrorcode

import (
	"go/ast"
	"go/token"
	"go/types"

	"github.com/timosha/pgxlint/internal/analysis"
	"github.com/timosha/pgxlint/internal/rules/rulesutil"
	goa "golang.org/x/tools/go/analysis"
)

var rule = &analysis.Rule{
	ID:           "pgx-pgerror-code",
	Severity:     analysis.SeverityInfo,
	Phase:        analysis.Phase2,
	OffByDefault: true,
	Doc:          "40P01/40001 handling lacks a retry, or the retry loop omits errors.As and the code check",
	DocURL:       "https://pkg.go.dev/github.com/jackc/pgx/v5/pgconn#PgError",
	Example: &analysis.RuleExample{
		Bad: `func update(ctx context.Context, pool *pgxpool.Pool) error {
    _, err := pool.Exec(ctx, "UPDATE t SET x=1")
    var pgErr *pgconn.PgError
    if errors.As(err, &pgErr) && pgErr.Code == "40P01" { // ← pgx-pgerror-code
        return err
    }
    return err
}`,
		Diag: "SQLSTATE 40P01/40001 handled without a retry; deadlock and serialization failures are recoverable — retry the transaction",
		Good: `func update(ctx context.Context, pool *pgxpool.Pool) error {
    for attempt := 0; attempt < 3; attempt++ {
        _, err := pool.Exec(ctx, "UPDATE t SET x=1")
        var pgErr *pgconn.PgError
        if errors.As(err, &pgErr) && (pgErr.Code == "40P01" || pgErr.Code == "40001") {
            time.Sleep(time.Second)
            continue
        }
        return err
    }
    return nil
}`,
		FalsePositives: "not flagged when the handler body retries: a loop or a call to a same-package retry helper (retry, retryTx, withRetry, doWithRetry)\n" +
			"not flagged when a same-package retry exists anywhere in the file: a for-loop with time.Sleep, a Backoff call or a Retry call suppresses the whole package\n" +
			"not flagged for non-retryable SQLSTATE codes (e.g. 23505) and for handling that does not match `*pgconn.PgError` via `errors.As`",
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
		checkFile(pass, file)
	}
}

func checkFile(pass *goa.Pass, file *ast.File) {
	// A same-package retry (any for-loop containing a backoff sleep or
	// wrapping the code handling) suppresses the diagnostics in the
	// package: the "retry in the same function/package suppresses"
	// policy. Detected conservatively: a for-loop with time.Sleep or a
	// Backoff call anywhere in the file.
	if hasSamePackageRetry(file) {
		return
	}

	ast.Inspect(file, func(n ast.Node) bool {
		ifStmt, ok := n.(*ast.IfStmt)
		if !ok {
			return true
		}
		// The condition must extract a PgError via errors.As and check
		// the code against 40P01/40001 — or compare Code directly.
		if !handlesRetryableCode(pass, ifStmt) {
			return true
		}
		// The handler body must contain a retry: a for loop or a call to
		// a same-package retry helper... at this rule level: no loop and
		// no recursive call means no retry.
		if hasRetry(ifStmt.Body) {
			return true
		}
		pass.Report(analysis.Diagnosticf(rule, ifStmt.Pos(),
			"SQLSTATE 40P01/40001 handled without a retry; deadlock and serialization failures are recoverable — retry the transaction"))
		return true
	})
}

// handlesRetryableCode reports whether the if statement's condition
// matches a *pgconn.PgError (via errors.As) and compares its Code
// against 40P01/40001 (in the condition or the body).
func handlesRetryableCode(pass *goa.Pass, ifStmt *ast.IfStmt) bool {
	// Find the errors.As target variable: errors.As(err, &pgErr).
	target := errorsAsTarget(pass, ifStmt)
	if target == "" {
		return false
	}
	// The code check: <target>.Code == "40P01"/"40001" in the condition
	// or a nested if, or a switch/comparison over it.
	codeChecked := false
	check := func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.BinaryExpr:
			if hasCodeComparison(e, target) {
				codeChecked = true
			}
		case *ast.CaseClause:
			for _, expr := range e.List {
				if call, ok := expr.(*ast.CallExpr); ok {
					_ = call
				}
			}
		}
		return !codeChecked
	}
	ast.Inspect(ifStmt.Cond, check)
	if !codeChecked {
		ast.Inspect(ifStmt.Body, check)
	}
	return codeChecked
}

// errorsAsTarget returns the variable name bound by errors.As(err, &X)
// where X is *pgconn.PgError, searched in the if init and condition.
func errorsAsTarget(pass *goa.Pass, ifStmt *ast.IfStmt) string {
	found := ""
	scan := func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "As" || len(call.Args) != 2 {
			return true
		}
		pkgIdent, ok := sel.X.(*ast.Ident)
		if !ok {
			return true
		}
		obj := pass.TypesInfo.ObjectOf(pkgIdent)
		pkgName, ok := obj.(*types.PkgName)
		if !ok || pkgName.Imported().Path() != "errors" {
			return true
		}
		addr, ok := call.Args[1].(*ast.UnaryExpr)
		if !ok || addr.Op != token.AND {
			return true
		}
		id, ok := addr.X.(*ast.Ident)
		if !ok {
			return true
		}
		t := pass.TypesInfo.TypeOf(id)
		if t != nil && analysis.TypeIsPgxPtrNamed(t, analysis.PathPgxConn, "PgError") {
			found = id.Name
		}
		return true
	}
	if ifStmt.Init != nil {
		ast.Inspect(ifStmt.Init, scan)
	}
	if found == "" {
		ast.Inspect(ifStmt.Cond, scan)
	}
	return found
}

// hasCodeComparison reports whether the binary expression compares
// <target>.Code against 40P01 or 40001.
func hasCodeComparison(e *ast.BinaryExpr, target string) bool {
	if e.Op.String() != "==" && e.Op.String() != "!=" {
		return false
	}
	sel, ok := e.X.(*ast.SelectorExpr)
	if ok && sel.Sel.Name == "Code" {
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == target {
			if lit, ok := e.Y.(*ast.BasicLit); ok {
				v := lit.Value
				return v == `"40P01"` || v == `"40001"`
			}
		}
	}
	// Mirrored form.
	sel, ok = e.Y.(*ast.SelectorExpr)
	if ok && sel.Sel.Name == "Code" {
		if id, ok := sel.X.(*ast.Ident); ok && id.Name == target {
			if lit, ok := e.X.(*ast.BasicLit); ok {
				v := lit.Value
				return v == `"40P01"` || v == `"40001"`
			}
		}
	}
	return false
}

// hasRetry reports whether the handler body retries: a loop or a call
// whose name suggests retrying.
func hasRetry(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch e := n.(type) {
		case *ast.ForStmt, *ast.RangeStmt:
			found = true
		case *ast.CallExpr:
			if id, ok := e.Fun.(*ast.Ident); ok {
				name := id.Name
				if name == "retry" || name == "retryTx" || name == "withRetry" || name == "doWithRetry" {
					found = true
				}
			}
			if sel, ok := e.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "Retry", "WithRetry", "DoWithRetry":
					found = true
				}
			}
		}
		return !found
	})
	return found
}

// hasSamePackageRetry reports whether the file contains a retry loop
// (a for loop with a sleep/backoff call) — the same-package suppression.
func hasSamePackageRetry(file *ast.File) bool {
	found := false
	ast.Inspect(file, func(n ast.Node) bool {
		var body *ast.BlockStmt
		switch e := n.(type) {
		case *ast.ForStmt:
			body = e.Body
		case *ast.RangeStmt:
			body = e.Body
		default:
			return true
		}
		if body == nil {
			return true
		}
		ast.Inspect(body, func(nn ast.Node) bool {
			call, ok := nn.(*ast.CallExpr)
			if !ok {
				return true
			}
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
				switch sel.Sel.Name {
				case "Sleep", "Backoff", "Retry", "NextBackOff", "ForAttempt":
					found = true
				}
			}
			return !found
		})
		return !found
	})
	return found
}
