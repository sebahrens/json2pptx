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
