package fitfindings

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Text on layouts with a gradient or picture background is reported ONCE per
// deck, however many such layouts and slides there are, with "set a plain
// layout" as the fix (W17DIAG: the finding fired per layout and per slide with
// no remedy anybody acted on).
func TestUnknownLayoutBackgroundIsReportedOncePerDeck(t *testing.T) {
	layouts := []types.LayoutMetadata{
		{ID: "layout-a", Name: "Purple Text", BackgroundUnknown: true},
		{ID: "layout-b", Name: "Photo Text", BackgroundUnknown: true},
		{ID: "layout-c", Name: "Plain"},
	}
	text := []deckinput.ContentInput{{Type: "text", PlaceholderID: "body"}}
	input := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{
		{LayoutID: "layout-c", Content: text},
		{LayoutID: "layout-a", Content: text},
		{LayoutID: "layout-b", Content: text},
		{LayoutID: "layout-a", Content: text},
	}}
	got := CollectUnknownLayoutBackgroundFindings(input, layouts)
	if len(got) != 1 {
		t.Fatalf("%d findings, want exactly one for the deck: %+v", len(got), got)
	}
	f := got[0]
	if f.Code != patterns.ErrCodeTextOverImageUnverified || f.Action != "info" || f.Path != "/slides/1/background" {
		t.Errorf("finding = %+v", f)
	}
	for _, want := range []string{`"Purple Text"`, `"Photo Text"`, "slide 2 and slides 3, 4", "set a plain layout"} {
		if !strings.Contains(f.Message, want) {
			t.Errorf("message lacks %q: %s", want, f.Message)
		}
	}
	if hint, _ := f.Fix.Params["hint"].(string); !strings.Contains(hint, "set a plain layout") {
		t.Errorf("fix hint = %q", hint)
	}
}
