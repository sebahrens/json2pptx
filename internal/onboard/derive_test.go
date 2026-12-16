package onboard

import (
	"archive/zip"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// brandFixture writes a minimal deck whose brand lives on its slides: a stock
// Office theme, blank-style layouts, and slides that set their own typefaces,
// text colours, shape fills and page colours. Everything here is synthetic.
func brandFixture(t *testing.T, stockTheme bool) string {
	t.Helper()
	accent1 := "4F81BD"
	font := "Arial"
	if !stockTheme {
		accent1, font = "AA0000", "Georgia"
	}
	theme := fmt.Sprintf(`<a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Office Theme"><a:themeElements><a:clrScheme name="Office">`+
		`<a:dk1><a:sysClr val="windowText" lastClr="000000"/></a:dk1><a:lt1><a:sysClr val="window" lastClr="FFFFFF"/></a:lt1>`+
		`<a:dk2><a:srgbClr val="1F497D"/></a:dk2><a:lt2><a:srgbClr val="EEECE1"/></a:lt2>`+
		`<a:accent1><a:srgbClr val="%s"/></a:accent1><a:accent2><a:srgbClr val="C0504D"/></a:accent2><a:accent3><a:srgbClr val="9BBB59"/></a:accent3>`+
		`<a:accent4><a:srgbClr val="8064A2"/></a:accent4><a:accent5><a:srgbClr val="4BACC6"/></a:accent5><a:accent6><a:srgbClr val="F79646"/></a:accent6>`+
		`<a:hlink><a:srgbClr val="0000FF"/></a:hlink><a:folHlink><a:srgbClr val="800080"/></a:folHlink></a:clrScheme>`+
		`<a:fontScheme name="Office"><a:majorFont><a:latin typeface="%s"/></a:majorFont><a:minorFont><a:latin typeface="%s"/></a:minorFont></a:fontScheme></a:themeElements></a:theme>`, accent1, font, font)
	master := `<p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree/></p:cSld>` +
		`<p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/></p:sldMaster>`
	layout := func(typ, name string) string {
		return `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" type="` + typ + `">` +
			`<p:cSld name="` + name + `"><p:spTree/></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`
	}
	run := func(font string, sz int, color, text string) string {
		return fmt.Sprintf(`<a:r><a:rPr lang="en-US" sz="%d"><a:solidFill><a:srgbClr val="%s"/></a:solidFill><a:latin typeface="%s"/></a:rPr><a:t>%s</a:t></a:r>`, sz, color, font, text)
	}
	slide := func(bg string, shapes ...string) string {
		bgXML := ""
		if bg != "" {
			bgXML = `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="` + bg + `"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`
		}
		return `<p:sld xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld>` + bgXML + `<p:spTree>` + strings.Join(shapes, "") + `</p:spTree></p:cSld></p:sld>`
	}
	textBox := func(runs string) string {
		return `<p:sp><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1000000" cy="500000"/></a:xfrm></p:spPr><p:txBody><a:p>` + runs + `</a:p></p:txBody></p:sp>`
	}
	panel := func(color string) string {
		return `<p:sp><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="2000000" cy="2000000"/></a:xfrm><a:solidFill><a:srgbClr val="` + color + `"/></a:solidFill></p:spPr></p:sp>`
	}
	parts := map[string]string{
		"[Content_Types].xml":                          `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"/>`,
		"ppt/presentation.xml":                         `<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:sldSz cx="9144000" cy="5143500"/></p:presentation>`,
		"ppt/theme/theme1.xml":                         theme,
		"ppt/slideMasters/slideMaster1.xml":            master,
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="theme" Target="../theme/theme1.xml"/></Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml":            layout("title", "Title Slide"),
		"ppt/slideLayouts/slideLayout2.xml":            layout("secHead", "Section Header"),
		"ppt/slideLayouts/slideLayout3.xml":            layout("obj", "Title and Content"),
		"ppt/slides/slide1.xml":                        slide("101820", textBox(run("Fraunces", 4400, "F2E9D8", "Annual plan")), panel("C8553D")),
		"ppt/slides/slide2.xml":                        slide("101820", textBox(run("Fraunces", 3200, "F2E9D8", "Where we stand")+run("Karla", 1400, "F2E9D8", " body copy that is long enough to count")), panel("C8553D")),
		"ppt/slides/slide3.xml":                        slide("101820", textBox(run("Karla", 1400, "F2E9D8", "Body copy of the third slide, longer than the headings above it")), panel("2E7D6F")),
		"ppt/slides/slide4.xml":                        slide("F2E9D8", textBox(run("Fraunces", 3200, "101820", "Section")), panel("C8553D")),
	}
	path := filepath.Join(t.TempDir(), "fixture.pptx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range parts {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	return path
}

func zipPart(t *testing.T, path, name string) string {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	for _, f := range zr.File {
		if f.Name == name {
			b, err := readZipFile(f)
			if err != nil {
				t.Fatal(err)
			}
			return string(b)
		}
	}
	t.Fatalf("no part %s", name)
	return ""
}

// A deck that keeps its brand on its slides under a stock theme yields a
// derived theme: the slides' typefaces, the dominant dark page with a light
// text colour map, the panel colours as accents, and the other page colour on
// the section header (go-slide-creator-2lzcn).
func TestDeriveBrandHarvestsFontsPaletteAndGrounds(t *testing.T) {
	src := brandFixture(t, true)
	b, err := DeriveBrand(src)
	if err != nil {
		t.Fatal(err)
	}
	if !b.Eligible {
		t.Fatalf("not eligible: %s", b.Reason)
	}
	if b.Theme.HeadingFont != "Fraunces" || b.Theme.BodyFont != "Karla" {
		t.Errorf("fonts = %s / %s", b.Theme.HeadingFont, b.Theme.BodyFont)
	}
	if !b.Theme.Dark || b.Grounds[0].Hex != "101820" {
		t.Errorf("main page %v dark=%v", b.Grounds[0], b.Theme.Dark)
	}
	if got := b.Theme.Colors["accent1"]; got != "C8553D" {
		t.Errorf("accent1 = %s, want the most used panel colour C8553D", got)
	}
	if b.Theme.Colors["lt1"] != "F2E9D8" || b.Theme.Colors["dk1"] != "101820" {
		t.Errorf("dk1/lt1 = %s/%s", b.Theme.Colors["dk1"], b.Theme.Colors["lt1"])
	}

	dst := filepath.Join(t.TempDir(), "derived.pptx")
	if err := ApplyBrand(src, dst, b); err != nil {
		t.Fatal(err)
	}
	theme := zipPart(t, dst, "ppt/theme/theme1.xml")
	for _, want := range []string{`<a:majorFont><a:latin typeface="Fraunces"`, `<a:minorFont><a:latin typeface="Karla"`, `<a:accent1><a:srgbClr val="C8553D"/></a:accent1>`, `<a:dk1><a:srgbClr val="101820"/></a:dk1>`} {
		if !strings.Contains(theme, want) {
			t.Errorf("derived theme lacks %s", want)
		}
	}
	if m := zipPart(t, dst, "ppt/slideMasters/slideMaster1.xml"); !strings.Contains(m, `bg1="dk1" tx1="lt1"`) {
		t.Errorf("a dark master keeps the light colour map: %s", m)
	}
	// The section header takes the light page the slides use for it, with the
	// colour map flipped so its text is dark; the content layout is untouched.
	sect := zipPart(t, dst, "ppt/slideLayouts/slideLayout2.xml")
	if !strings.Contains(sect, `<a:srgbClr val="F2E9D8"/>`) || !strings.Contains(sect, `overrideClrMapping bg1="lt1" tx1="dk1"`) {
		t.Errorf("section header not grounded light: %s", sect)
	}
	if content := zipPart(t, dst, "ppt/slideLayouts/slideLayout3.xml"); strings.Contains(content, "<p:bg>") {
		t.Errorf("content layout got a ground: %s", content)
	}
	if title := zipPart(t, dst, "ppt/slideLayouts/slideLayout1.xml"); strings.Contains(title, "<p:bg>") {
		t.Errorf("a title slide on the main page got its own ground: %s", title)
	}
}

// A theme that already carries its own fonts and palette has nothing to
// harvest, and the report says why.
func TestDeriveBrandSkipsBrandedTheme(t *testing.T) {
	b, err := DeriveBrand(brandFixture(t, false))
	if err != nil {
		t.Fatal(err)
	}
	if b.Eligible || b.StockTheme {
		t.Errorf("a themed template was eligible: %+v", b)
	}
	if !strings.Contains(b.Reason, "already carries") {
		t.Errorf("reason %q", b.Reason)
	}
}
