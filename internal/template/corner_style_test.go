package template

import (
	"fmt"
	"testing"
)

func TestCornerStyleOf(t *testing.T) {
	shape := func(prst string, adj int, paint string) []byte {
		return []byte(fmt.Sprintf(`<p:sldLayout xmlns:p="p" xmlns:a="a"><p:sp><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="2000000" cy="1000000"/></a:xfrm><a:prstGeom prst="%s"><a:avLst><a:gd name="adj" fmla="val %d"/></a:avLst></a:prstGeom>%s</p:spPr></p:sp></p:sldLayout>`, prst, adj, paint))
	}
	const fill = `<a:solidFill/>`
	const spDef = `<a:theme xmlns:a="a"><a:objectDefaults><a:spDef><a:spPr><a:prstGeom prst="roundRect"/></a:spPr></a:spDef></a:objectDefaults></a:theme>`
	for name, tc := range map[string]struct {
		theme   string
		parts   [][]byte
		rounded bool
		radius  int64
	}{
		"nothing":                     {},
		"square boxes":                {parts: [][]byte{shape("rect", 0, fill)}},
		"a rounded box":               {parts: [][]byte{shape("roundRect", 10000, fill)}, rounded: true, radius: 100000},
		"radius is capped":            {parts: [][]byte{shape("roundRect", 30000, fill)}, rounded: true, radius: maxCornerRadiusEMU},
		"square boxes outnumber":      {parts: [][]byte{shape("roundRect", 10000, fill), shape("rect", 0, fill), shape("rect", 0, fill)}},
		"a pill says nothing":         {parts: [][]byte{shape("roundRect", 50000, fill)}},
		"an unpainted box is no vote": {parts: [][]byte{shape("roundRect", 10000, "<a:noFill/>")}},
		"theme default shape":         {theme: spDef, rounded: true, radius: defaultCornerRadiusEMU},
	} {
		got := cornerStyleOf([]byte(tc.theme), tc.parts, 0)
		if got.Rounded != tc.rounded || got.RadiusEMU != tc.radius {
			t.Errorf("%s: corners = %+v, want rounded=%v radius=%d", name, got, tc.rounded, tc.radius)
		}
	}
}
