package main

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Positive in the DTO, zero after conversion to EMU: distinguish an explicit
// zero seam from the historical zero-means-default gap contract.
const composeZeroGapPt = 0.000001

func composeUsesMeasuredLayout(c *ComposeInput) bool {
	if c.GapSet && c.Gap == 0 {
		return true
	}
	if c.Gaps != nil || c.Divider || c.Banner != nil || c.Callout != nil || c.SmartCompose || composeElasticMix(c) || composeFiniteStack(c) {
		return true
	}
	for _, s := range c.Segments {
		if composeHasNativeLeaf(s) || s.Heading != "" || s.Caption != "" || s.Size != "" {
			return true
		}
	}
	return false
}

// composeElasticPane reports whether a segment is a chart or an image: a pane
// that draws to whatever height it is given, so it absorbs the height the
// other panes do not need (go-slide-creator-2kee4).
func composeElasticPane(s SegmentInput) bool {
	return s.HasDiagram() || s.Image != nil
}

// composeStackElastic is composeElasticPane for a vertical stack: a pull quote
// beside a native text or table pane also draws to the height it is given (its
// type follows the box), so it takes the slack the table does not.
func composeStackElastic(c *ComposeInput, s SegmentInput) bool {
	if composeElasticPane(s) {
		return true
	}
	if s.Pattern.Name != "pull-quote" {
		return false
	}
	for _, o := range c.Segments {
		if composeFinitePane(o) {
			return true
		}
	}
	return false
}

// composeElasticMix reports a vertical stack of panes whose shares were not
// authored and that holds both a chart / image and a pane with content to
// measure: the content panes take their measured need and the chart / image
// panes share the rest, where equal shares left a text pane mostly empty and
// the chart short. Authored size_pct and size content stay as written, and a
// stack of one kind keeps its shares.
func composeElasticMix(c *ComposeInput) bool {
	if c.Direction != "vertical" {
		return false
	}
	elastic, measured := false, false
	for _, s := range c.Segments {
		if s.SizePct > 0 || s.Size == "content" {
			continue
		}
		if composeStackElastic(c, s) {
			elastic = true
		} else {
			measured = true
		}
	}
	return elastic && measured
}

// composeFinitePane reports whether a segment is a native text or table: a
// pane with a ceiling, drawn no larger than its largest type step or row
// pitch whatever height it is given.
func composeFinitePane(s SegmentInput) bool {
	return composeNativeLeafCount(s) == 1 && (s.Table != nil || s.Text != nil)
}

// composeFiniteStack reports a vertical stack of panes whose shares were not
// authored and that are all text or table panes: together they can hold less
// than the area, and the slack is spread as even gaps with the block centred
// (composeFiniteShares) instead of leaving a band under it.
func composeFiniteStack(c *ComposeInput) bool {
	if c.Direction != "vertical" || len(c.Segments) < 2 {
		return false
	}
	for _, s := range c.Segments {
		if s.SizePct > 0 || s.Size != "" || !composeFinitePane(s) {
			return false
		}
	}
	return true
}

