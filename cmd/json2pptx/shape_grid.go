package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/imagepack"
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
	DarkGround         bool                         // The measured background under the grid is dark: diagrams take light ink
	SlideNum           int                          // 1-based slide number for warning messages
	// Corners is the template's box corner style, applied to the grids the
	// engine builds (corner_style.go).
	Corners types.CornerStyle
	// SeriesSlots pins each series name that recurs across the deck's charts to
	// one palette slot (go-slide-creator-th1xq); nil when none recurs.
	SeriesSlots *generator.DeckSeriesSlots
	// ShapesOnly asks for the grid's shape list without its media: diagram
	// cells are not rendered to images and icons are not resolved. Neither
	// contributes a shape, so Shapes and ShapeSources are exactly what
	// generation writes. The validate-time contrast prediction sets it.
	ShapesOnly  bool
	ChartOutput string
	// NativeChart allows the chart-insights split to use editable chart parts.
	NativeChart bool
	// NativeChartPattern says the slide's chart is a pattern value, so a
	// finding about it addresses pattern/values/chart; otherwise it addresses
	// the grid cell that holds the chart.
	NativeChartPattern bool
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
	// The colour map is part of the comparison: four masters can share one
	// theme yet map bg1 to dk1 on one and lt1 on another, and a chart drawn
	// with the first master's map got light ink on a white page.
	if own.SameRenderSlots(base) {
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
	out, err := resolveShapeGridAs(input, alloc, overrideBounds, zone, slideWidth, slideHeight, diagCtx, zone != nil)
	if err == nil && out != nil && engineGrid(input) {
		applyGridCorners(input, out, diagCtx)
	}
	return out, err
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
	p, err := prepareShapeGrid(input, overrideBounds, zone, slideWidth, slideHeight, diagCtx, slideBlock, peers...)
	if p == nil || err != nil {
		return nil, err
	}

	// Resolve grid into cells with absolute coordinates
	saved := *alloc
	result, err := shapegrid.Resolve(p.grid, alloc)
	if err != nil {
		return nil, err
	}

	// A slide block under the post-layout fit pass is resolved together with
	// its nested grids, fitted as one tree, and only then written. A tree the
	// pass declines is resolved again by the per-grid mechanisms.
	if p.grid.FitTree {
		out, fitted, err := resolveFittedShapeGrid(p, result, alloc, slideWidth, slideHeight)
		if fitted || err != nil {
			return out, err
		}
		*alloc = saved
		// A fresh grid: the declined attempt may have written into the shared
		// cell specs.
		if p, err = prepareShapeGrid(input, overrideBounds, zone, slideWidth, slideHeight, diagCtx, slideBlock, peers...); p == nil || err != nil {
			return nil, err
		}
		p.grid.FitTree = false
		if result, err = shapegrid.Resolve(p.grid, alloc); err != nil {
			return nil, err
		}
	}

	out, authored, err := p.emit(result, alloc)
	if err != nil {
		return nil, err
	}

	// Recursively render any nested sub-grids in this grid. Cells with
	// Placeholder=true produce CellKindSubGrid ResolvedCells whose bounds
	// define the sub-grid's render rectangle. The accompanying DTO cell
	// (input.Rows[r].Cells[c]) supplies the nested ShapeGridInput.
	if err := renderNestedSubGrids(p.input, out, alloc, slideWidth, slideHeight, p.diagCtx, p.slideIdx(), authored); err != nil {
		return nil, err
	}
	return out, nil
}

// preparedGrid is a ShapeGridInput converted to the shapegrid.Grid the
// resolver runs on, with what writing its result needs.
type preparedGrid struct {
	input   *ShapeGridInput
	grid    *shapegrid.Grid
	rows    []shapegrid.Row
	diagCtx *GridDiagramContext
}

// slideIdx is the 0-based slide index (diagCtx.SlideNum is 1-based).
func (p *preparedGrid) slideIdx() int {
	if p.diagCtx != nil {
		return p.diagCtx.SlideNum - 1
	}
	return 0
}

