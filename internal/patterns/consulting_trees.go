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
		{name: "issue-tree", useWhen: "Prefer this for decomposing a problem into hypotheses; use decision-tree instead when branches represent choices and outcomes.", category: "structural", keywords: []string{"issue tree", "mece", "hypothesis tree"}, rationale: "Bounded parent-child issues with hypothesis status", description: "A left-rooted 2–4 level issue tree with explicit parent IDs, one or more roots and leaf hypothesis status", valuesSchema: schema, example: example, check: func(v map[string]any) error { _, err := consultingTreeLevels(v, 4); return err }, draw: drawConsultingTree},
		{name: "decision-tree", useWhen: "Prefer this for conditional choices with labeled branches and outcomes; use issue-tree instead for causal hypotheses.", category: "structural", keywords: []string{"decision tree", "decision branches"}, rationale: "Labeled branches and explicit decision outcomes", description: "A left-rooted 2–4 level decision tree with one or more roots, branch labels written on the connectors and optional outcome values", valuesSchema: schema, example: example, check: func(v map[string]any) error { _, err := consultingTreeLevels(v, 4); return err }, draw: drawConsultingTree},
	}
}
func consultingTreeLevels(v map[string]any, maxDepth int) ([]int, error) {
	nodes := visualItems(v, "nodes")
	levels := make([]int, len(nodes))
	seen := map[string]int{}
	roots := 0
	deepest := 0
	for i, raw := range nodes {
		n := visualObj(raw)
		id := visualStr(n, "id")
		if _, exists := seen[id]; exists {
			return nil, fmt.Errorf("duplicate tree node id %q", id)
		}
		parent := visualStr(n, "parent")
		if parent == "" {
			roots++
		} else {
			p, ok := seen[parent]
			if !ok {
				return nil, fmt.Errorf("node %q must reference an earlier parent (cycles and missing parents are invalid)", id)
			}
			levels[i] = levels[p] + 1
		}
		seen[id] = i
		deepest = max(deepest, levels[i]+1)
	}
	if roots < 1 || deepest < 2 || deepest > maxDepth {
		return nil, fmt.Errorf("tree requires at least one root and 2–%d levels", maxDepth)
	}
	return levels, nil
}
