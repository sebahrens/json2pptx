package svggen

import (
	"fmt"
	"math"
	"strings"
)

// Column-and-line combo chart (go-slide-creator-pe5c2).
//
// A measure and a rate over the same periods (revenue columns, an EBIT line
// or a margin line on the right-hand scale) was a clustered bar chart with
// the line's meaning lost. The combo takes either the combo_chart shape
// ({bars, lines}) or a bar chart's series, a series saying type "line" being
// drawn as the line. Values may be negative: zero is one height on both
// scales, so a line crossing it reads against the columns.

const (
	comboMaxCategories = 12
	comboMaxBars       = 3
	comboMaxLines      = 2
)

// comboRateWords mark a line series as a rate or a margin: with no units
// named, a line called "EBIT margin" or "Growth, %" is read on its own
// right-hand scale and "EBIT" is read in the unit of the columns.
var comboRateWords = []string{"%", "margin", "rate", "ratio", "growth", "share", "yield", "percent", "per cent", "index"}

func comboLooksLikeRate(name string) bool {
	name = strings.ToLower(name)
	for _, w := range comboRateWords {
		if strings.Contains(name, w) {
			return true
		}
	}
	return false
}

// comboSeries is one named series of the combo.
type comboSeries struct {
	name   string
	values []float64
}

// comboSpec is a combo chart's data, read from either shape.
type comboSpec struct {
	cats                 []string
	bars, lines          []comboSeries
	barUnit, lineUnit    string
	secondary            bool
	highlight            string
	labels               bool
	unitsGiven, secGiven bool
}

// comboHasLineSeries reports whether a bar chart's series ask for a line.
func comboHasLineSeries(data map[string]any) bool {
	raw, _ := toAnySlice(data["series"])
	for _, s := range raw {
		if m, ok := s.(map[string]any); ok && comboSeriesIsLine(m) {
			return true
		}
	}
	return false
}

func comboSeriesIsLine(m map[string]any) bool {
	t, _ := m["type"].(string)
	return strings.EqualFold(strings.TrimSpace(t), "line")
}

// parseComboSpec reads and checks a combo chart's data.
func parseComboSpec(data map[string]any) (*comboSpec, error) {
	spec := &comboSpec{labels: true}
	cats, ok := toStringSlice(data["categories"])
	if !ok || len(cats) < 2 || len(cats) > comboMaxCategories {
		return nil, fmt.Errorf("combo_chart needs 2–%d categories", comboMaxCategories)
	}
	spec.cats = cats
	if err := spec.readSeries(data); err != nil {
		return nil, err
	}
	spec.barUnit, _ = data["bar_unit"].(string)
	spec.lineUnit, _ = data["line_unit"].(string)
	spec.unitsGiven = spec.barUnit != "" || spec.lineUnit != ""
	if v, set := data["data_labels"]; set {
		if on, isBool := v.(bool); isBool {
			spec.labels = on
		}
	}
	if err := spec.settleAxes(data); err != nil {
		return nil, err
	}
	if h, set := data["highlight"]; set {
		spec.highlight, _ = h.(string)
		found := false
		for _, s := range spec.bars {
			found = found || s.name == spec.highlight
		}
		if !found {
			return nil, fmt.Errorf("highlight must name a bar series")
		}
	}
	return spec, nil
}

// readSeries fills bars and lines from {bars, lines} or from a typed series
// list, and checks their counts and lengths.
func (s *comboSpec) readSeries(data map[string]any) error {
	var err error
	if _, typed := data["series"]; typed {
		if data["bars"] != nil || data["lines"] != nil {
			return fmt.Errorf("combo_chart takes either series (with type bar or line) or bars and lines, not both")
		}
		raw, _ := toAnySlice(data["series"])
		var barRaw, lineRaw []any
		for _, e := range raw {
			if m, ok := e.(map[string]any); ok && comboSeriesIsLine(m) {
				lineRaw = append(lineRaw, e)
			} else {
				barRaw = append(barRaw, e)
			}
		}
		if s.bars, err = comboReadList(barRaw, "bars", len(s.cats)); err != nil {
			return err
		}
		s.lines, err = comboReadList(lineRaw, "lines", len(s.cats))
		return err
	}
	barRaw, _ := toAnySlice(data["bars"])
	lineRaw, _ := toAnySlice(data["lines"])
	if s.bars, err = comboReadList(barRaw, "bars", len(s.cats)); err != nil {
		return err
	}
	s.lines, err = comboReadList(lineRaw, "lines", len(s.cats))
	return err
}

