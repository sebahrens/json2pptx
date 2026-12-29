package generator

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

func openRect(x, y, cx, cy int64, fill, line, text string) string {
	body := ""
	if text != "" {
		body = fmt.Sprintf(`<p:txBody><a:bodyPr/><a:p><a:r><a:rPr sz="2400"><a:solidFill><a:schemeClr val="%s"/></a:solidFill></a:rPr><a:t>t</a:t></a:r></a:p></p:txBody>`, text)
	}
	f := `<a:noFill/>`
	if fill != "" {
		f = `<a:solidFill><a:srgbClr val="` + fill + `"/></a:solidFill>`
	}
	return fmt.Sprintf(`<p:sp><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>%s%s</p:spPr>%s</p:sp>`, x, y, cx, cy, f, line, body)
}

// A picture ground is mottled: black reads better than white on its lighter
// patches. One slide still takes one ink (go-slide-creator-cvt6e).
func TestInkOpenGroundMottled(t *testing.T) {
	const w, h = 1_000_000, 1_000_000
	colors := []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "accent1", RGB: "#1F3A93"}}
	ground := template.NewGround([]byte(`<p:sldLayout><p:cSld><p:spTree>`+
		openRect(0, 0, w/2, h, "1C3438", "", "")+openRect(w/2, 0, w/2, h, "6E9CA2", "", "")+
		`</p:spTree></p:cSld></p:sldLayout>`), []byte(`<p:sldMaster/>`), "", "", nil, colors, w, h)
	dkLine := `<a:ln><a:solidFill><a:schemeClr val="dk1"/></a:solidFill></a:ln>`
	slide := []byte(openRect(0, 0, 400_000, 100_000, "", "", "dk1") +
		openRect(600_000, 0, 300_000, 100_000, "", "", "dk1") + // black would read here
		openRect(0, 200_000, 400_000, 100_000, "", "", "accent1") +
		openRect(0, 400_000, 400_000, 100_000, "EEEEEE", "", "dk1") + // a card keeps its ink
		openRect(0, 600_000, 10_000, 100_000, "000000", "", "") +
		openRect(0, 800_000, 400_000, 100_000, "", dkLine, "lt1"))

	for _, templateSlot := range []string{"lt1", "dk1"} {
		out, swaps, ink := inkOpenGround(slide, ground, colors, nil, templateSlot, func(string) (bandRect, bool) { return bandRect{}, false })
		if ink == nil || ink.Hex() != "#FFFFFF" || len(swaps) == 0 {
			t.Fatalf("template %s: ink = %v, swaps = %d; want white", templateSlot, ink, len(swaps))
		}
		got := openShapeRE.FindAllString(string(out), -1)
		for _, i := range []int{0, 1, 2, 5} {
			if strings.Contains(got[i], `val="dk1"`) || strings.Contains(got[i], `val="accent1"`) {
				t.Errorf("template %s: shape %d kept a dark ink: %s", templateSlot, i, got[i])
			}
		}
		if !strings.Contains(got[3], `<a:schemeClr val="dk1"/>`) {
			t.Errorf("template %s: text on its own card was repainted: %s", templateSlot, got[3])
		}
	}
}
