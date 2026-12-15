package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// On a teal fill that fails white text, a template whose dk2 is literal black
// and whose dk1 is a navy brand ink is fixed to the navy, not to black
// (go-slide-creator-m92x9).
func TestContrastFixPrefersBrandInkOverLiteralBlackDk2(t *testing.T) {
	theme := []types.ThemeColor{
		{Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#000000"}, {Name: "dk1", RGB: "#011451"},
	}
	c := pickThemeTextColor(svggen.MustParseColor("#4DBBC6"), theme, svggen.WCAGAANormal)
	if c.Scheme != "dk1" || c.Hex != "#011451" {
		t.Errorf("picked %s %s, want the navy dk1", c.Scheme, c.Hex)
	}
}

// Where dk1 is black too, dk2 keeps its place ahead of it.
func TestContrastFixKeepsDk2WhenDk1IsBlack(t *testing.T) {
	theme := []types.ThemeColor{
		{Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#1F2A44"}, {Name: "dk1", RGB: "#000000"},
	}
	c := pickThemeTextColor(svggen.MustParseColor("#4DBBC6"), theme, svggen.WCAGAANormal)
	if c.Scheme != "dk2" {
		t.Errorf("picked %s, want dk2", c.Scheme)
	}
}
