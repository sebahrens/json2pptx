package svggen

import (
	"fmt"
	"math"
	"strings"
)

// =============================================================================
// Radar Chart
// =============================================================================

// RadarChartConfig holds configuration for radar charts.
type RadarChartConfig struct {
	ChartConfig

	// FillOpacity is the fill opacity for each series (0-1).
	FillOpacity float64

	// ShowPoints enables data point markers.
	ShowPoints bool

	// PointSize is the marker size.
	PointSize float64

	// Levels is the number of concentric grid levels.
	Levels int

	// MaxValue overrides automatic max calculation.
	MaxValue float64
}

// DefaultRadarChartConfig returns default radar chart configuration.
func DefaultRadarChartConfig(width, height float64) RadarChartConfig {
	config := DefaultChartConfig(width, height)
	// A radar has no x/y axes, so the axis-sized bottom and left margins only
	// shrank the web (go-slide-creator-iry0p). Its axis labels are budgeted
	// inside the plot area by Draw; use the small uniform pie margin.
	margin := math.Min(config.MarginTop, config.MarginRight)
	config.MarginTop = margin
	config.MarginRight = margin
	config.MarginBottom = margin
	config.MarginLeft = margin
	return RadarChartConfig{
		ChartConfig: config,
		FillOpacity: 0.2,
		ShowPoints:  true,
		PointSize:   6,
		Levels:      5,
		MaxValue:    0, // Auto-calculate
	}
}

// RadarChart renders radar/spider charts.
type RadarChart struct {
	builder *SVGBuilder
	config  RadarChartConfig
}

// NewRadarChart creates a new radar chart renderer.
func NewRadarChart(builder *SVGBuilder, config RadarChartConfig) *RadarChart {
	return &RadarChart{
		builder: builder,
		config:  config,
	}
}

