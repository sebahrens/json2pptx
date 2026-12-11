package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/imagepack"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
	"github.com/sebahrens/json2pptx/svggen"
	"github.com/sebahrens/json2pptx/svggen/icons"
)

// ShapeGridResult holds the output of resolveShapeGrid: both the raw XML
// fragments ready for injection and the resolved cell metadata (bounds, IDs,
// specs) for downstream processing such as icon insertion or validation.
type ShapeGridResult struct {
	parentPeers *shapegrid.PeerScope
	Shapes      [][]byte // Raw <p:sp>/<p:graphicFrame> XML fragments
	// ShapeSources names, for each entry of Shapes, the authored element that
	// produced it. The contrast pass reports a repair by flat shape index
	// (/slides/N/shape_grid/shapes/i); this is the index's way back to what the
	// author wrote (go-slide-creator-2ciwz).
	ShapeSources []gridShapeSource
	Cells        []shapegrid.ResolvedCell // Resolved cell metadata with absolute coordinates
	IconInserts  []generator.IconInsert   // Icon cells requiring media registration in the generator
	ImageInserts []generator.ImageInsert  // Image cells requiring media registration in the generator
	RowOverflows []shapegrid.RowOverflow  // Rows whose content exceeded max_height
	Warnings     []string                 // Quality warnings (e.g. complex diagram in narrow cell)
	FitFindings  []patterns.FitFinding    // Structured findings for visual grid cells (diagram, icon, image)

	// shapeOrigins parallels Shapes until resolveShapeGridAs has turned it
	// into ShapeSources.
	shapeOrigins []gridShapeOrigin
}

// GridDiagramContext provides template-level context for rendering diagram cells
// in a shape_grid. Without this context, grid diagrams render with default colors
// instead of inheriting the template's theme palette.
type GridDiagramContext struct {
	SlideWidthEMU      int64
	TableStyleResolver generator.TableStyleResolver // Template table defaults and definitions
	ThemeColors        []types.ThemeColor           // Template theme colors for chart styling
	ColorMap           map[string]string            // Slide master <p:clrMap> (nil = identity), applied to scheme names in overlay colours
	DataPalette        []string                     // Ordered hex palette for chart series (from TemplateMetadata)
	FontFamily         string                       // Template body font, injected when a diagram omits style.font_family
	TitleFont          string                       // Template title font for generated canvas headlines
	ViewingMode        tokens.ViewingMode           // Deck-level readability policy for embedded SVG text
	ThemeOverride      *types.ThemeOverride         // Deck theme_override, applied to a layout's own theme by forLayout
	SlideNum           int                          // 1-based slide number for warning messages
	// ShapesOnly asks for the grid's shape list without its media: diagram
	// cells are not rendered to images and icons are not resolved. Neither
	// contributes a shape, so Shapes and ShapeSources are exactly what
	// generation writes. The validate-time contrast prediction sets it.
	ShapesOnly bool
}

// forLayout is the context for a slide on layoutID: when that layout's master
// names a different theme than the template-level one (a second master), its
// colours, fonts, master colour map and data palette replace the template's
// (go-slide-creator-m6wue); otherwise the receiver, unchanged.
func (c *GridDiagramContext) forLayout(layouts []types.LayoutMetadata, layoutID string, metadata *types.TemplateMetadata) *GridDiagramContext {
	if c == nil {
		return c
	}
	base := patternThemeFromDiag(c)
	own := base.ForLayoutID(layouts, layoutID)
	if slices.Equal(own.Colors, base.Colors) && own.BodyFont == base.BodyFont && own.TitleFont == base.TitleFont {
		return c
	}
	if c.ThemeOverride != nil {
		own, _ = own.ApplyOverride(c.ThemeOverride)
	}
	cp := *c
	cp.ThemeColors, cp.ColorMap, cp.FontFamily, cp.TitleFont = own.Colors, own.ColorMap, own.BodyFont, own.TitleFont
	if len(c.DataPalette) > 0 {
		cp.DataPalette = resolveDataPalette(metadata, own.Colors)
	}
	return &cp
}

// shapesOnly reports whether the caller wants the shape list without media.
func (c *GridDiagramContext) shapesOnly() bool { return c != nil && c.ShapesOnly }

// gridShapeSource is the authored element behind one entry of
// ShapeGridResult.Shapes: its JSON pointer and, for a shape cell, the authored
// text spec. It is the generator's type because generation hands the list to
// the contrast pass alongside the shapes (SlideSpec.RawShapeSources).
type gridShapeSource = generator.RawShapeSource

// gridShapeOrigin is what generateGridOutput knows about a shape it wrote:
// the resolved cell and field, or the connector / accent-bar spec. It becomes
// a gridShapeSource once the authored grid is at hand (authoredShapeSources).
type gridShapeOrigin struct {
	row, col            int
	autofitCauses       []shapegrid.AutofitCause
	autofitOriginalText json.RawMessage
	field               string
	connector           *shapegrid.ConnectorSpec
	accentBar           *shapegrid.AccentBarSpec
}

// authoredShapeSources turns the origins of a grid's own shapes into authored
// paths. rows and links are the converted grid the resolver ran on: a
// connector or accent bar is recognised by the spec pointer it shares with
// its row, link or cell.
func authoredShapeSources(input *ShapeGridInput, rows []shapegrid.Row, links []shapegrid.Link, origins []gridShapeOrigin, slideIdx int) []gridShapeSource {
	base := slidepath.ShapeGrid(slideIdx)
	connectors := map[*shapegrid.ConnectorSpec]string{}
	bars := map[*shapegrid.AccentBarSpec]string{}
	for i := range rows {
		if rows[i].Connector != nil {
			connectors[rows[i].Connector] = fmt.Sprintf("%s/rows/%d/connector", base, i)
		}
		for j := range rows[i].Cells {
			if bar := rows[i].Cells[j].AccentBar; bar != nil {
				bars[bar] = fmt.Sprintf("%s/rows/%d/cells/%d/accent_bar", base, i, j)
			}
		}
	}
	for i := range links {
		if links[i].Spec != nil {
			connectors[links[i].Spec] = fmt.Sprintf("%s/links/%d", base, i)
		}
	}
	out := make([]gridShapeSource, len(origins))
	for i, o := range origins {
		switch {
		case o.connector != nil:
			out[i].Path = connectors[o.connector]
		case o.accentBar != nil:
			out[i].Path = bars[o.accentBar]
		case o.field != "":
			field, text := authoredShapeText(gridCellAtResolved(input, o.row, o.col), o.field)
			out[i] = gridShapeSource{Path: slidepath.Join(authoredGridCellPath(base, input, o.row, o.col), field), Text: text}
			out[i].SharedAutofitOriginalSizes = originalParagraphSizes(o.autofitOriginalText)
			for _, cause := range o.autofitCauses {
				out[i].SharedAutofitSources = append(out[i].SharedAutofitSources,
					slidepath.Join(authoredGridCellPath(base, input, cause.RowIdx, cause.ColIdx), "shape/text"))
			}
		}
		if out[i].Path == "" {
			out[i].Path = base // a row rule or band: it belongs to the grid, not to a cell
		}
	}
	return out
}

// authoredShapeText returns the authored text behind a written shape of cell
// and the field that holds it: the cell's own shape, its composite's text
// half, or one of its layers ("layers/<i>/shape/text").
func authoredShapeText(cell *GridCellInput, field string) (string, json.RawMessage) {
	if cell == nil {
		return field, nil
	}
	if i, ok := layerFieldIndex(field); ok {
		if i < len(cell.Layers) && cell.Layers[i].Shape != nil {
			return field, cell.Layers[i].Shape.Text
		}
		return field, nil
	}
	if field != "shape/text" {
		return field, nil
	}
	authored := cell.Shape
	// A composite's text half resolves to a shape cell too.
	if cell.Composite != nil && cell.Composite.Text != nil {
		authored, field = cell.Composite.Text, "composite/text/text"
	}
	if authored == nil {
		return field, nil
	}
	return field, authored.Text
}

// layerFieldIndex reads the layer index out of a shape origin's field
// ("layers/<i>/shape/text").
func layerFieldIndex(field string) (int, bool) {
	rest, ok := strings.CutPrefix(field, "layers/")
	if !ok {
		return 0, false
	}
	idx, _, _ := strings.Cut(rest, "/")
	i, err := strconv.Atoi(idx)
	return i, err == nil && i >= 0
}

// resolvedCellPath is the JSON pointer of a resolved cell under base (a grid's
// path), by its resolved row and column: the cell itself, or the layer of it
// the entry stands for (".../cells/<c>/layers/<i>").
func resolvedCellPath(base string, rc shapegrid.ResolvedCell) string {
	return fmt.Sprintf("%s/rows/%d/cells/%d%s", base, rc.RowIdx, rc.ColIdx, rc.PathSuffix())
}

// virtualLayoutResult holds the result of virtual layout resolution.
type virtualLayoutResult struct {
	LayoutID string                 // Selected base layout ID
	Bounds   pptx.RectEmu           // Computed grid bounds from placeholder metadata
	Zone     *shapegrid.ContentZone // Template-derived safe content area (nil if unavailable)
}

// resolveVirtualLayout selects a base layout for shape_grid slides and computes
// grid bounds from the layout's placeholder metadata.
//
// Selection priority:
//  1. Canonical Blank layout with a title placeholder
//  2. Canonical Blank+Title layout (synthesized)
//  3. Any layout with a body/content placeholder (bounds = body placeholder)
//
// Selection is driven by the canonical layout type assigned during template
// parsing (types.CanonicalLayoutType), so generation and preflight share one
// source of truth instead of matching ad-hoc classification tags.
//
// Returns nil if no suitable layout is found.
func resolveVirtualLayout(layouts []types.LayoutMetadata, slideWidth, slideHeight int64) *virtualLayoutResult {
	// Priority 1 & 2: find blank or blank-title layout with title placeholder
	var blankLayout, blankTitleLayout *types.LayoutMetadata
	for i := range layouts {
		switch template.EffectiveCanonicalType(&layouts[i]) {
		case types.CanonicalLayoutBlankTitle:
			blankTitleLayout = &layouts[i]
		case types.CanonicalLayoutBlank:
			// Check if it has a title placeholder
			for _, ph := range layouts[i].Placeholders {
				if ph.Type == types.PlaceholderTitle {
					blankLayout = &layouts[i]
					break
				}
			}
		}
	}

	// Try blank with title first, then blank-title
	if chosen := pickBlankLayout(blankLayout, blankTitleLayout, slideWidth, slideHeight); chosen != nil {
		return chosen
	}

	// Priority 3: any layout with a body/content placeholder. Always derive a
	// ContentZone from that layout's title/footer placeholders so downstream
	// clamping (ClampBoundsToZone / DefaultBoundsFromZone) protects title and
	// footer chrome. Without a Zone here, callers fall back to generic
	// full-slide DefaultBounds and content overlaps the title/footer
	// (go-slide-creator-ihmo).
	for i := range layouts {
		content, ok := firstBodyOrContentBounds(&layouts[i])
		if !ok {
			continue
		}
		zone := fallbackContentZone(&layouts[i], content, slideWidth, slideHeight)
		return &virtualLayoutResult{
			LayoutID: layouts[i].ID,
			Bounds:   content,
			Zone:     &zone,
		}
	}

	return nil
}

// firstBodyOrContentBounds returns the bounds of the first body or content
// placeholder in layout (in placeholder order). The bool is false when the
// layout has neither.
func firstBodyOrContentBounds(layout *types.LayoutMetadata) (pptx.RectEmu, bool) {
	for _, ph := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(ph) && (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) {
			return pptx.RectEmu{
				X:  ph.Bounds.X,
				Y:  ph.Bounds.Y,
				CX: ph.Bounds.Width,
				CY: ph.Bounds.Height,
			}, true
		}
	}
	return pptx.RectEmu{}, false
}

// fallbackContentZone derives a ContentZone for the priority-3 body/content
// fallback layout. TitleBottom comes from the layout's title placeholder
// (falling back to the content top), FooterTop from the first utility/footer
// placeholder (falling back to a minimum bottom margin), and the horizontal
// extent from the content placeholder. This guarantees resolveVirtualLayout
// never returns a result with a nil Zone, so chrome-protection clamping runs
// on every shape_grid slide.
func fallbackContentZone(layout *types.LayoutMetadata, content pptx.RectEmu, slideWidth, slideHeight int64) shapegrid.ContentZone {
	sw := slideWidth
	if sw <= 0 {
		sw = shapegrid.DefaultSlideWidthEMU
	}
	sh := slideHeight
	if sh <= 0 {
		sh = shapegrid.DefaultSlideHeightEMU
	}

	titleBottom := content.Y
	footerTop, _ := gridFooterTop(layout, sh)
	for _, ph := range layout.Placeholders {
		if ph.Type == types.PlaceholderTitle && template.ClassifyTitle(ph.Bounds, sw, sh) == template.TitleEdgeTop {
			titleBottom = ph.Bounds.Y + ph.Bounds.Height
		}
	}

	zone := shapegrid.ContentZone{
		TitleBottom: titleBottom,
		FooterTop:   footerTop,
		LeftMargin:  content.X,
		RightEdge:   content.X + content.CX,
		SlideWidth:  sw,
		SlideHeight: sh,
	}
	reserveTitleEdgeGridZone(layout, &zone)
	reserveDisclosureGridZone(layout, &zone)
	return zone
}

// titleEdgeHorizontal returns the symmetric left/right content edges around a
// title placeholder: a band title (top or bottom) and a left column keep the
// title's left edge and mirror it; a right-side column mirrors its right edge.
func titleEdgeHorizontal(title types.BoundingBox, edge template.TitleEdge, sw int64) (left, right int64) {
	if edge == template.TitleEdgeRight {
		left = max(sw-(title.X+title.Width), 0)
		return left, min(max(title.X, left), sw)
	}
	left = title.X
	right = sw - title.X // symmetric margin
	if right < title.X+title.Width {
		right = title.X + title.Width
	}
	return left, right
}

// reserveTitleEdgeGridZone keeps grid content clear of a title that is not a
// band across the top (go-slide-creator-73zsf): a bottom-band title lowers
// the footer line to the title's top edge, a side-column title narrows the
// zone horizontally to the side of it. A top-band title is already covered by
// TitleBottom.
func reserveTitleEdgeGridZone(layout *types.LayoutMetadata, zone *shapegrid.ContentZone) {
	title, edge, ok := template.LayoutTitle(layout, zone.SlideWidth, zone.SlideHeight)
	if !ok || edge == template.TitleEdgeTop {
		return
	}
	gap := zone.SlideHeight * 70 / 10000
	switch edge {
	case template.TitleEdgeBottom:
		zone.FooterTop = min(zone.FooterTop, title.Y)
	case template.TitleEdgeLeft:
		if l := title.X + title.Width + gap; l > zone.LeftMargin && l < zone.RightEdge {
			zone.LeftMargin = l
		}
	case template.TitleEdgeRight:
		if r := title.X - gap; r < zone.RightEdge && r > zone.LeftMargin {
			zone.RightEdge = r
		}
	}
}

