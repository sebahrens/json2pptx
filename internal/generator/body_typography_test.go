package generator

import (
	"context"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

func TestBodySizeForDensity(t *testing.T) {
	for _, tc := range []struct {
		name                string
		source, count, want int
	}{
		{"small template", 1400, 5, 1800},
		{"large template", 3200, 5, 1800},
		{"in range", 2000, 5, 2000},
		{"upper boundary", 1800, 7, 1800},
		{"dense", 2200, 10, 1400},
		{"dense in range", 1200, 10, 1200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _ := BodySizeForDensity(tc.source, tc.count)
			if got != tc.want {
				t.Errorf("size = %d, want %d", got, tc.want)
			}
		})
	}
}

// A template's own body size is kept wherever the text fits it (a designer's
// 14pt or 32pt is the brand); only text that overflows at that size is
// normalised to the density policy's size (go-slide-creator-it378).
func TestPopulatedBodyTypographyKeepsFittingTemplateSize(t *testing.T) {
	for _, tc := range []struct {
		name     string
		source   int
		boxCY    int64
		wantSize string
		wantInfo bool
	}{
		{"small template fits", 1400, 4500000, "", false},
		{"in range fits", 2000, 4500000, "", false},
		{"large template fits", 3200, 4500000, "", false},
		{"large template overflows", 3200, 1500000, "1800", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			shape := &shapeXML{
				NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: "body"}}},
				ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 9000000, CY: tc.boxCY}}},
				TextBody: &textBodyXML{BodyProperties: &bodyPropertiesXML{}, ListStyle: &listStyleXML{},
					Paragraphs: []paragraphXML{emptyParagraph()}},
			}
			var findings []patterns.FitFinding
			err := populateShapeText(shape, ContentItem{PlaceholderID: "body", Type: ContentBullets,
				Value: []string{"Manual handoffs", "Five-day close", "Fragmented reporting", "Rework", "Delayed decisions"}}, 0, "Arial",
				withInheritedTextStyle(template.InheritedTextStyle{SizeHPt: tc.source}, "Arial"),
				withFindingsCollector(&findings, "/slides/0/content/0"))
			if err != nil {
				t.Fatal(err)
			}
			for _, para := range shape.TextBody.Paragraphs {
				for _, run := range para.Runs {
					if got := run.RunProperties.FontSize; got != tc.wantSize {
						t.Errorf("run size=%q, want %q", got, tc.wantSize)
					}
				}
			}
			found := false
			for _, f := range findings {
				if f.Code == patterns.ErrCodeTextSizeOffTarget {
					found = true
					if f.Action != "info" || f.Path != "/slides/0/content/0" {
						t.Errorf("finding=%+v", f)
					}
				}
			}
			if found != tc.wantInfo {
				t.Errorf("off-target finding=%v, want %v (%v)", found, tc.wantInfo, findings)
			}
			if !strings.Contains(shape.TextBody.BodyProperties.Inner, "normAutofit") {
				t.Errorf("missing autofit")
			}
		})
	}
}

func TestExplicitBodyFontSizeBypassesNormalization(t *testing.T) {
	shape := &shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: "body"}}},
		ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 9000000, CY: 4500000}}},
		TextBody:            &textBodyXML{BodyProperties: &bodyPropertiesXML{}, ListStyle: &listStyleXML{}, Paragraphs: []paragraphXML{emptyParagraph()}},
	}
	if err := populateShapeText(shape, ContentItem{PlaceholderID: "body", Type: ContentBullets,
		Value: []string{"One", "Two", "Three", "Four", "Five"}, FontSize: 2400}, 0, "Arial"); err != nil {
		t.Fatal(err)
	}
	for _, para := range shape.TextBody.Paragraphs {
		for _, run := range para.Runs {
			if run.RunProperties.FontSize != "2400" {
				t.Errorf("explicit author size lost: %+v", run.RunProperties)
			}
		}
	}
}