// Draw renders the radar chart.
func (rc *RadarChart) Draw(data ChartData) error {
	if len(data.Series) == 0 || len(data.Categories) == 0 {
		return fmt.Errorf("radar chart requires series and categories")
	}

	b := rc.builder
	style := b.StyleGuide()
	colors := rc.getColors(style, len(data.Series))

	// Calculate plot area
	plotArea := rc.config.PlotArea()

	// Adjust for title
	headerHeight := 0.0
	headerHeight = chartHeaderHeight(style, rc.config.ShowTitle, data.Title, data.Subtitle)

	// Adjust for footnote
	footerHeight := 0.0
	if data.Footnote != "" {
		footerHeight = FootnoteReservedHeight(style)
	}

	legendHeight := 0.0
	showLegend := rc.config.ShowLegend && (len(data.Series) > 1 || rc.config.ForceLegendSingleSeries)
	if showLegend {
		legendHeight = style.Typography.SizeSmall + style.Spacing.LG
	}

	plotArea.Y += headerHeight
	plotArea.H -= headerHeight + footerHeight
	// In a landscape body the series key stands beside the web, where there
	// is room to spare, so the web keeps the whole height: a legend row under
	// it cost a fifth of a slide body's height (go-slide-creator-9nk6a).
	sideKey := showLegend && rc.sideKeyFits(data, plotArea)
	switch {
	case sideKey:
		legendHeight = 0
	case showLegend:
		// The key under the web takes as many rows as its names need at this
		// width: one fixed row listed the first of three series in a
		// half-width zone and dropped the rest (go-slide-creator-47rss).
		legendHeight = math.Max(legendHeight, rc.keyRowsHeight(data, plotArea.W))
	}
	if rc.config.LegendPosition == LegendPositionBottom {
		plotArea.H -= legendHeight
	}
	reference := radarReferenceSeries(data.Series)

	// Calculate center and radius — shrink radius when there are many axes
	// so that labels have more room around the perimeter.
	centerX := plotArea.X + plotArea.W/2
	centerY := plotArea.Y + plotArea.H/2
	radiusFactor := 1.0
	numAxes := len(data.Categories)
	if numAxes >= 16 {
		radiusFactor = 0.60
	} else if numAxes >= 12 {
		radiusFactor = 0.65
	} else if numAxes >= 8 {
		radiusFactor = 0.70
	}
	maxHalfDim := math.Min(plotArea.W, plotArea.H) / 2
	// The 12 and 6 o'clock labels sit radius+MD from the centre, centred on
	// a block of up to two lines. Reserve exactly that band above and below
	// instead of a flat 80% factor, which on a wide slide frame left the web
	// filling barely a third of the body (go-slide-creator-iry0p).
	lineH := style.Typography.SizeBody * math.Max(1, style.Typography.LineHeight)
	radius := math.Min(maxHalfDim*radiusFactor, plotArea.H/2-style.Spacing.MD-lineH)
	radius = math.Max(radius, maxHalfDim*0.40)

	radius = rc.fitRadiusToLabels(radius, centerX, plotArea, maxHalfDim, data.Categories)

	maxValue := rc.resolveMaxValue(data)
	rc.config.ResolveValueFormatter(chartDataValues(data), true)

	angleStep := 2 * math.Pi / float64(numAxes)

	// Draw grid
	if rc.config.ShowGrid {
		rc.drawGrid(centerX, centerY, radius, numAxes, angleStep, maxValue)
	}

	// Draw axes
	if rc.config.ShowAxes {
		rc.drawAxes(centerX, centerY, radius, data.Categories, angleStep)
	}

	// Draw series: the filled webs first, then the reference outlines over
	// them. A reference series (target, benchmark ...) is a dashed neutral
	// outline, not a second filled web to compare colours with.
	colors = radarSeriesColors(style, data.Series, colors, reference)
	for seriesIdx, series := range data.Series {
		if !reference[seriesIdx] {
			rc.drawSeries(centerX, centerY, radius, maxValue, series, angleStep, colors[seriesIdx%len(colors)])
		}
	}
	for seriesIdx, series := range data.Series {
		if reference[seriesIdx] {
			rc.drawReferenceSeries(centerX, centerY, radius, maxValue, series, angleStep, colors[seriesIdx%len(colors)])
		}
	}

	// Draw title
	drawChartHeader(b, rc.config.Width, rc.config.ShowTitle, data.Title, data.Subtitle)

	// Draw legend
	if sideKey {
		rc.drawSideKey(data, colors, reference, plotArea, centerX, radius)
	} else if showLegend {
		rc.drawLegend(data, colors, reference, plotArea, legendHeight)
	}

	// Draw footnote
	if data.Footnote != "" {
		footnoteConfig := DefaultFootnoteConfig()
		footnoteConfig.Text = data.Footnote
		footnote := NewFootnote(b, footnoteConfig)
		footnote.Draw(Rect{
			X: 0,
			Y: rc.config.Height - footerHeight,
			W: rc.config.Width,
			H: footerHeight,
		})
	}

	return nil
}

// fitRadiusToLabels shrinks radius so the widest single word of a category
// label fits beside the web without being hyphenated.
func (rc *RadarChart) fitRadiusToLabels(radius, centerX float64, plotArea Rect, maxHalfDim float64, categories []string) float64 {
	b := rc.builder
	style := b.StyleGuide()

	// Ensure labels are never hyphenated: measure the widest single word at
	// minimum font size and shrink the radius if the most-constrained label
	// position (left side) would not have enough room.
	minLabelFont := math.Max(style.Typography.SizeCaption, 8.0)
	b.SetFontSize(minLabelFont)
	b.SetFontWeight(style.Typography.WeightNormal)
	var widestWord float64
	for _, cat := range categories {
		for _, word := range strings.Fields(cat) {
			w, _ := b.MeasureText(word)
			if w > widestWord {
				widestWord = w
			}
		}
	}
	// The most constrained position is a left-side label whose anchor is at
	// centerX - (radius + spacing.MD). Available width = anchor - spacing.XS.
	// Solve for radius: anchor - spacing.XS >= widestWord + padding
	// centerX - (radius + spacing.MD) - spacing.XS >= widestWord + spacing.XS
	// radius <= centerX - spacing.MD - widestWord - 2*spacing.XS
	if widestWord > 0 {
		neededLabelW := widestWord + 2*style.Spacing.XS
		maxRadius := (centerX - plotArea.X - style.Spacing.MD - neededLabelW) / 0.81 // worst-case cos ≈ -0.81
		minRadius := maxHalfDim * 0.40                                               // don't shrink below 40%
		if maxRadius < minRadius {
			maxRadius = minRadius
		}
		if radius > maxRadius {
			radius = maxRadius
		}
	}
	return radius
}

