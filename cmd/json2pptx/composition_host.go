package main

import (
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/types"
)

// compositionHostWidthGain is how much wider the blank-title canvas must be
// than the content layout's own grid area before a composition slide moves.
const compositionHostWidthGain = 1.25

// wideCompositionHost is the layout a composition slide (pattern, compose or
// shape_grid) addressed as the canonical "content" lands on
// (go-slide-creator-lvl7o). A designer template's One Content may be a
// half-width column with the other half left for imagery; a pattern hosted
// there gets that column as its whole area and a wide one is refused. The
// title-above blank-title canvas of the same master is the template's own
// full-width host, so the slide takes it when it is substantially wider than
// the content layout's area and no shorter. The slide keeps its content layout
// otherwise (every shipped template's content area is as wide as its
// blank-title canvas, so none changes), and a slide that carries body content
// besides its title stays where its placeholders are. It returns resolved
// unchanged when no better host exists.
func wideCompositionHost(slide SlideInput, resolved string, layouts []types.LayoutMetadata) string {
	if !slideinfer.HasPatternContent(slide) {
		return resolved
	}
	for _, item := range slide.Content {
		if !slideinfer.IsHeadlinePlaceholderID(item.PlaceholderID) {
			return resolved
		}
	}
	hostID, ok := layout.ResolveCanonicalLayoutID("blank-title", layouts)
	if !ok || hostID == resolved {
		return resolved
	}
	content := gridgeom.ContentZoneFromLayout(slideinfer.FindLayoutByID(layouts, resolved), 0, 0)
	host := gridgeom.ContentZoneFromLayout(slideinfer.FindLayoutByID(layouts, hostID), 0, 0)
	if content == nil || host == nil {
		return resolved
	}
	contentW, hostW := content.RightEdge-content.LeftMargin, host.RightEdge-host.LeftMargin
	contentH, hostH := content.FooterTop-content.TitleBottom, host.FooterTop-host.TitleBottom
	if contentW <= 0 || float64(hostW) < compositionHostWidthGain*float64(contentW) || hostH < contentH {
		return resolved
	}
	return hostID
}

// roomierHostHeightGain is how much taller than the layout it would replace a
// content layout's body must be before a composition slide moves to it.
const roomierHostHeightGain = 1.12

// railHostRoomPct is the share of a side-rail page's content area a
// title-above host must keep to replace it.
const railHostRoomPct = 50

// drawnRailHostRoomPct is that share for a grid the author drew by hand: its
// cells and diagrams have the sizes they were given, so it cannot refit a much
// smaller page the way a named pattern does.
const drawnRailHostRoomPct = 85

// railHostHolds reports whether the title-above layout l keeps enough of the
// side-rail page rail's room for slide to move there.
func railHostHolds(slide SlideInput, l, rail *types.LayoutMetadata) bool {
	if rail == nil {
		return true
	}
	if slide.Pattern != nil || slide.Compose != nil {
		return l.ContentAreaPt2 <= 0 || l.ContentAreaPt2*100 >= rail.ContentAreaPt2*railHostRoomPct
	}
	lz, rz := gridgeom.ContentZoneFromLayout(l, 0, 0), gridgeom.ContentZoneFromLayout(rail, 0, 0)
	if !layout.RoomyCanvas(l, rail.ContentAreaPt2) || lz == nil || rz == nil {
		return false
	}
	area := func(z *shapegrid.ContentZone) int64 {
		return (z.RightEdge - z.LeftMargin) * (z.FooterTop - z.TitleBottom)
	}
	return area(lz)*100 >= area(rz)*drawnRailHostRoomPct
}

