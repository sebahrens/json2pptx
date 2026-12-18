package semantic

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Claim model (go-slide-creator-atrj6).
//
// A title that says +18% over a chart whose series rose 12%, or a KPI tile
// saying 42% under a title saying 40%, is a contradiction a reader sees before
// any other. The check is deterministic and narrow: it reads the figures that
// carry a unit (percent, points, multiples, money) out of the slide's claim
// fields, looks for them among the structured values on the same slide (KPI
// tiles, table cells, chart values and the changes a chart's series compute),
// then among the labelled figures of the rest of the deck. It speaks only
// when a figure NAMES something an exhibit also names and the numbers
// disagree beyond rounding; a figure that matches nothing and names nothing is
// left alone (it may come from outside the deck). Years, bare counts and page
// numbers carry no unit and are never claims. Info only: it never blocks, is
// not promoted by strict validation, and the reviewer decides which side is
// wrong. Executive-summary points and bullets are claim sources; bridge
// columns and option-matrix details are evidence (claims_payload.go); a
// highest/lowest/best/worst claim is checked against a single labelled chart
// series (claims_rank.go). Thresholds are not read.

type claimUnit string

const (
	unitPct   claimUnit = "percent"
	unitPP    claimUnit = "points"
	unitMult  claimUnit = "multiple"
	unitMoney claimUnit = "money"
	unitAny   claimUnit = "any" // a bare chart value: unit not stated
)

// claimFigure is one number with a unit, read from text.
type claimFigure struct {
	value            float64
	decimals         int
	unit             claimUnit
	sign             int // +1 / -1 when the text states a direction, else 0
	growth           bool
	planAmount       bool
	differenceAmount bool
	period           string
	window           []string // content-word stems around the number
	text             string   // the figure as written
}

// claimFact is a structured value an exhibit shows or computes.
type claimFact struct {
	claimFigure
	label      []string
	path       string
	derived    bool
	chartPoint bool
	what       string // description for the message
}

type claimSlide struct {
	path   string
	facts  []claimFact
	fields []claimField
	series []string // stems of series names and chart titles
	nSer   int
	charts []claimChart
}

type claimField struct {
	path string
	text string
}

var (
	claimNumRe                  = regexp.MustCompile(`(?i)(€|\$|£|\beur\b|\busd\b|\bgbp\b|\bchf\b)?\s?([+\-−])?(\d[\d,]*(?:\.\d+)?)\s?(%|percentage points?|percent\b|per cent|pp\b|pts\b|[x×]\b|bn\b|billion\b|million\b|m\b|k\b|b\b)?`)
	claimWordRe                 = regexp.MustCompile(`[\p{L}][\p{L}\p{N}'-]*`)
	claimPerRe                  = regexp.MustCompile(`(?i)\b(?:(?:19|20)\d\d|Q[1-4](?:\s?FY?\d\d)?|FY\s?\d{2,4}|H[12])\b`)
	claimPlanBeforeAmount       = regexp.MustCompile(`(?i)\b(?:plan|target|budget)(?:\s+(?:plan|target|budget))?(?:\s+(?:of|at|was|is))?\s*$`)
	claimPlanAfterAmount        = regexp.MustCompile(`(?i)^\s*(?:plan|target|budget)\b`)
	claimDifferenceBeforeAmount = regexp.MustCompile(`(?i)\b(?:exceed|surpass|beat|outperform|miss|trail)\w*\b[^.;!?]{0,80}\bby\s*$`)
	claimCutRe                  = regexp.MustCompile(`[.;:!?,()—–]`)
)

var claimStop = map[string]bool{
	"the": true, "and": true, "for": true, "from": true, "with": true, "than": true, "that": true,
	"this": true, "are": true, "was": true, "were": true, "has": true, "have": true, "had": true,
	"its": true, "our": true, "their": true, "into": true, "over": true, "under": true, "per": true,
	"not": true, "but": true, "about": true, "around": true, "nearly": true, "almost": true,
	"roughly": true, "only": true, "all": true, "eur": true, "usd": true, "gbp": true, "chf": true,
	"year": true, "yearly": true, "annual": true, "each": true, "every": true, "across": true,
	"reach": true, "reached": true, "reaches": true, "percent": true, "points": true, "point": true,
}

