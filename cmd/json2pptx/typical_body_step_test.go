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
//
// Since Waves 19 to 21 (go-slide-creator-7fn58 092d58f13, W19AUTOFIT) type grows
// before spacing: a typical payload of at most four or five items climbs to the
// 20 to 28pt steps instead of stopping at the 18pt body step, so the pyramid
// tiers read at 24pt, the next-steps rows at 20pt, the numbered labels at 24pt
// over 18pt text and the pillars at 28pt over 20pt. The floor and the hierarchy
// are asserted below: nothing under 12pt, and wherever a heading sits over body
// text it is at least 1.25x the body (five pillars: 20pt over 16pt).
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
		name: "pyramid", pattern: "pyramid", largestPt: 24, smallestPt: 24,
		values: `{"tiers":["Better decisions faster","Shared metrics and models","One governed data platform","Clean sources owned at the edge"]}`,
	},
	{
		// The 14pt smallest is the owner and date columns and the column header
		// row (Action / Owner / Date): a closing list with room steps up from
		// the 12pt floor to 18pt actions over 14pt meta (go-slide-creator-8n3ai).
		name: "next-steps", pattern: "next-steps", largestPt: 20, smallestPt: 14,
		values: `{"actions":[{"action":"Appoint the programme lead and sponsor","owner":"CFO","date":"15 Jan"},{"action":"Confirm the funding envelope for year one","owner":"Board","date":"1 Feb"},{"action":"Launch the first delivery wave","owner":"COO","date":"1 Mar"},{"action":"Agree the reporting rhythm with the board","owner":"CEO","date":"15 Mar"},{"action":"Review progress at the first checkpoint","owner":"CFO","date":"1 Apr"}],"decisions":["Approve the year-one budget"]}`,
	},
	{
		name: "numbered-step-strip", pattern: "numbered-step-strip", largestPt: 24, smallestPt: 18,
		values: `{"style":"stacked-box","steps":[{"label":"Intake","body":"Request logged and triaged."},{"label":"Assess","body":"Risk and value scored."},{"label":"Approve","body":"Committee decision made."},{"label":"Deliver","body":"Tracked to benefit."},{"label":"Review","body":"Benefit confirmed after launch."}]}`,
	},
	{
		// A pillars slide of three to five short pillars draws stylish-panels.
		name: "pillars", pattern: "stylish-panels", largestPt: 28, smallestPt: 20,
		values: `[{"title":"People","body":["Hire a lead","Train the teams"]},{"title":"Process","body":["Standardise intake","Automate checks"]},{"title":"Data","body":["One golden source","Clear ownership"]},{"title":"Controls","body":["Test quarterly","Report to the board"]}]`,
	},
	{
		// Five pillars with one short bullet each: the 20pt heading over 16pt
		// bullets, the ladder's mid step that settles with slack
		// (go-slide-creator-umknm, v0q2z). 20/16 holds the 1.25x hierarchy.
		name: "pillars of five", pattern: "stylish-panels", largestPt: 20, smallestPt: 16,
		values: `[{"title":"One process, one owner","body":["One global owner per process"]},{"title":"Partner close, process remote","body":["Partnering stays with the business"]},{"title":"Standardise before automating","body":["No automating four variants"]},{"title":"Decide once, at the lowest level","body":["Decisions where the trade-off is seen"]},{"title":"Controls built in","body":["Controls designed into processes"]}]`,
	},
	{
		// Three rows: the 28pt column headers over 18pt rows were dropped for
		// the lead heading, so the largest and smallest are both 18pt.
		name: "comparison", pattern: "comparison-2col", largestPt: 18, smallestPt: 18,
		values: `{"headers":["Today","Target model"],"rows":[{"left":"Unit accountants report up a unit line","right":"Most accountants move to global services"},{"left":"Controllers produce the numbers","right":"Controllers become business partners"},{"left":"Each unit runs its own way of working","right":"New roles: process owner, service lead, data steward"}]}`,
	},
	{
		// Four tiers with a line each: the lead label over 14pt lines.
		name: "architecture", pattern: "arch-stack", largestPt: 18, smallestPt: 14,
		values: `{"tiers":[{"label":"Business partnering","description":"In the units: partners own performance dialogue and investment advice."},{"label":"Centres of expertise","description":"At group: tax, treasury, technical accounting and planning."},{"label":"Global finance services","description":"Shared: transaction processing, period-end close, master data."},{"label":"Common foundation","description":"One chart of accounts, one ERP template, one data model."}]}`,
	},
	{
		// Five lanes: the steps read at the lead step, the actors at the subhead.
		name: "swimlane", pattern: "swimlane", largestPt: 18, smallestPt: 14,
		values: `{"lanes":[{"actor":"Hiring manager","steps":["Request","","","Select","","Onboard"]},{"actor":"Recruiter","steps":["","","Attract","","Offer",""]},{"actor":"HR business partner","steps":["","","","","",""]},{"actor":"Finance","steps":["","Approve","","","",""]},{"actor":"Candidate","steps":["","","","","",""]}]}`,
	},
}

