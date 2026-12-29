package generator

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The framework navigator (go-slide-creator-4sud6) is a small strip of the
// framework's items with the current one lit, right-aligned in the band above
// the title that the section tracker, an eyebrow or a sticker already use. It
// is chrome, so it is only drawn where it can be drawn cleanly: with no band
// and no free space above the title, with artwork or another shape in the way,
// or with no room beside the tracker's text, nothing is drawn and nothing is
// reported.
const (
	navigatorMinItems   = 3
	navigatorMaxItems   = 7
	navigatorLabelHPt   = 1000 // 10pt: the label floor
	navigatorBandHPt    = 9    // the band's height, as the tracker's
	navigatorSegHPt     = 4
	navigatorSegWidePt  = 18
	navigatorSegNarrow  = 10
	navigatorSegGapPt   = 3
	navigatorLabelGapPt = 8
	navigatorTextGapPt  = 12 // clear space between the tracker's text and the navigator
	navigatorLabelRunes = 24
	// navigatorMutedAlpha is the opacity (in thousandths of a percent) of the
	// accent on the items that are not lit.
	navigatorMutedAlpha = 30000
)

// navigatorPlan is a navigator ready to draw: one rectangle per item, the lit
// index and the current item's label with its box (zero when the label is
// left out).
type navigatorPlan struct {
	segments []pptx.RectEmu
	current  int
	label    string
	labelBox pptx.RectEmu
}

// layoutNavigator fits a navigator of n items, right-aligned to right, into the
// band row [y, y+h) between left and right, or reports that it does not fit.
// labelW is the measured width of the current item's label (0 for none): the
// label is the first thing dropped, then the strip narrows, then nothing is
// drawn.
func layoutNavigator(left, right, y, h int64, n, current int, label string, labelW int64) (navigatorPlan, bool) {
	if n < navigatorMinItems || n > navigatorMaxItems || current < 0 || current >= n || right <= left {
		return navigatorPlan{}, false
	}
	pt := int64(types.EMUPerPoint)
	segH := navigatorSegHPt * pt
	if segH > h {
		return navigatorPlan{}, false
	}
	for _, segW := range []int64{navigatorSegWidePt * pt, navigatorSegNarrow * pt} {
		stripW := int64(n)*segW + int64(n-1)*navigatorSegGapPt*pt
		for _, withLabel := range []bool{true, false} {
			if withLabel && (label == "" || labelW <= 0) {
				continue
			}
			total := stripW
			if withLabel {
				total += labelW + navigatorLabelGapPt*pt
			}
			if right-left < total {
				continue
			}
			p := navigatorPlan{current: current}
			x := right - stripW
			for i := range n {
				p.segments = append(p.segments, pptx.RectEmu{X: x + int64(i)*(segW+navigatorSegGapPt*pt), Y: y + (h-segH)/2, CX: segW, CY: segH})
			}
			if withLabel {
				p.label = label
				p.labelBox = pptx.RectEmu{X: x - navigatorLabelGapPt*pt - labelW, Y: y, CX: labelW, CY: h}
			}
			return p, true
		}
	}
	return navigatorPlan{}, false
}

// bounds is the plan's bounding rectangle.
func (p navigatorPlan) bounds() pptx.RectEmu {
	if len(p.segments) == 0 {
		return pptx.RectEmu{}
	}
	first, last := p.segments[0], p.segments[len(p.segments)-1]
	r := pptx.RectEmu{X: first.X, Y: first.Y, CX: last.X + last.CX - first.X, CY: first.CY}
	if p.label != "" {
		r.CX += r.X - p.labelBox.X
		r.X = p.labelBox.X
		r.Y, r.CY = p.labelBox.Y, p.labelBox.CY
	}
	return r
}

func rectsOverlap(a, b pptx.RectEmu) bool {
	return a.X < b.X+b.CX && b.X < a.X+a.CX && a.Y < b.Y+b.CY && b.Y < a.Y+a.CY
}

func shapeRect(t *transformXML) pptx.RectEmu {
	u := uprightBox(*t)
	return pptx.RectEmu{X: u.Offset.X, Y: u.Offset.Y, CX: u.Extent.CX, CY: u.Extent.CY}
}

// navigatorBandShape names the shapes that make up the band above the title.
func navigatorBandShape(name string) bool {
	return name == "Section Tracker" || name == "Eyebrow" || strings.HasPrefix(name, "Sticker")
}

