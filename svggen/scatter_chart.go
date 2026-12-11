package svggen

import (
	"fmt"
	"math"

	"github.com/sebahrens/json2pptx/svggen/core"
)

// =============================================================================
// Scatter Chart
// =============================================================================

// ScatterChartConfig holds configuration for scatter charts.
type ScatterChartConfig struct {
	ChartConfig

	// PointSize is the default point size.
	PointSize float64

	// PointShape is the marker shape.
	PointShape MarkerShape

	// ShowLabels enables labels on points.
	ShowLabels bool

	// VariableSize enables bubble chart mode.
	VariableSize bool

	// SizeRange is the [minimum, maximum] bubble DIAMETER in points for bubble
	// mode. The largest size value in the whole chart is drawn at the maximum;
	// every other bubble's AREA is proportional to its value. The minimum is
	// only a visibility floor for zero and near-zero sizes (see
	// BubbleSizeScale).
	SizeRange [2]float64
}

// DefaultScatterChartConfig returns default scatter chart configuration.
func DefaultScatterChartConfig(width, height float64) ScatterChartConfig {
	return ScatterChartConfig{
		ChartConfig: DefaultChartConfig(width, height),
		// An 8pt disc at slide scale: the earlier 6pt marker under a 2pt halo
		// left a speck in a slide-wide plot (go-slide-creator-n978t).
		PointSize:    scatterPointSize,
		PointShape:   MarkerCircle,
		ShowLabels:   false,
		VariableSize: false,
		// A 84pt maximum keeps the largest bubble the size it had under the
		// old linear mapping (8 * 0.5 * (1+20)).
		SizeRange: [2]float64{3, 84},
	}
}

// scatterPointSize is the default scatter marker diameter (8pt), and
// scatterPointHalo the page-coloured ring that separates overlapping markers.
const (
	scatterPointSize = 11.0
	scatterPointHalo = 1.0
)

// ScatterChart renders scatter/bubble charts.
type ScatterChart struct {
	builder *SVGBuilder
	config  ScatterChartConfig

	// xAxisCfg is the x-axis configuration drawAxes actually drew with; the
	// legend is placed below it (go-slide-creator-jp5d).
	xAxisCfg AxisConfig

	// labelArea is the region a point label may occupy, set per Draw. A zero
	// area (a chart drawn through drawPointLabels alone) constrains nothing.
	labelArea Rect
}

// scatterLabelEdgePad keeps a point label off the canvas's right edge, and
// scatterLabelMinEm is the least width, in ems, a shortened label is worth
// drawing at.
const (
	scatterLabelEdgePad = 4.0
	scatterLabelMinEm   = 3.0
)

// NewScatterChart creates a new scatter chart renderer.
func NewScatterChart(builder *SVGBuilder, config ScatterChartConfig) *ScatterChart {
	return &ScatterChart{
		builder: builder,
		config:  config,
	}
}

