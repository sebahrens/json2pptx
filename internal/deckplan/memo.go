package deckplan

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// Memo-shaped briefs (go-slide-creator-h4kyd).
//
// A brief written as a memo — a title, "##" sections, a table, a numbered list
// of options, a dated plan, rated risks — was split by keyword: the title came
// out as "# Memo", the cost series as four KPI tiles, vendor names as decision
// options and 64 fragments as unplaced facts. The author's own structure is
// the better plan, so a brief with markdown sections is read by section: each
// section becomes the slide its shape names (a table is a table, a time series
// a chart, enumerated options an option matrix, dated bullets a roadmap, rated
// risks a heat map, requested decisions the closing), in the memo's order.

// memoSection is one "##" section of a memo.
type memoSection struct {
	heading string
	// prose are the paragraph lines; items the list entries, numbered when the
	// list is "1." / "1)"; table the cells of a markdown table, header first.
	prose    []string
	items    []string
	numbered bool
	table    [][]string
}

// memoDoc is a brief read as a memo.
type memoDoc struct {
	title string
	// intro are the lines between the title and the first section (the
	// "From / To" block).
	intro    []string
	sections []memoSection
}

var (
	memoHeading   = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	memoListItem  = regexp.MustCompile(`^\s*(?:([-*•])|(\d{1,2})[.)])\s+(.+)$`)
	memoTableSep  = regexp.MustCompile(`^:?-{2,}:?$`)
	memoTitleTag  = regexp.MustCompile(`(?i)^(?:memo(?:randum)?|briefing|note)\s*[:—–-]\s*`)
	memoMarkdown  = regexp.MustCompile("(\\*\\*|__|`)")
	memoEmphasis  = regexp.MustCompile(`(^|[\s(])\*([^*\s][^*]*?)\*([\s).,;:]|$)`)
	memoLink      = regexp.MustCompile(`\[([^\]]+)\]\([^)]*\)`)
	memoBoldLead  = regexp.MustCompile(`^\*\*(.+?)\*\*\s*(.*)$`)
	memoOptionCue = regexp.MustCompile(`(?i)\b(?:options?|alternatives?|choices?|scenarios?)\b`)
	memoRecCue    = regexp.MustCompile(`(?i)\brecommend`)
	memoAskCue    = regexp.MustCompile(`(?i)\b(?:ask|decide|decisions?|approval|approve|next steps?|actions?)\b`)
	memoPlanCue   = regexp.MustCompile(`(?i)\b(?:plan|roadmap|timeline|milestones?|phases?|schedule)\b`)
	memoRiskCue   = regexp.MustCompile(`(?i)\brisks?\b`)
)

// stripMarkdown removes inline markers: bold, emphasis, code, link targets.
func stripMarkdown(s string) string {
	s = memoLink.ReplaceAllString(s, "$1")
	s = memoMarkdown.ReplaceAllString(s, "")
	s = memoEmphasis.ReplaceAllString(s, "$1$2$3")
	return strings.TrimSpace(s)
}

// parseMemo reads a brief with at least two "##" sections as a memo; any other
// brief is not one.
func parseMemo(brief string) *memoDoc {
	lines := strings.Split(strings.ReplaceAll(brief, "\r\n", "\n"), "\n")
	headings := 0
	for _, l := range lines {
		if m := memoHeading.FindStringSubmatch(strings.TrimSpace(l)); m != nil && len(m[1]) >= 2 {
			headings++
		}
	}
	if headings < 2 {
		return nil
	}
	doc := &memoDoc{}
	var cur *memoSection
	for _, raw := range lines {
		line := strings.TrimRight(raw, " \t")
		trim := strings.TrimSpace(line)
		if trim == "" {
			continue
		}
		if m := memoHeading.FindStringSubmatch(trim); m != nil {
			text := stripMarkdown(m[2])
			if len(m[1]) == 1 && doc.title == "" && cur == nil && len(doc.sections) == 0 {
				doc.title = memoTitleTag.ReplaceAllString(text, "")
				continue
			}
			doc.sections = append(doc.sections, memoSection{heading: text})
			cur = &doc.sections[len(doc.sections)-1]
			continue
		}
		if cur == nil {
			doc.intro = append(doc.intro, stripMarkdown(trim))
			continue
		}
		switch {
		case strings.HasPrefix(trim, "|"):
			cells := splitMemoRow(trim)
			if len(cells) > 0 && !memoSeparatorRow(cells) {
				cur.table = append(cur.table, cells)
			}
		case memoListItem.MatchString(line):
			m := memoListItem.FindStringSubmatch(line)
			if m[2] != "" {
				cur.numbered = true
			}
			cur.items = append(cur.items, strings.TrimSpace(m[3]))
		default:
			cur.prose = append(cur.prose, stripMarkdown(trim))
		}
	}
	if len(doc.sections) < 2 {
		return nil
	}
	return doc
}

