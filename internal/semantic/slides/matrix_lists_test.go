package slides

import (
	"strings"
	"testing"
)

// A quadrant holds a list (go-slide-creator-v2vu8): items, bullets, list or a
// body written as a list reach the pattern as items; long axis titles and end
// labels that wrap between words stay on the matrix.
func TestMatrixQuadrantListsAndLongAxisLabels(t *testing.T) {
	body := matrixBody(map[string]any{
		"x_axis": "Delivery effort for the finance team",
		"x_low":  "Under two weeks",
		"y_high": "Material saving",
		"quadrants": []any{
			map[string]any{"header": "Quick wins", "items": []any{"Bank feed matching", "Accrual templates"}},
			map[string]any{"header": "Major projects", "bullets": []any{"Consolidation", "Single chart of accounts"}, "highlight": true},
			map[string]any{"header": "Hard slog", "list": []any{"Legacy ERP decommission"}},
			map[string]any{"header": "Fill-ins", "body": []any{"Report polish", "Dashboard refresh"}},
		},
	})
	if over := MatrixOverBudget(body); over != "" {
		t.Fatalf("list quadrants and long axis labels rejected: %s", over)
	}
	values, ok := matrixPatternValues(body)
	if !ok {
		t.Fatal("payload did not reach the pattern")
	}
	if got := strings.Join(values.TopLeft.Items, "|"); got != "Bank feed matching|Accrual templates" {
		t.Errorf("top left items = %q", got)
	}
	if len(values.TopRight.Items) != 2 || !values.TopRight.Highlight {
		t.Errorf("bullets / highlight not read: %+v", values.TopRight)
	}
	if len(values.BottomRight.Items) != 1 || len(values.BottomLeft.Items) != 2 || values.BottomLeft.Body != "" {
		t.Errorf("list / body-as-list not read: %+v / %+v", values.BottomRight, values.BottomLeft)
	}
}

func TestMatrixListBudgets(t *testing.T) {
	seven := []any{"a", "b", "c", "d", "e", "f", "g"}
	over := matrixBody(map[string]any{"quadrants": []any{
		map[string]any{"header": "A", "items": seven}, quadrant("B", ""), quadrant("C", ""), quadrant("D", ""),
	}})
	if reason := MatrixOverBudget(over); !strings.Contains(reason, "list has 7 items") {
		t.Errorf("seven items: got %q", reason)
	}
	long := matrixBody(map[string]any{"quadrants": []any{
		map[string]any{"header": "A", "items": []any{strings.Repeat("a ", 41)}}, quadrant("B", ""), quadrant("C", ""), quadrant("D", ""),
	}})
	if reason := MatrixOverBudget(long); !strings.Contains(reason, "an item of 82") && !strings.Contains(reason, "an item of 81") {
		t.Errorf("long item: got %q", reason)
	}
}
