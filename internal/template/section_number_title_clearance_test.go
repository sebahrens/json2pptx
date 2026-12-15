package template

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Native text fitting needs separate role regions; checking a short title's
// glyphs alone hides the old overlap when a longer title fills the same frame.
// On every shipped Section Divider the title and the section number frames
// are apart, one above the other or side by side.
func TestSectionNumberTitleClearance(t *testing.T) {
	// harbor-artwork keeps exactly a tenth of an inch between the frames.
	const minGap = 91440
	for _, name := range testutil.AllBuiltinTemplateNames() {
		t.Run(name, func(t *testing.T) {
			r, err := OpenTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = r.Close() }()
			layouts, err := ParseLayouts(r)
			if err != nil {
				t.Fatal(err)
			}
			found := false
			for _, layout := range layouts {
				if layout.Name != "Section Divider" {
					continue
				}
				var title, number *types.PlaceholderInfo
				for i := range layout.Placeholders {
					ph := &layout.Placeholders[i]
					if ph.Type == types.PlaceholderTitle {
						title = ph
					}
					if ph.Role == types.PlaceholderRoleSectionNumber {
						number = ph
					}
				}
				if title == nil || number == nil {
					t.Fatalf("%s: native section title/number missing", layout.ID)
				}
				found = true
				tb, nb := title.Bounds, number.Bounds
				gapX := max(tb.X-(nb.X+nb.Width), nb.X-(tb.X+tb.Width))
				gapY := max(tb.Y-(nb.Y+nb.Height), nb.Y-(tb.Y+tb.Height))
				if max(gapX, gapY) < minGap {
					t.Errorf("%s: section number/title frame gap=%d EMU horizontally, %d vertically; need >=%d on one axis", layout.ID, gapX, gapY, minGap)
				}
				if tb.Height <= 0 || nb.Height < int64(number.FontSize)*127 {
					t.Errorf("%s: role regions cannot hold their native text size (title %d, number %d at %d)", layout.ID, tb.Height, nb.Height, number.FontSize)
				}
			}
			if !found {
				t.Fatal("no Section Divider layout")
			}
		})
	}
}
