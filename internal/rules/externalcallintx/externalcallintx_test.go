package externalcallintx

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

func TestRuleMetadata(t *testing.T) {
	if rule.ID != "pgx-external-call-in-tx" {
		t.Errorf("ID = %s", rule.ID)
	}
	if rule.Severity != analysis.SeverityMedium {
		t.Errorf("severity = %s", rule.Severity)
	}
	if rule.Phase != analysis.Phase2 {
		t.Errorf("phase = %s", rule.Phase)
	}
	if rule.OffByDefault {
		t.Error("must be on by default")
	}
}
