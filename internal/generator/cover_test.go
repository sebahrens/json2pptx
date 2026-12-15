package generator

import (
	"context"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// coverLayouts is a template's title-slide and section-divider layout ids.
func coverLayouts(t *testing.T, path string) (titleID, sectionID string) {
	t.Helper()
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	layouts, err := template.ParseLayouts(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range layouts {
		switch template.EffectiveCanonicalType(&l) {
		case types.CanonicalLayoutTitleSlide:
			titleID = l.ID
		case types.CanonicalLayoutSectionDivider:
			sectionID = l.ID
		}
	}
	return titleID, sectionID
}

// generateCoverDeck renders a title slide with a byline and accent request and a
// section divider with a question, and returns each slide's parsed shapes.
func generateCoverDeck(t *testing.T, path string) (cover, section []eyebrowWireShape, warnings []string) {
	t.Helper()
	titleID, sectionID := coverLayouts(t, path)
	if titleID == "" || sectionID == "" {
		t.Skip("template has no title or section layout")
	}
	output := filepath.Join(t.TempDir(), "cover.pptx")
	result, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: path, OutputPath: output, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{
			{LayoutID: titleID, Byline: "Steering committee · 14 January 2027", CoverAccent: true, Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentTitleSlideTitle, Value: "Decision on the plan"},
				{PlaceholderID: "subtitle", Type: ContentTitleSlideTitle, Value: "Programme board"},
			}},
			{LayoutID: sectionID, SectionLine: "What must be true before go-live?", Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentTitleSlideTitle, Value: "Readiness"},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range testutil.ReadZipPrefix(t, output, "ppt/slides/slide") {
		if !strings.HasSuffix(name, ".xml") {
			continue
		}
		var slide eyebrowWireSlide
		if err := xml.Unmarshal(data, &slide); err != nil {
			t.Fatal(err)
		}
		switch {
		case strings.Contains(string(data), "Decision on the plan"):
			cover = slide.Shapes
		case strings.Contains(string(data), "Readiness"):
			section = slide.Shapes
		}
	}
	return cover, section, result.Warnings
}

func coverShape(shapes []eyebrowWireShape, name string) *eyebrowWireShape {
	for i := range shapes {
		if shapes[i].NvSpPr.CNvPr.Name == name {
			return &shapes[i]
		}
	}
	return nil
}

func coverText(s *eyebrowWireShape) string {
	var b strings.Builder
	for _, p := range s.Paragraphs {
		for _, r := range p.Runs {
			b.WriteString(r.Text)
		}
	}
	return b.String()
}

// A title slide's byline is drawn under the subtitle, and a plain layout gets an
// accent band; a section divider's question sits under its title, which gives up
// the strip it needs (go-slide-creator-zbsi4).
func TestCoverBylineAccentAndSectionLine(t *testing.T) {
	accented, ruled := 0, 0
	for _, path := range testutil.TestTemplatePaths() {
		t.Run(filepath.Base(path), func(t *testing.T) {
			cover, section, warnings := generateCoverDeck(t, path)
			if cover == nil || section == nil {
				t.Fatal("generated slides not found")
			}
			byline := coverShape(cover, "Cover Byline")
			if byline == nil {
				t.Fatalf("title slide has no byline (warnings %v)", warnings)
			}
			if got := coverText(byline); !strings.Contains(got, "Steering committee") || !strings.Contains(got, "2027") {
				t.Errorf("byline text %q", got)
			}
			if byline.Xfrm.Ext.CY <= 0 || byline.Xfrm.Off.Y <= 0 {
				t.Errorf("byline has no geometry: %+v", byline.Xfrm)
			}
			if accent := coverShape(cover, "Cover Accent"); accent != nil {
				accented++
				if accent.Xfrm.Ext.CX <= 0 || accent.Xfrm.Ext.CY <= 0 {
					t.Errorf("accent has no geometry: %+v", accent.Xfrm)
				}
			}
			// The accent is a short rule under the title: thin, above the byline;
			// a cover that holds one draws no edge band as well
			// (go-slide-creator-zbsi4).
			if rule := coverShape(cover, "Cover Rule"); rule != nil {
				ruled++
				if rule.Xfrm.Ext.CY <= 0 || rule.Xfrm.Ext.CY > 6*12700 || rule.Xfrm.Ext.CX <= 0 || rule.Xfrm.Off.Y >= byline.Xfrm.Off.Y {
					t.Errorf("rule geometry %+v, byline top %d", rule.Xfrm, byline.Xfrm.Off.Y)
				}
				if coverShape(cover, "Cover Accent") != nil {
					t.Error("a cover with an accent rule also drew the edge band")
				}
			}
			line := coverShape(section, "Cover Byline")
			if line == nil {
				// A layout with its own lead placeholder under the title takes
				// the question there rather than as a drawn box.
				for i := range section {
					if coverText(&section[i]) == "What must be true before go-live?" {
						line = &section[i]
					}
				}
			}
			if line == nil {
				t.Fatalf("section divider has no question line (warnings %v)", warnings)
			}
			if got := coverText(line); got != "What must be true before go-live?" {
				t.Errorf("section line text %q", got)
			}
			// Nothing the divider draws overlaps its title.
			for i := range section {
				if section[i].NvSpPr.CNvPr.Name == "Cover Byline" || !strings.Contains(coverText(&section[i]), "Readiness") {
					continue
				}
				title := section[i].Xfrm
				if title.Off.Y+title.Ext.CY > line.Xfrm.Off.Y {
					t.Errorf("section title (bottom %d) overlaps its question line (top %d)", title.Off.Y+title.Ext.CY, line.Xfrm.Off.Y)
				}
			}
		})
	}
	if accented+ruled == 0 {
		t.Error("no shipped template has a plain title layout that got an accent")
	}
	if ruled == 0 {
		t.Error("no shipped template got the accent rule under its cover title")
	}
}

// A layout that names a slot for the presenter or date takes the byline there
// rather than getting a second textbox.
func TestFillBylineSlotUsesNamedPlaceholder(t *testing.T) {
	slot := shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{
			ConnectionNonVisual: connectionNonVisualXML{ID: 4, Name: "Presenter and date"},
			NvPr:                nvPrXML{Placeholder: &placeholderXML{Type: "body"}},
		},
		TextBody: &textBodyXML{Paragraphs: []paragraphXML{{Runs: []runXML{{Text: "Click to add text"}}}}},
	}
	other := slot
	other.NonVisualProperties.ConnectionNonVisual.Name = "Text Placeholder 3"
	other.TextBody = &textBodyXML{Paragraphs: []paragraphXML{{Runs: []runXML{{Text: "Click to add text"}}}}}
	shapes := []shapeXML{other, slot}
	if !fillBylineSlot(shapes, "Jane Alvarez · 14 January 2027") {
		t.Fatal("a placeholder named for the presenter was not used")
	}
	if got := shapes[1].TextBody.Paragraphs[0].Runs[0].Text; got != "Jane Alvarez · 14 January 2027" {
		t.Errorf("slot text %q", got)
	}
	if got := shapes[0].TextBody.Paragraphs[0].Runs[0].Text; got != "Click to add text" {
		t.Errorf("an unrelated placeholder was overwritten: %q", got)
	}
	if fillBylineSlot([]shapeXML{other}, "x") {
		t.Error("an unnamed placeholder took the byline")
	}
}
