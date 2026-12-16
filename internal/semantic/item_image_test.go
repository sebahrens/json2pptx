package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// Per-item pictures on process, pillars and kpi_snapshot
// (go-slide-creator-gusih): a layout with picture slots takes them, else a row
// of pictures over captions is drawn.

func pictured(n int, key string, extra map[string]any) []any {
	out := make([]any, n)
	for i := range out {
		item := map[string]any{key: string(rune('A' + i)), "image": string(rune('a'+i)) + ".png"}
		for k, v := range extra {
			item[k] = v
		}
		out[i] = item
	}
	return out
}

func iconLayout(prefix, text string, n int) slides.KindLayouts {
	slots := map[string]int{"title": 0}
	for i := 1; i <= n; i++ {
		slots[prefix+string(rune('0'+i))+"."+text] = 0
		slots[prefix+string(rune('0'+i))+".image"] = 0
		slots[prefix+string(rune('0'+i))+".value"] = 0
	}
	return nil2catalog(prefix, slots)
}

func nil2catalog(prefix string, slots map[string]int) slides.KindLayouts {
	kind := map[string]string{"step_": "process", "pillar_": "pillars", "kpi_": "kpi_snapshot"}[prefix]
	return slides.KindLayouts{kind: {{LayoutID: "icons", Slots: slots}}}
}

func TestItemImagesDrawnAsPictureRow(t *testing.T) {
	cases := []struct {
		name string
		kind SlideKind
		body map[string]any
	}{
		{"process", KindProcess, map[string]any{"title": "How it runs", "steps": pictured(3, "label", map[string]any{"description": "Does a thing."})}},
		{"pillars", KindPillars, map[string]any{"title": "Pillars", "pillars": pictured(3, "title", map[string]any{"body": []any{"One."}})}},
		{"kpi", KindKPISnapshot, map[string]any{"title": "Figures", "kpis": pictured(3, "label", map[string]any{"value": "42"})}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input, _ := compileOne(t, c.kind, c.body)
			s := input.Slides[0]
			if s.ShapeGrid == nil || s.Pattern != nil || len(s.ShapeGrid.Rows) != 2 || len(s.ShapeGrid.Rows[0].Cells) != 3 {
				t.Fatalf("want a 3-column picture row, got pattern=%v grid=%+v", s.Pattern, s.ShapeGrid)
			}
			for i, cell := range s.ShapeGrid.Rows[0].Cells {
				if cell.Image == nil || cell.Image.Path == "" {
					t.Errorf("column %d has no picture: %+v", i, cell)
				}
			}
		})
	}
}

func TestItemsWithoutImagesKeepPatterns(t *testing.T) {
	input, _ := compileOne(t, KindProcess, map[string]any{"title": "Flow", "steps": []any{"Plan", "Build", "Ship"}})
	if input.Slides[0].ShapeGrid != nil {
		t.Errorf("a process with no pictures must keep its pattern: %+v", input.Slides[0].ShapeGrid)
	}
	// A branching process stays a flow diagram: pictures are not drawn on it.
	steps := pictured(3, "label", map[string]any{"type": "decision"})
	input, _ = compileOne(t, KindProcess, map[string]any{"title": "Flow", "steps": steps})
	if input.Slides[0].ShapeGrid != nil {
		t.Errorf("a branching process drew a picture row")
	}
}

func TestItemImagesBindToPictureSlots(t *testing.T) {
	cases := []struct {
		name   string
		kind   SlideKind
		body   map[string]any
		prefix string
		text   string
	}{
		{"process", KindProcess, map[string]any{"title": "How", "steps": pictured(3, "label", nil)}, "step_", "label"},
		{"pillars", KindPillars, map[string]any{"title": "P", "pillars": pictured(3, "title", nil)}, "pillar_", "title"},
		{"kpi", KindKPISnapshot, map[string]any{"title": "K", "kpis": pictured(3, "label", map[string]any{"value": "7"})}, "kpi_", "label"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			input, result := compileOne(t, c.kind, c.body)
			if BindKindLayouts(result, input, iconLayout(c.prefix, c.text, 3)) != 1 {
				t.Fatalf("did not bind: %+v", result.Diagnostics)
			}
			got := contentSlots(&input.Slides[0])
			for i, want := range []string{"image:a.png", "image:b.png", "image:c.png"} {
				if slot := c.prefix + string(rune('1'+i)) + ".image"; got[slot] != want {
					t.Errorf("%s = %q, want %q (slots %v)", slot, got[slot], want, got)
				}
			}
			if input.Slides[0].ShapeGrid != nil {
				t.Error("a bound slide still draws the picture row")
			}
		})
	}
}

// A layout with no picture slot cannot take a slide that carries pictures: it
// keeps the drawn row rather than dropping them.
func TestItemImagesNeverDroppedByPictureLessLayout(t *testing.T) {
	input, result := compileOne(t, KindProcess, map[string]any{"title": "How", "steps": pictured(3, "label", nil)})
	cat := nil2catalog("step_", map[string]int{"title": 0, "step_1.label": 0, "step_2.label": 0, "step_3.label": 0})
	if BindKindLayouts(result, input, cat) != 0 || input.Slides[0].ShapeGrid == nil {
		t.Errorf("pictures were dropped by a layout with no picture slot: %v", contentSlots(&input.Slides[0]))
	}
}

// Slides with no pictures still bind to an icon layout; its picture frames stay
// the layout's own art.
func TestPicturelessItemsStillBindToIconLayout(t *testing.T) {
	input, result := compileOne(t, KindPillars, map[string]any{"title": "P", "pillars": []any{
		map[string]any{"title": "A"}, map[string]any{"title": "B"}, map[string]any{"title": "C"}}})
	if BindKindLayouts(result, input, iconLayout("pillar_", "title", 3)) != 1 {
		t.Fatalf("a pictureless pillars slide did not bind: %+v", result.Diagnostics)
	}
}

// An icon-row layout with one picture frame per step takes the steps' own
// pictures, left to right, into its picture placeholders.
func TestProcessImagesFillIconRowPictureFrames(t *testing.T) {
	a := gridFixture()
	steps := []any{}
	for i, name := range []string{"Request", "Approve", "Hire", "Onboard"} {
		steps = append(steps, map[string]any{"label": name, "image": string(rune('a'+i)) + ".png"})
	}
	input, result := compileOne(t, KindProcess, map[string]any{"title": "Four stages", "layout": "Icon Row", "steps": steps})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("process not on the icon row: %q; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
	got := contentSlots(&input.Slides[0])
	for i, want := range []string{"image:a.png", "image:b.png", "image:c.png", "image:d.png"} {
		if slot := "pic" + string(rune('1'+i)); got[slot] != want {
			t.Errorf("%s = %q, want %q (slots %v)", slot, got[slot], want, got)
		}
	}
}