var (
	claimUp   = []string{"grow", "grew", "rise", "rose", "risen", "increas", "gain", "climb", "jump", "surg", "expand", "improv", "lift", "accelerat"}
	claimDown = []string{"fall", "fell", "drop", "declin", "decreas", "shrink", "shrank", "reduc", "lose", "lost", "lower", "slip", "contract"}
	claimRate = []string{"cagr", "yoy", "qoq", "mom", "growth", "change", "increase", "decrease", "decline"}
)

func claimHasStem(w string, stems []string) bool {
	for _, s := range stems {
		if strings.HasPrefix(w, s) {
			return true
		}
	}
	return false
}

// claimWords splits a clause into lowercase stems without stop words, and
// reports the direction and rate words it carried.
func claimWords(clause string) (words []string, dir int, growth bool) {
	up, down := false, false
	for _, w := range claimWordRe.FindAllString(strings.ToLower(clause), -1) {
		switch {
		case w == "up" || claimHasStem(w, claimUp):
			up, growth = true, true
			continue
		case w == "down" || w == "cut" || claimHasStem(w, claimDown):
			down, growth = true, true
			continue
		case claimHasStem(w, claimRate):
			growth = true
			continue
		}
		if claimStop[w] || len(w) < 3 {
			continue
		}
		words = append(words, titleWordStem(w))
	}
	switch {
	case up && !down:
		dir = 1
	case down && !up:
		dir = -1
	}
	return words, dir, growth
}

func lastWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = f[len(f)-n:]
	}
	return strings.Join(f, " ")
}

func firstWords(s string, n int) string {
	f := strings.Fields(s)
	if len(f) > n {
		f = f[:n]
	}
	return strings.Join(f, " ")
}

func claimMagnitude(u string) float64 {
	switch strings.ToLower(u) {
	case "bn", "b", "billion", "billions":
		return 1e9
	case "m", "million", "millions":
		return 1e6
	case "k", "thousand", "thousands":
		return 1e3
	}
	return 0
}

func claimGroup(text string, m []int, g int) string {
	if m[2*g] < 0 {
		return ""
	}
	return text[m[2*g]:m[2*g+1]]
}

func isAlnumByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

// rangeAdjacent reports a number written as one end of a range ("5–10%").
func rangeAdjacent(text string, numStart, numEnd int) bool {
	isDash := func(r rune) bool { return r == '-' || r == '–' || r == '−' }
	isDigit := func(r rune) bool { return r >= '0' && r <= '9' }
	before := []rune(strings.TrimRight(text[:numStart], " "))
	if n := len(before); n >= 2 && isDash(before[n-1]) && isDigit(before[n-2]) {
		return true
	}
	after := []rune(strings.TrimLeft(text[numEnd:], "%xX× "))
	return len(after) >= 2 && isDash(after[0]) && isDigit(after[1])
}

// extractFigures reads every figure with a unit out of text.
func extractFigures(text string) []claimFigure {
	var out []claimFigure
	for _, m := range claimNumRe.FindAllStringSubmatchIndex(text, -1) {
		if f, ok := parseFigure(text, m); ok {
			out = append(out, f)
		}
	}
	return out
}

// parseFigure builds the figure of one number match; ok is false when the
// match is part of a word or a range, or carries no unit.
func parseFigure(text string, m []int) (claimFigure, bool) {
	cur, signS, numS, unitS := claimGroup(text, m, 1), claimGroup(text, m, 2), claimGroup(text, m, 3), claimGroup(text, m, 4)
	start, end := m[0], m[1]
	numStart := m[6]
	// Part of a word ("Q3", "FY26") or of a range: not a figure.
	if numStart > 0 && signS == "" && isAlnumByte(text[numStart-1]) {
		return claimFigure{}, false
	}
	if rangeAdjacent(text, numStart, m[7]) {
		return claimFigure{}, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(numS, ",", ""), 64)
	if err != nil {
		return claimFigure{}, false
	}
	f := claimFigure{value: v, text: strings.TrimSpace(text[start:end])}
	if i := strings.Index(numS, "."); i >= 0 {
		f.decimals = len(numS) - i - 1
	}
	switch signS {
	case "+":
		f.sign = 1
	case "-", "−":
		f.sign = -1
	}
	if !f.setUnit(cur, unitS) {
		return claimFigure{}, false
	}
	f.setContext(text, start, end)
	return f, true
}

