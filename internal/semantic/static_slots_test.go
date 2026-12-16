package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A page that fills some of the layout's own text boxes and leaves another says
// the other still shows its sample words (go-slide-creator-5va5s).
func TestLayoutPageReportsUnfilledStaticBoxes(t *testing.T) {
	a := artLayoutFixture()
	input, result := compileOne(t, KindLayoutPage, map[string]any{
		"layout": "Hub art", "slots": map[string]any{"big_word": "Welcome aboard"},
	})
	BindLayoutPages(result, input, a, nil)
	var note *diagnostics.Diagnostic
	for i := range result.Diagnostics {
		if d := &result.Diagnostics[i]; d.Code == string(diagnostics.CodeSemanticLayoutRoute) && strings.Contains(d.Message, "sample words") {
			note = d
		}
	}
	if note == nil || note.Severity != diagnostics.SeverityWarning || !strings.Contains(note.Message, "tagline") || !strings.Contains(note.Message, "Stand for it.") || strings.Contains(note.Message, "big_word") {
		t.Fatalf("want a warning naming only the unfilled tagline, got %+v", result.Diagnostics)
	}
	input, result = compileOne(t, KindLayoutPage, map[string]any{
		"layout": "Hub art", "slots": map[string]any{"big_word": "Welcome aboard", "tagline": "Built together"},
	})
	BindLayoutPages(result, input, a, nil)
	for _, d := range result.Diagnostics {
		if strings.Contains(d.Message, "sample words") {
			t.Errorf("fully filled page reported unfilled boxes: %+v", d)
		}
	}
}

// artLayoutFixture is an art layout with no placeholders: a headline-sized
// box and a tagline drawn on the layout (go-slide-creator-5va5s).
func artLayoutFixture() *types.TemplateAnalysis {
	l := types.LayoutMetadata{
		ID: "slideLayout7", Name: "Hub art",
		StaticText: []types.StaticTextBox{
			{Slot: "big_word", Name: "Big Word", ShapeID: 2, Index: 900, Role: types.StaticRoleTitle, FontSize: 8800, Text: "Thank you.", Bounds: drawnBox(500000, 1000000, 6000000, 2000000)},
			{Slot: "tagline", Name: "Tagline", ShapeID: 3, Index: 901, Role: types.StaticRoleLabel, FontSize: 1400, Text: "Stand for it.", Bounds: drawnBox(500000, 5000000, 2000000, 600000)},
		},
	}
	return &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{l}}
}

// A layout_page slot can name a static text box of the layout: the slot is
// kept and addressed to the box's placeholder index on the output layout.
func TestLayoutPageSlotFillsAStaticTextBox(t *testing.T) {
	a := artLayoutFixture()
	input, result := compileOne(t, KindLayoutPage, map[string]any{
		"layout": "Hub art", "slots": map[string]any{"big_word": "Welcome aboard", "tagline": "Built together"},
	})
	if BindLayoutPages(result, input, a, nil) != 1 {
		t.Fatalf("not placed: %+v", result.Diagnostics)
	}
	for _, d := range result.Diagnostics {
		if d.Severity == "error" {
			t.Errorf("static slot refused: %+v", d)
		}
	}
	if got := contentText(&input.Slides[0], "idx:900"); got != "Welcome aboard" {
		t.Errorf("big_word = %q, want the text addressed to idx:900", got)
	}
	if got := contentText(&input.Slides[0], "idx:901"); got != "Built together" {
		t.Errorf("tagline = %q, want the text addressed to idx:901", got)
	}
}

// A slot that is none of the layout's boxes names the static ones too.
func TestLayoutPageUnknownSlotListsStaticBoxes(t *testing.T) {
	a := artLayoutFixture()
	input, result := compileOne(t, KindLayoutPage, map[string]any{
		"layout": "Hub art", "slots": map[string]any{"big_wrd": "x"},
	})
	BindLayoutPages(result, input, a, nil)
	var msg string
	for _, d := range result.Diagnostics {
		msg += d.Message
	}
	if !strings.Contains(msg, "big_word") || !strings.Contains(msg, "did you mean") {
		t.Errorf("finding = %q, want the static boxes listed", msg)
	}
}
