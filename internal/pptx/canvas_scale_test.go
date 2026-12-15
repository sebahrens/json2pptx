package pptx

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// canvasFixture builds a package whose slide size is slideW x slideH and whose
// master and layout carry one placeholder frame each: the master spans a
// design canvas of designW x designH (title near the top, footer near the
// bottom), the layout one body frame.
func canvasFixture(t *testing.T, slideW, slideH, designW, designH int64) *zip.Reader {
	t.Helper()
	frame := func(x, y, cx, cy int64) string {
		return fmt.Sprintf(`<p:sp><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr>`+
			`<p:txBody><a:lstStyle><a:lvl1pPr marL="342900" indent="-342900"><a:defRPr sz="3200"/></a:lvl1pPr></a:lstStyle></p:txBody></p:sp>`, x, y, cx, cy)
	}
	margin := designW / 20
	files := map[string]string{
		"ppt/presentation.xml": fmt.Sprintf(`<p:presentation><p:sldSz cx="%d" cy="%d"/></p:presentation>`, slideW, slideH),
		"ppt/slideMasters/slideMaster1.xml": `<p:sldMaster><p:cSld><p:spTree><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
			frame(margin, designH/20, designW-2*margin, designH/6) +
			frame(margin, designH-designH/12-designH/50, designW-2*margin, designH/12) +
			`</p:spTree></p:cSld></p:sldMaster>`,
		"ppt/slideLayouts/slideLayout1.xml": `<p:sldLayout><p:cSld><p:spTree>` + frame(margin, designH/4, designW-2*margin, designH/2) + `</p:spTree></p:cSld></p:sldLayout>`,
		"ppt/media/image1.png":              "PNG",
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	return zr
}

func readPart(t *testing.T, zr *zip.Reader, name string) string {
	t.Helper()
	for _, f := range zr.File {
		if f.Name == name {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = rc.Close() }()
			b, _ := io.ReadAll(rc)
			return string(b)
		}
	}
	t.Fatalf("part %s missing", name)
	return ""
}

// TestRescaleCanvasPackage covers go-slide-creator-mo1hc: layouts drawn for a
// 10 x 7.5 in canvas on a 20 x 11.25 in slide are scaled to the slide.
func TestRescaleCanvasPackage(t *testing.T) {
	zr := canvasFixture(t, 18288000, 10287000, 9144000, 6858000)
	data, info, err := RescaleCanvasPackage(zr)
	if err != nil {
		t.Fatal(err)
	}
	if data == nil || info == nil {
		t.Fatal("a 10in canvas on a 20in slide was not detected")
	}
	if info.DesignW != 9144000 || info.DesignH != 6858000 {
		t.Errorf("design canvas = %dx%d, want 9144000x6858000", info.DesignW, info.DesignH)
	}
	out, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	layout := readPart(t, out, "ppt/slideLayouts/slideLayout1.xml")
	// Offset x 457200 -> 914400 (x2), y 1714500 -> 2571750 (x1.5), width and
	// height scaled, text and indents follow the smaller factor and x.
	for _, want := range []string{`<a:off x="914400" y="2571750"/>`, `<a:ext cx="16459200" cy="5143500"/>`, `sz="4800"`, `marL="685800"`} {
		if !strings.Contains(layout, want) {
			t.Errorf("scaled layout lacks %s:\n%s", want, layout)
		}
	}
	master := readPart(t, out, "ppt/slideMasters/slideMaster1.xml")
	if !strings.Contains(master, `<a:ext cx="0" cy="0"/>`) {
		t.Errorf("the group root extent must stay zero:\n%s", master)
	}
	if got := readPart(t, out, "ppt/media/image1.png"); got != "PNG" {
		t.Errorf("non-layout parts must be copied verbatim, got %q", got)
	}
	if !strings.Contains(readPart(t, out, "ppt/presentation.xml"), `cx="18288000" cy="10287000"`) {
		t.Error("the slide size must stay as authored")
	}
}

// TestRescaleCanvasPackageLeavesFittingTemplatesAlone is the negative half: a
// template whose layouts fill its slide, in any ordinary size, is not touched,
// and neither is a full-size slide whose art merely sits in the left half.
func TestRescaleCanvasPackageLeavesFittingTemplatesAlone(t *testing.T) {
	cases := []struct {
		name                   string
		slideW, slideH, dW, dH int64
	}{
		{"16:9 widescreen", 12192000, 6858000, 12192000, 6858000},
		{"4:3", 9144000, 6858000, 9144000, 6858000},
		{"slightly larger slide", 12192000, 6858000, 9144000, 6858000},
		{"rail art in the left half", 12192000, 6858000, 6096000, 6858000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			data, info, err := RescaleCanvasPackage(canvasFixture(t, c.slideW, c.slideH, c.dW, c.dH))
			if err != nil {
				t.Fatal(err)
			}
			if data != nil || info != nil {
				t.Errorf("rescaled a template that fits its slide: %+v", info)
			}
		})
	}
}

// TestShippedTemplatesAreNotRescaled: no shipped template has a canvas
// mismatch, so their output bytes are unchanged by the rescale.
func TestShippedTemplatesAreNotRescaled(t *testing.T) {
	paths, _ := filepath.Glob(filepath.Join("..", "..", "templates", "*.pptx"))
	if len(paths) == 0 {
		t.Skip("no shipped templates found")
	}
	for _, p := range paths {
		if _, err := os.Stat(p); err != nil {
			continue
		}
		zr, err := zip.OpenReader(p)
		if err != nil {
			t.Fatal(err)
		}
		data, info, err := RescaleCanvasPackage(&zr.Reader)
		_ = zr.Close()
		if err != nil || data != nil || info != nil {
			t.Errorf("%s: rescaled (err=%v info=%+v)", filepath.Base(p), err, info)
		}
	}
}
