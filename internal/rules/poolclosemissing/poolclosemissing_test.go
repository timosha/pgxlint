package poolclosemissing

import (
	"testing"

	"github.com/timosha/pgxlint/internal/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestRule(t *testing.T) {
	cfg := &analysis.Config{Enabled: []string{rule.ID}}
	a := newAnalyzer(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "a", "b")
}

func TestOffByDefault(t *testing.T) {
	cfg := &analysis.Config{}
	if cfg.IsEnabled(rule.ID) {
		t.Error("pgx-pool-close-missing must be off by default")
	}
	if !rule.OffByDefault {
		t.Error("rule must be registered off-by-default")
	}
}

func TestRuleMetadata(t *testing.T) {
	if rule.ID != "pgx-pool-close-missing" {
		t.Errorf("ID = %s", rule.ID)
	}
	if rule.Severity != analysis.SeverityLow {
		t.Errorf("severity = %s", rule.Severity)
	}
	if rule.Phase != analysis.Phase1 {
		t.Errorf("phase = %s", rule.Phase)
	}
}
