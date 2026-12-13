package template

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// softPhoto draws something photograph-like without any hard edge: a few
// overlapping smooth blobs of different brightness and hue (hills in mist, a
// sky with a glider). It is a generated fixture; no template picture is used.
func softPhoto(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			fx, fy := float64(x)/float64(w), float64(y)/float64(h)
			v := 150 + 55*math.Sin(fx*7+1.3)*math.Cos(fy*5+0.4) + 40*math.Sin((fx+fy)*11) + 30*math.Cos(fx*17-fy*13)
			v = math.Max(20, math.Min(235, v))
			img.Set(x, y, color.RGBA{uint8(v), uint8(v*0.92 + 8), uint8(v*0.85 + 18), 255})
		}
	}
	return img
}

func TestPhotoStatsSeparatesPhotographsFromBrandBackgrounds(t *testing.T) {
	flat := fillImage(320, 180, color.RGBA{250, 220, 0, 255})

	twoTone := fillImage(320, 180, color.RGBA{20, 40, 90, 255})
	for y := 0; y < 180; y++ {
		for x := 160; x < 320; x++ {
			twoTone.Set(x, y, color.RGBA{230, 235, 245, 255})
		}
	}

	vertical := image.NewRGBA(image.Rect(0, 0, 320, 180))
	diagonal := image.NewRGBA(image.Rect(0, 0, 320, 180))
	for y := 0; y < 180; y++ {
		for x := 0; x < 320; x++ {
			v := uint8(20 + y*200/179)
			vertical.Set(x, y, color.RGBA{v, v, 140, 255})
			d := uint8(20 + (x*180/319+y)*200/359)
			diagonal.Set(x, y, color.RGBA{d, d, 140, 255})
		}
	}

	footerBand := fillImage(320, 180, color.RGBA{245, 245, 245, 255})
	for y := 150; y < 180; y++ {
		for x := 0; x < 320; x++ {
			footerBand.Set(x, y, color.RGBA{0, 90, 200, 255})
		}
	}

	for name, img := range map[string]*image.RGBA{"flat": flat, "two-tone split": twoTone, "vertical gradient": vertical, "diagonal gradient": diagonal, "footer band": footerBand} {
		res, tones := photoStats(img)
		if res >= busyPhotoResidual && tones >= busyPhotoTones {
			t.Errorf("%s: residual %.1f, %d tones: read as a photograph, want a plain background", name, res, tones)
		}
	}

	res, tones := photoStats(softPhoto(320, 180))
	if res < busyPhotoResidual || tones < busyPhotoTones {
		t.Errorf("soft photo: residual %.1f, %d tones, want a photograph", res, tones)
	}
	// The edge measure alone misses it: that is why the second criterion exists.
	if far, edge := busyStats(softPhoto(320, 180)); far >= busyPictureFar && edge >= busyPictureEdge {
		t.Logf("the soft photo is already busy by edges (far %.2f edge %.3f); the fixture is not soft enough to prove the new criterion", far, edge)
		t.Fail()
	}
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// A photograph drawn as a picture shape across the slide behind the content
// makes the layout busy, on the layout or on the master; a flat or two-tone
// picture does not; a layout panel that covers the master picture hides it
// (go-slide-creator-ral9v).
func TestLayoutBusyBackgroundSeesBackdropPhotographs(t *testing.T) {
	const (
		w, h  = int64(12192000), int64(6858000)
		nsDec = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	)
	pic := fmt.Sprintf(`<p:pic><p:nvPicPr><p:cNvPr id="7" name="Backdrop"/><p:cNvPicPr/><p:nvPr userDrawn="1"/></p:nvPicPr><p:blipFill><a:blip r:embed="rId9"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`, w, h*9/10)
	panel := func(alpha string) string {
		return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="8" name="Panel"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="FFFFFF">%s</a:srgbClr></a:solidFill></p:spPr></p:sp>`, w, h, alpha)
	}
	part := func(root, shapes string) []byte {
		return []byte(fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><%s %s><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>%s</p:spTree></p:cSld></%s>`, root, nsDec, shapes, root))
	}
	rels := func(target string) []byte {
		return []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/` + target + `"/></Relationships>`)
	}
	photo := encodePNG(t, softPhoto(640, 360))
	flat := encodePNG(t, fillImage(640, 360, color.RGBA{20, 40, 90, 255}))

	for _, tc := range []struct {
		name        string
		where       string // part that carries the picture
		media       []byte
		layoutExtra string // shapes drawn on the layout after the master's
		want        bool
	}{
		{"photo on the layout", "layout", photo, "", true},
		{"photo on the master", "master", photo, "", true},
		{"flat picture on the layout", "layout", flat, "", false},
		{"flat picture on the master", "master", flat, "", false},
		{"master photo under an opaque panel", "master", photo, panel(""), false},
		{"master photo under a half-opaque scrim", "master", photo, panel(`<a:alpha val="53000"/>`), false},
		{"master photo under a faint scrim", "master", photo, panel(`<a:alpha val="20000"/>`), true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := testutil.BlankTemplate(t, testutil.BlankTemplateOptions{})
			r, err := OpenTemplate(base)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = r.Close() }()
			layout := part("p:sldLayout", tc.layoutExtra)
			master := part("p:sldMaster", "")
			parts := map[string][]byte{"ppt/media/photo.png": tc.media}
			if tc.where == "layout" {
				layout = part("p:sldLayout", pic+tc.layoutExtra)
				parts["ppt/slideLayouts/_rels/slideLayout1.xml.rels"] = rels("photo.png")
			} else {
				master = part("p:sldMaster", pic)
				parts["ppt/slideMasters/_rels/slideMaster1.xml.rels"] = rels("photo.png")
			}
			parts["ppt/slideLayouts/slideLayout1.xml"] = layout
			parts["ppt/slideMasters/slideMaster1.xml"] = master
			ro := r.WithOverlay(parts)
			got := ro.layoutBusyBackground("ppt/slideLayouts/slideLayout1.xml", layout, "ppt/slideMasters/slideMaster1.xml", master, true, w, h)
			if got != tc.want {
				t.Errorf("busy = %v, want %v", got, tc.want)
			}
		})
	}
}
