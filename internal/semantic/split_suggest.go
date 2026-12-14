package semantic

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Split upgrade (go-slide-creator-lfvmz).
//
// Across sixteen agent decks the regions kind appeared once in 188 slides:
// numbers sat on one slide and their meaning on the next, KPI tiles floated
// over empty space, and a two-row table carried a paragraph beneath it. The
// recipe exists, but an agent that never asks for it never finds it, so the
// prompt arrives in the validate result: when a slide's content proves one
// message with two views, one info finding carries a complete regions slide
// built from the agent's own content. It fires only on a clear signature, only
// when the replacement itself validates (the same probe the exhibit upgrade
// uses), and never blocks. Infos never lower the score or the gate.

// splitUpgrade is one proposed regions slide.
type splitUpgrade struct {
	body   map[string]any
	reason string
	// remove is the path of a following slide whose content the replacement
	// absorbs; "" when the replacement stands for one slide only.
	remove string
}

const (
	// splitLongTakeawayRunes is the takeaway length from which it is a
	// paragraph of its own rather than a one-line so-what.
	splitLongTakeawayRunes = 60
	// splitMaxPerDeck caps the findings one deck carries, so a deck of
	// number-led slides is nudged, not nagged.
	splitMaxPerDeck = 3
	// splitBulletRunes is the longest line the narrow side holds.
	splitBulletRunes = 110
	// splitMaxBullets is the most lines the narrow side holds.
	splitMaxBullets = 3
	// splitLabelRunes is the stat label budget.
	splitLabelRunes = 80
	// splitTableMaxRows is the largest table a takeaway sits beside.
	splitTableMaxRows = 3
	// splitMinNumbers is the number of distinct figures a text slide quotes
	// before a number-led split is offered.
	splitMinNumbers = 2
)

// figureToken finds a figure: an optional currency symbol, digits with
// thousands separators or a decimal part, and an optional percent or magnitude
// suffix.
var figureToken = regexp.MustCompile(`[$€£]?\d[\d,]*(?:\.\d+)?(?:\s?%|[kKmMbB]\b|\s?(?:bn|pp)\b)?`)

// figure is a number as it reads on a slide and as it compares.
type figure struct {
	text string // as written: "$11.2M"
	key  string // digits, dot and percent only: "11.2"
}

// figuresIn lists the distinct figures of s in order. A bare year or a one
// digit count is not a figure a slide is about.
func figuresIn(s string) []figure {
	var out []figure
	seen := map[string]bool{}
	for _, loc := range figureToken.FindAllStringIndex(s, -1) {
		text := strings.TrimSpace(s[loc[0]:loc[1]])
		// "FY26" and "Q3" are labels, not figures.
		if loc[0] > 0 && unicode.IsLetter(rune(s[loc[0]-1])) {
			continue
		}
		key := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' || r == '.' || r == '%' {
				return r
			}
			return -1
		}, text)
		if seen[key] || !strongFigure(text, key) {
			continue
		}
		seen[key] = true
		out = append(out, figure{text: text, key: key})
	}
	return out
}

// strongFigure reports whether a number reads as a figure a slide is about: it
// carries a unit, a currency symbol, a decimal or a thousands separator, or has
// three digits or more. A bare year, a small count or a quarter is not.
func strongFigure(text, key string) bool {
	if strings.ContainsAny(text, "%$€£.,") || strings.ContainsAny(text[len(text)-1:], "kKmMbB") || strings.HasSuffix(text, "pp") {
		return true
	}
	if y, err := strconv.Atoi(key); err == nil && y >= 1900 && y <= 2100 {
		return false
	}
	return len(key) >= 3
}

// textLeaves joins every string and number under v, in order.
func textLeaves(v any, b *strings.Builder) {
	switch t := v.(type) {
	case string:
		b.WriteString(t)
		b.WriteByte('\n')
	case float64:
		b.WriteString(strconv.FormatFloat(t, 'f', -1, 64))
		b.WriteByte('\n')
	case int:
		b.WriteString(strconv.Itoa(t))
		b.WriteByte('\n')
	case []any:
		for _, e := range t {
			textLeaves(e, b)
		}
	case map[string]any:
		for _, k := range splitSortedKeys(t) {
			textLeaves(t[k], b)
		}
	}
}

func splitSortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func leavesOf(v any) string {
	var b strings.Builder
	textLeaves(v, &b)
	return b.String()
}

// explanationLines are a text slide's points as lines of one thought each: a
// point's lead with its support, a plain string as it is.
func explanationLines(slide SlideSpec) []string {
	var raw []any
	for _, field := range []string{"points", "items", "insights", "bullets"} {
		if l, ok := slide.Body[field].([]any); ok && len(l) > 0 {
			raw = l
			break
		}
	}
	var out []string
	for _, p := range raw {
		switch t := p.(type) {
		case string:
			out = append(out, strings.TrimSpace(t))
		case map[string]any:
			lead, support := exhibitCell(t["lead"]), exhibitCell(t["support"])
			switch {
			case lead != "" && support != "":
				out = append(out, lead+" "+support)
			case lead != "":
				out = append(out, lead)
			case support != "":
				out = append(out, support)
			}
		}
	}
	return out
}

// shortLine cuts s to its first sentence when it runs over the narrow side's
// line budget; "" when even that is too long.
func shortLine(s string, limit int) string {
	s = strings.TrimSpace(s)
	if runeLen(s) <= limit {
		return s
	}
	if i := strings.IndexAny(s, ".;"); i > 0 && runeLen(s[:i]) <= limit {
		return strings.TrimSpace(s[:i])
	}
	return ""
}

// narrowBullets picks up to splitMaxBullets short lines that do not repeat
// the figure the stat already carries.
func narrowBullets(lines []string, skip string) []any {
	var out []any
	for _, l := range lines {
		if l == skip {
			continue
		}
		if short := shortLine(l, splitBulletRunes); short != "" {
			out = append(out, short)
		}
		if len(out) == splitMaxBullets {
			break
		}
	}
	return out
}

// lineWithFigure returns the first line holding the figure.
func lineWithFigure(lines []string, f figure) string {
	for _, l := range lines {
		if strings.Contains(l, f.text) {
			return l
		}
	}
	return ""
}

// statFromLine builds a stat region from a figure and the line it came from:
// the label is the line without the figure, cut to the label budget.
func statFromLine(f figure, line string) map[string]any {
	label := strings.TrimSpace(strings.Replace(line, f.text, "", 1))
	label = strings.Trim(label, " ,;:-–—.")
	if label == "" {
		label = line
	}
	if runeLen(label) > splitLabelRunes {
		label = shortLine(label, splitLabelRunes)
	}
	if label == "" {
		label = "Key figure"
	}
	return map[string]any{"kind": "stat", "size_pct": 38, "value": f.text, "label": label}
}

// regionsBody assembles the replacement slide's fields.
func regionsBody(from SlideSpec, arrangement string, regions []any, extra ...SlideSpec) map[string]any {
	body := map[string]any{"title": from.String("title"), "arrangement": arrangement, "regions": regions}
	for _, k := range []string{"source", "takeaway"} {
		for _, sl := range append([]SlideSpec{from}, extra...) {
			if v := sl.String(k); v != "" {
				body[k] = v
				break
			}
		}
	}
	if body["title"] == "" {
		for _, sl := range extra {
			if t := sl.String("title"); t != "" {
				body["title"] = t
				break
			}
		}
	}
	return body
}