func composeSeams(c *ComposeInput, ctx patterns.ExpandContext) []float64 {
	out := make([]float64, len(c.Segments)-1)
	for i := range out {
		out[i] = composeGapPt(c, ctx)
		if c.Gaps != nil {
			out[i] = c.Gaps[i]
		}
	}
	return out
}
func composeBandRows(c *ComposeInput, ctx patterns.ExpandContext) (before, after []jsonschema.GridRowInput) {
	if c.Banner != nil {
		before = prependBannerRow(&jsonschema.ShapeGridInput{}, c.Banner, ctx).Rows
	}
	if c.Callout != nil {
		after = appendCalloutRow(&jsonschema.ShapeGridInput{Columns: json.RawMessage(`1`), RowGap: math.Max(composeGapPt(c, ctx), composeZeroGapPt)}, c.Callout, ctx).Rows
	}
	return before, after
}
func composeContentContext(c *ComposeInput, ctx patterns.ExpandContext) (patterns.ExpandContext, error) {
	b := composeBaseBounds(ctx)
	ctx.LayoutBounds = b
	before, after := composeBandRows(c, ctx)
	rows := append(append([]jsonschema.GridRowInput(nil), before...), after...)
	used := 0.0
	for _, r := range rows {
		h, err := composeRowNeed(r, float64(b.Width)/types.EMUPerPoint, ctx)
		if err != nil {
			return ctx, err
		}
		used += h
	}
	if len(before) > 0 {
		used += float64(len(before)) * composeGapPt(c, ctx)
	}
	if len(after) > 0 {
		used += float64(len(after)) * composeGapPt(c, ctx)
	}
	ctx.LayoutBounds.Height -= int64(math.Ceil(used) * types.EMUPerPoint)
	ctx.LayoutBounds.Y += int64(composeRowsHeight(before, float64(b.Width)/types.EMUPerPoint, ctx) * types.EMUPerPoint)
	if len(before) > 0 {
		ctx.LayoutBounds.Y += int64(float64(len(before)) * composeGapPt(c, ctx) * types.EMUPerPoint)
	}
	if ctx.LayoutBounds.Height <= 0 {
		return ctx, fmt.Errorf("FIT_OVERFLOW: compose banner/callout consume the whole content area")
	}
	return ctx, nil
}
func composeRowsHeight(rows []jsonschema.GridRowInput, width float64, ctx patterns.ExpandContext) float64 {
	total := 0.0
	for _, r := range rows {
		h, err := composeRowNeed(r, width, ctx)
		if err != nil {
			return math.Inf(1)
		}
		total += h
	}
	return total
}
func expandMeasuredCompose(c *ComposeInput, ctx patterns.ExpandContext, reg *patterns.Registry) (*jsonschema.ShapeGridInput, []string, error) {
	grids, sizes, warnings, err := measuredComposeSegments(c, ctx, reg)
	if err != nil {
		return nil, warnings, err
	}
	bodyCtx, err := composeContentContext(c, ctx)
	if err != nil {
		return nil, warnings, err
	}
	layoutCtx := bodyCtx
	if c.Banner != nil || c.Callout != nil {
		layoutCtx.LayoutBounds.Width -= 2 * subGridInsetEMU
		layoutCtx.LayoutBounds.Height -= 2 * subGridInsetEMU
	}
	body := mergeMeasuredPanes(c, grids, sizes, layoutCtx)
	if c.Banner == nil && c.Callout == nil {
		return body, warnings, nil
	}
	before, after := composeBandRows(c, ctx)
	width := float64(composeBaseBounds(ctx).Width) / types.EMUPerPoint
	for i := range before {
		h, e := composeRowNeed(before[i], width, ctx)
		if e != nil {
			return nil, warnings, e
		}
		before[i].MinHeight, before[i].MaxHeight = h, h
	}
	for i := range after {
		h, e := composeRowNeed(after[i], width, ctx)
		if e != nil {
			return nil, warnings, e
		}
		after[i].MinHeight, after[i].MaxHeight = h, h
	}
	// The body is a nested frame; reserve its inset during segment measurement.
	row := jsonschema.GridRowInput{MinHeight: float64(bodyCtx.LayoutBounds.Height) / types.EMUPerPoint, MaxHeight: float64(bodyCtx.LayoutBounds.Height) / types.EMUPerPoint, Cells: []*jsonschema.GridCellInput{{Grid: body}}}
	rows := append(before, row)
	rows = append(rows, after...)
	return &jsonschema.ShapeGridInput{Columns: json.RawMessage(`1`), Rows: rows, RowGap: math.Max(composeGapPt(c, ctx), composeZeroGapPt), VerticalAlign: "top"}, warnings, nil
}
func measuredComposeSegments(c *ComposeInput, ctx patterns.ExpandContext, reg *patterns.Registry) ([]*jsonschema.ShapeGridInput, []float64, []string, error) {
	ctx, err := composeContentContext(c, ctx)
	if err != nil {
		return nil, nil, nil, err
	}
	if c.Banner != nil || c.Callout != nil {
		ctx.LayoutBounds.Width -= 2 * subGridInsetEMU
		ctx.LayoutBounds.Height -= 2 * subGridInsetEMU
	}
	sizes := resolveSegmentSizes(c.Segments)
	// Initial geometry is based on fixed shares, then implicit panes receive
	// measured weights at those candidate widths. Fixed shares never normalize.
	bounds := measuredPaneBounds(c, ctx, sizes)
	grids, warnings, err := expandComposeSegments(c, ctx, composeLeafBounds(c, bounds, ctx), reg)
	if err != nil {
		return nil, nil, nil, err
	}
	// Every measured compose splits its implicit panes by what they measure: a
	// vertical stack by height, side by side by width (go-slide-creator-2kee4).
	sizes, err = measuredComposeShares(c, ctx, grids, bounds)
	if err != nil {
		return nil, nil, warnings, err
	}
	bounds = measuredPaneBounds(c, ctx, sizes)
	grids, warnings, err = expandComposeSegments(c, ctx, composeLeafBounds(c, bounds, ctx), reg)
	if err != nil {
		return nil, nil, warnings, err
	}
	if c.Direction == "horizontal" {
		if e := validateHorizontalSegmentRows(grids); e != nil {
			return nil, nil, warnings, e
		}
	}
	leafBounds := composeLeafBounds(c, bounds, ctx)
	for i, g := range grids {
		if composeHasNativeLeaf(c.Segments[i]) || c.Segments[i].HasDiagram() {
			need, e := composeNaturalHeight(g, float64(leafBounds[i].Width)/types.EMUPerPoint, ctx)
			if e != nil {
				return nil, nil, warnings, e
			}
			if float64(leafBounds[i].Height)/types.EMUPerPoint+0.5 < need {
				return nil, nil, warnings, fmt.Errorf("FIT_OVERFLOW: compose segment[%d] needs%.0fpt at readable size but its pane after headings/captions holds%.0fpt", i, need, float64(leafBounds[i].Height)/types.EMUPerPoint)
			}
		}
		grids[i], err = decorateComposePane(c.Segments[i], g, bounds[i], ctx)
		if err != nil {
			return nil, nil, warnings, fmt.Errorf("compose segment[%d]: %w", i, err)
		}
	}
	return grids, sizes, warnings, nil
}
func composeHasContentSize(c *ComposeInput) bool {
	for _, s := range c.Segments {
		if s.Size == "content" {
			return true
		}
	}
	return false
}
func measuredPaneBounds(c *ComposeInput, ctx patterns.ExpandContext, sizes []float64) []patterns.LayoutBounds {
	b := composeBaseBounds(ctx)
	axis := b.Height
	pos := b.Y
	if c.Direction == "horizontal" {
		axis = b.Width
		pos = b.X
	}
	seams := composeSeams(c, ctx)
	for _, g := range seams {
		axis -= int64(math.Round(g * types.EMUPerPoint))
	}
	out := make([]patterns.LayoutBounds, len(sizes))
	for i, share := range sizes {
		slot := b
		length := int64(math.Round(float64(axis) * share / 100))
		if c.Direction == "horizontal" {
			slot.X, slot.Width = pos, length
		} else {
			slot.Y, slot.Height = pos, length
		}
		slot.X += subGridInsetEMU
		slot.Y += subGridInsetEMU
		slot.Width -= 2 * subGridInsetEMU
		slot.Height -= 2 * subGridInsetEMU
		out[i] = slot
		pos += length
		if i < len(seams) {
			pos += int64(math.Round(seams[i] * types.EMUPerPoint))
		}
	}
	return out
}
func composeLeafBounds(c *ComposeInput, bounds []patterns.LayoutBounds, ctx patterns.ExpandContext) []patterns.LayoutBounds {
	out := append([]patterns.LayoutBounds(nil), bounds...)
	maxHead := 0.0
	if c.Direction == "horizontal" {
		for i, s := range c.Segments {
			maxHead = math.Max(maxHead, composePaneTextHeight(s.Heading, 18, true, float64(bounds[i].Width)/types.EMUPerPoint, ctx))
		}
	}
	for i, s := range c.Segments {
		if s.Heading == "" && s.Caption == "" {
			continue
		}
		head := composePaneTextHeight(s.Heading, 18, true, float64(bounds[i].Width)/types.EMUPerPoint, ctx)
		if c.Direction == "horizontal" {
			head = maxHead
		}
		caption := composePaneTextHeight(s.Caption, 10, false, float64(bounds[i].Width)/types.EMUPerPoint, ctx)
		gap := 0.0
		if head > 0 {
			gap += ctx.Gap(4)
		}
		if caption > 0 {
			gap += ctx.Gap(4)
		}
		out[i].Height -= int64((head+caption+gap)*types.EMUPerPoint) + 2*subGridInsetEMU
		out[i].Width -= 2 * subGridInsetEMU
		topGap := 0.0
		if head > 0 {
			topGap = ctx.Gap(4)
		}
		out[i].Y += int64((head+topGap)*types.EMUPerPoint) + subGridInsetEMU
		out[i].X += subGridInsetEMU
	}
	return out
}

