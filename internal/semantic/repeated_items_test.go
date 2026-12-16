package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func duplicateFindings(t *testing.T, yaml string) []diagnostics.Diagnostic {
	t.Helper()
	var out []diagnostics.Diagnostic
	for _, d := range Check("dup.yaml", []byte(yaml), StrictnessWarn) {
		if d.Code == string(diagnostics.CodeSemanticDuplicateCallout) {
			out = append(out, d)
		}
	}
	return out
}

func TestRepeatedItemsAcrossAdjacentSlidesAreFlagged(t *testing.T) {
	deck := func(second string) string {
		return `
slides:
  - kind: executive_summary
    title: The board cannot see risk on one page
    points:
      - The board cannot see risk on one page
      - Cross-functional risk ownership is unclear
      - Controls are tested on different calendars
      - Reporting lines overlap between three teams
  - kind: plain_list
    title: What we found
    items: ` + second + `
`
	}
	got := duplicateFindings(t, deck(`["The board cannot see risk on one page", "Cross-functional risk ownership is unclear", "Remediation has no single owner"]`))
	if len(got) != 1 || got[0].Path != "slides[1].items" || got[0].Severity != diagnostics.SeverityWarning {
		t.Fatalf("want one warning on the later slide's items, got %v", got)
	}
	patch, _ := got[0].Details["patch"].([]map[string]any)
	if len(patch) != 1 || patch[0]["op"] != "remove" || patch[0]["path"] != "/slides/1" {
		t.Errorf("patch = %v", got[0].Details["patch"])
	}
	if got := duplicateFindings(t, deck(`["The board cannot see risk on one page", "Remediation has no single owner", "Audit findings stay open for months"]`)); len(got) != 0 {
		t.Errorf("one shared lead is not a duplicate: %v", got)
	}
	if got := duplicateFindings(t, strings.Replace(deck(`["a", "b"]`), "kind: plain_list", "kind: section", 1)); len(got) != 0 {
		t.Errorf("structural slide flagged: %v", got)
	}
}
