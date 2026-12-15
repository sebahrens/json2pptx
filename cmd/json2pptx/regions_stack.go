package main

import (
	"encoding/json"
	"log/slog"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A regions slide's main_left / main_right stack splits its column by shares
// the compiler writes without font metrics: a stat over a text region took
// 40% / 60% whatever the text needed. Three two-line bullets then missed their
// 60% by a few points, were written with a shrink the renderers apply
// differently, and ended above the main region's bottom edge with a blank band
// under them; two one-line bullets left most of their share empty while the
// figure above stayed small (go-slide-creator-18dqh, journey f-A12).
//
// When the stack is expanded, the text region is measured in its real column:
// it takes the height the writer needs to store it unshrunk, and the region
// stacked with it — a stat, KPI row or timeline, which sizes itself to its
// cell — takes the rest of the main region's extent. The stat-hero figure
// grows to the cell it is given and is centred in it. Text that needs more
// than the pattern region can give up (regionsStackVisualMinPct) keeps the
// split its author wrote: the slide holds too much, and the finding belongs
// on the text.

// regionsStackVisualMinPct is the least share of the stack the measured text
// leaves the pattern region stacked with it, by pattern: the shares these
// regions read in on the shortest shipped content area
// (slides.regionMinHeightPct). They are design floors, not measurements (see
// stackVisualMin) and stay a table. A region under a heading needs
// regionsStackHeadingPct more.
var regionsStackVisualMinPct = map[string]float64{"stat-hero": 35, "timeline-horizontal": 45}

const (
	// regionsStackKPIMinPct is the minimum of a KPI row.
	regionsStackKPIMinPct = 30.0
	// regionsStackImageMinPct is the minimum of an image region.
	regionsStackImageMinPct = 25.0
	// regionsStackOtherMinPct is the minimum of any other pattern region.
	regionsStackOtherMinPct = 45.0
	regionsStackHeadingPct  = 10.0
	// regionsStackTextSlackPt is the air the text row keeps over its written
	// fit, so a renderer that measures a glyph a little wider does not shrink
	// it.
	regionsStackTextSlackPt = 4.0
	// regionsStackTextMaxShare is the largest share of the stack a text row
	// takes to carry a larger type step.
	regionsStackTextMaxShare = 0.40
	// regionsStackMinChangePct is the smallest change of share worth making.
	regionsStackMinChangePct = 1.0
	// regionsStackRefFramePt is the stack height the percentage floors above
	// were measured on (the shortest shipped content area), and
	// regionsStackChartMaxMinPct the most a chart's floor grows to on a
	// shorter one.
	regionsStackRefFramePt     = 215.0
	regionsStackChartMaxMinPct = 70.0
	// regionsStackDefaultGapPt is the shape grid's default row gap.
	regionsStackDefaultGapPt = 8.0
)

// regionsStackBoundsHook, when set by a test, receives the parent bounds each
// rebalance runs in.
var regionsStackBoundsHook func(bounds pptx.RectEmu)

// rebalanceRegionsStack re-splits a regions stack (rows of one cell each: the
// side stack of a main_left / main_right slide, or the rows of a rows slide
// whose shares were not authored) between its text regions and its visual
// regions (a pattern, a chart, an image). Each text region takes the height
// it is measured to need; the visual regions are elastic rows (flex, in
// proportion to the share they were given) that absorb what the text does not
// need. Rows of any other kind (a table) keep their share. It changes nothing
// for any other grid, for a stack without a text region and a visual region,
// and when a text cannot be measured.
func rebalanceRegionsStack(grid *jsonschema.ShapeGridInput, ctx patterns.ExpandContext, bounds pptx.RectEmu) {
	if !isRegionsStack(grid, bounds) {
		return
	}
	if regionsStackBoundsHook != nil {
		regionsStackBoundsHook(bounds)
	}
	textRows, visualRows, pctBase, total, ok := classifyStackRows(grid)
	if !ok || len(textRows) == 0 || len(visualRows) == 0 && len(textRows) != len(grid.Rows) {
		return
	}

	// The compiler's points follow the canvas on a larger slide; measure in
	// design points and compare against the stack's design height.
	k := gridCanvasScale(grid, ctx.SlideWidth, ctx.SlideHeight)
	if k <= 0 {
		k = 1
	}
	rowGap := stackRowGap(grid)
	widthPt := float64(bounds.CX) / types.EMUPerPoint / k
	availPt := float64(bounds.CY)/types.EMUPerPoint/k - rowGap*float64(len(grid.Rows)-1)
	if availPt <= 0 || pctBase <= 0 {
		return
	}
	texts, desired, desiredSum, ok := measureStackTexts(grid, textRows, widthPt, availPt, pctBase, float64(bounds.CX))
	if !ok {
		return
	}
	if len(visualRows) == 0 {
		splitTextOnlyStack(grid, textRows, texts, availPt, pctBase, total)
		return
	}
	visualMin, ok := stackVisualMin(grid, visualRows, pctBase, availPt)
	if !ok {
		return
	}
	// The slack is the first thing a tight stack gives up.
	if room := total - visualMin; desiredSum > room {
		for n := range desired {
			desired[n] = math.Floor(desired[n]*room/desiredSum*10) / 10
		}
	}
	changed, grows, ok := stackShareChange(grid, textRows, desired)
	if !ok || !changed && !stackAllTables(grid, visualRows) {
		return
	}
	if changed && grows && !stackGrowthFits(grid, ctx, bounds, stackGrowth{
		textRows: textRows, visualRows: visualRows, texts: texts, desired: desired,
		textSum: composeSharesSum(desired), total: total, pctBase: pctBase, availPt: availPt, k: k,
	}) {
		return
	}
	if changed {
		applyStackShares(grid, textRows, visualRows, desired)
	}
	balanceStackSlack(grid, bounds, k, textRows, visualRows, texts)
}

// regionsStackTextFloorPct is the least share of a text-only stack a row keeps
// whatever its text measures, so a one-line region does not collapse.
const regionsStackTextFloorPct = 12.0

// splitTextOnlyStack splits a stack of text regions alone by what each text
// measures (go-slide-creator-6u6ht). Equal shares left a short region's
// share empty and a long one's text shrunk to fit: three rows of bullets were
// written at 66%, 68% and 76% with a band of air under each heading. Each row
// takes its measured need, and the slack (or the squeeze) is shared in
// proportion to it, so a text grows into free height before any shrinks and
// every row is filled to the same degree: peers then read at one size.
func splitTextOnlyStack(grid *jsonschema.ShapeGridInput, textRows []int, texts []regionTextMeasure, availPt, pctBase, total float64) {
	needs := make([]float64, len(texts))
	sum := 0.0
	for n, m := range texts {
		needs[n] = m.needPt + regionsStackTextSlackPt
		sum += needs[n]
	}
	if sum <= 0 || availPt <= 0 {
		return
	}
	shares := make([]float64, len(texts))
	for n := range needs {
		shares[n] = math.Max(needs[n]/sum*total, regionsStackTextFloorPct*total/pctBase)
	}
	scale := total / composeSharesSum(shares)
	for n, i := range textRows {
		grid.Rows[i].Height = math.Floor(shares[n]*scale*10) / 10
	}
}

// isRegionsStack reports whether grid is a regions stack of at least two rows
// in bounds with room.
func isRegionsStack(grid *jsonschema.ShapeGridInput, bounds pptx.RectEmu) bool {
	return grid != nil && grid.Source == jsonschema.CompilerRegionsStackSource && len(grid.Rows) >= 2 && bounds.CX > 0 && bounds.CY > 0
}

// applyStackShares gives each text row its wanted share; the visual rows
// become elastic and share what the text rows leave.
func applyStackShares(grid *jsonschema.ShapeGridInput, textRows, visualRows []int, desired []float64) {
	for n, i := range textRows {
		grid.Rows[i].Height = desired[n]
	}
	for _, j := range visualRows {
		grid.Rows[j].Flex, grid.Rows[j].Height = grid.Rows[j].Height, 0
	}
}

// stackShareChange compares the wanted text shares with the rows' current
// heights: whether any differs enough to act on and whether any grows. ok is
// false when a text is left with no height at all.
func stackShareChange(grid *jsonschema.ShapeGridInput, textRows []int, desired []float64) (changed, grows, ok bool) {
	for n, i := range textRows {
		if desired[n] <= 0 {
			return false, false, false
		}
		changed = changed || math.Abs(desired[n]-grid.Rows[i].Height) >= regionsStackMinChangePct
		grows = grows || desired[n] > grid.Rows[i].Height
	}
	return changed, grows, true
}

// stackRowGap is the gap between the stack's rows in points.
func stackRowGap(grid *jsonschema.ShapeGridInput) float64 {
	rowGap := grid.RowGap
	if rowGap == 0 {
		rowGap = grid.Gap
	}
	if rowGap == 0 {
		rowGap = regionsStackDefaultGapPt
	}
	return rowGap
}

// measureStackTexts measures each text row and returns the height share (in
// the stack's percentage base) it wants, with their sum. ok is false when a
// text cannot be measured.
func measureStackTexts(grid *jsonschema.ShapeGridInput, textRows []int, widthPt, availPt, pctBase, gridWidthEMU float64) (texts []regionTextMeasure, desired []float64, desiredSum float64, ok bool) {
	texts = make([]regionTextMeasure, len(textRows))
	desired = make([]float64, len(textRows))
	fill, ceilingPt := shapegrid.TextGrowPolicy(grid.TypeScale, int64(gridWidthEMU), grid.BodyPt)
	for n, i := range textRows {
		m, measured := measureRegionText(grid.Rows[i].Cells[0], widthPt)
		if !measured {
			return nil, nil, 0, false
		}
		need := m.needPt + regionsStackTextSlackPt
		// The text grows into its row up to the body size of the scale, so the
		// row is sized for the type it will carry: the largest step whose
		// block fills the grow share of a row no taller than a share of the
		// stack (go-slide-creator-2kee4, a527w).
		if fill > 0 {
			for _, size := range regionsStackTextSteps(m, ceilingPt) {
				row, grown := shapegrid.GrownTextRowPt(m.text, m.widthEM, size, fill)
				if !grown {
					continue
				}
				if want := row + m.fixedPt + regionsStackTextSlackPt; want <= regionsStackTextMaxShare*availPt {
					need = max(need, want)
					break
				}
			}
		}
		texts[n] = m
		desired[n] = math.Ceil(need/availPt*pctBase*10) / 10
		desiredSum += desired[n]
	}
	return texts, desired, desiredSum, true
}

// regionsStackTextSteps lists the sizes a text is tried at, largest first: the
// scale's body ceiling and the type-scale steps below it that are still above
// the size the text is written at.
func regionsStackTextSteps(m regionTextMeasure, ceilingPt float64) []float64 {
	var out []float64
	for _, step := range []float64{tokens.TypeScaleLeadPt, tokens.TypeScaleSubheadPt} {
		if step <= ceilingPt && step > m.sizePt {
			out = append(out, step)
		}
	}
	return out
}

// stackVisualMin is the smallest share the visual rows can be given and still
// hold their content. A table is measured (regionTableNeedPt); a pattern, chart
// or image keeps a design floor (regionVisualMinPct): that a pattern expands
// without an overflow finding at a sliver of the stack (regionPatternFits)
// does not make it read as an exhibit, so the floor is a design constant, not
// a measurement. ok is false when a region pattern is malformed.
func stackVisualMin(grid *jsonschema.ShapeGridInput, visualRows []int, pctBase, availPt float64) (visualMin float64, ok bool) {
	for _, j := range visualRows {
		if table := regionTableOf(grid.Rows[j].Cells[0]); table != nil {
			visualMin += math.Min(grid.Rows[j].Height, regionTableNeedPt(grid.Rows[j].Cells[0], table)/availPt*pctBase)
			continue
		}
		minPct, err := regionVisualMinPct(grid.Rows[j].Cells[0])
		if err != nil {
			slog.Warn("cannot rebalance malformed region pattern", "error", err)
			return 0, false
		}
		if regionCellIsChart(grid.Rows[j].Cells[0]) {
			minPct = chartFrameMinPct(grid.Rows[j].Cells[0], minPct, availPt)
		}
		visualMin += math.Min(grid.Rows[j].Height, minPct*pctBase/100)
	}
	return visualMin, true
}

// chartFrameMinPct makes a chart's floor frame-aware: its plot needs a height
// in points (the share slides.RegionChartSpecMinPct measures on the 215pt
// reference frame), not a share of whatever frame the layout leaves, so on a
// short stack it takes the larger share before the text does
// (go-slide-creator-vbs4p). A taller stack keeps the percentage floor.
func chartFrameMinPct(cell *jsonschema.GridCellInput, minPct, availPt float64) float64 {
	chart := regionChartSpecOf(cell)
	if chart == nil || availPt <= 0 {
		return minPct
	}
	headed := cell.Diagram == nil
	need := slides.RegionChartSpecMinPct(chart, headed)
	if headed {
		need += regionsStackHeadingPct
	}
	need = need * slides.RegionReferenceFramePt / availPt
	return math.Min(math.Max(minPct, need), regionsStackChartMaxMinPct)
}

// regionChartSpecOf is the chart a region's cell draws, directly or under its
// heading row.
func regionChartSpecOf(cell *jsonschema.GridCellInput) *types.DiagramSpec {
	if cell.Diagram != nil {
		return cell.Diagram
	}
	if cell.Grid == nil {
		return nil
	}
	for _, row := range cell.Grid.Rows {
		for _, c := range row.Cells {
			if c != nil && c.Diagram != nil {
				return c.Diagram
			}
		}
	}
	return nil
}

// classifyStackRows sorts the rows of a regions stack into text rows and
// visual rows, with the sum of all heights and of the classified heights. ok is
// false when a row is not a single positive-height cell.
func classifyStackRows(grid *jsonschema.ShapeGridInput) (textRows, visualRows []int, pctBase, total float64, ok bool) {
	for i, row := range grid.Rows {
		if len(row.Cells) != 1 || row.Cells[0] == nil || row.Height <= 0 {
			return nil, nil, 0, 0, false
		}
		pctBase += row.Height
		switch {
		case regionCellHasPattern(row.Cells[0]), regionCellIsChart(row.Cells[0]), regionCellIsImage(row.Cells[0]), regionTableOf(row.Cells[0]) != nil:
			visualRows = append(visualRows, i)
			total += row.Height
		case regionTextCell(row.Cells[0]) != nil:
			textRows = append(textRows, i)
			total += row.Height
		}
	}
	return textRows, visualRows, pctBase, total, true
}

// stackGrowth is what stackGrowthFits needs to know about a rebalance in
// which a text takes height from the visual regions.
type stackGrowth struct {
	textRows, visualRows []int
	texts                []regionTextMeasure
	desired              []float64
	textSum, total       float64
	pctBase, availPt, k  float64
}

// stackGrowthFits reports whether a text may take height from the visual
// regions: the text readable in what it is given, and each visual still
// holding its own content in what is left. Otherwise the slide holds too much
// for the stack and keeps the split its author wrote, so the finding names the
// region that overflows.
func stackGrowthFits(grid *jsonschema.ShapeGridInput, ctx patterns.ExpandContext, bounds pptx.RectEmu, g stackGrowth) bool {
	for n, i := range g.textRows {
		if g.desired[n] > grid.Rows[i].Height && !g.texts[n].readableIn(g.desired[n]/g.pctBase*g.availPt) {
			return false
		}
	}
	visualOld := 0.0
	for _, j := range g.visualRows {
		visualOld += grid.Rows[j].Height
	}
	for _, j := range g.visualRows {
		share := (g.total - g.textSum) * grid.Rows[j].Height / visualOld
		rest := pptx.RectEmu{CX: bounds.CX, CY: int64(share / g.pctBase * g.availPt * g.k * types.EMUPerPoint)}
		if regionCellHasPattern(grid.Rows[j].Cells[0]) && !regionPatternFits(grid.Rows[j].Cells[0], ctx, rest) {
			return false
		}
	}
	return true
}

// regionPatternFits reports whether a pattern region's pattern expands in a
// cell of the given size without refusing it or reporting text it cannot hold
// at a readable size.
func regionPatternFits(cell *jsonschema.GridCellInput, ctx patterns.ExpandContext, bounds pptx.RectEmu) bool {
	raw := cell.Pattern
	if len(raw) == 0 && cell.Grid != nil {
		// Under its heading: the nested grid's inset, the heading row and
		// the gap come off the cell.
		bounds = pptx.RectEmu{CX: bounds.CX - 2*subGridInsetEMU, CY: bounds.CY - 2*subGridInsetEMU}
		gap := cell.Grid.RowGap
		if gap == 0 {
			gap = cell.Grid.Gap
		}
		if gap == 0 {
			gap = regionsStackDefaultGapPt
		}
		k := gridCanvasScale(cell.Grid, ctx.SlideWidth, ctx.SlideHeight)
		for _, row := range cell.Grid.Rows {
			bounds.CY -= int64(row.MaxHeight * k * types.EMUPerPoint)
			for _, c := range row.Cells {
				if c != nil && len(c.Pattern) > 0 {
					raw = c.Pattern
				}
			}
		}
		bounds.CY -= int64(float64(len(cell.Grid.Rows)-1) * gap * k * types.EMUPerPoint)
	}
	var pi PatternInput
	if len(raw) == 0 || bounds.CX <= 0 || bounds.CY <= 0 || json.Unmarshal(raw, &pi) != nil {
		return false
	}
	ctx.LayoutBounds = patterns.LayoutBounds{Width: bounds.CX, Height: bounds.CY}
	_, warnings, err := expandPattern(&pi, ctx, patterns.Default())
	if err != nil {
		return false
	}
	for _, w := range warnings {
		for _, code := range []string{patterns.ErrCodeBodyTooLong, patterns.ErrCodeNodeLabelTooLong, patterns.ErrCodeFitOverflow, patterns.ErrCodeTextExceedsShape, patterns.ErrCodeHeadlineTooLong} {
			if strings.HasPrefix(w, code) {
				return false
			}
		}
	}
	return true
}

// regionVisualMinPct is the least share of the stack a pattern region reads in.
func regionVisualMinPct(cell *jsonschema.GridCellInput) (float64, error) {
	if regionCellIsImage(cell) {
		heading := 0.0
		if cell.Image == nil {
			heading = regionsStackHeadingPct
		}
		return regionsStackImageMinPct + heading, nil
	}
	if regionCellIsChart(cell) {
		heading := 0.0
		if cell.Diagram == nil {
			heading = regionsStackHeadingPct
		}
		return regionsStackOtherMinPct + heading, nil
	}
	raw, heading := cell.Pattern, 0.0
	if len(raw) == 0 && cell.Grid != nil {
		heading = regionsStackHeadingPct
		for _, row := range cell.Grid.Rows {
			for _, c := range row.Cells {
				if c != nil && len(c.Pattern) > 0 {
					raw = c.Pattern
				}
			}
		}
	}
	name, err := patternName(raw)
	if err != nil {
		return 0, err
	}
	if pct, ok := regionsStackVisualMinPct[name]; ok {
		return pct + heading, nil
	}
	if strings.HasPrefix(name, "kpi-") {
		return regionsStackKPIMinPct + heading, nil
	}
	return regionsStackOtherMinPct + heading, nil
}

// regionTableRowNeedPt is the height of one table line, the header included,
// with the cell margins a table in a region cell loses.
const regionTableRowNeedPt = 34.0

// regionTableOf returns the table of a table region's cell, directly or under
// its heading row, or nil when the region is not a table.
func regionTableOf(cell *jsonschema.GridCellInput) *jsonschema.TableInput {
	if cell.Table != nil {
		return cell.Table
	}
	if cell.Grid == nil || len(cell.Pattern) > 0 {
		return nil
	}
	var found *jsonschema.TableInput
	for _, row := range cell.Grid.Rows {
		for _, c := range row.Cells {
			if c != nil && c.Table != nil {
				found = c.Table
			}
		}
	}
	return found
}

// regionTableNeedPt is the least height a table region holds its rows in: one
// line per row and the header, plus the heading row, the gaps and the inset a
// nested grid is drawn with. A table takes what the text beside it in the
// stack leaves, and grows its type and row pitch to fill it.
func regionTableNeedPt(cell *jsonschema.GridCellInput, table *jsonschema.TableInput) float64 {
	need := regionTableRowNeedPt * float64(len(table.Rows)+1)
	if cell.Grid == nil {
		return need
	}
	gap := cell.Grid.RowGap
	if gap == 0 {
		gap = cell.Grid.Gap
	}
	if gap == 0 {
		gap = regionsStackDefaultGapPt
	}
	need += 2*float64(subGridInsetEMU)/types.EMUPerPoint + float64(len(cell.Grid.Rows)-1)*gap
	for _, row := range cell.Grid.Rows {
		need += row.MaxHeight
	}
	return need
}

// regionCellHasPattern reports whether a region's cell is a named pattern,
// directly or under its heading row.
func regionCellHasPattern(cell *jsonschema.GridCellInput) bool {
	if len(cell.Pattern) > 0 {
		return true
	}
	return cell.Grid != nil && hasNestedCellPattern(cell.Grid)
}

// hasRegionsStack reports whether grid, or a grid nested in it, is a regions
// stack the engine may re-split. A stack of a chart and a text region holds no
// pattern, so hasNestedCellPattern alone would skip it.
func hasRegionsStack(grid *jsonschema.ShapeGridInput) bool {
	if grid == nil {
		return false
	}
	if grid.Source == jsonschema.CompilerRegionsStackSource || grid.Source == jsonschema.CompilerRegionsColumnsSource {
		return true
	}
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil && hasRegionsStack(cell.Grid) {
				return true
			}
		}
	}
	return false
}

