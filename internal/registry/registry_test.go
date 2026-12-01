package registry

import (
	"testing"

	"github.com/timosha/pgxlint/internal/analysis"
)

// TestP2AnalyzersRequireSSA verifies the SSA wiring: analyzers of P2
// rules require the buildssa analyzer, while P1 analyzers never do (the
// phase model: later-phase infrastructure is not a dependency of
// earlier-phase rules).
func TestP2AnalyzersRequireSSA(t *testing.T) {
	cfg := &analysis.Config{}
	analyzers := NewAnalyzers(cfg)
	if len(analyzers) == 0 {
		t.Fatal("no analyzers enabled")
	}
	byName := map[string]bool{}
	for _, a := range analyzers {
		byName[a.Name] = true
	}
	// pgx-missing-rollback runs its P2 engine under the default config.
	if !byName["pgx_missing_rollback"] {
		t.Fatal("pgx_missing_rollback analyzer missing from the default set")
	}
	for _, a := range analyzers {
		hasSSA := false
		for _, req := range a.Requires {
			if req.Name == "buildssa" {
				hasSSA = true
			}
		}
		if a.Name == "pgx_missing_rollback" && !hasSSA {
			t.Error("pgx_missing_rollback must require SSA under the default (P1+P2) config")
		}
	}
}

// TestP1ConfigKeepsHeuristic verifies that restricting the phases to P1
// keeps the rule working without SSA (no Requires).
func TestP1ConfigKeepsHeuristic(t *testing.T) {
	cfg := &analysis.Config{Phases: []analysis.Phase{analysis.Phase1}}
	analyzers := NewAnalyzers(cfg)
	for _, a := range analyzers {
		if a.Name != "pgx_missing_rollback" {
			continue
		}
		for _, req := range a.Requires {
			if req.Name == "buildssa" {
				t.Error("P1-only config must not require SSA for pgx_missing_rollback")
			}
		}
		return
	}
	t.Fatal("pgx_missing_rollback analyzer missing under the P1-only config")
}
