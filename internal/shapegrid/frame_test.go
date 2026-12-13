package shapegrid

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func TestFrameScaleForDerivation(t *testing.T) {
	const in = 914400
	cases := []struct {
		name     string
		w, h     float64 // inches
		body     float64
		lo, hi   float64
		wantOne  bool
		wantBody bool
	}{
		{"standard", 13.333, 7.5, 20, 1, 1, true, false},
		{"business-template 14.7in", 14.7, 8.27, 32, 1, 1, true, false},
		{"20in export, body 14", 20, 11.25, 14, 1.49, 1.51, false, false},
		{"20in export, body 28", 20, 11.25, 28, 1.5, 1.9, false, true},
		{"no body falls back to height/540", 26.67, 15, 0, 1.99, 2.01, false, false},
		{"small canvas shrinks", 6.3, 3.5, 0, 0.45, 0.5, false, false},
		{"poster portrait", 23.38, 33.11, 60, 3.2, 4.6, false, true},
	}
	for _, c := range cases {
		k := FrameScaleFor(int64(c.w*in), int64(c.h*in), c.body)
		if c.wantOne && k != 1 {
			t.Errorf("%s: k=%v, want exactly 1", c.name, k)
		}
		if !c.wantOne && (k < c.lo || k > c.hi) {
			t.Errorf("%s: k=%v, want in [%v,%v]", c.name, k, c.lo, c.hi)
		}
	}
	// Idempotent for the unknown slide.
	if FrameScaleFor(0, 0, 20) != 1 {
		t.Error("unknown slide must be 1")
	}
}

func TestFrameScaleIsOneForShippedSizes(t *testing.T) {
	// 13.33x7.5 (eight shipped templates) and 14.7x8.27 (business-template).
	// A 10x5.63in page is a smaller canvas and takes the scale (0o55f).
	for _, s := range [][2]int64{{12192000, 6858000}, {13439775, 7559675}, {9144000, 6858000}} {
		if k := FrameScaleFor(s[0], s[1], 20); k != 1 {
			t.Errorf("%v: k=%v", s, k)
		}
	}
}

func TestFrameScaleScalesTenInchWidescreen(t *testing.T) {
	if k := FrameScaleFor(9144000, 5143500, 20); k >= 1 || k < 0.7 {
		t.Errorf("10in page: k=%v, want a scale below 1", k)
	}
	// The template's own body size does not lift a smaller canvas.
	if a, b := FrameScaleFor(9144000, 5143500, 20), FrameScaleFor(9144000, 5143500, 0); a != b {
		t.Errorf("body size moved a small canvas: %v vs %v", a, b)
	}
}

func framedTestGrid(k float64) *Grid {
	text, _ := json.Marshal(map[string]any{"paragraphs": []map[string]any{{"content": "Hello", "size": 14.0}}})
	return &Grid{
		Bounds:     pptx.RectEmu{X: 0, Y: 0, CX: int64(12192000 * k), CY: int64(6858000 * k)},
		Columns:    []float64{50, 50},
		Rows:       []Row{{MinHeight: 100, Cells: []Cell{{Shape: &ShapeSpec{Geometry: "rect", Text: text, Line: json.RawMessage(`"#000000"`)}}, {Shape: &ShapeSpec{Geometry: "rect", Text: text}}}}},
		VAlign:     VAlignTop,
		FrameScale: k,
	}
}

func TestFramedResolveScalesUniformly(t *testing.T) {
	const k = 2.0
	ref, err := Resolve(framedTestGrid(1), pptx.NewShapeIDAllocator(nil))
	if err != nil {
		t.Fatal(err)
	}
	g := framedTestGrid(k)
	got, err := Resolve(g, pptx.NewShapeIDAllocator(nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Cells) != len(ref.Cells) || len(got.Cells) == 0 {
		t.Fatalf("cells %d vs %d", len(got.Cells), len(ref.Cells))
	}
	for i := range got.Cells {
		a, b := ref.Cells[i].Bounds, got.Cells[i].Bounds
		for _, p := range [][2]int64{{a.X, b.X}, {a.Y, b.Y}, {a.CX, b.CX}, {a.CY, b.CY}} {
			if math.Abs(float64(p[1])-k*float64(p[0])) > 2 {
				t.Errorf("cell %d bounds %v vs %v not scaled by %v", i, a, b, k)
			}
		}
		if got.Cells[i].FrameScale != k {
			t.Errorf("cell %d FrameScale=%v", i, got.Cells[i].FrameScale)
		}
		if s := TextFrameScale(got.Cells[i].ShapeSpec.Text); s != k {
			t.Errorf("text frame %v", s)
		}
		tb, err := ResolveTextInput(got.Cells[i].ShapeSpec.Text)
		if err != nil {
			t.Fatal(err)
		}
		rb, _ := ResolveTextInput(ref.Cells[i].ShapeSpec.Text)
		if got, want := tb.Paragraphs[0].Runs[0].FontSize, int(float64(rb.Paragraphs[0].Runs[0].FontSize)*k); got != want {
			t.Errorf("cell %d font %d, want %d", i, got, want)
		}
		if tb.Insets[0] != int64(float64(rb.Insets[0])*k) {
			t.Errorf("cell %d inset %d vs %d", i, tb.Insets[0], rb.Insets[0])
		}
	}
	var line map[string]float64
	_ = json.Unmarshal(got.Cells[0].ShapeSpec.Line, &line)
	if line["width"] != k {
		t.Errorf("line width %v, want %v", line["width"], k)
	}
}

func TestFloorFollowsFrame(t *testing.T) {
	if got := EffectiveTextSizePtAt(5, 0.5); got != 6 {
		t.Errorf("floor at 0.5 = %v, want 6", got)
	}
	if got := EffectiveTextSizePtAt(5, 1); got != MinTextSizePt {
		t.Errorf("floor at 1 = %v", got)
	}
}
