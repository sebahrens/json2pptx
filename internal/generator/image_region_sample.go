package generator

import (
	"image"
	"math"
	"os"
	"sort"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// imageRegion is what a picture looks like under one text frame: the mean
// colour the contrast pass judges the text against, and the luminance of the
// darkest and lightest tenth of the sampled pixels, which say whether one ink
// can read across the whole frame (go-slide-creator-soa4b).
type imageRegion struct {
	Mean     svggen.Color
	DarkLum  float64 // relative luminance of the 10th percentile
	LightLum float64 // relative luminance of the 90th percentile
}

// imageRegionSamples is the sampling grid edge: 48 x 48 points cover a frame
// of any size without decoding more than the image itself.
const imageRegionSamples = 48

// sampleImageUnderText reads the pixels of the picture at path that lie under
// the text frame when the picture is placed in frame with fit (the placement
// the media insertion uses: cover crop or contain). ok is false when the file
// is not a decodable raster (an SVG, a missing file) or the text frame does
// not meet the picture.
//
// overlap is the part of the text frame that lies on the picture's pixels.
func sampleImageUnderText(path, fit string, focal *types.ImageFocalPoint, frame, text types.BoundingBox) (r imageRegion, overlap types.BoundingBox, ok bool) {
	p := GridImagePlacement(path, frame, fit, focal)
	if p.PixelW <= 0 || p.PixelH <= 0 || p.Bounds.Width <= 0 || p.Bounds.Height <= 0 {
		return imageRegion{}, types.BoundingBox{}, false
	}
	x0, y0 := max(text.X, p.Bounds.X), max(text.Y, p.Bounds.Y)
	x1 := min(text.X+text.Width, p.Bounds.X+p.Bounds.Width)
	y1 := min(text.Y+text.Height, p.Bounds.Y+p.Bounds.Height)
	if x1 <= x0 || y1 <= y0 {
		return imageRegion{}, types.BoundingBox{}, false
	}
	f, err := os.Open(path)
	if err != nil {
		return imageRegion{}, types.BoundingBox{}, false
	}
	defer func() { _ = f.Close() }()
	img, _, err := image.Decode(f)
	if err != nil {
		return imageRegion{}, types.BoundingBox{}, false
	}
	b := img.Bounds()
	// The visible window of the source, as fractions of its width / height.
	cropL, cropR := float64(p.Crop.L)/100000, float64(p.Crop.R)/100000
	cropT, cropB := float64(p.Crop.T)/100000, float64(p.Crop.B)/100000
	var sumR, sumG, sumB float64
	lums := make([]float64, 0, imageRegionSamples*imageRegionSamples)
	for iy := range imageRegionSamples {
		fy := (float64(iy) + 0.5) / imageRegionSamples
		ey := float64(y0) + fy*float64(y1-y0)
		vy := (ey - float64(p.Bounds.Y)) / float64(p.Bounds.Height)
		sy := b.Min.Y + int((cropT+vy*(1-cropT-cropB))*float64(b.Dy()))
		for ix := range imageRegionSamples {
			fx := (float64(ix) + 0.5) / imageRegionSamples
			ex := float64(x0) + fx*float64(x1-x0)
			vx := (ex - float64(p.Bounds.X)) / float64(p.Bounds.Width)
			sx := b.Min.X + int((cropL+vx*(1-cropL-cropR))*float64(b.Dx()))
			sx, sy = min(max(sx, b.Min.X), b.Max.X-1), min(max(sy, b.Min.Y), b.Max.Y-1)
			r, g, bl, a := img.At(sx, sy).RGBA()
			if a < 0x8000 {
				continue // transparent: the layout shows through, not the picture
			}
			// RGBA() is alpha-premultiplied; undo it before taking the colour.
			c := svggen.Color{
				R: uint8(min(255, uint32(float64(r)/float64(a)*255+0.5))),
				G: uint8(min(255, uint32(float64(g)/float64(a)*255+0.5))),
				B: uint8(min(255, uint32(float64(bl)/float64(a)*255+0.5))),
				A: 1,
			}
			sumR += float64(c.R)
			sumG += float64(c.G)
			sumB += float64(c.B)
			lums = append(lums, c.Luminance())
		}
	}
	n := float64(len(lums))
	if n < imageRegionSamples*imageRegionSamples/2 {
		return imageRegion{}, types.BoundingBox{}, false
	}
	sort.Float64s(lums)
	return imageRegion{
		Mean: svggen.Color{
			R: uint8(math.Round(sumR / n)), G: uint8(math.Round(sumG / n)), B: uint8(math.Round(sumB / n)), A: 1,
		},
		DarkLum:  lums[int(n*0.10)],
		LightLum: lums[int(n*0.90)],
	}, types.BoundingBox{X: x0, Y: y0, Width: x1 - x0, Height: y1 - y0}, true
}

// contrastOfLuminances is the WCAG contrast ratio between two relative
// luminances.
func contrastOfLuminances(a, b float64) float64 {
	hi, lo := math.Max(a, b), math.Min(a, b)
	return (hi + 0.05) / (lo + 0.05)
}

// inkReadsAcross reports whether one ink colour reads on every part of the
// region: at least the large-text bar against both its darkest and its
// lightest tenth.
func inkReadsAcross(ink svggen.Color, r imageRegion) bool {
	l := ink.Luminance()
	return contrastOfLuminances(l, r.DarkLum) >= svggen.WCAGAALarge &&
		contrastOfLuminances(l, r.LightLum) >= svggen.WCAGAALarge
}

// scrimReadMargin is the contrast an ink must clear, over the large-text bar,
// against the darkest and lightest tenth of a region a scrim was planned for:
// the extremes are known as luminances, not colours, so the estimate gets room.
const scrimReadMargin = 0.3

// inkRegion is a picture region the ink written over it must read across, with
// the room the planner that validated it asked for.
type inkRegion struct {
	imageRegion
	margin float64
	// templateOwn marks a placeholder's text over the layout's own artwork: the
	// template chose that ink for that picture, so it is kept while it is
	// legible against the artwork's mean (artInkTolerance of the bar) instead of
	// having to clear the bar across every pixel (go-slide-creator-xznqg).
	templateOwn bool
}

// artInkTolerance is the share of the WCAG bar the template's own ink over its
// own artwork must still reach: white on a mid-tone photo at 2.99 against a 3.0
// bar is the design, not a defect.
const artInkTolerance = 0.9

// reads reports whether one ink reads across the whole region.
func (r *inkRegion) reads(ink svggen.Color) bool {
	l := ink.Luminance()
	bar := svggen.WCAGAALarge + r.margin
	return contrastOfLuminances(l, r.DarkLum) >= bar && contrastOfLuminances(l, r.LightLum) >= bar
}
