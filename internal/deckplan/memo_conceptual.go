package deckplan

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Conceptual memo sections (go-slide-creator-h4kyd): a section of list entries
// with no figures is routed by what the list is, not drafted as a
// big_statement "with its number" that the memo does not have.

var (
	memoSequenceCue = regexp.MustCompile(`(?i)\b(?:steps?|process|phases?|stages?|journey|workflow|how we get there|how it works|approach)\b`)
	memoStepLead    = regexp.MustCompile(`(?i)^(?:phase|step|stage)\s*\d{1,2}\s*[,:.\-–—]?\s*`)
	memoLayerCue    = regexp.MustCompile(`(?i)\b(?:layers?|tiers?|levels?|stack|building blocks)\b`)
	memoRoleCue     = regexp.MustCompile(`(?i)\b(?:who decides|decision rights|roles?|governance|responsibilit\w*|accountabilit\w*|who does)\b`)
	memoNameDesc    = regexp.MustCompile(`^([^:]{2,45}):\s+(.+)$`)
	memoRoleVerb    = regexp.MustCompile(`^(.{3,}?)\s+((?:decides?|owns?|approves?|chairs?|reviews?|settles?|agrees?|sets?|are accountable|is accountable|accountable)\b.*)$`)
)

// memoRoleSplit splits "<who> <decides/owns/approves…> <what>" at the first
// such verb outside parentheses, so a role described in a bracket ("A Design
// Authority (chaired by the CFO; members: …) approves changes") keeps its
// description with the role.
func memoRoleSplit(text string) (who, what string, ok bool) {
	masked := []byte(text)
	depth := 0
	for i, r := range []byte(text) {
		switch {
		case r == '(':
			depth++
			masked[i] = 'x'
		case r == ')':
			depth = max(0, depth-1)
			masked[i] = 'x'
		case depth > 0:
			masked[i] = 'x'
		}
	}
	m := memoRoleVerb.FindStringSubmatchIndex(string(masked))
	if m == nil {
		return "", "", false
	}
	return strings.TrimSpace(text[m[2]:m[3]]), strings.TrimSpace(text[m[4]:m[5]]), true
}

// memoNameAndDescription splits a list entry into the thing named and what the
// memo says about it: a bold lead or "Name: description".
func memoNameAndDescription(item string) (name, desc string, ok bool) {
	if m := memoBoldLead.FindStringSubmatch(item); m != nil && strings.TrimSpace(m[2]) != "" {
		return strings.TrimRight(stripMarkdown(m[1]), ".:"), strings.TrimLeft(stripMarkdown(m[2]), ":-–— "), true
	}
	it := stripMarkdown(item)
	if m := memoNameDesc.FindStringSubmatch(it); m != nil && !strings.Contains(m[1], ". ") {
		return strings.TrimSpace(m[1]), strings.TrimSpace(m[2]), true
	}
	return "", "", false
}

// memoConceptualSlot routes a section of three or more list entries and no
// figures by what the list is: steps in order become a process, layers a
// stack of tiers, who-decides-what a table of roles, named things with a
// description pillars, and plain statements an executive-summary list. The
// memo's own wording is kept; nothing is invented to fill a field.
func memoConceptualSlot(sec memoSection, note string) (deckSpecSlotDef, bool) {
	n := len(sec.items)
	if n < 3 || n > 12 || len(sec.table) > 0 {
		return deckSpecSlotDef{}, false
	}
	b := &memoSlotBuilder{sec: sec, note: note, n: n, facts: memoFacts(sec.prose)}
	for _, it := range sec.items {
		if name, desc, ok := memoNameAndDescription(it); ok {
			b.split = append(b.split, memoEntry{name, desc})
		}
	}
	allSplit := len(b.split) == n
	steps := 0
	for _, it := range sec.items {
		if memoStepLead.MatchString(stripMarkdown(it)) {
			steps++
		}
	}
	switch {
	case n <= 6 && (steps > 0 || sec.numbered) && (memoSequenceCue.MatchString(sec.heading) || steps*2 > n):
		return b.stepsSlot(), true
	case n <= 6 && allSplit && memoLayerCue.MatchString(sec.heading):
		return b.layersSlot(), true
	case memoRoleCue.MatchString(sec.heading):
		if def, ok := b.rolesSlot(); ok {
			return def, true
		}
	}
	if allSplit {
		return b.pillarsSlot(), true
	}
	if n <= 6 {
		return b.pointsSlot(), true
	}
	return deckSpecSlotDef{}, false
}

// memoEntry is a list entry split into the thing named and what is said of it.
type memoEntry struct{ name, desc string }

// memoSlotBuilder carries what the conceptual routes share: the section, the
// split entries and the slot's facts, which collect every field cut to budget.
type memoSlotBuilder struct {
	sec   memoSection
	note  string
	n     int
	split []memoEntry
	facts []string
}

