package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A table binds to a plain Title + Content page on another master rather than
// to the picture-background one on the deck's own master; when every page of
// text is photo-backed the table still binds to one (go-slide-creator-1mvzr).
func TestImplicitTablePrefersAPlainBackgroundOverAPictureOne(t *testing.T) {
	tall := func(l *types.LayoutMetadata) {
		for j := range l.Placeholders {
			if l.Placeholders[j].Type == types.PlaceholderBody {
				l.Placeholders[j].Bounds.Height = 430 * emu
			}
		}
	}
	build := func(withPlain bool) *types.TemplateAnalysis {
		a := contentFixture()
		a.Layouts = a.Layouts[1:2] // slideLayout3 on the deck's own master
		a.Layouts[0].BackgroundHex, a.Layouts[0].BackgroundUnknown = "", true
		tall(&a.Layouts[0])
		if withPlain {
			plain := contentFixture().Layouts[1]
			plain.ID, plain.MasterPath = "slideLayout9", "ppt/slideMasters/slideMaster3.xml"
			tall(&plain)
			a.Layouts = append(a.Layouts, plain)
		}
		return a
	}
	if ls := ImplicitKindCatalog(build(true))["table"]; len(ls) != 1 || ls[0].LayoutID != "slideLayout9" {
		t.Errorf("table layouts with a plain page on another master = %+v, want slideLayout9", ls)
	}
	if ls := ImplicitKindCatalog(build(false))["table"]; len(ls) != 1 || ls[0].LayoutID != "slideLayout3" {
		t.Errorf("table layouts when only the picture-backed page exists = %+v, want slideLayout3", ls)
	}
}
