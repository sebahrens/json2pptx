package shapegrid

import (
	"encoding/json"
	"fmt"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Resolve converts a Grid into a ResolveResult containing resolved cells and
// connectors with absolute EMU coordinates and allocated shape IDs.
func Resolve(grid *Grid, alloc *pptx.ShapeIDAllocator) (*ResolveResult, error) {
	if grid == nil || len(grid.Rows) == 0 {
		return nil, nil
	}
	if _, err := columnRuleIndices(grid.ColRule, len(grid.Columns)); err != nil {
		return nil, err
	}
	if grid.FrameScale > 0 && grid.FrameScale != 1 {
		return resolveFramed(grid, alloc)
	}
	if grid.CanvasScale > 1 {
		if res, ok := resolveCanvas(grid, alloc); ok {
			writeSharedShrink(res.Cells)
			shareCapsTracking(res.Cells)
			trimOpenDividers(res)
			return res, nil
		}
	}
	res, err := resolveDesign(grid, alloc)
	if err == nil && res != nil {
		writeSharedShrink(res.Cells)
		shareCapsTracking(res.Cells)
		trimOpenDividers(res)
	}
	return res, err
}

// resolveDesign resolves a grid at the sizes it carries: through the
// composition policy when that governs it, else as given.
func resolveDesign(grid *Grid, alloc *pptx.ShapeIDAllocator) (*ResolveResult, error) {
	if composable(grid) {
		return resolveComposed(grid, alloc)
	}
	return resolveGrid(grid, alloc, nil)
}

// resolveGrid is Resolve for one grid as given. plan, when set, is the
// composition policy's decision for a sparse block (compose.go): where the
// block goes and which type step its text takes.
func resolveGrid(grid *Grid, alloc *pptx.ShapeIDAllocator, plan *composePlan) (*ResolveResult, error) {

	numCols := len(grid.Columns)
	numRows := len(grid.Rows)

	// Resolve gaps (default: the template gutter, else 8pt). Values are in
	// typographic points.
	defaultGap := 8.0
	if grid.DefaultGapPt > 0 {
		defaultGap = grid.DefaultGapPt
	}
	colGap := grid.ColGap
	if colGap == 0 {
		colGap = defaultGap
	}
	rowGap := grid.RowGap
	if rowGap == 0 {
		rowGap = defaultGap
	}

	gridX := grid.Bounds.X
	gridY := grid.Bounds.Y
	gridW := grid.Bounds.CX
	gridH := grid.Bounds.CY

	// Convert point values to EMU (1pt = 12700 EMU)
	colGapEMU := PtToEMU(colGap)
	rowGapEMU := PtToEMU(rowGap)

	// Available width/height after subtracting gaps
	totalColGap := colGapEMU * int64(numCols-1)
	totalRowGap := rowGapEMU * int64(numRows-1)

	// Guard against gap totals that exceed the grid bounds. Without this,
	// availW/availH go negative and flow through distributeEMU into DrawingML
	// extents as negative cx/cy, producing invalid <a:ext> geometry. A gap
	// total exactly equal to the bounds (including the 0-gap, 0-bounds case
	// used by height-deferred patterns) yields zero — not negative — extents
	// and is left to the existing zero-size handling, so use a strict compare.
	if totalColGap > gridW {
		return nil, fmt.Errorf("shape_grid: total column gap (%d EMU across %d columns at col_gap=%gpt) exceeds grid width (%d EMU); reduce col_gap or the number of columns", totalColGap, numCols, colGap, gridW)
	}
	if totalRowGap > gridH {
		return nil, fmt.Errorf("shape_grid: total row gap (%d EMU across %d rows at row_gap=%gpt) exceeds grid height (%d EMU); reduce row_gap or the number of rows", totalRowGap, numRows, rowGap, gridH)
	}

	availW := gridW - totalColGap
	availH := gridH - totalRowGap

	// Compute absolute column positions and widths (truncation-safe)
	colWidthsEMU := distributeEMU(grid.Columns, availW)
	colXOffsets := make([]int64, numCols)
	x := gridX
	for c := 0; c < numCols; c++ {
		colXOffsets[c] = x
		x += colWidthsEMU[c] + colGapEMU
	}

	// Bounds are authoritative — never shrink. Row heights are distributed
	// using CSS-flex-like semantics within the available height.

	// Resolve row heights
	rowHeights := gridRowHeights(grid, availH)

	rowOverflows := detectRowOverflows(grid.Rows)

	// Compute absolute row positions and heights (truncation-safe). With a
	// non-stretch VAlign, slack left by capped rows is kept and the block is
	// placed inside the bounds instead of re-scaling rows to fill them.
	rowHeightsEMU, blockOffset := layoutRowsEMU(rowHeights, availH, effectiveVAlign(grid))
	if blockOffset == 0 && grid.AnchorY > gridY && effectiveVAlign(grid) != VAlignStretch {
		blockOffset = anchoredTopOffset(rowHeightsEMU, availH, grid.AnchorY-gridY, effectiveVAlign(grid))
	}
	if plan != nil && plan.place {
		var used int64
		for _, h := range rowHeightsEMU {
			used += h
		}
		blockOffset = ComposedTopOffset(used, availH, max(grid.AnchorY-gridY, 0))
	}
	rowYOffsets := make([]int64, numRows)
	y := gridY + blockOffset
	for r := 0; r < numRows; r++ {
		rowYOffsets[r] = y
		y += rowHeightsEMU[r] + rowGapEMU
	}

	fill := &gridFill{
		grid: grid, alloc: alloc,
		numCols: numCols, numRows: numRows,
		colXOffsets: colXOffsets, colWidthsEMU: colWidthsEMU,
		rowYOffsets: rowYOffsets, rowHeightsEMU: rowHeightsEMU,
		// Track which cells are occupied by spans
		occupied: make([][]bool, numRows),
		// rowCellIDs tracks resolved cell IDs per row for connector generation
		rowCellIDs: make([][]int, numRows), // index into cells slice
	}
	for r := range fill.occupied {
		fill.occupied[r] = make([]bool, numCols)
	}
	fill.placeRows()
	cells, accentBars, rowCellIDs := fill.cells, fill.accentBars, fill.rowCellIDs

	accentBars = append(accentBars, resolveColumnRules(grid, cells, colXOffsets, colWidthsEMU, colGapEMU, rowYOffsets, rowHeightsEMU, rowGapEMU, alloc)...)
	bands := resolveRowBands(grid, rowYOffsets, rowHeightsEMU, alloc)
	accentBars = append(accentBars, resolveRowRules(grid, rowYOffsets, rowHeightsEMU, rowGapEMU, alloc)...)
	accentBars = append(accentBars, resolveSideRules(grid, colXOffsets, colWidthsEMU, colGapEMU, rowYOffsets, rowHeightsEMU, alloc)...)
	connectors := resolveRowConnectors(grid, cells, rowCellIDs, rowYOffsets, rowHeightsEMU, alloc)
	links, linkErr := resolveLinks(grid, cells, rowCellIDs, alloc)
	if linkErr != nil {
		return nil, linkErr
	}
	connectors = append(connectors, links...)
	alignFirstColumnText(cells, gridX, grid.TextLeft)
	growPeerText(grid, cells, plan)

	return &ResolveResult{
		Cells:        cells,
		Connectors:   connectors,
		AccentBars:   accentBars,
		Bands:        bands,
		RowOverflows: writtenRowOverflows(rowOverflows, grid, cells),
		Composed:     plan != nil && plan.place,
	}, nil
}

// appendComposite appends the two halves of a composite cell: the text shape
// and the sub-diagram, which share the cell's row and column so downstream
// consumers can group them.
func appendComposite(cells []ResolvedCell, cell Cell, cellRect pptx.RectEmu, r, col int, alloc *pptx.ShapeIDAllocator) []ResolvedCell {
	textRect, diagRect := splitCompositeBounds(cellRect, cell.Composite)
	textRC := ResolvedCell{
		Kind:       CellKindShape,
		Bounds:     textRect,
		CellBounds: textRect,
		ID:         alloc.Alloc(),
		RowIdx:     r,
		ColIdx:     col,
		Group:      cell.Group,
		ShapeSpec:  cell.Composite.Text,
	}
	diagRC := ResolvedCell{
		Kind:        CellKindDiagram,
		Bounds:      diagRect,
		CellBounds:  diagRect,
		ID:          alloc.Alloc(),
		RowIdx:      r,
		ColIdx:      col,
		Group:       cell.Group,
		DiagramSpec: cell.Composite.SubDiagram,
	}
	return append(cells, textRC, diagRC)
}

// newAccentBar is the resolved accent bar of a cell occupying cellRect.
func newAccentBar(cellRect pptx.RectEmu, spec *AccentBarSpec, alloc *pptx.ShapeIDAllocator) ResolvedAccentBar {
	return ResolvedAccentBar{
		Bounds: accentBarBounds(cellRect, spec),
		ID:     alloc.Alloc(),
		Spec:   spec,
	}
}

// setCellKind gives rc the kind and spec of what cell holds.
func setCellKind(rc *ResolvedCell, cell Cell, hasShapeWithIcon bool) {
	if cell.Placeholder {
		// Bounds-only placeholder for a caller-managed sub-grid.
		// Emit a ResolvedCell with no spec; renderer skips XML emission.
		rc.Kind = CellKindSubGrid
	} else if cell.Image != nil {
		rc.Kind = CellKindImage
		rc.ImageSpec = cell.Image
	} else if cell.DiagramSpec != nil {
		rc.Kind = CellKindDiagram
		rc.DiagramSpec = cell.DiagramSpec
	} else if hasShapeWithIcon {
		// Shape with icon overlay: shape stretches to fill the cell,
		// icon is contained (square) within the shape bounds, scaled down.
		rc.Kind = CellKindShape
		rc.ShapeSpec = cell.Shape
		rc.IconSpec = cell.Icon
		hasText := cell.Shape != nil && hasNonEmptyText(cell.Shape.Text)
		layout := iconOverlayBounds(cell.Icon, rc.Bounds, hasText)
		rc.IconBounds = layout.Bounds
		rc.TextInsets = layout.TextInsets
	} else if cell.Icon != nil {
		rc.Kind = CellKindIcon
		rc.IconSpec = cell.Icon
	} else if cell.TableSpec != nil {
		rc.Kind = CellKindTable
		rc.TableSpec = cell.TableSpec
	} else {
		rc.Kind = CellKindShape
		rc.ShapeSpec = cell.Shape
	}
}

// detectRowOverflows reports the rows whose content exceeds max_height.
func detectRowOverflows(rows []Row) []RowOverflow {
	var overflows []RowOverflow
	for i, row := range rows {
		if row.MaxHeight <= 0 {
			continue
		}
		contentEMU := estimateRowTextHeightEMU(row)
		contentPt := float64(contentEMU) / types.EMUPerPoint
		if contentPt > row.MaxHeight {
			overflows = append(overflows, RowOverflow{
				RowIndex:    i,
				ContentPt:   contentPt,
				MaxHeightPt: row.MaxHeight,
			})
		}
	}
	return overflows
}

// gridFill is the state of placing a grid's cells on its resolved column and
// row positions: which positions spans have taken, and the cells, accent bars
// and per-row cell indices placed so far.
type gridFill struct {
	grid                       *Grid
	alloc                      *pptx.ShapeIDAllocator
	numCols, numRows           int
	colXOffsets, colWidthsEMU  []int64
	rowYOffsets, rowHeightsEMU []int64
	occupied                   [][]bool
	cells                      []ResolvedCell
	accentBars                 []ResolvedAccentBar
	rowCellIDs                 [][]int
}

// placeRows walks the rows and places each cell at the next column no span
// has taken.
func (f *gridFill) placeRows() {
	for r, row := range f.grid.Rows {
		col := 0
		for _, cell := range row.Cells {
			// Skip occupied cells (from previous row_span)
			for col < f.numCols && f.occupied[r][col] {
				col++
			}
			if col >= f.numCols {
				break
			}

			colSpan := cell.ColSpan
			if colSpan < 1 {
				colSpan = 1
			}
			rowSpan := cell.RowSpan
			if rowSpan < 1 {
				rowSpan = 1
			}

			// Mark spanned cells as occupied
			for dr := 0; dr < rowSpan && r+dr < f.numRows; dr++ {
				for dc := 0; dc < colSpan && col+dc < f.numCols; dc++ {
					f.occupied[r+dr][col+dc] = true
				}
			}

			// An empty spacer cell renders nothing but still claims its
			// col_span × row_span footprint, so later cells land where the
			// author placed them (go-slide-creator-s1uvj.38).
			if cell.hasContent() {
				f.placeCell(r, col, cell, colSpan, rowSpan)
			}
			col += colSpan
		}
	}
}

// cellShapeRect is the rectangle the cell's own shape takes inside cellRect:
// fitted, then grown by its top and left bleed and shrunk by its insets.
func cellShapeRect(cell Cell, cellRect pptx.RectEmu, fitMode FitMode) pptx.RectEmu {
	shapeRect := ApplyFitMode(fitMode, cellRect)
	if bleed := PtToEMU(cell.BleedTop); bleed > 0 {
		shapeRect.Y -= bleed
		shapeRect.CY += bleed
	}
	if top, bottom := PtToEMU(cell.InsetTop), PtToEMU(cell.InsetBottom); (top > 0 || bottom > 0) && top >= 0 && bottom >= 0 && top+bottom < shapeRect.CY {
		shapeRect.Y += top
		shapeRect.CY -= top + bottom
	}
	if bleed := chevronBleedEMU(cell.Shape, PtToEMU(cell.BleedLeft), shapeRect.CX, shapeRect.CY); bleed > 0 {
		shapeRect.X -= bleed
		shapeRect.CX += bleed
	}
	if bleed := PtToEMU(cell.BleedRight); bleed > 0 {
		shapeRect.CX += bleed
	}
	return shapeRect
}

// cellRect is the rectangle of the cell at row r, column col spanning colSpan
// columns and rowSpan rows, centred in its row when it is capped in height.
func (f *gridFill) cellRect(r, col int, cell Cell, colSpan, rowSpan int) pptx.RectEmu {
	// Compute cell bounds
	cellX := f.colXOffsets[col]
	cellY := f.rowYOffsets[r]

	// Width: sum of spanned columns + gaps between them
	endCol := col + colSpan - 1
	if endCol >= f.numCols {
		endCol = f.numCols - 1
	}
	cellW := (f.colXOffsets[endCol] + f.colWidthsEMU[endCol]) - cellX

	// Height: sum of spanned rows + gaps between them
	endRow := r + rowSpan - 1
	if endRow >= f.numRows {
		endRow = f.numRows - 1
	}
	cellH := (f.rowYOffsets[endRow] + f.rowHeightsEMU[endRow]) - cellY

	cellRect := pptx.RectEmu{
		X: cellX, Y: cellY, CX: cellW, CY: cellH,
	}
	if cell.MaxHeight > 0 {
		maxH := PtToEMU(cell.MaxHeight)
		if maxH < cellRect.CY {
			cellRect.Y += (cellRect.CY - maxH) / 2
			cellRect.CY = maxH
		}
	}
	return cellRect
}

// placeCell resolves one cell that holds content at row r, column col.
func (f *gridFill) placeCell(r, col int, cell Cell, colSpan, rowSpan int) {
	cellRect := f.cellRect(r, col, cell, colSpan, rowSpan)

	// Icons and images default to contain mode to preserve aspect ratio.
	// Shapes and tables keep the default stretch behavior.
	// Exception: shape+icon combos keep shape at stretch and contain the icon separately.
	fitMode := cell.Fit
	hasShapeWithIcon := cell.Shape != nil && cell.Icon != nil
	if fitMode == FitStretch && !hasShapeWithIcon && (cell.Icon != nil || cell.Image != nil) {
		fitMode = FitContain
	}

	if cell.Composite != nil {
		// Composite cell: split the cell rectangle into a text portion
		// and a sub-diagram portion. Emit two ResolvedCells sharing the
		// same RowIdx/ColIdx so downstream consumers can group them.
		f.rowCellIDs[r] = append(f.rowCellIDs[r], len(f.cells))
		// The diagram half is appended separately but is not registered
		// as a separate connector anchor — connector targeting uses the
		// outer cell index of the composite's text shape.
		f.cells = appendComposite(f.cells, cell, cellRect, r, col, f.alloc)

		// Generate accent bar relative to the outer cell rect (single bar spans both halves).
		if cell.AccentBar != nil {
			f.accentBars = append(f.accentBars, newAccentBar(cellRect, cell.AccentBar, f.alloc))
		}
		return
	}

	shapeRect := cellShapeRect(cell, cellRect, fitMode)
	if cell.Shape == nil && cell.TableSpec == nil && cell.Icon == nil && cell.Image == nil && cell.DiagramSpec == nil && !cell.Placeholder {
		// A cell of layers only: a transparent canvas, and so not a
		// connector or link endpoint.
		f.cells = appendLayers(f.cells, cell, shapeRect, cellRect, r, col, f.alloc)
		if cell.AccentBar != nil {
			f.accentBars = append(f.accentBars, newAccentBar(cellRect, cell.AccentBar, f.alloc))
		}
		return
	}
	rc := ResolvedCell{
		Bounds:     shapeRect,
		CellBounds: cellRect,
		ID:         f.alloc.Alloc(),
		RowIdx:     r,
		ColIdx:     col,
		Group:      cell.Group,
	}
	setCellKind(&rc, cell, hasShapeWithIcon)
	f.rowCellIDs[r] = append(f.rowCellIDs[r], len(f.cells))
	f.cells = append(f.cells, rc)
	f.cells = appendLayers(f.cells, cell, shapeRect, cellRect, r, col, f.alloc)

	// Generate accent bar if specified
	if cell.AccentBar != nil {
		f.accentBars = append(f.accentBars, newAccentBar(cellRect, cell.AccentBar, f.alloc))
	}
}

// growPeerText sets the text of the resolved cells at the type step the grid's
// scale mode and composition plan give it. Text grows per peer group, not per
// cell (go-slide-creator-riyh7): each shape measures how far its own text may
// grow, peers take the smallest of those answers, and only then are the sizes
// written.
func growPeerText(grid *Grid, cells []ResolvedCell, plan *composePlan) {
	growth := make([]peerGrowth, len(cells))
	for i := range cells {
		cell := &cells[i]
		growth[i].scale = 1
		if cell.Kind == CellKindTable {
			cell.TypeScale = grid.TypeScale
			cell.BodyPt = grid.BodyPt
		}
		if cell.Kind == CellKindShape && cell.ShapeSpec != nil {
			mode := cell.ShapeSpec.TypeScale
			if mode == "" {
				mode = grid.TypeScale
			}
			if plan != nil && len(plan.sizes) > 0 && !holdsTextSizes(mode) {
				stepped := stepShapeText(cell.ShapeSpec, plan.sizes, grid.KeepTextSizes, plan.figureGrowth(), plan.figureCap())
				stepFit(plan, cell.ShapeSpec, stepped, cell.Bounds, cell.TextInsets)
				cell.ShapeSpec = stepped
			}
			// Under FitTree the pass owns growth: one global scale, not a
			// per-cell answer.
			if mode != "" && !holdsTextSizes(mode) && !grid.FitTree {
				growth[i].scale, growth[i].paras = shapeGrowScale(cell.ShapeSpec, cell.Bounds, cell.TextInsets, mode, grid.Bounds.CX >= wideGridEMU, grid.BodyPt, grid.KeepTextSizes)
			}
		}
	}
	sharePeerGrowth(cells, growth)
	grid.Peers.hold(cells, growth)
	if grid.MeasurePeers {
		recordPeerGrowth(cells, growth)
	}
	for i := range cells {
		cell := &cells[i]
		if cell.Kind == CellKindShape && cell.ShapeSpec != nil {
			cell.ShapeSpec = writeGrownText(cell.ShapeSpec, growth[i].paras, growth[i].scale)
			if !grid.KeepTextSizes {
				cell.ShapeSpec = snapShapeTextToScale(cell.ShapeSpec, plan.zoomHeadingPt(), grid.fitKeep)
			}
			if grid.canvasText > 1 {
				cell.ShapeSpec = canvasShapeText(cell.ShapeSpec, grid.canvasText, grid.canvasKeep)
			}
		}
	}
	grid.Peers.shareBodySizes(cells)
	shareRowAutofitScale(cells)
	holdPeerShrink(cells)
}

// appendLayers resolves cell's layers into fitted, the rectangle the cell's own
// shape gets, and appends them in order: each is a shape entry that shares the
// cell's row and column and draws after what is already in cells.
func appendLayers(cells []ResolvedCell, cell Cell, fitted, cellRect pptx.RectEmu, r, col int, alloc *pptx.ShapeIDAllocator) []ResolvedCell {
	for i, layer := range cell.Layers {
		if layer.Shape == nil {
			continue
		}
		rc := ResolvedCell{
			Kind:       CellKindShape,
			Bounds:     layer.Frame.Rect(fitted),
			CellBounds: cellRect,
			ID:         alloc.Alloc(),
			RowIdx:     r,
			ColIdx:     col,
			Group:      cell.Group,
			ShapeSpec:  layer.Shape,
			Layer:      true,
			LayerIdx:   i,
			LayerName:  layer.Name,
		}
		if layer.Icon != nil {
			// The icon overlay of a cell shape, in the layer's frame.
			layout := iconOverlayBounds(layer.Icon, rc.Bounds, hasNonEmptyText(layer.Shape.Text))
			rc.IconSpec = layer.Icon
			rc.IconBounds = layout.Bounds
			rc.TextInsets = layout.TextInsets
		}
		cells = append(cells, rc)
	}
	return cells
}

// writtenRowOverflows drops the row overflows the writer contradicts. A row's
// overflow is first estimated from its paragraphs at one line-height factor,
// before the row is placed; the writer measures the same text in its face, at
// the cell's resolved bounds, to decide whether it stores a shrink. When every
// text cell of the row is an autofit body the writer stores unshrunk there,
// the text fits and the estimate is wrong: a kpi-4up row its pattern had
// sized to the writer's own fit (107pt) was reported as needing 119pt, with a
// split / taller-row fix for a slide that was half empty
// (go-slide-creator-18dqh, journey g-A10). A row with a cell the writer cannot
// vouch for (no autofit, unreadable text, a spanning cell) keeps the estimate.
func writtenRowOverflows(overflows []RowOverflow, grid *Grid, cells []ResolvedCell) []RowOverflow {
	if len(overflows) == 0 {
		return overflows
	}
	kept := overflows[:0:0]
	for _, ro := range overflows {
		if !rowTextWrittenUnshrunk(grid, cells, ro.RowIndex) {
			kept = append(kept, ro)
		}
	}
	return kept
}

// isRowText reports whether c is a text shape of row r that the row's height
// estimate read: the cell's own shape, not a layer stacked in it.
func (c *ResolvedCell) isRowText(r int) bool {
	return !c.Layer && c.RowIdx == r && c.Kind == CellKindShape && c.ShapeSpec != nil && len(c.ShapeSpec.Text) > 0
}

// rowTextWrittenUnshrunk reports whether row r holds text and the writer
// stores every text cell of it with no autofit shrink at its resolved bounds.
func rowTextWrittenUnshrunk(grid *Grid, cells []ResolvedCell, r int) bool {
	if r < 0 || r >= len(grid.Rows) {
		return false
	}
	for _, c := range grid.Rows[r].Cells {
		// The estimate skips spanning cells; so does this check, but a text
		// cell the resolver did not emit as a shape (a composite, a nested
		// grid) is not one the writer can vouch for.
		if c.RowSpan > 1 || c.BleedTop > 0 {
			continue
		}
		if c.Shape != nil && len(c.Shape.Text) > 0 && (c.Composite != nil || c.Placeholder) {
			return false
		}
	}
	measured := 0
	for i := range cells {
		c := &cells[i]
		if !c.isRowText(r) {
			continue
		}
		// The claim is about the row at its cap. A stretched grid resolves a
		// capped row taller than the cap; that the text fits there says
		// nothing about the max_height the author wrote.
		if c.Bounds.CY > PtToEMU(grid.Rows[r].MaxHeight+1) {
			return false
		}
		tb, err := ResolveTextInput(c.ShapeSpec.Text)
		if err != nil || tb == nil || tb.AutoFit != "normAutofit" {
			return false
		}
		// A box too short for one line inside its margins has no text area
		// for the writer to measure: it reports no shrink for that too.
		largest := 0
		for _, p := range tb.Paragraphs {
			for _, run := range p.Runs {
				largest = max(largest, run.FontSize)
			}
		}
		margins := tb.Insets[1] + tb.Insets[3] + c.TextInsets[1] + c.TextInsets[3]
		if margins == 0 {
			margins = 2 * PtToEMU(pptx.ShapeTextInsetPt)
		}
		if largest <= 0 || c.Bounds.CY < margins+PtToEMU(float64(largest)/100) {
			return false
		}
		if canvasAutofit(c) < 1-canvasAutofitSlack {
			return false
		}
		measured++
	}
	return measured > 0
}

// MaxColumns is the largest explicit shape_grid column count (numeric
// `columns`) or percentage-array length accepted. The widest shipped pattern
// grid uses 15 tracks; 24 leaves room for dense authored grids while keeping
// an absurd count (columns: 9223372036854775807, 1e308, 50000000) from
// panicking in makeslice or allocating hundreds of MB before any other check
// runs (go-slide-creator-4kq5m).
const MaxColumns = 24

// ColumnCount validates a numeric shape_grid `columns` value, as decoded from
// JSON into a float64, and converts it to an int. It rejects NaN, infinities,
// fractions and counts outside 1..MaxColumns BEFORE the int conversion, which
// saturates (1e308 becomes MaxInt64) and so cannot be checked afterwards.
func ColumnCount(n float64) (int, error) {
	if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
		return 0, fmt.Errorf("shape_grid: columns must be a whole number from 1 to %d, got %v; use an integer (e.g. 3) for equal columns, or an array of percentages (e.g. [30, 40, 30])", MaxColumns, n)
	}
	if n < 1 {
		return 0, fmt.Errorf("shape_grid: columns must be from 1 to %d, got %v; set columns to a positive integer (e.g. 3) for equal-width columns", MaxColumns, n)
	}
	if n > MaxColumns {
		return 0, fmt.Errorf("shape_grid: columns must be from 1 to %d, got %v; split a wider grid across slides", MaxColumns, n)
	}
	return int(n), nil
}

