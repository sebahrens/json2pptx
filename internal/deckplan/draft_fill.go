package deckplan

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// What the plan hands the author without a placeholder (go-slide-creator-k6g7p).
//
// A draft whose titles, date and subtitle are __FILL__ cannot be validated:
// each is a blocking SEMANTIC_WEAK_CONTENT, so every agent that called
// plan_deck threw the plan away and wrote its own. The draft now carries what
// the brief gives: a title in the brief's own words for every slide, the
// date when the brief names one (the key is left out when it does not), and
// an executive summary slot on any deck long enough to need one, which
// validate otherwise reports as the blocking NO_EXECUTIVE_SUMMARY late.

// execSummaryDeckSize is the deck size from which validate asks for an
// executive summary (fitfindings.CollectStorylineFindings).
const execSummaryDeckSize = 6

// ensureExecutiveSummary adds the executive summary slot a memo draft lacks,
// right after the cover, so a deck of six or more slides does not fail
// validate on NO_EXECUTIVE_SUMMARY. A memo draft stays inside its budget: with
// no room it says so instead. An outline is one slide per listed item by
// contract, so it only says so. back is the back-matter slides the draft will
// append, divider included. It returns a note for the budget account, or "".
func ensureExecutiveSummary(d *specDraft, budget, back int, outline bool) string {
	if len(d.secs) > 0 || len(d.ordered) == 0 || d.ordered[0].slot != "cover" {
		return ""
	}
	for _, def := range d.ordered {
		if def.kind == "executive_summary" {
			return ""
		}
	}
	if len(d.ordered)+back < execSummaryDeckSize-1 {
		return "" // the added slide would not reach the size that needs one
	}
	noRoom := "NO_EXECUTIVE_SUMMARY (blocking) is reported by validate_deck_spec on a deck of " + fmt.Sprint(execSummaryDeckSize) + " or more slides without one: make one slide an executive_summary or name the finding in meta.waivers"
	if outline {
		return "The brief's list has no executive summary slide, and it is kept as listed. " + noRoom
	}
	if len(d.ordered)+back+1 > budget {
		return "No executive summary fits the budget. " + noRoom
	}
	def := deckSpecSlotDef{slot: "answer", kind: "executive_summary", guidance: guideAnswer, capacity: 3, chapter: chapterSituation}
	d.ordered = append(d.ordered[:1], append([]deckSpecSlotDef{def}, d.ordered[1:]...)...)
	slot := DeckSpecSlot{Slot: def.slot, Kind: def.kind, Guidance: def.guidance}
	d.slots = append(d.slots[:1], append([]DeckSpecSlot{slot}, d.slots[1:]...)...)
	for i := range d.slots {
		d.slots[i].SlideIndex = i
	}
	return ""
}

// slotRoleTitle is the plain label of a storyline slot, used with the deck's
// topic when the brief gives the slot no sentence of its own.
var slotRoleTitle = map[string]string{
	"answer": "The answer in brief", "context": "Where things stand", "problem": "What is at stake",
	"cause": "Why it is happening", "plan": "How it works", "options": "The options compared",
	"ask": "The decision we ask for", "closing": "Next steps", "evidence": "The evidence",
	"highlights": "What was delivered", "regions": "The picture in one view", "roadmap": "The roadmap",
	"risks": "The risks and how we hold them", "bridge": "What moved the number", "case": "The case",
	"architecture": "The architecture", "team": "The team", "table": "The detail", "comparison": "The comparison",
	"cycle": "The cycle", "framework": "The framework", "backup": "Backup", "methodology": "Methodology",
}

// fillTitleKinds are the kinds whose routed facts are sentences that can stand
// as the slide's title; for the others the facts are labels or rows.
var fillTitleKinds = map[string]bool{"executive_summary": true, "stat": true, "kpi_snapshot": true}

// slideTitleFor is a title in the brief's own words for a slot: its first
// routed fact when the kind carries sentences, else the slot's role named
// with the deck's topic. Never __FILL__ and never invented content.
func slideTitleFor(slot DeckSpecSlot, topic string) string {
	if fillTitleKinds[slot.Kind] {
		for _, f := range slot.Facts {
			if words := len(strings.Fields(f)); words >= 4 && utf8.RuneCountInString(f) <= 140 {
				return TitleFromClause(f)
			}
		}
	}
	role := slotRoleTitle[slot.Slot]
	if role == "" {
		role = sentenceCase(strings.ReplaceAll(slot.Kind, "_", " "))
	}
	if topic != "" && utf8.RuneCountInString(topic)+utf8.RuneCountInString(role) <= 80 {
		return role + ": " + topic
	}
	return role
}