func splitMemoRow(line string) []string {
	line = strings.TrimSuffix(strings.TrimPrefix(line, "|"), "|")
	parts := strings.Split(line, "|")
	out := make([]string, len(parts))
	for i, p := range parts {
		out[i] = stripMarkdown(p)
	}
	return out
}

func memoSeparatorRow(cells []string) bool {
	for _, c := range cells {
		if !memoTableSep.MatchString(strings.TrimSpace(c)) {
			return false
		}
	}
	return true
}

// memoTopic is the deck topic the memo gives: its title without markers.
func (m *memoDoc) topic() string {
	if m.title != "" {
		return m.title
	}
	return m.sections[0].heading
}

// memoSlots drafts the memo's slots in its own order: a cover, the answer when
// the memo recommends, then one slot per section the section's shape names.
// Sections past the budget are cut last-first and said so.
func memoSlots(m *memoDoc, budget int, account *Budget) (ordered []deckSpecSlotDef, slots []DeckSpecSlot, unplaced []string) {
	var recommendation []string
	options := -1
	var body []deckSpecSlotDef
	closer := false
	for _, sec := range m.sections {
		if memoRecCue.MatchString(sec.heading) {
			recommendation = append(recommendation, sec.text()...)
			continue
		}
		def := memoSlotFor(sec)
		if def.kind == "option_matrix" && options < 0 {
			options = len(body)
		}
		if def.kind == "next_steps" {
			closer = true
		}
		body = append(body, def)
	}
	answerFacts := memoFacts(recommendation)
	if options >= 0 && len(recommendation) > 0 {
		memoRecommend(&body[options], recommendation)
	}
	cover := deckSpecSlotDef{slot: "cover", kind: "title", guidance: outlineCover.guidance, facts: m.intro}
	ordered = append(ordered, cover)
	if len(answerFacts) > 0 || len(m.sections) >= 4 {
		answer := deckSpecSlotDef{slot: "answer", kind: "executive_summary", guidance: guideAnswer, capacity: 3}
		answer.facts = answerFacts
		ordered = append(ordered, answer)
	}
	ordered = append(ordered, body...)
	if !closer && len(ordered)+1 <= budget {
		ordered = append(ordered, deckSpecSlotDef{slot: "closing", kind: "next_steps", guidance: guideClosing, capacity: 4})
	}
	// Over budget: the prose slides go first, then the answer, from the end.
	for len(ordered) > budget {
		cut := -1
		for i := len(ordered) - 1; i > 0; i-- {
			if ordered[i].kind == "big_statement" {
				cut = i
				break
			}
		}
		if cut < 0 {
			for i := len(ordered) - 1; i > 0; i-- {
				if ordered[i].slot == "answer" {
					cut = i
					break
				}
			}
		}
		if cut < 0 {
			break
		}
		account.cut(fmt.Sprintf("%s (%s) the memo's section drafts", ordered[cut].slot, ordered[cut].kind), "the memo's sections exceed the budget")
		unplaced = append(unplaced, ordered[cut].facts...)
		ordered = append(ordered[:cut], ordered[cut+1:]...)
	}
	slots = make([]DeckSpecSlot, len(ordered))
	for i, d := range ordered {
		slots[i] = DeckSpecSlot{SlideIndex: i, Slot: d.slot, Kind: d.kind, Guidance: d.guidance, Facts: d.facts}
	}
	return ordered, slots, unplaced
}

