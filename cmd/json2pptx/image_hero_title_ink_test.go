package main

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/templates"
)

// A native title over an image-hero photo is white on the scrim on every
// shipped template, not the template's page ink (go-slide-creator-wco0r).
func TestImageHeroTitleReadsOnThePhoto(t *testing.T) {
	dir := t.TempDir()
	photo := filepath.Join(dir, "hero.png")
	img := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := range 180 {
		for x := range 320 {
			img.Set(x, y, color.RGBA{R: 40, G: 60, B: 90, A: 255})
		}
	}
	f, err := os.Create(photo)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	entries, err := templates.Embedded.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".pptx")
		if !ok {
			continue
		}
		t.Run(name, func(t *testing.T) {
			path := generateDeckForChromeTest(t, testTemplatesDir, name, map[string]any{
				"layout_id": "blank-title",
				"content":   []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Title on the photo"}},
				"pattern": map[string]any{"name": "image-hero", "values": map[string]any{
					"headline": "A platform for the next stage", "image": map[string]any{"path": photo}}},
			})
			slide := readZipText(t, path, "ppt/slides/slide1.xml")
			i := strings.Index(slide, "Title on the photo")
			if i < 0 {
				t.Fatal("title not on the slide")
			}
			if run := slide[strings.LastIndex(slide[:i], "<a:r>"):i]; !strings.Contains(run, `<a:srgbClr val="FFFFFF"`) {
				t.Errorf("title run is not white: %s", run)
			}
			// The pattern's band plus the panel under the title.
			if got := strings.Count(slide, `<a:alpha val="85000"/>`); got != 2 {
				t.Errorf("85%% black panels = %d, want the band and the title panel", got)
			}
		})
	}
}
