package generator

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/template"
)

// go-slide-creator-k24hn: a band moved between two content rows needs the band's
// height plus clearance from the text on both sides; a gap only as tall as the
// band is not free, however clean its frames look.
func TestClearBandRectKeepsClearanceInsideAGapBetweenRows(t *testing.T) {
	band := pptx.RectEmu{X: 1_000_000, Y: 2_000_000, CX: 8_000_000, CY: 400_000} // template position: over the first row
	const top, bottom = 500_000, 6_600_000
	// Two stat rows: the first ends at y=2.5M, the second starts gap lower and
	// runs to the frame's bottom, so the gap is the only candidate strip.
	rowsWithGap := func(gap int64) []pptx.RectEmu {
		return []pptx.RectEmu{
			{X: 900_000, Y: 1_000_000, CX: 8_200_000, CY: 1_500_000},
			{X: 900_000, Y: 2_500_000 + gap, CX: 8_200_000, CY: bottom - 2_500_000 - gap},
			{X: 9_200_000, Y: 1_000_000, CX: 1_000_000, CY: 5_000_000}, // beside the band: ignored
		}
	}
	// A gap exactly as tall as the band (and 0.1in over: the old tolerance) is
	// no gap: nothing fits, the band is skipped rather than butted against text.
	for _, gap := range []int64{400_000, 500_000, 600_000} {
		if got, ok := clearBandRect(band, rowsWithGap(gap), top, bottom); ok {
			t.Errorf("gap %d: band placed at %+v, want skipped", gap, got)
		}
	}

	// A gap with the band's height plus clearance both sides takes it, centred
	// at least bandGapMargin from each row.
	gap := band.CY + 2*bandGapMargin
	got, ok := clearBandRect(band, rowsWithGap(gap), top, bottom)
	if !ok {
		t.Fatalf("gap %d fits the band with clearance, got none", gap)
	}
	if got.Y < 2_500_000+bandGapMargin || got.Y+got.CY > 2_500_000+gap-bandGapMargin {
		t.Errorf("band %+v is closer than %d to a row", got, bandGapMargin)
	}
}

// The skipped-band finding says what the band would have covered.
func TestBandNoRoomFindingNamesTheCoveredContent(t *testing.T) {
	f := bandNoRoomFinding("/slides/0/takeaway", "takeaway", "slideLayout60", 1, []string{"Content Placeholder 7"})
	if !strings.Contains(f.Message, "Content Placeholder 7") {
		t.Errorf("finding does not name the covered content: %s", f.Message)
	}
	boxes := []contentBox{
		{pptx.RectEmu{X: 0, Y: 0, CX: 1_000_000, CY: 1_000_000}, "far"},
		{pptx.RectEmu{X: 500_000, Y: 3_000_000, CX: 4_000_000, CY: 1_000_000}, "Content Placeholder 7"},
	}
	got := coveredNames(pptx.RectEmu{X: 1_000_000, Y: 3_500_000, CX: 8_000_000, CY: 400_000}, boxes)
	if len(got) != 1 || got[0] != "Content Placeholder 7" {
		t.Errorf("coveredNames = %v", got)
	}
}

// go-slide-creator-k24hn at placement level: two stat rows with a gap that
// holds the band but no clearance. The takeaway is not squeezed between them,
// touching the upper row's captions; it goes below the lowest content or is
// skipped with a finding that names what it would have covered.
func TestPlaceBandsDoesNotSqueezeTheTakeawayBetweenStatRows(t *testing.T) {
	row := func(name string, y, cy int64) string {
		return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="2" name="%s"/><p:cNvSpPr/><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="900000" y="%d"/><a:ext cx="8200000" cy="%d"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:p><a:r><a:t>Caption</a:t></a:r></a:p></p:txBody></p:sp>`, name, y, cy)
	}
	// Upper row ends at 3.5M, lower row starts at 4.0M and ends at 6.4M: the
	// gap is 500k, a band (400k) fits it only flush against the captions.
	slide := []byte(`<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>` +
		row("Upper Captions", 1_000_000, 2_500_000) + row("Lower Captions", 4_000_000, 2_400_000) + `</p:spTree></p:cSld></p:sld>`)
	rect := func(y, cy int64) template.ChromeRect {
		return template.ChromeRect{X: 1_000_000, Y: y, CX: 8_000_000, CY: cy}
	}
	frame := template.ChromeFrame{Content: rect(1_000_000, 5_400_000), Takeaway: rect(3_300_000, 400_000), Source: rect(6_450_000, 250_000)}
	ctx := newSinglePassContext("", nil, nil, true, nil)
	ctx.slideWidth, ctx.slideHeight = 12192000, 6858000
	ctx.slideContentMap = map[int]SlideSpec{1: {LayoutID: "slideLayout1"}}
	p := ctx.placeBands(1, slide, frame, true, false, false)
	if p.takeawayShown && p.takeaway.Y >= 3_500_000-bandClearTolerance && p.takeaway.Y < 4_000_000 {
		t.Errorf("takeaway placed at y=%d between the rows, against the upper captions", p.takeaway.Y)
	}
	if !p.takeawayShown {
		found := false
		for _, f := range ctx.fitFindings {
			found = found || (f.Code == patterns.ErrCodeChromeBandNoFit && strings.Contains(f.Message, "Upper Captions"))
		}
		if !found {
			t.Errorf("a skipped takeaway must say what it would have covered: %+v", ctx.fitFindings)
		}
	}
}
