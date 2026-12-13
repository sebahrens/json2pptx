package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A synthesized "Blank + Title" layout carries the base layout's photograph and
// is where a deck's content slides land: the busy-background finding names it
// too, not only layouts tagged "content" (go-slide-creator-ral9v).
func TestReportBusyBackgroundCoversBlankTitleLayouts(t *testing.T) {
	ctx := newSinglePassContext("", nil, nil, true, nil)
	ctx.profile = &template.TemplateProfile{Layouts: []types.LayoutMetadata{
		{ID: "slideLayout5", Name: "Blank + Title", Tags: []string{"blank-title", "virtual-base"}, BusyBackground: true},
	}}
	ctx.slideContentMap = map[int]SlideSpec{1: {LayoutID: "slideLayout5"}}
	ctx.reportBusyBackground(1)
	if len(ctx.fitFindings) != 1 {
		t.Fatalf("findings = %d, want the deck-level busy-background finding", len(ctx.fitFindings))
	}
}
