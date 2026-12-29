package svggen

import (
	"fmt"
	"math"
	"strings"
)

// =============================================================================
// Pie/Donut Chart
// =============================================================================

// PieChartConfig holds configuration for pie/donut charts.
type PieChartConfig struct {
	ChartConfig

	// InnerRadius creates a donut chart (0 = pie chart).
	InnerRadius float64

	// StartAngle is the starting angle in degrees.
	StartAngle float64

	// PadAngle is padding between slices in degrees.
	PadAngle float64

	// ShowLabels enables slice labels.
	ShowLabels bool

	// LabelPosition determines label placement.
	LabelPosition ArcLabelPosition

	// LabelFormat is the format string for labels.
	LabelFormat string

	// ExplodeOffset is the offset for exploded slices.
	ExplodeOffset float64

	// ExplodedSlices is a list of slice indices to explode.
	ExplodedSlices []int

	// NameInLabel writes "Name NN%" outside labels; the dispatcher turns the
	// legend off with it (direct labelling, go-slide-creator-ihlsr).
	NameInLabel bool
}

// DefaultPieChartConfig returns default pie chart configuration.
// Pie charts use smaller, uniform margins because they have no axes.
func DefaultPieChartConfig(width, height float64) PieChartConfig {
	config := DefaultChartConfig(width, height)
	// Override axis-heavy margins with smaller uniform margins for pie/donut.
	// Pie charts need only minimal padding around the circular plot area.
	margin := math.Min(config.MarginTop, config.MarginRight)
	config.MarginTop = margin
	config.MarginRight = margin
	config.MarginBottom = margin
	config.MarginLeft = margin
	return PieChartConfig{
		ChartConfig:   config,
		InnerRadius:   0,
		StartAngle:    -90,
		PadAngle:      1,
		ShowLabels:    true,
		LabelPosition: ArcLabelOutside,
		LabelFormat:   "%.0f%%",
		ExplodeOffset: 10,
	}
}

// DefaultDonutChartConfig returns default donut chart configuration.
func DefaultDonutChartConfig(width, height float64) PieChartConfig {
	config := DefaultPieChartConfig(width, height)
	// Set inner radius to create donut effect
	// Will be calculated based on actual radius when drawn
	config.InnerRadius = -1 // -1 means "auto" (50% of outer radius)
	return config
}

// PieChart renders pie and donut charts.
type PieChart struct {
	builder *SVGBuilder
	config  PieChartConfig
	// compactLegend steps the key under the pie down to the body size with
	// tighter gaps, when that is what keeps every entry on the canvas.
	compactLegend bool
}

// NewPieChart creates a new pie chart renderer.
func NewPieChart(builder *SVGBuilder, config PieChartConfig) *PieChart {
	return &PieChart{
		builder: builder,
		config:  config,
	}
}

