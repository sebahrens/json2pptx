package patterns

import (
	"strings"
	"testing"
)

// go-slide-creator-jy4s9: on a saturated orange accent the strong band set its
// items in dark type that read as low contrast, and a strong cell holding no
// item was an unlabelled solid block. The band is deepened until light ink
// reads at 4.5:1 and an empty strong cell carries a mark.
func TestRiskHeatmap_StrongBandReadsAndEmptyCellIsMarked(t *testing.T) {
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

	// Likelihood high x impact medium holds no risk: a strong, empty cell.
	empty := rhmGridCell(t, grid, 3, 3, 2)
	if !strings.Contains(string(empty.Shape.Text), rhmEmptyCellMark) {
		t.Errorf("an empty strong cell should carry the empty mark, text = %s", empty.Shape.Text)
	}
	// A low-band empty cell stays quiet.
	if low := rhmGridCell(t, grid, 3, 1, 1); len(low.Shape.Text) != 0 {
		t.Errorf("an empty low cell should stay blank, text = %s", low.Shape.Text)
	}
}
