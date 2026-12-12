package patterns

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The legend sits under the table and must never be crossed by it, at any
// supported size. A blank cell renders at the renderer's 18pt default, so a
// blank score is drawn as the legend's no-role mark and a blank in any table
// is measured at that default; whatever the grid cannot hold is refused with a
// fit finding rather than drawn overlapping (go-slide-creator-9y66e).
func TestRACILegendNeverOverlapsTheTable(t *testing.T) {
	p, _ := Default().Get("raci-matrix")
	ctx := ExpandContext{Theme: types.ThemeInfo{BodyFont: "Arial"}}
	for roles := 2; roles <= raciMaxRoles; roles++ {
		for rows := 3; rows <= 10; rows++ {
			t.Run(fmt.Sprintf("%dx%d", rows, roles), func(t *testing.T) {
				var names []any
				for r := 0; r < roles; r++ {
					names = append(names, fmt.Sprintf("Role %d", r+1))
				}
				var acts []any
				for i := 0; i < rows; i++ {
					scores := make([]any, roles)
					for r := range scores {
						scores[r] = ""
					}
					scores[i%roles] = "A"
					acts = append(acts, map[string]any{"activity": fmt.Sprintf("Activity %d is approved and reviewed", i+1), "scores": scores})
				}
				values := map[string]any{"roles": names, "activities": acts}
				if err := p.Validate(&values, nil, nil); err != nil {
					t.Fatalf("Validate: %v", err)
				}
				grid, err := p.Expand(ctx, &values, nil, nil)
				if err != nil {
					var ve *ValidationError
					if !errors.As(err, &ve) || ve.Code != ErrCodeBodyTooLong {
						t.Fatalf("a matrix that does not fit must be refused with a fit finding, got %v", err)
					}
					return
				}
				table := grid.Rows[0].Cells[0].Table
				for _, row := range table.Rows {
					for _, cell := range row {
						if cell.Content == "" {
							t.Fatalf("blank cell in %+v", row)
						}
					}
				}
				legend := grid.Rows[1]
				frame := 0.0
				for _, r := range grid.Rows {
					frame += r.MinHeight
				}
				if grid.Rows[0].MinHeight+grid.Gap+legend.MinHeight > frame+grid.Gap+.01 {
					t.Fatalf("legend row not reserved: %+v", grid.Rows)
				}
			})
		}
	}
}

// A blank cell in a native matrix table is measured at the 18pt default.
func TestTableGridMeasuresBlankCellsAtRendererDefault(t *testing.T) {
	height := func(cell string) float64 {
		c := &consultingCanvas{ctx: ExpandContext{Theme: types.ThemeInfo{BodyFont: "Arial"}}, name: "x", w: 700, h: 400, tableLegend: "legend",
			table: &jsonschema.TableInput{Headers: []string{"A", "B"}, ColumnWidths: []float64{1, 1}, Rows: [][]jsonschema.TableCellInput{{{Content: "r"}, {Content: cell}}}}}
		grid, err := c.tableGrid()
		if err != nil {
			t.Fatal(err)
		}
		return grid.Rows[0].MinHeight
	}
	if blank, full := height(""), height("x"); blank <= full {
		t.Fatalf("blank row %.1f must be taller than a filled row %.1f", blank, full)
	}
}

func TestRACILegendDoesNotClaimOneAccountablePerRowWhenARowHasNone(t *testing.T) {
	p, _ := Default().Get("raci-matrix")
	rows := func(scores ...[]any) []any {
		var out []any
		for i, s := range scores {
			out = append(out, map[string]any{"activity": string(rune('a' + i)), "scores": s})
		}
		return out
	}
	legend := func(acts []any) string {
		v := map[string]any{"roles": []any{"X", "Y", "Z"}, "activities": acts}
		grid := mustExpand(t, p, ExpandContext{}, &v, nil)
		return string(grid.Rows[1].Cells[0].Shape.Text)
	}
	if got := legend(rows([]any{"A", "R", "C"}, []any{"I", "A", ""}, []any{"I", "R/A", "C"})); !strings.Contains(got, "one per row") {
		t.Fatalf("every row has one A, legend should say so: %s", got)
	}
	if got := legend(rows([]any{"A", "R", "C"}, []any{"I", "R", "C"}, []any{"I", "R/A", "C"})); strings.Contains(got, "per row") {
		t.Fatalf("a row has no A, legend must not claim one per row: %s", got)
	}
}

// Role columns are sized to their longest header word at the size the table
// grows to: nine roles with long words keep each word whole (the table's
// growth is capped at the step that holds them), and a word no step holds is
// refused naming the role with a reduce_text fix, never broken inside the
// word (go-slide-creator-9wd7b).
func TestRACIHeaderWordsNeverBreak(t *testing.T) {
	p, _ := Default().Get("raci-matrix")
	ctx := ExpandContext{Theme: types.ThemeInfo{BodyFont: "Arial"}}
	build := func(roles ...string) map[string]any {
		var names, scores []any
		for _, r := range roles {
			names = append(names, r)
			scores = append(scores, "C")
		}
		scores[0] = "A"
		var acts []any
		for i := 0; i < 4; i++ {
			acts = append(acts, map[string]any{"activity": fmt.Sprintf("Activity %d", i+1), "scores": scores})
		}
		return map[string]any{"roles": names, "activities": acts}
	}
	ok := build("Board", "CRO", "Execs", "Business", "Owner", "Division", "Control", "2nd line", "Audit")
	grid, err := p.Expand(ctx, &ok, nil, nil)
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	table := grid.Rows[0].Cells[0].Table
	if table.MaxFontSize == 0 || table.MaxFontSize > 2000 {
		t.Errorf("table growth is not capped at a step that holds the header words: %d", table.MaxFontSize)
	}
	total := 0.0
	for _, w := range table.ColumnWidths {
		total += w
	}
	if table.ColumnWidths[0]/total > 0.5 {
		t.Errorf("activity column keeps %.0f%% of the width, role columns need it", 100*table.ColumnWidths[0]/total)
	}

	long := build("Board", "CRO", "Execs", "Business", "Owner", "Division", "Control", "Compliance", "Internationalisation")
	_, err = p.Expand(ctx, &long, nil, nil)
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.Code != ErrCodeBodyTooLong || ve.Path != "values.roles[8]" || ve.Fix == nil || ve.Fix.Kind != "reduce_text" {
		t.Fatalf("an unfittable header word must be refused at its role with a reduce_text fix, got %v", err)
	}
}
