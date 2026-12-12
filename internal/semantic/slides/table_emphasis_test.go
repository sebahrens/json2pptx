package slides

import "testing"

// go-slide-creator-lz9rz: rows can be highlighted by index or cell text, a
// cell object keeps bold / emphasis, and **bold** is not literal asterisks.
func TestTableRowHighlightBoldAndEmphasis(t *testing.T) {
	table := compiledTable(t, segmentTable(map[string]any{"highlight_rows": []any{"SMB", float64(0), "Nowhere"}}))
	if table.Style == nil || len(table.Style.HighlightRows) != 2 || table.Style.HighlightRows[0] != 1 || table.Style.HighlightRows[1] != 2 {
		t.Errorf("highlight_rows = %+v, want 1-based rows [1 2]", table.Style)
	}
	if got := TableUnresolvedHighlightRows(segmentTable(map[string]any{"highlight_rows": []any{"SMB", "Nowhere"}})); len(got) != 1 || got[0] != "Nowhere" {
		t.Errorf("unresolved = %v, want [Nowhere]", got)
	}

	body := segmentTable(nil)
	body["rows"] = []any{
		[]any{"**Enterprise**", map[string]any{"content": "$41.2M", "emphasis": "good"}, map[string]any{"text": "x", "bold": true, "fill": "accent2"}},
	}
	table = compiledTable(t, body)
	row := table.Rows[0]
	if row[0].Content != "Enterprise" || !row[0].Bold {
		t.Errorf("**bold** cell = %+v, want bold Enterprise without asterisks", row[0])
	}
	if row[1].Emphasis != "good" || row[1].Content != "$41.2M" {
		t.Errorf("emphasis cell = %+v", row[1])
	}
	if !row[2].Bold || row[2].Conditional == nil || row[2].Conditional.Fill != "accent2" {
		t.Errorf("bold+fill cell = %+v", row[2])
	}
}

// go-slide-creator-pwrlu: totals_row styles the row labelled as the total and
// never restyles a plain last line item.
func TestTableTotalsRowMarksTheTotalOnly(t *testing.T) {
	plain := segmentTable(map[string]any{"totals_row": true})
	if table := compiledTable(t, plain); table.Style != nil && table.Style.TotalsRow {
		t.Errorf("plain last row restyled as total: %+v", table.Style)
	}
	if !TableTotalsRowUnmatched(plain) {
		t.Error("totals_row with no total row should be reported")
	}
	withTotal := segmentTable(map[string]any{"totals_row": true})
	withTotal["rows"] = append(withTotal["rows"].([]any), []any{"Total", "$38.0M", "$50.1M"})
	if table := compiledTable(t, withTotal); table.Style == nil || !table.Style.TotalsRow {
		t.Errorf("Total row not styled: %+v", table.Style)
	}
	if TableTotalsRowUnmatched(withTotal) {
		t.Error("labelled total row should not be reported")
	}
}
