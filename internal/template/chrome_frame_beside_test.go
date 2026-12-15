package template

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// A takeaway placed beside the exhibit takes a side panel and leaves the
// exhibit about 72% of the content width; one that does not fit the panel
// gets the band (go-slide-creator-7m8fu).
func TestChromeFrameBesideTakeaway(t *testing.T) {
	for _, name := range testutil.AllBuiltinTemplateNames() {
		t.Run(name, func(t *testing.T) {
			r, err := OpenTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
			if err != nil {
				t.Fatalf("OpenTemplate: %v", err)
			}
			defer func() { _ = r.Close() }()
			p, err := BuildProfile(r)
			if err != nil {
				t.Fatalf("BuildProfile: %v", err)
			}
			ref := p.ReferenceLayout()
			if ref == nil {
				t.Fatal("no reference layout")
			}
			const text = "EMEA is now the cheapest region to serve."
			plain := ResolveChromeFrameLines(ref, ref, p.SlideWidth, p.SlideHeight, 0, false)
			band := ResolveChromeFrameForPlacedTakeaway(ref, ref, p.SlideWidth, p.SlideHeight, text, "", false)
			beside := ResolveChromeFrameForPlacedTakeaway(ref, ref, p.SlideWidth, p.SlideHeight, text, patterns.TakeawayPlacementBeside, false)

			if band.TakeawayBeside || band.Content.CX != plain.Content.CX || band.Content.CY >= plain.Content.CY {
				t.Errorf("band frame: beside=%v content %+v (plain %+v)", band.TakeawayBeside, band.Content, plain.Content)
			}
			if !beside.TakeawayBeside {
				t.Fatalf("a one-line takeaway did not fit beside: %+v", beside)
			}
			// The exhibit keeps the full height and 70-75% of the width.
			if beside.Content.CY != plain.Content.CY {
				t.Errorf("exhibit height %d, want the full content height %d", beside.Content.CY, plain.Content.CY)
			}
			share := float64(beside.Content.CX) / float64(plain.Content.CX)
			if share < 0.70 || share > 0.75 {
				t.Errorf("exhibit keeps %.0f%% of the width, want 70-75%%", share*100)
			}
			// The panel sits right of the exhibit, inside the content column.
			if beside.Takeaway.X <= beside.Content.X+beside.Content.CX || beside.Takeaway.X+beside.Takeaway.CX > plain.Content.X+plain.Content.CX {
				t.Errorf("panel %+v is not right of the exhibit %+v inside the column %+v", beside.Takeaway, beside.Content, plain.Content)
			}

			// Too long for the panel: the band, as if beside had not been asked.
			long := strings.Repeat("A conclusion that keeps going well past one line. ", 24)
			fallback := ResolveChromeFrameForPlacedTakeaway(ref, ref, p.SlideWidth, p.SlideHeight, long, patterns.TakeawayPlacementBeside, false)
			want := ResolveChromeFrameForTakeaway(ref, ref, p.SlideWidth, p.SlideHeight, long, false)
			if fallback.TakeawayBeside || fallback.Content != want.Content || fallback.Takeaway != want.Takeaway {
				t.Errorf("long takeaway: frame %+v, want the band frame %+v", fallback, want)
			}
		})
	}
}