// regionCellIsChart reports whether a region's cell is a chart (a diagram),
// directly or under its heading row. A chart fills whatever height it is
// given, so it is the region that takes the text's slack
// (go-slide-creator-2kee4).
func regionCellIsChart(cell *jsonschema.GridCellInput) bool {
	if cell.Diagram != nil {
		return len(cell.Pattern) == 0 && cell.Grid == nil
	}
	if cell.Grid == nil || len(cell.Pattern) > 0 {
		return false
	}
	found := false
	for _, row := range cell.Grid.Rows {
		for _, c := range row.Cells {
			if c != nil && c.Diagram != nil {
				found = true
			}
		}
	}
	return found
}

// regionCellIsImage reports whether a region's cell is an image, directly or
// under its heading row. An image fills whatever height it is given.
func regionCellIsImage(cell *jsonschema.GridCellInput) bool {
	if cell.Image != nil {
		return len(cell.Pattern) == 0 && cell.Grid == nil
	}
	if cell.Grid == nil || len(cell.Pattern) > 0 {
		return false
	}
	for _, row := range cell.Grid.Rows {
		for _, c := range row.Cells {
			if c != nil && c.Image != nil {
				return true
			}
		}
	}
	return false
}

// regionTextCell returns the text box of a text region's cell — the cell
// itself, or the one content cell under its heading row — or nil when the
// region is not text only.
func regionTextCell(cell *jsonschema.GridCellInput) *jsonschema.GridCellInput {
	plain := func(c *jsonschema.GridCellInput) bool {
		return c != nil && c.Shape != nil && len(c.Shape.Text) > 0 && len(c.Pattern) == 0 &&
			c.Grid == nil && c.Table == nil && c.Icon == nil && c.Image == nil && c.Diagram == nil && c.Composite == nil
	}
	if plain(cell) {
		return cell
	}
	if cell.Grid == nil || len(cell.Pattern) > 0 {
		return nil
	}
	var body *jsonschema.GridCellInput
	for _, row := range cell.Grid.Rows {
		if len(row.Cells) != 1 || !plain(row.Cells[0]) {
			return nil
		}
		if row.MaxHeight > 0 {
			continue // a heading: one fixed line
		}
		if body != nil {
			return nil
		}
		body = row.Cells[0]
	}
	return body
}

