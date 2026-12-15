package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-b7qqg.13: a title that inherits spc="300" from the Blank +
// Title layout lstStyle widens every line, so the measured title band needs it.
// The master titleStyle's b="1" does NOT reach the render: the layout's level 1
// declares a defRPr and the generator writes b="0" over it (stripLstStyleBold),
// so the measured weight is regular (go-slide-creator-7iznd). No shipped
// template combines the two, so a copy of midnight-blue is given a bold master
// title style and a letter-spaced Blank + Title layout.
func TestTitlePlaceholderInheritsBoldAndLetterSpacing(t *testing.T) {
	src, err := os.ReadFile("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	data := rewriteZipEntry(t, src, "ppt/slideMasters/slideMaster1.xml", func(xml string) string {
		const plain = `<a:defRPr sz="4400" kern="1200"><a:solidFill><a:schemeClr val="dk2"/>`
		if strings.Count(xml, plain) != 1 {
			t.Fatal("native master title style changed")
		}
		return strings.Replace(xml, plain, `<a:defRPr sz="4400" b="1" kern="1200"><a:solidFill><a:schemeClr val="dk2"/>`, 1)
	})
	data = rewriteZipEntry(t, data, "ppt/slideLayouts/slideLayout7.xml", func(xml string) string {
		const plain = `<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>`
		if strings.Count(xml, plain) != 1 {
			t.Fatal("native Blank + Title title changed")
		}
		return strings.Replace(xml, plain, `<p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr><a:defRPr spc="300"/></a:lvl1pPr></a:lstStyle>`, 1)
	})
	path := filepath.Join(t.TempDir(), "spaced-title.pptx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenTemplate(path)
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
	t.Fatal("Blank + Title title placeholder not found")
}

func TestInheritedFromLevelPropsReadsBoldAndSpc(t *testing.T) {
	st := ParseMasterTitleStyle([]byte(`<p:sldMaster xmlns:p="p" xmlns:a="a"><p:txStyles><p:titleStyle><a:lvl1pPr><a:defRPr sz="3200" b="1" spc="-150"/></a:lvl1pPr></p:titleStyle></p:txStyles></p:sldMaster>`))
	if !st.Bold || st.SpcHPt != -150 || st.SizeHPt != 3200 {
		t.Fatalf("parsed %+v", st)
	}
}
