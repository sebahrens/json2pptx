package template

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

var groundTheme = []types.ThemeColor{{Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk1", RGB: "#000000"}}

const groundW, groundH = 9144000, 6858000

func groundPart(shapes string) []byte {
	return []byte(`<p:sldMaster><p:cSld><p:spTree>` + shapes + `</p:spTree></p:cSld></p:sldMaster>`)
}

func groundShape(x, y, cx, cy, geom, fill string) string {
	return `<p:sp><p:nvSpPr><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="` + x + `" y="` + y + `"/><a:ext cx="` + cx + `" cy="` + cy + `"/></a:xfrm><a:prstGeom prst="` + geom + `"/>` + fill + `</p:spPr></p:sp>`
}

const (
	darkGradient = `<a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="000032"/></a:gs><a:gs pos="100000"><a:srgbClr val="400040"/></a:gs></a:gsLst><a:lin ang="5400000"/></a:gradFill>`
	navyPattern  = `<a:pattFill prst="lgGrid"><a:fgClr><a:srgbClr val="002060"/></a:fgClr><a:bgClr><a:srgbClr val="204080"/></a:bgClr></a:pattFill>`
	faintWhite   = `<a:solidFill><a:srgbClr val="FFFFFF"><a:alpha val="20000"/></a:srgbClr></a:solidFill>`
)

func TestGroundGradientShape(t *testing.T) {
	// Covers three quarters of the slide, so no full-bleed rule sees it.
	master := groundPart(groundShape("0", "0", "9144000", "5143500", "rect", darkGradient) +
		groundShape("500000", "500000", "300000", "300000", "ellipse", faintWhite))
	g := NewGround([]byte(`<p:sldLayout><p:cSld><p:spTree/></p:cSld></p:sldLayout>`), master, "", "", nil, groundTheme, groundW, groundH)
	tone, ok := g.Under(400000, 300000, 8000000, 1000000)
	if !ok || tone.Color.Luminance() > 0.05 {
		t.Fatalf("under title: ok=%v tone=%s, want dark despite the small circle", ok, tone.Color.Hex())
	}
	if below, ok := g.Under(0, 6000000, 9144000, 500000); !ok || below.Color.Hex() != "#FFFFFF" {
		t.Errorf("under the gradient: ok=%v tone=%s, want the white page", ok, below.Color.Hex())
	}
	bands := SampleCanvasBands([]byte(`<p:sldLayout/>`), master, "", "", nil, groundTheme, groundW, groundH)
	if _, dark := DarkBandsHex(bands); !dark {
		t.Errorf("bands %v: want a dark page", bands)
	}
}

func TestGroundPatternBand(t *testing.T) {
	master := groundPart(groundShape("0", "0", "9144000", "1000000", "rect", navyPattern))
	g := NewGround([]byte(`<p:sldLayout/>`), master, "", "", nil, groundTheme, groundW, groundH)
	if tone, ok := g.Under(400000, 100000, 5000000, 700000); !ok || tone.Color.Luminance() > 0.1 {
		t.Errorf("on the band: ok=%v tone=%s", ok, tone.Color.Hex())
	}
	if tone, ok := g.Under(400000, 2000000, 5000000, 700000); !ok || tone.Color.Hex() != "#FFFFFF" {
		t.Errorf("below the band: ok=%v tone=%s", ok, tone.Color.Hex())
	}
	// A band is not the page.
	if bands := SampleCanvasBands([]byte(`<p:sldLayout/>`), master, "", "", nil, groundTheme, groundW, groundH); bands != nil {
		t.Errorf("bands = %v, want none", bands)
	}
}

func TestGroundPictureShape(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := range 8 {
		for y := range 8 {
			img.Set(x, y, color.RGBA{10, 20, 30, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	read := func(p string) ([]byte, error) {
		if p == "ppt/media/bg.png" {
			return buf.Bytes(), nil
		}
		return []byte(`<Relationships><Relationship Id="rId1" Target="../media/bg.png"/></Relationships>`), nil
	}
	layout := []byte(`<p:sldLayout><p:cSld><p:spTree><p:pic><p:nvPicPr><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId1"/></p:blipFill><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="9144000" cy="6858000"/></a:xfrm></p:spPr></p:pic></p:spTree></p:cSld></p:sldLayout>`)
	g := NewGround(layout, nil, "ppt/slideLayouts/slideLayout1.xml", "", read, groundTheme, groundW, groundH)
	tone, ok := g.Under(100000, 100000, 1000000, 1000000)
	if !ok || tone.Color.Hex() != "#0A141E" {
		t.Errorf("ok=%v tone=%s, want the picture's colour", ok, tone.Color.Hex())
	}
}
