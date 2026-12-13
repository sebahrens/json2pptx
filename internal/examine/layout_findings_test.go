package examine

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

func findingsByCode(diags []diagnostics.Diagnostic, code string) []diagnostics.Diagnostic {
	var out []diagnostics.Diagnostic
	for _, d := range diags {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

func TestStaticTextIsListedAndFlagged(t *testing.T) {
	layouts := []types.LayoutMetadata{{ID: "slideLayout3", Name: "Title Slide", Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 500000, Width: 5000000, Height: 900000}}}}}
	r := BuildReport(Inputs{
		Template: "t", Layouts: layouts, SlideWidthEMU: 12192000, SlideHeightEMU: 6858000,
		Masters: []MasterReport{{Name: "slideMaster1", XMLPath: "ppt/slideMasters/slideMaster1.xml",
			StaticText: []template.StaticTextShape{{Shape: "Mark", Text: "Microsoft"}, {Shape: "Quote", Text: "“"}}}},
		LayoutStaticText: map[string][]template.StaticTextShape{
			"ppt/slideLayouts/slideLayout3.xml": {{Shape: "TextBox 5", Text: "Classified as Microsoft Confidential"}}},
	})
	if got := r.Layouts[0].StaticText; len(got) != 1 || got[0].Text != "Classified as Microsoft Confidential" {
		t.Fatalf("layouts[0].static_text = %+v", got)
	}
	var found []diagnostics.Finding
	for _, d := range r.Findings.Findings {
		if strings.HasSuffix(d.Code, CodeLayoutStaticText) {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one static-text finding, got %d in %+v", len(found), r.Findings.Findings)
	}
	msg := found[0].Message
	if !strings.Contains(msg, "Microsoft Confidential") || !strings.Contains(msg, "Microsoft") || strings.Contains(msg, "“") {
		t.Errorf("message = %s", msg)
	}
}

func TestPlaceholderPartlyOffSlideRaisesFinding(t *testing.T) {
	const w, h = 12192000, 6858000
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout70", Name: "Closing slide with logo", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: -900000, Width: 8000000, Height: 1500000}}}},
		{ID: "slideLayout71", Name: "Parked", Placeholders: []types.PlaceholderInfo{
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: -2000000, Width: 8000000, Height: 1500000}}}},
		{ID: "slideLayout72", Name: "Bleed", Placeholders: []types.PlaceholderInfo{
			{ID: "image", Type: types.PlaceholderImage, Bounds: types.BoundingBox{X: -100000, Y: 0, Width: w + 200000, Height: h}}}},
		{ID: "slideLayout73", Name: "Fine", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 300000, Width: 8000000, Height: 900000}}}},
	}
	layouts = append(layouts, types.LayoutMetadata{ID: "slideLayout74", Name: "Hidden title", Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 588262, Y: -307777, Width: 8193024, Height: 307777}}}})
	diags := offSlideDiagnostics(layouts, w, h)
	if len(diags) != 1 || diags[0].Code != CodeLayoutPlaceholderOffSlide {
		t.Fatalf("diags = %+v", diags)
	}
	if m := diags[0].Message; !strings.Contains(m, "slideLayout70") || strings.Contains(m, "slideLayout71") ||
		strings.Contains(m, "slideLayout72") || strings.Contains(m, "slideLayout73") || !strings.Contains(m, "slideLayout74") {
		t.Errorf("message should name slideLayout70 and the hidden title 74 only: %s", m)
	}
}

func TestLayoutFindingCodesAreDescribable(t *testing.T) {
	for _, code := range []string{CodeLayoutStaticText, CodeLayoutPlaceholderOffSlide} {
		for _, c := range []string{code, "TPL." + code} {
			if _, ok := diagnostics.Describe(c); !ok {
				t.Errorf("describe_finding cannot resolve %q", c)
			}
		}
	}
}
