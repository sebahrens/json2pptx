package semantic

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// Regions host the pattern-backed kinds (go-slide-creator-qt3n6, x2b7z): an
// exhibit and its evidence share one slide.

func riskRegion() map[string]any {
	return map[string]any{"kind": "risk_heatmap", "size_pct": 55, "heading": "Risk position", "items": []any{
		map[string]any{"name": "Vendor lock-in", "likelihood": "high", "impact": "high"},
		map[string]any{"name": "Data migration", "likelihood": "medium", "impact": "high"},
		map[string]any{"name": "Key staff exit", "likelihood": "low", "impact": "high"},
	}}
}

func mitigationsRegion(columns, rows int) map[string]any {
	headers := make([]any, columns)
	row := make([]any, columns)
	for i := range headers {
		headers[i] = "H" + string(rune('A'+i))
		row[i] = "x"
	}
	data := make([]any, rows)
	for i := range data {
		data[i] = row
	}
	return map[string]any{"kind": "table", "size_pct": 45, "heading": "Mitigations", "headers": headers, "rows": data}
}

func TestRegionsHostRiskHeatmapBesideTable(t *testing.T) {
	body := map[string]any{"arrangement": "columns", "regions": []any{riskRegion(), mitigationsRegion(4, 6)}}
	slide, _ := compileRegionsOK(t, body)
	cell := slide.ShapeGrid.Rows[0].Cells[0]
	// The heat map is under its heading row, in the region's own grid.
	p := cellPattern(t, cell.Grid.Rows[1].Cells[0])
	if p.Name != "risk-heatmap" {
		t.Fatalf("risk_heatmap region compiled to %q, want risk-heatmap", p.Name)
	}
	if ds := Validate(regionsSpec(body), StrictnessWarn); findingAt(ds, diagnostics.CodeSemanticDensity, "slides[0].regions[1].rows") != nil {
		t.Errorf("a 7-line table in a full-height column was refused: %v", ds)
	}
}

func TestRegionsHostOptionMatrixAndBridge(t *testing.T) {
	body := map[string]any{"arrangement": "main_left", "regions": []any{
		map[string]any{"kind": "option_matrix", "size_pct": 60, "criteria": []any{"Cost", "Risk"}, "recommended": "B",
			"options": []any{
				map[string]any{"name": "A", "scores": []any{2, 3}},
				map[string]any{"name": "B", "scores": []any{3, 4}},
			}},
		map[string]any{"kind": "bridge", "unit": "$m", "columns": []any{
			map[string]any{"label": "Today", "type": "total", "value": 100},
			map[string]any{"label": "Saving", "type": "delta", "value": -20},
			map[string]any{"label": "Target", "type": "total", "value": 80},
		}},
		map[string]any{"kind": "text", "bullets": []any{"Savings land from Q2"}},
	}}
	slide, _ := compileRegionsOK(t, body)
	g := slide.ShapeGrid
	if p := cellPattern(t, g.Rows[0].Cells[0]); p.Name != "table-highlight" {
		t.Errorf("option_matrix region compiled to %q, want table-highlight", p.Name)
	}
	if p := cellPattern(t, g.Rows[0].Cells[1].Grid.Rows[0].Cells[0]); p.Name != "waterfall-bridge" {
		t.Errorf("bridge region compiled to %q, want waterfall-bridge", p.Name)
	}
}

func TestRegionPatternKindsRefuseWhatThePatternRefuses(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(r map[string]any)
		path string
	}{
		{"risk level off the grid", func(r map[string]any) {
			r["items"].([]any)[0].(map[string]any)["impact"] = "enormous"
		}, "slides[0].regions[0].items"},
		{"risk unknown field", func(r map[string]any) { r["mitigations"] = []any{} }, "slides[0].regions[0].mitigations"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			risk := riskRegion()
			tc.edit(risk)
			body := map[string]any{"arrangement": "columns", "regions": []any{risk, mitigationsRegion(3, 3)}}
			ds := Validate(regionsSpec(body), StrictnessWarn)
			found := false
			for _, d := range ds {
				if d.Path == tc.path && d.Severity == diagnostics.SeverityError {
					found = true
				}
			}
			if !found {
				t.Fatalf("want an error at %s, got %v", tc.path, ds)
			}
		})
	}
}

// A table's bounds follow the room its region has: wider in a full-width
// row, taller in a full-height column, the half-slide 4 x 6 otherwise.
func TestRegionTableBoundsFollowTheRoom(t *testing.T) {
	check := func(arrangement string, columns, rows int, regions func(table map[string]any) []any) bool {
		body := map[string]any{"arrangement": arrangement, "regions": regions(mitigationsRegion(columns, rows))}
		ds := Validate(regionsSpec(body), StrictnessWarn)
		return findingAt(ds, diagnostics.CodeSemanticDensity, "slides[0].regions[1].headers") == nil &&
			findingAt(ds, diagnostics.CodeSemanticDensity, "slides[0].regions[1].rows") == nil
	}
	text := map[string]any{"kind": "text", "body": "Note."}
	asSecond := func(table map[string]any) []any { return []any{text, table} }
	if check("quad", 5, 3, func(table map[string]any) []any { return []any{text, table, text, text} }) {
		t.Error("a 5-column table in a quad cell was accepted")
	}
	if !check("columns", 4, 8, asSecond) {
		t.Error("an 8-row table in a full-height column was refused")
	}
	if check("columns", 5, 3, asSecond) {
		t.Error("a 5-column table in a half-width column was accepted")
	}
}
