package slides

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A stat layout's value box is judged by measurement: iowa-32's 137pt wide,
// 55pt value box wraps "$48M" (the render broke it as "$48" / "M"), and a
// text box too small for a sentence at a readable size is a miss
// (go-slide-creator-fdjlj).
func TestSlotBoxRefusesWhatWrapsOrShrinksUnreadably(t *testing.T) {
	value := types.PlaceholderInfo{Bounds: types.BoundingBox{Width: 1742242, Height: 787298}, FontSize: 5500, FontFamily: "Arial"}
	box, ok := NewSlotBox(value, true)
	if !ok {
		t.Fatal("no box for a placeholder with a frame and a size")
	}
	// "$48M" wraps at 55pt, so the bound slide names a smaller size for the
	// figures (bindSlide); a figure too long for any size down to 60% is a miss.
	if fits, pt := box.Fits([]string{"$48M"}); !fits || pt >= 55 || pt < 33 {
		t.Errorf("$48M in a 137pt box at 55pt: fits %v at %vpt, want a fit between 33 and 55pt", fits, pt)
	}
	if fits, _ := box.Fits([]string{"$48.2M ARR"}); fits {
		t.Error("a ten-character figure fits a 137pt box")
	}
	if fits, _ := box.Fits([]string{"9"}); !fits {
		t.Error("a single digit does not fit the value box")
	}
	small := types.PlaceholderInfo{Bounds: types.BoundingBox{Width: 1500000, Height: 500000}, FontSize: 1800, FontFamily: "Arial"}
	sbox, _ := NewSlotBox(small, false)
	if fits, _ := sbox.Fits([]string{"Led the 2024 settlement migration for two of the three largest clearers in the region."}); fits {
		t.Error("a two-sentence bio fits a 1.6in x 0.5in box")
	}
	if _, ok := NewSlotBox(types.PlaceholderInfo{}, false); ok {
		t.Error("a placeholder with no frame has a box")
	}
}

// A slide with a takeaway or source is fitted to the frame the generator
// leaves under the band, not the layout's full frame (go-slide-creator-4hh6d).
func TestBelowBandCutsBoxesToTheBandTop(t *testing.T) {
	ph := types.PlaceholderInfo{Bounds: types.BoundingBox{X: 400000, Y: 1800000, Width: 10900000, Height: 4570000}, FontSize: 2400, FontFamily: "Arial"}
	box, _ := NewSlotBox(ph, false)
	box.DensityPt = true
	l := KindLayout{
		Boxes: map[string]SlotBox{"body": box},
		BandBottom: func(takeaway string, hasSource bool) (int64, bool) {
			return 5350000, true
		},
	}
	if got := l.BelowBand("", false).Boxes["body"].HeightEMU; got != box.HeightEMU {
		t.Errorf("no band: height %d, want the frame's %d", got, box.HeightEMU)
	}
	cut := l.BelowBand("One line takeaway.", false)
	if got := cut.Boxes["body"].HeightEMU; got != 5350000-1800000 {
		t.Errorf("takeaway: height %d, want %d", got, 5350000-1800000)
	}
	if l.Boxes["body"].HeightEMU != box.HeightEMU {
		t.Error("BelowBand changed the catalog's own box")
	}
	var paras []string
	for range 10 {
		paras = append(paras, "A requirement that fills most of a line in the body")
	}
	_, full := l.Boxes["body"].Fits(paras)
	_, under := cut.Boxes["body"].Fits(paras)
	if under >= full {
		t.Errorf("fit under the band %vpt, full frame %vpt: the cut frame must be fitted smaller", under, full)
	}
}
