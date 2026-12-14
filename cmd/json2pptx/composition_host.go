package main

import (
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/layout"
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
