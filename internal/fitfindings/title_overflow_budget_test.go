package fitfindings

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-b6u59: TITLE_OVERFLOW's shorten_title budget is the length
// title_wraps accepts, so the first fix does not land in the second finding.
func TestTitleOverflowBudgetIsTheComfortBudget(t *testing.T) {
	ph := &types.PlaceholderInfo{
		ID: "title", Type: types.PlaceholderTitle, FontSize: 4400,
		Bounds: types.BoundingBox{Width: 10515600, Height: 1280160},
	}
	title := strings.Repeat("The board is asked to approve the revised plan and budget ", 5)
	m := MeasureTitleInPlaceholder(title, ph)
	if !m.OK || !m.Overflow || m.MaxChars <= 0 {
		t.Fatalf("setup: measurement %+v is not an overflow with a budget", m)
	}
	f := m.FitFinding("/slides/1/content/0")
	if f == nil || f.Fix == nil {
		t.Fatal("no finding")
	}
	if got, _ := f.Fix.Params["max_chars"].(int); got != m.MaxChars {
		t.Errorf("max_chars = %v, want the comfort budget %d", f.Fix.Params["max_chars"], m.MaxChars)
	}
}
