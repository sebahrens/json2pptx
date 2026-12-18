package semantic

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

func orgSpec(body map[string]any) *DeckSpec {
	return &DeckSpec{Meta: DeckMeta{Title: "Governance"}, Slides: []SlideSpec{{Kind: KindOrg, Body: body}}}
}

func orgNodes() []any {
	return []any{
		map[string]any{"id": "steer", "name": "Steering group", "title": "Decision owner"},
		map[string]any{"id": "platform", "name": "Platform lead", "title": "Architecture", "parent": "steer"},
		map[string]any{"id": "data", "name": "Data lead", "title": "Migration", "parent": "steer"},
		map[string]any{"id": "risk", "name": "Risk lead", "title": "Controls", "parent": "steer"},
	}
}

func TestOrgCompilesNativeOrgChartPattern(t *testing.T) {
	body := map[string]any{"title": "Programme governance", "takeaway": "One group owns decisions.", "nodes": orgNodes()}
	plan := Normalize(orgSpec(body))
	if plan.Slides[0].Visual.Layout != "blank-title" || plan.Slides[0].Visual.Pattern != "org-chart" {
		t.Fatalf("plan = %+v", plan.Slides[0].Visual)
	}
	input, result, err := Compile(orgSpec(body), CompileOptions{})
	if err != nil {
		t.Fatalf("compile: %v; %+v", err, result.Diagnostics)
	}
	slide := input.Slides[0]
	// The chart is drawn by the org-chart pattern in native shapes on
	// blank-title, so its title matches every other content kind.
	if slide.SlideType != "content" || slide.LayoutID != "blank-title" || slide.Pattern == nil || slide.Pattern.Name != "org-chart" {
		t.Fatalf("slide = %+v", slide)
	}
	var values struct {
		Nodes []map[string]any `json:"nodes"`
	}
	if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil || len(values.Nodes) != 4 || values.Nodes[0]["name"] != "Steering group" {
		t.Fatalf("values = %s (%v)", slide.Pattern.Values, err)
	}
}

// Several roots are a drawable org: a body with no stated reporting line stands
// beside the tree rather than being invented a parent (go-slide-creator-2lris).
func TestOrgAcceptsSeveralRootsAndSixReports(t *testing.T) {
	nodes := orgNodes()
	for _, id := range []string{"legal", "finance", "ops"} {
		nodes = append(nodes, map[string]any{"id": id, "name": strings.ToUpper(id), "parent": "steer"})
	}
	nodes = append(nodes, map[string]any{"id": "board", "name": "Service Board", "title": "Independent of the line"})
	body := map[string]any{"title": "Two bodies govern the service", "nodes": nodes}
	input, result, err := Compile(orgSpec(body), CompileOptions{})
	if err != nil || hasCode(result.Diagnostics, diagnostics.CodeSemanticPatternDegraded) {
		t.Fatalf("compile: %v; %+v", err, result.Diagnostics)
	}
	if input.Slides[0].Pattern == nil || input.Slides[0].Pattern.Name != "org-chart" {
		t.Fatalf("not drawn: %+v", input.Slides[0])
	}
}

// A board over a design authority over eight workstreams is drawn when each
// label fits its box, and degrades to a list naming the limit when the labels
// are too long for eight boxes side by side (go-slide-creator-wkvly).
func TestOrgEightReportsDrawnWithinLabelBudget(t *testing.T) {
	build := func(label string) map[string]any {
		nodes := []any{
			map[string]any{"id": "board", "name": "Programme Board"},
			map[string]any{"id": "da", "name": "Design Authority", "parent": "board"},
		}
		for i := 0; i < 8; i++ {
			nodes = append(nodes, map[string]any{"id": fmt.Sprintf("w%d", i), "name": label, "title": label, "parent": "da"})
		}
		return map[string]any{"title": "Board directs eight workstreams", "nodes": nodes}
	}
	if _, problem, _ := slides.OrgIssue(build(strings.Repeat("a", 40))); problem != "" {
		t.Fatalf("40-char labels over 8 boxes should fit: %s", problem)
	}
	_, problem, hard := slides.OrgIssue(build(strings.Repeat("a", 41)))
	if hard || !strings.Contains(problem, "40 characters") || !strings.Contains(problem, "8 boxes") {
		t.Fatalf("problem = %q hard=%v", problem, hard)
	}
	// Five boxes keep the full 80.
	body := build(strings.Repeat("a", 80))
	body["nodes"] = body["nodes"].([]any)[:7]
	if _, problem, _ := slides.OrgIssue(body); problem != "" {
		t.Fatalf("5 boxes at 80 chars: %s", problem)
	}
}

