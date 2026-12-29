package slides

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// option_matrix -> table-highlight (go-slide-creator-6o1r).
//
// The DeckSpec path compiled to 5 of 43 patterns, and the options × criteria
// evaluation matrix — the slide a recommendation is actually argued on — was not
// one of them. Three reviewers independently reached for it and had to drop to
// kind raw_json2pptx with a hand-written pattern block.

// optionMatrixCriterion mirrors patterns.TableHighlightCriterion for emission.
type optionMatrixCriterion struct {
	Label string `json:"label"`
	Scale string `json:"scale,omitempty"`
}

// optionMatrixOption mirrors patterns.TableHighlightOption for emission.
type optionMatrixOption struct {
	Name   string            `json:"name"`
	Detail string            `json:"detail,omitempty"`
	Scores []json.RawMessage `json:"scores"`
}

// optionMatrixValues mirrors patterns.TableHighlightValues for emission.
type optionMatrixValues struct {
	Criteria       []optionMatrixCriterion `json:"criteria"`
	Options        []optionMatrixOption    `json:"options"`
	Scale          string                  `json:"scale,omitempty"`
	HighlightRow   *int                    `json:"highlight_row,omitempty"`
	HighlightRows  []int                   `json:"highlight_rows,omitempty"`
	HighlightCol   *int                    `json:"highlight_col,omitempty"`
	HighlightLabel string                  `json:"highlight_label,omitempty"`
	CornerLabel    string                  `json:"corner_label,omitempty"`
}

// table-highlight's own bounds, mirrored so a payload that passes here renders.
const (
	optionMatrixMinCriteria  = 2
	optionMatrixMaxCriteria  = 6
	optionMatrixMinOptions   = 2
	optionMatrixMaxOptions   = 6
	optionMatrixCriterionMax = 30
	optionMatrixNameMax      = 40
)

