package onboard

import (
	"fmt"
	"sort"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// kindTextSlots names, in order of the size of their frames, the text slots of
// each DeckSpec kind the draft types a layout as. The names are the kind's own
// vocabulary (slides.KindSlotVocabulary): a layout typed `statement` whose
// slots are body, body_2 and title cannot take a big_statement slide, which
// reads `statement` and `context` (go-slide-creator-gj1lm).
var kindTextSlots = map[string][]string{
	"big_statement": {"statement", "context"},
	"quote":         {"quote", "attribution", "role"},
	"stat":          {"value", "label", "context"},
	"table":         {"table"},
	"chart_insight": {"chart", "body"},
	"image_case":    {"body"},
}

// kindSlots names the layout's content placeholders in the vocabulary of the
// kind the hint binds (nil when the kind has no vocabulary here): the title is
// `title`, a picture `image` (where the kind has one), and the remaining text
// frames take the kind's text slots from the largest down. Placeholders the
// vocabulary does not reach keep the names slots gave them.
func kindSlots(f *info, hintKind string, fallback map[string]types.LayoutSlotHint) map[string]types.LayoutSlotHint {
	kind := slides.HintKind(hintKind)
	names, ok := kindTextSlots[kind]
	if !ok {
		return nil
	}
	var title, image *types.PlaceholderInfo
	var text []types.PlaceholderInfo
	seen := map[int]bool{}
	for _, ph := range f.l.Placeholders {
		if isChrome(ph) || seen[ph.Index] {
			continue
		}
		seen[ph.Index] = true
		switch {
		case ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle:
			if title == nil {
				p := ph
				title = &p
			}
		case ph.Type == types.PlaceholderImage && kind != "chart_insight" && kind != "table":
			if image == nil {
				p := ph
				image = &p
			}
		default:
			text = append(text, ph)
		}
	}
	sort.SliceStable(text, func(a, b int) bool {
		if aa, ba := text[a].Bounds.Width*text[a].Bounds.Height, text[b].Bounds.Width*text[b].Bounds.Height; aa != ba {
			return aa > ba
		}
		return text[a].Index < text[b].Index
	})
	if kind == "chart_insight" {
		text = chartFirst(text)
	}
	if len(text) == 0 {
		return nil
	}
	out := map[string]types.LayoutSlotHint{}
	taken := map[int]bool{}
	put := func(name string, ph types.PlaceholderInfo) {
		out[name] = slotHint(ph)
		taken[ph.Index] = true
	}
	if title != nil {
		put("title", *title)
	}
	if image != nil {
		put("image", *image)
	}
	for i, ph := range text {
		if i >= len(names) {
			break
		}
		put(names[i], ph)
	}
	// Placeholders the vocabulary does not name keep their earlier slot names,
	// renamed only where one would shadow a vocabulary name.
	for _, name := range sortedSlotNames(fallback) {
		s := fallback[name]
		if taken[s.Idx] {
			continue
		}
		unique := name
		for n := 2; ; n++ {
			if _, dup := out[unique]; !dup {
				break
			}
			unique = fmt.Sprintf("%s_%d", name, n)
		}
		out[unique] = s
	}
	return out
}

func slotHint(ph types.PlaceholderInfo) types.LayoutSlotHint {
	s := types.LayoutSlotHint{Idx: ph.Index, Role: string(ph.Role)}
	if s.Role == "" {
		s.Role = string(ph.Type)
	}
	if ph.MaxChars > 0 && (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent || ph.Type == types.PlaceholderTitle) {
		s.MaxChars = ph.MaxChars
	}
	return s
}

func sortedSlotNames(m map[string]types.LayoutSlotHint) []string {
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Slice(names, func(a, b int) bool {
		if m[names[a]].Idx != m[names[b]].Idx {
			return m[names[a]].Idx < m[names[b]].Idx
		}
		return names[a] < names[b]
	})
	return names
}

// chartFirst moves the chart placeholder, when there is one, ahead of the text
// frames: a chart_insight's `chart` is the chart frame, not the largest one.
func chartFirst(text []types.PlaceholderInfo) []types.PlaceholderInfo {
	for i, ph := range text {
		if ph.Type == types.PlaceholderChart && i > 0 {
			return append([]types.PlaceholderInfo{ph}, append(text[:i:i], text[i+1:]...)...)
		}
	}
	return text
}

// titleBesideBody reports a display title: the title frame sits beside the
// content frames (left of them, in the same band) instead of above them, so a
// table or chart placed under a title would not fit it (go-slide-creator-gj1lm).
func titleBesideBody(l *types.LayoutMetadata) bool {
	var title *types.PlaceholderInfo
	for i := range l.Placeholders {
		if ph := l.Placeholders[i]; ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle {
			title = &l.Placeholders[i]
			break
		}
	}
	if title == nil || title.Bounds.Width <= 0 || title.Bounds.Height <= 0 {
		return false
	}
	for _, ph := range l.Placeholders {
		if isChrome(ph) || ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle || ph.Bounds.Width <= 0 {
			continue
		}
		sameBand := title.Bounds.Y < ph.Bounds.Y+ph.Bounds.Height && ph.Bounds.Y < title.Bounds.Y+title.Bounds.Height
		if sameBand && title.Bounds.X+title.Bounds.Width <= ph.Bounds.X+ph.Bounds.Width/4 {
			return true
		}
	}
	return false
}

// contentFrames counts the content placeholders (not title, not chrome).
func contentFrames(l *types.LayoutMetadata) int {
	n := 0
	for _, ph := range l.Placeholders {
		if isChrome(ph) || ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle {
			continue
		}
		n++
	}
	return n
}

// roleCanonical maps a canonical layout role to the layout id that resolves it
// and that a layout may claim through preferred_for.
var roleCanonical = map[types.CanonicalLayoutType]string{
	types.CanonicalLayoutTitleSlide:     "title",
	types.CanonicalLayoutOneContent:     "content",
	types.CanonicalLayoutTwoContent:     "two-column",
	types.CanonicalLayoutSectionDivider: "section",
	types.CanonicalLayoutClosing:        "closing",
}

// proposePreferred drafts preferred_for for every role two selectable layouts
// tie for (the template profile's AMBIGUOUS_CANONICAL_ROLE): the layout the
// role already resolves to claims it, so the choice is written down instead of
// left to a tie-break, and selection does not change. It reports the claimed
// roles as reasons.
func proposePreferred(infos []*info, proposals map[*info]types.LayoutHint, reasons map[*info][]string) {
	byRole := map[types.CanonicalLayoutType][]*info{}
	layouts := make([]types.LayoutMetadata, 0, len(infos))
	for _, f := range infos {
		layouts = append(layouts, *f.l)
		role := types.CanonicalLayoutType(f.role)
		if _, ok := roleCanonical[role]; ok && selectable(proposals[f]) {
			byRole[role] = append(byRole[role], f)
		}
	}
	roles := make([]string, 0, len(byRole))
	for r := range byRole {
		roles = append(roles, string(r))
	}
	sort.Strings(roles)
	for _, r := range roles {
		role := types.CanonicalLayoutType(r)
		cands := byRole[role]
		if len(cands) < 2 || !tiedForRole(cands) {
			continue
		}
		canonical := roleCanonical[role]
		id, ok := layout.ResolveCanonicalLayoutID(canonical, layouts)
		if !ok {
			continue
		}
		for _, f := range cands {
			if f.l.ID != id {
				continue
			}
			h := proposals[f]
			h.PreferredFor = append(h.PreferredFor, canonical)
			proposals[f] = h
			reasons[f] = append(reasons[f], fmt.Sprintf("preferred_for %s: %d layouts tie for the %s role (AMBIGUOUS_CANONICAL_ROLE); this one is what the role resolves to", canonical, len(cands), role))
		}
	}
}

// selectable reports a hint the draft leaves in automatic selection.
func selectable(h types.LayoutHint) bool {
	return !h.Deprecated && h.Selection != types.LayoutSelectionExplicitOnly && h.Selection != types.LayoutSelectionNever
}

// tiedForRole reports whether the two best candidates have equal confidence,
// as the template profile does before it reports AMBIGUOUS_CANONICAL_ROLE.
func tiedForRole(cands []*info) bool {
	best, second := -1.0, -1.0
	for _, f := range cands {
		c := f.l.CanonicalConfidence
		switch {
		case c > best:
			best, second = c, best
		case c > second:
			second = c
		}
	}
	return best == second
}
