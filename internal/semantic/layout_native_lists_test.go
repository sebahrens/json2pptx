package semantic

import (
	"fmt"
	"strings"
	"testing"
)

// Native next steps are spaced the same way (l5o31). A plain next-steps page
// stays drawn in a deck's own catalogue, so the list is bound the way an author
// binds it: by naming the layout, whose catalogue takes every kind its boxes hold.
func TestNamedNextStepsListIsSpacedToFillATallPlaceholder(t *testing.T) {
	a := contentFixture()
	actions := []any{"Freeze the vendor scope before the first dress rehearsal starts", "Clear the data backlog the migration team inherited this quarter", "Run the full dress rehearsal with the regional operations leads", "Brief the regulator on the cutover plan and the rollback criteria", "Go live on the weekend with the support desk fully staffed"}
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Five actions", "actions": actions, "layout": "Text on white"})
	if BindKindLayoutsOn(result, input, ImplicitKindCatalog(a), a) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[1]
	// The list plan fills the tall frame by raising the type or spacing the
	// paragraphs, within 1.2x the 24pt type either way.
	if c.FontSize == nil && c.ParagraphSpace == nil {
		t.Fatalf("a short list in a tall body was left as it came: %+v", c)
	}
	if c.ParagraphSpace != nil && (*c.ParagraphSpace < 8 || *c.ParagraphSpace > 1.2*24) {
		t.Fatalf("paragraph_space = %v, want 8pt to 1.2x the 24pt type", *c.ParagraphSpace)
	}
}

// An executive summary stays drawn on a template with no hint for it: the
// exec-summary pattern sets numbered statements with their support and the
// bottom line, where the template's plain text layout would set one bullet list
// (go-slide-creator-8n3ai). Only an explicit layout binds it.
func TestImplicitExecutiveSummaryStaysDrawn(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	var points []any
	for i := 1; i <= 4; i++ {
		points = append(points, map[string]any{
			"lead":    fmt.Sprintf("Point %d moves the programme forward", i),
			"support": "The pilot cut cycle time in wave one and wave two confirmed it.",
		})
	}
	input, result := compileOne(t, KindExecutiveSummary, map[string]any{"title": "The pilot works", "points": points})
	if n := BindKindLayouts(result, input, cat); n != 0 {
		t.Fatalf("an executive summary moved onto a plain layout: %d, layout %q", n, input.Slides[0].LayoutID)
	}
	if input.Slides[0].Pattern == nil || input.Slides[0].Pattern.Name != "exec-summary" {
		t.Fatalf("slide = %+v, want the exec-summary pattern", input.Slides[0])
	}
}

// Plain next steps on the template's own list are numbered, as the drawn rows
// are: the steps are an order (go-slide-creator-ymvem).
func TestImplicitNextStepsListIsNumbered(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Seven actions", "actions": denseActions(7)})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Fatalf("not bound: %+v", routeFinding(result))
	}
	c := input.Slides[0].Content[1]
	if c.BulletsValue == nil || len(*c.BulletsValue) != 7 || !strings.HasPrefix((*c.BulletsValue)[0], "1. ") || !strings.HasPrefix((*c.BulletsValue)[6], "7. ") {
		t.Fatalf("body bullets = %+v, want a 1.-7. numbered list", c.BulletsValue)
	}
}

// Plain next steps the drawn rows hold stay drawn: a native list of one-line
// steps leaves a third of the page empty where the rows number them large and
// span it. A list the rows cannot hold (a seventh step) is the body's
// (go-slide-creator-ymvem).
func TestPlainNextStepsTheDrawnRowsHoldStayDrawn(t *testing.T) {
	cat := ImplicitKindCatalog(contentFixture())
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Five actions", "actions": denseActions(5)})
	if BindKindLayouts(result, input, cat) != 0 || input.Slides[0].Pattern == nil || input.Slides[0].Pattern.Name != "next-steps" {
		t.Errorf("five plain actions bound a layout (%q) instead of the drawn rows", input.Slides[0].LayoutID)
	}
	input, result = compileOne(t, KindNextSteps, map[string]any{"title": "Seven actions", "actions": denseActions(7)})
	if BindKindLayouts(result, input, cat) != 1 {
		t.Errorf("seven actions, past the rows, did not bind the list: %+v", routeFinding(result))
	}
}
