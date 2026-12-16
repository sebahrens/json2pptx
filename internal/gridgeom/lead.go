package gridgeom

import (
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The lead line (go-slide-creator-f99vp): the one-line unit or framing sentence
// a professional slide sets under its action title. A layout with a subtitle
// box takes it there (the generator fills that box). On any other layout it is
// drawn in a text box under the title and the body gives up that height: the
// zone's content start moves down by what the line needs, unless the template
// already leaves that much air between the title text and the body.
const (
	// LeadSizeHPt is the lead line's size, in hundredths of a point: the
	// subhead step of the slide type scale.
	LeadSizeHPt = tokens.TypeScaleSubheadHPt
	// LeadMaxLines caps the height set aside for a long lead line.
	LeadMaxLines = 3
	// leadGapAbovePt is the air between the title text and the lead line.
	leadGapAbovePt = 3.0
	// leadPadPt is the text box's top and bottom inset.
	leadPadPt = 2.0
	// leadLineSpacing is the line height as a multiple of the size.
	leadLineSpacing = 1.2
)

// LayoutHasSubtitleBox reports whether a layout carries a subtitle placeholder
// the lead line can fill.
func LayoutHasSubtitleBox(layout *types.LayoutMetadata) bool {
	if layout == nil {
		return false
	}
	for _, ph := range layout.Placeholders {
		if ph.Type == types.PlaceholderSubtitle {
			return true
		}
	}
	return false
}

// leadBodyFont is the face the lead line is measured in: the layout's body text.
func leadBodyFont(layout *types.LayoutMetadata) string {
	for _, ph := range layout.Placeholders {
		if (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) && ph.FontFamily != "" {
			return ph.FontFamily
		}
	}
	return ""
}

// ReserveLead sets aside the lead line of a slide whose layout has no subtitle
// box: it records the line's rectangle in g.Lead and moves the zone's content
// start below it. The line sits under the title text (the measured bottom the
// earlier reservations settled on), so a template that leaves air between the
// title and its body gives up none of the body. With the title in a side column
// the line heads the content column. It is not drawn (g.Lead stays nil, the
// caller keeps it in the notes) when there is no room for it.
func ReserveLead(g GridGeometry, slide deckinput.SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if slide.Subtitle == "" || g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts)
	}
	layout := slideinfer.FindLayoutByID(layouts, id)
	if layout == nil || LayoutHasSubtitleBox(layout) {
		return g
	}
	zone := *g.Zone
	x := zone.LeftMargin
	title := LayoutTitlePlaceholder(layout)
	band := title == nil || template.LayoutTitleEdge(layout, title.Bounds, zone.SlideWidth, zone.SlideHeight) == template.TitleEdgeTop
	if band {
		// Under a title band the line starts where the title's text does; with
		// the title in a side column it heads the content column instead.
		x = max(x, zone.TextLeft)
	}
	width := zone.RightEdge - x
	if zone.SlideWidth > 0 && zone.RightEdge > zone.SlideWidth {
		width = zone.SlideWidth - zone.LeftMargin - x
	}
	if width <= 0 {
		return g
	}
	sizePt := float64(LeadSizeHPt) / 100
	lines := 1
	plain, _ := pptx.SplitEmphasis(slide.Subtitle)
	if m, err := textfit.MeasureRun(plain, leadBodyFont(layout), sizePt, width, 0); err == nil && m.Lines > 1 {
		lines = min(m.Lines, LeadMaxLines)
	}
	emu := func(pt float64) int64 { return int64(pt * types.EMUPerPoint) }
	height := emu(float64(lines)*sizePt*leadLineSpacing + 2*leadPadPt)
	top := zone.TitleBottom + emu(leadGapAbovePt)
	if !band {
		top = zone.BodyTop
		if top <= 0 {
			top = max(zone.TitleBottom+emu(GridChromeGapPt), zone.ContentTop)
		}
	}
	rect := pptx.RectEmu{X: x, Y: top, CX: width, CY: height}
	need := top + height + emu(GridChromeGapPt)
	if start := max(zone.TitleBottom+emu(GridChromeGapPt), zone.ContentTop); start < need {
		zone.TitleBottom = max(zone.TitleBottom, need-emu(GridChromeGapPt))
		if zone.ContentTop > 0 && zone.ContentTop < need {
			zone.ContentTop = need
		}
		if zone.BodyTop > 0 && zone.BodyTop < need {
			zone.BodyTop = need
		}
		if g.OverrideBounds != nil && g.OverrideBounds.Y < need {
			b := *g.OverrideBounds
			b.CY = max(b.CY-(need-b.Y), 0)
			b.Y = need
			g.OverrideBounds = &b
		}
	}
	g.Zone = &zone
	g.Lead = &rect
	return g
}
