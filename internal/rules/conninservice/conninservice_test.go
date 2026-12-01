package conninservice

import (
	"testing"

	"github.com/timosha/pgxlint/internal/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestRule(t *testing.T) {
	cfg := &analysis.Config{}
	a := newAnalyzer(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "a", "b/cmdapp")
}

func TestRuleAllowlist(t *testing.T) {
	// The allowlist covers the cmdapp package (cmd/... pattern): the same
	// fixture runs clean.
	cfg := &analysis.Config{ConnAllowlist: []string{"cmd/..."}}
	a := newAnalyzer(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "b/cmdapp")
}

func TestRuleMetadata(t *testing.T) {
	if rule.ID != "pgx-conn-in-service" {
		t.Errorf("ID = %s", rule.ID)
	}
	if rule.Severity != analysis.SeverityMedium {
		t.Errorf("severity = %s", rule.Severity)
	}
	if rule.Phase != analysis.Phase1 {
		t.Errorf("phase = %s", rule.Phase)
	}
}