// pickBlankLayout tries the blank (with title) layout first, then blank-title.
// Both place the grid between the title and the footer with a 9pt gap.
func pickBlankLayout(blank, blankTitle *types.LayoutMetadata, slideWidth, slideHeight int64) *virtualLayoutResult {
	candidates := []*types.LayoutMetadata{blank, blankTitle}
	for _, layout := range candidates {
		if layout == nil {
			continue
		}
		var titleRect pptx.RectEmu
		var footerRect pptx.RectEmu
		hasTitle := false
		hasFooter := false

		for _, ph := range layout.Placeholders {
			if ph.Type == types.PlaceholderTitle {
				titleRect = pptx.RectEmu{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
				hasTitle = true
			}
			if ph.Type == types.PlaceholderOther && !hasFooter {
				// Use the first utility placeholder (footer/slide number) as bottom boundary
				footerRect = pptx.RectEmu{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
				hasFooter = true
			}
		}

		if !hasTitle {
			continue
		}

		if !hasFooter {
			// No footer placeholder on the layout itself: take the resolved
			// footer line (layout else master) rather than a fixed bottom
			// margin, which sat below the chrome the renderer draws
			// (go-slide-creator-p41d6).
			top, _ := gridFooterTop(layout, slideHeight)
			footerRect = pptx.RectEmu{
				X:  titleRect.X,
				Y:  top,
				CX: titleRect.CX,
				CY: 0,
			}
		}

		const gapPt = 9.0 // standard gap between title/footer and grid area

		// Compute ContentZone from actual template geometry
		sw := slideWidth
		if sw <= 0 {
			sw = shapegrid.DefaultSlideWidthEMU
		}
		sh := slideHeight
		if sh <= 0 {
			sh = shapegrid.DefaultSlideHeightEMU
		}
		tBox := types.BoundingBox{X: titleRect.X, Y: titleRect.Y, Width: titleRect.CX, Height: titleRect.CY}
		tEdge := template.ClassifyTitle(tBox, sw, sh)
		leftEdge, rightEdge := titleEdgeHorizontal(tBox, tEdge, sw)
		titleBottom := titleRect.Y + titleRect.CY
		if tEdge != template.TitleEdgeTop {
			titleBottom = sh * 290 / 10000
		}
		zone := &shapegrid.ContentZone{
			TitleBottom: titleBottom,
			FooterTop:   footerRect.Y,
			LeftMargin:  leftEdge,
			RightEdge:   rightEdge,
			SlideWidth:  sw,
			SlideHeight: sh,
		}
		reserveTitleEdgeGridZone(layout, zone)
		reserveDisclosureGridZone(layout, zone)

		return &virtualLayoutResult{
			LayoutID: layout.ID,
			Bounds:   shapegrid.DefaultBoundsFromZone(*zone, gapPt),
			Zone:     zone,
		}
	}
	return nil
}

// findLayoutByID returns a pointer to the layout with the given ID, or nil if
// no layout matches (or id is empty).
func findLayoutByID(layouts []types.LayoutMetadata, id string) *types.LayoutMetadata {
	if id == "" {
		return nil
	}
	for i := range layouts {
		if layouts[i].ID == id {
			return &layouts[i]
		}
	}
	return nil
}

// contentZoneFromLayout derives a ContentZone directly from a concrete layout's
// own placeholders. Used for shape_grid slides that carry an explicit (or
// auto-selected) layout_id: the safe content area (title bottom, footer top,
// horizontal margins) must come from THAT layout, not from resolveVirtualLayout's
// blank/blank-title pick, which can hand back title/footer bounds from an
// unrelated layout (go-slide-creator-j15r).
//
// When the layout exposes a body/content placeholder, the horizontal extent and
// title/footer derivation reuse fallbackContentZone (the same logic as
// resolveVirtualLayout's priority-3 path). A title-only layout falls back to
// symmetric margins around the title placeholder. Returns nil when the layout is
// nil or has neither a title nor a body/content placeholder to anchor the zone,
// except for a true Blank layout, which uses the shared title-free canvas rect.
func contentZoneFromLayout(layout *types.LayoutMetadata, slideWidth, slideHeight int64) *shapegrid.ContentZone {
	if layout == nil {
		return nil
	}
	if template.IsTrueBlankLayout(layout) {
		sw, sh := slideWidth, slideHeight
		if sw <= 0 {
			sw = shapegrid.DefaultSlideWidthEMU
		}
		if sh <= 0 {
			sh = shapegrid.DefaultSlideHeightEMU
		}
		b := template.BlankContentRect(layout, sw, sh)
		return &shapegrid.ContentZone{
			TitleBottom: b.Y, FooterTop: b.Y + b.Height,
			LeftMargin: b.X, RightEdge: b.X + b.Width,
			SlideWidth: sw, SlideHeight: sh,
		}
	}
	if content, ok := firstBodyOrContentBounds(layout); ok {
		zone := fallbackContentZone(layout, content, slideWidth, slideHeight)
		return &zone
	}
	return titleOnlyContentZone(layout, slideWidth, slideHeight)
}

// titleOnlyContentZone derives a ContentZone for a concrete layout that has a
// title placeholder but no body/content placeholder. The horizontal extent uses
// symmetric margins around the title; FooterTop comes from the first
// utility/footer placeholder, falling back to the minimum bottom margin. Returns
// nil when the layout has no title placeholder.
func titleOnlyContentZone(layout *types.LayoutMetadata, slideWidth, slideHeight int64) *shapegrid.ContentZone {
	sw := slideWidth
	if sw <= 0 {
		sw = shapegrid.DefaultSlideWidthEMU
	}
	sh := slideHeight
	if sh <= 0 {
		sh = shapegrid.DefaultSlideHeightEMU
	}

	var title *pptx.RectEmu
	footerTop, _ := gridFooterTop(layout, sh)
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if ph.Type == types.PlaceholderTitle && title == nil {
			title = &pptx.RectEmu{X: ph.Bounds.X, Y: ph.Bounds.Y, CX: ph.Bounds.Width, CY: ph.Bounds.Height}
		}
	}
	if title == nil {
		return nil
	}

	tBox := types.BoundingBox{X: title.X, Y: title.Y, Width: title.CX, Height: title.CY}
	tEdge := template.ClassifyTitle(tBox, sw, sh)
	leftEdge, rightEdge := titleEdgeHorizontal(tBox, tEdge, sw)
	titleBottom := title.Y + title.CY
	if tEdge != template.TitleEdgeTop {
		// A bottom or side title is not a band above the content.
		titleBottom = sh * 290 / 10000
	}
	zone := &shapegrid.ContentZone{
		TitleBottom: titleBottom,
		FooterTop:   footerTop,
		LeftMargin:  leftEdge,
		RightEdge:   rightEdge,
		SlideWidth:  sw,
		SlideHeight: sh,
	}
	reserveTitleEdgeGridZone(layout, zone)
	reserveDisclosureGridZone(layout, zone)
	return zone
}

func reserveDisclosureGridZone(layout *types.LayoutMetadata, zone *shapegrid.ContentZone) {
	for _, ph := range layout.Placeholders {
		if !types.IsDisclosurePlaceholder(ph) {
			continue
		}
		if ph.Bounds.Y < zone.SlideHeight/2 {
			zone.TitleBottom = max(zone.TitleBottom, ph.Bounds.Y+ph.Bounds.Height)
		} else if ph.Bounds.Y < zone.FooterTop {
			zone.FooterTop = ph.Bounds.Y
		}
	}
	if zone.TitleBottom > zone.FooterTop {
		zone.TitleBottom = zone.FooterTop
	}
}

// needsVirtualLayout returns true if the slide should use virtual layout resolution
// (has shape_grid and either no layout_id or a blank/virtual slide type).
func needsVirtualLayout(slide SlideInput) bool {
	if slide.ShapeGrid == nil {
		return false
	}
	st := strings.ToLower(slide.SlideType)
	return slide.LayoutID == "" || st == "blank" || st == "virtual"
}

// GridGeometry is the layout-aware geometry resolved for a shape_grid slide:
// the chrome-safe content zone plus any virtual-layout bounds override. It is
// the single source of truth shared by generation (json_mode.go), preflight
// (fit_findings_collect.go), and preview (mcp_preview.go) so all three evaluate
// shape_grid cells against the SAME coordinates. Before this was shared,
// preflight resolved grid bounds via generic defaults and could not detect the
// title/footer overlap class that generation's zone clamping produces
// (go-slide-creator-s1rd).
type GridGeometry struct {
	// Zone is the template-derived safe content area (nil when no layout
	// geometry could be resolved).
	Zone *shapegrid.ContentZone
	// OverrideBounds are virtual-layout-derived grid bounds (nil for slides
	// resolved against a concrete layout; the grid then derives bounds from
	// the zone or its own explicit bounds).
	OverrideBounds *pptx.RectEmu
	// LayoutID is the base layout selected by virtual resolution (empty for
	// concrete-layout slides).
	LayoutID string
	// VirtualUsed reports whether virtual layout resolution drove the result.
	VirtualUsed bool
}

// patternExpansionGeometry resolves the render rectangle before a pattern or
// compose envelope has produced a ShapeGrid. The probe makes virtual-layout
// selection use the same branch it takes after expansion.
func patternExpansionGeometry(slide SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64, rhythmGrid *resolvedGrid) (GridGeometry, pptx.RectEmu) {
	probe := slide
	probe.LayoutID = canonicalGridLayoutID(probe.LayoutID, layouts)
	if probe.ShapeGrid == nil && (probe.Pattern != nil || probe.Compose != nil) {
		probe.ShapeGrid = &ShapeGridInput{}
	}
	geom := resolveGridGeometry(probe, layouts, slideWidth, slideHeight)
	if rhythmGrid != nil && !isBlankCanvasLayout(probe.LayoutID, layouts) {
		layoutID := probe.LayoutID
		if geom.VirtualUsed {
			layoutID = geom.LayoutID
		}
		geom.Zone = reserveTakeawayBand(GridGeometry{Zone: gridToContentZone(rhythmGrid), LayoutID: layoutID}, probe, layouts).Zone
		geom.OverrideBounds = nil
		geom = reserveGridSideDecor(geom, probe, layouts, slideWidth, slideHeight)
	}
	geom = reserveCanvasHeadline(geom, probe, layouts, slideWidth, slideHeight)
	bounds := resolveGridBounds(&ShapeGridInput{}, geom.OverrideBounds, geom.Zone, slideWidth, slideHeight)
	return geom, bounds
}

// resolveGridGeometry resolves the ContentZone and any bounds override for a
// shape_grid slide using the SAME priority rules as generation:
//
//   - A concrete true Blank layout uses its title-free canvas rect.
//   - Other blank / virtual slides go through resolveVirtualLayout, which
//     selects a base layout and supplies override bounds.
//   - Slides bound to a concrete layout take their zone from THAT layout's
//     placeholders (contentZoneFromLayout), falling back to the virtual zone
//     for chrome protection when the concrete layout has no usable geometry.
//
// Returns the zero value when no layouts are available (the grid then falls
// back to generic default bounds, matching resolveShapeGrid). This mirrors the
// switch previously inlined in json_mode.go so generation and preflight cannot
// drift.
func resolveGridGeometry(slide SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) GridGeometry {
	var g GridGeometry
	if len(layouts) == 0 {
		return g
	}
	slide.LayoutID = canonicalGridLayoutID(slide.LayoutID, layouts)
	switch {
	case isBlankCanvasLayout(slide.LayoutID, layouts) && findLayoutByID(layouts, slide.LayoutID) != nil:
		g.Zone = contentZoneFromLayout(findLayoutByID(layouts, slide.LayoutID), slideWidth, slideHeight)
		g.LayoutID = slide.LayoutID
	case needsVirtualLayout(slide):
		if vl := resolveVirtualLayout(layouts, slideWidth, slideHeight); vl != nil {
			g.Zone = vl.Zone
			b := vl.Bounds
			g.OverrideBounds = &b
			g.LayoutID = vl.LayoutID
			g.VirtualUsed = true
		}
	default:
		g.Zone = contentZoneFromLayout(findLayoutByID(layouts, slide.LayoutID), slideWidth, slideHeight)
		if g.Zone == nil {
			// Concrete layout had no usable title/body/footer geometry — fall
			// back to the virtual zone for chrome protection.
			if vl := resolveVirtualLayout(layouts, slideWidth, slideHeight); vl != nil {
				g.Zone = vl.Zone
			}
		}
	}
	g = applyTemplateGrid(g, layouts, slideWidth)
	g = reserveMeasuredTitle(g, slide, layouts)
	g = reserveBodyAnchor(g, slide, layouts)
	g = reserveTakeawayBand(g, slide, layouts)
	g = reserveCanvasHeadline(g, slide, layouts, slideWidth, slideHeight)
	g = reserveGridSideDecor(g, slide, layouts, slideWidth, slideHeight)
	return reserveTitleTextEdge(g, slide, layouts)
}

// reserveGridSideDecor applies the same master/layout side-art exclusion as
// placeholder content. Explicit bounds are subsequently clamped to this zone
// by resolveShapeGrid, while virtual-layout defaults need clipping here too.
func reserveGridSideDecor(g GridGeometry, slide SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) GridGeometry {
	if g.Zone == nil {
		return g
	}
	id := g.LayoutID
	if id == "" {
		id = slide.LayoutID
	}
	layout := template.FindLayout(layouts, id)
	ref := template.ChromeReferenceLayout(layouts)
	frame := template.ResolveChromeFrame(layout, ref, slideWidth, slideHeight, false, false)
	bareLayout, bareRef := layout, ref
	if layout != nil {
		copy := *layout
		copy.DecorRegions = nil
		bareLayout = &copy
	}
	if ref != nil {
		copy := *ref
		copy.DecorRegions = nil
		bareRef = &copy
	}
	bare := template.ResolveChromeFrame(bareLayout, bareRef, slideWidth, slideHeight, false, false)
	if frame.Content.X == bare.Content.X && frame.Content.CX == bare.Content.CX {
		return g
	}
	g.Zone.SideDecor = true
	left, right := frame.Content.X, frame.Content.X+frame.Content.CX
	if left > g.Zone.LeftMargin {
		g.Zone.LeftMargin = left
	}
	if right < g.Zone.RightEdge {
		g.Zone.RightEdge = right
	}
	if g.OverrideBounds != nil {
		b := *g.OverrideBounds
		if b.X < g.Zone.LeftMargin && b.X+b.CX > g.Zone.LeftMargin {
			b.CX -= g.Zone.LeftMargin - b.X
			b.X = g.Zone.LeftMargin
		}
		if limit := g.Zone.RightEdge; b.X+b.CX > limit && b.X < limit {
			b.CX = limit - b.X
		}
		if b.CX > 0 {
			g.OverrideBounds = &b
		}
	}
	return g
}

// canvasHeadlineBounds returns the theme-aware headline band used on a true
// blank canvas. The band follows the normal slide margins and leaves a small
// gap before visual content begins.
func canvasHeadlineBounds(slideWidth, slideHeight int64) pptx.RectEmu {
	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}
	return pptx.RectEmu{
		X:  slideWidth * 6 / 100,
		Y:  slideHeight * 5 / 100,
		CX: slideWidth * 88 / 100,
		CY: slideHeight * 13 / 100,
	}
}

func reserveCanvasHeadline(g GridGeometry, slide SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) GridGeometry {
	if strings.TrimSpace(slide.Headline) == "" || !isBlankCanvasLayout(slide.LayoutID, layouts) {
		return g
	}
	b := canvasHeadlineBounds(slideWidth, slideHeight)
	top := b.Y + b.CY
	if g.Zone == nil {
		g.Zone = &shapegrid.ContentZone{
			TitleBottom: top, FooterTop: slideHeight * 94 / 100,
			LeftMargin: b.X, RightEdge: b.X + b.CX,
			SlideWidth: slideWidth, SlideHeight: slideHeight,
		}
	} else if g.Zone.TitleBottom < top {
		g.Zone.TitleBottom = top
	}
	if g.OverrideBounds != nil && g.OverrideBounds.Y < top {
		adjusted := *g.OverrideBounds
		bottom := adjusted.Y + adjusted.CY
		adjusted.Y = top
		adjusted.CY = bottom - top
		if adjusted.CY < 1 {
			adjusted.CY = 1
		}
		g.OverrideBounds = &adjusted
	}
	return g
}

func isBlankCanvasLayout(layoutID string, layouts []types.LayoutMetadata) bool {
	if strings.EqualFold(strings.TrimSpace(layoutID), "blank-canvas") {
		return true
	}
	resolved := canonicalGridLayoutID(layoutID, layouts)
	if l := findLayoutByID(layouts, resolved); l != nil {
		return template.IsTrueBlankLayout(l)
	}
	return false
}

func canonicalGridLayoutID(id string, layouts []types.LayoutMetadata) string {
	if id != "" {
		if resolved, ok := layout.ResolveCanonicalLayoutID(id, layouts); ok {
			return resolved
		}
	}
	return id
}

// gridChromeGapPt is the standard gap (points) reserved between grid content and
// surrounding chrome (title/footer/takeaway). Matches the gap resolveVirtualLayout
// applies between the title/footer edges and the content area.
const gridChromeGapPt = 9.0

// reserveTakeawayBand pulls the content zone's FooterTop above the takeaway /
// source band stack when the slide carries a takeaway headline or source note,
// so full-area patterns (e.g. kpi-Nup) leave a clear gap instead of extending
// their cards down into the band (go-slide-creator-rdtn). The band stack is the
// layout-derived chrome frame (template.ResolveChromeFrame): body column
// x-range, stacked above the layout's footer placeholders — the same frame the
// generator emits the takeaway/source shapes into. Returns g unchanged when
// there is no takeaway/source, no zone, the band does not fit the layout (the
// band is skipped at render and preflight reports chrome_band_no_fit), or the
// footer chrome already sits above the band. When the zone carries virtual
// override bounds, their bottom edge is clamped to leave the standard gap
// above the band. This runs inside the shared geometry contract so generation,
// preflight, fit-report, and preview all reserve the band identically.
func reserveTakeawayBand(g GridGeometry, slide SlideInput, layouts []types.LayoutMetadata) GridGeometry {
	if (slide.Takeaway == "" && slide.Source == "") || g.Zone == nil {
		return g
	}
	frame := slideChromeFrame(slide, g.LayoutID, layouts, g.Zone.SlideWidth, g.Zone.SlideHeight)
	if !frame.Fits {
		return g
	}
	bandTop := frame.Content.Bottom()
	if g.Zone.FooterTop <= bandTop {
		return g
	}
	adjusted := *g.Zone
	adjusted.FooterTop = bandTop
	g.Zone = &adjusted

	if g.OverrideBounds != nil {
		maxBottom := bandTop - int64(gridChromeGapPt*12700)
		b := *g.OverrideBounds
		if b.Y+b.CY > maxBottom {
			b.CY = maxBottom - b.Y
			if b.CY < 0 {
				b.CY = 0
			}
			g.OverrideBounds = &b
		}
	}
	return g
}

// slideChromeFrame resolves the layout-derived chrome frame (takeaway/source
// band stack) for a slide. layoutID is the geometry's resolved layout (the
// virtual base layout when no explicit layout_id was given); the slide's own
// layout_id wins when it names a known layout.
func slideChromeFrame(slide SlideInput, layoutID string, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) template.ChromeFrame {
	layout := findLayoutByID(layouts, slide.LayoutID)
	if layout == nil {
		layout = findLayoutByID(layouts, layoutID)
	}
	return template.ResolveChromeFrameForTakeaway(layout, template.ChromeReferenceLayout(layouts), slideWidth, slideHeight, slide.Takeaway, slide.Source != "")
}

