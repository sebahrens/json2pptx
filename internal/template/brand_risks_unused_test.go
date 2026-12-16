package template

import "testing"

// go-slide-creator-uczkh: a small picture with no logo-like name is a corner
// mark; a large one is artwork.
func TestSmallPictureReadsAsMark(t *testing.T) {
	small := `<p:pic><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="914400" cy="457200"/></a:xfrm></p:spPr></p:pic>`
	large := `<p:pic><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="12192000" cy="6858000"/></a:xfrm></p:spPr></p:pic>`
	if !smallPicture(small) {
		t.Error("a 1in x 0.5in picture should read as a mark")
	}
	if smallPicture(large) {
		t.Error("a full-slide picture is artwork")
	}
	if smallPicture(`<p:pic></p:pic>`) {
		t.Error("a picture with no size is not a mark")
	}
}

func TestBrandRiskStringUnusedMaster(t *testing.T) {
	got := BrandRisk{Kind: "static_text", Text: "Acme", Where: "unused_master"}.String()
	if got != `text "Acme" on a master no layout of the deck uses` {
		t.Errorf("got %q", got)
	}
}
