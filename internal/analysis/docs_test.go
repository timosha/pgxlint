package analysis

import (
	"bytes"
	"strings"
	"testing"
)

func exampleRule(id string) *Rule {
	return &Rule{
		ID:       id,
		Severity: SeverityHigh,
		Phase:    Phase1,
		Doc:      "detects something",
		DocURL:   "https://pkg.go.dev/example",
		Example: &RuleExample{
			Bad:            "rows, err := pool.Query(ctx, \"select 1\")",
			Diag:           "rows is never closed",
			Good:           "rows, err := pool.Query(ctx, \"select 1\")\ndefer rows.Close()",
			FalsePositives: "a helper in the same package closes the rows\nownership returned to the caller",
		},
	}
}

func TestValidateRuleExample(t *testing.T) {
	if err := ValidateRule(exampleRule("pgx-ok")); err != nil {
		t.Fatalf("complete example rejected: %v", err)
	}
	missing := exampleRule("pgx-missing")
	missing.Example = nil
	if err := ValidateRule(missing); err == nil || !strings.Contains(err.Error(), "missing example") {
		t.Errorf("nil example: got %v", err)
	}
	for _, field := range []string{"Bad", "Diag", "Good", "FalsePositives"} {
		r := exampleRule("pgx-" + strings.ToLower(field))
		switch field {
		case "Bad":
			r.Example.Bad = " "
		case "Diag":
			r.Example.Diag = ""
		case "Good":
			r.Example.Good = "\n"
		case "FalsePositives":
			r.Example.FalsePositives = "\t"
		}
		err := ValidateRule(r)
		if err == nil || !strings.Contains(err.Error(), "example field "+field) {
			t.Errorf("empty %s: got %v", field, err)
		}
	}
}

func TestWriteRuleExampleSection(t *testing.T) {
	var buf bytes.Buffer
	writeRuleExample(&buf, exampleRule("pgx-demo"))
	out := buf.String()
	for _, want := range []string{
		"### pgx-demo",
		"High · default on · [docs](https://pkg.go.dev/example)",
		"```go\nrows, err := pool.Query(ctx, \"select 1\")\n```",
		"Diagnostic:\n\n`rows is never closed`",
		"defer rows.Close()",
		"- a helper in the same package closes the rows",
		"- ownership returned to the caller",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered section misses %q:\n%s", want, out)
		}
	}
}

func TestWriteRuleExamplePanicsOnFence(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("a snippet with a code fence must panic")
		}
	}()
	r := exampleRule("pgx-fence")
	r.Example.Bad = "```go"
	var buf bytes.Buffer
	writeRuleExample(&buf, r)
}
