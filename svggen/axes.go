package svggen

import (
	"math"
	"slices"
	"strings"
)

// AxisPosition specifies where an axis is placed.
type AxisPosition int

const (
	AxisPositionBottom AxisPosition = iota
	AxisPositionTop
	AxisPositionLeft
	AxisPositionRight
)

// AxisConfig holds configuration for rendering an axis.
type AxisConfig struct {
	// Position determines where the axis is placed.
	Position AxisPosition

	// Title is the axis title text.
	Title string

	// TickCount is the approximate number of ticks to generate.
	// Only used for linear scales; categorical scales use all categories.
	TickCount int

	// TickSize is the length of tick marks in points.
	TickSize float64

	// TickPadding is the space between tick marks and labels in points.
	TickPadding float64

	// ShowGridLines enables grid lines across the chart area.
	ShowGridLines bool

	// GridLineLength is the length of grid lines (typically chart width/height).
	GridLineLength float64

	// ExtraLabelHeight is the additional vertical space the tick labels need
	// beyond one line — the rotation / wrapping allowance AdaptXLabels
	// computed. It keeps the axis title (and the legend below it) clear of
	// rotated or wrapped labels (go-slide-creator-jp5d).
	ExtraLabelHeight float64

	// LabelRotation rotates labels by this angle in degrees.
	// Useful for long category names on X axis.
	LabelRotation float64

	// Format is a printf-style format string for numeric values.
	// If empty, auto-detected from scale.
	Format string

	// HideAxisLine hides the main axis line.
	HideAxisLine bool

	// HideTicks hides tick marks (but shows labels).
	HideTicks bool

	// HideLabels hides tick labels.
	HideLabels bool

	// FontSize is the font size for axis labels in points.
	// If 0, defaults to style.Typography.SizeSmall.
	FontSize float64

	// RangeExtent, when > 0, clips tick marks and labels to
	// [0, RangeExtent] along the axis direction (relative to origin).
	// This prevents Nice()-expanded ticks from rendering outside the
	// plot area.
	RangeExtent float64

	// LineSpan, when > 0, draws a horizontal axis line over [0, LineSpan]
	// (the plot width) instead of from the first tick to the last. A line
	// chart's categories sit at band centres, so the span between its first
	// and last tick is a dark stub inside the plot, read as a flat series
	// at zero (go-slide-creator-jy4s9).
	LineSpan float64

	// LabelStep, when > 1, thins labels so only every Nth label is rendered.
	// The last label and any index in ImportantLabels are always shown.
	// Tick marks and grid lines are still drawn at every position; only the
	// label text is suppressed for skipped indices. When LabelStep > 1 the
	// axis emits ticks/grid in one pass and labels in a second pass to
	// preserve byte-compatible SVG element ordering with the previous
	// per-chart "manual thinning" code paths.
	LabelStep int

	// DisplayLabels, when its length matches the categorical scale, replaces
	// the category names as the rendered tick text (e.g. two-line wrapped
	// labels from AdaptXLabels). Scale lookups still use the category names.
	DisplayLabels []string

	// ImportantLabels lists tick indices that must always be labeled even
	// when LabelStep > 1 would otherwise thin them.
	ImportantLabels []int

	// ValueFmt formats the tick labels of a value axis. When set it replaces
	// the axis's own TickFormat/FormatCompact choice, so the ticks read the same
	// way as the chart's data labels — one chart, one number format
	// (go-slide-creator-e2ck9). Format still wins when the caller set it.
	ValueFmt *ValueFormatter
}

// DefaultAxisConfig returns default axis configuration.
func DefaultAxisConfig(position AxisPosition) AxisConfig {
	return AxisConfig{
		Position:       position,
		TickCount:      5,
		TickSize:       6,
		TickPadding:    4,
		ShowGridLines:  false,
		GridLineLength: 0,
		LabelRotation:  0,
		Format:         "",
		HideAxisLine:   false,
		HideTicks:      false,
		HideLabels:     false,
	}
}