// composeAxisPt is the length (pt) the panes of c share: the content height,
// or the width side by side, less the seams.
func composeAxisPt(c *ComposeInput, ctx patterns.ExpandContext) float64 {
	axis := float64(ctx.LayoutBounds.Height) / types.EMUPerPoint
	if c.Direction == "horizontal" {
		axis = float64(ctx.LayoutBounds.Width) / types.EMUPerPoint
	}
	for _, g := range composeSeams(c, ctx) {
		axis -= g
	}
	return axis
}

// composeSegmentNeed is the height (pt) a segment's grid needs at its bounds
// plus its heading, caption and frame.
func composeSegmentNeed(s SegmentInput, grid *jsonschema.ShapeGridInput, bounds patterns.LayoutBounds, ctx patterns.ExpandContext) (float64, error) {
	width := float64(bounds.Width) / types.EMUPerPoint
	need, err := composeNaturalHeight(grid, width, ctx)
	if s.Heading != "" || s.Caption != "" {
		need += composePaneTextHeight(s.Heading, 18, true, width, ctx) + composePaneTextHeight(s.Caption, 10, false, width, ctx) + 2*float64(subGridInsetEMU)/types.EMUPerPoint
		if s.Heading != "" {
			need += ctx.Gap(4)
		}
		if s.Caption != "" {
			need += ctx.Gap(4)
		}
	}
	return need, err
}

