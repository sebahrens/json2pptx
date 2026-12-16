package semantic

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Ranking claims (go-slide-creator-atrj6): "Site C has the highest cost", "A
// and B are the worst". The check reads one labelled series of one chart on the
// slide and nothing else: the categories a sentence names must be the extremes
// of that series, with ties allowed. "Best" and "worst" depend on whether more
// is better, which the engine never guesses: it reads it from a small word list
// in the series or chart name and stays silent when the name settles neither
// way. A slide with several series or charts, or a sentence about growth over a
// chart of levels, has no single basis and is left alone.

type claimChart struct {
	path  string
	chart map[string]any
	data  map[string]any
}

type rankFinding struct {
	path    string
	msg     string
	details map[string]any
}

var (
	rankSentenceRe   = regexp.MustCompile(`[.;!?]+`)
	rankWordRe       = regexp.MustCompile(`(?i)\b(highest|largest|biggest|greatest|lowest|smallest|best|worst)\b`)
	rankLowerBetter  = []string{"cost", "churn", "defect", "error", "risk", "latenc", "delay", "waste", "loss", "emission", "spend", "expens", "price", "incident", "complaint", "duration", "downtime"}
	rankHigherBetter = []string{"revenue", "sales", "margin", "profit", "score", "nps", "retention", "satisf", "yield", "uptime", "coverage", "adoption", "quality", "efficien", "throughput", "conversion"}
)

type rankSeries struct {
	cats   [][]string // content-word stems of each category
	names  []string
	values []float64
	index  int
	basis  string // lowercase series name and chart title text
}

// chartRankSeries reads the single series of a chart; false unless the chart
// has categories, one labelled series and as many values as categories.
func chartRankSeries(c claimChart) (rankSeries, bool) {
	var rs rankSeries
	cats, _ := c.data["categories"].([]any)
	list, _ := c.data["series"].([]any)
	if len(cats) < 2 || len(list) != 1 {
		return rs, false
	}
	s, _ := list[0].(map[string]any)
	rs.values = chartFloats(s["values"])
	if len(rs.values) != len(cats) {
		return rs, false
	}
	name, _ := s["name"].(string)
	basis := []string{name}
	for _, k := range []string{"title", "heading", "unit"} {
		if t, ok := c.chart[k].(string); ok {
			basis = append(basis, t)
		}
	}
	rs.basis = strings.ToLower(strings.Join(basis, " "))
	if strings.TrimSpace(rs.basis) == "" {
		return rs, false
	}
	for _, e := range cats {
		n := strings.TrimSpace(scalarText(e))
		w, _, _ := claimWords(n)
		rs.names = append(rs.names, n)
		rs.cats = append(rs.cats, w)
	}
	return rs, true
}

// rankingFindings checks the ranking claims of every slide.
func rankingFindings(slides []*claimSlide) []rankFinding {
	var out []rankFinding
	for _, cs := range slides {
		if len(cs.charts) != 1 || cs.nSer != 1 {
			continue
		}
		rs, ok := chartRankSeries(cs.charts[0])
		if !ok {
			continue
		}
		rs.index = 0
		for _, f := range cs.fields {
			if rf, ok := rankingFinding(cs, cs.charts[0], rs, f); ok {
				out = append(out, rf)
			}
		}
	}
	return out
}

// rankDirection resolves a superlative to highest (+1) or lowest (-1) value;
// 0 when best/worst has no stated polarity.
func rankDirection(word, basis string) int {
	switch word {
	case "highest", "largest", "biggest", "greatest":
		return 1
	case "lowest", "smallest":
		return -1
	}
	lower, higher := containsAnyStem(basis, rankLowerBetter), containsAnyStem(basis, rankHigherBetter)
	if lower == higher {
		return 0
	}
	if (word == "best") == higher {
		return 1
	}
	return -1
}

func containsAnyStem(text string, stems []string) bool {
	for _, w := range claimWordRe.FindAllString(text, -1) {
		if claimHasStem(w, stems) {
			return true
		}
	}
	return false
}

