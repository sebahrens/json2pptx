package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func headingLayouts() []types.LayoutMetadata {
	title := func(id string, tags ...string) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: "Title Slide", Tags: append([]string{"title-slide"}, tags...), Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 100, Y: 100, Width: 8000000, Height: 900000}, MaxChars: 60},
		}}
	}
	content := types.LayoutMetadata{ID: "slideLayout2", Name: "One Content", Tags: []string{"content"}, Placeholders: []types.PlaceholderInfo{
		{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 100, Y: 100, Width: 8000000, Height: 900000}, MaxChars: 60},
		{ID: "body", Type: types.PlaceholderBody, Index: 1, Bounds: types.BoundingBox{X: 100, Y: 1500000, Width: 8000000, Height: 4000000}, MaxChars: 400},
	}}
	// A divider whose only text slot is the section-number frame.
	numberOnly := types.LayoutMetadata{ID: "slideLayout4", Name: "Section Divider", Tags: []string{"section-header"}, Placeholders: []types.PlaceholderInfo{
		{ID: "Section Number", Type: types.PlaceholderBody, Index: 1, MaxChars: 2, Role: types.PlaceholderRoleSectionNumber},
	}}
	// A closing page whose only text slot is a subtitle.
	subtitleOnly := types.LayoutMetadata{ID: "slideLayout5", Name: "Closing", Tags: []string{"closing"}, Placeholders: []types.PlaceholderInfo{
		{ID: "subtitle", Type: types.PlaceholderSubtitle, Index: 1, MaxChars: 108},
	}}
	return []types.LayoutMetadata{title("slideLayout1"), content, numberOnly, subtitleOnly}
}

// A divider or closing layout with no box a title can go in does not serve the
// role, however it is named: the title would land in the "01" ordinal, or be
// refused for a missing title placeholder (go-slide-creator-lt3vw).
func TestSectionAndClosingNeedAHeadingSlot(t *testing.T) {
	layouts := headingLayouts()
	for _, role := range []string{"section", "closing"} {
		if id, ok := ResolveCanonicalLayoutID(role, layouts); ok && (id == "slideLayout4" || id == "slideLayout5") {
			t.Errorf("%s resolved to %s, a layout without a heading slot", role, id)
		}
		if id, ok := ResolveCanonicalLayoutIDStrict(role, layouts); ok {
			t.Errorf("strict %s resolved to %s; no layout in the set can hold its title", role, id)
		}
	}
}

// A divider whose large body box carries a heading, and a closing page whose
// only slot is a body, still serve their role (go-slide-creator-w0irx).
func TestHeadingSlotKeepsBodyHeadingLayouts(t *testing.T) {
	bigBody := types.LayoutMetadata{ID: "slideLayout21", Name: "Divider", Tags: []string{"section-header"}, Placeholders: []types.PlaceholderInfo{
		{ID: "body", Type: types.PlaceholderBody, Index: 2, MaxChars: 25, Role: types.PlaceholderRoleSectionNumber},
	}}
	if !HasHeadingSlot(bigBody, false) {
		t.Error("a divider with a 25-character body box lost its heading slot")
	}
	bodyClosing := types.LayoutMetadata{ID: "slideLayout9", Name: "End Slide", Tags: []string{"closing"}, Placeholders: []types.PlaceholderInfo{
		{ID: "body", Type: types.PlaceholderBody, Index: 13, MaxChars: 39},
	}}
	if !HasHeadingSlot(bodyClosing, true) {
		t.Error("a closing page with a body box lost its heading slot")
	}
	subtitleDivider := types.LayoutMetadata{ID: "slideLayout30", Name: "Transition", Tags: []string{"section-header"}, Placeholders: []types.PlaceholderInfo{
		{ID: "subtitle", Type: types.PlaceholderSubtitle, MaxChars: 61},
	}}
	if !HasHeadingSlot(subtitleDivider, false) {
		t.Error("a divider with a subtitle box lost its heading slot")
	}
}

// A divider slide never lands on the section-number layout when another layout
// can hold its title.
func TestSectionSlideAvoidsNumberOnlyDivider(t *testing.T) {
	res, err := SelectLayout(SelectionRequest{
		Slide:   types.SlideDefinition{Title: "Where we stand", Type: types.SlideTypeSection},
		Layouts: headingLayouts(),
		Context: SelectionContext{Position: 2, TotalSlides: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.LayoutID == "slideLayout4" {
		t.Fatalf("divider slide selected the number-only layout %s", res.LayoutID)
	}
	if id, ok := PredictRoleLayout("section", headingLayouts()); !ok || id == "slideLayout4" {
		t.Fatalf("PredictRoleLayout(section) = %q, %v", id, ok)
	}
}
