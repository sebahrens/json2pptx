package patterns

import "testing"

func TestRACIPatternAllowsGapsButNotTwoAccountable(t *testing.T) {
	p, _ := Default().Get("raci-matrix")
	rows := func(scores ...[]any) []any {
		var out []any
		for i, s := range scores {
			out = append(out, map[string]any{"activity": string(rune('a' + i)), "scores": s})
		}
		return out
	}
	ok := map[string]any{"roles": []any{"X", "Y", "Z"}, "activities": rows(
		[]any{"A", "R", "C"}, []any{"I", "R/A", ""}, []any{"I", "R", "C"})}
	grid := mustExpand(t, p, ExpandContext{}, &ok, nil)
	if grid == nil {
		t.Fatal("no grid")
	}
	bad := map[string]any{"roles": []any{"X", "Y", "Z"}, "activities": rows(
		[]any{"A", "R/A", "C"}, []any{"A", "R", "C"}, []any{"A", "R", "C"})}
	if _, err := p.Expand(ExpandContext{}, &bad, nil, nil); err == nil {
		t.Fatal("two accountable cells in one row must be refused")
	}
}
