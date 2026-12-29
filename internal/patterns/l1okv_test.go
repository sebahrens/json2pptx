package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-l1okv: the opening pentagon's text is inset by the notch
// depth, so it stands as far inside its arrow as a chevron's does.
func TestProcessFlowFirstStepInset(t *testing.T) {
	look := processFlowLook{chevrons: true, notchPt: 14}
	var first, second textBox
	for i, box := range []*textBox{&first, &second} {
		if err := json.Unmarshal(look.stepText(i, "Step", 14, "dk1", 1, "dk1"), box); err != nil {
			t.Fatal(err)
		}
	}
	if *first.InsetLeft != *second.InsetLeft+look.notchPt || *first.InsetRight != *second.InsetRight {
		t.Errorf("insets first %v/%v second %v/%v", *first.InsetLeft, *first.InsetRight, *second.InsetLeft, *second.InsetRight)
	}
}

// go-slide-creator-l1okv: the maturity ladder is one ramp of the primary
// fill, with no neutral dk1 blocks and no dashed outline.
func TestMaturityLadderUsesPrimaryRamp(t *testing.T) {
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000, Theme: types.ThemeInfo{BodyFont: "Calibri"}}
	p, _ := Default().Get("maturity-ladder")
	data, _ := json.Marshal(p.(Exemplar).ExemplarValues())
	values := p.(interface{ NewValues() any }).NewValues()
	if err := json.Unmarshal(data, values); err != nil {
		t.Fatal(err)
	}
	grid, err := p.Expand(ctx, values, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if fill := string(layer.Shape.Fill); strings.Contains(fill, `"dk1"`) {
			t.Errorf("%s: neutral fill %s", layer.Name, fill)
		}
		if strings.Contains(string(layer.Shape.Line), "dash") {
			t.Errorf("%s: dashed outline %s", layer.Name, layer.Shape.Line)
		}
	}
}