// text is the section's lines as facts: prose, then list items, then table rows.
func (s memoSection) text() []string {
	out := append([]string{}, s.prose...)
	for _, it := range s.items {
		out = append(out, stripMarkdown(it))
	}
	return out
}

// memoFacts chunks lines into facts that fit a slot's fact budget.
func memoFacts(lines []string) []string {
	var out []string
	for _, l := range lines {
		for _, sentence := range memoSentences(l) {
			if utf8.RuneCountInString(sentence) > maxComparisonFactLen {
				out = append(out, chunkFact(sentence, maxFactLen)...)
				continue
			}
			out = append(out, sentence)
		}
	}
	return out
}

var memoOptionRef = regexp.MustCompile(`(?i)(?:^|\s)options?\s+\d{1,2}\.$`)

var memoSentenceBreak = regexp.MustCompile(`([.!?])\s+([A-Z0-9])`)

// memoSentences splits a line at sentence ends: ". " before a capital or digit.
func memoSentences(line string) []string {
	line = strings.TrimSpace(line)
	if line == "" {
		return nil
	}
	var out []string
	start := 0
	for _, m := range memoSentenceBreak.FindAllStringSubmatchIndex(line, -1) {
		head := strings.TrimSpace(line[start:m[3]])
		if memoOptionRef.MatchString(head) {
			continue // "Option 2. It fixes…" is one sentence
		}
		out = append(out, head)
		start = m[4]
	}
	return append(out, strings.TrimSpace(line[start:]))
}

// memoSlotFor drafts the slot a section's shape names.
func memoSlotFor(sec memoSection) deckSpecSlotDef {
	note := fmt.Sprintf("Memo section %q: ", sec.heading)
	switch {
	case len(sec.table) >= 2:
		headers, rows := memoTable(sec.table)
		return deckSpecSlotDef{slot: "table", kind: "table", guidance: note + "the memo's table, as written; the title states what the rows show.",
			capacity: 2, fields: map[string]any{"headers": headers, "rows": rows}, facts: memoFacts(sec.prose)}
	case len(sec.items) >= 2 && memoOptionCue.MatchString(sec.heading):
		options := make([]any, 0, len(sec.items))
		for _, it := range sec.items {
			name, detail := memoOption(it)
			opt := map[string]any{"name": name}
			if detail != "" {
				opt["detail"] = detail
			}
			options = append(options, opt)
		}
		return deckSpecSlotDef{slot: "options", kind: "option_matrix", guidance: note + guideOptions, capacity: 4,
			fields: map[string]any{"options": options}, facts: memoFacts(sec.prose)}
	case len(sec.items) >= 2 && memoAskCue.MatchString(sec.heading):
		decisions := make([]any, 0, len(sec.items))
		for _, it := range sec.items {
			decisions = append(decisions, stripMarkdown(it))
		}
		return deckSpecSlotDef{slot: "closing", kind: "next_steps", guidance: note + guideClosing, capacity: 4,
			fields: map[string]any{"decisions": decisions}, facts: memoFacts(sec.prose)}
	case len(sec.items) >= 2 && memoPlanCue.MatchString(sec.heading) && memoPhases(sec.items) != nil:
		return deckSpecSlotDef{slot: "roadmap", kind: "roadmap", guidance: note + "when it happens: the memo's dated steps, with the milestone that ends each.",
			capacity: 4, fields: map[string]any{"phases": memoPhases(sec.items)}, facts: memoFacts(sec.prose)}
	case len(sec.items) >= 3 && memoRiskCue.MatchString(sec.heading) && memoRisks(sec.items) != nil:
		items, mitigations := memoRiskItems(sec.items)
		return deckSpecSlotDef{slot: "risks", kind: "risk_heatmap", guidance: note + "the memo's risks placed on likelihood and impact; the title names the one that matters most.",
			capacity: 3, fields: map[string]any{"items": items}, facts: memoFacts(append(sec.prose, mitigations...))}
	}
	text := strings.Join(sec.prose, " ")
	if sd := memoSeries(text); sd != nil {
		return deckSpecSlotDef{slot: "evidence", kind: "chart_insight", guidance: note + guideEvidence, capacity: 3,
			fields: map[string]any{"chart": sd.chart()}, facts: memoFacts(append(sec.prose, sec.items...))}
	}
	if cols := memoBridge(text); cols != nil {
		return deckSpecSlotDef{slot: "bridge", kind: "bridge", guidance: note + "the memo's additive walk to its total; the title names the total.",
			capacity: 2, fields: map[string]any{"columns": cols}, facts: memoFacts(sec.prose)}
	}
	if def, ok := memoConceptualSlot(sec, note); ok {
		return def
	}
	return deckSpecSlotDef{slot: "point", kind: "big_statement", guidance: note + "one claim the section proves, with its number only if the memo states one; the context line carries the evidence.",
		capacity: 3, facts: memoFacts(append(sec.prose, sec.items...))}
}

