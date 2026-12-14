package generator

import (
	"image"
	_ "image/gif"  // decoders for the pictures a slide places
	_ "image/jpeg" // decoders for the pictures a slide places
	_ "image/png"  // decoders for the pictures a slide places
	"os"
	"sort"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// Chrome over a photo (go-slide-creator-ruub9). A picture that reaches the
// footer band used to cost the slide its footer text and page number outright,
// because chrome contrast is resolved against the layout background and the
// photo's pixels were never looked at. The pixels under the footer slots are
// now sampled: when the layout's own footer ink (or a theme text colour)
// clears WCAG AA against them, the chrome is drawn in it; only a photo nothing
// clears still omits the chrome and reports CHROME_OVER_IMAGE.

const (
	// photoSampleCols x photoSampleRows is the grid of pixels read from the
	// part of a picture that lies under the footer slots.
	photoSampleCols, photoSampleRows = 48, 6
	// photoWorstCaseContrast is the contrast the ink must keep against the
	// worst of the sampled pixels (the 10% closest to it in lightness), so a
	// photo that is dark on average but has a bright patch under the text does
	// not pass on its mean alone.
	photoWorstCaseContrast = 3.0
)

// pictureSource is a placed picture whose pixels can be read: the file, the
// frame it fills on the slide and the crop that frame applies to it.
type pictureSource struct {
	frame types.BoundingBox
	path  string
	crop  *pptx.SrcRect
}

// recordPictureSource remembers a placed raster picture's file and crop beside
// its frame, so the pixels under the footer chrome can be read later.
func (ctx *singlePassContext) recordPictureSource(slideNum int, frame types.BoundingBox, path string, crop *pptx.SrcRect) {
	if frame.Width <= 0 || frame.Height <= 0 || path == "" || IsSVGFile(path) {
		return
	}
	if ctx.pictureSources == nil {
		ctx.pictureSources = make(map[int][]pictureSource)
	}
	ctx.pictureSources[slideNum] = append(ctx.pictureSources[slideNum], pictureSource{frame: frame, path: path, crop: crop})
}

// photoStats summarises the pixels sampled under the footer slots.
type photoStats struct {
	mean, dark, light svggen.Color
	n                 int
}

// chromeInkOverPictures decides whether a slide whose picture reaches the
// footer band can still carry its chrome. hex is the colour to draw it in, ""
// meaning the colour it would have anyway; ok is false when nothing clears the
// sampled photo or a picture's pixels cannot be read.
func (ctx *singlePassContext) chromeInkOverPictures(slideNum int) (hex string, ok bool) {
	layoutID := ctx.slideContentMap[slideNum].LayoutID
	positions := ctx.getFooterPositionsForLayout(layoutID)
	stats, ok := ctx.photoUnderFooter(slideNum, positions)
	if !ok {
		return "", false
	}
	if stats.n == 0 {
		return "", true // no picture lies under a footer slot
	}
	colors := ctx.themeForLayout(layoutID).colors
	override := map[string]string(nil)
	if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
		override = template.ParseLayoutColorMapOverride(layoutData)
	}
	var inks []footerInk
	if declared := footerInksOf(positions); len(declared) > 0 {
		inks = declared
	} else {
		inks = []footerInk{{}}
	}
	var candidates []string
	for _, ink := range inks {
		candidates = append(candidates, inkHex(ink, override, colors))
	}
	candidates = append(candidates, pickThemeTextColor(stats.mean, colors, svggen.WCAGAANormal).Hex)
	for i, cand := range candidates {
		if !clearsPhoto(cand, stats) {
			continue
		}
		// The first candidate is the ink the chrome inherits: keep inheriting
		// it unless the layout background decided on a different colour.
		if i == 0 && len(inks) == 1 && ctx.chromeVerdictForLayout(layoutID, 0).hex == "" {
			return "", true
		}
		return cand, true
	}
	return "", false
}

// clearsPhoto reports whether ink reads on the photo: AA against its mean and
// the worst-case bar against the pixels nearest the ink's own lightness.
func clearsPhoto(inkHex string, st photoStats) bool {
	ink, err := svggen.ParseColor(inkHex)
	if err != nil {
		return false
	}
	worst := st.dark
	if ink.Luminance() > st.mean.Luminance() {
		worst = st.light
	}
	return ink.ContrastWith(st.mean) >= svggen.WCAGAANormal && ink.ContrastWith(worst) >= photoWorstCaseContrast
}

