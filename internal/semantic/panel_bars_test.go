package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// panel_bars (go-slide-creator-566v3): panels over shared rows, each its own
// measure and scale, a delta pill under each.

func panelBarsBody() map[string]any {
	return map[string]any{
		"title":      "Outperformers lead",
		"categories": []any{"Outperformers", "Non-outperformers", "High income"},
		"panels": []any{
			map[string]any{"title": "Sales from new products", "unit": "% of sales", "suffix": "%", "values": []any{56, 51, 48}, "delta": "+8pp"},
			map[string]any{"title": "Investment speed", "unit": "Weeks", "values": []any{13, 11, 19}, "delta": "-6wks"},
		},
	}
}

func TestPanelBarsDrawsAlignedPanels(t *testing.T) {
	input, _ := compileOne(t, KindPanelBars, panelBarsBody())
	g := input.Slides[0].ShapeGrid
	if g == nil || input.Slides[0].Pattern != nil {
		t.Fatalf("want a shape grid, got %+v", input.Slides[0])
	}
	// Heading row, one row per category, the pill row; a label column plus a
	// column per panel.
	if len(g.Rows) != 5 {
		t.Fatalf("rows = %d, want 1 heading + 3 categories + 1 pill row", len(g.Rows))
	}
	for i, r := range g.Rows {
		if len(r.Cells) != 3 {
			t.Errorf("row %d has %d cells, want label + 2 panels", i, len(r.Cells))
		}
	}
	// Each panel scales to its own maximum: the longest bar of every panel is
	// the same length, whatever its unit.
	longest := func(col int) float64 {
		best := 0.0
		for _, r := range g.Rows[1:4] {
			for _, l := range r.Cells[col].Layers {
				if l.Shape.Fill != nil && string(l.Shape.Fill) != `"lt2"` && string(l.Shape.Fill) != `"none"` && l.Frame.W > best {
					best = l.Frame.W
				}
			}
		}
		return best
	}
	if a, b := longest(1), longest(2); a == 0 || a != b {
		t.Errorf("longest bars %v and %v: each panel must scale to its own maximum", a, b)
	}
	// The pill carries the delta.
	if pill := g.Rows[4].Cells[1]; len(pill.Layers) != 1 || !strings.Contains(string(pill.Layers[0].Shape.Text), "+8pp") {
		t.Errorf("pill = %+v", pill)
	}
}

func TestPanelBarsDegradesToBulletsKeepingValues(t *testing.T) {
	body := panelBarsBody()
	body["panels"].([]any)[1].(map[string]any)["values"] = []any{13, 11} // one short
	input, _ := compileOne(t, KindPanelBars, body)
	s := input.Slides[0]
	if s.ShapeGrid != nil {
		t.Fatalf("a panel with a missing value drew a grid")
	}
	var text strings.Builder
	for _, c := range s.Content {
		if c.TextValue != nil {
			text.WriteString(*c.TextValue)
		}
		if c.BulletsValue != nil {
			text.WriteString(strings.Join(*c.BulletsValue, " "))
		}
	}
	for _, want := range []string{"Sales from new products", "Outperformers 56%", "+8pp", "Investment speed"} {
		if !strings.Contains(text.String(), want) {
			t.Errorf("bullets lost %q: %q", want, text.String())
		}
	}
}

func TestPanelBarsValidation(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(map[string]any)
		path   string
	}{
		{"one panel", func(b map[string]any) { b["panels"] = b["panels"].([]any)[:1] }, ".panels"},
		{"six panels", func(b map[string]any) {
			p := b["panels"].([]any)
			b["panels"] = append(p, p[0], p[0], p[0], p[0])
		}, ".panels"},
		{"negative value", func(b map[string]any) {
			b["panels"].([]any)[0].(map[string]any)["values"] = []any{56, -1, 48}
		}, ".panels[0].values[1]"},
		{"value count", func(b map[string]any) {
			b["panels"].([]any)[0].(map[string]any)["values"] = []any{56, 51}
		}, ".panels[0].values"},
		{"long delta", func(b map[string]any) {
			b["panels"].([]any)[0].(map[string]any)["delta"] = "a very long delta"
		}, ".panels[0].delta"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := panelBarsBody()
			c.mutate(body)
			spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: KindPanelBars, Body: body}}}
			var found bool
			for _, d := range Validate(spec, StrictnessWarn) {
				if d.Code == string(diagnostics.CodeSemanticPatternDegraded) && strings.HasSuffix(d.Path, c.path) {
					found = true
				}
			}
			if !found {
				t.Errorf("no SEMANTIC_PATTERN_DEGRADED at %s", c.path)
			}
		})
	}
	spec := &DeckSpec{Meta: DeckMeta{Title: "Deck"}, Slides: []SlideSpec{{Kind: KindPanelBars, Body: panelBarsBody()}}}
	for _, d := range Validate(spec, StrictnessWarn) {
		if d.Severity == diagnostics.SeverityError || d.Code == string(diagnostics.CodeSemanticPatternDegraded) {
			t.Errorf("a drawable payload raised %s: %s", d.Code, d.Message)
		}
	}
}

// The delta pills take the theme's dark fill, not dk1, which is pure black on
// many themes (go-slide-creator-fi4yi).
func TestPanelBarsPillsUseThemeDarkFill(t *testing.T) {
	input, _ := compileOne(t, KindPanelBars, panelBarsBody())
	rows := input.Slides[0].ShapeGrid.Rows
	pills := 0
	for _, c := range rows[len(rows)-1].Cells {
		for _, l := range c.Layers {
			pills++
			if got := string(l.Shape.Fill); got != `"dk2"` {
				t.Errorf("pill fill = %s, want \"dk2\"", got)
			}
			if !strings.Contains(string(l.Shape.Text), `"color":"lt1"`) {
				t.Errorf("pill text is not lt1: %s", l.Shape.Text)
			}
		}
	}
	if pills != 2 {
		t.Fatalf("pills = %d, want 2", pills)
	}
}
