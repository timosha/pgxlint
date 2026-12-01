package queryrowscanerr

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

// TestRuleP2 runs the default (P1+P2) configuration over the wrapper
// suppression fixtures: the wrapping wrapper is suppressed, the genuine
// loss is still flagged.
func TestRuleP2(t *testing.T) {
	cfg := &analysis.Config{}
	a := newAnalyzer(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "c")
}

// TestRuleP1Only runs the P1-only configuration: the wrapper suppression
// is off and the wrapping overwrite is flagged by the heuristic.
func TestRuleP1Only(t *testing.T) {
	cfg := &analysis.Config{Phases: []analysis.Phase{analysis.Phase1}}
	a := newAnalyzer(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "d")
}

func TestRuleMetadata(t *testing.T) {
	if rule.ID != "pgx-queryrow-scan-err" {
		t.Errorf("ID = %s", rule.ID)
	}
	if rule.Severity != analysis.SeverityHigh {
		t.Errorf("severity = %s", rule.Severity)
	}
	if rule.Phase != analysis.Phase1 {
		t.Errorf("phase = %s", rule.Phase)
	}
	if rule.OffByDefault {
		t.Error("must be on by default")
	}
}