// Draw renders the pie chart.
func (pc *PieChart) Draw(data ChartData) error {
	if len(data.Series) == 0 || len(data.Series[0].Values) == 0 {
		return fmt.Errorf("pie chart requires values")
	}

	b := pc.builder
	style := b.StyleGuide()

	// Get values and labels from first series
	values := data.Series[0].Values
	labels := data.Categories
	if len(labels) == 0 && len(data.Series[0].Labels) > 0 {
		labels = data.Series[0].Labels
	}

	// Negative slices have no area in a part-to-whole chart. Counting them
	// shrank the total, so the remaining arcs overlapped and their labels
	// summed past 100% (go-slide-creator-s1uvj.30). Exclude them — together
	// with their labels, colors and explode flags — before anything is
	// totalled, measured or drawn, and report what was dropped.
	colors := resolveColors(pc.config.Colors, style, len(values))
	if data.HighlightSet {
		palette := emphasisPalette(style.Palette, pc.config.Colors)
		colors = pieHighlightColors(palette, palette.EmphasisOr(colors[0]), len(values), data.Highlight)
	}
	values, labels, colors, exploded := pc.excludeNegativeSlices(values, labels, colors)

	// Detect zero-sum condition: all values zero or all negative.
	total := 0.0
	for _, v := range values {
		total += v
	}
	if total <= 0 {
		b.AddFinding(Finding{
			Field:    "data.series[0].values",
			Code:     FindingZeroSumPie,
			Message:  "pie chart has zero or negative total — chart will render blank",
			Severity: "warning",
			Fix: &FixSuggestion{
				Kind:   FixKindReplaceValue,
				Params: map[string]any{"total": total, "count": len(values)},
			},
		})
	}
	labelConfig := pc.sliceLabelConfig(values, total)

	// Calculate layout
	plotArea := pc.config.PlotArea()

	// Adjust for title
	headerHeight := 0.0
	headerHeight = chartHeaderHeight(style, pc.config.Width, pc.config.ShowTitle, data.Title, data.Subtitle)

	// Adjust for footnote
	footerHeight := 0.0
	if data.Footnote != "" {
		footerHeight = FootnoteReservedHeight(style)
	}

	plotArea.Y += headerHeight
	plotArea.H -= headerHeight + footerHeight

	// Direct "Name NN%" labels need their width beside the pie. Where the
	// frame cannot give it without shrinking the pie under
	// pieDirectLabelMinRadiusFrac — long names in a half-width zone — the
	// labels were drawn across the slices; the names go to the legend and the
	// slices keep their values (go-slide-creator-phenw).
	if pc.directLabelsOverflow(plotArea, values, labels, labelConfig, total) {
		nameInLabel, showLegend := pc.config.NameInLabel, pc.config.ShowLegend
		defer func() { pc.config.NameInLabel, pc.config.ShowLegend = nameInLabel, showLegend }()
		pc.config.NameInLabel, pc.config.ShowLegend = false, true
	}

	// Determine legend placement: landscape layouts use a right-side legend
	// to let the pie use the full vertical space, while portrait/square
	// layouts keep the traditional bottom legend.
	landscapeLegend := pc.config.ShowLegend && plotArea.W > plotArea.H*1.1
	// The side column is 30% of the width, wider (up to pieSideLegendMaxFrac)
	// when the widest name needs it and the pie keeps its height. Where even
	// that cannot hold the name the legend goes under the pie, where its rows
	// have the whole width, instead of cutting the names.
	sideFrac := pieSideLegendFrac
	if landscapeLegend {
		if sideFrac = pc.sideLegendFrac(values, labels, plotArea); sideFrac == 0 {
			landscapeLegend = false
		}
	}

	// Variables for pie area and legend area
	var pieArea Rect
	var legendBounds Rect
	var legendHeight float64

	if landscapeLegend {
		pieArea, legendBounds = pc.landscapeLegendLayout(values, labels, plotArea, sideFrac)
	} else {
		// Portrait/square mode: legend at the BOTTOM (existing behavior).
		legendHeight = 0.0
		if pc.config.ShowLegend {
			legendHeight = pc.bottomLegendHeight(values, labels, plotArea)
		}

		pieArea = Rect{
			X: plotArea.X,
			Y: plotArea.Y,
			W: plotArea.W,
			H: plotArea.H - legendHeight,
		}
	}

	// Calculate center and radius from the pie area
	centerX := pieArea.X + pieArea.W/2
	centerY := pieArea.Y + pieArea.H/2
	halfSize := math.Min(pieArea.W, pieArea.H) / 2
	if halfSize <= 0 {
		b.AddFinding(Finding{Code: FindingPlotAreaCollapsed, Severity: "warning", Message: "Pie plot area collapsed after reserving labels and legend; increase output dimensions."})
		return nil
	}
	radiusScale, labelReachX := pc.outsideLabelRadiusScale(values, labels, labelConfig, pieArea, halfSize)
	radius := halfSize * radiusScale

	// In landscape mode the pie circle may be much narrower than pieArea.W
	// (height is the constraining dimension). Re-center the pie+legend group
	// within the full plotArea width to eliminate dead space on the right.
	if landscapeLegend {
		// Visual width of the pie with its side labels.
		actualPieW := math.Min(pieArea.W, math.Max(2*halfSize, 2*(radius+labelReachX)))
		gap := style.Spacing.MD
		groupW := actualPieW + gap + legendBounds.W
		if groupW < plotArea.W {
			groupX := plotArea.X + (plotArea.W-groupW)/2
			centerX = groupX + actualPieW/2
			legendBounds.X = groupX + actualPieW + gap
		}
	}

	innerRadius := pc.config.InnerRadius
	if innerRadius < 0 {
		// Auto: 50% of outer radius for donut
		innerRadius = radius * 0.5
	}

	// Draw arcs
	arcConfig := DefaultArcSeriesConfig(centerX, centerY, radius)
	arcConfig.InnerRadius = innerRadius
	arcConfig.StartAngle = pc.config.StartAngle
	arcConfig.PadAngle = pc.config.PadAngle
	arcConfig.ShowLabels = pc.config.ShowLabels
	arcConfig.LabelPosition = pc.config.LabelPosition
	arcConfig.LabelFormat = pc.config.LabelFormat
	arcConfig.ValueFmt = labelConfig.ValueFmt
	arcConfig.LabelValuesAreRaw = labelConfig.LabelValuesAreRaw
	arcConfig.ExplodeOffset = pc.config.ExplodeOffset
	arcConfig.ExplodedSlices = exploded
	arcConfig.Colors = colors
	arcConfig.NameInLabel = pc.config.NameInLabel

	arcs := NewArcSeries(b, arcConfig)

	slices := make([]ArcSlice, len(values))
	for i, v := range values {
		slices[i] = ArcSlice{
			Value: v,
		}
		if i < len(labels) {
			slices[i].Label = labels[i]
		}
	}
	arcs.Draw(slices)

	// Draw the exhibit heading: left-aligned over the whole canvas, on its own
	// band above the pie and a right-hand legend (go-slide-creator-9nk6a).
	drawChartHeader(b, pc.config.Width, pc.config.ShowTitle, data.Title, data.Subtitle)

	// Draw legend
	if pc.config.ShowLegend {
		if landscapeLegend {
			pc.drawLegendInBounds(values, labels, colors, legendBounds, true)
		} else {
			pc.drawLegend(values, labels, colors, pieArea, legendHeight)
		}
	}

	// Draw footnote
	if data.Footnote != "" {
		footnoteConfig := DefaultFootnoteConfig()
		footnoteConfig.Text = data.Footnote
		footnote := NewFootnote(b, footnoteConfig)
		footnote.Draw(Rect{
			X: 0,
			Y: pc.config.Height - footerHeight,
			W: pc.config.Width,
			H: footerHeight,
		})
	}

	return nil
}