// namedCategories lists the categories whose every word the sentence uses,
// dropping one that is only part of a longer named category.
func namedCategories(rs rankSeries, sentence []string) []int {
	set := map[string]bool{}
	for _, w := range sentence {
		set[w] = true
	}
	var named []int
	for i, ws := range rs.cats {
		if len(ws) == 0 || len(ws) > 4 {
			continue
		}
		all := true
		for _, w := range ws {
			all = all && set[w]
		}
		if all {
			named = append(named, i)
		}
	}
	var out []int
	for _, i := range named {
		inner := false
		for _, j := range named {
			if j != i && len(rs.cats[j]) > len(rs.cats[i]) && claimWordsSubset(rs.cats[i], rs.cats[j]) {
				inner = true
			}
		}
		if !inner {
			out = append(out, i)
		}
	}
	return out
}

func claimWordsSubset(a, b []string) bool {
	set := map[string]bool{}
	for _, w := range b {
		set[w] = true
	}
	for _, w := range a {
		if !set[w] {
			return false
		}
	}
	return true
}

func rankingFinding(cs *claimSlide, ch claimChart, rs rankSeries, f claimField) (rankFinding, bool) {
	for _, sentence := range rankSentenceRe.Split(f.text, -1) {
		words := rankWordRe.FindAllString(sentence, -1)
		if len(words) != 1 {
			continue
		}
		word := strings.ToLower(words[0])
		dir := rankDirection(word, rs.basis)
		sw, _, growth := claimWords(sentence)
		if _, _, chartGrowth := claimWords(rs.basis); dir == 0 || (growth && !chartGrowth) {
			continue
		}
		named := namedCategories(rs, sw)
		if len(named) == 0 || len(named) >= len(rs.values) {
			continue
		}
		if rf, ok := rankViolation(cs, ch, rs, f, word, dir, named); ok {
			return rf, true
		}
	}
	return rankFinding{}, false
}

// rankViolation reports the named categories that are not the extremes of the
// series, when any is not.
func rankViolation(cs *claimSlide, ch claimChart, rs rankSeries, f claimField, word string, dir int, named []int) (rankFinding, bool) {
	sorted := append([]float64(nil), rs.values...)
	sort.Float64s(sorted)
	n := len(named)
	limit := sorted[len(sorted)-n] // the n-th highest value
	if dir < 0 {
		limit = sorted[n-1] // the n-th lowest
	}
	inLead := func(v float64) bool { return (dir > 0 && v >= limit) || (dir < 0 && v <= limit) }
	wrong := -1
	for _, i := range named {
		if !inLead(rs.values[i]) {
			wrong = i
			break
		}
	}
	if wrong < 0 {
		return rankFinding{}, false
	}
	isNamed := map[int]bool{}
	for _, i := range named {
		isNamed[i] = true
	}
	better := -1
	for i, v := range rs.values {
		if !isNamed[i] && inLead(v) && (better < 0 || (dir > 0 && v > rs.values[better]) || (dir < 0 && v < rs.values[better])) {
			better = i
		}
	}
	if better < 0 {
		return rankFinding{}, false
	}
	more := "higher"
	if dir < 0 {
		more = "lower"
	}
	msg := fmt.Sprintf("the text calls %s the %s, but %s is %s on the chart (%g against %g): check the ranking, or say which measure it uses",
		rs.names[wrong], word, rs.names[better], more, rs.values[better], rs.values[wrong])
	return rankFinding{path: f.path, msg: msg, details: map[string]any{
		"scope": "slide", "claim": word, "unit": "ranking",
		"evidence_path":  fmt.Sprintf("%s.%s.data.series[%d].values", cs.path, ch.path, rs.index),
		"evidence":       fmt.Sprintf("%s %g, %s %g", rs.names[wrong], rs.values[wrong], rs.names[better], rs.values[better]),
		"evidence_value": fmt.Sprintf("%g", rs.values[better]),
	}}, true
}
