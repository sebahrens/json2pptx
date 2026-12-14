package onboard

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

func kindLayouts() []types.LayoutMetadata {
	T, B := types.PlaceholderTitle, types.PlaceholderBody
	return []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Big Statement 1", Tags: []string{"statement", "content"}, Placeholders: []types.PlaceholderInfo{
			ph("title", T, 0, 500000, 300000, 11000000, 600000),
			ph("body", B, 10, 800000, 1500000, 9000000, 2500000),
			ph("body_2", B, 11, 800000, 4500000, 6000000, 800000),
		}},
		{ID: "slideLayout2", Name: "Quote", Tags: []string{"quote", "title-hidden", "content"}, Placeholders: []types.PlaceholderInfo{
			ph("title", T, 0, 500000, -900000, 11000000, 600000),
			ph("body", B, 10, 800000, 3500000, 9000000, 900000),
			ph("body_2", B, 11, 800000, 1500000, 9000000, 1800000),
		}},
		{ID: "slideLayout3", Name: "Agenda", Tags: []string{"agenda", "table-capable", "content"}, Placeholders: []types.PlaceholderInfo{
			ph("title", T, 0, 500000, 1500000, 3500000, 3000000),
			ph("body", B, 10, 5000000, 1500000, 6000000, 4500000),
		}},
		{ID: "slideLayout4", Name: "Plain Table", Tags: []string{"table-capable", "content"}, Placeholders: []types.PlaceholderInfo{
			ph("title", T, 0, 500000, 300000, 11000000, 900000),
			ph("body", B, 10, 500000, 1500000, 11000000, 4500000),
		}},
		{ID: "slideLayout5", Name: "Big Number", Tags: []string{"big-number", "content"}, Placeholders: []types.PlaceholderInfo{
			ph("title", T, 0, 500000, 300000, 11000000, 900000),
			ph("body", B, 10, 500000, 2500000, 5000000, 1500000),
			ph("body_2", B, 11, 500000, 4200000, 5000000, 500000),
		}},
	}
}

// A kind's slots read the kind's own vocabulary, largest text frame first: a
// big_statement layout declares title, statement and context, not body and
// body_2 (go-slide-creator-gj1lm).
func TestKindTypedHintsUseKindVocabulary(t *testing.T) {
	d := Build(Input{Layouts: kindLayouts()})
	cases := []struct {
		key, kind string
		slots     map[string]int
	}{
		{"Big Statement 1", "statement", map[string]int{"title": 0, "statement": 10, "context": 11}},
		{"Quote", "quote", map[string]int{"title": 0, "quote": 11, "attribution": 10}},
		{"Big Number", "stat", map[string]int{"title": 0, "value": 10, "label": 11}},
	}
	for _, c := range cases {
		h := d.LayoutHints[c.key]
		if h.Kind != c.kind {
			t.Errorf("%s: kind = %q, want %q", c.key, h.Kind, c.kind)
		}
		got := map[string]int{}
		for n, s := range h.Slots {
			got[n] = s.Idx
		}
		if len(got) != len(c.slots) {
			t.Errorf("%s: slots = %v, want %v", c.key, got, c.slots)
			continue
		}
		for n, idx := range c.slots {
			if g, ok := got[n]; !ok || g != idx {
				t.Errorf("%s: slots = %v, want %v", c.key, got, c.slots)
				break
			}
		}
		// Every slot name is one the bound kind reads.
		if sem := slides.HintKind(h.Kind); sem == "" {
			t.Errorf("%s: kind %q binds no DeckSpec kind", c.key, h.Kind)
		}
	}
	for _, e := range d.Unclassified {
		if e.Name == "Quote" {
			t.Errorf("Quote must be typed, not unclassified: %+v", e)
		}
	}
}

// A display title (beside the content, not above it) is never typed table or
// chart; a normal title above the content still is.
func TestDisplayTitleLayoutIsNotTypedTable(t *testing.T) {
	d := Build(Input{Layouts: kindLayouts()})
	if k := d.LayoutHints["Agenda"].Kind; k == "table" {
		t.Errorf("Agenda (title left of the body) typed %q", k)
	}
	if k := d.LayoutHints["Plain Table"].Kind; k != "table" {
		t.Errorf("Plain Table kind = %q, want table", k)
	}
	if s := d.LayoutHints["Plain Table"].Slots; s["table"].Idx != 10 {
		t.Errorf("Plain Table slots = %v, want table on idx 10", s)
	}
}

// Roles two layouts tie for get preferred_for on the layout the role already
// resolves to, so the draft changes no selection.
func TestAmbiguousRoleGetsPreferredFor(t *testing.T) {
	B := types.PlaceholderBody
	T := types.PlaceholderTitle
	mk := func(id, name string) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: name, Tags: []string{"content"}, CanonicalType: types.CanonicalLayoutOneContent, CanonicalConfidence: 0.8,
			Placeholders: []types.PlaceholderInfo{ph("title", T, 0, 500000, 300000, 11000000, 900000), ph("body", B, 10, 500000, 1500000, 11000000, 4500000)}}
	}
	ls := []types.LayoutMetadata{mk("slideLayout2", "Text"), mk("slideLayout3", "Text Wide")}
	want, ok := layout.ResolveCanonicalLayoutID("content", ls)
	if !ok {
		t.Fatal("content does not resolve")
	}
	d := Build(Input{Layouts: ls})
	claimed := 0
	for _, e := range d.Entries {
		h := d.LayoutHints[e.Key]
		if slices.Contains(h.PreferredFor, "content") {
			claimed++
			if e.LayoutID != want {
				t.Errorf("preferred_for content on %s, but the role resolves to %s", e.LayoutID, want)
			}
		}
	}
	if claimed != 1 {
		t.Errorf("preferred_for content claimed by %d layouts, want exactly the one the role resolves to", claimed)
	}
}
