package patterns

import (
	"encoding/json"
	"testing"
)

// Wave 21 (go-slide-creator-7fn58): type grows before spacing does. Short
// pyramid tiers, cycle labels and bridge columns take the larger steps the
// room under them holds.

// shapeSizes returns every paragraph size set in the grid's shapes.
func shapeSizes(t *testing.T, texts ...json.RawMessage) []float64 {
	t.Helper()
	var out []float64
	for _, raw := range texts {
		var box struct {
			Paragraphs []struct {
				Size float64 `json:"size"`
			} `json:"paragraphs"`
		}
		if err := json.Unmarshal(raw, &box); err != nil {
			t.Fatalf("text: %v", err)
		}
		for _, p := range box.Paragraphs {
			out = append(out, p.Size)
		}
	}
	return out
}

func TestPyramidShortTiersTakeTheLeadStep(t *testing.T) {
	p, _ := Default().Get("pyramid")
	ctx := areaCtx(828, 349)
	ctx.TypeScale = "comfortable"
	vals := &PyramidValues{Tiers: []string{"Purpose", "Values: what we hold to", "Behaviours people see", "Safety and integrity: what we will not compromise"}}
	grid := mustExpand(t, p, ctx, vals, nil)
	for i, row := range grid.Rows {
		shape := row.Cells[len(row.Cells)-1].Shape
		for _, sz := range shapeSizes(t, shape.Text) {
			if sz < scaleLeadPt {
				t.Errorf("tier %d is set at %vpt, want at least the %vpt lead step", i, sz, scaleLeadPt)
			}
		}
	}
	compact := areaCtx(828, 349)
	compact.TypeScale = typeScaleCompact
	for i, row := range mustExpand(t, p, compact, vals, nil).Rows {
		for _, sz := range shapeSizes(t, row.Cells[len(row.Cells)-1].Shape.Text) {
			if sz > scaleSubheadPt {
				t.Errorf("compact tier %d grew to %vpt", i, sz)
			}
		}
	}
}

func TestCycleNodesShortLabelsTakeTheLeadStepOrMore(t *testing.T) {
	p, _ := Default().Get("cycle-nodes")
	ctx := areaCtx(828, 349)
	ctx.TypeScale = "comfortable"
	vals := &CycleNodesValues{Steps: []CycleNodesStep{{Label: "We say it"}, {Label: "We do it"}, {Label: "We recognise it"}, {Label: "We learn from it"}}}
	lay, err := cycleNodesMeasure(ctx, vals, &CycleNodesOverrides{})
	if err != nil {
		t.Fatal(err)
	}
	if lay.labelSize < scaleLeadPt {
		t.Errorf("outside labels = %vpt, want at least the %vpt lead step", lay.labelSize, scaleLeadPt)
	}
	_ = p
	ctx.TypeScale = typeScaleCompact
	if lay, err = cycleNodesMeasure(ctx, vals, &CycleNodesOverrides{}); err != nil || lay.labelSize > scaleSubheadPt {
		t.Errorf("compact labels = %vpt (err %v), want the written %vpt", lay.labelSize, err, scaleSubheadPt)
	}
}

// A six-column bridge with two-line labels: the label band is measured with
// the cell's text insets, so it must allow 66pt (a quarter of a 270pt area).
func TestWaterfallBridgeSixColumnsGrowTo14pt(t *testing.T) {
	vals := &WaterfallBridgeValues{Columns: []WaterfallBridgeColumn{
		{Label: "Labour savings", Value: 14.6, Type: wbTypeDelta},
		{Label: "Lower error and returns", Value: 2.1, Type: wbTypeDelta},
		{Label: "Avoided temp labour premium", Value: 3.2, Type: wbTypeDelta},
		{Label: "Maintenance and software", Value: -4.3, Type: wbTypeDelta},
		{Label: "Depreciation", Value: -3.8, Type: wbTypeDelta},
		{Label: "EBIT improvement", Type: wbTypeTotal},
	}}
	got := waterfallGrownSize(areaCtx(899, 285), &WaterfallBridgeOverrides{}, vals, resolveColumns(vals.Columns))
	if got < scaleSubheadPt {
		t.Errorf("bridge labels = %vpt, want at least %vpt", got, scaleSubheadPt)
	}
}
