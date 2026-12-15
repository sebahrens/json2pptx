package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// greyDk2Ctx is a theme whose dk2 is a mid blue-grey (passes AA, not AAA, on a
// pale tint) beside a black dk1.
func greyDk2Ctx() ExpandContext {
	ctx := themeCtx()
	ctx.Theme = types.ThemeInfo{Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#44546A"}, {Name: "lt2", RGB: "#E7E6E6"},
		{Name: "accent1", RGB: "#4472C4"}, {Name: "accent2", RGB: "#ED7D31"},
	}}
	return ctx
}

// A status board's legend names the ratings and trend arrows the board draws,
// not every one it could.
func TestStatusBoardLegendNamesOnlyUsedEntries(t *testing.T) {
	v := map[string]any{"rows": []any{
		map[string]any{"workstream": "A", "statuses": []any{"green"}},
		map[string]any{"workstream": "B", "statuses": []any{"red"}},
	}}
	got := statusBoardLegend(v, false)
	if strings.Contains(got, "Amber") || strings.Contains(got, "Improving") || strings.Contains(got, "Grey") {
		t.Errorf("legend lists entries the board does not use: %q", got)
	}
	if !strings.Contains(got, "Red: off track") || !strings.Contains(got, "Green: on track") {
		t.Errorf("legend lost a used rating: %q", got)
	}
	if withTrend := statusBoardLegend(v, true); !strings.Contains(withTrend, "Improving") {
		t.Errorf("a board with a trend column names the arrows: %q", withTrend)
	}
}

// The highlighted column of a comparison is the strongest: dk1 ink, bold, never
// the weaker dk2 the unhighlighted column outranks.
func TestComparisonHighlightColumnIsStrongest(t *testing.T) {
	ctx := greyDk2Ctx()
	if got := strongestReadableInk(ctx, inactiveTintTone("accent1"), "dk1"); got != "dk1" {
		t.Fatalf("emphasis ink on a pale accent tint = %q, want dk1", got)
	}
	p, _ := Default().Get("comparison-2col")
	values := p.NewValues()
	doc := `{"header_left":"Plan","header_right":"Fallback","rows":[{"left":"Keeps momentum","right":"Certainty"}]}`
	if err := json.Unmarshal([]byte(doc), values); err != nil {
		t.Fatal(err)
	}
	grid := mustExpand(t, p, ctx, values, &Comparison2colOverrides{HighlightColumn: "left"})
	all := string(mustMarshal(t, grid))
	at := strings.Index(all, "Keeps momentum")
	body := all[at : at+160]
	if !strings.Contains(body, `"dk1"`) || !strings.Contains(body, `"bold":true`) {
		t.Errorf("highlighted cell text = %s, want dk1 and bold", body)
	}
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// Text on a pale tint takes dk1 when dk2 is a mid grey that misses AAA.
func TestTonalInkPrefersDk1OverGreyDk2OnPaleTint(t *testing.T) {
	ctx := greyDk2Ctx()
	if got := tonalInk(ctx, tonalContent(ctx, "accent1")); got != "dk1" {
		t.Errorf("tonalInk on the accent1 swatch with a grey dk2 = %q, want dk1", got)
	}
	// A dark dk2 that already clears AAA stays (icons and text share it).
	if got := tonalInk(themeCtx(), tonalContent(themeCtx(), "accent1")); got != "dk2" {
		t.Errorf("tonalInk with a dark dk2 = %q, want dk2", got)
	}
}

// A ring with no highlight draws its segments in the theme accent, with light
// badges: a pale tint of a dark accent read as a colour the template lacks.
func TestCycleRingSegmentsAreThemeAccentSolid(t *testing.T) {
	p, _ := Default().Get("cycle-ring")
	values := p.NewValues()
	if err := json.Unmarshal([]byte(`{"phases":[{"label":"Identify"},{"label":"Assess"},{"label":"Respond"},{"label":"Monitor"}]}`), values); err != nil {
		t.Fatal(err)
	}
	grid := mustExpand(t, p, greyDk2Ctx(), values, nil)
	raw := string(mustMarshal(t, grid))
	if strings.Contains(raw, `"lumMod":20000`) {
		t.Errorf("a plain ring must not use an accent tint: %s", raw)
	}
	if !strings.Contains(raw, `"segment-1"`) || !strings.Contains(raw, `"color":"accent1"`) {
		t.Errorf("segments are not the solid accent: %s", raw)
	}
}