// ResolveColumns parses column specifications and returns percentage widths.
// It accepts either a count (equal split) or an explicit array of percentages.
// If columns is nil, it infers the column count from the maximum cell count across rows.
func ResolveColumns(columns interface{}, rowCellCounts []int) ([]float64, error) {
	switch v := columns.(type) {
	case nil:
		maxCols := 0
		for _, n := range rowCellCounts {
			if n > maxCols {
				maxCols = n
			}
		}
		if maxCols == 0 {
			return nil, fmt.Errorf("shape_grid: no cells defined; add cells with a \"shape\", \"table\", \"icon\", or \"image\" key to at least one row")
		}
		return equalSplit(maxCols), nil
	case int:
		if v < 1 {
			return nil, fmt.Errorf("shape_grid: columns must be >= 1, got %d; set columns to a positive integer (e.g. 3) for equal-width columns", v)
		}
		if v > MaxColumns {
			return nil, fmt.Errorf("shape_grid: columns must be from 1 to %d, got %d; split a wider grid across slides", MaxColumns, v)
		}
		return equalSplit(v), nil
	case []float64:
		if len(v) == 0 {
			return nil, fmt.Errorf("shape_grid: columns array must not be empty; provide percentage widths (e.g. [30, 40, 30]) or use a number for equal columns")
		}
		if len(v) > MaxColumns {
			return nil, fmt.Errorf("shape_grid: columns array has %d entries; at most %d columns are supported", len(v), MaxColumns)
		}
		return v, nil
	default:
		return nil, fmt.Errorf("shape_grid: columns must be a number or array of numbers; use an integer (e.g. 3) for equal columns, or an array of percentages (e.g. [30, 40, 30])")
	}
}