// typicalBodyStepOverrides are the cells where a template's content area is
// wide or tall enough for a larger step than the table above, or too short
// for it (measured, on the blank-title layout a pattern slide compiles onto):
// atlas-multimaster's 857pt body (its corner piece now sits below the body
// frame) sets the tiers and the lanes a step up; studio-rail's 427pt-tall body sets the tiers and lanes a step up, but
// its 758pt-wide body (drawn content starts right of the title rail since
// RAILFIT 975a2429e / 2df6eecf8) holds the strip at the body step; harbor-artwork's 320pt body is short, so five lanes of six steps
// fall to the pattern's documented 12/11pt dense step and the strip and tiers
// to the body step. Bold lane labels are measured bold since 0c25512e7, so
// atlas's five lanes set at the 14pt actor step; the five pillars read the same 20/16 on every
// shipped template since the 182c5133a ladder; local-only
// p-style sets the architecture tiers a step up.
var typicalBodyStepOverrides = map[string]map[string][2]float64{
	"atlas-multimaster": {"architecture": {24, 18}, "swimlane": {18, 14}},
	"p-style":           {"architecture": {24, 18}},
	"studio-rail":       {"numbered-step-strip": {18, 14}, "architecture": {24, 18}, "swimlane": {18, 18}},
	"harbor-artwork":    {"numbered-step-strip": {18, 14}, "architecture": {14, 14}, "swimlane": {12, 11}},
}

// The body of a typical (not dense) slide reaches the template's body step
// instead of stopping at 12-14pt under a 40pt title: each pattern's own
// ladder tries the larger step with the air giving way first, and the grid's
// growth ceiling is the type-scale step at or below the template's body size
// (tokens.GrowBodyCeilingPt: a 20pt body ceilings at the 18pt step, the
// ladder has no 20pt step).
func TestTypicalPayloadBodyReachesTheTemplateBodyStep(t *testing.T) {
	templates := []string{"midnight-blue", "atlas-multimaster", "warm-coral", "studio-rail", "harbor-artwork", "p-style"}
	if testing.Short() {
		templates = templates[:5] // the five shipped templates, not the local p-style
	}
	for _, tpl := range templates {
		if _, err := os.Stat(filepath.Join("..", "..", "templates", tpl+".pptx")); err != nil {
			t.Logf("template %s not present; skipped", tpl)
			continue
		}
		a := loadTemplateAnalysis(t, tpl)
		for _, ex := range typicalBodySteps {
			slide := titledPatternSlide(ex.pattern, json.RawMessage(ex.values))
			// A pattern-drawn DeckSpec slide compiles onto blank-title, not
			// content: a designer template's One Content carries a narrower
			// rail title and is never the pattern's home.
			slide.LayoutID = "blank-title"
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
			wantLargest, wantSmallest := ex.largestPt, ex.smallestPt
			if o, ok := typicalBodyStepOverrides[tpl][ex.name]; ok {
				wantLargest, wantSmallest = o[0], o[1]
			}
			if largest != wantLargest || smallest != wantSmallest {
				t.Errorf("%s on %s: type is %v / %vpt, want %v / %vpt", ex.name, tpl, largest, smallest, wantLargest, wantSmallest)
			}
		}
	}
}
