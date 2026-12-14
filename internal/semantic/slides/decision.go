package slides

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// Decision slides (go-slide-creator-4ndv).
//
// The ask is the slide a board deck exists for, and it compiled to the plainest
// page in the deck: a bold paragraph and a column of dashes. The options now
// take a numbered visual and the recommendation takes the callout band beneath
// it, which is where the ask belongs.

const (
	// decisionMinSteps / decisionMaxSteps mirror numbered-step-strip's bounds.
	decisionMinSteps = 3
	decisionMaxSteps = 6
	// decisionLabelMax / decisionDetailMax mirror its text budgets.
	decisionLabelMax  = 60
	decisionDetailMax = 180
	// decisionPairCardBodyMax is card-grid's body budget, used for the
	// two-option treatment.
	decisionPairCardBodyMax = 300
	// decisionPairHeaderMax is card-grid's header budget.
	decisionPairHeaderMax = 80
	// decisionMaxCards is the most options the card treatment takes: past the
	// strip's six, card-grid arranges 7–12 over several rows (7 as 4 + 3).
	decisionMaxCards = 12
	// decisionGridCardBodyMax is the body budget of a card once the cards
	// take several rows.
	decisionGridCardBodyMax = 160
	// decisionSideBySideBodyMax is the body budget of a card in a row of three
	// or four options.
	decisionSideBySideBodyMax = decisionDetailMax
	// decisionSideBySideBodyMin is the shortest detail a card in a row of three
	// or four carries. Shorter details leave each card a large, mostly empty
	// block (INPUT.SPARSE_FILL: text under 20% of a box over 10% of the slide),
	// so the options keep the numbered strip, whose rows hug their text.
	decisionSideBySideBodyMin = 80
)

// decisionOption is one resolved option: what it is, and what it means.
type decisionOption struct {
	Label       string
	Detail      string
	Recommended bool
}

// decisionStep is one numbered-step-strip step.
type decisionStep struct {
	Label       string `json:"label"`
	Body        string `json:"body,omitempty"`
	Recommended bool   `json:"recommended,omitempty"`
}

// decisionStripValues is the numbered-step-strip pattern's values object.
type decisionStripValues struct {
	Style string         `json:"style,omitempty"`
	Steps []decisionStep `json:"steps"`
}

// decisionCard is one card-grid cell.
type decisionCard struct {
	Header      string `json:"header"`
	Body        string `json:"body"`
	Recommended bool   `json:"recommended,omitempty"`
}

// decisionCardValues is the card-grid pattern's values object.
type decisionCardValues struct {
	Columns int            `json:"columns,omitempty"`
	Rows    int            `json:"rows,omitempty"`
	Cells   []decisionCard `json:"cells"`
}

// decisionCardOverrides carries the numbered badge style.
type decisionCardOverrides struct {
	Style string `json:"style,omitempty"`
}

// CompileDecision compiles a decision slide. Three to six options become a
// numbered step strip; exactly two, or seven to twelve, each with a detail,
// become cards (card-grid arranges any count: 7 as 4 + 3); anything else keeps
// the content slide this kind has always produced.
// Whichever visual it reaches, the recommendation takes the callout band
// beneath it.
func CompileDecision(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	options := DecisionOptions(in.Body)
	if in.wantsContent() {
		return compileDecisionContent(in)
	}
	switch DecisionPattern(in.Body) {
	case "numbered-step-strip":
		return compileDecisionStrip(in, options)
	case "card-grid":
		return compileDecisionCards(in, options)
	default:
		return compileDecisionContent(in)
	}
}

// compileDecisionStrip emits the numbered options with the ask beneath them.
func compileDecisionStrip(in Input, options []decisionOption) (*deckinput.SlideInput, []SourceLink, error) {
	options = decisionTaggable(options)
	steps := make([]decisionStep, 0, len(options))
	for _, o := range options {
		steps = append(steps, decisionStep{Label: o.Label, Body: o.Detail, Recommended: o.Recommended})
	}
	encoded, err := json.Marshal(decisionStripValues{Style: "stacked-box", Steps: steps})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal numbered-step-strip values: %w", err)
	}
	return decisionPatternSlide(in, "numbered-step-strip", encoded, nil)
}

