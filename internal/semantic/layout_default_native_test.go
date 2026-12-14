package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// The default canvas is a layout whose rendered page is plain and light: a
// layout named "(White)" that sits on navy is not one, a plain "Text on white"
// is (go-slide-creator-qoirm).
func TestDefaultNativeCanvasReadsTheGroundNotTheName(t *testing.T) {
	a := contentFixture()
	a.SlideWidth, a.SlideHeight = 960*emu, 540*emu
	a.Layouts[0].Name = "Custom Slide (White)" // slideLayout2 is on #0A1F5C
	got := defaultNativeCanvas(a)
	if got == nil || got.ID != "slideLayout3" {
		t.Fatalf("default canvas = %+v, want slideLayout3 (the page on white)", got)
	}
	// Nothing plain and light: no native canvas, the synthesized one stays.
	only := contentFixture()
	only.SlideWidth, only.SlideHeight = 960*emu, 540*emu
	only.Layouts = only.Layouts[:1]
	if got := defaultNativeCanvas(only); got != nil {
		t.Errorf("default canvas on a navy-only template = %s, want none", got.ID)
	}
	// A layout whose page cannot be read (a picture, a gradient) is no plain one.
	unknown := contentFixture()
	unknown.SlideWidth, unknown.SlideHeight = 960*emu, 540*emu
	unknown.Layouts = unknown.Layouts[1:2]
	unknown.Layouts[0].BackgroundHex, unknown.Layouts[0].BackgroundUnknown = "", true
	if got := defaultNativeCanvas(unknown); got != nil {
		t.Errorf("default canvas on an unreadable page = %s, want none", got.ID)
	}
}

// Body slides on another ground move to the same-named layout on the deck's
// ground; a slide that names its layout, and a layout with no twin, stay.
func TestUnifyDeckGround(t *testing.T) {
	a := contentFixture()
	a.SlideWidth, a.SlideHeight = 960*emu, 540*emu
	beige := a.Layouts[1]
	beige.ID, beige.BackgroundHex = "slideLayout9", "#DDD9C3"
	a.Layouts = append(a.Layouts, beige)
	in := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{
		{LayoutID: "slideLayout3"}, {LayoutID: "slideLayout3"}, {LayoutID: "slideLayout9"}, {LayoutID: "slideLayout9"},
	}}
	res := &CompileResult{IR: &DeckIR{Slides: []SlideIR{{}, {}, {}, {Body: map[string]any{"layout": "Text on white"}}}}}
	if n := UnifyDeckGround(res, in, a); n != 1 {
		t.Fatalf("moved = %d, want 1 (the unnamed beige slide; the named one keeps it)", n)
	}
	for i, want := range []string{"slideLayout3", "slideLayout3", "slideLayout3", "slideLayout9"} {
		if got := in.Slides[i].LayoutID; got != want {
			t.Errorf("slide %d layout = %s, want %s", i+1, got, want)
		}
	}
	// meta.layout_map: [] opts out.
	in2 := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{{LayoutID: "slideLayout3"}, {LayoutID: "slideLayout9"}}}
	res2 := &CompileResult{IR: &DeckIR{Slides: []SlideIR{{}, {}}, LayoutMap: []LayoutMapEntry{}}}
	if n := UnifyDeckGround(res2, in2, a); n != 0 {
		t.Errorf("moved = %d with an empty layout_map, want 0", n)
	}
}
