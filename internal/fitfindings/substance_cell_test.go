package fitfindings

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
)

// "n/a" is an answer in a table cell, not exemplar copy; the same string as a
// bullet or a KPI value is still unfilled (go-slide-creator-sr5rg).
func TestEmptyCellValuesAreNotExemplarCopy(t *testing.T) {
	deck := func(slide string) *deckinput.PresentationInput {
		var in deckinput.PresentationInput
		if err := json.Unmarshal([]byte(`{"slides":[`+slide+`]}`), &in); err != nil {
			t.Fatal(err)
		}
		return &in
	}
	table := `{"layout_id":"blank-title","slide_type":"content","shape_grid":{"columns":1,"rows":[{"cells":[{"table":{"headers":["Site","Rate","Benchmark"],"rows":[
		[{"content":"Milton Keynes"},{"content":"2.1%"},{"content":"3.0%"}],
		[{"content":"Lyon"},{"content":"n/a"},{"content":"3.0%"}],
		[{"content":"Leeds"},{"content":"N/A"},{"content":"x"}],
		[{"content":"Cork"},{"content":"none"},{"content":"na"}],
		[{"content":"Bath"},{"content":"-"},{"content":"–"}]]}}]}]}}`
	if got := collectPlaceholderContentFindings(deck(table)); len(got) != 0 {
		t.Fatalf("n/a-style table cells flagged as exemplar copy: %+v", got)
	}
	// A masked figure in a cell is still unfilled.
	masked := `{"layout_id":"blank-title","slide_type":"content","shape_grid":{"columns":1,"rows":[{"cells":[{"table":{"headers":["Site","Rate"],"rows":[[{"content":"Lyon"},{"content":"XX%"}]]}}]}]}}`
	if got := collectPlaceholderContentFindings(deck(masked)); len(got) != 1 {
		t.Fatalf("a masked figure in a cell must still be flagged: %+v", got)
	}
	// Outside a cell n/a is still a placeholder.
	bullet := `{"layout_id":"content","slide_type":"content","content":[{"placeholder_id":"body","type":"bullets","bullets_value":["n/a"]}]}`
	if got := collectPlaceholderContentFindings(deck(bullet)); len(got) != 1 {
		t.Fatalf("a bare n/a bullet must still be flagged: %+v", got)
	}
}