// fit cuts s to its kind's budget at a word; the memo's full entry then goes
// to the slot's facts, so no wording is lost.
func (b *memoSlotBuilder) fit(s string, max int) string {
	short, cut := memoFit(s, max)
	if cut {
		b.facts = append(b.facts, s)
	}
	return short
}

func (b *memoSlotBuilder) stepsSlot() deckSpecSlotDef {
	out := make([]any, 0, b.n)
	for _, it := range b.sec.items {
		text := memoStepLead.ReplaceAllString(stripMarkdown(it), "")
		step := map[string]any{}
		if m := memoNameDesc.FindStringSubmatch(text); m != nil {
			step["label"], step["description"] = b.fit(strings.TrimSpace(m[1]), 60), b.fit(strings.TrimSpace(m[2]), 180)
		} else {
			step["label"] = memoShort(text, 60)
			if rest := strings.TrimSpace(text); rest != step["label"] {
				step["description"] = b.fit(rest, 180)
			}
		}
		out = append(out, step)
	}
	return deckSpecSlotDef{slot: "steps", kind: "process", guidance: b.note + "the steps in the memo's order, each with what it produces; the title says what the sequence achieves.",
		capacity: 3, fields: map[string]any{"steps": out}, facts: b.facts}
}

func (b *memoSlotBuilder) layersSlot() deckSpecSlotDef {
	out := make([]any, 0, b.n)
	for _, e := range b.split {
		out = append(out, map[string]any{"label": b.fit(e.name, 60), "description": b.fit(e.desc, 110)})
	}
	return deckSpecSlotDef{slot: "layers", kind: "architecture", guidance: b.note + "the layers as the memo names them, top to bottom; the title says what the layers add up to.",
		capacity: 3, fields: map[string]any{"tiers": out}, facts: b.facts}
}

// rolesSlot reports false when any entry does not split into who and what.
func (b *memoSlotBuilder) rolesSlot() (deckSpecSlotDef, bool) {
	rows := make([]any, 0, b.n)
	for _, it := range b.sec.items {
		who, what, ok := memoRoleSplit(stripMarkdown(it))
		if !ok {
			return deckSpecSlotDef{}, false
		}
		rows = append(rows, []any{who, what})
	}
	return deckSpecSlotDef{slot: "roles", kind: "table", guidance: b.note + "who does what, as the memo words it: one row per role; the title states the principle behind the split.",
		capacity: 2, fields: map[string]any{"headers": []any{"Who", "Decides or does"}, "rows": rows}, facts: b.facts}, true
}

func (b *memoSlotBuilder) pillarsSlot() deckSpecSlotDef {
	out := make([]any, 0, b.n)
	for _, e := range b.split {
		out = append(out, map[string]any{"title": b.fit(e.name, 60), "body": []any{b.fit(e.desc, 120)}})
	}
	return deckSpecSlotDef{slot: "pillars", kind: "pillars", guidance: b.note + "the named things side by side, each with what the memo says of it; the title says what they add up to.",
		capacity: 3, fields: map[string]any{"pillars": out}, facts: b.facts}
}

func (b *memoSlotBuilder) pointsSlot() deckSpecSlotDef {
	points := make([]any, 0, b.n)
	for _, it := range b.sec.items {
		text := stripMarkdown(it)
		lead, rest := memoLeadSupport(text, 52)
		if rest == "" {
			points = append(points, lead)
			continue
		}
		points = append(points, map[string]any{"lead": lead, "support": b.fit(rest, 60)})
	}
	return deckSpecSlotDef{slot: "points", kind: "executive_summary", guidance: b.note + "the memo's statements as one list; the title is the claim they prove.",
		capacity: 3, fields: map[string]any{"points": points}, facts: b.facts}
}

// memoFit cuts s to at most max runes at a word; cut says it was shortened.
func memoFit(s string, max int) (string, bool) {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s, false
	}
	out := ""
	for _, w := range strings.Fields(s) {
		next := strings.TrimSpace(out + " " + w)
		if utf8.RuneCountInString(next) > max {
			break
		}
		out = next
	}
	return strings.TrimRight(out, " ,;:—–-"), true
}

// memoLeadSupport splits a statement into a lead of at most max runes (its
// first clause, else its first words) and the rest as support.
func memoLeadSupport(text string, max int) (lead, support string) {
	text = strings.TrimSpace(text)
	if utf8.RuneCountInString(text) <= max {
		return strings.TrimRight(text, "."), ""
	}
	for _, sep := range []string{"; ", ": ", " — ", ", ", ". "} {
		if i := strings.Index(text, sep); i > 8 && utf8.RuneCountInString(text[:i]) <= max {
			return strings.TrimSpace(text[:i]), strings.TrimSpace(text[i+len(sep):])
		}
	}
	lead, _ = memoFit(text, max)
	return lead, strings.TrimSpace(strings.TrimPrefix(text, lead))
}
