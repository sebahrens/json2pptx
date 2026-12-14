package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A template with no layout_hints still has layouts whose placeholders say
// what they hold (go-slide-creator-x6csu).

func implicitLayout1(id, name string, phs ...types.PlaceholderInfo) types.LayoutMetadata {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle}
	return types.LayoutMetadata{ID: id, Name: name, BackgroundHex: "#FFFFFF", Placeholders: append([]types.PlaceholderInfo{title}, phs...)}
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

// A person-per-box layout has no name / role / bio hierarchy, so team and
// photo grid slides keep their drawn cards unless a hint binds them.
func TestImplicitTeamStaysDrawn(t *testing.T) {
	cat := ImplicitKindCatalog(taggedFixture())
	if len(cat["team"]) != 0 || len(cat["photo_grid"]) != 0 {
		t.Fatalf("team / photo_grid derived: %+v %+v", cat["team"], cat["photo_grid"])
	}
	var ms []any
	for _, n := range []string{"Ann", "Bo", "Cy"} {
		ms = append(ms, map[string]any{"name": n, "role": "Lead", "bio": "Runs it.", "photo": n + ".png"})
	}
	input, result := compileOne(t, KindTeam, map[string]any{"title": "The leads", "members": ms})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("a team with photos took a derived layout")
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

// A cover layout whose canonical type is unset but whose tag says title-slide
// is no column layout, and a column with no type size is still measured
// (go-slide-creator-d2u9l).
func TestImplicitSkipsTaggedCoverAndMeasuresUnsizedColumns(t *testing.T) {
	body := func(id string, idx int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 900,
			Bounds: types.BoundingBox{Width: 4000000, Height: 450000}}
	}
	cover := implicitLayout1("slideLayout2", "Title Slide-H-Blk-2", body("kicker", 1), body("sub", 2))
	cover.Tags = []string{"title-slide"}
	if cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{cover}}); len(cat) != 0 {
		t.Fatalf("a title-slide layout took kinds: %+v", cat)
	}
	plain := implicitLayout1("slideLayout3", "Two strips", body("a", 1), body("b", 2))
	cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{plain}})
	got := cat["prose_2col"]
	if len(got) != 1 || got[0].Boxes["body"].Pt == 0 {
		t.Fatalf("an unsized column is not measured: %+v", got)
	}
}

// A closing slide takes the template's ending layout, a title-family page,
// rather than a body layout where its subtitle would be a lone bullet; asks
// still go through the drawn rows or the content layout
// (go-slide-creator-cppu2).
func TestImplicitClosingTakesTheEndingLayout(t *testing.T) {
	body := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 600}
	ending := implicitLayout1("slideLayout27", "Ending Slide (Logo)")
	ending.Tags = []string{"title-slide"}
	content := implicitLayout1("slideLayout7", "U State Custom Slide", body)
	content.Tags = []string{"content"}
	cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{content, ending}})
	if got := cat["closing"]; len(got) != 1 || got[0].LayoutID != "slideLayout27" {
		t.Fatalf("closing layouts = %+v, want the ending layout", got)
	}
	input, result := compileOne(t, KindClosing, map[string]any{"title": "Questions", "subtitle": "Position paper"})
	if BindKindLayouts(result, input, cat) != 1 || input.Slides[0].LayoutID != "slideLayout27" || input.Slides[0].SlideType != "title" {
		t.Fatalf("closing slide = %+v", input.Slides[0])
	}
	input, result = compileOne(t, KindClosing, map[string]any{"title": "Next", "bullets": []any{"Approve", "Confirm"}})
	BindKindLayouts(result, input, cat)
	if input.Slides[0].LayoutID == "slideLayout27" {
		t.Error("closing asks were placed on the ending layout, which has no body for them")
	}
}

// The ending layout is found from its name in any language of the shared layout
// vocabulary: "Abschlussfolie" and "Cierre" bind a closing slide just as
// "Ending Slide" does (go-slide-creator-d6d1i, finishing -l4a28).
func TestImplicitClosingTakesAForeignNamedEndingLayout(t *testing.T) {
	body := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 600}
	for _, name := range []string{"Abschlussfolie", "Cierre", "Chiusura", "Page de clôture", "Vielen Dank"} {
		ending := implicitLayout1("slideLayout27", name)
		ending.Tags = []string{"title-slide"}
		content := implicitLayout1("slideLayout7", "Titel und Inhalt", body)
		content.Tags = []string{"content"}
		cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{content, ending}})
		if got := cat["closing"]; len(got) != 1 || got[0].LayoutID != "slideLayout27" {
			t.Errorf("%q: closing layouts = %+v, want the ending layout", name, got)
		}
	}
}

