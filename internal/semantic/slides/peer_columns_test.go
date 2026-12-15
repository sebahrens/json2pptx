package slides

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// Two peer columns planned at different sizes are set in one size, the
// smaller: two autofit columns read as two styles (a comparison's sides).
func TestPeerColumnsShareTheSmallestPlannedSize(t *testing.T) {
	big, small := 25.0, 23.0
	slide := &deckinput.SlideInput{}
	var z figureSizes
	for _, pt := range []*float64{&big, &small} {
		slide.Content = append(slide.Content, deckinput.ContentInput{FontSize: pt})
		z.noteColumn(slide, SlotBox{Pt: 28})
	}
	z.applyColumns(slide)
	for i, c := range slide.Content {
		if c.FontSize == nil || *c.FontSize != 23 {
			t.Errorf("column %d size = %v, want 23", i, c.FontSize)
		}
	}
}

// A column with no planned size counts at its box's size, so an unraised peer
// pulls a raised one down to it.
func TestPeerColumnsCountAnUnplannedColumnAtItsBoxSize(t *testing.T) {
	raised := 26.0
	slide := &deckinput.SlideInput{}
	var z figureSizes
	slide.Content = append(slide.Content, deckinput.ContentInput{FontSize: &raised})
	z.noteColumn(slide, SlotBox{Pt: 24})
	slide.Content = append(slide.Content, deckinput.ContentInput{})
	z.noteColumn(slide, SlotBox{Pt: 24})
	z.applyColumns(slide)
	if got := slide.Content[0].FontSize; got == nil || *got != 24 {
		t.Errorf("raised column = %v, want 24", got)
	}
}
