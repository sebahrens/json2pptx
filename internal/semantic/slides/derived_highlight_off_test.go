package slides

import "testing"

// An authored empty highlight_rows is the switch for "no highlight": the
// engine does not derive one from the sentence (go-slide-creator-fasjy).
func TestDerivedTableHighlightHonoursEmptyHighlightRows(t *testing.T) {
	body := derivedTable()
	body["highlight_rows"] = []any{}
	in := Input{Title: "Milton Keynes costs most", Body: body}
	out := WithDerivedHighlights("table", in)
	if got, _ := out.Body["highlight_rows"].([]any); len(got) != 0 {
		t.Fatalf("highlight_rows = %v, want the authored empty list kept", got)
	}
	if table := compiledTable(t, out.Body); table.Style != nil && len(table.Style.HighlightRows) != 0 {
		t.Errorf("compiled style = %+v, want no row highlighted", table.Style)
	}
}