// resolveGridBounds computes the absolute grid bounds for a ShapeGridInput
// using the precedence shared by generation and preflight:
//
//	explicit input.Bounds (clamped to zone) > overrideBounds > zone default > generic default
//
// With overrideBounds == nil and zone == nil this reduces to the legacy
// "explicit bounds or DefaultBounds" behavior, so callers that have no layout
// geometry get identical results to before.
func resolveGridBounds(input *ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64) pptx.RectEmu {
	switch {
	case input.Bounds != nil:
		if input.BoundsRelativeToContentArea {
			contentBounds := contentRelativeBoundsBase(overrideBounds, zone, slideWidth, slideHeight)
			b := boundsFromRectPercentages(contentBounds, input.Bounds)
			var anchorY int64
			if zone != nil {
				anchorY = zone.BodyTop
			}
			return alignRelativeBounds(b, contentBounds, input, anchorY, zone != nil)
		}
		bounds := shapegrid.BoundsFromPercentages(input.Bounds.X, input.Bounds.Y, input.Bounds.Width, input.Bounds.Height, slideWidth, slideHeight)
		// Image-only grids may intentionally cover the slide chrome (for example
		// a complete slide exported as SVG). Other grids retain chrome protection.
		if zone != nil && !imageOnlyGrid(input) {
			bounds = shapegrid.ClampBoundsToZone(bounds, *zone)
			if zone.SideDecor {
				if bounds.X < zone.LeftMargin {
					bounds.CX -= zone.LeftMargin - bounds.X
					bounds.X = zone.LeftMargin
				}
				if bounds.X+bounds.CX > zone.RightEdge {
					bounds.CX = zone.RightEdge - bounds.X
				}
				if bounds.CX < 0 {
					bounds.CX = 0
				}
			}
		}
		return bounds
	case overrideBounds != nil:
		return *overrideBounds
	case zone != nil:
		return shapegrid.DefaultBoundsFromZone(*zone, 9.0)
	default:
		return shapegrid.DefaultBounds(slideWidth, slideHeight)
	}
}

// alignRelativeBounds places a top-anchored (y = 0) content-relative bounds box
// that is shorter than its content area according to the grid's
// vertical_align: "center" centres it in the content area (which already
// excludes the takeaway/source chrome band — see reserveTakeawayBand),
// "bottom" anchors it at the bottom. This is how height-capped patterns
// (numbered-step-strip's chevron style) avoid leaving the lower half of
// the slide empty. Explicit non-zero y offsets are kept as authored.
//
// A top-placed box (explicit top, or auto on a box under 60% of the area)
// hangs from anchorY — the template's body placeholder top — as far as the
// area's slack allows (go-slide-creator-e17xy).
func alignRelativeBounds(b, content pptx.RectEmu, input *ShapeGridInput, anchorY int64, slideLevel bool) pptx.RectEmu {
	if input.Bounds == nil || input.Bounds.Y != 0 || b.CY >= content.CY {
		return b
	}
	align, _ := shapegrid.ParseVerticalAlign(input.VerticalAlign)
	// A pattern-capped box that needs clearly less than the area is placed
	// by the composition policy, like a content-sized row block
	// (go-slide-creator-yhzxt): at the optical centre, not under the title.
	if slideLevel && boxComposes(input, align, b, content) {
		b.Y = content.Y + shapegrid.ComposedTopOffset(b.CY, content.CY, max(anchorY-content.Y, 0))
		return b
	}
	switch align.AnchoredAuto(anchorY).ResolveAuto(b.CY, content.CY) {
	case shapegrid.VAlignTop:
		if anchorY > b.Y {
			b.Y += min(anchorY-b.Y, content.Y+content.CY-b.CY-b.Y)
		}
	case shapegrid.VAlignCenter:
		b.Y = content.Y + (content.CY-b.CY)/2
	case shapegrid.VAlignBottom:
		b.Y = content.Y + content.CY - b.CY
	}
	return b
}

// gridCanvasScale is the canvas scale a grid resolves at
// (shapegrid.Grid.CanvasScale): the slide's size relative to the standard
// slide for a grid a named pattern expanded or the semantic compiler built
// (a regions slide), whose points are designed on that slide; 1 for an
// authored grid, whose points are the author's (go-slide-creator-ttpae,
// -o9n8u). Generation, preflight and the budget estimators all resolve
// through it, so they agree on the scaled sizes.
func gridCanvasScale(input *ShapeGridInput, slideWidth, slideHeight int64) float64 {
	if input == nil || !(strings.HasPrefix(input.Source, patternSourcePrefix) || strings.HasPrefix(input.Source, jsonschema.CompilerSourcePrefix)) {
		return 1
	}
	return shapegrid.CanvasScaleFor(slideWidth, slideHeight)
}

// composesSlideBlock reports whether a slide's own grid is placed by the
// composition policy (shapegrid.Grid.Compose): a grid that fills its area's
// bounds. A grid with its own bounds box is placed as a box by
// alignRelativeBounds, and its rows fill that box.
func composesSlideBlock(input *ShapeGridInput) bool {
	return input != nil && input.Bounds == nil
}

// isKPINupPattern reports whether name is a kpi-Nup row (kpi-2up … kpi-6up),
// as opposed to the kpi-inline supporting band.
func isKPINupPattern(name string) bool {
	return strings.HasPrefix(name, "kpi-") && strings.HasSuffix(name, "up")
}

// isKPINupGrid reports whether grid is the expansion of a kpi-Nup pattern.
func isKPINupGrid(grid *ShapeGridInput) bool {
	return grid != nil && strings.HasPrefix(grid.Source, patternSourcePrefix) &&
		isKPINupPattern(strings.TrimPrefix(grid.Source, patternSourcePrefix))
}

// growsLoneRow reports whether a slide's own grid is one the composition
// policy may grow into the free height (shapegrid.Grid.ComposeGrow): the open
// strip a kpi-Nup pattern expands to, alone on its slide. Its cells are
// unpainted, so the taller row shows as taller dividers around figures that
// keep their size — a filled tile grown the same way is an empty box
// (go-slide-creator-wntyw), and tiles keep their content height.
func growsLoneRow(input *ShapeGridInput) bool {
	if !composesSlideBlock(input) || !isKPINupGrid(input) || len(input.Rows) != 1 {
		return false
	}
	for _, cell := range input.Rows[0].Cells {
		if cell == nil || cell.Shape == nil || strings.Trim(string(cell.Shape.Fill), `" `) != "none" {
			return false
		}
	}
	return true
}

// bandScaledPatterns are the single-band flows whose rows the composition
// policy grows when the block alone on a slide would leave a third or more of
// the content area under it (shapegrid.Grid.ComposeBand): the step shapes and
// the text rows under them take up to 1.6x their height, the limit a
// content-sized box has. A block too thin for that keeps its height and is
// reported (go-slide-creator-kgfs1).
var bandScaledPatterns = map[string]bool{
	"value-chain":  true,
	"process-flow": true,
}

// scalesToBand reports whether a slide's own grid is one of
// bandScaledPatterns, placed by the composition policy. A process-flow of
// short labels is not: a taller box around one word is a slab, and the flow
// is reported as SPARSE_SINGLE_ROW_FLOW instead.
func scalesToBand(input *ShapeGridInput) bool {
	if !composesSlideBlock(input) || !strings.HasPrefix(input.Source, patternSourcePrefix) {
		return false
	}
	name := strings.TrimPrefix(input.Source, patternSourcePrefix)
	if !bandScaledPatterns[name] {
		return false
	}
	if name != "process-flow" {
		return true
	}
	cells, chars := 0, 0
	for _, row := range input.Rows {
		for _, cell := range row.Cells {
			if cell == nil || cell.Shape == nil {
				continue
			}
			if parts := cellTextParts(cell.Shape.Text); len(parts) > 0 {
				cells++
				chars += len(parts[0])
			}
		}
	}
	return cells > 0 && float64(chars)/float64(cells) >= sparseFlowMaxAvgChars
}

// zoomsSlideBlock reports whether a slide's own grid is a full-slide pattern
// exhibit the composition policy scales as a whole when its content is
// sparse (shapegrid.Grid.ComposeZoom, go-slide-creator-cyyiy): rows up to
// 1.6x as tall and type up to two steps larger while it fits, towards 70% of
// the content area. Every pattern is one except those with a growth rule of
// their own — the kpi-Nup rows (growsLoneRow) and the single-band flows
// (bandScaledPatterns) — the supporting bands, which stay a band and report
// (supportingBandPatterns), and the hero statements, whose white space is
// the composition (heroStatementPatterns).
func zoomsSlideBlock(input *ShapeGridInput) bool {
	if !composesSlideBlock(input) || !strings.HasPrefix(input.Source, patternSourcePrefix) {
		return false
	}
	name := strings.TrimPrefix(input.Source, patternSourcePrefix)
	return !isKPINupPattern(name) && !bandScaledPatterns[name] && supportingBandPatterns[name] == "" && !heroStatementPatterns[name]
}

// bandScalesToSquare reports whether the band-scaled grid's step boxes may
// grow into cards (at most 4:5 portrait): a process-flow, whose steps are
// boxes holding a sentence.
// A value-chain's arrows and description rows stop at 1.6x.
func bandScalesToSquare(input *ShapeGridInput) bool {
	return input != nil && input.Source == patternSourcePrefix+"process-flow"
}

// boxBlockComposed reports whether the grid's own bounds box is one
// alignRelativeBounds places by the composition policy: a top-anchored,
// content-relative box with vertical_align "auto" that needs clearly less
// than its content area.
func boxBlockComposed(input *ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64) bool {
	if input == nil || zone == nil || input.Bounds == nil || !input.BoundsRelativeToContentArea || input.Bounds.Y != 0 {
		return false
	}
	align, _ := shapegrid.ParseVerticalAlign(input.VerticalAlign)
	content := contentRelativeBoundsBase(overrideBounds, zone, slideWidth, slideHeight)
	return boxComposes(input, align, boundsFromRectPercentages(content, input.Bounds), content)
}

// boxComposes is the composition policy's test for a bounds box b inside
// content: vertical_align "auto", clearly smaller than the area, and the box
// itself is the block — its rows fill it. A box whose rows are content-sized
// inside it is not: its block is smaller than the box. No bundled pattern
// emits one any more (the *-compact variants pin their rows and set no box,
// so shapegrid's Grid.Compose places them); a hand-built grid that does keeps
// hanging from the body line.
func boxComposes(input *ShapeGridInput, align shapegrid.VerticalAlign, b, content pptx.RectEmu) bool {
	if align != shapegrid.VAlignAuto || !shapegrid.IsSparseBlock(b.CY, content.CY) {
		return false
	}
	for _, row := range input.Rows {
		if row.MaxHeight > 0 {
			return false
		}
	}
	return true
}

func contentRelativeBoundsBase(overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64) pptx.RectEmu {
	switch {
	case zone != nil:
		return shapegrid.DefaultBoundsFromZone(*zone, gridChromeGapPt)
	case overrideBounds != nil:
		return *overrideBounds
	default:
		return shapegrid.DefaultBounds(slideWidth, slideHeight)
	}
}

func boundsFromRectPercentages(base pptx.RectEmu, pct *GridBoundsInput) pptx.RectEmu {
	return pptx.RectEmu{
		X:  base.X + shapegrid.PctToEMU(pct.X, base.CX),
		Y:  base.Y + shapegrid.PctToEMU(pct.Y, base.CY),
		CX: shapegrid.PctToEMU(pct.Width, base.CX),
		CY: shapegrid.PctToEMU(pct.Height, base.CY),
	}
}

// resolveShapeGrid converts a ShapeGridInput into a ShapeGridResult containing
// both raw XML fragments and resolved cell metadata.
// If overrideBounds is non-nil, it is used instead of DefaultBounds or input.Bounds.
// If zone is non-nil, explicit input.Bounds are clamped against it to prevent content
// from overlapping title or footer chrome.
// slideWidth and slideHeight are the template's actual slide dimensions in EMU (0 = use 16:9 defaults).
// diagCtx provides template theme colors for diagram cells (nil = no theme injection).
func resolveShapeGrid(input *ShapeGridInput, alloc *pptx.ShapeIDAllocator, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, diagCtx *GridDiagramContext) (*ShapeGridResult, error) {
	// A grid resolved in a content zone is the slide's own block; nested
	// sub-grids arrive with their cell's bounds and no zone.
	return resolveShapeGridAs(input, alloc, overrideBounds, zone, slideWidth, slideHeight, diagCtx, zone != nil)
}

// resolveNestedShapeGrid resolves a grid nested in a sub-grid cell, in that
// cell's frame, under the peer scope its parent's nested grids share.
func resolveNestedShapeGrid(input *ShapeGridInput, alloc *pptx.ShapeIDAllocator, bounds *pptx.RectEmu, slideWidth, slideHeight int64, diagCtx *GridDiagramContext, peers *shapegrid.PeerScope) (*ShapeGridResult, error) {
	return resolveShapeGridAs(input, alloc, bounds, nil, slideWidth, slideHeight, diagCtx, false, peers)
}

// resolveShapeGridAs is resolveShapeGrid with the grid's role stated:
// slideBlock marks the slide's own content block, which the composition
// policy places (shapegrid.Grid.Compose). Callers that resolve a slide's grid
// without a content zone (pattern previews) pass true.
func resolveShapeGridAs(input *ShapeGridInput, alloc *pptx.ShapeIDAllocator, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, diagCtx *GridDiagramContext, slideBlock bool, peers ...*shapegrid.PeerScope) (*ShapeGridResult, error) {
	if diagCtx != nil && slideWidth > 0 {
		cloned := *diagCtx
		cloned.SlideWidthEMU = slideWidth
		diagCtx = &cloned
	}
	if input == nil || len(input.Rows) == 0 {
		return nil, nil
	}

	// Convert JSON DTO columns to []float64
	colWidths, err := resolveColumnsDTO(input.Columns, input.Rows)
	if err != nil {
		return nil, err
	}

	// Resolve bounds: explicit input.Bounds > overrideBounds > zone default >
	// generic default. Shared with preflight/preview via resolveGridBounds so
	// all consumers evaluate against the same geometry (go-slide-creator-s1rd).
	bounds := resolveGridBounds(input, overrideBounds, zone, slideWidth, slideHeight)

	// Resolve gaps
	colGap := input.ColGap
	if colGap == 0 {
		colGap = input.Gap
	}
	rowGap := input.RowGap
	if rowGap == 0 {
		rowGap = input.Gap
	}

	// Convert DTO rows to shapegrid.Row
	rows := convertGridRows(input.Rows)

	vAlign, ok := shapegrid.ParseVerticalAlign(input.VerticalAlign)
	if !ok {
		return nil, fmt.Errorf("shape_grid: vertical_align must be one of \"stretch\", \"top\", \"center\", \"bottom\", \"auto\", got %q", input.VerticalAlign)
	}

	grid := &shapegrid.Grid{
		ColRule:   input.ColRule,
		Bounds:    bounds,
		TypeScale: input.TypeScale,
		Columns:   colWidths,
		Rows:      rows,
		ColGap:    colGap,
		RowGap:    rowGap,
		VAlign:    vAlign,
	}
	if zone != nil {
		grid.AnchorY = zone.BodyTop
		grid.TextLeft = zone.TextLeft
		grid.DefaultGapPt = zone.GutterPt
	}
	grid.Compose = slideBlock && composesSlideBlock(input)
	grid.ComposeGrow = grid.Compose && growsLoneRow(input)
	grid.ComposeBand = grid.Compose && scalesToBand(input)
	grid.ComposeBandSquare = grid.ComposeBand && bandScalesToSquare(input)
	grid.ComposeZoom = grid.Compose && zoomsSlideBlock(input)
	grid.KeepTextSizes = input.KeepTextSizes
	grid.CanvasScale = gridCanvasScale(input, slideWidth, slideHeight)
	grid.Links = convertGridLinks(input.Links)
	if len(peers) > 0 {
		grid.Peers = peers[0]
	}

	// Validate grid structure before rendering (catches overlaps, span errors, etc.)
	if vErr := shapegrid.Validate(grid); vErr != nil {
		return nil, fmt.Errorf("shape_grid validation: %w", vErr)
	}

	// Resolve grid into cells with absolute coordinates
	result, err := shapegrid.Resolve(grid, alloc)
	if err != nil {
		return nil, err
	}

	// Derive 0-based slide index from diagCtx.SlideNum (1-based).
	slideIdx := 0
	if diagCtx != nil {
		slideIdx = diagCtx.SlideNum - 1
	}

	// Image cells without an explicit fit fill their whole cell (the
	// generator cover-crops them) instead of shapegrid's centred square.
	fillDefaultFitImages(result, defaultFitImageSpecs(input.Rows, rows))

	// Generate XML fragments, icon inserts, and image inserts from resolved
	// cells. What they report is pinned at the authored cell
	// (go-slide-creator-epch2).
	authored := authoredCellPaths(input, slideIdx)
	out, err := generateGridOutput(result, alloc, diagCtx, slideIdx)
	if err != nil {
		authored.refusal(err)
		return nil, err
	}
	authored.findings(out.FitFindings)
	out.ShapeSources = authoredShapeSources(input, rows, grid.Links, out.shapeOrigins, slideIdx)
	out.shapeOrigins = nil
	out.parentPeers = grid.Peers

	// Recursively render any nested sub-grids in this grid. Cells with
	// Placeholder=true produce CellKindSubGrid ResolvedCells whose bounds
	// define the sub-grid's render rectangle. The accompanying DTO cell
	// (input.Rows[r].Cells[c]) supplies the nested ShapeGridInput.
	if err := renderNestedSubGrids(input, out, alloc, slideWidth, slideHeight, diagCtx, slideIdx, authored); err != nil {
		return nil, err
	}
	return out, nil
}

