package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/tokens"
)

// The takeaway band on a 6.3in slide is written at 14pt x 0.472 = 6.6pt. The
// written-XML readability scan judged it against the unscaled floor and refused
// every slide that carried one (go-slide-creator-cm96b); at the slide's frame
// scale the same size is the same share of the page as 14pt on 7.5in.
func TestUnreadableAutofitScalesFloorWithSmallFrame(t *testing.T) {
	const band = `<p:sp><p:nvSpPr><p:cNvPr id="9" name="Takeaway"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/>` +
		`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="660" b="1"/><a:t>Revenue grew</a:t></a:r></a:p></p:txBody></p:sp>`
	path := func(string) string { return "/slides/0" }
	present := tokens.ViewingModePresentation

	if got := unreadableAutofitFindings(band, present, path, nil); len(got) != 1 {
		t.Fatalf("6.6pt on the standard frame is below the floor, got %+v", got)
	}
	if got := unreadableAutofitFindingsFramed(band, present, path, nil, 0.472); len(got) != 0 {
		t.Fatalf("6.6pt at frame scale 0.472 is a readable share of a small page, got %+v", got)
	}
	// Text smaller than the scaled floor still refuses.
	tiny := `<p:sp><p:nvSpPr><p:cNvPr id="9" name="T"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr/>` +
		`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr sz="300"/><a:t>x</a:t></a:r></a:p></p:txBody></p:sp>`
	if got := unreadableAutofitFindingsFramed(tiny, present, path, nil, 0.472); len(got) != 1 || got[0].Action != "refuse" {
		t.Fatalf("3pt must still refuse on a small frame, got %+v", got)
	}
	// A larger canvas keeps the standard floors.
	if got := unreadableAutofitFindingsFramed(band, present, path, nil, 2); len(got) != 1 {
		t.Fatalf("a larger frame must not relax the floor, got %+v", got)
	}
}
