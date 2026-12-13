package semantic

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// meta.layout_map (go-slide-creator-bmuwc): an agent says which layout a kind
// lands on and which box each field fills.

// mapFixture is a template with one page no kind reaches by its own boxes:
// a title, a numeral box, a lead strip and three picture-over-caption columns,
// plus a text-only page.
func mapFixture() *types.TemplateAnalysis {
	phs := []types.PlaceholderInfo{
		sigTitle(),
		sigPH("num", types.PlaceholderBody, 9, 900, 10, 40, 40, 1),
		sigPH("lead", types.PlaceholderBody, 8, 32, 96, 896, 36, 80),
	}
	for i := int64(0); i < 3; i++ {
		x := 32 + i*300
		phs = append(phs,
			sigPH("pic"+string(rune('A'+i)), types.PlaceholderImage, int(20+i), x, 150, 280, 200, 0),
			sigPH("cap"+string(rune('A'+i)), types.PlaceholderBody, int(30+i), x, 360, 280, 90, 120))
	}
	return &types.TemplateAnalysis{
		SlideWidth: 960 * emu, SlideHeight: 540 * emu,
		Layouts: []types.LayoutMetadata{
			{ID: "slideLayout7", Name: "Trio", BackgroundHex: "#FFFFFF", Placeholders: phs},
			{ID: "slideLayout8", Name: "Text page", BackgroundHex: "#FFFFFF", Placeholders: []types.PlaceholderInfo{
				sigTitle(), sigPH("body", types.PlaceholderBody, 1, 32, 100, 896, 360, 900)}},
		},
	}
}

func photoGridBody() map[string]any {
	items := make([]any, 3)
	for i := range items {
		items[i] = map[string]any{
			"heading": "Site " + string(rune('A'+i)), "body": "A line.",
			"image": map[string]any{"path": "p" + string(rune('A'+i)) + ".png", "alt": "site"},
		}
	}
	return map[string]any{"title": "Three sites", "items": items}
}

func compileMapped(t *testing.T, kind SlideKind, body map[string]any, entries ...LayoutMapEntry) (*deckinput.PresentationInput, *CompileResult) {
	t.Helper()
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck", LayoutMap: entries}, Slides: []SlideSpec{{Kind: kind, Body: body}}}
	input, result, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatalf("compile %s: %v", kind, err)
	}
	return input, result
}

func errorsOf(ds []diagnostics.Diagnostic) []diagnostics.Diagnostic {
	var out []diagnostics.Diagnostic
	for _, d := range ds {
		if d.Severity == diagnostics.SeverityError {
			out = append(out, d)
		}
	}
	return out
}

func TestLayoutMapLandsAKindOnTheMappedLayout(t *testing.T) {
	a := mapFixture()
	entry := LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{
		"item_1.image": "picA", "item_1.text": "capA", "item_2.image": "picB", "item_2.text": "capB", "item_3.image": "picC", "item_3.text": "capC",
	}}
	input, result := compileMapped(t, KindPhotoGrid, photoGridBody(), entry)
	// The template's own boxes bind nothing to this kind there.
	if BindKindLayouts(result, input, KindLayoutCatalogFor(a)) != 0 {
		t.Fatalf("photo_grid bound without the map: the fixture must be unreached")
	}
	input, result = compileMapped(t, KindPhotoGrid, photoGridBody(), entry)
	cat := ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	if len(errorsOf(result.Diagnostics)) > 0 {
		t.Fatalf("findings: %+v", result.Diagnostics)
	}
	if BindKindLayoutsOn(result, input, cat, a) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	s := &input.Slides[0]
	if s.LayoutID != "slideLayout7" {
		t.Errorf("layout = %q, want the mapped slideLayout7", s.LayoutID)
	}
	got := contentSlots(s)
	for i, c := range []string{"A", "B", "C"} {
		if got["pic"+c] != "image:p"+c+".png" || !strings.Contains(got["cap"+string(rune('A'+i))], "Site "+c) {
			t.Fatalf("content = %v", got)
		}
	}
	if got["title"] != "Three sites" {
		t.Errorf("the title box takes the title unless the map says otherwise: %v", got)
	}
}

