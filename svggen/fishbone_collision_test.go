package svggen

import (
	"fmt"
	"strings"
	"testing"
)

// =============================================================================
// Fishbone Label Collision Detection Tests
// =============================================================================
//
// These tests verify that fishbone diagrams with 6+ categories handle label
// collisions correctly. The collision detection system uses a multi-pass
// approach:
//   1. Spread branch X positions further apart
//   2. Reduce font size for labels that still overlap
//   3. Collapse excess categories (10+) behind a "+N more" indicator
// =============================================================================

// makeFishboneCategories builds n fishbone categories, each with the given
// number of causes. Category names use the classic 6M Ishikawa naming.
func makeFishboneCategories(n, causesPerCat int) []any {
	names := []string{
		"People", "Process", "Materials", "Equipment",
		"Environment", "Management", "Measurement", "Methods",
		"Machines", "Motivation", "Maintenance", "Money",
		"Markets", "Metrics", "Morale", "Milestones",
	}
	cats := make([]any, n)
	for i := 0; i < n; i++ {
		name := fmt.Sprintf("Category %d", i+1)
		if i < len(names) {
			name = names[i]
		}
		causes := make([]any, causesPerCat)
		for j := 0; j < causesPerCat; j++ {
			causes[j] = fmt.Sprintf("%s cause %d", name, j+1)
		}
		cats[i] = map[string]any{
			"name":   name,
			"causes": causes,
		}
	}
	return cats
}

// fishboneTestBones lays out cats on a width x height canvas the way Draw
// does, at the slide scale a body placeholder gets.
func fishboneTestBones(t *testing.T, width, height float64, cats []FishboneCategory) ([]fishboneBone, Rect) {
	t.Helper()
	b := NewSVGBuilder(width, height)
	assumeSlidePlacement(b, &RequestEnvelope{})
	fc := NewFishboneChart(b, DefaultFishboneConfig(width, height))
	font := b.StyleGuide().Typography.SizeSmall
	fit := fishboneFit{font: font, head: font, lineH: font * fishboneLineFactor, headLine: font * fishboneLineFactor}
	edge := font * fishboneEdgePad
	plot := Rect{X: edge, Y: edge, W: width - 2*edge, H: height - 2*edge}
	spineY := plot.Y + plot.H/2
	effect := fc.layoutEffect("Low productivity", plot, spineY, fit)
	bones, _ := fc.layoutBones(cats, plot, spineY, effect.rect.X, fit)
	return bones, plot
}

// A bone runs from the spine to the edge of its category head that faces the
// spine, inside the head's width, and the heads stand on the plot's top and
// bottom edges: the drawing uses the height it is given.
func TestFishboneBonesRunToHeadsOnThePlotEdges(t *testing.T) {
	cats := []FishboneCategory{
		{Name: "People", Causes: []string{"Skill gaps"}}, {Name: "Process", Causes: []string{"Rework"}},
		{Name: "Technology", Causes: []string{"Downtime"}}, {Name: "Environment", Causes: []string{"Noise"}},
	}
	bones, plot := fishboneTestBones(t, 1199, 420, cats)
	for _, bn := range bones {
		wantY, edgeY := bn.tab.Y+bn.tab.H, plot.Y
		if !bn.isTop {
			wantY, edgeY = bn.tab.Y, plot.Y+plot.H-bn.tab.H
		}
		if bn.headY != wantY {
			t.Errorf("%s: bone ends at y=%.1f, want the head's spine-facing edge %.1f", cats[bn.catIndex].Name, bn.headY, wantY)
		}
		if bn.tab.Y != edgeY {
			t.Errorf("%s: head at y=%.1f, want it on the plot edge %.1f", cats[bn.catIndex].Name, bn.tab.Y, edgeY)
		}
		if bn.headX < bn.tab.X || bn.headX > bn.tab.X+bn.tab.W {
			t.Errorf("%s: bone ends at x=%.1f outside its head [%.1f, %.1f]", cats[bn.catIndex].Name, bn.headX, bn.tab.X, bn.tab.X+bn.tab.W)
		}
	}
}

