package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Every proposal SEMANTIC_LAYOUT_BREADTH_NARROW makes is one the `layout` field
// accepts (go-slide-creator-wn006): following each on the same deck raises no
// SEMANTIC_LAYOUT_ROUTE, and a cover-named layout or one whose text box is too
// small for the slide is never named.
func TestLayoutBreadthProposalsAreAcceptedByTheLayoutField(t *testing.T) {
	body := func(id string, idx, chars int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: chars}
	}
	a := implicitFixture()
	a.Layouts = append(a.Layouts,
		implicitLayout1("slideLayout20", "Tiny", body("body", 1, 56)),
		implicitLayout1("slideLayout21", "Title 3", body("body", 1, 900), body("body_2", 2, 900)),
		implicitLayout1("slideLayout22", "Roomy", body("body", 1, 900)),
	)
	long := strings.Repeat("A supporting sentence that fills the box. ", 7)
	mk := func(slide int, layout string) *DeckSpec {
		spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}}
		for i := 0; i < 8; i++ {
			b := map[string]any{"title": fmt.Sprintf("Point %d lands", i+1), "points": []any{long, long}}
			if i == slide {
				b["layout"] = layout
			}
			spec.Slides = append(spec.Slides, SlideSpec{Kind: KindExecutiveSummary, Body: b})
		}
		return spec
	}
	opts := CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"}
	input, result, err := Compile(mk(-1, ""), opts)
	if err != nil {
		t.Fatal(err)
	}
	NoteNarrowLayoutBreadth(result, input, a)
	followed := 0
	defer func() {
		if followed == 0 {
			t.Error("the finding named no layout: the test follows nothing")
		}
	}()
	for _, d := range breadthFindings(result) {
		slides, _ := d.Details["slides"].([]any)
		for _, s := range slides {
			m, _ := s.(map[string]any)
			name, n := fmt.Sprint(m["layout"]), m["slide_number"].(int)-1
			if name == "Tiny" || name == "Title 3" {
				t.Errorf("proposed %q, a layout the slide does not fit or a cover", name)
			}
			followed++
			in2, res2, err := Compile(mk(n, name), opts)
			if err != nil {
				t.Fatal(err)
			}
			BindKindLayoutsOn(res2, in2, KindLayoutCatalogFor(a), a)
			if r := routeFinding(res2); r != nil {
				t.Errorf("following the proposal %q on slide %d raised %s: %s", name, n+1, r.Code, r.Message)
			}
		}
	}
}
