package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// On atlas-multimaster's Ink page accent1 does not read; the replacement must
// not be its semantic negative (accent2) (go-slide-creator-ujjgn).
func TestOnCanvasAccentSkipsSemanticAccents(t *testing.T) {
	ctx := ExpandContext{
		CanvasHex: "#0E1424",
		Theme: types.ThemeInfo{Colors: []types.ThemeColor{
			{Name: "accent1", RGB: "#0B5CAD"}, {Name: "accent2", RGB: "#E4572E"}, {Name: "accent3", RGB: "#17A398"},
			{Name: "accent4", RGB: "#F2A93B"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk1", RGB: "#111111"},
		}},
		Metadata: &types.TemplateMetadata{SemanticAccents: map[string]string{"negative": "accent2", "positive": "accent4"}},
	}
	if got := ctx.onCanvasAccent("accent1"); got != "accent3" {
		t.Errorf("onCanvasAccent = %q, want accent3", got)
	}
}
