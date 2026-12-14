package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// roled gives each placeholder the role ParseLayouts would.
func roled(lm types.LayoutMetadata) types.LayoutMetadata {
	for i := range lm.Placeholders {
		role, conf := template.ClassifyPlaceholderRole(lm.Placeholders[i], &lm)
		lm.Placeholders[i].Role, lm.Placeholders[i].RoleConfidence = role, conf
	}
	return lm
}

func inchBox(x, y, w, h float64) types.BoundingBox {
	const e = 914400
	return types.BoundingBox{X: int64(x * e), Y: int64(y * e), Width: int64(w * e), Height: int64(h * e)}
}

// The layout_page listing offers only boxes a slide can fill, and names every
// layout it has no box for (go-slide-creator-ti89n, -4md78, -rcopd).
func TestLayoutPageListingOffersOnlyFillableBoxesAndNamesTheRest(t *testing.T) {
	analysis := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{
		// asp-fonts: an 8pt strip 0.135in high at the page foot cannot hold one
		// line at any readable size.
		roled(types.LayoutMetadata{ID: "slideLayout3", Name: "1_Text_3_columns", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, FontSize: 2800, MaxChars: 67, Bounds: inchBox(0.5, 0.4, 10.7, 0.8)},
			{ID: "body_2", Type: types.PlaceholderBody, Index: 22, FontSize: 1000, MaxChars: 1870, Bounds: inchBox(0.5, 2, 10.7, 5)},
			{ID: "body_3", Type: types.PlaceholderBody, Index: 28, FontSize: 800, MaxChars: 38, Bounds: inchBox(1.9, 7.67, 5.36, 0.135)},
			{ID: "body_4", Type: types.PlaceholderBody, Index: 26, FontSize: 800, MaxChars: 11, Bounds: inchBox(8.8, 7.67, 1.56, 0.135)},
			// A 12pt prompt 0.20in high holds exactly one line at the floor;
			// one line in a one-line box keeps its size (mbm0x), so it is
			// offered.
			{ID: "body_5", Type: types.PlaceholderBody, Index: 29, FontSize: 1200, MaxChars: 34, Bounds: inchBox(1, 7.2, 7.29, 0.2)},
		}}),
		// glasgow: a divider whose one box is 90pt text across the slide.
		roled(types.LayoutMetadata{ID: "slideLayout21", Name: "5_divider uni blue bg white text", Placeholders: []types.PlaceholderInfo{
			{ID: "body", Type: types.PlaceholderBody, Index: 2, FontSize: 9000, MaxChars: 25, Bounds: inchBox(0.7, 1.2, 11.96, 4.99)},
		}}),
		// A section number beside the divider's title stays a number.
		roled(types.LayoutMetadata{ID: "slideLayout22", Name: "Numbered divider", Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, FontSize: 4000, MaxChars: 30, Bounds: inchBox(1, 3, 8, 1)},
			{ID: "body", Type: types.PlaceholderBody, Index: 13, FontSize: 14400, MaxChars: 3, Bounds: inchBox(1, 1, 2, 1.5)},
		}}),
		// Static pages: no boxes at all, or chrome only.
		roled(types.LayoutMetadata{ID: "slideLayout30", Name: "Photo Intro"}),
		roled(types.LayoutMetadata{ID: "slideLayout31", Name: "Blank", Placeholders: []types.PlaceholderInfo{
			{ID: "Slide Number Placeholder 5", Type: types.PlaceholderOther, FontSize: 800, Bounds: inchBox(10.4, 7.67, 0.77, 0.15)},
		}}),
	}}
	result := map[string]any{}
	addLayoutPagesToSlideKinds(result, analysis)
	pages := result["layout_pages"].([]layoutPageEntry)
	byID := map[string]layoutPageEntry{}
	for _, p := range pages {
		byID[p.ID] = p
	}

	asp := byID["slideLayout3"]
	if got := strings.Join(asp.Slots.names, ","); got != "title,body_2,body_5" {
		t.Errorf("asp layout slots = %s, want title,body_2,body_5: the 8pt foot strips hold no readable line", got)
	}
	div, ok := byID["slideLayout21"]
	if !ok || strings.Join(div.Slots.names, ",") != "body" {
		t.Errorf("a lone display-size body must be listed as the divider's text, got %+v", div)
	}
	if got := strings.Join(byID["slideLayout22"].Slots.names, ","); got != "title" {
		t.Errorf("a number box beside a title is not a slot, got %s", got)
	}
	unboxed, _ := result["layout_pages_no_boxes"].([]string)
	want := []string{"slideLayout30 Photo Intro", "slideLayout31 Blank"}
	if strings.Join(unboxed, "|") != strings.Join(want, "|") {
		t.Errorf("layout_pages_no_boxes = %v, want %v", unboxed, want)
	}
}

// A body box too short for a line at the smallest readable size is footer
// furniture, a tall one at the same size stays body, and a short strip the
// template did not size (no font) is furniture too.
func TestFootStripRoleIsKeyedOnTheBoxNotTheTemplate(t *testing.T) {
	cases := []struct {
		name string
		ph   types.PlaceholderInfo
		want types.PlaceholderRole
	}{
		{"8pt strip 0.135in", types.PlaceholderInfo{ID: "body_3", Type: types.PlaceholderBody, FontSize: 800, Bounds: inchBox(1, 7.6, 5, 0.135)}, types.PlaceholderRoleFooter},
		{"10pt strip 0.168in holds a line", types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, FontSize: 1000, Bounds: inchBox(1, 7.1, 10, 0.168)}, types.PlaceholderRoleBody},
		{"12pt body, tall box", types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, FontSize: 1200, Bounds: inchBox(1, 2, 5, 3)}, types.PlaceholderRoleBody},
		{"no geometry stays body", types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, FontSize: 800}, types.PlaceholderRoleBody},
	}
	for _, tc := range cases {
		if got, _ := template.ClassifyPlaceholderRole(tc.ph, nil); got != tc.want {
			t.Errorf("%s: role = %q, want %q", tc.name, got, tc.want)
		}
	}
}
