package slides

import "testing"

func TestDeriveKPIComparator(t *testing.T) {
	cases := []struct {
		in, caption, cmp string
		ok               bool
	}{
		{"Share of over-80s by 2030, up from 5.1%", "Share of over-80s by 2030", "↑ from 5.1%", true},
		{"Cost per line (down from EUR 1.21)", "Cost per line", "↓ from EUR 1.21", true},
		{"On-time dispatch, vs target 97%", "On-time dispatch", "vs target 97%", true},
		{"Margin, +2.1%-pt vs FY25", "Margin", "↑ +2.1%-pt vs FY25", true},
		{"Churn (-3 pts)", "Churn", "↓ -3 pts", true},
		{"Addressable market, 2026", "", "", false},
		{"Share up from the start of the year", "", "", false},
		{", up from 5%", "", "", false},
		{"Revenue, up from a base that was itself restated twice last year", "", "", false},
	}
	for _, c := range cases {
		caption, cmp, ok := deriveKPIComparator(c.in)
		if ok != c.ok || caption != c.caption || cmp != c.cmp {
			t.Errorf("deriveKPIComparator(%q) = %q, %q, %v; want %q, %q, %v", c.in, caption, cmp, ok, c.caption, c.cmp, c.ok)
		}
	}
}

func TestKPICellsDeriveComparatorOnlyWhenNoneAuthored(t *testing.T) {
	body := map[string]any{"kpis": []any{
		map[string]any{"value": "6.3%", "label": "Over-80s share, up from 5.1%"},
		map[string]any{"value": "7.5%", "label": "Growth, up from 5%", "comparator": "FY25: 5%"},
		map[string]any{"value": "1", "label": "Sites, up from 0", "delta": "+1"},
	}}
	cells, _ := kpiCells(body)
	if cells[0].Small != "Over-80s share" || cells[0].Comparator != "↑ from 5.1%" {
		t.Errorf("caption comparison not derived: %+v", cells[0])
	}
	if cells[1].Small != "Growth, up from 5%" || cells[1].Comparator != "FY25: 5%" {
		t.Errorf("an authored comparator was overridden: %+v", cells[1])
	}
	if cells[2].Small != "Sites, up from 0" || cells[2].Comparator != "" {
		t.Errorf("a card with an authored delta was rewritten: %+v", cells[2])
	}
}
