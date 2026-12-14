package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Implicit layout binding judges what a layout can hold: a title too long for
// a narrow display placeholder, a table the frame would cut
// (go-slide-creator-sj7r7), a layout that keeps its title at the foot of the
// slide (-141fa) or off it (-du959), and the big type of a statement layout
// (-emmis). Fixtures carry frames and type sizes; names are never read.

const inch = 914400

func titled(id, name string, w, h int64, pt int, phs ...types.PlaceholderInfo) types.LayoutMetadata {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: pt, FontFamily: "Arial",
		Bounds: types.BoundingBox{X: inch / 2, Y: inch / 2, Width: w, Height: h}}
	return types.LayoutMetadata{ID: id, Name: name, Placeholders: append([]types.PlaceholderInfo{title}, phs...)}
}

func framed(ph types.PlaceholderInfo, x, y, w, h int64) types.PlaceholderInfo {
	ph.Bounds = types.BoundingBox{X: x, Y: y, Width: w, Height: h}
	return ph
}

const actionTitle = "The hospital group consolidated twelve vendors into one platform contract"

func TestImplicitBindingRefusesALayoutWhoseTitleCannotHoldTheTitle(t *testing.T) {
	pic := types.PlaceholderInfo{ID: "picture", Index: 3, Type: types.PlaceholderImage}
	text := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 400}
	narrow := titled("slideLayout2", "Photo narrow", 4*inch, 3*inch/2, 4000,
		framed(pic, 5*inch, inch, 7*inch, 5*inch), framed(text, inch/2, 2*inch, 4*inch, 4*inch))
	wide := titled("slideLayout3", "Photo wide", 11*inch, 3*inch/2, 3200,
		framed(pic, 6*inch, 2*inch, 6*inch, 4*inch), framed(text, inch/2, 2*inch, 5*inch, 4*inch))
	body := map[string]any{"title": actionTitle, "image": "photo.png", "bullets": []any{"Twelve vendors became one"}}

	both := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{narrow, wide}})
	input, result := compileOne(t, KindImageCase, body)
	if BindKindLayouts(result, input, both) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("a long title bound to layout %q, want the wide-title layout; route: %+v", input.Slides[0].LayoutID, routeFinding(result))
	}

	// With no other layout the slide keeps its drawn form and the refusal says why.
	only := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{narrow}})
	input, result = compileOne(t, KindImageCase, body)
	if BindKindLayouts(result, input, only) != 0 {
		t.Fatalf("the narrow layout took a 70-character title: %q", input.Slides[0].LayoutID)
	}
	// A short title still binds there.
	short := map[string]any{"title": "One platform contract", "image": "photo.png", "bullets": []any{"Twelve vendors became one"}}
	input, result = compileOne(t, KindImageCase, short)
	if BindKindLayouts(result, input, only) != 1 {
		t.Errorf("a short title no longer binds to the narrow layout: %+v", routeFinding(result))
	}
}

func TestImplicitBindingRefusesATitleOverTwoLines(t *testing.T) {
	// 60pt in a 5.2in frame: the long title runs to five lines but the frame is
	// tall enough that the render fits it.
	tall := titled("slideLayout2", "Agenda-like", 5*inch, 5*inch, 6000,
		framed(types.PlaceholderInfo{ID: "table", Index: 3, Type: types.PlaceholderTable}, 6*inch, inch, 6*inch, 5*inch))
	cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{tall}})
	input, result := compileOne(t, KindTable, map[string]any{"title": actionTitle, "headers": []any{"A", "B"}, "rows": []any{[]any{"1", "2"}}})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatalf("a title of more than two lines bound to %q", input.Slides[0].LayoutID)
	}
}

func TestImplicitTableBindingRefusesAFrameThatWouldCutTheTable(t *testing.T) {
	tbl := types.PlaceholderInfo{ID: "table", Index: 3, Type: types.PlaceholderTable}
	small := titled("slideLayout2", "Table small", 11*inch, inch, 3200, framed(tbl, inch, 2*inch, 3*inch, inch))
	large := titled("slideLayout3", "Table large", 11*inch, inch, 3200, framed(tbl, inch/2, 2*inch, 12*inch, 4*inch))
	var rows []any
	for _, seg := range []string{"Enterprise", "Mid-market", "SMB", "Partners", "Public", "Total"} {
		rows = append(rows, []any{seg, "$20M", "$27M", "+35%", "Multi-year renewals and expanded seats across global accounts"})
	}
	body := map[string]any{"title": "Revenue by segment", "headers": []any{"Segment", "FY25", "FY26", "Change", "Drivers"}, "rows": rows}

	both := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{small, large}})
	input, result := compileOne(t, KindTable, body)
	if BindKindLayouts(result, input, both) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("table bound to %q, want the layout whose frame holds it; route: %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
	onlySmall := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{small}})
	input, result = compileOne(t, KindTable, body)
	if BindKindLayouts(result, input, onlySmall) != 0 {
		t.Fatalf("a six-row table bound to a 3in x 1in frame: %q", input.Slides[0].LayoutID)
	}
}