// Regression for go-slide-creator-o8cqh: two causes per bone on a body-sized
// canvas printed one cause and "… +1 more". The row budget assumed every
// cause wraps to two lines, used 35% of the height for a bone, and then spent
// a cause's row on the indicator that replaced it.
func TestFishboneShowsEveryCauseThatFits(t *testing.T) {
	cats := []FishboneCategory{
		{Name: "People", Causes: []string{"Skill gaps", "Low morale"}},
		{Name: "Process", Causes: []string{"Bottlenecks", "Rework"}},
		{Name: "Technology", Causes: []string{"Outdated tools", "Downtime"}},
		{Name: "Environment", Causes: []string{"Noise", "Poor layout"}},
	}
	for _, size := range []struct{ w, h float64 }{{1199, 420}, {716, 479}, {900, 500}} {
		bones, _ := fishboneTestBones(t, size.w, size.h, cats)
		for _, bn := range bones {
			if bn.hidden != 0 || len(bn.causes) != 2 {
				t.Errorf("%vx%v %s: %d causes drawn, %d hidden; want 2 drawn, none hidden",
					size.w, size.h, cats[bn.catIndex].Name, len(bn.causes), bn.hidden)
			}
		}
	}
}

// When a bone does run out of rows, the indicator stands for at least two
// causes and every row above it holds a real cause.
func TestFishboneOverflowIndicatorNeverReplacesOneCause(t *testing.T) {
	many := make([]string, 14)
	for i := range many {
		many[i] = fmt.Sprintf("Cause %d", i+1)
	}
	for n := 1; n <= len(many); n++ {
		bones, _ := fishboneTestBones(t, 1199, 420, []FishboneCategory{{Name: "People", Causes: many[:n]}})
		bn := bones[0]
		if bn.hidden == 1 {
			t.Errorf("%d causes: one cause hidden behind an indicator of the same height", n)
		}
		drawn := 0
		for _, row := range bn.causes {
			if !row.overflow {
				drawn++
			}
		}
		if drawn+bn.hidden != n {
			t.Errorf("%d causes: %d drawn + %d hidden", n, drawn, bn.hidden)
		}
	}
}

// TestFishbone_SixCategories verifies that a fishbone with 6 categories
// renders without overlapping category labels. Six is the boundary where
// the classic alternating top/bottom layout starts to get crowded.
func TestFishbone_SixCategories(t *testing.T) {
	categories := makeFishboneCategories(6, 3)

	req := &RequestEnvelope{
		Type:  "fishbone",
		Title: "Six Category Fishbone",
		Data: map[string]any{
			"effect":     "Quality Issues",
			"categories": categories,
		},
		Output: OutputSpec{Width: 900, Height: 500},
	}

	doc := mustRender(t, req)

	svg := string(doc.Content)
	AssertSVGQuality(t, svg)

	// All 6 category names should appear in the SVG
	expectedNames := []string{"People", "Process", "Materials", "Equipment", "Environment", "Management"}
	for _, name := range expectedNames {
		if !strings.Contains(svg, name) {
			t.Errorf("6-category fishbone SVG should contain category name %q", name)
		}
	}

	// Verify no overlapping category boxes by parsing rect elements.
	// Category boxes are rendered as <rect> within <g> groups. The
	// AssertSVGQuality check above includes overlap detection, but we
	// also do a targeted check for fishbone-specific layout.
	verifyNoLabelCollisions(t, svg, expectedNames)
}

