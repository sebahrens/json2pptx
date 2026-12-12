package template

import (
	"strconv"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

func titleOf(l *types.LayoutMetadata) (types.PlaceholderInfo, bool) {
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderTitle {
			return ph, true
		}
	}
	return types.PlaceholderInfo{}, false
}

// A synthesized title sits inside the art-free part of the header band: clear
// of the logo and inside the band, whether the band is drawn by the base
// layout or by its master (go-slide-creator-29xk2).
func TestSynthesizedTitleKeepsClearOfHeaderLogoAndStaysInBand(t *testing.T) {
	for _, where := range []string{"layout", "master"} {
		t.Run(where, func(t *testing.T) {
			a := analyzeBlank(t, testutil.BlankTemplateOptions{HeaderBand: where, HeaderLogo: true, MasterPlaceholders: true})
			w, h := a.SlideWidth, a.SlideHeight
			logoRight := w/30 + w/12
			for _, name := range []string{"Title and Content", "Blank + Title"} {
				l := layoutNamed(a, name)
				if l == nil {
					t.Fatalf("no %q layout", name)
				}
				title, ok := titleOf(l)
				if !ok {
					t.Fatalf("%s has no title", name)
				}
				if title.Bounds.X < logoRight {
					t.Errorf("%s: title starts at %d, under the logo that ends at %d", name, title.Bounds.X, logoRight)
				}
				if bottom := title.Bounds.Y + title.Bounds.Height; bottom > h/6 {
					t.Errorf("%s: title ends at %d, below the header band (%d)", name, bottom, h/6)
				}
				if title.Bounds.X+title.Bounds.Width > w {
					t.Errorf("%s: title runs off the slide: %+v", name, title.Bounds)
				}
				xml := string(a.Synthesis.SyntheticFiles["ppt/slideLayouts/"+l.ID+".xml"])
				if !strings.Contains(xml, `<a:off x="`+strconv.FormatInt(title.Bounds.X, 10)+`"`) {
					t.Errorf("%s: the layout XML does not carry the title position %d", name, title.Bounds.X)
				}
			}
		})
	}
}

// Without artwork the synthesized title keeps the master's own box.
func TestSynthesizedTitleUntouchedWithoutArtwork(t *testing.T) {
	a := analyzeBlank(t, testutil.BlankTemplateOptions{MasterPlaceholders: true})
	l := layoutNamed(a, "Blank + Title")
	if l == nil {
		t.Fatal("no Blank + Title layout")
	}
	if title, _ := titleOf(l); title.Bounds.X != a.SlideWidth/10 {
		t.Fatalf("title moved on a template with no artwork: %+v", title.Bounds)
	}
}