func measuredComposeShares(c *ComposeInput, ctx patterns.ExpandContext, grids []*jsonschema.ShapeGridInput, bounds []patterns.LayoutBounds) ([]float64, error) {
	axis := composeAxisPt(c, ctx)
	if axis <= 0 {
		return nil, fmt.Errorf("FIT_OVERFLOW: compose seams exhaust content area")
	}
	sizes := make([]float64, len(grids))
	weights := make([]float64, len(grids))
	remaining := 100.0
	weight := 0.0
	implicit := 0
	needs := make([]float64, len(grids))
	for i, s := range c.Segments {
		need, err := composeSegmentNeed(s, grids[i], bounds[i], ctx)
		if err != nil {
			return nil, err
		}
		needs[i] = need
		switch {
		case s.SizePct > 0:
			sizes[i] = s.SizePct
			remaining -= sizes[i]
		case s.Size == "content":
			// Side by side the size is the width the content needs, not its height.
			if c.Direction == "horizontal" {
				need = composeWidthNeed(grids[i], axis, ctx, composeWidthGrow(c, axis))
			}
			sizes[i] = (need + 2*float64(subGridInsetEMU)/types.EMUPerPoint) / axis * 100
			remaining -= sizes[i]
		default:
			// Implicit panes of a stack share the height in proportion to what
			// they measure, so no pane floats over an empty band while a
			// neighbour is squeezed (go-slide-creator-2kee4). Side by side the
			// natural height says nothing of the width a pane needs: equal
			// shares unless smart_compose asks for the measured ones.
			weights[i] = math.Max(need, 1)
			if !c.SmartCompose && c.Direction == "horizontal" {
				weights[i] = 1
			}
			weight += weights[i]
			implicit++
		}
	}
	if remaining < 0 || implicit > 0 && remaining <= 0 {
		return nil, fmt.Errorf("FIT_OVERFLOW: compose content-sized and fixed panes leave no room; shorten content or split the slide")
	}
	if implicit == 0 {
		if math.Abs(remaining) > 0.1 {
			return nil, fmt.Errorf("compose fixed/content panes must fill their allocation or leave one implicit pane")
		}
		return sizes, nil
	}
	if fin, ok := composeFiniteShares(c, ctx, grids, bounds, needs, axis); ok {
		return fin, nil
	}
	if wide, ok := composeHorizontalShares(c, ctx, grids, sizes, remaining, axis); ok {
		sizes = wide
	} else if elastic, ok := composeElasticShares(c, ctx, grids, bounds, sizes, needs, remaining, axis); ok {
		sizes = elastic
	} else {
		for i := range sizes {
			if weights[i] > 0 {
				sizes[i] = remaining * weights[i] / weight
			}
		}
	}
	if err := validateContentPaneMinimums(c, ctx, grids, bounds, sizes, axis); err != nil {
		return nil, err
	}

	return sizes, nil
}

// composeElasticMinPct is the least share the chart / image panes of an
// elastic mix keep between them: a chart squeezed under it reads as a
// decoration. When the content panes' need leaves less, the mix falls back to
// the weights.
const composeElasticMinPct = 35.0

// composeElasticKeepPct is the share of the stack the chart / image / quote
// panes keep before a text or table pane grows its type or row pitch into the
// rest: a chart a table has squeezed to its minimum reads as a decoration.
const composeElasticKeepPct = 60.0

// composeElasticShares splits the implicit share of a vertical elastic mix
// (composeElasticMix): each content pane takes its measured need (plus its
// frame) and the chart / image panes share what is left equally. It reports
// false when the stack is not such a mix or the needs leave the elastic panes
// under composeElasticMinPct.
func composeElasticShares(c *ComposeInput, ctx patterns.ExpandContext, grids []*jsonschema.ShapeGridInput, bounds []patterns.LayoutBounds, sizes, needs []float64, remaining, axis float64) ([]float64, bool) {
	if !composeElasticMix(c) {
		return nil, false
	}
	frame := 2 * float64(subGridInsetEMU) / types.EMUPerPoint
	out := append([]float64(nil), sizes...)
	// A text or table pane takes its measured need; the room the elastic
	// panes can spare over composeElasticKeepPct goes to its larger type step
	// or row pitch (stackPane), so a table is not left at its compact rows
	// beside a quote or chart that has room to give.
	fill, ceilingPt := shapegrid.TextGrowPolicy(c.TypeScale, ctx.LayoutBounds.Width, 0)
	leaves := composeLeafBounds(c, bounds, ctx)
	panes := make([]stackPane, len(c.Segments))
	idx := []int{}
	for i, s := range c.Segments {
		if s.SizePct > 0 || s.Size == "content" || composeStackElastic(c, s) {
			continue
		}
		panes[i] = stackPane{min: needs[i] + frame}
		if p, ok := composeFinitePaneCeiling(c, ctx, i, grids[i], leaves[i], needs[i], axis, fill, ceilingPt); ok {
			panes[i] = p
		}
		idx = append(idx, i)
	}
	sub := make([]stackPane, len(idx))
	minSum := 0.0
	for n, i := range idx {
		sub[n] = panes[i]
		minSum += panes[i].min
	}
	room := remaining/100*axis - minSum - composeElasticKeepPct/100*axis
	h := make([]float64, len(idx))
	for n := range idx {
		h[n] = sub[n].min
	}
	if room > 0 {
		h = growStackPanes(sub, room)
	}
	left, elastic := remaining, 0
	for n, i := range idx {
		out[i] = math.Ceil(h[n]/axis*1000) / 10
		left -= out[i]
	}
	for _, s := range c.Segments {
		if s.SizePct <= 0 && s.Size != "content" && composeStackElastic(c, s) {
			elastic++
		}
	}
	if left < composeElasticMinPct {
		return nil, false
	}
	for i, s := range c.Segments {
		if s.SizePct <= 0 && s.Size != "content" && composeStackElastic(c, s) {
			out[i] = math.Round(left/float64(elastic)*100) / 100
		}
	}
	return out, true
}

