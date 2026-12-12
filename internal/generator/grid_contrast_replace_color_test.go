package generator

import (
	"encoding/xml"
	"io"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A text colour carrying <a:alpha/> must stay well-formed when a group swap
// pins it to one sRGB value: the element kind is chosen once, so the close tag
// names the element that was opened (go-slide-creator-4fbkf).
func TestReplaceTextColorKeepsElementsBalanced(t *testing.T) {
	theme := []types.ThemeColor{{Name: "accent1", RGB: "#191B0E"}}
	cases := map[string]string{
		"scheme+alpha": `<a:solidFill><a:schemeClr val="accent1"><a:alpha val="95000"/></a:schemeClr></a:solidFill>`,
		"srgb+alpha":   `<a:solidFill><a:srgbClr val="191B0E"><a:alpha val="95000"/></a:srgbClr></a:solidFill>`,
		"scheme":       `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`,
		"srgb":         `<a:solidFill><a:srgbClr val="191B0E"/></a:solidFill>`,
	}
	for name, in := range cases {
		out := replaceTextColor(in, "#191B0E", "#FFFFFF", theme)
		d := xml.NewDecoder(strings.NewReader(`<r xmlns:a="a">` + out + `</r>`))
		for {
			if _, err := d.Token(); err != nil {
				if err != io.EOF {
					t.Errorf("%s: malformed output %q: %v", name, out, err)
				}
				break
			}
		}
		if !strings.Contains(out, `<a:srgbClr val="FFFFFF"`) || strings.Contains(out, "schemeClr") {
			t.Errorf("%s: colour not pinned to srgb: %s", name, out)
		}
		if strings.Contains(name, "alpha") && !strings.Contains(out, `<a:alpha val="95000"/>`) {
			t.Errorf("%s: alpha dropped: %s", name, out)
		}
	}
}
