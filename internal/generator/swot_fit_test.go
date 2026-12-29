package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func unevenSWOT() []nativePanelData {
	long := "- " + strings.Repeat("clearers already migrated without a break ", 2)
	short := "- A deadline that does not move"
	return []nativePanelData{
		{title: "Strengths", body: strings.Join([]string{long, long, long, long}, "\n")},
		{title: "Weaknesses", body: short},
		{title: "Opportunities", body: short},
		{title: "Threats", body: short},
	}
}

func TestSWOTGridGeometry(t *testing.T) {
	const pt = int64(types.EMUPerPoint)
	t.Run("a roomy page keeps even quadrants", func(t *testing.T) {
		g := swotGridGeometry(unevenSWOT(), types.BoundingBox{Width: 900 * pt, Height: 420 * pt}, "Arial")
		if g.colW[0] != g.colW[1] || g.rowH[0] != g.rowH[1] || g.compact {
			t.Errorf("geometry = %+v, want an even 2x2", g)
		}
	})
	t.Run("a short 4:3 page sizes rows by need", func(t *testing.T) {
		bounds := types.BoundingBox{Width: 648 * pt, Height: 300 * pt}
		g := swotGridGeometry(unevenSWOT(), bounds, "Arial")
		if g.rowH[0] <= g.rowH[1] {
			t.Errorf("row heights = %v, want the fuller row taller", g.rowH)
		}
		if got := g.rowH[0] + g.rowH[1] + swotGap; got != bounds.Height {
			t.Errorf("rows fill %d EMU, want %d", got, bounds.Height)
		}
		if got := g.colW[0] + g.colW[1] + swotGap; got != bounds.Width {
			t.Errorf("columns fill %d EMU, want %d", got, bounds.Width)
		}
		if g.bodySize != swotBodyFontSize {
			t.Errorf("body size = %d, want %d", g.bodySize, swotBodyFontSize)
		}
		for i, p := range unevenSWOT() {
			need := swotBodyNeedEMU(p.body, g.colW[i%2], 4*bounds.Height, g.bodySize, "Arial", g.compact)
			if have := g.rowH[i/2] - g.headerCY[i/2]; need > have {
				t.Errorf("quadrant %d needs %d EMU, has %d", i, need, have)
			}
		}
	})
}
