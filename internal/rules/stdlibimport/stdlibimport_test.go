package stdlibimport

import (
	"testing"

	"github.com/timosha/pgxlint/internal/analysis"
	"golang.org/x/tools/go/analysis/analysistest"
)

func TestRule(t *testing.T) {
	cfg := &analysis.Config{}
	a := newAnalyzer(cfg)
	// Package c carries sql.Open("pgx") only in a _test.go file: under the
	// default skip-tests switch it must produce no diagnostics.
	analysistest.Run(t, analysistest.TestData(), a, "a", "b", "c")
}

func TestRuleWithoutSkipTests(t *testing.T) {
	// With skip-tests disabled, the call sites in _test.go files are
	// reported again (package d expects a diagnostic in d_test.go).
	analysis.SetSkipTestFiles(false)
	defer analysis.SetSkipTestFiles(true)
	cfg := &analysis.Config{}
	a := newAnalyzer(cfg)
	analysistest.Run(t, analysistest.TestData(), a, "d")
}

func TestRuleMetadata(t *testing.T) {
	if rule.ID != "pgx-stdlib-import" {
		t.Errorf("ID = %s", rule.ID)
	}
	if rule.Severity != analysis.SeverityHigh {
		t.Errorf("severity = %s", rule.Severity)
	}
	if rule.Phase != analysis.Phase1 {
		t.Errorf("phase = %s", rule.Phase)
	}
}
