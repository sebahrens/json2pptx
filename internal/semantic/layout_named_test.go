package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Implicit layouts stay on the template's primary master
// (go-slide-creator-ff73t): a table layout on a second master would flip the
// deck's background mid-way.
func TestImplicitCatalogStaysOnThePrimaryMaster(t *testing.T) {
	a := implicitFixture()
	other := implicitLayout1("slideLayout9", "Table (other master)", types.PlaceholderInfo{ID: "table_3", Index: 3, Type: types.PlaceholderTable})
	other.MasterPath = "ppt/slideMasters/slideMaster2.xml"
	a.Layouts = append(a.Layouts, other)
	for i := range a.Layouts[:len(a.Layouts)-1] {
		a.Layouts[i].MasterPath = "ppt/slideMasters/slideMaster1.xml"
	}
	cat := ImplicitKindCatalog(a)
	for _, l := range cat["table"] {
		if l.LayoutID == "slideLayout9" {
			t.Errorf("table bound to a layout on the second master: %+v", cat["table"])
		}
	}
	if len(cat["table"]) != 1 {
		t.Errorf("table layouts = %+v, want the primary master's one", cat["table"])
	}
}

// A slide can name one of the template's title-only layouts and the pattern is
// drawn on it (go-slide-creator-l8gyj); a layout with content placeholders is
// refused with a warning.
func TestBindNamedLayoutsDrawsOnATitleOnlyLayout(t *testing.T) {
	a := implicitFixture()
	a.Layouts = append(a.Layouts, implicitLayout1("slideLayout10", "Title Only Brand"))
	body := map[string]any{
		"title":  "Six stages",
		"steps":  []any{map[string]any{"label": "Request"}, map[string]any{"label": "Approve"}, map[string]any{"label": "Hire"}},
		"layout": "Title Only Brand",
	}
	input, result := compileOne(t, KindProcess, body)
	if input.Slides[0].Pattern == nil && input.Slides[0].ShapeGrid == nil && input.Slides[0].Compose == nil {
		t.Skip("process slide is not pattern-backed")
	}
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout10" {
		t.Fatalf("layout = %q, diagnostics %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}

	body["layout"] = "Two Content"
	input, result = compileOne(t, KindProcess, body)
	// go-slide-creator-i2z5m: a named layout whose zone is only small takes the
	// slide, with a warning that carries the measured zone.
	if BindNamedLayouts(result, input, a) != 1 || input.Slides[0].LayoutID != "slideLayout3" {
		t.Fatalf("a named layout with a small zone was refused: %q %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
	r := routeFinding(result)
	if r == nil || r.Severity != diagnostics.SeverityWarning || !strings.Contains(r.Message, "in x ") || !strings.Contains(r.Message, "% x ") {
		t.Errorf("want a warning naming the measured zone, got %+v", r)
	}
}

// The validate-time advisory that a layout is not one of the kind's
// compositions goes away once the binder took the template layout the slide
// named, and stays when the slide did not land on it (go-slide-creator-0asdh).
func TestAcceptedNamedLayoutDropsTheCompositionAdvisory(t *testing.T) {
	a := implicitFixture()
	a.Layouts = append(a.Layouts, implicitLayout1("slideLayout10", "Title Only Brand"))
	body := map[string]any{
		"title":  "Six stages",
		"steps":  []any{map[string]any{"label": "Request"}, map[string]any{"label": "Approve"}, map[string]any{"label": "Hire"}},
		"layout": "Title Only Brand",
	}
	input, result := compileOne(t, KindProcess, body)
	if input.Slides[0].Pattern == nil && input.Slides[0].ShapeGrid == nil && input.Slides[0].Compose == nil {
		t.Skip("process slide is not pattern-backed")
	}
	advisory := diagnostics.Diagnostic{Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: "slides[0].layout", Severity: diagnostics.SeverityWarning}
	result.Diagnostics = append(result.Diagnostics, advisory)
	found := func() bool {
		for _, d := range result.Diagnostics {
			if d.Code == advisory.Code {
				return true
			}
		}
		return false
	}
	DropAcceptedLayoutAdvisories(result, input, a)
	if !found() {
		t.Fatal("advisory dropped although the slide is not on the named layout")
	}
	BindNamedLayouts(result, input, a)
	DropAcceptedLayoutAdvisories(result, input, a)
	if found() {
		t.Errorf("advisory kept although the slide sits on the layout it named: %+v", result.Diagnostics)
	}
}
