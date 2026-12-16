package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A kind bound to a designer layout fills it as layout_page would
// (go-slide-creator-unhiz, -i2z5m, -woreu).

// gridFixtureColumnMajor lists the cells down each column in the layout:
// h1 h2 (left column) then h3 h4 (right column).
func gridFixtureColumnMajor() *types.TemplateAnalysis {
	a := gridFixture()
	l := &a.Layouts[0]
	by := map[string]types.PlaceholderInfo{}
	for _, p := range l.Placeholders {
		by[p.ID] = p
	}
	l.Placeholders = nil
	for _, id := range []string{"title", "h1", "t1", "h2", "t2", "h3", "t3", "h4", "t4"} {
		l.Placeholders = append(l.Placeholders, by[id])
	}
	return a
}

func fourItems() map[string]any {
	return map[string]any{
		"title": "Four documents", "layout": "Grid 2x2",
		"items": []any{
			map[string]any{"lead": "One", "support": "a"}, map[string]any{"lead": "Two", "support": "b"},
			map[string]any{"lead": "Three", "support": "c"}, map[string]any{"lead": "Four", "support": "d"},
		},
	}
}

// A grid the layout lists down its columns takes item 2 under item 1.
func TestPlainListFollowsAColumnMajorSlotOrder(t *testing.T) {
	a := gridFixtureColumnMajor()
	input, result := compileOne(t, KindPlainList, fourItems())
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("not bound: %+v", result.Diagnostics)
	}
	for id, want := range map[string]string{"h1": "One", "h2": "Two", "h3": "Three", "h4": "Four"} {
		if got := contentText(&input.Slides[0], id); got != want {
			t.Errorf("%s = %q, want %q (column-major slot order)", id, got, want)
		}
	}
}

// A grid the layout lists row by row keeps reading row by row.
func TestPlainListFollowsARowMajorSlotOrder(t *testing.T) {
	a := gridFixture()
	input, result := compileOne(t, KindPlainList, fourItems())
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("not bound: %+v", result.Diagnostics)
	}
	for id, want := range map[string]string{"h1": "One", "h3": "Two", "h2": "Three", "h4": "Four"} {
		if got := contentText(&input.Slides[0], id); got != want {
			t.Errorf("%s = %q, want %q (row-major slot order)", id, got, want)
		}
	}
}

// Photos are optional: a team of members with no photo binds a layout that has
// a photo frame per person, and the frames stay empty (no refusal, no note).
func TestTeamWithoutPhotosBindsAPhotoLayout(t *testing.T) {
	a := nameAndBioCardsFixture()
	members := make([]any, 4)
	for i := range members {
		members[i] = map[string]any{"name": fmt.Sprintf("Person %c", 'A'+i), "role": "Director", "bio": "Ran the migration."}
	}
	input, result := compileOne(t, KindTeam, map[string]any{"title": "The team", "members": members, "layout": "Team grid"})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("team without photos refused the photo layout: %+v", result.Diagnostics)
	}
	for _, c := range input.Slides[0].Content {
		if c.Type == "image" {
			t.Errorf("an image was invented for %q", c.PlaceholderID)
		}
	}
}

// A drawn team slide with no title does not need a title placeholder, and a
// photo placeholder it has no photo for is no obstacle: the layout is hostable.
func TestTeamHostableOnATitlelessPhotoLayout(t *testing.T) {
	l := types.LayoutMetadata{ID: "slideLayout25", Name: "Team circles", Placeholders: []types.PlaceholderInfo{
		{ID: "body", Type: types.PlaceholderBody, Index: 1, MaxChars: 200, FontSize: 1600, Bounds: drawnBox(500000, 1000000, 8000000, 3500000)},
		{ID: "pic", Type: types.PlaceholderImage, Index: 2, Bounds: drawnBox(500000, 500000, 600000, 600000)},
	}}
	a := &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{l}}
	titleless := &deckinput.SlideInput{}
	if ok, why := hostableLayout(&a.Layouts[0], a, KindTeam, titleless); !ok {
		t.Errorf("a titleless team slide refused: %s", why)
	}
	text := "The team"
	titled := &deckinput.SlideInput{Content: []deckinput.ContentInput{{PlaceholderID: "title", Type: "text", TextValue: &text}}}
	if ok, why := hostableLayout(&a.Layouts[0], a, KindTeam, titled); ok || !strings.Contains(why, "no title placeholder") {
		t.Errorf("a titled slide on a titleless layout: ok=%v why=%q", ok, why)
	}
	if _, why := hostableLayout(&a.Layouts[0], a, KindPillars, titleless); strings.Contains(why, "picture") == false && why == "" {
		t.Errorf("a pillars slide must still be refused over the picture placeholder it would cover")
	}
}

