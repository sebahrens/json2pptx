package gridgeom

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// PatternSourcePrefix marks a shape_grid the engine expanded from a named
// pattern.
const PatternSourcePrefix = "pattern:"

// ContentTablePath is the JSON Pointer of the table a content block authored:
// its table_value, or the legacy value field when that carries the table.
func ContentTablePath(c *deckinput.ContentInput, slideIdx, contentIdx int) string {
	key := "table_value"
	if c.TableValue == nil && len(c.Value) > 0 {
		key = "value"
	}
	return slidepath.ContentField(slideIdx, contentIdx, key)
}

// A pane can have its own heading and band wrappers. Measure its leaf
// text at absolute frames, while keeping all descendants in one sibling.
func measuredDescendantCells(grid *jsonschema.ShapeGridInput, result *shapegrid.ResolveResult, sw, sh int64, depth int) []shapegrid.ResolvedCell {
	var out []shapegrid.ResolvedCell
	for _, c := range result.Cells {
		if c.Kind != shapegrid.CellKindSubGrid {
			out = append(out, c)
			continue
		}
		src := GridCellAtResolved(grid, c.RowIdx, c.ColIdx)
		if src == nil || src.Grid == nil || depth >= MaxGeomNestingDepth {
			continue
		}
		b := SubGridBounds(c.Bounds)
		sg := StructuralGrid(src.Grid, &b, nil, sw, sh)
		if sg == nil {
			continue
		}
		sg.MeasurePeers = true
		if sub, err := shapegrid.Resolve(sg, pptx.NewShapeIDAllocator(nil)); err == nil && sub != nil {
			out = append(out, measuredDescendantCells(src.Grid, sub, sw, sh, depth+1)...)
		}
	}
	return out
}

// NestedPeerScope measures the grids nested in a resolved grid's sub-grid
// cells and returns the peer scope they share (shapegrid.NewPeerScope): the
// bars of a ranked list or the tiers of a stack are one sub-grid each, and
// their labels are peers that must grow together or not at all
// (go-slide-creator-7ophx). cells are the parent's resolved cells. It returns
// nil — nothing to hold, no second pass — unless at least two nested grids
// exist and one of them carries text that may grow, so a deck without
// type_scale pays nothing.
func NestedPeerScope(input *jsonschema.ShapeGridInput, cells []shapegrid.ResolvedCell, slideWidth, slideHeight int64) *shapegrid.PeerScope {
	if input == nil {
		return nil
	}
	type nested struct {
		grid   *jsonschema.ShapeGridInput
		bounds pptx.RectEmu
	}
	var children []nested
	for _, rc := range cells {
		if rc.Kind != shapegrid.CellKindSubGrid {
			continue
		}
		src := GridCellAtResolved(input, rc.RowIdx, rc.ColIdx)
		if src == nil || src.Grid == nil {
			continue
		}
		children = append(children, nested{grid: src.Grid, bounds: SubGridBounds(rc.Bounds)})
	}
	if len(children) < 2 {
		return nil
	}
	measured := make([]*shapegrid.ResolveResult, 0, len(children))
	for i := range children {
		sg := StructuralGrid(children[i].grid, &children[i].bounds, nil, slideWidth, slideHeight)
		if sg == nil {
			continue
		}
		sg.MeasurePeers = true
		if res, err := shapegrid.Resolve(sg, pptx.NewShapeIDAllocator(nil)); err == nil {
			res.Cells = measuredDescendantCells(children[i].grid, res, slideWidth, slideHeight, 0)
			measured = append(measured, res)
		}
	}
	if strings.HasPrefix(input.Source, jsonschema.CompilerSourcePrefix+"regions") {
		return shapegrid.NewRegionPeerScope(measured...)
	}
	return shapegrid.NewPeerScope(measured...)
}