// resolveRowHeights returns percentage heights for each row, summing to ~100.
// It uses CSS-flex-like semantics:
//  1. Fixed rows (Height > 0): percentage allocated directly.
//  2. Auto-height rows (AutoHeight): estimated from content, clamped by min/max.
//  3. Flex rows (Height == 0, !AutoHeight): remaining space distributed
//     proportionally by Flex factor (default 1).
//
// MinHeight and MaxHeight (in points) are applied after initial allocation.
// availHeightEMU is the available grid height in EMU (after gaps).
func resolveRowHeights(rows []Row, availHeightEMU int64) []float64 {
	return resolveRowHeightsFill(rows, availHeightEMU, 100)
}

// gridRowHeights resolves a grid's row heights, sharing the grow slack only up
// to the grid's GrowFill (a fraction of the bounds, row gaps included).
func gridRowHeights(grid *Grid, availHeightEMU int64) []float64 {
	ceiling := 100.0
	if f := grid.GrowFill; f > 0 && f < 1 && availHeightEMU > 0 {
		gaps := float64(PtToEMU(effectiveRowGap(grid)) * int64(max(len(grid.Rows)-1, 0)))
		ceiling = (f*(float64(availHeightEMU)+gaps) - gaps) / float64(availHeightEMU) * 100
	}
	return resolveRowHeightsFill(grid.Rows, availHeightEMU, ceiling)
}

