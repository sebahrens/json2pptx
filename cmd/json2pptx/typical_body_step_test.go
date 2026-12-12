package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// typicalBodyStep is a pattern with a typical payload (three to five items,
// one short line each) alone on a slide and the type it must then be read in:
// the template's body step for the text (18pt on every shipped template), the
// heading one scale step above it or the supporting line one step below, per
// the 28/18 and 18/14 ladder (go-slide-creator-jbugk).
type typicalBodyStep struct {
	name, pattern, values string
	largestPt, smallestPt float64
}

var typicalBodySteps = []typicalBodyStep{
	{
		name: "checklist", pattern: "checklist", largestPt: 18, smallestPt: 14,
		values: `{"items":[{"label":"Data owners agreed","state":"done","detail":"Signed off by each domain lead"},{"label":"Controls tested","state":"open","detail":"Two of five tests remain"},{"label":"Legal approval","state":"blocked","detail":"Awaiting regulator reply"},{"label":"Training complete","state":"open","detail":"Wave two starts in March"}]}`,
	},
	{
		name: "pyramid", pattern: "pyramid", largestPt: 18, smallestPt: 18,
		values: `{"tiers":["Better decisions faster","Shared metrics and models","One governed data platform","Clean sources owned at the edge"]}`,
	},
	{
		// The 12pt smallest is the column header row (Action / Owner / Date).
		name: "next-steps", pattern: "next-steps", largestPt: 18, smallestPt: 12,
		values: `{"actions":[{"action":"Appoint the programme lead and sponsor","owner":"CFO","date":"15 Jan"},{"action":"Confirm the funding envelope for year one","owner":"Board","date":"1 Feb"},{"action":"Launch the first delivery wave","owner":"COO","date":"1 Mar"},{"action":"Agree the reporting rhythm with the board","owner":"CEO","date":"15 Mar"},{"action":"Review progress at the first checkpoint","owner":"CFO","date":"1 Apr"}],"decisions":["Approve the year-one budget"]}`,
	},
	{
		name: "numbered-step-strip", pattern: "numbered-step-strip", largestPt: 18, smallestPt: 14,
		values: `{"style":"stacked-box","steps":[{"label":"Intake","body":"Request logged and triaged."},{"label":"Assess","body":"Risk and value scored."},{"label":"Approve","body":"Committee decision made."},{"label":"Deliver","body":"Tracked to benefit."},{"label":"Review","body":"Benefit confirmed after launch."}]}`,
	},
	{
		// A pillars slide of three to five short pillars draws stylish-panels.
		name: "pillars", pattern: "stylish-panels", largestPt: 28, smallestPt: 18,
		values: `[{"title":"People","body":["Hire a lead","Train the teams"]},{"title":"Process","body":["Standardise intake","Automate checks"]},{"title":"Data","body":["One golden source","Clear ownership"]},{"title":"Controls","body":["Test quarterly","Report to the board"]}]`,
	},
}

// The body of a typical (not dense) slide reaches the template's body step
// instead of stopping at 12-14pt under a 40pt title: each pattern's own
// ladder tries the larger step with the air giving way first, and the grid's
// growth ceiling is the type-scale step at or below the template's body size
// (tokens.GrowBodyCeilingPt: a 20pt body ceilings at the 18pt step, the
// ladder has no 20pt step).
func TestTypicalPayloadBodyReachesTheTemplateBodyStep(t *testing.T) {
	templates := []string{"midnight-blue", "forest-green", "warm-coral", "p-style"}
	if testing.Short() {
		templates = templates[:2]
	}
	for _, tpl := range templates {
		if _, err := os.Stat(filepath.Join("..", "..", "templates", tpl+".pptx")); err != nil {
			t.Logf("template %s not present; skipped", tpl)
			continue
		}
		a := loadTemplateAnalysis(t, tpl)
		for _, ex := range typicalBodySteps {
			slide := titledPatternSlide(ex.pattern, json.RawMessage(ex.values))
			// Expanded at the measured content area, as generation does.
			geom := resolveGridGeometry(slide, a.Layouts, a.SlideWidth, a.SlideHeight)
			area := resolveGridBounds(&ShapeGridInput{}, geom.OverrideBounds, geom.Zone, a.SlideWidth, a.SlideHeight)
			grid, _ := expandSlidePatternGridWithWarningsAtBounds(&slide, 0, a.SlideWidth, a.SlideHeight, &a.Theme, patterns.LayoutBounds{X: area.X, Y: area.Y, Width: area.CX, Height: area.CY}, geom.Zone)
			if grid == nil {
				t.Fatalf("%s on %s: the pattern did not expand", ex.name, tpl)
			}
			slide.ShapeGrid = grid
			res := resolveGridForStructural(grid, geom.OverrideBounds, geom.Zone, a.SlideWidth, a.SlideHeight)
			if res == nil {
				t.Fatalf("%s on %s: the grid did not resolve", ex.name, tpl)
			}
			largest, smallest := 0.0, math.Inf(1)
			for _, cell := range res.Cells {
				if cell.Kind != shapegrid.CellKindShape || cell.ShapeSpec == nil {
					continue
				}
				for _, pt := range sparseExhibitWordSizes(cell.ShapeSpec.Text) {
					largest, smallest = math.Max(largest, pt), math.Min(smallest, pt)
				}
			}
			if largest != ex.largestPt || smallest != ex.smallestPt {
				t.Errorf("%s on %s: type is %v / %vpt, want %v / %vpt", ex.name, tpl, largest, smallest, ex.largestPt, ex.smallestPt)
			}
		}
	}
}
