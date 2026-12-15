package svggen

import (
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/svggen/core"
)

// =============================================================================
// Cartesian Layout — shared layout computation for Cartesian chart types
// =============================================================================
//
// Eliminates duplicated headerHeight/footerHeight/legendHeight/plotArea
// calculations from BarChart, LineChart, ScatterChart, and WaterfallChart.

// CartesianLayout holds pre-computed layout regions for a Cartesian chart.
type CartesianLayout struct {
	// PlotArea is the inner area where data is drawn, after accounting for
	// title, subtitle, footnote, and legend.
	PlotArea Rect

	// HeaderHeight is the space reserved for title + subtitle at the top.
	HeaderHeight float64

	// FooterHeight is the space reserved for the footnote at the bottom.
	FooterHeight float64

	// LegendHeight is the space reserved for the legend.
	LegendHeight float64
}

// yTickCountForHeight caps the y-axis tick count so labels at least 1.6 line
// heights apart fit the plot height: a short embedded chart kept 5-6 ticks in
// ~70px and their labels overlapped (go-slide-creator-csclk.19).
func yTickCountForHeight(style *StyleGuide, plotH float64) int {
	const defaultTicks = 5
	if style == nil || style.Typography == nil || style.Typography.SizeSmall <= 0 || plotH <= 0 {
		return defaultTicks
	}
	n := int(plotH / (1.6 * style.Typography.SizeSmall))
	if n < 2 {
		n = 2
	}
	if n > defaultTicks {
		n = defaultTicks
	}
	return n
}

// xLabelGlyphEm is how far below its anchor a top-anchored x tick label's
// glyphs reach, in ems of the label font.
const xLabelGlyphEm = 1.8

// ComputeCartesianLayout calculates standard layout dimensions from a chart
// config, style guide, and content metadata. This replaces the 4 duplicated
// layout blocks across BarChart.Draw, LineChart.Draw, ScatterChart.Draw,
// and WaterfallChart.Draw.

func ComputeCartesianLayout(config ChartConfig, style *StyleGuide, title, subtitle, footnote string, seriesCount int) CartesianLayout {
	plotArea := config.PlotArea()

	// Header: title + optional subtitle
	headerHeight := chartHeaderHeight(style, config.Width, config.ShowTitle, title, subtitle)

	// Footer: footnote — reserve enough space for SizeCaption + padding.
	footerHeight := 0.0
	if footnote != "" {
		footerHeight = FootnoteReservedHeight(style)
	}

	// Legend
	legendHeight := 0.0
	if config.ShowLegend && (seriesCount > 1 || config.ForceLegendSingleSeries) && !useDirectLabels(config, seriesCount) {
		legendHeight = style.Typography.SizeSmall + style.Spacing.LG
	}

	// Adjust plot area
	plotArea.Y += headerHeight
	plotArea.H -= headerHeight + footerHeight
	if config.LegendPosition == LegendPositionBottom {
		plotArea.H -= legendHeight
	}

	// The bottom margin must hold the x-axis ticks and one line of tick
	// labels (plus the gap above a bottom legend). When placement typography
	// enlarges the fonts inside a short embedded canvas, the fixed margin no
	// longer does and the category labels were drawn below the viewBox
	// (go-slide-creator-csclk.19).
	// A "top"-anchored label's glyphs extend about 1.75em below its anchor in
	// the emitted SVG (ascent offset plus descent), so budget that rather than
	// one bare line height.
	//
	// With an x-axis title or a bottom legend, reserve exactly what the chart
	// will place: XAxisFooterHeight is the offset the axis title and the
	// legend are drawn at, so reserving anything less pushed a bottom legend
	// off the canvas under an x-axis title in a small cell
	// (go-slide-creator-uptnk).
	xAxisCfg := DefaultAxisConfig(AxisPositionBottom)
	xAxisCfg.TickPadding = math.Max(xAxisCfg.TickPadding, 3)
	xAxisCfg.Title = config.XAxisTitle
	needBottom := xAxisCfg.TickSize + xAxisCfg.TickPadding + xLabelGlyphEm*style.Typography.SizeSmall
	if config.XAxisTitle != "" || (legendHeight > 0 && config.LegendPosition == LegendPositionBottom) {
		needBottom = XAxisFooterHeight(style, xAxisCfg)
	}
	if extra := needBottom - config.MarginBottom; extra > 0 {
		plotArea.H -= extra
	}

	return CartesianLayout{
		PlotArea:     plotArea,
		HeaderHeight: headerHeight,
		FooterHeight: footerHeight,
		LegendHeight: legendHeight,
	}
}

// RefineLegendHeightForced recomputes the legend height using the actual
// presentation legend config and series names, then adjusts the plotArea and
// legendHeight if the real height exceeds the initial estimate. This prevents
// multi-row legends (caused by large PresentationLegendConfig fonts and
// legendTextWidthFactor) from being clipped by the SVG viewBox.
//
// Single-series charts are skipped unless force is true (callers that opted
// into a single-series legend via ChartConfig.ForceLegendSingleSeries).
func RefineLegendHeightForced(b *SVGBuilder, style *StyleGuide, series []ChartSeries, plotArea *Rect, legendHeight *float64, force bool) {
	refineLegendHeight(b, style, series, plotArea, legendHeight, force, false)
}

