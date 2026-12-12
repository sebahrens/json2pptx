package semantic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Lists on the template's own Title + Content layout (go-slide-creator-fdjlj,
// -x6csu): a dense list of plain items renders into the body placeholder with
// the template's paragraph style; a sparse one, or one with a column or marker
// only the drawn pattern shows, keeps its pattern.

const emu = 12700

func contentFixture() *types.TemplateAnalysis {
	ph := func(id string, t types.PlaceholderType, idx int, x, y, w, h int64, pt int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: t, Index: idx, FontSize: pt * 100, FontFamily: "Arial", MaxChars: 900,
			Bounds: types.BoundingBox{X: x * emu, Y: y * emu, Width: w * emu, Height: h * emu}}
	}
	layout := func(id, name, bg string, tags []string, phs ...types.PlaceholderInfo) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: name, Tags: tags, BackgroundHex: bg, Placeholders: phs}
	}
	title := ph("title", types.PlaceholderTitle, 0, 40, 30, 880, 60, 32)
	return &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{
		// A colour-block variant of the plain page: not the deck's page.
		layout("slideLayout2", "Text on blue", "#0A1F5C", []string{"content"}, title, ph("body", types.PlaceholderBody, 1, 40, 110, 880, 360, 24)),
		layout("slideLayout3", "Text on white", "#FFFFFF", []string{"content"}, title, ph("body", types.PlaceholderBody, 1, 40, 110, 880, 360, 24)),
		// The title beside the body: an overview, not a page of text.
		layout("slideLayout4", "Overview", "#FFFFFF", []string{"content"},
			ph("title", types.PlaceholderTitle, 0, 40, 30, 300, 400, 32), ph("body", types.PlaceholderBody, 1, 380, 110, 540, 360, 24)),
		// For another purpose than a body slide.
		layout("slideLayout5", "Appendix", "#FFFFFF", []string{"content"}, title, ph("body", types.PlaceholderBody, 1, 40, 110, 880, 360, 24)),
	}}
}

func denseActions(n int) []any {
	var out []any
	for i := 1; i <= n; i++ {
		out = append(out, fmt.Sprintf("Action %d: agree the scope, the owner and the success measure with the sponsor before the board", i))
	}
	return out
}

func TestImplicitListKindsPickThePlainPage(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	for _, kind := range []string{"next_steps", "checklist", "agenda"} {
		ls := cat[kind]
		if len(ls) != 1 || ls[0].LayoutID != "slideLayout3" {
			t.Errorf("%s layouts = %+v, want the white page with the title above the body", kind, ls)
		}
	}
}

func TestImplicitNextStepsDenseListFillsTheBodyPlaceholder(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	input, result := compileOne(t, KindNextSteps, map[string]any{
		"title": "Twelve actions land the pilot", "actions": denseActions(12), "decisions": []any{"Approve the budget"},
	})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("dense list not bound: %+v", routeFinding(result))
	}
	s := input.Slides[0]
	if s.LayoutID != "slideLayout3" || s.Pattern != nil || len(s.Content) != 2 {
		t.Fatalf("slide = layout %q pattern %v content %d", s.LayoutID, s.Pattern, len(s.Content))
	}
	c := s.Content[1]
	if c.PlaceholderID != "body" || c.Type != "bullet_groups" || c.BulletGroupsValue == nil || len(c.BulletGroupsValue.Groups) != 2 {
		t.Fatalf("body content = %+v", c)
	}
	if g := c.BulletGroupsValue.Groups[1]; g.Header != "Decisions requested" || len(g.Bullets) != 1 {
		t.Errorf("decision group = %+v", g)
	}
}

func TestImplicitListStaysDrawnWhenSparseOrRicher(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	cases := map[string]struct {
		kind SlideKind
		body map[string]any
	}{
		"sparse list leaves the page empty": {KindNextSteps, map[string]any{"title": "Three actions", "actions": []any{"Scope the pilot", "Hire the pod", "Report to the board"}}},
		"owner and date columns": {KindNextSteps, map[string]any{"title": "Owners", "actions": []any{
			map[string]any{"action": "Scope the pilot", "owner": "COO", "date": "15 Oct"}, map[string]any{"action": "Hire the pod", "owner": "VP"}}}},
		"marked current section": {KindAgenda, map[string]any{"title": "Agenda", "current": 2, "sections": denseActions(12)}},
		"done/open states":       {KindChecklist, map[string]any{"title": "Gate", "items": []any{map[string]any{"label": "Scope agreed", "state": "done"}, map[string]any{"label": "Approval", "state": "open"}, map[string]any{"label": "Handover", "state": "open"}}}},
	}
	for name, c := range cases {
		input, result := compileOne(t, c.kind, c.body)
		if BindKindLayouts(result, input, cat) != 0 {
			t.Errorf("%s: bound to %q", name, input.Slides[0].LayoutID)
		}
		if d := routeFinding(result); d != nil {
			t.Errorf("%s: a miss on a derived layout must emit no finding, got %+v", name, d)
		}
	}
}

func TestImplicitChecklistDetailsBecomeBoldHeadersOverBullets(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	var items []any
	for i := 1; i <= 7; i++ {
		items = append(items, map[string]any{"label": fmt.Sprintf("Requirement %d is met", i), "detail": "The sponsor and the delivery leads signed the baseline with named owners for every change"})
	}
	input, result := compileOne(t, KindChecklist, map[string]any{"title": "Seven requirements", "items": items})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[1]
	if c.Type != "bullet_groups" || len(c.BulletGroupsValue.Groups) != 7 || c.BulletGroupsValue.Groups[0].Header != "Requirement 1 is met" {
		t.Errorf("content = %+v", c)
	}
}

func TestImplicitListNeedsAPlainPage(t *testing.T) {
	a := contentFixture()
	a.Layouts = a.Layouts[2:4] // only the overview and the appendix remain
	if cat := ImplicitKindCatalog(a); len(cat["next_steps"]) != 0 || len(cat["agenda"]) != 0 {
		t.Errorf("lists bound to an overview or appendix layout: %+v", cat)
	}
}