// setUnit assigns the figure's unit from its currency and unit text; false
// when it has none.
func (f *claimFigure) setUnit(cur, unitS string) bool {
	ul := strings.ToLower(unitS)
	switch {
	case ul == "%" || strings.HasPrefix(ul, "percent") || ul == "per cent":
		f.unit = unitPct
	case ul == "pp" || ul == "pts" || strings.HasPrefix(ul, "percentage"):
		f.unit = unitPP
	case ul == "x" || ul == "×":
		f.unit = unitMult
	case cur != "":
		f.unit = unitMoney
		if mag := claimMagnitude(ul); mag > 0 {
			f.value *= mag
			f.decimals -= int(math.Log10(mag))
		}
	default:
		return false
	}
	return true
}

// setContext fills the figure's word window, growth flag, implied sign and
// period from the words around text[start:end].
func (f *claimFigure) setContext(text string, start, end int) {
	left, right := text[:start], text[end:]
	f.planAmount = claimPlanBeforeAmount.MatchString(left) || claimPlanAfterAmount.MatchString(right)
	f.differenceAmount = claimDifferenceBeforeAmount.MatchString(left)
	if idx := claimCutRe.FindAllStringIndex(left, -1); len(idx) > 0 {
		left = left[idx[len(idx)-1][0]+1:]
	}
	if loc := claimCutRe.FindStringIndex(right); loc != nil {
		right = right[:loc[0]]
	}
	left, right = lastWords(left, 5), firstWords(right, 5)
	lw, ld, lg := claimWords(left)
	rw, rd, rg := claimWords(right)
	f.window = append(lw, rw...)
	f.growth = lg || rg || f.sign != 0
	if f.sign == 0 {
		switch {
		case ld != 0 && (rd == 0 || rd == ld):
			f.sign = ld
		case rd != 0 && ld == 0:
			f.sign = rd
		}
	}
	f.period = periodOf(left + " " + right)
}

func periodOf(text string) string {
	return strings.ToUpper(strings.ReplaceAll(claimPerRe.FindString(text), " ", ""))
}

// halfUlp is half a unit of the last stated digit, in the figure's own unit.
func (f claimFigure) halfUlp() float64 {
	return 0.5 * math.Pow(10, -float64(f.decimals))
}

// claimAgrees reports whether a fact states the figure's number within the
// rounding of the less precise one plus 2% of the larger.
func claimAgrees(c claimFigure, f claimFact) bool {
	if f.chartPoint && !periodCompatible(c.period, f.period, false) {
		return false
	}
	if f.unit != unitAny && f.unit != c.unit {
		return false
	}
	if f.unit == unitAny && c.unit == unitMoney {
		return false
	}
	if c.sign != 0 && f.sign != 0 && c.sign != f.sign {
		return false
	}
	a, b := math.Abs(c.value), math.Abs(f.value)
	tol := math.Max(c.halfUlp(), f.halfUlp()) + 0.02*math.Max(a, b) + 1e-9
	return math.Abs(a-b) <= tol
}

// claimCovered reports whether the claim's window names the fact's label.
func claimCovered(label, window []string) bool {
	if len(label) == 0 || len(label) > 4 {
		return false
	}
	set := map[string]bool{}
	for _, w := range window {
		set[w] = true
	}
	n := 0
	for _, w := range label {
		if set[w] {
			n++
		}
	}
	if len(label) == 1 {
		return n == 1
	}
	return float64(n)/float64(len(label)) >= 0.75
}

func claimJaccard(a, b []string) (float64, int) {
	sa, sb := map[string]bool{}, map[string]bool{}
	for _, w := range a {
		sa[w] = true
	}
	for _, w := range b {
		sb[w] = true
	}
	inter := 0
	for w := range sa {
		if sb[w] {
			inter++
		}
	}
	union := len(sa) + len(sb) - inter
	if union == 0 {
		return 0, 0
	}
	return float64(inter) / float64(union), inter
}

// periodCompatible: two stated periods must be equal; with strict, a period
// stated on one side only does not match either.
func periodCompatible(a, b string, strict bool) bool {
	if a != "" && b != "" {
		return a == b
	}
	return !strict || a == b
}