// Titles never block: an author who names the layout keeps it whatever the
// length of the title (the render wraps and shrinks it).
func TestNamedLayoutIsNotRefusedOverTheTitle(t *testing.T) {
	pic := types.PlaceholderInfo{ID: "picture", Index: 3, Type: types.PlaceholderImage}
	text := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 400}
	narrow := titled("slideLayout2", "Photo narrow", 4*inch, inch/4, 4000,
		framed(pic, 5*inch, inch, 7*inch, 5*inch), framed(text, inch/2, 2*inch, 4*inch, 4*inch))
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{narrow}}
	body := map[string]any{"title": actionTitle, "image": "photo.png", "bullets": []any{"Twelve vendors became one"}, "layout": "Photo narrow"}
	input, result := compileOne(t, KindImageCase, body)
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("the named layout was refused over its title: %+v", result.Diagnostics)
	}
	// go-slide-creator-i2z5m: the slide stays, and an advisory says the title
	// does not fit the frame it wraps and shrinks in.
	var note *diagnostics.Diagnostic
	for i := range result.Diagnostics {
		if d := &result.Diagnostics[i]; d.Path == "slides[0].title" && d.Code == string(diagnostics.CodeSemanticLayoutRoute) {
			note = d
		}
	}
	if note == nil || note.Severity != diagnostics.SeverityInfo || !strings.Contains(note.Message, "title") {
		t.Errorf("want an advisory about the title on the named layout, got %+v", result.Diagnostics)
	}
}

// layout_page takes {lead, bullets} in one slot: a lead paragraph over a list.
func TestLayoutPageSlotTakesALeadOverBullets(t *testing.T) {
	v := map[string]any{"lead": "We were recognised.", "bullets": []any{"1st in Scotland", "13th in the group"}}
	if got := slides.SlotValueKind(v); got != slides.SlotLeadBullets {
		t.Fatalf("kind = %q", got)
	}
	input, _ := compileOne(t, KindLayoutPage, map[string]any{"layout": "L", "title": "T", "slots": map[string]any{"body": v}})
	var found bool
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "body" && c.BodyAndBulletsValue != nil {
			found = true
			if c.BodyAndBulletsValue.Body != "We were recognised." || len(c.BodyAndBulletsValue.Bullets) != 2 || !c.BodyAndBulletsValue.InheritLead {
				t.Errorf("lead and bullets not carried: %+v", c.BodyAndBulletsValue)
			}
		}
	}
	if !found {
		t.Errorf("no body_and_bullets content for the slot: %+v", input.Slides[0].Content)
	}
}

// A kind that sets a lead over bullets in a bound layout keeps the layout's own
// weight for the lead.
func TestImageCaseLeadOverBulletsInheritsTheLayoutWeight(t *testing.T) {
	pic := types.PlaceholderInfo{ID: "picture", Index: 3, Type: types.PlaceholderImage}
	text := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 800, FontSize: 2400, FontFamily: "Arial"}
	l := titled("slideLayout2", "Photo wide", 11*inch, 3*inch/2, 3200,
		framed(pic, 6*inch, 2*inch, 6*inch, 4*inch), framed(text, inch/2, 2*inch, 5*inch, 4*inch))
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{l}}
	input, result := compileOne(t, KindImageCase, map[string]any{
		"title": "Research", "image": "photo.png", "layout": "Photo wide",
		"body": "Recognised by the REF.", "bullets": []any{"1st in Scotland", "13th in the group"},
	})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("not bound: %+v", result.Diagnostics)
	}
	for _, c := range input.Slides[0].Content {
		if c.BodyAndBulletsValue != nil && !c.BodyAndBulletsValue.InheritLead {
			t.Errorf("the lead would be forced bold on the designer's layout")
		}
	}
}

