package patterns

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitBesideTakeaway(t *testing.T) {
	cases := []struct {
		name, in, lead string
		support        []string
	}{
		{"one sentence", "EMEA is now the cheapest region to serve.", "EMEA is now the cheapest region to serve.", nil},
		{"lines are points", "Labour drives the case.\nMaintenance adds EUR 2m.\n- Payback is year four.", "Labour drives the case.", []string{"Maintenance adds EUR 2m.", "Payback is year four."}},
		{"sentences are points", "Labour drives the case. Maintenance adds EUR 2m a year. Payback is year four.", "Labour drives the case.", []string{"Maintenance adds EUR 2m a year.", "Payback is year four."}},
		{"decimals are not sentence ends", "Cost per line is EUR 1.06 on average.", "Cost per line is EUR 1.06 on average.", nil},
		{"more than three points keep their text", "A.\nB.\nC.\nD.\nE.", "A.", []string{"B.", "C.", "D. E."}},
	}
	for _, c := range cases {
		lead, support := SplitBesideTakeaway(c.in)
		if lead != c.lead || !reflect.DeepEqual(support, c.support) {
			t.Errorf("%s: got %q %q, want %q %q", c.name, lead, support, c.lead, c.support)
		}
	}
}

func TestFlattenTakeaway(t *testing.T) {
	if got := FlattenTakeaway("One.\n- Two.\n\nThree."); got != "One. Two. Three." {
		t.Errorf("flatten = %q", got)
	}
	if got := FlattenTakeaway("Plain line."); got != "Plain line." || strings.Contains(got, "\n") {
		t.Errorf("flatten changed a single line: %q", got)
	}
}
