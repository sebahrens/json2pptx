package slides

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// List kinds on a template's own Title + Content layout
// (go-slide-creator-fdjlj, -x6csu).
//
// A next-steps list of plain actions, an agenda with no marked section and a
// checklist with no states are, in substance, a bulleted list. Where the
// template has a content layout with one body placeholder, they render into
// it in the template's own paragraph style instead of as drawn rows. What only
// the drawn pattern shows (an owner and a date column, a highlighted current
// section, a done/open/blocked state) has no place in a bullet, so a slide that
// carries one keeps its pattern.

// authoredStepMarker is a step number an author typed before the action: "2. ",
// "2) ", "2: " or "Step 2: ". A bare number opening the sentence has no
// punctuation after it and stays.
var authoredStepMarker = regexp.MustCompile(`(?i)^\s*(?:step\s*)?\d+\s*[.):]\s+`)

// withoutStepMarker is an action less the step number typed before it; the
// sentence it opens starts with a capital again ("Step 4: sign" is "Sign").
func withoutStepMarker(action string) string {
	rest := authoredStepMarker.ReplaceAllString(action, "")
	if rest == action || rest == "" {
		return action
	}
	r, size := utf8.DecodeRuneInString(rest)
	return string(unicode.ToUpper(r)) + rest[size:]
}

// nextStepsSlots maps plain actions, then the decisions requested, onto the
// body slot as one list.
func nextStepsSlots(in Input) ([]slotField, int, bool) {
	v := nextStepsPayload(in.Body)
	if len(v.Actions) == 0 || NextStepsDecisionLed(in.Body) || len(v.DecisionDetails) > 0 {
		return nil, 0, false
	}
	bullets := make([]string, 0, len(v.Actions))
	for _, a := range v.Actions {
		if a.Owner != "" || a.Date != "" {
			return nil, 0, false
		}
		bullets = append(bullets, a.Action)
	}
	// The steps are an order, as the drawn rows number them: typed "N. "
	// prefixes become the placeholder's auto-numbering instead of dashes
	// (go-slide-creator-ymvem). The headed decisions group keeps its bullets.
	numbered := bullets
	if len(v.Decisions) == 0 && len(bullets) >= 2 {
		numbered = make([]string, len(bullets))
		for i, b := range bullets {
			// The list numbers the steps itself: a number the author typed
			// ("2. Confirm", "Step 4: Sign") would print beside it
			// (go-slide-creator-3om4i). "3 plants move" is no marker.
			numbered[i] = fmt.Sprintf("%d. %s", i+1, withoutStepMarker(b))
		}
	}
	f := slotField{Slot: "body", Sem: "." + NextStepsActionsField(in.Body), Bullets: numbered}
	if len(v.Decisions) > 0 {
		// The decisions requested sit under their own bold header, as the
		// drawn slide's band does.
		f.Groups = []deckinput.BulletGroupInput{
			{Bullets: bullets},
			{Header: firstNonEmpty(v.DecisionsLabel, "Decisions requested"), Bullets: v.Decisions},
		}
		f.Bullets = nil
		f.ExtraSem = []string{"." + NextStepsDecisionsField(in.Body)}
	}
	return listFields(f)
}

// nextStepsDrawnHolds reports plain next steps the drawn rows hold. They stay
// drawn unless the author names a layout: a few one-line steps fill a third of
// a native body frame (warm-coral: six steps end at half height), where the
// rows number them large and span the page (go-slide-creator-ymvem). A payload
// the rows cannot hold (a seventh step, an action past their line length) is
// the list's.
func nextStepsDrawnHolds(body map[string]any) bool { return NextStepsDegradeReason(body) == "" }

// agendaSlots maps the sections onto the body slot. A marked current section
// is a highlight only the drawn agenda has.
func agendaSlots(in Input) ([]slotField, int, bool) {
	sections := AgendaSections(in.Body)
	if len(sections) < 2 || AgendaCurrentIndex(in.Body, sections) > 0 || AgendaUnresolvedCurrent(in.Body) != "" {
		return nil, 0, false
	}
	f := slotField{Slot: "body", Sem: "." + agendaSectionsField(in.Body)}
	subtitled := false
	for _, s := range sections {
		f.Bullets = append(f.Bullets, s.Title)
		subtitled = subtitled || s.Subtitle != ""
	}
	if subtitled {
		// A section's subtitle is the line under its bold title.
		f.Bullets = nil
		for _, s := range sections {
			g := deckinput.BulletGroupInput{Header: s.Title}
			if s.Subtitle != "" {
				g.Bullets = []string{s.Subtitle}
			}
			f.Groups = append(f.Groups, g)
		}
	}
	return listFields(f)
}