// Axis renders axes for charts using the SVGBuilder.
type Axis struct {
	builder *SVGBuilder
	config  AxisConfig
}

// NewAxis creates a new axis renderer.
func NewAxis(builder *SVGBuilder, config AxisConfig) *Axis {
	return &Axis{
		builder: builder,
		config:  config,
	}
}

// DrawLinearAxis draws an axis for a linear scale.
func (a *Axis) DrawLinearAxis(scale *LinearScale, x, y float64) *Axis {
	ticks := scale.Ticks(a.config.TickCount)
	labels := LinearAxisLabels(scale, a.config.TickCount, a.config.Format, a.config.ValueFmt)

	// Get tick positions
	positions := make([]float64, len(ticks))
	for i, v := range ticks {
		positions[i] = scale.Scale(v)
	}

	a.drawAxis(positions, labels, x, y)
	return a
}

// DrawCategoricalAxis draws an axis for a categorical scale.
func (a *Axis) DrawCategoricalAxis(scale *CategoricalScale, x, y float64) *Axis {
	categories := scale.Categories()

	// Get positions (center of each band)
	positions := make([]float64, len(categories))
	for i, cat := range categories {
		positions[i] = scale.Scale(cat)
	}

	labels := categories
	if len(a.config.DisplayLabels) == len(categories) {
		labels = a.config.DisplayLabels
	}
	a.drawAxis(positions, labels, x, y)
	return a
}

// DrawTimeAxis draws an axis for a time scale.
func (a *Axis) DrawTimeAxis(scale *TimeScale, x, y float64) *Axis {
	ticks, labels := scale.TicksWithLabels(a.config.TickCount)

	// Get tick positions
	positions := make([]float64, len(ticks))
	for i, ts := range ticks {
		positions[i] = scale.Scale(ts)
	}

	a.drawAxis(positions, labels, x, y)
	return a
}

// DrawLogAxis draws an axis for a log scale with compact power-of-10 labels.
func (a *Axis) DrawLogAxis(scale *LogScale, x, y float64) *Axis {
	ticks := scale.Ticks(a.config.TickCount)

	labels := make([]string, len(ticks))
	for i, v := range ticks {
		labels[i] = FormatLogLabel(v)
	}

	positions := make([]float64, len(ticks))
	for i, v := range ticks {
		positions[i] = scale.Scale(v)
	}

	a.drawAxis(positions, labels, x, y)
	return a
}

// drawAxis is the internal implementation for drawing axes.
func (a *Axis) drawAxis(positions []float64, labels []string, originX, originY float64) {
	if len(positions) == 0 {
		return
	}

	style := a.builder.StyleGuide()
	b := a.builder

	// Save state
	b.Push()

	// Set up colors
	axisColor := style.Palette.TextSecondary
	gridColor := style.Palette.Border.WithAlpha(0.5)

	// Calculate axis line bounds
	var axisStart, axisEnd float64
	if len(positions) > 0 {
		axisStart = positions[0]
		axisEnd = positions[len(positions)-1]
	}

	isHorizontal := a.config.Position == AxisPositionBottom || a.config.Position == AxisPositionTop
	if isHorizontal && a.config.LineSpan > 0 {
		axisStart, axisEnd = 0, a.config.LineSpan
	}

	// Draw axis line
	if !a.config.HideAxisLine {
		b.SetStrokeColor(axisColor).SetStrokeWidth(style.Strokes.WidthThin)
		if isHorizontal {
			b.DrawLine(originX+axisStart, originY, originX+axisEnd, originY)
		} else {
			b.DrawLine(originX, originY+axisStart, originX, originY+axisEnd)
		}
	}

	// Draw ticks, grid lines, and labels.
	//
	// When LabelStep > 1, emit ticks/grid lines in one pass and labels in a
	// second pass. This preserves the SVG element ordering produced by the
	// per-chart "manual thinning" code paths that hide axis labels
	// (HideLabels=true) and draw them in a separate loop. Without the
	// two-pass split, golden tests would see interleaved <line>/<text> output
	// instead of all ticks followed by all labels.
	step := a.config.LabelStep
	if step < 1 {
		step = 1
	}
	if step > 1 {
		var important map[int]bool
		if n := len(a.config.ImportantLabels); n > 0 {
			important = make(map[int]bool, n)
			for _, idx := range a.config.ImportantLabels {
				important[idx] = true
			}
		}
		lastIdx := len(positions) - 1

		// Pass 1: ticks + grid lines for every position.
		for _, pos := range positions {
			a.drawTickGeometry(pos, originX, originY, axisColor, gridColor)
		}
		// Pass 2: labels at kept positions (every Nth, plus last + important).
		for i, pos := range positions {
			if i%step != 0 && i != lastIdx && !important[i] {
				continue
			}
			a.drawTickLabel(pos, originX, originY, labels[i])
		}
	} else {
		for i, pos := range positions {
			a.drawTick(pos, originX, originY, labels[i], axisColor, gridColor)
		}
	}

	// Draw title
	if a.config.Title != "" {
		a.drawTitle(originX, originY, positions, labels)
	}

	// Restore state
	b.Pop()
}