func TestLayoutMapWithoutSlotsDerivesThemFromTheBoxes(t *testing.T) {
	a := mapFixture()
	input, result := compileMapped(t, KindPhotoGrid, photoGridBody(), LayoutMapEntry{Kind: "photo_grid", Layout: "slideLayout7"})
	cat := ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	if len(errorsOf(result.Diagnostics)) > 0 {
		t.Fatalf("findings: %+v", result.Diagnostics)
	}
	if BindKindLayoutsOn(result, input, cat, a) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	got := contentSlots(&input.Slides[0])
	for _, c := range []string{"A", "B", "C"} {
		if got["pic"+c] != "image:p"+c+".png" || got["cap"+c] == "" {
			t.Fatalf("content = %v", got)
		}
	}
	if _, numeral := got["num"]; numeral {
		t.Errorf("the numeral box took text: %v", got)
	}
}

func TestLayoutMapRefusesWhatTheTemplateCannotHold(t *testing.T) {
	a := mapFixture()
	ok := map[string]string{"item_1.image": "picA", "item_1.text": "capA"}
	cases := []struct {
		name  string
		entry LayoutMapEntry
		path  string
		want  string
		fix   string
	}{
		{"unknown layout", LayoutMapEntry{Kind: "photo_grid", Layout: "Tri0", Slots: ok},
			"meta.layout_map[0].layout", `did you mean "Trio"`, "rename_field"},
		{"unknown box", LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.image": "banner"}},
			`meta.layout_map[0].slots.item_1\.image`, "no box", "use_one_of"},
		{"near box", LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.image": "pic"}},
			`meta.layout_map[0].slots.item_1\.image`, `did you mean "picA"`, "rename_field"},
		{"picture into a text box", LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.image": "capA"}},
			`meta.layout_map[0].slots.item_1\.image`, "map the picture", ""},
		{"text into a picture box", LayoutMapEntry{Kind: "photo_grid", Layout: "Trio", Slots: map[string]string{"item_1.text": "picA", "item_1.image": "picB"}},
			`meta.layout_map[0].slots.item_1\.text`, "map the text", ""},
		{"a kind the layout cannot carry", LayoutMapEntry{Kind: "chart_insight", Layout: "Text page", Slots: map[string]string{"body": "body"}},
			"meta.layout_map[0].slots", "chart", "use_one_of"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, result := compileMapped(t, KindPhotoGrid, photoGridBody(), tc.entry)
			cat := ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
			errs := errorsOf(result.Diagnostics)
			var hit *diagnostics.Diagnostic
			for i := range errs {
				if errs[i].Path == tc.path {
					hit = &errs[i]
				}
			}
			if hit == nil || !strings.Contains(hit.Message, tc.want) {
				t.Fatalf("findings = %+v, want one at %s saying %q", errs, tc.path, tc.want)
			}
			if tc.fix != "" && (hit.Fix == nil || hit.Fix.Kind != tc.fix) {
				t.Errorf("fix = %+v, want %s", hit.Fix, tc.fix)
			}
			if len(cat["photo_grid"]) != len(KindLayoutCatalogFor(a)["photo_grid"]) {
				t.Errorf("a refused entry changed the catalog: %+v", cat["photo_grid"])
			}
		})
	}
}

