package patterns

import (
	"encoding/json"
	"testing"
)

// go-slide-creator-j9uzo: sparse ipo-flow boxes are sized to their text (never
// under ipoMinBoxShare, so they clear EXHIBIT_FLOATING) and centred; full ones
// still take the height they need.
func TestIPOFlowBoxesSizedToContent(t *testing.T) {
	p, _ := Default().Get("ipo-flow")
	boxHeight := func(bullets []any) (y, h float64) {
		values := map[string]any{}
		var boxes []any
		for _, heading := range []string{"Input", "Process", "Output"} {
			boxes = append(boxes, map[string]any{"heading": heading, "bullets": bullets})
		}
		values["boxes"] = boxes
		raw, _ := json.Marshal(values)
		typed := p.NewValues()
		if err := json.Unmarshal(raw, typed); err != nil {
			t.Fatal(err)
		}
		grid, err := p.Expand(ExpandContext{}, typed, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		box := grid.Rows[0].Cells[0].Layers[0].Frame
		return box.Y, box.H
	}
	y, h := boxHeight([]any{"Requests", "Evidence"})
	if h > ipoMinBoxShare+0.01 || y <= 0 {
		t.Errorf("sparse box spans y=%.2f h=%.2f of the frame, want a centred block", y, h)
	}
	long := "A fairly long bullet describing one of the inputs to the process in some detail, with the owner, the source system and the cadence it arrives on"
	if _, full := boxHeight([]any{long, long, long, long, long}); full <= h {
		t.Errorf("full box height %.2f did not grow past the sparse %.2f", full, h)
	}
}
