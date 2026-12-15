package generator

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

func TestClampContentPlaceholdersToChrome(t *testing.T) {
	slide := &slideXML{}
	mk := func(phType string, y, cy int64) shapeXML {
		var s shapeXML
		s.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: phType}
		s.ShapeProperties.Transform = &transformXML{Offset: offsetXML{X: 838200, Y: y}, Extent: extentXML{CX: 10515600, CY: cy}}
		return s
	}
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{
		mk("title", 365125, 1325563),
		mk("body", 1825625, 4351338), // bottom 6176963 runs into the band
		mk("ftr", 6356350, 365125),
		mk("pic", 6000000, 500000), // starts inside the band: left alone
	}
	frame := template.ChromeFrame{Content: template.ChromeRect{X: 838200, Y: 1738694, CX: 10515600, CY: 3913340}, Fits: true}
	clampContentPlaceholdersToChrome(slide, frame)

	shapes := slide.CommonSlideData.ShapeTree.Shapes
	if got, want := shapes[1].ShapeProperties.Transform.Offset.Y+shapes[1].ShapeProperties.Transform.Extent.CY, frame.Content.Bottom(); got != want {
		t.Errorf("body bottom = %d, want clamped to %d", got, want)
	}
	if shapes[0].ShapeProperties.Transform.Extent.CY != 1325563 {
		t.Error("title must not be clamped")
	}
	if shapes[2].ShapeProperties.Transform.Extent.CY != 365125 {
		t.Error("footer must not be clamped")
	}
	if shapes[3].ShapeProperties.Transform.Extent.CY != 500000 {
		t.Error("placeholder starting below the content limit must not be clamped")
	}

	// A frame that does not fit is a no-op (the band is skipped at render).
	body := mk("body", 1825625, 4351338)
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{body}
	clampContentPlaceholdersToChrome(slide, template.ChromeFrame{Content: frame.Content, Fits: false})
	if slide.CommonSlideData.ShapeTree.Shapes[0].ShapeProperties.Transform.Extent.CY != 4351338 {
		t.Error("non-fitting frame must not clamp")
	}
	// Side-art exclusion is independent of the optional band stack: even
	// without a fitting band, the left edge must clear the template artwork.
	sideFrame := template.ChromeFrame{Content: template.ChromeRect{X: 2400000, Y: frame.Content.Y, CX: 8900000, CY: frame.Content.CY}, Fits: false}
	clampContentPlaceholdersToChrome(slide, sideFrame)
	got := slide.CommonSlideData.ShapeTree.Shapes[0].ShapeProperties.Transform
	if got.Offset.X != sideFrame.Content.X || got.Offset.X+got.Extent.CX != sideFrame.Content.X+sideFrame.Content.CX || got.Extent.CY != 4351338 {
		t.Errorf("no-band side-art clamp = %+v", got)
	}
}

// A cover/closing title and subtitle box that runs over footer artwork ends at
// its top, so the vertically centred text centres in the art-free region
// (go-slide-creator-angf5).
func TestClampContentPlaceholdersCentredTextStopsAboveFooterArt(t *testing.T) {
	mk := func(phType string, y, cy int64) shapeXML {
		var s shapeXML
		s.NonVisualProperties.NvPr.Placeholder = &placeholderXML{Type: phType}
		s.ShapeProperties.Transform = &transformXML{Offset: offsetXML{X: 838200, Y: y}, Extent: extentXML{CX: 10515600, CY: cy}}
		return s
	}
	const artTop = 4757737
	frame := template.ChromeFrame{BackgroundArtTop: artTop, Content: template.ChromeRect{X: 838200, CX: 10515600, CY: 3000000}}
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{
		mk("ctrTitle", 1500000, 2000000), // ends at 3.5M: clear of the art
		mk("subTitle", 3000000, 3000000), // runs to 6.0M over the art: stops at it
		mk("subTitle", 4500000, 2000000), // would keep under half its height: left as drawn
		mk("subTitle", 5000000, 1000000), // starts on the art: left as drawn
		mk("title", 3000000, 3000000),    // a plain title is never clipped here
		mk("ctrTitle", 2000000, 4000000), // runs to 6.0M over the art: stops at it
	}
	clampContentPlaceholdersToChrome(slide, frame)
	heightOf := func(i int) int64 {
		return slide.CommonSlideData.ShapeTree.Shapes[i].ShapeProperties.Transform.Extent.CY
	}
	for _, tc := range []struct {
		i       int
		wantCY  int64
		comment string
	}{
		{0, 2000000, "clear of the art"},
		{1, artTop - 3000000, "straddling subtitle"},
		{2, 2000000, "would keep under half"},
		{3, 1000000, "starts on the art"},
		{4, 3000000, "plain title"},
		{5, artTop - 2000000, "straddling ctrTitle"},
	} {
		if cy := heightOf(tc.i); cy != tc.wantCY {
			t.Errorf("%s: height = %d, want %d", tc.comment, cy, tc.wantCY)
		}
	}
	// A layout without background art (footer placeholders alone) keeps its boxes.
	slide.CommonSlideData.ShapeTree.Shapes = []shapeXML{mk("subTitle", 3000000, 3000000)}
	clampContentPlaceholdersToChrome(slide, template.ChromeFrame{Content: frame.Content})
	if cy := heightOf(0); cy != 3000000 {
		t.Errorf("no background art: height = %d, want unchanged", cy)
	}
}