// visualRegion turns the number- or chart-led slide into its main region.
func visualRegion(slide SlideSpec) (region map[string]any, kpiCount int) {
	switch slide.Kind {
	case KindChartInsight:
		chart, ok := slide.Body["chart"].(map[string]any)
		if !ok {
			return nil, 0
		}
		return map[string]any{"kind": "chart", "size_pct": 62, "chart": chart}, 0
	case KindBridge:
		cols, ok := slide.Body["columns"].([]any)
		if !ok || len(cols) == 0 {
			return nil, 0
		}
		r := map[string]any{"kind": "bridge", "size_pct": 62, "columns": cols}
		if u := slide.String("unit"); u != "" {
			r["unit"] = u
		}
		return r, 0
	case KindKPISnapshot:
		kpis, _ := slide.Body["kpis"].([]any)
		if len(kpis) == 0 {
			kpis, _ = slide.Body["metrics"].([]any)
		}
		if len(kpis) < 2 || len(kpis) > 3 {
			return nil, 0
		}
		return map[string]any{"kind": "kpis", "size_pct": 38, "kpis": kpis}, len(kpis)
	case KindStat:
		if slide.String("value") == "" {
			return nil, 0
		}
		r := map[string]any{"kind": "stat", "size_pct": 38, "value": slide.String("value"), "label": firstNonBlank(slide.String("label"), "Key figure")}
		for _, k := range []string{"unit", "context"} {
			if v := slide.String(k); v != "" {
				r[k] = v
			}
		}
		return r, 0
	}
	return nil, 0
}