// prepareShapeGrid builds the shapegrid.Grid of input and validates it. It
// returns nil, nil for a grid with no rows.
func prepareShapeGrid(input *ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, diagCtx *GridDiagramContext, slideBlock bool, peers ...*shapegrid.PeerScope) (*preparedGrid, error) {
	if diagCtx != nil && slideWidth > 0 {
		cloned := *diagCtx
		cloned.SlideWidthEMU = slideWidth
		diagCtx = &cloned
	}
	if input == nil || len(input.Rows) == 0 {
		return nil, nil
	}
	// The template body size reaches the nested grids on a copy: the caller's
	// input stays as it was parsed.
	if zone != nil {
		input = input.WithBodyPt(zone.BodyPt)
		input = darkPageGrid(input, zone, slideHeight, diagCtx)
		if diagCtx != nil && slideWidth > 0 {
			_, diagCtx.DarkGround = template.DarkBandsHex(zone.CanvasBands)
		}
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
		GrowFill:  input.GrowFill,
		BodyPt:    input.BodyPt,
	}
	if zone != nil {
		grid.AnchorY = zone.BodyTop
		grid.TextLeft = zone.TextLeft
		grid.BodyPt = input.BodyPt
		grid.DefaultGapPt = zone.GutterPt
	}
	grid.Compose = slideBlock && composesSlideBlock(input)
	grid.ComposeGrow = grid.Compose && growsLoneRow(input)
	grid.ComposeBand = grid.Compose && scalesToBand(input)
	grid.ComposeBandSquare = grid.ComposeBand && bandScalesToSquare(input)
	grid.ComposeZoom = grid.Compose && zoomsSlideBlock(input)
	grid.FitTree = slideBlock && zone != nil && gridgeom.FitTreeForced()
	grid.FitPolicy = fitPolicyOfInput(input)
	if zone != nil {
		grid.TakeawayBelow = zone.TakeawayBelow
		grid.FitZone = gridgeom.FitZoneOf(input, vAlign, bounds, contentRelativeBoundsBase(overrideBounds, zone, slideWidth, slideHeight))
	}
	grid.KeepTextSizes = input.KeepTextSizes
	setGridScale(grid, input, slideWidth, slideHeight)
	grid.Links = convertGridLinks(input.Links)
	if len(peers) > 0 {
		grid.Peers = peers[0]
	}

	// Validate grid structure before rendering (catches overlaps, span errors, etc.)
	if vErr := shapegrid.Validate(grid); vErr != nil {
		return nil, fmt.Errorf("shape_grid validation: %w", vErr)
	}
	return &preparedGrid{input: input, grid: grid, rows: rows, diagCtx: diagCtx}, nil
}

// fillImages lets image cells without an explicit fit fill their whole cell
// (the generator cover-crops them) instead of shapegrid's centred square.
func (p *preparedGrid) fillImages(result *shapegrid.ResolveResult) {
	fillDefaultFitImages(result, defaultFitImageSpecs(p.input.Rows, p.rows))
}

// emit writes a resolved grid's own shapes, icon inserts and image inserts
// (not its nested grids') and returns them with the mapper from this grid's
// resolved cell paths to the authored ones. What it reports is pinned at the
// authored cell (go-slide-creator-epch2).
func (p *preparedGrid) emit(result *shapegrid.ResolveResult, alloc *pptx.ShapeIDAllocator) (*ShapeGridResult, gridPathMapper, error) {
	slideIdx := p.slideIdx()

	p.fillImages(result)
	if !engineGrid(p.input) {
		roundAuthoredCorners(result, p.diagCtx)
	}

	authored := authoredCellPaths(p.input, slideIdx)
	out, err := generateGridOutput(result, alloc, p.diagCtx, slideIdx)
	if err != nil {
		authored.refusal(err)
		return nil, authored, err
	}
	authored.findings(out.FitFindings)
	out.ShapeSources = authoredShapeSources(p.input, p.rows, p.grid.Links, out.shapeOrigins, slideIdx)
	out.shapeOrigins = nil
	out.parentPeers = p.grid.Peers
	return out, authored, nil
}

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
		// A pattern expanded into an authored grid's cell is the engine's.
		if err == nil && sub != nil && !engineGrid(input) && engineGrid(src.Grid) {
			applyGridCorners(src.Grid, sub, diagCtx)
		}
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
		mergeNestedGrid(out, sub, nested)
	}
	return nil
}