// bottomLegendHeight is the height the bottom legend takes under the pie,
// capped so a long legend does not crowd the pie out.
func (pc *PieChart) bottomLegendHeight(values []float64, labels []string, plotArea Rect) float64 {
	pc.compactLegend = false
	legendHeight := pc.measureLegendHeight(values, labels, plotArea.W)
	// Dynamic cap: allow more legend space when there are many items.
	// The cap prevents the legend from consuming too much vertical space,
	// but must never clip items — a truncated legend is worse than a
	// slightly smaller pie.
	numItems := len(values)
	capFraction := 0.25
	if numItems >= 8 {
		capFraction = 0.40
	} else if numItems >= 6 {
		capFraction = 0.35
	} else if numItems >= 4 {
		capFraction = 0.30
	}
	maxLegend := plotArea.H * capFraction
	if legendHeight <= maxLegend {
		return legendHeight
	}
	// Past the cap the key first steps down to the compact size (more
	// entries to a row), and only then takes more of the pane: an entry
	// dropped behind a "+N more" row names a slice nobody can identify
	// (go-slide-creator-ygrsz). The legend may take up to 60% of the pane.
	const absoluteShare = 0.60
	if legendHeight > plotArea.H*absoluteShare {
		pc.compactLegend = true
		legendHeight = pc.measureLegendHeight(values, labels, plotArea.W)
	}
	return math.Min(legendHeight, plotArea.H*pieLegendMaxShare)
}

