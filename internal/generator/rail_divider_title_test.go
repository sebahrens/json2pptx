package generator

import (
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// studio-rail's divider title box is a 1.6in rail: "Appendix" cannot stand
// whole there at the 28pt floor and was drawn "Append / ix". The title moves
// into the open field beside the rail (go-slide-creator-vb65n).
func TestRailDividerMovesAWordTooWideForTheRail(t *testing.T) {
	out, findings := generateRailDivider(t, "Appendix")
	for _, f := range findings {
		if f.Code == patterns.ErrCodeTitleTruncated {
			t.Fatalf("divider title still refused: %+v", f)
		}
	}
	slide := testutil.ReadZipEntryString(t, out, "ppt/slides/slide1.xml")
	m := regexp.MustCompile(`name="title"[\s\S]*?<a:off x="(\d+)"[\s\S]*?<a:ext cx="(\d+)"`).FindStringSubmatch(slide)
	if m == nil {
		t.Fatalf("title has no transform: %s", slide)
	}
	x, _ := strconv.ParseInt(m[1], 10, 64)
	cx, _ := strconv.ParseInt(m[2], 10, 64)
	const railRight, numberLeft = 1737360, 5760720
	if x <= railRight || x+cx > numberLeft {
		t.Errorf("title at x=%d cx=%d, want between the rail (%d) and the number (%d)", x, cx, railRight, numberLeft)
	}
}
