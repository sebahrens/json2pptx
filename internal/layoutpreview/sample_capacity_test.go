package layoutpreview

import (
	"os"
	"testing"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TestSampleContentSizesBodyByCapacity pins go-slide-creator-uufrs (a): a body
// slot one line high gets one short line, not three bullets.
func TestSampleContentSizesBodyByCapacity(t *testing.T) {
	const emuPerPt = 12700
	layout := types.LayoutMetadata{Name: "Strip", Placeholders: []types.PlaceholderInfo{
		{ID: "strip", Type: types.PlaceholderBody, FontSize: 1800, Bounds: types.BoundingBox{Width: 8000000, Height: 24 * emuPerPt}},
		{ID: "two", Type: types.PlaceholderBody, FontSize: 1800, Bounds: types.BoundingBox{Width: 8000000, Height: 50 * emuPerPt}},
		{ID: "tall", Type: types.PlaceholderBody, FontSize: 1800, Bounds: types.BoundingBox{Width: 8000000, Height: 300 * emuPerPt}},
	}}
	got := SampleContent(layout)
	if len(got) != 3 {
		t.Fatalf("items = %d, want 3", len(got))
	}
	if got[0].Type != generator.ContentText {
		t.Errorf("one-line slot got %v %v, want one text line", got[0].Type, got[0].Value)
	}
	if b, _ := got[1].Value.([]string); len(b) != 2 {
		t.Errorf("two-line slot got %v, want two bullets", got[1].Value)
	}
	if b, _ := got[2].Value.([]string); len(b) != 3 {
		t.Errorf("tall slot got %v, want three bullets", got[2].Value)
	}
}

// TestSampleContentAddressesDuplicateIDsByIdx pins go-slide-creator-uufrs (b):
// unnamed content frames that share an ID are addressed by idx so their items
// do not collide.
func TestSampleContentAddressesDuplicateIDsByIdx(t *testing.T) {
	layout := types.LayoutMetadata{Name: "Big number", Placeholders: []types.PlaceholderInfo{
		{ID: "body", Type: types.PlaceholderBody, Index: 1},
		{ID: "body_2", Type: types.PlaceholderContent, Index: 13},
		{ID: "body_2", Type: types.PlaceholderContent, Index: 14},
	}}
	got := SampleContent(layout)
	seen := map[string]bool{}
	for _, it := range got {
		if seen[it.PlaceholderID] {
			t.Errorf("placeholder %q addressed twice: %+v", it.PlaceholderID, got)
		}
		seen[it.PlaceholderID] = true
	}
	if !seen["idx:13"] || !seen["idx:14"] || !seen["body"] {
		t.Errorf("addresses = %v, want body, idx:13 and idx:14", seen)
	}
}

// TestGeneratePartialWhenOneLayoutFails pins go-slide-creator-pr6ab: a layout
// the generator cannot render costs only its own preview, is named in
// Result.Failed, and the outcome is stable on a cache hit.
func TestGeneratePartialWhenOneLayoutFails(t *testing.T) {
	templatePath := "../../templates/midnight-blue.pptx"
	if _, err := os.Stat(templatePath); err != nil {
		t.Skip("template not found")
	}
	if !hasLibreOffice() || !hasImageMagick() {
		t.Skip("renderers not available")
	}
	reader, err := template.OpenTemplate(templatePath)
	if err != nil {
		t.Fatal(err)
	}
	layouts, err := template.ParseLayouts(reader)
	_ = reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	bogus := types.LayoutMetadata{ID: "slideLayout999", Name: "Not in the package",
		Placeholders: []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle}}}
	analysis := &types.TemplateAnalysis{TemplatePath: templatePath, Layouts: append(append([]types.LayoutMetadata{}, layouts...), bogus)}
	opts := &Options{CacheDir: t.TempDir(), DPI: 72, LibreOfficeProfileDir: t.TempDir()}

	for pass := 0; pass < 2; pass++ {
		res, err := Generate(templatePath, analysis, opts)
		if err != nil || res == nil {
			t.Fatalf("pass %d: Generate = %v, %v; want the other previews", pass, res, err)
		}
		if len(res.Paths) != len(layouts) {
			t.Errorf("pass %d: %d previews, want %d", pass, len(res.Paths), len(layouts))
		}
		if len(res.Failed) != 1 || res.Failed[0].LayoutID != "slideLayout999" || res.Failed[0].Reason == "" {
			t.Errorf("pass %d: Failed = %+v, want slideLayout999 with a reason", pass, res.Failed)
		}
	}
}