// navigatorClear reports whether r clears every shape of the slide that is not
// the title or part of the band: content, a side panel, a takeaway band. A
// shape that covers a third of the slide is the page itself and is ignored.
func navigatorClear(r pptx.RectEmu, shapes []shapeXML, slideW, slideH int64) bool {
	for i := range shapes {
		s := &shapes[i]
		t := s.ShapeProperties.Transform
		if t == nil || navigatorBandShape(s.NonVisualProperties.ConnectionNonVisual.Name) {
			continue
		}
		box := shapeRect(t)
		if isTitleShape(s) {
			if rectsOverlap(r, box) {
				return false
			}
			continue
		}
		if box.CX*box.CY*3 > slideW*slideH {
			continue
		}
		if rectsOverlap(r, box) {
			return false
		}
	}
	return true
}

// navigatorBand is what the slide already has in and above its title row.
type navigatorBand struct {
	title           *transformXML
	tracker         *transformXML // the section tracker's or eyebrow's box
	trackerText     string
	sticker         *transformXML
	templateEyebrow bool // the template's own eyebrow slot is in use
}

// readNavigatorBand finds the title and the band shapes among the slide's.
func readNavigatorBand(shapes []shapeXML) navigatorBand {
	var band navigatorBand
	for i := range shapes {
		s := &shapes[i]
		t := s.ShapeProperties.Transform
		name := s.NonVisualProperties.ConnectionNonVisual.Name
		switch {
		case strings.Contains(strings.ToLower(name), "eyebrow") && s.NonVisualProperties.NvPr.Placeholder != nil:
			band.templateEyebrow = true
		case t == nil:
		case isTitleShape(s) && band.title == nil:
			band.title = t
		case name == "Section Tracker" || name == "Eyebrow":
			band.tracker = t
			if s.TextBody != nil && len(s.TextBody.Paragraphs) > 0 && len(s.TextBody.Paragraphs[0].Runs) > 0 {
				band.trackerText = s.TextBody.Paragraphs[0].Runs[0].Text
			}
		case strings.HasPrefix(name, "Sticker"):
			band.sticker = t
		}
	}
	return band
}

// navigatorRow is the row of the band the navigator shares, and the horizontal
// room the title row leaves it before the tracker's text. ok is false when the
// slide has no title row to sit above.
func (ctx *singlePassContext) navigatorRow(band navigatorBand, spec SlideSpec) (y, h, left, right int64, ok bool) {
	if band.title == nil || band.templateEyebrow || (spec.Eyebrow != "" && band.tracker == nil) {
		return 0, 0, 0, 0, false // no title row, a slot that is not ours, or an eyebrow folded into the title
	}
	pt := int64(types.EMUPerPoint)
	switch {
	case band.tracker != nil:
		y, h = band.tracker.Offset.Y, band.tracker.Extent.CY
	case band.sticker != nil:
		y, h = band.sticker.Offset.Y, band.sticker.Extent.CY
	default:
		// No band: use free space above the title, never move the title.
		h = navigatorBandHPt * pt
		y = band.title.Offset.Y - 4*pt - h
		if y < ctx.slideHeight/50 {
			return 0, 0, 0, 0, false
		}
	}
	left, right = band.title.Offset.X, band.title.Offset.X+band.title.Extent.CX
	if frame := ctx.chromeFrameForLayout(spec.LayoutID, "", false); frame.Content.CX > 0 {
		right = min(right, frame.Content.X+frame.Content.CX)
	}
	if band.sticker != nil {
		right = min(right, band.sticker.Offset.X-navigatorTextGapPt*pt/2)
	}
	if band.tracker != nil && band.trackerText != "" {
		w, err := textfit.MeasureStyledLineWidth(band.trackerText, ctx.themeForLayout(spec.LayoutID).bodyFont, 9, false)
		if err != nil {
			return 0, 0, 0, 0, false
		}
		// The tracker's text starts at its box's inset and carries +8% letter
		// spacing; measure generously.
		left = max(left, band.tracker.Offset.X+91440+w+w/8+navigatorTextGapPt*pt)
	}
	return y, h, left, right, true
}