// refineLegendHeightFitted is RefineLegendHeightForced for charts that draw
// their key with FitLegendConfig: the band it reserves is the band it draws.
func refineLegendHeightFitted(b *SVGBuilder, style *StyleGuide, series []ChartSeries, plotArea *Rect, legendHeight *float64, force bool) {
	refineLegendHeight(b, style, series, plotArea, legendHeight, force, true)
}

func refineLegendHeight(b *SVGBuilder, style *StyleGuide, series []ChartSeries, plotArea *Rect, legendHeight *float64, force, fitted bool) {
	if len(series) <= 1 && !force {
		return
	}
	if len(series) == 0 {
		return
	}
	items := make([]LegendItem, len(series))
	for i, s := range series {
		items[i] = LegendItem{Label: s.Name}
	}
	legendConfig := PresentationLegendConfig(style)
	if fitted {
		legendConfig = FitLegendConfig(b, style, items, plotArea.W)
	}
	legend := NewLegend(b, legendConfig)
	legend.SetItems(items)
	actual := legend.Height(plotArea.W)
	if actual > *legendHeight {
		diff := actual - *legendHeight
		plotArea.H -= diff
		*legendHeight = actual
	}
}

// =============================================================================
// Shared Grid Drawing
// =============================================================================

// DrawCartesianGridWithVerticals draws the standard horizontal y-axis grid
// (via DrawCartesianGrid) and, when showVertical is true, additionally draws
// per-category vertical gridlines for charts whose x axis is a
// CategoricalScale. Combining the two paths keeps the per-chart Draw method
// at a single grid call site (and a single cyclomatic branch).
func DrawCartesianGridWithVerticals(b *SVGBuilder, plotArea Rect, yScale *LinearScale, xScale Scale, showVertical bool) {
	DrawCartesianGrid(b, plotArea, yScale, nil)
	if showVertical {
		DrawCategoricalVerticalGrid(b, plotArea, xScale)
	}
}

// DrawCategoricalVerticalGrid draws vertical gridlines at category positions on
// a Cartesian chart whose x axis is a CategoricalScale (bar/line/area). Used
// to honour ChartConfig.ShowVerticalGrid when the executive token default
// (horizontal-only) has been overridden via chart_style.show_vertical_gridlines.
//
// The function quietly no-ops on non-CategoricalScale inputs so callers can
// pass the chart's existing Scale without type-switching at the call site.
func DrawCategoricalVerticalGrid(b *SVGBuilder, plotArea Rect, xScale Scale) {
	cat, ok := xScale.(*CategoricalScale)
	if !ok || cat == nil {
		return
	}

	gridConfig := DefaultGridConfig()

	b.Push()
	b.SetStrokeColor(gridConfig.Color)
	b.SetStrokeWidth(gridConfig.StrokeWidth)
	b.SetDashes(gridConfig.DashPattern...)

	// Place one vertical line at the center of each category band so the
	// gridline visually anchors the corresponding bar/marker. Skip lines
	// that fall outside the plot rect (e.g. when the scale has padding
	// that pushes the first/last band beyond plotArea).
	for _, label := range cat.Categories() {
		x := plotArea.X + cat.Scale(label)
		if x < plotArea.X-0.5 || x > plotArea.X+plotArea.W+0.5 {
			continue
		}
		b.DrawLine(x, plotArea.Y, x, plotArea.Y+plotArea.H)
	}

	b.Pop()
}

// DrawCartesianGrid draws horizontal grid lines (and optionally vertical) for
// Cartesian charts. This replaces the duplicated drawGrid methods on BarChart,
// LineChart, ScatterChart, and WaterfallChart.
//
// For charts with only a y-axis grid (bar, line, waterfall), pass xScale=nil.
// For scatter charts with a 2D grid, pass both scales.
func DrawCartesianGrid(b *SVGBuilder, plotArea Rect, yScale *LinearScale, xScale *LinearScale) {
	gridConfig := DefaultGridConfig()

	b.Push()
	b.SetStrokeColor(gridConfig.Color)
	b.SetStrokeWidth(gridConfig.StrokeWidth)
	b.SetDashes(gridConfig.DashPattern...)

	// Horizontal grid lines from y-axis ticks
	if yScale != nil {
		yTicks := yScale.Ticks(yTickCountForHeight(b.StyleGuide(), plotArea.H))
		for _, v := range yTicks {
			y := plotArea.Y + yScale.Scale(v)
			if y < plotArea.Y-0.5 || y > plotArea.Y+plotArea.H+0.5 {
				continue // skip out-of-bounds ticks
			}
			b.DrawLine(plotArea.X, y, plotArea.X+plotArea.W, y)
		}
	}

	// Vertical grid lines from x-axis ticks (scatter charts)
	if xScale != nil {
		xTicks := xScale.Ticks(5)
		for _, v := range xTicks {
			x := xScale.Scale(v)
			if x < plotArea.X-0.5 || x > plotArea.X+plotArea.W+0.5 {
				continue // skip out-of-bounds ticks
			}
			b.DrawLine(x, plotArea.Y, x, plotArea.Y+plotArea.H)
		}
	}

	b.Pop()
}

