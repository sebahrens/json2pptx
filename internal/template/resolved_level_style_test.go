package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// TestInheritedTextStylesMatch pins the layout lookup: idx identifies a
// placeholder when it has one, type when it does not, and a title is spelled
// either way.
func TestInheritedTextStylesMatch(t *testing.T) {
	idx1, idx2 := 1, 2
	cases := []struct {
		name   string
		shape  string
		phType string
		phIdx  *int
		want   bool
	}{
		{"same idx", `<p:sp><p:ph type="body" idx="1"/></p:sp>`, "body", &idx1, true},
		{"different idx", `<p:sp><p:ph type="body" idx="2"/></p:sp>`, "body", &idx1, false},
		{"idx wins over type", `<p:sp><p:ph type="title" idx="2"/></p:sp>`, "body", &idx2, true},
		{"title spelled ctrTitle", `<p:sp><p:ph type="ctrTitle"/></p:sp>`, "title", nil, true},
		{"body without idx", `<p:sp><p:ph type="body"/></p:sp>`, "body", nil, true},
		{"indexed layout body, unindexed slide body", `<p:sp><p:ph type="body" idx="1"/></p:sp>`, "body", nil, false},
		{"no placeholder at all", `<p:sp><p:nvSpPr/></p:sp>`, "body", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := ParseInheritedTextStyles([]byte(tc.shape), nil).PlaceholderShape(tc.phType, tc.phIdx) != ""
			if got != tc.want {
				t.Errorf("matched = %v, want %v", got, tc.want)
			}
		})
	}
}

func inheritedStylesLayout(lstStyle string) []byte {
	return []byte(`<p:sp><p:nvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:txBody><a:lstStyle>` + lstStyle + `</a:lstStyle></p:txBody></p:sp>`)
}

const inheritedStylesMaster = `<p:txStyles><p:bodyStyle><a:lvl1pPr><a:defRPr sz="1800"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill></a:defRPr></a:lvl1pPr></p:bodyStyle></p:txStyles>`

// A layout list style that styles only a deeper level says nothing about the
// first level's colour; that level's colour is the master's.
func TestInheritedTextStylesDeeperLevelDoesNotStyleTheFirst(t *testing.T) {
	one := 1
	s := ParseInheritedTextStyles(inheritedStylesLayout(`<a:lvl2pPr><a:defRPr sz="1600"><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></a:defRPr></a:lvl2pPr>`), []byte(inheritedStylesMaster))
	first := s.Level("body", &one, 1)
	if first.ColorRef != "tx1" || first.ColorSource != types.StyleSourceMaster || first.SizeHundredthsPt != 1800 || first.SizeSource != types.StyleSourceMaster {
		t.Errorf("level 1 = %+v, want the master's", first)
	}
	if second := s.Level("body", &one, 2); second.ColorRef != "accent1" || second.ColorSource != types.StyleSourceLayout || second.SizeHundredthsPt != 1600 {
		t.Errorf("level 2 = %+v, want the layout's", second)
	}
}

// A layout level that overrides only size or weight keeps the size it states
// and takes the colour from the master.
func TestInheritedTextStylesColourlessLayoutLevelKeepsItsOwnSize(t *testing.T) {
	one := 1
	s := ParseInheritedTextStyles(inheritedStylesLayout(`<a:lvl1pPr><a:defRPr sz="1200" b="1"/></a:lvl1pPr>`), []byte(inheritedStylesMaster))
	got := s.Level("body", &one, 1)
	if got.ColorRef != "tx1" || got.ColorSource != types.StyleSourceMaster {
		t.Errorf("colour = %q from %q, want the master's tx1", got.ColorRef, got.ColorSource)
	}
	if got.SizeHundredthsPt != 1200 || !got.Bold || got.SizeSource != types.StyleSourceLayout {
		t.Errorf("size = %d bold=%v from %q, want the layout's 1200 bold", got.SizeHundredthsPt, got.Bold, got.SizeSource)
	}
}

// A level nothing styles keeps its entry, with no colour.
func TestInheritedTextStylesUnstyledLevelHasNoColour(t *testing.T) {
	one := 1
	got := ParseInheritedTextStyles(inheritedStylesLayout(``), []byte(inheritedStylesMaster)).Level("body", &one, 3)
	if got.Level != 3 || got.ColorRef != "" || got.ColorSource != "" || got.SizeSource != "" {
		t.Errorf("level 3 = %+v, want an empty entry", got)
	}
}

