package fitfindings_test

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

func midnightBlueProfile(t *testing.T) *template.TemplateProfile {
	t.Helper()
	r, err := template.OpenTemplate(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	p, err := template.BuildProfile(r)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// A takeaway asked for beside the exhibit that the side panel cannot hold is
// drawn as the band, and the fit report says so (go-slide-creator-7m8fu).
func TestTakeawayBesideNoFitFinding(t *testing.T) {
	p := midnightBlueProfile(t)
	codes := func(takeaway, placement string) []string {
		input := &deckinput.PresentationInput{Slides: []deckinput.SlideInput{{Takeaway: takeaway, TakeawayPlacement: placement}}}
		var out []string
		for _, f := range fitfindings.CollectTakeawayFitFindings(input, p.Layouts, p.SlideWidth, p.SlideHeight) {
			if f.Code == patterns.ErrCodeTakeawayBesideNoFit {
				if f.Action != "info" || f.Path != "/slides/0/takeaway_placement" {
					t.Errorf("finding action %q path %q", f.Action, f.Path)
				}
			}
			out = append(out, f.Code)
		}
		return out
	}
	if got := codes("EMEA is now the cheapest region to serve.", "beside"); len(got) != 0 {
		t.Errorf("a one-line takeaway beside the exhibit raised %v", got)
	}
	long := strings.Repeat("A conclusion that keeps going well past one line. ", 24)
	if got := codes(long, "beside"); len(got) == 0 || got[0] != patterns.ErrCodeTakeawayBesideNoFit {
		t.Errorf("a takeaway too long for the side panel raised %v, want %s first", got, patterns.ErrCodeTakeawayBesideNoFit)
	}
	for _, code := range codes(long, "") {
		if code == patterns.ErrCodeTakeawayBesideNoFit {
			t.Error("a band takeaway raised the beside finding")
		}
	}
}

// A conclusion drawn on the chart (an emphasised callout) is the slide's
// "so what": takeaway_missing does not ask for another.
func TestEmphasisCalloutCountsAsTheTakeaway(t *testing.T) {
	title := "Revenue"
	chart := func(annotations ...any) *types.DiagramSpec {
		data := map[string]any{"categories": []any{"Q1", "Q2"}, "series": []any{map[string]any{"name": "Revenue", "values": []any{1, 2}}}}
		if len(annotations) > 0 {
			data["annotations"] = annotations
		}
		return &types.DiagramSpec{Type: "bar_chart", Data: data}
	}
	slide := func(spec *types.DiagramSpec) deckinput.SlideInput {
		return deckinput.SlideInput{Content: []deckinput.ContentInput{
			{PlaceholderID: "title", Type: "text", TextValue: &title},
			{PlaceholderID: "body", Type: "diagram", DiagramValue: spec},
		}}
	}
	callout := map[string]any{"kind": "callout", "x": 1, "y": 2, "text": "Q2 doubled.", "emphasis": true}
	if !fitfindings.SlideMissesTakeaway(slide(chart())) {
		t.Fatal("fixture: a bare chart under a topic title should miss its takeaway")
	}
	if fitfindings.SlideMissesTakeaway(slide(chart(callout))) {
		t.Error("an emphasised callout on the chart is not read as the takeaway")
	}
	plain := map[string]any{"kind": "callout", "x": 1, "y": 2, "text": "Q2"}
	if !fitfindings.SlideMissesTakeaway(slide(chart(plain))) {
		t.Error("an ordinary callout label is read as the takeaway")
	}

	values, err := json.Marshal(map[string]any{"chart": chart(callout), "insights": []any{"One.", "Two."}})
	if err != nil {
		t.Fatal(err)
	}
	split := deckinput.SlideInput{
		Content: []deckinput.ContentInput{{PlaceholderID: "title", Type: "text", TextValue: &title}},
		Pattern: &deckinput.PatternInput{Name: "chart-insights-split", Values: values},
	}
	if fitfindings.SlideMissesTakeaway(split) {
		t.Error("an emphasised callout inside chart-insights-split is not read as the takeaway")
	}
}
