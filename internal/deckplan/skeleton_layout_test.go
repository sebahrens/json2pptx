package deckplan

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TestPlanSkeletonLayoutIDsResolveOnTemplate pins go-slide-creator-y29r8: on a
// template with a title and a content layout but no closing, section or
// blank-title layout, no skeleton may pin a canonical layout_id the template
// cannot resolve (validate_input rejects it as unknown_layout_id).
func TestPlanSkeletonLayoutIDsResolveOnTemplate(t *testing.T) {
	ph := func(id string, typ types.PlaceholderType) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, MaxChars: 200}
	}
	analysis := &types.TemplateAnalysis{Layouts: []types.LayoutMetadata{
		{ID: "slideLayout1", Name: "Cover", Tags: []string{"title-slide"}, CanonicalType: types.CanonicalLayoutTitleSlide,
			Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle), ph("subtitle", types.PlaceholderSubtitle)}},
		{ID: "slideLayout2", Name: "Body", Tags: []string{"content"}, CanonicalType: types.CanonicalLayoutOneContent,
			Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle), ph("body", types.PlaceholderBody)}},
	}}
	resolvable := layout.ResolveAllCanonicalLayouts(analysis.Layouts)
	reg := patterns.Default()
	plan := BuildDeckPlan(reg, Params{
		Brief:       "Quarterly review: revenue grew 12% to 4.2M; churn fell to 3%; next steps.",
		SlideBudget: 6, TemplateName: "sparse",
		TemplateCtx: generator.NewTemplateSupportContext(analysis, reg),
	}, nil)

	sawClosing := false
	for i, s := range plan.Slides {
		if len(s.Skeleton) == 0 {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal(s.Skeleton, &m); err != nil {
			t.Fatalf("slide %d skeleton: %v", i, err)
		}
		id, _ := m["layout_id"].(string)
		if id == "" {
			continue
		}
		if _, ok := resolvable[id]; !ok && id != "slideLayout1" && id != "slideLayout2" {
			t.Errorf("slide %d (%s) skeleton pins layout_id %q the template cannot address", i, s.NarrativeRole, id)
		}
		if s.NarrativeRole == "closing" {
			sawClosing = true
			if s.Layout != id && id != "" {
				t.Errorf("closing Layout %q != skeleton layout_id %q", s.Layout, id)
			}
		}
	}
	if !sawClosing {
		t.Skip("plan carried no closing slide")
	}
}
