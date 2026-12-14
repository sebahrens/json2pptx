package generator

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
)

// logoPNG is a 200x100 picture that draws only the rectangle x 20..180, y 10..50
// (transparent elsewhere).
func logoPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 200, 100))
	for y := 10; y < 50; y++ {
		for x := 20; x < 180; x++ {
			img.SetNRGBA(x, y, color.NRGBA{R: 1, G: 20, B: 81, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

const logoSVG = `<svg viewBox="0 0 200 100" xmlns="http://www.w3.org/2000/svg">` +
	`<rect x="0" y="0" width="200" height="100" fill="none"/>` +
	`<rect x="20" y="10" width="160" height="40" fill="#011451"/></svg>`

func near(a, b float64) bool { return math.Abs(a-b) < 0.03 }

func TestImageInkFractionsFindsTheDrawnPixels(t *testing.T) {
	for name, data := range map[string][]byte{"png": logoPNG(t), "svg": []byte(logoSVG)} {
		x0, y0, x1, y1, ok := imageInkFractions(data)
		if !ok || !near(x0, 0.1) || !near(y0, 0.1) || !near(x1, 0.9) || !near(y1, 0.5) {
			t.Errorf("%s: ink = (%.2f %.2f %.2f %.2f) ok=%v, want (0.10 0.10 0.90 0.50)", name, x0, y0, x1, y1, ok)
		}
	}
	opaque := image.NewRGBA(image.Rect(0, 0, 10, 10))
	for i := range opaque.Pix {
		opaque.Pix[i] = 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, opaque); err != nil {
		t.Fatal(err)
	}
	if _, _, _, _, ok := imageInkFractions(buf.Bytes()); ok {
		t.Error("an opaque picture has no transparent margin to trim")
	}
}

// A logo exported with a transparent margin is crossed only where its pixels
// are: content that stops short of the ink raises nothing, content that reaches
// the ink still does.
func TestChromeCrossingJudgesAPictureByItsInk(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.slideWidth, ctx.slideHeight = 12192000, 6858000
	ctx.syntheticFiles = map[string][]byte{
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId9" Type="x/image" Target="../media/logo.png"/></Relationships>`),
		"ppt/media/logo.png": logoPNG(t),
	}
	// The picture frame is 2in x 1in at the slide origin: ink to 0.5in down.
	const in = 914400
	frame := transformXML{Offset: offsetXML{X: 0, Y: 0}, Extent: extentXML{CX: 2 * in, CY: in}}
	art := []footerObstacle{{name: "Logo", kind: footerArtPictureKind, box: frame, embed: "rId9"}}
	ctx.trimPictureArtToInk(art, "ppt/slideMasters/slideMaster1.xml")
	if art[0].outline == nil {
		t.Fatal("the picture was not trimmed to its ink")
	}
	below := footerObstacle{name: "Row", kind: footerArtFill, box: transformXML{Offset: offsetXML{X: in / 2, Y: in * 6 / 10}, Extent: extentXML{CX: 4 * in, CY: in}}}
	if c, ok := ctx.artworkCrossing(below, art[0], "shape"); ok {
		t.Errorf("content under the ink (y 0.6in, ink ends 0.5in) crossed it: %+v", c)
	}
	over := footerObstacle{name: "Row", kind: footerArtFill, box: transformXML{Offset: offsetXML{X: in / 2, Y: in * 3 / 10}, Extent: extentXML{CX: 4 * in, CY: in}}}
	if _, ok := ctx.artworkCrossing(over, art[0], "shape"); !ok {
		t.Error("content over the ink raised no crossing")
	}
	// Without the trim the bounding box would have flagged the first one.
	plain := footerObstacle{name: "Logo", kind: footerArtPictureKind, box: frame}
	if _, ok := ctx.artworkCrossing(below, plain, "shape"); !ok {
		t.Error("control: the untrimmed frame should cross")
	}
}

func TestTrimPictureArtKeepsFramesItCannotMeasure(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.syntheticFiles = map[string][]byte{
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": []byte(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="x/image" Target="../media/logo.png"/></Relationships>`),
		"ppt/media/logo.png": logoPNG(t),
	}
	box := transformXML{Extent: extentXML{CX: 1000, CY: 500}}
	rot := box
	rot.Rot = 5400000
	flip := box
	flip.FlipH = true
	art := []footerObstacle{
		{kind: footerArtPictureKind, box: rot, embed: "rId1"},
		{kind: footerArtPictureKind, box: flip, embed: "rId1"},
		{kind: footerArtPictureKind, box: box, embed: "rId1", cropped: true},
		{kind: footerArtPictureKind, box: box, embed: "rId404"},
		{kind: footerArtPictureKind, box: box},
	}
	ctx.trimPictureArtToInk(art, "ppt/slideLayouts/slideLayout1.xml")
	for i, o := range art {
		if o.outline != nil {
			t.Errorf("picture %d was trimmed but cannot be measured faithfully", i)
		}
	}
}
