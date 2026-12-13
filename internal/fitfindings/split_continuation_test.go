package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

func splitPage(title string, rowOffset int) deckinput.SlideInput {
	text := title
	return deckinput.SlideInput{
		SlideType: "content",
		Content: []deckinput.ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &text},
			{PlaceholderID: "body", Type: "table", TableValue: &deckinput.TableInput{Headers: []string{"A"}}},
		},
		Origin: &deckinput.SlideOrigin{SplitPage: true, RowOffset: rowOffset},
	}
}

// TestSplitContinuationPagesAreNotDuplicateOrMonotonous covers
// go-slide-creator-xnbnm: the pages the engine made from one split_slide
// share the author's title and are one exhibit, whatever the title suffix.
func TestSplitContinuationPagesAreNotDuplicateOrMonotonous(t *testing.T) {
	in := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{
		splitPage("Vendor matrix", 0), splitPage("Vendor matrix", 10), splitPage("Vendor matrix", 20), splitPage("Vendor matrix", 30),
	}}
	if got := CollectDuplicateTitleFindings(in); len(got) != 0 {
		t.Errorf("DUPLICATE_TITLE raised on split pages: %+v", got)
	}
	if got := CollectMonotonyFindings(in); len(got) != 0 {
		t.Errorf("DECK_MONOTONY raised on split pages: %+v", got)
	}
	if n, _, _ := DuplicateTitleSummary(in.Slides); n != 0 {
		t.Errorf("DuplicateTitleSummary counts %d split pages as duplicates", n)
	}
}
