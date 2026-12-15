package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The memoized title budget must equal the measured one, and a placeholder that
// differs in any measured field must not share an entry.
func TestTitleBudgetCacheMatchesMeasurement(t *testing.T) {
	ph := &types.PlaceholderInfo{
		Type: types.PlaceholderTitle, FontFamily: "Calibri", FontSize: 2800,
		Bounds: types.BoundingBox{X: 0, Y: 0, Width: 9_000_000, Height: 900_000},
	}
	for i, probe := range titleBudgetProbes {
		want := titleBudgetCharsFor(ph, probe)
		for range 2 {
			if got := titleBudgetCharsCached(ph, i); got != want {
				t.Fatalf("probe %d: cached %d, measured %d", i, got, want)
			}
		}
	}
	narrow := *ph
	narrow.Bounds.Width = 3_000_000
	if titleBudgetCharsCached(&narrow, 0) != titleBudgetCharsFor(&narrow, titleBudgetProbes[0]) {
		t.Fatal("a narrower placeholder reused the wider one's budget")
	}
	if TitleBudgetChars(ph) <= TitleBudgetChars(&narrow) {
		t.Fatal("wider box must hold more characters than a narrow one")
	}
}
