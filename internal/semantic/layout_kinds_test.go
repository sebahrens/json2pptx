package semantic

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
	"github.com/sebahrens/json2pptx/internal/types"
)

// bigCatalog is the layout catalog of the large designer-template fixture:
// team-3 / team-4, quote, statement, picture-left and picture-grid-4 declare a
// kind and slots (go-slide-creator-w5h5k).
func bigCatalog(t *testing.T) *types.TemplateMetadata {
	t.Helper()
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	analysis, err := template.Analyze(fx.WriteFile(t, "big.pptx"), nil, false)
	if err != nil {
		t.Fatal(err)
	}
	if analysis.Metadata == nil {
		t.Fatal("the fixture carries no metadata")
	}
	return analysis.Metadata
}

func compileOne(t *testing.T, kind SlideKind, body map[string]any) (*deckinput.PresentationInput, *CompileResult) {
	t.Helper()
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: kind, Body: body}}}
	input, result, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatalf("compile %s: %v", kind, err)
	}
	return input, result
}

func routeFinding(result *CompileResult) *diagnostics.Diagnostic {
	for i := range result.Diagnostics {
		if result.Diagnostics[i].Code == string(diagnostics.CodeSemanticLayoutRoute) {
			return &result.Diagnostics[i]
		}
	}
	return nil
}

func teamBody(n int) map[string]any {
	members := make([]any, n)
	for i := range members {
		members[i] = map[string]any{"name": "Person " + string(rune('A'+i)), "role": "Role", "bio": "Short bio."}
	}
	return map[string]any{"title": "The team", "members": members}
}

func contentSlots(s *deckinput.SlideInput) map[string]string {
	out := map[string]string{}
	for _, c := range s.Content {
		switch {
		case c.TextValue != nil:
			out[c.PlaceholderID] = *c.TextValue
		case c.ImageValue != nil:
			out[c.PlaceholderID] = "image:" + c.ImageValue.Path
		}
	}
	return out
}

func TestTeamRendersOnBoundLayout(t *testing.T) {
	md := bigCatalog(t)
	cat := KindLayoutCatalog(md)
	if len(cat["team"]) != 2 {
		t.Fatalf("team layouts = %+v, want team-3 and team-4", cat["team"])
	}

	input, result := compileOne(t, KindTeam, teamBody(3))
	if input.Slides[0].Pattern == nil || input.Slides[0].Pattern.Name != "team-bios" {
		t.Fatalf("unbound compile should use team-bios, got %+v", input.Slides[0])
	}
	if n := BindKindLayouts(result, input, cat); n != 1 {
		t.Fatalf("bound %d slides, want 1", n)
	}
	slide := input.Slides[0]
	if slide.Pattern != nil || slide.LayoutID == "blank-title" || slide.LayoutID == "" {
		t.Fatalf("slide not on a bound layout: layout=%q pattern=%v", slide.LayoutID, slide.Pattern)
	}
	got := contentSlots(&slide)
	if got["title"] != "The team" || got["member_1.text"] != "Person A\nRole\nShort bio." || got["member_3.text"] != "Person C\nRole\nShort bio." {
		t.Errorf("slots = %v", got)
	}
	if _, has := got["member_4.text"]; has {
		t.Errorf("a fourth member slot was filled: %v", got)
	}
	d := routeFinding(result)
	if d == nil || d.Severity != diagnostics.SeverityInfo || d.Details["route"] != "layout" || d.Details["layout_id"] != slide.LayoutID {
		t.Errorf("route finding = %+v", d)
	}

	// Four members take the other layout of the pair.
	input, result = compileOne(t, KindTeam, teamBody(4))
	BindKindLayouts(result, input, cat)
	if three := slide.LayoutID; input.Slides[0].LayoutID == three || input.Slides[0].Pattern != nil {
		t.Errorf("4 members: layout %q (3-member layout %q), pattern %v", input.Slides[0].LayoutID, three, input.Slides[0].Pattern)
	}
}

func TestTeamFallsBackToPatternWhenNoLayoutFits(t *testing.T) {
	md := bigCatalog(t)
	cat := KindLayoutCatalog(md)
	input, result := compileOne(t, KindTeam, teamBody(5))
	before, _ := json.Marshal(input)
	if n := BindKindLayouts(result, input, cat); n != 0 {
		t.Fatalf("5 members bound %d slides", n)
	}
	after, _ := json.Marshal(input)
	if string(before) != string(after) {
		t.Error("a slide no layout fits must keep its pattern output unchanged")
	}
	d := routeFinding(result)
	if d == nil || d.Details["route"] != "pattern" || d.Details["reason"] == "" {
		t.Errorf("route finding = %+v", d)
	}
}