// subGridInsetEMU is the inset applied to nested sub-grid bounds so the
// nested grid does not visually butt up against the parent cell edges. Keeps
// nested patterns visually distinct from neighbouring siblings.
const subGridInsetEMU int64 = 50800 // 4pt = 4 * 12700

// renderNestedSubGrids walks resolved cells, locates CellKindSubGrid
// placeholders, and recursively resolves their accompanying sub-grids using
// the placeholder's bounds (with a small inset). Resulting shapes/icons are
// appended to out so the caller receives a single unified render result.
// authored maps this grid's resolved cell paths to the authored ones.
func renderNestedSubGrids(input *ShapeGridInput, out *ShapeGridResult, alloc *pptx.ShapeIDAllocator, slideWidth, slideHeight int64, diagCtx *GridDiagramContext, slideIdx int, authored gridPathMapper) error {
	if input == nil || out == nil {
		return nil
	}
	// The nested grids of one parent share a peer scope: the labels of sibling
	// sub-grids grow together or not at all (go-slide-creator-7ophx). The
	// preflight walkers build the same scope (resolveGridForStructural).
	peers := shapegrid.MergePeerScopes(out.parentPeers, nestedPeerScope(input, out.Cells, slideWidth, slideHeight))
	for _, rc := range out.Cells {
		if rc.Kind != shapegrid.CellKindSubGrid {
			continue
		}
		if rc.RowIdx < 0 || rc.RowIdx >= len(input.Rows) {
			continue
		}
		src := gridCellAtResolved(input, rc.RowIdx, rc.ColIdx)
		if src == nil || src.Grid == nil {
			continue
		}
		inset := subGridBounds(rc.Bounds)
		sub, err := resolveNestedShapeGrid(src.Grid, alloc, &inset, slideWidth, slideHeight, diagCtx, peers)
		// The sub-grid was resolved as if it were the slide's grid: re-root
		// what it reports under the authored cell hosting it, at any depth
		// (go-slide-creator-epch2).
		nested := nestedGridPaths(slideIdx, authored(slidepath.GridCell(slideIdx, rc.RowIdx, rc.ColIdx)))
		if err != nil {
			nested.refusal(err)
			return fmt.Errorf("nested sub-grid at row %d, column %d: %w", rc.RowIdx+1, rc.ColIdx+1, err)
		}
		if sub == nil {
			continue
		}
		nested.findings(sub.FitFindings)
		for i := range sub.ShapeSources {
			sub.ShapeSources[i].Path = nested(sub.ShapeSources[i].Path)
			for j, path := range sub.ShapeSources[i].SharedAutofitSources {
				sub.ShapeSources[i].SharedAutofitSources[j] = nested(path)
			}
		}
		out.Shapes = append(out.Shapes, sub.Shapes...)
		out.ShapeSources = append(out.ShapeSources, sub.ShapeSources...)
		out.IconInserts = append(out.IconInserts, sub.IconInserts...)
		out.ImageInserts = append(out.ImageInserts, sub.ImageInserts...)
		out.RowOverflows = append(out.RowOverflows, sub.RowOverflows...)
		out.Warnings = append(out.Warnings, sub.Warnings...)
		out.FitFindings = append(out.FitFindings, sub.FitFindings...)
		// Expose nested resolved cells on the parent result so consumers
		// (e.g. overlay anchor_cell, fit_findings) can introspect them. The
		// nested cells keep their own RowIdx/ColIdx within the sub-grid; the
		// parent's CellKindSubGrid placeholder remains as the anchor point
		// for the outer cell coordinate.
		out.Cells = append(out.Cells, sub.Cells...)
	}
	return nil
}

// gridCellAtResolved maps a resolved row/column to the authored cell. Resolved
// coordinates differ from slice indexes when earlier cells span columns or
// rows, so it follows the same occupancy walk as shapegrid.Resolve.
func gridCellAtResolved(grid *ShapeGridInput, rowIdx, colIdx int) *GridCellInput {
	k, ok := gridCellIndexAtResolved(grid, rowIdx, colIdx)
	if !ok {
		return nil
	}
	return grid.Rows[rowIdx].Cells[k]
}

// gridCellIndexAtResolved is the index in grid.Rows[rowIdx].Cells of the
// authored cell gridCellAtResolved returns.
func gridCellIndexAtResolved(grid *ShapeGridInput, rowIdx, colIdx int) (int, bool) {
	if colIdx < 0 {
		return 0, false
	}
	for k, col := range gridRowCellColumns(grid, rowIdx) {
		if col == colIdx {
			return k, true
		}
	}
	return 0, false
}

// gridCellResolvedColumn is the inverse: the resolved column of the authored
// cell grid.Rows[rowIdx].Cells[cellIdx].
func gridCellResolvedColumn(grid *ShapeGridInput, rowIdx, cellIdx int) (int, bool) {
	cols := gridRowCellColumns(grid, rowIdx)
	if cellIdx < 0 || cellIdx >= len(cols) || cols[cellIdx] < 0 {
		return 0, false
	}
	return cols[cellIdx], true
}

// gridRowCellColumns returns the resolved column of each authored cell in
// grid.Rows[rowIdx], or -1 for a cell that does not fit in the row.
func gridRowCellColumns(grid *ShapeGridInput, rowIdx int) []int {
	if grid == nil || rowIdx < 0 || rowIdx >= len(grid.Rows) {
		return nil
	}
	cols := inferColumnCount(grid)
	occupied := make([][]bool, rowIdx+1)
	for r := range occupied {
		occupied[r] = make([]bool, cols)
	}
	out := make([]int, len(grid.Rows[rowIdx].Cells))
	for k := range out {
		out[k] = -1
	}
	for r := 0; r <= rowIdx; r++ {
		col := 0
		for k, cell := range grid.Rows[r].Cells {
			for col < cols && occupied[r][col] {
				col++
			}
			if col >= cols {
				break
			}
			if r == rowIdx {
				out[k] = col
			}
			if !gridCellHasContent(cell) {
				col++
				continue
			}
			colSpan, rowSpan := 1, 1
			if cell != nil {
				colSpan = max(1, cell.ColSpan)
				rowSpan = max(1, cell.RowSpan)
			}
			for dr := 0; dr < rowSpan && r+dr <= rowIdx; dr++ {
				for dc := 0; dc < colSpan && col+dc < cols; dc++ {
					occupied[r+dr][col+dc] = true
				}
			}
			col += colSpan
		}
	}
	return out
}

func gridCellHasContent(cell *GridCellInput) bool {
	return cell != nil && (cell.Grid != nil || cell.Shape != nil || cell.Table != nil || cell.Icon != nil || cell.Image != nil || cell.Diagram != nil || cell.Composite != nil || len(cell.Layers) > 0)
}

// convertGridRows converts DTO GridRowInput slices into shapegrid.Row domain objects.
func convertGridLinks(in []GridLinkInput) []shapegrid.Link {
	if len(in) == 0 {
		return nil
	}
	out := make([]shapegrid.Link, 0, len(in))
	for _, l := range in {
		spec := &shapegrid.ConnectorSpec{}
		if l.Connector != nil {
			spec = &shapegrid.ConnectorSpec{Style: l.Connector.Style, Color: l.Connector.Color, Width: l.Connector.Width, Dash: l.Connector.Dash, Head: l.Connector.Head}
		}
		out = append(out, shapegrid.Link{FromRow: l.From[0], FromCol: l.From[1], ToRow: l.To[0], ToCol: l.To[1], Spec: spec})
	}
	return out
}

func convertGridRows(inputRows []GridRowInput) []shapegrid.Row {
	rows := make([]shapegrid.Row, len(inputRows))
	for i, r := range inputRows {
		cells := make([]shapegrid.Cell, len(r.Cells))
		for j, c := range r.Cells {
			if c == nil {
				cells[j] = shapegrid.Cell{}
				continue
			}
			// Cells hosting a nested sub-grid become bounds-only placeholders.
			// The parent resolver allocates their rectangle; the caller
			// recursively renders the sub-grid using those bounds.
			if c.Grid != nil {
				cells[j] = shapegrid.Cell{
					ColSpan:     c.ColSpan,
					RowSpan:     c.RowSpan,
					MaxHeight:   c.MaxHeight,
					Group:       c.Group,
					Placeholder: true,
					// Carried so validation rejects layers on a sub-grid cell.
					Layers: convertGridLayers(c.Layers),
				}
				continue
			}
			if c.Shape == nil && c.Table == nil && c.Icon == nil && c.Image == nil && c.Diagram == nil && c.Composite == nil && len(c.Layers) == 0 {
				// An empty spacer keeps its footprint, so the cells after it
				// land where they were placed (the gantt track relies on it).
				cells[j] = shapegrid.Cell{ColSpan: c.ColSpan, RowSpan: c.RowSpan}
				continue
			}
			cells[j] = convertGridCell(c)
		}
		var connSpec *shapegrid.ConnectorSpec
		if r.Connector != nil {
			connSpec = &shapegrid.ConnectorSpec{
				Style: r.Connector.Style,
				Color: r.Connector.Color,
				Width: r.Connector.Width,
				Dash:  r.Connector.Dash,
				Head:  r.Connector.Head,
			}
		}
		rows[i] = shapegrid.Row{
			Height:     r.Height,
			AutoHeight: r.AutoHeight,
			Flex:       r.Flex,
			MinHeight:  r.MinHeight,
			MaxHeight:  r.MaxHeight,
			Cells:      cells,
			Connector:  connSpec,
			Rule:       r.Rule,
			Band:       r.Band,
		}
	}
	return rows
}

// convertShapeSpec converts a shape DTO (a cell's own shape or a layer's) into
// the shape the resolver and the writer work on; nil stays nil.
func convertShapeSpec(s *ShapeSpecInput) *shapegrid.ShapeSpec {
	if s == nil {
		return nil
	}
	spec := &shapegrid.ShapeSpec{
		Geometry:    s.Geometry,
		TypeScale:   s.TypeScale,
		Fill:        s.Fill,
		Line:        s.Line,
		Text:        s.Text,
		Rotation:    s.Rotation,
		Adjustments: s.Adjustments,
		FlipH:       s.FlipH,
		ThemeFonts:  pptx.ThemeFonts{Major: s.MeasureFonts.Major, Minor: s.MeasureFonts.Minor},
	}
	if s.Link != nil {
		spec.Link = &shapegrid.LinkSpec{URL: s.Link.URL, Slide: s.Link.Slide}
	}
	return spec
}

// convertGridLayers converts a cell's layers; a layer's shape goes through
// convertShapeSpec, so it parses exactly as a cell shape does.
func convertGridLayers(in []jsonschema.LayerInput) []shapegrid.Layer {
	if len(in) == 0 {
		return nil
	}
	out := make([]shapegrid.Layer, len(in))
	for i, l := range in {
		out[i] = shapegrid.Layer{
			Frame: shapegrid.LayerFrame{X: l.Frame.X, Y: l.Frame.Y, W: l.Frame.W, H: l.Frame.H},
			Shape: convertShapeSpec(l.Shape),
			Name:  l.Name,
		}
		if l.Shape != nil {
			out[i].Icon = convertIconSpec(l.Shape.Icon)
		}
	}
	return out
}

// convertIconSpec converts an icon DTO (a cell's, a shape's or a layer
// shape's) into the icon the resolver and the writer work on; nil stays nil.
func convertIconSpec(in *IconInput) *shapegrid.IconSpec {
	if in == nil {
		return nil
	}
	return &shapegrid.IconSpec{
		Name:     in.Name,
		Path:     in.Path,
		SVGData:  in.SVGData,
		Alt:      in.Alt,
		Fill:     in.Fill,
		Position: in.Position,
		Scale:    in.Scale,
	}
}

// convertGridCell converts a single GridCellInput DTO into a shapegrid.Cell.
func convertGridCell(c *GridCellInput) shapegrid.Cell {
	cell := shapegrid.Cell{
		ColSpan:     c.ColSpan,
		RowSpan:     c.RowSpan,
		MaxHeight:   c.MaxHeight,
		BleedLeft:   c.BleedLeft,
		BleedTop:    c.BleedTop,
		InsetTop:    c.InsetTop,
		InsetBottom: c.InsetBottom,
		Fit:         shapegrid.FitMode(c.Fit),
		Group:       c.Group,
	}
	cell.Shape = convertShapeSpec(c.Shape)
	cell.Layers = convertGridLayers(c.Layers)
	if c.Table != nil {
		cell.TableSpec = c.Table.ToTableSpec()
	}
	cell.Icon = convertIconSpec(c.Icon)
	// Support icon nested inside shape (e.g. {"shape": {"fill": "accent1", "icon": {"name": "shield"}}})
	if c.Shape != nil && cell.Icon == nil {
		cell.Icon = convertIconSpec(c.Shape.Icon)
	}
	if c.Image != nil {
		imgSpec := &shapegrid.ImageSpec{
			FocalPoint: c.Image.FocalPoint,
			Path:       c.Image.Path,
			Alt:        c.Image.Alt,
			Geometry:   c.Image.Geometry,
			Fit:        c.Image.Fit,
		}
		if c.Image.Overlay != nil {
			imgSpec.Overlay = &shapegrid.OverlaySpec{
				Color: c.Image.Overlay.Color,
				Alpha: c.Image.Overlay.Alpha,
			}
		}
		if c.Image.Text != nil {
			imgSpec.Text = &shapegrid.ImageText{
				Content:       c.Image.Text.Content,
				Size:          c.Image.Text.Size,
				Bold:          c.Image.Text.Bold,
				Color:         c.Image.Text.Color,
				Align:         c.Image.Text.Align,
				VerticalAlign: c.Image.Text.VerticalAlign,
				Font:          c.Image.Text.Font,
			}
		}
		cell.Image = imgSpec
	}
	if c.Diagram != nil {
		cell.DiagramSpec = c.Diagram
	}
	if c.Composite != nil {
		comp := &shapegrid.CompositeSpec{
			SubDiagram: c.Composite.SubDiagram,
			Split:      shapegrid.CompositeSplit(c.Composite.Split),
			Ratio:      c.Composite.Ratio,
		}
		if c.Composite.Text != nil {
			comp.Text = &shapegrid.ShapeSpec{
				Geometry:    c.Composite.Text.Geometry,
				TypeScale:   c.Composite.Text.TypeScale,
				Fill:        c.Composite.Text.Fill,
				Line:        c.Composite.Text.Line,
				Text:        c.Composite.Text.Text,
				Rotation:    c.Composite.Text.Rotation,
				Adjustments: c.Composite.Text.Adjustments,
			}
		}
		cell.Composite = comp
	}
	if c.AccentBar != nil {
		cell.AccentBar = &shapegrid.AccentBarSpec{
			Position: c.AccentBar.Position,
			Color:    c.AccentBar.Color,
			Width:    c.AccentBar.Width,
		}
	}
	return cell
}

// collectDiagramCellFindings emits render-time fit findings for a resolved
// diagram cell: narrow-cell legibility and cell/SVG aspect mismatch/conflict.
// Legibility and conflict checks use the post-fit Bounds — the frame the diagram
// is sized into and placed at by generateDiagramCellInserts — so the findings
// reflect what is actually rendered (including any cell.fit adjustment). The
// aspect-mismatch check additionally receives the original (pre-fit) CellBounds
// so its evidence can distinguish an authoring mistake from a fit-driven render
// mismatch.
func collectDiagramCellFindings(cell shapegrid.ResolvedCell, slideIdx int, slideWidths ...int64) []patterns.FitFinding {
	path := slidepath.GridCellField(slideIdx, cell.RowIdx, cell.ColIdx, "diagram")
	var findings []patterns.FitFinding
	if f := generator.CheckDiagramInNarrowBoundsFinding(cell.DiagramSpec, cell.Bounds.CX, path, slideWidths...); f != nil {
		findings = append(findings, *f)
	}
	cellBox := types.BoundingBox{Width: cell.CellBounds.CX, Height: cell.CellBounds.CY}
	renderBox := types.BoundingBox{Width: cell.Bounds.CX, Height: cell.Bounds.CY}
	if f := generator.CheckDiagramAspectMismatchFinding(cell.DiagramSpec, cellBox, renderBox, path); f != nil {
		findings = append(findings, *f)
	}
	return findings
}

