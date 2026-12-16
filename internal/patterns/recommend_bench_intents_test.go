package patterns

import "testing"

// Intents the paired benchmark's agents wrote for their own slides
// (go-slide-creator-rzdmr): each names an exhibit that the status-board and
// option-matrix keyword rules used to outrank.
func TestRecommendVisualBenchIntentsRankTheirExhibit(t *testing.T) {
	reg := Default()
	for _, tc := range []struct{ intent, want string }{
		{"Risk appetite runs from zero tolerance to open, in words the business can act on", "spectrum"},
		{"Who does what in four core activities", "raci-matrix"},
		{"Three lines of defence keep ownership, challenge and assurance separate", "arch-stack"},
		{"Risks outside appetite escalate the same day, reaching the board", "process-flow"},
		{"Risk escalates through four forums, from risk owners up to the board", "org_chart"},
		{"Compare three platform options on cost, migration risk, skills availability and lock-in", "table-highlight"},
	} {
		got := RecommendVisual(reg, tc.intent, nil, 5).Candidates
		if len(got) == 0 || got[0].Name != tc.want {
			top := ""
			if len(got) > 0 {
				top = got[0].Name
			}
			t.Errorf("%q: top = %q, want %q", tc.intent, top, tc.want)
		}
	}
}
