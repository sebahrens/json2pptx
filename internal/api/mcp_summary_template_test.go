package api

import (
	"strings"
	"testing"
)

// A template argument that overrides the spec's own meta.template is reported in
// the text synopsis too: hosts that show only the text block used to validate
// and render on the other template without a word.
func TestCompactSummaryKeepsTheTemplateConflict(t *testing.T) {
	data := map[string]any{
		"ok":              false,
		"template_source": "template argument",
		"warnings": []string{
			"template argument \"midnight-blue\" overrides meta.template \"atlas-multimaster\" for this call only: the spec still pins \"atlas-multimaster\"",
		},
		"findings": []any{},
	}
	text, err := compactMCPTextSummary(data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), "overrides meta.template") || len(text) > maxMCPTextSummaryBytes {
		t.Fatalf("synopsis lacks the conflict or is over budget (%d bytes): %s", len(text), text)
	}
	plain, err := compactMCPTextSummary(map[string]any{"ok": true, "warnings": []string{"something else"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(plain), "template_conflict") {
		t.Fatalf("an unrelated warning must not be reported as a template conflict: %s", plain)
	}
}
