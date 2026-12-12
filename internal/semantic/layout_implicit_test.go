package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A template with no layout_hints still has layouts whose placeholders say
// what they hold (go-slide-creator-x6csu).

func implicitLayout1(id, name string, phs ...types.PlaceholderInfo) types.LayoutMetadata {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle}
	return types.LayoutMetadata{ID: id, Name: name, Placeholders: append([]types.PlaceholderInfo{title}, phs...)}
}

func implicitFixture() *types.TemplateAnalysis {
	body := func(id string, idx int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 900}
	}
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{
		implicitLayout1("slideLayout2", "One Content", body("body", 1)),
		implicitLayout1("slideLayout3", "Two Content", body("body", 1), body("body_2", 2)),
		implicitLayout1("slideLayout4", "Chart", types.PlaceholderInfo{ID: "chart_3", Index: 3, Type: types.PlaceholderChart}),
		implicitLayout1("slideLayout5", "Chart Dark", types.PlaceholderInfo{ID: "chart_3", Index: 3, Type: types.PlaceholderChart}),
		implicitLayout1("slideLayout6", "Table", types.PlaceholderInfo{ID: "table_3", Index: 3, Type: types.PlaceholderTable}),
		implicitLayout1("slideLayout7", "Picture and text",
			types.PlaceholderInfo{ID: "picture_3", Index: 3, Type: types.PlaceholderImage}, body("body", 1)),
		implicitLayout1("slideLayout8", "Section", types.PlaceholderInfo{ID: "num", Index: 1, Type: types.PlaceholderBody, Role: types.PlaceholderRoleSectionNumber}),
	}}
}

func TestImplicitCatalogReadsPlaceholders(t *testing.T) {
	cat := ImplicitKindCatalog(implicitFixture())
	if got := cat["chart_insight"]; len(got) != 2 || got[0].LayoutID != "slideLayout4" || !got[1].Variant || got[0].Actual["chart"] != "chart_3" {
		t.Errorf("chart layouts = %+v: base before variant, chart slot named by the placeholder id", got)
	}
	if got := cat["table"]; len(got) != 1 || got[0].Actual["table"] != "table_3" {
		t.Errorf("table layouts = %+v", got)
	}
	if got := cat["image_case"]; len(got) != 1 || got[0].Actual["image"] != "picture_3" {
		t.Errorf("image layouts = %+v", got)
	}
	if got := cat["executive_summary"]; len(got) != 1 || got[0].LayoutID != "slideLayout3" || len(got[0].Slots) != 3 {
		t.Errorf("exec summary layouts = %+v", got)
	}
	// Comparison stays drawn: the plain two-column body reads worse than the
	// pattern's rules and highlight.
	if len(cat["comparison"]) != 0 {
		t.Errorf("comparison bound implicitly: %+v", cat["comparison"])
	}
}

func TestImplicitExecutiveSummaryFillsTheTwoBodiesAndExplicitHintsWin(t *testing.T) {
	body := map[string]any{
		"title": "Two moves decide the year",
		"points": []any{
			map[string]any{"lead": "Fix retention.", "support": "Churn rose to 3.1%."},
			map[string]any{"lead": "Hold enterprise.", "support": "55% of new bookings."},
		},
		"bottom_line": "Fund a retention pod.",
	}
	input, result := compileOne(t, KindExecutiveSummary, body)
	if BindKindLayouts(result, input, ImplicitKindCatalog(implicitFixture())) != 1 {
		t.Fatalf("no implicit binding: %+v", routeFinding(result))
	}
	s := input.Slides[0]
	if s.LayoutID != "slideLayout3" || s.Pattern != nil || s.Takeaway != "Fund a retention pod." || len(s.Content) != 3 {
		t.Fatalf("slide = layout %q pattern %v takeaway %q content %d", s.LayoutID, s.Pattern, s.Takeaway, len(s.Content))
	}

	// A hint that binds the kind to another layout replaces the implicit one.
	a := implicitFixture()
	a.Metadata = &types.TemplateMetadata{LayoutHints: map[string]types.LayoutHint{
		"slideLayout2": {Kind: "columns", Slots: map[string]types.LayoutSlotHint{"title": {}, "body": {}}},
	}}
	cat := KindLayoutCatalogFor(a)
	if got := cat["executive_summary"]; len(got) != 1 || got[0].LayoutID != "slideLayout2" {
		t.Errorf("explicit hint lost to the implicit layouts: %+v", got)
	}
}

