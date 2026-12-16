package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// An image_case slide that names a layout with two picture placeholders is
// told the truth: the layout has two pictures and the slide one. It is not told
// that the layout "holds a picture placeholder the drawn slide would cover",
// which is the drawn-slide reason and false for a slot-bound kind
// (go-slide-creator-i2z5m).
func TestNamedLayoutMissReasonOfSlotBoundKindIsNotTheDrawnOne(t *testing.T) {
	a := implicitFixture()
	pic := func(id string, idx int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderImage}
	}
	a.Layouts = append(a.Layouts, implicitLayout1("slideLayout20", "Two Pictures", pic("p1", 3), pic("p2", 4),
		types.PlaceholderInfo{ID: "body", Index: 1, Type: types.PlaceholderBody, MaxChars: 900}))
	input, result := compileOne(t, KindImageCase, map[string]any{
		"title": "Ambition at scale", "body": "The programme grew from 12 to 40 sites.", "layout": "Two Pictures",
		"image": map[string]any{"path": "x.png", "alt": "A photo"},
	})
	result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: "slides[0].layout", Severity: diagnostics.SeverityWarning,
	})
	DropAcceptedLayoutAdvisories(result, input, a)
	var msg string
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticPatternNotAvailable) {
			msg = d.Message
		}
	}
	if !strings.Contains(msg, "2 picture placeholders") || strings.Contains(msg, "would cover") {
		t.Errorf("reason is not the slot-bound one: %q", msg)
	}
}
