package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// A contrast decision on a second-master slide is made against THAT master's
// theme (go-slide-creator-m6wue). The bigtemplate fixture's masters differ in
// dk2 (1B2A4A vs 4A1B2A); a slide whose own background names dk2 resolves it
// through its layout's theme, and the contrast pass repairs the inherited
// title ink against that resolved canvas.
func TestGenerate_ContrastDecisionUsesSecondMasterTheme(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	tpl := fx.WriteFile(t, "second-master-contrast.pptx")
	slide := func(layoutID string) SlideSpec {
		return SlideSpec{
			LayoutID:   layoutID,
			Background: &BackgroundImage{Color: "dk2"},
			Content:    []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Contrast"}},
		}
	}
	first, second := fx.ByKey("one-content").ID, fx.ByKey("one-content-m2").ID
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            filepath.Join(t.TempDir(), "out.pptx"),
		ExcludeTemplateSlides: true,
		Slides:                []SlideSpec{slide(first), slide(second)},
	})
	if err != nil {
		t.Fatal(err)
	}
	canvas := map[int]string{}
	for _, s := range res.ContrastSwaps {
		canvas[s.SlideIndex] = strings.ToUpper(s.BackgroundColor)
	}
	t.Logf("swaps: %+v", res.ContrastSwaps)
	if canvas[0] != "#1B2A4A" {
		t.Errorf("first-master slide decided against %q, want its dk2 #1B2A4A", canvas[0])
	}
	if canvas[1] != "#4A1B2A" {
		t.Errorf("second-master slide decided against %q, want the second theme's dk2 #4A1B2A", canvas[1])
	}
}
