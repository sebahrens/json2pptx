package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// go-slide-creator-hlzxw: the compiler, not only the rhythm report, keeps two
// list slides in a row from drawing the same treatment.
func TestCompileKeepsConsecutiveListsOffTheSameTreatment(t *testing.T) {
	list := func(title string) SlideSpec {
		items := []any{}
		for _, lead := range []string{"Board", "Committee", "Owners", "Forums"} {
			items = append(items, map[string]any{"lead": lead, "support": "Does its one job."})
		}
		return SlideSpec{Kind: KindPlainList, Body: map[string]any{"title": title, "items": items}}
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{list("One"), list("Two"), list("Three")}}
	input, _, err := Compile(spec, CompileOptions{Strict: StrictnessOff, DefaultTemplate: "midnight-blue"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := range input.Slides {
		got = append(got, slides.ListTreatmentOf(&input.Slides[i]))
	}
	want := []string{"cards", "rows", "cards"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("treatments = %v, want %v", got, want)
		}
	}
}
