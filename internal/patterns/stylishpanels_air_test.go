package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

// go-slide-creator-1goi6: open columns the type ladder cannot grow any further
// spend the rest of the area on air between bullets instead of stopping at
// mid-page.
func spaceAfterOf(t *testing.T, raw json.RawMessage) []float64 {
	t.Helper()
	var tb struct {
		Paragraphs []struct {
			SpaceAfter float64 `json:"space_after"`
		} `json:"paragraphs"`
	}
	if err := json.Unmarshal(raw, &tb); err != nil {
		t.Fatalf("text payload: %v", err)
	}
	var out []float64
	for _, p := range tb.Paragraphs {
		out = append(out, p.SpaceAfter)
	}
	return out
}

func TestOpenColumnsSpreadBulletsIntoSpareHeight(t *testing.T) {
	p := &stylishPanels{}
	vals := StylishPanelsValues{
		{Title: "Zero tolerance", Body: []string{"Breaches of law or regulation", "Harm to people", "Loss of customer data"}},
		{Title: "Low", Body: []string{"Disruption of critical services", "Financial misstatement"}},
		{Title: "Moderate", Body: []string{"Delivery risk in change programmes", "Supplier concentration"}},
		{Title: "Open", Body: []string{"Product and market innovation", "Within approved investment limits"}},
	}
	ctx := fillAreaCtx(898, 360)
	grid := mustExpand(t, p, ctx, &vals, &StylishPanelsOverrides{})
	body := grid.Rows[len(grid.Rows)-1]
	gaps := spaceAfterOf(t, body.Cells[0].Shape.Text)
	if len(gaps) != 3 || gaps[0] < 2 || gaps[1] < 2 || gaps[2] != 0 {
		t.Fatalf("bullet space_after = %v, want air between bullets and none after the last", gaps)
	}
	if gaps[0] > stylishBulletGapMaxPt {
		t.Errorf("bullet gap %vpt exceeds the readable cap %vpt", gaps[0], stylishBulletGapMaxPt)
	}
	if got := blockHeightPt(grid) / 360; got > stylishPanelsFillTarget+0.01 {
		t.Errorf("block is %.0f%% of the area, want at most %.0f%%", got*100, stylishPanelsFillTarget*100)
	}

	compact := fillAreaCtx(898, 360)
	compact.TypeScale = typeScaleCompact
	grid = mustExpand(t, p, compact, &vals, &StylishPanelsOverrides{})
	if g := spaceAfterOf(t, grid.Rows[len(grid.Rows)-1].Cells[0].Shape.Text); g[0] != 0 {
		t.Errorf("a compact deck asks for no air, got space_after %v", g)
	}

	pillars := mustExpand(t, p, ctx, &vals, &StylishPanelsOverrides{Fill: true})
	if g := spaceAfterOf(t, pillars.Rows[len(pillars.Rows)-1].Cells[0].Shape.Text); g[0] != 0 {
		t.Errorf("pillar tiles hug their text, got space_after %v", g)
	}
}

func TestOpenColumnsDenseBulletsGetNoExtraAir(t *testing.T) {
	p := &stylishPanels{}
	long := strings.Repeat("A long bullet that runs across several lines of the column. ", 2)
	vals := StylishPanelsValues{
		{Title: "One", Body: []string{long, long, long}},
		{Title: "Two", Body: []string{long, long, long}},
		{Title: "Three", Body: []string{long, long, long}},
	}
	grid := mustExpand(t, p, fillAreaCtx(898, 300), &vals, &StylishPanelsOverrides{})
	if g := spaceAfterOf(t, grid.Rows[len(grid.Rows)-1].Cells[0].Shape.Text); g[0] != 0 {
		t.Errorf("columns that fill the area get no extra air, got space_after %v", g)
	}
}
