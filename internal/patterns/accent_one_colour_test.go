package patterns

import (
	"encoding/json"
	"regexp"
	"testing"
)

// One brand accent is one colour per template (go-slide-creator-10knj). The
// journey-maturity-model current step deepened a mid-tone accent for its white
// label (#FD5108 -> #D54406) while the driver-tree root, the cycle-nodes
// highlight and the concentric-rings core drew the same accent raw, so a deck
// showed two oranges. Every solid accent1 fill a pattern paints under text now
// comes from accentFillAndInk, and its colour is the same in all of them.
func TestSolidAccentFillIsOneColourAcrossPatterns(t *testing.T) {
	cases := []struct{ name, values string }{
		{"driver-tree", `{"root":{"label":"Net Benefits","unit":"($m)"},"branches":[{"label":"Revenue","leaves":["Outages","Flexibility"]},{"label":"Cost","leaves":["Maintenance","Overtime"]}]}`},
		{"cycle-nodes", `{"steps":[{"label":"Plan","description":"Set the target"},{"label":"Do","description":"Run it"},{"label":"Check","description":"Compare"},{"label":"Act","description":"Standardise"}],"highlight":3}`},
		{"concentric-rings", `{"layers":[{"label":"Core","description":"Retail banking"},{"label":"Adjacent","description":"Wealth"},{"label":"Partners","description":"Fintech"}]}`},
		{"journey-maturity-model", `{"stages":[{"label":"Initial","description":"Ad hoc"},{"label":"Developing","description":"Repeatable"},{"label":"Defined","description":"Standard","current":true},{"label":"Managed","description":"Measured"},{"label":"Optimising","description":"Embedded"}]}`},
	}
	// p-style's #FD5108: lt1 reads at about 3.5:1, below the 4.5 bar.
	ctx := ctxWithAccent1("#FD5108")
	solidAccent1 := regexp.MustCompile(`"fill":("accent1"|\{"color":"accent1","shade":\d+\})`)
	seen := map[string][]string{}
	for _, tc := range cases {
		p, ok := Default().Get(tc.name)
		if !ok {
			t.Fatalf("%s not registered", tc.name)
		}
		values := p.NewValues()
		if err := json.Unmarshal([]byte(tc.values), values); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		overrides := p.NewOverrides()
		if err := json.Unmarshal([]byte(`{"accent":"accent1"}`), overrides); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		grid := mustExpand(t, p, ctx, values, overrides)
		data, err := json.Marshal(grid)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range solidAccent1.FindAllStringSubmatch(string(data), -1) {
			seen[m[1]] = append(seen[m[1]], tc.name)
		}
	}
	if len(seen) == 0 {
		t.Fatal("no solid accent1 fill found: the scan has drifted")
	}
	if len(seen) != 1 {
		t.Fatalf("one accent drew as %d different fills across patterns: %v", len(seen), seen)
	}
	if _, raw := seen[`"accent1"`]; raw {
		t.Errorf("solid accent1 stayed raw where lt1 misses the 4.5 bar: %v", seen)
	}
}
