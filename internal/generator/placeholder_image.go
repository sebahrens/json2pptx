package generator

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

var placeholderNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)

// IsPlaceholderImage reports whether path is a placeholder picture value
// ("placeholder:photo"); the engine draws it at the box size and flags it
// PLACEHOLDER_IMAGE (go-slide-creator-gic39).
func IsPlaceholderImage(path string) bool { return types.IsPlaceholderImage(path) }

// ValidPlaceholderImage reports whether path is "placeholder:<name>" with a
// lower-case name of up to 24 letters, digits and hyphens.
func ValidPlaceholderImage(path string) bool {
	return IsPlaceholderImage(path) && placeholderNameRe.MatchString(strings.TrimPrefix(path, types.PlaceholderImagePrefix))
}

// placeholderAlt is the alt text of a placeholder picture whose author set none.
func placeholderAlt(path, alt string) string {
	if alt != "" {
		return alt
	}
	return "Placeholder " + strings.TrimPrefix(path, types.PlaceholderImagePrefix) + " (replace before shipping)"
}

// materializePlaceholderImage turns a placeholder value into a real PNG sized
// to frame and coloured from the slide's theme, and reports the
// PLACEHOLDER_IMAGE finding at sourcePath. ok is false (an
// IMAGE_ASSET_UNAVAILABLE finding is raised) for a malformed value or a frame
// it cannot draw.
func (ctx *singlePassContext) materializePlaceholderImage(slideNum int, path string, frame types.BoundingBox, sourcePath string) (string, bool) {
	if !ValidPlaceholderImage(path) {
		ctx.reportUnavailableImage("image", path, sourcePath, `placeholder picture must be "placeholder:<name>" (for example placeholder:photo)`)
		return "", false
	}
	data, err := placeholderImagePNG(frame, ctx.themeForSlide(slideNum).colors)
	if err != nil {
		ctx.reportUnavailableImage("image", path, sourcePath, err.Error())
		return "", false
	}
	f, err := os.CreateTemp("", "j2p-placeholder-*.png")
	if err != nil {
		ctx.reportUnavailableImage("image", path, sourcePath, "cannot write placeholder picture")
		return "", false
	}
	name := f.Name()
	_, werr := f.Write(data)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		_ = os.Remove(name)
		ctx.reportUnavailableImage("image", path, sourcePath, "cannot write placeholder picture")
		return "", false
	}
	ctx.svgCleanupFuncs = append(ctx.svgCleanupFuncs, func() { _ = os.Remove(name) })
	ctx.emitFitFinding(patterns.PlaceholderImage(sourcePath, path))
	return filepath.Clean(name), true
}

const (
	placeholderMaxPx = 1280
	placeholderMinPx = 24
	emuPerPx96       = 9525
	placeholderWord  = "PLACEHOLDER"
)

