package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-b7qqg.13: blue-corporate's title inherits spc="300" from the
// Blank + Title layout lstStyle, which widens every line, so the measured title
// band needs it. The master titleStyle's b="1" does NOT reach the render: the
// layout's level 1 declares a defRPr and the generator writes b="0" over it
// (stripLstStyleBold), so the measured weight is regular (go-slide-creator-7iznd).
func TestTitlePlaceholderInheritsBoldAndLetterSpacing(t *testing.T) {
	reader, err := OpenTemplate("../../templates/blue-corporate.pptx")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range layouts {
		if l.Name != "Blank + Title" {
			continue
		}
		for _, ph := range l.Placeholders {
			if ph.Type != types.PlaceholderTitle {
				continue
			}
			if ph.TextBold || ph.CharSpacingHPt != 300 || ph.TextCaps {
				t.Fatalf("title style = bold %v spc %d caps %v, want regular, spc 300, caps not measured", ph.TextBold, ph.CharSpacingHPt, ph.TextCaps)
			}
			return
		}
	}
	t.Fatal("blue-corporate Blank + Title title placeholder not found")
}

func TestInheritedFromLevelPropsReadsBoldAndSpc(t *testing.T) {
	st := ParseMasterTitleStyle([]byte(`<p:sldMaster xmlns:p="p" xmlns:a="a"><p:txStyles><p:titleStyle><a:lvl1pPr><a:defRPr sz="3200" b="1" spc="-150"/></a:lvl1pPr></p:titleStyle></p:txStyles></p:sldMaster>`))
	if !st.Bold || st.SpcHPt != -150 || st.SizeHPt != 3200 {
		t.Fatalf("parsed %+v", st)
	}
}
