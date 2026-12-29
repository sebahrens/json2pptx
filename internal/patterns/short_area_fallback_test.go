package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

// A short content area (a 4:3 or low-titled third-party template) is met by
// rearranging, not by shrinking or dropping text (go-slide-creator-wuls3).

func shortCtx(w, h float64) ExpandContext {
	return ExpandContext{LayoutBounds: LayoutBounds{Width: int64(w * 12700), Height: int64(h * 12700)}}
}

func TestAgendaTwoColumnsKeepSubtitles(t *testing.T) {
	v := &AgendaValues{
		Items:     []string{"Where we are", "What we found", "What we recommend", "What happens next"},
		Subtitles: []string{"Q3 against the plan", "Three findings from the review", "The decision we ask for", "The first ninety days"},
	}
	grid := mustExpand(t, &agenda{}, shortCtx(780, 150), v, &AgendaOverrides{})
	if len(grid.Rows) != 3 || len(grid.Rows[0].Cells) != 4 {
		t.Fatalf("want two rows of two sections and a rule, got %d rows of %d cells", len(grid.Rows), len(grid.Rows[0].Cells))
	}
	out, _ := json.Marshal(grid)
	for _, sub := range v.Subtitles {
		if !strings.Contains(string(out), sub) {
			t.Errorf("subtitle %q left off", sub)
		}
	}
	for _, w := range (&agenda{}).PostExpandWarnings(shortCtx(780, 150), v, &AgendaOverrides{}) {
		t.Errorf("unexpected warning: %s", w)
	}
}

func TestNumberedStepRowsFallBackToChevron(t *testing.T) {
	body := "Confirm budget, owner and timing before any work starts, and drop the deals that fail two of the three."
	v := &NumberedStepStripValues{Steps: []NumberedStepStripStep{
		{Label: "Qualify", Body: body}, {Label: "Discover", Body: body}, {Label: "Propose", Body: body}, {Label: "Close", Body: body},
	}}
	grid := mustExpand(t, &numberedStepStrip{}, shortCtx(782, 200), v, &NumberedStepStripOverrides{})
	if len(grid.Rows) != 2 || grid.Rows[0].Cells[0].Shape.Geometry != "chevron" {
		t.Fatalf("want a chevron strip over its details, got %d rows", len(grid.Rows))
	}
	for _, w := range (&numberedStepStrip{}).PostExpandWarnings(shortCtx(782, 200), v, &NumberedStepStripOverrides{}) {
		if strings.Contains(w, ErrCodeBodyTooLong) && strings.Contains(w, "rows need") {
			t.Errorf("unexpected warning: %s", w)
		}
	}
}

func TestImageTextSplitMetricsUnderPicture(t *testing.T) {
	v := &ImageTextSplitValues{
		Eyebrow: "Case study", Heading: "Two clearers migrated in one weekend",
		Body:    "Northbank ran the cutover on the rehearsed plan, with the reconciliation model checking every wave before it went live.",
		Bullets: []string{"Nine months from mandate to first wave", "No settlement breaks in the first month"},
		Metrics: []ImageTextSplitMetric{{Value: "2", Label: "clearers migrated"}, {Value: "0", Label: "settlement breaks"}},
	}
	ctx := shortCtx(782, 201)
	lay := itsMeasure(ctx, v, &ImageTextSplitOverrides{}, 782, 201)
	if !lay.metricsUnder {
		t.Fatalf("metrics stay over a text column that cannot hold them: %+v", lay)
	}
	grid := mustExpand(t, &imageTextSplit{}, ctx, v, &ImageTextSplitOverrides{})
	image, text := grid.Rows[0].Cells[0], grid.Rows[0].Cells[1]
	if image.Grid == nil || image.Grid.Rows[len(image.Grid.Rows)-1].Cells[0].Grid == nil || text.Grid != nil {
		t.Error("want the metric row under the picture and plain text beside it")
	}
}