// =============================================================================
// Shared Y-Axis Drawing
// =============================================================================

// DrawCartesianYAxis draws the y-axis for a Cartesian chart using the standard
// left-side linear axis configuration. This is the common y-axis pattern shared
// by BarChart, LineChart, ScatterChart, and WaterfallChart.
func DrawCartesianYAxis(b *SVGBuilder, plotArea Rect, yScale *LinearScale, title string, vf *ValueFormatter) {
	yAxisConfig := DefaultAxisConfig(AxisPositionLeft)
	yAxisConfig.Title = title
	yAxisConfig.RangeExtent = plotArea.H
	yAxisConfig.ValueFmt = vf
	yAxisConfig.TickCount = yTickCountForHeight(b.StyleGuide(), plotArea.H)
	yAxis := NewAxis(b, yAxisConfig)
	yAxis.DrawLinearAxis(yScale, plotArea.X, plotArea.Y)
}

// =============================================================================
// Adaptive Y-Axis Label Layout
// =============================================================================

// AdaptYLabelsResult holds the result of measuring linear-scale y-axis labels
// and deciding whether MarginLeft must grow to fit them.
type AdaptYLabelsResult struct {
	// WidestLabel is the measured width of the widest formatted tick label,
	// including a 1.1x safety factor for inter-character spacing variance
	// (same factor used by AdaptXLabels).
	WidestLabel float64

	// ExtraLeftMargin is the additional MarginLeft needed so the widest label
	// fits in the area to the left of tick marks. Zero when the existing
	// MarginLeft already accommodates the labels.
	ExtraLeftMargin float64

	// Clipped is true when the existing MarginLeft was insufficient — caller
	// should emit a chart.label_clipped finding.
	Clipped bool
}

// LinearAxisLabels renders the tick labels of a linear axis. It is the one
// place the rule lives, so what DrawLinearAxis draws and what AdaptYLabels
// measures cannot drift apart.
//
// explicitFormat is the axis's own printf verb, which still wins when the
// caller set one. vf is the chart's value formatter: when present the ticks read
// exactly like the data labels (go-slide-creator-e2ck9), with at least the
// precision the tick step needs — a domain of [0, 1] ticks every 0.2, and an
// integer-derived format would print "0 0 0 1 1". With neither, the historical
// rule applies: TickFormat, switching to FormatCompact past 9999.
func LinearAxisLabels(scale *LinearScale, tickCount int, explicitFormat string, vf *ValueFormatter) []string {
	ticks := scale.Ticks(tickCount)
	labels := make([]string, len(ticks))

	if explicitFormat == "" && vf != nil {
		vf = vf.WithDecimals(printfDecimals(scale.TickFormat(tickCount)))
		for i, v := range ticks {
			labels[i] = vf.Format(v)
		}
		return labels
	}

	format := explicitFormat
	useCompact := false
	if format == "" {
		format = scale.TickFormat(tickCount)
		for _, v := range ticks {
			if v > 9999 || v < -9999 {
				useCompact = true
				break
			}
		}
	}
	for i, v := range ticks {
		if useCompact {
			labels[i] = FormatCompact(v)
		} else {
			labels[i] = fmt.Sprintf(format, v)
		}
	}
	return labels
}

// AdaptYLabelsParams are the inputs of AdaptYLabels.
//   - DomainMin, DomainMax: y-axis domain (used to generate ticks).
//   - TickCount: requested number of ticks (typically 5).
//   - FontSize: label font size (typically style.Typography.SizeSmall).
//   - TickSize: tick mark length (typically 6pt).
//   - TickPadding: label-to-tick gap (drawTick floors this to 3pt).
//   - HasTitle: true if an axis title is also drawn (consumes additional
//     horizontal space because the title is rotated 90°).
//   - TitleFontSize: axis-title font size (only used when HasTitle is true).
//   - MarginLeft: current MarginLeft to check against.
//   - ValueFmt: the chart's value formatter, or nil for the historical rule.
type AdaptYLabelsParams struct {
	DomainMin, DomainMax float64
	TickCount            int
	FontSize             float64
	TickSize             float64
	TickPadding          float64
	HasTitle             bool
	TitleFontSize        float64
	MarginLeft           float64
	ValueFmt             *ValueFormatter
}

