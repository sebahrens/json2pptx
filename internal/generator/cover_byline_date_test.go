package generator

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

func TestDatesInKeysTwoSpellingsOfADateAlike(t *testing.T) {
	a := datesIn("Jane Doe | 15 March 2026")
	b := datesIn("March 2026")
	c := datesIn("Mar. 15, 2026")
	if len(a) != 1 || len(b) != 1 || len(c) != 1 || a[0].key != b[0].key || a[0].key != c[0].key {
		t.Fatalf("keys differ: %+v %+v %+v", a, b, c)
	}
	if got := datesIn("Q3 review of 12 sites"); len(got) != 0 {
		t.Errorf("found a date in text without one: %+v", got)
	}
	if got := datesIn("2026-03-15"); len(got) != 1 || got[0].key != "2026-03-15" {
		t.Errorf("numeric date: %+v", got)
	}
}

func generateCoverWithByline(t *testing.T, static, byline string) (*GenerationResult, string) {
	t.Helper()
	tpl := templateWithLayout(t, map[string]func(string) string{
		"ppt/slideLayouts/slideLayout2.xml": insertBeforeSpTreeEnd(staticTextBox(static)),
	})
	out := filepath.Join(t.TempDir(), "out.pptx")
	res, err := Generate(context.Background(), GenerationRequest{
		TemplatePath:          tpl,
		OutputPath:            out,
		ExcludeTemplateSlides: true,
		Slides: []SlideSpec{{
			LayoutID: "slideLayout2", Byline: byline,
			Content: []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "Steering committee"}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return res, testutil.SlideXML(t, out, 1)
}

// go-slide-creator-4gpoz: a byline that states the date the cover layout
// already prints leaves that date out, and says so.
func TestBylineDateTheLayoutPrintsIsStatedOnce(t *testing.T) {
	res, slide := generateCoverWithByline(t, "March 2026", "Jane Doe | 15 March 2026")
	if !hasFinding(res.FitFindings, patterns.ErrCodeLayoutTextDuplicated, "") {
		t.Errorf("no %s finding: %+v", patterns.ErrCodeLayoutTextDuplicated, res.FitFindings)
	}
	if strings.Contains(slide, "15 March 2026") {
		t.Errorf("the byline still states the date the layout prints:\n%s", slide)
	}
	if !strings.Contains(slide, "Jane Doe") || strings.Contains(slide, "Jane Doe |") {
		t.Errorf("byline text not kept tidy:\n%s", slide)
	}
	// A date the layout does not print stays.
	res, slide = generateCoverWithByline(t, "March 2026", "Jane Doe | 2 April 2027")
	if hasFinding(res.FitFindings, patterns.ErrCodeLayoutTextDuplicated, "") || !strings.Contains(strings.ReplaceAll(slide, " ", " "), "2 April 2027") {
		t.Errorf("a different date was touched: %+v\n%s", res.FitFindings, slide)
	}
}

func TestBylineWithoutLayoutDateKeepsRestOfTheLine(t *testing.T) {
	ctx := &singlePassContext{}
	ctx.layoutStaticTextCache = map[string]map[string]bool{"l": {"march 2026": true}}
	for byline, want := range map[string]string{
		"Jane Doe | 15 March 2026":     "Jane Doe",
		"15 March 2026 · Board review": "Board review",
		"Board | 15 March 2026 | Jane": "Board | Jane",
		"15 March 2026":                "",
	} {
		rest, removed := ctx.bylineWithoutLayoutDate("l", byline)
		if rest != want || len(removed) != 1 {
			t.Errorf("%q -> %q (%v), want %q", byline, rest, removed, want)
		}
	}
}

// go-slide-creator-4gpoz: the cover byline warnings are coded findings.
func TestCoverBylineNotPlacedFindingIsBuilt(t *testing.T) {
	f := patterns.CoverBylineNotPlaced("/slides/0/byline", 1, "no_room_below_subtitle")
	if f.Code != patterns.ErrCodeCoverBylineNotPlaced || f.Action != "review" || f.Fix == nil || f.Fix.Params["cause"] != "no_room_below_subtitle" {
		t.Errorf("unexpected finding: %+v", f)
	}
}
