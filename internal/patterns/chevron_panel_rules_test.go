package patterns

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// Every panel under a row of chevrons is framed left and right, by the row's
// side rules or by its own outline (go-slide-creator-hy3ro).
func TestChevronPanelRowsHaveSideRules(t *testing.T) {
	cases := []struct {
		name, pattern string
		values        func(p Pattern) any
		overrides     any
	}{
		{name: "value-chain", pattern: "value-chain"},
		{name: "phase-roadmap", pattern: "phase-roadmap"},
		{name: "numbered-step-strip chevron", pattern: "numbered-step-strip", values: func(p Pattern) any {
			v := p.(interface{ ExemplarValues() any }).ExemplarValues().(*NumberedStepStripValues)
			v.Style = numberedStepStripChevron
			return v
		}},
		{name: "timeline-horizontal chevron", pattern: "timeline-horizontal", overrides: &TimelineHorizontalOverrides{Style: "chevron"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p, ok := Default().Get(tc.pattern)
			if !ok {
				t.Fatalf("pattern %q not registered", tc.pattern)
			}
			values := p.(interface{ ExemplarValues() any }).ExemplarValues()
			if tc.values != nil {
				values = tc.values(p)
			}
			overrides := tc.overrides
			if overrides == nil {
				overrides = p.NewOverrides()
			}
			grid, err := p.Expand(ExpandContext{}, values, overrides, nil)
			if err != nil {
				t.Fatal(err)
			}
			panelRows, afterChevrons := 0, false
			for i, row := range grid.Rows {
				pointed, panels := 0, 0
				for _, c := range row.Cells {
					if c == nil || c.Shape == nil {
						continue
					}
					switch c.Shape.Geometry {
					case "homePlate", "chevron", "notchedRect":
						pointed++
					case "rect":
						panels++
					}
				}
				if pointed > 1 {
					afterChevrons = true
					continue
				}
				if !afterChevrons || panels < 2 {
					continue
				}
				panelRows++
				if row.Rule == shapegrid.RowRuleSides {
					continue
				}
				for j, c := range row.Cells {
					if line := string(c.Shape.Line); line == "" || line == `"none"` {
						t.Errorf("row %d panel %d has no left and right rule or outline", i, j)
					}
				}
			}
			if panelRows == 0 {
				t.Fatal("no panel row found under the chevrons")
			}
		})
	}
}
