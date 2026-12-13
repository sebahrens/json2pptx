package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// One panel covers the content frame and the takeaway and source bands under it.
func TestContentScrimCoversTheBands(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	layout := scrimLayout([]string{"content"}, true, spreadArt)
	frame := ResolveChromeFrameForTakeaway(layout, nil, w, h, "Takeaway", true)
	if frame.Takeaway.IsZero() || frame.Source.IsZero() {
		t.Fatalf("fixture frame has no bands: %+v", frame)
	}
	scrim, ok := ResolveContentScrim(layout, frame, w, h)
	if !ok || !scrim.Body || len(scrim.Panels) != 1 {
		t.Fatalf("scrim = %+v ok=%v, want one body panel", scrim, ok)
	}
	p := scrim.Panels[0]
	for name, r := range map[string]ChromeRect{"content": frame.Content, "takeaway": frame.Takeaway, "source": frame.Source} {
		if p.X > r.X || p.Y > r.Y || p.X+p.CX < r.X+r.CX || p.Bottom() < r.Bottom() {
			t.Errorf("panel %+v does not cover the %s %+v", p, name, r)
		}
	}
}

// A carved frame still leaves the title under art: the title gets a panel even
// though the body gets none, and a small figure under the title's text counts.
func TestContentScrimTitlePanelUnderCarvedFrame(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	art := []types.DecorRegion{
		{X: 9300000, Y: 2800000, Width: 2800000, Height: 3000000}, // lets the frame carve
		{X: 4000000, Y: 350000, Width: 300000, Height: 300000},    // small figure on the title
	}
	layout := scrimLayout([]string{"content"}, true, art)
	frame := ResolveChromeFrame(layout, nil, w, h, false, false)
	if !frame.ArtFree {
		t.Fatalf("fixture should carve: %+v", frame)
	}
	scrim, ok := ResolveContentScrim(layout, frame, w, h)
	if !ok || scrim.Body || len(scrim.Panels) != 1 {
		t.Fatalf("scrim = %+v ok=%v, want a title panel only", scrim, ok)
	}
	if scrim.Panels[0].Y > 300000 || scrim.Panels[0].CY < 800000 {
		t.Errorf("panel %+v is not the title box", scrim.Panels[0])
	}
}