// generateTableCell renders a grid table cell. A cell too short for its table
// drops trailing rows; that is source loss, reported (and refused) like a
// placeholder table's. It used to be discarded here, so a mixed-region slide
// shipped "…and 2 more rows" with ok:true (go-slide-creator-fn2ka).
//
// themeColors are the template's theme colours: the highlight column is a
// tint of the template's primary fill, as in a placeholder table
// (go-slide-creator-290o9).
func generateTableCell(cell shapegrid.ResolvedCell, slideIdx int, themeColors []types.ThemeColor, resolvers ...generator.TableStyleResolver) ([]byte, []patterns.FitFinding, error) {
	if len(themeColors) > 0 && cell.TableSpec.Style.HighlightColumn > 0 {
		themed := *cell.TableSpec
		themed.Style.HighlightAccent = patterns.PrimaryFill(themeColors)
		cell.TableSpec = &themed
	}
	cfg := generator.TableRenderConfig{
		Bounds: types.BoundingBox{
			X:      cell.Bounds.X,
			Y:      cell.Bounds.Y,
			Width:  cell.Bounds.CX,
			Height: cell.Bounds.CY,
		},
		Style:            cell.TableSpec.Style,
		ColumnAlignments: cell.TableSpec.ColumnAlignments,
	}
	if len(resolvers) > 0 {
		cfg.StyleResolver = resolvers[0]
	}
	if len(themeColors) > 0 {
		cfg.Theme = &types.ThemeInfo{Colors: themeColors}
	}
	tblResult, err := generator.GenerateTableXML(cell.TableSpec, cfg)
	if err != nil {
		return nil, nil, fmt.Errorf("table in grid: %w", err)
	}
	var findings []patterns.FitFinding
	for _, f := range tblResult.Findings {
		if f.Code == patterns.ErrCodeTableRowsTruncated {
			f.Path = slidepath.GridCellField(slideIdx, cell.RowIdx, cell.ColIdx, "table")
			findings = append(findings, f)
		}
	}
	return []byte(tblResult.XML), findings, nil
}

// gridTableSourceLoss refuses a slide whose grid table cell dropped rows. The
// generator refuses a placeholder table's dropped rows before publishing; a
// grid table is written here, outside that gate, so reporting the finding
// alone let generation succeed with rows missing (go-slide-creator-fn2ka).
// The error wraps the finding, so callers classify it as a source-preserving
// refusal (generationRefusal) and --partial drops just this slide.
func gridTableSourceLoss(findings []patterns.FitFinding) error {
	for _, f := range findings {
		if f.Code == patterns.ErrCodeTableRowsTruncated {
			loss := f.ValidationError
			return fmt.Errorf("generation refused: generated source loss: %w", &loss)
		}
	}
	return nil
}

// gridCellOutput is what one resolved cell contributes to the slide.
type gridCellOutput struct {
	shapes   [][]byte
	fields   []string // the authored field behind each of shapes
	icons    []generator.IconInsert
	images   []generator.ImageInsert
	warnings []string
	findings []patterns.FitFinding
}

// generateGridCell writes one resolved cell. A sub-grid placeholder writes
// nothing here (its caller resolves the nested grid in the cell's bounds), and
// with diagCtx.ShapesOnly neither does an icon or a diagram that renders to an
// image: both are pictures, inserted beside the shape list.
func generateGridCell(cell shapegrid.ResolvedCell, alloc *pptx.ShapeIDAllocator, diagCtx *GridDiagramContext, slideIdx int) (gridCellOutput, error) {
	var out gridCellOutput
	switch cell.Kind {
	case shapegrid.CellKindShape:
		s, icons, err := generateShapeCellXML(cell, diagCtx.shapesOnly(), overlayThemeColors(diagCtx), overlayColorMap(diagCtx))
		if err != nil {
			return out, err
		}
		// A layer's shape is addressed under its cell: layers/<i>/shape/text.
		out.shapes, out.fields, out.icons = s, []string{strings.TrimPrefix(cell.PathSuffix()+"/shape/text", "/")}, icons
	case shapegrid.CellKindTable:
		var resolver generator.TableStyleResolver
		if diagCtx != nil {
			resolver = diagCtx.TableStyleResolver
		}
		xml, findings, err := generateTableCell(cell, slideIdx, overlayThemeColors(diagCtx), resolver)
		if err != nil {
			return out, err
		}
		out.shapes, out.fields, out.findings = [][]byte{xml}, []string{"table"}, findings
	case shapegrid.CellKindIcon:
		if diagCtx.shapesOnly() {
			return out, nil
		}
		svgData, err := resolveIconSVGThemed(cell.IconSpec, overlayThemeColors(diagCtx), overlayColorMap(diagCtx))
		if err != nil {
			return out, fmt.Errorf("icon in grid: %w", err)
		}
		out.icons = []generator.IconInsert{{
			SVGData:  svgData,
			Alt:      iconAltText(cell.IconSpec),
			OffsetX:  cell.Bounds.X,
			OffsetY:  cell.Bounds.Y,
			ExtentCX: cell.Bounds.CX,
			ExtentCY: cell.Bounds.CY,
		}}
	case shapegrid.CellKindDiagram:
		// Only a native-shape diagram adds to the shape list.
		if diagCtx.shapesOnly() && !generator.IsGridNativeDiagram(cell.DiagramSpec) {
			return out, nil
		}
		s, icons, warnings, findings, err := generateDiagramCell(cell, alloc, diagCtx, slideIdx)
		if err != nil {
			return out, err
		}
		out.shapes, out.icons, out.warnings, out.findings = s, icons, warnings, findings
		for range s {
			out.fields = append(out.fields, "diagram")
		}
	case shapegrid.CellKindImage:
		s, imgs, err := generateImageCellXML(cell, alloc)
		if err != nil {
			return out, err
		}
		out.shapes, out.images = s, imgs
		if cell.ImageSpec.Overlay != nil {
			out.fields = append(out.fields, "image/overlay")
		}
		if cell.ImageSpec.Text != nil {
			out.fields = append(out.fields, "image/text")
		}
	case shapegrid.CellKindSubGrid:
		// Bounds-only placeholder; the parent resolver delegates nested
		// rendering to its caller, which uses cell.Bounds to recursively
		// resolve the sub-grid. Skip XML emission here.
	default:
		return out, fmt.Errorf("unsupported cell kind: %s", cell.Kind)
	}
	return out, nil
}

// generateGridOutput converts resolved grid cells into XML fragments and media inserts.
// slideIdx is the 0-based slide index used for constructing JSON paths in findings.
func generateGridOutput(result *shapegrid.ResolveResult, alloc *pptx.ShapeIDAllocator, diagCtx *GridDiagramContext, slideIdx int) (*ShapeGridResult, error) {
	var shapes [][]byte
	var origins []gridShapeOrigin // one per entry of shapes
	var iconInserts []generator.IconInsert
	var imageInserts []generator.ImageInsert
	var warnings []string
	var fitFindings []patterns.FitFinding

	// Row bands are the backdrop: behind the connectors and the cells.
	for _, band := range result.Bands {
		xml, err := shapegrid.GenerateAccentBarXML(&band)
		if err != nil {
			return nil, fmt.Errorf("row band id %d: %w", band.ID, err)
		}
		shapes = append(shapes, xml)
		origins = append(origins, gridShapeOrigin{accentBar: band.Spec})
	}

	// Connectors are emitted FIRST so they render BEHIND the cells they
	// connect; otherwise a horizontal arrow drawn between adjacent cells
	// shows through (and overlays) the cell fills and labels (e.g.
	// process-flow, timeline-horizontal).
	for _, conn := range result.Connectors {
		xml, err := generateConnectorXML(conn)
		if err != nil {
			return nil, fmt.Errorf("connector id %d: %w", conn.ID, err)
		}
		shapes = append(shapes, xml)
		origins = append(origins, gridShapeOrigin{connector: conn.Spec})
	}

	for i := 0; i < len(result.Cells); i++ {
		cell := result.Cells[i]
		c, err := generateGridCell(cell, alloc, diagCtx, slideIdx)
		if err != nil {
			return nil, err
		}

		if cell.Kind == shapegrid.CellKindImage && (len(c.shapes) > 0 || (i+1 < len(result.Cells) && isLayerOf(result.Cells[i+1], cell))) {
			for j := range c.images {
				c.images[j].BehindShapes = true
			}
		}

		// A grouped cell's layers belong to its group: they are written into
		// it after the cell's own shape, in order.
		groupBounds := cell.Bounds
		for cell.Group && i+1 < len(result.Cells) && isLayerOf(result.Cells[i+1], cell) {
			i++
			layer, err := generateGridCell(result.Cells[i], alloc, diagCtx, slideIdx)
			if err != nil {
				return nil, err
			}
			c.shapes = append(c.shapes, layer.shapes...)
			c.fields = append(c.fields, layer.fields...)
			c.icons = append(c.icons, layer.icons...)
			groupBounds = unionRectEMU(groupBounds, result.Cells[i].Bounds)
		}

		// Wrap in p:grpSp if group flag is set and there are XML fragments to wrap
		if cell.Group && len(c.shapes) > 0 {
			groupID := alloc.Alloc()
			grpXML, err := pptx.GenerateGroup(pptx.GroupOptions{
				ID:       groupID,
				Bounds:   groupBounds,
				Children: c.shapes,
			})
			if err != nil {
				return nil, fmt.Errorf("group for cell id %d: %w", cell.ID, err)
			}
			// The group is one entry; it stands for the cell's first shape.
			shapes = append(shapes, grpXML)
			origins = append(origins, gridShapeOrigin{row: cell.RowIdx, col: cell.ColIdx, field: c.fields[0], autofitCauses: cell.AutofitCauses(), autofitOriginalText: cell.AutofitOriginalText()})
		} else {
			shapes = append(shapes, c.shapes...)
			for _, field := range c.fields {
				origins = append(origins, gridShapeOrigin{row: cell.RowIdx, col: cell.ColIdx, field: field, autofitCauses: cell.AutofitCauses(), autofitOriginalText: cell.AutofitOriginalText()})
			}
		}
		iconInserts = append(iconInserts, c.icons...)
		imageInserts = append(imageInserts, c.images...)
		warnings = append(warnings, c.warnings...)
		fitFindings = append(fitFindings, c.findings...)
	}

	// Generate XML for accent bars
	for _, bar := range result.AccentBars {
		xml, err := shapegrid.GenerateAccentBarXML(&bar)
		if err != nil {
			return nil, fmt.Errorf("accent bar id %d: %w", bar.ID, err)
		}
		shapes = append(shapes, xml)
		origins = append(origins, gridShapeOrigin{accentBar: bar.Spec})
	}

	return &ShapeGridResult{
		Shapes:       shapes,
		shapeOrigins: origins,
		Cells:        result.Cells,
		IconInserts:  iconInserts,
		ImageInserts: imageInserts,
		RowOverflows: result.RowOverflows,
		Warnings:     warnings,
		FitFindings:  fitFindings,
	}, nil
}

// isLayerOf reports whether c is a layer stacked in the cell host resolved
// from (host is the cell's own entry, or its first layer when it has none).
func isLayerOf(c, host shapegrid.ResolvedCell) bool {
	return c.Layer && c.RowIdx == host.RowIdx && c.ColIdx == host.ColIdx
}

// unionRectEMU is the smallest rectangle that holds a and b.
func unionRectEMU(a, b pptx.RectEmu) pptx.RectEmu {
	x0, y0 := min(a.X, b.X), min(a.Y, b.Y)
	x1, y1 := max(a.X+a.CX, b.X+b.CX), max(a.Y+a.CY, b.Y+b.CY)
	return pptx.RectEmu{X: x0, Y: y0, CX: x1 - x0, CY: y1 - y0}
}

// generateShapeCellXML produces XML and icon inserts for a shape cell.
// shapeOnly leaves the cell's icon unresolved: it is a picture placed beside
// the shape, and the shape's XML does not depend on it.
func generateShapeCellXML(cell shapegrid.ResolvedCell, shapeOnly bool, themeColors []types.ThemeColor, clrMap map[string]string) ([][]byte, []generator.IconInsert, error) {
	xml, err := shapegrid.GenerateCellShapeXML(cell)
	if err != nil {
		return nil, nil, fmt.Errorf("shape id %d: %w", cell.ID, err)
	}
	shapes := [][]byte{xml}
	var icons []generator.IconInsert
	if cell.IconSpec != nil && !shapeOnly {
		svgData, err := resolveIconSVGThemed(cell.IconSpec, themeColors, clrMap)
		if err != nil {
			return nil, nil, fmt.Errorf("icon overlay on shape id %d: %w", cell.ID, err)
		}
		ib := cell.IconBounds
		if ib.CX == 0 && ib.CY == 0 {
			ib = cell.Bounds
		}
		icons = append(icons, generator.IconInsert{
			SVGData:  svgData,
			Alt:      iconAltText(cell.IconSpec),
			OffsetX:  ib.X,
			OffsetY:  ib.Y,
			ExtentCX: ib.CX,
			ExtentCY: ib.CY,
		})
	}
	return shapes, icons, nil
}

// iconAltText returns alt text for an icon. Prefers the explicit Alt field,
// falling back to a value derived from Name or Path.
func iconAltText(spec *shapegrid.IconSpec) string {
	if spec == nil {
		return ""
	}
	if spec.Alt != "" {
		return spec.Alt
	}
	if spec.Name != "" {
		return spec.Name + " icon"
	}
	if spec.Path != "" {
		return filepath.Base(spec.Path) + " icon"
	}
	return "icon"
}

// generateImageCellXML produces XML overlays/text and image inserts for an image cell.
func generateImageCellXML(cell shapegrid.ResolvedCell, alloc *pptx.ShapeIDAllocator) ([][]byte, []generator.ImageInsert, error) {
	imgs := []generator.ImageInsert{{
		FocalPoint: cell.ImageSpec.FocalPoint,
		Path:       cell.ImageSpec.Path,
		Alt:        cell.ImageSpec.Alt,
		Geometry:   cell.ImageSpec.Geometry,
		Fit:        cell.ImageSpec.Fit,
		OffsetX:    cell.Bounds.X,
		OffsetY:    cell.Bounds.Y,
		ExtentCX:   cell.Bounds.CX,
		ExtentCY:   cell.Bounds.CY,
	}}
	var shapes [][]byte
	if cell.ImageSpec.Overlay != nil {
		overlayID := alloc.Alloc()
		overlayXML, err := shapegrid.GenerateImageOverlayXML(cell.ImageSpec.Overlay, overlayID, cell.Bounds)
		if err != nil {
			return nil, nil, fmt.Errorf("image overlay id %d: %w", overlayID, err)
		}
		shapes = append(shapes, overlayXML)
	}
	if cell.ImageSpec.Text != nil {
		textID := alloc.Alloc()
		textXML, err := shapegrid.GenerateImageTextXML(cell.ImageSpec.Text, textID, cell.Bounds)
		if err != nil {
			return nil, nil, fmt.Errorf("image text id %d: %w", textID, err)
		}
		shapes = append(shapes, textXML)
	}
	return shapes, imgs, nil
}

// cloneDiagramSpecForCell returns a shallow clone of spec with an independent
// Style so callers can mutate render-time fields (Style.ThemeColors,
// Style.DataPalette, Width, Height) without altering the caller's struct.
// Data/Warnings slices are shared by reference because they are read-only
// inside the cell rendering path.
func cloneDiagramSpecForCell(spec *types.DiagramSpec) *types.DiagramSpec {
	specCopy := *spec
	if spec.Style != nil {
		styleCopy := *spec.Style
		specCopy.Style = &styleCopy
	} else {
		specCopy.Style = &types.DiagramStyle{}
	}
	return &specCopy
}