// compileDecisionCards emits two options side by side. The soft-card surface
// beats the numbered badge here: with two cards the badge style renders bare
// numbers over unfilled text and the slide reads as half-empty, while the
// surface makes them two panels to weigh against each other.
func compileDecisionCards(in Input, options []decisionOption) (*deckinput.SlideInput, []SourceLink, error) {
	options = decisionTaggable(options)
	cells := make([]decisionCard, 0, len(options))
	for _, o := range options {
		cells = append(cells, decisionCard{Header: o.Label, Body: o.Detail, Recommended: o.Recommended})
	}
	values := decisionCardValues{Columns: len(cells), Rows: 1, Cells: cells}
	if len(cells) > 2 {
		// Past the pair the pattern arranges the cards from their count.
		values = decisionCardValues{Cells: cells}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return nil, nil, fmt.Errorf("marshal card-grid values: %w", err)
	}
	overrides, err := json.Marshal(decisionCardOverrides{Style: "soft-card"})
	if err != nil {
		return nil, nil, fmt.Errorf("marshal card-grid overrides: %w", err)
	}
	return decisionPatternSlide(in, "card-grid", encoded, overrides)
}

// decisionPatternSlide assembles a pattern slide with the recommendation in the
// callout band. The band is the ask's place: it is the one line the room has to
// leave with, and both patterns draw it below their own content.
func decisionPatternSlide(in Input, pattern string, values, overrides json.RawMessage) (*deckinput.SlideInput, []SourceLink, error) {
	slide := &deckinput.SlideInput{SlideType: "content", LayoutID: "blank-title"}
	links := titleLink(slide, in)
	slide.Pattern = &deckinput.PatternInput{Name: pattern, Values: values, Overrides: overrides}
	links = append(links, SourceLink{
		RawPath:      in.rawSlide() + ".pattern.values",
		SemanticPath: in.semSlide() + ".options",
	})
	rec, dropped := SplitConclusion(strField(in.Body, "recommendation"), firstNonEmpty(in.Takeaway, strField(in.Body, "takeaway")))
	field := "recommendation"
	if strField(in.Body, field) == "" {
		field = "takeaway"
	}
	if rec == "" {
		// A combined recommendation with no authored ask still says, in one
		// line, that the marked options go together (go-slide-creator-3hcw6).
		rec, field = CombinedRecommendation(decisionRecommendedLabels(DecisionOptions(in.Body))), "options"
	}
	if rec != "" {
		slide.Pattern.Callout = &patterns.PatternCallout{Text: rec, Emphasis: "bold"}
		links = append(links, SourceLink{
			RawPath:      in.rawSlide() + ".pattern.callout.text",
			SemanticPath: in.semSlide() + "." + field,
		})
	}
	// One conclusion band per slide: a takeaway beside the recommendation goes
	// to the speaker notes, not a second band (go-slide-creator-zvu7c).
	keepDroppedTakeaway(slide, dropped)
	return slide, links, nil
}

// compileDecisionContent is the content slide this kind has always produced: a
// title, the recommendation as a lead-in body paragraph, and the options as
// supporting bullets. It is what a payload outside the visuals' bounds gets,
// and it always renders.
func compileDecisionContent(in Input) (*deckinput.SlideInput, []SourceLink, error) {
	slide := &deckinput.SlideInput{SlideType: "content"}
	var links []SourceLink

	if in.Title != "" {
		idx := appendContent(slide, textContent("title", in.Title))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".title",
		})
	}

	recommendation := strField(in.Body, "recommendation")
	options := decisionOptionLines(decisionTaggable(DecisionOptions(in.Body)))

	switch {
	case recommendation != "" && len(options) > 0:
		idx := appendContent(slide, bodyAndBulletsContent("body", recommendation, options))
		links = append(links,
			SourceLink{
				RawPath:      fmt.Sprintf("%s.content[%d].body_and_bullets_value.body", in.rawSlide(), idx),
				SemanticPath: in.semSlide() + ".recommendation",
			},
			SourceLink{
				RawPath:      fmt.Sprintf("%s.content[%d].body_and_bullets_value.bullets", in.rawSlide(), idx),
				SemanticPath: in.semSlide() + ".options",
			},
		)
	case len(options) > 0:
		idx := appendContent(slide, bulletsContent("body", options))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].bullets_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".options",
		})
	case recommendation != "":
		idx := appendContent(slide, textContent("body", recommendation))
		links = append(links, SourceLink{
			RawPath:      fmt.Sprintf("%s.content[%d].text_value", in.rawSlide(), idx),
			SemanticPath: in.semSlide() + ".recommendation",
		})
	}

	links = append(links, applyTakeaway(slide, in)...)
	return slide, links, nil
}