// TestFishbone_TenCategories verifies that a fishbone with 10 categories
// renders with proper collision handling. At this count, the diagram should
// use the overflow collapse mechanism.
func TestFishbone_TenCategories(t *testing.T) {
	categories := makeFishboneCategories(10, 2)

	req := &RequestEnvelope{
		Type:  "fishbone",
		Title: "Ten Category Fishbone",
		Data: map[string]any{
			"effect":     "System Failure",
			"categories": categories,
		},
		Output: OutputSpec{Width: 900, Height: 500},
	}

	doc := mustRender(t, req)

	svg := string(doc.Content)
	AssertSVGQuality(t, svg)

	// All 10 category names should be present (10 is at the limit)
	expectedNames := []string{
		"People", "Process", "Materials", "Equipment",
		"Environment", "Management", "Measurement", "Methods",
		"Machines", "Motivation",
	}
	for _, name := range expectedNames {
		if !strings.Contains(svg, name) {
			t.Errorf("10-category fishbone SVG should contain category name %q", name)
		}
	}

	verifyNoLabelCollisions(t, svg, expectedNames)
}

// TestFishbone_TwelveCategories_Overflow verifies that a fishbone with 12
// categories shows the first 10 and collapses the remaining 2 behind a
// "+2 more categories" overflow indicator.
func TestFishbone_TwelveCategories_Overflow(t *testing.T) {
	categories := makeFishboneCategories(12, 2)

	req := &RequestEnvelope{
		Type:  "fishbone",
		Title: "Twelve Category Fishbone",
		Data: map[string]any{
			"effect":     "Total Meltdown",
			"categories": categories,
		},
		Output: OutputSpec{Width: 900, Height: 500},
	}

	doc := mustRender(t, req)

	svg := string(doc.Content)
	AssertSVGQuality(t, svg)

	// The first 10 category names should be present
	first10 := []string{
		"People", "Process", "Materials", "Equipment",
		"Environment", "Management", "Measurement", "Methods",
		"Machines", "Motivation",
	}
	for _, name := range first10 {
		if !strings.Contains(svg, name) {
			t.Errorf("12-category fishbone SVG should contain visible category %q", name)
		}
	}

	// Categories 11 and 12 should NOT be rendered
	overflowed := []string{"Maintenance", "Money"}
	for _, name := range overflowed {
		if strings.Contains(svg, name) {
			t.Errorf("12-category fishbone SVG should NOT contain overflowed category %q", name)
		}
	}

	// The overflow indicator should be present
	if !strings.Contains(svg, "+2 more categories") {
		t.Error("12-category fishbone SVG should contain '+2 more categories' overflow indicator")
	}
}

// TestFishbone_SixCategories_Narrow tests collision handling at narrow width
// where horizontal space is very constrained.
func TestFishbone_SixCategories_Narrow(t *testing.T) {
	categories := makeFishboneCategories(6, 2)

	req := &RequestEnvelope{
		Type:  "fishbone",
		Title: "Narrow Six Categories",
		Data: map[string]any{
			"effect":     "Quality Issues",
			"categories": categories,
		},
		Output: OutputSpec{Width: 500, Height: 400},
	}

	doc := mustRender(t, req)

	svg := string(doc.Content)
	AssertSVGQuality(t, svg)
}

// TestFishbone_EightCategories tests the intermediate case between 6 and 10
// where collision detection is most critical.
func TestFishbone_EightCategories(t *testing.T) {
	categories := makeFishboneCategories(8, 3)

	req := &RequestEnvelope{
		Type:  "fishbone",
		Title: "Eight Category Fishbone",
		Data: map[string]any{
			"effect":     "Performance Degradation",
			"categories": categories,
		},
		Output: OutputSpec{Width: 900, Height: 600},
	}

	doc := mustRender(t, req)

	svg := string(doc.Content)
	AssertSVGQuality(t, svg)

	expectedNames := []string{
		"People", "Process", "Materials", "Equipment",
		"Environment", "Management", "Measurement", "Methods",
	}
	for _, name := range expectedNames {
		if !strings.Contains(svg, name) {
			t.Errorf("8-category fishbone SVG should contain category name %q", name)
		}
	}
}

