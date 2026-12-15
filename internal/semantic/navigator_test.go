package semantic

import (
	"testing"
)

func navProcess(idx int, labels ...string) SlideIR {
	steps := make([]any, len(labels))
	for i, l := range labels {
		steps[i] = map[string]any{"label": l}
	}
	return SlideIR{SourceIndex: idx, Kind: KindProcess, Title: "The steps", Body: map[string]any{"steps": steps}}
}

func navSlide(idx int, kind SlideKind, title string) SlideIR {
	return SlideIR{SourceIndex: idx, Kind: kind, Title: title, Body: map[string]any{}}
}

func planFor(t *testing.T, in []SlideIR) map[int]int {
	t.Helper()
	out := map[int]int{}
	for idx, n := range planNavigators(in, "") {
		out[idx] = n.Current
	}
	return out
}

func TestNavigatorFiresOnTwoFollowOns(t *testing.T) {
	deck := []SlideIR{
		navProcess(0, "Qualify", "Discover", "Propose", "Close"),
		navSlide(1, KindPlainList, "Qualify early to protect the team's time"),
		navSlide(2, KindPlainList, "A slide about something else entirely"),
		navSlide(3, KindPlainList, "Discover who signs before anything is priced"),
	}
	got := planFor(t, deck)
	if len(got) != 2 || got[1] != 0 || got[3] != 1 {
		t.Fatalf("plan = %v, want slide 1 -> item 0 and slide 3 -> item 1", got)
	}
}

func TestNavigatorQuietOnOneFollowOn(t *testing.T) {
	deck := []SlideIR{
		navProcess(0, "Qualify", "Discover", "Propose", "Close"),
		navSlide(1, KindPlainList, "Qualify early to protect the team's time"),
		navSlide(2, KindPlainList, "A slide about something else entirely"),
	}
	if got := planFor(t, deck); len(got) != 0 {
		t.Fatalf("one follow-on drew a navigator: %v", got)
	}
}

func TestNavigatorQuietAcrossDivider(t *testing.T) {
	deck := []SlideIR{
		navProcess(0, "Qualify", "Discover", "Propose", "Close"),
		navSlide(1, KindPlainList, "Qualify early to protect the team's time"),
		navSlide(2, KindSection, "Next quarter"),
		navSlide(3, KindPlainList, "Discover who signs before anything is priced"),
	}
	if got := planFor(t, deck); len(got) != 0 {
		t.Fatalf("a match across a section divider counted: %v", got)
	}
}

func TestNavigatorStopsAtNextFramework(t *testing.T) {
	deck := []SlideIR{
		navProcess(0, "Qualify", "Discover", "Propose", "Close"),
		navSlide(1, KindPlainList, "Qualify early to protect the team's time"),
		navProcess(2, "Plan", "Build", "Measure"),
		navSlide(3, KindPlainList, "Discover who signs before anything is priced"),
	}
	if got := planFor(t, deck); len(got) != 0 {
		t.Fatalf("a match past the next framework slide counted: %v", got)
	}
}

func TestNavigatorItemCountBounds(t *testing.T) {
	follow := []SlideIR{
		navSlide(1, KindPlainList, "Qualify early to protect the team's time"),
		navSlide(2, KindPlainList, "Discover who signs before anything is priced"),
	}
	two := append([]SlideIR{navProcess(0, "Qualify", "Discover")}, follow...)
	if got := planFor(t, two); len(got) != 0 {
		t.Errorf("a two-item framework drew a navigator: %v", got)
	}
	eight := append([]SlideIR{navProcess(0, "Qualify", "Discover", "Propose", "Close", "Renew", "Expand", "Advocate", "Retire")}, follow...)
	if got := planFor(t, eight); len(got) != 0 {
		t.Errorf("an eight-item framework drew a navigator: %v", got)
	}
}

// A word that names the whole framework (it is in the framework slide's own
// title) or the deck does not name one item; neither does one word of a long
// label, or a word two items share.
func TestNavigatorMatchRule(t *testing.T) {
	labels := []string{"Business partnering", "Centres of expertise", "Global finance services"}
	cases := []struct {
		title string
		skip  map[string]bool
		want  int
	}{
		{"Business partnering is the hardest change", nil, 0},
		{"Partnering with the units starts in January", nil, 0},
		{"Expertise needs a home in every region", nil, 1},
		{"Global finance services keep one owner", nil, 2},
		{"Each decision has one owner, down to service levels", nil, -1},
		{"Partnering needs a clear plan", map[string]bool{"partnering": true}, -1},
	}
	for _, c := range cases {
		if got := matchNavigatorItem(labels, c.title, c.skip); got != c.want {
			t.Errorf("%q matched item %d, want %d", c.title, got, c.want)
		}
	}
	shared := []string{"Customer trust", "Customer growth", "Operations"}
	if got := matchNavigatorItem(shared, "Customer numbers moved this year", nil); got != -1 {
		t.Errorf("a word two labels share named item %d", got)
	}
}