// Draw renders the scatter chart.
func (sc *ScatterChart) Draw(data ChartData) error {
	if len(data.Series) == 0 {
		return fmt.Errorf("scatter chart requires at least one series")
	}

	b := sc.builder
	style := b.StyleGuide()
	colors := sc.getColors(style, len(data.Series))

	// Check capacity: for scatter charts, total points = sum of all series values.
	totalPoints := 0
	for _, s := range data.Series {
		totalPoints += len(s.Values)
	}
	for _, f := range core.CheckCapacity(len(data.Series), 0, totalPoints) {
		b.AddFinding(f)
	}

	// Calculate domains early so we can probe y-axis label widths and grow
	// MarginLeft before layout if labels would clip into the title/legend area.
	sc.config.ResolveValueFormatter(chartDataValues(data), true)

	xMin, xMax := sc.calculateXDomain(data)
	yMin, yMax := sc.calculateYDomain(data)
	EnsureYAxisFits(b, &sc.config.ChartConfig, yMin, yMax)

	// Calculate layout (shared across Cartesian chart types)
	layout := ComputeCartesianLayout(sc.config.ChartConfig, style, data.Title, data.Subtitle, data.Footnote, len(data.Series))
	plotArea := layout.PlotArea
	legendHeight := layout.LegendHeight

	// Refine legend height so multi-row legends aren't clipped.
	if sc.config.ShowLegend {
		RefineLegendHeightForced(b, style, data.Series, &plotArea, &legendHeight, sc.config.ForceLegendSingleSeries)
	}

	// Create scales
	xScale := NewLinearScale(xMin, xMax)
	xScale.SetRangeLinear(plotArea.X, plotArea.X+plotArea.W)
	xScale.Nice(true)

	yScale := NewLinearScale(yMin, yMax)
	yScale.SetRangeLinear(plotArea.Y+plotArea.H, plotArea.Y)
	yScale.Nice(true)

	// Draw grid
	if sc.config.ShowGrid {
		sc.drawGrid(plotArea, xScale, yScale)
	}

	// Draw axes
	if sc.config.ShowAxes {
		sc.drawAxes(plotArea, xScale, yScale)
	}

	// Draw points
	// Point labels stay inside the plot's height and between the value axis
	// and the canvas's right edge.
	sc.labelArea = Rect{X: plotArea.X, Y: plotArea.Y, W: sc.config.Width - scatterLabelEdgePad - plotArea.X, H: plotArea.H}
	sc.drawPoints(data, xScale, yScale, colors)

	// Draw title
	drawChartHeader(b, sc.config.Width, sc.config.ShowTitle, data.Title, data.Subtitle)

	// Draw legend
	if sc.config.ShowLegend && (len(data.Series) > 1 || sc.config.ForceLegendSingleSeries) {
		legendConfig := PresentationLegendConfig(style)
		legendConfig.MarkerShape = LegendMarkerCircle

		legend := NewLegend(b, legendConfig)

		items := make([]LegendItem, len(data.Series))
		for i, series := range data.Series {
			items[i] = LegendItem{
				Label: series.Name,
				Color: colors[i%len(colors)],
			}
		}
		legend.SetItems(items)

		legendBounds := Rect{
			X: plotArea.X,
			Y: plotArea.Y + plotArea.H + XAxisFooterHeight(style, sc.resolvedXAxisConfig()),
			W: plotArea.W,
			H: legendHeight,
		}
		legend.Draw(legendBounds)
	}

	// Draw footnote
	if data.Footnote != "" {
		footnoteConfig := DefaultFootnoteConfig()
		footnoteConfig.Text = data.Footnote
		footnote := NewFootnote(b, footnoteConfig)
		footnote.Draw(Rect{
			X: 0,
			Y: sc.config.Height - layout.FooterHeight,
			W: sc.config.Width,
			H: layout.FooterHeight,
		})
	}

	return nil
}

// calculateXDomain calculates the x-axis domain.
// Returns tight bounds; Nice() on the scale provides clean tick-aligned rounding.
func (sc *ScatterChart) calculateXDomain(data ChartData) (min, max float64) {
	if len(data.Series) == 0 || len(data.Series[0].XValues) == 0 {
		return 0, 1
	}

	min = data.Series[0].XValues[0]
	max = data.Series[0].XValues[0]

	for _, series := range data.Series {
		for _, v := range series.XValues {
			if v < min {
				min = v
			}
			if v > max {
				max = v
			}
		}
	}

	// Handle degenerate case.
	if min == max {
		if min == 0 {
			return 0, 1
		}
		offset := math.Abs(min) * 0.1
		if offset == 0 {
			offset = 1
		}
		return min - offset, max + offset
	}

	// Add small padding (~5%) so extreme points don't touch axis edges.
	span := max - min
	min -= span * 0.05
	max += span * 0.05

	return min, max
}

// calculateYDomain calculates the y-axis domain.
// Returns tight bounds; Nice() on the scale provides clean tick-aligned rounding.
func (sc *ScatterChart) calculateYDomain(data ChartData) (min, max float64) {
	if len(data.Series) == 0 || len(data.Series[0].Values) == 0 {
		return 0, 1
	}

	min = data.Series[0].Values[0]
	max = data.Series[0].Values[0]

	for _, series := range data.Series {
		for _, v := range series.Values {
			if v < min {
				min = v
			}
			if v > max {
				max = v
			}
		}
	}

	// Handle degenerate case.
	if min == max {
		if min == 0 {
			return 0, 1
		}
		offset := math.Abs(min) * 0.1
		if offset == 0 {
			offset = 1
		}
		return min - offset, max + offset
	}

	// Add small padding (~5%) so extreme points don't touch axis edges.
	span := max - min
	min -= span * 0.05
	max += span * 0.05

	return min, max
}