func TestNoBindingsLeavesCompileUntouched(t *testing.T) {
	input, result := compileOne(t, KindTeam, teamBody(3))
	before, _ := json.Marshal(input)
	n := len(result.Diagnostics)
	if BindKindLayouts(result, input, nil) != 0 || KindLayoutCatalog(&types.TemplateMetadata{}) != nil {
		t.Fatal("an empty catalog must bind nothing")
	}
	after, _ := json.Marshal(input)
	if string(before) != string(after) || len(result.Diagnostics) != n {
		t.Error("a template without kind bindings changed the compile")
	}
}

func TestAuthoredOverrideKeepsPattern(t *testing.T) {
	md := bigCatalog(t)
	cat := KindLayoutCatalog(md)
	body := teamBody(3)
	body["pattern"] = "team-bios"
	input, result := compileOne(t, KindTeam, body)
	if BindKindLayouts(result, input, cat) != 0 || input.Slides[0].Pattern == nil {
		t.Errorf("an explicit pattern must keep the pattern: %+v", input.Slides[0])
	}
}

func TestFieldWithoutSlotKeepsPattern(t *testing.T) {
	cat := slidesCatalog(map[string]int{"title": 0, "member_1.name": 0, "member_1.role": 0})
	input, result := compileOne(t, KindTeam, teamBody(1)) // a bio, and no bio slot
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("a bio with no slot would be dropped; the pattern must keep it")
	}
	d := routeFinding(result)
	if d == nil || d.Details["route"] != "pattern" {
		t.Errorf("finding = %+v", d)
	}
}

func TestBigStatementAndPhotoGridRouteAndFallback(t *testing.T) {
	md := bigCatalog(t)
	cat := KindLayoutCatalog(md)

	statement := map[string]any{"statement": "Delivery is a habit.", "context": "Our principle"}
	input, result := compileOne(t, KindBigStatement, statement)
	// The context is a plain line under the statement, never a quote
	// attribution (go-slide-creator-2ux8b).
	if input.Slides[0].Pattern != nil || input.Slides[0].ShapeGrid == nil {
		t.Fatalf("unbound big_statement with a context should be a plain block, not a pull-quote: %+v", input.Slides[0])
	}
	// The statement layout has a statement slot but no context slot: the
	// context would be dropped, so the block stays.
	if BindKindLayouts(result, input, cat) != 0 || input.Slides[0].ShapeGrid == nil {
		t.Fatalf("statement slide moved with a dropped context: %v", contentSlots(&input.Slides[0]))
	}
	delete(statement, "context")
	input, result = compileOne(t, KindBigStatement, statement)
	if input.Slides[0].ShapeGrid == nil {
		t.Fatalf("a statement with no context is a plain block: %+v", input.Slides[0])
	}
	BindKindLayouts(result, input, cat)
	if got := contentSlots(&input.Slides[0]); input.Slides[0].ShapeGrid != nil || got["statement"] != "Delivery is a habit." {
		t.Errorf("statement did not take the bound layout: %v grid=%v", got, input.Slides[0].ShapeGrid)
	}

	grid := map[string]any{"title": "Offices", "items": []any{
		map[string]any{"image": "a.png", "heading": "Zurich", "body": "Hub"},
		map[string]any{"image": "b.png", "heading": "Austin"},
	}}
	input, result = compileOne(t, KindPhotoGrid, grid)
	if input.Slides[0].ShapeGrid == nil {
		t.Fatalf("unbound photo_grid should draw a shape grid: %+v", input.Slides[0])
	}
	BindKindLayouts(result, input, cat)
	// The bound layout holds exactly four items, so two fall back.
	if input.Slides[0].ShapeGrid == nil {
		t.Errorf("2 items must not fill a 4-item layout: %v", contentSlots(&input.Slides[0]))
	}
	grid["items"] = append(grid["items"].([]any),
		map[string]any{"image": "c.png", "heading": "Singapore"}, map[string]any{"image": "d.png", "heading": "Tokyo", "body": "Desk"})
	input, result = compileOne(t, KindPhotoGrid, grid)
	BindKindLayouts(result, input, cat)
	got := contentSlots(&input.Slides[0])
	if input.Slides[0].ShapeGrid != nil || got["item_4.image"] != "image:d.png" || got["item_4.text"] != "Tokyo\nDesk" || got["item_1.text"] != "Zurich\nHub" {
		t.Errorf("4 items did not fill the layout: %v", got)
	}
}

// A slide that keeps its pattern because only layouts derived without a hint
// were tried gets no route finding: the author cannot act on it.
func TestImplicitOnlyMissEmitsNoRouteFinding(t *testing.T) {
	cat := slides.KindLayouts{"team": {{LayoutID: "implicit-team", Implicit: true, Slots: map[string]int{"title": 0, "member_1.name": 0}}}}
	input, result := compileOne(t, KindTeam, teamBody(3))
	if BindKindLayouts(result, input, cat) != 0 {
		t.Fatal("no implicit layout fits three members")
	}
	if d := routeFinding(result); d != nil {
		t.Errorf("an implicit-only miss must emit no finding, got %+v", d)
	}
}
