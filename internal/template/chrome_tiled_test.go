package template

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// honeycombTemplate builds midnight-blue on a taller 4:3 canvas than its 16:9
// layouts were drawn for, with a run of touching hexagons on the master across
// the lower part of the page: the shape of a LibreOffice Impress theme saved
// as .pptx (go-slide-creator-ials7).
func honeycombTemplate(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	var tiles strings.Builder
	for i := range 36 {
		x, y := int64(i/2)*702000-360000, int64(5200000)
		if i%2 == 1 {
			x, y = x+360000, y+540000
		}
		fmt.Fprintf(&tiles, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="hex%d"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="702000" cy="702000"/></a:xfrm><a:prstGeom prst="hexagon"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="FFE680"/></a:solidFill></p:spPr></p:sp>`, 900+i, i, x, y)
	}
	data = rewriteZipEntry(t, data, "ppt/presentation.xml", func(s string) string {
		return strings.Replace(s, `cy="6858000"`, `cy="9144000"`, 1)
	})
	data = rewriteZipEntry(t, data, "ppt/slideMasters/slideMaster1.xml", func(s string) string {
		return strings.Replace(s, "</p:spTree>", tiles.String()+"</p:spTree>", 1)
	})
	path := filepath.Join(t.TempDir(), "honeycomb.pptx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestTiledBandDoesNotSqueezeContent(t *testing.T) {
	const w, h = int64(12192000), int64(9144000)
	reader, err := OpenTemplate(honeycombTemplate(t))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for i := range layouts {
		l := &layouts[i]
		if len(l.DecorRegions) < 36 {
			continue
		}
		span, right, ok := contentSpan(l, w)
		if !ok {
			continue
		}
		checked++
		f := ResolveChromeFrame(l, nil, w, h, false, false)
		if got, want := f.Content.CX, (right-span)*9/10; got < want {
			t.Errorf("%s: content width %d, want at least %d (layout column %d)", l.Name, got, want, right-span)
		}
		if f.Content.Bottom() > 5200000 {
			t.Errorf("%s: content ends at %d, inside the tiled band from 5200000", l.Name, f.Content.Bottom())
		}
		if marks := titleArtMarks(l, w, h); marks[0].CX == 702000 && marks[0].Y >= 5200000 {
			t.Errorf("%s: tiles count as title marks: %v", l.Name, marks)
		}
	}
	if checked == 0 {
		t.Fatal("no layout with a tiled band and a content column")
	}
}

func TestShippedTemplatesHaveNoTiledBands(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "templates", "*.pptx"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no templates: %v", err)
	}
	for _, path := range paths {
		if strings.Contains(path, ".stencils.") || strings.Contains(path, "p-style") {
			continue
		}
		analysis, err := Analyze(path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range analysis.Layouts {
			if bands, _ := tiledBands(l.DecorRegions, analysis.SlideWidth, analysis.SlideHeight); len(bands) > 0 {
				t.Errorf("%s %s: tiled bands %v", filepath.Base(path), l.ID, bands)
			}
		}
	}
}
