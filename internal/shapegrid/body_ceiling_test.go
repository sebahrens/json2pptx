package shapegrid

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// The growth ceiling follows the template's own body size, not the width of the
// box the text sits in (go-slide-creator-jbugk): a half-width pane of a regions
// slide used to stop at the 14pt a narrow grid gets, under a 40pt title.
func TestGrowthCeilingFollowsTemplateBodySize(t *testing.T) {
	text := `{"content":"• Enterprise added most\n• SMB gave back share\n• Margin pays for rollout","size":14}`
	grow := func(bodyPt float64) float64 {
		source := &ShapeSpec{Geometry: "rect", Text: json.RawMessage(text)}
		grid := &Grid{
			Bounds:  pptx.RectEmu{CX: PtToEMU(360), CY: PtToEMU(300)},
			Columns: []float64{100}, TypeScale: "comfortable", BodyPt: bodyPt,
			Rows: []Row{{Cells: []Cell{{Shape: source}}}},
		}
		resolved, err := Resolve(grid, pptx.NewShapeIDAllocator(nil))
		if err != nil {
			t.Fatal(err)
		}
		return firstScaledSize(t, resolved.Cells[0].ShapeSpec)
	}
	if got := grow(0); got != 14 {
		t.Errorf("no template body size: grew to %gpt, want the narrow 14pt ceiling", got)
	}
	if got := grow(20); got != 18 {
		t.Errorf("template body 20pt: grew to %gpt, want 18pt (the scale step at or below it)", got)
	}
}

func TestTypeScalePolicyCaps(t *testing.T) {
	for _, tc := range []struct {
		mode          string
		wide          bool
		bodyPt        float64
		body, caption float64
	}{
		{"comfortable", false, 0, 14, 12},
		{"comfortable", true, 0, 18, 14},
		{"comfortable", false, 20, 18, 14},
		{"comfortable", false, 15, 14, 12},
		{"presentation", false, 0, 18, 14},
	} {
		_, caps := typeScalePolicy(tc.mode, tc.wide, tc.bodyPt)
		if caps["body"] != tc.body || caps["caption"] != tc.caption {
			t.Errorf("%s wide=%v body=%g: caps body/caption = %g/%g, want %g/%g", tc.mode, tc.wide, tc.bodyPt, caps["body"], caps["caption"], tc.body, tc.caption)
		}
	}
}