// drawTick draws a single tick mark, optional grid line, and label.
//
// Equivalent to drawTickGeometry + drawTickLabel called back-to-back for the
// same position; retained so that the non-thinning code path keeps emitting
// grid → tick → label per position (matching pre-refactor golden output).
func (a *Axis) drawTick(pos, originX, originY float64, label string, axisColor, gridColor Color) {
	// Skip ticks outside the visible range when RangeExtent is set.
	if a.config.RangeExtent > 0 {
		const eps = 0.5 // sub-pixel tolerance
		if pos < -eps || pos > a.config.RangeExtent+eps {
			return
		}
	}
	a.drawTickGeometry(pos, originX, originY, axisColor, gridColor)
	a.drawTickLabel(pos, originX, originY, label)
}

// drawTickGeometry draws the grid line and tick mark for a single position.
// It is the geometry half of drawTick, factored out so drawAxis can run a
// dedicated geometry pass when LabelStep > 1 (with labels emitted in a
// second pass via drawTickLabel).
func (a *Axis) drawTickGeometry(pos, originX, originY float64, axisColor, gridColor Color) {
	if a.config.RangeExtent > 0 {
		const eps = 0.5
		if pos < -eps || pos > a.config.RangeExtent+eps {
			return
		}
	}

	b := a.builder
	style := b.StyleGuide()
	isHorizontal := a.config.Position == AxisPositionBottom || a.config.Position == AxisPositionTop

	tickSize := a.config.TickSize
	var tickX1, tickY1, tickX2, tickY2 float64

	switch a.config.Position {
	case AxisPositionBottom:
		tickX1 = originX + pos
		tickY1 = originY
		tickX2 = tickX1
		tickY2 = originY + tickSize
	case AxisPositionTop:
		tickX1 = originX + pos
		tickY1 = originY
		tickX2 = tickX1
		tickY2 = originY - tickSize
	case AxisPositionLeft:
		tickX1 = originX
		tickY1 = originY + pos
		tickX2 = originX - tickSize
		tickY2 = tickY1
	case AxisPositionRight:
		tickX1 = originX
		tickY1 = originY + pos
		tickX2 = originX + tickSize
		tickY2 = tickY1
	}

	// Draw grid line
	if a.config.ShowGridLines && a.config.GridLineLength > 0 {
		b.Push()
		b.SetStrokeColor(gridColor).SetStrokeWidth(style.Strokes.WidthHairline)
		b.SetDashes(style.Strokes.PatternDotted...)

		if isHorizontal {
			// Vertical grid line
			switch a.config.Position {
			case AxisPositionBottom:
				b.DrawLine(tickX1, originY, tickX1, originY-a.config.GridLineLength)
			case AxisPositionTop:
				b.DrawLine(tickX1, originY, tickX1, originY+a.config.GridLineLength)
			}
		} else {
			// Horizontal grid line
			switch a.config.Position {
			case AxisPositionLeft:
				b.DrawLine(originX, tickY1, originX+a.config.GridLineLength, tickY1)
			case AxisPositionRight:
				b.DrawLine(originX, tickY1, originX-a.config.GridLineLength, tickY1)
			}
		}

		b.Pop()
	}

	// Draw tick mark
	if !a.config.HideTicks {
		b.SetStrokeColor(axisColor).SetStrokeWidth(style.Strokes.WidthThin)
		b.DrawLine(tickX1, tickY1, tickX2, tickY2)
	}
}