// draftDate is the date the brief names ("December 2026", "Q3 FY26",
// "15 March 2027"), or "" when it names none.
var draftDate = regexp.MustCompile(`(?i)\b(?:\d{1,2}\s+)?(?:jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|jun(?:e)?|jul(?:y)?|aug(?:ust)?|sep(?:t(?:ember)?)?|oct(?:ober)?|nov(?:ember)?|dec(?:ember)?)\.?\s+(?:\d{1,2},?\s+)?20\d\d\b|\bQ[1-4]\s+(?:FY\s?)?(?:20)?\d\d\b|\bFY\s?\d\d(?:\d\d)?\b|\b20\d\d-\d\d-\d\d\b`)

// fillDraftPlaceholders replaces the __FILL__ the draft carries in titles,
// meta.title, meta.date and the cover subtitle with what the brief gives, and
// drops the date and subtitle keys when it gives none (a missing optional key
// is no finding; a placeholder is a blocking one).
func fillDraftPlaceholders(draft *DeckSpecDraft, slots []DeckSpecSlot, brief, topic, audience string) {
	if t, _ := draft.Meta["title"].(string); t == patterns.FillPlaceholder {
		meta := headPhrase(topic, maxHeadPhraseLen)
		if meta == "" {
			meta = "Presentation"
		}
		draft.Meta["title"] = meta
	}
	if date, _ := draft.Meta["date"].(string); date == patterns.FillPlaceholder {
		if found := draftDate.FindString(brief); found != "" {
			draft.Meta["date"] = strings.TrimSpace(found)
		} else {
			delete(draft.Meta, "date")
		}
	}
	deckTitle, _ := draft.Meta["title"].(string)
	used := map[string]int{}
	for _, slot := range slots {
		slide := draftSlideAtPath(draft, slot.Path)
		if slide == nil {
			continue
		}
		if t, _ := slide["title"].(string); t == patterns.FillPlaceholder {
			if slot.Slot == "cover" {
				slide["title"] = deckTitle
			} else {
				t := slideTitleFor(slot, shortTopic(deckTitle))
				// Two slides of one role must not share a title.
				if used[t]++; used[t] > 1 {
					t = fmt.Sprintf("%s (%d)", t, used[t])
				}
				slide["title"] = t
			}
		}
		if s, _ := slide["subtitle"].(string); s == patterns.FillPlaceholder {
			if audience != "" {
				slide["subtitle"] = "Prepared for " + audience
			} else {
				delete(slide, "subtitle")
			}
		}
	}
}

// shortTopic is the deck title as the topic of a role title: only a short one
// reads well after "The answer in brief:".
func shortTopic(title string) string {
	if utf8.RuneCountInString(title) > 48 {
		return ""
	}
	return title
}

var draftPathRE = regexp.MustCompile(`^(?:slides\[(\d+)\]|structure\.(cover|closing)|structure\.sections\[(\d+)\]\.slides\[(\d+)\])$`)

// draftSlideAtPath is the slide a slot path ("slides[3]", "structure.cover",
// "structure.sections[1].slides[0]") addresses in the draft.
func draftSlideAtPath(draft *DeckSpecDraft, path string) map[string]any {
	m := draftPathRE.FindStringSubmatch(path)
	if m == nil {
		return nil
	}
	atoi := func(s string) int {
		n := 0
		for _, r := range s {
			n = n*10 + int(r-'0')
		}
		return n
	}
	switch {
	case m[1] != "":
		if i := atoi(m[1]); i < len(draft.Slides) {
			return draft.Slides[i]
		}
	case m[2] == "cover" && draft.Structure != nil:
		return draft.Structure.Cover
	case m[2] == "closing" && draft.Structure != nil:
		return draft.Structure.Closing
	case m[3] != "" && draft.Structure != nil:
		s, i := atoi(m[3]), atoi(m[4])
		if s < len(draft.Structure.Sections) && i < len(draft.Structure.Sections[s].Slides) {
			return draft.Structure.Sections[s].Slides[i]
		}
	}
	return nil
}