// ResolveGridForStructural builds and resolves a shapegrid.Grid from a
// jsonschema.ShapeGridInput. Bounds are computed via the shared ResolveGridBounds helper,
// so passing overrideBounds/zone yields the SAME geometry generation renders;
// passing nil/nil reduces to the legacy "explicit bounds or DefaultBounds"
// behavior. Returns nil if resolution fails.
//
// peers, when given, is the peer scope the grid's parent agreed on for its
// nested grids (the parent result's SubGridPeers): a walker passes it when it
// descends into a sub-grid cell, as generation does, so nested text is read
// at the size it is written (go-slide-creator-7ophx). The result carries the
// scope of this grid's own nested grids in turn.
func ResolveGridForStructural(grid *jsonschema.ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, peers ...*shapegrid.PeerScope) *shapegrid.ResolveResult {
	// A nested grid the fit pass already fitted (FitStructural ran on its
	// slide's block) is read as fitted, as generation writes it.
	if len(peers) > 0 && overrideBounds != nil && zone == nil && FitTreeForced() {
		if res := lookupFitted(grid, *overrideBounds); res != nil {
			return res
		}
	}
	// A slide block is read by a dozen preflight collectors in turn, and the
	// fit pass is the dearest part of reading it: the fitted result is kept
	// per grid content.
	memo := zone != nil && len(peers) == 0 && FitTreeForced()
	var key string
	if memo {
		if key = fittedBlockKey(grid, overrideBounds, zone, slideWidth, slideHeight); key != "" {
			if res, ok := fittedBlockGet(key); ok {
				return res
			}
		}
	}
	sgGrid, result := resolveStructural(grid, overrideBounds, zone, slideWidth, slideHeight, FitTreeForced(), peers...)
	if result != nil && sgGrid.FitTree && !FitStructural(grid, sgGrid, result, result.SubGridPeers, slideWidth, slideHeight) {
		// The fit pass declined: the grid is read as the per-grid
		// mechanisms leave it, as generation writes it.
		_, result = resolveStructural(grid, overrideBounds, zone, slideWidth, slideHeight, false, peers...)
	}
	if memo && key != "" && result != nil {
		fittedBlockPut(key, result)
	}
	return result
}

// resolveStructural is ResolveGridForStructural's resolution: the grid it ran
// on and the result, both nil when the DTO does not make a valid grid.
func resolveStructural(grid *jsonschema.ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, fit bool, peers ...*shapegrid.PeerScope) (*shapegrid.Grid, *shapegrid.ResolveResult) {
	sgGrid := structuralGrid(grid, overrideBounds, zone, slideWidth, slideHeight, fit)
	if sgGrid == nil {
		return nil, nil
	}
	if len(peers) > 0 {
		sgGrid.Peers = peers[0]
	}
	result, err := shapegrid.Resolve(sgGrid, pptx.NewShapeIDAllocator(nil))
	if err != nil {
		return nil, nil
	}
	FillDefaultFitImages(result, DefaultFitImageSpecs(grid.Rows, sgGrid.Rows))
	result.SubGridPeers = shapegrid.MergePeerScopes(sgGrid.Peers, NestedPeerScope(grid, result.Cells, slideWidth, slideHeight))
	return sgGrid, result
}

// StructuralGrid builds the shapegrid.Grid ResolveGridForStructural resolves,
// or nil when the DTO does not make a valid grid.
func StructuralGrid(grid *jsonschema.ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64) *shapegrid.Grid {
	return structuralGrid(grid, overrideBounds, zone, slideWidth, slideHeight, FitTreeForced())
}

