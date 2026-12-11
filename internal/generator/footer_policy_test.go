package generator

import (
	"archive/zip"
	"context"
	"io"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// footerSlide generates a one-slide deck with chrome from tpl on layoutID and
// returns the slide XML and the warnings.
func footerSlide(t *testing.T, tpl, layoutID string) (string, []string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "out.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Footer:                &FooterConfig{Enabled: true, LeftText: "Acme"},
		Slides: []SlideSpec{{LayoutID: layoutID, Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "One"},
		}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name == "ppt/slides/slide1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			return string(b), res.Warnings
		}
	}
	t.Fatal("no slide1.xml")
	return "", nil
}

func withHF(attrs string) func(string) string {
	return func(s string) string {
		return strings.Replace(s, "</p:sldLayout>", `<p:hf `+attrs+`/></p:sldLayout>`, 1)
	}
}

// TestFooterPolicy covers go-slide-creator-sx8m7.
func TestFooterPolicy(t *testing.T) {
	const layout = "ppt/slideLayouts/slideLayout2.xml"

	t.Run("a layout that merely omits footer placeholders still gets the footer", func(t *testing.T) {
		slide, _ := footerSlide(t, templateWithLayout(t, nil), "slideLayout2")
		if !strings.Contains(slide, "Acme") || !strings.Contains(slide, `type="slidenum"`) {
			t.Errorf("footer line and page number must be drawn:\n%s", slide)
		}
	})

	t.Run("layout hf sldNum=0 hides the page number only", func(t *testing.T) {
		tpl := templateWithLayout(t, map[string]func(string) string{layout: withHF(`sldNum="0"`)})
		slide, warnings := footerSlide(t, tpl, "slideLayout2")
		if strings.Contains(slide, `type="slidenum"`) {
			t.Errorf("page number drawn on a layout that turns it off:\n%s", slide)
		}
		if !strings.Contains(slide, "Acme") {
			t.Errorf("footer line must stay:\n%s", slide)
		}
		if !strings.Contains(strings.Join(warnings, "\n"), "sldNum") {
			t.Errorf("hidden page number is not reported: %v", warnings)
		}
	})

	t.Run("layout hf dt=0 ftr=0 hides the footer line only", func(t *testing.T) {
		tpl := templateWithLayout(t, map[string]func(string) string{layout: withHF(`dt="0" ftr="0"`)})
		slide, _ := footerSlide(t, tpl, "slideLayout2")
		if strings.Contains(slide, "Acme") {
			t.Errorf("footer line drawn on a layout that turns it off:\n%s", slide)
		}
		if !strings.Contains(slide, `type="slidenum"`) {
			t.Errorf("page number must stay:\n%s", slide)
		}
	})

	t.Run("hf on the master alone changes nothing", func(t *testing.T) {
		tpl := templateWithLayout(t, map[string]func(string) string{
			"ppt/slideMasters/slideMaster1.xml": func(s string) string {
				return strings.Replace(s, "</p:sldMaster>", `<p:hf sldNum="0" ftr="0" dt="0"/></p:sldMaster>`, 1)
			},
		})
		slide, _ := footerSlide(t, tpl, "slideLayout2")
		if !strings.Contains(slide, "Acme") || !strings.Contains(slide, `type="slidenum"`) {
			t.Errorf("a master's hf must not hide the footer:\n%s", slide)
		}
	})

	t.Run("footer text takes the size of the template's placeholder", func(t *testing.T) {
		tpl := templateWithLayout(t, map[string]func(string) string{
			"ppt/slideMasters/slideMaster1.xml": func(s string) string {
				return regexp.MustCompile(`sz="1200"`).ReplaceAllString(s, `sz="900"`)
			},
		})
		slide, _ := footerSlide(t, tpl, "slideLayout2")
		for _, part := range strings.Split(slide, "<p:sp>") {
			if strings.Contains(part, "Acme") || strings.Contains(part, `type="slidenum"`) {
				if !strings.Contains(part, `sz="900"`) {
					t.Errorf("footer shape not drawn at the placeholder's 9pt:\n%s", part)
				}
			}
		}
	})
}