func comboReadList(raw []any, key string, n int) ([]comboSeries, error) {
	maxN := comboMaxBars
	if key == "lines" {
		maxN = comboMaxLines
	}
	if len(raw) < 1 || len(raw) > maxN {
		return nil, fmt.Errorf("combo_chart %s requires 1–%d series", key, maxN)
	}
	out := make([]comboSeries, len(raw))
	for i, e := range raw {
		m, ok := e.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("series must be an object")
		}
		name, _ := m["name"].(string)
		if name == "" {
			return nil, fmt.Errorf("series name is required")
		}
		vals, ok := toAnySlice(m["values"])
		if !ok || len(vals) != n {
			return nil, fmt.Errorf("series %s needs one value per category", name)
		}
		out[i] = comboSeries{name: name, values: make([]float64, n)}
		for j, v := range vals {
			f, valid := consultingFinite(v)
			if !valid {
				return nil, fmt.Errorf("series %s values must be finite numbers", name)
			}
			out[i].values[j] = f
		}
	}
	return out, nil
}

// settleAxes decides whether the lines have a right-hand scale: as written,
// else when the units differ, else when a line is named like a rate.
func (s *comboSpec) settleAxes(data map[string]any) error {
	v, set := data["secondary_axis"]
	if set {
		on, ok := v.(bool)
		if !ok {
			return fmt.Errorf("secondary_axis must be boolean")
		}
		s.secondary, s.secGiven = on, true
		if !on && s.barUnit != s.lineUnit {
			return fmt.Errorf("different units require secondary_axis:true")
		}
		return nil
	}
	switch {
	case s.barUnit != s.lineUnit:
		s.secondary = true
	case !s.unitsGiven:
		for _, l := range s.lines {
			s.secondary = s.secondary || comboLooksLikeRate(l.name)
		}
	}
	return nil
}

// comboRange is the lowest and highest value of the series, zero included.
func comboRange(groups ...[]comboSeries) (lo, hi float64) {
	for _, g := range groups {
		for _, s := range g {
			for _, v := range s.values {
				lo, hi = math.Min(lo, v), math.Max(hi, v)
			}
		}
	}
	return lo, hi
}

// comboAxis is one value scale: its domain and the tick step.
type comboAxis struct {
	lo, hi, step float64
}

func newComboAxis(lo, hi float64) comboAxis {
	if hi-lo <= 0 {
		hi = lo + 1
	}
	step := tickStep(lo, hi, 4)
	if step <= 0 {
		step = 1
	}
	return comboAxis{lo: math.Floor(lo/step) * step, hi: math.Ceil(hi/step) * step, step: step}
}

// zeroFraction is the share of the axis height below zero.
func (a comboAxis) zeroFraction() float64 { return -a.lo / (a.hi - a.lo) }

// withZeroFraction widens the axis downwards until a share f of its height is
// below zero: two scales with one zero line.
func (a comboAxis) withZeroFraction(f float64) comboAxis {
	if f <= 0 || f >= 1 || a.zeroFraction() >= f {
		return a
	}
	a.lo = -f * a.hi / (1 - f)
	return a
}

func (a comboAxis) ticks() []float64 {
	var out []float64
	for k := math.Ceil(a.lo/a.step - 1e-9); k*a.step <= a.hi+1e-9; k++ {
		out = append(out, k*a.step)
	}
	return out
}

// comboAxes builds the left (bars, and lines when they share it) and right
// scale with the same zero height. right is nil with no right-hand scale.
func comboAxes(spec *comboSpec) (left comboAxis, right *comboAxis) {
	if !spec.secondary {
		lo, hi := comboRange(spec.bars, spec.lines)
		pad := 0.0
		if lo < 0 {
			pad = (hi - lo) * 0.08 // room for the label under the lowest bar
		}
		return newComboAxis(lo-pad, hi), nil
	}
	blo, bhi := comboRange(spec.bars)
	llo, lhi := comboRange(spec.lines)
	if blo < 0 {
		blo -= (bhi - blo) * 0.08
	}
	l, r := newComboAxis(blo, bhi), newComboAxis(llo, lhi)
	f := math.Max(l.zeroFraction(), r.zeroFraction())
	wl, wr := l.withZeroFraction(f), r.withZeroFraction(f)
	// One zero line only while it costs little: widening a scale that has
	// no negative side to meet a line that dives deep would squeeze the
	// columns into the top of the plot, so then the scales stay their own.
	if wl.hi-wl.lo <= comboZeroAlignMaxGrowth*(l.hi-l.lo) && wr.hi-wr.lo <= comboZeroAlignMaxGrowth*(r.hi-r.lo) {
		l, r = wl, wr
	}
	return l, &r
}

