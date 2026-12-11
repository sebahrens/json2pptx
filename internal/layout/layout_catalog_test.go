package layout

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func withHint(l types.LayoutMetadata, h types.LayoutHint) types.LayoutMetadata {
	l.Hint = &h
	return l
}

func rotations(base []types.LayoutMetadata) [][]types.LayoutMetadata {
	var out [][]types.LayoutMetadata
	for shift := range base {
		out = append(out, append(append([]types.LayoutMetadata(nil), base[shift:]...), base[:shift]...))
	}
	return out
}

// TestFindBestMatch_DeprecatedLayoutIsNeverChosen pins dm4g5: the plain
// content layout is deprecated, so layout_id "content" picks the next one but
// the deprecated layout still resolves by its ID.
func TestFindBestMatch_DeprecatedLayoutIsNeverChosen(t *testing.T) {
	ls := largeTemplateLayouts()
	for i := range ls {
		if ls[i].ID == "slideLayout11" {
			ls[i] = withHint(ls[i], types.LayoutHint{Deprecated: true})
		}
	}
	for _, order := range rotations(ls) {
		if id, ok := ResolveCanonicalLayoutID("content", order); !ok || id != "slideLayout12" {
			t.Fatalf("content = (%q, %v), want slideLayout12 (slideLayout11 is deprecated)", id, ok)
		}
	}
	if id, ok := ResolveCanonicalLayoutID("slideLayout11", ls); !ok || id != "slideLayout11" {
		t.Errorf("explicit deprecated layout = (%q, %v)", id, ok)
	}
}

func TestSelectLayout_DeprecatedAndExplicitOnlyAreNeverAutoSelected(t *testing.T) {
	T, B := types.PlaceholderTitle, types.PlaceholderBody
	slide := types.SlideDefinition{Type: types.SlideTypeContent, Title: "Hello", Content: types.SlideContent{Bullets: []string{"a", "b"}}}
	for name, hint := range map[string]types.LayoutHint{
		"deprecated":    {Deprecated: true},
		"explicit-only": {Selection: types.LayoutSelectionExplicitOnly},
		"never":         {Selection: types.LayoutSelectionNever},
		"variant":       {VariantOf: "slideLayout12"},
	} {
		ls := []types.LayoutMetadata{
			withHint(types.LayoutMetadata{ID: "slideLayout2", Name: "One Content", Tags: []string{"content"}, Placeholders: phs(T, B)}, hint),
			{ID: "slideLayout3", Name: "Plain", Tags: []string{"content"}, Placeholders: phs(T, B)},
		}
		for _, order := range rotations(ls) {
			res, err := SelectLayout(SelectionRequest{Slide: slide, Layouts: order})
			if err != nil || res.LayoutID != "slideLayout3" {
				t.Fatalf("%s: selected (%v, %v), want slideLayout3", name, res, err)
			}
		}
	}
	// A variant that states selection: auto stays selectable.
	v := withHint(types.LayoutMetadata{ID: "slideLayout2", Tags: []string{"content"}, Placeholders: phs(T, B)},
		types.LayoutHint{VariantOf: "slideLayout3", Selection: types.LayoutSelectionAuto})
	if !v.AutoSelectable() {
		t.Error("variant with selection auto must be auto-selectable")
	}
}

// TestSelectLayout_TieBreakIsNumericNotArchiveOrder pins the y1vph follow-up:
// equal scores resolve to the lowest layout number, base before variant.
func TestSelectLayout_TieBreakIsNumericNotArchiveOrder(t *testing.T) {
	T, B := types.PlaceholderTitle, types.PlaceholderBody
	slide := types.SlideDefinition{Type: types.SlideTypeContent, Title: "Hello", Content: types.SlideContent{Bullets: []string{"a"}}}
	ls := []types.LayoutMetadata{
		{ID: "slideLayout10", Name: "A", Tags: []string{"content"}, Placeholders: phs(T, B)},
		{ID: "slideLayout9", Name: "B", Tags: []string{"content"}, Placeholders: phs(T, B)},
		{ID: "slideLayout2", Name: "C", Tags: []string{"content"}, Placeholders: phs(T, B)},
	}
	for _, order := range rotations(ls) {
		res, err := SelectLayout(SelectionRequest{Slide: slide, Layouts: order})
		if err != nil || res.LayoutID != "slideLayout2" {
			t.Fatalf("selected (%v, %v), want slideLayout2", res, err)
		}
	}
}

func TestResolveCanonicalLayoutID_MetadataAliasAndPreferredFor(t *testing.T) {
	ls := largeTemplateLayouts()
	for i := range ls {
		switch ls[i].ID {
		case "slideLayout12":
			// preferred_for claims the canonical "content" role over the
			// plain One Content layout that would otherwise win.
			ls[i] = withHint(ls[i], types.LayoutHint{PreferredFor: []string{"content"}, Aliases: []string{"Hero-Content"}})
		case "slideLayout2":
			ls[i] = withHint(ls[i], types.LayoutHint{Kind: "content", VariantOf: "slideLayout12", Selection: types.LayoutSelectionAuto})
		}
	}
	for _, order := range rotations(ls) {
		if id, ok := ResolveCanonicalLayoutID("content", order); !ok || id != "slideLayout12" {
			t.Fatalf("content = (%q, %v), want slideLayout12 (metadata claims it)", id, ok)
		}
		if id, ok := ResolveCanonicalLayoutID(" hero-content ", order); !ok || id != "slideLayout12" {
			t.Fatalf("alias = (%q, %v), want slideLayout12", id, ok)
		}
	}
}

// TestResolveCanonicalLayoutID_FamilyBaseBeforeVariants: three photo variants
// with auto selection never outrank the declared base.
func TestResolveCanonicalLayoutID_FamilyBaseBeforeVariants(t *testing.T) {
	T, B, P := types.PlaceholderTitle, types.PlaceholderBody, types.PlaceholderImage
	auto := types.LayoutSelectionAuto
	ls := []types.LayoutMetadata{
		withHint(types.LayoutMetadata{ID: "slideLayout2", Name: "Content Photo 1", Tags: []string{"content"}, Placeholders: phs(T, B)}, types.LayoutHint{Family: "content", VariantOf: "slideLayout9", Selection: auto}),
		withHint(types.LayoutMetadata{ID: "slideLayout3", Name: "Content Photo 2", Tags: []string{"content"}, Placeholders: phs(T, B, P)}, types.LayoutHint{Family: "content", VariantOf: "slideLayout9", Selection: auto}),
		withHint(types.LayoutMetadata{ID: "slideLayout9", Name: "Content", Tags: []string{"content"}, Placeholders: phs(T, B, B)}, types.LayoutHint{Family: "content"}),
	}
	for _, order := range rotations(ls) {
		if id, ok := ResolveCanonicalLayoutID("content", order); !ok || id != "slideLayout9" {
			t.Fatalf("content = (%q, %v), want the family base slideLayout9", id, ok)
		}
	}
}