// AdaptYLabels measures the widest formatted y-axis tick label for a linear
// scale and reports how much MarginLeft must grow to keep the label fully
// inside the chart viewBox. This mirrors AdaptXLabels.ExtraBottomMargin for
// the bottom axis.
//
// Labels are formatted by LinearAxisLabels, the same function DrawLinearAxis
// draws with, so the measurement matches what is rendered.
//
// b is the SVGBuilder used for text measurement; see AdaptYLabelsParams.
func AdaptYLabels(b *SVGBuilder, p AdaptYLabelsParams) AdaptYLabelsResult {
	domainMin, domainMax, tickCount := p.DomainMin, p.DomainMax, p.TickCount
	fontSize, tickSize, tickPadding := p.FontSize, p.TickSize, p.TickPadding
	hasTitle, titleFontSize, marginLeft, vf := p.HasTitle, p.TitleFontSize, p.MarginLeft, p.ValueFmt
	if tickCount <= 0 {
		tickCount = 5
	}
	scale := NewLinearScale(domainMin, domainMax)
	if len(scale.Ticks(tickCount)) == 0 {
		return AdaptYLabelsResult{}
	}
	labels := LinearAxisLabels(scale, tickCount, "", vf)

	// Measure widest with 1.1x safety factor (matches AdaptXLabels).
	b.Push()
	b.SetFontSize(fontSize)
	var maxW float64
	for _, label := range labels {
		w, _ := b.MeasureText(label)
		if w > maxW {
			maxW = w
		}
	}
	b.Pop()
	widest := maxW * 1.1

	// Required left space: rotated title strip (when present) + label width +
	// tick mark + min label-to-tick gap (mirrors drawTick's verticalLabelGap).
	verticalLabelGap := math.Max(tickPadding, 3)
	required := widest + tickSize + verticalLabelGap
	if hasTitle {
		// The vertical axis title is rotated 90° and centered along the axis,
		// so its horizontal footprint is ~one line of titleFontSize, plus a
		// small gap between title and label column.
		required += titleFontSize + verticalLabelGap
	}

	// 1pt of viewBox slack so the widest label edge isn't flush with the SVG
	// boundary (matches the strict no-overlap unit-test budget).
	required += 1

	res := AdaptYLabelsResult{WidestLabel: widest}
	if required > marginLeft {
		res.ExtraLeftMargin = required - marginLeft
		res.Clipped = true
	}
	return res
}

// EnsureYAxisFits measures linear-scale y-axis labels and, if necessary, grows
// config.MarginLeft so the widest label is fully visible. When an adjustment
// is made, a chart.label_clipped finding is emitted with the widest measured
// label width and the applied extra margin.
//
// Callers should invoke this BEFORE ComputeCartesianLayout so the layout
// reflects the adjusted margins. Charts that use a non-linear y-axis (e.g.
// log scale) should skip this call — DrawLogAxis uses different label
// formatting that isn't covered here.
func EnsureYAxisFits(b *SVGBuilder, config *ChartConfig, domainMin, domainMax float64) AdaptYLabelsResult {
	style := b.StyleGuide()
	fontSize := style.Typography.SizeSmall
	res := AdaptYLabels(b, AdaptYLabelsParams{
		DomainMin: domainMin, DomainMax: domainMax,
		TickCount:     5,
		FontSize:      fontSize,
		TickSize:      6, // matches DefaultAxisConfig.TickSize
		TickPadding:   4, // matches DefaultAxisConfig.TickPadding
		HasTitle:      config.YAxisTitle != "",
		TitleFontSize: style.Typography.SizeBody,
		MarginLeft:    config.MarginLeft,
		ValueFmt:      config.ValueFmt,
	})
	if res.ExtraLeftMargin > 0 {
		config.MarginLeft += res.ExtraLeftMargin
	}
	return res
}

// =============================================================================
// Shared Label Step Computation
// =============================================================================

// =============================================================================
// Adaptive X-Axis Label Layout
// =============================================================================

// XLabelLayout holds the computed x-axis label parameters after adaptive sizing.
type XLabelLayout struct {
	// FontSize is the final font size for x-axis labels.
	FontSize float64

	// Rotation is the label rotation angle in degrees (0 or negative).
	Rotation float64

	// LabelStep is the thinning factor (1 = show all, 2 = every other, etc.).
	LabelStep int

	// Categories holds the original category identities used by the scale.
	Categories []string

	// ExtraBottomMargin is the additional bottom margin needed for rotated
	// or wrapped labels.
	ExtraBottomMargin float64

	// DisplayLabels, when non-nil, holds the axis text for each category
	// (parallel to Categories). Wrapped labels join their lines with "\n".
	// Categories itself is left unwrapped so name-based scale lookups
	// (waterfall totals, bar positions) keep matching the input data.
	DisplayLabels []string

	// MaxLines is 2 (or 3) when category labels were word-wrapped onto that
	// many lines; 0 or 1 means single-line labels.
	MaxLines int
}

// xLabelLineHeight is the line-height multiplier used for wrapped x-axis
// category labels (drawTickLabel stacks lines with the same factor).
const xLabelLineHeight = 1.2

// wrapXLabelsTwoLines word-wraps every category label that is wider than
// limit onto two lines (joined with "\n") at the given font size. It returns
// ok=false when any label still needs more than two lines, in which case the
// caller falls back to rotation.
func wrapXLabelsTwoLines(b *SVGBuilder, cats []string, limit, fontSize float64) ([]string, bool) {
	return wrapXLabelsLines(b, cats, limit, fontSize, 2)
}