// pieLegendMaxShare is the most of its pane a pie's bottom legend may take;
// a key that needs more than this drops its last entries and files
// chart.legend_overflow_dropped.
const pieLegendMaxShare = 0.75

// bottomLegendConfig is the key's configuration under the pie.
func (pc *PieChart) bottomLegendConfig() LegendConfig {
	style := pc.builder.StyleGuide()
	config := PresentationPieLegendConfig(style)
	if pc.compactLegend {
		config.Style = &TextStyle{FontSize: math.Max(style.Typography.SizeSmall, pc.builder.MinFontSize()), FontWeight: style.Typography.WeightNormal, Color: &style.Palette.TextPrimary}
		config.MarkerSize, config.MarkerLabelGap, config.ItemGap, config.RowGap, config.Padding = 10, 4, 12, 2, 2
	}
	return config
}

// outsideLabelRadiusScale sizes the radius so the longest outside label fits
// beside the pie, and returns how far the labels reach sideways.
func (pc *PieChart) outsideLabelRadiusScale(values []float64, labels []string, labelConfig ArcSeriesConfig, pieArea Rect, halfSize float64) (radiusScale, labelReachX float64) {
	b := pc.builder
	style := b.StyleGuide()
	radiusScale = 0.9
	// labelReachX is how far past the arc the outside labels reach sideways;
	// the landscape group centring below keeps them clear of the legend.
	labelReachX = 0.0
	if pc.config.LabelPosition == ArcLabelOutside && pc.config.ShowLabels {
		// Dynamically size the radius so the longest outside label fits.
		// Label extends: outerRadius + spacing.MD (gap) + spacing.XS (pad) + labelWidth
		// This must fit within halfSize.
		total := 0.0
		for _, v := range values {
			total += v
		}
		maxLabelW := 0.0
		if total > 0 {
			b.Push()
			b.SetFontSize(style.Typography.SizeBody)
			b.SetFontWeight(style.Typography.WeightNormal)
			// With a legend, outside labels print the value only — budgeting
			// for "name value" there pinned the radius to its 65% floor
			// (go-slide-creator-iry0p). Direct labels carry the name too.
			for i, v := range values {
				text := labelConfig.formatSliceValue(v, total)
				if pc.config.NameInLabel && i < len(labels) && labels[i] != "" {
					text = labels[i] + "  " + text
				}
				w, _ := b.MeasureText(text)
				if w > maxLabelW {
					maxLabelW = w
				}
			}
			b.Pop()
		}
		// Same safety margin drawLabel clamps with: LibreOffice renders SVG
		// text wider than the Go canvas measures it.
		maxLabelW *= 1.4
		labelGap := style.Spacing.MD + style.Spacing.XS // gap from arc + alignment pad
		// A label beside the pie needs its width; one above or below it only
		// its line height. Budgeting the width on every side left a wide
		// frame's pie at ~60% of the height it could use (go-slide-creator-iry0p).
		labelReachX = labelGap + maxLabelW
		neededH := labelGap + style.Typography.SizeBody*1.2
		maxRadius := math.Min(pieArea.W/2-labelReachX, pieArea.H/2-neededH)
		maxRadius = math.Min(maxRadius, halfSize*radiusScale)
		// Floor at 65% of halfSize so the chart never becomes too tiny
		minRadius := halfSize * 0.65
		if maxRadius < minRadius {
			maxRadius = minRadius
		}
		radiusScale = maxRadius / halfSize
	}
	return radiusScale, labelReachX
}

