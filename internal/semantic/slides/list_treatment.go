package slides

import (
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// List treatments (go-slide-creator-hlzxw). A list of lead-and-support items
// was one component, the dotted or numbered rows, for every count and length:
// round 4's judge found it on 40-60% of the slides of four decks. The list
// kinds (plain_list, executive_summary) now choose how the items are drawn from
// the items themselves:
//
//   - every lead opens with a figure: a stat-led list (the metric-list pattern);
//   - four or five short items: a card grid (exec-summary, layout cards);
//   - otherwise rows (exec-summary, numbered or dotted), which stack the support
//     under the lead for two or three long items.
//
// The treatment of the previous slide is known to the compiler (Input.PrevList):
// two list slides in a row never draw the same treatment when another one holds
// the content.
const (
	listStat  = "stat"
	listCards = "cards"
	listRows  = "rows"
)

const (
	// cardLeadMax and cardSupportMax are the longest lead and support a card
	// holds; past them the items are sentences and read as rows.
	cardLeadMax    = 50
	cardSupportMax = 130
	// statDetailMax is the longest detail of a stat row (metric-list holds 98
	// characters of detail with four items).
	statDetailMax  = 98
	listLabelMax   = 60
	listFigureMax  = 12
	statMinItems   = 3
	statMaxItems   = 4
	cardMinItems   = 4
	metricListName = "metric-list"
)

// listFigureRe matches the figure a lead opens with: an optional currency code
// or sign, the digits, and an optional unit mark.
var listFigureRe = regexp.MustCompile(`^((?:EUR|USD|GBP|SEK|NOK|DKK|CHF)\s)?[~≈<>+\-−]?[€$£]?\d[\d.,]*(?:\s?(?:%|pp|bn|m|k|M|B|K|x|×)\b|%)?`)

// leadFigure splits a lead into its opening figure and the rest, ok only when
// both are present and the figure is not a bare year.
func leadFigure(lead string) (figure, rest string, ok bool) {
	lead = strings.TrimSpace(lead)
	m := listFigureRe.FindString(lead)
	if m == "" || utf8.RuneCountInString(m) > listFigureMax {
		return "", "", false
	}
	rest = strings.TrimSpace(lead[len(m):])
	figure = strings.TrimSpace(m)
	if rest == "" || len(figure) == 4 && (strings.HasPrefix(figure, "19") || strings.HasPrefix(figure, "20")) {
		return "", "", false
	}
	if next, _ := utf8.DecodeRuneInString(lead[len(m):]); next != ' ' && next != ',' && next != ':' && next != '-' && next != '–' {
		return "", "", false // "3D printing", "61%of": the figure is part of a word
	}
	return figure, strings.TrimLeft(rest, ",:-– "), true
}

// listChoice is one drawn treatment of a list.
type listChoice struct {
	Treatment string
	Pattern   string
	Field     string // the pattern values field the items live in
	Values    json.RawMessage
	Overrides json.RawMessage
}

// listFamily is the look the audience sees: the dotted and numbered rows are one.
func listFamily(treatment string) string {
	switch treatment {
	case listStat, listCards:
		return treatment
	}
	return listRows
}

// ListTreatmentOf names the list treatment a compiled slide draws, or "".
func ListTreatmentOf(slide *deckinput.SlideInput) string {
	if slide == nil || slide.Pattern == nil {
		return ""
	}
	switch slide.Pattern.Name {
	case metricListName:
		return listStat
	case cardGridName:
		return listCards
	case execSummaryPattern:
		var ovr struct {
			Layout string `json:"layout"`
		}
		_ = json.Unmarshal(slide.Pattern.Overrides, &ovr)
		if ovr.Layout == "cards" {
			return listCards
		}
		return listRows
	}
	return ""
}

func shortItems(points []execSummaryPoint) bool {
	for _, p := range points {
		// A card carries a lead and its support; lead-only points read as rows.
		if p.Support == "" || utf8.RuneCountInString(p.Lead) > cardLeadMax || utf8.RuneCountInString(p.Support) > cardSupportMax {
			return false
		}
	}
	return true
}

func valid(name string, values, overrides json.RawMessage) bool {
	return deckinput.ValidatePattern(&deckinput.PatternInput{Name: name, Values: values, Overrides: overrides}, patterns.Default()) == nil
}

// statChoice draws figure-led points as the metric-list pattern, when every
// lead opens with a figure and the text fits its budgets.
func statChoice(points []execSummaryPoint) (listChoice, bool) {
	if len(points) < statMinItems || len(points) > statMaxItems {
		return listChoice{}, false
	}
	type item struct {
		Value  string `json:"value"`
		Label  string `json:"label"`
		Detail string `json:"detail,omitempty"`
	}
	items := make([]item, len(points))
	for i, p := range points {
		fig, rest, ok := leadFigure(p.Lead)
		if !ok || utf8.RuneCountInString(rest) > listLabelMax || utf8.RuneCountInString(p.Support) > statDetailMax {
			return listChoice{}, false
		}
		items[i] = item{Value: fig, Label: rest, Detail: p.Support}
	}
	values, err := json.Marshal(map[string]any{"items": items})
	if err != nil || !valid(metricListName, values, nil) {
		return listChoice{}, false
	}
	return listChoice{Treatment: listStat, Pattern: metricListName, Field: "items", Values: values}, true
}

// cardsChoice draws four or five short points as a card grid.
func cardsChoice(points []execSummaryPoint, bottom string, plain bool) (listChoice, bool) {
	if len(points) < cardMinItems || len(points) > execSummaryMaxPoints || !shortItems(points) {
		return listChoice{}, false
	}
	values, err := json.Marshal(execSummaryValues{Points: points, BottomLine: bottom})
	if err != nil {
		return listChoice{}, false
	}
	overrides := json.RawMessage(`{"layout":"cards"}`)
	if plain {
		overrides = json.RawMessage(`{"layout":"cards","marker":"dot"}`)
	}
	if !valid(execSummaryPattern, values, overrides) {
		return listChoice{}, false
	}
	return listChoice{Treatment: listCards, Pattern: execSummaryPattern, Field: "points", Values: values, Overrides: overrides}, true
}

// rowsChoice draws three to five points as the exec-summary rows.
func rowsChoice(points []execSummaryPoint, bottom string, plain bool) (listChoice, bool) {
	if len(points) < execSummaryMinPoints || len(points) > execSummaryMaxPoints {
		return listChoice{}, false
	}
	values, err := json.Marshal(execSummaryValues{Points: points, BottomLine: bottom})
	if err != nil {
		return listChoice{}, false
	}
	var overrides json.RawMessage
	if plain {
		// An open list: accent dots, no numbers and no rules, so a plain list does
		// not read as the numbered executive summary (go-slide-creator-amj2v).
		overrides = json.RawMessage(`{"marker":"dot"}`)
	}
	if !valid(execSummaryPattern, values, overrides) {
		return listChoice{}, false
	}
	return listChoice{Treatment: listRows, Pattern: execSummaryPattern, Field: "points", Values: values, Overrides: overrides}, true
}

// chooseList picks the treatment of a list: the first candidate in preference
// order that the content fits and that does not repeat the previous slide's
// treatment; the first that fits when all of them would. A plain list prefers
// stat, then cards, then rows. An executive summary prefers its numbered rows
// (answer-first lines are what the kind is) and takes the others only to avoid
// repeating the previous slide's rows. A bottom line (an executive summary's
// ask) keeps the stat treatment out, which has no band for it.
func chooseList(points []execSummaryPoint, bottom string, plain bool, prev string) (listChoice, bool) {
	var stat, cards, rows []listChoice
	if c, ok := statChoice(points); ok && bottom == "" {
		stat = append(stat, c)
	}
	if c, ok := cardsChoice(points, bottom, plain); ok {
		cards = append(cards, c)
	}
	if c, ok := rowsChoice(points, bottom, plain); ok {
		rows = append(rows, c)
	}
	var fits []listChoice
	if plain {
		fits = append(append(stat, cards...), rows...)
	} else {
		fits = append(append(rows, stat...), cards...)
	}
	for _, c := range fits {
		if prev == "" || listFamily(c.Treatment) != listFamily(prev) {
			return c, true
		}
	}
	if len(fits) > 0 {
		return fits[0], true
	}
	return listChoice{}, false
}
