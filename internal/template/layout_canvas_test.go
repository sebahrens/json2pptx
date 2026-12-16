package template

import (
	"strconv"
	"testing"
)

func canvasLayout(shape string) []byte {
	return []byte(`<p:sldLayout xmlns:a="a" xmlns:p="p"><p:cSld><p:bg><p:bgPr><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></p:bgPr></p:bg><p:spTree><p:nvGrpSpPr/><p:grpSpPr/>` + shape + `</p:spTree></p:cSld></p:sldLayout>`)
}

func TestResolveCanvasFullBleedShape(t *testing.T) {
	const w, h = 12192000, 6858000
	rect := func(fill string, cx, cy int, extra string) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="r"/><p:cNvSpPr/><p:nvPr>` + extra + `</p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="` +
			strconv.Itoa(cx) + `" cy="` + strconv.Itoa(cy) + `"/></a:xfrm><a:prstGeom prst="rect"/>` + fill + `</p:spPr></p:sp>`
	}
	dark := `<a:solidFill><a:srgbClr val="101820"/></a:solidFill>`
	tests := []struct {
		name  string
		shape string
		w, h  int64
		kind  BackgroundDeclaration
		ref   string
	}{
		{"opaque full-bleed", rect(dark, w, h, ""), w, h, BackgroundSolid, "#101820"},
		{"dims unknown keeps bg", rect(dark, w, h, ""), 0, 0, BackgroundSolid, "bg1"},
		{"partial rect ignored", rect(dark, w/2, h, ""), w, h, BackgroundSolid, "bg1"},
		{"placeholder ignored", rect(dark, w, h, `<p:ph type="body"/>`), w, h, BackgroundSolid, "bg1"},
		{"alpha over plain page is solid", rect(`<a:solidFill><a:srgbClr val="101820"><a:alpha val="50000"/></a:srgbClr></a:solidFill>`, w, h, ""), w, h, BackgroundSolid, "#101820"},
		{"zero alpha is unknown", rect(`<a:solidFill><a:srgbClr val="101820"><a:alpha val="0"/></a:srgbClr></a:solidFill>`, w, h, ""), w, h, BackgroundUnknown, ""},
		{"gradient is unknown", rect(`<a:gradFill/>`, w, h, ""), w, h, BackgroundUnknown, ""},
		{"picture fill is unknown", rect(`<a:blipFill/>`, w, h, ""), w, h, BackgroundUnknown, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ResolveCanvas(canvasLayout(tc.shape), nil, tc.w, tc.h)
			if got.Kind != tc.kind || got.Ref != tc.ref {
				t.Errorf("got kind=%v ref=%q, want kind=%v ref=%q", got.Kind, got.Ref, tc.kind, tc.ref)
			}
		})
	}
}

func TestTranslucentCanvasNeedsPlainGround(t *testing.T) {
	const w, h = 12192000, 6858000
	shape := `<p:sp><p:nvSpPr><p:cNvPr id="2" name="r"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/></a:xfrm><a:prstGeom prst="rect"/><a:solidFill><a:schemeClr val="accent1"><a:alpha val="10000"/></a:schemeClr></a:solidFill></p:spPr></p:sp>`
	dark := []byte(`<p:sldLayout xmlns:a="a" xmlns:p="p"><p:cSld><p:bg><p:bgPr><a:solidFill><a:srgbClr val="101820"/></a:solidFill></p:bgPr></p:bg><p:spTree><p:nvGrpSpPr/><p:grpSpPr/>` + shape + `</p:spTree></p:cSld></p:sldLayout>`)
	if got := ResolveCanvas(dark, nil, w, h); got.Kind != BackgroundUnknown {
		t.Errorf("tint over a dark page: kind=%v, want unknown", got.Kind)
	}
	got := ResolveCanvas(canvasLayout(shape), nil, w, h)
	if got.Kind != BackgroundSolid || got.Ref != "accent1" || !got.Mods.HasAlpha {
		t.Errorf("tint over bg1: %+v, want solid accent1 with alpha", got)
	}
}