// drawGrid draws the chart grid.
func (sc *ScatterChart) drawGrid(plotArea Rect, xScale, yScale *LinearScale) {
	b := sc.builder

	// Light horizontal gridlines only: with both directions drawn the points
	// sat in a full grid box (go-slide-creator-n978t). The x ticks and their
	// labels carry the horizontal reading.
	gridConfig := DefaultGridConfig()
	_ = xScale

	b.Push()
	b.SetStrokeColor(gridConfig.Color)
	b.SetStrokeWidth(gridConfig.StrokeWidth)
	b.SetDashes(gridConfig.DashPattern...)

	// Horizontal grid lines
	yTicks := yScale.Ticks(5)
	for _, v := range yTicks {
		y := yScale.Scale(v)
		if y < plotArea.Y-0.5 || y > plotArea.Y+plotArea.H+0.5 {
			continue // skip out-of-bounds ticks
		}
		b.DrawLine(plotArea.X, y, plotArea.X+plotArea.W, y)
	}

	b.Pop()
}

// drawAxes draws the chart axes.
func (sc *ScatterChart) drawAxes(plotArea Rect, xScale, yScale *LinearScale) {
	b := sc.builder

	// The shared axis functions (DrawLinearAxis, DrawCartesianYAxis) add the
	// origin offset (plotArea.X/Y) to each tick position, so scales must
	// output relative positions within [0, W] / [0, H].  The caller's scales
	// use absolute ranges, so we create relative copies for axis drawing.
	relXScale := NewLinearScale(xScale.domainMin, xScale.domainMax)
	relXScale.SetRangeLinear(0, plotArea.W)

	relYScale := NewLinearScale(yScale.domainMin, yScale.domainMax)
	relYScale.SetRangeLinear(plotArea.H, 0)

	// X axis
	xAxisConfig := DefaultAxisConfig(AxisPositionBottom)
	xAxisConfig.Title = sc.config.XAxisTitle
	xAxisConfig.RangeExtent = plotArea.W
	xAxis := NewAxis(b, xAxisConfig)
	xAxis.DrawLinearAxis(relXScale, plotArea.X, plotArea.Y+plotArea.H)

	// Y axis (shared)
	DrawCartesianYAxis(b, plotArea, relYScale, sc.config.YAxisTitle, sc.config.ValueFmt)
}

// drawPoints draws the scatter points.
//
//nolint:gocognit,gocyclo // complex chart rendering logic
func (sc *ScatterChart) drawPoints(data ChartData, xScale, yScale *LinearScale, colors []Color) {
	b := sc.builder

	var pending []scatterLabel

	var sizeScale *BubbleSizeScale
	if sc.config.VariableSize {
		sizeScale = NewBubbleSizeScale(data.Series, sc.config.SizeRange[0], sc.config.SizeRange[1], sc.config.PointSize)
	}

	for seriesIdx, series := range data.Series {
		pointConfig := DefaultPointSeriesConfig()
		pointConfig.Color = colors[seriesIdx%len(colors)]
		pointConfig.Size = sc.config.PointSize
		pointConfig.StrokeWidth = scatterPointHalo
		pointConfig.Shape = sc.config.PointShape
		// Let PointSeries handle labels only when the config explicitly requests it.
		// We render labels ourselves below with scatter-specific positioning.
		pointConfig.ShowLabels = false

		if series.Color != nil {
			pointConfig.Color = *series.Color
		}

		// Bubble mode: one chart-wide, area-proportional size scale shared by
		// every series (go-slide-creator-b7qqg.20, .21).
		if sizeScale != nil && len(series.BubbleValues) > 0 {
			pointConfig.AreaScale = sizeScale
		}

		ps := NewPointSeries(b, pointConfig)

		points := make([]DataPoint, len(series.Values))
		for i, v := range series.Values {
			x := 0.0
			if i < len(series.XValues) {
				x = series.XValues[i]
			}
			label := ""
			if i < len(series.Labels) {
				label = series.Labels[i]
			}
			// When ShowLabels is enabled and no explicit label is provided,
			// auto-generate a value label from the y-value so that data
			// points are always annotated (matching other chart types'
			// ShowValues behaviour).
			if label == "" && sc.config.ShowLabels {
				if math.Abs(v) >= 10 {
					label = fmt.Sprintf("%.0f", v)
				} else {
					label = fmt.Sprintf("%.1f", v)
				}
			}
			bubbleSize := 0.0
			if i < len(series.BubbleValues) {
				bubbleSize = series.BubbleValues[i]
			}
			points[i] = DataPoint{
				X:     x,
				Y:     v,
				Value: bubbleSize, // Value is used by getPointSize when SizeScale is set
				Label: label,
			}
		}

		ps.DrawLinear(points, xScale, yScale)

		// Collect the labels; they are placed once, after every series is
		// drawn. Placing them per series meant the collision set was reset for
		// each one, so labels from different series were laid straight over
		// each other — six series of nine points produced a wall of overlapping
		// text with no finding to say so (go-slide-creator-daqp).
		for _, pt := range points {
			if pt.Label == "" {
				continue
			}
			lab := scatterLabel{
				x:      xScale.Scale(pt.X),
				y:      yScale.Scale(pt.Y),
				text:   pt.Label,
				radius: sc.config.PointSize / 2,
				fill:   pointConfig.Color.WithAlpha(pointConfig.Opacity).BlendOver(b.StyleGuide().Palette.Background),
			}
			if pointConfig.AreaScale != nil {
				lab.radius = pointConfig.AreaScale.Diameter(pt.Value) / 2
			}
			pending = append(pending, lab)
		}
	}

	sc.drawPointLabels(pending)
}

