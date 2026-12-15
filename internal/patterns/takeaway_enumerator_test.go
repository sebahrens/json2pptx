package patterns

import "testing"

// A period after an enumerator, an initial or an abbreviation does not end the
// lead sentence (go-slide-creator-ro8wh): "b. Strengthen ..." stays whole.
func TestSplitBesideTakeawayKeepsEnumeratorsAndAbbreviations(t *testing.T) {
	cases := []struct {
		in, lead string
		support  int
	}{
		{"b. Strengthen the focus on digital skills. This will help strike a balance.", "b. Strengthen the focus on digital skills.", 1},
		{"1. Fix the data. Then report.", "1. Fix the data.", 1},
		{"Growth beat plan, e.g. in Asia, by 4 points. Costs held.", "Growth beat plan, e.g. in Asia, by 4 points.", 1},
		{"Led by J. Smith and Dr. Jones this year. Next steps follow.", "Led by J. Smith and Dr. Jones this year.", 1},
		{"Revenue rose in 2024. Margins held.", "Revenue rose in 2024.", 1},
	}
	for _, c := range cases {
		lead, support := SplitBesideTakeaway(c.in)
		if lead != c.lead || len(support) != c.support {
			t.Errorf("SplitBesideTakeaway(%q) = %q + %d points, want %q + %d", c.in, lead, len(support), c.lead, c.support)
		}
	}
}
