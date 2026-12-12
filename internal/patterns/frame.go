package patterns

import (
	"math"

	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// Frame scale (go-slide-creator-8gvch). A pattern is designed in points on the
// standard 13.33 x 7.5in slide. On a slide of another size it expands against
// the REFERENCE frame — the content frame mapped back to the standard size by
// one factor k (shapegrid.FrameScaleFor) — and the grid it returns resolves at
// that frame and is multiplied by k when it is placed (shapegrid.Grid
// FrameScale). So a poster, a 26.7in slide and a 6.3in handout are each given
// the pattern's own arrangement and type ladder.

// FrameScale is the factor the slide's reference frame is scaled by: 1 when
// the context's slide is within the reference size's tolerance (or unknown),
// and for a context already at the reference frame (AtFrame).
func (c ExpandContext) FrameScale() float64 {
	if c.framed {
		return 1
	}
	return shapegrid.FrameStepScale(shapegrid.FrameScaleFor(c.SlideWidth, c.SlideHeight, c.TemplateBodyPt()), c.FrameStep)
}

// AtFrame returns the context mapped to the reference frame, and the factor k
// that maps it back (1 and the context itself when no mapping applies): the
// slide, content bounds, content zone and template grid divided by k, the
// template body size with them.
func (c ExpandContext) AtFrame() (ExpandContext, float64) {
	k := c.FrameScale()
	if k == 1 {
		return c, 1
	}
	div := func(v int64) int64 { return int64(math.Round(float64(v) / k)) }
	out := c
	out.framed = true
	out.SlideWidth, out.SlideHeight = div(c.SlideWidth), div(c.SlideHeight)
	out.LayoutBounds = LayoutBounds{X: div(c.LayoutBounds.X), Y: div(c.LayoutBounds.Y), Width: div(c.LayoutBounds.Width), Height: div(c.LayoutBounds.Height)}
	if z := c.ContentZone; z != nil {
		zone := *z
		for _, f := range []*int64{&zone.TitleBottom, &zone.FooterTop, &zone.LeftMargin, &zone.RightEdge, &zone.SlideWidth, &zone.SlideHeight, &zone.BodyTop, &zone.TextLeft, &zone.ContentTop} {
			*f = div(*f)
		}
		zone.GutterPt /= k
		zone.BodyPt /= k
		out.ContentZone = &zone
	}
	if m := c.Metadata; m != nil && m.Grid != nil {
		meta := *m
		grid := *m.Grid
		grid.GutterPt /= k
		grid.TitleGapPt /= k
		meta.Grid = &grid
		out.Metadata = &meta
	}
	return out, k
}