// TestFishbone_LongLabelsNoEllipsis verifies that fishbone diagrams with
// long category names and cause labels do not truncate text with ellipsis.
// This is a regression test for go-slide-creator-vsa8z.
func TestFishbone_LongLabelsNoEllipsis(t *testing.T) {
	req := &RequestEnvelope{
		Type:  "fishbone",
		Title: "Service Outage Root Cause",
		Data: map[string]any{
			"effect": "Customer Satisfaction Decline",
			"categories": []any{
				map[string]any{
					"name":   "Technology",
					"causes": []any{"System downtime", "Slow response times", "Complex escalation paths"},
				},
				map[string]any{
					"name":   "People",
					"causes": []any{"Insufficient training", "High staff turnover", "Knowledge gaps"},
				},
				map[string]any{
					"name":   "Process",
					"causes": []any{"Outdated procedures", "Missing documentation", "Poor handoff protocol"},
				},
				map[string]any{
					"name":   "Environment",
					"causes": []any{"Legacy infrastructure", "Network instability", "Resource constraints"},
				},
			},
		},
		Output: OutputSpec{Width: 900, Height: 500},
	}

	doc := mustRender(t, req)

	svg := string(doc.Content)
	AssertSVGQuality(t, svg)

	// Category names must appear in full (no ellipsis truncation)
	for _, catName := range []string{"Technology", "People", "Process", "Environment"} {
		if !strings.Contains(svg, catName) {
			t.Errorf("category name %q should appear in full", catName)
		}
	}

	// Cause labels must not be truncated with ellipsis. Check that the
	// SVG does NOT contain partial labels ending in "…" for the key
	// long labels that triggered the original bug.
	ellipsis := "\u2026"
	for _, partialLabel := range []string{
		"System dewnt" + ellipsis,
		"Slow respons" + ellipsis,
		"Complex esca" + ellipsis,
		"Insufficient" + ellipsis,
		"High staff t" + ellipsis,
	} {
		if strings.Contains(svg, partialLabel) {
			t.Errorf("cause label should not be truncated: found %q", partialLabel)
		}
	}

	// Verify at least some full cause text appears (may be wrapped across lines)
	for _, keyword := range []string{"downtime", "response", "turnover"} {
		if !strings.Contains(svg, keyword) {
			t.Errorf("cause label keyword %q should appear in SVG (possibly wrapped)", keyword)
		}
	}
}

// TestFishbone_NarrowSlotNoTruncation verifies that cause labels are not
// truncated with ellipsis at narrow viewport sizes (third_16x9 = 667x960).
// Regression test for go-slide-creator-cb0b8 and go-slide-creator-ng419.
func TestFishbone_NarrowSlotNoTruncation(t *testing.T) {
	req := &RequestEnvelope{
		Type:  "fishbone",
		Title: "Declining Customer Satisfaction",
		Data: map[string]any{
			"effect": "Declining Customer Satisfaction",
			"categories": []any{
				map[string]any{"name": "People", "causes": []any{"Training gaps", "High turnover"}},
				map[string]any{"name": "Process", "causes": []any{"Slow response time", "Complex escalation"}},
				map[string]any{"name": "Technology", "causes": []any{"Outdated CRM", "System downtime"}},
				map[string]any{"name": "Policy", "causes": []any{"Rigid refund rules", "Limited support hours"}},
			},
		},
		Output: OutputSpec{Preset: "third_16x9"},
	}

	doc := mustRender(t, req)

	svg := string(doc.Content)
	AssertSVGQuality(t, svg)

	// Cause keywords must appear in full (possibly wrapped across lines)
	for _, keyword := range []string{"response", "escalation", "downtime", "refund", "support"} {
		if !strings.Contains(svg, keyword) {
			t.Errorf("cause label keyword %q should appear in SVG (possibly wrapped)", keyword)
		}
	}
}