func TestImplicitChartAndTableTakeTheirPlaceholders(t *testing.T) {
	cat := ImplicitKindCatalog(implicitFixture())
	input, result := compileOne(t, KindChartInsight, map[string]any{
		"title": "Revenue accelerated",
		"chart": map[string]any{"type": "bar", "data": map[string]any{
			"categories": []any{"Q1", "Q2"}, "series": []any{map[string]any{"name": "R", "values": []any{1, 2}}}}},
	})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout4" {
		t.Fatalf("chart: layout %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
	if c := input.Slides[0].Content; len(c) != 2 || c[1].PlaceholderID != "chart_3" {
		t.Errorf("chart content = %+v", c)
	}
	input, result = compileOne(t, KindTable, map[string]any{
		"title": "Segments", "headers": []any{"A", "B"}, "rows": []any{[]any{"1", "2"}, []any{"3", "4"}},
	})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout6" {
		t.Fatalf("table: layout %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
}

func TestImplicitNearMissIsSilent(t *testing.T) {
	// The chart layout has no text slot: insights would be dropped. With a
	// hint that is the author's to fix; on a derived layout the author cannot act on it, so there is no finding.
	cat := ImplicitKindCatalog(implicitFixture())
	input, result := compileOne(t, KindChartInsight, map[string]any{
		"title":    "Revenue accelerated",
		"insights": []any{"Up 41%."},
		"chart": map[string]any{"type": "bar", "data": map[string]any{
			"categories": []any{"Q1", "Q2"}, "series": []any{map[string]any{"name": "R", "values": []any{1, 2}}}}},
	})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("insights bound to a chart layout with no text slot")
	}
	if d := routeFinding(result); d != nil {
		t.Errorf("route finding = %+v, want none", d)
	}
}

// Tag- and placeholder-derived bindings (go-slide-creator-fdjlj): a layout with
// a picture and a text box per person is a team layout when the slide has the
// photos; the name tags (quote, big-number) say what the other layouts hold.
func taggedFixture() *types.TemplateAnalysis {
	body := func(id string, idx int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 400}
	}
	img := func(id string, idx int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderImage}
	}
	with := func(l types.LayoutMetadata, tags ...string) types.LayoutMetadata { l.Tags = tags; return l }
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{
		with(implicitLayout1("slideLayout2", "Triple Text & Picture", img("pic1", 10), img("pic2", 11), img("pic3", 12), body("t1", 1), body("t2", 2), body("t3", 3)), "image-grid"),
		with(implicitLayout1("slideLayout3", "Quote", body("quote_body", 1), body("who", 2)), "quote"),
		with(implicitLayout1("slideLayout4", "Big numbers", body("n1", 1), body("l1", 2), body("n2", 3), body("l2", 4)), "big-number"),
	}}
}

func TestImplicitTeamNeedsEveryPhoto(t *testing.T) {
	cat := ImplicitKindCatalog(taggedFixture())
	if got := cat["team"]; len(got) != 1 || got[0].Actual["member_2.photo"] != "pic2" || got[0].Actual["member_3.text"] != "t3" {
		t.Fatalf("team layouts = %+v", got)
	}
	members := func(photos bool) map[string]any {
		var ms []any
		for _, n := range []string{"Ann", "Bo", "Cy"} {
			m := map[string]any{"name": n, "role": "Lead", "bio": "Runs it."}
			if photos {
				m["photo"] = n + ".png"
			}
			ms = append(ms, m)
		}
		return map[string]any{"title": "The leads", "members": ms}
	}
	input, result := compileOne(t, KindTeam, members(false))
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("a team with no photos took a photo layout")
	}
	if d := routeFinding(result); d != nil {
		t.Errorf("route finding = %+v, want none (derived layout)", d)
	}
	input, result = compileOne(t, KindTeam, members(true))
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("team with photos: layout %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
	pics, texts := 0, 0
	for _, c := range input.Slides[0].Content {
		switch c.Type {
		case "image":
			pics++
		case "text":
			texts++
		}
	}
	if pics != 3 || texts != 4 {
		t.Errorf("content: %d pictures, %d texts, want 3 and 4 (title + three people)", pics, texts)
	}
}

func TestImplicitQuoteAndBigNumberFoldWhatTheLayoutLacks(t *testing.T) {
	cat := ImplicitKindCatalog(taggedFixture())
	input, result := compileOne(t, KindQuote, map[string]any{
		"title": "Customers pay back fast", "quote": "It paid for itself.", "attribution": "Maria Lopez", "role": "COO",
	})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("quote: layout %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
	input, result = compileOne(t, KindKPISnapshot, map[string]any{
		"title": "Onboarding got faster",
		"kpis":  []any{map[string]any{"value": "42%", "label": "Faster", "delta": "+8 pts"}, map[string]any{"value": "98%", "label": "Uptime"}},
	})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout4" {
		t.Fatalf("kpi: layout %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
}
