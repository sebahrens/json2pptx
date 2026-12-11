package generator

import (
	"strings"
	"testing"
)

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