// comboZeroAlignMaxGrowth is the most a scale may grow to put its zero at the
// height of the other scale's.
const comboZeroAlignMaxGrowth = 1.5

// comboPlot is the plot rectangle and what draws onto it.
type comboPlot struct {
	b                     *SVGBuilder
	spec                  *comboSpec
	left, right, top, bot float64
	lineH                 float64
	fs                    float64
	xl                    XLabelLayout // category labels: wrapped or rotated, never cut
	placed                []Rect       // labels drawn so far
	lAxis                 comboAxis
	rAxis                 *comboAxis
	barColors, lineColors []Color
}

func (p *comboPlot) y(axis comboAxis, v float64) float64 {
	return p.bot - (v-axis.lo)/(axis.hi-axis.lo)*(p.bot-p.top)
}

// put draws text and records the rectangle it covers.
func (p *comboPlot) put(text string, x, y float64, align TextAlign, weight int, color Color) {
	b := p.b
	b.SetFontSize(p.fs).SetFontWeight(weight).SetTextColor(color)
	w, h := b.MeasureText(text)
	left := x
	switch align {
	case TextAlignCenter:
		left -= w / 2
	case TextAlignRight:
		left -= w
	}
	b.DrawText(text, x, y, align, TextBaselineMiddle)
	r := Rect{X: left, Y: y - h/2, W: w, H: h}
	p.placed = append(p.placed, r)

}

func (p *comboPlot) textWidth(text string, weight int) float64 {
	p.b.SetFontSize(p.fs).SetFontWeight(weight)
	w, _ := p.b.MeasureText(text)
	return w
}

func (p *comboPlot) free(r Rect) bool {
	grown := Rect{X: r.X - 1, Y: r.Y - 1, W: r.W + 2, H: r.H + 2}
	for _, o := range p.placed {
		if grown.Intersects(o) {
			return false
		}
	}
	return r.X >= 0 && r.X+r.W <= p.b.Width() && r.Y >= 0 && r.Y+r.H <= p.b.Height()
}

func comboFormatter(series ...[]comboSeries) *ValueFormatter {
	var vals []float64
	for _, g := range series {
		for _, s := range g {
			vals = append(vals, s.values...)
		}
	}
	return NewValueFormatter(nil, vals, "", true)
}

// drawCombo draws the chart.
func drawCombo(b *SVGBuilder, req *RequestEnvelope) error {
	spec, err := parseComboSpec(req.Data)
	if err != nil {
		return err
	}
	if err := consultingChartTitle(b, req); err != nil {
		return err
	}
	p := &comboPlot{b: b, spec: spec, fs: math.Max(12.0, b.MinFontSize())}
	b.SetFontSize(p.fs).SetFontWeight(400)
	_, p.lineH = b.MeasureText("Mg")
	colors := consultingChartColors(req, b)
	nb := len(spec.bars)
	for i := range spec.bars {
		c := colors[i%len(colors)]
		if spec.highlight != "" && spec.highlight != spec.bars[i].name {
			c = b.style.Palette.TextMuted
		}
		p.barColors = append(p.barColors, c)
	}
	for j := range spec.lines {
		p.lineColors = append(p.lineColors, colors[(nb+j)%len(colors)])
	}
	p.lAxis, p.rAxis = comboAxes(spec)
	if err := p.layout(req); err != nil {
		return err
	}
	p.drawAxes()
	pts := p.linePoints()
	p.drawBars(pts)
	p.drawLines(pts)
	return nil
}