func composePaneText(text string, size float64, bold bool) *jsonschema.GridCellInput {
	raw, _ := json.Marshal(map[string]any{"content": text, "size": size, "bold": bold, "vertical_align": "top", "align": "l"})
	return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(`"none"`), Text: raw}}
}
func composePaneTextHeight(text string, size float64, bold bool, width float64, ctx patterns.ExpandContext) float64 {
	if text == "" {
		return 0
	}
	h, err := composeCellNeed(composePaneText(text, size, bold), width, ctx)
	if err != nil {
		return math.Inf(1)
	}
	return h
}
func decorateComposePane(seg SegmentInput, g *jsonschema.ShapeGridInput, b patterns.LayoutBounds, ctx patterns.ExpandContext) (*jsonschema.ShapeGridInput, error) {
	if seg.Heading == "" && seg.Caption == "" {
		return g, nil
	}
	width, height := float64(b.Width)/types.EMUPerPoint, float64(b.Height)/types.EMUPerPoint
	head := composePaneTextHeight(seg.Heading, 18, true, width, ctx)
	caption := composePaneTextHeight(seg.Caption, 10, false, width, ctx)
	gap := ctx.Gap(4)
	gaps := 0.0
	if head > 0 {
		gaps += gap
	}
	if caption > 0 {
		gaps += gap
	}
	available := height - head - caption - gaps
	if available <= 2*float64(subGridInsetEMU)/types.EMUPerPoint {
		return nil, fmt.Errorf("FIT_OVERFLOW: pane heading/caption leave no readable content area")
	}
	var rows []jsonschema.GridRowInput
	if head > 0 {
		rows = append(rows, jsonschema.GridRowInput{MinHeight: head, MaxHeight: head, Cells: []*jsonschema.GridCellInput{composePaneText(seg.Heading, 18, true)}})
	}
	rows = append(rows, jsonschema.GridRowInput{Cells: []*jsonschema.GridCellInput{{Grid: g}}})
	if caption > 0 {
		rows = append(rows, jsonschema.GridRowInput{MinHeight: caption, MaxHeight: caption, Cells: []*jsonschema.GridCellInput{composePaneText(seg.Caption, 10, false)}})
	}
	return &jsonschema.ShapeGridInput{Columns: json.RawMessage(`1`), Rows: rows, RowGap: gap, VerticalAlign: "top"}, nil
}
func composeNaturalHeight(g *jsonschema.ShapeGridInput, width float64, ctx patterns.ExpandContext) (float64, error) {
	if g == nil || len(g.Rows) == 0 {
		return 0, fmt.Errorf("compose leaf has no rows")
	}
	cols, err := resolveColumnsDTO(g.Columns, g.Rows)
	if err != nil {
		return 0, err
	}
	gap := g.ColGap
	if gap == 0 {
		gap = g.Gap
	}
	if gap == 0 {
		gap = ctx.GutterPt()
	}
	rowGap := g.RowGap
	if rowGap == 0 {
		rowGap = g.Gap
	}
	if rowGap == 0 {
		rowGap = ctx.GutterPt()
	}
	usable := width - gap*float64(len(cols)-1)
	if usable <= 0 {
		return 0, fmt.Errorf("FIT_OVERFLOW: pane columns and gaps leave no text width")
	}
	if err := validateComposeGridOccupancy(g); err != nil {
		return 0, err
	}
	heights := make([]float64, len(g.Rows))
	occupied := make([][]bool, len(g.Rows))
	for r := range occupied {
		occupied[r] = make([]bool, len(cols))
	}
	for r, row := range g.Rows {
		if err := measureComposeRowCells(r, row, cols, usable, gap, occupied, heights, ctx); err != nil {
			return 0, err
		}

		heights[r] = math.Max(heights[r], row.MinHeight)
		if row.MaxHeight > 0 {
			heights[r] = math.Max(heights[r], row.MaxHeight)
		}
	}
	total := rowGap * float64(max(len(heights)-1, 0))
	for _, h := range heights {
		total += h
	}
	return total, nil
}
func composeRowNeed(row jsonschema.GridRowInput, width float64, ctx patterns.ExpandContext) (float64, error) {
	need := math.Max(row.MinHeight, row.MaxHeight)
	for _, c := range row.Cells {
		h, err := composeCellNeed(c, width, ctx)
		if err != nil {
			return 0, err
		}
		need = math.Max(need, h)
	}
	return need, nil
}
func composeCellNeed(cell *jsonschema.GridCellInput, width float64, ctx patterns.ExpandContext) (float64, error) {
	if cell == nil {
		return 0, nil
	}
	if cell.Grid != nil {
		h, err := composeNaturalHeight(cell.Grid, width-2*float64(subGridInsetEMU)/types.EMUPerPoint, ctx)
		return h + 2*float64(subGridInsetEMU)/types.EMUPerPoint, err
	}
	if cell.Shape != nil && len(cell.Shape.Text) > 0 {
		tb, err := shapegrid.ResolveTextInput(cell.Shape.Text)
		if err != nil {
			return 0, err
		}
		if tb == nil {
			return 0, nil
		}
		tb.ThemeFonts = pptx.ThemeFonts{Major: ctx.Theme.TitleFont, Minor: ctx.Theme.BodyFont}
		largest := 12.0
		for _, p := range tb.Paragraphs {
			for _, r := range p.Runs {
				largest = math.Max(largest, float64(r.FontSize)/100)
			}
		}
		lo := math.Ceil(2*pptx.ShapeTextInsetPt + largest*1.25)
		hi := math.Max(lo, 2000)
		fits := func(h float64) bool {
			return pptx.AutofitFitsFor(tb, pptx.RectEmu{CX: int64(width * types.EMUPerPoint), CY: int64(h * types.EMUPerPoint)})
		}
		if !fits(hi) {
			return 0, fmt.Errorf("FIT_OVERFLOW: pane text cannot fit at readable size in %.0fpt width", width)
		}
		for hi-lo > 1 {
			mid := math.Floor((hi + lo) / 2)
			if fits(mid) {
				hi = mid
			} else {
				lo = mid
			}
		}
		return hi, nil
	}
	if cell.Table != nil {
		// A table in a grid cell is drawn at the engine's default row pitch, which
		// the compact row plan MeasureTableHeight uses undercounts: a pane sized
		// to that need left the table no room to grow.
		measured := float64(generator.MeasureTableHeight(cell.Table.ToTableSpec(), int64(width*types.EMUPerPoint), 0)) / types.EMUPerPoint
		pitch := float64(generator.DefaultTableRowHeight) / types.EMUPerPoint * float64(len(cell.Table.Rows)+1)
		return math.Max(measured, pitch), nil
	}
	if cell.Image != nil || cell.Diagram != nil {
		return 72, nil
	}
	if len(cell.Layers) > 0 {
		return 48, nil
	}
	return 0, nil
}