// claimFieldTexts lists the strings of a slide that state a conclusion.
func claimFieldTexts(kind SlideKind, path string, body map[string]any) []claimField {
	var out []claimField
	if kind == KindExecutiveSummary {
		out = append(out, summaryPointFields(path, body)...)
	}
	for _, k := range []string{"title", "subtitle", "takeaway", "bottom_line", "recommendation", "insight"} {
		if s, ok := body[k].(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, claimField{path + "." + k, s})
		}
	}
	list, _ := body["insights"].([]any)
	for i, it := range list {
		switch v := it.(type) {
		case string:
			out = append(out, claimField{fmt.Sprintf("%s.insights[%d]", path, i), v})
		case map[string]any:
			for _, k := range []string{"text", "insight", "lead"} {
				if s, ok := v[k].(string); ok {
					out = append(out, claimField{fmt.Sprintf("%s.insights[%d].%s", path, i, k), s})
					break
				}
			}
		}
	}
	return out
}

func joinPath(p, k string) string {
	if p == "" {
		return k
	}
	return p + "." + k
}

// collectClaimFacts walks a slide body for the structured figures it shows.
func collectClaimFacts(path string, v any, cs *claimSlide) {
	switch t := v.(type) {
	case []any:
		for i, e := range t {
			collectClaimFacts(fmt.Sprintf("%s[%d]", path, i), e, cs)
		}
	case map[string]any:
		if data, ok := t["data"].(map[string]any); ok {
			if _, ok := data["series"].([]any); ok {
				collectChartFacts(path, t, data, cs)
			}
		}
		collectTileFacts(path, t, cs)
		collectTableFacts(path, t, cs)
		collectBridgeFacts(path, t, cs)
		collectOptionFacts(path, t, cs)
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			collectClaimFacts(joinPath(path, k), t[k], cs)
		}
	}
}

func labelOf(text string) (words []string, growth bool, period string) {
	w, _, g := claimWords(text)
	return w, g, periodOf(text)
}

func scalarText(v any) string {
	switch t := v.(type) {
	case string:
		return t
	case float64, int, int64:
		return fmt.Sprint(t)
	}
	return ""
}

func tileFigure(f claimFigure, growth bool, period string) claimFigure {
	f.growth = f.growth || growth
	if f.period == "" {
		f.period = period
	}
	return f
}

// collectTileFacts reads {value, label[, comparator]} maps (KPI tiles, stats).
func collectTileFacts(path string, m map[string]any, cs *claimSlide) {
	val, ok := m["value"].(string)
	label, ok2 := m["label"].(string)
	if !ok || !ok2 {
		return
	}
	lw, lg, lp := labelOf(label)
	for _, f := range extractFigures(val) {
		cs.facts = append(cs.facts, claimFact{claimFigure: tileFigure(f, lg, lp), label: lw, path: joinPath(path, "value"),
			what: fmt.Sprintf("the %q tile (%s)", strings.TrimSpace(label), f.text)})
	}
	if cmp, ok := m["comparator"].(string); ok {
		cw, cg, cp := labelOf(cmp)
		for _, f := range extractFigures(cmp) {
			cs.facts = append(cs.facts, claimFact{claimFigure: tileFigure(f, cg, cp), label: cw, path: joinPath(path, "comparator"),
				what: fmt.Sprintf("the comparator %q", strings.TrimSpace(cmp))})
		}
	}
}

// collectTableFacts reads tables: the row's first cell and the column header
// name each figure.
func collectTableFacts(path string, m map[string]any, cs *claimSlide) {
	rows, ok := m["rows"].([]any)
	if !ok {
		return
	}
	var headers []string
	if h, ok := m["headers"].([]any); ok {
		for _, c := range h {
			headers = append(headers, scalarText(c))
		}
	}
	for ri, r := range rows {
		cells, ok := r.([]any)
		if !ok || len(cells) < 2 {
			continue
		}
		rowLabel := strings.TrimSpace(scalarText(cells[0]))
		for ci := 1; ci < len(cells); ci++ {
			hdr := ""
			if ci < len(headers) {
				hdr = strings.TrimSpace(headers[ci])
			}
			lw, lg, lp := labelOf(rowLabel + " " + hdr)
			for _, f := range extractFigures(scalarText(cells[ci])) {
				cs.facts = append(cs.facts, claimFact{claimFigure: tileFigure(f, lg, lp), label: lw,
					path: fmt.Sprintf("%s.rows[%d][%d]", path, ri, ci),
					what: fmt.Sprintf("the table cell %q / %q (%s)", rowLabel, hdr, f.text)})
			}
		}
	}
}

