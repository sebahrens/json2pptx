package semantic

import (
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// An author can name a template layout in `layout`, so the kinds listing says
// which ones, per kind, and which title-only layouts any drawn slide takes
// (go-slide-creator-0asdh).
func TestTemplateLayoutsForNamesTheLayoutsEachKindTakes(t *testing.T) {
	a := contentFixture()
	a.Layouts = append(a.Layouts, implicitLayout1("slideLayout9", "Pink - Title Only"))
	menu := TemplateLayoutsFor(a)
	// The deck's own page first; the colour-block variant is not the deck's
	// page but an author may name it, so it is listed after.
	if got := menu.ByKind["next_steps"]; !slices.Equal(got, []string{"Text on white", "Text on blue"}) {
		t.Errorf("next_steps layouts = %v, want the plain page, then the variant a slide may name", got)
	}
	if !slices.Contains(menu.TitleOnly, "Pink - Title Only") {
		t.Errorf("title-only layouts = %v", menu.TitleOnly)
	}
	if menu := TemplateLayoutsFor(nil); menu.ByKind != nil || menu.TitleOnly != nil {
		t.Errorf("nil analysis: %+v", menu)
	}
}

// Several compositions share the blank-title layout: the override message
// names it once.
func TestLayoutOverrideMessageNamesEachLayoutOnce(t *testing.T) {
	spec := oneSlideSpec(KindExecutiveSummary, map[string]any{
		"title": "T", "layout": "BodySlide-White",
		"points": []any{map[string]any{"lead": "A", "support": "a"}, map[string]any{"lead": "B", "support": "b"}, map[string]any{"lead": "C", "support": "c"}},
	})
	checked := 0
	for _, d := range findingsWithCode(Validate(spec, StrictnessWarn), diagnostics.CodeSemanticPatternNotAvailable) {
		if _, list, found := strings.Cut(d.Message, "available: "); found {
			checked++
			seen := map[string]bool{}
			for _, name := range strings.Split(list, ", ") {
				if seen[name] {
					t.Errorf("%q listed twice in %q", name, d.Message)
				}
				seen[name] = true
			}
		}
	}
	if checked == 0 {
		t.Fatal("no layout override message to check")
	}
}

// A template's own quote layout is advertised for quote and for big_statement,
// so an agent finds it without examine_template (go-slide-creator-8lvt3).
func TestTemplateLayoutsForAdvertisesQuoteLayoutsForBigStatement(t *testing.T) {
	a := contentFixture()
	lm := implicitLayout1("slideLayout11", "Quote Card")
	lm.Tags = []string{"quote"}
	a.Layouts = append(a.Layouts, lm)
	menu := TemplateLayoutsFor(a)
	for _, kind := range []string{"quote", "big_statement"} {
		if !slices.Contains(menu.ByKind[kind], "Quote Card") {
			t.Errorf("%s layouts = %v, want Quote Card", kind, menu.ByKind[kind])
		}
	}
	if plain := TemplateLayoutsFor(contentFixture()); slices.Contains(plain.ByKind["big_statement"], "Quote Card") {
		t.Errorf("a template without a quote layout lists one: %v", plain.ByKind["big_statement"])
	}
}

// A pattern another kind compiles to is named with its kind when the override
// is declined (go-slide-creator-kq5rs).
func TestDeclinedPatternOverrideNamesTheKindThatDrawsIt(t *testing.T) {
	spec := oneSlideSpec(KindPlainList, map[string]any{
		"title": "T", "pattern": "exec-summary",
		"items": []any{
			map[string]any{"lead": "Aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa aaaa", "support": "a"},
			map[string]any{"lead": "B", "support": "b"}, map[string]any{"lead": "C", "support": "c"}, map[string]any{"lead": "D", "support": "d"},
		},
	})
	for _, d := range findingsWithCode(Validate(spec, StrictnessWarn), diagnostics.CodeSemanticPatternNotAvailable) {
		if strings.Contains(d.Message, "executive_summary draws it") {
			return
		}
	}
	t.Fatal("no declined-override message names executive_summary")
}
