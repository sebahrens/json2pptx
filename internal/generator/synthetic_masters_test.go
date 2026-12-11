package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// zipFixture is a template package held as ordered named parts.
type zipFixture struct {
	t     *testing.T
	files map[string][]byte
	order []string
}

func readZipFixture(t *testing.T, path string) *zipFixture {
	t.Helper()
	zr, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	fx := &zipFixture{t: t, files: map[string][]byte{}}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		fx.set(f.Name, b)
	}
	return fx
}

func (fx *zipFixture) set(name string, data []byte) {
	if _, ok := fx.files[name]; !ok {
		fx.order = append(fx.order, name)
	}
	fx.files[name] = data
}

// replace swaps old for new in a part, failing when the anchor is absent.
func (fx *zipFixture) replace(name, old, new string) {
	fx.t.Helper()
	s, ok := fx.files[name]
	if !ok || !strings.Contains(string(s), old) {
		fx.t.Fatalf("fixture anchor %q not found in %s", old, name)
	}
	fx.files[name] = []byte(strings.Replace(string(s), old, new, 1))
}

func (fx *zipFixture) write(name string) string {
	fx.t.Helper()
	out := filepath.Join(fx.t.TempDir(), name)
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, n := range fx.order {
		w, err := zw.Create(n)
		if err != nil {
			fx.t.Fatal(err)
		}
		if _, err := w.Write(fx.files[n]); err != nil {
			fx.t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		fx.t.Fatal(err)
	}
	if err := os.WriteFile(out, buf.Bytes(), 0o600); err != nil {
		fx.t.Fatal(err)
	}
	return out
}

// twoMasterTemplate derives a template with a second slide master from
// midnight-blue: master 2 (sldMasterId 2147483656, the id right after master
// 1's last layout, as PowerPoint numbers it) owns one layout of its own.
func twoMasterTemplate(t *testing.T) string {
	t.Helper()
	fx := readZipFixture(t, filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	const relNS = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	const relBase = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"

	master := string(fx.files["ppt/slideMasters/slideMaster1.xml"])
	master = regexp.MustCompile(`<p:sldLayoutIdLst>.*</p:sldLayoutIdLst>`).
		ReplaceAllString(master, `<p:sldLayoutIdLst><p:sldLayoutId id="2147483657" r:id="rId1"/></p:sldLayoutIdLst>`)
	fx.set("ppt/slideMasters/slideMaster2.xml", []byte(master))
	fx.set("ppt/slideMasters/_rels/slideMaster2.xml.rels", []byte(relNS+
		`<Relationship Id="rId1" Type="`+relBase+`slideLayout" Target="../slideLayouts/slideLayout8.xml"/>`+
		`<Relationship Id="rId2" Type="`+relBase+`theme" Target="../theme/theme2.xml"/></Relationships>`))
	fx.set("ppt/slideLayouts/slideLayout8.xml", fx.files["ppt/slideLayouts/slideLayout1.xml"])
	fx.set("ppt/slideLayouts/_rels/slideLayout8.xml.rels", []byte(relNS+
		`<Relationship Id="rId1" Type="`+relBase+`slideMaster" Target="../slideMasters/slideMaster2.xml"/></Relationships>`))
	fx.set("ppt/theme/theme2.xml", fx.files["ppt/theme/theme1.xml"])

	fx.replace("ppt/presentation.xml", `<p:sldMasterId id="2147483648" r:id="rId1"/>`,
		`<p:sldMasterId id="2147483648" r:id="rId1"/><p:sldMasterId id="2147483656" r:id="rId60"/>`)
	fx.replace("ppt/_rels/presentation.xml.rels", "</Relationships>",
		`<Relationship Id="rId60" Type="`+relBase+`slideMaster" Target="slideMasters/slideMaster2.xml"/></Relationships>`)
	fx.replace("[Content_Types].xml", "</Types>",
		`<Override PartName="/ppt/slideMasters/slideMaster2.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/>`+
			`<Override PartName="/ppt/slideLayouts/slideLayout8.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/>`+
			`<Override PartName="/ppt/theme/theme2.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/></Types>`)
	return fx.write("two-master.pptx")
}

// TestSyntheticLayoutsRegisterInOneMasterWithGloballyUniqueIDs covers
// go-slide-creator-fj1tv: a synthetic layout's rels name one master; it is
// listed in that master only, and its sldLayoutId collides with no other
// sldMasterId or sldLayoutId in the package.
func TestSyntheticLayoutsRegisterInOneMasterWithGloballyUniqueIDs(t *testing.T) {
	tpl := twoMasterTemplate(t)
	src := readZipFixture(t, tpl)
	layoutRels := func(master string) []byte {
		return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/` + master + `"/></Relationships>`)
	}
	synthetic := map[string][]byte{
		"ppt/slideLayouts/slideLayout98.xml":            src.files["ppt/slideLayouts/slideLayout2.xml"],
		"ppt/slideLayouts/_rels/slideLayout98.xml.rels": layoutRels("slideMaster1.xml"),
		"ppt/slideLayouts/slideLayout99.xml":            src.files["ppt/slideLayouts/slideLayout2.xml"],
		"ppt/slideLayouts/_rels/slideLayout99.xml.rels": layoutRels("slideMaster2.xml"),
	}
	outPath := filepath.Join(t.TempDir(), "out.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            outPath,
		ExcludeTemplateSlides: true,
		SyntheticFiles:        synthetic,
		Slides: []SlideSpec{{LayoutID: "slideLayout2", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: "Two masters"},
		}}},
	}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	parts := map[string]string{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		parts[f.Name] = string(b)
	}

	layoutRel := func(master, layout string) bool {
		return strings.Contains(parts["ppt/slideMasters/_rels/"+master+".rels"], "../slideLayouts/"+layout+`"`)
	}
	if !layoutRel("slideMaster1.xml", "slideLayout98.xml") || layoutRel("slideMaster2.xml", "slideLayout98.xml") {
		t.Errorf("slideLayout98 (master 1) must be related from master 1 only")
	}
	if !layoutRel("slideMaster2.xml", "slideLayout99.xml") || layoutRel("slideMaster1.xml", "slideLayout99.xml") {
		t.Errorf("slideLayout99 (master 2) must be related from master 2 only")
	}
	idRe := regexp.MustCompile(`<p:sldLayoutId\b[^>]*\bid="(\d+)"`)
	masterIDRe := regexp.MustCompile(`<p:sldMasterId\b[^>]*\bid="(\d+)"`)
	if n := len(idRe.FindAllString(parts["ppt/slideMasters/slideMaster1.xml"], -1)); n != 8 {
		t.Errorf("master 1 lists %d layouts, want its 7 plus one synthetic", n)
	}
	if n := len(idRe.FindAllString(parts["ppt/slideMasters/slideMaster2.xml"], -1)); n != 2 {
		t.Errorf("master 2 lists %d layouts, want its own plus one synthetic", n)
	}
	seen := map[string]string{}
	record := func(where string, ids [][]string) {
		for _, m := range ids {
			if prev, dup := seen[m[1]]; dup {
				t.Errorf("id %s is used in both %s and %s", m[1], prev, where)
			}
			seen[m[1]] = where
		}
	}
	record("presentation.xml", masterIDRe.FindAllStringSubmatch(parts["ppt/presentation.xml"], -1))
	record("slideMaster1.xml", idRe.FindAllStringSubmatch(parts["ppt/slideMasters/slideMaster1.xml"], -1))
	record("slideMaster2.xml", idRe.FindAllStringSubmatch(parts["ppt/slideMasters/slideMaster2.xml"], -1))
}
