package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Correctness of the layout_map and layout_page findings (da-review-20261213:
// go-slide-creator-ycjiq, rfvfe, 9557r, vm07b, 0m6gf, cc33b, uabte).

// A slot name with a dot or a bracket (item_2.image) is one member of slots:
// the finding's path says so, and the suggestion counts as the slot names do.
func TestLayoutMapSlotFindingsAddressTheMemberAndSuggestOneNaming(t *testing.T) {
	spec := &DeckSpec{Meta: DeckMeta{LayoutMap: []LayoutMapEntry{{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{
		"item_1.image":     "picA",
		"item_2.img":       "picB",
		"items[1].heading": "capB",
		"items[2].image":   "picC",
	}}}}}
	s := &semDiags{}
	validateMetaLayoutMap(spec, s)
	want := map[string]string{
		`meta.layout_map[0].slots.item_2\.img`:         "item_2.image",
		`meta.layout_map[0].slots.items\[1\]\.heading`: "item_2.heading", // 0-based items[1] is the second item
		`meta.layout_map[0].slots.items\[2\]\.image`:   "item_3.image",
	}
	for _, d := range s.out {
		sug, ok := want[d.Path]
		if !ok {
			t.Errorf("unexpected finding at %q: %s", d.Path, d.Message)
			continue
		}
		delete(want, d.Path)
		if d.Fix == nil || d.Fix.Params["did_you_mean"] != sug || !strings.Contains(d.Message, fmt.Sprintf("%q", sug)) {
			t.Errorf("%s: fix = %+v message %q, want the suggestion %q", d.Path, d.Fix, d.Message, sug)
		}
	}
	for path := range want {
		t.Errorf("no finding at %q", path)
	}
}

// A layout whose text runs rotated cannot carry a kind's slide: the entry is
// refused as an error, so the deck is not ready on it.
func TestLayoutMapRefusesAVerticalTextLayout(t *testing.T) {
	a := mapFixture()
	a.Layouts = append(a.Layouts, types.LayoutMetadata{ID: "slideLayout9", Name: "Title and Vertical Text", SlideLayoutType: "vertTx",
		Placeholders: []types.PlaceholderInfo{sigTitle(), sigPH("body", types.PlaceholderBody, 1, 32, 100, 896, 360, 900)}})
	_, result := compileMapped(t, KindAgenda, map[string]any{"title": "Agenda", "sections": []any{"One", "Two"}},
		LayoutMapEntry{Kind: "agenda", Layout: "Title and Vertical Text"})
	ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	errs := errorsOf(result.Diagnostics)
	if len(errs) != 1 || errs[0].Path != "meta.layout_map[0].layout" || !strings.Contains(errs[0].Message, "vertical text") {
		t.Fatalf("findings = %+v, want one error at the entry's layout naming vertical text", errs)
	}
}

// Several mapped layouts: the route warning gives one reason for each, not the
// nearest layout's alone.
func TestRouteWarningNamesEveryMappedLayout(t *testing.T) {
	a := mapFixture()
	a.Layouts = append(a.Layouts, types.LayoutMetadata{ID: "slideLayout9", Name: "Duo", BackgroundHex: "#FFFFFF", Placeholders: []types.PlaceholderInfo{
		sigTitle(), sigPH("p1", types.PlaceholderImage, 20, 32, 150, 400, 200, 0), sigPH("c1", types.PlaceholderBody, 30, 32, 360, 400, 90, 120),
		sigPH("p2", types.PlaceholderImage, 21, 500, 150, 400, 200, 0), sigPH("c2", types.PlaceholderBody, 31, 500, 360, 400, 90, 120)}})
	body := photoGridBody()
	items := body["items"].([]any)
	body["items"] = append(items, items[0]) // four items: both entries miss
	three := map[string]string{"item_1.image": "picA", "item_1.text": "capA", "item_2.image": "picB", "item_2.text": "capB", "item_3.image": "picC", "item_3.text": "capC"}
	input, result := compileMapped(t, KindPhotoGrid, body,
		LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: three},
		LayoutMapEntry{Kind: "photo_grid", Layout: "Duo", Slots: map[string]string{"item_1.image": "p1", "item_1.text": "c1", "item_2.image": "p2", "item_2.text": "c2"}})
	cat := ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	if len(errorsOf(result.Diagnostics)) > 0 {
		t.Logf("entries refused: %+v", result.Diagnostics)
	}
	if BindKindLayoutsOn(result, input, cat, a) != 0 {
		t.Fatalf("four items bound")
	}
	d := routeFinding(result)
	if d == nil {
		t.Fatal("no route finding")
	}
	for _, want := range []string{"none of the 2 layouts", "slideLayout7", "slideLayout9"} {
		if !strings.Contains(d.Message, want) {
			t.Errorf("message %q lacks %q: it must give a reason per mapped layout", d.Message, want)
		}
	}
}

// One mapped layout: the slots it lacks a box for are named as the map names
// them (item_4.image), not as the spec's field path (items[3].image).
func TestRouteWarningOnOneMappedLayoutNamesTheSlotsToMap(t *testing.T) {
	a := mapFixture()
	body := photoGridBody()
	items := body["items"].([]any)
	body["items"] = append(items, items[0])
	input, result := compileMapped(t, KindPhotoGrid, body, LayoutMapEntry{Kind: "photo_grid", Layout: "Trio"})
	cat := ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	BindKindLayoutsOn(result, input, cat, a)
	d := routeFinding(result)
	if d == nil || !strings.Contains(d.Message, "item_4.image") {
		t.Fatalf("route finding = %+v, want the missing slot named item_4.image", d)
	}
	if !strings.Contains(d.Message, "no box mapped to") {
		t.Errorf("message %q should say which boxes are missing in the map's terms", d.Message)
	}
}

