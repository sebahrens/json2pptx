package slides

import (
	"strings"
	"testing"
)

// Every over-budget tier and rail is named at its own field in one pass, not
// the whole tiers array (go-slide-creator-zlrli).
func TestArchitectureBudgetItemsNamesEachOffender(t *testing.T) {
	long := strings.Repeat("x", archStackDescMax+10)
	body := map[string]any{
		"tiers": []any{
			map[string]any{"label": "Experience", "description": long},
			"Services",
			map[string]any{"label": strings.Repeat("l", 70)},
		},
		"rails": []any{"Security", strings.Repeat("r", 31)},
	}
	got := ArchitectureBudgetItems(body)
	want := []string{"tiers[0].description", "tiers[2].label", "rails[1]"}
	if len(got) != len(want) {
		t.Fatalf("got %d items %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		if got[i].Field != w {
			t.Errorf("item %d field %q, want %q", i, got[i].Field, w)
		}
	}
}