// structuralGrid is StructuralGrid with the fit pass stated: fit false builds
// the grid the per-grid mechanisms resolve (the fallback of a declined pass).
func structuralGrid(grid *jsonschema.ShapeGridInput, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, fit bool) *shapegrid.Grid {
	if zone != nil {
		grid = grid.WithBodyPt(zone.BodyPt) // on a copy: the caller's grid stays as parsed
	}
	colWidths, err := ResolveColumnsDTO(grid.Columns, grid.Rows)
	if err != nil {
		return nil
	}

	colGap := grid.ColGap
	if colGap == 0 {
		colGap = grid.Gap
	}
	rowGap := grid.RowGap
	if rowGap == 0 {
		rowGap = grid.Gap
	}

	if slideWidth <= 0 {
		slideWidth = shapegrid.DefaultSlideWidthEMU
	}
	if slideHeight <= 0 {
		slideHeight = shapegrid.DefaultSlideHeightEMU
	}

	bounds := ResolveGridBounds(grid, overrideBounds, zone, slideWidth, slideHeight)

	vAlign, _ := shapegrid.ParseVerticalAlign(grid.VerticalAlign)
	sgGrid := &shapegrid.Grid{
		ColRule:   grid.ColRule,
		Bounds:    bounds,
		TypeScale: grid.TypeScale,
		Columns:   colWidths,
		Rows:      ConvertGridRows(grid.Rows),
		ColGap:    colGap,
		RowGap:    rowGap,
		VAlign:    vAlign,
		GrowFill:  grid.GrowFill,
		BodyPt:    grid.BodyPt,
	}
	if zone != nil {
		sgGrid.BodyPt = grid.BodyPt
		sgGrid.AnchorY = zone.BodyTop
		sgGrid.TextLeft = zone.TextLeft
		sgGrid.DefaultGapPt = zone.GutterPt
		sgGrid.Compose = ComposesSlideBlock(grid)
		sgGrid.ComposeGrow = GrowsLoneRow(grid)
		sgGrid.ComposeBand = ScalesToBand(grid)
		sgGrid.ComposeBandSquare = sgGrid.ComposeBand && BandScalesToSquare(grid)
		sgGrid.ComposeZoom = ZoomsSlideBlock(grid)
		sgGrid.ComposeZoomTight = ZoomsTight(grid)
		sgGrid.FitTree = fit
		sgGrid.TakeawayBelow = zone.TakeawayBelow
		sgGrid.FitZone = FitZoneOf(grid, vAlign, bounds, ContentRelativeBoundsBase(overrideBounds, zone, slideWidth, slideHeight))
	}
	sgGrid.FitPolicy = FitPolicyOfInput(grid)
	sgGrid.KeepTextSizes = grid.KeepTextSizes
	SetGridScale(sgGrid, grid, slideWidth, slideHeight)

	if vErr := shapegrid.Validate(sgGrid); vErr != nil {
		return nil
	}
	return sgGrid
}

// SubGridBounds is the frame a nested grid is resolved in: its host cell
// less SubGridInsetEMU on every side, or the whole cell when it is too small
// for the inset.
func SubGridBounds(cell pptx.RectEmu) pptx.RectEmu {
	inset := pptx.RectEmu{X: cell.X + SubGridInsetEMU, Y: cell.Y + SubGridInsetEMU, CX: cell.CX - 2*SubGridInsetEMU, CY: cell.CY - 2*SubGridInsetEMU}
	if inset.CX <= 0 || inset.CY <= 0 {
		return cell
	}
	return inset
}

// TablePlaceholderBounds returns the bounds for a content-level table by
// looking up the placeholder in the layout. Returns a zero box when the
// placeholder can't be found — preflight then skips row/width checks.
func TablePlaceholderBounds(placeholderID string, layout *types.LayoutMetadata) types.BoundingBox {
	if layout == nil {
		return types.BoundingBox{}
	}
	if ph := slideinfer.FindPlaceholderByID(placeholderID, layout.Placeholders); ph != nil {
		return ph.Bounds
	}
	return types.BoundingBox{}
}

// HeroStatementPatterns are the patterns that set one statement — a figure, a
// quote — alone at the optical centre of the slide. The white space around it
// is the composition, so the slide reports only when even the statement is
// small (go-slide-creator-ttpae).
var HeroStatementPatterns = map[string]bool{
	"stat-hero":  true,
	"pull-quote": true,
}

// MaxGeomNestingDepth bounds native-grid inspection, including the heading,
// caption and band wrappers around up to three authored compose levels.
const MaxGeomNestingDepth = 16

