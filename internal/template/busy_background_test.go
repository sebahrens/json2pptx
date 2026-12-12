package template

import (
	"archive/zip"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func fillImage(w, h int, c color.RGBA) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, c)
		}
	}
	return img
}

func TestBusyStatsSeparatesFlatGradientAndBusyPictures(t *testing.T) {
	flat := fillImage(320, 180, color.RGBA{250, 220, 0, 255})
	// Art confined to the bottom edge is not the content area's business.
	for y := 150; y < 180; y++ {
		for x := 0; x < 320; x++ {
			flat.Set(x, y, color.RGBA{0, 90, 200, 255})
		}
	}
	far, edge := busyStats(flat)
	if far >= busyPictureFar || edge >= busyPictureEdge {
		t.Errorf("flat picture with a bottom block: far=%.2f edge=%.3f, want not busy", far, edge)
	}

	gradient := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			gradient.Set(x, y, color.RGBA{uint8(x * 255 / 319), 40, 120, 255})
		}
	}
	far, edge = busyStats(gradient)
	if far < busyPictureFar || edge >= busyPictureEdge {
		t.Errorf("smooth gradient: far=%.2f edge=%.3f, want far but edge-free (not busy)", far, edge)
	}

	// A checker of 4px cells: colour changes everywhere, across the content area.
	busy := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			if (x/4+y/4)%2 == 0 {
				busy.Set(x, y, color.RGBA{250, 40, 120, 255})
			} else {
				busy.Set(x, y, color.RGBA{20, 200, 220, 255})
			}
		}
	}
	far, edge = busyStats(busy)
	if far < busyPictureFar || edge < busyPictureEdge {
		t.Errorf("checker picture: far=%.2f edge=%.3f, want busy", far, edge)
	}
}

func TestArtCoverageCountsTheUnionAndSkipsBackdrops(t *testing.T) {
	const w, h = int64(9144000), int64(5143500)
	quarter := types.DecorRegion{X: 0, Y: 0, Width: w / 2, Height: h / 2}
	if got := artCoverage([]types.DecorRegion{quarter}, w, h); got < 0.24 || got > 0.27 {
		t.Errorf("one quarter: coverage %.3f", got)
	}
	// The same region twice, and one half off the slide, count once / clipped.
	off := types.DecorRegion{X: -w / 4, Y: 0, Width: w / 2, Height: h / 2}
	if got := artCoverage([]types.DecorRegion{quarter, quarter, off}, w, h); got < 0.24 || got > 0.27 {
		t.Errorf("overlap and clip: coverage %.3f", got)
	}
	backdrop := types.DecorRegion{X: 0, Y: 0, Width: w, Height: h}
	if got := artCoverage([]types.DecorRegion{backdrop}, w, h); got != 0 {
		t.Errorf("a full-slide backdrop is not artwork: coverage %.3f", got)
	}
}

func TestBackgroundBlipReadsOnlyTheBackground(t *testing.T) {
	solid := []byte(`<p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></p:bgPr></p:bg><p:spTree><p:pic><p:blipFill><a:blip r:embed="rId2"/></p:blipFill></p:pic></p:spTree></p:cSld>`)
	if id := backgroundBlip(solid); id != nil {
		t.Errorf("a picture shape after a solid background is not the background: %q", id)
	}
	pic := []byte(`<p:cSld><p:bg><p:bgPr><a:blipFill><a:blip r:embed="rId7"/></a:blipFill></p:bgPr></p:bg></p:cSld>`)
	if id := backgroundBlip(pic); string(id) != "rId7" {
		t.Errorf("background blip = %q, want rId7", id)
	}
}

func TestParseArtRegionsKeepsPicturesAndPictureFilledShapes(t *testing.T) {
	xml := []byte(`<p:sld xmlns:p="p" xmlns:a="a"><p:cSld><p:spTree>
<p:sp><p:nvSpPr><p:cNvPr name="Cut-out"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="10" y="20"/><a:ext cx="300" cy="400"/></a:xfrm><a:blipFill/></p:spPr></p:sp>
<p:sp><p:nvSpPr><p:cNvPr name="Band"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="900" cy="100"/></a:xfrm><a:solidFill><a:srgbClr val="000000"/></a:solidFill></p:spPr></p:sp>
</p:spTree></p:cSld></p:sld>`)
	art, err := parseArtRegions(xml, "layout")
	if err != nil {
		t.Fatal(err)
	}
	if len(art) != 1 || art[0].Name != "Cut-out" {
		t.Fatalf("art regions = %+v, want only the picture-filled shape", art)
	}
	decor, err := parseDecorRegions(xml, "layout")
	if err != nil {
		t.Fatal(err)
	}
	if len(decor) != 1 || decor[0].Name != "Band" {
		t.Fatalf("decor regions = %+v, want the frame's reading unchanged (the solid band only)", decor)
	}
}

func TestReaderOverlayReplacesAndAddsParts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "t.pptx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range map[string]string{"ppt/a.xml": "old", "ppt/b.xml": "keep"} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	z, err := zip.OpenReader(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = z.Close() }()
	base := BorrowOpenZIP(path, z)
	over := base.WithOverlay(map[string][]byte{"ppt/a.xml": []byte("new"), "ppt/c.xml": []byte("added")})
	for name, want := range map[string]string{"ppt/a.xml": "new", "ppt/b.xml": "keep", "ppt/c.xml": "added"} {
		got, err := over.ReadFile(name)
		if err != nil || string(got) != want {
			t.Errorf("ReadFile(%s) = %q, %v; want %q", name, got, err, want)
		}
	}
	files, _ := over.ListFiles("ppt/*.xml")
	if len(files) != 3 {
		t.Errorf("ListFiles = %v, want the zip's two parts and the added one", files)
	}
	if got, _ := base.ReadFile("ppt/a.xml"); string(got) != "old" {
		t.Errorf("the original reader changed: %q", got)
	}
	if over.Hash() == base.Hash() {
		t.Error("an overlay must change the cache identity")
	}
	if base.WithOverlay(nil) != base {
		t.Error("no overlay returns the reader itself")
	}
}
