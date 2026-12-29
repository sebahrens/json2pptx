package patterns

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// go-slide-creator-73kyc: the value label on a grey bar takes the strongest
// ink and clears WCAG AA.
func TestHorizontalBarNeutralLabelInk(t *testing.T) {
	ctx := ExpandContext{Theme: types.ThemeInfo{BodyFont: "Calibri", Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "dk2", RGB: "#3E2723"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "accent1", RGB: "#E64A19"},
	}}}
	tone := barNeutralToneFor(ctx)
	cell := buildHorizontalBarRowCell(ctx, HorizontalBarCalloutsBar{Label: "B", Value: 70}, tone, false, "%", 11, 12, 30, 50, 20, 400)
	var text textBox
	if err := json.Unmarshal(cell.Grid.Rows[0].Cells[1].Shape.Text, &text); err != nil {
		t.Fatal(err)
	}
	ink := text.Paragraphs[0].Color
	if ink != "dk1" {
		t.Errorf("ink = %s, want dk1", ink)
	}
	fill, ok := effectiveFillColor(ctx, tone)
	c, cok := resolveThemeColor(ctx, ink)
	if !ok || !cok || c.ContrastWith(fill) < svggen.WCAGAANormal {
		t.Errorf("label ink %s does not clear AA on the bar", ink)
	}
}
