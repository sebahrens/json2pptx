package semantic

import (
	"strings"
	"testing"
)

func listSlide(title string, items ...string) SlideSpec {
	raw := make([]any, len(items))
	for i, it := range items {
		raw[i] = it
	}
	return SlideSpec{Kind: KindPlainList, Body: map[string]any{"title": title, "items": raw}}
}

// go-slide-creator-rzdmr: status grids and lists, ordered levels, a RACI of 12
// roles, a chart under a paragraph and a figure in the title all get the
// exhibit or split that draws them.
func TestStatusLevelAndSplitSuggestions(t *testing.T) {
	roles := []any{"Board", "CEO", "CFO", "CRO", "COO", "CIO", "HR", "Legal", "Audit", "Risk", "IT", "Ops"}
	raciHeaders := append([]any{"Activity"}, roles...)
	raciRow := func(name string) []any {
		cells := []any{name, "A", "R"}
		for len(cells) < len(raciHeaders) {
			cells = append(cells, "")
		}
		return cells
	}
	cases := []struct {
		name  string
		slide SlideSpec
		kind  string
	}{
		{"status table", tableSlide("Two of four workstreams are off track",
			[]any{"Workstream", "Scope", "Delivery", "Comment"},
			row("Platform", "Green", "Amber", "Tests next week"), row("Data", "Green", "Green", ""),
			row("Controls", "Red", "Amber", "Owner needed"), row("Training", "Amber", "Amber", "Late start")), "status_board"},
		{"status list", listSlide("Workstream status",
			"Platform: green - tests next week", "Data: amber - one source late", "Controls: red - owner needed"), "status_board"},
		{"numbered levels", listSlide("Appetite by level",
			"Level 1: Zero tolerance", "Level 2: Cautious", "Level 3: Balanced", "Level 4: Open"), "spectrum"},
		{"scale words", listSlide("Appetite", "Averse to conduct risk", "Minimal for credit", "Cautious for market", "Open for strategy"), "spectrum"},
		{"raci with twelve roles", tableSlide("Who does what", raciHeaders, raciRow("Set appetite"), raciRow("Approve plan"), raciRow("Test controls")), "raci"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := exhibitKind(t, tc.slide); got != tc.kind {
				t.Fatalf("offered %q, want %q", got, tc.kind)
			}
		})
	}

	// A table of words that are not statuses stays a table.
	if got := exhibitKind(t, tableSlide("Owners", []any{"Item", "Stage"}, row("a", "Design"), row("b", "Build"), row("c", "Test"))); got != "" {
		t.Errorf("a table of words was offered %q", got)
	}

	long := strings.Repeat("Losses doubled because controls are self-assessed and nobody tests them. ", 1)
	chart := lossChart()
	chart.Body["takeaway"] = long
	if got := splitFindings(chart); len(got) != 1 {
		t.Errorf("a chart under a paragraph got %d split findings, want 1", len(got))
	}
	figTitle := listSlide("Operational losses rose 84% in two years to EUR 11.2M",
		"Controls are self-assessed", "No integrated reporting across units", "Repeat incidents go unseen")
	got := splitFindings(figTitle)
	if len(got) != 1 {
		t.Fatalf("a figure in the title over bullets got %d split findings, want 1", len(got))
	}
	value := splitValue(t, got[0])
	if value["kind"] != "regions" {
		t.Errorf("split kind = %v, want regions", value["kind"])
	}
}
