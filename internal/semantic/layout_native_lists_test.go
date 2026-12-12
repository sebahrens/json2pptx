package semantic

import (
	"fmt"
	"testing"
)

// A short list in a tall placeholder is spaced to fill it (l5o31): paragraph
// spacing within 1.2x the type size, never on a list that already fills it.
func TestImplicitListIsSpacedToFillATallPlaceholder(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture()) // body 24pt, 880x360pt frame
	short := []any{"Freeze the vendor scope", "Clear the data backlog", "Run the dress rehearsal", "Brief the regulator", "Go live on the weekend"}
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Five actions", "actions": short})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[1]
	if c.ParagraphSpace == nil || *c.ParagraphSpace < 8 || *c.ParagraphSpace > 1.2*24 {
		t.Fatalf("paragraph_space = %v, want a space between 8pt and 1.2x the 24pt type", c.ParagraphSpace)
	}
	input, result = compileOne(t, KindNextSteps, map[string]any{"title": "Five actions", "actions": denseActions(5)})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("dense list not bound: %+v", routeFinding(result))
	}
	if c := input.Slides[0].Content[1]; c.ParagraphSpace != nil {
		t.Fatalf("a list that fills the frame was spaced: %v", *c.ParagraphSpace)
	}
}

// An executive summary whose points carry support lines is one list in the body
// placeholder: the lead in bold, its support under it (x6csu).
func TestImplicitExecutiveSummaryWithSupportBindsAsGroups(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	var points []any
	for i := 1; i <= 4; i++ {
		points = append(points, map[string]any{
			"lead":    fmt.Sprintf("Point %d moves the programme forward", i),
			"support": "The pilot cut cycle time in the first wave and the second wave confirmed the effect across regions.",
		})
	}
	input, result := compileOne(t, KindExecutiveSummary, map[string]any{"title": "The pilot works", "points": points})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[1]
	if c.Type != "bullet_groups" || c.BulletGroupsValue == nil || len(c.BulletGroupsValue.Groups) != 4 || c.BulletGroupsValue.Groups[0].Header == "" || len(c.BulletGroupsValue.Groups[0].Bullets) != 1 {
		t.Fatalf("body content = %+v", c)
	}
}
