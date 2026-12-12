package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A content slide on a layout whose artwork is spread over the page is
// reported once per deck, naming the layout; cover, section and plain layouts
// are not (go-slide-creator-vp9ll).
func TestReportBusyBackgroundOncePerDeckForContentLayouts(t *testing.T) {
	ctx := newSinglePassContext("", nil, nil, true, nil)
	ctx.profile = &template.TemplateProfile{Layouts: []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Cover", Tags: []string{"title-slide", "content"}, BusyBackground: true},
		{ID: "slideLayout2", Name: "Plain", Tags: []string{"content"}},
		{ID: "slideLayout3", Name: "Busy Body", Tags: []string{"content"}, BusyBackground: true},
	}}
	ctx.slideContentMap = map[int]SlideSpec{
		1: {LayoutID: "slideLayout1"},
		2: {LayoutID: "slideLayout2"},
		3: {LayoutID: "slideLayout3"},
		4: {LayoutID: "slideLayout3"},
	}
	for n := 1; n <= 4; n++ {
		ctx.reportBusyBackground(n)
	}
	if len(ctx.fitFindings) != 1 {
		t.Fatalf("findings = %d, want exactly one for the deck", len(ctx.fitFindings))
	}
	f := ctx.fitFindings[0]
	if f.Code != patterns.ErrCodeContentOverChrome || f.Action != "review" {
		t.Errorf("finding = %s / %s, want CONTENT_OVER_CHROME review", f.Code, f.Action)
	}
	if !strings.Contains(f.Message, `"Busy Body"`) || !strings.HasPrefix(f.Message, "slide 3:") {
		t.Errorf("message does not name the layout and its first slide: %s", f.Message)
	}
}
