package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// Authored text renders in the case it was written in (go-slide-creator-rq3c7).

func TestTitlePathsRenderAuthoredCase(t *testing.T) {
	const title = "Revenue grew in Q3"
	for _, phType := range []string{"title", "ctrTitle", "subTitle"} {
		s := &shapeXML{TextBody: &textBodyXML{BodyProperties: &bodyPropertiesXML{}}}
		s.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: phType}
		var err error
		if phType == "title" {
			err = setTextParagraph(s, "title", title, 2400, "Arial")
		} else {
			err = setTitleSlideTitle(s, phType, title, "Arial")
		}
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range s.TextBody.Paragraphs {
			for _, r := range p.Runs {
				if r.RunProperties == nil || r.RunProperties.Caps != "none" {
					t.Errorf("%s run %q must pin cap=none, got %+v", phType, r.Text, r.RunProperties)
				}
			}
		}
	}
}

func TestEyebrowParagraphKeepsAuthoredCase(t *testing.T) {
	for name, p := range map[string]paragraphXML{
		"eyebrow": eyebrowParagraph("Market context", 1200, "l"),
		"tracker": trackerParagraph("Market context", "l"),
	} {
		r := p.Runs[0]
		if r.Text != "Market context" || r.RunProperties.Caps != "none" {
			t.Errorf("%s: text %q caps %q, want authored case with cap=none", name, r.Text, r.RunProperties.Caps)
		}
	}
}

// A master title style carrying cap="all" must not be measured as capitals,
// because the title is rendered in authored case.
func TestTitleStyleIgnoresInheritedCapsAll(t *testing.T) {
	st := template.InheritedTextStyle{}.OverrideFromListStyle(`<a:lvl1pPr><a:defRPr sz="4000" cap="all"/></a:lvl1pPr>`)
	if st.CapsAll {
		t.Error("cap=all on a title list style must not be measured")
	}
	if st.SizeHPt != 4000 {
		t.Errorf("size still parsed: %+v", st)
	}
}
