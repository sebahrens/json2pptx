package template

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"
)

const (
	artW = int64(12192000)
	artH = int64(6858000)
)

// artLayout is the ms-ion-boardroom cover shape: one slide-sized group holding
// a blip rectangle and a white freeform frame with a rectangular hole, and a
// title placeholder above it.
const artLayout = `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:spTree>
<p:grpSp><p:nvGrpSpPr><p:cNvPr id="7" name="Group 6"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/><a:chOff x="0" y="0"/><a:chExt cx="12192000" cy="6858000"/></a:xfrm></p:grpSpPr>
<p:sp><p:nvSpPr><p:cNvPr id="9" name="Rectangle 8"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:blipFill><a:blip r:embed="rId2"><a:duotone><a:srgbClr val="1A1030"/><a:srgbClr val="5A3A80"/></a:duotone></a:blip><a:stretch><a:fillRect/></a:stretch></a:blipFill></p:spPr></p:sp>
<p:sp><p:nvSpPr><p:cNvPr id="10" name="Freeform 5"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="1587"/><a:ext cx="12192000" cy="6856413"/></a:xfrm><a:custGeom><a:avLst/><a:gdLst/><a:ahLst/><a:cxnLst/><a:rect l="0" t="0" r="r" b="b"/><a:pathLst><a:path w="15356" h="8638"><a:moveTo><a:pt x="0" y="0"/></a:moveTo><a:lnTo><a:pt x="0" y="8638"/></a:lnTo><a:lnTo><a:pt x="15356" y="8638"/></a:lnTo><a:lnTo><a:pt x="15356" y="0"/></a:lnTo><a:lnTo><a:pt x="0" y="0"/></a:lnTo><a:close/><a:moveTo><a:pt x="14748" y="8038"/></a:moveTo><a:lnTo><a:pt x="600" y="8038"/></a:lnTo><a:lnTo><a:pt x="600" y="592"/></a:lnTo><a:lnTo><a:pt x="14748" y="592"/></a:lnTo><a:lnTo><a:pt x="14748" y="8038"/></a:lnTo><a:close/></a:path></a:pathLst></a:custGeom><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></p:spPr></p:sp>
</p:grpSp>
<p:sp><p:nvSpPr><p:cNvPr id="2" name="title"/><p:cNvSpPr/><p:nvPr><p:ph type="ctrTitle"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="1154955" y="2099733"/><a:ext cx="8825658" cy="2677648"/></a:xfrm></p:spPr></p:sp>
</p:spTree></p:cSld></p:sldLayout>`

const artMaster = `<p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree></p:spTree></p:cSld></p:sldMaster>`

// artRead serves the layout's relationships and a flat mid-grey picture.
func artRead(t *testing.T) func(string) ([]byte, error) {
	t.Helper()
	img := image.NewGray(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			img.SetGray(x, y, color.Gray{Y: 128})
		}
	}
	var png1 bytes.Buffer
	if err := png.Encode(&png1, img); err != nil {
		t.Fatal(err)
	}
	return func(p string) ([]byte, error) {
		switch p {
		case "ppt/slideLayouts/_rels/slideLayout1.xml.rels":
			return []byte(`<Relationships><Relationship Id="rId2" Type="image" Target="../media/image1.png"/></Relationships>`), nil
		case "ppt/media/image1.png":
			return png1.Bytes(), nil
		}
		return nil, bytes.ErrTooLarge
	}
}

func newArt(t *testing.T, layout string) *LayoutArt {
	t.Helper()
	return NewLayoutArt([]byte(layout), []byte(artMaster), "ppt/slideLayouts/slideLayout1.xml", "ppt/slideMasters/slideMaster1.xml", artRead(t), nil, artW, artH)
}

