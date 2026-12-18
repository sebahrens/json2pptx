package patterns

import (
	"strings"
	"testing"
)

func treeNodes(nodes ...map[string]any) map[string]any {
	items := make([]any, len(nodes))
	for i, n := range nodes {
		items[i] = n
	}
	return map[string]any{"nodes": items}
}

// The parent error names the rule the node breaks (go-slide-creator-vdjlx):
// a parent listed later, a parent the list lacks (the other half of a split
// tree), or a node that is its own parent.
func TestTreeParentErrorNamesTheViolatedConstraint(t *testing.T) {
	depth := 4
	root := map[string]any{"id": "a", "label": "Root"}
	cases := []struct {
		name  string
		nodes []map[string]any
		want  string
	}{
		{"later", []map[string]any{root, {"id": "c", "parent": "b", "label": "C"}, {"id": "b", "parent": "a", "label": "B"}}, "listed after it"},
		{"missing", []map[string]any{root, {"id": "b", "parent": "a", "label": "B"}, {"id": "c", "parent": "zz", "label": "C"}}, "not among this slide's nodes"},
		{"self", []map[string]any{root, {"id": "b", "parent": "b", "label": "B"}, {"id": "c", "parent": "a", "label": "C"}}, "names itself as its parent"},
	}
	for _, tc := range cases {
		err := consultingTreeLevels(treeNodes(tc.nodes...), depth)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error %v, want it to contain %q", tc.name, err, tc.want)
		}
	}
	ok := treeNodes(root, map[string]any{"id": "b", "parent": "a", "label": "B"}, map[string]any{"id": "c", "parent": "a", "label": "C"})
	if err := consultingTreeLevels(ok, depth); err != nil {
		t.Errorf("a valid tree was refused: %v", err)
	}
	if err := consultingTreeLevels(ok, 1); err == nil {
		t.Error("a tree deeper than the level cap was accepted")
	}
}