// resolveMaxValue is the value of the outer ring: the configured maximum, or
// the data maximum rounded up to a clean ring step.
func (rc *RadarChart) resolveMaxValue(data ChartData) float64 {
	// Calculate max value. The outer ring is the data maximum rounded up to
	// a clean ring step (radarNiceMax below); padding it by 10% first pushed
	// scores out of 100 onto a 125 ring (go-slide-creator-iry0p).
	maxValue := rc.config.MaxValue
	if maxValue == 0 {
		for _, series := range data.Series {
			for _, v := range series.Values {
				if v > maxValue {
					maxValue = v
				}
			}
		}
	}

	// Guard against division-by-zero when all values are zero
	if maxValue == 0 {
		maxValue = 1.0
	}
	if rc.config.MaxValue == 0 {
		// Round the outer ring up to a value whose per-ring steps are clean,
		// so ring labels read 0.02 / 0.04 … rather than 0.0 / 0.0 / 0.1
		// (go-slide-creator-csclk.16).
		maxValue = radarNiceMax(maxValue, rc.config.Levels)
	}
	return maxValue
}

// drawGrid draws the radar grid.
func (rc *RadarChart) drawGrid(centerX, centerY, radius float64, numAxes int, angleStep float64, maxValue float64) {
	b := rc.builder
	style := b.StyleGuide()

	b.Push()
	b.SetStrokeColor(style.Palette.Border.WithAlpha(0.5))
	b.SetStrokeWidth(style.Strokes.WidthHairline)

	// Draw concentric polygons
	for level := 1; level <= rc.config.Levels; level++ {
		levelRadius := radius * float64(level) / float64(rc.config.Levels)

		points := make([]Point, numAxes)
		for i := 0; i < numAxes; i++ {
			angle := -math.Pi/2 + float64(i)*angleStep
			points[i] = Point{
				X: centerX + levelRadius*math.Cos(angle),
				Y: centerY + levelRadius*math.Sin(angle),
			}
		}

		// Draw polygon
		path := b.BeginPath()
		path.MoveTo(points[0].X, points[0].Y)
		for i := 1; i < len(points); i++ {
			path.LineTo(points[i].X, points[i].Y)
		}
		path.Close()
		path.Stroke()
	}

	// Draw spokes
	for i := 0; i < numAxes; i++ {
		angle := -math.Pi/2 + float64(i)*angleStep
		endX := centerX + radius*math.Cos(angle)
		endY := centerY + radius*math.Sin(angle)
		b.DrawLine(centerX, centerY, endX, endY)
	}

	b.Pop()

	// Draw value scale labels along the 12-o'clock spoke (top axis)
	rc.drawScaleLabels(centerX, centerY, radius, maxValue)
}

// drawScaleLabels draws value labels at each concentric gridline along the
// top (12-o'clock) spoke so users can read exact scores.
func (rc *RadarChart) drawScaleLabels(centerX, centerY, radius, maxValue float64) {
	b := rc.builder
	style := b.StyleGuide()

	// Use caption size for scale labels — subtle but readable
	labelSize := style.Typography.SizeCaption
	// Offset labels slightly to the right of the spoke to avoid overlap
	xOffset := style.Spacing.XS + 2

	b.Push()
	b.SetFontSize(labelSize)
	b.SetFontWeight(style.Typography.WeightNormal)
	b.SetTextColor(style.Palette.TextMuted)

	for level := 1; level <= rc.config.Levels; level++ {
		levelRadius := radius * float64(level) / float64(rc.config.Levels)
		value := maxValue * float64(level) / float64(rc.config.Levels)

		// Position along the top spoke (angle = -π/2, i.e. straight up)
		labelX := centerX + xOffset
		labelY := centerY - levelRadius

		// Format through the chart's value formatter (value_format percent,
		// compact, ...) with at least the precision one ring step needs.
		step := maxValue / float64(rc.config.Levels)
		if vf := rc.config.ValueFmt; vf != nil && vf.scale > 0 {
			step *= vf.scale
		}
		stepDecimals := radarStepDecimals(step)
		label := rc.config.ValueFmt.WithDecimals(stepDecimals).FormatOr(value, fmt.Sprintf("%%.%df", stepDecimals))

		b.DrawText(label, labelX, labelY, TextAlignLeft, TextBaselineMiddle)
	}

	b.Pop()
}