func TestLayoutArtFrameHoleShowsThePicture(t *testing.T) {
	art := newArt(t, artLayout)
	if !art.HasArt() {
		t.Fatal("a slide-sized group of shapes must be recognised as covering")
	}
	// Inside the hole: the duotone picture, a dark purple, not the white page.
	tone, ok := art.ToneUnder(1_000_000, 1_000_000, 4_000_000, 300_000)
	if !ok {
		t.Fatal("a frame inside the hole is on the picture and must resolve")
	}
	if l := tone.Mean.Luminance(); l > 0.2 {
		t.Errorf("mean luminance under the hole = %.2f, want a dark purple (the picture), not the white frame", l)
	}
}

func TestLayoutArtWhiteFrameCoversThePicture(t *testing.T) {
	art := newArt(t, artLayout)
	// The outer margin is the white freeform, which is above the picture.
	tone, ok := art.ToneUnder(50_000, 3_000_000, 200_000, 200_000)
	if !ok {
		t.Fatal("a frame in the white margin must resolve to the freeform")
	}
	if l := tone.Mean.Luminance(); l < 0.95 {
		t.Errorf("mean luminance on the white frame = %.2f, want white", l)
	}
}

func TestLayoutArtUnknownWhenNothingModelledCovers(t *testing.T) {
	// A layout with no slide-covering group is not this model's business.
	plain := `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree><p:sp><p:nvSpPr><p:cNvPr id="3" name="Band"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1000000" cy="1000000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></p:spPr></p:sp></p:spTree></p:cSld></p:sldLayout>`
	art := newArt(t, plain)
	if art.HasArt() {
		t.Error("a small standalone shape is not a covering group")
	}
	if _, ok := art.ToneUnder(0, 0, 500_000, 200_000); ok {
		t.Error("a layout without covering group art must answer unknown so callers keep their page-colour judgement")
	}
}

func TestLayoutArtCurvedTopShapeIsUnknown(t *testing.T) {
	curved := artLayout
	// Replace the frame's straight segments by a curve: the model cannot say
	// where it paints, so it must not guess.
	curved = replaceOnce(curved, `<a:lnTo><a:pt x="15356" y="8638"/></a:lnTo>`, `<a:cubicBezTo><a:pt x="1" y="1"/><a:pt x="2" y="2"/><a:pt x="15356" y="8638"/></a:cubicBezTo>`)
	art := newArt(t, curved)
	if _, ok := art.ToneUnder(1_000_000, 1_000_000, 4_000_000, 300_000); ok {
		t.Error("a curved freeform above the picture is unmodelled: the answer must be unknown")
	}
}

func replaceOnce(s, old, repl string) string {
	i := strings.Index(s, old)
	if i < 0 {
		return s
	}
	return s[:i] + repl + s[i+len(old):]
}

// A picture the layout draws straight into its shape tree, slide-sized and
// carrying the empty <a:alphaModFix/> design-tool exports write on every
// picture, is the slide's artwork (go-slide-creator-xznqg).
func TestLayoutArtDirectFullBleedPictureIsMeasured(t *testing.T) {
	pic := `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:spTree>` +
		`<p:pic><p:nvPicPr><p:cNvPr id="9" name="Photo"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId2"><a:alphaModFix/></a:blip><a:stretch/></p:blipFill><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>` +
		`</p:spTree></p:cSld></p:sldLayout>`
	art := newArt(t, pic)
	if !art.HasArt() {
		t.Fatal("a slide-sized picture is the layout's artwork")
	}
	tone, ok := art.ToneUnder(1_000_000, 500_000, 4_000_000, 500_000)
	if !ok {
		t.Fatal("a frame over the picture must resolve to its tone")
	}
	if l := tone.Mean.Luminance(); l < 0.1 || l > 0.4 {
		t.Errorf("mean luminance %.2f, want the mid-grey picture", l)
	}
	// A translucent picture is still not measured.
	translucent := strings.Replace(pic, "<a:alphaModFix/>", `<a:alphaModFix amt="40000"/>`, 1)
	if _, ok := newArt(t, translucent).ToneUnder(1_000_000, 500_000, 4_000_000, 500_000); ok {
		t.Error("a see-through picture must stay unknown")
	}
}