// SupportingBandPatterns are not full-slide exhibits: each is one
// content-sized band meant for a compose segment or a regions cell, and alone
// on a slide it reports SLIDE_UNDERUSED — process-flow-compact by coverage,
// kpi-inline and before-after-compact by the lower-third rule. Their
// descriptions and docs/PATTERNS.md say so; the value names the full-slide
// pattern the remedy points to.
var SupportingBandPatterns = map[string]string{
	"spectrum":             "matrix-2x2",
	"process-flow-compact": "process-flow",
	"kpi-inline":           "kpi-Nup",
	"before-after-compact": "before-after",
}

// ResolveTableFromContent extracts a jsonschema.TableInput from a deckinput.ContentInput.
func ResolveTableFromContent(c *deckinput.ContentInput) *jsonschema.TableInput {
	if c.TableValue != nil {
		return c.TableValue
	}
	// Try legacy Value field.
	if len(c.Value) > 0 {
		var t jsonschema.TableInput
		if json.Unmarshal(c.Value, &t) == nil && len(t.Headers) > 0 {
			return &t
		}
	}
	return nil
}

// AuthoredGridCellPath is base + "/rows/{row}/cells/{i}" for the resolved cell
// at (row, col), where i indexes the cell the author wrote in grid.Rows[row].
func AuthoredGridCellPath(base string, grid *jsonschema.ShapeGridInput, row, col int) string {
	if idx, ok := GridCellIndexAtResolved(grid, row, col); ok {
		col = idx
	}
	return fmt.Sprintf("%s/rows/%d/cells/%d", base, row, col)
}

// DefaultFitImageSpecs returns the converted image specs of cells that set no
// explicit `fit`. rows must be ConvertGridRows(inputRows) (same order).
func DefaultFitImageSpecs(inputRows []jsonschema.GridRowInput, rows []shapegrid.Row) map[*shapegrid.ImageSpec]bool {
	var out map[*shapegrid.ImageSpec]bool
	for i, r := range inputRows {
		if i >= len(rows) {
			break
		}
		for j, c := range r.Cells {
			if c == nil || c.Image == nil || c.Fit != "" || j >= len(rows[i].Cells) {
				continue
			}
			spec := rows[i].Cells[j].Image
			if spec == nil {
				continue
			}
			if out == nil {
				out = map[*shapegrid.ImageSpec]bool{}
			}
			out[spec] = true
		}
	}
	return out
}

// FillDefaultFitImages lets image cells without an explicit cell.fit occupy
// their whole cell. The generator preserves the SVG or raster source aspect
// ratio using image.fit (cover by default, or contain). Explicit cell.fit modes
// retain their square frame, useful for headshots and other square treatments.
func FillDefaultFitImages(result *shapegrid.ResolveResult, specs map[*shapegrid.ImageSpec]bool) {
	if result == nil || len(specs) == 0 {
		return
	}
	for i := range result.Cells {
		c := &result.Cells[i]
		if c.Kind == shapegrid.CellKindImage && c.ImageSpec != nil && specs[c.ImageSpec] && c.CellBounds.CX > 0 && c.CellBounds.CY > 0 {
			old := c.Bounds
			c.Bounds = c.CellBounds
			for j := i + 1; j < len(result.Cells) && IsLayerOf(result.Cells[j], *c); j++ {
				layer := &result.Cells[j]
				layer.Bounds = fitImageLayerBounds(layer.Bounds, old, c.Bounds)
				if layer.IconBounds.CX > 0 && layer.IconBounds.CY > 0 {
					layer.IconBounds = fitImageLayerBounds(layer.IconBounds, old, c.Bounds)
				}
			}
		}
	}
}

func fitImageLayerBounds(rect, old, target pptx.RectEmu) pptx.RectEmu {
	if old.CX <= 0 || old.CY <= 0 {
		return rect
	}
	sx, sy := float64(target.CX)/float64(old.CX), float64(target.CY)/float64(old.CY)
	return pptx.RectEmu{X: target.X + int64(math.Round(float64(rect.X-old.X)*sx)), Y: target.Y + int64(math.Round(float64(rect.Y-old.Y)*sy)), CX: int64(math.Round(float64(rect.CX) * sx)), CY: int64(math.Round(float64(rect.CY) * sy))}
}

