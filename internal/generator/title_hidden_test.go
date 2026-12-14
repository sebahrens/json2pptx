package generator

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A Quote layout that keeps its title placeholder off the slide shows nothing
// of the title: filling it keeps the text but raises no fit finding for a frame
// nobody sees (go-slide-creator-du959).
func TestGenerate_HiddenTitleRaisesNoFitFindings(t *testing.T) {
	const offSlideTitle = `<p:spPr><a:xfrm><a:off x="457200" y="-300000"/><a:ext cx="5670000" cy="250000"/></a:xfrm></p:spPr>`
	hidden := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": func(s string) string { return strings.Replace(s, "<p:spPr/>", offSlideTitle, 1) },
	})
	const title = "Customers say the platform halves cycle time for every one of their teams"
	res := generateTitleOnly(t, hidden, title)
	for _, f := range res.FitFindings {
		if f.Code == patterns.ErrCodeTitleOverflow || f.Code == patterns.ErrCodeTextBelowReadableMin || f.Code == patterns.ErrCodeTitleWraps {
			t.Errorf("hidden title raised %s: %s", f.Code, f.Message)
		}
	}
	if parts := testutil.ReadZipPartsString(t, res.OutputPath); !strings.Contains(parts["ppt/slides/slide1.xml"], "halves cycle time") {
		t.Error("the hidden title's text is not written to the slide")
	}

	// The same title in a visible 0.3in-high frame is still reported.
	const visibleTitle = `<p:spPr><a:xfrm><a:off x="457200" y="300000"/><a:ext cx="5670000" cy="250000"/></a:xfrm></p:spPr>`
	shown := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": func(s string) string { return strings.Replace(s, "<p:spPr/>", visibleTitle, 1) },
	})
	reported := false
	for _, f := range generateTitleOnly(t, shown, title).FitFindings {
		reported = reported || f.Code == patterns.ErrCodeTitleOverflow
	}
	if !reported {
		t.Error("a visible title that cannot fit raised no TITLE_OVERFLOW: the control no longer shows the defect")
	}
}

func generateTitleOnly(t *testing.T, tpl, title string) *GenerationResult {
	t.Helper()
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            filepath.Join(t.TempDir(), "out.pptx"),
		Slides:                []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: title}}}},
		AllowedImagePaths:     []string{os.TempDir()},
		ExcludeTemplateSlides: true,
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return res
}

func TestHiddenTitlePlaceholder(t *testing.T) {
	cases := []struct {
		name string
		y, h int64
		want bool
	}{
		{"above the slide", -330000, 250000, true},
		{"ends on the top edge", -250000, 250000, true},
		{"overlaps the top edge", -100000, 250000, false},
		{"on the slide", 400000, 600000, false},
	}
	for _, c := range cases {
		ph := &types.PlaceholderInfo{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{Y: c.y, Height: c.h, Width: 5000000}}
		if got := HiddenTitlePlaceholder(ph); got != c.want {
			t.Errorf("%s: HiddenTitlePlaceholder = %v, want %v", c.name, got, c.want)
		}
	}
	if HiddenTitlePlaceholder(nil) {
		t.Error("a nil placeholder is hidden")
	}
}