// generateDiagramCellInserts renders a diagram cell via svggen and returns IconInserts
// for native SVG embedding with a frame-sized PNG fallback for SVG-unaware viewers.
//
// diagCtx provides template theme colors and data palette so grid-cell diagrams
// inherit the same color scheme as placeholder-based diagrams.
func generateDiagramCellInserts(cell shapegrid.ResolvedCell, diagCtx *GridDiagramContext) ([]generator.IconInsert, []string, []svggen.Finding, error) {
	// Clone the caller's DiagramSpec before injecting theme/palette state or
	// defaulting Width/Height. An agent reusing the same DiagramSpec across
	// cells, slides, or retries must observe byte-identical input on every
	// call; persisting injected state between calls is hidden, surprising
	// behavior at the MCP boundary (go-slide-creator-zg8q.7).
	diagramSpec := cloneDiagramSpecForCell(cell.DiagramSpec)

	// Inject theme colors if diagram doesn't have explicit Colors set,
	// mirroring the placeholder-based diagram path in processDiagramContent.
	var themeColors []types.ThemeColor
	if diagCtx != nil {
		themeColors = diagCtx.ThemeColors
		if len(diagramSpec.Style.Colors) == 0 && len(diagCtx.ThemeColors) > 0 {
			diagramSpec.Style.ThemeColors = diagCtx.ThemeColors
		}
		if len(diagramSpec.Style.Colors) == 0 && len(diagCtx.DataPalette) > 0 {
			diagramSpec.Style.DataPalette = diagCtx.DataPalette
		}
		// Inject the template body font when the diagram doesn't set one
		// explicitly, so grid-cell diagrams render with the template's
		// typography. An explicit style.font_family always wins.
		if diagramSpec.Style.FontFamily == "" && diagCtx.FontFamily != "" {
			diagramSpec.Style.FontFamily = diagCtx.FontFamily
		}
	}

	// Resolve the effective render dimensions once via the shared resolver so the
	// rendered SVG matches the post-fit cell aspect and the aspect/fit findings
	// (which resolve the same way against the same Bounds) agree with what is
	// drawn. Without this, grid-cell diagrams default to 800x600 and silently
	// letterbox inside non-4:3 cells. Explicit dims are preserved verbatim; a
	// single author-set dimension keeps that axis and derives the other from the
	// cell aspect. The placeholder path uses the same resolver (see media.go).
	cellBox := types.BoundingBox{
		X:      cell.Bounds.X,
		Y:      cell.Bounds.Y,
		Width:  cell.Bounds.CX,
		Height: cell.Bounds.CY,
	}
	diagramSpec.Width, diagramSpec.Height, _ = generator.ResolveDiagramRenderDimensions(diagramSpec, cellBox)

	// Locate the failure by the cell's row/column — what the author wrote —
	// rather than by cell.ID, which is an internal shape-allocator number
	// ("grid cell 204") that means nothing to the caller (go-slide-creator-rrjj).
	cellLocation := fmt.Sprintf("diagram in grid row %d, column %d", cell.RowIdx+1, cell.ColIdx+1)

	mode := tokens.ViewingModePresentation
	if diagCtx != nil {
		mode = tokens.ParseViewingMode(string(diagCtx.ViewingMode))
	}
	result, err := generator.RenderDiagramSpecInPlacement(diagramSpec, themeColors, generator.DiagramPlacement{
		WidthPt:       float64(cell.Bounds.CX) / float64(types.EMUPerPoint),
		HeightPt:      float64(cell.Bounds.CY) / float64(types.EMUPerPoint),
		MinReadablePt: float64(tokens.MinReadableHPt(mode, tokens.TextRoleBody)) / 100,
		ViewingMode:   mode,
	})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("%s: %w", cellLocation, err)
	}
	if len(result.SVG) == 0 {
		return nil, nil, nil, fmt.Errorf("%s: renderer returned empty SVG", cellLocation)
	}
	if diagCtx != nil {
		result.SVG = generator.StripTemplateSystemFontFaces(result.SVG, diagCtx.FontFamily)
	}

	// Check for complex diagram in narrow cell
	var warnings []string
	if diagCtx != nil {
		location := fmt.Sprintf("grid cell %d", cell.ID)
		if w := generator.CheckDiagramInNarrowBounds(diagramSpec, cell.Bounds.CX, diagCtx.SlideNum, location, diagCtx.SlideWidthEMU); w != "" {
			warnings = append(warnings, w)
		}
	}

	return []generator.IconInsert{{
		SVGData:        result.SVG,
		FallbackSizePx: diagramFallbackSizePx(cell.Bounds.CX, cell.Bounds.CY),
		Diagram:        true,
		// An authored alt wins; the derived fallback describes the diagram's
		// contents rather than naming its type (go-slide-creator-6e8h).
		Alt:      generator.DiagramAltTextFor(diagramSpec),
		OffsetX:  cell.Bounds.X,
		OffsetY:  cell.Bounds.Y,
		ExtentCX: cell.Bounds.CX,
		ExtentCY: cell.Bounds.CY,
		// Honor the cell.Group flag for diagram cells: the singlepass
		// emitter wraps the resulting p:pic in a p:grpSp so PowerPoint
		// treats the diagram as a single selection target, matching the
		// behavior of grouped native shape cells (go-slide-creator-zg8q.10).
		Group: cell.Group,
	}}, warnings, result.Findings, nil
}

// generateDiagramCell renders one diagram cell. Native diagram types (SWOT,
// PESTEL, BMC, the panel family, ...) are OOXML shapes, not svggen pictures,
// so they are emitted as a shape group at the cell bounds through the same
// bounded adapter the placeholder path uses (go-slide-creator-ngbnf,
// go-slide-creator-3grgs); every other type is an svggen picture with its
// render-time fit findings.
func generateDiagramCell(cell shapegrid.ResolvedCell, alloc *pptx.ShapeIDAllocator, diagCtx *GridDiagramContext, slideIdx int) ([][]byte, []generator.IconInsert, []string, []patterns.FitFinding, error) {
	if generator.IsGridNativeDiagram(cell.DiagramSpec) {
		d, err := generateNativeDiagramCell(cell, alloc, diagCtx, slideIdx)
		if err != nil {
			return nil, nil, nil, nil, err
		}
		return [][]byte{[]byte(d.XML)}, d.Icons, d.Warnings, d.Findings, nil
	}
	icons, warnings, renderFindings, err := generateDiagramCellInserts(cell, diagCtx)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	width := int64(0)
	if diagCtx != nil {
		width = diagCtx.SlideWidthEMU
	}
	findings := collectDiagramCellFindings(cell, slideIdx, width)
	findings = append(findings, generator.SvggenFindingsToFit(renderFindings, cell.DiagramSpec.Type,
		slidepath.GridCellField(slideIdx, cell.RowIdx, cell.ColIdx, "diagram"))...)
	return nil, icons, warnings, findings, nil
}

// generateNativeDiagramCell renders a native-shape diagram as a group at the
// cell bounds, reserving its shape IDs from alloc so they cannot collide with
// the grid's other shapes. A cell too small for the diagram's text is refused
// with the DIAGRAM_REGION_TOO_SMALL message naming the size that would work.
func generateNativeDiagramCell(cell shapegrid.ResolvedCell, alloc *pptx.ShapeIDAllocator, diagCtx *GridDiagramContext, slideIdx int) (*generator.GridNativeDiagram, error) {
	region := generator.NativeDiagramRegion{
		Bounds:     types.BoundingBox{X: cell.Bounds.X, Y: cell.Bounds.Y, Width: cell.Bounds.CX, Height: cell.Bounds.CY},
		SlideIndex: slideIdx,
		Path:       slidepath.GridCellField(slideIdx, cell.RowIdx, cell.ColIdx, "diagram"),
	}
	if diagCtx != nil {
		region.ThemeColors = diagCtx.ThemeColors
		region.FontName = diagCtx.FontFamily
	}
	d, err := generator.GenerateGridNativeDiagram(cell.DiagramSpec, region, generator.DiagramAltTextFor(cell.DiagramSpec), alloc.AllocN)
	if err != nil {
		return nil, fmt.Errorf("diagram in grid row %d, column %d: %w", cell.RowIdx+1, cell.ColIdx+1, err)
	}
	if diagCtx != nil {
		for i, w := range d.Warnings {
			d.Warnings[i] = fmt.Sprintf("slide %d: %s", diagCtx.SlideNum, w)
		}
	}
	return d, nil
}

// diagramFallbackSizePx gives the raster fallback at least 150 pixels per
// displayed inch on its longer side. The generator caps the final raster at
// 2500px; normal slide-sized cells never approach that limit.
func diagramFallbackSizePx(widthEMU, heightEMU int64) int {
	const emuPerInch int64 = 914400
	const targetDPI int64 = 150
	longer := max(widthEMU, heightEMU)
	if longer <= 0 {
		return 128 // still use the text-capable diagram renderer
	}
	if longer >= 2500*emuPerInch/targetDPI {
		return 2500
	}
	return int((longer*targetDPI + emuPerInch - 1) / emuPerInch)
}

// resolveColumnsDTO parses the JSON columns field and returns percentage widths.
func resolveColumnsDTO(raw json.RawMessage, rows []GridRowInput) ([]float64, error) {
	if len(raw) == 0 {
		// Infer from max cell count across rows
		maxCols := 0
		for _, row := range rows {
			if len(row.Cells) > maxCols {
				maxCols = len(row.Cells)
			}
		}
		if maxCols == 0 {
			return nil, fmt.Errorf("shape_grid: no cells defined; add cells with a \"shape\", \"table\", \"icon\", \"image\", \"diagram\", or \"composite\" key to at least one row")
		}
		return shapegrid.ResolveColumns(nil, []int{maxCols})
	}

	// Try number (equal columns)
	var n float64
	if err := json.Unmarshal(raw, &n); err == nil {
		// Range-check BEFORE int(): int(1e308) saturates to MaxInt64 and the
		// equal split then panics in makeslice (go-slide-creator-4kq5m).
		count, err := shapegrid.ColumnCount(n)
		if err != nil {
			return nil, err
		}
		return shapegrid.ResolveColumns(count, nil)
	}

	// Try array of percentages
	var arr []float64
	if err := json.Unmarshal(raw, &arr); err != nil {
		return nil, fmt.Errorf("shape_grid: columns must be a number (e.g. 3) or array of percentages (e.g. [30, 40, 30]): %w", err)
	}
	return shapegrid.ResolveColumns(arr, nil)
}

// imageAssetExtensions lists allowed extensions for image_value, GridImageInput,
// and slide background.image fields. Compared case-insensitively against the
// file extension (including the leading dot).
var imageAssetExtensions = map[string]bool{
	".png":  true,
	".jpg":  true,
	".jpeg": true,
	".gif":  true,
	".svg":  true,
	".bmp":  true,
	".tiff": true,
	".tif":  true,
	".webp": true,
}

// resolveIconPaths resolves and validates icon.path fields across all slides.
// Relative paths are resolved against baseDir (the directory containing the JSON input file).
// Each path is cleaned, converted to absolute form, evaluated for symlinks, and validated
// against path traversal attacks.
//
// All failures are collected as structured diagnostics — one per offending icon —
// so callers can surface the full set in a single pass instead of stopping at
// the first error. On success the slice is empty (nil). Per-icon JSON Pointer
// paths (RFC 6901) and the input value are recorded so agents can locate and
// repair each broken icon.
//
// Prefer resolveLocalAssetPaths in new callers — it walks all local-asset
// surfaces (icon, image, background) in one pass.
func resolveIconPaths(slides []SlideInput, baseDir string, allowList ...string) []diagnostics.Diagnostic {
	var findings []diagnostics.Diagnostic
	for i := range slides {
		if slides[i].ShapeGrid == nil {
			continue
		}
		findings = append(findings, resolveGridIconPaths(slides[i].ShapeGrid, slidepath.ShapeGrid(i), baseDir, i, allowList...)...)
	}
	return findings
}

// resolveGridIconPaths resolves the icons of grid's cells (the cell's, its
// shape's and its layer shapes') and, recursively, of every nested cell grid
// under the JSON pointer prefix.
func resolveGridIconPaths(grid *ShapeGridInput, prefix, baseDir string, slideIdx int, allowList ...string) []diagnostics.Diagnostic {
	var findings []diagnostics.Diagnostic
	for j := range grid.Rows {
		for k, cell := range grid.Rows[j].Cells {
			if cell == nil {
				continue
			}
			cellPath := fmt.Sprintf("%s/rows/%d/cells/%d", prefix, j, k)
			for _, ref := range gridCellIcons(cell) {
				findings = append(findings, resolveIconInputPath(ref.icon, baseDir, slideIdx, cellPath+"/"+ref.field, allowList...)...)
			}
			if cell.Grid != nil {
				findings = append(findings, resolveGridIconPaths(cell.Grid, cellPath+"/grid", baseDir, slideIdx, allowList...)...)
			}
		}
	}
	return findings
}

// gridCellIcon is one icon a grid cell carries and the JSON field it sits in,
// relative to the cell ("icon", "shape/icon", "layers/<i>/shape/icon").
type gridCellIcon struct {
	icon  *IconInput
	field string
}

// gridCellIcons lists every icon of a cell: its own, its shape's overlay and
// the overlay of each layer shape. Every walker that reads or rewrites icon
// sources (paths, URLs, alt text) goes through it, so a layer's icon is
// treated exactly as a cell's.
func gridCellIcons(cell *GridCellInput) []gridCellIcon {
	if cell == nil {
		return nil
	}
	var out []gridCellIcon
	if cell.Icon != nil {
		out = append(out, gridCellIcon{cell.Icon, "icon"})
	}
	if cell.Shape != nil && cell.Shape.Icon != nil {
		out = append(out, gridCellIcon{cell.Shape.Icon, "shape/icon"})
	}
	for i := range cell.Layers {
		if s := cell.Layers[i].Shape; s != nil && s.Icon != nil {
			out = append(out, gridCellIcon{s.Icon, fmt.Sprintf("layers/%d/shape/icon", i)})
		}
	}
	return out
}

// resolveLocalAssetPaths walks every slide and rewrites all relative
// local-asset paths to absolute, symlink-evaluated form. This covers:
//
//   - icon.path on shape_grid cells (cell.Icon, cell.Shape.Icon) — same
//     semantics as resolveIconPaths.
//   - image_value.path on content items (slide.content[].image_value.path).
//   - GridImageInput.path on shape_grid cells (cell.Image.Path).
//   - slide.background.image on the slide-level Background.
//
// Failures are collected as structured diagnostics — one per offending field —
// so callers see every broken asset in one pass instead of bailing on the
// first error. Each diagnostic carries an "asset_kind" detail
// ("icon" / "image" / "background") plus the offending input value and a
// JSON Pointer path, so agents can locate and repair each asset
// independently.
//
// URL-only and inline-svg fields are skipped — they are resolved elsewhere
// (resolveURLs for URLs; inline svg_data needs no resolution).
//
// panelFamilyDiagramTypes are the diagram types rendered by the native panel
// path that accept a per-panel icon.
var panelFamilyDiagramTypes = map[string]bool{
	"panel_layout": true,
	"icon_columns": true,
	"icon_rows":    true,
	"stat_cards":   true,
}

// resolvePanelDiagramIcons resolves file-path icons inside panel-family diagram
// content into inline svg_data (read from disk and recolored) so the generator
// embeds them as native SVG, exactly as shape_grid icon paths are handled.
// Bundled-name, inline-svg, data-URI, and URL icons are left untouched for the
// generator's resolver. Path resolution and traversal-safety reuse
// resolveIconInputPath; the read + fill reuse resolveIconSVG.
func resolvePanelDiagramIcons(slide *SlideInput, baseDir string, slideIdx int, allowList ...string) []diagnostics.Diagnostic {
	var findings []diagnostics.Diagnostic
	for j := range slide.Content {
		c := &slide.Content[j]
		if c.Type != "diagram" || c.DiagramValue == nil || !panelFamilyDiagramTypes[c.DiagramValue.Type] {
			continue
		}
		panels, ok := c.DiagramValue.Data["panels"].([]any)
		if !ok {
			continue
		}
		jsonPath := slidepath.ContentField(slideIdx, j, "diagram_value/data/panels")
		for k := range panels {
			m, ok := panels[k].(map[string]any)
			if !ok {
				continue
			}
			raw, ok := m["icon"]
			if !ok {
				continue
			}
			icon := panelIconToInput(raw)
			if icon == nil || icon.Path == "" {
				continue // only file-path icons need cmd-side resolution
			}
			if diags := resolveIconInputPath(icon, baseDir, slideIdx, jsonPath, allowList...); len(diags) > 0 {
				findings = append(findings, diags...)
				if anyDiagnosticError(diags) {
					continue
				}
			}
			svg, err := resolveIconSVG(&shapegrid.IconSpec{Path: icon.Path, Fill: icon.Fill})
			if err != nil {
				findings = append(findings, diagnostics.Diagnostic{
					Code:     diagnostics.CodeIconPath,
					Message:  fmt.Sprintf("panel icon path %q: %v", icon.Path, err),
					Path:     jsonPath,
					Severity: diagnostics.SeverityError,
					Details:  map[string]any{"slide_index": slideIdx, "asset_kind": "icon"},
				})
				continue
			}
			// Replace the path icon with pre-resolved, pre-recolored inline SVG.
			m["icon"] = map[string]any{"svg_data": string(svg), "alt": icon.Alt}
		}
	}
	return findings
}

// panelIconToInput converts a panel "icon" field (string shorthand or object)
// into an *IconInput. A bare string is treated as a .svg file path only when it
// carries a .svg extension; bundled names, inline SVG, URLs, and data URIs leave
// Path empty so they fall through to the generator's resolver.
func panelIconToInput(raw any) *IconInput {
	switch v := raw.(type) {
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil
		}
		ii := &IconInput{}
		lower := strings.ToLower(s)
		switch {
		case strings.HasPrefix(lower, "<svg"), strings.HasPrefix(lower, "http://"),
			strings.HasPrefix(lower, "https://"), strings.HasPrefix(lower, "data:"):
			// inline / url / data URI — handled elsewhere.
		case strings.HasSuffix(lower, ".svg"):
			ii.Path = s
		default:
			ii.Name = s
		}
		return ii
	case map[string]any:
		ii := &IconInput{}
		if s, ok := v["name"].(string); ok {
			ii.Name = s
		}
		if s, ok := v["path"].(string); ok {
			ii.Path = s
		}
		if s, ok := v["url"].(string); ok {
			ii.URL = s
		}
		if s, ok := v["svg_data"].(string); ok {
			ii.SVGData = s
		}
		if s, ok := v["fill"].(string); ok {
			ii.Fill = s
		}
		if s, ok := v["alt"].(string); ok {
			ii.Alt = s
		}
		return ii
	default:
		return nil
	}
}

// anyDiagnosticError reports whether any diagnostic has error severity.
func anyDiagnosticError(diags []diagnostics.Diagnostic) bool {
	for i := range diags {
		if diags[i].Severity == diagnostics.SeverityError {
			return true
		}
	}
	return false
}

func resolveLocalAssetPaths(slides []SlideInput, baseDir string, allowList ...string) []diagnostics.Diagnostic {
	var findings []diagnostics.Diagnostic
	// Reuse the existing icon walker so its tests stay authoritative.
	findings = append(findings, resolveIconPaths(slides, baseDir, allowList...)...)
	for i := range slides {
		findings = append(findings, resolveSlideAssets(&slides[i], baseDir, i, allowList...)...)
	}
	findings = append(findings, resolvePatternImagePaths(slides, baseDir)...)
	return findings
}