func ClipDerivedColumnToChrome(box types.BoundingBox, frame template.ChromeFrame) types.BoundingBox {
	if box.Width <= 0 || frame.Content.CX <= 0 {
		return box
	}
	right := box.X + box.Width
	if box.X < frame.Content.X && right > frame.Content.X {
		box.X = frame.Content.X
	}
	limit := frame.Content.X + frame.Content.CX
	if right > limit && box.X < limit {
		right = limit
	}
	if right > box.X {
		box.Width = right - box.X
	}
	if frame.Fits && box.Y < frame.Content.Bottom() && box.Y+box.Height > frame.Content.Bottom() {
		box.Height = frame.Content.Bottom() - box.Y
	}
	return box
}

// CellTextParts returns a cell's paragraphs (or its single content string),
// longest first: the longest paragraph is the one a per-cell budget is about.
func CellTextParts(raw json.RawMessage) []string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if t := strings.TrimSpace(s); t != "" {
			return []string{t}
		}
		return nil
	}
	var obj struct {
		Content    string `json:"content"`
		Paragraphs []struct {
			Content string `json:"content"`
		} `json:"paragraphs"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	var out []string
	if t := strings.TrimSpace(obj.Content); t != "" {
		out = append(out, t)
	}
	for _, p := range obj.Paragraphs {
		if t := strings.TrimSpace(p.Content); t != "" {
			out = append(out, t)
		}
	}
	// Markdown emphasis survives into the cell text but not into the authored
	// value, so compare on the plain form too.
	for _, t := range append([]string(nil), out...) {
		if plain := stripInlineMarkup(t); plain != t {
			out = append(out, plain)
		}
	}
	sort.Slice(out, func(i, j int) bool { return len([]rune(out[i])) > len([]rune(out[j])) })
	return out
}

// stripInlineMarkup removes markdown emphasis markers for value matching.
func stripInlineMarkup(s string) string {
	r := strings.NewReplacer("**", "", "*", "", "__", "", "_", "", "==", "")
	return strings.TrimSpace(r.Replace(s))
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

// BandScalesToSquare reports whether the band-scaled grid's step boxes may
// grow into cards (at most 4:5 portrait): a process-flow, whose steps are
// boxes holding a sentence.
// A value-chain's arrows and description rows stop at 1.6x.
func BandScalesToSquare(input *jsonschema.ShapeGridInput) bool {
	return input != nil && input.Source == PatternSourcePrefix+"process-flow"
}

// ComposesSlideBlock reports whether a slide's own grid is placed by the
// composition policy (shapegrid.Grid.Compose): a grid that fills its area's
// bounds. A grid with its own bounds box is placed as a box by
// AlignRelativeBounds, and its rows fill that box.
func ComposesSlideBlock(input *jsonschema.ShapeGridInput) bool {
	return input != nil && input.Bounds == nil
}

// ConvertGridCell converts a single jsonschema.GridCellInput DTO into a shapegrid.Cell.
func ConvertGridCell(c *jsonschema.GridCellInput) shapegrid.Cell {
	cell := shapegrid.Cell{
		ColSpan:     c.ColSpan,
		RowSpan:     c.RowSpan,
		MaxHeight:   c.MaxHeight,
		BleedLeft:   c.BleedLeft,
		BleedRight:  c.BleedRight,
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

func ConvertGridRows(inputRows []jsonschema.GridRowInput) []shapegrid.Row {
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
			cells[j] = ConvertGridCell(c)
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
			Grow:       r.Grow,
			GrowMax:    r.GrowMax,
			Cells:      cells,
			Connector:  connSpec,
			Rule:       r.Rule,
			Band:       r.Band,
		}
	}
	return rows
}

// convertIconSpec converts an icon DTO (a cell's, a shape's or a layer
// shape's) into the icon the resolver and the writer work on; nil stays nil.
func convertIconSpec(in *jsonschema.IconInput) *shapegrid.IconSpec {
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

// convertShapeSpec converts a shape DTO (a cell's own shape or a layer's) into
// the shape the resolver and the writer work on; nil stays nil.
func convertShapeSpec(s *jsonschema.ShapeSpecInput) *shapegrid.ShapeSpec {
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

// GridCanvasScale is the scale a grid resolves at: the slide's size relative
// to the standard slide for a grid a named pattern expanded or the semantic
// compiler built (a regions slide), whose points are designed on that slide;
// 1 for an authored grid, whose points are the author's. It is the grid's
// frame scale (shapegrid.FrameScaleFor) on a slide outside the standard size's
// tolerance, else the canvas scale (go-slide-creator-ttpae, -o9n8u,
// -8gvch). Generation, preflight and the budget estimators all resolve through
// it (SetGridScale), so they agree on the scaled sizes.
func GridCanvasScale(input *jsonschema.ShapeGridInput, slideWidth, slideHeight int64) float64 {
	if f := GridFrameScale(input, slideWidth, slideHeight); f != 1 {
		return f
	}
	if !engineSourced(input) || input.Source == jsonschema.CompilerCellSource {
		return 1
	}
	return shapegrid.CanvasScaleFor(slideWidth, slideHeight)
}

func engineSourced(input *jsonschema.ShapeGridInput) bool {
	return input != nil && (strings.HasPrefix(input.Source, PatternSourcePrefix) || strings.HasPrefix(input.Source, jsonschema.CompilerSourcePrefix))
}

// GridFrameScale is the frame scale of an engine-built grid (1 for an authored
// one or a slide within the standard size's tolerance): the factor its
// reference-frame points are multiplied by.
func GridFrameScale(input *jsonschema.ShapeGridInput, slideWidth, slideHeight int64) float64 {
	if !engineSourced(input) {
		return 1
	}
	return shapegrid.FrameStepScale(shapegrid.FrameScaleFor(slideWidth, slideHeight, input.BodyPt), input.FrameStep)
}

// gridFrameScaleFor is GridFrameScale for a grid whose body size is bodyPt
// (a nested grid takes the slide's from its context).
func gridFrameScaleFor(input *jsonschema.ShapeGridInput, slideWidth, slideHeight int64, bodyPt float64) float64 {
	if !engineSourced(input) {
		return 1
	}
	return shapegrid.FrameStepScale(shapegrid.FrameScaleFor(slideWidth, slideHeight, math.Max(input.BodyPt, bodyPt)), input.FrameStep)
}

// SetGridScale sets the grid's frame scale or canvas scale from the slide size
// (GridCanvasScale): the frame scale replaces the canvas scale.
func SetGridScale(g *shapegrid.Grid, input *jsonschema.ShapeGridInput, slideWidth, slideHeight int64) {
	if f := gridFrameScaleFor(input, slideWidth, slideHeight, g.BodyPt); f != 1 {
		g.FrameScale, g.CanvasScale = f, 0
		return
	}
	g.FrameScale = 0
	g.CanvasScale = GridCanvasScale(input, slideWidth, slideHeight)
}

// GrowsLoneRow reports whether a slide's own grid is one the composition
// policy may grow into the free height (shapegrid.Grid.ComposeGrow): the open
// strip a kpi-Nup pattern expands to, alone on its slide. Its cells are
// unpainted, so the taller row shows as taller dividers around figures that
// keep their size — a filled tile grown the same way is an empty box
// (go-slide-creator-wntyw), and tiles keep their content height.
func GrowsLoneRow(input *jsonschema.ShapeGridInput) bool {
	if !ComposesSlideBlock(input) || !isKPINupGrid(input) || len(input.Rows) != 1 {
		return false
	}
	for _, cell := range input.Rows[0].Cells {
		if cell == nil || cell.Shape == nil || strings.Trim(string(cell.Shape.Fill), `" `) != "none" {
			return false
		}
	}
	return true
}

