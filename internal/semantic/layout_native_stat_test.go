package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Multi-body stat layouts, a picture page with one text body, a titleless quote
// layout and a table beside text (go-slide-creator-fdjlj).

func bodyPh(id string, idx int, x, y, w, h int64, pt int) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, Index: idx, FontSize: pt * 100, FontFamily: "Arial", MaxChars: 200,
		Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
}

// withChars sets the character capacity the analysis gives the placeholder.
func withChars(ph types.PlaceholderInfo, chars int) types.PlaceholderInfo {
	ph.MaxChars = chars
	return ph
}

var statTitle = types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 3200, Bounds: types.BoundingBox{X: 40 * emu, Y: 30 * emu, Width: 880 * emu, Height: 60 * emu}}

// purdueStat is a stat layout shaped like purdue's BodySlide-3Column-Stat: a
// strip under the title, then per column a heading, a 60pt value, a label and a
// description, numbered in an order that is not the reading order.
func purdueStat(cols int) types.LayoutMetadata {
	// The capacities are the ones the real file analyses to: the 60pt value
	// boxes hold 3 characters, which is no badge (go-slide-creator-z7as4).
	phs := []types.PlaceholderInfo{statTitle, withChars(bodyPh("body", 11, 40, 100, 880, 30, 20), 42)}
	for c := 0; c < cols; c++ {
		x, n := int64(40+c*290), 20+c*10
		phs = append(phs,
			withChars(bodyPh("head"+string(rune('a'+c)), n, x, 150, 260, 30, 24), 9),
			withChars(bodyPh("val"+string(rune('a'+c)), n+1, x, 190, 260, 59, 60), 3),
			withChars(bodyPh("lab"+string(rune('a'+c)), n+2, x, 270, 260, 30, 16), 20),
			withChars(bodyPh("desc"+string(rune('a'+c)), n+3, x, 330, 260, 150, 14), 139))
	}
	return types.LayoutMetadata{ID: "slideLayout27", Name: "BodySlide-3Column-Stat", Tags: []string{"content", "columns-3", "big-number"}, BackgroundHex: "#FFFFFF", Placeholders: phs}
}

func kpiBody(n int, withDelta bool) map[string]any {
	var kpis []any
	for _, k := range []map[string]any{
		{"value": "$48M", "label": "ARR", "delta": "Up 41% on the prior year"},
		{"value": "118%", "label": "Net retention", "delta": "Up from 109% a year ago"},
		{"value": "41d", "label": "Sales cycle", "delta": "Down from 52 days"},
		{"value": "2.4%", "label": "Logo churn", "delta": "Up from 1.9%"},
	}[:n] {
		if !withDelta {
			delete(k, "delta")
		}
		kpis = append(kpis, k)
	}
	return map[string]any{"title": "Three numbers carry the quarter", "kpis": kpis}
}

func TestStatLayoutColumnsAreReadFromGeometry(t *testing.T) {
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{purdueStat(3)}}
	cat := ImplicitKindCatalog(a)
	if len(cat["executive_summary"]) != 0 || len(cat["prose_2col"]) != 0 {
		t.Fatalf("a stat layout took a column kind: %+v", cat["executive_summary"])
	}
	input, result := compileOne(t, KindKPISnapshot, kpiBody(3, true))
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	// Value into the 60pt body of its column, label into the body under it,
	// the delta into the description under that: whatever the file order.
	want := map[string]string{"vala": "$48M", "laba": "ARR", "desca": "Up 41% on the prior year", "valc": "41d", "labc": "Sales cycle"}
	got := map[string]string{}
	for _, c := range input.Slides[0].Content {
		if c.TextValue != nil {
			got[c.PlaceholderID] = *c.TextValue
		}
	}
	for id, text := range want {
		if got[id] != text {
			t.Errorf("placeholder %s = %q, want %q (all: %v)", id, got[id], text, got)
		}
	}
	// The heading and the strip stay empty.
	for _, id := range []string{"heada", "body"} {
		if _, filled := got[id]; filled {
			t.Errorf("placeholder %s was filled", id)
		}
	}
}

