package main

import (
	"context"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-66qpf: validate_pattern never says a pattern is too tall
// and too small in one response. The overfull verdict (BODY_TOO_LONG, measured
// against the content area) outranks the ink advisory, which counts only the
// text inside the boxes and so reads a tall grid of fixed-height cells as
// underfilled.
func TestValidatePatternNeverContradictsItself(t *testing.T) {
	reg := patterns.Default()
	pat, ok := reg.Get("capability-heatmap")
	if !ok {
		t.Fatal("capability-heatmap is not registered")
	}
	ex, ok := pat.(patterns.Exemplar)
	if !ok {
		t.Skip("capability-heatmap has no exemplar values")
	}
	// A fourth row per column is what made the old example overfull on the
	// shorter templates: the verdict is then BODY_TOO_LONG alone.
	crowded := ex.ExemplarValues().(*patterns.CapabilityHeatmapValues)
	for i := range crowded.Columns {
		crowded.Columns[i].Cells = append(crowded.Columns[i].Cells, patterns.CapabilityHeatmapCell{Text: "Extra activity", Tier: 1})
	}
	for _, tmpl := range []string{"modern-template", "modern", "midnight-blue", "warm-coral", "forest-green", "abstract"} {
		for name, values := range map[string]any{"example": ex.ExemplarValues(), "crowded": crowded} {
			t.Run(tmpl+"/"+name, func(t *testing.T) {
				mc := newTestMC(t, withBareConfig())
				res, err := mc.handleValidatePattern(context.Background(), makeRequest(map[string]any{
					"name": "capability-heatmap", "values": values, "theme_template": tmpl,
				}))
				if err != nil || res.IsError {
					t.Fatalf("validate_pattern failed: err=%v res=%+v", err, res)
				}
				env := patternValidationEnvelope(t, res)
				var tooLong, underfilled bool
				for _, f := range env.Findings {
					tooLong = tooLong || f.Code == "FIT.BODY_TOO_LONG"
					underfilled = underfilled || f.Code == "FIT.pattern_underfilled" || f.Code == "GRID.pattern_underfilled"
				}
				if tooLong && underfilled {
					t.Errorf("one response says the pattern is overfull (BODY_TOO_LONG) and underfilled: %+v", env.Findings)
				}
			})
		}
	}
}