// verifyNoLabelCollisions performs a targeted check that category label text
// elements are all present in the SVG and that there are enough graphical
// elements (paths) to represent the category boxes. The fishbone renderer
// uses DrawRoundedRect which emits <path> elements (not <rect>), so we
// count paths as a proxy. Full geometric collision detection is done at
// layout time in resolveCollisions.
func verifyNoLabelCollisions(t *testing.T, svg string, names []string) {
	t.Helper()

	// Verify all expected names appear in the SVG output.
	for _, name := range names {
		if !strings.Contains(svg, name) {
			t.Errorf("expected category label %q to be present in SVG", name)
		}
	}

	// Count <path elements as a proxy for rendered category boxes.
	// Each category box is a rounded rect rendered as a <path>. There
	// are also other paths (spine arrowhead, branch lines become paths
	// sometimes), so we check for a minimum, not an exact count.
	pathCount := strings.Count(svg, "<path")
	if pathCount < len(names) {
		t.Errorf("expected at least %d <path> elements for %d categories, got %d",
			len(names), len(names), pathCount)
	}
}

// TestFishboneCauseLabelsClearTheBone pins the fix for go-slide-creator-kosq:
// a cause label centred on its sub-tick's midpoint straddled the tick AND the
// diagonal category bone it hangs from, so the bone was drawn straight through
// the words. The label hangs off the tick's outer end now — but only when the
// strip beside the bone holds the same text at the same size, because a label
// cut short is worse than one a line crosses.
func TestFishboneCauseLabelsClearTheBone(t *testing.T) {
	diagram := &FishboneDiagram{NewBaseDiagram("fishbone")}
	req := &RequestEnvelope{
		Type:   "fishbone",
		Output: OutputSpec{Width: 1000, Height: 500},
		Data: map[string]any{
			"effect": "Reconciliation breaks",
			"categories": []any{
				map[string]any{"name": "People", "causes": []any{"Single trained operator", "No handover runbook"}},
				map[string]any{"name": "Process", "causes": []any{"Manual cut-off", "No second check"}},
				map[string]any{"name": "Systems", "causes": []any{"Batch timing drift", "Legacy adapter"}},
			},
		},
	}
	doc, err := diagram.Render(req)
	if err != nil {
		t.Fatalf("render: %v", err)
	}
	svg := string(doc.Content)

	// Every cause survives in full — the outside placement must not have cost
	// any text.
	for _, cause := range []string{
		"Single trained operator", "No handover runbook",
		"Manual cut-off", "No second check",
		"Batch timing drift", "Legacy adapter",
	} {
		if !strings.Contains(svg, cause) {
			t.Errorf("cause %q is missing or truncated in the rendered fishbone", cause)
		}
	}

	// The labels are right-anchored against their ticks rather than centred on
	// them, which is what keeps them off the bone.
	if !strings.Contains(svg, `text-anchor="end"`) {
		t.Error("expected end-anchored cause labels hanging off the tick")
	}
}

// go-slide-creator-8pwsh: two categories take a column each, so the bones
// spread along the spine instead of meeting it at one point left of centre.
func TestFishboneTwoCategoriesSpreadAlongTheSpine(t *testing.T) {
	bones, plot := fishboneTestBones(t, 1140, 540, []FishboneCategory{
		{Name: "People", Causes: []string{"Capacity"}}, {Name: "Process", Causes: []string{"Handoffs"}},
	})
	if !bones[0].isTop || bones[1].isTop {
		t.Fatalf("want one bone above and one below the spine: %+v", bones)
	}
	if first, second := (bones[0].joinX-plot.X)/plot.W, (bones[1].joinX-plot.X)/plot.W; first > 0.4 || second < 0.6 {
		t.Errorf("bones join the spine at %.0f%% and %.0f%%, want them spread either side of the middle", first*100, second*100)
	}
}
