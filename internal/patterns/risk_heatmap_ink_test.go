package patterns

import (
	"strings"
	"testing"
)

// go-slide-creator-jy4s9: on a saturated orange accent the strong band set its
// items in dark type that read as low contrast. The band is deepened until
// light ink reads at 4.5:1. go-slide-creator-jvnku: a cell holding no item
// carries its band colour and no glyph, in every band.
func TestRiskHeatmap_StrongBandReadsAndEmptyCellsAreBlank(t *testing.T) {
	ctx := ctxWithAccent1("#F26B38")
	ctx.SlideWidth, ctx.SlideHeight = 12192000, 6858000
	p := riskHeatmapPattern(t)
	v := journeyRisks()
	grid := mustExpand(t, p, ctx, v, &RiskHeatmapOverrides{Accent: "accent1"})

	// Cyber is high x high (the top-right cell).
	cyber := rhmGridCell(t, grid, 3, 3, 3)
	tone, ink := rhmBandToneInk(ctx, "accent1", rhmTierCount-1)
	if ink != "lt1" {
		t.Fatalf("strong band ink = %s, want lt1 on the deepened accent", ink)
	}
	light, _ := resolveThemeColor(ctx, "lt1")
	fill, _ := effectiveFillColor(ctx, tone)
	if r := light.ContrastWith(fill); r < solidAccentInkBar {
		t.Errorf("lt1 on the strong band = %.2f:1, want at least %.1f:1", r, solidAccentInkBar)
	}
	if !strings.Contains(string(cyber.Shape.Fill), "shade") {
		t.Errorf("the strong band should be shaded, fill = %s", cyber.Shape.Fill)
	}

	for likelihood := 1; likelihood <= 3; likelihood++ {
		for impact := 1; impact <= 3; impact++ {
			cell := rhmGridCell(t, grid, 3, likelihood, impact)
			if strings.Contains(string(cell.Shape.Text), "\u2013") {
				t.Errorf("cell %dx%d carries a dash: %s", likelihood, impact, cell.Shape.Text)
			}
		}
	}
	// Likelihood high x impact medium holds no risk: a strong, empty cell.
	if empty := rhmGridCell(t, grid, 3, 3, 2); len(empty.Shape.Text) != 0 || len(empty.Shape.Fill) == 0 {
		t.Errorf("an empty strong cell should be a bare band fill, text = %s", empty.Shape.Text)
	}
}