// memoRecommend folds the memo's recommendation into its option matrix: the
// option it names is recommended, and its first sentence is the takeaway.
func memoRecommend(def *deckSpecSlotDef, lines []string) {
	text := strings.Join(lines, " ")
	def.facts = append(def.facts, memoFacts(lines)...)
	options, _ := def.fields["options"].([]any)
	if m := regexp.MustCompile(`(?i)\boption\s+(\d{1,2})\b`).FindStringSubmatch(text); m != nil {
		if n, err := strconv.Atoi(m[1]); err == nil && n >= 1 && n <= len(options) {
			if opt, ok := options[n-1].(map[string]any); ok {
				def.fields["recommended"] = opt["name"]
			}
		}
	}
	if first := firstSentence(memoOptionLead.ReplaceAllString(text, "")); first != "" {
		def.fields["takeaway"] = first
	}
}

var memoOptionLead = regexp.MustCompile(`(?i)^\s*option\s+\d{1,2}\.?\s*`)

// coverFacts are the memo's own title (when it says more than the topic) and
// its From / To block: the cover's subtitle and date come from them.
func (m *memoDoc) coverFacts(topic string) []string {
	var out []string
	if m.title != "" && m.title != topic {
		out = append(out, m.title)
	}
	return append(out, memoFacts(m.intro)...)
}

func firstSentence(s string) string {
	if i := strings.Index(s, ". "); i > 0 {
		return strings.TrimSpace(s[:i+1])
	}
	return strings.TrimSpace(s)
}

// memoTable returns the header cells and the data rows, the cells trimmed.
func memoTable(rows [][]string) (headers []any, data []any) {
	for _, h := range rows[0] {
		headers = append(headers, h)
	}
	for _, r := range rows[1:] {
		row := make([]any, len(headers))
		for i := range row {
			if i < len(r) {
				row[i] = r[i]
			} else {
				row[i] = ""
			}
		}
		data = append(data, row)
	}
	return headers, data
}

// memoOption splits an option entry into its name and detail: a bold lead is
// the name, else the first sentence.
func memoOption(item string) (name, detail string) {
	if m := memoBoldLead.FindStringSubmatch(item); m != nil {
		return strings.TrimRight(stripMarkdown(m[1]), ".:"), stripMarkdown(m[2])
	}
	item = stripMarkdown(item)
	if i := strings.Index(item, ". "); i > 0 {
		return strings.TrimRight(item[:i], "."), strings.TrimSpace(item[i+2:])
	}
	return strings.TrimRight(item, "."), ""
}

var memoStepLabel = regexp.MustCompile(`^([^:]{2,30}):\s+(.+)$`)

