package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A layout rectangle whose black fill comes from <p:style> fillRef (no solidFill
// in spPr) is a band under the placeholders above it (go-slide-creator-zpmwi).
func TestBandFillReadsStyleFillRef(t *testing.T) {
	theme := []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}}
	panel := func(spPrFill string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="5" name="Rectangle 4"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="100" y="100"/><a:ext cx="1000" cy="1000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>` + spPrFill + `</p:spPr><p:style><a:lnRef idx="2"><a:schemeClr val="dk1"><a:shade val="50000"/></a:schemeClr></a:lnRef><a:fillRef idx="1"><a:schemeClr val="dk1"/></a:fillRef></p:style><p:txBody><a:bodyPr/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`
	}
	r := bandRect{100, 100, 1000, 1000}
	tests := []struct {
		name, fill, want string
	}{
		{"style only", "", "#000000"},
		{"own fill wins", `<a:solidFill><a:srgbClr val="FF0000"/></a:solidFill>`, "#FF0000"},
		{"no fill is no band", `<a:noFill/>`, ""},
		{"outline fill is not the area fill", `<a:ln><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></a:ln>`, "#000000"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := bandFill(panel(tt.fill), r, 500, 500, theme, "#FFFFFF", nil)
			if !strings.EqualFold(got, tt.want) {
				t.Errorf("bandFill = %q, want %q", got, tt.want)
			}
		})
	}
	if got := bandFill(panel(""), r, 5000, 5000, theme, "#FFFFFF", nil); got != "" {
		t.Errorf("point outside the panel: bandFill = %q, want empty", got)
	}
}