// layout settles the plot rectangle under the title, the legend and the unit
// row, and between the tick labels.
func (p *comboPlot) layout(req *RequestEnvelope) error {
	b := p.b
	pad := 10.0
	top := pad
	if req.Title != "" {
		top = 20 + p.lineH/2 + 8
	}
	top = p.drawLegend(top, pad)
	if p.spec.barUnit != "" || (p.rAxis != nil && p.spec.lineUnit != "") {
		unit := p.spec.barUnit
		p.put(unit, pad, top+p.lineH/2, TextAlignLeft, 400, b.style.Palette.TextMuted)
		if p.rAxis != nil && p.spec.lineUnit != "" {
			p.put(p.spec.lineUnit, b.Width()-pad, top+p.lineH/2, TextAlignRight, 400, b.style.Palette.TextMuted)
		}
		top += p.lineH + 4
	}
	p.top = top + p.lineH + 6 // the label above the highest bar
	p.bot = b.Height() - pad - p.lineH - 8
	lf := comboFormatter(p.spec.bars)
	if !p.spec.secondary {
		lf = comboFormatter(p.spec.bars, p.spec.lines)
	}
	p.left = pad + p.tickWidth(p.lAxis, lf) + 8
	p.right = b.Width() - pad
	if p.rAxis != nil {
		p.right -= p.tickWidth(*p.rAxis, comboFormatter(p.spec.lines)) + 8
	}
	// The category labels keep their full text: they wrap onto lines or tilt
	// when one line per column does not fit, instead of ending in an
	// ellipsis ("201…" for 2014; go-slide-creator-ygrsz).
	p.xl = AdaptXLabels(b, p.spec.cats, p.right-p.left, p.fs, b.Width() < 500)
	CapXLabelBand(b, &p.xl, p.bot-p.top, p.spec.cats)
	p.bot -= p.xl.ExtraBottomMargin
	if p.right-p.left < 160 || p.bot-p.top < 100 {
		return consultingChartError("combo plot is too small")
	}
	return nil
}

// drawCategory writes the name of column i under the plot, wrapped or tilted
// as the label layout settled.
func (p *comboPlot) drawCategory(i int, cx float64) {
	b := p.b
	label := p.spec.cats[i]
	if len(p.xl.DisplayLabels) == len(p.spec.cats) {
		label = p.xl.DisplayLabels[i]
	}
	fs := math.Max(p.xl.FontSize, p.fs)
	if p.xl.Rotation != 0 {
		gap := 4 / math.Sqrt2
		lx, ly := cx-gap, p.bot+4
		b.Push()
		b.SetFontSize(fs).SetFontWeight(400).SetTextColor(b.style.Palette.TextPrimary)
		b.RotateAround(p.xl.Rotation, lx, ly)
		b.DrawText(label, lx, ly, TextAlignRight, TextBaselineTop)
		b.Pop()
		return
	}
	for k, line := range strings.Split(label, "\n") {
		p.put(line, cx, p.bot+8+p.lineH/2+float64(k)*fs*xLabelLineHeight, TextAlignCenter, 400, b.style.Palette.TextPrimary)
	}
}

func (p *comboPlot) tickWidth(a comboAxis, vf *ValueFormatter) float64 {
	w := 0.0
	for _, t := range a.ticks() {
		w = math.Max(w, p.textWidth(a.label(vf, t), 400))
	}
	return w
}

// label formats a tick: as many decimals as the step has, never "-0".
func (a comboAxis) label(vf *ValueFormatter, t float64) string {
	if math.Abs(t) < a.step*1e-6 {
		t = 0
	}
	decimals := 0
	for step := a.step; decimals < 4 && math.Abs(step-math.Round(step)) > 1e-9; decimals++ {
		step *= 10
	}
	return TrueMinus(vf.WithDecimals(decimals).Format(t))
}

// drawLegend draws the series key from y downwards and returns the y below it.
func (p *comboPlot) drawLegend(y, pad float64) float64 {
	b := p.b
	x := pad
	rowH := p.lineH + 4
	cy := y + rowH/2
	item := func(name string, color Color, isLine bool) {
		w := 22 + p.textWidth(name, 400)
		if x+w > b.Width()-pad && x > pad {
			x, cy = pad, cy+rowH
		}
		if isLine {
			b.Push()
			b.SetStrokeColor(color).SetStrokeWidth(2.5).DrawLine(x, cy, x+16, cy)
			b.SetFillColor(color).DrawCircle(x+8, cy, 3.5)
			b.Pop()
		} else {
			b.SetFillColor(color).DrawRect(Rect{X: x, Y: cy - 6, W: 12, H: 12})
		}
		p.put(name, x+20, cy, TextAlignLeft, 400, b.style.Palette.TextPrimary)
		x += w + 18
	}
	for i, s := range p.spec.bars {
		item(s.name, p.barColors[i], false)
	}
	for j, s := range p.spec.lines {
		item(s.name, p.lineColors[j], true)
	}
	return cy + rowH/2 + 4
}