// scatterLabel is one point's label and the position it belongs to.
type scatterLabel struct {
	x, y float64
	text string
	// radius is the marker's radius, and fill its opaque colour: a bubble's
	// label clears the bubble's own edge, or sits inside it in an ink measured
	// on the fill.
	radius float64
	fill   Color
}

const (
	// scatterMaxLabels is the point count past which labelling every point is
	// noise rather than information: the chart becomes a field of text with the
	// data underneath it. Above this the labels are dropped and reported.
	scatterMaxLabels = 15
	// scatterDenseLabels / scatterCrowdedLabels are the counts at which the
	// label font and length start shrinking.
	scatterDenseLabels   = 10
	scatterCrowdedLabels = 15
)

// drawPointLabels places every collected point label with one shared collision
// set, or reports why it placed none.
func (sc *ScatterChart) drawPointLabels(labels []scatterLabel) {
	if len(labels) == 0 {
		return
	}
	b := sc.builder
	style := b.StyleGuide()

	// Past the readable count, labelling every point buries the chart. The
	// caller can still ask for them explicitly.
	if len(labels) > scatterMaxLabels && !sc.config.ShowLabels {
		b.AddFinding(Finding{
			Field:    "series[].labels",
			Code:     FindingScatterLabelSkipped,
			Message:  fmt.Sprintf("%d point labels dropped — above %d the labels cover the plot they describe; label the points that matter, or set show_values to force all of them", len(labels), scatterMaxLabels),
			Severity: "warning",
			Fix: &FixSuggestion{
				Kind:   FixKindReduceItems,
				Params: map[string]any{"labelled_points": len(labels), "max_readable": scatterMaxLabels},
			},
		})
		return
	}

	minFont := b.MinFontSize()
	labelFontSize := math.Max(minFont, style.Typography.SizeSmall)
	maxLabelChars := 20
	switch {
	case len(labels) >= scatterCrowdedLabels:
		labelFontSize = minFont
		maxLabelChars = 15
	case len(labels) >= scatterDenseLabels:
		labelFontSize = math.Max(minFont, labelFontSize-0.5)
		maxLabelChars = 18
	}

	b.Push()
	defer b.Pop()
	b.SetFontSize(labelFontSize)
	b.SetFontWeight(style.Typography.WeightNormal)
	b.SetTextColor(style.Palette.TextPrimary)

	p := &scatterLabelPlacer{b: b, labels: labels, area: sc.labelArea, font: labelFontSize, labelH: labelFontSize * 1.3}
	skipped := 0
	for li, lab := range labels {
		lbl := lab.text
		if len([]rune(lbl)) > maxLabelChars {
			lbl = string([]rune(lbl)[:maxLabelChars-1]) + "\u2026"
		}
		labelW, _ := b.MeasureText(lbl)
		labelW *= 1.1 // safety margin
		offset := math.Max(lab.radius, sc.config.PointSize/2) + 3
		if sc.config.VariableSize && p.placeInside(lab, lbl, labelW) {
			continue
		}
		if !p.placeBeside(li, lab, lbl, labelW, offset) {
			skipped++
		}
	}

	// One finding for the whole chart: a finding per skipped label flooded the
	// report and was then truncated, which told the agent nothing.
	if skipped > 0 {
		b.AddFinding(Finding{
			Field:    "series[].labels",
			Code:     FindingScatterLabelSkipped,
			Message:  fmt.Sprintf("%d of %d point labels skipped — every position around the point overlapped a label or a marker, or left the plot", skipped, len(labels)),
			Severity: "info",
			Fix: &FixSuggestion{
				// A collision is a room problem: a wider canvas fits the same
				// labels. Dropping them for density is the other finding above,
				// and that one says to reduce.
				Kind:   FixKindIncreaseCanvas,
				Params: map[string]any{"skipped": skipped, "labelled_points": len(labels)},
			},
		})
	}
}

