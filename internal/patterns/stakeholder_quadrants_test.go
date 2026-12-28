package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

// Default quadrant names follow the axes, and a legend stays one compact group.
func TestStakeholderQuadrantNames(t *testing.T) {
	names, authored := stakeholderQuadrantNames(map[string]any{"x_axis_label": "Interest", "y_axis_label": "Influence"})
	if authored || names[0] != "Keep satisfied" || names[1] != "Manage closely" || names[2] != "Keep informed" || names[3] != "Monitor" {
		t.Errorf("defaults = %v", names)
	}
	names, _ = stakeholderQuadrantNames(map[string]any{"x_axis_label": "Power", "y_axis_label": "Interest"})
	if names[0] != "Keep informed" || names[2] != "Keep satisfied" {
		t.Errorf("swapped axes = %v", names)
	}
	p, _ := Default().Get("stakeholder-map")
	v := p.(Exemplar).ExemplarValues().(*map[string]any)
	(*v)["quadrant_labels"] = []any{"Court", "Engage", "Inform", ""}
	raw, _ := json.Marshal(mustExpand(t, p, ExpandContext{}, v, nil))
	for _, want := range []string{"Court", "Engage", "Inform"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("missing authored quadrant name %q", want)
		}
	}
	if strings.Contains(string(raw), "Monitor") || strings.Contains(string(raw), "Manage closely") {
		t.Error("default names drawn beside authored ones")
	}
	grid := mustExpand(t, p, ExpandContext{}, v, nil)
	var xs []float64
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		for _, status := range []string{"supporter", "neutral", "blocker"} {
			if strings.Contains(string(layer.Shape.Text), `"`+status+`"`) {
				xs = append(xs, layer.Frame.X)
			}
		}
	}
	if len(xs) != 3 || xs[2]-xs[0] > 0.45 {
		t.Errorf("legend words at %v: want one compact group", xs)
	}
}