func TestClampBoundsToChromeReservesLateTableInsertion(t *testing.T) {
	frame := template.ChromeFrame{
		Content: template.ChromeRect{Y: 1200000, CY: 3000000},
		Fits:    true,
	}
	bounds := types.BoundingBox{X: 500000, Y: 1800000, Width: 8000000, Height: 3600000}

	got := clampBoundsToChrome(bounds, frame)
	if got.Height != 2400000 {
		t.Fatalf("height = %d, want 2400000 so bottom stops at chrome limit", got.Height)
	}
	if got.Y+got.Height != frame.Content.Bottom() {
		t.Fatalf("bottom = %d, chrome limit = %d", got.Y+got.Height, frame.Content.Bottom())
	}

	unchanged := clampBoundsToChrome(bounds, template.ChromeFrame{Content: frame.Content, Fits: false})
	if unchanged != bounds {
		t.Fatalf("non-fitting frame changed bounds: got %+v want %+v", unchanged, bounds)
	}
}

// TestGeneratorChromeFrameUsesTemplateProfile verifies the generator resolves
// the takeaway/source band from the template profile (body column, above the
// master footer placeholders) rather than slide-size percentages.
func TestGeneratorChromeFrameUsesTemplateProfile(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.loadTemplateProfile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if ctx.profile == nil {
		t.Fatal("expected template profile to load")
	}
	frame := ctx.chromeFrameForLayout("slideLayout2", "Takeaway", true)
	if frame.Basis != template.ChromeBasisLayout {
		t.Fatalf("basis = %q, want layout", frame.Basis)
	}
	// The body column starts at 838200, but the master's full-height accent
	// bar and stripe (ending at 396000) sit in the left margin, so the column
	// clears them by the right-hand margin: 396000 + 838200
	// (go-slide-creator-oa0ru).
	if frame.Takeaway.X != 1234200 || frame.Takeaway.X+frame.Takeaway.CX != 838200+10515600 {
		t.Errorf("takeaway x-range = [%d,%d], want edge-art-clear body column [1234200,11353800]", frame.Takeaway.X, frame.Takeaway.X+frame.Takeaway.CX)
	}
	if !frame.SideDecorInset {
		t.Error("SideDecorInset = false, want true for midnight-blue's left edge art")
	}
	if frame.Source.Bottom() > 6356350 {
		t.Errorf("source band bottom %d overlaps footer placeholders at 6356350", frame.Source.Bottom())
	}

	// Without a profile the frame falls back to slide-relative margins.
	bare := &singlePassContext{}
	if got := bare.chromeFrameForLayout("slideLayout2", "Takeaway", false); got.Basis != template.ChromeBasisSlideFallback {
		t.Errorf("no-profile basis = %q, want slide_fallback", got.Basis)
	}
}

// A title frame that runs under a badge at the slide's top right ends before
// it; a badge at the title's left edge, one in another band, or one that would
// leave a stub leave the frame alone (go-slide-creator-7gndv).
func TestClipTitleBeforeArt(t *testing.T) {
	canvas := template.ChromeRect{CX: 12192000, CY: 6858000}
	badge := template.ChromeRect{X: 10058400, Y: 320040, CX: 1737360, CY: 457200}
	cases := []struct {
		name   string
		x, y   int64
		cx, cy int64
		art    template.ChromeRect
		wantCX int64
	}{
		{"under the badge", 731520, 457200, 10424160, 1005840, badge, 10058400 - 97536 - 731520},
		{"badge in another band", 731520, 1500000, 10424160, 1005840, badge, 10424160},
		{"badge at the left edge", 731520, 457200, 10424160, 1005840, template.ChromeRect{X: 731520, Y: 320040, CX: 800000, CY: 457200}, 10424160},
		{"would leave a stub", 9000000, 457200, 2800000, 1005840, badge, 2800000},
		{"clear of the badge", 731520, 457200, 9000000, 1005840, badge, 9000000},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			xfrm := &transformXML{Offset: offsetXML{X: c.x, Y: c.y}, Extent: extentXML{CX: c.cx, CY: c.cy}}
			clipTitleBeforeArt(xfrm, template.ChromeFrame{Canvas: canvas, TitleArt: [template.TitleArtSlots]template.ChromeRect{c.art}})
			if xfrm.Extent.CX != c.wantCX {
				t.Errorf("title width = %d, want %d", xfrm.Extent.CX, c.wantCX)
			}
		})
	}
}