// CompileOptionMatrix compiles an options × criteria evaluation to the
// table-highlight pattern: criteria as columns, options as rows, one score per
// cell, with the recommended option's row and the decisive criterion's column
// highlighted. When the matrix is outside the pattern's 2–6 × 2–6 bounds — or a
// score is not readable on the chosen scale — it degrades to a content slide
// listing each option and its scores, so the slide always renders.
func CompileOptionMatrix(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	values, ok := optionMatrixValuesFrom(in.Body)
	if !ok || in.wantsContent() {
		return compileOptionMatrixFallback(in)
	}
	if len(OptionMatrixScoreIssues(in.Body)) > 0 {
		return compileOptionMatrixFallback(in)
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal table-highlight values: %w", err)
	}
	// The pattern's own validator is the last word on the score vocabulary
	// (harvey 0–4 or none/quarter/half/three-quarter/full, rag red/amber/green,
	// text ≤24 chars): rather than reimplement it, ask it, and degrade when it
	// says no. OptionMatrixPatternFeasible asks the same question, so validation
	// warns about the degradation before the render.
	if deckinput.ValidatePattern(&deckinput.PatternInput{Name: "table-highlight", Values: encoded}, patterns.Default()) != nil {
		return compileOptionMatrixFallback(in)
	}

	slide, links := patternSlide(in, "table-highlight", encoded)
	links = append(links,
		SourceLink{RawPath: in.rawSlide() + ".pattern.values.criteria", SemanticPath: in.semSlide() + ".criteria"},
		SourceLink{RawPath: in.rawSlide() + ".pattern.values.options", SemanticPath: in.semSlide() + ".options"},
	)
	if band := CombinedRecommendation(OptionMatrixRecommendedNames(in.Body)); band != "" && in.Takeaway == "" && optionMatrixRecommends(in.Body) {
		// A combined recommendation with no authored takeaway still says, in
		// the band, that the highlighted rows go together.
		slide.Takeaway = band
		links = append(links, SourceLink{RawPath: in.rawSlide() + ".takeaway", SemanticPath: in.semSlide() + "." + OptionMatrixRecommendedField(in.Body)})
	}
	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// recommendationLabel matches a row badge that calls the marked rows a choice.
var recommendationLabel = regexp.MustCompile(`(?i)recommend|prefer|select|chosen|choice|\bpick|propos|\bbest\b`)

// optionMatrixRecommends reports whether the highlighted rows are a
// recommendation. A highlight_label such as "Breached", "Red" or "Needs
// decision" says the rows are flagged, not chosen, so no "Recommended: ..."
// wording may be written for them (go-slide-creator-4666k).
func optionMatrixRecommends(body map[string]any) bool {
	label := firstNonEmpty(strField(body, "highlight_label"), strField(body, "recommended_label"))
	return label == "" || (recommendationLabel.MatchString(label) && !strings.HasPrefix(strings.ToLower(label), "not "))
}

// OptionMatrixRecommendedField names the field the recommendation was authored
// in, so a finding about it anchors where the author wrote it.
func OptionMatrixRecommendedField(body map[string]any) string {
	for _, field := range optionMatrixRecommendedFields {
		if referencePresent(body[field]) {
			return field
		}
	}
	return "recommended"
}

// OptionMatrixPatternFeasible reports whether an option-matrix payload will
// compile to table-highlight rather than degrade to a content slide. The explain
// projection and the validation advisory both consult it.
func OptionMatrixPatternFeasible(body map[string]any) bool {
	values, ok := optionMatrixValuesFrom(body)
	if !ok {
		return false
	}
	encoded, err := json.Marshal(values)
	if err != nil || len(OptionMatrixScoreIssues(body)) > 0 {
		return false
	}
	return deckinput.ValidatePattern(&deckinput.PatternInput{Name: "table-highlight", Values: encoded}, patterns.Default()) == nil
}

// UsableOptionMatrixCounts returns the criteria and option counts that survive
// extraction, so validation counts what compile will render rather than raw list
// entries.
func UsableOptionMatrixCounts(body map[string]any) (criteria, options int) {
	return len(optionMatrixCriteria(body)), len(optionMatrixOptions(body, 0))
}

// OptionMatrixDetailBudgetIssue identifies the first descriptor that would
// exceed table-highlight's shape-dependent budget. The index is from the raw
// authored list so validation can point to the field the user actually set.
func OptionMatrixDetailBudgetIssue(body map[string]any) (index int, field string, actual, limit int, exceeded bool) {
	criteria := len(optionMatrixCriteria(body))
	optionCount := len(optionMatrixOptions(body, criteria))
	limit = patterns.TableHighlightDetailLimit(optionCount, criteria)
	listField := firstPopulatedList(body, "options", "rows")
	raw, _ := body[listField].([]any)
	for i, item := range raw {
		option, ok := item.(map[string]any)
		if !ok {
			continue
		}
		for _, key := range []string{"detail", "description", "summary"} {
			value := strField(option, key)
			if strings.TrimSpace(value) == "" {
				continue
			}
			if n := runeLen(value); n > limit {
				return i, key, n, limit, true
			}
			break // only the first populated alias reaches the pattern
		}
	}
	return 0, "", 0, limit, false
}

// optionMatrixValuesFrom builds the pattern payload, reporting false when the
// matrix is outside table-highlight's bounds or an option's score count does not
// match the criteria.
func optionMatrixValuesFrom(body map[string]any) (*optionMatrixValues, bool) {
	criteria := optionMatrixCriteria(body)
	if len(criteria) < optionMatrixMinCriteria || len(criteria) > optionMatrixMaxCriteria {
		return nil, false
	}
	options := optionMatrixOptions(body, len(criteria))
	if len(options) < optionMatrixMinOptions || len(options) > optionMatrixMaxOptions {
		return nil, false
	}
	for _, o := range options {
		if len(o.Scores) != len(criteria) {
			return nil, false
		}
	}

	values := &optionMatrixValues{
		Criteria: criteria,
		Options:  options,
		Scale:    strings.ToLower(strField(body, "scale")),
		// A badge over the pattern's 24-char budget is dropped rather than
		// costing the author the whole evaluation matrix: the badge labels a row
		// that is highlighted anyway, so losing the table over it is the wrong
		// trade. Validation names the budget so the drop is not silent.
		HighlightLabel: optionMatrixLabel(firstNonEmpty(strField(body, "highlight_label"), strField(body, "recommended_label"))),
		CornerLabel:    optionMatrixLabel(strField(body, "corner_label")),
	}
	// The first recommended row keeps the pattern's single highlight_row, so a
	// one-option recommendation emits what it always has; a combined
	// recommendation adds the rest (go-slide-creator-3hcw6).
	if rows := optionMatrixRowIndices(body, options); len(rows) > 0 {
		values.HighlightRow = &rows[0]
		values.HighlightRows = rows[1:]
	}
	if idx, ok := optionMatrixColIndex(body, criteria); ok {
		values.HighlightCol = &idx
	}
	return values, true
}

// optionMatrixLabelMax is table-highlight's budget for the highlight and corner
// badges.
const optionMatrixLabelMax = 24

// optionMatrixLabel keeps a badge only when it fits the pattern's budget.
func optionMatrixLabel(label string) string {
	if runeLen(label) > optionMatrixLabelMax {
		return ""
	}
	return label
}

// OptionMatrixLabelFits reports whether a badge fits table-highlight's budget,
// so validation can warn about one that will be dropped.
func OptionMatrixLabelFits(label string) bool { return runeLen(label) <= optionMatrixLabelMax }

// optionMatrixCriteria extracts the criteria columns. An entry is either a bare
// label or an object carrying the label and an optional per-column scale.
func optionMatrixCriteria(body map[string]any) []optionMatrixCriterion {
	field := firstPopulatedList(body, "criteria", "columns")
	if field == "" {
		return nil
	}
	raw, _ := body[field].([]any)
	out := make([]optionMatrixCriterion, 0, len(raw))
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			if s := strings.TrimSpace(t); s != "" {
				out = append(out, optionMatrixCriterion{Label: s})
			}
		case map[string]any:
			label := firstNonEmpty(strField(t, "label"), strField(t, "name"), strField(t, "title"), strField(t, "criterion"))
			if label == "" {
				continue
			}
			out = append(out, optionMatrixCriterion{Label: label, Scale: strings.ToLower(strField(t, "scale"))})
		}
	}
	return out
}