// drawTickLabel draws the text label for a single position. Honors HideLabels,
// empty labels, and label rotation. It is the label half of drawTick, factored
// out so drawAxis can defer label emission to a second pass when LabelStep > 1.
func (a *Axis) drawTickLabel(pos, originX, originY float64, label string) {
	if a.config.HideLabels || label == "" {
		return
	}
	if a.config.RangeExtent > 0 {
		const eps = 0.5
		if pos < -eps || pos > a.config.RangeExtent+eps {
			return
		}
	}

	b := a.builder
	style := b.StyleGuide()

	tickSize := a.config.TickSize
	tickPadding := a.config.TickPadding

	// Minimum vertical gap between the tick mark tip and the label edge for
	// horizontal axes. Enforced so that callers who shrink TickPadding (or
	// leave it at 0) still get a renderer-safe gap that prevents the label
	// glyph from touching the tick line under any downstream font metrics.
	// 3pt is the smallest gap that survives sub-pixel rounding in rsvg,
	// LibreOffice, and PowerPoint at our typical chart sizes.
	horizontalLabelGap := math.Max(tickPadding, 3)

	// Minimum horizontal gap between the tick mark tip and the label edge for
	// vertical (left/right) axes. Mirrors horizontalLabelGap: even when callers
	// shrink TickPadding to 0, this floor keeps a renderer-safe ≥3pt gap so the
	// label glyph cannot collide with the tick mark line under downstream font
	// metrics drift (rsvg / LibreOffice / PowerPoint).
	verticalLabelGap := math.Max(tickPadding, 3)

	var labelX, labelY float64
	var align TextAlign
	var baseline TextBaseline

	switch a.config.Position {
	case AxisPositionBottom:
		labelX = originX + pos
		labelY = (originY + tickSize) + horizontalLabelGap
		align = TextAlignCenter
		baseline = TextBaselineTop
	case AxisPositionTop:
		labelX = originX + pos
		labelY = (originY - tickSize) - horizontalLabelGap
		align = TextAlignCenter
		baseline = TextBaselineBottom
	case AxisPositionLeft:
		labelX = (originX - tickSize) - verticalLabelGap
		labelY = originY + pos
		align = TextAlignRight
		baseline = TextBaselineMiddle
	case AxisPositionRight:
		labelX = (originX + tickSize) + verticalLabelGap
		labelY = originY + pos
		align = TextAlignLeft
		baseline = TextBaselineMiddle
	}

	fontSize := a.config.FontSize
	if fontSize == 0 {
		fontSize = style.Typography.SizeSmall
	}
	b.SetFontSize(fontSize).SetFontWeight(style.Typography.WeightNormal)

	if a.config.LabelRotation != 0 {
		// Rotated labels on the bottom axis: anchor the label end at the
		// tick mark and let the text descend down-left (negative rotation)
		// or down-right (positive rotation) below the axis. The rotation
		// pivot is at (labelX, labelY) where labelY = tickY2 + tickPadding
		// — no extra vertical "+fontSize" offset is needed: with TextAlignRight
		// + TextBaselineTop, the top-right corner of the rotated bbox lands at
		// the pivot, and every other corner falls into the strip below.
		//
		// To keep a small horizontal gap between the rotated label's right
		// corner and the tick mark vertical line, we shift the pivot in X
		// away from the tick by tickPadding/√2 (the natural padding rotated
		// into the diagonal). For negative rotation (end-anchor) we shift
		// LEFT; for positive rotation (start-anchor) we shift RIGHT.
		if a.config.Position == AxisPositionBottom {
			gap := tickPadding / math.Sqrt2
			if a.config.LabelRotation < 0 {
				labelX -= gap
				align = TextAlignRight
			} else {
				labelX += gap
				align = TextAlignLeft
			}
		} else if a.config.LabelRotation < 0 {
			align = TextAlignRight
		} else {
			align = TextAlignLeft
		}
		b.Push()
		b.RotateAround(a.config.LabelRotation, labelX, labelY)
		b.DrawText(label, labelX, labelY, align, baseline)
		b.Pop()
	} else if strings.Contains(label, "\n") {
		// Word-wrapped category label (see AdaptXLabels step 2): stack the
		// lines horizontally at 0°. Bottom axes grow downward from the tick,
		// top axes grow upward, and side axes are centered on the tick.
		lines := strings.Split(label, "\n")
		lineH := fontSize * xLabelLineHeight
		startY := labelY
		switch a.config.Position {
		case AxisPositionTop:
			startY = labelY - float64(len(lines)-1)*lineH
		case AxisPositionLeft, AxisPositionRight:
			startY = labelY - float64(len(lines)-1)*lineH/2
		}
		for i, line := range lines {
			b.DrawText(line, labelX, startY+float64(i)*lineH, align, baseline)
		}
	} else {
		b.DrawText(label, labelX, labelY, align, baseline)
	}
}

