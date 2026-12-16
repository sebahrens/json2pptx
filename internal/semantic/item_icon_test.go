package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Per-item icons on process, pillars and kpi_snapshot (go-slide-creator-46x5y).

func iconed(n int, key string, icon any, extra map[string]any) []any {
	out := make([]any, n)
	for i := range out {
		item := map[string]any{key: string(rune('A' + i)), "icon": icon}
		for k, v := range extra {
			item[k] = v
		}
		out[i] = item
	}
	return out
}

func TestItemIconsDrawnAsIconRow(t *testing.T) {
	cases := []struct {
		name string
		kind SlideKind
		body map[string]any
	}{
		{"process", KindProcess, map[string]any{"title": "How it runs", "steps": iconed(3, "label", "rocket", nil)}},
		{"pillars", KindPillars, map[string]any{"title": "Pillars", "pillars": iconed(3, "title", "filled:star", map[string]any{"body": []any{"One."}})}},
		{"kpi", KindKPISnapshot, map[string]any{"title": "Figures", "kpis": iconed(3, "label", "rocket", map[string]any{"value": "42"})}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input, _ := compileOne(t, c.kind, c.body)
			s := input.Slides[0]
			if s.ShapeGrid == nil || len(s.ShapeGrid.Rows) != 2 || len(s.ShapeGrid.Rows[0].Cells) != 3 {
				t.Fatalf("want a 3-column icon row, got pattern=%v grid=%+v", s.Pattern, s.ShapeGrid)
			}
			for i, cell := range s.ShapeGrid.Rows[0].Cells {
				if cell.Shape == nil || cell.Shape.Icon == nil || cell.Shape.Icon.Name == "" || cell.Image != nil {
					t.Errorf("column %d is not an icon cell: %+v", i, cell)
				}
			}
		})
	}
}

func TestItemImageWinsOverIcon(t *testing.T) {
	steps := iconed(3, "label", "rocket", map[string]any{"image": "a.png"})
	input, _ := compileOne(t, KindProcess, map[string]any{"title": "How", "steps": steps})
	for i, cell := range input.Slides[0].ShapeGrid.Rows[0].Cells {
		if cell.Image == nil || cell.Shape != nil {
			t.Errorf("column %d: image must win over icon: %+v", i, cell)
		}
	}
}

func TestItemIconUnknownNameHasDidYouMean(t *testing.T) {
	spec := &DeckSpec{Meta: DeckMeta{Title: "D"}, Slides: []SlideSpec{{Kind: KindPillars, Body: map[string]any{
		"title": "P", "pillars": iconed(3, "title", "rockett", nil)}}}}
	var found *diagnostics.Diagnostic
	for _, d := range Validate(spec, StrictnessWarn) {
		if d.Code == diagnostics.CodeIconBundledNameUnknown {
			d := d
			found = &d
			break
		}
	}
	if found == nil || found.Severity != diagnostics.SeverityError || found.Fix == nil || found.Fix.Params["did_you_mean"] != "rocket" {
		t.Fatalf("want an ICON_BUNDLED_NAME_UNKNOWN error with did_you_mean rocket, got %+v", found)
	}
	if found.Path != "slides[0].pillars[2].icon" && found.Path != "slides[0].pillars[0].icon" {
		t.Errorf("unexpected path %q", found.Path)
	}
}

func TestItemIconKeepsLayoutWithoutIconSlotFromBinding(t *testing.T) {
	input, result := compileOne(t, KindPillars, map[string]any{"title": "P", "pillars": iconed(3, "title", "rocket", nil)})
	if BindKindLayouts(result, input, iconLayout("pillar_", "title", 3)) != 0 || input.Slides[0].ShapeGrid == nil {
		t.Errorf("icons were dropped by a layout with no icon slot: %v", contentSlots(&input.Slides[0]))
	}
}