// optionMatrixOptions extracts the option rows and their scores. criteriaCount
// is used only to size the score slice; a row with the wrong count is kept as-is
// so the caller can detect and report the mismatch.
func optionMatrixOptions(body map[string]any, criteriaCount int) []optionMatrixOption {
	field := firstPopulatedList(body, "options", "rows")
	if field == "" {
		return nil
	}
	out := make([]optionMatrixOption, 0, len(mapList(body, field)))
	for _, m := range mapList(body, field) {
		name := firstNonEmpty(strField(m, "name"), strField(m, "option"), strField(m, "label"), strField(m, "title"))
		if name == "" {
			continue
		}
		out = append(out, optionMatrixOption{
			Name:   name,
			Detail: firstNonEmpty(strField(m, "detail"), strField(m, "description"), strField(m, "summary")),
			Scores: optionMatrixScores(m, criteriaCount),
		})
	}
	return out
}

// optionMatrixScores renders an option's scores as raw JSON, preserving the
// author's own literal: table-highlight reads a harvey score as a number 0–4 or
// a name, a RAG score as red/amber/green, a text score as a short string.
func optionMatrixScores(option map[string]any, criteriaCount int) []json.RawMessage {
	raw, ok := option[firstPopulatedList(option, "scores", "values")].([]any)
	if !ok {
		return nil
	}
	out := make([]json.RawMessage, 0, max(len(raw), criteriaCount))
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			encoded, err := json.Marshal(strings.TrimSpace(t))
			if err != nil {
				return nil
			}
			out = append(out, encoded)
		case float64:
			out = append(out, json.RawMessage(strconv.FormatFloat(t, 'f', -1, 64)))
		case int:
			out = append(out, json.RawMessage(strconv.Itoa(t)))
		case int64:
			out = append(out, json.RawMessage(strconv.FormatInt(t, 10)))
		case json.Number:
			out = append(out, json.RawMessage(t.String()))
		case bool:
			encoded, _ := json.Marshal(strconv.FormatBool(t))
			out = append(out, encoded)
		case nil:
			out = append(out, json.RawMessage(`"-"`))
		default:
			encoded, err := json.Marshal(fmt.Sprintf("%v", t))
			if err != nil {
				return nil
			}
			out = append(out, encoded)
		}
	}
	return out
}

// optionMatrixRecommendedFields are the keys the recommendation is read from,
// first populated wins.
var optionMatrixRecommendedFields = []string{"recommended", "recommended_option", "highlight_row"}