// AgendaSubtitledKind is the catalog key of an agenda with more subtitled
// sections than the drawn rows hold, bound to a plain content layout.
const AgendaSubtitledKind = "agenda_subtitled"

// agendaDrawnSubtitledMax is how many sections with subtitles the drawn
// agenda keeps them for; past it the subtitles are left off with a blocking
// BODY_TOO_LONG on the shipped templates (go-slide-creator-1m4sv).
const agendaDrawnSubtitledMax = 5

// AgendaSubtitledOverDrawn reports an agenda whose subtitled sections are more
// than the drawn rows hold.
func AgendaSubtitledOverDrawn(body map[string]any) bool {
	sections := AgendaSections(body)
	if len(sections) <= agendaDrawnSubtitledMax {
		return false
	}
	for _, s := range sections {
		if s.Subtitle != "" {
			return true
		}
	}
	return false
}

// agendaSubtitledSlots is agendaSlots for the agenda the drawn rows cannot
// hold.
func agendaSubtitledSlots(in Input) ([]slotField, int, bool) {
	if !AgendaSubtitledOverDrawn(in.Body) {
		return nil, 0, false
	}
	return agendaSlots(in)
}

// checklistSlots maps a checklist with no states onto the body slot: each
// requirement, with its detail after a dash.
func checklistSlots(in Input) ([]slotField, int, bool) {
	raw, _ := in.Body["items"].([]any)
	if len(raw) == 0 {
		return nil, 0, false
	}
	var groups []deckinput.BulletGroupInput
	detailed := false
	bullets := make([]string, 0, len(raw))
	for _, e := range raw {
		m, isMap := e.(map[string]any)
		if !isMap {
			s, isString := e.(string)
			if !isString || strings.TrimSpace(s) == "" {
				return nil, 0, false
			}
			bullets = append(bullets, strings.TrimSpace(s))
			groups = append(groups, deckinput.BulletGroupInput{Header: strings.TrimSpace(s)})
			continue
		}
		if strField(m, "state") != "" || strField(m, "status") != "" {
			return nil, 0, false
		}
		label := firstNonEmpty(strField(m, "label"), strField(m, "title"), strField(m, "text"), strField(m, "item"))
		if label == "" {
			return nil, 0, false
		}
		g := deckinput.BulletGroupInput{Header: label}
		if detail := firstNonEmpty(strField(m, "detail"), strField(m, "description")); detail != "" {
			g.Bullets, detailed = []string{detail}, true
		}
		groups = append(groups, g)
		bullets = append(bullets, label)
	}
	if detailed {
		// Each requirement is a bold header over its detail.
		return listFields(slotField{Slot: "body", Sem: ".items", Groups: groups})
	}
	return listFields(slotField{Slot: "body", Sem: ".items", Bullets: bullets})
}

// closingAsksSlots maps a closing slide's asks onto the body slot as one list,
// the subtitle as the paragraph above them.
func closingAsksSlots(in Input) ([]slotField, int, bool) {
	bullets, field := closingBullets(in.Body)
	if len(bullets) == 0 {
		return nil, 0, false
	}
	f := slotField{Slot: "body", Sem: "." + field, Bullets: bullets}
	if subtitle := strField(in.Body, "subtitle"); subtitle != "" {
		f.Text, f.ExtraSem = subtitle, []string{".subtitle"}
	}
	return listFields(f)
}

// listFields is the one body field a list kind binds, or no binding when the
// list is over the body word budget: the drawn rows hold it, the body
// placeholder would be a text wall (go-slide-creator-vy4az).
func listFields(f slotField) ([]slotField, int, bool) {
	fs := []slotField{f}
	if overWordBudget(fs) {
		return nil, 0, false
	}
	return fs, 0, true
}
