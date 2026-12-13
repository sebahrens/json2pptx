package generator

import (
	"encoding/xml"
	"fmt"
	"slices"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
)

// Band clearance (go-slide-creator-x7mws).
//
// The takeaway and source bands go where the template profile's frame puts them,
// which is derived from one reference layout. A slide on a native layout
// (raw_json2pptx with a layout_id) can have a chart, table or filled tile on
// exactly that strip, and the band was drawn across it: over the chart's bars,
// over a tile's labels. The band now keeps to free area: it moves to the nearest
// strip of its own columns no slide content occupies, and when there is none it
// is skipped and reported (chrome_band_no_fit) rather than drawn over content.

// bandClearTolerance is the overlap, on both axes, under which a band only
// touches content: 0.1in.
const bandClearTolerance int64 = 91440

// slideContentRects are the rectangles the slide's own content occupies:
// text and filled shapes, pictures (charts included), tables, and populated
// placeholders that carry their own frame. A full-bleed picture is a
// background, not an obstacle.
func slideContentRects(slideData []byte, slideW, slideH int64) []pptx.RectEmu {
	obstacles, err := parseFooterObstacles(slideData, slideW, slideH)
	if err != nil {
		return nil
	}
	obstacles = withoutFooterRules(obstacles)
	var rects []pptx.RectEmu
	for _, o := range obstacles {
		rects = append(rects, pptx.RectEmu{X: o.box.Offset.X, Y: o.box.Offset.Y, CX: o.box.Extent.CX, CY: o.box.Extent.CY})
	}
	for _, o := range placeholderTextObstacles(slideData, false) {
		rects = append(rects, pptx.RectEmu{X: o.box.Offset.X, Y: o.box.Offset.Y, CX: o.box.Extent.CX, CY: o.box.Extent.CY})
	}
	return rects
}

// placeholderTextObstacles are the slide's populated placeholders that carry a
// frame of their own (and, with heads, its title and subtitle):
// parseFooterObstacles leaves placeholders out, but text in them covers or is
// covered like any other drawn text. Footer chrome placeholders are not content.
func placeholderTextObstacles(slideData []byte, heads bool) []footerObstacle {
	var doc struct {
		Common struct {
			Tree footerArtTree `xml:"spTree"`
		} `xml:"cSld"`
	}
	if xml.Unmarshal(slideData, &doc) != nil {
		return nil
	}
	var out []footerObstacle
	for _, shape := range doc.Common.Tree.Shapes {
		ph := shape.NV.NvPr.Placeholder
		box := shape.SP.Xfrm
		if ph == nil || box == nil || box.Extent.CX <= 0 || box.Extent.CY <= 0 || !footerArtShapeHasText(shape) {
			continue
		}
		switch ph.Type {
		case "dt", "ftr", "sldNum", "hdr":
			continue
		case "title", "ctrTitle", "subTitle":
			if !heads {
				continue
			}
		}
		out = append(out, footerObstacle{name: shape.NV.ConnectionNonVisual.Name, box: *box, kind: footerArtText})
	}
	return out
}

func rectsCross(a, b pptx.RectEmu) bool {
	return a.X+bandClearTolerance < b.X+b.CX && b.X+bandClearTolerance < a.X+a.CX &&
		a.Y+bandClearTolerance < b.Y+b.CY && b.Y+bandClearTolerance < a.Y+a.CY
}

func rectCrossesAny(r pptx.RectEmu, others []pptx.RectEmu) bool {
	return slices.ContainsFunc(others, func(o pptx.RectEmu) bool { return rectsCross(r, o) })
}

