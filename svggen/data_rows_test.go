package svggen

import (
	"strings"
	"testing"
)

// go-slide-creator-a9jid: figures printed under the category axis.
func TestDataRowsUnderTheAxis(t *testing.T) {
	req := highlightReq([]any{"2023", "2024", "2025"}, []any{10.0, 14.0, 24.0},
		map[string]any{"sort": "none", "data_rows": []any{
			map[string]any{"label": "Margin", "values": []any{"12%", "14%", nil}},
		}}, true)
	out := string(mustRender(t, req).Content)
	for _, want := range []string{">Margin<", ">12%<", ">14%<"} {
		if !strings.Contains(out, want) {
			t.Errorf("data row text %q missing", want)
		}
	}
	req.Data["data_rows"] = []any{map[string]any{"label": "Margin", "values": []any{"1"}}}
	if _, err := Render(req); err == nil {
		t.Error("a data row with the wrong number of values must be refused")
	}
}
