package patterns

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-73kyc: the status key draws each used rating as a dot in
// its own colour, worst first.
func TestStatusBoardKeyDotsAreColouredWorstFirst(t *testing.T) {
	c := &consultingCanvas{name: "status-board", w: 800, h: 360, ctx: ExpandContext{Theme: types.ThemeInfo{BodyFont: "Calibri"}}}
	v := map[string]any{"columns": []any{"Scope"}, "rows": []any{
		map[string]any{"workstream": "A", "statuses": []any{"green"}},
		map[string]any{"workstream": "B", "statuses": []any{"red"}},
		map[string]any{"workstream": "C", "statuses": []any{"amber"}},
	}}
	if err := drawStatusBoard(c, v); err != nil {
		t.Fatal(err)
	}
	row, ok := c.legendRow(44)
	if !ok {
		t.Fatal("no legend")
	}
	var dots, words []string
	for _, layer := range row.Cells[0].Layers {
		if layer.Shape.Geometry == "ellipse" {
			var ink string
			if err := json.Unmarshal(layer.Shape.Fill, &ink); err != nil {
				t.Fatal(err)
			}
			dots = append(dots, ink)
			continue
		}
		var text textBox
		if err := json.Unmarshal(layer.Shape.Text, &text); err != nil {
			t.Fatal(err)
		}
		words = append(words, text.Paragraphs[0].Content)
	}
	want := []string{statusPalette.Red, statusPalette.Amber, statusPalette.Green}
	if len(dots) != 3 || dots[0] != want[0] || dots[1] != want[1] || dots[2] != want[2] {
		t.Errorf("dots = %v, want %v", dots, want)
	}
	if len(words) != 3 || words[0] != "Red: off track" || words[2] != "Green: on track" {
		t.Errorf("words = %v", words)
	}
}
