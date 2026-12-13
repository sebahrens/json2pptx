package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-tx6zq: a replacement the theme carries is named by its
// scheme slot, so applying the fix does not write a raw hex that the
// constrained design mode refuses.
func TestDetectContrastPreflight_FixNamesSchemeColour(t *testing.T) {
	theme := []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#1B2A4A"}, {Name: "lt2", RGB: "#E8ECF1"},
	}
	findings := DetectContrastPreflight([]ContrastPreflightPair{{
		Path:       "/slides/5/shape_grid/rows/0/cells/0/shape/text",
		Foreground: "lt1", Background: "lt2", Source: "shape_grid",
	}}, theme)
	if len(findings) != 1 || findings[0].Fix == nil {
		t.Fatalf("findings = %+v", findings)
	}
	params := findings[0].Fix.Params
	hex, _ := params["replacement_color"].(string)
	to, _ := params["to"].(string)
	if strings.HasPrefix(to, "#") {
		t.Errorf("to = %q (replacement %s), want a scheme colour name", to, hex)
	}
}
