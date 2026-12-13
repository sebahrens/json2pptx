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