// decisionTaggable returns the options with the RECOMMENDED tag cleared when
// every option carries it: a tag on all of them marks nothing, and the ask
// band already says the options go together (round-2 judge, s10: four bars
// each tagged RECOMMENDED).
func decisionTaggable(options []decisionOption) []decisionOption {
	if len(options) < 2 || len(decisionRecommendedLabels(options)) < len(options) {
		return options
	}
	out := make([]decisionOption, len(options))
	copy(out, options)
	for i := range out {
		out[i].Recommended = false
	}
	return out
}

// decisionOptionLines renders the options as bullet text, keeping each detail
// with the option it belongs to.
func decisionOptionLines(options []decisionOption) []string {
	out := make([]string, 0, len(options))
	for _, o := range options {
		line := o.Label
		if o.Recommended {
			line = "Recommended: " + line
		}
		if o.Detail != "" {
			line += " — " + o.Detail
		}
		out = append(out, line)
	}
	return out
}

// DecisionOptions resolves a decision payload's options. An option is a string
// ("Label", "Label | detail" or "Label — detail") or an object carrying a label
// and optionally what it means. Entries with no label are dropped.
func DecisionOptions(body map[string]any) []decisionOption {
	raw, ok := firstList(body, "options", "choices", "alternatives")
	if !ok {
		return nil
	}
	out := decisionOptionEntries(raw)
	for _, idx := range decisionRecommendedRefs(body["recommended"], out) {
		if idx >= 0 {
			out[idx].Recommended = true
		}
	}
	return out
}

// decisionOptionEntries reads the option list's usable entries.
func decisionOptionEntries(raw []any) []decisionOption {
	var out []decisionOption
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			if o, valid := decisionOptionFromString(t); valid {
				out = append(out, o)
			}
		case map[string]any:
			label := firstNonEmpty(strField(t, "label"), strField(t, "title"), strField(t, "name"), strField(t, "option"))
			if label == "" {
				continue
			}
			recommended, _ := t["recommended"].(bool)
			out = append(out, decisionOption{
				Label:       label,
				Detail:      firstNonEmpty(strField(t, "detail"), strField(t, "description"), strField(t, "body"), strField(t, "summary")),
				Recommended: recommended,
			})
		}
	}
	return out
}

// decisionRecommendedRefs resolves the slide-level recommended field — an
// option label, a 0-based index, or a list of either — to option indices, one
// per reference, -1 for a reference that matches no option. It is the list
// form of marking options recommended: true, for a recommendation that
// combines several of them (go-slide-creator-3hcw6).
func decisionRecommendedRefs(v any, options []decisionOption) []int {
	var out []int
	for _, ref := range optionMatrixReferences(v) {
		idx := -1
		if i, ok := optionMatrixIndexValue(ref, len(options)); ok {
			idx = i
		} else if name, isString := ref.(string); isString {
			for i, o := range options {
				if strings.EqualFold(strings.TrimSpace(name), o.Label) {
					idx = i
					break
				}
			}
		}
		out = append(out, idx)
	}
	return out
}

// DecisionUnresolvedRecommended returns the paths under the slide of each
// recommended reference that matches no option ("recommended",
// "recommended[1]").
func DecisionUnresolvedRecommended(body map[string]any) []string {
	_, isList := body["recommended"].([]any)
	var out []string
	for i, idx := range decisionRecommendedRefs(body["recommended"], DecisionOptions(body)) {
		switch {
		case idx >= 0:
		case isList:
			out = append(out, fmt.Sprintf("recommended[%d]", i))
		default:
			out = append(out, "recommended")
		}
	}
	return out
}

// DecisionRecommendedCount returns how many options are recommended, by their
// own recommended flag or the slide-level recommended field.
func DecisionRecommendedCount(body map[string]any) int {
	return len(decisionRecommendedLabels(DecisionOptions(body)))
}

func decisionRecommendedLabels(options []decisionOption) []string {
	var out []string
	for _, o := range options {
		if o.Recommended {
			out = append(out, o.Label)
		}
	}
	return out
}

