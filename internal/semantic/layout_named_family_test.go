package semantic

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// otherMasterFixture is contentFixture with a second plain page of text on
// another master (a colour family of the same template).
func otherMasterFixture() *types.TemplateAnalysis {
	a := contentFixture()
	for i := range a.Layouts {
		a.Layouts[i].MasterPath = "ppt/slideMasters/slideMaster1.xml"
	}
	other := a.Layouts[1] // "Text on white"
	other.ID, other.Name, other.MasterPath, other.BackgroundHex = "slideLayout9", "Pink - Text", "ppt/slideMasters/slideMaster2.xml", "#F8E1EE"
	a.Layouts = append(a.Layouts, other)
	return a
}

// A slide that names a layout on another master of the template binds to it
// when the layout's own placeholders hold the kind, though the deck keeps to
// its own master family unless asked (go-slide-creator-0asdh).
func TestNamedLayoutOnAnotherMasterTakesTheKind(t *testing.T) {
	a := otherMasterFixture()
	body := map[string]any{"title": "Seven actions", "actions": denseActions(7), "layout": "Pink - Text"}

	input, result := compileOne(t, KindNextSteps, body)
	// With no analysis to find the layout in, the deck's own page takes it.
	BindKindLayouts(result, input, KindLayoutCatalogFor(a))
	if input.Slides[0].LayoutID == "slideLayout9" {
		t.Fatalf("bound to a layout of another master with no analysis to name it in")
	}

	input, result = compileOne(t, KindNextSteps, body)
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 || input.Slides[0].LayoutID != "slideLayout9" {
		t.Fatalf("layout = %q, route %+v", input.Slides[0].LayoutID, routeFinding(result))
	}

	// Without the request the deck stays on its own family's page.
	delete(body, "layout")
	input, result = compileOne(t, KindNextSteps, body)
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Errorf("unnamed slide layout = %q, want the primary page", input.Slides[0].LayoutID)
	}
}

// A named layout that cannot hold the slide's content is a warning that names
// it, and the slide keeps its pattern.
func TestNamedLayoutOnAnotherMasterThatDoesNotFitWarns(t *testing.T) {
	a := otherMasterFixture()
	input, result := compileOne(t, KindNextSteps, map[string]any{"title": "Twelve actions", "actions": denseActions(12), "layout": "Pink - Text"})
	if BindKindLayoutsOn(result, input, KindLayoutCatalogFor(a), a) != 0 {
		t.Fatalf("twelve actions bound: %q", input.Slides[0].LayoutID)
	}
	if d := routeFinding(result); d == nil || d.Severity != "warning" {
		t.Errorf("route finding = %+v, want a warning naming the requested layout", d)
	}
}

// Every layout of every master lists the kinds it takes, by its own
// placeholders, so the examine_template families and list_slide_kinds agree
// with what a named layout does.
func TestLayoutKindsListsEveryMastersLayouts(t *testing.T) {
	a := otherMasterFixture()
	kinds := LayoutKinds(a)
	if !slices.Contains(kinds["slideLayout9"], "next_steps") || !slices.Contains(kinds["slideLayout3"], "next_steps") {
		t.Errorf("kinds by layout = %v", kinds)
	}
	if got := kinds["slideLayout5"]; len(got) != 0 {
		t.Errorf("the appendix page takes %v", got)
	}
	if menu := TemplateLayoutsFor(a); !slices.Contains(menu.ByKind["next_steps"], "Pink - Text") {
		t.Errorf("template layouts for next_steps = %v, want the other master's page named", menu.ByKind["next_steps"])
	}
}