// wrapXLabelsLines is wrapXLabelsTwoLines for two or three lines: each label
// breaks at the word boundaries that minimise its widest line.
func wrapXLabelsLines(b *SVGBuilder, cats []string, limit, fontSize float64, maxLines int) ([]string, bool) {
	b.Push()
	defer b.Pop()
	b.SetFontSize(fontSize)

	out := make([]string, len(cats))
	for i, cat := range cats {
		if w, _ := b.MeasureText(cat); w <= limit {
			out[i] = cat
			continue
		}
		words := strings.Fields(cat)
		if len(words) < 2 {
			return nil, false
		}
		width := func(from, to int) float64 {
			w, _ := b.MeasureText(strings.Join(words[from:to], " "))
			return w
		}
		bestW := math.MaxFloat64
		best := ""
		for k := 1; k < len(words); k++ {
			if m := math.Max(width(0, k), width(k, len(words))); m < bestW {
				bestW = m
				best = strings.Join(words[:k], " ") + "\n" + strings.Join(words[k:], " ")
			}
		}
		// Three lines only for a label that does not fit on two.
		for k := 1; k < len(words) && maxLines >= 3 && bestW > limit; k++ {
			for j := k + 1; j < len(words); j++ {
				if m := math.Max(width(0, k), math.Max(width(k, j), width(j, len(words)))); m < bestW {
					bestW = m
					best = strings.Join(words[:k], " ") + "\n" + strings.Join(words[k:j], " ") + "\n" + strings.Join(words[j:], " ")
				}
			}
		}
		if bestW > limit {
			return nil, false
		}
		out[i] = best
	}
	return out, true
}

// xLabelMinGutterEm is the least gap between two neighbouring one-line x-axis
// labels, in ems of the label font.
const xLabelMinGutterEm = 0.6

// wrapXLabelsHorizontal keeps category labels at 0 degrees by word-wrapping
// them. Rotated labels are hard to read and were routinely ellipsized
// ("IT hardware & s…"); a two-line wrap keeps the full category text
// readable, and a third line still reads better than 90-degree text. The
// largest font is tried first so wrapping is preferred over shrinking.
func wrapXLabelsHorizontal(b *SVGBuilder, cats []string, bandwidth, baseFontSize, fontFloor float64) (XLabelLayout, bool) {
	limit := bandwidth * 0.92 / 1.1 // 1.1x safety factor as in measureMaxLabel; 0.92 keeps a visible gutter between wrapped neighbours
	for _, candidate := range []float64{baseFontSize, baseFontSize * 0.9, baseFontSize * 0.8, fontFloor} {
		candidate = math.Max(fontFloor, candidate)
		if candidate > baseFontSize {
			continue
		}
		if wrapped, ok := wrapXLabelsTwoLines(b, cats, limit, candidate); ok {
			return XLabelLayout{
				FontSize:          candidate,
				Rotation:          0,
				LabelStep:         1,
				Categories:        cats,
				DisplayLabels:     wrapped,
				MaxLines:          2,
				ExtraBottomMargin: candidate * xLabelLineHeight,
			}, true
		}
	}
	for _, candidate := range []float64{baseFontSize, baseFontSize * 0.9, fontFloor} {
		candidate = math.Max(fontFloor, math.Min(candidate, baseFontSize))
		if wrapped, ok := wrapXLabelsLines(b, cats, limit, candidate, 3); ok {
			return XLabelLayout{
				FontSize:          candidate,
				LabelStep:         1,
				Categories:        cats,
				DisplayLabels:     wrapped,
				MaxLines:          3,
				ExtraBottomMargin: 2 * candidate * xLabelLineHeight,
			}, true
		}
	}
	return XLabelLayout{}, false
}

