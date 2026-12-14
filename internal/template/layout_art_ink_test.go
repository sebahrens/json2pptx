package template

import "testing"

// Ink keeps every painted mark, however small, and leaves out the page colour:
// a cover's byline can run into a hairline bar that ArtworkShare ignores.
func TestLayoutArtInkKeepsSmallMarksAndSkipsThePage(t *testing.T) {
	rect := func(id int, x, y, cx, cy int64) string {
		return `<p:sp><p:nvSpPr><p:cNvPr id="` + string(rune('0'+id)) + `" name="S"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="` + itoa(x) + `" y="` + itoa(y) + `"/><a:ext cx="` + itoa(cx) + `" cy="` + itoa(cy) + `"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="00AA00"/></a:solidFill></p:spPr></p:sp>`
	}
	layout := `<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld><p:spTree>` +
		rect(3, 0, 0, artW, artH) + // the page colour
		rect(4, 4650889, 6088284, 3505200, 81740) + // a bar under the cover text
		`</p:spTree></p:cSld></p:sldLayout>`
	ink := newArt(t, layout).Ink(artW, artH)
	if len(ink) != 1 {
		t.Fatalf("ink = %+v, want only the bar", ink)
	}
	if got := ink[0]; got.X != 4650889 || got.Y != 6088284 || got.Width != 3505200 || got.Height != 81740 {
		t.Errorf("bar = %+v", got)
	}
	if share := newArt(t, layout).ArtworkShare(artW, artH); share != 0 {
		t.Errorf("ArtworkShare = %.3f: the bar is below the logo threshold and must stay out of it", share)
	}
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