func firstNonBlank(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

// splitNumberThenText: a chart, bridge, KPI or stat slide followed by a text
// slide that quotes its figures. The two are one message on two pages; the
// replacement puts the exhibit on the dominant side and the meaning on the
// narrow side.
func splitNumberThenText(nextPath string, slide, next SlideSpec) *splitUpgrade {
	if next.Kind != KindPlainList && next.Kind != KindExecutiveSummary {
		return nil
	}
	main, kpiCount := visualRegion(slide)
	if main == nil {
		return nil
	}
	lines := explanationLines(next)
	if len(lines) == 0 {
		return nil
	}
	shared := sharedFigures(leavesOf(slide.Body), strings.Join(lines, "\n"))
	if len(shared) < splitMinNumbers {
		return nil
	}
	var narrow []any
	arrangement := "columns"
	switch {
	case kpiCount > 0:
		arrangement = "rows"
		main["size_pct"] = 40
		if b := narrowBullets(lines, ""); len(b) > 0 {
			narrow = append(narrow, map[string]any{"kind": "text", "size_pct": 60, "heading": "What it means", "bullets": b})
		}
	case main["kind"] == "stat":
		if b := narrowBullets(lines, ""); len(b) > 0 {
			narrow = append(narrow, map[string]any{"kind": "text", "size_pct": 62, "heading": "What it means", "bullets": b})
		}
	default:
		fig := shared[0]
		line := lineWithFigure(lines, fig)
		arrangement = "main_left"
		stat := statFromLine(fig, line)
		stat["size_pct"] = 45
		narrow = append(narrow, stat)
		if b := narrowBullets(lines, line); len(b) > 0 {
			narrow = append(narrow, map[string]any{"kind": "text", "size_pct": 55, "heading": "What it means", "bullets": b})
		}
	}
	if len(narrow) == 0 {
		return nil
	}
	body := regionsBody(slide, arrangement, append([]any{main}, narrow...), next)
	return &splitUpgrade{body: body, remove: nextPath,
		reason: fmt.Sprintf("shows figures that the next slide (%s) explains (%s)", nextPath, joinFigures(shared, 3))}
}

// sharedFigures are the figures that occur in both texts, in the order of the
// second.
func sharedFigures(a, b string) []figure {
	have := map[string]bool{}
	for _, f := range figuresIn(a) {
		have[f.key] = true
	}
	var out []figure
	for _, f := range figuresIn(b) {
		if have[f.key] {
			out = append(out, f)
		}
	}
	return out
}

func joinFigures(fs []figure, limit int) string {
	var parts []string
	for i, f := range fs {
		if i == limit {
			break
		}
		parts = append(parts, f.text)
	}
	return strings.Join(parts, ", ")
}

// splitKPIsWithProse: one to three KPIs over a takeaway that is a paragraph.
// The tiles float over empty space; the paragraph belongs beside them.
func splitKPIsWithProse(slide SlideSpec) *splitUpgrade {
	if slide.Kind != KindKPISnapshot {
		return nil
	}
	takeaway := slide.String("takeaway")
	if runeLen(takeaway) < splitLongTakeawayRunes {
		return nil
	}
	kpis, _ := slide.Body["kpis"].([]any)
	if len(kpis) == 0 {
		kpis, _ = slide.Body["metrics"].([]any)
	}
	text := map[string]any{"kind": "text", "size_pct": 60, "body": takeaway}
	var regions []any
	arrangement := "columns"
	switch {
	case len(kpis) == 1:
		k, _ := kpis[0].(map[string]any)
		value := exhibitCell(k["value"])
		if value == "" {
			return nil
		}
		stat := map[string]any{"kind": "stat", "size_pct": 40, "value": value, "label": firstNonBlank(exhibitCell(k["label"]), "Key figure")}
		if ctx := firstNonBlank(exhibitCell(k["delta"]), exhibitCell(k["comparator"])); ctx != "" {
			stat["context"] = ctx
		}
		regions = []any{stat, text}
	case len(kpis) >= 2 && len(kpis) <= 3:
		arrangement = "rows"
		text["size_pct"] = 55
		regions = []any{map[string]any{"kind": "kpis", "size_pct": 45, "kpis": kpis}, text}
	default:
		return nil
	}
	body := regionsBody(slide, arrangement, regions)
	delete(body, "takeaway")
	return &splitUpgrade{body: body, reason: fmt.Sprintf("holds %d KPI(s) over a %d-character takeaway, so the tiles float above empty space", len(kpis), runeLen(takeaway))}
}

// splitTextWithFigures: a plain list that quotes two or more figures. The lead
// figure becomes the stat and the rest of the text stays beside it. An
// executive summary is exempt: quoting its figures is what it is for, and it is
// offered the split only when it follows the exhibit (splitNumberThenText).
func splitTextWithFigures(slide SlideSpec) *splitUpgrade {
	if slide.Kind != KindPlainList {
		return nil
	}
	lines := explanationLines(slide)
	if len(lines) < 2 {
		return nil
	}
	figs := figuresIn(strings.Join(lines, "\n"))
	if len(figs) < splitMinNumbers {
		return nil
	}
	fig := figs[0]
	line := lineWithFigure(lines, fig)
	bullets := narrowBullets(lines, line)
	if len(bullets) == 0 {
		return nil
	}
	stat := statFromLine(fig, line)
	stat["size_pct"] = 40
	regions := []any{
		stat,
		map[string]any{"kind": "text", "size_pct": 60, "heading": "Why it matters", "bullets": bullets},
	}
	body := regionsBody(slide, "columns", regions)
	return &splitUpgrade{body: body, reason: fmt.Sprintf("quotes %d figures (%s) as text: the lead figure reads best as a number beside the lines that explain it", len(figs), joinFigures(figs, 3))}
}

// splitTableWithProse: a table of up to three rows under a takeaway that is a
// paragraph. The paragraph belongs beside the rows it reads off.
func splitTableWithProse(slide SlideSpec) *splitUpgrade {
	if slide.Kind != KindTable {
		return nil
	}
	takeaway := slide.String("takeaway")
	g, ok := tableGridOf(slide.Body)
	if !ok || len(g.rows) > splitTableMaxRows || runeLen(takeaway) < splitLongTakeawayRunes {
		return nil
	}
	table := map[string]any{"kind": "table", "size_pct": 58}
	for _, k := range []string{"headers", "columns", "rows", "column_widths", "column_alignments"} {
		if v, present := slide.Body[k]; present {
			if k == "columns" {
				table["headers"] = v
				continue
			}
			table[k] = v
		}
	}
	text := map[string]any{"kind": "text", "size_pct": 42, "heading": "What it shows", "body": takeaway}
	body := regionsBody(slide, "columns", []any{table, text})
	delete(body, "takeaway")
	return &splitUpgrade{body: body, reason: fmt.Sprintf("is a %d-row table under a %d-character takeaway", len(g.rows), runeLen(takeaway))}
}

// splitSlide proposes the one split a slide on its own calls for.
func splitSlide(slide SlideSpec) *splitUpgrade {
	for _, detect := range []func(SlideSpec) *splitUpgrade{splitKPIsWithProse, splitTableWithProse, splitTextWithFigures, splitChartWithProse, splitTitleFigureWithBullets} {
		if up := detect(slide); up != nil {
			return up
		}
	}
	return nil
}

// suggestSplits emits SEMANTIC_SPLIT_AVAILABLE for slides whose content proves
// one message with two views. A slide a split already absorbed is not offered a
// second one.
func suggestSplits(sources []sourcedSlide, s *semDiags) {
	if s.strict == StrictnessOff {
		return
	}
	emitted := 0
	absorbed := map[int]bool{}
	for i, src := range sources {
		if emitted == splitMaxPerDeck {
			return
		}
		if absorbed[i] || src.Slide.Kind == KindRegions {
			continue
		}
		var up *splitUpgrade
		if i+1 < len(sources) && !absorbed[i+1] {
			up = splitNumberThenText(sources[i+1].SourcePath, src.Slide, sources[i+1].Slide)
			if up != nil {
				absorbed[i+1] = true
			}
		}
		if up == nil {
			up = splitSlide(src.Slide)
		}
		if up == nil || !splitValidates(up) {
			if up != nil && up.remove != "" {
				delete(absorbed, i+1)
			}
			continue
		}
		emitSplit(src.SourcePath, src.Slide, up, s)
		emitted++
	}
}

// splitValidates reports whether the replacement passes validation with no
// finding above info.
func splitValidates(up *splitUpgrade) bool {
	return exhibitValidates(&exhibitUpgrade{kind: KindRegions, body: up.body})
}

func emitSplit(path string, slide SlideSpec, up *splitUpgrade, s *semDiags) {
	value := map[string]any{"kind": string(KindRegions)}
	for k, v := range up.body {
		value[k] = v
	}
	hint := "replaces this slide with a regions slide: the exhibit takes the wide side, the meaning the narrow side"
	params := map[string]any{"path": path, "value": value}
	if up.remove != "" {
		params["remove"] = up.remove
		hint += "; then delete the slide at " + up.remove + ", whose content it carries"
	}
	params["hint"] = hint
	s.info(path, string(diagnostics.CodeSemanticSplitAvailable),
		fmt.Sprintf("this %s slide %s: one title, two views read together beat two slides; fix.params.value is the regions slide built from your content (edit the labels and lines, or ignore this to keep the slide as it is)",
			slide.Kind, up.reason),
		map[string]any{"from": string(slide.Kind), "kind": string(KindRegions)})
	s.out[len(s.out)-1].Fix = &diagnostics.Fix{Kind: "provide_value", Params: params}
}

// suggestionsPerDeck caps the exhibit and split suggestions one deck carries.
const suggestionsPerDeck = 3

// suggestionGain ranks a suggestion by the exhibit it offers: a chart or a
// heat map replaces a grid of figures, a split merges two slides.
var suggestionGain = map[string]int{
	string(KindChartInsight): 5, string(KindRiskHeatmap): 5, string(KindRACI): 4, string(KindOrg): 4,
	string(KindSpectrum): 3, string(KindRegions): 3, string(KindIssueTree): 2, string(KindStatusBoard): 4,
}

// capSuggestions keeps the suggestionsPerDeck best exhibit and split findings,
// ranked by expected gain and then by slide order, so a deck is nudged, not
// nagged (go-slide-creator-rzdmr).
func capSuggestions(s *semDiags) {
	var idx []int
	for i, d := range s.out {
		if d.Code == string(diagnostics.CodeSemanticExhibitAvailable) || d.Code == string(diagnostics.CodeSemanticSplitAvailable) {
			idx = append(idx, i)
		}
	}
	if len(idx) <= suggestionsPerDeck {
		return
	}
	gain := func(i int) int {
		k, _ := s.out[i].Details["kind"].(string)
		return suggestionGain[k]
	}
	sort.SliceStable(idx, func(a, b int) bool { return gain(idx[a]) > gain(idx[b]) })
	drop := map[int]bool{}
	for _, i := range idx[suggestionsPerDeck:] {
		drop[i] = true
	}
	kept := s.out[:0]
	for i, d := range s.out {
		if !drop[i] {
			kept = append(kept, d)
		}
	}
	s.out = kept
}