// drawAxes draws the gridlines, the tick labels of both scales and the zero
// line.
func (p *comboPlot) drawAxes() {
	b := p.b
	grid := NeutralInk(b.style.Palette, 0.12)
	lf := comboFormatter(p.spec.bars)
	if !p.spec.secondary {
		lf = comboFormatter(p.spec.bars, p.spec.lines)
	}
	b.Push()
	b.SetStrokeColor(grid).SetStrokeWidth(0.75)
	for _, t := range p.lAxis.ticks() {
		y := p.y(p.lAxis, t)
		b.DrawLine(p.left, y, p.right, y)
	}
	b.Pop()
	for _, t := range p.lAxis.ticks() {
		p.put(p.lAxis.label(lf, t), p.left-8, p.y(p.lAxis, t), TextAlignRight, 400, b.style.Palette.TextMuted)
	}
	if p.rAxis != nil {
		rf := comboFormatter(p.spec.lines)
		for _, t := range p.rAxis.ticks() {
			p.put(p.rAxis.label(rf, t), p.right+8, p.y(*p.rAxis, t), TextAlignLeft, 400, b.style.Palette.TextMuted)
		}
	}
	b.Push()
	b.SetStrokeColor(b.style.Palette.TextPrimary).SetStrokeWidth(0.9)
	zero := p.y(p.lAxis, 0)
	b.DrawLine(p.left, zero, p.right, zero)
	b.Pop()
	if p.rAxis != nil && p.rAxis.lo < 0 && math.Abs(p.y(*p.rAxis, 0)-zero) > 2 {
		// The lines' own zero stands at another height: mark it.
		b.Push()
		b.SetStrokeColor(p.lineColors[0]).SetStrokeWidth(0.9).SetDashes(4, 3)
		b.DrawLine(p.left, p.y(*p.rAxis, 0), p.right, p.y(*p.rAxis, 0))
		b.Pop()
	}
}

func (p *comboPlot) band() float64 { return (p.right - p.left) / float64(len(p.spec.cats)) }

// lineAxis is the scale the lines are read against.
func (p *comboPlot) lineAxis() comboAxis {
	if p.rAxis != nil {
		return *p.rAxis
	}
	return p.lAxis
}

// linePoints are the marker positions of every line.
func (p *comboPlot) linePoints() [][]Point {
	band, axis := p.band(), p.lineAxis()
	out := make([][]Point, len(p.spec.lines))
	for j, s := range p.spec.lines {
		out[j] = make([]Point, len(s.values))
		for i, v := range s.values {
			out[j][i] = Point{X: p.left + (float64(i)+0.5)*band, Y: p.y(axis, v)}
		}
	}
	return out
}

// comboMarkerR is a line marker's radius.
const comboMarkerR = 4.5

// drawBars draws the grouped columns, their value labels and the category
// names under the plot. A label that would sit on a line marker moves inside
// its column.
func (p *comboPlot) drawBars(pts [][]Point) {
	b := p.b
	for _, line := range pts {
		for _, pt := range line {
			p.placed = append(p.placed, Rect{X: pt.X - comboMarkerR, Y: pt.Y - comboMarkerR, W: 2 * comboMarkerR, H: 2 * comboMarkerR})
		}
	}
	band := p.band()
	nb := len(p.spec.bars)
	groupW := band * 0.62
	barW := groupW / float64(nb)
	vf := comboFormatter(p.spec.bars)
	zero := p.y(p.lAxis, 0)
	for i := range p.spec.cats {
		cx := p.left + (float64(i)+0.5)*band
		p.drawCategory(i, cx)
		for j, s := range p.spec.bars {
			x := cx - groupW/2 + float64(j)*barW
			yv := p.y(p.lAxis, s.values[i])
			top, h := math.Min(yv, zero), math.Abs(zero-yv)
			b.SetFillColor(p.barColors[j]).DrawRect(Rect{X: x, Y: top, W: barW - 1, H: math.Max(h, 0.5)})
			if p.spec.labels {
				p.barLabel(vf.WithDecimals(comboDecimals(s.values)).Format(s.values[i]), x+(barW-1)/2, yv, s.values[i] < 0, h, barW-1, p.barColors[j])
			}
		}
	}
}