// regionTextMeasure is a text region measured in its column.
type regionTextMeasure struct {
	// needPt is the height the region's cell needs so the writer stores its
	// text with no autofit shrink: the text box at its written fit plus,
	// under a heading, the heading row, the row gap and the inset a nested
	// grid is drawn with.
	needPt  float64
	fixedPt float64 // the part of needPt that is not the text box
	body    *pptx.TextBody
	widthEM int64
	// sizePt is the largest size the text is written at.
	sizePt float64
	// text is the cell's text as authored.
	text json.RawMessage
}

// readableIn reports whether the text is written at the readable floor or
// larger in a cell rowPt tall: generation refuses a smaller run.
func (m regionTextMeasure) readableIn(rowPt float64) bool {
	h := rowPt - m.fixedPt
	if h <= 0 {
		return false
	}
	smallest := 0
	for _, p := range m.body.Paragraphs {
		for _, run := range p.Runs {
			if strings.TrimSpace(run.Text) != "" && (smallest == 0 || run.FontSize < smallest) {
				smallest = run.FontSize
			}
		}
	}
	scale := pptx.AutofitScaleFor(m.body, pptx.RectEmu{CX: m.widthEM, CY: int64(h * types.EMUPerPoint)})
	return float64(smallest)/100*scale >= tokens.TypeScaleBodyPt
}

