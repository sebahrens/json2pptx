package semantic

import (
	"strings"
	"testing"
)

// A content kind takes `subtitle` as the lead line under its title
// (go-slide-creator-f99vp): the field is in its contract, no finding calls it
// unknown, and it reaches the compiled slide; the kinds that read their own
// subtitle are not among them.
func TestLeadLineKindsTakeSubtitle(t *testing.T) {
	for _, kind := range []SlideKind{KindKPISnapshot, KindPlainList, KindChartInsight, KindProcess, KindRegions} {
		if !leadLineKinds[kind] {
			t.Errorf("%s does not take the lead line", kind)
		}
		if _, ok := kindPayloadFields[kind]["subtitle"]; !ok {
			t.Errorf("%s payload contract lacks subtitle", kind)
		}
	}
	for _, kind := range []SlideKind{KindTitle, KindSection, KindClosing, KindLayoutPage, KindStencil} {
		if leadLineKinds[kind] {
			t.Errorf("%s reads its own subtitle and must not be a lead-line kind", kind)
		}
	}
	input, result := compileOne(t, KindPlainList, map[string]any{
		"title": "Revenue grew 31 percent", "subtitle": "Group revenue by quarter, FY25",
		"items": []any{"One", "Two", "Three"},
	})
	for _, d := range result.Diagnostics {
		if d.Code == "SEMANTIC_UNKNOWN_FIELD" {
			t.Errorf("subtitle reported unknown: %+v", d)
		}
	}
	if got := input.Slides[0].Subtitle; got != "Group revenue by quarter, FY25" {
		t.Errorf("compiled subtitle = %q", got)
	}
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "subtitle" {
			t.Errorf("the lead line must not be a subtitle content item before a layout is known: %+v", c)
		}
	}
}

// ==phrase== in a title compiles to the accent span, and a title used as a
// running label carries the words alone.
func TestAccentPhraseInTitle(t *testing.T) {
	input, _ := compileOne(t, KindPlainList, map[string]any{
		"title": "Revenue grew ==31 percent== while costs held",
		"items": []any{"One", "Two", "Three"},
	})
	var title string
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "title" && c.TextValue != nil {
			title = *c.TextValue
		}
	}
	if !strings.Contains(title, "<accent>31 percent</accent>") || strings.Contains(title, "==") {
		t.Errorf("title = %q", title)
	}
}