func TestBodyTypographyReportsAutofitBelowDensityTarget(t *testing.T) {
	shape := denseBodyShape()
	var findings []patterns.FitFinding
	applySmartAutofitWithOptions(shape,
		withBodyTypography(),
		withFindingsCollector(&findings, "/slides/0/content/0"))
	for _, finding := range findings {
		if finding.Code == patterns.ErrCodeTextSizeOffTarget {
			if finding.Action != "review" || finding.Fix == nil || finding.Fix.Kind != "reduce_text" {
				t.Fatalf("undersized result did not give actionable review: %+v", finding)
			}
			if pt, ok := finding.Fix.Params["actual_pt"].(float64); !ok || pt >= 16 {
				t.Fatalf("actual_pt = %v, want <16", finding.Fix.Params["actual_pt"])
			}
			return
		}
	}
	t.Fatalf("missing TEXT_SIZE_OFF_TARGET review: %+v", findings)
}

func TestBodyTypographyPreflightMatchesTemplateNormalization(t *testing.T) {
	for _, tc := range []struct {
		source   int
		heightCY int64
		wantInfo bool
	}{
		{1400, 4500000, false}, {2000, 4500000, false}, {3200, 4500000, false}, {3200, 1500000, true},
	} {
		findings := DetectTextAutofitPreflight(TextAutofitPreflightInput{
			Path: "/slides/0/content/0", Paragraphs: []string{"Manual handoffs", "Five-day close", "Fragmented reporting", "Rework", "Delayed decisions"},
			WidthEMU: 9000000, HeightEMU: tc.heightCY, FontSizeHPt: tc.source, FontName: "Arial", NormalizeBody: true,
		})
		var found *patterns.FitFinding
		for i := range findings {
			if findings[i].Code == patterns.ErrCodeTextSizeOffTarget {
				found = &findings[i]
			}
		}
		if !tc.wantInfo {
			if found != nil {
				t.Errorf("source %d (a size that holds) unexpectedly reported: %+v", tc.source, found)
			}
		} else if found == nil || found.Action != "info" || found.Path != "/slides/0/content/0" {
			t.Errorf("source %d: expected info normalization finding, got %+v", tc.source, findings)
		}
	}
}

