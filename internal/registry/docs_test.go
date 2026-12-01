package registry

import (
	"os"
	"strings"
	"testing"

	"github.com/timosha/pgxlint/internal/analysis"
)

// TestDocsUpToDate regenerates docs/rules.md from the rule catalog and
// fails when the committed documentation is out of date. Run
// `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate` to
// refresh it. (The test lives in registry — the package that links all
// rule registrations; internal/analysis cannot import them.)
func TestDocsUpToDate(t *testing.T) {
	got := analysis.RenderRulesMarkdown()
	path := "../../docs/rules.md"
	want, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) && os.Getenv("UPDATE_DOCS") == "1" {
			if werr := os.WriteFile(path, []byte(got), 0o644); werr != nil {
				t.Fatalf("write %s: %v", path, werr)
			}
			t.Logf("docs generated")
			return
		}
		t.Fatalf("read %s: %v (run with UPDATE_DOCS=1 to generate)", path, err)
	}
	if string(want) != got {
		if os.Getenv("UPDATE_DOCS") == "1" {
			if werr := os.WriteFile(path, []byte(got), 0o644); werr != nil {
				t.Fatalf("write %s: %v", path, werr)
			}
			t.Logf("docs regenerated")
			return
		}
		t.Fatalf("docs/rules.md is out of date with the rule catalog; run UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate")
	}
}

// TestRuleDocURLs verifies the rule metadata documentation URLs are
// well-formed https links (the "Rule metadata" requirement).
func TestRuleDocURLs(t *testing.T) {
	for _, r := range analysis.Rules() {
		if !strings.HasPrefix(r.DocURL, "https://") {
			t.Errorf("rule %s: DocURL %q must be an https URL", r.ID, r.DocURL)
		}
	}
}
