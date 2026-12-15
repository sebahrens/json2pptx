package generator

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// writeFlatPNG writes an opaque single-colour picture.
func writeFlatPNG(t *testing.T, dir, name string, w, h int, c color.RGBA) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, c)
		}
	}
	return encodePNG(t, dir, name, img)
}

// writeBusyPNG writes a black and white checkerboard: a photo no single text
// colour reads on, whatever its mean.
func writeBusyPNG(t *testing.T, dir, name string, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{A: 255}
			if (x/8+y/8)%2 == 0 {
				c = color.RGBA{R: 255, G: 255, B: 255, A: 255}
			}
			img.SetRGBA(x, y, c)
		}
	}
	return encodePNG(t, dir, name, img)
}

func encodePNG(t *testing.T, dir, name string, img image.Image) string {
	t.Helper()
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// go-slide-creator-ruub9: a picture under the footer no longer costs the slide
// its footer and page number when a text colour reads on its pixels.
func TestChromeOverPhotoIsDrawnWhenAnInkClearsThePixels(t *testing.T) {
	footer := &FooterConfig{Enabled: true, LeftText: "Strictly Confidential"}
	slideOn := func(img string) ([]byte, bool) {
		result, slide := generateImageDeck(t, "harbor-artwork", footer, []SlideSpec{{LayoutID: "slideLayout24", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Full-bleed photo"},
			{PlaceholderID: "image", Type: ContentImage, Value: ImageContent{Path: img, Alt: "photo"}},
		}}})
		return slide, hasFinding(result.FitFindings, patterns.ErrCodeChromeOverImage, "")
	}
	dir := t.TempDir()

	for name, img := range map[string]string{
		"dark":  writeFlatPNG(t, dir, "dark.png", 1600, 900, color.RGBA{R: 10, G: 20, B: 40, A: 255}),
		"light": writeFlatPNG(t, dir, "light.png", 1600, 900, color.RGBA{R: 245, G: 245, B: 240, A: 255}),
	} {
		slide, omitted := slideOn(img)
		if omitted || !bytes.Contains(slide, []byte("Strictly Confidential")) {
			t.Errorf("%s photo: footer text omitted although an ink reads on it (CHROME_OVER_IMAGE=%v)", name, omitted)
		}
	}

	// The ink actually differs with the photo: it is chosen against the pixels.
	darkSlide, _ := slideOn(filepath.Join(dir, "dark.png"))
	lightSlide, _ := slideOn(filepath.Join(dir, "light.png"))
	if inkOf(t, darkSlide) == inkOf(t, lightSlide) {
		t.Errorf("same footer ink on a dark and a light photo: %s", inkOf(t, darkSlide))
	}
	// A footer filled into the layout's own placeholder carries the colour
	// chosen against the photo as an explicit run fill (FOOTERPH).
	if !strings.Contains(inkOf(t, darkSlide)+inkOf(t, lightSlide), "srgbClr") {
		t.Errorf("neither footer carries an ink chosen against its photo: dark %q, light %q", inkOf(t, darkSlide), inkOf(t, lightSlide))
	}

	// A photo nothing clears still omits the chrome and says so.
	slide, omitted := slideOn(writeBusyPNG(t, dir, "busy.png", 1600, 900))
	if bytes.Contains(slide, []byte("Strictly Confidential")) || !omitted {
		t.Errorf("busy photo: footer drawn=%v, CHROME_OVER_IMAGE=%v; want omitted and reported",
			bytes.Contains(slide, []byte("Strictly Confidential")), omitted)
	}
}

// inkOf returns the colour of the footer-left run of a slide.
func inkOf(t *testing.T, slide []byte) string {
	t.Helper()
	sp := shapeNamed(string(slide), "Footer Left")
	if sp == "" {
		// A layout that declares a footer placeholder is filled in place: the
		// shape carrying the footer text is the footer.
		for _, part := range strings.Split(string(slide), "<p:sp>") {
			if strings.Contains(part, "Strictly Confidential") {
				sp = part
			}
		}
	}
	i := strings.Index(sp, "<a:solidFill>")
	if i < 0 {
		// A filled layout placeholder inherits the colour the layout declares
		// when that colour is the one that reads on the photo; the layout's
		// own ink is then the footer's ink.
		if strings.Contains(sp, `<p:ph type="ftr"`) {
			return "inherited from the layout"
		}
		t.Fatalf("footer-left carries no fill:\n%s", sp)
	}
	return sp[i : i+strings.Index(sp[i:], "</a:solidFill>")]
}
