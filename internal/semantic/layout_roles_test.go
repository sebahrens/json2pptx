package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// twoUpFixture is a template whose Two Content layout carries a text placeholder
// per view and the template's own two-column tag.
func twoUpFixture(tags ...string) *types.TemplateAnalysis {
	ph := func(id string, idx int, x int64) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: types.PlaceholderBody, Index: idx, FontSize: 2000, FontFamily: "Arial", MaxChars: 900,
			Bounds: types.BoundingBox{X: x * emu, Y: 125 * emu, Width: 442 * emu, Height: 300 * emu}}
	}
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, FontSize: 3600, Bounds: types.BoundingBox{X: 32 * emu, Y: 28 * emu, Width: 896 * emu, Height: 85 * emu}}
	return &types.TemplateAnalysis{SlideWidth: 960 * emu, SlideHeight: 540 * emu, Layouts: []types.LayoutMetadata{{
		ID: "slideLayout3", Name: "Two Content", Tags: tags, BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{title, ph("body", 1, 32), ph("body_2", 2, 486)},
	}}}
}

func twoUpComparison(highlight bool) map[string]any {
	items := func(prefix string) []any {
		var out []any
		for _, s := range []string{"first point with enough words to wrap on its line", "second point with enough words to wrap on its line",
			"third point with enough words to wrap on its line", "fourth point with enough words to wrap on its line", "fifth point with enough words to wrap on its line"} {
			out = append(out, prefix+" "+s)
		}
		return out
	}
	body := map[string]any{"title": "Build or buy", "columns": []any{
		map[string]any{"header": "Build", "items": items("Build")},
		map[string]any{"header": "Buy", "items": items("Buy")},
	}}
	if highlight {
		body["highlight_column"] = "Build"
	}
	return body
}

// A two-column comparison that fills the template's own Two Content layout sits
// on it by default; one that asks for what only the drawn pattern shows (a
// highlighted column) keeps the pattern; a plain two-body layout the template
// does not call two-column is not taken (go-slide-creator-qslw4).
func TestTwoColumnComparisonTakesTheTemplatesTwoContentLayout(t *testing.T) {
	input, result := compileOne(t, KindComparison, twoUpComparison(false))
	cat := ImplicitKindCatalog(twoUpFixture("content", "two-column"))
	if len(cat["comparison"]) != 1 || !cat["comparison"][0].TwoUp {
		t.Fatalf("comparison catalog = %+v, want the tagged Two Content layout", cat["comparison"])
	}
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("comparison not bound on Two Content: %+v", routeFinding(result))
	}
	if got := input.Slides[0].LayoutID; got != "slideLayout3" || input.Slides[0].Pattern != nil {
		t.Errorf("slide on layout %q pattern %v, want slideLayout3 and no pattern", got, input.Slides[0].Pattern)
	}

	input, result = compileOne(t, KindComparison, twoUpComparison(true))
	if BindKindLayouts(result, input, cat) != 0 || input.Slides[0].Pattern == nil && input.Slides[0].ShapeGrid == nil && input.Slides[0].Compose == nil {
		t.Errorf("a comparison with a highlighted column left its pattern: layout %q", input.Slides[0].LayoutID)
	}

	if got := ImplicitKindCatalog(twoUpFixture())["comparison"]; len(got) != 0 {
		t.Errorf("an untagged two-body layout took the comparison: %+v", got)
	}
	dark := twoUpFixture("two-column")
	dark.Layouts[0].BackgroundHex = "#0A1F5C"
	if got := ImplicitKindCatalog(dark)["comparison"]; len(got) != 0 {
		t.Errorf("a dark Two Content layout took the comparison: %+v", got)
	}
}

// roleFixture has a Section Divider, a Closing layout and the Two Content one.
func roleFixture() *types.TemplateAnalysis {
	a := twoUpFixture("content", "two-column")
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle}
	a.Layouts = append(a.Layouts,
		types.LayoutMetadata{ID: "slideLayout4", Name: "Section Divider", Tags: []string{"section-header"}, CanonicalType: types.CanonicalLayoutSectionDivider, BackgroundHex: "#FFFFFF",
			Placeholders: []types.PlaceholderInfo{title}},
		types.LayoutMetadata{ID: "slideLayout5", Name: "Closing", Tags: []string{"title-slide", "closing"}, CanonicalType: types.CanonicalLayoutClosing, BackgroundHex: "#FFFFFF",
			Placeholders: []types.PlaceholderInfo{title, {ID: "subtitle", Type: types.PlaceholderSubtitle}}})
	return a
}

