package slides

import (
	"strings"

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
	f := slotField{Slot: "body", Sem: "." + NextStepsActionsField(in.Body), Bullets: bullets}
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
	return []slotField{f}, 0, true
}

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
	return []slotField{f}, 0, true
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
		return []slotField{{Slot: "body", Sem: ".items", Groups: groups}}, 0, true
	}
	return []slotField{{Slot: "body", Sem: ".items", Bullets: bullets}}, 0, true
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
	return []slotField{f}, 0, true
}
