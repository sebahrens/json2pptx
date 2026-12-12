package semantic

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// A governance escalation chain (board, committee, executive committee,
// forums, owners) is five narrow levels; it draws as an org chart instead of
// degrading to bullets (go-slide-creator-zat0y).
func TestOrgDrawsGovernanceChainFiveLevelsDeep(t *testing.T) {
	nodes := []any{
		map[string]any{"id": "board", "name": "Board"},
		map[string]any{"id": "brc", "name": "Board Risk Committee", "parent": "board"},
		map[string]any{"id": "erc", "name": "Executive Risk Committee", "parent": "brc"},
		map[string]any{"id": "f1", "name": "Credit forum", "parent": "erc"},
		map[string]any{"id": "f2", "name": "Market forum", "parent": "erc"},
		map[string]any{"id": "o1", "name": "Credit risk owners", "parent": "f1"},
		map[string]any{"id": "o2", "name": "Market risk owners", "parent": "f2"},
	}
	spec := orgSpec(map[string]any{"title": "Risk escalates through five layers", "nodes": nodes})
	if plan := Normalize(spec); plan.Slides[0].Visual.Layout != "blank-title" {
		t.Fatalf("layout = %q, want the drawn blank-title", plan.Slides[0].Visual.Layout)
	}
	input, result, err := Compile(spec, CompileOptions{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if hasCode(result.Diagnostics, diagnostics.CodeSemanticPatternDegraded) {
		t.Fatalf("degraded: %+v", result.Diagnostics)
	}
	cell := input.Slides[0].ShapeGrid.Rows[0].Cells[0]
	if cell.Diagram == nil || cell.Diagram.Type != "org_chart" {
		t.Fatalf("no org_chart diagram: %+v", cell)
	}
	// Six levels is beyond the drawn budget and still degrades with every name kept.
	chain := []any{map[string]any{"id": "n0", "name": "Board"}}
	for i := 1; i < 6; i++ {
		chain = append(chain, map[string]any{"id": fmt.Sprintf("n%d", i), "name": fmt.Sprintf("Level %d", i), "parent": fmt.Sprintf("n%d", i-1)})
	}
	_, result, _ = Compile(orgSpec(map[string]any{"nodes": chain}), CompileOptions{})
	if !hasCode(result.Diagnostics, diagnostics.CodeSemanticPatternDegraded) {
		t.Fatalf("six levels must degrade: %+v", result.Diagnostics)
	}
}