// A kind never sets a size below the layout's own: where the text does not
// fit at it the render shrinks it, as for a slot filled by name.
func TestBoundListKeepsTheLayoutSizeWhereTheRenderFitsIt(t *testing.T) {
	pic := types.PlaceholderInfo{ID: "picture", Index: 3, Type: types.PlaceholderImage}
	text := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 800, FontSize: 2400, FontFamily: "Arial"}
	l := titled("slideLayout2", "Photo wide", 11*inch, 3*inch/2, 3200,
		framed(pic, 6*inch, 2*inch, 6*inch, 4*inch), framed(text, inch/2, 2*inch, 5*inch, 5*inch/2))
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{l}}
	input, result := compileOne(t, KindImageCase, map[string]any{
		"title": "Inclusive", "image": "photo.png", "layout": "Photo wide",
		"body": strings.Repeat("The University is committed to building an inclusive and welcoming community. ", 4),
	})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 {
		t.Fatalf("not bound: %+v", result.Diagnostics)
	}
	for _, c := range input.Slides[0].Content {
		if c.PlaceholderID == "body" && c.FontSize != nil && *c.FontSize < 24 {
			t.Errorf("the body was sized at %vpt, below the layout's 24pt", *c.FontSize)
		}
	}
}

// layout_page takes its own subtitle line (go-slide-creator-woreu): it fills the
// layout's subtitle box, slots.subtitle wins over it, and a layout with no such
// box drops it with a warning rather than an error.
func TestLayoutPageSubtitleFillsTheSubtitleBox(t *testing.T) {
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{{ID: "slideLayout2", Name: "Sub", Placeholders: []types.PlaceholderInfo{
		{ID: "title", Index: 0, Type: types.PlaceholderTitle},
		{ID: "subtitle", Index: 1, Type: types.PlaceholderSubtitle},
		{ID: "body", Index: 2, Type: types.PlaceholderBody},
	}}, {ID: "slideLayout3", Name: "Plain", Placeholders: []types.PlaceholderInfo{
		{ID: "title", Index: 0, Type: types.PlaceholderTitle},
		{ID: "body", Index: 1, Type: types.PlaceholderBody},
	}}}}
	input, result := compileOne(t, KindLayoutPage, map[string]any{
		"layout": "Sub", "title": "T", "subtitle": "Under the title", "slots": map[string]any{"body": "x"},
	})
	if BindLayoutPages(result, input, a, nil) != 1 {
		t.Fatalf("not placed: %+v", result.Diagnostics)
	}
	if got := contentText(&input.Slides[0], "subtitle"); got != "Under the title" {
		t.Errorf("subtitle = %q", got)
	}
	input, result = compileOne(t, KindLayoutPage, map[string]any{
		"layout": "Plain", "title": "T", "subtitle": "Under the title", "slots": map[string]any{"body": "x"},
	})
	BindLayoutPages(result, input, a, nil)
	var warned bool
	for _, d := range result.Diagnostics {
		if d.Path == "slides[0].subtitle" || strings.HasSuffix(d.Path, ".subtitle") {
			warned = d.Severity == "warning"
		}
		if d.Severity == "error" {
			t.Errorf("error for a subtitle on a layout without one: %+v", d)
		}
	}
	if !warned {
		t.Errorf("no subtitle warning: %+v", result.Diagnostics)
	}
}

// A measured mid-word break on a layout the author named is a warning that
// names a wider layout able to host the slide (go-slide-creator-i2z5m).
func TestNamedLayoutMidWordBreakWarnsAndNamesAWiderLayout(t *testing.T) {
	pic := types.PlaceholderInfo{ID: "picture", Index: 3, Type: types.PlaceholderImage}
	text := types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 400}
	mk := func(id, name string, w int64) types.LayoutMetadata {
		return titled(id, name, w, inch/2, 4000,
			framed(pic, 5*inch, inch, 7*inch, 5*inch), framed(text, inch/2, 2*inch, 4*inch, 4*inch))
	}
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{mk("slideLayout2", "Photo narrow", inch), mk("slideLayout3", "Photo wide", 11*inch)}}
	body := map[string]any{"title": "Interoperability standardisation", "image": "photo.png", "bullets": []any{"Twelve vendors became one"}, "layout": "Photo narrow"}
	input, result := compileOne(t, KindImageCase, body)
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 || input.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("the named layout was not kept: %+v", result.Diagnostics)
	}
	var note *diagnostics.Diagnostic
	for i := range result.Diagnostics {
		if d := &result.Diagnostics[i]; d.Path == "slides[0].title" && d.Code == string(diagnostics.CodeSemanticLayoutRoute) {
			note = d
		}
	}
	if note == nil || note.Severity != diagnostics.SeverityWarning || !strings.Contains(note.Message, "mid-word") || !strings.Contains(note.Message, "Photo wide") {
		t.Errorf("want a mid-word warning naming the wider layout, got %+v", result.Diagnostics)
	}
}
