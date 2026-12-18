package patterns

import "fmt"

func init() {
	for _, p := range consultingTreePatterns() {
		Default().Register(p)
	}
}
func consultingTreePatterns() []*consultingPattern {
	node := visualObject(map[string]*Schema{"id": visualString(24), "parent": StringSchema(24), "label": visualString(120), "edge": StringSchema(40), "status": EnumSchema("confirmed", "rejected", "open"), "value": StringSchema(40)}, "id", "label")
	schema := visualObject(map[string]*Schema{"nodes": visualArray(node, 3, 15)}, "nodes")
	example := map[string]any{"nodes": []any{map[string]any{"id": "root", "label": "What drives the gap?"}, map[string]any{"id": "demand", "parent": "root", "label": "Demand", "edge": "Market", "status": "open"}, map[string]any{"id": "delivery", "parent": "root", "label": "Delivery", "edge": "Execution", "status": "confirmed"}}}
	return []*consultingPattern{
		{name: "issue-tree", useWhen: "Prefer this for decomposing a problem into hypotheses; use decision-tree instead when branches represent choices and outcomes.", category: "structural", keywords: []string{"issue tree", "mece", "hypothesis tree"}, rationale: "Bounded parent-child issues with hypothesis status", description: "A left-rooted 2–4 level issue tree with explicit parent IDs, one or more roots and leaf hypothesis status", valuesSchema: schema, example: example, check: func(v map[string]any) error { return consultingTreeLevels(v, 4) }, draw: drawConsultingTree},
		{name: "decision-tree", useWhen: "Prefer this for conditional choices with labeled branches and outcomes; use issue-tree instead for causal hypotheses.", category: "structural", keywords: []string{"decision tree", "decision branches"}, rationale: "Labeled branches and explicit decision outcomes", description: "A left-rooted 2–4 level decision tree with one or more roots, branch labels written on the connectors and optional outcome values", valuesSchema: schema, example: example, check: func(v map[string]any) error { return consultingTreeLevels(v, 4) }, draw: drawConsultingTree},
	}
}
func consultingTreeLevels(v map[string]any, maxDepth int) error {
	nodes := visualItems(v, "nodes")
	levels := make([]int, len(nodes))
	seen := map[string]int{}
	roots := 0
	deepest := 0
	for i, raw := range nodes {
		n := visualObj(raw)
		id := visualStr(n, "id")
		if _, exists := seen[id]; exists {
			return fmt.Errorf("duplicate tree node id %q", id)
		}
		parent := visualStr(n, "parent")
		if parent == "" {
			roots++
		} else {
			p, ok := seen[parent]
			if !ok {
				return fmt.Errorf("%s", treeParentProblem(nodes, i, id, parent))
			}
			levels[i] = levels[p] + 1
		}
		seen[id] = i
		deepest = max(deepest, levels[i]+1)
	}
	if roots < 1 || deepest < 2 || deepest > maxDepth {
		return fmt.Errorf("tree requires at least one root and 2–%d levels", maxDepth)
	}
	return nil
}

// treeParentProblem says which rule node id breaks and what to change: a
// parent the list does not hold, one listed after its child, or the node
// itself (go-slide-creator-vdjlx). The old message named only the node and
// left the cause (a missing parent, an order, a half of a split tree) to guess.
func treeParentProblem(nodes []any, i int, id, parent string) string {
	if parent == id {
		return fmt.Sprintf("node %q names itself as its parent; a root has no parent field", id)
	}
	for j := i + 1; j < len(nodes); j++ {
		if visualStr(visualObj(nodes[j]), "id") == parent {
			return fmt.Sprintf("node %q has parent %q, which is listed after it (item %d of %d); list every parent before its children", id, parent, j+1, len(nodes))
		}
	}
	return fmt.Sprintf("node %q has parent %q, which is not among this slide's nodes; add a node with id %q before it, or drop the parent field to make %q a root (a tree cut across two slides loses its parents)", id, parent, parent, id)
}
