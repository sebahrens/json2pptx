package patterns

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

func spectrumLayers(t *testing.T, raw string, h int64) ([]jsonschema.LayerInput, error) {
	t.Helper()
	p, _ := Default().Get("spectrum")
	v := p.NewValues()
	if err := json.Unmarshal([]byte(raw), v); err != nil {
		t.Fatal(err)
	}
	grid, err := p.Expand(ExpandContext{LayoutBounds: LayoutBounds{Width: 10500000, Height: h}}, v, nil, nil)
	if err != nil {
		return nil, err
	}
	return grid.Rows[0].Cells[0].Layers, nil
}

// The right end label sits under the right end of the axis, right aligned
// (go-slide-creator-rg4r8), long marker labels get a taller lane instead of
// refusing the deck, and the block grows its type and height to the frame
// (go-slide-creator-yuw4b).
func TestSpectrumEndLabelsLongMarkersAndFill(t *testing.T) {
	raw := `{"left_label":"Zero tolerance","right_label":"Open","markers":[{"label":"Today: we accept most residual risks after review","position":0.3},{"label":"Target state for the next planning cycle","position":0.7}]}`
	layers, err := spectrumLayers(t, raw, 4572000)
	if err != nil {
		t.Fatalf("long marker labels refused: %v", err)
	}
	var right, left *jsonschema.LayerInput
	for i := range layers {
		l := &layers[i]
		if l.Shape == nil || l.Shape.Text == nil {
			continue
		}
		s := string(l.Shape.Text)
		if strings.Contains(s, `"Open"`) {
			right = l
		}
		if strings.Contains(s, `"Zero tolerance"`) {
			left = l
		}
	}
	if right == nil || left == nil {
		t.Fatal("end labels missing")
	}
	if !strings.Contains(string(right.Shape.Text), `"align":"r"`) || right.Frame.X+right.Frame.W < 0.999 {
		t.Fatalf("right label must be right aligned at the right edge: %+v %s", right.Frame, right.Shape.Text)
	}
	if left.Frame.X > 0.001 {
		t.Fatalf("left label must start at the left edge: %+v", left.Frame)
	}
	if !strings.Contains(string(left.Shape.Text), `"size":28`) {
		t.Fatalf("short axis must grow its type: %s", left.Shape.Text)
	}
	top, bottom := 1.0, 0.0
	for _, l := range layers {
		top = min(top, l.Frame.Y)
		bottom = max(bottom, l.Frame.Y+l.Frame.H)
	}
	if empty := 1 - (bottom - top); empty > 0.25 {
		t.Fatalf("%.0f%% of the frame is empty", empty*100)
	}
}

func TestSpectrumRefusalNamesTheMarker(t *testing.T) {
	raw := `{"left_label":"A","right_label":"B","markers":[{"label":"Short","position":0.2},{"label":"` + strings.Repeat("an extremely long label ", 2) + "x" + `","position":0.8}]}`
	_, err := spectrumLayers(t, raw, 1300000)
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Path != "values/markers/1/label" {
		t.Fatalf("want a refusal at values/markers/1/label, got %v", err)
	}
}
