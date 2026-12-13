package generator

import (
	"context"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// An ordinary title keeps its words whole: a one-word closing title that is
// wider than its box at the layout size ("Discussio / n" on kent-126) shrinks
// until the word fits, as a divider title already did
// (go-slide-creator-9fgdk).
func TestOrdinaryTitleKeepsLongestWordWhole(t *testing.T) {
	const word = "Internationalisationstrategien"
	out := filepath.Join(t.TempDir(), "title.pptx")
	if _, err := Generate(context.Background(), GenerationRequest{
		TemplatePath: "../../templates/midnight-blue.pptx", OutputPath: out, ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{LayoutID: "slideLayout1", Content: []ContentItem{
			{PlaceholderID: "title", Type: ContentText, Value: word},
		}}},
	}); err != nil {
		t.Fatal(err)
	}
	slide := testutil.ReadZipEntryString(t, out, "ppt/slides/slide1.xml")
	m := regexp.MustCompile(`<a:rPr[^>]*\bsz="(\d+)"[^>]*></a:rPr><a:t>` + word).FindStringSubmatch(slide)
	if m == nil {
		t.Fatalf("title run has no baked size; the inherited size broke the word:\n%s", slide)
	}
	sz, _ := strconv.Atoi(m[1])
	box := regexp.MustCompile(`name="title".*?<a:ext cx="(\d+)"`).FindStringSubmatch(slide)
	if box == nil {
		t.Skip("title box not found")
	}
	cx, _ := strconv.ParseInt(box[1], 10, 64)
	need, ok := pptx.WordLineNeedEMU(word, "Calibri", float64(sz)/100, false, 0)
	if !ok {
		t.Skip("no measurement font")
	}
	if need > cx-2*91440 {
		t.Errorf("%s needs %d EMU at %d hpt, the title line holds %d", word, need, sz, cx-2*91440)
	}
}
