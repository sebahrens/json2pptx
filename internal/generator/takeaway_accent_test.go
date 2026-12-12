package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// The engine-drawn takeaway bar takes the template's primary fill, the accent
// the patterns' own takeaway bars take, so a deck draws one bar colour
// (go-slide-creator-saxwr).
func TestTakeawayBarFollowsStyleAccent(t *testing.T) {
	bounds := pptx.RectEmu{X: 838200, Y: 5700000, CX: 10515600, CY: 360000}
	got := generateTakeawayShapesInBounds("Headline answer", 10, bounds, takeawayStyle{Accent: "accent2"})
	if !strings.Contains(got, `schemeClr val="accent2"`) {
		t.Errorf("bar is not accent2:\n%s", got)
	}
	if def := generateTakeawayShapesInBounds("Headline answer", 10, bounds, takeawayStyle{}); !strings.Contains(def, `schemeClr val="accent1"`) {
		t.Errorf("default bar is not accent1")
	}
}
