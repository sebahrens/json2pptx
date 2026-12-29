package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// The caption takes its strip out of the picture's own frame, directly under
// the picture (go-slide-creator-qcxei).
func TestReservePictureCaption(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.slideCaptions = map[int][]pictureCaption{}
	ctx.slideWidth, ctx.slideHeight = 12192000, 6858000
	frame := types.BoundingBox{X: 100, Y: 200, Width: 5000000, Height: 4000000}
	got := ctx.reservePictureCaption(1, frame, "The cutover room, March 2026")
	c := ctx.slideCaptions[1]
	if len(c) != 1 || got.Height >= frame.Height {
		t.Fatalf("frame %+v, captions %+v", got, c)
	}
	if c[0].bounds.Y != got.Y+got.Height+pictureCaptionGapEMU || c[0].bounds.Y+c[0].bounds.CY != frame.Y+frame.Height {
		t.Errorf("caption %+v not attached under picture %+v", c[0].bounds, got)
	}
	small := types.BoundingBox{Width: 5000000, Height: 300000}
	if got := ctx.reservePictureCaption(2, small, "x"); got != small || len(ctx.slideCaptions[2]) != 0 {
		t.Errorf("a frame too small for a caption changed: %+v", got)
	}
}