// mergeNestedGrid appends a nested grid's output to its parent's, its paths
// re-rooted by nested.
func mergeNestedGrid(out, sub *ShapeGridResult, nested gridPathMapper) {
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
// placeholder table's, so a mixed-region slide never ships "…and 2 more rows"
// with ok:true (go-slide-creator-fn2ka).
//
// themeColors are the template's theme colours: the highlight column is a
// tint of the template's primary fill, as in a placeholder table
// (go-slide-creator-290o9).
// font is the template's body font: the table's text is measured and wrapped in
// it, so a column is sized for the glyphs the slide is drawn in rather than for
// the fallback family ("" keeps the fallback).
func generateTableCell(font string, cell shapegrid.ResolvedCell, slideIdx int, themeColors []types.ThemeColor, colorMap map[string]string, resolvers ...generator.TableStyleResolver) ([]byte, []patterns.FitFinding, error) {
	// A framed cell's table is written in the reference frame and scaled by
	// the frame (frame_cells.go).
	k := cellFrameScale(cell)
	cell = referenceCell(cell)
	if len(themeColors) > 0 && (cell.TableSpec.Style.HighlightColumn > 0 || len(cell.TableSpec.Style.HighlightRows) > 0) {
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
		DefaultFont:      font,
		ColumnAlignments: cell.TableSpec.ColumnAlignments,
		GrowMaxFont:      generator.TableGrowCeilingFor(cell.TypeScale, cell.BodyPt),
	}
	if len(resolvers) > 0 {
		cfg.StyleResolver = resolvers[0]
	}
	if len(themeColors) > 0 {
		cfg.Theme = &types.ThemeInfo{Colors: themeColors, ColorMap: colorMap}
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
	return scaleXMLLengths([]byte(tblResult.XML), k), findings, nil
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
		font := ""
		if diagCtx != nil {
			font = diagCtx.FontFamily
		}
		colorMap := overlayColorMap(diagCtx)
		if diagCtx != nil && diagCtx.DarkGround {
			colorMap = darkGroundColorMap(colorMap)
		}
		xml, findings, err := generateTableCell(font, cell, slideIdx, overlayThemeColors(diagCtx), colorMap, resolver)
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
		if bar.SideRule {
			bar.Spec = sideRuleSpec(bar.Spec, overlayThemeColors(diagCtx))
		}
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

// sideRuleSpec keeps a panel's side rule readable on a theme whose second
// text colour is pale (patterns.SideRuleInk).
func sideRuleSpec(spec *shapegrid.AccentBarSpec, themeColors []types.ThemeColor) *shapegrid.AccentBarSpec {
	ink := patterns.SideRuleInk(themeColors)
	if ink == "tx2" {
		return spec
	}
	out := *spec
	out.Fill = json.RawMessage(`"` + ink + `"`)
	return &out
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

// generateDiagramCellInserts renders a diagram cell via svggen and returns IconInserts
// for native SVG embedding with a frame-sized PNG fallback for SVG-unaware viewers.
//
// diagCtx provides template theme colors and data palette so grid-cell diagrams
// inherit the same color scheme as placeholder-based diagrams.
func generateDiagramCellInserts(cell shapegrid.ResolvedCell, diagCtx *GridDiagramContext) ([]generator.IconInsert, []string, []svggen.Finding, error) {
	// A framed cell's diagram is drawn for the reference frame and placed at
	// the slide's: it is one picture, so its text scales with it.
	placed := cell.Bounds
	cell = referenceCell(cell)
	// Clone the caller's DiagramSpec before injecting theme/palette state or
	// defaulting Width/Height. An agent reusing the same DiagramSpec across
	// cells, slides, or retries must observe byte-identical input on every
	// call; persisting injected state between calls is hidden, surprising
	// behavior at the MCP boundary (go-slide-creator-zg8q.7).
	diagramSpec := cloneDiagramSpecForCell(cell.DiagramSpec)
	if diagCtx != nil {
		diagramSpec = diagCtx.SeriesSlots.Apply(diagramSpec)
	}

	// Inject theme colors if diagram doesn't have explicit Colors set,
	// mirroring the placeholder-based diagram path in processDiagramContent.
	var themeColors []types.ThemeColor
	if diagCtx != nil {
		colorMap := diagCtx.ColorMap
		if diagCtx.DarkGround {
			colorMap = darkGroundColorMap(colorMap)
		}
		themeColors = generator.DarkDiagramTheme(diagCtx.ThemeColors, colorMap)
		if len(diagramSpec.Style.Colors) == 0 && len(diagCtx.ThemeColors) > 0 {
			diagramSpec.Style.ThemeColors = themeColors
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
	placement := generator.DiagramPlacement{
		WidthPt:       float64(cell.Bounds.CX) / float64(types.EMUPerPoint),
		HeightPt:      float64(cell.Bounds.CY) / float64(types.EMUPerPoint),
		MinReadablePt: float64(tokens.MinReadableHPt(mode, tokens.TextRoleBody)) / 100,
		ViewingMode:   mode,
	}
	result, err := generator.RenderDiagramSpecInPlacement(diagramSpec, themeColors, placement)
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
		FallbackSizePx: diagramFallbackSizePx(placed.CX, placed.CY),
		Diagram:        true,
		RenderFallback: func(maxPNGWidth int) ([]byte, error) {
			return generator.RenderDiagramFallbackPNG(diagramSpec, themeColors, placement, maxPNGWidth)
		},
		// An authored alt wins; the derived fallback describes the diagram's
		// contents rather than naming its type (go-slide-creator-6e8h).
		Alt:      generator.DiagramAltTextFor(diagramSpec),
		OffsetX:  placed.X,
		OffsetY:  placed.Y,
		ExtentCX: placed.CX,
		ExtentCY: placed.CY,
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
	path := slidepath.SlideField(slideIdx, "pattern/values/chart")
	if diagCtx != nil && !diagCtx.NativeChartPattern {
		path = slidepath.GridCellField(slideIdx, cell.RowIdx, cell.ColIdx, "diagram")
	}
	var chart *types.DiagramSpec
	if diagCtx != nil && diagCtx.NativeChart && types.IsChartDiagramType(cell.DiagramSpec.Type) {
		chart = cell.DiagramSpec
		if generator.NativeChartWritten(chart) {
			return nil, []generator.IconInsert{{
				Diagram: true, ChartSpec: chart, ChartPath: path,
				OffsetX: cell.Bounds.X, OffsetY: cell.Bounds.Y, ExtentCX: cell.Bounds.CX, ExtentCY: cell.Bounds.CY,
			}}, nil, nil, nil
		}
	}
	icons, warnings, renderFindings, err := generateDiagramCellInserts(cell, diagCtx)
	if chart != nil {
		for i := range icons {
			icons[i].ChartSpec = chart
			icons[i].ChartPath = path
		}
	}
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
	k := cellFrameScale(cell)
	cell = referenceCell(cell)
	region := generator.NativeDiagramRegion{
		Bounds:     types.BoundingBox{X: cell.Bounds.X, Y: cell.Bounds.Y, Width: cell.Bounds.CX, Height: cell.Bounds.CY},
		SlideIndex: slideIdx,
		Path:       slidepath.GridCellField(slideIdx, cell.RowIdx, cell.ColIdx, "diagram"),
	}
	if diagCtx != nil {
		region.ThemeColors = diagCtx.ThemeColors
		region.ColorMap = diagCtx.ColorMap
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
	if k != 1 {
		d.XML = string(scaleXMLLengths([]byte(d.XML), k))
		scaleIconInserts(d.Icons, k)
	}
	return d, nil
}

// diagramFallbackSizePx gives the raster fallback at least 150 pixels per
// displayed inch on its longer side. The generator caps the final raster at
// 2500px; normal slide-sized cells never approach that limit.
func diagramFallbackSizePx(widthEMU, heightEMU int64) int {
	const targetDPI int64 = 150
	longer := max(widthEMU, heightEMU)
	if longer <= 0 {
		return 128 // still use the text-capable diagram renderer
	}
	if longer >= 2500*types.EMUPerInch/targetDPI {
		return 2500
	}
	return int((longer*targetDPI + types.EMUPerInch - 1) / types.EMUPerInch)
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
				findings = append(findings, resolveIconInputPath(ref.Icon, baseDir, slideIdx, cellPath+"/"+ref.Field, allowList...)...)
			}
			if cell.Grid != nil {
				findings = append(findings, resolveGridIconPaths(cell.Grid, cellPath+"/grid", baseDir, slideIdx, allowList...)...)
			}
		}
	}
	return findings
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
	findings = append(findings, resolvePatternImagePaths(slides, baseDir, allowList...)...)
	return findings
}

// resolveSlideAssets resolves background, content image_value, and shape-grid
// image cell paths for one slide. Extracted from resolveLocalAssetPaths to
// keep that function's cognitive complexity under the linter ceiling.
func resolveSlideAssets(slide *SlideInput, baseDir string, slideIdx int, allowList ...string) []diagnostics.Diagnostic {
	var findings []diagnostics.Diagnostic
	if bg := slide.Background; bg != nil && bg.Image != "" {
		path := slidepath.SlideField(slideIdx, "background/image")
		if generator.IsPlaceholderImage(bg.Image) {
			findings = append(findings, placeholderBackgroundRefusal(bg.Image, slideIdx, path))
		} else {
			findings = append(findings, applyLocalAssetPath(&bg.Image, baseDir,
				diagnostics.CodeBackgroundImagePath, "background", slideIdx, path, allowList...)...)
		}
	}
	for j := range slide.Content {
		c := &slide.Content[j]
		if c.Type != "image" || c.ImageValue == nil || c.ImageValue.Path == "" {
			continue
		}
		path := slidepath.ContentField(slideIdx, j, "image_value/path")
		findings = append(findings, applyImageAsset(&c.ImageValue.Path, &c.ImageValue.FocalPoint, baseDir,
			slideIdx, path, allowList...)...)
	}
	findings = append(findings, resolveComposeAssetPaths(slide.Compose, slidepath.SlideField(slideIdx, "compose"), baseDir, slideIdx, allowList...)...)
	// Resolve file-path icons inside panel-family diagrams into inline svg_data so
	// the generator embeds them as native SVG (matching shape_grid icon handling).
	findings = append(findings, resolvePanelDiagramIcons(slide, baseDir, slideIdx, allowList...)...)
	if slide.ShapeGrid == nil {
		return findings
	}
	return append(findings, resolveGridImageAssets(slide.ShapeGrid, slidepath.ShapeGrid(slideIdx), baseDir, slideIdx, allowList...)...)
}

// resolveGridImageAssets resolves the image cells of grid and, recursively,
// of every nested cell grid (cells[].grid) under the JSON pointer prefix.
// A missing picture inside a sub-grid is reported like one on the slide's own
// grid (go-slide-creator-b7qqg.2).
func resolveGridImageAssets(grid *ShapeGridInput, prefix, baseDir string, slideIdx int, allowList ...string) []diagnostics.Diagnostic {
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
					slideIdx, cellPath+"/image/path", allowList...)...)
			}
			if cell.Grid != nil {
				findings = append(findings, resolveGridImageAssets(cell.Grid, cellPath+"/grid", baseDir, slideIdx, allowList...)...)
			}
		}
	}
	return findings
}