// resolveRowHeightsFill is resolveRowHeights with the rows' grow slack shared
// only until they total ceilingPct of the available height.
func resolveRowHeightsFill(rows []Row, availHeightEMU int64, ceilingPct float64) []float64 {
	n := len(rows)
	heights := make([]float64, n)
	if n == 0 || availHeightEMU <= 0 {
		return heights
	}

	classes := classifyRows(rows, heights, availHeightEMU)

	// Apply min/max constraints to auto-height rows.
	for i, row := range rows {
		if classes[i] == rowClassAuto {
			heights[i] = clampHeightPct(heights[i], row.MinHeight, row.MaxHeight, availHeightEMU)
		}
	}

	// Sum non-flex allocations.
	var nonFlexPct float64
	for i, h := range heights {
		if classes[i] != rowClassFlex {
			nonFlexPct += h
		}
	}

	// Distribute remaining space to flex rows proportionally.
	distributeFlex(rows, classes, heights, 100.0-nonFlexPct)

	// Apply min/max constraints to flex rows with iterative clamping.
	clampFlexRows(rows, classes, heights, availHeightEMU)

	reserveMinHeightRows(rows, heights, availHeightEMU)
	distributeGrow(rows, heights, availHeightEMU, ceilingPct)
	return heights
}

// distributeGrow is the grid's one slack step: after every row has its
// natural size, the height still unclaimed (up to ceilingPct, 100 unless the
// grid sets GrowFill, minus the rows) is shared
// among the rows that declare Grow, in proportion to Grow, each growing no
// further than GrowMax points (0 = uncapped). A row that reaches its cap
// drops out and its unused share goes to the others. Slack no row can take
// stays slack. Rows without Grow, and grids without any, are untouched.
func distributeGrow(rows []Row, heights []float64, availHeightEMU int64, ceilingPct float64) {
	var total, weight float64
	open := make([]bool, len(rows))
	for i, h := range heights {
		total += h
		if rows[i].Grow > 0 {
			open[i] = true
			weight += rows[i].Grow
		}
	}
	slack := ceilingPct - total
	for slack > 1e-9 && weight > 0 {
		// A row whose proportional share would pass its cap is pinned at the
		// cap first; the rest of the slack is then re-shared.
		pinned := false
		for i := range rows {
			if !open[i] {
				continue
			}
			limit := ptToPct(rows[i].GrowMax, availHeightEMU)
			if limit > 0 && heights[i]+slack*rows[i].Grow/weight > limit {
				slack -= math.Max(limit-heights[i], 0)
				heights[i] = math.Max(limit, heights[i])
				weight -= rows[i].Grow
				open[i] = false
				pinned = true
				break
			}
		}
		if pinned {
			continue
		}
		for i := range rows {
			if open[i] {
				heights[i] += slack * rows[i].Grow / weight
			}
		}
		return
	}
}