func TestDisplayPlaceholderKeepsDeclaredSize(t *testing.T) {
	shape := &shapeXML{
		NonVisualProperties: nonVisualPropertiesXML{NvPr: nvPrXML{Placeholder: &placeholderXML{Type: "body"}}},
		ShapeProperties:     shapePropertiesXML{Transform: &transformXML{Extent: extentXML{CX: 9000000, CY: 4500000}}},
		TextBody: &textBodyXML{BodyProperties: &bodyPropertiesXML{},
			ListStyle:  &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="4800"/></a:lvl1pPr>`},
			Paragraphs: []paragraphXML{emptyParagraph()}},
	}
	var findings []patterns.FitFinding
	if err := populateShapeText(shape, ContentItem{PlaceholderID: "body", Type: ContentText, Value: "02"}, 0, "Arial",
		withFindingsCollector(&findings, "/slides/0/content/0")); err != nil {
		t.Fatal(err)
	}
	if got := parseSzAttr(shape.TextBody.ListStyle.Inner); got != 4800 {
		t.Errorf("display size = %d, want 4800", got)
	}
	for _, f := range findings {
		if f.Code == patterns.ErrCodeTextSizeOffTarget {
			t.Errorf("display placeholder should not emit body-size finding: %+v", f)
		}
	}
}

func TestGeneratedFiveBulletsUsePortableBodySize(t *testing.T) {
	for _, templatePath := range testutil.TestTemplatePaths() {
		name := filepath.Base(templatePath)
		if name != "modern-template.pptx" && name != "business-template.pptx" && name != "p-style.pptx" {
			continue
		}
		t.Run(name, func(t *testing.T) {
			reader, err := template.OpenTemplate(templatePath)
			if err != nil {
				t.Fatal(err)
			}
			layouts, err := template.ParseLayouts(reader)
			_ = reader.Close()
			if err != nil {
				t.Fatal(err)
			}
			layoutID := layout.ResolveAllCanonicalLayouts(layouts)["content"]
			if layoutID == "" {
				t.Fatal("no canonical content layout")
			}
			var templateHPt int
			for _, candidate := range layouts {
				if candidate.ID == layoutID {
					for _, ph := range candidate.Placeholders {
						if ph.ID == "body" || ph.Type == "body" {
							templateHPt = ph.FontSize
							break
						}
					}
				}
			}
			output := filepath.Join(t.TempDir(), "five-bullets.pptx")
			_, err = Generate(context.Background(), GenerationRequest{
				TemplatePath: templatePath, OutputPath: output, ExcludeTemplateSlides: true,
				Slides: []SlideSpec{{LayoutID: layoutID, Content: []ContentItem{{
					PlaceholderID: "body", Type: ContentBullets,
					Value: []string{"Manual handoffs", "Five-day close", "Fragmented reporting", "Rework", "Delayed decisions"},
				}}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			slideXML := testutil.SlideXML(t, output, 1)
			pos := strings.Index(slideXML, ">Manual handoffs<")
			if pos < 0 {
				t.Fatal("rendered slide missing first bullet")
			}
			runStart := strings.LastIndex(slideXML[:pos], "<a:r>")
			if runStart < 0 {
				t.Fatal("first bullet is not in a text run")
			}
			got := parseSzAttr(slideXML[runStart:pos])
			if got == 0 {
				got = templateHPt // the template's own size stays inherited
			}
			// Five short bullets fit every shipped body at its own size, which
			// is then the one rendered (go-slide-creator-it378).
			if got != templateHPt {
				t.Fatalf("first bullet size = %dpt/100, want the template's own %d", got, templateHPt)
			}
		})
	}
}

// TestFramedBodySizeScalesWithTheSlide: on a 6.3in slide (frame 0.472) a
// template body of 13.2pt is the standard slide's 28pt, so it is normalised to
// 18pt x k, not left at the 18pt reference size under a 14pt title
// (go-slide-creator-cm96b).
func TestFramedBodySizeScalesWithTheSlide(t *testing.T) {
	const k = 0.472
	got, policy := framedBodySize(1323, 5, "", k)
	if want := int(math.Round(1800 * k)); got != want {
		t.Errorf("framed body = %d, want %d", got, want)
	}
	if policy.MinHPt >= policy.TargetHPt || policy.MaxHPt > 2000 {
		t.Errorf("policy not scaled: %+v", policy)
	}
	for _, frame := range []float64{0, 1} {
		a, _ := framedBodySize(1400, 5, "", frame)
		b, _ := BodySizeForScale(1400, 5, "")
		if a != b {
			t.Errorf("frame %v changed the standard policy: %d vs %d", frame, a, b)
		}
	}
}

// TestPreflightJudgesFramedTextAgainstFramedFloor: the predicted size on a
// small slide is held to the floor times the frame scale.
func TestPreflightJudgesFramedTextAgainstFramedFloor(t *testing.T) {
	in := TextAutofitPreflightInput{
		Path: "/slides/0/content/0", Paragraphs: []string{"Retention first", "Enterprise carried", "Mid-market lags"},
		WidthEMU: 4800000, HeightEMU: 600000, FontSizeHPt: 1323, FontName: "Arial", NormalizeBody: true,
		ViewingMode: tokens.ViewingModePresentation, TextRole: tokens.TextRoleBody, Frame: 0.472,
	}
	for _, f := range DetectTextAutofitPreflight(in) {
		if f.Code == patterns.ErrCodeTextBelowReadableMin {
			t.Errorf("a framed slide's body is judged against the unscaled floor: %+v", f)
		}
	}
}
