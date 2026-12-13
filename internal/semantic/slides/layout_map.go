package slides

import (
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Slot names for meta.layout_map (go-slide-creator-bmuwc): an agent maps a
// kind's fields onto the boxes of a template layout, so it must be able to ask
// which slot names a kind reads and what a slot takes.

var (
	indexedSlotDigits = regexp.MustCompile(`_\d+`)
	vocabOr           = regexp.MustCompile(`\(or ([^)]*)\)`)
	vocabNote         = regexp.MustCompile(`\s*\([^)]*\)`)
)

// slotPattern turns a slot name into the form the vocabulary spells it in:
// member_2.name -> member_N.name, body_3 -> body_N.
func slotPattern(name string) string {
	return indexedSlotDigits.ReplaceAllString(strings.TrimSpace(name), "_N")
}

// KindSlotPatterns lists the slot names a kind reads, with N standing for the
// entry or column number (member_N.name, body_N), in the vocabulary's order.
// It is nil for a kind that cannot bind.
func KindSlotPatterns(kind string) []string {
	vocab := kindSlotVocabulary[kind]
	if vocab == "" {
		return nil
	}
	vocab = vocabNote.ReplaceAllString(vocabOr.ReplaceAllString(vocab, ", $1"), "")
	vocab = strings.ReplaceAll(vocab, "…", "")
	var out []string
	for _, tok := range strings.Split(vocab, ",") {
		tok = strings.TrimSpace(tok)
		if tok == "" || strings.Contains(tok, " ") {
			continue
		}
		prefix, alts, indexed := strings.Cut(tok, ".")
		if !indexed {
			out = append(out, slotPattern(tok))
			continue
		}
		for _, alt := range strings.Split(alts, "|") {
			out = append(out, slotPattern(prefix)+"."+alt)
		}
	}
	if kindBinders[kind].columns {
		out = append(out, "body_N", "head", "head_N")
	}
	return out
}

// KindSlotKnown reports whether a kind reads a slot of that name.
func KindSlotKnown(kind, slot string) bool {
	return slices.Contains(KindSlotPatterns(kind), slotPattern(slot)) || slices.Contains(KindSlotPatterns(kind), slot)
}

// KindSlotNeeds are the slots a layout must hold for a kind's slides to land
// on it: without them the layout cannot carry what the kind is for. A need
// written a|b is met by either slot.
func KindSlotNeeds(kind string) []string {
	switch kind {
	case "team":
		return []string{"member_1.name|member_1.text"}
	case "stat":
		return []string{"value"}
	case "quote":
		return []string{"quote"}
	case "kpi_snapshot":
		return []string{"kpi_1.value|kpi_1.text"}
	case "image_case":
		return []string{"image"}
	case "photo_grid":
		return []string{"item_1.image"}
	case "big_statement":
		return []string{"statement"}
	case "chart_insight":
		return []string{"chart"}
	case "table":
		return []string{"table"}
	case "comparison", "prose_2col", "executive_summary":
		return []string{"body", "body_2"}
	case "next_steps", "agenda", "checklist":
		return []string{"body"}
	}
	return nil
}

// SlotTakes names what a slot holds: a picture, a chart, a table or text.
func SlotTakes(slot string) string {
	switch {
	case slot == "image" || strings.HasSuffix(slot, ".image") || strings.HasSuffix(slot, ".photo"):
		return SlotImage
	case slot == "chart":
		return SlotChart
	case slot == "table":
		return SlotTable
	}
	return SlotText
}

// BindableKinds lists the kinds that can render onto a layout, sorted.
func BindableKinds() []string {
	out := make([]string, 0, len(kindBinders))
	for k := range kindBinders {
		if k == AgendaSubtitledKind || k == "closing_asks" {
			continue
		}
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