// assetPathAllowed reports whether p lies inside one of the allowed roots,
// comparing against each root as given and with its symlinks resolved.
func assetPathAllowed(p string, allowList []string) bool {
	roots := make([]string, 0, 2*len(allowList))
	for _, root := range allowList {
		roots = append(roots, root)
		if r, err := filepath.EvalSymlinks(root); err == nil && r != root {
			roots = append(roots, r)
		}
	}
	if utils.ValidatePath(p, roots) == nil {
		return true
	}
	// The path may reach a root through a symlinked prefix (macOS /var ->
	// /private/var), also when the file itself does not exist.
	loose := looseEvalSymlinks(p)
	return loose != p && utils.ValidatePath(loose, roots) == nil
}

// looseEvalSymlinks resolves symlinks in the longest existing prefix of p and
// appends the rest, so a missing file is judged by where it would be.
func looseEvalSymlinks(p string) string {
	rest := ""
	for cur := p; ; cur = filepath.Dir(cur) {
		if resolved, err := filepath.EvalSymlinks(cur); err == nil {
			return filepath.Join(resolved, rest)
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = filepath.Join(filepath.Base(cur), rest)
	}
}

func outsideAllowedDiagnostic(rawPath string, code diagnostics.Code, assetKind string, slideIdx int, jsonPath string) *diagnostics.Diagnostic {
	return &diagnostics.Diagnostic{
		Code:     code,
		Message:  fmt.Sprintf("%s path %q: security: image path validation failed: path outside allowed directories", assetKind, rawPath),
		Path:     jsonPath,
		Severity: diagnostics.SeverityError,
		Details: map[string]any{
			"slide_index": slideIdx,
			"asset_kind":  assetKind,
			"input_value": rawPath,
			"remediation": "upload the image with the request (assets part) and refer to it by its relative name",
		},
	}
}

// applyLocalAssetPath wraps resolveLocalAssetPath plus the writeback rule:
// commit the resolved path whenever one is returned (which covers both the
// fully-clean case and the soft-cap warning case), and bubble any diagnostic
// the resolver produced. Centralizes the writeback so resolveSlideAssets
// stays linear.
func applyLocalAssetPath(dst *string, baseDir string, code diagnostics.Code, assetKind string, slideIdx int, jsonPath string, allowList ...string) []diagnostics.Diagnostic {
	if imagepack.IsRef(*dst) { // "<pack>:<name>" (see image_pack_assets.go)
		return applyImagePackRef(dst, nil, code, assetKind, slideIdx, jsonPath)
	}
	resolved, diag := resolveLocalAssetPath(*dst, baseDir, imageAssetExtensions, code, assetKind, slideIdx, jsonPath, allowList...)
	if resolved != "" {
		*dst = resolved
	}
	if diag != nil {
		return []diagnostics.Diagnostic{*diag}
	}
	return nil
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
func resolveLocalAssetPath(rawPath, baseDir string, allowedExts map[string]bool, code diagnostics.Code, assetKind string, slideIdx int, jsonPath string, allowList ...string) (string, *diagnostics.Diagnostic) {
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

	// A path outside the allowed roots is refused with one message whether or
	// not the file exists, before any stat: otherwise a caller learns which
	// files are on the server (go-slide-creator-l8ee8).
	if len(allowList) > 0 && !assetPathAllowed(p, allowList) {
		return "", outsideAllowedDiagnostic(rawPath, code, assetKind, slideIdx, jsonPath)
	}

	// Evaluate symlinks for security (also catches missing files).
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil && len(allowList) > 0 && !assetPathAllowed(resolved, allowList) {
		return "", outsideAllowedDiagnostic(rawPath, code, assetKind, slideIdx, jsonPath)
	}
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
// It covers icon, image, and background findings emitted by
// resolveLocalAssetPaths.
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
			svgData = icons.Recolor(svgData, spec.Fill)
		}
		return svgData, nil
	}

	// Bundled icon lookup
	svgData, err := icons.Lookup(spec.Name)
	if err != nil {
		return nil, err
	}
	if spec.Fill != "" {
		svgData = icons.Recolor(svgData, spec.Fill)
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

// normalizeSVGHexColor validates a hex colour and returns it as "#RRGGBB"
// ("" for anything else); see icons.NormalizeHex.
func normalizeSVGHexColor(s string) string { return icons.NormalizeHex(s) }

// placeholderBackgroundRefusal answers "placeholder:<name>" as a slide
// background: the stand-in is drawn at a picture box's size, and a background
// has none, so the value would otherwise be read as an unknown image pack
// (go-slide-creator-k8u2t).
func placeholderBackgroundRefusal(value string, slideIdx int, path string) diagnostics.Diagnostic {
	return diagnostics.Diagnostic{
		Code:     diagnostics.CodeBackgroundImagePath,
		Message:  fmt.Sprintf("background image %q: a placeholder picture cannot be a slide background (it is drawn at a picture box's size); use a real image path or <pack>:<name>, or put placeholder:<name> in a picture slot", value),
		Path:     path,
		Severity: diagnostics.SeverityError,
		Details:  map[string]any{"slide_index": slideIdx, "asset_kind": "background", "input_value": value, "remediation": "use a real image path or <pack>:<name> (list_assets) for the background"},
	}
}