// A one-body statement layout sets the statement and its context in one
// style, so a statement with a context stays drawn (big display type over a
// small muted line), and a statement that would need shrinking to fit does too
// (go-slide-creator-hy6ix).
func TestImplicitOneBodyStatementStaysDrawnWithContextOrShrink(t *testing.T) {
	body := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, FontSize: 2800, FontFamily: "Arial", MaxChars: 600,
		Bounds: types.BoundingBox{X: 500000, Y: 1500000, Width: 5000000, Height: 2000000}}
	lm := types.LayoutMetadata{ID: "slideLayout5", Name: "Statement", Tags: []string{"statement"}, Placeholders: []types.PlaceholderInfo{body}}
	cat := ImplicitKindCatalog(&types.TemplateAnalysis{Layouts: []types.LayoutMetadata{lm}})
	if len(cat["big_statement"]) != 1 {
		t.Fatalf("statement layout not derived: %+v", cat)
	}
	input, result := compileOne(t, KindBigStatement, map[string]any{"statement": "Great delivery is a habit.", "context": "Our operating principle"})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("a statement with context was folded into one body")
	}
	input, result = compileOne(t, KindBigStatement, map[string]any{"statement": "Great delivery is a habit."})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Errorf("a short statement was not bound: %+v", routeFinding(result))
	}
	long := "Do we remain an office-first employer, or do we become a neighbourhood-first one, with staff based in the estates they serve and a small shared hub in place of the head office?"
	input, result = compileOne(t, KindBigStatement, map[string]any{"statement": long})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("a statement that needs shrinking was bound")
	}
}

// A takeaway band or source line is not drawn across a layout's own column
// rules: the slide keeps its drawn form (go-slide-creator-zslnv).
func TestImplicitLayoutWithRulesThroughTheBandStaysDrawn(t *testing.T) {
	body := map[string]any{
		"title": "Two moves decide the year",
		"points": []any{
			map[string]any{"lead": "Fix retention.", "support": "Churn rose to 3.1%."},
			map[string]any{"lead": "Hold enterprise.", "support": "55% of new bookings."},
		},
		"bottom_line": "Fund a retention pod.",
	}
	for _, tc := range []struct {
		crosses bool
		want    int
	}{{false, 1}, {true, 0}} {
		cat := ImplicitKindCatalog(implicitFixture())
		list := cat["executive_summary"]
		if len(list) != 1 {
			t.Fatalf("exec summary layouts = %+v", list)
		}
		list[0].RuleCrossesBand = func(string, bool) bool { return tc.crosses }
		input, result := compileOne(t, KindExecutiveSummary, body)
		if got := BindKindLayouts(result, input, cat); got != tc.want {
			t.Errorf("rules crossing=%v: bound %d slides, want %d", tc.crosses, got, tc.want)
		}
	}
}

func TestRuleCrossesOnlyARuleRunningThroughTheLine(t *testing.T) {
	rule := types.DecorRegion{Y: 1686757, Height: 4256844, Width: 12700}
	if !ruleCrosses([]types.DecorRegion{rule}, 5124852) {
		t.Error("a column rule running past the band line must cross it")
	}
	if ruleCrosses([]types.DecorRegion{rule}, 6000000) || ruleCrosses([]types.DecorRegion{rule}, 1000000) {
		t.Error("a rule that ends above or starts below the line does not cross it")
	}
}

// A layout whose text runs rotated binds to no kind, whatever its
// placeholders hold (go-slide-creator-km48k).
func TestImplicitCatalogSkipsVerticalTextLayouts(t *testing.T) {
	a := implicitFixture()
	body := func(id string, idx int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 900}
	}
	bodyPr := implicitLayout1("slideLayout20", "Title and Vertical Text", body("body", 1))
	bodyPr.VerticalText = true
	typed := implicitLayout1("slideLayout21", "Vertical Title and Text", body("body", 1), body("body_2", 2))
	typed.SlideLayoutType = "vertTitleAndTx"
	a.Layouts = append(a.Layouts, bodyPr, typed)
	for kind, ls := range ImplicitKindCatalog(a) {
		for _, l := range ls {
			if l.LayoutID == "slideLayout20" || l.LayoutID == "slideLayout21" {
				t.Errorf("%s binds the vertical-text layout %s", kind, l.LayoutID)
			}
		}
	}
}