// reserveMinHeightRows handles an over-committed grid (allocations above
// 100%). Layout would otherwise scale every row down proportionally, taking a
// row held at its point min_height below that minimum — a pinned 22pt date
// row written at 21.5pt stored its 12pt labels at 98% autofit, below the body
// floor (go-slide-creator-n1muf). Rows at their minimum keep it; the deficit
// comes out of the other rows. When the minimums alone exceed the grid, the
// proportional scale-down is left unchanged.
func reserveMinHeightRows(rows []Row, heights []float64, availHeightEMU int64) {
	var total, reserved, rest float64
	atMin := make([]bool, len(rows))
	for i, h := range heights {
		total += h
		if minPct := ptToPct(rows[i].MinHeight, availHeightEMU); minPct > 0 && h <= minPct+1e-9 {
			atMin[i] = true
			reserved += h
		} else {
			rest += h
		}
	}
	if total <= 100+1e-6 || reserved == 0 || rest <= 0 || reserved >= 100 {
		return
	}
	scale := (100 - reserved) / rest
	for i := range heights {
		if !atMin[i] {
			heights[i] *= scale
		}
	}
}

// rowClass identifies how a row's height is determined.
type rowClass int

const (
	rowClassFixed rowClass = iota
	rowClassAuto
	rowClassFlex
)

// classifyRows assigns a class to each row and sets initial heights.
func classifyRows(rows []Row, heights []float64, availHeightEMU int64) []rowClass {
	classes := make([]rowClass, len(rows))
	for i, row := range rows {
		switch {
		case row.Height > 0:
			classes[i] = rowClassFixed
			heights[i] = row.Height
		case row.AutoHeight:
			classes[i] = rowClassAuto
			heights[i] = estimateRowHeightPct(row, availHeightEMU)
		default:
			classes[i] = rowClassFlex
		}
	}
	return classes
}

// effectiveFlex returns the flex factor for a row, defaulting to 1.
func effectiveFlex(row Row) float64 {
	if row.Flex > 0 {
		return row.Flex
	}
	return 1
}

// distributeFlex assigns remaining percentage space to flex rows proportionally.
func distributeFlex(rows []Row, classes []rowClass, heights []float64, remainingPct float64) {
	if remainingPct < 0 {
		remainingPct = 0
	}
	var totalFlex float64
	for i := range rows {
		if classes[i] == rowClassFlex {
			totalFlex += effectiveFlex(rows[i])
		}
	}
	if totalFlex > 0 {
		for i := range rows {
			if classes[i] == rowClassFlex {
				heights[i] = remainingPct * effectiveFlex(rows[i]) / totalFlex
			}
		}
	}
}

// clampFlexRows iteratively applies min/max constraints to flex rows,
// redistributing freed space among unclamped flex rows.
func clampFlexRows(rows []Row, classes []rowClass, heights []float64, availHeightEMU int64) {
	for iter := 0; iter < len(rows); iter++ {
		clamped := false
		var flexTotal float64
		for i := range rows {
			if classes[i] != rowClassFlex {
				continue
			}
			minPct := ptToPct(rows[i].MinHeight, availHeightEMU)
			maxPct := ptToPct(rows[i].MaxHeight, availHeightEMU)
			if minPct > 0 && heights[i] < minPct {
				heights[i] = minPct
				classes[i] = rowClassFixed
				clamped = true
			} else if maxPct > 0 && heights[i] > maxPct {
				heights[i] = maxPct
				classes[i] = rowClassFixed
				clamped = true
			} else {
				flexTotal += effectiveFlex(rows[i])
			}
		}
		if !clamped {
			break
		}
		// Recalculate remaining space (only count non-flex rows).
		var fixedPct float64
		for i, h := range heights {
			if classes[i] != rowClassFlex {
				fixedPct += h
			}
		}
		distributeFlex(rows, classes, heights, 100.0-fixedPct)
	}
}

// clampHeightPct applies min/max point constraints to a percentage height.
func clampHeightPct(pct, minPt, maxPt float64, availHeightEMU int64) float64 {
	if minPt > 0 {
		minPct := ptToPct(minPt, availHeightEMU)
		if pct < minPct {
			pct = minPct
		}
	}
	if maxPt > 0 {
		maxPct := ptToPct(maxPt, availHeightEMU)
		if pct > maxPct {
			pct = maxPct
		}
	}
	return pct
}

// ptToPct converts a point value to a percentage of available height.
func ptToPct(pt float64, availHeightEMU int64) float64 {
	if pt <= 0 || availHeightEMU <= 0 {
		return 0
	}
	return (pt * types.EMUPerPoint) / float64(availHeightEMU) * 100.0
}

// estimateRowTextHeightEMU returns the maximum text height across all cells
// in a row, in EMU. Used for overflow detection.
//
// It is the height the row must offer for the writer to keep every cell's text
// at its written size: a single-line cell only needs its line, because the
// writer clamps the margin of a shape too short for one line plus the margin
// (pptx.EffectiveTextInsets); a multi-line cell needs its lines plus the full
// margin.
// rowRuleFill is a row rule's fill: dk1 at 30% opacity.
var rowRuleFill = json.RawMessage(`{"color":"dk1","alpha":30}`)

// sideRuleFill is a side rule's fill: the theme's second text colour, solid,
// so the border of a panel reads against both the panel's tint and the ground
// (go-slide-creator-kcqsd). tx2 follows the master's colour map, so it is
// light on a dark master. Grid.SideRuleFill replaces it where the caller has
// measured the theme.
var sideRuleFill = json.RawMessage(`"tx2"`)

// resolveSideRules returns the vertical hairlines of rows whose Rule is
// "sides": solid rules (SideRulePt, the theme's tx2) one at the left edge of the first column, one centred in each column
// gap (neighbours share it) and one at the right edge of the last column, each
// as tall as the row. They frame the panels under a row of chevrons as distinct
// columns (go-slide-creator-hy3ro); like row rules they take no space.
func resolveSideRules(grid *Grid, colX, colW []int64, colGapEMU int64, rowY, rowH []int64, alloc *pptx.ShapeIDAllocator) []ResolvedAccentBar {
	thick := PtToEMU(SideRulePt)
	fill := grid.SideRuleFill
	if len(fill) == 0 {
		fill = sideRuleFill
	}
	var out []ResolvedAccentBar
	for r, row := range grid.Rows {
		if row.Rule != RowRuleSides || r >= len(rowH) || len(colX) == 0 || rowH[r] <= 0 {
			continue
		}
		last := len(colX) - 1
		xs := []int64{colX[0]}
		for i := 0; i < last; i++ {
			xs = append(xs, colX[i]+colW[i]+colGapEMU/2-thick/2)
		}
		xs = append(xs, colX[last]+colW[last]-thick)
		for _, x := range xs {
			out = append(out, ResolvedAccentBar{
				Decorative: true,
				Bounds:     pptx.RectEmu{X: x, Y: rowY[r], CX: thick, CY: rowH[r]},
				ID:         alloc.Alloc(),
				Spec:       &AccentBarSpec{Fill: fill, Width: SideRulePt},
				SideRule:   true,
			})
		}
	}
	return out
}

