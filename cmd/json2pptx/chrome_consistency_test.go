package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The exhibit slides of one deck share one layout, so their titles keep one
// position and one chrome (go-slide-creator-32fzf).
func TestExhibitSlidesShareOneLayout(t *testing.T) {
	spec, diags := semantic.ParseYAML([]byte(`
meta:
  title: Review
  template: harbor-artwork
slides:
  - kind: plain_list
    title: Three things changed this quarter
    items: [Orders rose, Costs held, Churn fell]
  - kind: table
    title: Orders grew in every region
    headers: [Region, Orders]
    rows: [[North, "120"], [South, "135"]]
  - kind: kpi_snapshot
    title: Service levels held through the peak
    kpis:
      - {value: "99.9%", label: Uptime}
      - {value: "4h", label: Response}
      - {value: "62", label: NPS}
  - kind: executive_summary
    title: The plan is on track
    points: [Orders are ahead of plan, Costs are on plan, Hiring is one month late]
`))
	if len(diags) > 0 {
		t.Fatalf("parse: %v", diags)
	}
	for _, template := range []string{"harbor-artwork", "atlas-multimaster", "warm-coral"} {
		spec.Meta.Template = template
		input, result, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessWarn})
		if err != nil {
			t.Fatalf("%s: compile: %v", template, err)
		}
		analysis, err := analyzeTemplateLayouts("../../templates/" + template + ".pptx")
		if err != nil {
			t.Fatalf("%s: analyze: %v", template, err)
		}
		bindSemanticAnalyzedLayouts(input, result, analysis, "../../templates/"+template+".pptx")
		title := func(id string) types.BoundingBox {
			for i := range analysis.Layouts {
				if lm := &analysis.Layouts[i]; lm.ID == id {
					for _, ph := range lm.Placeholders {
						if ph.Type == types.PlaceholderTitle {
							return ph.Bounds
						}
					}
				}
			}
			return types.BoundingBox{}
		}
		drawn := ""
		for i, sl := range input.Slides {
			t.Logf("%s slide %d: %s drawn=%v title=%+v", template, i+1, sl.LayoutID, sl.Pattern != nil || sl.ShapeGrid != nil, title(sl.LayoutID))
			if sl.Pattern == nil && sl.ShapeGrid == nil {
				continue
			}
			if drawn == "" {
				drawn = sl.LayoutID
			} else if sl.LayoutID != drawn {
				t.Errorf("%s: drawn slide %d is on %q, the first on %q", template, i+1, sl.LayoutID, drawn)
			}
		}
	}
}
