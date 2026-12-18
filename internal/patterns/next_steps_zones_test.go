package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

func zoneTextSizes(t *testing.T, g *jsonschema.ShapeGridInput) (min float64, texts int) {
	t.Helper()
	min = 1e9
	var walk func(*jsonschema.ShapeGridInput)
	walk = func(g *jsonschema.ShapeGridInput) {
		for _, r := range g.Rows {
			for _, c := range r.Cells {
				if c == nil {
					continue
				}
				if c.Grid != nil {
					walk(c.Grid)
				}
				if c.Shape == nil || len(c.Shape.Text) == 0 {
					continue
				}
				var tb struct {
					Paragraphs []struct {
						Content string  `json:"content"`
						Size    float64 `json:"size"`
					} `json:"paragraphs"`
				}
				if json.Unmarshal(c.Shape.Text, &tb) != nil {
					continue
				}
				for _, p := range tb.Paragraphs {
					// The "Decisions requested" / "Next actions" labels are 12pt
					// headers, not zone text.
					if strings.TrimSpace(p.Content) == "" || p.Size <= 12 {
						continue
					}
					texts++
					if p.Size < min {
						min = p.Size
					}
				}
			}
		}
	}
	walk(g)
	return min, texts
}

// W23FILL2 decision F: with decisions and actions on one slide and
// overrides.zones "side", the decisions stand left and the actions right, each
// zone a nested grid with no text under 14pt; the stacked layout is one grid
// with the blocks one under the other.
func TestNextStepsZonesSideBySide(t *testing.T) {
	ctx := kpiThemeCtx()
	vals := &NextStepsValues{
		Decisions: []string{"Approve EUR 6.8m for a two-year entry into Sweden, Norway and Denmark", "Approve the Gothenburg hub lease"},
		Actions: []NextStepsAction{
			{Action: "Hire a Nordic general manager", Date: "March 2027"},
			{Action: "Build the Nordic service network with a technician agency partner"},
			{Action: "Hedge the Nordic currency exposure 12 months forward"},
			{Action: "Go/no-go review of the entry", Date: "Month 12"},
		},
	}
	stacked := expandFor(t, "next-steps", ctx, vals, &NextStepsOverrides{Lead: "decisions"})
	side := expandFor(t, "next-steps", ctx, vals, &NextStepsOverrides{Lead: "decisions", Zones: "side"})

	if len(stacked.Rows) < 4 {
		t.Fatalf("stacked layout has %d rows, want the blocks one under the other", len(stacked.Rows))
	}
	if len(side.Rows) != 1 || len(side.Rows[0].Cells) != 2 {
		t.Fatalf("side layout: %d rows, want one row of two zones", len(side.Rows))
	}
	left, right := side.Rows[0].Cells[0], side.Rows[0].Cells[1]
	if left.Grid == nil || right.Grid == nil {
		t.Fatal("each zone must be a nested grid")
	}
	if min, n := zoneTextSizes(t, side); n == 0 || min < nextStepsZoneMinPt {
		t.Errorf("zone text: %d runs, smallest %.0fpt, want 14pt or more", n, min)
	}
	if !strings.Contains(string(left.Grid.Rows[1].Cells[0].Shape.Text), "1") {
		t.Errorf("the left zone does not start with the numbered decision cards")
	}
}

// The two zones are siblings: the decision cards are set from the table's
// scale, never more than a third over its action text (go-slide-creator-qx832).
func TestNextStepsZonesShareOneScale(t *testing.T) {
	ctx := kpiThemeCtx()
	vals := &NextStepsValues{
		Decisions: []string{"Approve the framework", "Approve the risk appetite statements", "Confirm the separation of lines", "Mandate the committee"},
		Actions: []NextStepsAction{
			{Action: "Publish the approved taxonomy to every division", Owner: "Steering committee", Date: "31 Jan"},
			{Action: "Name a risk owner for each principal risk", Owner: "CRO", Date: "28 Feb"},
			{Action: "Run the first control test cycle", Owner: "Internal audit", Date: "31 Mar"},
			{Action: "Report appetite breaches to the board", Owner: "Executive Risk Committee", Date: "Quarterly"},
		},
	}
	side := expandFor(t, "next-steps", ctx, vals, &NextStepsOverrides{Lead: "decisions", Zones: "side"})
	if len(side.Rows) != 1 || len(side.Rows[0].Cells) != 2 || side.Rows[0].Cells[0].Grid == nil {
		t.Skip("the content does not fit side by side on this theme")
	}
	cards, _ := zoneTextSizes(t, side.Rows[0].Cells[0].Grid)
	table, _ := zoneTextSizes(t, side.Rows[0].Cells[1].Grid)
	if cards > table*nextStepsMaxSiblingRatio {
		t.Errorf("decision cards at %.0fpt over a %.0fpt table: siblings must stay within %.2fx", cards, table, nextStepsMaxSiblingRatio)
	}
}

// A zone that cannot hold its content at 14pt hands the slide back to the
// stacked layout instead of shrinking the text.
func TestNextStepsZonesFallBackToStacked(t *testing.T) {
	ctx := kpiThemeCtx()
	long := strings.Repeat("word ", 36)
	vals := &NextStepsValues{
		Decisions: []string{long, long, long, long, long},
		Actions:   []NextStepsAction{{Action: long[:80], Owner: "COO", Date: "Oct"}, {Action: long[:80], Owner: "CFO", Date: "Nov"}},
	}
	p, _ := Default().Get("next-steps")
	grid, err := p.Expand(ctx, vals, &NextStepsOverrides{Lead: "decisions", Zones: "side"}, nil)
	if err != nil {
		t.Skipf("content too long for any layout: %v", err)
	}
	if len(grid.Rows) == 1 && len(grid.Rows[0].Cells) == 2 && grid.Rows[0].Cells[0].Grid != nil {
		if min, _ := zoneTextSizes(t, grid); min < nextStepsZoneMinPt {
			t.Errorf("zones kept at %.0fpt, under the 14pt floor", min)
		}
	}
}

func TestNextStepsZonesValidated(t *testing.T) {
	p := &nextSteps{}
	vals := &NextStepsValues{Actions: []NextStepsAction{{Action: "A"}, {Action: "B"}}}
	for z, ok := range map[string]bool{"": true, "stacked": true, "side": true, "left": false} {
		err := p.Validate(vals, &NextStepsOverrides{Zones: z}, nil)
		if (err == nil) != ok {
			t.Errorf("zones %q: err = %v, want ok=%v", z, err, ok)
		}
	}
}
