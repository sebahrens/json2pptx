package slides

import "testing"

func derivedTable() map[string]any {
	return map[string]any{
		"headers": []any{"Site", "Cost"},
		"rows": []any{
			[]any{"Milton Keynes", "1.21"},
			[]any{"Lyon", "1.05"},
			[]any{"Leipzig", "0.98"},
		},
	}
}

func TestDerivedTableHighlightNamedByTakeaway(t *testing.T) {
	in := Input{Title: "Cost per line by site", Takeaway: "Milton Keynes is the most expensive site", Body: derivedTable()}
	out := WithDerivedHighlights("table", in)
	got, _ := out.Body["highlight_rows"].([]any)
	if len(got) != 1 || got[0] != float64(0) {
		t.Fatalf("highlight_rows = %v, want row 0", got)
	}
	if _, set := in.Body["highlight_rows"]; set {
		t.Error("the caller's body was edited in place")
	}
	table := compiledTable(t, out.Body)
	if table.Style == nil || len(table.Style.HighlightRows) != 1 || table.Style.HighlightRows[0] != 1 {
		t.Errorf("compiled style = %+v, want row 1 highlighted", table.Style)
	}
}

func TestDerivedTableHighlightYieldsToAuthorAndAmbiguity(t *testing.T) {
	body := derivedTable()
	body["highlight_rows"] = []any{"Lyon"}
	in := Input{Title: "Milton Keynes costs most", Body: body}
	if got := WithDerivedHighlights("table", in); got.Body["highlight_rows"].([]any)[0] != "Lyon" {
		t.Error("an authored highlight was replaced")
	}
	both := Input{Title: "Lyon and Leipzig beat Milton Keynes", Body: derivedTable()}
	if got := WithDerivedHighlights("table", both); got.Body["highlight_rows"] != nil {
		t.Error("a sentence naming three rows singled one out")
	}
	none := Input{Title: "Cost per line by site", Body: derivedTable()}
	if got := WithDerivedHighlights("table", none); got.Body["highlight_rows"] != nil {
		t.Error("a sentence naming no row highlighted one")
	}
}

func derivedChartBody(insight string) map[string]any {
	return map[string]any{
		"chart": map[string]any{
			"type": "bar_chart",
			"data": map[string]any{
				"categories": []any{"Sweden", "Denmark", "Norway"},
				"series":     []any{map[string]any{"name": "Tender value", "values": []any{1.0, 2.0, 3.0}}},
			},
		},
		"insights": []any{insight},
	}
}

func TestDerivedChartHighlightNamedByTitleTakeawayOrInsight(t *testing.T) {
	for name, in := range map[string]Input{
		"title":    {Title: "Norway renews last", Body: derivedChartBody("Three tenders")},
		"takeaway": {Title: "Tenders", Takeaway: "Norway renews last", Body: derivedChartBody("Three tenders")},
		"insight":  {Title: "Tenders", Body: derivedChartBody("Norway renews last")},
	} {
		out := WithDerivedHighlights("chart_insight", in)
		data := out.Body["chart"].(map[string]any)["data"].(map[string]any)
		hl, _ := data["highlight"].([]any)
		if len(hl) != 1 || hl[0] != "Norway" {
			t.Errorf("%s: highlight = %v, want [Norway]", name, hl)
		}
		orig := in.Body["chart"].(map[string]any)["data"].(map[string]any)
		if _, set := orig["highlight"]; set {
			t.Errorf("%s: the caller's chart data was edited in place", name)
		}
	}
	authored := derivedChartBody("Norway renews last")
	authored["chart"].(map[string]any)["data"].(map[string]any)["highlight"] = []any{"Sweden"}
	out := WithDerivedHighlights("chart_insight", Input{Title: "Norway", Body: authored})
	if hl := out.Body["chart"].(map[string]any)["data"].(map[string]any)["highlight"].([]any); hl[0] != "Sweden" {
		t.Error("an authored highlight was replaced")
	}
}
