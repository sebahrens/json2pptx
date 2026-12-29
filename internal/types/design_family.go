package types

import "slices"

// One design per deck (go-slide-creator-wvarm). A template may ship several
// slide masters. Masters of one design (the same fonts and accent colours, in
// any order: a dark or accent-ground master of a designer template) are variety
// the engine may use; masters of another design turn a deck into a patchwork.

// designRoles are the roles another design may still supply when the deck's own
// design has no layout for them.
var designRoles = []string{"title-slide", "section-header"}

// MarkOffDesign sets OffDesign on the layouts automatic selection must not use.
// primary is the theme of the layouts whose ThemePath is empty. A template
// whose own design has no plain page of text is left as it is.
func MarkOffDesign(layouts []LayoutMetadata, primary ThemeInfo) {
	themeOf := func(l *LayoutMetadata) ThemeInfo {
		if l.ThemePath == "" {
			return primary
		}
		return l.Theme
	}
	onDeck := DeckPrimaryTest(layouts)
	var home ThemeInfo
	found := false
	for i := range layouts {
		if onDeck(layouts[i]) && layouts[i].plainTextPage() {
			home, found = themeOf(&layouts[i]), true
			break
		}
	}
	if !found {
		return
	}
	var own []int
	var foreign []int
	for i := range layouts {
		if sameDesign(themeOf(&layouts[i]), home) {
			own = append(own, i)
		} else {
			foreign = append(foreign, i)
		}
	}
	markUnlessSoleRole(layouts, own, foreign)
	markUnlessSoleRole(layouts, own, flatPagesOverArtwork(layouts, own))
}

// markUnlessSoleRole marks the candidates, keeping those that hold a role no
// other layout of own (the candidates aside) holds.
func markUnlessSoleRole(layouts []LayoutMetadata, own, candidates []int) {
	held := map[string]bool{}
	for _, i := range own {
		if slices.Contains(candidates, i) || !layouts[i].AutoSelectable() {
			continue
		}
		for _, tag := range layouts[i].Tags {
			held[tag] = true
		}
	}
	for _, i := range candidates {
		sole := slices.ContainsFunc(designRoles, func(role string) bool {
			return !held[role] && slices.Contains(layouts[i].Tags, role)
		})
		if !sole {
			layouts[i].OffDesign = true
		}
	}
}

// flatPagesOverArtwork lists the layouts of own that paint one flat colour
// where most of the design's text pages show a gradient or a picture: a plain
// black page among them does not belong to the deck.
func flatPagesOverArtwork(layouts []LayoutMetadata, own []int) []int {
	pages, art := 0, 0
	for _, i := range own {
		if l := &layouts[i]; l.plainTextPage() {
			pages++
			if l.BackgroundUnknown {
				art++
			}
		}
	}
	if pages == 0 || art*3 < pages*2 {
		return nil
	}
	var flat []int
	for _, i := range own {
		if l := &layouts[i]; !l.BackgroundUnknown && l.BackgroundHex != "" {
			flat = append(flat, i)
		}
	}
	return flat
}

// sameDesign reports two themes with the same fonts and the same set of accent
// colours.
func sameDesign(a, b ThemeInfo) bool {
	return a.TitleFont == b.TitleFont && a.BodyFont == b.BodyFont && slices.Equal(accentSet(a), accentSet(b))
}

func accentSet(t ThemeInfo) []string {
	var out []string
	for _, c := range t.Colors {
		if len(c.Name) == len("accent1") && c.Name[:6] == "accent" {
			out = append(out, c.RGB)
		}
	}
	slices.Sort(out)
	return out
}