// resolveSlideAssets resolves background, content image_value, and shape-grid
// image cell paths for one slide. Extracted from resolveLocalAssetPaths to
// keep that function's cognitive complexity under the linter ceiling.
func resolveSlideAssets(slide *SlideInput, baseDir string, slideIdx int, allowList ...string) []diagnostics.Diagnostic {
	var findings []diagnostics.Diagnostic
	if bg := slide.Background; bg != nil && bg.Image != "" {
		path := slidepath.SlideField(slideIdx, "background/image")
		findings = append(findings, applyLocalAssetPath(&bg.Image, baseDir,
			diagnostics.CodeBackgroundImagePath, "background", slideIdx, path)...)
	}
	for j := range slide.Content {
		c := &slide.Content[j]
		if c.Type != "image" || c.ImageValue == nil || c.ImageValue.Path == "" {
			continue
		}
		path := slidepath.ContentField(slideIdx, j, "image_value/path")
		findings = append(findings, applyImageAsset(&c.ImageValue.Path, &c.ImageValue.FocalPoint, baseDir,
			slideIdx, path)...)
	}
	findings = append(findings, resolveComposeAssetPaths(slide.Compose, slidepath.SlideField(slideIdx, "compose"), baseDir, slideIdx, allowList...)...)
	// Resolve file-path icons inside panel-family diagrams into inline svg_data so
	// the generator embeds them as native SVG (matching shape_grid icon handling).
	findings = append(findings, resolvePanelDiagramIcons(slide, baseDir, slideIdx, allowList...)...)
	if slide.ShapeGrid == nil {
		return findings
	}
	return append(findings, resolveGridImageAssets(slide.ShapeGrid, slidepath.ShapeGrid(slideIdx), baseDir, slideIdx)...)
}

// resolveGridImageAssets resolves the image cells of grid and, recursively,
// of every nested cell grid (cells[].grid) under the JSON pointer prefix.
// Nested grids used to be skipped, so a missing picture inside a sub-grid
// reached the generator unchecked (go-slide-creator-b7qqg.2).
func resolveGridImageAssets(grid *ShapeGridInput, prefix, baseDir string, slideIdx int) []diagnostics.Diagnostic {
	var findings []diagnostics.Diagnostic
	for j := range grid.Rows {
		for k := range grid.Rows[j].Cells {
			cell := grid.Rows[j].Cells[k]
			if cell == nil {
				continue
			}
			cellPath := fmt.Sprintf("%s/rows/%d/cells/%d", prefix, j, k)
			if cell.Image != nil && cell.Image.Path != "" {
				findings = append(findings, applyImageAsset(&cell.Image.Path, &cell.Image.FocalPoint, baseDir,
					slideIdx, cellPath+"/image/path")...)
			}
			if cell.Grid != nil {
				findings = append(findings, resolveGridImageAssets(cell.Grid, cellPath+"/grid", baseDir, slideIdx)...)
			}
		}
	}
	return findings
}

// applyLocalAssetPath wraps resolveLocalAssetPath plus the writeback rule:
// commit the resolved path whenever one is returned (which covers both the
// fully-clean case and the soft-cap warning case), and bubble any diagnostic
// the resolver produced. Centralizes the writeback so resolveSlideAssets
// stays linear.
func applyLocalAssetPath(dst *string, baseDir string, code diagnostics.Code, assetKind string, slideIdx int, jsonPath string) []diagnostics.Diagnostic {
	if imagepack.IsRef(*dst) { // "<pack>:<name>" (see image_pack_assets.go)
		return applyImagePackRef(dst, nil, code, assetKind, slideIdx, jsonPath)
	}
	resolved, diag := resolveLocalAssetPath(*dst, baseDir, imageAssetExtensions, code, assetKind, slideIdx, jsonPath)
	if resolved != "" {
		*dst = resolved
	}
	if diag != nil {
		return []diagnostics.Diagnostic{*diag}
	}
	return nil
}

// expandAssetPath expands a leading "~/" (or bare "~") to the user's home
// directory and expands "$VAR" / "${VAR}" references via the process
// environment. The leading-tilde rule mirrors POSIX shells: only "~" or "~/"
// is rewritten; embedded tildes are passed through unchanged. Environment
// expansion accepts the same syntax as os.Expand.
//
// When any referenced environment variable is unset, expansion is aborted and
// the variable name is returned in unsetVar — callers surface this as an
// ASSET_PATH_ENV_UNSET finding rather than letting an empty expansion silently
// produce a confusing "no such file" downstream. The returned path is the
// original rawPath when unsetVar is non-empty so error messages quote the
// agent's literal input.
func expandAssetPath(rawPath string) (string, string) {
	p := rawPath
	switch {
	case p == "~":
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			p = home
		}
	case strings.HasPrefix(p, "~/"):
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			p = filepath.Join(home, p[2:])
		}
	}
	var unsetVar string
	expanded := os.Expand(p, func(name string) string {
		// Only allow-listed variables expand: an arbitrary name would let a
		// caller (an MCP model, or prompt-injected deck content) read any
		// server env var back out of a path diagnostic. A non-allow-listed
		// name is reported exactly like an unset one.
		if !assetPathEnvAllowed(name) {
			if unsetVar == "" {
				unsetVar = name
			}
			return ""
		}
		v, ok := os.LookupEnv(name)
		if !ok && unsetVar == "" {
			unsetVar = name
		}
		return v
	})
	if unsetVar != "" {
		return rawPath, unsetVar
	}
	return expanded, ""
}

// assetPathEnvAllowed reports whether $name may be expanded inside an asset
// or template path: HOME, BRAND_ASSETS, and any JSON2PPTX_* variable.
func assetPathEnvAllowed(name string) bool {
	return name == "HOME" || name == "BRAND_ASSETS" || strings.HasPrefix(name, "JSON2PPTX_")
}

// pathErrReason renders a filesystem error without the (expanded, absolute)
// path it carries, so diagnostics quote only the caller's raw input and never
// echo env-var values or server directories.
func pathErrReason(err error) string {
	switch {
	case os.IsNotExist(err):
		return "no such file or directory"
	case os.IsPermission(err):
		return "permission denied"
	}
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return "cannot resolve path"
}

// prepareIconPath runs the per-icon path prep steps shared by all callers:
// a pre-clean traversal check (catches "../.." before filepath.Clean
// collapses it), tilde/$ENV expansion, unset-env-var detection, and a
// post-expansion traversal check. Returns the expanded path on success, or a
// single diagnostic naming the failure mode. Extracted from
// resolveIconInputPath to keep that function's cyclomatic complexity under
// the linter ceiling without inlining a Nolint pragma.
func prepareIconPath(rawPath string, slideIdx int, jsonPath string) (string, *diagnostics.Diagnostic) {
	if err := utils.ValidatePath(filepath.FromSlash(rawPath), nil); err != nil {
		return "", &diagnostics.Diagnostic{
			Code:     diagnostics.CodeIconPathTraversal,
			Message:  fmt.Sprintf("icon path %q: %v", rawPath, err),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"asset_kind":  "icon",
				"input_value": rawPath,
				"remediation": "use a path that does not escape the base directory",
			},
		}
	}
	expanded, unsetVar := expandAssetPath(rawPath)
	if unsetVar != "" {
		return "", &diagnostics.Diagnostic{
			Code:     diagnostics.CodeAssetPathEnvUnset,
			Message:  fmt.Sprintf("icon path %q references environment variable %q that is unset or not permitted (allowed: HOME, BRAND_ASSETS, JSON2PPTX_*)", rawPath, unsetVar),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index":  slideIdx,
				"asset_kind":   "icon",
				"input_value":  rawPath,
				"env_variable": unsetVar,
				"remediation":  fmt.Sprintf("export %s before invoking (only HOME, BRAND_ASSETS and JSON2PPTX_* expand), or supply a literal path", unsetVar),
			},
		}
	}
	if err := utils.ValidatePath(filepath.FromSlash(expanded), nil); err != nil {
		return "", &diagnostics.Diagnostic{
			Code:     diagnostics.CodeIconPathTraversal,
			Message:  fmt.Sprintf("icon path %q: %v (after environment expansion)", rawPath, err),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"asset_kind":  "icon",
				"input_value": rawPath,
				"remediation": "use a path that does not escape the base directory after expansion",
			},
		}
	}
	return expanded, nil
}

// resolveLocalAssetPath validates a single asset path field (image or
// background) and returns either the resolved absolute path or a single
// diagnostic describing the problem. The caller is responsible for writing
// the resolved value back to the input struct.
//
// Validation pipeline (mirrors resolveIconInputPath):
//  1. Extension allow-list (assetKindExtensions).
//  2. Tilde / $ENV expansion (expandAssetPath) — unset env vars yield
//     ASSET_PATH_ENV_UNSET; tilde with no home directory passes through
//     unchanged and fails normally at EvalSymlinks.
//  3. Relative-to-absolute resolution against baseDir.
//  4. filepath.EvalSymlinks (catches missing files and symlink loops).
//  5. utils.ValidatePath (catches ".." traversal).
//
// code is the diagnostic Code emitted on failure; assetKind is recorded in
// the Details map so callers can group / filter by kind without parsing
// codes.
func resolveLocalAssetPath(rawPath, baseDir string, allowedExts map[string]bool, code diagnostics.Code, assetKind string, slideIdx int, jsonPath string) (string, *diagnostics.Diagnostic) {
	// Extension allow-list check (case-insensitive). Run on the raw input so
	// the diagnostic quotes what the agent supplied; ~/foo.png and $VAR/foo.png
	// keep their .png extension across expansion.
	ext := strings.ToLower(filepath.Ext(rawPath))
	if !allowedExts[ext] {
		return "", &diagnostics.Diagnostic{
			Code:     code,
			Message:  fmt.Sprintf("%s path %q: unsupported extension %q", assetKind, rawPath, ext),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"asset_kind":  assetKind,
				"input_value": rawPath,
				"remediation": "use a supported file extension: " + joinSortedExts(allowedExts),
			},
		}
	}

	// Expand "~/..." and "$VAR" before joining baseDir so an agent-supplied
	// "~/assets/logo.png" or "$BRAND_ASSETS/logo.png" resolves against the home
	// directory or env-pointed root instead of being silently rooted under
	// baseDir. Unset env vars short-circuit with a structured finding.
	expanded, unsetVar := expandAssetPath(rawPath)
	if unsetVar != "" {
		return "", &diagnostics.Diagnostic{
			Code:     diagnostics.CodeAssetPathEnvUnset,
			Message:  fmt.Sprintf("%s path %q references environment variable %q that is unset or not permitted (allowed: HOME, BRAND_ASSETS, JSON2PPTX_*)", assetKind, rawPath, unsetVar),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index":  slideIdx,
				"asset_kind":   assetKind,
				"input_value":  rawPath,
				"env_variable": unsetVar,
				"remediation":  fmt.Sprintf("export %s before invoking (only HOME, BRAND_ASSETS and JSON2PPTX_* expand), or supply a literal path", unsetVar),
			},
		}
	}

	// Resolve relative paths against baseDir.
	p := filepath.FromSlash(expanded)
	if !filepath.IsAbs(p) {
		p = filepath.Join(baseDir, p)
	}
	p = filepath.Clean(p)

	// Evaluate symlinks for security (also catches missing files).
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", &diagnostics.Diagnostic{
			Code:     code,
			Message:  fmt.Sprintf("%s path %q: %s", assetKind, rawPath, pathErrReason(err)),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"asset_kind":  assetKind,
				"input_value": rawPath,
				"remediation": "verify the file exists relative to the JSON input directory (CLI) or base_dir (MCP)",
			},
		}
	}

	// Validate against path traversal.
	if err := utils.ValidatePath(resolved, nil); err != nil {
		return "", &diagnostics.Diagnostic{
			Code:     code,
			Message:  fmt.Sprintf("%s path %q: %v", assetKind, rawPath, err),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"asset_kind":  assetKind,
				"input_value": rawPath,
				"remediation": "use a path that does not escape the base directory",
			},
		}
	}

	// Enforce per-asset size caps. A hard-cap breach is fatal: the path stays
	// unresolved so the caller skips committing it. A soft-cap breach is
	// advisory: the resolved path is returned, but the warning diagnostic is
	// surfaced alongside so callers append it to the diagnostic stream.
	if diag := checkAssetSize(resolved, rawPath, assetKind, slideIdx, jsonPath); diag != nil {
		if diag.Severity == diagnostics.SeverityError {
			return "", diag
		}
		return resolved, diag
	}

	return resolved, nil
}

// joinSortedExts returns a stable, comma-separated string of allowed
// extensions for inclusion in diagnostic remediation messages. Sorting keeps
// the message deterministic across runs (Go map iteration order is random).
func joinSortedExts(exts map[string]bool) string {
	keys := make([]string, 0, len(exts))
	for k := range exts {
		keys = append(keys, k)
	}
	// Simple insertion sort — set is small (<10 entries) so this is cheap and
	// avoids pulling in sort just for the side effect.
	for i := 1; i < len(keys); i++ {
		for j := i; j > 0 && keys[j-1] > keys[j]; j-- {
			keys[j-1], keys[j] = keys[j], keys[j-1]
		}
	}
	return strings.Join(keys, ", ")
}

// checkIconSourceArity validates that exactly one of name/path/url/svg_data
// is set on an icon spec. Returns the conflict (>1 source) or missing-source
// diagnostic, or nil when exactly one source is set. Extracted from
// resolveIconInputPath to keep that function under the linter complexity
// ceiling.
func checkIconSourceArity(hasName, hasPath, hasURL, hasSVGData bool, slideIdx int, jsonPath string) *diagnostics.Diagnostic {
	var setFields []string
	if hasName {
		setFields = append(setFields, "name")
	}
	if hasPath {
		setFields = append(setFields, "path")
	}
	if hasURL {
		setFields = append(setFields, "url")
	}
	if hasSVGData {
		setFields = append(setFields, "svg_data")
	}
	if len(setFields) > 1 {
		quoted := make([]string, len(setFields))
		for i, f := range setFields {
			quoted[i] = "'" + f + "'"
		}
		conflicting := strings.Join(quoted, ", ")
		return &diagnostics.Diagnostic{
			Code:     diagnostics.CodeIconAmbiguous,
			Message:  fmt.Sprintf("icon has conflicting sources %s; exactly one of 'name', 'path', 'url', or 'svg_data' is allowed", conflicting),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index":        slideIdx,
				"conflicting_fields": setFields,
				"remediation":        fmt.Sprintf("keep one of %s and remove the others", conflicting),
			},
		}
	}
	if len(setFields) == 0 {
		example := "examples:\n" +
			`  { "name": "chart-pie" }                      // bundled icon` + "\n" +
			`  { "path": "icons/custom.svg" }               // local SVG file` + "\n" +
			`  { "url": "https://example.com/icon.svg" }    // remote SVG` + "\n" +
			`  { "svg_data": "<svg ...>...</svg>" }         // inline SVG`
		return &diagnostics.Diagnostic{
			Code:     diagnostics.CodeIconMissing,
			Message:  "icon must have one of 'name', 'path', 'url', or 'svg_data'\n" + example,
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"remediation": "set one of 'name' (bundled icon), 'path' (filesystem), 'url' (remote), or 'svg_data' (inline)",
				"example":     example,
			},
		}
	}
	return nil
}

