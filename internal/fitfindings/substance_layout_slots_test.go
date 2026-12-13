package fitfindings

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout's own shape decides what the slide is expected to carry: a
// title-only layout used as designed is not a heading with nothing under it
// (go-slide-creator-giizb), and a layout with no title placeholder cannot be
// scored as missing its title (go-slide-creator-pjtvk).
func TestSubstanceFollowsTheLayoutsSlots(t *testing.T) {
	ph := func(id string, typ types.PlaceholderType) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, Bounds: types.BoundingBox{X: 500000, Y: 400000, Width: 10000000, Height: 900000}}
	}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout1", Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle), ph("body", types.PlaceholderBody)}},
		{ID: "slideLayout2", Tags: []string{"title-slide"}, Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle)}},
		{ID: "slideLayout3", Placeholders: []types.PlaceholderInfo{ph("body", types.PlaceholderBody)}},
	}
	const raw = `{"slides":[
		{"layout_id":"slideLayout2","slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Where the year went"}]},
		{"layout_id":"slideLayout1","slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Where the year went"}]},
		{"layout_id":"slideLayout3","slide_type":"content","content":[{"placeholder_id":"body","type":"text","text_value":"A paragraph with enough words to count as the substance of this slide."}]},
		{"layout_id":"slideLayout1","slide_type":"content","content":[{"placeholder_id":"body","type":"text","text_value":"A paragraph with enough words to count as the substance of this slide."}]}
	]}`
	var in deckinput.PresentationInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	empty, untitled := map[string]bool{}, map[string]bool{}
	for _, f := range CollectSlideSubstanceFindings(&in, layouts...) {
		switch f.Code {
		case patterns.ErrCodeSlideNearlyEmpty:
			empty[f.Path] = true
		case patterns.ErrCodeMissingTitle:
			untitled[f.Path] = true
		}
	}
	if empty["/slides/0"] || !empty["/slides/1"] {
		t.Errorf("SLIDE_NEARLY_EMPTY paths = %v, want /slides/1 only (a title-only layout is used as designed)", empty)
	}
	// The template has titles, so an untitled slide on its titleless layout
	// still lacks one (go-slide-creator-o212b).
	if !untitled["/slides/2"] || !untitled["/slides/3"] {
		t.Errorf("MISSING_TITLE paths = %v, want /slides/2 and /slides/3", untitled)
	}
	// A template with no title placeholder anywhere gives no title to miss.
	titleless := layouts[2:]
	for _, f := range CollectSlideSubstanceFindings(&in, titleless...) {
		if f.Code == patterns.ErrCodeMissingTitle && f.Path == "/slides/2" {
			t.Errorf("MISSING_TITLE on a template with no title placeholder anywhere: %+v", f)
		}
	}
}

// A template with no title placeholder in any layout gives its true blank
// canvases no title to miss either, but one layout of the template that has a
// title keeps the blank canvas's requirement (go-slide-creator-pjtvk).
func TestBlankCanvasOfATitleLessTemplateIsNotMissingATitle(t *testing.T) {
	body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 500000, Y: 400000, Width: 10000000, Height: 900000}}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: body.Bounds}
	blank := types.LayoutMetadata{ID: "slideLayout9", CanonicalType: types.CanonicalLayoutBlank}
	const raw = `{"slides":[{"layout_id":"slideLayout9","slide_type":"blank","shape_grid":{"rows":[]}}]}`
	var in deckinput.PresentationInput
	if err := json.Unmarshal([]byte(raw), &in); err != nil {
		t.Fatal(err)
	}
	missing := func(layouts ...types.LayoutMetadata) bool {
		for _, f := range CollectSlideSubstanceFindings(&in, layouts...) {
			if f.Code == patterns.ErrCodeMissingTitle {
				return true
			}
		}
		return false
	}
	if missing(blank, types.LayoutMetadata{ID: "slideLayout2", Placeholders: []types.PlaceholderInfo{body}}) {
		t.Error("MISSING_TITLE on a blank canvas of a template with no title placeholder anywhere")
	}
	// A title layout the engine synthesized is not the template's own.
	if missing(blank, types.LayoutMetadata{ID: "slideLayout57", Synthesized: true, Placeholders: []types.PlaceholderInfo{title}}) {
		t.Error("a synthesized Blank + Title layout made a title-less template look titled")
	}
	if !missing(blank, types.LayoutMetadata{ID: "slideLayout2", Placeholders: []types.PlaceholderInfo{title, body}}) {
		t.Error("a blank canvas of a template that has title layouts must keep its title requirement")
	}
}

