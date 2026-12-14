package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

// The decision cards are a 5% neutral tint behind dk1 text by default, which
// overrides.takeaway_emphasis "bar" names; "band" is the dark neutral card
// (go-slide-creator-8n3ai).
func TestNextStepsDecisionsBarOverride(t *testing.T) {
	p := &nextSteps{}
	vals := p.ExemplarValues().(*NextStepsValues)
	ctx := restraintCtx()

	for _, e := range []string{"bar", "band"} {
		if err := p.Validate(vals, &NextStepsOverrides{TakeawayEmphasis: e}, nil); err != nil {
			t.Fatalf("takeaway_emphasis %s must validate: %v", e, err)
		}
	}
	err := p.Validate(vals, &NextStepsOverrides{TakeawayEmphasis: "subtle"}, nil)
	if err == nil || !strings.Contains(err.Error(), "overrides.takeaway_emphasis must be bar") {
		t.Errorf("takeaway_emphasis subtle must be refused with the allowed value, got %v", err)
	}

	band := mustExpand(t, p, ctx, vals, &NextStepsOverrides{TakeawayEmphasis: "band"})
	bar := mustExpand(t, p, ctx, vals, nil)
	named := mustExpand(t, p, ctx, vals, &NextStepsOverrides{TakeawayEmphasis: "bar"})
	if a, b := mustJSON(t, bar), mustJSON(t, named); a != b {
		t.Errorf("takeaway_emphasis bar should be the default look")
	}

	// The last row is the last decision card: [numeral, text], both filled.
	lastBand := band.Rows[len(band.Rows)-1]
	wantFill, _ := TakeawayBandTone(ctx)
	if len(lastBand.Cells) != 2 || string(lastBand.Cells[1].Shape.Fill) != string(wantFill) {
		t.Fatalf("band decision card should be two cells in the band tone, got %d cells", len(lastBand.Cells))
	}
	lastBar := bar.Rows[len(bar.Rows)-1]
	if len(lastBar.Cells) != 2 {
		t.Fatalf("decision card should be [numeral, text], got %d cells", len(lastBar.Cells))
	}
	num, text := lastBar.Cells[0], lastBar.Cells[1]
	if string(num.Shape.Fill) != string(text.Shape.Fill) || string(text.Shape.Fill) == `"none"` || len(text.Shape.Fill) == 0 {
		t.Errorf("the card is one tint across both cells, got %s / %s", num.Shape.Fill, text.Shape.Fill)
	}
	if !strings.Contains(string(text.Shape.Text), `"color":"dk1"`) {
		t.Errorf("the decision is set in dk1: %s", text.Shape.Text)
	}
	// The schema names the override.
	raw, _ := json.Marshal(p.Schema())
	if !strings.Contains(string(raw), `"takeaway_emphasis"`) {
		t.Error("next-steps schema does not document overrides.takeaway_emphasis")
	}
}