// radarNiceMax rounds maxValue up so that each of levels rings is a multiple of
// a 1/2/2.5/5 x 10^k step.
func radarNiceMax(maxValue float64, levels int) float64 {
	if levels <= 0 || maxValue <= 0 || math.IsInf(maxValue, 0) || math.IsNaN(maxValue) {
		return maxValue
	}
	raw := maxValue / float64(levels)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, m := range []float64{1, 2, 2.5, 5, 10} {
		if step := m * mag; step >= raw*(1-1e-9) {
			return step * float64(levels)
		}
	}
	return maxValue
}

// radarStepDecimals is the number of decimals needed to print multiples of step
// distinctly (capped at 4).
func radarStepDecimals(step float64) int {
	for d := 0; d < 4; d++ {
		p := math.Pow(10, float64(d))
		if math.Abs(step*p-math.Round(step*p)) < 1e-6 {
			return d
		}
	}
	return 4
}

// drawAxes draws the radar axis labels.
func (rc *RadarChart) drawAxes(centerX, centerY, radius float64, categories []string, angleStep float64) {
	b := rc.builder
	style := b.StyleGuide()

	// Start from SizeBody and shrink if labels don't fit in maxLabelLines.
	// For dense radars (many axes), start smaller and limit to 1 line.
	b.SetFontWeight(style.Typography.WeightNormal)

	numCats := len(categories)
	labelOffset := radius + style.Spacing.MD
	maxLabelLines := 2
	startFontSize := style.Typography.SizeBody
	if numCats >= 16 {
		startFontSize = style.Typography.SizeCaption
		maxLabelLines = 1
	} else if numCats >= 12 {
		startFontSize = style.Typography.SizeSmall
		maxLabelLines = 1
	} else if numCats >= 8 {
		startFontSize = math.Min(style.Typography.SizeBody, style.Typography.SizeSmall+1)
	}
	// Minimum font size for axis labels — shrink to fit, but stay readable.
	minLabelFontSize := math.Max(style.Typography.SizeCaption, 8.0)

	for i, cat := range categories {
		angle := -math.Pi/2 + float64(i)*angleStep
		cosA := math.Cos(angle)
		sinA := math.Sin(angle)

		labelX := centerX + labelOffset*cosA
		labelY := centerY + labelOffset*sinA

		// Determine horizontal alignment and available width based on
		// where the label sits around the chart.
		var hAlign HorizontalAlign
		var maxLabelW float64

		if cosA > 0.1 {
			// Right side: label starts at labelX, extends rightward.
			hAlign = HorizontalAlignLeft
			maxLabelW = rc.config.Width - labelX - style.Spacing.XS
		} else if cosA < -0.1 {
			// Left side: label ends at labelX, extends leftward.
			hAlign = HorizontalAlignRight
			maxLabelW = labelX - style.Spacing.XS
		} else {
			// Top or bottom center: center-aligned.
			hAlign = HorizontalAlignCenter
			maxLabelW = math.Min(labelX, rc.config.Width-labelX) * 2
		}
		// Guarantee a sane minimum so we always show something.
		if maxLabelW < 20 {
			maxLabelW = 20
		}

		// Shrink font if the label doesn't fit in maxLabelLines.
		fontSize := startFontSize
		b.SetFontSize(fontSize)
		block := b.WrapText(cat, maxLabelW)
		for len(block.Lines) > maxLabelLines && fontSize > minLabelFontSize {
			fontSize -= 0.5
			if fontSize < minLabelFontSize {
				fontSize = minLabelFontSize
			}
			b.SetFontSize(fontSize)
			block = b.WrapText(cat, maxLabelW)
		}
		if len(block.Lines) == 0 {
			continue
		}

		// Limit to maxLabelLines; truncate last visible line with ellipsis.
		if len(block.Lines) > maxLabelLines {
			block.Lines = block.Lines[:maxLabelLines]
			last := &block.Lines[maxLabelLines-1]
			last.Text = b.TruncateToWidth(last.Text+"…", maxLabelW)
			lw, _ := b.MeasureText(last.Text)
			last.Width = lw
		}

		// Recalculate total height for the (possibly trimmed) block.
		lineSpacing := block.LineHeight
		if style.Typography != nil {
			lineSpacing = block.LineHeight * style.Typography.LineHeight
		}
		blockH := float64(len(block.Lines)) * lineSpacing

		// Adjust startY so that the block is vertically centred on labelY.
		startY := labelY - blockH/2 + block.LineHeight*0.5

		// For labels at the very top, nudge down so they don't clip above
		// the SVG; for labels at the very bottom, nudge up.
		if sinA < -0.5 {
			// Top region: ensure first line stays inside the canvas.
			if startY < style.Spacing.XS {
				startY = style.Spacing.XS
			}
		} else if sinA > 0.5 {
			// Bottom region: ensure last line stays inside the canvas.
			bottomEdge := startY + blockH
			if bottomEdge > rc.config.Height-style.Spacing.XS {
				startY = rc.config.Height - style.Spacing.XS - blockH
			}
		}

		b.DrawTextBlock(block, labelX, startY, hAlign)
	}
}

