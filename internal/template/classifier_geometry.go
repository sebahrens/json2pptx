package template

import "github.com/sebahrens/json2pptx/internal/types"

// The classifier's EMU thresholds were tuned on a 13.33 x 7.5 in slide. A
// design drawn at 10 x 5.625 in is the same design at another unit scale, so
// every threshold is a fraction of the slide size, and the thresholds below
// are the reference values those fractions are taken from
// (go-slide-creator-lgdqc).
const (
	refSlideWidth  int64 = 12192000
	refSlideHeight int64 = 6858000
)

// slideGeom is the slide size the classifier measures against.
type slideGeom struct{ w, h int64 }

// geomOf returns the layout's slide size, or the reference size when unknown.
func geomOf(layout *types.LayoutMetadata) slideGeom {
	if layout == nil || layout.SlideWidth <= 0 || layout.SlideHeight <= 0 {
		return slideGeom{refSlideWidth, refSlideHeight}
	}
	return slideGeom{layout.SlideWidth, layout.SlideHeight}
}

// x scales a horizontal reference length to this slide.
func (g slideGeom) x(v int64) int64 { return v * g.w / refSlideWidth }

// y scales a vertical reference length to this slide.
func (g slideGeom) y(v int64) int64 { return v * g.h / refSlideHeight }

// areaRatio is this slide's area over the reference slide's.
func (g slideGeom) areaRatio() float64 {
	return float64(g.w) * float64(g.h) / (float64(refSlideWidth) * float64(refSlideHeight))
}

func (g slideGeom) titleBottom() int64      { return g.h / 2 }
func (g slideGeom) yTolerance() int64       { return g.y(emuYTolerance) }
func (g slideGeom) xSeparation() int64      { return g.x(emuXMinSeparation) }
func (g slideGeom) largeImageW() int64      { return g.x(emuLargeImageWidth) }
func (g slideGeom) largeImageH() int64      { return g.y(emuLargeImageHeight) }
func (g slideGeom) titleTopMax() int64      { return g.h / 5 }
func (g slideGeom) titleHeightMax() int64   { return g.y(structuralTitleHeightMax) }
func (g slideGeom) overlapTolerance() int64 { return g.x(180000) }

// usableBodyChars is the capacity a body slot needs to hold content: the
// reference capacity scaled by the slide's area (capacity is box area over
// glyph area), never below one line.
func (g slideGeom) usableBodyChars() int {
	return max(int(float64(minUsableBodyChars)*g.areaRatio()), 20)
}

// minUsableAreaEMU is the area a body box without a known capacity needs.
func (g slideGeom) minUsableAreaEMU() int64 {
	return int64(float64(2000000*2000000) * g.areaRatio())
}

// compactTitleChars is the compact-title capacity ceiling scaled with the
// slide area like the body capacity.
func (g slideGeom) compactTitleChars() int {
	return max(int(float64(compactTitleMaxChars)*g.areaRatio()), 8)
}