// The title-only waiver is by layout ROLE (cover, section divider, closing):
// a content slide holding nothing but a heading is empty on a Blank + Title or
// a Title Only layout too, whatever the layout looks like, and the verdict does
// not depend on the label the author wrote (go-slide-creator-pibr8).
func TestHeadingOnlyContentSlideIsEmptyOnAnyNonCoverLayout(t *testing.T) {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 500000, Y: 400000, Width: 10000000, Height: 900000}}
	layouts := []types.LayoutMetadata{
		{ID: "blank-title", CanonicalType: types.CanonicalLayoutBlankTitle, Tags: []string{"title-slide", "blank-title"}, Placeholders: []types.PlaceholderInfo{title}},
		{ID: "title-only", CanonicalType: types.CanonicalLayoutOneContent, Tags: []string{"content"}, Placeholders: []types.PlaceholderInfo{title}},
		{ID: "cover", CanonicalType: types.CanonicalLayoutTitleSlide, Placeholders: []types.PlaceholderInfo{title}},
		{ID: "divider", CanonicalType: types.CanonicalLayoutSectionDivider, Placeholders: []types.PlaceholderInfo{title}},
		{ID: "closing", CanonicalType: types.CanonicalLayoutClosing, Placeholders: []types.PlaceholderInfo{title}},
	}
	parse := func(raw string) deckinput.PresentationInput {
		var in deckinput.PresentationInput
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	heading := func(layout string) deckinput.PresentationInput {
		return parse(`{"slides":[{"layout_id":"` + layout + `","slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Where the year went"}]}]}`)
	}
	isEmpty := func(in deckinput.PresentationInput) bool {
		for _, f := range CollectSlideSubstanceFindings(&in, layouts...) {
			if f.Code == patterns.ErrCodeSlideNearlyEmpty {
				return true
			}
		}
		return false
	}
	for _, id := range []string{"blank-title", "title-only"} {
		if !isEmpty(heading(id)) {
			t.Errorf("heading-only content slide on %s must be SLIDE_NEARLY_EMPTY", id)
		}
	}
	for _, id := range []string{"cover", "divider", "closing"} {
		if isEmpty(heading(id)) {
			t.Errorf("heading-only slide on the %s layout is used as designed", id)
		}
	}
	// A takeaway line under the heading is the statement of a Title Only page.
	withTakeaway := parse(`{"slides":[{"layout_id":"title-only","slide_type":"content","takeaway":"Twelve trains are in service and eighteen more arrive by the 2027 handover.","content":[{"placeholder_id":"title","type":"text","text_value":"Fleet renewal is on schedule"}]}]}`)
	if isEmpty(withTakeaway) {
		t.Error("a heading plus a takeaway sentence on a Title Only layout is not empty")
	}
	drawn := parse(`{"slides":[{"layout_id":"blank-title","slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Where the year went"}],"shape_grid":{"rows":[]}}]}`)
	if isEmpty(drawn) {
		t.Error("a content slide with a grid drawn on it is not empty")
	}
}

// A layout_page slide fills the boxes of the layout the author named, so what
// the layout can hold decides what it is asked to carry: a Blank, a title-only
// or a one-line-box layout is not a heading with nothing under it
// (go-slide-creator-7hvey), and a layout with no title box is not missing its
// title even on a template that has titled layouts (go-slide-creator-6zkh0).
func TestLayoutPageIsJudgedAgainstWhatItsLayoutCanHold(t *testing.T) {
	box := types.BoundingBox{X: 500000, Y: 400000, Width: 10000000, Height: 900000}
	ph := func(id string, typ types.PlaceholderType, maxChars int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, Bounds: box, MaxChars: maxChars}
	}
	layouts := []types.LayoutMetadata{
		{ID: "slideLayout10", Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 60), ph("body", types.PlaceholderBody, 600)}},
		{ID: "slideLayout11", Placeholders: nil},
		{ID: "slideLayout12", CanonicalType: types.CanonicalLayoutOneContent, Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 60)}},
		{ID: "slideLayout13", Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 60), ph("body", types.PlaceholderBody, 25)}},
		{ID: "slideLayout14", Placeholders: []types.PlaceholderInfo{ph("body", types.PlaceholderBody, 20), ph("body_2", types.PlaceholderBody, 20)}},
		{ID: "slideLayout15", Placeholders: []types.PlaceholderInfo{ph("body", types.PlaceholderBody, 800)}},
	}
	const title = `{"placeholder_id":"title","type":"text","text_value":"Zero reportable injuries to passengers this year"}`
	const body = `{"placeholder_id":"body","type":"text","text_value":"Operating since 1998"}`
	build := func(kind, layout, content string) deckinput.SlideInput {
		var in deckinput.PresentationInput
		raw := `{"slides":[{"layout_id":"` + layout + `","slide_type":"content","content":[` + content + `]}]}`
		if err := json.Unmarshal([]byte(raw), &in); err != nil {
			t.Fatal(err)
		}
		in.Slides[0].SemanticKind = kind
		return in.Slides[0]
	}
	codes := func(s deckinput.SlideInput) map[string]bool {
		in := deckinput.PresentationInput{Slides: []deckinput.SlideInput{s}}
		out := map[string]bool{}
		for _, f := range CollectSlideSubstanceFindings(&in, layouts...) {
			out[f.Code] = true
		}
		return out
	}
	cases := []struct {
		name, kind, layout, content string
		empty, untitled             bool
	}{
		{"page on a title-only layout", "layout_page", "slideLayout12", title, false, false},
		{"page on a blank layout", "layout_page", "slideLayout11", ``, false, false},
		{"page on a 25-character box", "layout_page", "slideLayout13", title + "," + body, false, false},
		{"page on two 20-character boxes and no title", "layout_page", "slideLayout14", body, false, false},
		{"raw slide on the same title-only layout", "", "slideLayout12", title, true, false},
		{"raw slide on a 25-character box", "", "slideLayout13", title + "," + body, true, false},
		{"raw slide on a titleless layout of a titled template", "", "slideLayout14", body, true, true},
		{"page on a layout that can hold the minimum", "layout_page", "slideLayout10", title + "," + body, true, false},
		{"page without a title on a titleless layout that can hold the minimum", "layout_page", "slideLayout15", body, true, false},
		{"page on a titled layout, title left out", "layout_page", "slideLayout10", body, true, true},
	}
	for _, c := range cases {
		got := codes(build(c.kind, c.layout, c.content))
		if got[patterns.ErrCodeSlideNearlyEmpty] != c.empty {
			t.Errorf("%s: SLIDE_NEARLY_EMPTY = %v, want %v", c.name, got[patterns.ErrCodeSlideNearlyEmpty], c.empty)
		}
		if got[patterns.ErrCodeMissingTitle] != c.untitled {
			t.Errorf("%s: MISSING_TITLE = %v, want %v", c.name, got[patterns.ErrCodeMissingTitle], c.untitled)
		}
	}
}
