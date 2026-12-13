package template

import (
	"strconv"
	"strings"
	"testing"
)

// artGroup wraps shapes in a slide-covering group over a white rectangle, the
// shape of a layout whose artwork is a group.
func artGroup(shapes string) string {
	const open = `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><p:cSld><p:spTree>
<p:grpSp><p:nvGrpSpPr><p:cNvPr id="7" name="Group"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/><a:chOff x="0" y="0"/><a:chExt cx="12192000" cy="6858000"/></a:xfrm></p:grpSpPr>
<p:sp><p:nvSpPr><p:cNvPr id="9" name="White"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></p:spPr></p:sp>`
	return open + shapes + `</p:grpSp></p:spTree></p:cSld></p:sldLayout>`
}

func artRect(name, geom, fill string, x, y, cx, cy int) string {
	n := strconv.Itoa
	return `<p:sp><p:nvSpPr><p:cNvPr id="12" name="` + name + `"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="` + n(x) + `" y="` + n(y) + `"/><a:ext cx="` + n(cx) + `" cy="` + n(cy) + `"/></a:xfrm><a:prstGeom prst="` + geom + `"><a:avLst/></a:prstGeom>` + fill + `</p:spPr></p:sp>`
}

// A gradient is read where the frame is on it, not as the mean of its stops
// (go-slide-creator-cg5w9).
func TestLayoutArtGradientIsSampledAtTheFrame(t *testing.T) {
	grad := `<a:gradFill><a:gsLst><a:gs pos="0"><a:srgbClr val="101010"/></a:gs><a:gs pos="100000"><a:srgbClr val="FFFFFF"/></a:gs></a:gsLst><a:lin ang="0" scaled="0"/></a:gradFill>`
	art := newArt(t, artGroup(artRect("Grad", "rect", grad, 0, 0, int(artW), int(artH))))
	dark, ok := art.ToneUnder(100_000, 500_000, 1_000_000, 300_000)
	if !ok {
		t.Fatal("a frame wholly on the gradient must resolve")
	}
	if dark.Mean.Luminance() > 0.1 || dark.LightLum > 0.15 {
		t.Errorf("frame at the dark end: mean lum %.2f, light lum %.2f; want dark, not the mean of both ends", dark.Mean.Luminance(), dark.LightLum)
	}
	light, _ := art.ToneUnder(11_000_000, 500_000, 1_000_000, 300_000)
	if light.Mean.Luminance() < 0.7 || light.DarkLum < 0.5 {
		t.Errorf("frame at the light end: mean lum %.2f, dark lum %.2f; want light", light.Mean.Luminance(), light.DarkLum)
	}
	wide, ok := art.ToneUnder(500_000, 500_000, 11_000_000, 300_000)
	if !ok || wide.DarkLum > 0.1 || wide.LightLum < 0.8 {
		t.Errorf("a frame spanning the whole gradient must report both ends: dark %.2f light %.2f ok=%v", wide.DarkLum, wide.LightLum, ok)
	}
	// Direction: a vertical gradient is uniform along x.
	v := newArt(t, artGroup(artRect("Grad", "rect", strings.Replace(grad, `ang="0"`, `ang="5400000"`, 1), 0, 0, int(artW), int(artH))))
	top, _ := v.ToneUnder(100_000, 100_000, 1_000_000, 300_000)
	bottom, _ := v.ToneUnder(100_000, 6_300_000, 1_000_000, 300_000)
	if top.Mean.Luminance() > 0.1 || bottom.Mean.Luminance() < 0.7 {
		t.Errorf("vertical gradient: top lum %.2f, bottom lum %.2f", top.Mean.Luminance(), bottom.Mean.Luminance())
	}
}

// What the model does not measure is unknown, whatever its size or opacity
// (go-slide-creator-dxgro).
func TestLayoutArtUnmodelledTopShapesAreUnknown(t *testing.T) {
	frame := func(a *LayoutArt) bool { _, ok := a.ToneUnder(1_000_000, 500_000, 4_000_000, 300_000); return ok }
	black := func(alpha string) string {
		return `<a:solidFill><a:srgbClr val="000000">` + alpha + `</a:srgbClr></a:solidFill>`
	}
	pic := `<p:pic><p:nvPicPr><p:cNvPr id="11" name="Photo"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr><p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="3000000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`
	cases := []struct {
		name, shapes string
		known        bool
	}{
		{"no shape on top", "", true},
		{"90% opaque panel", artRect("Panel", "rect", black(`<a:alpha val="90000"/>`), 0, 0, int(artW), 3_000_000), false},
		{"50% opaque panel", artRect("Panel", "rect", black(`<a:alpha val="50000"/>`), 0, 0, int(artW), 3_000_000), false},
		{"faint glow", artRect("Glow", "rect", black(`<a:alpha val="5000"/>`), 0, 0, int(artW), 3_000_000), true},
		{"small ellipse under the frame", artRect("Disc", "ellipse", black(""), 1_000_000, 300_000, 2_400_000, 1_000_000), false},
		{"small ellipse elsewhere", artRect("Disc", "ellipse", black(""), 8_000_000, 5_000_000, 600_000, 600_000), true},
	}
	for _, c := range cases {
		if got := frame(newArt(t, artGroup(c.shapes))); got != c.known {
			t.Errorf("%s: resolved=%v, want %v", c.name, got, c.known)
		}
	}
	// A picture on top is read, not skipped: the flat mid-grey served by artRead.
	tone, ok := newArt(t, artGroup(pic)).ToneUnder(1_000_000, 500_000, 4_000_000, 300_000)
	if !ok {
		t.Fatal("a plain p:pic on top must be read, not ignored or lost")
	}
	if l := tone.Mean.Luminance(); l < 0.15 || l > 0.30 {
		t.Errorf("mean lum under a mid-grey picture = %.2f, want about 0.22, not the white under it", l)
	}
	// A picture the model cannot read (rotated, an outline, see-through) is unknown.
	for name, bad := range map[string]string{
		"rotated":      strings.Replace(pic, `<a:xfrm>`, `<a:xfrm rot="600000">`, 1),
		"ellipse":      strings.Replace(pic, `prst="rect"`, `prst="ellipse"`, 1),
		"transparency": strings.Replace(pic, `<a:blip r:embed="rId2"/>`, `<a:blip r:embed="rId2"><a:alphaModFix amt="50000"/></a:blip>`, 1),
	} {
		if frame(newArt(t, artGroup(bad))) {
			t.Errorf("%s picture on top must be unknown", name)
		}
	}
	// A table on top is unknown too.
	table := `<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="13" name="T"/><p:cNvGraphicFramePr/><p:nvPr/></p:nvGraphicFramePr><p:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="3000000"/></p:xfrm></p:graphicFrame>`
	if frame(newArt(t, artGroup(table))) {
		t.Error("a table frame on top must be unknown")
	}
}
