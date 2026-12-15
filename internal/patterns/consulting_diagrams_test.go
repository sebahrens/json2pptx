package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

func diagramLayers(t *testing.T, name string, values map[string]any) []jsonschema.LayerInput {
	t.Helper()
	p, ok := Default().Get(name)
	if !ok {
		t.Fatalf("%s not registered", name)
	}
	raw, _ := json.Marshal(values)
	v := p.NewValues()
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
	grid, err := p.Expand(restraintCtx(), v, nil, nil)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return grid.Rows[0].Cells[0].Layers
}

func layersByGeometry(layers []jsonschema.LayerInput, geometry string) []jsonschema.LayerInput {
	var out []jsonschema.LayerInput
	for _, l := range layers {
		if l.Shape != nil && l.Shape.Geometry == geometry {
			out = append(out, l)
		}
	}
	return out
}

// The iceberg's tip must stand above its waterline and the mass below it, and
// the mass must be the larger of the two when more hides than shows.
func TestIcebergTipAboveWaterlineMassBelow(t *testing.T) {
	p, _ := Default().Get("iceberg")
	layers := diagramLayers(t, "iceberg", p.(*consultingPattern).example)
	tip := layersByGeometry(layers, "triangle")
	mass := layersByGeometry(layers, "flowChartManualOperation")
	if len(tip) != 1 || len(mass) != 1 {
		t.Fatalf("want one tip and one mass, got %d and %d", len(tip), len(mass))
	}
	tipBottom := tip[0].Frame.Y + tip[0].Frame.H
	if mass[0].Frame.Y < tipBottom-1e-6 {
		t.Errorf("mass starts at %.3f above the tip's base %.3f: no waterline between them", mass[0].Frame.Y, tipBottom)
	}
	if mass[0].Frame.W <= tip[0].Frame.W || mass[0].Frame.H <= tip[0].Frame.H {
		t.Errorf("hidden mass %+v is not larger than the tip %+v", mass[0].Frame, tip[0].Frame)
	}
}

func TestIcebergRefusesWhenCalloutsCannotFit(t *testing.T) {
	var hidden []any
	for i := 0; i < 7; i++ {
		hidden = append(hidden, map[string]any{"label": "A hidden factor with a fairly long label that wraps", "detail": strings.Repeat("Detail text that runs on and on. ", 4)})
	}
	p, _ := Default().Get("iceberg")
	vals := map[string]any{
		"visible": []any{map[string]any{"label": "Seen", "detail": strings.Repeat("Detail text that runs on. ", 5)}},
		"hidden":  hidden,
	}
	raw, _ := json.Marshal(vals)
	v := p.NewValues()
	_ = json.Unmarshal(raw, v)
	if _, err := p.Expand(restraintCtx(), v, nil, nil); err == nil {
		t.Fatal("overfull iceberg expanded instead of being refused")
	}
}

// Layer flow draws one arrow between each pair of blocks, never after the last,
// and the lead column is a pentagon pointing into the stack.
func TestLayerFlowArrowsBetweenBlocks(t *testing.T) {
	layers := []any{
		map[string]any{"label": "Setup", "text": "Agree the value pools"},
		map[string]any{"label": "Deploy", "text": "Everyday tasks"},
		map[string]any{"label": "Scale", "text": "Cascade to every function"},
	}
	got := diagramLayers(t, "layer-flow", map[string]any{"layers": layers})
	if n := len(layersByGeometry(got, "downArrow")); n != len(layers)-1 {
		t.Errorf("%d arrows for %d blocks, want %d", n, len(layers), len(layers)-1)
	}
	if n := len(layersByGeometry(got, "homePlate")); n != 0 {
		t.Errorf("lead pentagon drawn without a lead")
	}
	with := diagramLayers(t, "layer-flow", map[string]any{"layers": layers, "lead": map[string]any{"label": "Set up", "items": []any{"Define value pools"}}})
	if n := len(layersByGeometry(with, "homePlate")); n != 1 {
		t.Errorf("want one lead pentagon, got %d", n)
	}
}

// A stage's metric replaces its numeral on the step.
func TestJourneyMaturityMetricReplacesNumeral(t *testing.T) {
	p, _ := Default().Get("journey-maturity-model")
	vals := &JourneyMaturityValues{Stages: []JourneyMaturityStage{
		{Label: "No action", Metric: "~40%"}, {Label: "Piloting", Metric: "~50%"}, {Label: "Scaling"},
	}}
	if err := p.Validate(vals, nil, nil); err != nil {
		t.Fatal(err)
	}
	grid, err := p.Expand(restraintCtx(), vals, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(grid)
	text := string(raw)
	for _, want := range []string{"~40%", "~50%", "03"} {
		if !strings.Contains(text, want) {
			t.Errorf("staircase lacks %q", want)
		}
	}
	if strings.Contains(text, `"01"`) || strings.Contains(text, `"02"`) {
		t.Error("a stage with a metric still shows its numeral")
	}
	vals.Stages[0].Metric = "far too long a figure"
	if err := p.Validate(vals, nil, nil); err == nil {
		t.Error("an over-long metric was accepted")
	}
}
