package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func titleOnlyArtLayout(decor ...types.DecorRegion) *types.LayoutMetadata {
	return titleOnlyArtLayoutAt(838200, decor...)
}

func titleOnlyArtLayoutAt(x int64, decor ...types.DecorRegion) *types.LayoutMetadata {
	return &types.LayoutMetadata{
		ID:           "title-only-art",
		Placeholders: []types.PlaceholderInfo{{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: x, Y: 365125, Width: 4800000, Height: 900000}}},
		DecorRegions: decor,
	}
}

// TestParseDecorRegionsFlattensGroups pins go-slide-creator-nxv5l: art inside
// a group shape (also a nested one) is read through the group transforms.
func TestParseDecorRegionsFlattensGroups(t *testing.T) {
	data := []byte(`<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>
<p:grpSp><p:nvGrpSpPr><p:cNvPr name="panel"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="9000000" y="0"/><a:ext cx="3000000" cy="6858000"/><a:chOff x="0" y="0"/><a:chExt cx="1500000" cy="3429000"/></a:xfrm></p:grpSpPr>
<p:sp><p:nvSpPr><p:cNvPr name="bar"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="1500000" cy="3429000"/></a:xfrm><a:solidFill><a:srgbClr val="112233"/></a:solidFill></p:spPr></p:sp>
<p:grpSp><p:nvGrpSpPr><p:cNvPr name="inner"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="750000" cy="750000"/><a:chOff x="0" y="0"/><a:chExt cx="750000" cy="750000"/></a:xfrm></p:grpSpPr>
<p:pic><p:nvPicPr><p:cNvPr name="logo"/><p:nvPr/></p:nvPicPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="750000" cy="750000"/></a:xfrm></p:spPr></p:pic></p:grpSp>
</p:grpSp></p:spTree></p:cSld></p:sldLayout>`)
	regions, err := parseDecorRegions(data, "layout")
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 2 || regions[0].Name != "bar" || regions[0].X != 9000000 || regions[0].Width != 3000000 || regions[0].Height != 6858000 {
		t.Fatalf("grouped bar = %+v", regions)
	}
	if regions[1].Name != "logo" || regions[1].X != 9000000 || regions[1].Width != 1500000 {
		t.Errorf("nested logo = %+v", regions[1])
	}
}

// TestChromeFrameExcludesWideSidePanel pins go-slide-creator-nxv5l: a panel
// at least 40% of the slide wide, flush with one edge (a half-slide photo),
// narrows the column on a title-only layout; a backdrop behind the body and a
// full-width background do not.
func TestChromeFrameExcludesWideSidePanel(t *testing.T) {
	const w, h = 12192000, 6858000
	ref := edgeArtLayout()
	right := types.DecorRegion{X: w / 2, Y: 0, Width: w / 2, Height: h}
	f := ResolveChromeFrame(titleOnlyArtLayout(right), ref, w, h, false, false)
	if !f.SideDecorInset || f.Content.X+f.Content.CX > w/2 {
		t.Errorf("right 50%% panel: content %+v inset=%v, want it to stop before x=%d", f.Content, f.SideDecorInset, w/2)
	}
	full := types.DecorRegion{X: 0, Y: 0, Width: w, Height: h}
	if f = ResolveChromeFrame(titleOnlyArtLayout(full), ref, w, h, false, false); f.SideDecorInset {
		t.Errorf("full-width background must not shrink the column: %+v", f.Content)
	}
	// A card behind the body placeholder is a backdrop.
	card := titleOnlyArtLayout(types.DecorRegion{X: 0, Y: 1500000, Width: w * 6 / 10, Height: 4800000})
	card.Placeholders = append(card.Placeholders, types.PlaceholderInfo{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 838200, Y: 1825625, Width: 6000000, Height: 4351338}})
	if f = ResolveChromeFrame(card, ref, w, h, false, false); f.SideDecorInset {
		t.Errorf("a card behind the body must not shrink the column: %+v", f.Content)
	}
}