// AdaptXLabels computes adaptive font size and rotation for nominal x-axis
// categories. A category label identifies a bar or point, so it is never
// thinned like a time-axis tick.
//
// Strategy (applied in order):
//  1. Shrink font size toward a 9pt floor.
//  2. Word-wrap labels onto two horizontal lines (rotation 0).
//  3. Rotate labels 45 degrees when a two-line wrap still does not fit.
//  4. Rotate 90 degrees if the angled labels still overlap. If even vertical
//     labels cannot fit, emit an actionable finding rather than dropping them.
//
// Parameters:
//   - b: SVGBuilder for text measurement
//   - categories: the raw category strings (will be copied, not mutated)
//   - plotWidth: the available horizontal space for all categories
//   - baseFontSize: the starting font size (typically style.Typography.SizeSmall)
//   - isNarrow: true when the chart is narrow (width < 500pt)
func AdaptXLabels(b *SVGBuilder, categories []string, plotWidth, baseFontSize float64, isNarrow bool) XLabelLayout {
	numCats := len(categories)
	if numCats == 0 {
		return XLabelLayout{FontSize: baseFontSize, LabelStep: 1}
	}

	// Work on a copy so we don't mutate the caller's slice.
	cats := make([]string, numCats)
	copy(cats, categories)

	bandwidth := plotWidth / float64(numCats)
	rotation := 0.0
	extraBottom := 0.0

	// The label is drawn no smaller than the builder's font floor (DrawText
	// raises anything below it; a slide-placed chart raises the floor to the
	// reading size), so the fit is measured at that size. Measuring at 12 or
	// 9 pt while the labels are drawn at 16 let neighbouring labels overprint
	// (go-slide-creator-ygrsz).
	fontFloor := math.Max(9.0, b.MinFontSize()) // Minimum readable font size
	baseFontSize = math.Max(baseFontSize, fontFloor)
	fontSize := baseFontSize

	// measureMaxLabel returns the widest label at the given font size,
	// including a 1.1x safety factor for inter-character spacing variance.
	// Reduced from 1.5→1.2→1.1: MeasureText uses real font metrics via the
	// canvas library, so only a small margin is needed. The previous 1.2x
	// factor forced unnecessary rotation on moderate-density charts (e.g.,
	// 6-label waterfall at half-width where "Downgrades" measured 56pt in
	// a 68pt bandwidth).
	measureMaxLabel := func(fs float64) float64 {
		b.Push()
		b.SetFontSize(fs)
		var maxW float64
		for _, cat := range cats {
			w, _ := b.MeasureText(cat)
			if w > maxW {
				maxW = w
			}
		}
		b.Pop()
		return maxW * 1.1
	}

	maxLabelWidth := measureMaxLabel(fontSize)

	// fits reports whether one-line labels of width w (already carrying the
	// safety factor) sit in their bands with a gutter between neighbours. The
	// gutter is at least xLabelMinGutterEm of the font: eight "Q1 25" labels
	// measured to 95% of a 35px pitch read as one run of text, and touch
	// outright where the slide's font is substituted by a wider one
	// (go-slide-creator-dd817).
	fits := func(w, fs float64) bool {
		return w <= bandwidth*0.95 && bandwidth-w/1.1 >= fs*xLabelMinGutterEm
	}

	// ── Step 1: Shrink font toward 9pt floor ──
	if !fits(maxLabelWidth, fontSize) && fontSize > fontFloor {
		// Try progressively smaller font sizes down to the floor.
		for _, candidate := range []float64{fontSize * 0.9, fontSize * 0.8, fontFloor} {
			candidate = math.Max(fontFloor, candidate)
			w := measureMaxLabel(candidate)
			fontSize = candidate
			maxLabelWidth = w
			if fits(w, candidate) {
				break
			}
		}
	}

	// ── Step 2: Wrap onto two, then three, horizontal lines before rotating ──
	if !fits(maxLabelWidth, fontSize) {
		if wrapped, ok := wrapXLabelsHorizontal(b, cats, bandwidth, baseFontSize, fontFloor); ok {
			return wrapped
		}
	}

	// ── Step 3: Rotate 45 degrees if two-line wrap still overflows ──
	if !fits(maxLabelWidth, fontSize) {
		rotation = -45

		// Use steeper angle on narrow charts or very dense charts.
		// cos(-60°) = 0.5 vs cos(-45°) = 0.707, giving ~30% more
		// horizontal room per label — critical in slot2 of two-column layouts.
		if numCats >= 15 || isNarrow {
			rotation = -60
		}

		maxLabelWidth = measureMaxLabel(fontSize)

		rotAngleRad := math.Abs(rotation) * math.Pi / 180
		horizFootprint := maxLabelWidth * math.Cos(rotAngleRad)

		// ── Step 4: Use vertical labels instead of hiding categories ──
		if horizFootprint > bandwidth*0.95 {
			rotation = -90
			rotAngleRad = math.Pi / 2
			if fontSize*1.1 > bandwidth*0.95 {
				b.AddFinding(Finding{
					Field:    "x_axis.labels",
					Code:     FindingCapacityExceeded,
					Message:  fmt.Sprintf("%d named categories cannot all fit on this x-axis, even at 90°; use a horizontal-bar-with-callouts chart or split the categories", numCats),
					Severity: "shrink_or_split",
					Fix: &FixSuggestion{
						Kind:   FixKindReduceItems,
						Params: map[string]any{"total_categories": numCats, "recommended_pattern": "horizontal-bar-with-callouts", "alternative": "split_slide"},
					},
				})
			}
		}

		// Add extra bottom margin for rotated labels. The caller caps this
		// against the plot height it actually has (CapXLabelBand) — uncapped,
		// 16 categories of ~30 characters squeezed the plot to 5% of the
		// canvas (go-slide-creator-k478).
		rotatedHeight := maxLabelWidth * math.Sin(rotAngleRad)
		eb := rotatedHeight - fontSize
		if eb > 0 {
			extraBottom = eb
		}
	}

	return XLabelLayout{
		FontSize:          fontSize,
		Rotation:          rotation,
		LabelStep:         1,
		Categories:        cats,
		ExtraBottomMargin: extraBottom,
	}
}

// minPlotHeightFrac is the share of its preliminary height the plot area must
// retain after the x-axis label band is subtracted. Below this the labels have
// displaced the chart they describe: the reported case was a hairline of bars
// (5% of the canvas) above a wall of rotated text.
const minPlotHeightFrac = 0.55

