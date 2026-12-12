package deckplan

import (
	"os"
	"strings"
	"testing"
)

// go-slide-creator-h4kyd: a memo whose sections are conceptual (a list of named
// things, a sequence, who decides what) is read by the shape of each section:
// no big_statement "with its number", no kpi_snapshot or image_case where the
// memo holds no figures, and a title that is not "# Memo".
func TestConceptualMemoSectionsRouteByContentShape(t *testing.T) {
	b, err := os.ReadFile("../../tests/quality/journey/fixtures/numberless-operating-model.md")
	if err != nil {
		t.Fatal(err)
	}
	_, plan := memoKinds(t, string(b))
	byKind := map[string]int{}
	for _, s := range plan.DeckSpec.Slides {
		byKind[s["kind"].(string)]++
	}
	for _, want := range []string{"architecture", "process", "table", "executive_summary", "next_steps"} {
		if byKind[want] == 0 {
			t.Errorf("no %s slide in %v", want, byKind)
		}
	}
	for _, bad := range []string{"kpi_snapshot", "image_case", "chart_insight", "stat"} {
		if byKind[bad] > 0 {
			t.Errorf("a memo with no figures planned %d %s slides: %v", byKind[bad], bad, byKind)
		}
	}
	if byKind["big_statement"] > 2 {
		t.Errorf("%d big_statement slides: conceptual sections must route by shape: %v", byKind["big_statement"], byKind)
	}
	title, _ := plan.DeckSpec.Meta["title"].(string)
	if title == "" || strings.ContainsAny(title, "#") || strings.HasPrefix(strings.ToLower(title), "memo") {
		t.Errorf("deck title = %q", title)
	}
	for _, slot := range plan.Slots {
		if strings.Contains(slot.Guidance, "with its number") && !strings.Contains(slot.Guidance, "only if") {
			t.Errorf("slot %s asks for a number the memo does not hold: %s", slot.Slot, slot.Guidance)
		}
	}
}

// Every number-free memo fixture plans without a figure-led slide.
func TestNumberlessMemoFixturesPlanNoFigureSlides(t *testing.T) {
	files, err := os.ReadDir("../../tests/quality/journey/fixtures")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if !strings.HasPrefix(f.Name(), "numberless-") || !strings.HasSuffix(f.Name(), ".md") {
			continue
		}
		b, err := os.ReadFile("../../tests/quality/journey/fixtures/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		kinds, plan := memoKinds(t, string(b))
		for _, k := range kinds {
			switch k {
			case "kpi_snapshot", "image_case", "chart_insight", "stat", "bridge":
				t.Errorf("%s: planned a %s slide for a memo with no figures: %v", f.Name(), k, kinds)
			}
		}
		if title, _ := plan.DeckSpec.Meta["title"].(string); strings.Contains(title, "#") || strings.HasPrefix(strings.ToLower(title), "memo") {
			t.Errorf("%s: deck title %q", f.Name(), title)
		}
	}
}

func TestMemoRoleSplitKeepsParentheticalWithTheRole(t *testing.T) {
	who, what, ok := memoRoleSplit("A Finance Design Authority (chaired by the Group CFO; members: the four process owners) approves changes to the model.")
	if !ok || !strings.HasPrefix(who, "A Finance Design Authority (chaired") || !strings.HasPrefix(what, "approves changes") {
		t.Errorf("split = %q | %q | %v", who, what, ok)
	}
}
