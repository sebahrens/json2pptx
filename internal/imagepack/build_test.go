package imagepack

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const nsP = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`

func pngBytes(t *testing.T, w, h int, left, right color.RGBA) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if x < w/2 {
				img.Set(x, y, left)
			} else {
				img.Set(x, y, right)
			}
		}
	}
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func picXML(rid, srcRect string) string {
	return `<p:pic><p:blipFill><a:blip r:embed="` + rid + `"/>` + srcRect + `</p:blipFill></p:pic>`
}

func slideXML(pics ...string) string {
	return `<p:sld ` + nsP + `><p:cSld><p:spTree>` + strings.Join(pics, "") + `</p:spTree></p:cSld></p:sld>`
}

func relsXML(rels ...[2]string) string {
	var sb strings.Builder
	sb.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for _, r := range rels {
		sb.WriteString(`<Relationship Id="` + r[0] + `" Type="x" Target="` + r[1] + `"/>`)
	}
	sb.WriteString(`</Relationships>`)
	return sb.String()
}

func writeDeck(t *testing.T, members map[string][]byte) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "deck.pptx")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range members {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	return p
}

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func twoSlideDeck(t *testing.T) (string, []byte, []byte) {
	t.Helper()
	red, blue := color.RGBA{R: 255, A: 255}, color.RGBA{B: 255, A: 255}
	wide := pngBytes(t, 400, 200, red, blue)
	tall := pngBytes(t, 100, 300, blue, red)
	pres := `<p:presentation ` + nsP + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/><p:sldId id="257" r:id="rId2"/></p:sldIdLst></p:presentation>`
	deck := writeDeck(t, map[string][]byte{
		"ppt/presentation.xml":            []byte(pres),
		"ppt/_rels/presentation.xml.rels": []byte(relsXML([2]string{"rId1", "slides/slide1.xml"}, [2]string{"rId2", "slides/slide2.xml"})),
		// slide 1: an SVG first (not raster), then a PNG cropped to its left half
		"ppt/slides/slide1.xml": []byte(slideXML(picXML("rId9", ""), picXML("rId1", `<a:srcRect r="50000"/>`))),
		"ppt/slides/_rels/slide1.xml.rels": []byte(relsXML(
			[2]string{"rId9", "../media/logo.svg"}, [2]string{"rId1", "../media/wide.png"})),
		"ppt/slides/slide2.xml": []byte(slideXML(picXML("rId1", ""))),
		"ppt/slides/_rels/slide2.xml.rels": []byte(relsXML(
			[2]string{"rId1", "../media/tall.png"})),
		"ppt/media/logo.svg": []byte("<svg/>"),
		"ppt/media/wide.png": wide,
		"ppt/media/tall.png": tall,
	})
	return deck, wide, tall
}