// clearBandRect returns the band's rect when it keeps to free area, the nearest
// free position in the band's columns between the content frame's top and the
// band stack's bottom edge when it does not, and false when no such strip
// exists.
func clearBandRect(band pptx.RectEmu, occupied []pptx.RectEmu, top, bottom int64) (pptx.RectEmu, bool) {
	if !rectCrossesAny(band, occupied) {
		return band, true
	}
	var spans [][2]int64
	for _, o := range occupied {
		if o.X+bandClearTolerance < band.X+band.CX && band.X+bandClearTolerance < o.X+o.CX {
			spans = append(spans, [2]int64{o.Y, o.Y + o.CY})
		}
	}
	slices.SortFunc(spans, func(a, b [2]int64) int { return int(a[0] - b[0]) })
	var best pptx.RectEmu
	bestDist, found := int64(0), false
	consider := func(start, end int64) {
		if end-start < band.CY {
			return
		}
		y := min(max(band.Y, start), end-band.CY)
		dist := y - band.Y
		if dist < 0 {
			dist = -dist
		}
		if !found || dist < bestDist {
			best, bestDist, found = pptx.RectEmu{X: band.X, Y: y, CX: band.CX, CY: band.CY}, dist, true
		}
	}
	cursor := top
	for _, s := range spans {
		consider(cursor, min(s[0], bottom))
		cursor = max(cursor, s[1])
	}
	consider(cursor, bottom)
	return best, found
}

// bandNoRoomFinding reports a band skipped because every strip of its columns
// is occupied by slide content.
func bandNoRoomFinding(path, field, layoutID string, slideNum int) patterns.FitFinding {
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path, Code: patterns.ErrCodeChromeBandNoFit,
			Message: fmt.Sprintf("slide %d: the %s band was skipped: slide content (a chart, table or filled placeholder) occupies every free strip of layout %q where it could sit; a band drawn there would cover it", slideNum, field, layoutID),
		},
		Action: "review",
	}
}

// bandPlacement is where the takeaway and source bands go on a slide.
type bandPlacement struct {
	takeaway, source           pptx.RectEmu
	takeawayShown, sourceShown bool
}

// placeBands moves each band to free area (takeaway first, then the source
// below it) and reports the ones that have none.
func (ctx *singlePassContext) placeBands(slideNum int, slideData []byte, frame template.ChromeFrame, hasTakeaway, beside, hasSource bool) bandPlacement {
	p := bandPlacement{takeaway: frame.Takeaway.Rect(), source: frame.Source.Rect(), takeawayShown: hasTakeaway, sourceShown: hasSource}
	occupied := slideContentRects(slideData, ctx.slideWidth, ctx.slideHeight)
	if len(occupied) == 0 {
		return p
	}
	idx := slideNum - ctx.calculateStartingSlideNum()
	layoutID := ctx.slideContentMap[slideNum].LayoutID
	top, bottom := frame.Content.Y, frame.Source.Bottom()
	if hasTakeaway && !beside {
		if r, ok := clearBandRect(p.takeaway, occupied, top, bottom); ok {
			p.takeaway = r
			occupied = append(occupied, r)
		} else {
			p.takeawayShown = false
			ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: takeaway band overlaps slide content on layout %q; band skipped (chrome_band_no_fit)", slideNum, layoutID))
			ctx.emitFitFinding(bandNoRoomFinding(slidepath.SlideField(idx, "takeaway"), "takeaway", layoutID, slideNum))
		}
	}
	if hasSource {
		// The source stays below the takeaway it was laid out beneath: a strip
		// above it would read as the takeaway's caption turned upside down
		// (go-slide-creator-u10g7).
		sourceTop := top
		if p.takeawayShown && frame.Takeaway.Rect().Y <= frame.Source.Rect().Y {
			sourceTop = max(top, p.takeaway.Y+p.takeaway.CY)
		}
		if r, ok := clearBandRect(p.source, occupied, sourceTop, bottom); ok {
			p.source = r
		} else {
			p.sourceShown = false
			ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: source band overlaps slide content on layout %q; band skipped (chrome_band_no_fit)", slideNum, layoutID))
			ctx.emitFitFinding(bandNoRoomFinding(slidepath.SlideField(idx, "source"), "source", layoutID, slideNum))
		}
	}
	return p
}