// comboDecimals is the number of decimals that shows every value of a series
// exactly, up to two.
func comboDecimals(values []float64) int {
	d := 0
	for _, v := range values {
		for ; d < 2 && math.Abs(v*math.Pow(10, float64(d))-math.Round(v*math.Pow(10, float64(d)))) > 1e-9; d++ {
		}
	}
	return d
}

// barLabel prints a column's value at its end, outside it when that place is
// free and inside it (in the background colour) when it is not.
func (p *comboPlot) barLabel(text string, x, yEnd float64, negative bool, barH, barW float64, fill Color) {
	b := p.b
	text = TrueMinus(text)
	w := p.textWidth(text, 600)
	if w > p.band()*0.9 {
		return
	}
	dir := 1.0
	if !negative {
		dir = -1
	}
	// Outside the column end first, then a line or two further out when a
	// line marker or another label holds that place.
	for step := 0.0; step <= 2; step++ {
		outside := yEnd + dir*(4+p.lineH/2+step*p.lineH)
		if r := (Rect{X: x - w/2, Y: outside - p.lineH/2, W: w, H: p.lineH}); p.free(r) && r.Y >= p.top-p.lineH {
			p.put(text, x, outside, TextAlignCenter, 600, b.style.Palette.TextPrimary)
			return
		}
	}
	// Inside only when the whole text sits on the column: a label wider than
	// its column would run half over the bar edge and half over the plot, in
	// a colour that is unreadable on one of the two (go-slide-creator-ygrsz).
	if barH < p.lineH+8 || w > barW-2 {
		return
	}
	inside := yEnd - dir*(4+p.lineH/2)
	if r := (Rect{X: x - w/2, Y: inside - p.lineH/2, W: w, H: p.lineH}); p.free(r) {
		p.put(text, x, inside, TextAlignCenter, 600, readableOn(fill, b.style.Palette))
	}
}

// readableOn is the palette's text colour with the better contrast on fill.
func readableOn(fill Color, p *Palette) Color {
	if fill.ContrastWith(p.TextPrimary) >= fill.ContrastWith(p.Background) {
		return p.TextPrimary
	}
	return p.Background
}

// drawLines draws the lines over the columns with a marker and, where it is
// free, a label on a plate at every point.
func (p *comboPlot) drawLines(pts [][]Point) {
	b := p.b
	for j, line := range pts {
		b.Push()
		b.SetStrokeColor(p.lineColors[j]).SetStrokeWidth(2.5).DrawPolyline(line)
		b.Pop()
		for _, pt := range line {
			b.Push()
			b.SetStrokeColor(b.style.Palette.Background).SetStrokeWidth(1.2)
			b.SetFillColor(p.lineColors[j]).DrawCircle(pt.X, pt.Y, comboMarkerR)
			b.Pop()
		}
	}
	if !p.spec.labels {
		return
	}
	vf := comboFormatter(p.spec.lines)
	for j, s := range p.spec.lines {
		dec := comboDecimals(s.values)
		for i, v := range s.values {
			p.lineLabel(TrueMinus(vf.WithDecimals(dec).Format(v)), pts[j][i].X, pts[j][i].Y)
		}
	}
}

// lineLabel prints a line value above its marker, else below it, else one row
// higher; a label that finds no free place is left out (the axis still reads).
func (p *comboPlot) lineLabel(text string, x, y float64) {
	b := p.b
	w := p.textWidth(text, 700)
	for _, dy := range []float64{-(p.lineH/2 + 8), p.lineH/2 + 8, -(p.lineH*1.5 + 10), p.lineH*1.5 + 10} {
		r := Rect{X: x - w/2, Y: y + dy - p.lineH/2, W: w, H: p.lineH}
		if !p.free(r) || r.Y < p.top-p.lineH || r.Y+r.H > p.bot+2 {
			continue
		}
		bg := b.style.Palette.Background
		bg.A = 0.9
		b.SetFillColor(bg).DrawRect(Rect{X: r.X - 2, Y: r.Y, W: r.W + 4, H: r.H})
		p.put(text, x, y+dy, TextAlignCenter, 700, b.style.Palette.TextPrimary)
		return
	}
}