func TestBuildExtractsCropsResizesAndWritesManifest(t *testing.T) {
	deck, wide, tall := twoSlideDeck(t)
	meta := filepath.Join(t.TempDir(), "meta.json")
	body := `{"` + sha(wide) + `": {"name":"hero-wide","tags":["Cover","wide"],"focal_point":{"x":0.25,"y":0.5},"description":"left half"}}`
	if err := os.WriteFile(meta, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	res, err := Build(BuildOptions{Source: deck, Pack: "brand", Meta: meta, OutRoot: root, LongEdge: 150})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Images) != 2 {
		t.Fatalf("images = %+v warnings=%v", res.Images, res.Warnings)
	}
	// The wide picture is cropped to its left half (200x200, red) then fits 150.
	var hero, gen BuiltImage
	for _, im := range res.Images {
		if im.Name == "hero-wide" {
			hero = im
		} else {
			gen = im
		}
	}
	if hero.Width != 150 || hero.Height != 150 || hero.Aspect != "1:1" || hero.Slide != 1 {
		t.Errorf("hero = %+v, want a 150x150 1:1 crop from slide 1", hero)
	}
	if gen.Name != "img-"+sha(tall)[:8] || gen.Height != 150 || gen.Width != 50 || gen.Aspect != "1:3" {
		t.Errorf("unlisted picture = %+v, want a generated stable name, 50x150 (never enlarged beyond the long edge), 1:3", gen)
	}
	f, err := os.Open(filepath.Join(root, "brand", "hero-wide.jpg"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := jpeg.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	r, _, b, _ := img.At(140, 75).RGBA()
	if r>>8 < 200 || b>>8 > 60 {
		t.Errorf("the right edge of the cropped hero must still be red (the blue half is cropped away), got r=%d b=%d", r>>8, b>>8)
	}

	// The manifest is what the consumer reads, and the refs resolve.
	roots := []string{root}
	entries, issues, err := ListWithIssues("brand", nil, roots)
	if err != nil || len(issues) != 0 {
		t.Fatalf("manifest not usable: %v %v", err, issues)
	}
	if len(entries) != 2 || entries[0].Name != "hero-wide" || entries[0].FocalPoint == nil || entries[0].Aspect != "1:1" {
		t.Errorf("entries = %+v", entries)
	}
	if _, err := Resolve("brand:hero-wide", roots); err != nil {
		t.Errorf("Resolve: %v", err)
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	deck, _, _ := twoSlideDeck(t)
	read := func() string {
		root := t.TempDir()
		if _, err := Build(BuildOptions{Source: deck, Pack: "brand", OutRoot: root}); err != nil {
			t.Fatal(err)
		}
		var sb strings.Builder
		ents, _ := os.ReadDir(filepath.Join(root, "brand"))
		for _, e := range ents {
			b, _ := os.ReadFile(filepath.Join(root, "brand", e.Name()))
			sb.WriteString(e.Name() + ":" + sha(b) + "\n")
		}
		return sb.String()
	}
	if a, b := read(), read(); a != b {
		t.Errorf("two builds differ:\n%s\n%s", a, b)
	}
}

func TestBuildSkipUnlistedAndBadSidecarNames(t *testing.T) {
	deck, wide, tall := twoSlideDeck(t)
	meta := filepath.Join(t.TempDir(), "meta.json")
	body := `{"` + sha(wide) + `": {"name":"../../escape"},"` + sha(tall) + `": {"name":"ok-name"}}`
	if err := os.WriteFile(meta, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	res, err := Build(BuildOptions{Source: deck, Pack: "brand", Meta: meta, OutRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, im := range res.Images {
		names[im.Name] = true
	}
	if !names["ok-name"] || names["../../escape"] || len(res.Images) != 2 {
		t.Errorf("names = %v", names)
	}
	if len(res.Warnings) == 0 || !strings.Contains(strings.Join(res.Warnings, ";"), "not a valid image name") {
		t.Errorf("bad sidecar name not warned: %v", res.Warnings)
	}
	// nothing was written outside <root>/brand
	if _, err := os.Stat(filepath.Join(root, "escape.jpg")); err == nil {
		t.Error("wrote outside the pack directory")
	}

	only := filepath.Join(t.TempDir(), "only.json")
	if err := os.WriteFile(only, []byte(`{"`+sha(tall)+`": {"name":"ok-name"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = Build(BuildOptions{Source: deck, Pack: "brand2", Meta: only, OutRoot: root, SkipUnlisted: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Images) != 1 || res.Images[0].Name != "ok-name" {
		t.Errorf("SkipUnlisted kept %+v", res.Images)
	}
}

// A relationship pointing out of the package, or at a member that is not
// there, never reads outside the archive and never fails the build.
func TestBuildHostileRelationshipTargets(t *testing.T) {
	pres := `<p:presentation ` + nsP + `><p:sldIdLst><p:sldId id="256" r:id="rId1"/></p:sldIdLst></p:presentation>`
	deck := writeDeck(t, map[string][]byte{
		"ppt/presentation.xml":            []byte(pres),
		"ppt/_rels/presentation.xml.rels": []byte(relsXML([2]string{"rId1", "slides/slide1.xml"})),
		"ppt/slides/slide1.xml":           []byte(slideXML(picXML("rId1", ""), picXML("rId2", ""), picXML("rId3", ""))),
		"ppt/slides/_rels/slide1.xml.rels": []byte(relsXML(
			[2]string{"rId1", "../../../etc/passwd.png"}, [2]string{"rId2", "/../x.png"}, [2]string{"rId3", "../media/missing.png"})),
	})
	root := t.TempDir()
	res, err := Build(BuildOptions{Source: deck, Pack: "brand", OutRoot: root})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Images) != 0 {
		t.Errorf("hostile targets produced images: %+v", res.Images)
	}
}

func TestBuildRejectsBadInput(t *testing.T) {
	deck, _, _ := twoSlideDeck(t)
	if _, err := Build(BuildOptions{Source: deck, Pack: "X", OutRoot: t.TempDir()}); err == nil {
		t.Error("an invalid pack name must be refused")
	}
	if _, err := Build(BuildOptions{Source: deck, Pack: "brand"}); err == nil {
		t.Error("a missing output root must be refused")
	}
	notZip := filepath.Join(t.TempDir(), "x.pptx")
	if err := os.WriteFile(notZip, []byte("nope"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Build(BuildOptions{Source: notZip, Pack: "brand", OutRoot: t.TempDir()}); err == nil {
		t.Error("a non-zip source must be refused")
	}
}

func TestAspectString(t *testing.T) {
	for _, c := range []struct {
		w, h int
		want string
	}{{1920, 1080, "16:9"}, {1920, 1081, "16:9"}, {1000, 1000, "1:1"}, {400, 300, "4:3"}, {1500, 1000, "3:2"}, {300, 100, "3:1"}} {
		if got := aspectString(c.w, c.h); got != c.want {
			t.Errorf("aspectString(%d,%d) = %s, want %s", c.w, c.h, got, c.want)
		}
	}
}
