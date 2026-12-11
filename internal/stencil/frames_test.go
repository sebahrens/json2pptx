package stencil

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/stencil/stenciltest"
)

func TestSlotFramesDroppedItemsAndText(t *testing.T) {
	p := loadFixture(t, stenciltest.ProcessStencil())
	s, _ := p.Get("process-4")
	values := map[string]any{"steps": []any{
		map[string]any{"heading": "Plan", "body": "Scope"},
		map[string]any{"heading": "Build", "body": "Iterate"},
	}}
	frames := s.SlotFrames(values)
	if len(frames) != 4 {
		t.Fatalf("frames = %d, want 4 (two items kept)", len(frames))
	}
	f := frames[0]
	if f.Path != "steps[0].heading" || f.Text != "Plan" || f.Sample != "Step 1 heading" {
		t.Errorf("frame 0 = %+v", f)
	}
	// 1800000 x 900000 EMU box, default insets, 14pt bold, scheme fill.
	if f.WidthPt < 126 || f.WidthPt > 128 || f.HeightPt < 63 || f.HeightPt > 65 {
		t.Errorf("text area = %.1f x %.1f pt", f.WidthPt, f.HeightPt)
	}
	if f.SizePt != 14 || !f.Bold || !f.TextColorKnown || f.TextColor.Ref != "bg1" {
		t.Errorf("text style = %+v", f)
	}
	if f.Fill.Kind != PaintSolid || f.Fill.Color.Ref != "accent1" || f.Backdrop != f.Fill {
		t.Errorf("fill = %+v backdrop = %+v", f.Fill, f.Backdrop)
	}
	if all := s.SlotFrames(nil); len(all) != 8 || all[7].Text != all[7].Sample {
		t.Errorf("nil values must list every slot with its sample text, got %d", len(all))
	}
}

func TestSlotFrameBackdropFromShapeBehind(t *testing.T) {
	panel := stenciltest.Text(2, "Panel", "", `<a:solidFill><a:schemeClr val="dk2"/></a:solidFill>`)
	// A transparent slot (no fill) drawn after the panel with the same box.
	slot := stenciltest.Text(2, "slot:label", "Label", `<a:noFill/>`)
	p := loadFixture(t, stenciltest.Slide{Name: "x", Notes: "stencil: x", Shapes: panel + slot})
	s, _ := p.Get("x")
	frames := s.SlotFrames(nil)
	if len(frames) != 1 {
		t.Fatalf("frames = %d", len(frames))
	}
	f := frames[0]
	if f.Fill.Kind != PaintTransparent || f.Backdrop.Kind != PaintSolid || f.Backdrop.Color.Ref != "dk2" || f.BackdropName != "Panel" {
		t.Errorf("backdrop = %+v from %q (fill %+v)", f.Backdrop, f.BackdropName, f.Fill)
	}
}
