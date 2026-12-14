package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func expandVisual(t *testing.T, name string, doc string) (string, error) {
	t.Helper()
	p, ok := Default().Get(name)
	if !ok {
		t.Fatalf("%s not registered", name)
	}
	values := p.NewValues()
	if err := json.Unmarshal([]byte(doc), values); err != nil {
		t.Fatal(err)
	}
	grid, err := p.Expand(ExpandContext{}, values, nil, nil)
	if err != nil {
		return "", err
	}
	raw, _ := json.Marshal(grid)
	return string(raw), nil
}

// A decision tree writes its branch label on the connector, names an outcome
// without a prefix and shows a status as a word; three levels with six leaves
// draw rather than failing with a finding that names no node
// (go-slide-creator-56kt4).
func TestDecisionTreeDrawsSixLeavesWithoutPrefixes(t *testing.T) {
	out, err := expandVisual(t, "decision-tree", `{"nodes":[
		{"id":"a","label":"Renew the contract?"},
		{"id":"b","parent":"a","edge":"Yes","label":"Is the roadmap credible?"},
		{"id":"c","parent":"a","edge":"No","label":"Is migration feasible?"},
		{"id":"b1","parent":"b","edge":"Yes","label":"Renew for three years","value":"Saves 1.2m"},
		{"id":"b2","parent":"b","edge":"No","label":"Renew for one year"},
		{"id":"b3","parent":"b","edge":"Unclear","label":"Ask for a pilot"},
		{"id":"c1","parent":"c","edge":"Yes","label":"Start the migration","status":"confirmed"},
		{"id":"c2","parent":"c","edge":"No","label":"Extend and reassess"},
		{"id":"c3","parent":"c","edge":"Unclear","label":"Commission a study"}]}`)
	if err != nil {
		t.Fatalf("six leaves must draw: %v", err)
	}
	for _, banned := range []string{"Branch:", "Hypothesis:", "Outcome:"} {
		if strings.Contains(out, banned) {
			t.Fatalf("%q prefix is back", banned)
		}
	}
	for _, want := range []string{"Saves 1.2m", `"Yes"`, "Confirmed"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %s", want)
		}
	}
}

// A tree that cannot be drawn at a readable size is refused with the node that
// did not fit.
func TestTreeRefusalNamesTheNode(t *testing.T) {
	long := "A leaf with enough words to wrap at least once in its box"
	nodes := `{"id":"r","label":"Root"}`
	for i := 0; i < 14; i++ {
		nodes += fmt.Sprintf(`,{"id":"n%d","parent":"r","label":%q}`, i, long)
	}
	_, err := expandVisual(t, "issue-tree", `{"nodes":[`+nodes+`]}`)
	var ve *ValidationError
	if !errors.As(err, &ve) || !strings.Contains(ve.Path, "nodes[") {
		t.Fatalf("want a refusal naming a node, got %v", err)
	}
}

// One body over six reports draws in one tier, a five-level chain steps down
// the slide width, and two roots are a forest (go-slide-creator-2lris).
func TestOrgChartDrawsWideTierChainAndTwoRoots(t *testing.T) {
	var kids []string
	for i := 1; i <= 8; i++ {
		kids = append(kids, fmt.Sprintf(`{"id":"r%d","parent":"cfo","name":"Regional controller %d","title":"Close and reporting"}`, i, i))
	}
	for name, doc := range map[string]string{
		"eight reports": `{"nodes":[{"id":"cfo","name":"Group CFO","title":"Policy"},` + strings.Join(kids, ",") + `]}`,
		"chain":         `{"nodes":[{"id":"a","name":"Board"},{"id":"b","parent":"a","name":"Board Risk Committee"},{"id":"c","parent":"b","name":"Executive Risk Committee"},{"id":"d","parent":"c","name":"Divisional forums"},{"id":"e","parent":"d","name":"Risk owners"}]}`,
		"two roots":     `{"nodes":[{"id":"a","name":"Board"},{"id":"b","parent":"a","name":"Executive committee"},{"id":"s","name":"Service Board","title":"Independent of the line"}]}`,
	} {
		out, err := expandVisual(t, "org-chart", doc)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(out, "…") {
			t.Fatalf("%s: a label was truncated", name)
		}
	}
	// The chain spans the frame: its last box starts far right of its first.
	p, _ := Default().Get("org-chart")
	values := p.NewValues()
	_ = json.Unmarshal([]byte(`{"nodes":[{"id":"a","name":"Board"},{"id":"b","parent":"a","name":"Committee"},{"id":"c","parent":"b","name":"Forum"},{"id":"d","parent":"c","name":"Owners"},{"id":"e","parent":"d","name":"Staff"}]}`), values)
	grid := mustExpand(t, p, ExpandContext{}, values, nil)
	minX, maxX := 1.0, 0.0
	for _, l := range grid.Rows[0].Cells[0].Layers {
		if l.Shape != nil && l.Shape.Text != nil {
			minX, maxX = min(minX, l.Frame.X), max(maxX, l.Frame.X+l.Frame.W)
		}
	}
	if maxX-minX < 0.9 {
		t.Fatalf("chain covers %.2f of the width, want the slide width", maxX-minX)
	}
}

// An org-chart that cannot fit a node says which one.
func TestOrgChartRefusalNamesTheNode(t *testing.T) {
	long := strings.Repeat("Executive Risk Committee ", 3)
	doc := `{"nodes":[{"id":"a","name":"Board"},{"id":"b","parent":"a","name":"` + long + `","title":"` + long + `"}]}`
	if _, err := expandVisual(t, "org-chart", doc); err != nil {
		var ve *ValidationError
		if !errors.As(err, &ve) || !strings.Contains(ve.Path, "nodes[") {
			t.Fatalf("refusal must name a node: %v", err)
		}
	}
	// Six levels is beyond the budget and is a validation error.
	var chain []string
	for i := 0; i < 6; i++ {
		parent := ""
		if i > 0 {
			parent = fmt.Sprintf(`,"parent":"n%d"`, i-1)
		}
		chain = append(chain, fmt.Sprintf(`{"id":"n%d","name":"L%d"%s}`, i, i, parent))
	}
	if _, err := expandVisual(t, "org-chart", `{"nodes":[`+strings.Join(chain, ",")+`]}`); err == nil {
		t.Fatal("six levels must be refused")
	}
}

// A checklist item needs no state: without one the row prints no status text
// (go-slide-creator-1n5yx).
func TestChecklistStateIsOptional(t *testing.T) {
	out, err := expandVisual(t, "checklist", `{"items":[{"label":"Laptop ready"},{"label":"Pass issued"},{"label":"Training booked"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, banned := range []string{" — open", " — done", " — blocked"} {
		if strings.Contains(out, banned) {
			t.Fatalf("a stateless item prints %q", banned)
		}
	}
	out, err = expandVisual(t, "checklist", `{"items":[{"label":"Laptop ready","state":"done"},{"label":"Pass issued"},{"label":"Training booked"}]}`)
	// The state word is a status column beside the label, not a trailing dash
	// (go-slide-creator-m273o).
	if err != nil || !strings.Contains(out, "done") || strings.Contains(out, "Laptop ready — done") {
		t.Fatalf("a stated item keeps its word in a column of its own: %v", err)
	}
}
