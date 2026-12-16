package generator

import (
	"context"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// subtitleRunSize generates one title slide and returns its subtitle's first
// run size in hundredths of a point (0: the run states none) and the title's.
func subtitleRunSize(t *testing.T, path string, coverAccent bool) (sub, title int) {
	t.Helper()
	titleID, _ := coverLayouts(t, path)
	if titleID == "" {
		t.Skip("template has no title layout")
	}
	output := filepath.Join(t.TempDir(), "closing.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: path, OutputPath: output, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: titleID, CoverAccent: coverAccent, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentTitleSlideTitle, Value: "We ask the forum for three decisions"},
			{PlaceholderID: "subtitle", Type: ContentTitleSlideTitle, Value: "Approve the FY27 pod budget"},
		}}},
	}); err != nil {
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
		for i := range slide.Shapes {
			s := &slide.Shapes[i]
			if len(s.Paragraphs) == 0 || len(s.Paragraphs[0].Runs) == 0 {
				continue
			}
			switch sz := s.Paragraphs[0].Runs[0].Properties.FontSize; {
			case strings.Contains(coverText(s), "FY27"):
				sub = sz
			case strings.Contains(coverText(s), "three decisions"):
				title = sz
			}
		}
	}
	return sub, title
}

// go-slide-creator-7aa56: a closing's (and a cover's) subtitle inherited the
// layout's caption size under a 40pt title. It is set at a step below the
// title, at least 20pt on a 13.33in slide, when its placeholder holds it.
func TestCoverSubtitleTakesAStepBelowTheTitle(t *testing.T) {
	stepped := 0
	for _, path := range testutil.TestTemplatePaths() {
		t.Run(filepath.Base(path), func(t *testing.T) {
			if sub, _ := subtitleRunSize(t, path, false); sub != 0 {
				t.Errorf("a slide that asks for no cover treatment keeps the inherited subtitle size, got sz=%d", sub)
			}
			sub, title := subtitleRunSize(t, path, true)
			if sub == 0 {
				t.Logf("subtitle keeps the layout size (the placeholder holds nothing larger)")
				return
			}
			stepped++
			if sub < 1800 {
				t.Errorf("subtitle sz=%d, want at least 18pt", sub)
			}
			if title > 0 && sub >= title {
				t.Errorf("subtitle sz=%d is not a step below the title sz=%d", sub, title)
			}
		})
	}
	if stepped == 0 {
		t.Error("no template gave the subtitle a step of its own")
	}
}