func TestOrgOverBudgetFallsBackWithoutLosingNames(t *testing.T) {
	nodes := orgNodes()
	for i := 0; i < 13; i++ {
		nodes = append(nodes, map[string]any{"id": fmt.Sprintf("n%d", i), "name": fmt.Sprintf("Body %d", i), "parent": "platform"})
	}
	body := map[string]any{"nodes": nodes, "takeaway": "Seventeen bodies share the governance."}
	plan := Normalize(orgSpec(body))
	if plan.Slides[0].Visual.Layout != "content" {
		t.Fatalf("fallback layout = %q", plan.Slides[0].Visual.Layout)
	}
	input, result, err := Compile(orgSpec(body), CompileOptions{})
	if err != nil {
		t.Fatalf("compile: %v", err)
	}
	if input.Slides[0].SlideType != "content" {
		t.Fatalf("fallback slide type = %q", input.Slides[0].SlideType)
	}
	var bullets []string
	for _, c := range input.Slides[0].Content {
		if c.BulletsValue != nil {
			bullets = *c.BulletsValue
		}
	}
	if len(bullets) != len(nodes) {
		t.Fatalf("fallback retained %d of %d nodes", len(bullets), len(nodes))
	}
	if !strings.HasPrefix(bullets[1], "↳ ") {
		t.Fatalf("fallback lost hierarchy: %q", bullets[1])
	}
	if !hasCode(result.Diagnostics, diagnostics.CodeSemanticPatternDegraded) {
		t.Fatalf("missing degradation: %+v", result.Diagnostics)
	}
}

func TestOrgMalformedTreeHasSemanticPath(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func([]any)
		path string
	}{
		{"missing parent", func(v []any) { v[1].(map[string]any)["parent"] = "unknown" }, "slides[0].nodes[1].parent"},
		{"duplicate id", func(v []any) { v[1].(map[string]any)["id"] = "steer" }, "slides[0].nodes[1].id"},
		{"wrong name type", func(v []any) { v[1].(map[string]any)["name"] = 42 }, "slides[0].nodes[1].name"},
		{"disconnected cycle", func(v []any) { v[1].(map[string]any)["parent"] = "data"; v[2].(map[string]any)["parent"] = "platform" }, "slides[0].nodes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			nodes := orgNodes()
			tc.edit(nodes)
			input, result, err := Compile(orgSpec(map[string]any{"nodes": nodes}), CompileOptions{})
			if err == nil || input != nil {
				t.Fatalf("malformed tree compiled: %+v", input)
			}
			found := false
			for _, d := range result.Diagnostics {
				if d.Path == tc.path && d.Severity == diagnostics.SeverityError {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing path %s: %+v", tc.path, result.Diagnostics)
			}
		})
	}
}

func TestOrgDiscoverySchema(t *testing.T) {
	ex := KindExample(KindOrg)
	if ex == nil || ex["kind"] != "org" {
		t.Fatalf("example = %+v", ex)
	}
	variant := KindItemSchema(KindOrg)
	if variant["additionalProperties"] != false {
		t.Fatal("open org schema")
	}
	props := variant["properties"].(map[string]any)
	item := props["nodes"].(map[string]any)["items"].(map[string]any)
	if item["additionalProperties"] != false {
		t.Fatal("open node schema")
	}
}

func TestOrgExplicitContentLayout(t *testing.T) {
	body := map[string]any{"nodes": orgNodes(), "layout": "content", "takeaway": "One group owns decisions."}
	plan := Normalize(orgSpec(body))
	if plan.Slides[0].Visual.Layout != "content" {
		t.Fatalf("plan layout = %q", plan.Slides[0].Visual.Layout)
	}
	input, result, err := Compile(orgSpec(body), CompileOptions{})
	if err != nil {
		t.Fatalf("compile: %v; %+v", err, result.Diagnostics)
	}
	if input.Slides[0].SlideType != "content" {
		t.Fatalf("compiled type = %q", input.Slides[0].SlideType)
	}
}

// A second parentless node with no reports floats beside the tree joined to
// nothing; it is reported at its parent field, while a second root with its own
// reports is a second tree and is not (go-slide-creator-jy4s9).
func TestOrgReportsALoneSecondRoot(t *testing.T) {
	lone := append(orgNodes(), map[string]any{"id": "board", "name": "Service Board"})
	var found bool
	for _, d := range Validate(orgSpec(map[string]any{"title": "T", "nodes": lone}), StrictnessWarn) {
		if d.Path == "slides[0].nodes[4].parent" && strings.Contains(d.Message, "Service Board") {
			found = true
		}
	}
	if !found {
		t.Fatalf("a lone second root should be reported at nodes[4].parent")
	}
	tree := append(orgNodes(),
		map[string]any{"id": "board", "name": "Service Board"},
		map[string]any{"id": "member", "name": "Member", "parent": "board"})
	for _, d := range Validate(orgSpec(map[string]any{"title": "T", "nodes": tree}), StrictnessWarn) {
		if strings.Contains(d.Path, ".parent") {
			t.Fatalf("a second root with reports is a second tree, got %+v", d)
		}
	}
}
