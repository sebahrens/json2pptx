package generator

import (
	"strings"
	"testing"
)

// modern-template renders titles in capitals, turning "€2.2m" into "€2.2M" and
// "6 mo" into "6 MO" (go-slide-creator-3rg5f).
func TestUnitCaseTokens(t *testing.T) {
	cases := []struct {
		title string
		want  []string
	}{
		{"Savings reach €2.2m in 6 mo", []string{"€2.2m", "6 mo"}},
		{"Revenue of $12bn, up 3pp on 40k units", []string{"$12bn", "3pp", "40k"}},
		{"Margin rises 2.5 pp to 12 bn", []string{"2.5 pp", "12 bn"}},
		{"Latency falls to 200ms at 10x the load", []string{"200ms", "10x"}},
		{"Each site draws 40 kWh", []string{"40 kWh"}},
		{"(€2.2m) saved", []string{"(€2.2m"}},
		// Not units: words, ordinals, already-capital tokens, plain numbers.
		{"6 in 10 customers renew", nil},
		{"3 key findings from the 1st review", nil},
		{"5G rollout reaches Q3 targets in B2B", nil},
		{"2024. A big year", nil},
		{"Growth of 12 months", nil},
		{"12months of growth", nil},
		{"Savings reach €2.2M in 6 MO", nil},
		{"", nil},
	}
	for _, tc := range cases {
		got := UnitCaseTokens(tc.title)
		if strings.Join(got, "|") != strings.Join(tc.want, "|") {
			t.Errorf("UnitCaseTokens(%q) = %q, want %q", tc.title, got, tc.want)
		}
	}
}

// Through the title paths: a content-slide title and a title-slide title keep
// the unit's case; body text is left alone (its caps are stripped anyway).
func TestTitlePathsPreserveUnitCase(t *testing.T) {
	const title = "Savings reach €2.2m in 6 mo"
	keptUnits := func(shape *shapeXML) string {
		var kept []string
		for _, p := range shape.TextBody.Paragraphs {
			for _, r := range p.Runs {
				if r.RunProperties != nil && r.RunProperties.Caps == "none" {
					kept = append(kept, r.Text)
				}
			}
		}
		return strings.Join(kept, "|")
	}
	newShape := func(phType string) *shapeXML {
		s := &shapeXML{TextBody: &textBodyXML{BodyProperties: &bodyPropertiesXML{}}}
		s.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: phType}
		return s
	}

	content := newShape("title")
	if err := setTextParagraph(content, "title", title, 2400, "Arial"); err != nil {
		t.Fatal(err)
	}
	if got := keptUnits(content); got != title {
		t.Errorf("content title: cap=none runs = %q", got)
	}

	cover := newShape("ctrTitle")
	if err := setTitleSlideTitle(cover, "title", title, "Arial"); err != nil {
		t.Fatal(err)
	}
	if got := keptUnits(cover); got != title {
		t.Errorf("title-slide title: cap=none runs = %q", got)
	}

	body := newShape("body")
	if err := setTextParagraph(body, "body", title, 2400, "Arial"); err != nil {
		t.Fatal(err)
	}
	if got := keptUnits(body); got != "" {
		t.Errorf("body text should not be split: %q", got)
	}
}