// One info names every slide that sits on a layout built for its role, so an
// agent can veto a choice; a slide that names its own layout is left out.
func TestRoleLayoutsAreNamedInOneInfo(t *testing.T) {
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{
		{Kind: KindSection, Body: map[string]any{"title": "Where we stand"}},
		{Kind: KindComparison, Body: twoUpComparison(false)},
		{Kind: KindClosing, Body: map[string]any{"title": "Questions", "subtitle": "Approve the budget"}},
		{Kind: KindSection, Body: map[string]any{"title": "Named by the author", "layout": "Section Divider"}},
	}}
	input, result, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatal(err)
	}
	a := roleFixture()
	BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a)
	NoteRoleLayouts(result, input, a)
	var roles []diagnostics.Diagnostic
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticLayoutRoute) && d.Details["route"] == "roles" {
			roles = append(roles, d)
		}
	}
	if len(roles) != 1 {
		t.Fatalf("want one role info, got %+v", result.Diagnostics)
	}
	d := roles[0]
	if d.Severity != diagnostics.SeverityInfo {
		t.Errorf("severity = %v, want info", d.Severity)
	}
	for _, want := range []string{"slide 2 (comparison) on \"Two Content\""} {
		if !strings.Contains(d.Message, want) {
			t.Errorf("message lacks %q: %s", want, d.Message)
		}
	}
	if strings.Contains(d.Message, "slide 4") || strings.Contains(d.Message, "(section)") || strings.Contains(d.Message, "(closing)") {
		t.Errorf("the slide that named its own layout is reported: %s", d.Message)
	}
	// meta.layout_map: [] opts out of the defaults, and so of the note.
	result.IR.LayoutMap = []LayoutMapEntry{}
	before := len(result.Diagnostics)
	NoteRoleLayouts(result, input, a)
	if len(result.Diagnostics) != before {
		t.Errorf("an empty layout_map still drew a role info")
	}
}

// The deck's layout choices are not narrated one default at a time: moving drawn
// slides onto the template's own canvas and unifying the ground raise no finding
// (go-slide-creator-qslw4).
func TestDefaultLayoutMovesRaiseNoRouteInfo(t *testing.T) {
	a := contentFixture()
	a.SlideWidth, a.SlideHeight = 960*emu, 540*emu
	beige := a.Layouts[1]
	beige.ID, beige.BackgroundHex = "slideLayout9", "#DDD9C3"
	a.Layouts = append(a.Layouts, beige)
	in := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{{LayoutID: "slideLayout3"}, {LayoutID: "slideLayout3"}, {LayoutID: "slideLayout9"}}}
	res := &CompileResult{IR: &DeckIR{Slides: []SlideIR{{}, {}, {}}}}
	if n := UnifyDeckGround(res, in, a); n != 1 {
		t.Fatalf("moved = %d, want 1", n)
	}
	if len(res.Diagnostics) != 0 {
		t.Errorf("unifying the ground raised %+v", res.Diagnostics)
	}
}

// The breadth finding offers a layout only when it is a plain light page and
// differs in structure from the layout the slide is on and from the other
// proposals: no twins, no dark grounds (go-slide-creator-qslw4).
func TestLayoutBreadthOffersNoDarkGroundsAndNoTwins(t *testing.T) {
	a := drawnFixture()
	dark := a.Layouts[0]
	dark.ID, dark.Name, dark.BackgroundHex = "slideLayout30", "Wide Content Dark", "#1F2A44"
	twin := a.Layouts[0]
	twin.ID, twin.Name = "slideLayout31", "Wide Content Twin"
	a.Layouts = append(a.Layouts[:len(a.Layouts)-1], titleOnlyLayout("slideLayout10", "Title Only"), dark, twin)
	onLightGround(a)
	a.Layouts[len(a.Layouts)-2].BackgroundHex = "#1F2A44" // onLightGround leaves a set ground alone
	input, result := breadthDeck(t, 8)
	slidesOn(input, "slideLayout10")
	NoteNarrowLayoutBreadth(result, input, a)
	names := namedBreadthLayouts(result)
	if len(names) == 0 {
		t.Fatalf("want proposals, got %+v", result.Diagnostics)
	}
	seen := map[string]bool{}
	for _, n := range names {
		if strings.Contains(n, "Dark") {
			t.Errorf("proposed the dark layout %q", n)
		}
		if strings.HasPrefix(n, "Wide Content") {
			if seen["wide"] {
				t.Errorf("proposed two structurally identical layouts: %v", names)
			}
			seen["wide"] = true
		}
		if n == "Title Only" {
			t.Errorf("proposed the layout the slides already sit on")
		}
	}
}