// CapXLabelBand clamps a label layout's ExtraBottomMargin so the plot keeps at
// least minPlotHeightFrac of prelimPlotH, and reports the clamp as a
// chart.plot_area_collapsed finding so an agent can shorten the labels or split
// the slide instead of shipping an unreadable chart (go-slide-creator-k478).
//
// It is called by every chart that consumes AdaptXLabels, at the point where
// the preliminary plot height is known. A non-positive prelimPlotH (no layout
// yet) leaves the layout untouched.
func CapXLabelBand(b *SVGBuilder, layout *XLabelLayout, prelimPlotH float64, categories []string) {
	if layout == nil || prelimPlotH <= 0 || layout.ExtraBottomMargin <= 0 {
		return
	}
	maxBand := prelimPlotH * (1 - minPlotHeightFrac)
	if layout.ExtraBottomMargin <= maxBand {
		return
	}

	needed := layout.ExtraBottomMargin
	layout.ExtraBottomMargin = maxBand
	if layout.Rotation != 0 {
		ellipsizeXLabelsToBand(b, layout, categories, maxBand)
	}

	b.AddFinding(Finding{
		Field: "x_axis.labels",
		Code:  FindingPlotAreaCollapsed,
		Message: fmt.Sprintf(
			"x-axis labels need %.0fpx of rotated height, which would leave the plot at %.0f%% of its height; the label band is capped at %.0fpx and the labels are clipped. Shorten the category labels (longest is %d characters over %d categories) or split the slide",
			needed, math.Max(0, (prelimPlotH-needed)/prelimPlotH*100), maxBand,
			longestLabelLen(categories), len(categories)),
		Severity: "warning",
		Fix: &FixSuggestion{
			Kind: FixKindShortenLabels,
			Params: map[string]any{
				"needed_px":           math.Round(needed),
				"capped_px":           math.Round(maxBand),
				"total_categories":    len(categories),
				"longest_label_len":   longestLabelLen(categories),
				"recommended_pattern": "horizontal-bar-with-callouts",
				"alternative":         "split_slide",
			},
		},
	})
}

// adaptCategoryLabels lays out the x-axis category labels for a chart of cfg's
// width: AdaptXLabels (narrow below 500pt) followed by CapXLabelBand against
// the preliminary plot height. The preliminary plot width and height are the
// caller's, since each chart derives them differently.
func adaptCategoryLabels(b *SVGBuilder, cfg ChartConfig, categories []string, prelimPlotW, prelimPlotH float64) XLabelLayout {
	isNarrow := cfg.Width < 500
	layout := AdaptXLabels(b, categories, prelimPlotW, b.StyleGuide().Typography.SizeSmall, isNarrow)
	CapXLabelBand(b, &layout, prelimPlotH, categories)
	return layout
}

// Ellipsize only when a rotated label would otherwise be clipped by the
// bounded label band. Keep the original categories as scale identities.
func ellipsizeXLabelsToBand(b *SVGBuilder, layout *XLabelLayout, categories []string, maxBand float64) {
	angle := math.Abs(layout.Rotation) * math.Pi / 180
	limit := (maxBand + layout.FontSize) / (1.1 * math.Sin(angle))
	b.Push()
	b.SetFontSize(layout.FontSize)
	defer b.Pop()

	display := make([]string, len(categories))
	wasTruncated := make([]bool, len(categories))
	truncated := 0
	for i, original := range categories {
		label := original
		width, _ := b.MeasureText(label)
		if width > limit {
			runes := []rune(original)
			label = "…"
			lo, hi := 0, len(runes)-1
			for lo <= hi {
				mid := lo + (hi-lo)/2
				candidate := string(runes[:mid]) + "…"
				candidateWidth, _ := b.MeasureText(candidate)
				if candidateWidth <= limit {
					label = candidate
					lo = mid + 1
				} else {
					hi = mid - 1
				}
			}
			truncated++
			wasTruncated[i] = true
		}
		display[i] = label
	}
	if truncated == 0 {
		return
	}
	layout.DisplayLabels = display
	duplicate := false
	seen := make(map[string]int, len(display))
	for i, label := range display {
		if prev, ok := seen[label]; ok && (wasTruncated[prev] || wasTruncated[i]) {
			duplicate = true
		}
		seen[label] = i
	}
	severity := "info"
	if truncated*2 >= len(categories) || duplicate {
		severity = "shrink_or_split"
	}
	b.AddFinding(Finding{
		Field:    "x_axis.labels",
		Code:     FindingLabelEllipsized,
		Message:  fmt.Sprintf("%d of %d x-axis category labels ellipsized to fit the vertical label band; use horizontal-bar-with-callouts or split the categories", truncated, len(categories)),
		Severity: severity,
		Fix: &FixSuggestion{Kind: FixKindTruncateOrSplit, Params: map[string]any{
			"truncated_labels": truncated, "total_categories": len(categories),
			"duplicate_stubs": duplicate, "recommended_pattern": "horizontal-bar-with-callouts", "alternative": "split_slide",
		}},
	})
}