func TestImplicitBindingSkipsTitleAtTheFootAndHiddenTitleLayoutsForContentKinds(t *testing.T) {
	body := func(id string, idx int, x int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 600,
			Bounds: types.BoundingBox{X: x, Y: 2 * inch, Width: 5 * inch, Height: 4 * inch}}
	}
	foot := titled("slideLayout2", "Title and Content", 5*inch, inch, 3200, body("body", 1, 6*inch), body("body_2", 2, inch/2))
	foot.Placeholders[0].Bounds.Y = 5 * inch
	foot.Tags = []string{"title-at-bottom", "compact-title"}
	hidden := titled("slideLayout3", "Cards", 5*inch, inch, 3200, body("body", 1, 6*inch), body("body_2", 2, inch/2))
	hidden.Placeholders[0].Bounds.Y = -inch
	hidden.Tags = []string{"title-hidden"}
	ok := titled("slideLayout4", "Two Content", 11*inch, inch, 3200, body("body", 1, 6*inch), body("body_2", 2, inch/2))

	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{foot, hidden, ok}}
	cat := ImplicitKindCatalog(a)
	for _, kind := range []string{"executive_summary", "prose_2col"} {
		if got := cat[kind]; len(got) != 1 || got[0].LayoutID != "slideLayout4" {
			t.Errorf("%s layouts = %+v, want only slideLayout4", kind, got)
		}
	}
	// An author who names such a layout may have it.
	named := ImplicitKindCatalogWithin(a, func(types.LayoutMetadata) bool { return true })
	if got := named["prose_2col"]; len(got) != 3 {
		t.Errorf("named catalog prose_2col layouts = %d, want all three", len(got))
	}
}

func TestImplicitStatementAndQuoteTakeTheLargestType(t *testing.T) {
	small := types.PlaceholderInfo{ID: "caption", Index: 1, Type: types.PlaceholderBody, MaxChars: 93, FontSize: 1800,
		Bounds: types.BoundingBox{X: inch, Y: 5 * inch, Width: 5 * inch, Height: inch}}
	big := types.PlaceholderInfo{ID: "headline", Index: 2, Type: types.PlaceholderBody, MaxChars: 25, FontSize: 6600,
		Bounds: types.BoundingBox{X: 6 * inch, Y: inch, Width: 6 * inch, Height: 4 * inch}}
	for tag, kind := range map[string]string{"statement": "big_statement", "quote": "quote"} {
		lm := titled("slideLayout2", "Big "+tag, 6*inch, inch, 3200, small, big)
		lm.Tags = []string{tag}
		cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{lm}})
		got := cat[kind]
		if len(got) != 1 {
			t.Fatalf("%s layouts = %+v", kind, got)
		}
		lead := map[string]string{"big_statement": "statement", "quote": "quote"}[kind]
		follow := map[string]string{"big_statement": "context", "quote": "attribution"}[kind]
		if got[0].Actual[lead] != "headline" || got[0].Actual[follow] != "caption" {
			t.Errorf("%s: lead %q in %q, follow %q in %q; want the 66pt box to take the lead", kind, lead, got[0].Actual[lead], follow, got[0].Actual[follow])
		}
	}
}

func TestLargestFirstOrdersBySizeThenAreaAndKeepsFileOrderOnTies(t *testing.T) {
	ph := func(id string, pt int, w int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, FontSize: pt, Bounds: types.BoundingBox{Width: w, Height: inch}}
	}
	ids := func(in []types.PlaceholderInfo) string {
		var out []string
		for _, p := range in {
			out = append(out, p.ID)
		}
		return strings.Join(out, ",")
	}
	if got := ids(largestFirst([]types.PlaceholderInfo{ph("a", 1800, 9*inch), ph("b", 6600, inch)})); got != "b,a" {
		t.Errorf("size first: %s", got)
	}
	if got := ids(largestFirst([]types.PlaceholderInfo{ph("a", 1800, inch), ph("b", 1800, 9*inch)})); got != "b,a" {
		t.Errorf("equal size, larger frame first: %s", got)
	}
	if got := ids(largestFirst([]types.PlaceholderInfo{ph("a", 1800, inch), ph("b", 1800, inch)})); got != "a,b" {
		t.Errorf("full tie keeps file order: %s", got)
	}
	// A body with no type size of its own: the frame alone orders them.
	if got := ids(largestFirst([]types.PlaceholderInfo{ph("a", 0, inch), ph("b", 1400, 9*inch)})); got != "b,a" {
		t.Errorf("unsized body: %s", got)
	}
}

// A Quote layout that parks its title off the slide still takes a quote slide
// with a title, and the title is not measured against the hidden frame
// (go-slide-creator-du959).
func TestImplicitQuoteOnAHiddenTitleLayoutKeepsTheTitleSlotUnmeasured(t *testing.T) {
	quote := types.PlaceholderInfo{ID: "quote_body", Index: 1, Type: types.PlaceholderBody, MaxChars: 200, FontSize: 4000,
		Bounds: types.BoundingBox{X: inch, Y: 2 * inch, Width: 10 * inch, Height: 3 * inch}}
	who := types.PlaceholderInfo{ID: "who", Index: 2, Type: types.PlaceholderBody, MaxChars: 60, FontSize: 1800,
		Bounds: types.BoundingBox{X: inch, Y: 5 * inch, Width: 10 * inch, Height: inch}}
	lm := titled("slideLayout2", "Quote", 6*inch, inch/4, 4400, quote, who)
	lm.Placeholders[0].Bounds.Y = -inch / 3
	lm.Tags = []string{"quote", "title-hidden"}
	cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{lm}})
	got := cat["quote"]
	if len(got) != 1 {
		t.Fatalf("quote layouts = %+v", got)
	}
	if got[0].Title != nil {
		t.Errorf("a hidden title is measured: %+v", got[0].Title)
	}
	if _, ok := got[0].Slots["title"]; !ok {
		t.Error("the hidden title slot is dropped: the title text is no longer written")
	}
	input, result := compileOne(t, KindQuote, map[string]any{
		"title": "Customers say the platform halves cycle time for every one of their teams", "quote": "It paid for itself.", "attribution": "Maria Lopez", "role": "COO",
	})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("quote with a long title on a hidden-title layout: %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
}
