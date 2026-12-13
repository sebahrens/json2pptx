package examine

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A picture placeholder reports its box aspect and the pixel size of an image
// that fills it at 150 dpi; other placeholders carry neither
// (go-slide-creator-gic39).
func TestPicturePlaceholderReportsAspectAndPixelSize(t *testing.T) {
	lm := &types.LayoutMetadata{Placeholders: []types.PlaceholderInfo{
		{ID: "image", Type: types.PlaceholderImage, Bounds: types.BoundingBox{Width: 6080760, Height: 6902450}},
		{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{Width: 6080760, Height: 6902450}},
	}}
	got := ProjectLayoutPlaceholders(lm)
	if got[0].AspectRatio != 0.88 || got[0].ImagePx != "998x1132" {
		t.Errorf("picture box = %v %q, want 0.88 998x1132", got[0].AspectRatio, got[0].ImagePx)
	}
	if got[1].AspectRatio != 0 || got[1].ImagePx != "" {
		t.Errorf("body placeholder carries picture fields: %+v", got[1])
	}
	if a, px := PictureBox(0, 100); a != 0 || px != "" {
		t.Errorf("an empty box reports %v %q", a, px)
	}
}
