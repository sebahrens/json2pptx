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

// denseActions are n actions that stay inside the 80-word body budget a list
// bound to the body placeholder must keep (go-slide-creator-vy4az).
func denseActions(n int) []any {
	text := "Action %d: agree the scope, the owner and the success measure with the sponsor"
	if n > 6 {
		text = "Action %d: agree scope, owner and measure with the sponsor"
	}
	var out []any
	for i := 1; i <= n; i++ {
		out = append(out, fmt.Sprintf(text, i))
	}
	return out
}

func TestImplicitListKindsPickThePlainPage(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	for _, kind := range []string{"next_steps", "checklist", "agenda_subtitled"} {
		ls := cat[kind]
		if len(ls) != 1 || ls[0].LayoutID != "slideLayout3" {
			t.Errorf("%s layouts = %+v, want the white page with the title above the body", kind, ls)
		}
	}
	// A plain agenda keeps its numbered rows: on a plain page of text it is an
	// unnumbered list (go-slide-creator-qnql8).
	if ls := cat["agenda"]; len(ls) != 0 {
		t.Errorf("agenda bound to a plain page: %+v", ls)
	}
}

// An agenda of more subtitled sections than the drawn rows hold goes to the
// body placeholder with every subtitle, the fill test waived
// (go-slide-creator-1m4sv); a plain agenda, or a short subtitled one, stays
// drawn.
func TestImplicitSubtitledAgendaOverTheDrawnRowsBinds(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	var secs []any
	for _, s := range []string{"Where we are", "What we found", "What we recommend", "What it costs", "Risks we carry", "People and organisation"} {
		secs = append(secs, map[string]any{"title": s, "subtitle": "One line about " + s})
	}
	input, result := compileOne(t, KindAgenda, map[string]any{"title": "What we cover", "sections": secs})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[len(input.Slides[0].Content)-1]
	if c.BulletGroupsValue == nil || len(c.BulletGroupsValue.Groups) != 6 || len(c.BulletGroupsValue.Groups[5].Bullets) != 1 {
		t.Errorf("agenda content = %+v, want six groups with their subtitles", c)
	}
	input, result = compileOne(t, KindAgenda, map[string]any{"title": "What we cover", "sections": secs[:4]})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("four subtitled sections left the drawn rows")
	}
	input, result = compileOne(t, KindAgenda, map[string]any{"title": "What we cover", "sections": denseActions(8)})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Error("a plain agenda was bound to a plain page")
	}
}