func TestStatLayoutNeedsItsDescriptionsAndTheRightCount(t *testing.T) {
	cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{purdueStat(3)}})
	// No description for any figure: the columns would stand half empty.
	input, result := compileOne(t, KindKPISnapshot, kpiBody(3, false))
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("figures without descriptions bound to a layout that holds one under each")
	}
	// Four figures on a three-column layout.
	input, result = compileOne(t, KindKPISnapshot, kpiBody(4, true))
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("four figures bound to a three-column layout")
	}
}

// A picture page with a title, a picture and one body takes the heading as the
// bold lead of that body instead of refusing the slide.
func TestImageCaseHeadingLeadsTheOnlyBody(t *testing.T) {
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{ID: "slideLayout35", Name: "Text and Photo", BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{statTitle, bodyPh("body", 1, 40, 110, 400, 360, 20),
			{ID: "pic", Type: types.PlaceholderImage, Index: 2, Bounds: types.BoundingBox{X: 480 * emu, Y: 110 * emu, Width: 440 * emu, Height: 360 * emu}}}}}}
	input, result := compileOne(t, KindImageCase, map[string]any{
		"title": "The Zurich hub runs three shifts", "image": map[string]any{"path": "hub.png"},
		"heading": "Night shifts", "body": "They cut the queue by a third.",
	})
	if BindKindLayouts(result, input, ImplicitKindCatalog(a)) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "body" {
			if c.BulletGroupsValue == nil || len(c.BulletGroupsValue.Groups) != 1 || c.BulletGroupsValue.Groups[0].Header != "Night shifts" ||
				c.BulletGroupsValue.Groups[0].Body != "They cut the queue by a third." {
				t.Fatalf("body = %+v", c)
			}
			return
		}
	}
	t.Fatal("no body content")
}

// A quote layout with no title placeholder takes a quote that has no title; a
// titled quote keeps its drawn slide, since the title would have nowhere to go.
func TestTitlelessQuoteLayoutTakesOnlyATitlelessQuote(t *testing.T) {
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{ID: "slideLayout9", Name: "Quote", Tags: []string{"quote"}, BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{bodyPh("quote", 1, 40, 110, 880, 200, 32), bodyPh("who", 2, 40, 330, 880, 40, 18)}}}}
	cat := ImplicitKindCatalog(a)
	if _, hasTitle := cat["quote"][0].Slots["title"]; len(cat["quote"]) != 1 || hasTitle {
		t.Fatalf("quote layouts = %+v", cat["quote"])
	}
	input, result := compileOne(t, KindQuote, map[string]any{"quote": "It paid for itself.", "attribution": "Maria Lopez", "role": "COO"})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout9" {
		t.Fatalf("titleless quote: layout %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
	input, result = compileOne(t, KindQuote, map[string]any{"title": "Customers pay back fast", "quote": "It paid for itself.", "attribution": "Maria Lopez"})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Errorf("a titled quote bound to a layout with no title: layout %q", input.Slides[0].LayoutID)
	}
}

// A table takes the layout that holds it alone before one with a text
// placeholder it has nothing for.
func TestTableTakesTheTableAloneLayout(t *testing.T) {
	tbl := func(id, name string, bodies ...types.PlaceholderInfo) types.LayoutMetadata {
		phs := append([]types.PlaceholderInfo{statTitle, {ID: "tbl", Type: types.PlaceholderTable, Index: 10,
			Bounds: types.BoundingBox{X: 40 * emu, Y: 110 * emu, Width: 600 * emu, Height: 360 * emu}}}, bodies...)
		return types.LayoutMetadata{ID: id, Name: name, BackgroundHex: "#FFFFFF", Placeholders: phs}
	}
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{
		tbl("slideLayout4", "Table + Text", bodyPh("txt", 11, 660, 110, 260, 360, 18)),
		tbl("slideLayout5", "Table"),
	}}
	input, result := compileOne(t, KindTable, map[string]any{"title": "Sites", "headers": []any{"Site", "Cost"}, "rows": []any{[]any{"Lyon", "1.08"}, []any{"Zurich", "0.97"}}})
	if BindKindLayouts(result, input, ImplicitKindCatalog(a)) != 1 || input.Slides[0].LayoutID != "slideLayout5" {
		t.Fatalf("layout %q, want the table-only slideLayout5 (%+v)", input.Slides[0].LayoutID, routeFinding(result))
	}
}
