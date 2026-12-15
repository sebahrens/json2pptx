package fitfindings

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-b6u59: TITLE_OVERFLOW's shorten_title budget is the length
// validation leaves clean, so the first fix does not land in a second finding:
// a title cut to max_chars is not flagged at all (go-slide-creator-soiwq: the
// budget is what fits wrapped at the 20pt floor).
func TestTitleOverflowBudgetIsTheComfortBudget(t *testing.T) {
	ph := &types.PlaceholderInfo{
		ID: "title", Type: types.PlaceholderTitle, FontSize: 4400,
		Bounds: types.BoundingBox{Width: 10515600, Height: 1280160},
	}
	title := strings.Repeat("The board is asked to approve the revised plan and budget ", 12)
	m := MeasureTitleInPlaceholder(title, ph)
	if !m.OK || !m.Overflow || m.MaxChars <= 0 {
		t.Fatalf("setup: measurement %+v is not an overflow with a budget", m)
	}
	f := m.FitFinding("/slides/1/content/0")
	if f == nil || f.Fix == nil {
		t.Fatal("no finding")
	}
	if got, _ := f.Fix.Params["max_chars"].(int); got != m.MaxChars {
		t.Errorf("max_chars = %v, want the budget %d", f.Fix.Params["max_chars"], m.MaxChars)
	}
	cut := strings.TrimSpace(title[:m.MaxChars])
	if again := MeasureTitleInPlaceholder(cut, ph); again.Flagged() {
		t.Errorf("a title cut to max_chars (%d chars) is still flagged: %+v", len(cut), again)
	}
}
