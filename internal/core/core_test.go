// Package core holds the phase-activation tests required by the
// analyzer-core spec: rules of phases whose infrastructure is not active
// never report diagnostics, and later-phase infrastructure is never a
// hard dependency of earlier-phase rules.
package core

import (
	"testing"

	"github.com/timosha/pgxlint/internal/analysis"
	_ "github.com/timosha/pgxlint/internal/rules"
)

// TestLaterPhaseRulesSilent verifies the "A later-phase rule does not
// fire" scenario: with the P3/P4 phase activation flags off (no SQL
// parser and schema), rules of those phases report nothing; P1/P2 rules
// keep working. The catalog currently ships only P1/P2 rules; any future
// P3/P4 registration is automatically covered by the phase gate.
func TestLaterPhaseRulesSilent(t *testing.T) {
	cfg := &analysis.Config{}
	for _, r := range analysis.Rules() {
		if r.Phase > analysis.Phase2 && cfg.IsEnabled(r.ID) {
			t.Errorf("rule %s (phase %s) must not be enabled under the base configuration", r.ID, r.Phase)
		}
	}
	// At least one P1 rule must be enabled (earlier-phase rules work).
	p1Enabled := false
	for _, r := range analysis.Rules() {
		if r.Phase == analysis.Phase1 && cfg.IsEnabled(r.ID) {
			p1Enabled = true
		}
	}
	if !p1Enabled {
		t.Error("P1 rules must work without later-phase infrastructure")
	}
}

// TestPhaseFlagRestriction verifies the phases flag: restricting to P1
// disables P2 rules without touching P1.
func TestPhaseFlagRestriction(t *testing.T) {
	cfg := &analysis.Config{Phases: []analysis.Phase{analysis.Phase1}}
	for _, r := range analysis.Rules() {
		if r.Phase == analysis.Phase2 && cfg.IsEnabled(r.ID) {
			t.Errorf("P2 rule %s must be disabled when only P1 is active", r.ID)
		}
		if r.Phase == analysis.Phase1 && !r.OffByDefault && !cfg.IsEnabled(r.ID) {
			t.Errorf("P1 rule %s must stay enabled when only P1 is active", r.ID)
		}
	}
}

// TestCatalogPhasesShipped verifies every registered rule belongs to a
// shipped phase (P1/P2 in this change) — P3/P4 implementations belong to
// follow-up changes.
func TestCatalogPhasesShipped(t *testing.T) {
	for _, r := range analysis.Rules() {
		if r.Phase > analysis.Phase2 {
			t.Errorf("rule %s declares phase %s; P3/P4 implementations are out of scope for this change", r.ID, r.Phase)
		}
	}
}

// TestOffByDefaultPolicy verifies the spec's off-by-default set.
func TestOffByDefaultPolicy(t *testing.T) {
	cfg := &analysis.Config{}
	for _, id := range []string{"pgx-rowto-missing", "pgx-pool-stat-metrics", "pgx-tracer-missing"} {
		if cfg.IsEnabled(id) {
			t.Errorf("%s must be off by default", id)
		}
	}
}

// TestConnConcurrencyDisabledByDefault verifies the "The rule is
// disabled by default" scenario of the pgx-conn-concurrency requirement:
// a speculative heuristic never reports under the default configuration.
func TestConnConcurrencyDisabledByDefault(t *testing.T) {
	cfg := &analysis.Config{}
	if cfg.IsEnabled("pgx-conn-concurrency") {
		t.Error("pgx-conn-concurrency must be off by default")
	}
}

// TestConnConcurrencyExplicitEnablement verifies the "Explicit
// enablement" scenario of the pgx-conn-concurrency requirement: enabling
// the rule in the configuration activates it (the P2 phase is active by
// default).
func TestConnConcurrencyExplicitEnablement(t *testing.T) {
	cfg := &analysis.Config{Enabled: []string{"pgx-conn-concurrency"}}
	if !cfg.IsEnabled("pgx-conn-concurrency") {
		t.Error("pgx-conn-concurrency must start reporting when enabled in the configuration")
	}
}