// The master's titleStyle and otherStyle resolve at every level, not only the
// first, and the slide placeholder's type chooses the style.
func TestInheritedTextStylesMasterStylesByPlaceholderType(t *testing.T) {
	master := `<p:txStyles>` +
		`<p:titleStyle><a:lvl1pPr><a:defRPr sz="4000"><a:solidFill><a:schemeClr val="tx2"/></a:solidFill></a:defRPr></a:lvl1pPr>` +
		`<a:lvl2pPr><a:defRPr sz="3000"><a:solidFill><a:schemeClr val="accent3"/></a:solidFill></a:defRPr></a:lvl2pPr></p:titleStyle>` +
		`<p:bodyStyle><a:lvl1pPr><a:defRPr><a:solidFill><a:schemeClr val="tx1"/></a:solidFill></a:defRPr></a:lvl1pPr></p:bodyStyle>` +
		`<p:otherStyle><a:lvl1pPr><a:defRPr><a:solidFill><a:schemeClr val="accent4"/></a:solidFill></a:defRPr></a:lvl1pPr></p:otherStyle>` +
		`</p:txStyles>`
	s := ParseInheritedTextStyles(nil, []byte(master))
	for _, tc := range []struct {
		phType string
		level  int
		want   string
	}{
		{"title", 1, "tx2"}, {"ctrTitle", 2, "accent3"}, {"body", 1, "tx1"}, {"", 1, "tx1"}, {"subTitle", 1, "tx1"}, {"dt", 1, "accent4"}, {"title", 3, ""},
	} {
		if got := s.Level(tc.phType, nil, tc.level).ColorRef; got != tc.want {
			t.Errorf("%q level %d colour = %q, want %q", tc.phType, tc.level, got, tc.want)
		}
	}
}

// Two layout shapes can share an idx (a subtitle and a body). The render lookup
// picks the one whose type fits the slide placeholder (go-slide-creator-cgye5),
// the same shape the preflight describes with OwnLevels.
func TestInheritedTextStylesRepeatedIdx(t *testing.T) {
	layout := []byte(`<p:sp><p:nvSpPr><p:nvPr><p:ph type="subTitle" idx="1"/></p:nvPr></p:nvSpPr><p:txBody><a:lstStyle><a:lvl1pPr><a:defRPr sz="1600"><a:solidFill><a:schemeClr val="dk2"/></a:solidFill></a:defRPr></a:lvl1pPr></a:lstStyle></p:txBody></p:sp>` +
		`<p:sp><p:nvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:txBody><a:lstStyle><a:lvl1pPr><a:defRPr sz="2200"/></a:lvl1pPr></a:lstStyle></p:txBody></p:sp>`)
	s := ParseInheritedTextStyles(layout, []byte(inheritedStylesMaster))
	one := 1
	if got := s.Level("body", &one, 1); got.ColorRef != "tx1" || got.SizeHundredthsPt != 2200 {
		t.Errorf("render lookup of the body = %+v, want the body shape (master tx1, 2200), not the subtitle", got)
	}
	if got := s.Level("subTitle", &one, 1); got.ColorRef != "dk2" {
		t.Errorf("render lookup of the subtitle = %+v, want dk2", got)
	}
	if got := s.OwnLevels("body", &one, 0)[0]; got.ColorRef != "tx1" || got.SizeHundredthsPt != 2200 {
		t.Errorf("own lookup = %+v, want the body shape's master colour at 2200", got)
	}
	if got := s.OwnLevels("subTitle", &one, 0)[0]; got.ColorRef != "dk2" {
		t.Errorf("own lookup of the subtitle = %+v, want dk2", got)
	}
}

// Colour modifiers ride with the colour they belong to.
func TestInheritedTextStylesCarryColourModifiers(t *testing.T) {
	one := 1
	s := ParseInheritedTextStyles(inheritedStylesLayout(`<a:lvl1pPr><a:defRPr><a:solidFill><a:schemeClr val="bg1"><a:lumMod val="95000"/></a:schemeClr></a:solidFill></a:defRPr></a:lvl1pPr>`), []byte(inheritedStylesMaster))
	got := s.Level("body", &one, 1)
	if got.ColorRef != "bg1" || !got.ColorMods.HasLumMod || got.ColorMods.LumMod != 95000 {
		t.Errorf("level 1 = %+v, want bg1 at 95%% luminance", got)
	}
	if got.MasterColorRef != "tx1" {
		t.Errorf("master colour = %q, want tx1 for a consumer that cannot resolve bg1", got.MasterColorRef)
	}
}
