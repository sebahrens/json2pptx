package generator

import (
	"context"
	"encoding/xml"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func coverShapeRect(s *eyebrowWireShape) pptx.RectEmu {
	return pptx.RectEmu{X: s.Xfrm.Off.X, Y: s.Xfrm.Off.Y, CX: s.Xfrm.Ext.CX, CY: s.Xfrm.Ext.CY}
}

func TestSectionLineKeepsQuestionClearOfTitleAndNumber(t *testing.T) {
	const question = "Which commitments are on track, and which are slipping?"
	longer := strings.TrimSuffix(question, "?") + " when site owners compare the latest pilot results with the delivery schedule?"
	for _, file := range testutil.TestTemplatePaths() {
		t.Run(filepath.Base(file), func(t *testing.T) {
			_, sectionID := coverLayouts(t, file)
			if sectionID == "" {
				t.Skip("template has no section divider")
			}
			ids := []string{sectionID}
			if filepath.Base(file) == "studio-rail.pptx" {
				ids = []string{"slideLayout4", "slideLayout33"} // Section Divider and Night Section
			}
			var slides []SlideSpec
			for _, id := range ids {
				for _, q := range []string{question, longer} {
					slides = append(slides, SlideSpec{
						LayoutID: id, SectionLine: q,
						Content: []ContentItem{
							{PlaceholderID: "title", Type: ContentText, Value: "Where we stand"},
							{PlaceholderID: "section_number", Type: ContentText, Value: "01"},
						},
					})
				}
			}
			out := filepath.Join(t.TempDir(), "section-questions.pptx")
			result, err := Generate(context.Background(), GenerationRequest{
				TemplatePath: file, OutputPath: out, ExcludeTemplateSlides: true, Slides: slides,
			})
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range result.FitFindings {
				if strings.HasSuffix(f.Path, "/section_line") {
					t.Errorf("question should fit: %+v", f)
				}
			}
			parts := testutil.ReadZipPrefix(t, out, "ppt/")
			var pres pptx.PresentationXML
			if err := xml.Unmarshal(parts["ppt/presentation.xml"], &pres); err != nil || pres.SlideSize == nil {
				t.Fatalf("read slide size: %v", err)
			}
			canvas := pptx.RectEmu{CX: pres.SlideSize.CX, CY: pres.SlideSize.CY}
			for i, spec := range slides {
				var s eyebrowWireSlide
				if err := xml.Unmarshal(parts[fmt.Sprintf("ppt/slides/slide%d.xml", i+1)], &s); err != nil {
					t.Fatal(err)
				}
				var q pptx.RectEmu
				for j := range s.Shapes {
					if coverText(&s.Shapes[j]) == spec.SectionLine {
						q = coverShapeRect(&s.Shapes[j])
					}
				}
				if !sectionRectClear(canvas, q, nil) {
					t.Fatalf("slide %d question missing or outside the canvas: %+v", i+1, q)
				}
				for _, value := range []string{"Where we stand", "01"} {
					j := slices.IndexFunc(s.Shapes, func(s eyebrowWireShape) bool { return coverText(&s) == value })
					if j < 0 || q.Intersects(coverShapeRect(&s.Shapes[j])) {
						t.Errorf("slide %d: title or numeral %q is missing or overlaps the question", i+1, value)
					}
				}
				if filepath.Base(file) == "studio-rail.pptx" && q.X < 1883664 {
					t.Errorf("slide %d question overlaps the brand rail: %+v", i+1, q)
				}
			}
		})
	}
}

func TestSectionLineReportsQuestionThatCannotFit(t *testing.T) {
	result, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: testutil.TemplatePath("studio-rail"), OutputPath: filepath.Join(t.TempDir(), "too-long.pptx"),
		ExcludeTemplateSlides: true, Slides: []SlideSpec{{
			LayoutID: "slideLayout4", SectionLine: strings.Repeat("Can the work be completed in time? ", 120),
			Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Where we stand"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range result.FitFindings {
		if f.Path == "/slides/0/section_line" && f.Code == patterns.ErrCodeContentDropped && f.Action == "refuse" && strings.Contains(f.Message, "Shorten the question") {
			return
		}
	}
	t.Fatalf("expected an actionable and blocking section question finding, got %+v", result.FitFindings)
}

func TestSectionLineBypassesLeadPlaceholderThatCannotFit(t *testing.T) {
	tpl := designerLayoutTemplate(t, tallTitleBox)
	fixture := readZipFixture(t, tpl)
	const layout = "ppt/slideLayouts/slideLayout2.xml"
	// This is still a lead candidate under the title, but even one line
	// cannot fit in its 15.7pt box at its authored 24pt size.
	fixture.replace(layout, designerBody, strings.Replace(designerBody, `cy="3800000"`, `cy="200000"`, 1))
	const question = "Which commitments are on track, and which are slipping?"
	slide := generateSpec(t, fixture.write("shallow-section-lead.pptx"), SlideSpec{
		LayoutID: "slideLayout2", SectionLine: question,
		Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Section"}},
	})
	var s eyebrowWireSlide
	if err := xml.Unmarshal([]byte(slide), &s); err != nil {
		t.Fatal(err)
	}
	questionBox := coverShape(s.Shapes, "Cover Byline")
	if questionBox == nil || coverText(questionBox) != question {
		t.Fatal("question should be drawn in full in a clear box outside the shallow lead placeholder")
	}
}

// A numeral box that clips the title column must not send the question above
// the title it follows (go-slide-creator-qcxei).
func TestSectionLineNeverSitsAboveTheTitle(t *testing.T) {
	slide := generateSpec(t, testutil.TemplatePath("harbor-artwork"), SlideSpec{
		LayoutID: "slideLayout4", SectionLine: "Which commitments are on track, and which are slipping?",
		Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Where we stand"},
			{PlaceholderID: "body", Type: ContentText, Value: "01"},
		},
	})
	var s eyebrowWireSlide
	if err := xml.Unmarshal([]byte(slide), &s); err != nil {
		t.Fatal(err)
	}
	var title, question pptx.RectEmu
	for i := range s.Shapes {
		switch coverText(&s.Shapes[i]) {
		case "Where we stand":
			title = coverShapeRect(&s.Shapes[i])
		case "Which commitments are on track, and which are slipping?":
			question = coverShapeRect(&s.Shapes[i])
		}
	}
	if question.CY == 0 || question.Y < title.Y+title.CY/2 {
		t.Errorf("question %+v does not follow the title %+v", question, title)
	}
}
