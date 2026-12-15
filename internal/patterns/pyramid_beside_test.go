package patterns

import (
	"encoding/json"
	"strings"
	"testing"
)

func pyramidTierTexts(t *testing.T, tiers []string) (labels, descriptions []string, columns int) {
	t.Helper()
	p, _ := Default().Get("pyramid")
	ctx := testThemeCtx()
	ctx.LayoutBounds.Width, ctx.LayoutBounds.Height = 10728960, 3199130
	grid := mustExpand(t, p, ctx, &PyramidValues{Tiers: tiers}, nil)
	var cols []float64
	if err := json.Unmarshal(grid.Columns, &cols); err != nil {
		t.Fatal(err)
	}
	for _, row := range grid.Rows {
		var found []string
		for _, c := range row.Cells {
			if c.Shape == nil {
				continue
			}
			var text struct {
				Paragraphs []struct {
					Content string `json:"content"`
				} `json:"paragraphs"`
			}
			if err := json.Unmarshal(c.Shape.Text, &text); err != nil || len(text.Paragraphs) == 0 {
				t.Fatalf("tier text: %v", err)
			}
			found = append(found, text.Paragraphs[0].Content)
		}
		labels = append(labels, found[0])
		d := ""
		if len(found) > 1 {
			d = found[1]
		}
		descriptions = append(descriptions, d)
	}
	return labels, descriptions, len(cols)
}

// Per-tier descriptions that do not fit inside their trapezoids stand beside
// the tiers, on the tier's row, instead of being refused or cut
// (go-slide-creator-8hraj).
func TestPyramidDescriptionsStandBesideWhenTheyDoNotFitInside(t *testing.T) {
	tiers := []string{
		"Board: sets risk appetite and approves the framework once a year",
		"Board Risk Committee: challenges the profile and reviews every breach",
		"Executive Risk Committee: decides risks above divisional authority",
		"Divisional risk forums: monthly review of risks and controls in each division",
		"Risk owners: keep the register current and report changes within days",
	}
	labels, descriptions, columns := pyramidTierTexts(t, tiers)
	if columns != 2*len(tiers)+1 {
		t.Fatalf("columns = %d, want the tier columns plus a gap and a description column", columns)
	}
	for i, tier := range tiers {
		label, desc, _ := strings.Cut(tier, ": ")
		if labels[i] != label {
			t.Errorf("tier %d label = %q, want %q", i, labels[i], label)
		}
		if !strings.EqualFold(descriptions[i], desc) || descriptions[i] == "" {
			t.Errorf("tier %d description = %q, want %q beside the tier", i, descriptions[i], desc)
		}
	}
}

// Plain labels, and descriptions that fit inside, keep the one-column pyramid.
func TestPyramidKeepsLabelsInsideWhenNothingNeedsRoom(t *testing.T) {
	_, descriptions, columns := pyramidTierTexts(t, []string{"Strategy", "Tactics", "Operations"})
	if columns != 5 || descriptions[0] != "" {
		t.Fatalf("columns = %d, descriptions = %v; a pyramid of labels is unchanged", columns, descriptions)
	}
}