// resolveRowRules returns the full-width hairlines of rows that ask for one
// (Row.Rule), centred in the gap above / below the row. They are emitted as
// accent bars: a filled rectangle with no outline that belongs to no cell.
func resolveRowRules(grid *Grid, rowY, rowH []int64, rowGapEMU int64, alloc *pptx.ShapeIDAllocator) []ResolvedAccentBar {
	thick := PtToEMU(RowRulePt)
	var out []ResolvedAccentBar
	add := func(centreY int64) {
		out = append(out, ResolvedAccentBar{Decorative: true,
			Bounds: pptx.RectEmu{X: grid.Bounds.X, Y: centreY - thick/2, CX: grid.Bounds.CX, CY: thick},
			ID:     alloc.Alloc(),
			Spec:   &AccentBarSpec{Fill: rowRuleFill, Width: RowRulePt},
		})
	}
	for r, row := range grid.Rows {
		if row.Rule == "above" || row.Rule == "both" {
			add(rowY[r] - rowGapEMU/2)
		}
		if row.Rule == "below" || row.Rule == "both" {
			add(rowY[r] + rowH[r] + rowGapEMU/2)
		}
	}
	return out
}

// resolveRowBands returns the band of every row that asks for one (Row.Band):
// a filled rectangle with no outline, as wide as the grid and as tall as the
// row. A band with no visible fill is not drawn.
func resolveRowBands(grid *Grid, rowY, rowH []int64, alloc *pptx.ShapeIDAllocator) []ResolvedAccentBar {
	var out []ResolvedAccentBar
	for r, row := range grid.Rows {
		if !isVisibleFill(row.Band) || rowH[r] <= 0 {
			continue
		}
		out = append(out, ResolvedAccentBar{
			Bounds: pptx.RectEmu{X: grid.Bounds.X, Y: rowY[r], CX: grid.Bounds.CX, CY: rowH[r]},
			ID:     alloc.Alloc(),
			Spec:   &AccentBarSpec{Fill: row.Band},
		})
	}
	return out
}

func estimateRowTextHeightEMU(row Row) int64 {
	var maxH int64
	for _, cell := range row.Cells {
		// A cell that spans rows is as tall as all of them: this row's
		// max_height does not bound its text.
		if cell.RowSpan > 1 || cell.BleedTop > 0 {
			continue
		}
		h, lines, padEMU := cellTextEstimateEMU(cell)
		if lines == 1 {
			h -= padEMU
		}
		if h > maxH {
			maxH = h
		}
	}
	return maxH
}

// estimateRowHeightPct estimates the percentage of grid height needed for a row
// based on the text content of its cells. It examines each cell's text to count
// lines and font size, then converts to a percentage of the available grid height.
func estimateRowHeightPct(row Row, availHeightEMU int64) float64 {
	if availHeightEMU <= 0 {
		return 10 // fallback minimum
	}

	var maxHeightEMU int64
	for _, cell := range row.Cells {
		h := estimateCellTextHeightEMU(cell)
		if h > maxHeightEMU {
			maxHeightEMU = h
		}
	}

	if maxHeightEMU == 0 {
		maxHeightEMU = int64(20 * types.EMUPerPoint) // 20pt fallback
	}

	pct := float64(maxHeightEMU) / float64(availHeightEMU) * 100.0

	// Clamp to reasonable range
	if pct < 8 {
		pct = 8
	}
	if pct > 80 {
		pct = 80
	}
	return pct
}

// estimateCellTextHeightEMU returns an estimated height in EMU for the text
// content of a cell. It parses the shape's text JSON to count lines and
// determine font size.
func estimateCellTextHeightEMU(cell Cell) int64 {
	h, _, _ := cellTextEstimateEMU(cell)
	return h
}

// cellTextEstimateEMU is estimateCellTextHeightEMU with the explicit line
// count and the top+bottom margin it includes.
func cellTextEstimateEMU(cell Cell) (heightEMU int64, lines int, padEMU int64) {
	if cell.Shape == nil || len(cell.Shape.Text) == 0 {
		return 0, 0, 0
	}

	// Try string shorthand
	var s string
	if err := json.Unmarshal(cell.Shape.Text, &s); err == nil {
		n := strings.Count(s, "\n") + 1
		return textHeightEMU(n, 11, 0, 0), n, int64(textShapePaddingPt * types.EMUPerPoint)
	}

	// Object form, in either the single-content or the paragraphs variant.
	var obj struct {
		Content     string   `json:"content"`
		Size        float64  `json:"size"`
		InsetTop    *float64 `json:"inset_top"`
		InsetBottom *float64 `json:"inset_bottom"`
		Paragraphs  []struct {
			Content    string  `json:"content"`
			Size       float64 `json:"size"`
			SpaceAfter float64 `json:"space_after"`
		} `json:"paragraphs"`
	}
	if err := json.Unmarshal(cell.Shape.Text, &obj); err != nil {
		return 0, 0, 0
	}
	// Each side is the uniform shape margin unless the author set it
	// (shapeTextInsets); counting both an explicit inset and the default once
	// reported phantom overflow on every conforming row (go-slide-creator-csclk.112).
	padPt := 0.0
	for _, v := range []*float64{obj.InsetTop, obj.InsetBottom} {
		if v != nil && *v >= 0 {
			padPt += *v
		} else {
			padPt += pptx.ShapeTextInsetPt
		}
	}

	// A paragraphs-form cell must not fall through to the empty-content default
	// (one line at 11pt): every such row would measure ~27pt whatever it held,
	// so patterns sizing a row to its own 12pt line would report a phantom
	// overflow and a genuinely tall stack of paragraphs none
	// (go-slide-creator-wrsb).
	padEMU = int64(padPt * types.EMUPerPoint)
	if len(obj.Paragraphs) > 0 {
		var totalPt float64
		for _, para := range obj.Paragraphs {
			if para.Content == "" {
				continue
			}
			size := para.Size
			if size == 0 {
				size = 11
			}
			n := strings.Count(para.Content, "\n") + 1
			lines += n
			totalPt += float64(n) * size * textLineHeightFactor
			totalPt += para.SpaceAfter
		}
		if totalPt == 0 {
			return 0, 0, 0
		}
		return int64((totalPt + padPt) * types.EMUPerPoint), lines, padEMU
	}

	fontSize := obj.Size
	if fontSize == 0 {
		fontSize = 11
	}
	lines = strings.Count(obj.Content, "\n") + 1
	return int64((float64(lines)*fontSize*textLineHeightFactor + padPt) * types.EMUPerPoint), lines, padEMU
}

const (
	// textLineHeightFactor is the line-spacing factor this estimate assumes. It
	// matches the factor the pattern expanders size their rows with
	// (patterns.contentLineHeight): if the two disagreed (1.4 vs 1.2), a row
	// sized to hold exactly its own text would be reported as overflowing by
	// ~17% on every pattern that measures its rows (go-slide-creator-wrsb).
	textLineHeightFactor = tokens.LineHeight
	// textShapePaddingPt is the shape's own top+bottom text inset: the uniform
	// shape margin (pptx.ShapeTextInsetPt, 0.5 cm) on each side.
	textShapePaddingPt = 2 * pptx.ShapeTextInsetPt
)

// textHeightEMU computes estimated text height in EMU from line count and font metrics.
func textHeightEMU(lines int, fontSizePt, insetTopPt, insetBottomPt float64) int64 {
	textPt := float64(lines) * fontSizePt * textLineHeightFactor
	totalPt := textPt + insetTopPt + insetBottomPt + textShapePaddingPt
	return int64(totalPt * types.EMUPerPoint) // points to EMU
}

// effectiveVAlign returns the grid's alignment. Slack is only kept when at
// least one row is capped by max_height — the explicit "this row is
// content-sized" signal. Grids without capped rows keep the legacy
// proportional stretch even when their fixed / auto_height rows sum below
// 100%: many layouts (agenda lists, stacked steps, team-bios photo/text
// rows) author relative proportions and rely on that normalisation.
func effectiveVAlign(grid *Grid) VerticalAlign {
	if grid.VAlign == VAlignStretch {
		return VAlignStretch
	}
	for _, r := range grid.Rows {
		if r.MaxHeight > 0 || r.Grow > 0 {
			return grid.VAlign.AnchoredAuto(grid.AnchorY)
		}
	}
	return VAlignStretch
}