// scatterLabelRect is a label's box.
type scatterLabelRect struct {
	x1, y1, x2, y2 float64
}

// scatterLabelSpot is one place a label can go beside its point.
type scatterLabelSpot struct {
	x, y  float64
	align TextAlign
	rect  scatterLabelRect
}

// scatterLabelPlacer places the point labels of one chart against one shared
// set of occupied boxes.
type scatterLabelPlacer struct {
	b      *SVGBuilder
	labels []scatterLabel
	area   Rect // where a label may go; zero constrains nothing
	font   float64
	labelH float64
	placed []scatterLabelRect
}

// scatterLabelPad is the clearance kept between two labels.
const scatterLabelPad = 2.0

// overlaps reports whether r comes within the pad of a label already placed.
func (p *scatterLabelPlacer) overlaps(r scatterLabelRect) bool {
	for _, o := range p.placed {
		if r.x1-scatterLabelPad < o.x2+scatterLabelPad && r.x2+scatterLabelPad > o.x1-scatterLabelPad &&
			r.y1-scatterLabelPad < o.y2+scatterLabelPad && r.y2+scatterLabelPad > o.y1-scatterLabelPad {
			return true
		}
	}
	return false
}

// inArea reports whether r lies in the label area. A label placed right of a
// point near the plot's right edge ran off the canvas ("Vendor onboardi"): it
// now goes to the left, above or below instead (go-slide-creator-fchaq).
func (p *scatterLabelPlacer) inArea(r scatterLabelRect) bool {
	a := p.area
	if a.W <= 0 || a.H <= 0 {
		return true
	}
	return r.x1 >= a.X-0.5 && r.x2 <= a.X+a.W+0.5 && r.y1 >= a.Y-p.labelH*0.5 && r.y2 <= a.Y+a.H+0.5
}

// onMarker reports whether r covers another point's marker: a label must not
// be set across its neighbour's dot or bubble.
func (p *scatterLabelPlacer) onMarker(r scatterLabelRect, self int) bool {
	for i, other := range p.labels {
		if i == self || other.radius <= 0 {
			continue
		}
		nx := clampF(other.x, r.x1, r.x2)
		ny := clampF(other.y, r.y1, r.y2)
		if math.Hypot(nx-other.x, ny-other.y) < other.radius-1 {
			return true
		}
	}
	return false
}

// free reports whether a label may take r.
func (p *scatterLabelPlacer) free(r scatterLabelRect, self int) bool {
	return p.inArea(r) && !p.overlaps(r) && !p.onMarker(r, self)
}

// placeInside sets a bubble's label on the bubble when the bubble is wide
// enough for it: the label then cannot be read as belonging to a neighbour.
func (p *scatterLabelPlacer) placeInside(lab scatterLabel, text string, w float64) bool {
	if lab.radius <= 0 {
		return false
	}
	half := math.Sqrt(math.Max(0, lab.radius*lab.radius-(p.labelH/2)*(p.labelH/2)))
	r := scatterLabelRect{lab.x - w/2, lab.y - p.labelH/2, lab.x + w/2, lab.y + p.labelH/2}
	if w/2+scatterLabelPad > half || p.overlaps(r) {
		return false
	}
	p.b.Push()
	p.b.SetTextColor(lab.fill.TextColorFor())
	p.b.DrawText(text, lab.x, lab.y, TextAlignCenter, TextBaselineMiddle)
	p.b.Pop()
	p.placed = append(p.placed, r)
	return true
}