// sliceLabelConfig is the label formatting the slices are drawn and measured with.
func (pc *PieChart) sliceLabelConfig(values []float64, total float64) ArcSeriesConfig {
	labelConfig := ArcSeriesConfig{LabelFormat: pc.config.LabelFormat}
	if spec := pc.config.ValueFormatSpec; !spec.IsZero() {
		labelValues := values
		labelConfig.LabelValuesAreRaw = !strings.EqualFold(strings.TrimSpace(spec.Style), "percent")
		if !labelConfig.LabelValuesAreRaw && total > 0 {
			labelValues = make([]float64, len(values))
			for i, value := range values {
				labelValues[i] = value / total
			}
		}
		labelConfig.ValueFmt = NewValueFormatter(spec, labelValues, "", false)
	}
	return labelConfig
}

// sideLegendHeight is the height the right-hand legend column needs for every
// entry at one entry per row.
func (pc *PieChart) sideLegendHeight(values []float64, labels []string, plotArea Rect, frac float64) float64 {
	b := pc.builder
	style := b.StyleGuide()
	legendConfig := PresentationPieLegendConfig(style)
	legendConfig.Layout = LegendLayoutVertical
	legend := NewLegend(b, legendConfig)
	legend.SetItems(pieLegendItems(values, labels, resolveColors(pc.config.Colors, style, len(values))))
	return legend.Height(plotArea.W * frac)
}

// landscapeLegendLayout splits plotArea into the pie area and a right-hand
// legend column.
func (pc *PieChart) landscapeLegendLayout(values []float64, labels []string, plotArea Rect, frac float64) (pieArea, legendBounds Rect) {
	b := pc.builder
	style := b.StyleGuide()
	// Landscape mode: legend on the RIGHT side (30% of the width, or the
	// share its widest name needs). The pie gets the rest and the full height.
	legendW := plotArea.W * frac
	pieW := plotArea.W - legendW - style.Spacing.MD // gap between pie and legend

	pieArea = Rect{
		X: plotArea.X,
		Y: plotArea.Y,
		W: pieW,
		H: plotArea.H,
	}

	// Measure legend height for vertical layout within the right column
	legendConfig := PresentationPieLegendConfig(style)
	legendConfig.Layout = LegendLayoutVertical
	legendConfig.HorizontalAlign = "left"
	legend := NewLegend(b, legendConfig)
	legend.SetItems(pieLegendItems(values, labels, resolveColors(pc.config.Colors, style, len(values))))
	measuredLegendH := legend.Height(legendW)

	// Centre the legend in the plot area, but never above it: the plot
	// area already excludes the title band, and a legend taller than the
	// plot area made (plotArea.H-measuredLegendH)/2 negative, lifting the
	// first rows into the title. On a large-font template the chart title
	// was drawn straight across them (go-slide-creator-p142).
	legendBounds = Rect{
		X: plotArea.X + pieW + style.Spacing.MD,
		Y: plotArea.Y + math.Max(0, (plotArea.H-measuredLegendH)/2),
		W: legendW,
		H: math.Min(measuredLegendH, plotArea.H),
	}
	return pieArea, legendBounds
}

// directLabelsOverflow reports whether direct "Name NN%" labels are asked for
// but do not fit beside the pie.
func (pc *PieChart) directLabelsOverflow(plotArea Rect, values []float64, labels []string, labelConfig ArcSeriesConfig, total float64) bool {
	return pc.config.NameInLabel && pc.config.ShowLabels && pc.config.LabelPosition == ArcLabelOutside &&
		!pc.directLabelsFit(plotArea, values, labels, labelConfig, total)
}

// pieSideLegendFrac is the share of the plot width a pie's side legend takes;
// pieSideLegendMaxFrac is the most it may widen to for a long name, and
// pieSideLegendMinPieFrac the least pie width, as a share of the plot height,
// that widening leaves. A short wide pane (a half-slide chart region) kept its
// legend under the pie otherwise, and the pie shrank to a third of the pane
// (go-slide-creator-pe5c2).
const (
	pieSideLegendFrac       = 0.30
	pieSideLegendMaxFrac    = 0.46
	pieSideLegendMinPieFrac = 0.85
)