// layoutRowsEMU converts resolved row percentages to EMU heights and returns
// the vertical offset of the row block inside the available height.
//
// VAlignStretch (legacy) normalises the percentages to fill availH exactly.
// Any other alignment keeps the percentages as absolute shares of availH when
// they sum to less than 100 — so MaxHeight caps and fixed heights that leave
// slack produce a content-sized block — and positions that block at the
// top, centre, or bottom. When the rows over-fill (sum >= 100) the behavior
// is the same as stretch (rows are scaled down to fit).
func layoutRowsEMU(pcts []float64, availH int64, align VerticalAlign) ([]int64, int64) {
	if align == VAlignStretch || availH <= 0 {
		return distributeEMU(pcts, availH), 0
	}
	var sum float64
	for _, p := range pcts {
		sum += p
	}
	if sum <= 0 || sum >= 100-1e-6 {
		return distributeEMU(pcts, availH), 0
	}
	used := int64(float64(availH) * sum / 100.0)
	heights := distributeEMU(pcts, used)
	slack := availH - used
	switch align.ResolveAuto(used, availH) {
	case VAlignCenter:
		return heights, slack / 2
	case VAlignBottom:
		return heights, slack
	default:
		return heights, 0
	}
}

// anchoredTopOffset returns how far a top-placed block moves down toward the
// preferred anchor (offset from the bounds top): all the way when its slack
// allows, else as far as the slack goes. Only top placement (explicit top, or
// auto resolving to top) is anchored.
func anchoredTopOffset(heights []int64, availH, want int64, align VerticalAlign) int64 {
	var used int64 // availH already excludes the row gaps
	for _, h := range heights {
		used += h
	}
	if align.ResolveAuto(used, availH) != VAlignTop {
		return 0
	}
	slack := availH - used
	if slack <= 0 || want <= 0 {
		return 0
	}
	return min(want, slack)
}

// distributeEMU converts percentage slices into absolute EMU values that sum
// exactly to totalEMU. It uses largest-remainder rounding to distribute
// truncation error evenly across entries, preventing cumulative drift that
// causes misaligned rows/columns.
func distributeEMU(pcts []float64, totalEMU int64) []int64 {
	n := len(pcts)
	if n == 0 {
		return nil
	}

	// Defensive: a non-positive total cannot be distributed into valid
	// extents. Return zero-width entries so callers never emit negative
	// DrawingML cx/cy even if upstream gap/bounds validation is bypassed.
	if totalEMU <= 0 {
		return make([]int64, n)
	}

	// Backstop for Validate: a negative or non-finite weight would yield a
	// negative (or garbage) extent, so treat it as zero
	// (go-slide-creator-s1uvj.39).
	clean := make([]float64, n)
	for i, p := range pcts {
		if p > 0 && !math.IsInf(p, 0) {
			clean[i] = p
		}
	}
	pcts = clean

	// Compute the sum of percentages to normalise against.
	var pctSum float64
	for _, p := range pcts {
		pctSum += p
	}
	if pctSum == 0 {
		// All zero — equal split.
		each := totalEMU / int64(n)
		result := make([]int64, n)
		for i := range result {
			result[i] = each
		}
		// Distribute remainder to first entries.
		rem := totalEMU - each*int64(n)
		for i := int64(0); i < rem; i++ {
			result[i]++
		}
		return result
	}

	result := make([]int64, n)
	fracs := make([]float64, n)
	var allocated int64
	for i, p := range pcts {
		exact := float64(totalEMU) * p / pctSum
		result[i] = int64(exact)
		fracs[i] = exact - float64(result[i])
		allocated += result[i]
	}

	// Distribute the remaining EMUs to entries with the largest fractional parts.
	remainder := totalEMU - allocated
	for remainder > 0 {
		bestIdx := 0
		bestFrac := fracs[0]
		for i := 1; i < n; i++ {
			if fracs[i] > bestFrac {
				bestIdx = i
				bestFrac = fracs[i]
			}
		}
		result[bestIdx]++
		fracs[bestIdx] = 0
		remainder--
	}

	return result
}

// equalSplit returns n equal percentages summing to 100.
func equalSplit(n int) []float64 {
	each := 100.0 / float64(n)
	result := make([]float64, n)
	for i := range result {
		result[i] = each
	}
	return result
}

// PctToEMU converts a percentage to EMU given the reference dimension.
func PctToEMU(pct float64, refEMU int64) int64 {
	return int64(pct / 100.0 * float64(refEMU))
}

// PtToEMU converts typographic points to EMU (1pt = 12700 EMU).
func PtToEMU(pt float64) int64 {
	return int64(pt * types.EMUPerPoint)
}

// accentBarBounds computes the position and size of a decorative accent bar
// relative to the cell bounds. Left / right / bottom bars sit just outside the
// cell edge (2pt gap). A top bar is the card's top rule: it lies flush on the
// cell's top edge, inside the cell, so it never floats above the card and never
// reaches up into the row gap above it (where it would read as the card's
// neighbour — a banner or roof — notched by the column gutters).
func accentBarBounds(cellBounds pptx.RectEmu, spec *AccentBarSpec) pptx.RectEmu {
	width := spec.Width
	if width <= 0 {
		width = 4.0 // default 4pt
	}
	widthEMU := int64(width * types.EMUPerPoint) // points to EMU

	// Small gap between bar and cell (2pt)
	const gapEMU = 2 * types.EMUPerPoint

	pos := spec.Position
	if pos == "" {
		pos = "left"
	}

	switch pos {
	case "right":
		return pptx.RectEmu{
			X:  cellBounds.X + cellBounds.CX + gapEMU,
			Y:  cellBounds.Y,
			CX: widthEMU,
			CY: cellBounds.CY,
		}
	case "top":
		if widthEMU > cellBounds.CY {
			widthEMU = cellBounds.CY
		}
		return pptx.RectEmu{
			X:  cellBounds.X,
			Y:  cellBounds.Y,
			CX: cellBounds.CX,
			CY: widthEMU,
		}
	case "bottom":
		return pptx.RectEmu{
			X:  cellBounds.X,
			Y:  cellBounds.Y + cellBounds.CY + gapEMU,
			CX: cellBounds.CX,
			CY: widthEMU,
		}
	default: // "left"
		return pptx.RectEmu{
			X:  cellBounds.X - widthEMU - gapEMU,
			Y:  cellBounds.Y,
			CX: widthEMU,
			CY: cellBounds.CY,
		}
	}
}

// splitCompositeBounds divides a composite cell's rectangle into two
// sub-rectangles: one for the native text shape and one for the embedded
// sub-diagram. A small inset (2pt = ~25400 EMU) is reserved between the two
// halves so they don't visually butt against each other.
//
// Returns (textRect, diagramRect) — the order of returned rects is determined
// by the Split value: if Split is "bottom" the text half is at the bottom of
// the cell, otherwise it is at the top (default).
func splitCompositeBounds(cell pptx.RectEmu, spec *CompositeSpec) (pptx.RectEmu, pptx.RectEmu) {
	// Reserve a small inset between the two halves so the text shape and the
	// sub-diagram don't visually collide. 2pt matches the accent-bar gap.
	const interInsetEMU = 2 * types.EMUPerPoint

	ratio := spec.Ratio
	if ratio <= 0 || ratio >= 1 {
		ratio = 0.5
	}

	totalUsableCY := cell.CY - interInsetEMU
	if totalUsableCY < 0 {
		totalUsableCY = cell.CY
	}

	textCY := int64(float64(totalUsableCY) * ratio)
	diagCY := totalUsableCY - textCY

	textOnBottom := spec.Split == CompositeSplitBottom

	if textOnBottom {
		diagRect := pptx.RectEmu{
			X:  cell.X,
			Y:  cell.Y,
			CX: cell.CX,
			CY: diagCY,
		}
		textRect := pptx.RectEmu{
			X:  cell.X,
			Y:  cell.Y + diagCY + interInsetEMU,
			CX: cell.CX,
			CY: textCY,
		}
		return textRect, diagRect
	}

	textRect := pptx.RectEmu{
		X:  cell.X,
		Y:  cell.Y,
		CX: cell.CX,
		CY: textCY,
	}
	diagRect := pptx.RectEmu{
		X:  cell.X,
		Y:  cell.Y + textCY + interInsetEMU,
		CX: cell.CX,
		CY: diagCY,
	}
	return textRect, diagRect
}

