package generator

import "testing"

// Under a body panel the canvas the takeaway accent and native diagrams resolve
// against is the panel colour, on a dark busy layout as on a light one.
func TestSlideCanvasIsThePanelColour(t *testing.T) {
	ctx := scrimTestContext(true, scrimTestSpread)
	ctx.profile.Layouts[0].BackgroundHex = "#101820"
	if hex, ok := ctx.slideCanvasHex(1, "slideLayout5"); !ok || hex != "#101820" {
		t.Errorf("dark busy layout: canvas = %q ok=%v, want the panel colour #101820", hex, ok)
	}
	plain := scrimTestContext(false, nil)
	if _, ok := plain.scrimCanvasHex(1); ok {
		t.Error("a plain layout has no panel, so no panel canvas")
	}
}
