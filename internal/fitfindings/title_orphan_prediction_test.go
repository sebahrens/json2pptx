package fitfindings

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TestTitleOrphanIsJudgedOnTheWrittenTitle: generation narrows a widowed title
// with a right margin, so validate reports an orphan only where that repair
// cannot hold (go-slide-creator-io1nm).
func TestTitleOrphanIsJudgedOnTheWrittenTitle(t *testing.T) {
	ph := &types.PlaceholderInfo{
		ID: "title", Type: types.PlaceholderTitle, FontFamily: "Arial", FontSize: 2800,
		Bounds: types.BoundingBox{Width: 300 * 12700, Height: 200 * 12700},
	}
	words := strings.Fields("Two onboarding steps feed a six-phase operating loop and the monthly review is the weakest phase of all that we run across every site in the network today")
	var repaired, left, clean int
	for n := 4; n <= len(words); n++ {
		title := strings.Join(words[:n], " ")
		item := &deckinput.ContentInput{PlaceholderID: "title", Type: "text", TextValue: &title}
		in := generator.TitleFitInputForPlaceholder(title, ph)
		res, _ := generator.MeasureTitleFit(in)
		widow, balanced, ok := generator.PredictTitleWidow(in, res)
		if !ok {
			t.Fatalf("%q not measurable", title)
		}
		_, f := nativeTitleLayoutReview(item, ph, "/slides/0/content/0")
		flagged := f != nil
		switch {
		case widow && balanced:
			repaired++
			if flagged {
				t.Errorf("repaired widow reported: %q", title)
			}
		case widow:
			left++
			if !flagged {
				t.Errorf("unrepaired widow missed: %q", title)
			}
		default:
			clean++
			if flagged {
				t.Errorf("title with a multi-word last line reported: %q", title)
			}
		}
	}
	if repaired == 0 || left == 0 || clean == 0 {
		t.Fatalf("scan did not cover every case: repaired=%d left=%d clean=%d", repaired, left, clean)
	}
}
