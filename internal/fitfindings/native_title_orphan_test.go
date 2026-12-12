package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A title that fits one line in a box whose layout sets no text inset must not
// be reported as an orphan because the check assumed a 0.1in inset on each
// side and the master's bold weight (go-slide-creator-io1nm: nine one-line
// iowa-32 titles were reported).
func TestNativeTitleOrphanUsesTheTitlesOwnInsets(t *testing.T) {
	text := "Strategy delivers measured revenue growth across all"
	const sizePt = 24.0
	m := NewGeomMeasurer(&types.ThemeInfo{BodyFont: "Roboto"})
	boldLine := m.WidthPt(text, sizePt, true)
	ph := &types.PlaceholderInfo{
		Type: types.PlaceholderTitle, FontFamily: "Roboto", FontSize: int(sizePt * 100), TextBold: true,
		Bounds:           types.BoundingBox{Width: int64((boldLine + 1) * types.EMUPerPoint), Height: int64(120 * types.EMUPerPoint)},
		TextInsetLeftEMU: 0,
	}
	item := &deckinput.ContentInput{Type: "text", PlaceholderID: "title", TextValue: &text}
	if _, f := nativeTitleLayoutReview(item, ph, "/slides/0/title"); f != nil {
		t.Errorf("one-line title with zero insets reported: %s", f.Message)
	}
}