// chartScale is the money magnitude a chart's unit or title names ("$M",
// "EUR bn"), or 0 when it names no currency.
func chartScale(c map[string]any) float64 {
	prefix, suffix := chartMoneyAffixes(c)
	if prefix != "" {
		return max(1, claimMagnitude(strings.TrimSpace(suffix)))
	}
	for _, k := range []string{"unit", "title", "heading"} {
		s, _ := c[k].(string)
		ls := strings.ToLower(s)
		if !strings.ContainsAny(ls, "€$£") && !strings.Contains(ls, "eur") && !strings.Contains(ls, "usd") {
			continue
		}
		for _, w := range claimWordRe.FindAllString(ls, -1) {
			if m := claimMagnitude(w); m > 0 {
				return m
			}
		}
		for _, sym := range []string{"$m", "€m", "£m", "m)"} {
			if strings.Contains(ls, sym) {
				return 1e6
			}
		}
		return 1
	}
	return 0
}

// chartMoneyAffixes returns explicitly authored currency notation.
func chartMoneyAffixes(chart map[string]any) (string, string) {
	format, _ := chart["value_format"].(map[string]any)
	prefix, _ := format["prefix"].(string)
	suffix, _ := format["suffix"].(string)
	switch strings.ToUpper(strings.TrimSpace(prefix)) {
	case "$", "€", "£", "USD", "EUR", "GBP", "CHF":
		return prefix, suffix
	}
	return "", ""
}

func chartFloats(v any) []float64 {
	list, _ := v.([]any)
	var out []float64
	for _, e := range list {
		switch t := e.(type) {
		case float64:
			out = append(out, t)
		case int:
			out = append(out, float64(t))
		case int64:
			out = append(out, float64(t))
		default:
			return nil
		}
	}
	return out
}

func decimalsOf(f float64) int {
	s := strconv.FormatFloat(f, 'f', -1, 64)
	if i := strings.Index(s, "."); i >= 0 {
		return len(s) - i - 1
	}
	return 0
}

func sgn(f float64) int {
	switch {
	case f > 0:
		return 1
	case f < 0:
		return -1
	}
	return 0
}

// collectChartFacts adds a chart's displayed values and the changes its
// series compute: the change between any two points, the multiple, and the
// compound annual growth when the categories are years.
func collectChartFacts(path string, chart, data map[string]any, cs *claimSlide) {
	scale := chartScale(chart)
	for _, k := range []string{"title", "heading", "unit"} {
		if s, ok := chart[k].(string); ok {
			w, _, _ := claimWords(s)
			cs.series = append(cs.series, w...)
		}
	}
	years := chartYears(data)
	categories := chartCategories(data)
	prefix, suffix := chartMoneyAffixes(chart)
	list, _ := data["series"].([]any)
	cs.charts = append(cs.charts, claimChart{path: path, chart: chart, data: data})
	for si, e := range list {
		s, ok := e.(map[string]any)
		if !ok {
			continue
		}
		vals := chartFloats(s["values"])
		name, _ := s["name"].(string)
		nw, _, _ := claimWords(name)
		cs.series = append(cs.series, nw...)
		if len(vals) == 0 {
			continue
		}
		cs.nSer++
		what := strings.TrimSpace(name)
		if what == "" {
			what = "the chart series"
		}
		fpath := fmt.Sprintf("%s.data.series[%d].values", path, si)
		add := func(f claimFigure, derived bool, desc string) {
			cs.facts = append(cs.facts, claimFact{claimFigure: f, label: nw, path: fpath, derived: derived, what: desc})
		}
		for i, v := range vals {
			period := ""
			if len(categories) == len(vals) {
				period = periodOf(scalarText(categories[i]))
			}
			desc := what + " series"
			if period != "" {
				desc = what + " for " + period
			}
			fig := claimFigure{value: v, decimals: decimalsOf(v), unit: unitAny, period: period, text: fmt.Sprintf("%g", v)}
			fact := claimFact{claimFigure: fig, label: nw, path: fmt.Sprintf("%s[%d]", fpath, i), chartPoint: true, what: desc}
			cs.facts = append(cs.facts, fact)
			if scale > 0 {
				fact.value *= scale
				fact.decimals -= int(math.Log10(scale))
				fact.unit = unitMoney
				fact.text = prefix + fact.text + suffix
				cs.facts = append(cs.facts, fact)
			}
		}
		addSeriesChangeFacts(vals, scale, what, add)
		addSeriesCAGRFact(vals, years, what, add)
	}
}