func TestLayoutMapSpecChecksKindSlotsAndTypos(t *testing.T) {
	doc := `
meta:
  layout_map:
    - kind: photogrid
      layout: Trio
    - kind: photo_grid
      layout: Trio
      slots: {item_1.imag: picA, itm_1.text: capA}
    - kind: photo_grid
      layout: Other
      slots: {item_1.image: picA, item_2.image: picA}
    - {kind: team, layout: Trio, slot: {}}
slides:
  - kind: agenda
    title: Agenda
    sections: [One, Two]
`
	_, diags := Parse("spec.yaml", []byte(doc))
	spec, _ := Parse("spec.yaml", []byte(doc))
	var all []string
	for _, d := range diags {
		all = append(all, d.Path+": "+d.Message)
	}
	if spec != nil {
		s := &semDiags{}
		validateMetaLayoutMap(spec, s)
		for _, d := range s.out {
			all = append(all, d.Path+": "+d.Message)
		}
	}
	text := strings.Join(all, "\n")
	for _, want := range []string{
		`meta.layout_map[0].kind`, `did you mean "photo_grid"`,
		`meta.layout_map[1].slots.item_1\.imag`, `did you mean "item_1.image"`,
		`meta.layout_map[1].slots.itm_1\.text`,
		`meta.layout_map[2].slots.item_2\.image`, `both fill box "picA"`,
		`meta.layout_map[3].slot`, `did you mean "slots"`,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}

func TestLayoutMapMissOnAMappedLayoutIsAWarning(t *testing.T) {
	a := mapFixture()
	// Four items on a layout with three columns: an entry count that cannot
	// match is a miss on the layout the author chose, not a quiet fallback.
	body := photoGridBody()
	items := body["items"].([]any)
	body["items"] = append(items, items[0])
	input, result := compileMapped(t, KindPhotoGrid, body, LayoutMapEntry{Kind: "photo_grid", Layout: "Trio"})
	cat := ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	if BindKindLayoutsOn(result, input, cat, a) != 0 {
		t.Fatalf("four items bound to a three-column layout")
	}
	if d := routeFinding(result); d == nil || d.Severity != diagnostics.SeverityWarning {
		t.Errorf("route finding = %+v, want a warning", d)
	}
	// A layout mapped for two members cannot take three: the warning names the map.
	input, result = compileMapped(t, KindTeam, teamBody(3), LayoutMapEntry{Kind: "team", Layout: "Trio", Slots: map[string]string{
		"member_1.photo": "picA", "member_1.text": "capA", "member_2.photo": "picB", "member_2.text": "capB"}})
	cat = ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	if BindKindLayoutsOn(result, input, cat, a) != 0 {
		t.Fatalf("three members bound to a two-member layout")
	}
	if d := routeFinding(result); d == nil || d.Severity != diagnostics.SeverityWarning || !strings.Contains(d.Message, "meta.layout_map") {
		t.Errorf("route finding = %+v, want a warning naming meta.layout_map", d)
	}
}

func TestDraftLayoutMapFitsWhatItDrafts(t *testing.T) {
	a := mapFixture()
	draft := DraftLayoutMap(a, func(lm *types.LayoutMetadata) bool { return lm.ID == "slideLayout7" })
	if len(draft) != 1 || draft[0].Kind != "photo_grid" || draft[0].Layout != "Trio" {
		t.Fatalf("draft = %+v, want one photo_grid entry for Trio", draft)
	}
	d := draft[0].Slots
	if d["item_1.image"] != "picA" || d["item_1.text"] != "capA" || d["item_3.text"] != "capC" || d["title"] != "title" {
		t.Errorf("draft slots = %v: each picture pairs with the caption under it", d)
	}
	for slot, box := range d {
		if !slides.KindSlotKnown("photo_grid", slot) || box == "num" || box == "lead" {
			t.Errorf("draft slot %q -> %q is not a slot of the kind, or is a box the draft leaves to the agent", slot, box)
		}
	}
	// What it drafts applies cleanly.
	_, result := compileMapped(t, KindPhotoGrid, photoGridBody(), draft...)
	ApplyLayoutMap(result, KindLayoutCatalogFor(a), a)
	if errs := errorsOf(result.Diagnostics); len(errs) > 0 {
		t.Errorf("the draft does not apply: %+v", errs)
	}
}

func TestBoxShapesAreOneShapePerBoxType(t *testing.T) {
	want := map[string]string{"text": slides.SlotText, "bullets": slides.SlotBullets, "picture": slides.SlotImage, "chart": slides.SlotChart, "table": slides.SlotTable}
	shapes := BoxShapes()
	if len(shapes) != len(want) {
		t.Fatalf("%d shapes, want %d", len(shapes), len(want))
	}
	for _, s := range shapes {
		// The slot value, as an agent would write it in JSON, is the kind it names.
		raw, _ := json.Marshal(s.Slot)
		var v any
		_ = json.Unmarshal(raw, &v)
		if got := slides.SlotValueKind(v); got != want[s.Content] {
			t.Errorf("%s: slot %s reads as %q, want %q", s.Content, raw, got, want[s.Content])
		}
		// The raw content item decodes under the strict decoder, and carries
		// the same value under its typed key.
		item, _ := json.Marshal(s.ContentItem)
		dec := json.NewDecoder(bytes.NewReader(item))
		dec.DisallowUnknownFields()
		var c deckinput.ContentInput
		if err := dec.Decode(&c); err != nil {
			t.Errorf("%s: content item %s: %v", s.Content, item, err)
		}
		if s.Content != "text" && s.Content != "bullets" && !strings.Contains(string(item), string(raw)) {
			t.Errorf("%s: content item %s does not carry the slot value %s", s.Content, item, raw)
		}
	}
}
