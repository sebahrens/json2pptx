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

func TestSWOTGridFit(t *testing.T) {
	const pt = int64(types.EMUPerPoint)
	panels := unevenSWOT()
	t.Run("a roomy page keeps even quadrants", func(t *testing.T) {
		bounds := types.BoundingBox{Width: 900 * pt, Height: 420 * pt}
		even := swotGroupXML(panels, bounds, 100, nil, swotEvenGrid(panels, bounds))
		if got := generateSWOTGroupXML(panels, bounds, 100, nil, "Arial"); got != even {
			t.Error("a grid that fits must not change")
		}
	})
	t.Run("a short 4:3 page sizes rows by need", func(t *testing.T) {
		bounds := types.BoundingBox{Width: 648 * pt, Height: 300 * pt}
		if !strings.Contains(swotGroupXML(panels, bounds, 100, nil, swotEvenGrid(panels, bounds)), "fontScale=") {
			t.Fatal("test input fits an even grid; make it fuller")
		}
		if got := generateSWOTGroupXML(panels, bounds, 100, nil, "Arial"); strings.Contains(got, "fontScale=") {
			t.Error("the split grid still shrinks a quadrant")
		}
		g, ok := swotSplitGrid(panels, bounds, "Arial", swotFitTry{share: 50})
		if ok && g.rowH[0] <= g.rowH[1] {
			t.Errorf("row heights = %v, want the fuller row taller", g.rowH)
		}
		if ok && g.rowH[0]+g.rowH[1]+swotGap != bounds.Height {
			t.Errorf("rows %v do not fill %d", g.rowH, bounds.Height)
		}
	})
}
