package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-nru38: the numeric heatmap draws its ramp from the template
// accent (not a fixed blue), the strongest tint marks the worse end of a
// metric, a column can be normalised alone, and highlighted rows are framed.

func heatmapOrangeCtx() ExpandContext {
	return ExpandContext{LayoutBounds: LayoutBounds{Width: 11000000, Height: 4200000}, Theme: types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "#1A1A1A"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#333333"}, {Name: "lt2", RGB: "#EEEEEE"},
		{Name: "accent1", RGB: "#FD5108"},
	}}}
}

type heatmapCell struct {
	fill string
	ink  string
	text string
}

// heatmapCells returns the value cells in row-major order with their fill and
// ink, and the number of dk1 frame rules drawn.
func heatmapCells(t *testing.T, v map[string]any) ([]heatmapCell, int) {
	t.Helper()
	p, _ := Default().Get("numeric-heatmap")
	grid := mustExpand(t, p, heatmapOrangeCtx(), &v, nil)
	var fills []string
	var cells []heatmapCell
	rules := 0
	for _, layer := range grid.Rows[0].Cells[0].Layers {
		if len(layer.Shape.Text) == 0 {
			f := string(layer.Shape.Fill)
			if f == `"dk1"` {
				rules++
			} else {
				fills = append(fills, f)
			}
			continue
		}
		var text struct {
			Paragraphs []textPara `json:"paragraphs"`
		}
		if err := json.Unmarshal(layer.Shape.Text, &text); err != nil {
			t.Fatal(err)
		}
		for _, run := range text.Paragraphs {
			if run.Size == 10 && !strings.HasPrefix(run.Content, "Darker") {
				cells = append(cells, heatmapCell{ink: run.Color, text: run.Content})
			}
		}
	}
	if len(fills) != len(cells) {
		t.Fatalf("%d fills for %d values", len(fills), len(cells))
	}
	for i := range cells {
		cells[i].fill = fills[i]
	}
	return cells, rules
}

func heatmapInput(direction string) map[string]any {
	v := map[string]any{
		"row_labels": []any{"Rotterdam", "Lyon", "Milton Keynes"},
		"col_labels": []any{"Cost per line", "On-time %"},
		"values":     []any{[]any{0.94, 94.8}, []any{1.08, 90.3}, []any{1.21, 88.7}},
	}
	if direction != "" {
		v["direction"] = direction
	}
	return v
}

func TestHeatmapRampComesFromTheTemplateAccent(t *testing.T) {
	cells, _ := heatmapCells(t, heatmapInput(""))
	for _, c := range cells {
		if strings.Contains(c.fill, "#") || !strings.Contains(c.fill, "accent1") {
			t.Fatalf("cell %s is filled %s, want a tint of the accent1 scheme colour", c.text, c.fill)
		}
	}
}

func TestHeatmapInkReadsOnEveryCell(t *testing.T) {
	ctx := heatmapOrangeCtx()
	cells, _ := heatmapCells(t, heatmapInput("higher_is_worse"))
	for _, c := range cells {
		var tone fillTone
		if strings.HasPrefix(c.fill, "{") {
			if err := json.Unmarshal([]byte(c.fill), &struct {
				Color  *string `json:"color"`
				LumMod *int    `json:"lumMod"`
				LumOff *int    `json:"lumOff"`
			}{&tone.Color, &tone.LumMod, &tone.LumOff}); err != nil {
				t.Fatal(err)
			}
		} else {
			tone = fillTone{Color: "accent1"}
		}
		if !strings.HasPrefix(c.ink, "#") {
			t.Errorf("value %s: ink %q is a scheme name; the contrast pass would re-judge it against the slide background", c.text, c.ink)
		}
		ratio, ok := schemeContrastOnTone(ctx, c.ink, tone)
		if !ok || ratio < 4.5 {
			t.Errorf("value %s: ink %s reads %.2f:1 on %s", c.text, c.ink, ratio, c.fill)
		}
	}
}

func TestHeatmapDirectionDecidesWhichEndIsStrong(t *testing.T) {
	// Single column scaled alone: the top row holds the lowest value.
	worse, _ := heatmapCells(t, heatmapInput("higher_is_worse"))
	better, _ := heatmapCells(t, heatmapInput("higher_is_better"))
	// Cost column, rows Rotterdam (0.94, best) .. Milton Keynes (1.21, worst).
	if worse[4].fill != `"accent1"` {
		t.Errorf("higher_is_worse: the highest cost should be the strongest tint, got %s", worse[4].fill)
	}
	if better[0].fill != `"accent1"` {
		t.Errorf("higher_is_better: the lowest value should be the strongest tint, got %s", better[0].fill)
	}
	if worse[4].fill == better[4].fill {
		t.Error("direction changed nothing")
	}
}

func TestHeatmapColumnDirectionsMixMetricsAndScaleColumns(t *testing.T) {
	v := heatmapInput("")
	v["column_directions"] = []any{"higher_is_worse", "higher_is_better"}
	cells, _ := heatmapCells(t, v)
	// Milton Keynes is worst on both: highest cost, lowest on-time share. Both
	// are the strongest tint of their own column.
	if cells[4].fill != `"accent1"` || cells[5].fill != `"accent1"` {
		t.Errorf("worst site on both columns should be the strongest tint: %s / %s", cells[4].fill, cells[5].fill)
	}
	// Rotterdam is best on both: the palest tint of each column.
	if cells[0].fill != cells[1].fill {
		t.Errorf("best site on both columns should share the palest tint: %s / %s", cells[0].fill, cells[1].fill)
	}
}

func TestHeatmapHighlightRowsAreFramed(t *testing.T) {
	v := heatmapInput("higher_is_worse")
	_, none := heatmapCells(t, v)
	v["highlight_rows"] = []any{1.0, 2.0}
	_, framed := heatmapCells(t, v)
	if framed-none != 8 {
		t.Errorf("two highlighted rows should add 2 frames of 4 rules, got %d more rules", framed-none)
	}
}

func TestHeatmapRejectsAnUnknownDirection(t *testing.T) {
	p, _ := Default().Get("numeric-heatmap")
	v := heatmapInput("up")
	if err := p.Validate(&v, nil, nil); err == nil {
		t.Error("an unknown direction should be refused")
	}
}

// A higher_is_better grid must not claim "Darker = worse" without saying the
// dark cells are the low ones, and `decimals` keeps a source's trailing zeros
// (go-slide-creator-gjvom).
func TestHeatmapLegendFollowsDirectionAndDecimalsKeepPrecision(t *testing.T) {
	cases := map[string]string{
		heatmapHigherBetter: "Darker = lower",
		heatmapHigherWorse:  "Darker = worse",
		heatmapNeutral:      "Darker = higher",
	}
	for dir, want := range cases {
		if got := heatmapLegend([]string{dir}); got != want {
			t.Errorf("legend(%s) = %q, want %q", dir, got, want)
		}
	}
	v := map[string]any{
		"row_labels": []any{"X", "Y"}, "col_labels": []any{"A", "B"},
		"values":    []any{[]any{0.75, 0.5}, []any{0.25, 1.0}},
		"direction": heatmapHigherBetter, "decimals": 3.0,
	}
	cells, _ := heatmapCells(t, v)
	want := []string{"0.750", "0.500", "0.250", "1.000"}
	for i, c := range cells {
		if c.text != want[i] {
			t.Errorf("cell %d = %q, want %q", i, c.text, want[i])
		}
	}
}
