package patterns

import "testing"

// A sceptical stakeholder draws as an amber diamond, distinct from the circles
// of the other stances (go-slide-creator-08bd4).
func TestStakeholderScepticalHasItsOwnMark(t *testing.T) {
	p, _ := Default().Get("stakeholder-map")
	values := map[string]any{"x_axis_label": "Interest", "y_axis_label": "Influence", "points": []any{
		map[string]any{"label": "Sponsor", "x": 80.0, "y": 80.0, "size": 20.0, "status": "supporter"},
		map[string]any{"label": "Finance", "x": 30.0, "y": 70.0, "size": 20.0, "status": "sceptical"},
		map[string]any{"label": "Unions", "x": 60.0, "y": 25.0, "size": 20.0, "status": "blocker"},
	}}
	grid := mustExpand(t, p, ExpandContext{}, &values, nil)
	diamonds := 0
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if layer.Shape.Geometry == "diamond" {
			diamonds++
		}
	}
	// One data mark plus its legend entry.
	if diamonds != 2 {
		t.Fatalf("diamond marks = %d, want 2 (point + legend)", diamonds)
	}
}