// ApplyFitMode adjusts shape bounds within cell bounds according to the fit mode.
// For FitContain, the shape is scaled to the smaller dimension and centered.
// For FitWidth, height equals width and the shape is centered vertically.
// For FitHeight, width equals height and the shape is centered horizontally.
func ApplyFitMode(mode FitMode, cellBounds pptx.RectEmu) pptx.RectEmu {
	w := cellBounds.CX
	h := cellBounds.CY

	switch mode {
	case FitContain:
		// Use the smaller dimension for a 1:1 aspect ratio
		size := w
		if h < w {
			size = h
		}
		return pptx.RectEmu{
			X:  cellBounds.X + (w-size)/2,
			Y:  cellBounds.Y + (h-size)/2,
			CX: size,
			CY: size,
		}
	case FitWidth:
		// Width stays, height = width, centered vertically
		return pptx.RectEmu{
			X:  cellBounds.X,
			Y:  cellBounds.Y + (h-w)/2,
			CX: w,
			CY: w,
		}
	case FitHeight:
		// Height stays, width = height, centered horizontally
		return pptx.RectEmu{
			X:  cellBounds.X + (w-h)/2,
			Y:  cellBounds.Y,
			CX: h,
			CY: h,
		}
	default:
		return cellBounds
	}
}

// iconOverlayLayout holds the resolved icon position and the text insets
// needed to prevent text from overlapping the icon.
type iconOverlayLayout struct {
	Bounds pptx.RectEmu // Icon position and size
	// TextInsets are the EXTRA text insets [L,T,R,B] in EMU the icon reserves,
	// added on top of the text body's own insets (the uniform shape margin,
	// pptx.ShapeTextInsets, unless the author overrode it).
	TextInsets [4]int64
}

// iconOverlayGapEMU is the gap between icon and text (3pt).
const iconOverlayGapEMU = 3 * types.EMUPerPoint

// leftIconMaxWidthFrac caps a "left" overlay icon at this share of the shape
// width, bounding the text's extra left inset to icon size + padding.
const leftIconMaxWidthFrac = 0.25

// topIconMaxHeightFrac caps a "top" overlay icon at this share of the shape
// height so short, wide cards keep most of their height for text.
const topIconMaxHeightFrac = 0.4

// hasNonEmptyText checks whether a json.RawMessage text field contains actual
// non-empty text content. It mirrors the shape text renderer (ResolveTextInput)
// by recognizing all three authored forms: a plain string, an object with a
// "content" field, and an object carrying a "paragraphs" array. An empty string,
// an object with empty content and no non-empty paragraphs, and empty paragraphs
// all count as text-absent.
func hasNonEmptyText(text json.RawMessage) bool {
	if len(text) == 0 || string(text) == "null" {
		return false
	}
	// If it's a plain string, check if non-empty.
	var s string
	if json.Unmarshal(text, &s) == nil {
		return strings.TrimSpace(s) != ""
	}
	// If it's an object, check the "content" field and any "paragraphs" entries.
	var obj struct {
		Content    string `json:"content"`
		Paragraphs []struct {
			Content string `json:"content"`
		} `json:"paragraphs"`
	}
	if json.Unmarshal(text, &obj) == nil {
		if strings.TrimSpace(obj.Content) != "" {
			return true
		}
		for _, p := range obj.Paragraphs {
			if strings.TrimSpace(p.Content) != "" {
				return true
			}
		}
		return false
	}
	return true
}

// resolveIconPosition determines the effective icon position. If the icon spec
// has an explicit position, it is used. Otherwise, auto-detect based on shape
// aspect ratio and whether the cell contains text. Standalone icon cells (no
// text) default to "center"; wide shapes use "left"; otherwise "top".
func resolveIconPosition(icon *IconSpec, shapeBounds pptx.RectEmu, hasText bool) string {
	if icon != nil && icon.Position != "" {
		return icon.Position
	}
	// Standalone icon on a shape with no text — center it.
	if !hasText {
		return "center"
	}
	// Auto-detect based on aspect ratio (1.2:1 threshold for landscape shapes).
	if shapeBounds.CX > int64(float64(shapeBounds.CY)*1.2) {
		return "left"
	}
	return "top"
}

// iconOverlayBounds computes the icon bounds and text insets for an icon
// overlaid on a shape cell. The position controls the layout:
//   - "left":   icon on the left, text shifted right
//   - "top":    icon centered at the top, text shifted down
//   - "center": icon centered over text (legacy behavior, no text adjustment)
func iconOverlayBounds(icon *IconSpec, shapeBounds pptx.RectEmu, hasText bool) iconOverlayLayout {
	scale := 0.6
	if icon != nil && icon.Scale > 0 && icon.Scale <= 1.0 {
		scale = icon.Scale
	}

	w := shapeBounds.CX
	h := shapeBounds.CY
	minDim := w
	if h < w {
		minDim = h
	}
	size := int64(float64(minDim) * scale)

	pos := resolveIconPosition(icon, shapeBounds, hasText)

	switch pos {
	case "left":
		// Icon on the left side, sized to scale × cell height, vertically
		// centered. The icon (and therefore the text's left inset) is capped
		// at leftIconMaxWidthFrac of the shape width so a tall card does not
		// hand 60% of its width to the icon and squeeze the text into a
		// sliver on the right (go-slide-creator-5lbo).
		iconH := int64(float64(h) * scale)
		if iconH > size {
			iconH = size // keep square
		}
		if maxW := int64(float64(w) * leftIconMaxWidthFrac); iconH > maxW {
			iconH = maxW
		}
		return iconOverlayLayout{
			Bounds: pptx.RectEmu{
				X:  shapeBounds.X + iconOverlayGapEMU,
				Y:  shapeBounds.Y + (h-iconH)/2,
				CX: iconH,
				CY: iconH,
			},
			// Reserve the icon on its own axis only; the text body already
			// carries the uniform margin on every side (go-slide-creator-jzb1).
			TextInsets: [4]int64{iconH + 2*iconOverlayGapEMU, 0, 0, 0},
		}
	case "top":
		// Icon centered horizontally and vertically within the top icon zone.
		// On landscape shapes with the default scale the icon is capped at
		// topIconMaxHeightFrac of the shape height so the text keeps the
		// majority of the box (a width-derived icon would otherwise eat a
		// short card). Square/portrait shapes and explicit scales are kept.
		explicitScale := icon != nil && icon.Scale > 0 && icon.Scale <= 1.0
		if !explicitScale && w > int64(float64(h)*1.2) {
			if maxH := int64(float64(h) * topIconMaxHeightFrac); size > maxH {
				size = maxH
			}
		}
		iconZoneH := size + 2*iconOverlayGapEMU
		return iconOverlayLayout{
			Bounds: pptx.RectEmu{
				X:  shapeBounds.X + (w-size)/2,
				Y:  shapeBounds.Y + (iconZoneH-size)/2,
				CX: size,
				CY: size,
			},
			TextInsets: [4]int64{0, iconZoneH, 0, 0},
		}
	default: // "center" — legacy behavior, no text adjustment
		return iconOverlayLayout{
			Bounds: pptx.RectEmu{
				X:  shapeBounds.X + (w-size)/2,
				Y:  shapeBounds.Y + (h-size)/2,
				CX: size,
				CY: size,
			},
		}
	}
}
