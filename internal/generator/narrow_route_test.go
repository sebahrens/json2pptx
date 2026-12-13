package generator

import "testing"

// TestRouteNarrowBlocks covers go-slide-creator-kyo6b: a portable body id whose
// box is a decorative chip is routed to the box that holds its text, swapping
// with a block whose own text fits the chip; a text no box holds is a warning
// that blocks ready (action shrink_or_split), not an info note.
func TestRouteNarrowBlocks(t *testing.T) {
	const ins = 91440
	chip := NarrowSlot{ID: "body", WidthEMU: 355188, LIns: ins, RIns: ins, Font: "Arial"}
	wide := NarrowSlot{ID: "body_2", WidthEMU: 10000000, LIns: ins, RIns: ins, Font: "Arial"}
	presenter := NarrowBlock{PlaceholderID: "body", Words: []string{"Jane", "Doe", "|", "Programme", "lead"}}
	digit := NarrowBlock{PlaceholderID: "body_2", Words: []string{"7"}}

	got := RouteNarrowBlocks([]NarrowSlot{chip, wide}, []NarrowBlock{presenter, digit}, 24)
	if got[0].PlaceholderID != "body_2" || got[1].PlaceholderID != "body" || got[0].Drop != nil || got[1].Drop != nil {
		t.Fatalf("swap: got %+v", got)
	}
	free := NarrowSlot{ID: "body_3", WidthEMU: 8000000, LIns: ins, RIns: ins, Font: "Arial"}
	got = RouteNarrowBlocks([]NarrowSlot{chip, free}, []NarrowBlock{presenter}, 24)
	if got[0].PlaceholderID != "body_3" || !got[0].Rerouted || got[0].Drop != nil {
		t.Fatalf("free slot: got %+v", got)
	}
	got = RouteNarrowBlocks([]NarrowSlot{chip}, []NarrowBlock{presenter}, 24)
	if got[0].Drop == nil || got[0].PlaceholderID != "body" {
		t.Fatalf("nothing holds the text: got %+v", got)
	}
	f := NarrowDropFinding("/slides/0/content/0", "content block 1 (text)", "L", *got[0].Drop)
	if f.Code != "CONTENT_DROPPED" || f.Action != "shrink_or_split" || f.Severity() != "warning" {
		t.Errorf("drop finding = %s %s %s, want a warning CONTENT_DROPPED", f.Code, f.Action, f.Severity())
	}
	// A block with a non-portable id is never moved.
	named := NarrowBlock{PlaceholderID: "Text Placeholder 4", Words: presenter.Words}
	chip2 := NarrowSlot{ID: "Text Placeholder 4", WidthEMU: 355188, LIns: ins, RIns: ins, Font: "Arial"}
	if got = RouteNarrowBlocks([]NarrowSlot{chip2, wide}, []NarrowBlock{named}, 24); got[0].Rerouted {
		t.Errorf("a named placeholder was rerouted: %+v", got[0])
	}
}
