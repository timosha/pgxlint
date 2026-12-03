package analysis

import (
	"bytes"
	"fmt"
	"strings"
)

// RenderRulesMarkdown renders the rule catalog as markdown (used by the
// registry docs test to keep docs/rules.md in sync with the registry).
func RenderRulesMarkdown() string {
	var buf bytes.Buffer
	buf.WriteString("# pgxlint rule catalog\n\n")
	buf.WriteString("Generated from the rule registry (internal/analysis); do not edit by hand.\n")
	buf.WriteString("Regenerate with `UPDATE_DOCS=1 go test ./internal/registry/ -run TestDocsUpToDate`.\n\n")

	for _, phase := range []Phase{Phase1, Phase2, Phase3, Phase4} {
		var rules []*Rule
		for _, r := range Rules() {
			if r.Phase == phase {
				rules = append(rules, r)
			}
		}
		if len(rules) == 0 {
			continue
		}
		fmt.Fprintf(&buf, "## %s\n\n", phase)
		buf.WriteString("| Rule | Severity | Default | Description |\n")
		buf.WriteString("|---|---|---|---|\n")
		for _, r := range rules {
			def := "on"
			if r.OffByDefault {
				def = "off"
			}
			fmt.Fprintf(&buf, "| [%s](#%s) | %s | %s | %s |\n", r.ID, r.ID, r.Severity, def, r.Doc)
		}
		buf.WriteString("\n")
		for _, r := range rules {
			writeRuleExample(&buf, r)
		}
	}

	buf.WriteString("## Off-by-default policy\n\n")
	buf.WriteString("Speculative rules (`pgx-rowto-missing`, `pgx-tracer-missing`, `pgx-pool-stat-metrics`,")
	buf.WriteString(" and the deferred P3 rules `pgx-batch-atomicity`, `pgx-copyfrom-limits`)")
	buf.WriteString(" never fire under the default configuration; enable them explicitly in the settings.\n\n")
	buf.WriteString("Severity mechanics: one rule = one stable ID = exactly one severity;\n")
	buf.WriteString("diagnostics carry the `[rule-id] Severity:` prefix.\n")
	return buf.String()
}

func writeRuleExample(buf *bytes.Buffer, r *Rule) {
	e := r.Example
	fmt.Fprintf(buf, "### %s\n\n", r.ID)
	fmt.Fprintf(buf, "%s · default %s · [docs](%s)\n\n", r.Severity, defaultLabel(r), r.DocURL)
	fmt.Fprintf(buf, "%s\n\n", r.Doc)

	buf.WriteString("Vulnerable code:\n\n```go\n")
	writeSnippet(buf, r, e.Bad)
	buf.WriteString("\n```\n\n")

	fmt.Fprintf(buf, "Diagnostic:\n\n`%s`\n\n", e.Diag)

	buf.WriteString("Fixed code:\n\n```go\n")
	writeSnippet(buf, r, e.Good)
	buf.WriteString("\n```\n\n")

	buf.WriteString("False positives:\n\n")
	for _, line := range strings.Split(strings.TrimSpace(e.FalsePositives), "\n") {
		fmt.Fprintf(buf, "- %s\n", strings.TrimSpace(line))
	}
	buf.WriteString("\n")
}

func defaultLabel(r *Rule) string {
	if r.OffByDefault {
		return "off"
	}
	return "on"
}

func writeSnippet(buf *bytes.Buffer, r *Rule, snippet string) {
	if strings.Contains(snippet, "```") {
		panic(fmt.Sprintf("rule %s: example snippet contains a code fence", r.ID))
	}
	buf.WriteString(strings.Trim(snippet, "\n"))
}
