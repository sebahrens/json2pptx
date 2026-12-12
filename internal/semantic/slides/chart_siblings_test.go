package slides

import "testing"

func siblingBar(cats string, extra string) string {
	return `{"kind":"chart","chart":{"type":"bar","data":{"categories":` + cats + `,"series":[{"name":"A","values":[3,1,2]}]` + extra + `}}}`
}

// go-slide-creator-ogkyc: charts of the same categories on one slide keep one
// order and one highlight unless an author says otherwise, and the author's
// payload is not mutated.
func TestAlignSiblingChartsKeepsOneOrderAndHighlight(t *testing.T) {
	cats := `["Lyon","Leeds","Gdansk"]`
	body := regionsBody(t, `{"regions":[`+siblingBar(cats, "")+`,`+siblingBar(cats, `,"sort":"desc","highlight":["Lyon"]`)+`,`+siblingBar(cats, "")+`,`+siblingBar(`["Other"]`, "")+`]}`)
	regions := RegionList(body)
	out := alignSiblingCharts(regions)

	get := func(i int) map[string]any { return regionChartData(out[i]) }
	if get(0)["sort"] != "desc" || get(2)["sort"] != "desc" {
		t.Errorf("siblings must take the first authored sort, got %v / %v", get(0)["sort"], get(2)["sort"])
	}
	for _, i := range []int{0, 2} {
		h, _ := get(i)["highlight"].([]any)
		if len(h) != 1 || h[0] != "Lyon" {
			t.Errorf("region %d highlight = %v, want [Lyon]", i, get(i)["highlight"])
		}
	}
	if _, set := get(3)["sort"]; set {
		t.Error("a chart over other categories must be left alone")
	}
	if _, set := regionChartData(regions[0])["sort"]; set {
		t.Error("the author's payload was mutated")
	}

	// Nothing authored: the authored order and no accent on any chart.
	plain := alignSiblingCharts(RegionList(regionsBody(t, `{"regions":[`+siblingBar(cats, "")+`,`+siblingBar(cats, "")+`]}`)))
	for i := range plain {
		d := regionChartData(plain[i])
		if h, ok := d["highlight"].([]any); d["sort"] != "none" || !ok || len(h) != 0 {
			t.Errorf("region %d = sort %v highlight %v, want none / []", i, d["sort"], d["highlight"])
		}
	}
}