// memoPhases reads dated steps "Q1 FY26: vendor selection (…)" as phases; nil
// unless at least two of the items carry a date label.
func memoPhases(items []string) []any {
	var phases []any
	dated := 0
	for _, it := range items {
		it = stripMarkdown(it)
		phase := map[string]any{}
		if m := memoStepLabel.FindStringSubmatch(it); m != nil && factDated.MatchString(m[1]) {
			dated++
			phase["date_label"] = strings.TrimSpace(m[1])
			rest := strings.TrimSpace(m[2])
			phase["name"] = memoShort(rest, 40)
			if rest != phase["name"] {
				phase["description"] = rest
			}
		} else {
			phase["name"] = memoShort(it, 40)
		}
		phases = append(phases, phase)
	}
	if dated < 2 {
		return nil
	}
	return phases
}

// memoShort cuts text at its first clause break, then at a word, to fit n runes.
func memoShort(s string, n int) string {
	s = strings.TrimSpace(s)
	for _, sep := range []string{" (", " — ", " – ", ", ", ": "} {
		if i := strings.Index(s, sep); i > 0 {
			s = s[:i]
		}
	}
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	words := strings.Fields(s)
	out := ""
	for _, w := range words {
		next := strings.TrimSpace(out + " " + w)
		if utf8.RuneCountInString(next) > n {
			break
		}
		out = next
	}
	return out
}

var (
	memoLevel       = `(low|medium|med|high)`
	memoAxis        = `(likelihood|probability|impact)`
	memoParenLevels = regexp.MustCompile(`(?i)\(([^()]*\b` + memoLevel + `\b[^()]*)\)`)
	memoLevelAxis   = regexp.MustCompile(`(?i)\b` + memoLevel + `\s+` + memoAxis + `\b`)
	memoAxisLevel   = regexp.MustCompile(`(?i)\b` + memoAxis + `\s+` + memoLevel + `\b`)
	memoBareLevels  = regexp.MustCompile(`(?i)\b` + memoLevel + `\b`)
)

func memoNormLevel(s string) string {
	if s = strings.ToLower(s); s == "med" {
		return "medium"
	}
	return s
}

// memoRiskRating reads "(likelihood medium, impact high)", "(high likelihood,
// medium impact)" or "(medium, medium)" as likelihood then impact.
func memoRiskRating(inner string) (likelihood, impact string, ok bool) {
	levels := map[string]string{}
	for _, m := range memoAxisLevel.FindAllStringSubmatch(inner, -1) {
		levels[strings.ToLower(m[1])] = memoNormLevel(m[2])
	}
	for _, m := range memoLevelAxis.FindAllStringSubmatch(inner, -1) {
		levels[strings.ToLower(m[2])] = memoNormLevel(m[1])
	}
	if p, has := levels["probability"]; has && levels["likelihood"] == "" {
		levels["likelihood"] = p
	}
	if levels["likelihood"] != "" && levels["impact"] != "" {
		return levels["likelihood"], levels["impact"], true
	}
	bare := memoBareLevels.FindAllString(inner, -1)
	if len(bare) == 2 {
		return memoNormLevel(bare[0]), memoNormLevel(bare[1]), true
	}
	return "", "", false
}

// memoRisks reports the risk items when at least three carry two ratings.
func memoRisks(items []string) []any {
	out, _ := memoRiskItems(items)
	if len(out) < 3 {
		return nil
	}
	return out
}

// memoRiskItems reads "Name (likelihood medium, impact high): mitigation"
// entries as heat-map items, and the mitigations as facts.
func memoRiskItems(items []string) (out []any, mitigations []string) {
	for _, raw := range items {
		it := stripMarkdown(raw)
		idx := memoParenLevels.FindAllStringSubmatchIndex(it, -1)
		if len(idx) == 0 {
			continue
		}
		last := idx[len(idx)-1]
		likelihood, impact, ok := memoRiskRating(it[last[2]:last[3]])
		if !ok {
			continue
		}
		name := memoShort(strings.TrimRight(strings.TrimSpace(it[:last[0]]), " :—–-"), 40)
		if name == "" {
			continue
		}
		out = append(out, map[string]any{"name": name, "likelihood": likelihood, "impact": impact})
		mitigations = append(mitigations, it)
	}
	return out, mitigations
}