// One pane per track keeps a child's lattice independent. Two half-gap
// spacer tracks put a native column rule at the centre of each seam.
func mergeMeasuredPanes(c *ComposeInput, grids []*jsonschema.ShapeGridInput, sizes []float64, ctx patterns.ExpandContext) *jsonschema.ShapeGridInput {
	b := composeBaseBounds(ctx)
	seams := composeSeams(c, ctx)
	axis := float64(b.Height) / types.EMUPerPoint
	if c.Direction == "horizontal" {
		axis = float64(b.Width) / types.EMUPerPoint
	}
	available := axis
	for _, g := range seams {
		available -= g
	}
	grid := &jsonschema.ShapeGridInput{ColGap: composeZeroGapPt, RowGap: composeZeroGapPt, VerticalAlign: "top"}
	// Panes that hold less than the area (composeFiniteShares) keep their
	// size: the seams take the rest as even gaps and the block is centred, so
	// the gap above the first pane and below the last equals them.
	balanced := c.Direction == "vertical" && composeFiniteStack(c) && composeSlackShare(sizes) > 0.5
	if balanced {
		seams = composeBalancedSeams(seams, axis, available*composeSharesSum(sizes)/100)
		grid.VerticalAlign = "center"
	}
	var widths []float64
	var cells []*jsonschema.GridCellInput
	var rules []int
	for i, g := range grids {
		pane := &jsonschema.GridCellInput{Grid: g}
		length := available * sizes[i] / 100
		if c.Direction == "horizontal" {
			composeCentreShortPane(g)
			widths = append(widths, length)
			cells = append(cells, pane)
		} else {
			row := jsonschema.GridRowInput{Height: length / axis * 100, Cells: []*jsonschema.GridCellInput{pane}}
			if balanced {
				row.MaxHeight = math.Ceil(length) + 1
			}
			grid.Rows = append(grid.Rows, row)
		}
		if i == len(grids)-1 {
			continue
		}
		if c.Direction == "horizontal" {
			widths = append(widths, math.Max(seams[i]/2, composeZeroGapPt), math.Max(seams[i]/2, composeZeroGapPt))
			cells = append(cells, &jsonschema.GridCellInput{}, &jsonschema.GridCellInput{})
			if c.Divider {
				rules = append(rules, len(widths)-2)
			}
		} else {
			gap := seams[i] / 2
			first := jsonschema.GridRowInput{Height: gap / axis * 100, Cells: []*jsonschema.GridCellInput{{}}}
			if gap == 0 {
				first.MinHeight, first.MaxHeight = composeZeroGapPt, composeZeroGapPt
			}
			if c.Divider {
				first.Rule = "below"
			}
			grid.Rows = append(grid.Rows, first, jsonschema.GridRowInput{Height: gap / axis * 100, MinHeight: first.MinHeight, MaxHeight: first.MaxHeight, Cells: []*jsonschema.GridCellInput{{}}})
		}
	}
	if c.Direction == "horizontal" {
		grid.Columns, _ = json.Marshal(widths)
		grid.Rows = []jsonschema.GridRowInput{{Cells: cells}}
		if c.Divider {
			grid.ColRule, _ = json.Marshal(rules)
		}
	} else {
		grid.Columns = json.RawMessage(`1`)
	}
	return grid
}