// navigatorClearOfArt reports whether r misses the artwork the layout draws.
func (ctx *singlePassContext) navigatorClearOfArt(r pptx.RectEmu, layoutID string) bool {
	for _, a := range withoutFooterRules(ctx.footerObstaclesForLayout(layoutID)) {
		box := shapeRect(&a.box)
		if a.kind == footerArtFill && box.CX*box.CY*3 > ctx.slideWidth*ctx.slideHeight {
			continue // the page's own colour
		}
		if rectsOverlap(r, box) {
			return false
		}
	}
	return true
}

// planNavigator decides where the slide's navigator goes and records the plan
// for the insertion step. It never moves or resizes anything.
func (ctx *singlePassContext) planNavigator(slide *slideXML, spec SlideSpec, slideNum int) {
	nav := spec.Navigator
	if nav == nil || nav.Current < 0 || nav.Current >= len(nav.Labels) {
		return
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	y, h, left, right, ok := ctx.navigatorRow(readNavigatorBand(shapes), spec)
	if !ok {
		return
	}
	font := ctx.themeForLayout(spec.LayoutID).bodyFont
	label := navigatorLabelText(nav.Labels[nav.Current])
	var labelW int64
	if label != "" {
		if w, err := textfit.MeasureStyledLineWidth(label, font, navigatorLabelHPt/100, true); err == nil {
			labelW = w + w/20 + 2*int64(types.EMUPerPoint)
		}
	}
	plan, ok := layoutNavigator(left, right, y, h, len(nav.Labels), nav.Current, label, labelW)
	if !ok {
		return
	}
	b := plan.bounds()
	if b.Y < 0 || b.X < 0 || b.X+b.CX > ctx.slideWidth || !navigatorClear(b, shapes, ctx.slideWidth, ctx.slideHeight) || !ctx.navigatorClearOfArt(b, spec.LayoutID) {
		return
	}
	if ctx.navigatorPlans == nil {
		ctx.navigatorPlans = map[int]*navigatorPlan{}
	}
	ctx.navigatorPlans[slideNum] = &plan
}

// navigatorLabelText is the current item's label, shortened to a few words.
func navigatorLabelText(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) > navigatorLabelRunes {
		s = strings.TrimSpace(string(r[:navigatorLabelRunes-1])) + "…"
	}
	return s
}

// insertNavigator draws the planned strip into the marshalled slide: native
// rounded bars in the theme's accent, the lit one solid and the rest muted.
func (ctx *singlePassContext) insertNavigator(slideNum int, slideData []byte) ([]byte, error) {
	plan := ctx.navigatorPlans[slideNum]
	if plan == nil {
		return slideData, nil
	}
	alloc := pptx.NewShapeIDAllocator(slideData)
	var parts [][]byte
	for i, seg := range plan.segments {
		fill := pptx.SchemeFill("accent1", pptx.Alpha(navigatorMutedAlpha))
		name := fmt.Sprintf("Navigator Item %d", i+1)
		if i == plan.current {
			fill = pptx.SchemeFill("accent1")
			name += " (current)"
		}
		opts := pptx.ShapeOptions{ID: alloc.Alloc(), Name: name, Bounds: seg, Geometry: pptx.GeomRect, Fill: fill}
		if ctx.corners.Rounded {
			opts.Geometry = pptx.GeomRoundRect
			opts.Adjustments = []pptx.AdjustValue{{Name: "adj", Value: 50000}}
		}
		xml, err := pptx.GenerateShape(opts)
		if err != nil {
			return nil, fmt.Errorf("slide %d: navigator: %w", slideNum, err)
		}
		parts = append(parts, xml)
	}
	if plan.label != "" {
		xml, err := pptx.GenerateShape(pptx.ShapeOptions{
			ID: alloc.Alloc(), Name: "Navigator Label", Bounds: plan.labelBox, Geometry: pptx.GeomRect, TxBox: true,
			Text: &pptx.TextBody{Wrap: "none", Anchor: "ctr", Insets: [4]int64{0, 0, 0, 0}, Paragraphs: []pptx.Paragraph{{
				Align: "r",
				Runs:  []pptx.Run{{Text: plan.label, FontSize: navigatorLabelHPt, Bold: true, Color: pptx.SchemeFill("accent1"), Lang: "en-US", FontFamily: "+mn-lt"}},
			}}},
		})
		if err != nil {
			return nil, fmt.Errorf("slide %d: navigator label: %w", slideNum, err)
		}
		parts = append(parts, xml)
	}
	return insertRawShapes(slideData, parts)
}