var (
	memoPeriodValue = regexp.MustCompile(`(?i)\b(FY\s?\d{2,4}|(?:19|20)\d{2}|Q[1-4]\s?(?:FY\s?)?\d{2,4}|H[12]\s?(?:FY\s?)?\d{2,4}):?\s+((?:EUR|USD|GBP|CHF)\s?|[$€£¥]\s?)?(\d[\d,]*(?:\.\d+)?)\s?(%|bn|m|k)?`)
	memoSubject     = regexp.MustCompile(`(?i)\s+(?:rose|grew|fell|declined|increased|decreased|went|moved|climbed|dropped|is|was|were|are)\b.*$`)
)

// memoSeries reads a sentence listing at least three consecutive periods with
// a value each ("FY22 EUR 0.84, FY23 EUR 0.89, FY24 EUR 0.97") as a chart.
func memoSeries(text string) *seriesData {
	for _, s := range strings.Split(text, ". ") {
		pairs := memoPeriodValue.FindAllStringSubmatch(s, -1)
		if len(pairs) < 3 {
			continue
		}
		sd := &seriesData{typ: "bar"}
		cs := chartSeries{}
		for _, p := range pairs {
			sd.categories = append(sd.categories, strings.ToUpper(strings.ReplaceAll(p[1], " ", "")))
			v, _ := strconv.ParseFloat(strings.ReplaceAll(p[3], ",", ""), 64)
			cs.values = append(cs.values, v)
			if sd.unit == "" {
				sd.unit = strings.TrimSpace(strings.ToUpper(p[2]) + " " + strings.ToUpper(p[4]))
			}
		}
		subject := s
		if i := strings.Index(s, ":"); i > 0 {
			subject = s[:i]
		}
		subject = strings.TrimSpace(memoSubject.ReplaceAllString(subject, ""))
		cs.name = sentenceCase(subject)
		if cs.name == "" {
			cs.name = patterns.FillPlaceholder
		}
		sd.name = cs.name
		sd.series = []chartSeries{cs}
		return sd
	}
	return nil
}

var memoSignedTail = regexp.MustCompile(`^(.+?)\s+([+\-−]?\d[\d,]*(?:\.\d+)?)$`)

// memoBridge reads "Labour savings 14.6; lower returns 2.1; maintenance -4.3.
// Net improvement 11.8" as an additive walk: each ";" item a delta, the last
// sentence the total. nil unless there are three deltas and a total.
func memoBridge(text string) []any {
	var segs []string
	last := ""
	for _, s := range strings.Split(text, ";") {
		segs = append(segs, strings.TrimSpace(s))
	}
	if len(segs) < 3 {
		return nil
	}
	// The last segment is "delta. Total label value."
	if i := strings.Index(segs[len(segs)-1], ". "); i > 0 {
		last = strings.TrimSpace(strings.TrimRight(segs[len(segs)-1][i+2:], ". "))
		segs[len(segs)-1] = strings.TrimSpace(segs[len(segs)-1][:i])
	}
	if last == "" {
		return nil
	}
	var cols []any
	for _, seg := range segs {
		// The first segment may carry a lead-in sentence; the delta is its tail.
		if i := strings.LastIndex(seg, ". "); i >= 0 {
			seg = strings.TrimSpace(seg[i+2:])
		}
		m := memoSignedTail.FindStringSubmatch(strings.TrimRight(seg, ". "))
		if m == nil {
			return nil
		}
		v, ok := parseNumber(m[2])
		if !ok {
			return nil
		}
		cols = append(cols, map[string]any{"label": sentenceCase(strings.TrimSpace(m[1])), "type": "delta", "value": v})
	}
	m := memoSignedTail.FindStringSubmatch(last)
	if m == nil {
		return nil
	}
	v, ok := parseNumber(m[2])
	if !ok {
		return nil
	}
	return append(cols, map[string]any{"label": sentenceCase(strings.TrimSpace(m[1])), "type": "total", "value": v})
}
