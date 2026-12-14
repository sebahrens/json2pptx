package patterns

import "testing"

func TestPairedSplitRanksRegions(t *testing.T) {
	cases := []struct {
		intent      string
		arrangement string
		kinds       []string
	}{
		{"revenue trend chart with the headline number and what it means", "main_left", []string{"chart", "stat", "text"}},
		{"table of segment margins with a takeaway callout", "columns", []string{"table", "text"}},
		{"photo of the site with text that explains it", "columns", []string{"image", "text"}},
		{"the loss chart beside commentary on its drivers", "columns", []string{"chart", "text"}},
		{"one big number with commentary on what it means", "columns", []string{"stat", "text"}},
	}
	for _, tc := range cases {
		res := RecommendVisual(Default(), tc.intent, nil, 5)
		top := res.Candidates[0]
		if top.Category != VisualCategoryKind || top.Name != RegionsKindName {
			t.Errorf("%q: top = %s %q, want the regions kind: %+v", tc.intent, top.Category, top.Name, res.Candidates)
			continue
		}
		arrangement, ordered, ok := RegionsArrangement(top.Composition)
		if !ok || arrangement != tc.arrangement || len(ordered) != len(tc.kinds) {
			t.Errorf("%q: arrangement %q regions %d (ok=%v), want %q with %v", tc.intent, arrangement, len(ordered), ok, tc.arrangement, tc.kinds)
			continue
		}
		for i, r := range ordered {
			if got := RegionKindFor(r); got != tc.kinds[i] {
				t.Errorf("%q: region %d = %q, want %q", tc.intent, i, got, tc.kinds[i])
			}
		}
	}
}

// Evidence named alone is not a pair: the regions kind must not outrank the
// single visual the intent asks for.
func TestPairedSplitNeedsAnExplanation(t *testing.T) {
	for _, intent := range []string{"quarterly revenue chart", "a table of segment margins", "a photo of the site", "one big number"} {
		res := RecommendVisual(Default(), intent, nil, 5)
		if top := res.Candidates[0]; top.Name == RegionsKindName {
			t.Errorf("%q: the regions kind leads an intent that names no explanation: %+v", intent, res.Candidates)
		}
	}
}

// Callouts pointing at parts of a picture are the image_case kind's.
func TestPairedSplitLeavesPictureCalloutsToImageCase(t *testing.T) {
	res := RecommendVisual(Default(), "a screenshot with two callouts pointing at parts of it", nil, 5)
	if top := res.Candidates[0]; top.Name == RegionsKindName {
		t.Errorf("picture callouts ranked the regions kind first: %+v", res.Candidates)
	}
}