// drawTitle draws the axis title.
func (a *Axis) drawTitle(originX, originY float64, positions []float64, labels []string) {
	if len(positions) == 0 || a.config.Title == "" {
		return
	}

	b := a.builder
	style := b.StyleGuide()

	// Calculate title position
	axisStart := positions[0]
	axisEnd := positions[len(positions)-1]
	axisMid := (axisStart + axisEnd) / 2

	b.Push()
	b.SetFontSize(style.Typography.SizeBody).SetFontWeight(style.Typography.WeightMedium)

	var titleX, titleY float64
	var align TextAlign

	titleOffset := axisTitleOffset(style, a.config)

	switch a.config.Position {
	case AxisPositionBottom:
		titleX = originX + axisMid
		titleY = originY + titleOffset
		align = TextAlignCenter
		b.DrawText(a.config.Title, titleX, titleY, align, TextBaselineTop)

	case AxisPositionTop:
		titleX = originX + axisMid
		titleY = originY - titleOffset
		align = TextAlignCenter
		b.DrawText(a.config.Title, titleX, titleY, align, TextBaselineBottom)

	case AxisPositionLeft:
		titleOffset = a.sideTitleOffset(style, positions, labels)
		titleX = originX - titleOffset
		titleY = originY + axisMid
		// Rotate title for vertical axis
		b.Push()
		b.RotateAround(-90, titleX, titleY)
		b.DrawText(a.config.Title, titleX, titleY, TextAlignCenter, TextBaselineBottom)
		b.Pop()

	case AxisPositionRight:
		titleOffset = a.sideTitleOffset(style, positions, labels)
		titleX = originX + titleOffset
		titleY = originY + axisMid
		// Rotate title for vertical axis
		b.Push()
		b.RotateAround(90, titleX, titleY)
		b.DrawText(a.config.Title, titleX, titleY, TextAlignCenter, TextBaselineBottom)
		b.Pop()
	}

	b.Pop()
}

