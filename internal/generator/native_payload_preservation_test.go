package generator

import (
	"context"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

var (
	themeOrMasterPart = regexp.MustCompile(`^ppt/(theme/theme\d+\.xml|slideMasters/slideMaster\d+\.xml)$`)
	layoutPart        = regexp.MustCompile(`^ppt/slideLayouts/slideLayout\d+\.xml$`)
	// nativeDesignMarkers are the authored design facts of a layout part the
	// generator must not move: shape frames, backgrounds, artwork opacity,
	// artwork descriptions and each body shape's list style.
	nativeDesignMarkers = []*regexp.Regexp{
		regexp.MustCompile(`<a:off [^>]*/><a:ext [^>]*/>`),
		regexp.MustCompile(`(?s)<p:bg>.*?</p:bg>`),
		regexp.MustCompile(`<a:alphaModFix[^>]*/>`),
		regexp.MustCompile(`descr="[^"]*"`),
		regexp.MustCompile(`(?s)<a:lstStyle>.*?</a:lstStyle>`),
	}
)

// generateNativeProbe renders a content slide, a two-column slide and a
// section slide, the layouts every shipped template shares.
func generateNativeProbe(t *testing.T, templatePath string) string {
	t.Helper()
	output := filepath.Join(t.TempDir(), "probe.pptx")
	_, _, err := generateSinglePass(context.Background(), GenerationRequest{
		TemplatePath: templatePath, OutputPath: output, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{
			{LayoutID: "slideLayout2", Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: "Required review title"},
				{PlaceholderID: "body", Type: ContentBullets, Value: []string{"Required parent wording", "\tRequired child wording", "Required final wording"}},
			}},
			{LayoutID: "slideLayout3", Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: "Two columns"},
				{PlaceholderID: "body", Type: ContentBullets, Value: []string{"Left parent", "\tLeft child"}},
				{PlaceholderID: "body_2", Type: ContentBullets, Value: []string{"Right parent", "\tRight child"}},
			}},
			{LayoutID: "slideLayout4", Content: []ContentItem{
				{PlaceholderID: "title", Type: ContentText, Value: "Section title"},
				{PlaceholderID: "body", Type: ContentText, Value: "07"},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return output
}

// designMarkers lists, in document order, every authored design fact of a
// layout part.
func designMarkers(layoutXML string) []string {
	var out []string
	for _, re := range nativeDesignMarkers {
		out = append(out, re.FindAllString(layoutXML, -1)...)
	}
	return out
}

// Generation must not rewrite what a template's designer authored. The theme
// and the slide masters reach the output byte for byte; every layout keeps its
// frames, backgrounds, artwork opacity and description and list styles (the
// generator may normalise placeholder names, so layouts are compared by those
// design facts, not by bytes); and the authored wording lands exactly once.
func TestNativePayloadSurvivesGeneration(t *testing.T) {
	for _, name := range testutil.CoreTemplateNames() {
		t.Run(name, func(t *testing.T) {
			templatePath := filepath.Join(testutil.TemplatesDir(), name+".pptx")
			output := generateNativeProbe(t, templatePath)
			source := testutil.ReadZipFiles(t, templatePath)
			generated := testutil.ReadZipFiles(t, output)
			checked := 0
			for part, want := range source {
				switch {
				case themeOrMasterPart.MatchString(part):
					got, ok := generated[part]
					if !ok || string(got) != string(want) {
						t.Errorf("generation dropped or changed the native %s", part)
					}
					checked++
				case layoutPart.MatchString(part):
					got, ok := generated[part]
					if !ok {
						t.Errorf("generation dropped %s", part)
						continue
					}
					if !slices.Equal(designMarkers(string(want)), designMarkers(string(got))) {
						t.Errorf("generation changed the authored design of %s", part)
					}
					checked++
				}
			}
			if checked == 0 {
				t.Fatal("no native part was compared")
			}
			slide := testutil.ReadZipEntryString(t, output, "ppt/slides/slide1.xml")
			for _, text := range []string{"Required review title", "Required parent wording", "Required child wording", "Required final wording"} {
				if strings.Count(slide, "<a:t>"+text+"</a:t>") != 1 {
					t.Errorf("complete required text %q must remain exactly once", text)
				}
			}
		})
	}
}