func validateContentPaneMinimums(c *ComposeInput, ctx patterns.ExpandContext, grids []*jsonschema.ShapeGridInput, bounds []patterns.LayoutBounds, sizes []float64, axis float64) error {
	if c.Direction != "vertical" || !composeHasContentSize(c) {
		return nil
	}

	for i, g := range grids {
		need, e := composeNaturalHeight(g, float64(bounds[i].Width)/types.EMUPerPoint, ctx)
		if e != nil {
			return e
		}
		if sizes[i]*axis/100+0.5 < need+2*float64(subGridInsetEMU)/types.EMUPerPoint {
			return fmt.Errorf("FIT_OVERFLOW: content-sized compose leaves segment[%d] %.0fpt but its readable minimum is%.0fpt; split the slide", i, sizes[i]*axis/100, need)
		}
	}
	return nil
}

func measureComposeRowCells(r int, row jsonschema.GridRowInput, cols []float64, usable, gap float64, occupied [][]bool, heights []float64, ctx patterns.ExpandContext) error {
	col := 0
	for _, cell := range row.Cells {
		for col < len(cols) && occupied[r][col] {
			col++
		}
		span := 1
		if cell != nil {
			span = max(cell.ColSpan, 1)
		}
		if col+span > len(cols) {
			return fmt.Errorf("COMPOSE_HORIZONTAL_TRUNCATION: row%d exceeds allocated columns; split or reduce cells", r)
		}
		w := gap * float64(span-1)
		for j := col; j < col+span; j++ {
			w += usable * cols[j] / 100
		}
		need, e := composeCellNeed(cell, w, ctx)
		if e != nil {
			return e
		}
		rows := 1
		if cell != nil {
			rows = max(cell.RowSpan, 1)
		}
		for j := r; j < min(r+rows, len(heights)); j++ {
			heights[j] = math.Max(heights[j], need/float64(rows))
			for x := col; x < col+span; x++ {
				occupied[j][x] = true
			}
		}
		col += span
	}
	return nil
}

// Side by side, a pane's width follows what its content needs. The need is
// the narrowest width at which the content stays within composeWidthReflow of
// the height it takes at the full width, i.e. wraps no line it did not wrap
// there (a short KPI column holds its figures
// in a narrow pane, a table of short cells its columns), floored at
// composeWidthColumnPt per lattice column. Chart and image panes need nothing
// and take the width the others leave, down to composeElasticMinPct; without
// one the slack is shared in proportion to need.
const (
	composeWidthReflow   = 1.1
	composeWidthColumnPt = 64.0
	composeWidthMinPct   = 18.0
)

// composeWidthNeed is the width (pt) a pane's grid holds its content in.
func composeWidthNeed(g *jsonschema.ShapeGridInput, hi float64, ctx patterns.ExpandContext, grow float64) float64 {
	w := composeWidthReflowNeed(g, hi, ctx, grow)
	for _, row := range g.Rows {
		for _, cell := range row.Cells {
			if cell != nil && cell.Table != nil {
				w = math.Max(w, composeTableWidthPt(cell.Table, 11*math.Max(grow, 1.2)))
			}
		}
	}
	return math.Min(w, hi)
}

// composeTableWidthPt is the width a table holds every cell on one line at
// fontPt: its longest cell per column at an average glyph width plus the cell
// margins. A table that is given less breaks a word across lines.
func composeTableWidthPt(t *jsonschema.TableInput, fontPt float64) float64 {
	cols := len(t.Headers)
	longest := make([]int, cols)
	for c, h := range t.Headers {
		longest[c] = len([]rune(h))
	}
	for _, row := range t.Rows {
		for c, cell := range row {
			if c < cols {
				longest[c] = max(longest[c], len([]rune(cell.Content)))
			}
		}
	}
	total := 0.0
	for _, n := range longest {
		total += float64(n)*0.56*fontPt + 16
	}
	return total
}

