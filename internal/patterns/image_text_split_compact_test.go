package patterns

import "testing"

// A short content area (ms-celestial: 230pt tall) cannot hold the text column
// and a two-row metric row at 12pt: the text used to be stored shrunk to
// 10.8pt and the whole deck refused. Each metric drops to one line, value and
// label together, and the text keeps its size (go-slide-creator-ptnuz).
func TestImageTextSplit_ShortAreaCompactsMetricsInsteadOfShrinkingText(t *testing.T) {
	p := imageTextSplitPattern(t)
	vals := &ImageTextSplitValues{
		Eyebrow: "Case study", Heading: "Two clearers migrated in one weekend",
		Body:    "Northbank ran the cutover on the rehearsed plan, with the reconciliation model checking every wave before it went live.",
		Bullets: []string{"Nine months from mandate to first wave", "No settlement breaks in the first month"},
		Caption: "The cutover room, March 2026",
		Metrics: []ImageTextSplitMetric{{Value: "2", Label: "clearers migrated"}, {Value: "0", Label: "settlement breaks"}},
	}
	metricParas := func(ctx ExpandContext) int {
		grid := mustExpand(t, p, ctx, vals, nil)
		col := grid.Rows[0].Cells[1].Grid
		if col == nil {
			t.Fatalf("text column has no nested metric row")
		}
		metrics := col.Rows[1].Cells[0].Grid.Rows[0].Cells[0]
		return len(cellText(t, metrics.Shape.Text).Paragraphs)
	}
	if got := metricParas(themeCtx()); got != 2 {
		t.Errorf("roomy area: metric cell has %d paragraphs, want value and label", got)
	}
	tight := themeCtx()
	tight.LayoutBounds = LayoutBounds{X: 457200, Y: 1700000, Width: 851 * 12700, Height: 230 * 12700}
	if got := metricParas(tight); got != 1 {
		t.Errorf("short area: metric cell has %d paragraphs, want one compact line", got)
	}
}