// resolveIconInputPath validates and resolves a single IconInput's path field.
// Returns a slice of diagnostics describing any problems found. Returns nil on
// success (in which case icon.Path is rewritten to the resolved absolute form).
// URL-based icons are skipped here — they are resolved by resolveURLs.
// Inline svg_data is also skipped — no disk I/O needed.
//
// jsonPath is the RFC 6901 pointer to the icon node, used so callers can map
// each finding back to the exact JSON location.
// allowList, when non-empty, is the ALLOWED_IMAGE_PATHS restriction
// (imageAllowList): the resolved icon file must live under one of its roots,
// the same rule image_value / grid image / background paths obey.
func resolveIconInputPath(icon *IconInput, baseDir string, slideIdx int, jsonPath string, allowList ...string) []diagnostics.Diagnostic {
	hasName := icon.Name != ""
	hasPath := icon.Path != ""
	hasURL := icon.URL != ""
	hasSVGData := icon.SVGData != ""

	if diag := checkIconSourceArity(hasName, hasPath, hasURL, hasSVGData, slideIdx, jsonPath); diag != nil {
		return []diagnostics.Diagnostic{*diag}
	}

	var findings []diagnostics.Diagnostic
	if hasSVGData && icon.Fill != "" {
		findings = append(findings, diagnostics.Diagnostic{
			Code:     diagnostics.CodeIconFillIgnoredInline,
			Message:  fmt.Sprintf("icon 'fill' (%q) is ignored when 'svg_data' is set; pre-style the SVG or switch to 'name'/'path'", icon.Fill),
			Path:     jsonPath,
			Severity: diagnostics.SeverityWarning,
			Details: map[string]any{
				"slide_index": slideIdx,
				"input_value": icon.Fill,
				"remediation": "either pre-color the inline svg_data markup, or remove svg_data and use 'name'/'path' with 'fill'",
			},
		})
	}

	if hasSVGData {
		if extra, blocked := checkInlineSVGSize(icon.SVGData, slideIdx, jsonPath); extra != nil {
			findings = append(findings, *extra)
			if blocked {
				return findings
			}
		}
	}

	if hasName {
		// Validate the bundled name exists in the embedded icon registry.
		// Catches typos and missing "filled:" prefixes before generate so
		// agents don't burn a generate cycle on a fixable lookup.
		if !icons.Exists(icon.Name) {
			return append(findings, buildBundledIconNameFinding(icon.Name, slideIdx, jsonPath))
		}
		return findings
	}

	if !hasPath {
		return findings // URL or inline svg_data — no local path resolution needed
	}

	// Icons must be SVG — catches agents passing PNGs to icon.path before
	// disk I/O so the failure is deterministic and the remediation obvious.
	if ext := strings.ToLower(filepath.Ext(icon.Path)); ext != ".svg" {
		return []diagnostics.Diagnostic{{
			Code:     diagnostics.CodeIconPathExtInvalid,
			Message:  fmt.Sprintf("icon path %q: unsupported extension %q (icons must be .svg)", icon.Path, ext),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"asset_kind":  "icon",
				"input_value": icon.Path,
				"remediation": "use a .svg file; for raster images use image_value or shape_grid image cells instead",
			},
		}}
	}

	// Pre-clean traversal check, "~/..." / "$VAR" expansion, unset-env-var
	// rejection, and post-expansion traversal check are bundled in
	// prepareIconPath so this function stays under the gocyclo ceiling.
	expanded, prepDiag := prepareIconPath(icon.Path, slideIdx, jsonPath)
	if prepDiag != nil {
		return []diagnostics.Diagnostic{*prepDiag}
	}

	// Resolve relative path against baseDir
	p := filepath.FromSlash(expanded)
	wasRelative := !filepath.IsAbs(p)
	if wasRelative {
		p = filepath.Join(baseDir, p)
	}
	p = filepath.Clean(p)

	// Evaluate symlinks for security
	resolved, err := filepath.EvalSymlinks(p)
	if err != nil {
		code := diagnostics.CodeIconPath
		remediation := "verify the file exists; switch to a bundled icon via 'name' or supply 'svg_data'"
		if os.IsNotExist(err) {
			code = diagnostics.CodeIconNotFound
		}
		return []diagnostics.Diagnostic{{
			Code:     code,
			Message:  fmt.Sprintf("icon path %q: %s", icon.Path, pathErrReason(err)),
			Path:     jsonPath,
			Severity: diagnostics.SeverityError,
			Details: map[string]any{
				"slide_index": slideIdx,
				"asset_kind":  "icon",
				"input_value": icon.Path,
				"remediation": remediation,
			},
		}}
	}

	// Symlink escape: when the input was relative, the resolved path must stay
	// inside the absolute baseDir. A symlink that points outside baseDir lets
	// an agent read or attach arbitrary files via a relative-looking path.
	//
	// Both sides need symlink resolution before comparison. On macOS, /var is
	// itself a symlink to /private/var, so a baseDir under /var would otherwise
	// falsely flag every legitimate file beneath it.
	if wasRelative && baseDir != "" {
		absBase, absErr := filepath.Abs(filepath.Clean(baseDir))
		if absErr == nil {
			// EvalSymlinks may fail if baseDir doesn't exist; fall back to the
			// abs form so we still get a sensible comparison.
			realBase, realErr := filepath.EvalSymlinks(absBase)
			if realErr != nil {
				realBase = absBase
			}
			rel, relErr := filepath.Rel(realBase, resolved)
			if relErr != nil || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || rel == ".." {
				return []diagnostics.Diagnostic{{
					Code:     diagnostics.CodeIconPathSymlinkEscape,
					Message:  fmt.Sprintf("icon path %q: resolves outside base directory via symlink", icon.Path),
					Path:     jsonPath,
					Severity: diagnostics.SeverityError,
					Details: map[string]any{
						"slide_index":   slideIdx,
						"asset_kind":    "icon",
						"input_value":   icon.Path,
						"resolved_path": resolved,
						"remediation":   "supply an absolute path explicitly or remove the symlink chain that escapes the base directory",
					},
				}}
			}
		}
	}

	// ALLOWED_IMAGE_PATHS: when a restriction is configured, the resolved
	// icon file must sit under an allowed root, exactly like image paths.
	if len(allowList) > 0 {
		if err := utils.ValidatePath(resolved, allowList); err != nil {
			return []diagnostics.Diagnostic{{
				Code:     diagnostics.CodeIconPath,
				Message:  fmt.Sprintf("icon path %q: %v", icon.Path, err),
				Path:     jsonPath,
				Severity: diagnostics.SeverityError,
				Details: map[string]any{
					"slide_index": slideIdx,
					"asset_kind":  "icon",
					"input_value": icon.Path,
					"remediation": "place the icon under a directory listed in ALLOWED_IMAGE_PATHS, or use a bundled icon via 'name' or inline 'svg_data'",
				},
			}}
		}
	}

	// Update the path to the resolved absolute path
	icon.Path = resolved

	// Enforce per-asset size caps. A hard-cap breach is fatal — return the
	// finding without committing the resolved path? The path is already
	// committed above for symmetry with the existing nil-return contract,
	// but a downstream caller using iconFindingsToError will still treat the
	// error-severity finding as blocking. A soft-cap breach is advisory and
	// passes through as a warning so generation proceeds.
	if diag := checkAssetSize(resolved, icon.Path, "icon", slideIdx, jsonPath); diag != nil {
		return append(findings, *diag)
	}
	return findings
}

// buildBundledIconNameFinding constructs an ICON_BUNDLED_NAME_UNKNOWN
// diagnostic for an icon.name that does not resolve in the bundled registry.
// It includes Levenshtein-based suggestions (and a cross-set "did you mean
// filled:X?" hint) so agents can repair the name without a separate
// list_icons round-trip.
func buildBundledIconNameFinding(name string, slideIdx int, jsonPath string) diagnostics.Diagnostic {
	suggestions := icons.Suggest(name, 3)
	details := map[string]any{
		"slide_index": slideIdx,
		"input_value": name,
		"remediation": "use a bundled icon name (call list_icons to discover available names and their qualified set:name form), or supply 'path', 'url', or 'svg_data' instead",
	}
	if len(suggestions) > 0 {
		details["suggestions"] = suggestions
	}
	msg := fmt.Sprintf("icon name %q not found in bundled registry", name)
	if len(suggestions) > 0 {
		msg = fmt.Sprintf("%s; did you mean %q?", msg, suggestions[0])
	}
	return diagnostics.Diagnostic{
		Code:     diagnostics.CodeIconBundledNameUnknown,
		Message:  msg,
		Path:     jsonPath,
		Severity: diagnostics.SeverityError,
		Details:  details,
	}
}

// iconFindingsToError aggregates blocking local-asset-resolution diagnostics
// (severity == error) into a single error suitable for CLI callers. Returns
// nil when findings is empty or contains only non-blocking warnings/info — the
// caller is expected to surface those through the warning channel instead.
// Despite the historical name, it now handles icon, image, and background
// findings emitted by resolveLocalAssetPaths.
func iconFindingsToError(findings []diagnostics.Diagnostic) error {
	parts := make([]string, 0, len(findings))
	for _, d := range findings {
		if d.Severity != diagnostics.SeverityError {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s at %s: %s", d.Code, d.Path, d.Message))
	}
	if len(parts) == 0 {
		return nil
	}
	return fmt.Errorf("asset path errors (%d):\n  - %s", len(parts), strings.Join(parts, "\n  - "))
}

// resolveIconSVG loads SVG bytes for an icon spec, optionally applying a fill color override.
// For inline SVG (SVGData set), the bytes are returned as-is (Fill is ignored).
// For bundled icons (Name set), it looks up from the embedded icon library.
// For custom icons (Path set), it reads the SVG file from disk.
// Fill color override is applied to both bundled and custom SVG icons.
func resolveIconSVG(spec *shapegrid.IconSpec) ([]byte, error) {
	return resolveIconSVGThemed(spec, nil, nil)
}

// resolveIconSVGThemed is resolveIconSVG with template theme colors available,
// so scheme-color fills ("accent1", "lt1", "tx1", ...) are resolved to a
// concrete "#RRGGBB" before being written into the SVG. SVG has no notion of
// OOXML scheme colors: writing stroke="accent1" verbatim is an invalid paint
// value and every viewer renders the icon as nothing. Fills that cannot be
// resolved to hex (unknown name, or a scheme name with no theme available)
// leave the icon's own currentColor paint untouched instead of corrupting it.
func resolveIconSVGThemed(spec *shapegrid.IconSpec, themeColors []types.ThemeColor, clrMap map[string]string) ([]byte, error) {
	if spec.Fill != "" && spec.SVGData == "" {
		resolved := *spec
		resolved.Fill = resolveIconFillHex(spec.Fill, themeColors, clrMap)
		spec = &resolved
	}
	limits := svgSizeLimits()
	if spec.SVGData != "" {
		// Inline SVG markup — no disk I/O, no fill recolor (agent supplies pre-styled SVG).
		// Hard cap enforcement is a defense in depth: preflight should have
		// already flagged oversized inline SVG, but a renderer-entry check
		// guards against callers that bypass preflight.
		if int64(len(spec.SVGData)) > limits.HardBytes {
			return nil, fmt.Errorf("inline svg_data exceeds hard cap of %s (got %s); shrink the SVG or supply a smaller alternative",
				humanizeBytes(limits.HardBytes), humanizeBytes(int64(len(spec.SVGData))))
		}
		return []byte(spec.SVGData), nil
	}
	if spec.Path != "" {
		// Custom SVG from file path (already resolved to absolute path). Stat
		// before reading so a 1 GB file does not get pulled into memory just
		// to be rejected.
		if info, err := os.Stat(spec.Path); err == nil && info.Size() > limits.HardBytes {
			return nil, fmt.Errorf("custom icon %q: file size %s exceeds hard cap of %s; shrink the SVG or supply a smaller alternative",
				spec.Path, humanizeBytes(info.Size()), humanizeBytes(limits.HardBytes))
		}
		svgData, err := os.ReadFile(spec.Path)
		if err != nil {
			return nil, fmt.Errorf("custom icon %q: %w", spec.Path, err)
		}
		if spec.Fill != "" {
			svgData = applyIconFill(svgData, spec.Fill)
		}
		return svgData, nil
	}

	// Bundled icon lookup
	svgData, err := icons.Lookup(spec.Name)
	if err != nil {
		return nil, err
	}
	if spec.Fill != "" {
		svgData = applyIconFill(svgData, spec.Fill)
	}
	return svgData, nil
}

// generateConnectorXML creates a p:cxnSp XML fragment for a resolved connector.
func generateConnectorXML(conn shapegrid.ResolvedConnector) ([]byte, error) {
	spec := conn.Spec

	// Resolve line color and width
	color := spec.Color
	if color == "" {
		color = "000000"
	}
	width := spec.Width
	if width == 0 {
		width = 1.0
	}

	line := pptx.ResolveColorLinePoints(width, color)
	if spec.Dash != "" {
		line.Dash = spec.Dash
	}

	geom := pptx.GeomStraightConnector1
	if conn.Elbow {
		geom = pptx.GeomBentConnector3
	}
	opts := pptx.ConnectorOptions{
		ID:       conn.ID,
		Geometry: geom,
		Bounds:   conn.Bounds,
		Line:     line,
		FlipH:    conn.FlipH,
		FlipV:    conn.FlipV,
	}
	// An end with no connection site where it meets the shape (site -1: the
	// top or bottom of a chevron or an arrow) is left unattached, so a
	// renderer draws it at its coordinates instead of re-routing it to a site
	// off the shape's centre.
	if conn.StartSite >= 0 {
		opts.StartConn = &pptx.ConnectionRef{ShapeID: conn.SourceID, SiteIdx: conn.StartSite}
	}
	if conn.EndSite >= 0 {
		opts.EndConn = &pptx.ConnectionRef{ShapeID: conn.TargetID, SiteIdx: conn.EndSite}
	}

	// Add arrowhead for "arrow" style
	if spec.Style == "arrow" && !conn.NoArrow {
		head := "med"
		if spec.Head == "sm" || spec.Head == "lg" {
			head = spec.Head
		}
		opts.TailEnd = &pptx.ArrowHead{
			Type: "triangle",
			W:    head,
			Len:  head,
		}
	}

	return pptx.GenerateConnector(opts)
}

// resolveIconFillHex resolves an icon fill reference (scheme color name such
// as "accent1"/"lt1"/"tx1", "#RRGGBB", "#RGB", or bare "RRGGBB") to a
// "#RRGGBB" string suitable for an SVG paint attribute. Returns "" when the
// reference cannot be resolved to a valid hex color.
func resolveIconFillHex(fill string, themeColors []types.ThemeColor, clrMap map[string]string) string {
	return normalizeSVGHexColor(resolveColorRefToHexMapped(fill, themeColors, clrMap))
}

// normalizeSVGHexColor validates a "#RGB" / "#RRGGBB" / "#RRGGBBAA" string (or
// the bare-hex equivalent) and returns it as "#RRGGBB" (alpha dropped).
// Returns "" for anything that is not a hex color.
func normalizeSVGHexColor(s string) string {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	switch len(h) {
	case 3:
		h = string([]byte{h[0], h[0], h[1], h[1], h[2], h[2]})
	case 6:
	case 8:
		h = h[:6]
	default:
		return ""
	}
	for _, c := range h {
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return ""
		}
	}
	return "#" + strings.ToUpper(h)
}

// applyIconFill recolors an SVG icon by replacing color attributes on the root <svg> element.
//
// Outline icons (Lucide/Tabler) use fill="none" + stroke="currentColor":
//   - stroke="currentColor" is replaced with stroke="<color>"
//   - fill="none" is kept as-is (outline icons should remain unfilled)
//
// Filled icons use fill="currentColor":
//   - fill="currentColor" is replaced with fill="<color>"
//
// This avoids creating duplicate attributes (invalid XML that LibreOffice rejects).
func applyIconFill(svgData []byte, fill string) []byte {
	// Only concrete hex colors are valid SVG paint here. Scheme names must be
	// resolved against the template theme first (resolveIconSVGThemed); any
	// other value is ignored so the icon keeps its currentColor paint rather
	// than being rendered invisible by an invalid attribute.
	fill = normalizeSVGHexColor(fill)
	if fill == "" {
		return svgData
	}
	s := string(svgData)
	// Find the opening <svg tag
	svgStart := strings.Index(s, "<svg")
	if svgStart < 0 {
		return svgData
	}
	// Find the end of the opening tag
	closeIdx := strings.Index(s[svgStart:], ">")
	if closeIdx < 0 {
		return svgData
	}
	tagEnd := svgStart + closeIdx

	// Extract just the opening <svg ...> tag for attribute replacement
	tag := s[svgStart:tagEnd]
	modified := false

	// Escape fill for safe insertion as an XML attribute value.
	escapedFill := html.EscapeString(fill)

	// Replace stroke="currentColor" so outline icons show the requested color
	if i := strings.Index(tag, ` stroke="currentColor"`); i >= 0 {
		tag = tag[:i] + fmt.Sprintf(` stroke="%s"`, escapedFill) + tag[i+len(` stroke="currentColor"`):]
		modified = true
	}

	// Replace fill="currentColor" for filled icons
	if i := strings.Index(tag, ` fill="currentColor"`); i >= 0 {
		tag = tag[:i] + fmt.Sprintf(` fill="%s"`, escapedFill) + tag[i+len(` fill="currentColor"`):]
		modified = true
	}

	// If no currentColor attributes were found, insert fill as attribute
	// (but don't duplicate an existing fill attribute)
	if !modified {
		if i := strings.Index(tag, ` fill="`); i >= 0 {
			// Replace existing fill value
			end := strings.Index(tag[i+7:], `"`)
			if end >= 0 {
				tag = tag[:i] + fmt.Sprintf(` fill="%s"`, escapedFill) + tag[i+7+end+1:]
			}
		} else {
			tag = tag + fmt.Sprintf(` fill="%s"`, escapedFill)
		}
	}

	return []byte(s[:svgStart] + tag + s[tagEnd:])
}

// gridFooterTop is the Y the grid must stop above on a layout.
//
// It reads the layout's RESOLVED footer regions — the date / footer / slide-number
// rects the profile resolved from the layout else the master — rather than only
// the layout's own placeholders. A layout that inherits its footer from the
// master used to report no footer at all, and the grid fell back to a 0.4in
// bottom margin: 0.15in BELOW the line the renderer actually draws chrome on, so
// a full-height pattern ended flush against the footer text
// (go-slide-creator-p41d6). Same number as examine_template's content_zone and
// the chrome frame.
func gridFooterTop(layout *types.LayoutMetadata, slideHeight int64) (int64, bool) {
	sh := slideHeight
	if sh <= 0 {
		sh = shapegrid.DefaultSlideHeightEMU
	}
	if layout != nil {
		if ft, ok := template.FooterTop(layout, sh); ok {
			return ft, true
		}
		for i := range layout.Placeholders {
			if layout.Placeholders[i].Type == types.PlaceholderOther {
				return layout.Placeholders[i].Bounds.Y, true
			}
		}
	}
	return sh - shapegrid.MinBottomMarginEMU, false
}
