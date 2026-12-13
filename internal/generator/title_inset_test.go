package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// A title slides to the content column that side artwork pushed in, by a
// margin; a column a quarter of the canvas away belongs to a tiled layout and
// the title stays where the layout drew it, clear of the logo at the top right
// (go-slide-creator-ey0g9).
func TestAlignTitleWithInsetContentIgnoresFarColumns(t *testing.T) {
	frame := func(contentX int64) template.ChromeFrame {
		return template.ChromeFrame{
			SideDecorInset: true,
			Canvas:         template.ChromeRect{CX: 12_192_000, CY: 6_858_000},
			Content:        template.ChromeRect{X: contentX, CX: 12_192_000 - contentX - 600_000},
		}
	}
	t.Run("a margin-sized inset moves the title", func(t *testing.T) {
		xfrm := &transformXML{Offset: offsetXML{X: 600_000}, Extent: extentXML{CX: 7_000_000}}
		alignTitleWithInsetContent(xfrm, frame(1_200_000))
		if xfrm.Offset.X != 1_200_000 {
			t.Fatalf("title x = %d, want 1200000", xfrm.Offset.X)
		}
	})
	t.Run("a column across the page leaves the title", func(t *testing.T) {
		xfrm := &transformXML{Offset: offsetXML{X: 600_000}, Extent: extentXML{CX: 9_800_000}}
		alignTitleWithInsetContent(xfrm, frame(4_300_000))
		if xfrm.Offset.X != 600_000 || xfrm.Extent.CX != 9_800_000 {
			t.Fatalf("title moved to x=%d cx=%d", xfrm.Offset.X, xfrm.Extent.CX)
		}
	})
}