// measureRegionText measures a text region's cell in a widthPt-wide column.
func measureRegionText(cell *jsonschema.GridCellInput, widthPt float64) (regionTextMeasure, bool) {
	body := regionTextCell(cell)
	if body == nil {
		return regionTextMeasure{}, false
	}
	insetPt := float64(subGridInsetEMU) / types.EMUPerPoint
	fixed := 0.0
	if body != cell {
		widthPt -= 2 * insetPt
		fixed = 2 * insetPt
		gap := cell.Grid.RowGap
		if gap == 0 {
			gap = cell.Grid.Gap
		}
		if gap == 0 {
			gap = regionsStackDefaultGapPt
		}
		fixed += float64(len(cell.Grid.Rows)-1) * gap
		for _, row := range cell.Grid.Rows {
			fixed += row.MaxHeight
		}
	}
	tb, err := shapegrid.ResolveTextInput(body.Shape.Text)
	if err != nil || tb == nil || widthPt <= 0 {
		return regionTextMeasure{}, false
	}
	largest := 0.0
	for _, p := range tb.Paragraphs {
		for _, run := range p.Runs {
			largest = math.Max(largest, float64(run.FontSize)/100)
		}
	}
	w := int64(widthPt * types.EMUPerPoint)
	fits := func(h float64) bool {
		return pptx.AutofitFitsFor(tb, pptx.RectEmu{CX: w, CY: int64(h * types.EMUPerPoint)})
	}
	const maxPt = 600
	if !fits(maxPt) {
		return regionTextMeasure{}, false
	}
	lo, hi := 0.0, float64(maxPt)
	for hi-lo > 1 {
		mid := math.Floor((lo + hi) / 2)
		if fits(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return regionTextMeasure{needPt: hi + fixed, fixedPt: fixed, body: tb, widthEM: w, sizePt: largest, text: body.Shape.Text}, true
}