// longestLabelLen returns the character length of the longest label.
func longestLabelLen(labels []string) int {
	longest := 0
	for _, l := range labels {
		if n := len([]rune(l)); n > longest {
			longest = n
		}
	}
	return longest
}

// valueLabelAscentEm is how far above its anchor a bottom-anchored value
// label's glyphs reach, in ems of the label font.
const valueLabelAscentEm = 1.2

// Readable plot heights, in tick-label (SizeSmall) line heights. A chart with
// a value axis needs three y ticks 1.6 lines apart — the floor small multiples
// already holds its panels to. A labelled chart (no value axis; the values
// printed at the marks) needs room for the marks to differ in height under
// their labels.
const (
	minAxisPlotLines     = smallMultiplesMinPlotLines
	minLabelledPlotLines = 2.0
)

// ReserveTopLabelHeadroom lowers the plot's top edge so a value label reaching
// reach above the highest mark stays on the canvas. In a short embedded chart
// the scaled top margin was smaller than the label, and the topmost value
// labels were clipped by the viewBox with no finding (go-slide-creator-qpd9c).
func ReserveTopLabelHeadroom(plotArea *Rect, reach float64) {
	if d := reach - plotArea.Y; d > 0 {
		plotArea.Y += d
		plotArea.H = math.Max(0, plotArea.H-d)
	}
}

// fitPlotUnderLabels keeps a vertical bar chart's top value label — the
// tallest bar's label, or a stack's total — on the canvas, and reports a plot
// left too short to read.
func (bc *BarChart) fitPlotUnderLabels(style *StyleGuide, plotArea *Rect) {
	if bc.config.ShowValues {
		font := labelledValueFont(style)
		if bc.config.Stacked {
			font = stackLabelFont(style)
		}
		ReserveTopLabelHeadroom(plotArea, valueLabelReach(bc.builder, labelledValueGapPt, font))
	}
	ReportCollapsedPlot(bc.builder, plotArea.H, bc.config.Height, bc.config.ShowAxes && !bc.labelledMode)
}

// fitPlotUnderLabels keeps a line chart's top point label on the canvas and
// reports a plot left too short to read.
func (lc *LineChart) fitPlotUnderLabels(style *StyleGuide, plotArea *Rect) {
	if lc.config.ShowValues {
		ReserveTopLabelHeadroom(plotArea, valueLabelReach(lc.builder, lc.config.MarkerSize+style.Spacing.SM, style.Typography.SizeSmall))
	}
	ReportCollapsedPlot(lc.builder, plotArea.H, lc.config.Height, lc.config.ShowAxes && !lc.labelled)
}

// valueLabelReach is how far above a mark's top a value label drawn gap above
// it at fontSize reaches.
func valueLabelReach(b *SVGBuilder, gap, fontSize float64) float64 {
	return gap + valueLabelAscentEm*math.Max(fontSize, b.MinFontSize())
}

// ReportCollapsedPlot reports chart.plot_area_collapsed when the plot left
// after the title, legend, axes and label headroom is shorter than a readable
// plot: a value-axis chart needs minAxisPlotLines tick-label lines, a
// labelled one minLabelledPlotLines. The chart is still drawn; the finding
// says how much taller its space must be — a percentage share of a stacked
// region or grid cell cannot know that the axis, legend and labels take a
// fixed height (go-slide-creator-9re9p, go-slide-creator-qpd9c).
func ReportCollapsedPlot(b *SVGBuilder, plotH, canvasH float64, valueAxis bool) {
	style := b.StyleGuide()
	if style == nil || style.Typography == nil || style.Typography.SizeSmall <= 0 || canvasH <= 0 {
		return
	}
	lines := minLabelledPlotLines
	if valueAxis {
		lines = minAxisPlotLines
	}
	minPlotH := lines * style.Typography.SizeSmall
	if plotH >= minPlotH {
		return
	}
	for _, f := range b.Findings() {
		if f.Code == FindingPlotAreaCollapsed {
			return // CapXLabelBand already named the cause: the x labels
		}
	}
	// The decoration does not grow with the canvas, so the whole deficit is
	// extra height; ratio is what to multiply the chart's space by.
	plotH = math.Max(0, plotH)
	ratio := math.Ceil((canvasH+minPlotH-plotH)/canvasH*10) / 10
	b.AddFinding(Finding{
		Field:    "data",
		Code:     FindingPlotAreaCollapsed,
		Severity: core.SeverityShrinkOrSplit,
		Message: fmt.Sprintf(
			"the plot is %.0f%% of the chart's height after its title, legend, axis labels and value-label headroom, under the %.1f label lines a readable plot needs; give the chart at least %.1fx its height (a larger size_pct or a taller placeholder), place it beside the other content instead of above or below it, or split the slide",
			plotH/canvasH*100, lines, ratio),
		Fix: &FixSuggestion{
			Kind: FixKindIncreaseCanvas,
			Params: map[string]any{
				"plot_height_px":     math.Round(plotH),
				"min_plot_height_px": math.Round(minPlotH),
				"height_ratio":       ratio,
				"alternative":        "side_by_side_or_split_slide",
			},
		},
	})
}