// optionMatrixRowIndices resolves the recommended option(s) to row indices, in
// authored order without repeats. An author names the option ("recommended:
// Hub consolidation") far more naturally than they count rows, so a name is
// matched case-insensitively; an explicit index is honoured too. A list
// recommends several options together (go-slide-creator-3hcw6).
func optionMatrixRowIndices(body map[string]any, options []optionMatrixOption) []int {
	for _, field := range optionMatrixRecommendedFields {
		var out []int
		seen := map[int]bool{}
		for _, ref := range optionMatrixReferences(body[field]) {
			if idx, ok := optionMatrixRowRef(ref, options); ok && !seen[idx] {
				seen[idx] = true
				out = append(out, idx)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return nil
}

// optionMatrixReferences returns a recommendation field's references: the
// entries of a list, or the single value.
func optionMatrixReferences(v any) []any {
	switch t := v.(type) {
	case nil:
		return nil
	case []any:
		return t
	}
	return []any{v}
}

// optionMatrixRowRef resolves one reference: an in-range index or an option
// name.
func optionMatrixRowRef(ref any, options []optionMatrixOption) (int, bool) {
	if idx, ok := optionMatrixIndexValue(ref, len(options)); ok {
		return idx, true
	}
	name, ok := ref.(string)
	if !ok {
		return 0, false
	}
	for i, o := range options {
		if strings.EqualFold(strings.TrimSpace(name), o.Name) {
			return i, true
		}
	}
	return 0, false
}

// OptionMatrixRecommendedNames returns the names of the recommended options in
// authored order.
func OptionMatrixRecommendedNames(body map[string]any) []string {
	criteria := optionMatrixCriteria(body)
	options := optionMatrixOptions(body, len(criteria))
	var out []string
	for _, idx := range optionMatrixRowIndices(body, options) {
		out = append(out, options[idx].Name)
	}
	return out
}

// optionMatrixColIndex resolves the decisive criterion to its column index, by
// label or by index.
func optionMatrixColIndex(body map[string]any, criteria []optionMatrixCriterion) (int, bool) {
	for _, field := range []string{"decisive_criterion", "highlight_col", "highlight_column"} {
		v, ok := body[field]
		if !ok {
			continue
		}
		if idx, ok := optionMatrixIndexValue(v, len(criteria)); ok {
			return idx, true
		}
		label, ok := v.(string)
		if !ok {
			continue
		}
		for i, c := range criteria {
			if strings.EqualFold(strings.TrimSpace(label), c.Label) {
				return i, true
			}
		}
	}
	return 0, false
}

// optionMatrixIndexValue reads a numeric index in range, or reports false.
func optionMatrixIndexValue(v any, n int) (int, bool) {
	var idx int
	switch t := v.(type) {
	case float64:
		idx = int(t)
	case int:
		idx = t
	case json.Number:
		parsed, err := t.Int64()
		if err != nil {
			return 0, false
		}
		idx = int(parsed)
	default:
		return 0, false
	}
	if idx < 0 || idx >= n {
		return 0, false
	}
	return idx, true
}

// OptionMatrixUnresolvedReferences names each authored highlight reference
// (recommended option / decisive criterion) that matches no option or
// criterion, so validation can say the highlight will not render.
func OptionMatrixUnresolvedReferences(body map[string]any) []string {
	criteria := optionMatrixCriteria(body)
	options := optionMatrixOptions(body, len(criteria))
	var out []string
	for _, field := range optionMatrixRecommendedFields {
		refs, isList := body[field].([]any)
		if !isList {
			if referencePresent(body[field]) {
				if _, ok := optionMatrixRowRef(body[field], options); !ok {
					out = append(out, field)
				}
			}
			continue
		}
		for i, ref := range refs {
			if _, ok := optionMatrixRowRef(ref, options); !ok {
				out = append(out, fmt.Sprintf("%s[%d]", field, i))
			}
		}
	}
	for _, field := range []string{"decisive_criterion", "highlight_col", "highlight_column"} {
		if referencePresent(body[field]) {
			if _, ok := optionMatrixColIndex(map[string]any{field: body[field]}, criteria); !ok {
				out = append(out, field)
			}
		}
	}
	return out
}

// OptionMatrixOutscored reports the recommended option and the option that
// outscores it when another row's summed rank (Harvey or RAG, see
// patterns.TableHighlightScoreRank) is higher (go-slide-creator-n83ml). Rows
// with a text, n/a or unreadable score are not compared. A decisive criterion
// on which the recommendation scores at least as high as every other option
// explains the choice, so it reports nothing then.
func OptionMatrixOutscored(body map[string]any) (recommended, leader string, found bool) {
	criteria := optionMatrixCriteria(body)
	options := optionMatrixOptions(body, len(criteria))
	// A combined recommendation is not one row to outscore.
	rows := optionMatrixRowIndices(body, options)
	if len(rows) != 1 || len(criteria) == 0 {
		return "", "", false
	}
	rec := rows[0]
	scale := strings.ToLower(strField(body, "scale"))
	ranks := make([][]float64, len(options))
	for i, o := range options {
		ranks[i] = optionMatrixRanks(o.Scores, criteria, scale)
	}
	if ranks[rec] == nil {
		return "", "", false
	}
	if col, ok := optionMatrixColIndex(body, criteria); ok {
		wins := true
		for i, r := range ranks {
			if i != rec && r != nil && r[col] > ranks[rec][col] {
				wins = false
			}
		}
		if wins {
			return "", "", false
		}
	}
	best, bestTotal := -1, sumRanks(ranks[rec])
	for i, r := range ranks {
		if i != rec && r != nil && sumRanks(r) > bestTotal+1e-9 {
			best, bestTotal = i, sumRanks(r)
		}
	}
	if best < 0 {
		return "", "", false
	}
	return options[rec].Name, options[best].Name, true
}

// optionMatrixRanks reads one row's scores as ranks, or nil when any cell has
// no order or the row does not score every criterion.
func optionMatrixRanks(scores []json.RawMessage, criteria []optionMatrixCriterion, scale string) []float64 {
	if len(scores) != len(criteria) {
		return nil
	}
	out := make([]float64, len(scores))
	for i, raw := range scores {
		var s patterns.TableHighlightScore
		if json.Unmarshal(raw, &s) != nil {
			return nil
		}
		colScale := firstNonEmpty(criteria[i].Scale, scale)
		r, ok := patterns.TableHighlightScoreRank(s, colScale)
		if !ok {
			return nil
		}
		out[i] = r
	}
	return out
}

func sumRanks(r []float64) float64 {
	var t float64
	for _, v := range r {
		t += v
	}
	return t
}

// referencePresent reports whether an authored reference carries a value: a
// number or a non-blank string.
func referencePresent(v any) bool {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) != ""
	case float64, int, json.Number:
		return true
	case []any:
		return len(t) > 0
	}
	return false
}

// firstPopulatedList returns the first of names that holds a non-empty list.
func firstPopulatedList(body map[string]any, names ...string) string {
	for _, n := range names {
		if raw, ok := body[n].([]any); ok && len(raw) > 0 {
			return n
		}
	}
	return ""
}

// compileOptionMatrixFallback renders a matrix the pattern cannot hold as a
// native table with the recommended row marked (go-slide-creator-et3e3), or,
// when even a table cannot take it (too many columns / rows, or the author
// asked for content), as a content slide, one bullet per option carrying its
// scores labelled by criterion, so the slide still says everything the author
// wrote.
func compileOptionMatrixFallback(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	criteria := optionMatrixCriteria(in.Body)
	options := optionMatrixOptions(in.Body, len(criteria))
	if slide, links, ok := compileOptionMatrixTable(in, criteria, options); ok {
		return slide, links, nil
	}

	bullets := make([]string, 0, len(options))
	for _, o := range options {
		parts := make([]string, 0, len(o.Scores))
		for i, score := range o.Scores {
			label := ""
			if i < len(criteria) {
				label = criteria[i].Label + ": "
			}
			parts = append(parts, label+optionMatrixScoreText(score))
		}
		line := o.Name
		if o.Detail != "" {
			line += " — " + o.Detail
		}
		if len(parts) > 0 {
			line += " (" + strings.Join(parts, "; ") + ")"
		}
		bullets = append(bullets, line)
	}
	return contentFallback(in, "options", bullets)
}

// optionMatrixScoreText renders one raw score for the bullet fallback, unquoting
// a string so the reader sees the value rather than its JSON literal.
func optionMatrixScoreText(score json.RawMessage) string {
	var s string
	if err := json.Unmarshal(score, &s); err == nil {
		return s
	}
	return string(score)
}

// OptionMatrixScoreIssue is one score the matrix cannot draw as written.
type OptionMatrixScoreIssue struct {
	Option, Score int
	OptionName    string
	Criterion     string
	Text          string
	// Length and Limit are set when a text score is too long for its column
	// (Limit is the longest that fits two lines); both are 0 when the score
	// does not read on its scale at all.
	Length, Limit int
}

// OptionMatrixScoreIssues names every score that keeps the matrix from its
// table-highlight visual: a text score longer than the cell holds on two
// lines, or a score its scale cannot read. The option and score indices are the
// positions in the matrix, so validation can address the cell.
func OptionMatrixScoreIssues(body map[string]any) []OptionMatrixScoreIssue {
	criteria := optionMatrixCriteria(body)
	options := optionMatrixOptions(body, len(criteria))
	scale := strings.ToLower(strField(body, "scale"))
	var out []OptionMatrixScoreIssue
	for i, o := range options {
		for j, raw := range o.Scores {
			if j >= len(criteria) {
				break
			}
			cs := firstNonEmpty(criteria[j].Scale, scale)
			text := optionMatrixScoreText(raw)
			issue := OptionMatrixScoreIssue{Option: i, Score: j, OptionName: o.Name, Criterion: criteria[j].Label, Text: text}
			switch {
			case cs == "text" && runeLen(text) > patterns.TableHighlightTextLimit(len(criteria)):
				issue.Length, issue.Limit = runeLen(text), patterns.TableHighlightTextLimit(len(criteria))
				out = append(out, issue)
			case !patterns.TableHighlightScoreReadable(text, cs):
				out = append(out, issue)
			}
		}
	}
	return out
}

// optionMatrixTableBody is the matrix as a table payload: options as rows,
// criteria as columns, the recommended row(s) and decisive column marked.
func optionMatrixTableBody(in Input, criteria []optionMatrixCriterion, options []optionMatrixOption) map[string]any {
	corner := firstNonEmpty(strField(in.Body, "corner_label"), "Option")
	headers := []any{corner}
	for _, c := range criteria {
		headers = append(headers, c.Label)
	}
	rows := make([]any, 0, len(options))
	for _, o := range options {
		name := o.Name
		if o.Detail != "" {
			name += "\n" + o.Detail
		}
		row := []any{name}
		for _, score := range o.Scores {
			row = append(row, optionMatrixScoreText(score))
		}
		rows = append(rows, row)
	}
	body := map[string]any{"headers": headers, "rows": rows}
	alignments := []any{"left"}
	for i := 0; i < len(criteria); i++ {
		alignments = append(alignments, "center")
	}
	body["column_alignments"] = alignments
	if idx := optionMatrixRowIndices(in.Body, options); len(idx) > 0 {
		refs := make([]any, len(idx))
		for i, r := range idx {
			refs[i] = float64(r)
		}
		body["highlight_rows"] = refs
	}
	if col, ok := optionMatrixColIndex(in.Body, criteria); ok {
		body["highlight_column"] = float64(col + 1)
	}
	return body
}

// compileOptionMatrixTable compiles the matrix to the table kind's native table
// when one can hold it: every option scored once per criterion, no wider than
// the table's column limit, and the author did not ask for content bullets.
func compileOptionMatrixTable(in Input, criteria []optionMatrixCriterion, options []optionMatrixOption) (*deckinput.SlideInput, []SourceLink, bool) {
	if in.wantsContent() || !optionMatrixTableHolds(criteria, options) {
		return nil, nil, false
	}
	tin := in
	tin.Body = optionMatrixTableBody(in, criteria, options)
	slide, links, err := CompileTable(tin)
	if err != nil || slide == nil || slide.ShapeGrid == nil {
		return nil, nil, false
	}
	// The table's links address its own fields; the matrix's authored ones are
	// its criteria and options.
	kept := links[:0]
	for _, l := range links {
		switch l.SemanticPath {
		case in.semSlide() + ".headers":
			l.SemanticPath = in.semSlide() + "." + listFieldOr(in.Body, "criteria", "columns")
		case in.semSlide() + ".rows":
			l.SemanticPath = in.semSlide() + "." + listFieldOr(in.Body, "options", "rows")
		}
		kept = append(kept, l)
	}
	return slide, kept, true
}

func listFieldOr(body map[string]any, a, b string) string {
	if f := firstPopulatedList(body, a, b); f != "" {
		return f
	}
	return a
}

// optionMatrixTableHolds reports whether a native table can take the matrix: at
// least one option, every option scored once per criterion, and no wider or
// taller than the table's own limits (the option column counts as one).
func optionMatrixTableHolds(criteria []optionMatrixCriterion, options []optionMatrixOption) bool {
	if len(criteria) == 0 || len(options) == 0 || len(criteria)+1 > TableMaxColumns || len(options)+1 > TableMaxRows {
		return false
	}
	for _, o := range options {
		if len(o.Scores) != len(criteria) {
			return false
		}
	}
	return true
}

// OptionMatrixFallsBackToTable reports whether a matrix the pattern refuses
// compiles to a native table (with the recommended row marked) rather than a
// scored bullet list, so validation names the fallback the slide really gets.
func OptionMatrixFallsBackToTable(body map[string]any) bool {
	criteria := optionMatrixCriteria(body)
	return optionMatrixTableHolds(criteria, optionMatrixOptions(body, len(criteria)))
}
