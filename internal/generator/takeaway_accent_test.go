package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// The takeaway under the content draws no accent bar, whatever accent the
// template's style names (go-slide-creator-cpqzp).
func TestTakeawayDrawsNoAccentBar(t *testing.T) {
	bounds := pptx.RectEmu{X: 838200, Y: 5700000, CX: 10515600, CY: 360000}
	got := generateTakeawayShapesInBounds("Headline answer", 10, bounds, takeawayStyle{Accent: "accent2"})
	if strings.Contains(got, "accent") || strings.Count(got, "<p:sp>") != 1 {
		t.Errorf("want one text shape with no accent bar:\n%s", got)
	}
}
