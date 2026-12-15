package generator

import (
	"context"
	"encoding/xml"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// legalFooterTemplate is a shipped designer template whose layouts carry a
// literal legal line in their footer placeholder. No shipped template does, so
// the fixture adds it.
func legalFooterTemplate(t *testing.T) string {
	t.Helper()
	return withFooterText(t, "studio-rail", "Confidential 2024", "")
}

func TestNativeFooterKeepsLiteralLegalTextWhenNoFooterIsConfigured(t *testing.T) {
	templatePath := legalFooterTemplate(t)
	for _, layout := range []string{"slideLayout3", "slideLayout4"} {
		t.Run(layout, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "legal-footer.pptx")
			_, _, err := generateSinglePass(context.Background(), GenerationRequest{
				TemplatePath: templatePath, OutputPath: output, ExcludeTemplateSlides: true,
				Slides: []SlideSpec{{LayoutID: layout, Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Required title"}}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			var slide struct {
				Text []string `xml:"cSld>spTree>sp>txBody>p>r>t"`
			}
			if err := xml.Unmarshal([]byte(testutil.ReadZipEntryString(t, output, "ppt/slides/slide1.xml")), &slide); err != nil {
				t.Fatal(err)
			}
			text := strings.Join(slide.Text, "\n")
			for _, required := range []string{"Required title", "Confidential 2024"} {
				if strings.Count(text, required) != 1 {
					t.Errorf("required text %q must remain exactly once", required)
				}
			}
		})
	}
}

// go-slide-creator-csclk.89: with deck chrome on, a slide where the chrome is
// suppressed (title/closing) must not fall back to the template's literal
// footer text while every other slide carries the deck footer.
func TestSkippedChromeSlideDropsTemplateFooterText(t *testing.T) {
	output := filepath.Join(t.TempDir(), "chrome-skip.pptx")
	_, _, err := generateSinglePass(context.Background(), GenerationRequest{
		TemplatePath: legalFooterTemplate(t), OutputPath: output, ExcludeTemplateSlides: true,
		Footer: &FooterConfig{Enabled: true, LeftText: "Deck chrome"},
		Slides: []SlideSpec{
			{LayoutID: "slideLayout3", SkipFooter: true, Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Cover"}}},
			{LayoutID: "slideLayout3", Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Body"}}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	for slide, want := range map[string]string{"ppt/slides/slide1.xml": "", "ppt/slides/slide2.xml": "Deck chrome"} {
		xmlText := testutil.ReadZipEntryString(t, output, slide)
		if strings.Contains(xmlText, "Confidential 2024") {
			t.Errorf("%s keeps the template's stale footer text", slide)
		}
		if want != "" && !strings.Contains(xmlText, want) {
			t.Errorf("%s lost the deck footer %q", slide, want)
		}
	}
}
