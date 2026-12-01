package missingrollback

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

// TestRuleP2 runs the same fixtures under the SSA-based refinement: the
// diagnostics must be identical to the P1 heuristic on these fixtures.
func TestRuleP2(t *testing.T) {
	cfg := &analysis.Config{}
	a := newAnalyzerP2(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "a", "b")
}

// TestRuleP2Renames covers the P2 rename tracking: `tx2 := tx` with a
// deferred Rollback on tx2 is compliant; without any Rollback the rename
// does not suppress the diagnostic.
func TestRuleP2Renames(t *testing.T) {
	cfg := &analysis.Config{}
	a := newAnalyzerP2(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "c")
}

func TestRuleMetadata(t *testing.T) {
	if rule.ID != "pgx-missing-rollback" {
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