// photoUnderFooter samples every picture that reaches a footer slot. ok is
// false when such a picture has no readable source.
func (ctx *singlePassContext) photoUnderFooter(slideNum int, positions map[string]*transformXML) (photoStats, bool) {
	var slots []types.BoundingBox
	for _, key := range []string{"type:dt", "type:ftr", "type:sldNum"} {
		if p := positions[key]; p != nil {
			slots = append(slots, types.BoundingBox{X: p.Offset.X, Y: p.Offset.Y, Width: p.Extent.CX, Height: p.Extent.CY})
		}
	}
	var pixels []svggen.Color
	for _, frame := range ctx.pictureFrames[slideNum] {
		if !boundsOverlapAny(frame, slots) {
			continue
		}
		src, found := ctx.pictureSourceFor(slideNum, frame)
		if !found {
			return photoStats{}, false
		}
		img, err := decodeImageFile(src.path)
		if err != nil {
			return photoStats{}, false
		}
		for _, slot := range slots {
			pixels = append(pixels, samplePicture(img, src, slot)...)
		}
	}
	return summarizePixels(pixels), true
}

func (ctx *singlePassContext) pictureSourceFor(slideNum int, frame types.BoundingBox) (pictureSource, bool) {
	for _, s := range ctx.pictureSources[slideNum] {
		if s.frame == frame {
			return s, true
		}
	}
	return pictureSource{}, false
}

// boundsOverlapAny reports whether b overlaps any of the boxes.
func boundsOverlapAny(b types.BoundingBox, boxes []types.BoundingBox) bool {
	for _, o := range boxes {
		if intersectBounds(b, o).Width > 0 {
			return true
		}
	}
	return false
}

// intersectBounds is the overlap of two boxes; a zero width means none.
func intersectBounds(a, b types.BoundingBox) types.BoundingBox {
	x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
	x1, y1 := min(a.X+a.Width, b.X+b.Width), min(a.Y+a.Height, b.Y+b.Height)
	if x1 <= x0 || y1 <= y0 {
		return types.BoundingBox{}
	}
	return types.BoundingBox{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}
}

func decodeImageFile(path string) (image.Image, error) {
	f, err := os.Open(path) //nolint:gosec // path was validated when the picture was placed
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	return img, err
}

// samplePicture reads a grid of pixels from the part of the picture that lies
// inside slot, mapping slide coordinates through the frame and its crop.
func samplePicture(img image.Image, src pictureSource, slot types.BoundingBox) []svggen.Color {
	region := intersectBounds(src.frame, slot)
	if region.Width <= 0 {
		return nil
	}
	x0, x1, y0, y1 := 0.0, 1.0, 0.0, 1.0
	if c := src.crop; c != nil {
		x0, x1 = float64(c.L)/100000, 1-float64(c.R)/100000
		y0, y1 = float64(c.T)/100000, 1-float64(c.B)/100000
	}
	b := img.Bounds()
	out := make([]svggen.Color, 0, photoSampleCols*photoSampleRows)
	for r := 0; r < photoSampleRows; r++ {
		for c := 0; c < photoSampleCols; c++ {
			sx := float64(region.X) + (float64(c)+0.5)/photoSampleCols*float64(region.Width)
			sy := float64(region.Y) + (float64(r)+0.5)/photoSampleRows*float64(region.Height)
			u := x0 + (sx-float64(src.frame.X))/float64(src.frame.Width)*(x1-x0)
			v := y0 + (sy-float64(src.frame.Y))/float64(src.frame.Height)*(y1-y0)
			px := b.Min.X + min(max(int(u*float64(b.Dx())), 0), b.Dx()-1)
			py := b.Min.Y + min(max(int(v*float64(b.Dy())), 0), b.Dy()-1)
			out = append(out, compositeOnWhite(img.At(px, py)))
		}
	}
	return out
}

// compositeOnWhite reads a pixel as the opaque colour it shows on a white page.
func compositeOnWhite(c interface{ RGBA() (r, g, b, a uint32) }) svggen.Color {
	r, g, b, a := c.RGBA()
	over := func(v uint32) uint8 { return uint8((v + (0xffff - a)) >> 8) }
	return svggen.Color{R: over(r), G: over(g), B: over(b), A: 1}
}

// summarizePixels is the mean colour of the samples and the colours at the 10th
// and 90th percentile of lightness.
func summarizePixels(pixels []svggen.Color) photoStats {
	if len(pixels) == 0 {
		return photoStats{}
	}
	var sr, sg, sb float64
	for _, p := range pixels {
		sr, sg, sb = sr+float64(p.R), sg+float64(p.G), sb+float64(p.B)
	}
	n := float64(len(pixels))
	sort.Slice(pixels, func(i, j int) bool { return pixels[i].Luminance() < pixels[j].Luminance() })
	return photoStats{
		mean:  svggen.Color{R: uint8(sr / n), G: uint8(sg / n), B: uint8(sb / n), A: 1},
		dark:  pixels[len(pixels)/10],
		light: pixels[len(pixels)-1-len(pixels)/10],
		n:     len(pixels),
	}
}
