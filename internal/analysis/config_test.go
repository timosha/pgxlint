package analysis

import (
	"testing"
)

// Tests in this package may not import the rule packages (import cycle);
// catalog-dependent behavior is covered by internal/registry tests.

func TestOffByDefaultRulesNotEnabledInSchema(t *testing.T) {
	// The off-by-default policy itself is enforced by ValidateRule + the
	// rule registrations; with no rules registered the config resolves to
	// an empty set without error.
	cfg := &Config{}
	if got := cfg.EnabledRules(); len(got) != 0 {
		t.Errorf("empty catalog must resolve to empty set, got %d", len(got))
	}
}

func TestParseFlagList(t *testing.T) {
	got := ParseFlagList(" a , b, ,c ")
	if len(got) != 3 || got[0] != "a" || got[1] != "b" || got[2] != "c" {
		t.Errorf("ParseFlagList = %v", got)
	}
}

func TestRegisterFlagsNilFlagSet(t *testing.T) {
	cfg := &Config{}
	RegisterFlags(nil, cfg) // must not panic
}

func TestUnknownRuleIDsEmpty(t *testing.T) {
	cfg := &Config{}
	if got := cfg.UnknownRuleIDs(); len(got) != 0 {
		t.Errorf("UnknownRuleIDs = %v", got)
	}
}
