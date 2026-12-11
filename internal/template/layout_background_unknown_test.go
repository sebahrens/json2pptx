package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func bgTestColors() []types.ThemeColor {
	return []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"},
		{Name: "dk2", RGB: "#222222"}, {Name: "lt2", RGB: "#EEEEEE"},
	}
}

// go-slide-creator-6td35: bgRef, gradient and photo backgrounds.
func TestLayoutBackgroundResolvesBgRefAndFlagsNonSolid(t *testing.T) {
	colors := bgTestColors()
	bgRef := []byte(`<p:sldLayout><p:cSld><p:bg><p:bgRef idx="1001"><a:schemeClr val="tx1"/></p:bgRef></p:bg></p:cSld></p:sldLayout>`)
	if got := ResolveLayoutBackgroundHex(bgRef, colors); got != "#000000" {
		t.Errorf("bgRef idx 1001 tx1 = %q, want #000000", got)
	}
	grad := []byte(`<p:sldLayout><p:cSld><p:bg><p:bgPr><a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="101010"/></a:gs></a:gsLst></a:gradFill></p:bgPr></p:bg></p:cSld></p:sldLayout>`)
	photo := []byte(`<p:sldLayout><p:cSld><p:bg><p:bgPr><a:blipFill><a:blip r:embed="rId2"/></a:blipFill></p:bgPr></p:bg></p:cSld></p:sldLayout>`)
	bgRefGrad := []byte(`<p:sldMaster><p:cSld><p:bg><p:bgRef idx="1003"><a:schemeClr val="bg1"/></p:bgRef></p:bg></p:cSld></p:sldMaster>`)
	for name, x := range map[string][]byte{"gradient": grad, "photo": photo, "bgRef 1003": bgRefGrad} {
		if k := LayoutBackgroundDeclaration(x); k != BackgroundUnknown {
			t.Errorf("%s declaration = %v, want BackgroundUnknown", name, k)
		}
		if got := ResolveLayoutBackgroundHex(x, colors); got != "" {
			t.Errorf("%s resolved to %q, want empty", name, got)
		}
	}
	if k := LayoutBackgroundDeclaration([]byte(`<p:sldLayout><p:cSld/></p:sldLayout>`)); k != BackgroundNone {
		t.Errorf("no <p:bg> declaration = %v", k)
	}
}

// go-slide-creator-xuqbu: the master clrMap is the base mapping.
func TestMasterColorMapIsBaseOfEffectiveMap(t *testing.T) {
	identity := []byte(`<p:sldMaster><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1"/><p:clrMapOvr/></p:sldMaster>`)
	if m := ParseMasterColorMap(identity); m != nil {
		t.Errorf("identity master map = %v, want nil", m)
	}
	dark := []byte(`<p:sldMaster><p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:bgPr></p:bg><p:clrMap bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2"/></p:sldMaster>`)
	layout := []byte(`<p:sldLayout><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`)
	m := EffectiveColorMap(layout, dark)
	if m["bg1"] != "dk1" || m["tx1"] != "lt1" {
		t.Fatalf("effective map = %v, want the dark master's mapping", m)
	}
	if got := ResolveBackgroundRefHexWithMods(ResolveBackgroundRefMapped(dark, m), types.BackgroundColorModifiers{}, bgTestColors()); got != "#000000" {
		t.Errorf("dark master background = %q, want #000000", got)
	}
	ovr := []byte(`<p:sldLayout><p:clrMapOvr><a:overrideClrMapping bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2"/></p:clrMapOvr></p:sldLayout>`)
	if m := EffectiveColorMap(ovr, dark); m["bg1"] != "lt1" {
		t.Errorf("layout override must replace the master map, got %v", m)
	}
}

// A dark master (clrMap bg1=dk1/tx1=lt1) must surface through ParseLayouts:
// the inherited background is dk1 and chrome ink is light.
func TestParseLayoutsReadsDarkMasterColorMap(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	data := rewriteZipEntry(t, src, "ppt/slideMasters/slideMaster1.xml", func(s string) string {
		s = strings.Replace(s, `<p:bg><p:bgPr><a:solidFill><a:schemeClr val="lt1"/>`, `<p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/>`, 1)
		return strings.Replace(s, `<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2"`, `<p:clrMap bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2"`, 1)
	})
	path := filepath.Join(t.TempDir(), "dark.pptx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	layouts, err := ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, l := range layouts {
		if l.BackgroundRef == "" {
			continue
		}
		checked++
		if l.BackgroundRef != "dk1" {
			t.Errorf("%s BackgroundRef = %q, want dk1 through the dark master clrMap", l.ID, l.BackgroundRef)
		}
		if l.ChromeTextRef != "lt1" {
			t.Errorf("%s ChromeTextRef = %q, want lt1", l.ID, l.ChromeTextRef)
		}
	}
	if checked == 0 {
		t.Fatal("no layout inherited the master background")
	}
}