func TestImplicitNextStepsDenseListFillsTheBodyPlaceholder(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	input, result := compileOne(t, KindNextSteps, map[string]any{
		"title": "Seven actions land the pilot", "actions": denseActions(7), "decisions": []any{"Approve the budget"},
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
		items = append(items, map[string]any{"label": fmt.Sprintf("Requirement %d met", i), "detail": "The sponsor signed the baseline with named owners"})
	}
	input, result := compileOne(t, KindChecklist, map[string]any{"title": "Seven requirements", "items": items})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[1]
	if c.Type != "bullet_groups" || len(c.BulletGroupsValue.Groups) != 7 || c.BulletGroupsValue.Groups[0].Header != "Requirement 1 met" {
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

// A table in the body frame binds when that frame is as large as the zone the
// drawn table takes, so the native table (grown to the drawn grid's type and
// height) is not a smaller exhibit; a shorter frame keeps the drawn table
// (go-slide-creator-k9xyl).
func TestImplicitTableBindsToABodyFrameAsLargeAsTheDrawnZone(t *testing.T) {
	spec := map[string]any{"title": "Sites", "headers": []any{"Site", "Cost"}, "rows": []any{[]any{"Lyon", "1.08"}, []any{"Zurich", "0.97"}}}
	bodyH := func(h int64) *types.TemplateAnalysis {
		a := contentFixture()
		for i := range a.Layouts {
			for j := range a.Layouts[i].Placeholders {
				if ph := &a.Layouts[i].Placeholders[j]; ph.Type == types.PlaceholderBody {
					ph.Bounds.Height = h * emu
				}
			}
		}
		return a
	}
	full := ImplicitKindCatalog(bodyH(430))
	if ls := full["table"]; len(ls) != 1 || ls[0].LayoutID != "slideLayout3" || ls[0].Actual["table"] != "body" {
		t.Fatalf("table layouts for a body spanning the zone = %+v", ls)
	}
	input, result := compileOne(t, KindTable, spec)
	if BindKindLayouts(result, input, full) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("table not bound to the body layout: %q %+v", input.Slides[0].LayoutID, routeFinding(result))
	}
	if short := ImplicitKindCatalog(bodyH(300)); len(short["table"]) != 0 {
		t.Errorf("a body 300pt of a 430pt zone took a table: %+v", short["table"])
	}
	// Designer templates' own content frames run 87-92% of the drawn zone: the
	// table sits in them, editable, within a tenth of the drawn height
	// (go-slide-creator-esqnl). The same reach keeps the 300pt frame out.
	if near := ImplicitKindCatalog(bodyH(385)); len(near["table"]) != 1 {
		t.Errorf("a body 385pt of a 430pt zone (90%%) kept the table drawn: %+v", near["table"])
	}
}

// A table whose takeaway sits beside it is a drawn composition: on the body
// layout the takeaway would fall outside the template frame, so it stays drawn;
// and a layout whose title is set at another size than the title-only layout's
// would change the title treatment between slides, so it takes no table.
func TestImplicitTableKeepsBesideTakeawayAndTitleTreatment(t *testing.T) {
	a := contentFixture()
	for i := range a.Layouts {
		for j := range a.Layouts[i].Placeholders {
			if ph := &a.Layouts[i].Placeholders[j]; ph.Type == types.PlaceholderBody {
				ph.Bounds.Height = 430 * emu
			}
		}
	}
	cat := ImplicitKindCatalog(a)
	input, result := compileOne(t, KindTable, map[string]any{"title": "Sites", "headers": []any{"Site", "Cost"}, "rows": []any{[]any{"Lyon", "1.08"}, []any{"Zurich", "0.97"}},
		"takeaway": "Lyon costs most.", "takeaway_placement": "beside"})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Errorf("a table with a beside takeaway bound to %q", input.Slides[0].LayoutID)
	}

	titled := ImplicitKindCatalog(withTitleOnlyLayout(a, 4400))
	if len(titled["table"]) != 0 {
		t.Errorf("a 32pt title on the body layout beside a 44pt title-only layout took a table: %+v", titled["table"])
	}
}

// withTitleOnlyLayout adds a title-only layout whose title is set at the size
// (hundredths of a point), the layout a drawn table slide goes on.
func withTitleOnlyLayout(a *types.TemplateAnalysis, size int) *types.TemplateAnalysis {
	out := *a
	out.Layouts = append(append([]types.LayoutMetadata{}, a.Layouts...), types.LayoutMetadata{
		ID: "slideLayout9", Name: "Blank + Title", BackgroundHex: "#FFFFFF",
		Placeholders: []types.PlaceholderInfo{{ID: "title", Type: types.PlaceholderTitle, FontSize: size,
			Bounds: types.BoundingBox{X: 40 * emu, Y: 30 * emu, Width: 880 * emu, Height: 60 * emu}}},
	})
	return &out
}

// A list over the 80-word body budget stays drawn: bound to the body
// placeholder it would be a blocking BODY_TOO_LONG, which the drawn rows are
// not (go-slide-creator-vy4az).
func TestImplicitListOverTheBodyWordBudgetStaysDrawn(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Twelve actions land the pilot", "actions": denseActions(12)})
	if BindKindLayouts(result, input, cat) != 0 {
		t.Errorf("a %d-word list bound to the body placeholder", 12*10)
	}
	if d := routeFinding(result); d != nil {
		t.Errorf("a derived layout's miss must be silent, got %+v", d)
	}
}