func composeWidthReflowNeed(g *jsonschema.ShapeGridInput, hi float64, ctx patterns.ExpandContext, grow float64) float64 {
	cols := 1
	if c, err := resolveColumnsDTO(g.Columns, g.Rows); err == nil {
		cols = len(c)
	}
	lo := composeWidthColumnPt * float64(cols)
	if lo >= hi {
		return hi
	}
	ref, err := composeNaturalHeight(g, hi, ctx)
	if err != nil {
		return hi
	}
	limit := ref*composeWidthReflow + 2
	// The text and table type grow into the pane (grow is the ratio of the
	// scale's body size to the written one), so the width is measured for the
	// grown line: a column that holds the written line wraps the grown one.
	fits := func(w float64) bool {
		h, e := composeNaturalHeight(g, w/grow, ctx)
		return e == nil && h <= limit
	}
	if fits(lo) {
		return lo
	}
	for hi-lo > 4 {
		mid := math.Floor((lo + hi) / 2)
		if fits(mid) {
			hi = mid
		} else {
			lo = mid
		}
	}
	return hi
}

// composeHorizontalShares splits the implicit width of a side-by-side
// compose by measured need. It reports false for any other stack, for
// smart_compose (its own density shares) and when a pane cannot be measured.
func composeHorizontalShares(c *ComposeInput, ctx patterns.ExpandContext, grids []*jsonschema.ShapeGridInput, sizes []float64, remaining, axis float64) ([]float64, bool) {
	if c.Direction != "horizontal" || c.SmartCompose {
		return nil, false
	}
	frame := 2 * float64(subGridInsetEMU) / types.EMUPerPoint
	need := make([]float64, len(grids))
	elastic, content, sum := 0, 0, 0.0
	for i, s := range c.Segments {
		if s.SizePct > 0 || s.Size == "content" {
			continue
		}
		if composeElasticPane(s) {
			elastic++
			continue
		}
		w := composeWidthNeed(grids[i], axis*remaining/100-frame, ctx, composeWidthGrow(c, axis))
		need[i] = math.Max(w+frame, axis*composeWidthMinPct/100)
		sum += need[i]
		content++
	}
	room := axis * remaining / 100
	out := append([]float64(nil), sizes...)
	switch {
	case elastic > 0:
		if content == 0 {
			return nil, false
		}
		keep := room * composeElasticMinPct / 100
		if sum > room-keep {
			for i := range need {
				need[i] *= (room - keep) / sum
			}
		}
		left := room
		for i, s := range c.Segments {
			if need[i] > 0 {
				out[i] = need[i] / axis * 100
				left -= need[i]
			} else if s.SizePct <= 0 && s.Size != "content" && composeElasticPane(s) {
				out[i] = -1
			}
		}
		for i := range out {
			if out[i] == -1 {
				out[i] = left / float64(elastic) / axis * 100
			}
		}
	default:
		for i := range need {
			if need[i] > 0 {
				out[i] = remaining * need[i] / sum
			}
		}
	}
	return out, true
}

// composeWidthGrow is the ratio of the deck's grown body size to the 12pt a
// native pane is written at (1 without a type scale).
func composeWidthGrow(c *ComposeInput, axisPt float64) float64 {
	_, ceiling := shapegrid.TextGrowPolicy(c.TypeScale, int64(axisPt*types.EMUPerPoint), 0)
	return math.Min(math.Max(ceiling/12, 1), 1.6)
}

func composeSharesSum(sizes []float64) float64 {
	sum := 0.0
	for _, v := range sizes {
		sum += v
	}
	return sum
}

// composeSlackShare is the share of the axis the panes leave unclaimed.
func composeSlackShare(sizes []float64) float64 { return 100 - composeSharesSum(sizes) }

// composeBalancedSeams widens each seam so the gaps between panes and the
// margin above the first and below the last are equal: blockPt is the height
// of the panes, axis the height of the stack.
func composeBalancedSeams(seams []float64, axis, blockPt float64) []float64 {
	out := append([]float64(nil), seams...)
	if len(out) == 0 {
		return out
	}
	gap := (axis - blockPt) / float64(len(out)+2)
	for i := range out {
		out[i] = math.Max(out[i], gap)
	}
	return out
}

// composeCentreShortPane centres a side-by-side pane whose rows are all
// content-sized (a KPI row, a stat): beside a taller pane it hangs from the top
// over an empty band otherwise (go-slide-creator-2kee4).
func composeCentreShortPane(g *jsonschema.ShapeGridInput) {
	if g == nil || len(g.Rows) == 0 || g.VerticalAlign != "" && g.VerticalAlign != "top" && g.VerticalAlign != "auto" {
		return
	}
	for _, row := range g.Rows {
		if row.MaxHeight <= 0 && row.Height <= 0 {
			return
		}
	}
	g.VerticalAlign = "center"
}
