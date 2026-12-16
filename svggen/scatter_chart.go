package svggen

import (
	"fmt"
	"math"
	"strings"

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
	colors := resolveColors(sc.config.Colors, style, len(data.Series))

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
			Y: plotArea.Y + plotArea.H + XAxisFooterHeight(style, resolvedXAxis(sc.xAxisCfg, sc.config.XAxisTitle)),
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
	return paddedDomain(data.Series, func(s ChartSeries) []float64 { return s.XValues })
}

// calculateYDomain calculates the y-axis domain.
// Returns tight bounds; Nice() on the scale provides clean tick-aligned rounding.
func (sc *ScatterChart) calculateYDomain(data ChartData) (min, max float64) {
	return paddedDomain(data.Series, func(s ChartSeries) []float64 { return s.Values })
}

// paddedDomain is the tight min/max of the selected values over all series,
// widened by about 5% so extreme points do not touch the axis edges. An empty
// first series gives 0..1 and a single repeated value a +/-10% window.
func paddedDomain(series []ChartSeries, sel func(ChartSeries) []float64) (min, max float64) {
	if len(series) == 0 || len(sel(series[0])) == 0 {
		return 0, 1
	}

	min = sel(series[0])[0]
	max = min

	for _, s := range series {
		for _, v := range sel(s) {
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
	switch {
	case len(labels) >= scatterCrowdedLabels:
		labelFontSize = minFont
	case len(labels) >= scatterDenseLabels:
		labelFontSize = math.Max(minFont, labelFontSize-0.5)
	}

	b.Push()
	defer b.Pop()
	b.SetFontSize(labelFontSize)
	b.SetFontWeight(style.Typography.WeightNormal)
	b.SetTextColor(style.Palette.TextPrimary)

	p := &scatterLabelPlacer{b: b, labels: labels, area: sc.labelArea, font: labelFontSize, labelH: labelFontSize * 1.3}
	// A long label wraps onto lines of about a quarter of the plot instead of
	// being cut to a stub ("Other consumer te…"); only a label that needs more
	// than scatterLabelMaxLines lines is shortened, and that is reported.
	wrapW := math.Max(labelFontSize*scatterLabelMinEm*4, sc.labelArea.W*scatterLabelWrapShare)
	skipped, truncated, leadered := 0, 0, 0
	var skippedIdx []int
	for li, lab := range labels {
		offset := math.Max(lab.radius, sc.config.PointSize/2) + 3
		done, cutAny := false, false
		// A label that finds no room at the usual width is tried again on
		// narrower, taller lines before it is given up.
		for _, share := range []float64{1, 0.65, 0.45} {
			lines, cut := p.wrapLabel(lab.text, math.Max(wrapW*share, labelFontSize*scatterLabelMinEm*2))
			cutAny = cutAny || cut
			labelW := 0.0
			for _, l := range lines {
				w, _ := b.MeasureText(l)
				labelW = math.Max(labelW, w*1.1) // safety margin
			}
			if sc.config.VariableSize && p.placeInside(lab, lines, labelW) {
				done = true
				break
			}
			placed, led := p.placeBeside(li, lab, lines, labelW, offset)
			if placed {
				done = true
				if led {
					leadered++
				}
				break
			}
		}
		if !done {
			skipped++
			skippedIdx = append(skippedIdx, li)
		} else if cutAny {
			truncated++
		}
	}
	_ = leadered

	// A label that found no spot is not lost: its point gets a number and a
	// key lists the numbered labels in a free corner of the plot
	// (go-slide-creator-en5go).
	if len(skippedIdx) > 0 {
		if numbered := p.numberSkipped(skippedIdx); numbered > 0 {
			skipped -= numbered
			b.AddFinding(Finding{
				Field:    "series[].labels",
				Code:     FindingScatterLabelSkipped,
				Message:  fmt.Sprintf("%d of %d point labels did not fit beside their points; they are numbered on the chart and listed in a key", numbered, len(labels)),
				Severity: "info",
				Fix: &FixSuggestion{
					Kind:   FixKindIncreaseCanvas,
					Params: map[string]any{"numbered": numbered, "labelled_points": len(labels)},
				},
			})
		}
	}

	// One finding for the whole chart: a finding per skipped label flooded the
	// report and was then truncated, which told the agent nothing.
	if skipped > 0 {
		b.AddFinding(Finding{
			Field:    "series[].labels",
			Code:     FindingScatterLabelSkipped,
			Message:  fmt.Sprintf("%d of %d point labels skipped — every position around the point, leader lines included, overlapped a label or a marker, or left the plot; shorten the labels, label fewer points or give the chart more room", skipped, len(labels)),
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
	if truncated > 0 {
		b.AddFinding(Finding{
			Field:    "series[].labels",
			Code:     FindingLabelTruncated,
			Message:  fmt.Sprintf("%d of %d point labels run past %d lines and end in an ellipsis; shorten them", truncated, len(labels), scatterLabelMaxLines),
			Severity: "warning",
			Fix: &FixSuggestion{
				Kind:   FixKindShortenLabels,
				Params: map[string]any{"truncated": truncated, "labelled_points": len(labels)},
			},
		})
	}
}

const (
	// scatterLabelMaxLines is the most lines a point label wraps onto.
	scatterLabelMaxLines = 3
	// scatterLabelWrapShare is the share of the plot width a label line may
	// take before the label wraps.
	scatterLabelWrapShare = 0.35
)

// wrapLabel breaks text at word boundaries into lines no wider than maxW (a
// single word wider than that keeps its own line). More than
// scatterLabelMaxLines lines end in an ellipsis; cut reports that.
func (p *scatterLabelPlacer) wrapLabel(text string, maxW float64) (lines []string, cut bool) {
	if w, _ := p.b.MeasureText(text); w*1.1 <= maxW {
		return []string{text}, false
	}
	cur := ""
	for _, word := range strings.Fields(text) {
		next := word
		if cur != "" {
			next = cur + " " + word
		}
		if w, _ := p.b.MeasureText(next); w*1.1 > maxW && cur != "" {
			lines = append(lines, cur)
			cur = word
			continue
		}
		cur = next
	}
	if cur != "" {
		lines = append(lines, cur)
	}
	if len(lines) > scatterLabelMaxLines {
		last := strings.Join(lines[scatterLabelMaxLines-1:], " ")
		lines = append(lines[:scatterLabelMaxLines-1], p.b.TruncateToWidth(last, maxW/1.1))
		cut = true
	}
	return lines, cut
}

// cornerRect builds a Rect from its top-left and bottom-right corners.
func cornerRect(x1, y1, x2, y2 float64) Rect {
	return Rect{X: x1, Y: y1, W: x2 - x1, H: y2 - y1}
}

// scatterLabelSpot is one place a label can go beside its point.
type scatterLabelSpot struct {
	x     float64
	align TextAlign
	rect  Rect
}

// scatterLabelPlacer places the point labels of one chart against one shared
// set of occupied boxes.
type scatterLabelPlacer struct {
	b      *SVGBuilder
	labels []scatterLabel
	area   Rect // where a label may go; zero constrains nothing
	font   float64
	labelH float64
	placed []Rect
}

// scatterLabelPad is the clearance kept between two labels.
const scatterLabelPad = 2.0

// overlaps reports whether r comes within the pad of a label already placed.
func (p *scatterLabelPlacer) overlaps(r Rect) bool {
	grown := r.Inset(-scatterLabelPad, -scatterLabelPad, -scatterLabelPad, -scatterLabelPad)
	for _, o := range p.placed {
		if grown.Intersects(o.Inset(-scatterLabelPad, -scatterLabelPad, -scatterLabelPad, -scatterLabelPad)) {
			return true
		}
	}
	return false
}

// inArea reports whether r lies in the label area. A label placed right of a
// point near the plot's right edge ran off the canvas ("Vendor onboardi"): it
// now goes to the left, above or below instead (go-slide-creator-fchaq).
func (p *scatterLabelPlacer) inArea(r Rect) bool {
	a := p.area
	if a.W <= 0 || a.H <= 0 {
		return true
	}
	return r.X >= a.X-0.5 && r.X+r.W <= a.X+a.W+0.5 && r.Y >= a.Y-p.labelH*0.5 && r.Y+r.H <= a.Y+a.H+0.5
}

// onMarker reports whether r covers another point's marker: a label must not
// be set across its neighbour's dot or bubble.
func (p *scatterLabelPlacer) onMarker(r Rect, self int) bool {
	for i, other := range p.labels {
		if i == self || other.radius <= 0 {
			continue
		}
		nx := clampF(other.x, r.X, r.X+r.W)
		ny := clampF(other.y, r.Y, r.Y+r.H)
		if math.Hypot(nx-other.x, ny-other.y) < other.radius-1 {
			return true
		}
	}
	return false
}

// free reports whether a label may take r.
func (p *scatterLabelPlacer) free(r Rect, self int) bool {
	return p.inArea(r) && !p.overlaps(r) && !p.onMarker(r, self)
}

// placeInside sets a bubble's label on the bubble when the whole label, every
// line of it, lies inside the bubble: the label then cannot be read as
// belonging to a neighbour.
func (p *scatterLabelPlacer) placeInside(lab scatterLabel, lines []string, w float64) bool {
	if lab.radius <= 0 {
		return false
	}
	h := p.labelH * float64(len(lines))
	r := cornerRect(lab.x-w/2, lab.y-h/2, lab.x+w/2, lab.y+h/2)
	if math.Hypot(w/2, h/2)+scatterLabelPad > lab.radius || p.overlaps(r) {
		return false
	}
	p.b.Push()
	p.b.SetTextColor(lab.fill.TextColorFor())
	p.drawLines(lines, lab.x, TextAlignCenter, r)
	p.b.Pop()
	p.placed = append(p.placed, r)
	return true
}

// spots lists the places a label of width w and height h can take beside its
// point, in order of preference: right, above, left, below, then the four
// diagonals, which in a crowded or narrow plot are often the only free ones.
func (p *scatterLabelPlacer) spots(px, py, w, h, offset float64) []scatterLabelSpot {
	out := []scatterLabelSpot{
		{x: px + offset, align: TextAlignLeft, rect: cornerRect(px+offset, py-h, px+offset+w, py)},
		{x: px, align: TextAlignCenter, rect: cornerRect(px-w/2, py-offset-h-2, px+w/2, py-offset-2)},
		{x: px - offset, align: TextAlignRight, rect: cornerRect(px-offset-w, py-h, px-offset, py)},
		{x: px, align: TextAlignCenter, rect: cornerRect(px-w/2, py+offset, px+w/2, py+offset+h)},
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
		spot.rect = cornerRect(x1, y2-h, x1+w, y2)
		out = append(out, spot)
	}
	return out
}

// drawLines writes the lines of a label top to bottom inside r, anchored at x.
func (p *scatterLabelPlacer) drawLines(lines []string, x float64, align TextAlign, r Rect) {
	lineH := p.labelH
	for k, l := range lines {
		p.b.DrawText(l, x, r.Y+float64(k+1)*lineH-lineH*0.25, align, TextBaselineBottom)
	}
}

// placeBeside sets a label in the first free spot beside its point. When no
// spot beside the point holds the whole label it goes to the nearest free
// place further out and is tied to its point with a leader line; it reports
// false when there is none. led reports the leader case.
func (p *scatterLabelPlacer) placeBeside(self int, lab scatterLabel, lines []string, w, offset float64) (placed, led bool) {
	h := p.labelH * float64(len(lines))
	for _, s := range p.spots(lab.x, lab.y, w, h, offset) {
		if p.free(s.rect, self) {
			p.drawLines(lines, s.x, s.align, s.rect)
			p.placed = append(p.placed, s.rect)
			return true, false
		}
	}
	// Leader lines: rings of candidate places around the point, nearest
	// first, 16 directions each.
	for _, ring := range []float64{1.2, 2.2, 3.4, 5, 7, 9} {
		d := offset + ring*math.Max(h, p.labelH*1.5)
		for k := 0; k < 24; k++ {
			a := float64(k) * math.Pi / 12
			cx, cy := lab.x+math.Cos(a)*(d+w/2*math.Abs(math.Cos(a))), lab.y+math.Sin(a)*(d+h/2*math.Abs(math.Sin(a)))
			r := cornerRect(cx-w/2, cy-h/2, cx+w/2, cy+h/2)
			if !p.free(r, self) || p.leaderCrosses(self, lab, r) {
				continue
			}
			p.drawLeader(lab, r)
			p.drawLines(lines, cx, TextAlignCenter, r)
			p.placed = append(p.placed, r)
			return true, true
		}
	}
	return false, false
}

// leaderEnds is where a leader line leaves the point's edge and where it meets
// the label's box.
func leaderEnds(lab scatterLabel, r Rect) (from, to Point) {
	to = Point{X: clampF(lab.x, r.X, r.X+r.W), Y: clampF(lab.y, r.Y, r.Y+r.H)}
	dx, dy := to.X-lab.x, to.Y-lab.y
	dist := math.Hypot(dx, dy)
	if dist == 0 {
		return Point{X: lab.x, Y: lab.y}, to
	}
	edge := math.Min(lab.radius, dist)
	return Point{X: lab.x + dx/dist*edge, Y: lab.y + dy/dist*edge}, to
}

// leaderCrosses reports whether the leader to r would run through a label
// already placed or across another point's marker.
func (p *scatterLabelPlacer) leaderCrosses(self int, lab scatterLabel, r Rect) bool {
	from, to := leaderEnds(lab, r)
	const samples = 24
	for i := 1; i < samples; i++ {
		t := float64(i) / samples
		x, y := from.X+(to.X-from.X)*t, from.Y+(to.Y-from.Y)*t
		for _, o := range p.placed {
			if x >= o.X && x <= o.X+o.W && y >= o.Y && y <= o.Y+o.H {
				return true
			}
		}
		for j, other := range p.labels {
			if j != self && other.radius > 0 && math.Hypot(x-other.x, y-other.y) < other.radius {
				return true
			}
		}
	}
	return false
}

// drawLeader draws the thin line from a point to its label.
func (p *scatterLabelPlacer) drawLeader(lab scatterLabel, r Rect) {
	from, to := leaderEnds(lab, r)
	style := p.b.StyleGuide()
	p.b.Push()
	p.b.SetStrokeColor(style.Palette.TextSecondary).SetStrokeWidth(style.Strokes.WidthThin)
	p.b.DrawLine(from.X, from.Y, to.X, to.Y)
	p.b.Pop()
}
