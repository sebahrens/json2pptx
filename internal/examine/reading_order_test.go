package examine

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func box(id string, t types.PlaceholderType, xIn, yIn, wIn, hIn float64, pt int) types.PlaceholderInfo {
	const e = 914400
	return types.PlaceholderInfo{ID: id, Type: t, FontSize: pt * 100, Bounds: types.BoundingBox{
		X: int64(xIn * e), Y: int64(yIn * e), Width: int64(wIn * e), Height: int64(hIn * e)}}
}

func orderOf(hs []SlotHint, phs []types.PlaceholderInfo) string {
	var ids []string
	for _, h := range hs {
		ids = append(ids, phs[h.Index].ID+"="+h.String())
	}
	return strings.Join(ids, " ")
}

// A six-photo page whose ids follow the author's drawing order (body is the
// bottom-left caption) lists top to bottom, left to right, and each caption
// names the picture it sits under (go-slide-creator-bf54o).
func TestReadingOrderListsSixPhotoPageRowByRow(t *testing.T) {
	phs := []types.PlaceholderInfo{
		box("body_2", types.PlaceholderBody, 0.476, 3.985, 3.873, 0.4, 16),
		box("image_2", types.PlaceholderImage, 0.5, 1.963, 3.85, 1.914, 20),
		box("image_4", types.PlaceholderImage, 4.73, 1.963, 3.85, 1.914, 20),
		box("body_5", types.PlaceholderBody, 4.706, 3.985, 3.873, 0.4, 16),
		box("body", types.PlaceholderBody, 0.452, 6.587, 3.873, 0.4, 16),
		box("image", types.PlaceholderImage, 0.476, 4.565, 3.85, 1.914, 20),
		box("body_4", types.PlaceholderBody, 4.682, 6.587, 3.873, 0.4, 16),
		box("image_3", types.PlaceholderImage, 4.706, 4.565, 3.85, 1.914, 20),
		box("Slide Number Placeholder 2", types.PlaceholderOther, 11.63, 6.97, 1.2, 0.4, 18),
		box("title", types.PlaceholderTitle, 0.488, 0.612, 8.5, 0.632, 32),
	}
	got := orderOf(ReadingOrder(phs), phs)
	want := "title=r1 image_2=r2c1 image_4=r2c2 body_2=r3c1 caption of image_2 body_5=r3c2 caption of image_4 " +
		"image=r4c1 image_3=r4c2 body=r5c1 caption of image body_4=r5c2 caption of image_3 Slide Number Placeholder 2="
	if got != want {
		t.Errorf("reading order\n got %s\nwant %s", got, want)
	}
}

// The big-number box of a stat layout is told from its label and unit boxes by
// size, whatever the ids say.
func TestReadingOrderMarksTheFigureOfAStatLayout(t *testing.T) {
	phs := []types.PlaceholderInfo{
		box("body_3", types.PlaceholderBody, 1.237, 2.173, 4.4, 0.43, 24),
		box("body_4", types.PlaceholderBody, 1.237, 2.722, 4.4, 0.82, 60),
		box("body_5", types.PlaceholderBody, 1.237, 3.668, 4.4, 0.4, 16),
		box("body_8", types.PlaceholderBody, 6.669, 2.713, 4.4, 0.82, 60),
		box("title", types.PlaceholderTitle, 0.5, 0.6, 8.5, 0.6, 32),
		box("strip", types.PlaceholderBody, 0.5, 1.3, 12.3, 0.4, 20),
	}
	pos := map[string]string{}
	for _, h := range ReadingOrder(phs) {
		pos[phs[h.Index].ID] = h.Pos
	}
	// Columns count the boxes of the columns, not the strip over them.
	if pos["body_4"] != "r4c1" || pos["body_8"] != "r4c2" || pos["strip"] != "r2" || pos["title"] != "r1" {
		t.Errorf("positions = %v", pos)
	}
	roles := map[string]string{}
	for _, h := range ReadingOrder(phs) {
		roles[phs[h.Index].ID] = h.Role
	}
	if roles["body_4"] != "figure" || roles["body_8"] != "figure" || roles["body_3"] != "" || roles["body_5"] != "" {
		t.Errorf("roles = %v, want only body_4 and body_8 as figure", roles)
	}
	// A layout whose text is all one size has no figure.
	flat := []types.PlaceholderInfo{box("a", types.PlaceholderBody, 1, 1, 3, 1, 60), box("b", types.PlaceholderBody, 5, 1, 3, 1, 60)}
	for _, h := range ReadingOrder(flat) {
		if h.Role != "" {
			t.Errorf("equal sizes must mark no figure: %+v", h)
		}
	}
}
