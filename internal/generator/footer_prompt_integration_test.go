package generator

import (
	"context"
	"encoding/xml"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplateFooterPromptsDoNotLeakIntoGeneratedSlides(t *testing.T) {
	for _, tc := range []struct{ template, layout string }{
		{"studio-rail", "slideLayout2"},
		{"harbor-artwork", "slideLayout2"},
		{"atlas-multimaster", "slideLayout3"},
	} {
		for _, policy := range []string{"absent", "disabled", "enabled", "skipped"} {
			t.Run(tc.template+"/"+tc.layout+"/"+policy, func(t *testing.T) {
				templatePath := filepath.Join(testutil.TemplatesDir(), tc.template+".pptx")
				var footer *FooterConfig
				if policy != "absent" {
					footer = &FooterConfig{Enabled: policy != "disabled", LeftText: "Required configured footer"}
				}
				output := filepath.Join(t.TempDir(), "footer.pptx")
				_, _, err := generateSinglePass(context.Background(), GenerationRequest{
					TemplatePath: templatePath, OutputPath: output,
					ExcludeTemplateSlides: true, Footer: footer,
					Slides: []SlideSpec{{LayoutID: tc.layout, SkipFooter: policy == "skipped", Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Required source title"}}}},
				})
				if err != nil {
					t.Fatal(err)
				}
				var slide struct {
					Texts []string `xml:"cSld>spTree>sp>txBody>p>r>t"`
				}
				if err := xml.Unmarshal([]byte(testutil.ReadZipEntryString(t, output, "ppt/slides/slide1.xml")), &slide); err != nil {
					t.Fatal(err)
				}
				joined := strings.Join(slide.Texts, "\n")
				for _, prompt := range []string{"FOOTER TITLE", "PRESENTATION TITLE"} {
					if strings.Contains(joined, prompt) {
						t.Errorf("unrequested template footer prompt leaked: %q", prompt)
					}
				}
				if strings.Count(joined, "Required source title") != 1 {
					t.Error("required title must remain exactly once")
				}
				wantFooter := 0
				if policy == "enabled" {
					wantFooter = 1
				}
				if got := strings.Count(joined, "Required configured footer"); got != wantFooter {
					t.Errorf("configured footer occurs %d times; want %d", got, wantFooter)
				}
			})
		}
	}
}
