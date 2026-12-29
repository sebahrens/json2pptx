package patterns

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// outlineColor is the colour of the emphasis outline markOutline draws, "" when
// the cell has none.
func outlineColor(cell *jsonschema.GridCellInput) string {
	if cell == nil || cell.Shape == nil {
		return ""
	}
	var line struct {
		Color string  `json:"color"`
		Width float64 `json:"width"`
	}
	if json.Unmarshal(cell.Shape.Line, &line) != nil || line.Width != markOutlinePt {
		return ""
	}
	return line.Color
}

func isOutlined(cell *jsonschema.GridCellInput) bool { return outlineColor(cell) != "" }

// assertOutlined fails unless cell is emphasised by a whole outline (in color,
// when given) and draws no edge strip.
func assertOutlined(t *testing.T, cell *jsonschema.GridCellInput, color string) {
	t.Helper()
	got := outlineColor(cell)
	if got == "" || (color != "" && got != color) {
		t.Errorf("outline = %q, want %q", got, color)
	}
	if cell != nil && cell.AccentBar != nil && cell.AccentBar.Width > 1.25 {
		t.Errorf("cell draws an edge strip: %+v", cell.AccentBar)
	}
}
