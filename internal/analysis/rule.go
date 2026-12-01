// Package analysis provides the pgxlint analyzer core: the rule registry,
// the combined analyzer, and helpers shared by rules.
package analysis

import (
	"fmt"
	"strings"

	"golang.org/x/tools/go/analysis"
)

// Severity is the criticality of a rule. Exactly one severity per rule;
// variants with different criticality are separate rules.
type Severity string

const (
	SeverityHigh   Severity = "High"
	SeverityMedium Severity = "Medium"
	SeverityLow    Severity = "Low"
	SeverityInfo   Severity = "Info"
)

// Phase is the detection-infrastructure phase a rule belongs to.
// P1: pure go/analysis AST (types.Info); P2: SSA; P3: SQL-AST; P4: schema.
type Phase int

const (
	Phase1 Phase = 1
	Phase2 Phase = 2
	Phase3 Phase = 3
	Phase4 Phase = 4
)

func (p Phase) String() string {
	return fmt.Sprintf("P%d", int(p))
}

// Rule is the metadata of a single pgxlint rule. One rule = one stable ID
// pgx-<name> = exactly one severity.
type Rule struct {
	// ID is the stable rule identifier, e.g. "pgx-missing-rollback".
	ID string
	// Severity is the single severity of the rule.
	Severity Severity
	// Phase is the earliest phase at which the rule can run.
	Phase Phase
	// Doc is a short description of what the rule detects.
	Doc string
	// DocURL points to the rule documentation.
	DocURL string
	// OffByDefault marks rules that never fire under the default
	// configuration (speculative heuristics, high FP risk).
	OffByDefault bool
	// NewAnalyzer builds the rule's analyzer with the given configuration.
	NewAnalyzer func(cfg *Config) *analysis.Analyzer
}

// allRules is the rule catalog, populated at init time by the rule
// packages via RegisterRule. The registry is the single source of truth
// for IDs, severities, phases, and the off-by-default policy.
var allRules []*Rule

var registered = map[string]bool{}

// RegisterRule adds a rule to the catalog. It panics on duplicate IDs and
// invalid rules — a programming error caught at startup or in tests
// (ValidateCatalog runs in tests).
func RegisterRule(r *Rule) {
	if err := ValidateRule(r); err != nil {
		panic(err)
	}
	if registered[r.ID] {
		panic("duplicate rule ID " + r.ID)
	}
	registered[r.ID] = true
	allRules = append(allRules, r)
}

// Rules returns the full rule catalog in registration order.
func Rules() []*Rule { return allRules }

// RulesByID returns the catalog keyed by rule ID.
func RulesByID() map[string]*Rule {
	m := make(map[string]*Rule, len(allRules))
	for _, r := range allRules {
		m[r.ID] = r
	}
	return m
}

// DefaultEnabled reports whether the rule is enabled under the default
// configuration: on-by-default rules of phases P1/P2 (the phases shipped in
// this change) are enabled; off-by-default rules never are. Rules join the
// default set only after their false-positive rate is measured on the corpus.
func (r *Rule) DefaultEnabled() bool { return !r.OffByDefault }

// PgxPrefix is the mandatory prefix of every rule ID.
const PgxPrefix = "pgx-"

// ValidateRule checks the catalog invariants: stable IDs of the form
// pgx-<name>, exactly one severity, a phase, and a documentation URL.
func ValidateRule(r *Rule) error {
	if !strings.HasPrefix(r.ID, PgxPrefix) || len(r.ID) <= len(PgxPrefix) {
		return fmt.Errorf("rule ID %q must be of the form pgx-<name>", r.ID)
	}
	switch r.Severity {
	case SeverityHigh, SeverityMedium, SeverityLow, SeverityInfo:
	default:
		return fmt.Errorf("rule %s: invalid severity %q", r.ID, r.Severity)
	}
	if r.Phase < Phase1 || r.Phase > Phase4 {
		return fmt.Errorf("rule %s: invalid phase %d", r.ID, r.Phase)
	}
	if r.DocURL == "" {
		return fmt.Errorf("rule %s: missing documentation URL", r.ID)
	}
	return nil
}

// ValidateCatalog validates every rule and the uniqueness of IDs and
// ID-to-severity mapping.
func ValidateCatalog() error {
	seen := make(map[string]struct{}, len(allRules))
	for _, r := range allRules {
		if err := ValidateRule(r); err != nil {
			return err
		}
		if _, dup := seen[r.ID]; dup {
			return fmt.Errorf("duplicate rule ID %s", r.ID)
		}
		seen[r.ID] = struct{}{}
	}
	return nil
}
