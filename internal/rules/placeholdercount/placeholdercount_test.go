package placeholdercount

import (
	"testing"

	"github.com/timosha/pgxlint/internal/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestRule(t *testing.T) {
	cfg := &analysis.Config{}
	a := newAnalyzer(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "a", "b")
}

func TestCountPlaceholders(t *testing.T) {
	cases := []struct {
		sql  string
		want int
	}{
		{"SELECT $1", 1},
		{"SELECT $1, $2", 2},
		{"SELECT $1, $1", 1},                              // repeated placeholder maps to the same argument
		{"SELECT $$ $1 $$", 0},                            // placeholder inside dollar-quoting
		{"SELECT $$unclosed $1", 0},                       // unterminated dollar-quoting
		{"SELECT 1 -- comment with $1\n, $2", 1},          // comment skipped
		{"SELECT /* $1 $2 */ $3", 1},                      // block comment skipped
		{"SELECT 1", 0},                                   // no placeholders
		{"INSERT INTO t VALUES ($1), ($2), ($3)", 3},      // multiple sections
		{"SELECT 'a$1b', $2", 1},                          // string literals are not protected at P1 (conservative: counted); see docs
	}
	for _, c := range cases {
		if got := countPlaceholders(c.sql); got != c.want {
			t.Errorf("countPlaceholders(%q) = %d, want %d", c.sql, got, c.want)
		}
	}
}

func TestRuleMetadata(t *testing.T) {
	if rule.ID != "pgx-placeholder-count" {
		t.Errorf("ID = %s", rule.ID)
	}
	if rule.Severity != analysis.SeverityHigh {
		t.Errorf("severity = %s", rule.Severity)
	}
	if rule.Phase != analysis.Phase1 {
		t.Errorf("phase = %s", rule.Phase)
	}
}
