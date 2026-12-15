package fitfindings

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// go-slide-creator-1goi6: an open column's slot counts as ink only down to its
// text, and the text block includes the space after each paragraph.
func TestSlotToTextStopsAtTheText(t *testing.T) {
	slot := pptx.RectEmu{X: 0, Y: 1000, CX: 500, CY: 4000}
	block := pptx.RectEmu{X: 0, Y: 1100, CX: 400, CY: 1500}
	got := slotToText(slot, block)
	if got.Y != slot.Y || got.CY != 1600 {
		t.Errorf("slot clipped to %+v, want the slot top to the text bottom (CY 1600)", got)
	}
	if got := slotToText(slot, pptx.RectEmu{}); got != slot {
		t.Errorf("a cell without text keeps its slot, got %+v", got)
	}
	tall := pptx.RectEmu{X: 0, Y: 1000, CX: 400, CY: 9000}
	if got := slotToText(slot, tall); got != slot {
		t.Errorf("text taller than the slot keeps the slot, got %+v", got)
	}
}

func TestTextBlockCountsSpaceAfter(t *testing.T) {
	m := NewGeomMeasurer(nil)
	plain := ParseGeomText(json.RawMessage(`{"paragraphs":[{"content":"One","size":14},{"content":"Two","size":14}]}`))
	spaced := ParseGeomText(json.RawMessage(`{"paragraphs":[{"content":"One","size":14,"space_after":10},{"content":"Two","size":14,"space_after":10}]}`))
	_, hPlain := m.TextBlockPt(plain, 300)
	_, hSpaced := m.TextBlockPt(spaced, 300)
	if d := hSpaced - hPlain; d < 9.9 || d > 10.1 {
		t.Errorf("space_after added %.1fpt, want 10pt between the two paragraphs and none after the last", d)
	}
}