// roomierCompositionHost is the layout a composition slide (pattern, compose or
// shape_grid) lands on when the layout its canonical name resolved to leaves a
// body frame shorter than another content layout of the same template does:
// a tall title, a band or a corner logo can take a third of the body, and a
// composition there is squeezed until its text falls below the readable floor
// or its table loses rows (go-slide-creator-vbs4p). The frames are measured
// (gridgeom.ContentZoneFromLayout, the zone generation lays the grid out in);
// a candidate must be a plain title-above content layout - no image column, no
// second text column, no title or section family - at least as wide as the
// current one and roomierHostHeightGain times as tall. The roomiest wins; the
// resolved layout stays when none qualifies, and a slide that carries body
// content besides its title stays where its placeholders are.
func roomierCompositionHost(slide SlideInput, resolved string, layouts []types.LayoutMetadata) string {
	if !slideinfer.HasPatternContent(slide) {
		return resolved
	}
	for _, item := range slide.Content {
		if !slideinfer.IsHeadlinePlaceholderID(item.PlaceholderID) {
			return resolved
		}
	}
	curLayout := slideinfer.FindLayoutByID(layouts, resolved)
	cur := gridgeom.ContentZoneFromLayout(curLayout, 0, 0)
	if cur == nil {
		return resolved
	}
	curW, curH := cur.RightEdge-cur.LeftMargin, cur.FooterTop-cur.TitleBottom
	// A title in a side rail wraps a headline into a column a seventh of the
	// slide wide: a drawn composition takes a title-above host whenever the
	// template has one that can hold it (railHostHolds), and stays on the rail only otherwise
	// (go-slide-creator-40rym, go-slide-creator-27fuv). The rule reads the
	// template alone, so sibling slides land on the same canvas whatever their
	// titles. A slide that named its layout never reaches here.
	railHost := !gridgeom.LayoutTitleAbove(curLayout, 0, 0)
	// One row of quotes is a statement set in the middle of the page: it has
	// no use for a taller body, and moving it only lifts its title away from
	// where the deck's other content titles sit (go-slide-creator-kfmgb).
	if !railHost && isOneRowOfQuotes(slide) {
		return resolved
	}
	best, bestH := resolved, int64(float64(curH)*roomierHostHeightGain)
	bestArea := int64(0)
	for i := range layouts {
		l := &layouts[i]
		if l.ID == resolved || !plainContentHost(l) || !gridgeom.LayoutTitleAbove(l, 0, 0) ||
			// A zone read off the title alone is wider than what side
			// artwork leaves free (go-slide-creator-wuls3).
			curLayout != nil && !railHost && !layout.RoomyCanvas(l, curLayout.ContentAreaPt2) ||
			railHost && !railHostHolds(slide, l, curLayout) {
			continue
		}
		z := gridgeom.ContentZoneFromLayout(l, 0, 0)
		if z == nil {
			continue
		}
		w, h := z.RightEdge-z.LeftMargin, z.FooterTop-z.TitleBottom
		if railHost {
			if area := w * h; area > bestArea {
				best, bestArea = l.ID, area
			}
			continue
		}
		if w >= curW && h > bestH {
			best, bestH = l.ID, h
		}
	}
	return best
}

// quoteRowTitleShift is how far (EMU, a tenth of an inch) a blank-title
// layout's title may sit from the content layout's before one row of quotes
// takes the content layout instead.
const quoteRowTitleShift = 91440

// quoteRowHost is the layout one row of quotes addressed as "blank-title"
// lands on: the template's content layout when the blank-title canvas sets its
// title elsewhere (a short-title page) and the content page is a plain
// title-above host at least as wide, so the title does not jump between the
// quote slide and the content slides around it (go-slide-creator-kfmgb).
func quoteRowHost(slide SlideInput, resolved string, layouts []types.LayoutMetadata) string {
	if !isOneRowOfQuotes(slide) {
		return resolved
	}
	id, ok := layout.ResolveCanonicalLayoutID("content", layouts)
	if !ok || id == resolved {
		return resolved
	}
	cur, host := slideinfer.FindLayoutByID(layouts, resolved), slideinfer.FindLayoutByID(layouts, id)
	if cur == nil || host == nil || !plainContentHost(host) || !gridgeom.LayoutTitleAbove(host, 0, 0) {
		return resolved
	}
	curTitle, hostTitle := gridgeom.LayoutTitlePlaceholder(cur), gridgeom.LayoutTitlePlaceholder(host)
	curZone, hostZone := gridgeom.ContentZoneFromLayout(cur, 0, 0), gridgeom.ContentZoneFromLayout(host, 0, 0)
	if curTitle == nil || hostTitle == nil || curZone == nil || hostZone == nil ||
		hostZone.RightEdge-hostZone.LeftMargin < curZone.RightEdge-curZone.LeftMargin {
		return resolved
	}
	shift := (hostTitle.Bounds.Y + hostTitle.Bounds.Height/2) - (curTitle.Bounds.Y + curTitle.Bounds.Height/2)
	if shift <= quoteRowTitleShift && shift >= -quoteRowTitleShift {
		return resolved
	}
	return id
}

// isOneRowOfQuotes reports a slide drawing one row of quotes.
func isOneRowOfQuotes(slide SlideInput) bool {
	return slide.Pattern != nil && patterns.IsQuoteRow(slide.Pattern.Name, slide.Pattern.Values)
}

// plainContentHost reports a title-above layout a composition can fill: a
// content or blank-title family layout with no image, chart or second text
// column to leave empty.
func plainContentHost(l *types.LayoutMetadata) bool {
	family := false
	for _, tag := range l.Tags {
		switch tag {
		case "content", "blank-title":
			family = true
		case "quote", "agenda", "image-left", "image-right", "image-grid", "two-column", "comparison", "chart-capable", "title-slide", "section-header", "blank":
			return false
		}
	}
	if !family {
		return false
	}
	bodies := 0
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
			bodies++
		}
	}
	return bodies <= 1
}