// drawSeries draws a single series on the radar chart.
func (rc *RadarChart) drawSeries(centerX, centerY, radius, maxValue float64, series ChartSeries, angleStep float64, color Color) {
	b := rc.builder
	style := b.StyleGuide()

	if len(series.Values) == 0 {
		return
	}

	numPoints := len(series.Values)
	points := make([]Point, numPoints)

	for i, v := range series.Values {
		normalizedValue := v / maxValue
		if normalizedValue > 1 {
			normalizedValue = 1
		}
		if normalizedValue < 0 {
			normalizedValue = 0
		}

		angle := -math.Pi/2 + float64(i)*angleStep
		pointRadius := radius * normalizedValue

		points[i] = Point{
			X: centerX + pointRadius*math.Cos(angle),
			Y: centerY + pointRadius*math.Sin(angle),
		}
	}

	// Draw filled area
	b.Push()
	b.SetFillColor(color.WithAlpha(rc.config.FillOpacity))
	b.SetStrokeColor(color)
	b.SetStrokeWidth(style.Strokes.WidthNormal)
	b.DrawPolygon(points)
	b.Pop()

	// Draw points
	if rc.config.ShowPoints {
		b.Push()
		b.SetFillColor(color)
		b.SetStrokeColor(style.Palette.Background)
		b.SetStrokeWidth(1.5)

		for _, p := range points {
			b.DrawCircle(p.X, p.Y, rc.config.PointSize/2)
		}

		b.Pop()
	}
}

// radarSideKeyAspect is the plot width-to-height ratio from which the series
// key may stand beside the web instead of under it.
const radarSideKeyAspect = 1.4

// radarSideKeyWidth is the width of the side key: swatch, gap and the widest
// series name.
func (rc *RadarChart) radarSideKeyWidth(data ChartData) float64 {
	b := rc.builder
	style := b.StyleGuide()
	font := style.Typography.SizeHeading
	b.Push()
	defer b.Pop()
	b.SetFontSize(font)
	b.SetFontWeight(style.Typography.WeightNormal)
	widest := 0.0
	for _, series := range data.Series {
		w, _ := b.MeasureText(series.Name)
		widest = math.Max(widest, w)
	}
	return font*1.6 + style.Spacing.MD + widest
}

// sideKeyFits reports whether the series key has room in the right half of
// the space beside a web that takes the plot's whole height (the left half of
// that space belongs to the axis labels).
func (rc *RadarChart) sideKeyFits(data ChartData, plotArea Rect) bool {
	if plotArea.W <= plotArea.H*radarSideKeyAspect {
		return false
	}
	beside := plotArea.W/2 - plotArea.H/2
	return beside*0.5 >= rc.radarSideKeyWidth(data)
}

