package semantic

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// Reference line suggestion (go-slide-creator-pe5c2).
//
// A chart_insight can draw a benchmark, target or plan as a dashed line
// (chart.data.annotations, reference_line {value, label}), but an author who
// writes "benchmark EUR 0.78" in an insight never looks for the field: round
// four's agent could not find it, and the number stayed a sentence. When the
// takeaway or an insight names a benchmark-like figure that sits inside the
// chart's own range and the chart draws no reference line, one info finding
// carries the annotation to add. It never blocks and never lowers the score.

// referenceLineMaxPerDeck caps the findings one deck carries.
const referenceLineMaxPerDeck = 2

// referenceWord is a word that names a level the chart's values are read
// against. "plan" counts only with a colon or "of" after it: "plan: $42M".
var referenceWord = regexp.MustCompile(`(?i)\b(?:(benchmark|target|budget|goal|threshold|industry average|peer average|best[- ]in[- ]class)\b|(plan)\s*(?::|\bof\b))`)

// referenceFigure is a number with an optional currency code or symbol.
var referenceFigure = regexp.MustCompile(`(?:[A-Z]{3}\s?|[$€£])?\d[\d,]*(?:\.\d+)?\s?(?:%|[kKmMbB]\b)?`)

// referenceReach is how many characters may separate the word from its figure.
const referenceReach = 28

// A period-specific target cannot safely be extended across the plot.
var namedQuarter = regexp.MustCompile(`(?i)\b(?:q[1-4]|(?:first|second|third|fourth) quarter)\b`)

type referenceLevel struct {
	value float64
	label string
}

// suggestReferenceLines emits SEMANTIC_REFERENCE_LINE_AVAILABLE for chart_insight
// slides whose text names a benchmark the chart does not draw.
func suggestReferenceLines(sources []sourcedSlide, s *semDiags) {
	emitted := 0
	for _, src := range sources {
		if emitted == referenceLineMaxPerDeck {
			return
		}
		level, ok := namedReferenceLevel(src.Slide)
		if !ok {
			continue
		}
		path := jsonPointer(src.SourcePath) + "/chart/data/annotations"
		value := []any{map[string]any{"kind": "reference_line", "value": level.value, "label": level.label}}
		s.info(src.SourcePath, string(diagnostics.CodeSemanticReferenceLineAvailable),
			fmt.Sprintf("this chart_insight names %q in its text but draws no line for it: a dashed reference line at %s lets the reader see the gap; fix.params.value is the annotation to add (or ignore this to keep the figure as text)", level.label, strconv.FormatFloat(level.value, 'f', -1, 64)),
			map[string]any{"kind": string(src.Slide.Kind), "value": level.value, "label": level.label})
		s.out[len(s.out)-1].Fix = &diagnostics.Fix{Kind: "provide_value", Params: map[string]any{
			"path": path, "value": value,
			"hint": "sets chart.data.annotations to one reference_line; the line is drawn dashed across the plot with the label at its end",
		}}
		emitted++
	}
}

// namedReferenceLevel finds the first benchmark-like figure the slide's text
// names that its chart could draw.
func namedReferenceLevel(sl SlideSpec) (referenceLevel, bool) {
	if sl.Kind != KindChartInsight || !slides.ChartTakesAnnotation(sl.Body) || chartHasAnnotations(sl.Body) {
		return referenceLevel{}, false
	}
	lo, hi, values, ok := chartValueRange(sl.Body)
	if !ok {
		return referenceLevel{}, false
	}
	for _, text := range referenceTexts(sl) {
		if namedQuarter.MatchString(text) {
			continue
		}
		for _, lvl := range referenceLevelsIn(text) {
			// Inside the range the chart draws, and not a value it already
			// plots: a figure far outside is another measure.
			if lvl.value >= lo/3 && lvl.value <= hi*3 && !values[lvl.value] {
				return lvl, true
			}
		}
	}
	return referenceLevel{}, false
}

