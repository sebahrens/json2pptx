package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A Microsoft-style dark master: bg1 -> dk1, tx1 -> lt1.
func darkMapContext(canvas string) ExpandContext {
	return ExpandContext{
		Theme: types.ThemeInfo{
			Colors: themeOf("dk1", "#000000", "dk2", "#134770", "lt1", "#FFFFFF", "lt2", "#E8F0F8",
				"accent1", "#C8472B", "accent2", "#92D050"),
			ColorMap: map[string]string{"bg1": "dk1", "tx1": "lt1", "bg2": "dk2", "tx2": "lt2"},
		},
		CanvasHex: canvas,
	}
}

func canvasSampleGrid() *jsonschema.ShapeGridInput {
	cell := func(fill, text string) *jsonschema.GridCellInput {
		return &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{
			Geometry: "rect", Fill: json.RawMessage(fill), Text: json.RawMessage(text),
		}}
	}
	return &jsonschema.ShapeGridInput{Rows: []jsonschema.GridRowInput{{Cells: []*jsonschema.GridCellInput{
		cell(`{"color":"dk1","lumMod":4000,"lumOff":96000}`, `{"paragraphs":[{"content":"card","size":14,"color":"dk2"}]}`),
		cell(`"none"`, `{"paragraphs":[{"content":"bare","size":14,"color":"dk1"}]}`),
		cell(`{"color":"accent1","lumMod":20000,"lumOff":80000}`, `{"paragraphs":[{"content":"tint","size":14,"color":"dk2"}]}`),
		cell(`"accent1"`, `{"paragraphs":[{"content":"brand","size":14,"color":"lt1"}]}`),
		cell(`"dk1"`, ``),
	}}}}
}

func canvasJSON(g *jsonschema.ShapeGridInput) string {
	raw, _ := json.Marshal(g)
	return string(raw)
}

// Text drawn on a dark page in the page's own ink steps to a light ink, a pale
// neutral or accent tint becomes a step of the page / a deep shade of the
// accent, a full-strength brand accent is kept, a rule in dk1 turns lt1.
// Dark clrMap, gradient canvas (no measured colour): the map decides.
func TestApplyCanvasColoursOnADarkMasterWithAGradientCanvas(t *testing.T) {
	ctx := darkMapContext("")
	g := canvasSampleGrid()
	ApplyCanvasColours(ctx, g)
	cells := g.Rows[0].Cells

	for i, want := range []string{"card", "tint"} {
		tone, ok := parseFillTone(cells[[]int{0, 2}[i]].Shape.Fill)
		if !ok {
			t.Fatalf("%s: fill lost", want)
		}
		eff, _ := effectiveFillColor(ctx, tone)
		if eff.Luminance() >= 0.2 {
			t.Errorf("%s surface still pale on a dark page: %s -> %s", want, cells[[]int{0, 2}[i]].Shape.Fill, eff.Hex())
		}
	}
	// The card's dk2 ink now reads on the card; the bare dk1 text on the page.
	for _, i := range []int{0, 1, 2} {
		if !strings.Contains(string(cells[i].Shape.Text), `"color":"lt1"`) {
			t.Errorf("cell %d text not re-inked: %s", i, cells[i].Shape.Text)
		}
	}
	if string(cells[3].Shape.Fill) != `"accent1"` || !strings.Contains(string(cells[3].Shape.Text), `"color":"lt1"`) {
		t.Errorf("a brand accent card must be untouched: %s %s", cells[3].Shape.Fill, cells[3].Shape.Text)
	}
	if string(cells[4].Shape.Fill) != `"lt1"` {
		t.Errorf("a dk1 rule on a dark page should turn lt1: %s", cells[4].Shape.Fill)
	}
}

// A picture canvas is as unmeasured as a gradient; a solid canvas is measured.
func TestApplyCanvasColoursMeasuredSolidAndLightPages(t *testing.T) {
	// Measured solid near-black page on a light (identity) map.
	solid := darkMapContext("#0B0C12")
	solid.Theme.ColorMap = nil
	g := canvasSampleGrid()
	ApplyCanvasColours(solid, g)
	if !strings.Contains(string(g.Rows[0].Cells[1].Shape.Text), `"color":"lt1"`) {
		t.Errorf("bare text on a measured dark page: %s", g.Rows[0].Cells[1].Shape.Text)
	}
	var hex string
	if err := json.Unmarshal(g.Rows[0].Cells[0].Shape.Fill, &hex); err != nil || !strings.HasPrefix(hex, "#") {
		t.Errorf("a measured page gives a hex step of itself, got %s", g.Rows[0].Cells[0].Shape.Fill)
	}

	// Light pages (identity map, white canvas, a measured white canvas on a
	// dark map) are byte-identical.
	for name, ctx := range map[string]ExpandContext{
		"identity map":     {Theme: types.ThemeInfo{Colors: darkMapContext("").Theme.Colors}},
		"white canvas":     darkMapContext("#FFFFFF"),
		"mapped light bg1": {Theme: types.ThemeInfo{Colors: darkMapContext("").Theme.Colors, ColorMap: map[string]string{"bg1": "lt1", "tx1": "dk1"}}},
	} {
		g := canvasSampleGrid()
		before := canvasJSON(g)
		ApplyCanvasColours(ctx, g)
		if canvasJSON(g) != before {
			t.Errorf("%s: a light page changed:\n%s\n%s", name, before, canvasJSON(g))
		}
	}
}

// A picture (or gradient) canvas carries measured tones instead of one colour.
// The page is the lightest tone under the content, so text is proven against
// the worst case; on a dark map with a dark picture the pale card steps to the
// page and bare dk1 text turns light.
func TestApplyCanvasColoursOnAPictureCanvasUsesTheLightestTone(t *testing.T) {
	ctx := darkMapContext("")
	ctx.CanvasBands = []types.BackgroundBand{
		{Y0: 0, Y1: 0.5, Light: "#2D5175", Dark: "#294F73"},
		{Y0: 0.5, Y1: 1, Light: "#1A486D", Dark: "#124369"},
	}
	page, dark := ctx.darkCanvas()
	if !dark || page.Hex() != "#2D5175" {
		t.Fatalf("page = %s dark=%v, want the lightest tone #2D5175", page.Hex(), dark)
	}
	g := canvasSampleGrid()
	ApplyCanvasColours(ctx, g)
	if !strings.Contains(string(g.Rows[0].Cells[1].Shape.Text), `"color":"lt1"`) {
		t.Errorf("bare text over the picture: %s", g.Rows[0].Cells[1].Shape.Text)
	}
}

// A row band (a fill drawn behind a row) is a surface like any cell's.
func TestApplyCanvasColoursReplacesARowBand(t *testing.T) {
	ctx := darkMapContext("")
	g := canvasSampleGrid()
	g.Rows[0].Band = json.RawMessage(`{"color":"dk1","lumMod":4000,"lumOff":96000}`)
	ApplyCanvasColours(ctx, g)
	tone, ok := parseFillTone(g.Rows[0].Band)
	if !ok {
		t.Fatalf("band lost: %s", g.Rows[0].Band)
	}
	eff, _ := effectiveFillColor(ctx, tone)
	if eff.Luminance() >= 0.2 {
		t.Errorf("row band still pale on a dark page: %s -> %s", g.Rows[0].Band, eff.Hex())
	}
}