// chartYears reads the chart's categories as years; nil unless all are.
func chartYears(data map[string]any) []float64 {
	var years []float64
	cats, ok := data["categories"].([]any)
	if !ok {
		return nil
	}
	for _, c := range cats {
		n, err := strconv.Atoi(strings.TrimSpace(scalarText(c)))
		if err != nil || n < 1900 || n > 2200 {
			return nil
		}
		years = append(years, float64(n))
	}
	return years
}

type claimAdder func(f claimFigure, derived bool, desc string)

// addSeriesValueFacts adds each plotted value, plain and scaled to money.
func addSeriesValueFacts(vals []float64, scale float64, what string, add claimAdder) {
	for _, v := range vals {
		add(claimFigure{value: v, decimals: decimalsOf(v), unit: unitAny}, false, fmt.Sprintf("%s value %g", what, v))
		if scale > 0 {
			add(claimFigure{value: v * scale, decimals: decimalsOf(v) - int(math.Log10(scale)), unit: unitMoney}, false, fmt.Sprintf("%s value %g", what, v))
		}
	}
}

// addSeriesChangeFacts adds the change, multiple and difference between
// every pair of points.
func addSeriesChangeFacts(vals []float64, scale float64, what string, add claimAdder) {
	for i := 0; i < len(vals); i++ {
		for j := i + 1; j < len(vals); j++ {
			if vals[i] != 0 {
				ch := (vals[j] - vals[i]) / math.Abs(vals[i]) * 100
				add(claimFigure{value: ch, decimals: 1, unit: unitPct, sign: sgn(ch), growth: true}, true,
					fmt.Sprintf("%s changes %+.1f%% from %g to %g", what, ch, vals[i], vals[j]))
				add(claimFigure{value: vals[j] / vals[i], decimals: 1, unit: unitMult, growth: true}, true,
					fmt.Sprintf("%s is %.1fx from %g to %g", what, vals[j]/vals[i], vals[i], vals[j]))
			}
			d := vals[j] - vals[i]
			add(claimFigure{value: d, decimals: decimalsOf(d), unit: unitPP, sign: sgn(d), growth: true}, true,
				fmt.Sprintf("%s changes %+g from %g to %g", what, d, vals[i], vals[j]))
			if scale > 0 {
				add(claimFigure{value: d * scale, decimals: decimalsOf(d) - int(math.Log10(scale)), unit: unitMoney, sign: sgn(d), growth: true}, true,
					fmt.Sprintf("%s changes %+g from %g to %g", what, d, vals[i], vals[j]))
			}
		}
	}
}

// addSeriesCAGRFact adds the compound annual growth when the categories are
// years.
func addSeriesCAGRFact(vals, years []float64, what string, add claimAdder) {
	n := len(vals)
	if len(years) != n || n < 3 || vals[0] <= 0 || vals[n-1] <= 0 || years[n-1] <= years[0] {
		return
	}
	cagr := (math.Pow(vals[n-1]/vals[0], 1/(years[n-1]-years[0])) - 1) * 100
	add(claimFigure{value: cagr, decimals: 1, unit: unitPct, sign: sgn(cagr), growth: true}, true,
		fmt.Sprintf("%s compounds at %.1f%% a year", what, cagr))
}

type claimRef struct {
	slide int
	cs    *claimSlide
	field claimField
	fig   claimFigure
}

// maxClaimFindings caps the findings of one deck: past a few, the deck's data
// and prose were written apart and the first ones say so.
const maxClaimFindings = 8

