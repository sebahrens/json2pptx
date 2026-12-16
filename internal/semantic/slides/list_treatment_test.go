package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

// go-slide-creator-hlzxw: a list chooses its drawn treatment from its items and
// never repeats the previous slide's.

func listBody(items ...map[string]any) map[string]any {
	raw := make([]any, len(items))
	for i, it := range items {
		raw[i] = it
	}
	return map[string]any{"title": "T", "items": raw}
}

func shortList(n int) map[string]any {
	all := []map[string]any{
		{"lead": "Board", "support": "Approves risk appetite."},
		{"lead": "Committee", "support": "Oversees the risk profile."},
		{"lead": "Owners", "support": "Named for each principal risk."},
		{"lead": "Forums", "support": "Review the divisional registers."},
		{"lead": "Audit", "support": "Gives independent assurance."},
		{"lead": "Regulator", "support": "Receives the annual attestation."},
	}
	return listBody(all[:n]...)
}

func compiledOverrides(t *testing.T, in Input) (name, layout string) {
	t.Helper()
	slide, _, err := CompilePlainList(in)
	if err != nil || slide.Pattern == nil {
		t.Fatalf("want a designed list, got %+v (%v)", slide, err)
	}
	var ovr struct {
		Layout string `json:"layout"`
	}
	_ = json.Unmarshal(slide.Pattern.Overrides, &ovr)
	return slide.Pattern.Name, ovr.Layout
}

func TestPlainListTreatmentFollowsCountAndLength(t *testing.T) {
	// Three to five short items: a card grid, a component the executive
	// summary's ruled rows are not (go-slide-creator-hlzxw).
	for _, n := range []int{3, 4, 5} {
		if name, _ := compiledOverrides(t, Input{Body: shortList(n)}); name != "card-grid" {
			t.Errorf("%d short items: got %s, want card-grid", n, name)
		}
	}
	// After a card slide, short items fall back to the dotted rows.
	if name, layout := compiledOverrides(t, Input{Body: shortList(3), PrevList: listCards}); name != "exec-summary" || layout != "" {
		t.Errorf("three items after cards: got %s/%s, want exec-summary rows", name, layout)
	}
	// Four long items: rows.
	long := listBody(
		map[string]any{"lead": "A lead that is much too long to sit on a card of a four-card grid", "support": "s"},
		map[string]any{"lead": "B", "support": "s"}, map[string]any{"lead": "C", "support": "s"}, map[string]any{"lead": "D", "support": "s"})
	if _, layout := compiledOverrides(t, Input{Body: long}); layout != "" {
		t.Errorf("a long lead must stay rows, got layout %q", layout)
	}
	// Six items and more are past the rows and cards: short ones draw as a
	// card grid (go-slide-creator-hlzxw), long ones stay native bullet groups.
	if slide, _, _ := CompilePlainList(Input{Body: shortList(6)}); slide.Pattern == nil || slide.Pattern.Name != "card-grid" {
		t.Errorf("six short items must draw as a card grid, got %+v", slide.Pattern)
	}
	var wordy []map[string]any
	for i := 0; i < 6; i++ {
		wordy = append(wordy, map[string]any{"lead": "L", "support": strings.Repeat("a long support ", 12)})
	}
	if slide, _, _ := CompilePlainList(Input{Body: listBody(wordy...)}); slide.Pattern != nil {
		t.Errorf("six long items must stay native bullet groups, got pattern %s", slide.Pattern.Name)
	}
}

func TestPlainListFigureLedItemsDrawAsStats(t *testing.T) {
	body := listBody(
		map[string]any{"lead": "61% of spend runs through tenders", "support": "Renewals in 2027 and 2028."},
		map[string]any{"lead": "EUR 410m addressable market", "support": "Growing 7.5% a year."},
		map[string]any{"lead": "3 layers on one foundation", "support": "Partnering, expertise, services."},
	)
	if got := PlainListPattern(body); got != "metric-list" {
		t.Fatalf("figure-led list draws as %q, want metric-list", got)
	}
	slide, _, err := CompilePlainList(Input{Body: body})
	if err != nil || slide.Pattern == nil || slide.Pattern.Name != "metric-list" {
		t.Fatalf("got %+v (%v)", slide, err)
	}
	var values struct {
		Items []struct{ Value, Label string } `json:"items"`
	}
	if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil || len(values.Items) != 3 {
		t.Fatalf("values: %s (%v)", slide.Pattern.Values, err)
	}
	if v := values.Items[0]; v.Value != "61%" || v.Label != "of spend runs through tenders" {
		t.Errorf("first item = %+v", v)
	}
	if v := values.Items[1]; v.Value != "EUR 410m" || v.Label != "addressable market" {
		t.Errorf("second item = %+v", v)
	}
	// A year is not a figure; neither is a digit inside a word.
	for _, lead := range []string{"2027 tenders renew", "3D printing arrives", "Five forums"} {
		if _, _, ok := leadFigure(lead); ok {
			t.Errorf("%q must not split into a figure", lead)
		}
	}
}

func TestListNeverRepeatsThePreviousTreatment(t *testing.T) {
	first, _, _ := CompilePlainList(Input{Body: shortList(4)})
	if ListTreatmentOf(first) != listCards {
		t.Fatalf("first list = %q, want cards", ListTreatmentOf(first))
	}
	second, _, _ := CompilePlainList(Input{Body: shortList(5), PrevList: ListTreatmentOf(first)})
	if got := ListTreatmentOf(second); got != listRows {
		t.Errorf("a list after cards = %q, want rows", got)
	}
	third, _, _ := CompilePlainList(Input{Body: shortList(4), PrevList: ListTreatmentOf(second)})
	if got := ListTreatmentOf(third); got != listCards {
		t.Errorf("a list after rows = %q, want cards", got)
	}
	// Content that fits one treatment only keeps it, repeated or not.
	only, _, _ := CompilePlainList(Input{Body: shortList(3), PrevList: listCards})
	if got := ListTreatmentOf(only); got != listRows {
		t.Errorf("three items after cards = %q, want rows (nothing else fits)", got)
	}
}

// An executive summary keeps its numbered rows unless the previous slide drew
// rows and another treatment fits.
func TestExecutiveSummaryKeepsRowsUnlessItRepeats(t *testing.T) {
	body := map[string]any{"points": []any{
		map[string]any{"lead": "Growth is ahead", "support": "Revenue grew 41%."},
		map[string]any{"lead": "Mix is shifting", "support": "Enterprise is 55% of bookings."},
		map[string]any{"lead": "Churn is the risk", "support": "SMB churn rose to 3.1%."},
		map[string]any{"lead": "Fund a retention pod", "support": "Start in Q3."},
	}}
	plain, _, _ := CompileExecutiveSummary(Input{Body: body})
	if got := ListTreatmentOf(plain); got != listRows {
		t.Errorf("an executive summary after a non-list = %q, want rows", got)
	}
	after, _, _ := CompileExecutiveSummary(Input{Body: body, PrevList: listRows})
	if got := ListTreatmentOf(after); got != listCards {
		t.Errorf("an executive summary after rows = %q, want cards", got)
	}
}