// radarReferenceWords mark a series as the yardstick the others are read
// against.
var radarReferenceWords = []string{"target", "goal", "benchmark", "baseline", "plan", "budget", "average", "peer", "industry"}

// radarReferenceSeries reports, per series, whether it is a reference. A chart
// of references only (or of one series) has none: something must be the web.
func radarReferenceSeries(series []ChartSeries) []bool {
	out := make([]bool, len(series))
	n := 0
	for i, s := range series {
		name := strings.ToLower(s.Name)
		for _, w := range radarReferenceWords {
			if strings.Contains(name, w) {
				out[i] = true
				n++
				break
			}
		}
	}
	if n == len(series) {
		return make([]bool, len(series))
	}
	return out
}

// radarSeriesColors gives the reference series the secondary text ink (unless
// the series carries its own colour) and leaves the palette to the webs, in
// order: a web after a reference does not skip a palette slot.
func radarSeriesColors(style *StyleGuide, series []ChartSeries, colors []Color, reference []bool) []Color {
	out := make([]Color, len(series))
	next := 0
	for i, s := range series {
		switch {
		case s.Color != nil:
			out[i] = *s.Color
		case reference[i]:
			out[i] = style.Palette.TextSecondary
		default:
			out[i] = colors[next%len(colors)]
			next++
		}
	}
	return out
}

// radarPoints maps a series onto the web.
func radarPoints(centerX, centerY, radius, maxValue float64, values []float64, angleStep float64) []Point {
	points := make([]Point, len(values))
	for i, v := range values {
		n := clampF(v/maxValue, 0, 1)
		angle := -math.Pi/2 + float64(i)*angleStep
		points[i] = Point{X: centerX + radius*n*math.Cos(angle), Y: centerY + radius*n*math.Sin(angle)}
	}
	return points
}

// drawReferenceSeries draws a reference series as a dashed outline.
func (rc *RadarChart) drawReferenceSeries(centerX, centerY, radius, maxValue float64, series ChartSeries, angleStep float64, color Color) {
	if len(series.Values) == 0 {
		return
	}
	b := rc.builder
	style := b.StyleGuide()
	b.Push()
	b.SetFillColor(color.WithAlpha(0))
	b.SetStrokeColor(color)
	b.SetStrokeWidth(style.Strokes.WidthThin)
	b.SetDashes(style.Strokes.PatternDashed...)
	b.DrawPolygon(radarPoints(centerX, centerY, radius, maxValue, series.Values, angleStep))
	b.Pop()
}

// drawSideKey draws the series key to the right of the web: a line swatch in
// the series' own stroke (solid for a web, dashed for a reference) and its
// name, one per line, centred on the web's height.
func (rc *RadarChart) drawSideKey(data ChartData, colors []Color, reference []bool, plotArea Rect, centerX, radius float64) {
	b := rc.builder
	style := b.StyleGuide()
	font := style.Typography.SizeHeading
	lineH := font * 1.6
	swatchW := font * 1.6
	gap := style.Spacing.MD
	// Clear the axis labels on the web's right: they reach about a third of
	// the remaining width at most (drawAxes wraps them to it).
	right := plotArea.X + plotArea.W
	x := centerX + radius + (right-centerX-radius)*0.5
	avail := right - x - swatchW - gap
	if avail <= 0 {
		return
	}
	y := plotArea.Y + plotArea.H/2 - lineH*float64(len(data.Series)-1)/2
	b.Push()
	defer b.Pop()
	b.SetFontSize(font)
	b.SetFontWeight(style.Typography.WeightNormal)
	b.SetTextColor(style.Palette.TextPrimary)
	for i, series := range data.Series {
		color := colors[i%len(colors)]
		b.Push()
		b.SetStrokeColor(color)
		b.SetStrokeWidth(style.Strokes.WidthNormal)
		if reference[i] {
			b.SetStrokeWidth(style.Strokes.WidthThin)
			b.SetDashes(style.Strokes.PatternDashed...)
		}
		b.DrawLine(x, y, x+swatchW, y)
		b.Pop()
		b.DrawText(b.TruncateToWidth(series.Name, avail), x+swatchW+gap, y, TextAlignLeft, TextBaselineMiddle)
		y += lineH
	}
}