// A layout name that several layouts share lists their ids; a misspelt one
// whose nearest name is shared does too; a unique nearest name is a rename.
func TestUnknownLayoutNameListsTheCandidateIDs(t *testing.T) {
	a := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{
		{ID: "slideLayout3", Name: "Two Content"}, {ID: "slideLayout9", Name: "Two Content"},
		{ID: "slideLayout4", Name: "Section Header"},
	}}
	msg, fix := unknownLayoutNameAdvice("slides[1].layout", "Two Content", a)
	if !strings.Contains(msg, "slideLayout3") || !strings.Contains(msg, "slideLayout9") || fix == nil || fix.Kind != "use_one_of" {
		t.Errorf("ambiguous name: %q %+v, want both ids listed and a use_one_of fix", msg, fix)
	}
	if allowed, _ := fix.Params["allowed"].([]string); len(allowed) != 2 {
		t.Errorf("allowed = %v, want only the two candidates", fix.Params["allowed"])
	}
	msg, fix = unknownLayoutNameAdvice("slides[1].layout", "Two Contnt", a)
	if !strings.Contains(msg, "slideLayout3") || fix == nil || fix.Kind != "use_one_of" {
		t.Errorf("misspelt shared name: %q %+v, want the candidate ids", msg, fix)
	}
	msg, fix = unknownLayoutNameAdvice("slides[1].layout", "Sectoin Header", a)
	if fix == nil || fix.Kind != "rename_field" || fix.Params["did_you_mean"] != "Section Header" || !strings.Contains(msg, "Section Header") {
		t.Errorf("unique nearest name: %q %+v, want a rename to Section Header", msg, fix)
	}
}

// layout_page slots: a title slot the title box cannot take (a list) leaves the
// slide's own title in place and is reported at slots.title.
func TestLayoutPageTitleSlotOfWrongShapeKeepsTheSlideTitle(t *testing.T) {
	slide := SlideSpec{Kind: KindLayoutPage, Body: map[string]any{
		"layout": "Text page", "title": "The authored title",
		"slots": map[string]any{"title": []any{"x", "y"}, "body": "Body text that is long enough to count as content here."},
	}}
	s := &semDiags{}
	validateLayoutPage("slides[0]", slide, s)
	var hit *diagnostics.Diagnostic
	for i := range s.out {
		if s.out[i].Path == "slides[0].title" {
			t.Errorf("a finding sits at the valid slide title: %+v", s.out[i])
		}
		if s.out[i].Path == "slides[0].slots.title" {
			hit = &s.out[i]
		}
	}
	if hit == nil || !strings.Contains(hit.Message, "own title is used") {
		t.Fatalf("findings = %+v, want one at slots.title saying the slide's own title is used", s.out)
	}
	compiled, _, err := slides.CompileLayoutPage(slides.Input{Title: "The authored title", Body: slide.Body})
	if err != nil {
		t.Fatal(err)
	}
	if got := contentSlots(compiled)["title"]; got != "The authored title" {
		t.Errorf("title content = %q, want the slide's own title", got)
	}
}

// Next steps the author numbered are not numbered twice: the list (native or
// drawn rows) numbers them, and "3 plants move" is no marker
// (go-slide-creator-3om4i).
func TestNextStepsDoNotDoubleNumberAuthoredNumbers(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	actions := []any{
		"1. Agree the scope with the sponsor this week", "2) Confirm the budget with finance", "3 plants move to the new maintenance contract",
		"Step 4: sign the logistics renewal", "Review progress with the board in June", "Publish the lessons learned note", "Close the risk register now",
	}
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Seven actions", "actions": actions})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	got := *input.Slides[0].Content[1].BulletsValue
	want := []string{"1. Agree the scope", "2. Confirm the budget", "3. 3 plants move", "4. Sign the logistics", "5. Review progress", "6. Publish", "7. Close"}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w) {
			t.Errorf("bullet %d = %q, want it to start %q", i, got[i], w)
		}
	}
	drawn, _ := compileOne(t, KindNextSteps, map[string]any{"title": "Five actions", "actions": actions[:5]})
	pat := string(drawn.Slides[0].Pattern.Values)
	for _, bad := range []string{`"1. Agree`, `"2) Confirm`, `Step 4`} {
		if strings.Contains(pat, bad) {
			t.Errorf("drawn rows keep the typed marker %s: %s", bad, pat)
		}
	}
	if !strings.Contains(pat, "3 plants move") {
		t.Errorf("drawn rows lost the content of %q: %s", "3 plants move", pat)
	}
}

// alt inside a chart or table slot reaches the rendered description.
func TestLayoutPageChartAndTableSlotsTakeAlt(t *testing.T) {
	slide := SlideSpec{Kind: KindLayoutPage, Body: map[string]any{
		"layout": "Text page", "title": "Two visuals",
		"slots": map[string]any{
			"body": map[string]any{"type": "bar", "alt": "Bars of two depots", "data": map[string]any{
				"categories": []any{"A", "B"}, "series": []any{map[string]any{"name": "S", "values": []any{1.0, 2.0}}}}},
			"body_2": map[string]any{"alt": "Table of two depots", "headers": []any{"C", "D"}, "rows": []any{[]any{"v", "1"}}},
		},
	}}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{slide}}
	input, _, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatal(err)
	}
	var chartAlt, tableAlt string
	for _, c := range input.Slides[0].Content {
		if c.DiagramValue != nil {
			chartAlt = c.DiagramValue.Alt
		}
		if c.TableValue != nil {
			tableAlt = c.TableValue.Alt
		}
	}
	if chartAlt != "Bars of two depots" || tableAlt != "Table of two depots" {
		t.Errorf("alt = %q / %q, want the authored descriptions", chartAlt, tableAlt)
	}
}
