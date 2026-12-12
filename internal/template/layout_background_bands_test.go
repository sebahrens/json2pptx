package template

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

func bandColors() []types.ThemeColor {
	return []types.ThemeColor{{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "dk2", RGB: "#102040"}, {Name: "lt2", RGB: "#EEEEEE"}, {Name: "accent1", RGB: "#2D5175"}}
}

const bandMaster = `<p:sldMaster><p:cSld><p:spTree/></p:cSld><p:clrMap bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2"/></p:sldMaster>`

func lum(t *testing.T, hex string) float64 {
	t.Helper()
	c, err := svggen.ParseColor(hex)
	if err != nil {
		t.Fatal(err)
	}
	return c.Luminance()
}

// A vertical gradient from light to dark is measured band by band: the top
// bands hold the light stop, the bottom ones the dark stop.
func TestSampleBackgroundBandsGradient(t *testing.T) {
	layout := `<p:sldLayout><p:cSld><p:bg><p:bgPr><a:gradFill><a:gsLst>` +
		`<a:gs pos="0"><a:srgbClr val="DDEEFF"/></a:gs><a:gs pos="100000"><a:srgbClr val="001020"/></a:gs></a:gsLst>` +
		`<a:lin ang="5400000"/></a:gradFill></p:bgPr></p:bg><p:spTree/></p:cSld></p:sldLayout>`
	bands := SampleBackgroundBands([]byte(layout), []byte(bandMaster), "ppt/slideMasters/slideMaster1.xml", nil, bandColors())
	if len(bands) != BackgroundBandCount {
		t.Fatalf("got %d bands, want %d", len(bands), BackgroundBandCount)
	}
	if top, bottom := lum(t, bands[0].Light), lum(t, bands[len(bands)-1].Light); top <= bottom+0.3 {
		t.Errorf("light tone should fall from the top (%.2f) to the bottom (%.2f)", top, bottom)
	}
	if lum(t, bands[len(bands)-1].Light) > 0.05 {
		t.Errorf("the bottom band is the dark stop: %v", bands[len(bands)-1])
	}
}

// A theme picture fill is sampled pixel by pixel through its duotone: a flat
// mid-grey image under a navy-to-teal duotone gives that duotone's mid tone.
func TestSampleBackgroundBandsPictureThroughDuotone(t *testing.T) {
	img := image.NewGray(image.Rect(0, 0, 32, 32))
	for y := 0; y < 32; y++ {
		for x := 0; x < 32; x++ {
			img.SetGray(x, y, color.Gray{Y: 0})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	theme := `<a:theme><a:themeElements><a:fmtScheme><a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill>` +
		`<a:gradFill><a:gsLst><a:gs pos="0"><a:schemeClr val="phClr"/></a:gs></a:gsLst></a:gradFill>` +
		`<a:blipFill><a:blip r:embed="rId1"><a:duotone><a:srgbClr val="102030"/><a:srgbClr val="DDEEFF"/></a:duotone></a:blip></a:blipFill>` +
		`</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
	files := map[string][]byte{
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": []byte(`<Relationships><Relationship Id="rId1" Type="x/theme" Target="../theme/theme1.xml"/></Relationships>`),
		"ppt/theme/theme1.xml":                         []byte(theme),
		"ppt/theme/_rels/theme1.xml.rels":              []byte(`<Relationships><Relationship Id="rId1" Type="x/image" Target="../media/image1.png"/></Relationships>`),
		"ppt/media/image1.png":                         buf.Bytes(),
	}
	read := func(p string) ([]byte, error) {
		if b, ok := files[p]; ok {
			return b, nil
		}
		return nil, fmt.Errorf("no %s", p)
	}
	layout := `<p:sldLayout><p:cSld><p:bg><p:bgRef idx="1003"><a:schemeClr val="bg2"/></p:bgRef></p:bg><p:spTree/></p:cSld></p:sldLayout>`
	bands := SampleBackgroundBands([]byte(layout), []byte(bandMaster), "ppt/slideMasters/slideMaster1.xml", read, bandColors())
	if len(bands) != BackgroundBandCount {
		t.Fatalf("got %d bands, want %d", len(bands), BackgroundBandCount)
	}
	// A black image maps to the duotone's first colour, #102030.
	if got := bands[3].Light; got != "#102030" {
		t.Errorf("black picture through the duotone = %s, want #102030", got)
	}
}

// A solid background, or none, has no bands.
func TestSampleBackgroundBandsSolidIsNil(t *testing.T) {
	solid := `<p:sldLayout><p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="112233"/></a:solidFill></p:bgPr></p:bg><p:spTree/></p:cSld></p:sldLayout>`
	if b := SampleBackgroundBands([]byte(solid), []byte(bandMaster), "ppt/slideMasters/slideMaster1.xml", nil, bandColors()); b != nil {
		t.Errorf("solid background has bands: %v", b)
	}
}