// sideLegendFrac is the share of the plot width the side legend takes, or 0
// when the legend has to go under the pie: when its widest name does not fit
// beside a pie of useful size, or when its column of one name per row is taller
// than the pane, which would drop the last entries behind a "+N more" row. Under
// the pie the key flows across the whole width in as many rows as it needs, so
// every slice keeps its name (go-slide-creator-ygrsz).
func (pc *PieChart) sideLegendFrac(values []float64, labels []string, plotArea Rect) float64 {
	frac := pc.sideLegendWidthFrac(labels, plotArea)
	if frac == 0 || pc.sideLegendHeight(values, labels, plotArea, frac) > plotArea.H {
		return 0
	}
	return frac
}

// sideLegendWidthFrac is sideLegendFrac by width alone.
func (pc *PieChart) sideLegendWidthFrac(labels []string, plotArea Rect) float64 {
	widest := pc.widestLegendItem(labels)
	if widest <= plotArea.W*pieSideLegendFrac {
		return pieSideLegendFrac
	}
	frac := widest / plotArea.W
	if frac > pieSideLegendMaxFrac || plotArea.W*(1-frac) < plotArea.H*pieSideLegendMinPieFrac {
		return 0
	}
	return frac
}

// widestLegendItem is the width of the widest legend row: marker, gap, name.
func (pc *PieChart) widestLegendItem(labels []string) float64 {
	b := pc.builder
	cfg := PresentationPieLegendConfig(b.StyleGuide())
	b.Push()
	defer b.Pop()
	if cfg.Style != nil {
		b.SetFontSize(cfg.Style.FontSize)
		b.SetFontWeight(cfg.Style.FontWeight)
	}
	widest := 0.0
	for _, l := range labels {
		w, _ := b.MeasureText(l)
		widest = math.Max(widest, w)
	}
	// The slide's renderer may set the names a little wider than measured.
	return cfg.MarkerSize + cfg.MarkerLabelGap + widest*1.1 + 2*cfg.Padding
}

// pieDirectLabelMinRadiusFrac is the smallest pie radius, as a share of half
// the frame's shorter side, that direct name labels may squeeze the pie to
// before the names move to a legend.
const pieDirectLabelMinRadiusFrac = 0.6

// directLabelsFit reports whether the widest direct label ("Name NN%") fits
// beside a pie of at least pieDirectLabelMinRadiusFrac in this frame. It
// measures the way the radius budget in Draw does, safety margin included.
func (pc *PieChart) directLabelsFit(plotArea Rect, values []float64, labels []string, labelConfig ArcSeriesConfig, total float64) bool {
	if total <= 0 || plotArea.W <= 0 || plotArea.H <= 0 {
		return true
	}
	b := pc.builder
	style := b.StyleGuide()
	b.Push()
	b.SetFontSize(style.Typography.SizeBody)
	b.SetFontWeight(style.Typography.WeightNormal)
	maxLabelW := 0.0
	for i, v := range values {
		text := labelConfig.formatSliceValue(v, total)
		if i < len(labels) && labels[i] != "" {
			text = labels[i] + "  " + text
		}
		w, _ := b.MeasureText(text)
		maxLabelW = math.Max(maxLabelW, w)
	}
	b.Pop()
	reach := style.Spacing.MD + style.Spacing.XS + maxLabelW*1.4
	halfSize := math.Min(plotArea.W, plotArea.H) / 2
	return plotArea.W/2-reach >= halfSize*pieDirectLabelMinRadiusFrac
}

