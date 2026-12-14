package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// A declared data_palette was drawn verbatim: on a single-hue brand theme
// whose palette names accent1..accent6 the series read as three oranges and
// three near-identical greys (go-slide-creator-q8ny1). A palette whose
// neighbours sit closer than svggen.MinAccentDistance is replaced by the
// tonal ladder, and the swap is reported.
func TestChartDeclaredDataPaletteMustSeparateNeighbours(t *testing.T) {
	theme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#333333"}, {Name: "lt2", RGB: "#F5F5F5"},
		{Name: "accent1", RGB: "#FD5108"},
		{Name: "accent2", RGB: "#FE7C39"},
		{Name: "accent3", RGB: "#FFAA72"},
		{Name: "accent4", RGB: "#A1A8B3"},
		{Name: "accent5", RGB: "#B5BCC4"},
		{Name: "accent6", RGB: "#CBD1D6"},
	}
	chart := func(palette []string, series int) *types.DiagramSpec {
		rows := make([]any, series)
		for i := range rows {
			rows[i] = map[string]any{"name": "S", "values": []float64{1}}
		}
		return &types.DiagramSpec{
			Type:  "bar_chart",
			Data:  map[string]any{"categories": []string{"A"}, "series": rows},
			Style: &types.DiagramStyle{DataPalette: palette},
		}
	}
	close := []string{"#FD5108", "#FE7C39", "#FFAA72", "#A1A8B3", "#B5BCC4", "#CBD1D6"}

	t.Run("close_neighbours_fall_back_to_the_tonal_ladder", func(t *testing.T) {
		req := diagramSpecToSVGGen(chart(close, 6), theme, 0, "")
		if !req.Style.DataPaletteSwapped || !req.Style.DataPaletteFixed {
			t.Fatalf("Swapped=%v Fixed=%v, want the palette replaced by the tonal ladder", req.Style.DataPaletteSwapped, req.Style.DataPaletteFixed)
		}
		if d := svggen.MinAdjacentSeriesDeltaE(req.Style.DataPalette); d < svggen.MinSeriesDeltaE {
			t.Errorf("replacement palette %v still has neighbours %.0f apart (< %.0f)", req.Style.DataPalette, d, svggen.MinSeriesDeltaE)
		}
		fs := ChartPaletteFindings(req)
		if len(fs) != 1 || fs[0].Code != "chart.palette_indistinguishable" || fs[0].Severity != "info" {
			t.Errorf("findings = %+v, want one info chart.palette_indistinguishable", fs)
		}
	})

	t.Run("a_separable_palette_is_kept_in_its_order", func(t *testing.T) {
		declared := []string{"#FD5108", "#1F4E79", "#2E8B57", "#7B3FA0", "#C9A400", "#444444"}
		req := diagramSpecToSVGGen(chart(declared, 6), theme, 0, "")
		if req.Style.DataPaletteSwapped {
			t.Fatalf("a palette whose neighbours separate was replaced: %v", req.Style.DataPalette)
		}
		for i, want := range declared {
			if req.Style.DataPalette[i] != want {
				t.Errorf("DataPalette[%d] = %s, want %s", i, req.Style.DataPalette[i], want)
			}
		}
		if got := ChartPaletteFindings(req); len(got) != 0 {
			t.Errorf("findings = %+v, want none", got)
		}
	})

	// With fewer series than slots svggen picks and reorders the slots so the
	// series in use stay apart; the declared palette is left to it.
	t.Run("a_chart_that_leaves_slots_unused_keeps_the_declared_palette", func(t *testing.T) {
		req := diagramSpecToSVGGen(chart(close, 3), theme, 0, "")
		if req.Style.DataPaletteSwapped {
			t.Fatalf("a 3-series chart on a 6-slot palette was swapped: %v", req.Style.DataPalette)
		}
	})
}
