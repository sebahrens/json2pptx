package shapegrid

import (
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Standard 16:9 slide dimensions in EMU.
const (
	DefaultSlideWidthEMU  int64 = 12192000
	DefaultSlideHeightEMU int64 = 6858000

	// MinBottomMarginEMU is the minimum reserved space from the slide bottom
	// for footer clearance (~0.4 inches). Applied when no footer placeholder exists.
	MinBottomMarginEMU int64 = 365760 // 0.4 * 914400
)

// ContentZone defines the template-derived safe content area between title and footer.
// All values are in EMU. This is the single source of truth for where content can be placed.
type ContentZone struct {
	TitleBottom int64 // Y of title bottom edge
	FooterTop   int64 // Y of footer top edge
	LeftMargin  int64 // X of left content edge
	RightEdge   int64 // X of right content edge
	SlideWidth  int64
	SlideHeight int64
	// SideDecor is true when the template profile narrowed the horizontal zone
	// to avoid opaque master/layout artwork. Explicit slide-relative bounds
	// must then be clipped horizontally as well as vertically.
	SideDecor bool
	// BodyTop is the Y where the template starts native body content (the
	// body placeholder top), or 0 when unknown. It does not shrink the zone:
	// a top-anchored content-sized block hangs from it when the slack allows,
	// so pattern and native slides share one content line without taking
	// height from dense patterns (go-slide-creator-e17xy).
	BodyTop int64
	// TextLeft is the X where the slide title's text starts (title
	// placeholder X + its lIns), or 0 when unknown. Unfilled first-column
	// grid text is inset to start on it (go-slide-creator-svrpx).
	TextLeft int64
	// ContentTop, when non-zero, is where default grid bounds start instead
	// of TitleBottom + gap: the template's body line (BodyTop), committed only
	// when starting there costs the zone no height a full-area pattern needs
	// (go-slide-creator-e17xy). Explicit slide-relative bounds still clamp
	// against TitleBottom only.
	ContentTop int64
	// GutterPt is the template grid's gutter (metadata grid.gutter_pt), the
	// default column / row gap for grids that set none; 0 = the built-in 8pt
	// (go-slide-creator-5ms8c).
	GutterPt float64
	// BodyPt is the size, in points, of the template's own body text: the
	// body / content placeholder of the slide's layout (else of the template's
	// reference one-content layout), 0 when unknown. It is the size the
	// growth ceilings are derived from, so a sparse slide's type grows towards
	// what the template itself sets body text at rather than a constant
	// (go-slide-creator-jbugk).
	BodyPt float64
	// CanvasHex is the solid background colour of the slide's layout ("#RRGGBB"),
	// "" when the layout has none or a gradient / photo. Exhibit colours are
	// judged against it, so a dark layout does not take navy on navy
	// (go-slide-creator-3ga7n).
	CanvasHex string
	// CanvasBands are the darkest and lightest tones of a gradient / picture
	// layout background, top to bottom (nil when solid or not measurable).
	CanvasBands []types.BackgroundBand
	// TakeawayBelow is true when the slide's takeaway or source band sits under
	// the zone (the zone ends where the band begins): the post-layout fit pass
	// then keeps a block it does not fill at the top instead of centring it.
	TakeawayBelow bool
}

// DefaultBoundsFromZone derives grid bounds from a ContentZone, applying a gap (in points)
// between the title/footer edges and the content area.
func DefaultBoundsFromZone(zone ContentZone, gapPt float64) pptx.RectEmu {
	gapEMU := int64(gapPt * types.EMUPerPoint)
	top := zone.TitleBottom + gapEMU
	if zone.ContentTop > top {
		top = zone.ContentTop
	}
	bottom := zone.FooterTop - gapEMU
	height := bottom - top
	if height < 0 {
		height = 0
	}
	right := zone.RightEdge
	// Placeholders drawn for a wider canvas than the template's sldSz (a 4:3
	// deck with 16:9 master geometry) must not carry grids off the slide
	// (go-slide-creator-csclk.39). Keep the left margin symmetric.
	if zone.SlideWidth > 0 && right > zone.SlideWidth {
		right = zone.SlideWidth - zone.LeftMargin
	}
	width := right - zone.LeftMargin
	if width < 0 {
		width = 0
	}
	return pptx.RectEmu{
		X:  zone.LeftMargin,
		Y:  top,
		CX: width,
		CY: height,
	}
}

// ClampBoundsToZone ensures that bounds do not extend above the title bottom edge
// or below the footer top edge. The bounds are adjusted inward if they overlap chrome.
func ClampBoundsToZone(bounds pptx.RectEmu, zone ContentZone) pptx.RectEmu {
	// Clamp top edge: content must not start above title bottom
	if bounds.Y < zone.TitleBottom {
		delta := zone.TitleBottom - bounds.Y
		bounds.Y = zone.TitleBottom
		bounds.CY -= delta
		if bounds.CY < 0 {
			bounds.CY = 0
		}
	}
	// Clamp bottom edge: content must not extend below footer top
	if bounds.Y+bounds.CY > zone.FooterTop {
		bounds.CY = zone.FooterTop - bounds.Y
		if bounds.CY < 0 {
			bounds.CY = 0
		}
	}
	// Clamp right edge: content must stay on the slide canvas.
	if zone.SlideWidth > 0 && bounds.X+bounds.CX > zone.SlideWidth {
		bounds.CX = max(zone.SlideWidth-bounds.X, 0)
	}
	return bounds
}

// Default grid bounds as percentages of slide dimensions — content area below title.
var DefaultGridBoundsPct = [4]float64{5, 18, 90, 72} // x%, y%, w%, h%

// BoundsFromPercentages converts percentage-based bounds (x%, y%, w%, h%)
// to absolute EMU coordinates using the given slide dimensions.
// If slideWidth or slideHeight is 0, the 16:9 defaults are used.
func BoundsFromPercentages(xPct, yPct, wPct, hPct float64, slideWidth, slideHeight int64) pptx.RectEmu {
	if slideWidth <= 0 {
		slideWidth = DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = DefaultSlideHeightEMU
	}
	return pptx.RectEmu{
		X:  PctToEMU(xPct, slideWidth),
		Y:  PctToEMU(yPct, slideHeight),
		CX: PctToEMU(wPct, slideWidth),
		CY: PctToEMU(hPct, slideHeight),
	}
}

// DefaultBounds returns the default grid bounds in EMU using the given slide dimensions.
// If slideWidth or slideHeight is 0, the 16:9 defaults are used.
func DefaultBounds(slideWidth, slideHeight int64) pptx.RectEmu {
	return BoundsFromPercentages(
		DefaultGridBoundsPct[0],
		DefaultGridBoundsPct[1],
		DefaultGridBoundsPct[2],
		DefaultGridBoundsPct[3],
		slideWidth, slideHeight,
	)
}
