package analysis

import (
	"sort"
	"strings"
)

// Config is the pgxlint configuration shared by the standalone driver and
// the golangci-lint plugin mode.
type Config struct {
	// Disabled lists rule IDs disabled by the user (applies on top of the
	// off-by-default policy).
	Disabled []string
	// Enabled lists rule IDs explicitly enabled by the user (required for
	// off-by-default rules).
	Enabled []string
	// Phases limits the active detection phases; nil or empty means all
	// shipped phases (P1 and P2 in this change).
	Phases []Phase
	// ConnAllowlist lists package path patterns where *pgx.Conn is allowed
	// (pgx-conn-in-service); default: "cmd/...", "*/cmd/...", migration
	// packages.
	ConnAllowlist []string
	// ExternalCallPackages lists marker packages whose calls inside an open
	// transaction are flagged by pgx-external-call-in-tx; default: net/http
	// and known Redis clients, plus user-provided gRPC packages.
	ExternalCallPackages []string
	// SkipTests skips _test.go files (nil means skip: the test-heavy
	// patterns — table-driven setup loops, require-based checks — dominate
	// the false-positive profile, measured on the corpus).
	SkipTests *bool
}

// SkipTestsEnabled reports whether test files are skipped (default true).
func (c *Config) SkipTestsEnabled() bool {
	if c.SkipTests == nil {
		return true
	}
	return *c.SkipTests
}

// DefaultConnAllowlist is the default allowlist for pgx-conn-in-service.
func DefaultConnAllowlist() []string {
	return []string{"cmd/...", "*/cmd/..."}
}

// DefaultExternalCallPackages is the default marker package list for
// pgx-external-call-in-tx.
func DefaultExternalCallPackages() []string {
	return []string{"net/http", "github.com/redis/go-redis/v9", "github.com/go-redis/redis/v8"}
}

func (c *Config) normalize() {
	if c.ConnAllowlist == nil {
		c.ConnAllowlist = DefaultConnAllowlist()
	}
	if c.ExternalCallPackages == nil {
		c.ExternalCallPackages = DefaultExternalCallPackages()
	}
}

func (c *Config) disabledSet() map[string]bool {
	m := make(map[string]bool, len(c.Disabled))
	for _, id := range c.Disabled {
		m[id] = true
	}
	return m
}

func (c *Config) enabledSet() map[string]bool {
	m := make(map[string]bool, len(c.Enabled))
	for _, id := range c.Enabled {
		m[id] = true
	}
	return m
}

// phaseEnabled reports whether the given phase's infrastructure is active
// under the configuration. An empty Phases list means all shipped phases.
// PhaseEnabled reports whether the given phase's infrastructure is
// active under the configuration. An empty Phases list means all shipped
// phases.
func (c *Config) PhaseEnabled(p Phase) bool { return c.phaseEnabled(p) }

func (c *Config) phaseEnabled(p Phase) bool {
	if len(c.Phases) == 0 {
		return p <= Phase2
	}
	for _, active := range c.Phases {
		if active == p {
			return true
		}
	}
	return false
}

// EnabledRules resolves the effective rule set: on-by-default rules not
// disabled by the user, plus off-by-default rules explicitly enabled.
// Rules of phases whose infrastructure is not active never report.
// The default config (no Enabled/Disabled entries) enables every
// on-by-default rule.
func (c *Config) EnabledRules() []*Rule {
	c.normalize()
	disabled := c.disabledSet()
	enabled := c.enabledSet()
	var out []*Rule
	for _, r := range allRules {
		if disabled[r.ID] {
			continue
		}
		if r.OffByDefault && !enabled[r.ID] {
			continue
		}
		if !c.phaseEnabled(r.Phase) {
			continue
		}
		out = append(out, r)
	}
	return out
}

// IsEnabled reports whether the rule with the given ID is active.
func (c *Config) IsEnabled(id string) bool {
	for _, r := range c.EnabledRules() {
		if r.ID == id {
			return true
		}
	}
	return false
}

// UnknownRuleIDs returns the configuration entries that do not match any
// rule ID, sorted; used for configuration validation.
func (c *Config) UnknownRuleIDs() []string {
	known := RulesByID()
	var unknown []string
	for _, list := range [][]string{c.Disabled, c.Enabled} {
		for _, id := range list {
			if _, ok := known[id]; !ok {
				unknown = append(unknown, id)
			}
		}
	}
	sort.Strings(unknown)
	return unknown
}

// ParseFlagList splits a comma-separated flag value into clean elements.
func ParseFlagList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