// excludeNegativeSlices drops negative slice values, keeping labels, colors
// and ExplodedSlices indices aligned with the surviving slices, and emits
// FindingNegativePieSlice naming what was dropped. Zero-valued slices are
// kept: they are handled (and reported, when every slice is zero) by the
// zero-sum path.
func (pc *PieChart) excludeNegativeSlices(values []float64, labels []string, colors []Color) ([]float64, []string, []Color, []int) {
	newIndex := make(map[int]int, len(values))
	var (
		keptValues []float64
		keptLabels []string
		keptColors []Color
		dropped    []string
		droppedIdx []int
	)
	for i, v := range values {
		label := fmt.Sprintf("Slice %d", i+1)
		if i < len(labels) && labels[i] != "" {
			label = labels[i]
		}
		if v < 0 {
			dropped = append(dropped, label)
			droppedIdx = append(droppedIdx, i)
			continue
		}
		newIndex[i] = len(keptValues)
		keptValues = append(keptValues, v)
		keptLabels = append(keptLabels, label)
		if len(colors) > 0 {
			keptColors = append(keptColors, colors[i%len(colors)])
		}
	}
	if len(dropped) == 0 {
		return values, labels, colors, pc.config.ExplodedSlices
	}

	pc.builder.AddFinding(Finding{
		Field: "data.series[0].values",
		Code:  FindingNegativePieSlice,
		Message: fmt.Sprintf("pie chart has %d negative slice value(s) (%s) — excluded, "+
			"because a part-to-whole chart cannot show a negative share; use a bar or waterfall chart for signed values",
			len(dropped), strings.Join(dropped, ", ")),
		Severity: "warning",
		Fix: &FixSuggestion{
			Kind:   FixKindReplaceValue,
			Params: map[string]any{"negative_count": len(dropped), "labels": dropped, "indices": droppedIdx},
		},
	})

	var exploded []int
	for _, idx := range pc.config.ExplodedSlices {
		if n, ok := newIndex[idx]; ok {
			exploded = append(exploded, n)
		}
	}
	if len(keptColors) == 0 {
		keptColors = colors
	}
	return keptValues, keptLabels, keptColors, exploded
}

// pieLegendItems builds LegendItem slice from values/labels/colors.
func pieLegendItems(values []float64, labels []string, colors []Color) []LegendItem {
	items := make([]LegendItem, len(values))
	for i := range values {
		label := ""
		if i < len(labels) {
			label = labels[i]
		} else {
			label = fmt.Sprintf("Slice %d", i+1)
		}
		items[i] = LegendItem{
			Label: label,
			Color: colors[i%len(colors)],
		}
	}
	return items
}

// measureLegendHeight measures the height needed by the pie chart legend.
func (pc *PieChart) measureLegendHeight(values []float64, labels []string, availableWidth float64) float64 {
	b := pc.builder
	style := b.StyleGuide()

	legend := NewLegend(b, pc.bottomLegendConfig())
	legend.SetItems(pieLegendItems(values, labels, resolveColors(pc.config.Colors, style, len(values))))

	return legend.Height(availableWidth) + style.Spacing.MD
}

// drawLegend draws the chart legend below the pie area (bottom placement).
func (pc *PieChart) drawLegend(values []float64, labels []string, colors []Color, plotArea Rect, legendHeight float64) {
	b := pc.builder
	style := b.StyleGuide()

	legend := NewLegend(b, pc.bottomLegendConfig())
	legend.SetItems(pieLegendItems(values, labels, colors))

	// Add small gap between chart and legend for visual clarity
	legendBounds := Rect{
		X: plotArea.X,
		Y: plotArea.Y + plotArea.H + style.Spacing.MD,
		W: plotArea.W,
		H: legendHeight,
	}
	legend.Draw(legendBounds)
}

// drawLegendInBounds draws the chart legend within pre-calculated bounds.
// When vertical is true, uses a vertical layout suitable for right-side placement.
func (pc *PieChart) drawLegendInBounds(values []float64, labels []string, colors []Color, bounds Rect, vertical bool) {
	b := pc.builder
	style := b.StyleGuide()

	legendConfig := PresentationPieLegendConfig(style)
	if vertical {
		legendConfig.Layout = LegendLayoutVertical
		legendConfig.HorizontalAlign = "left"
		legendConfig.VerticalAlign = "middle"
	}

	legend := NewLegend(b, legendConfig)
	legend.SetItems(pieLegendItems(values, labels, colors))
	legend.Draw(bounds)
}