// isKPINupGrid reports whether grid is the expansion of a kpi-Nup pattern.
func isKPINupGrid(grid *jsonschema.ShapeGridInput) bool {
	return grid != nil && strings.HasPrefix(grid.Source, PatternSourcePrefix) &&
		IsKPINupPattern(strings.TrimPrefix(grid.Source, PatternSourcePrefix))
}

// IsLayerOf reports whether c is a layer stacked in the cell host resolved
// from (host is the cell's own entry, or its first layer when it has none).
func IsLayerOf(c, host shapegrid.ResolvedCell) bool {
	return c.Layer && c.RowIdx == host.RowIdx && c.ColIdx == host.ColIdx
}

// ResolveColumnsDTO parses the JSON columns field and returns percentage widths.
func ResolveColumnsDTO(raw json.RawMessage, rows []jsonschema.GridRowInput) ([]float64, error) {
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

// ScalesToBand reports whether a slide's own grid is one of
// bandScaledPatterns, placed by the composition policy. A process-flow of
// short labels is too: its text steps up the zoom ladder with the taller
// boxes, so a box around one word is a card with display type, not a slab
// (go-slide-creator-yuw4b); the flow is still reported as
// SPARSE_SINGLE_ROW_FLOW, as the content is what is thin.
func ScalesToBand(input *jsonschema.ShapeGridInput) bool {
	if !ComposesSlideBlock(input) || !strings.HasPrefix(input.Source, PatternSourcePrefix) {
		return false
	}
	return bandScaledPatterns[strings.TrimPrefix(input.Source, PatternSourcePrefix)]
}

// ZoomsSlideBlock reports whether a slide's own grid is a full-slide pattern
// exhibit the composition policy scales as a whole when its content is
// sparse (shapegrid.Grid.ComposeZoom, go-slide-creator-cyyiy): rows up to
// 1.6x as tall and type up to two steps larger while it fits, towards 70% of
// the content area. Every pattern is one except those with a growth rule of
// their own — the kpi-Nup rows (GrowsLoneRow) and the single-band flows
// (bandScaledPatterns) — the supporting bands, which stay a band and report
// (SupportingBandPatterns), and the hero statements, whose white space is
// the composition (HeroStatementPatterns).
func ZoomsSlideBlock(input *jsonschema.ShapeGridInput) bool {
	if !ComposesSlideBlock(input) || !strings.HasPrefix(input.Source, PatternSourcePrefix) {
		return false
	}
	name := strings.TrimPrefix(input.Source, PatternSourcePrefix)
	if zoomedBandPatterns[name] {
		return true
	}
	return !IsKPINupPattern(name) && !bandScaledPatterns[name] && SupportingBandPatterns[name] == "" && !HeroStatementPatterns[name]
}

// ZoomsTight reports a zoomed block that takes the zoom's type step without
// its air: one row of quotes, whose top-anchored cells grown to the foot of
// the area left the lower half empty (go-slide-creator-kfmgb).
func ZoomsTight(input *jsonschema.ShapeGridInput) bool {
	return input.Source == PatternSourcePrefix+"quote-cluster" && len(input.Rows) == 1
}

// zoomedBandPatterns are supporting bands that, alone on a slide, are scaled
// as a whole like a full-slide exhibit: a flow of three or four bare labels is
// the whole slide's content, so its band takes the rows and the type step a
// full exhibit takes (go-slide-creator-yuw4b). The other bands (kpi-inline,
// before-after-compact, spectrum) keep their own placement.
var zoomedBandPatterns = map[string]bool{"process-flow-compact": true}

const (
	// SparseFlowMaxAvgChars is the average per-cell text length (label, plus
	// date/body for timelines) below which the row is considered sparse. A flow
	// whose cells average more than this carries enough text to justify the
	// height, so it is left alone.
	SparseFlowMaxAvgChars = 40.0
)
