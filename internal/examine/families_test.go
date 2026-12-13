package examine

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-0asdh: layouts are grouped by master (or background) and
// named by the colour word their names show; a one-family template reports none.
func TestLayoutFamiliesGroupByMasterAndColourWord(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Purple - Title Slide"},
		{ID: "slideLayout2", Name: "Purple - Text"},
		{ID: "slideLayout3", Name: "Blue - Title Slide"},
		{ID: "slideLayout4", Name: "Blue - Text"},
	}
	profile := &template.TemplateProfile{Layouts: []types.LayoutMetadata{
		{ID: "slideLayout1", MasterPath: "ppt/slideMasters/slideMaster1.xml"},
		{ID: "slideLayout2", MasterPath: "ppt/slideMasters/slideMaster1.xml"},
		{ID: "slideLayout3", MasterPath: "ppt/slideMasters/slideMaster2.xml"},
		{ID: "slideLayout4", MasterPath: "ppt/slideMasters/slideMaster2.xml"},
	}}
	got := buildLayoutFamilies(layouts, profile, types.ThemeInfo{}, 0, 0)
	if len(got) != 2 || got[0].Name != "Purple" || got[1].Name != "Blue" || len(got[0].Layouts) != 2 {
		t.Fatalf("families = %+v", got)
	}
	if one := buildLayoutFamilies(layouts[:2], &template.TemplateProfile{Layouts: profile.Layouts[:2]}, types.ThemeInfo{}, 0, 0); one != nil {
		t.Errorf("a single family is reported: %+v", one)
	}
}

// Every family lists the kinds it takes, read from its layouts' placeholders,
// not only the deck's own master family (go-slide-creator-0asdh): kent-126's
// six colour families each hold a plain page of text.
func TestEveryLayoutFamilyListsTheKindsItsLayoutsTake(t *testing.T) {
	const emu = 12700
	ph := func(id string, ty types.PlaceholderType, idx int, x, y, w, h int64, pt int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: ty, Index: idx, FontSize: pt * 100, FontFamily: "Arial", MaxChars: 900,
			Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	page := func(id, name string) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: name, Tags: []string{"content"}, BackgroundHex: "#FFFFFF", Placeholders: []types.PlaceholderInfo{
			ph("title", types.PlaceholderTitle, 0, 40, 30, 880, 60, 32), ph("body", types.PlaceholderBody, 1, 40, 110, 880, 360, 24)}}
	}
	layouts := []types.LayoutMetadata{page("slideLayout1", "Purple - Text"), page("slideLayout2", "Blue - Text"), page("slideLayout3", "Green - Text")}
	var profile template.TemplateProfile
	for i, l := range layouts {
		profile.Layouts = append(profile.Layouts, types.LayoutMetadata{ID: l.ID, MasterPath: "ppt/slideMasters/slideMaster" + string(rune('1'+i)) + ".xml", BackgroundHex: "#FFFFFF"})
	}
	families := buildLayoutFamilies(layouts, &profile, types.ThemeInfo{}, 12192000, 6858000)
	if len(families) != 3 {
		t.Fatalf("families = %+v", families)
	}
	for _, f := range families {
		if !slices.Contains(f.Kinds, "next_steps") || !slices.Contains(f.Kinds, "executive_summary") {
			t.Errorf("family %s lists kinds %v, want the plain-text kinds its page takes", f.Name, f.Kinds)
		}
	}
}