// referenceTexts are the texts a benchmark is named in: insights, the scalar
// insight and the takeaway.
func referenceTexts(sl SlideSpec) []string {
	var texts []string
	if ins, ok := sl.Body["insights"]; ok {
		texts = strings.Split(strings.TrimSpace(leavesOf(ins)), "\n")
	}
	for _, k := range []string{"insight", "takeaway"} {
		if v := sl.String(k); v != "" {
			texts = append(texts, v)
		}
	}
	return texts
}

// referenceLevelsIn lists the figures a text ties to a reference word.
func referenceLevelsIn(text string) []referenceLevel {
	var out []referenceLevel
	for _, w := range referenceWord.FindAllStringSubmatchIndex(text, -1) {
		start, end := w[2], w[3]
		if start < 0 {
			start, end = w[4], w[5]
		}
		word := text[start:end]
		for _, f := range referenceFigure.FindAllStringIndex(text, -1) {
			gap := f[0] - w[1]
			if f[1] <= w[0] {
				gap = w[0] - f[1]
			}
			if gap < 0 || gap > referenceReach {
				continue
			}
			if countedThing(text[f[1]:]) {
				continue // "28 FTE": a count of something, not a value on the chart's scale
			}
			figure := strings.TrimSpace(text[f[0]:f[1]])
			value, ok := referenceValue(figure)
			if !ok {
				continue
			}
			out = append(out, referenceLevel{value: value, label: strings.ToUpper(word[:1]) + strings.ToLower(word[1:]) + " " + figure})
			break
		}
	}
	return out
}

// nonUnitFollowers are the short words that may follow a plotted figure
// ("target 0.78 per share", "goal of 40 by 2027").
var nonUnitFollowers = map[string]bool{
	"per": true, "in": true, "by": true, "of": true, "for": true, "at": true, "to": true,
	"vs": true, "and": true, "or": true, "is": true, "on": true, "from": true, "with": true,
	"the": true, "a": true, "as": true, "while": true, "but": true, "when": true, "if": true,
}

// followerWord is the word opening the text after a figure.
var followerWord = regexp.MustCompile(`^\s*([A-Za-z]{2,})\b`)

// countedThing reports a figure that counts something named right after it
// (28 FTE, 40 people, 12 days): a value in another unit than the chart's
// (go-slide-creator-memk3).
func countedThing(after string) bool {
	m := followerWord.FindStringSubmatch(after)
	return m != nil && !nonUnitFollowers[strings.ToLower(m[1])]
}

// referenceValue is the number in a figure as the chart would plot it: the
// digits as written, whatever the unit around them.
func referenceValue(figure string) (float64, bool) {
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' || r == '.' {
			return r
		}
		return -1
	}, figure)
	v, err := strconv.ParseFloat(digits, 64)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

// The suggested fix replaces the array, so never overwrite authored marks.
func chartHasAnnotations(body map[string]any) bool {
	chart, _ := body["chart"].(map[string]any)
	data, _ := chart["data"].(map[string]any)
	list, _ := data["annotations"].([]any)
	return len(list) > 0
}

// chartValueRange is the lowest and highest positive value the chart plots and
// the set of them.
func chartValueRange(body map[string]any) (lo, hi float64, values map[float64]bool, ok bool) {
	chart, _ := body["chart"].(map[string]any)
	data, _ := chart["data"].(map[string]any)
	series, _ := data["series"].([]any)
	values = map[float64]bool{}
	for _, raw := range series {
		m, _ := raw.(map[string]any)
		vals, _ := m["values"].([]any)
		for _, v := range vals {
			f, isNum := v.(float64)
			if i, isInt := v.(int); isInt {
				f, isNum = float64(i), true
			}
			if !isNum || f <= 0 {
				continue
			}
			if !ok || f < lo {
				lo = f
			}
			if !ok || f > hi {
				hi = f
			}
			values[f], ok = true, true
		}
	}
	return lo, hi, values, ok
}