// validateClaims is the deck-wide claim check.
func validateClaims(sources []sourcedSlide, s *semDiags) {
	if s.strict == StrictnessOff {
		return
	}
	slides := make([]*claimSlide, len(sources))
	var claims []claimRef
	for i, src := range sources {
		cs := &claimSlide{path: src.SourcePath}
		collectClaimFacts("", src.Slide.Body, cs)
		cs.fields = claimFieldTexts(src.Slide.Kind, src.SourcePath, src.Slide.Body)
		slides[i] = cs
		for _, f := range cs.fields {
			for _, fig := range extractFigures(f.text) {
				claims = append(claims, claimRef{i, cs, f, fig})
			}
		}
	}
	reported := 0
	seen := map[string]bool{}
	for ci, c := range claims {
		if reported >= maxClaimFindings {
			break
		}
		if seen[c.field.path] {
			continue
		}
		msg, details := claimVerdict(c, ci, claims, slides)
		if msg == "" {
			continue
		}
		seen[c.field.path] = true
		reported++
		details["claim"] = c.fig.text
		details["unit"] = string(c.fig.unit)
		if c.fig.period != "" {
			details["period"] = c.fig.period
		}
		s.info(c.field.path, string(diagnostics.CodeSemanticClaimMismatch), msg, details)
	}
	for _, rf := range rankingFindings(slides) {
		if reported >= maxClaimFindings {
			break
		}
		if seen[rf.path] {
			continue
		}
		seen[rf.path] = true
		reported++
		s.info(rf.path, string(diagnostics.CodeSemanticClaimMismatch), rf.msg, rf.details)
	}
}

func claimVerdict(c claimRef, ci int, claims []claimRef, slides []*claimSlide) (string, map[string]any) {
	// 1. a figure the slide shows or computes that agrees clears the claim.
	for _, f := range c.cs.facts {
		if claimAgrees(c.fig, f) {
			return "", nil
		}
	}
	// 1b. a figure that is the difference or the sum of two of them states a
	// comparison, not a competing value (go-slide-creator-memk3).
	if claimIsDerivedFromFacts(c.fig, c.cs.facts) {
		return "", nil
	}
	// 2. a labelled figure on the slide that the claim names, with another number.
	if msg, d := slideLabelVerdict(c); msg != "" {
		return msg, d
	}
	// 3. a change the claim states about a chart the slide draws.
	if c.fig.growth && c.cs.nSer > 0 && claimNamesChart(c, c.cs) && !claimComparesWithBenchmark(c) {
		if best, ok := nearestDerived(c.fig, c.cs); ok {
			return fmt.Sprintf("the text says %s, but no change in the chart's data comes to it (closest: %s): check the figure against the series", c.fig.text, best.what),
				map[string]any{"scope": "slide", "evidence_path": c.cs.path + "." + best.path, "evidence": best.what, "evidence_value": strconv.FormatFloat(best.value, 'f', -1, 64)}
		}
	}
	// 4. deck-wide: labelled figures elsewhere, then repeated claims.
	elsewhere := deckFacts(c, slides)
	for _, f := range elsewhere {
		if claimAgrees(c.fig, f.claimFact) {
			return "", nil
		}
	}
	if len(elsewhere) > 0 {
		f := elsewhere[0]
		return fmt.Sprintf("the text says %s, but %s on %s shows %s: align the two figures", c.fig.text, f.what, f.cs.path, f.text),
			map[string]any{"scope": "deck", "evidence_path": f.cs.path + "." + f.path, "evidence": f.what, "evidence_value": f.text}
	}
	return repeatedClaimVerdict(c, ci, claims)
}

// slideLabelVerdict finds a labelled figure on the claim's own slide that the
// claim names but states differently.
func slideLabelVerdict(c claimRef) (string, map[string]any) {
	var point *claimFact
	ambiguous := false
	for _, f := range c.cs.facts {
		if f.derived || f.unit == unitAny || f.unit != c.fig.unit || f.growth != c.fig.growth {
			continue
		}
		if !claimCovered(f.label, c.fig.window) || !periodCompatible(c.fig.period, f.period, false) {
			continue
		}
		if !f.chartPoint {
			return labelledFactMismatch(c, f)
		}
		if c.fig.differenceAmount || (c.fig.planAmount && !isPlanFact(f)) {
			continue
		}
		if point != nil {
			ambiguous = true
		}
		point = &f
	}
	if point != nil && !ambiguous {
		return labelledFactMismatch(c, *point)
	}
	return "", nil
}

