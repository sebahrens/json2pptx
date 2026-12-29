package types

import (
	"slices"
	"testing"
)

func designPage(id string, bg string, unknown bool, tags ...string) LayoutMetadata {
	return LayoutMetadata{
		ID: id, Tags: tags, BackgroundHex: bg, BackgroundUnknown: unknown,
		Placeholders: []PlaceholderInfo{{Type: PlaceholderTitle}, {Type: PlaceholderBody}},
	}
}

func designTheme(font string, accents ...string) ThemeInfo {
	t := ThemeInfo{TitleFont: font, BodyFont: font}
	for i, rgb := range accents {
		t.Colors = append(t.Colors, ThemeColor{Name: "accent" + string(rune('1'+i)), RGB: rgb})
	}
	return t
}

func offDesign(layouts []LayoutMetadata) []string {
	var out []string
	for _, l := range layouts {
		if l.OffDesign {
			out = append(out, l.ID)
		}
	}
	return out
}

func TestMarkOffDesign(t *testing.T) {
	primary := designTheme("Calibri", "#111111", "#222222")
	other := func(l LayoutMetadata, theme ThemeInfo, master string) LayoutMetadata {
		l.MasterPath = "ppt/slideMasters/" + master
		l.ThemePath, l.Theme = "ppt/theme/theme2.xml", theme
		return l
	}
	trek := designTheme("Franklin", "#333333", "#444444")
	permuted := designTheme("Calibri", "#222222", "#111111")
	layouts := []LayoutMetadata{
		designPage("slideLayout1", "#FFFFFF", false, "title-slide"),
		designPage("slideLayout2", "#FFFFFF", false, "content"),
		other(designPage("slideLayout3", "#000000", false, "content"), permuted, "slideMaster2.xml"),
		other(designPage("slideLayout4", "#FFFFFF", false, "title-slide"), trek, "slideMaster3.xml"),
		other(designPage("slideLayout5", "#FFFFFF", false, "section-header"), trek, "slideMaster3.xml"),
		other(designPage("slideLayout6", "#FFFFFF", false, "content"), trek, "slideMaster3.xml"),
	}
	MarkOffDesign(layouts, primary)
	// The other design goes, except the only section header; the dark master of
	// the same design (accents in another order) stays.
	if got, want := offDesign(layouts), []string{"slideLayout4", "slideLayout6"}; !slices.Equal(got, want) {
		t.Errorf("off design = %v, want %v", got, want)
	}
	if layouts[3].AutoSelectable() {
		t.Error("an off-design layout must not be auto-selectable")
	}
}

func TestMarkOffDesignFlatPageOverArtwork(t *testing.T) {
	layouts := []LayoutMetadata{
		designPage("slideLayout1", "", true, "title-slide"),
		designPage("slideLayout2", "", true, "content"),
		designPage("slideLayout3", "#000000", false, "content"),
	}
	MarkOffDesign(layouts, ThemeInfo{})
	if got, want := offDesign(layouts), []string{"slideLayout3"}; !slices.Equal(got, want) {
		t.Errorf("off design = %v, want %v", got, want)
	}
}