// sideTitleOffset clears the horizontal width of the rendered tick labels.
// The ordinary axisTitleOffset measures their height, which is only correct
// for top and bottom axes.
func (a *Axis) sideTitleOffset(style *StyleGuide, positions []float64, labels []string) float64 {
	labelWidth := 0.0
	if !a.config.HideLabels {
		b := a.builder
		b.Push()
		fontSize := a.config.FontSize
		if fontSize <= 0 {
			fontSize = style.Typography.SizeSmall
		}
		b.SetFontSize(fontSize).SetFontWeight(style.Typography.WeightNormal)
		step := a.config.LabelStep
		if step < 1 {
			step = 1
		}
		for i, label := range labels {
			if label == "" || a.config.RangeExtent > 0 && (positions[i] < -0.5 || positions[i] > a.config.RangeExtent+0.5) {
				continue
			}
			if step > 1 && i%step != 0 && i != len(labels)-1 && !slices.Contains(a.config.ImportantLabels, i) {
				continue
			}
			for _, line := range strings.Split(label, "\n") {
				width, _ := b.MeasureText(line)
				labelWidth = math.Max(labelWidth, width)
			}
		}
		b.Pop()
	}
	return a.config.TickSize + math.Max(a.config.TickPadding, 3) + labelWidth*1.1 + style.Spacing.SM
}

// =============================================================================
// Grid Lines Helper
// =============================================================================

// GridConfig holds configuration for drawing grid lines.
type GridConfig struct {
	ShowHorizontal bool
	ShowVertical   bool
	Color          Color
	StrokeWidth    float64
	DashPattern    []float64
}

// DefaultGridConfig returns default grid configuration.
// Grid lines are subtle light gray to appear professional without visual clutter.
func DefaultGridConfig() GridConfig {
	return GridConfig{
		ShowHorizontal: true,
		ShowVertical:   false,
		Color:          MustParseColor(DefaultThemeChartGridHex),
		StrokeWidth:    0.75,
		DashPattern:    nil, // Solid lines for a clean dashboard look
	}
}

// axisLabelBlockHeight returns the vertical space an axis's tick labels occupy
// beyond the axis line plus whatever rotation or wrapping allowance the layout
// pass measured. Bottom-axis labels are top-anchored, and a top-anchored
// label's glyphs reach xLabelGlyphEm below the anchor in the emitted SVG — the
// same budget ComputeCartesianLayout reserves. Measuring one bare line height
// here put a bottom legend inside the labels' descenders once placement
// typography enlarged the fonts in a small grid cell (go-slide-creator-uptnk).
func axisLabelBlockHeight(style *StyleGuide, cfg AxisConfig) float64 {
	lineHeight := style.Typography.SizeSmall
	if cfg.FontSize > 0 {
		lineHeight = cfg.FontSize
	}
	if cfg.Position == AxisPositionBottom {
		return xLabelGlyphEm*lineHeight + cfg.ExtraLabelHeight
	}
	return lineHeight + cfg.ExtraLabelHeight
}

// axisTitleOffset is the distance from the axis line to the TOP of the axis
// title: past the ticks, their labels, and a small gap.
func axisTitleOffset(style *StyleGuide, cfg AxisConfig) float64 {
	return cfg.TickSize + cfg.TickPadding + axisLabelBlockHeight(style, cfg) + style.Spacing.SM
}

// XAxisFooterHeight returns the distance from the bottom of the plot area to
// just below everything the x axis draws — ticks, tick labels, and the axis
// title when there is one.
//
// It is the single measurement shared by Axis.drawTitle and every chart's
// legend placement. Computing the offset independently (the legend with Spacing.SM,
// the title with Spacing.LG) lands the legend ABOVE the title so the two
// overprint on every Cartesian chart carrying an x_label, and ignores the
// axis-title height and rotated/wrapped tick labels (go-slide-creator-jp5d).
func XAxisFooterHeight(style *StyleGuide, cfg AxisConfig) float64 {
	h := axisTitleOffset(style, cfg)
	if cfg.Title != "" {
		// The title is top-anchored too; its glyphs reach xLabelGlyphEm below
		// the anchor, not one line height.
		h += xLabelGlyphEm*style.Typography.SizeBody + style.Spacing.SM
	}
	return h
}