// spots lists the places a label of width w can take beside its point, in
// order of preference: right, above, left, below, then the four diagonals,
// which in a crowded or narrow plot are often the only free ones.
func (p *scatterLabelPlacer) spots(px, py, w, offset float64) []scatterLabelSpot {
	h := p.labelH
	out := []scatterLabelSpot{
		{x: px + offset, y: py - h/4, align: TextAlignLeft, rect: scatterLabelRect{px + offset, py - h, px + offset + w, py}},
		{x: px, y: py - offset - 2, align: TextAlignCenter, rect: scatterLabelRect{px - w/2, py - offset - h - 2, px + w/2, py - offset - 2}},
		{x: px - offset, y: py - h/4, align: TextAlignRight, rect: scatterLabelRect{px - offset - w, py - h, px - offset, py}},
		{x: px, y: py + offset + h, align: TextAlignCenter, rect: scatterLabelRect{px - w/2, py + offset, px + w/2, py + offset + h}},
	}
	diag := offset * 0.72
	for _, d := range [][2]float64{{1, -1}, {1, 1}, {-1, -1}, {-1, 1}} {
		spot := scatterLabelSpot{x: px + d[0]*diag, align: TextAlignLeft}
		x1 := spot.x
		if d[0] < 0 {
			spot.align = TextAlignRight
			x1 = spot.x - w
		}
		y2 := py - diag
		if d[1] > 0 {
			y2 = py + diag + h
		}
		spot.y = y2 - h/4
		spot.rect = scatterLabelRect{x1, y2 - h, x1 + w, y2}
		out = append(out, spot)
	}
	return out
}

// placeBeside sets a label in the first free spot beside its point. When no
// spot holds the whole label it is shortened into the roomier of the two
// horizontal sides rather than dropped; it reports false when even that
// cannot be placed.
func (p *scatterLabelPlacer) placeBeside(self int, lab scatterLabel, text string, w, offset float64) bool {
	spots := p.spots(lab.x, lab.y, w, offset)
	for _, s := range spots {
		if p.free(s.rect, self) {
			p.b.DrawText(text, s.x, s.y, s.align, TextBaselineBottom)
			p.placed = append(p.placed, s.rect)
			return true
		}
	}
	if p.area.W <= 0 {
		return false
	}
	side, avail := spots[0], p.area.X+p.area.W-spots[0].rect.x1
	if left := spots[2].rect.x2 - p.area.X; left > avail {
		side, avail = spots[2], left
	}
	short := p.b.TruncateToWidth(text, avail/1.1)
	if avail < p.font*scatterLabelMinEm || short == "" || short == text {
		return false
	}
	sw, _ := p.b.MeasureText(short)
	sw *= 1.1
	r := scatterLabelRect{side.rect.x1, side.rect.y1, side.rect.x1 + sw, side.rect.y2}
	if side.align == TextAlignRight {
		r = scatterLabelRect{side.rect.x2 - sw, side.rect.y1, side.rect.x2, side.rect.y2}
	}
	if !p.free(r, self) {
		return false
	}
	p.b.DrawText(short, side.x, side.y, side.align, TextBaselineBottom)
	p.placed = append(p.placed, r)
	return true
}

// getColors returns colors for the series.
func (sc *ScatterChart) getColors(style *StyleGuide, count int) []Color {
	return resolveColors(sc.config.Colors, style, count)
}

// resolvedXAxisConfig returns the x-axis configuration drawAxes drew with,
// falling back to the bottom-axis default when the axes were suppressed.
func (sc *ScatterChart) resolvedXAxisConfig() AxisConfig {
	if sc.xAxisCfg.TickCount == 0 {
		cfg := DefaultAxisConfig(AxisPositionBottom)
		cfg.Title = sc.config.XAxisTitle
		return cfg
	}
	return sc.xAxisCfg
}