// placeholderImagePNG draws the wireframe picture for a frame: a tinted field,
// a frame line, the two diagonals, a sun-and-mountains glyph and the word
// PLACEHOLDER, all from the theme's lt2 / dk2 so it reads on any template.
func placeholderImagePNG(frame types.BoundingBox, theme []types.ThemeColor) ([]byte, error) {
	if frame.Width <= 0 || frame.Height <= 0 {
		return nil, fmt.Errorf("image frame must have positive dimensions")
	}
	w, h := float64(frame.Width)/emuPerPx96, float64(frame.Height)/emuPerPx96
	if scale := float64(placeholderMaxPx) / math.Max(w, h); scale < 1 {
		w, h = w*scale, h*scale
	}
	W, H := max(placeholderMinPx, int(math.Round(w))), max(placeholderMinPx, int(math.Round(h)))
	bg := themeRGBA(theme, "lt2", color.RGBA{0xE7, 0xE6, 0xE6, 0xFF})
	ink := mixRGBA(bg, themeRGBA(theme, "dk2", color.RGBA{0x44, 0x54, 0x6A, 0xFF}), 0.45)
	img := image.NewRGBA(image.Rect(0, 0, W, H))
	fillRect(img, 0, 0, W, H, bg)
	t := max(1, min(W, H)/160)
	diag := mixRGBA(bg, ink, 0.55)
	drawLine(img, 0, 0, W-1, H-1, t, diag)
	drawLine(img, W-1, 0, 0, H-1, t, diag)
	strokeRect(img, 0, 0, W, H, t, ink)
	drawPlaceholderGlyph(img, bg, ink)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// drawPlaceholderGlyph paints a sun and two mountains on a bg plate in the
// middle of img, with the word PLACEHOLDER under them when the frame is wide
// enough to hold it.
func drawPlaceholderGlyph(img *image.RGBA, bg, ink color.RGBA) {
	W, H := img.Bounds().Dx(), img.Bounds().Dy()
	g := int(math.Round(float64(min(W, H)) * 0.30))
	if g < 12 {
		return
	}
	px := max(1, g/38)
	textW := len(placeholderWord)*6*px - px
	half := max(g, textW/2+3*px)
	showText := 2*half <= W-4*px && g+14*px <= H
	plateH := g
	if showText {
		plateH = g + 12*px
	}
	cx, cy := W/2, H/2
	x0, y0 := cx-half, cy-plateH/2
	fillRect(img, x0, y0, 2*half, plateH, bg)
	strokeRect(img, x0, y0, 2*half, plateH, max(1, px/2), ink)
	r := g / 7
	fillCircle(img, cx-g/2+r+px, y0+r+3*px, r, ink)
	base := y0 + g - 3*px
	fillTriangle(img, cx-g/2, base, cx-g/6, base-g*45/100, cx+g/8, ink)
	fillTriangle(img, cx-g/10, base, cx+g/5, base-g*62/100, cx+g/2, ink)
	if showText {
		drawWord(img, cx-textW/2, y0+g+px, px, ink)
	}
}

// placeholderFont is a 5x7 bitmap font for the letters of PLACEHOLDER; each
// row is five bits, most significant bit leftmost.
var placeholderFont = map[rune][7]uint8{
	'P': {0x1E, 0x11, 0x11, 0x1E, 0x10, 0x10, 0x10},
	'L': {0x10, 0x10, 0x10, 0x10, 0x10, 0x10, 0x1F},
	'A': {0x0E, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'C': {0x0E, 0x11, 0x10, 0x10, 0x10, 0x11, 0x0E},
	'E': {0x1F, 0x10, 0x10, 0x1E, 0x10, 0x10, 0x1F},
	'H': {0x11, 0x11, 0x11, 0x1F, 0x11, 0x11, 0x11},
	'O': {0x0E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x0E},
	'D': {0x1E, 0x11, 0x11, 0x11, 0x11, 0x11, 0x1E},
	'R': {0x1E, 0x11, 0x11, 0x1E, 0x14, 0x12, 0x11},
}

func drawWord(img *image.RGBA, x, y, px int, c color.RGBA) {
	for i, r := range placeholderWord {
		for ry, bits := range placeholderFont[r] {
			for rx := 0; rx < 5; rx++ {
				if bits&(1<<(4-rx)) != 0 {
					fillRect(img, x+(i*6+rx)*px, y+ry*px, px, px, c)
				}
			}
		}
	}
}

func themeRGBA(theme []types.ThemeColor, name string, fallback color.RGBA) color.RGBA {
	for _, c := range theme {
		if c.Name != name {
			continue
		}
		var r, g, b uint8
		hex := strings.TrimPrefix(c.RGB, "#")
		if len(hex) == 6 {
			if _, err := fmt.Sscanf(hex, "%02x%02x%02x", &r, &g, &b); err == nil {
				return color.RGBA{r, g, b, 0xFF}
			}
		}
	}
	return fallback
}

func mixRGBA(a, b color.RGBA, t float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*(1-t) + float64(y)*t)) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 0xFF}
}

func fillRect(img *image.RGBA, x, y, w, h int, c color.RGBA) {
	b := img.Bounds()
	for yy := max(y, b.Min.Y); yy < min(y+h, b.Max.Y); yy++ {
		for xx := max(x, b.Min.X); xx < min(x+w, b.Max.X); xx++ {
			img.SetRGBA(xx, yy, c)
		}
	}
}

func strokeRect(img *image.RGBA, x, y, w, h, t int, c color.RGBA) {
	fillRect(img, x, y, w, t, c)
	fillRect(img, x, y+h-t, w, t, c)
	fillRect(img, x, y, t, h, c)
	fillRect(img, x+w-t, y, t, h, c)
}

func drawLine(img *image.RGBA, x0, y0, x1, y1, t int, c color.RGBA) {
	steps := max(absInt(x1-x0), absInt(y1-y0))
	for i := 0; i <= steps; i++ {
		f := float64(i) / float64(max(steps, 1))
		x := int(math.Round(float64(x0) + f*float64(x1-x0)))
		y := int(math.Round(float64(y0) + f*float64(y1-y0)))
		fillRect(img, x-t/2, y-t/2, t, t, c)
	}
}

func absInt(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func fillCircle(img *image.RGBA, cx, cy, r int, c color.RGBA) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				fillRect(img, cx+x, cy+y, 1, 1, c)
			}
		}
	}
}

// fillTriangle fills the triangle whose base runs (x0,y)-(x2,y) with apex
// (x1,ay) above it.
func fillTriangle(img *image.RGBA, x0, y, x1, ay, x2 int, c color.RGBA) {
	for yy := ay; yy <= y; yy++ {
		f := float64(yy-ay) / float64(max(y-ay, 1))
		l := int(math.Round(float64(x1) + f*float64(x0-x1)))
		r := int(math.Round(float64(x1) + f*float64(x2-x1)))
		fillRect(img, l, yy, r-l+1, 1, c)
	}
}