// CombinedRecommendation is the band a recommendation of two or more options
// takes when the author wrote none: it names every recommended option. One
// option (or none) yields "", which keeps the single-recommendation slide as
// it has always rendered.
func CombinedRecommendation(names []string) string {
	if len(names) < 2 {
		return ""
	}
	return "Recommended: " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// decisionOptionFromString splits an option written as one line.
func decisionOptionFromString(s string) (decisionOption, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return decisionOption{}, false
	}
	for _, sep := range []string{" | ", " — ", " - "} {
		if label, detail, found := strings.Cut(s, sep); found {
			return decisionOption{Label: strings.TrimSpace(label), Detail: strings.TrimSpace(detail)}, true
		}
	}
	return decisionOption{Label: s}, true
}

// decisionStripFits reports whether the options fit the numbered step strip.
func decisionStripFits(options []decisionOption) bool {
	if len(options) < decisionMinSteps || len(options) > decisionMaxSteps {
		return false
	}
	for _, o := range options {
		if runeLen(o.Label) > decisionLabelMax || runeLen(o.Detail) > decisionDetailMax {
			return false
		}
	}
	return true
}

// decisionSideBySideFits reports whether three or four options each carry a
// detail short enough for one row of cards: options are weighed against each
// other side by side, and the grey numbered rows are left to the plan
// (process) and the exec summary so a deck does not repeat one component
// (go-slide-creator-amj2v). Past that, without details, or with details too
// short to fill a card (decisionSideBySideBodyMin), the strip stays.
func decisionSideBySideFits(options []decisionOption) bool {
	if len(options) < 3 || len(options) > 4 {
		return false
	}
	for _, o := range options {
		if runeLen(o.Detail) < decisionSideBySideBodyMin || runeLen(o.Label) > decisionLabelMax || runeLen(o.Detail) > decisionSideBySideBodyMax {
			return false
		}
	}
	return true
}

// decisionCardsFit reports whether the options fit the card treatment: a pair,
// or the 7–12 the strip cannot hold. Every card needs a detail: card-grid
// requires a body, and a card with a heading and a blank space beneath it
// reads as missing data.
func decisionCardsFit(options []decisionOption) bool {
	n := len(options)
	if n != 2 && (n <= decisionMaxSteps || n > decisionMaxCards) {
		return false
	}
	bodyMax := decisionPairCardBodyMax
	if n > 2 {
		bodyMax = decisionGridCardBodyMax
	}
	for _, o := range options {
		if o.Detail == "" || runeLen(o.Label) > decisionPairHeaderMax || runeLen(o.Detail) > bodyMax {
			return false
		}
	}
	return true
}

// DecisionPattern returns the pattern a decision payload compiles to, or ""
// when it keeps the content slide.
func DecisionPattern(body map[string]any) string {
	options := DecisionOptions(body)
	switch {
	case decisionSideBySideFits(options):
		return "card-grid"
	case decisionStripFits(options):
		return "numbered-step-strip"
	case decisionCardsFit(options):
		return "card-grid"
	default:
		return ""
	}
}

// DecisionOverBudget explains why the options cannot take a visual, or "" when
// they can (or when there are none to place).
func DecisionOverBudget(body map[string]any) string {
	options := DecisionOptions(body)
	if len(options) == 0 || DecisionPattern(body) != "" {
		return ""
	}
	switch {
	case len(options) == 1:
		return "has one option; a decision slide needs at least two to be a choice"
	case len(options) == 2:
		return "has two options and one of them says only what it is called; give both a detail for the two-card treatment"
	case len(options) > decisionMaxCards:
		return fmt.Sprintf("has %d options; the numbered strip holds %d and the cards %d", len(options), decisionMaxSteps, decisionMaxCards)
	case len(options) > decisionMaxSteps:
		return fmt.Sprintf("has %d options, past the numbered strip's %d; they become cards when each has a detail of at most %d characters and a label of at most %d", len(options), decisionMaxSteps, decisionGridCardBodyMax, decisionPairHeaderMax)
	}
	for i, o := range options {
		switch {
		case runeLen(o.Label) > decisionLabelMax:
			return fmt.Sprintf("option %d's label is %d characters; a step holds %d", i+1, runeLen(o.Label), decisionLabelMax)
		case runeLen(o.Detail) > decisionDetailMax:
			return fmt.Sprintf("option %d's detail is %d characters; a step holds %d", i+1, runeLen(o.Detail), decisionDetailMax)
		}
	}
	return ""
}