// claimIsDerivedFromFacts reports whether the figure equals the difference or
// the sum of two figures the slide shows in its unit: "EUR 90k more" beside
// options at EUR 410k and EUR 320k.
func claimIsDerivedFromFacts(c claimFigure, facts []claimFact) bool {
	var same []claimFact
	for _, f := range facts {
		// Only plain positive amounts: a bridge's negative step or a stated
		// fall is a direction, and a sum or difference of signed steps names
		// nothing.
		if !f.derived && f.unit == c.unit && f.unit != unitAny && f.value > 0 && f.sign >= 0 {
			same = append(same, f)
		}
	}
	for i := range same {
		for j := i + 1; j < len(same); j++ {
			a, b := same[i], same[j]
			decimals := max(a.decimals, b.decimals)
			for _, v := range []float64{math.Abs(math.Abs(a.value) - math.Abs(b.value)), math.Abs(a.value) + math.Abs(b.value)} {
				derived := claimFact{claimFigure: claimFigure{value: v, decimals: decimals, unit: c.unit, period: c.period}}
				if claimAgrees(c, derived) {
					return true
				}
			}
		}
	}
	return false
}

func isPlanFact(f claimFact) bool {
	for _, word := range f.label {
		switch word {
		case "plan", "target", "budget":
			return true
		}
	}
	return false
}

func labelledFactMismatch(c claimRef, f claimFact) (string, map[string]any) {
	return fmt.Sprintf("the text says %s, but %s on this slide shows %s: align the two figures", c.fig.text, f.what, f.text),
		map[string]any{"scope": "slide", "evidence_path": c.cs.path + "." + f.path, "evidence": f.what, "evidence_value": f.text}
}

// repeatedClaimVerdict compares the claim with an earlier claim of the same
// kind on another slide.
func repeatedClaimVerdict(c claimRef, ci int, claims []claimRef) (string, map[string]any) {
	for oi, o := range claims {
		if oi >= ci || o.slide == c.slide || o.fig.unit != c.fig.unit || o.fig.growth != c.fig.growth || o.fig.period != c.fig.period {
			continue
		}
		if j, n := claimJaccard(o.fig.window, c.fig.window); n >= 2 && j >= 0.75 && !claimAgrees(c.fig, claimFact{claimFigure: o.fig}) {
			return fmt.Sprintf("the text says %s, but %s reads %s: align the two figures", c.fig.text, o.cs.path, o.fig.text),
				map[string]any{"scope": "deck", "evidence_path": o.field.path, "evidence": o.field.text, "evidence_value": o.fig.text}
		}
	}
	return "", nil
}

type deckFact struct {
	claimFact
	cs *claimSlide
}

// deckFacts lists the labelled tile and table figures of other slides that the
// claim names, in its unit, for the same period.
func deckFacts(c claimRef, slides []*claimSlide) []deckFact {
	if explicitClaimBound(c.field.text, c.fig) {
		return nil
	}
	var out []deckFact
	for i, cs := range slides {
		if i == c.slide {
			continue
		}
		for _, f := range cs.facts {
			if f.derived || f.unit == unitAny || f.unit != c.fig.unit || f.growth != c.fig.growth {
				continue
			}
			if claimCovered(f.label, c.fig.window) && periodCompatible(c.fig.period, f.period, true) {
				out = append(out, deckFact{f, cs})
			}
		}
	}
	return out
}

// claimNamesChart reports whether the claim's sentence is about the slide's
// chart: it shares a content word with a series name or chart title, or the
// slide draws a single series.
func claimNamesChart(c claimRef, cs *claimSlide) bool {
	if cs.nSer == 1 {
		return true
	}
	words, _, _ := claimWords(c.field.text)
	set := map[string]bool{}
	for _, w := range cs.series {
		set[w] = true
	}
	for _, w := range words {
		if len(w) >= 4 && set[w] {
			return true
		}
	}
	return false
}

// nearestDerived is the computed change closest to the claim, for the message.
func nearestDerived(c claimFigure, cs *claimSlide) (claimFact, bool) {
	var best claimFact
	bestD := math.Inf(1)
	found := false
	for _, f := range cs.facts {
		if !f.derived || f.unit != c.unit {
			continue
		}
		if d := math.Abs(math.Abs(f.value) - math.Abs(c.value)); d < bestD {
			best, bestD, found = f, d, true
		}
	}
	return best, found
}
