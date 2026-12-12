package slides

import "testing"

func textMatrix(score string) map[string]any {
	return map[string]any{
		"scale":       "text",
		"criteria":    []any{"Cost", "Service", "Risk", "Speed"},
		"recommended": "Hub",
		"options": []any{
			map[string]any{"name": "Hub", "scores": []any{"Lowest", score, "Low", "Fast"}},
			map[string]any{"name": "Spoke", "scores": []any{"Mid", "Stays below contract", "Mid", "Slow"}},
		},
	}
}

// go-slide-creator-et3e3: a 28-character text score no longer degrades the
// matrix (the cell wraps); one beyond what two lines hold falls back to a
// native table with the recommended row marked, never a bullet list.
func TestOptionMatrixLongTextScoreWrapsOrBecomesATable(t *testing.T) {
	body := textMatrix("Service stays below contract")
	if !OptionMatrixPatternFeasible(body) {
		t.Fatal("a 28-character text score must stay on the matrix")
	}
	slide, _, err := CompileOptionMatrix(Input{Title: "Options", Body: body})
	if err != nil || slide.Pattern == nil || slide.Pattern.Name != "table-highlight" {
		t.Fatalf("slide = %+v, err %v; want table-highlight", slide, err)
	}

	long := "Service stays below the contracted level in every quarter of the year"
	issues := OptionMatrixScoreIssues(textMatrix(long))
	if len(issues) != 1 || issues[0].Option != 0 || issues[0].Score != 1 || issues[0].Length != len(long) || issues[0].Limit != 40 {
		t.Fatalf("issues = %+v, want the one cell with its length and the 40-character limit", issues)
	}
	slide, _, err = CompileOptionMatrix(Input{Title: "Options", Body: textMatrix(long)})
	if err != nil || slide.Pattern != nil || slide.ShapeGrid == nil {
		t.Fatalf("slide = %+v, err %v; want a native table", slide, err)
	}
	table := slide.ShapeGrid.Rows[0].Cells[0].Table
	if table == nil || table.Style == nil || len(table.Style.HighlightRows) != 1 || table.Style.HighlightRows[0] != 1 {
		t.Fatalf("table = %+v, want the recommended row marked", table)
	}
	if table.Rows[0][2].Content != long {
		t.Errorf("score text = %q, want it kept whole", table.Rows[0][2].Content)
	}
}
