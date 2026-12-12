package semantic

import (
	"testing"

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
	if BindNamedLayouts(result, input, a) != 0 || input.Slides[0].LayoutID == "slideLayout3" {
		t.Errorf("a layout with body placeholders took a drawn slide: %q", input.Slides[0].LayoutID)
	}
}