// radarKey is the geometry of the series key under the web.
type radarKey struct {
	font, swatchW, gap, itemGap, lineH float64
	widths                             []float64 // swatch + gap + name, per series
	names                              []string  // names, cut only when one alone is wider than the row
	rows                               [][]int   // series indices per row
}

// keyLayout wraps the series key into rows no wider than width. Every series
// is listed; a name is shortened only when it alone is wider than a row.
func (rc *RadarChart) keyLayout(data ChartData, width float64) radarKey {
	b := rc.builder
	style := b.StyleGuide()
	k := radarKey{font: style.Typography.SizeHeading, gap: style.Spacing.MD, itemGap: style.Spacing.XL}
	k.swatchW = k.font * 1.6
	k.lineH = k.font * 1.5
	b.Push()
	defer b.Pop()
	b.SetFontSize(k.font)
	b.SetFontWeight(style.Typography.WeightNormal)
	rowW := 0.0
	for i, series := range data.Series {
		name := series.Name
		w, _ := b.MeasureText(name)
		if avail := width - k.swatchW - k.gap; w > avail && avail > 0 {
			name = b.TruncateToWidth(name, avail)
			w, _ = b.MeasureText(name)
		}
		k.names = append(k.names, name)
		k.widths = append(k.widths, k.swatchW+k.gap+w)
		if len(k.rows) == 0 || rowW+k.itemGap+k.widths[i] > width {
			k.rows = append(k.rows, nil)
			rowW = 0
		} else {
			rowW += k.itemGap
		}
		rowW += k.widths[i]
		k.rows[len(k.rows)-1] = append(k.rows[len(k.rows)-1], i)
	}
	return k
}

// keyRowsHeight is the band the key under the web needs at the given width.
func (rc *RadarChart) keyRowsHeight(data ChartData, width float64) float64 {
	k := rc.keyLayout(data, width)
	return float64(len(k.rows))*k.lineH + rc.builder.StyleGuide().Spacing.SM
}

// drawLegend draws the series key under the web: centred rows of line
// swatches in each series' own stroke (solid for a web, dashed for a
// reference series) with its name. Filled squares would name a dashed
// outline with a block of its ink, and a single row dropped the series that
// did not fit it.
func (rc *RadarChart) drawLegend(data ChartData, colors []Color, reference []bool, plotArea Rect, legendHeight float64) {
	b := rc.builder
	style := b.StyleGuide()
	k := rc.keyLayout(data, plotArea.W)
	b.Push()
	defer b.Pop()
	b.SetFontSize(k.font)
	b.SetFontWeight(style.Typography.WeightNormal)
	b.SetTextColor(style.Palette.TextPrimary)
	top := plotArea.Y + plotArea.H + style.Spacing.MD
	if spare := legendHeight - float64(len(k.rows))*k.lineH; spare > 0 {
		top += spare / 2
	}
	for r, row := range k.rows {
		total := k.itemGap * float64(len(row)-1)
		for _, i := range row {
			total += k.widths[i]
		}
		x := plotArea.X + (plotArea.W-total)/2
		y := top + (float64(r)+0.5)*k.lineH
		for _, i := range row {
			b.Push()
			b.SetStrokeColor(colors[i%len(colors)])
			b.SetStrokeWidth(style.Strokes.WidthNormal)
			if reference[i] {
				b.SetStrokeWidth(style.Strokes.WidthThin)
				b.SetDashes(style.Strokes.PatternDashed...)
			}
			b.DrawLine(x, y, x+k.swatchW, y)
			b.Pop()
			b.DrawText(k.names[i], x+k.swatchW+k.gap, y, TextAlignLeft, TextBaselineMiddle)
			x += k.widths[i] + k.itemGap
		}
	}
}

// getColors returns colors for the series.
func (rc *RadarChart) getColors(style *StyleGuide, count int) []Color {
	return resolveColors(rc.config.Colors, style, count)
}
