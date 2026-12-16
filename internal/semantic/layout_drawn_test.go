package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

const drawnSlideW, drawnSlideH = 9144000, 5143500

func drawnBox(x, y, w, h int64) types.BoundingBox {
	return types.BoundingBox{X: x, Y: y, Width: w, Height: h}
}

func drawnBody(id string, idx int, b types.BoundingBox) types.PlaceholderInfo {
	return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderBody, MaxChars: 900, Bounds: b}
}

// drawnFixture is a template whose layouts have real geometry: a full-width
// body, two half-width columns, a narrow sidebar, a one-line sub-header above
// the main body, and a picture layout.
func drawnFixture() *types.TemplateAnalysis {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: drawnBox(450000, 300000, 8200000, 900000)}
	mk := func(id, name string, phs ...types.PlaceholderInfo) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: name, Placeholders: append([]types.PlaceholderInfo{title}, phs...)}
	}
	full := drawnBox(450000, 1300000, 8200000, 3300000)
	return &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{
		mk("slideLayout2", "Wide Content", drawnBody("body", 1, full)),
		mk("slideLayout3", "Two Columns",
			drawnBody("body", 1, drawnBox(450000, 1300000, 4000000, 3300000)),
			drawnBody("body_2", 2, drawnBox(4650000, 1300000, 4000000, 3300000))),
		mk("slideLayout4", "Sidebar", drawnBody("body", 1, drawnBox(450000, 1300000, 2400000, 3300000))),
		mk("slideLayout5", "Sub-header Content",
			drawnBody("sub", 1, drawnBox(450000, 1300000, 3000000, 350000)),
			drawnBody("body", 2, drawnBox(450000, 1750000, 8200000, 2850000))),
		mk("slideLayout6", "Picture and text",
			types.PlaceholderInfo{ID: "picture_3", Index: 3, Type: types.PlaceholderImage, Bounds: drawnBox(450000, 1300000, 3000000, 3300000)},
			drawnBody("body", 1, drawnBox(3650000, 1300000, 5000000, 3300000))),
		mk("slideLayout7", "Title Only Brand"),
	}}
}

func drawnProcessSlide(t *testing.T, layoutName string) (*CompileResult, *deckinput.PresentationInput) {
	t.Helper()
	input, result := compileOne(t, KindProcess, map[string]any{
		"title":  "Six stages",
		"steps":  []any{map[string]any{"label": "Request"}, map[string]any{"label": "Approve"}, map[string]any{"label": "Hire"}},
		"layout": layoutName,
	})
	if input.Slides[0].Pattern == nil && input.Slides[0].ShapeGrid == nil && input.Slides[0].Compose == nil {
		t.Skip("process slide is not pattern-backed")
	}
	return result, input
}

// go-slide-creator-jrfnd: a drawn slide that names a layout with a title and a
// content zone big enough sits on it, and a layout whose zone is too small, or
// that holds a picture, is refused with a message naming the layouts that fit.
func TestNamedLayoutWithABodyTakesADrawnSlide(t *testing.T) {
	a := drawnFixture()
	for _, name := range []string{"Wide Content", "Sub-header Content", "Title Only Brand"} {
		result, in := drawnProcessSlide(t, name)
		if BindNamedLayouts(result, in, a) != 1 {
			t.Errorf("%q: not taken: %+v", name, result.Diagnostics)
			continue
		}
		for _, d := range result.Diagnostics {
			if d.Code == string(diagnostics.CodeSemanticLayoutRoute) && d.Severity != diagnostics.SeverityInfo {
				t.Errorf("%q: warned although taken: %s", name, d.Message)
			}
		}
	}
	// go-slide-creator-i2z5m: a layout whose zone is merely small takes the
	// slide the author named it for, and says how small it is.
	for _, name := range []string{"Two Columns", "Sidebar"} {
		result, in := drawnProcessSlide(t, name)
		if BindNamedLayouts(result, in, a) != 1 {
			t.Errorf("%q: a small zone refused a named layout: %+v", name, result.Diagnostics)
			continue
		}
		if r := routeFinding(result); r == nil || r.Severity != diagnostics.SeverityWarning || !strings.Contains(r.Message, "in x ") {
			t.Errorf("%q: want a warning with the measured zone, got %+v", name, r)
		}
	}
	for _, name := range []string{"Picture and text"} {
		result, in := drawnProcessSlide(t, name)
		if BindNamedLayouts(result, in, a) != 0 {
			t.Errorf("%q took a drawn slide it cannot hold", name)
			continue
		}
		r := routeFinding(result)
		if r == nil || r.Severity != diagnostics.SeverityWarning {
			t.Errorf("%q: no warning: %+v", name, result.Diagnostics)
			continue
		}
		for _, want := range []string{`"Wide Content"`, "meta.layout_map"} {
			if !strings.Contains(r.Message, want) {
				t.Errorf("%q: refusal %q does not mention %s", name, r.Message, want)
			}
		}
		if strings.Contains(r.Message, `layouts it fits: "`+name+`"`) {
			t.Errorf("%q: refusal names the refused layout as a fit: %s", name, r.Message)
		}
	}
}

// The sub-header above the main body is not the zone: the pattern is drawn in
// the larger body (go-slide-creator-jrfnd).
func TestDrawnZoneIsTheMainBodyNotASubheaderStrip(t *testing.T) {
	a := drawnFixture()
	var sub, two *types.LayoutMetadata
	for i := range a.Layouts {
		switch a.Layouts[i].Name {
		case "Sub-header Content":
			sub = &a.Layouts[i]
		case "Two Columns":
			two = &a.Layouts[i]
		}
	}
	if !drawnZoneFits(sub, drawnSlideW, drawnSlideH) {
		t.Error("a sub-header strip above the main body made the zone too small")
	}
	if drawnZoneFits(two, drawnSlideW, drawnSlideH) {
		t.Error("a half-width column was taken for a content zone")
	}
}

// The layout binder declines a layout whose slots the kind cannot fill and
// says so; when the drawn route then takes the layout that warning must go
// (the agent-run checklist on a one-body layout).
func TestDrawnRouteDropsTheDeclinedLayoutWarning(t *testing.T) {
	a := drawnFixture()
	result, input := drawnProcessSlide(t, "Wide Content")
	declined := func(path string) diagnostics.Diagnostic {
		return diagnostics.Diagnostic{
			Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path, Severity: diagnostics.SeverityWarning,
			Message: `process slide rendered with its pattern: the requested layout "Wide Content" does not fit`,
			Details: map[string]any{"route": "pattern"},
		}
	}
	result.Diagnostics = append(result.Diagnostics, declined(result.IR.slidePath(0)), declined("slides[7]"))
	BindNamedLayouts(result, input, a)
	if input.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("slide on %q, want the requested layout; %+v", input.Slides[0].LayoutID, result.Diagnostics)
	}
	var left []string
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticLayoutRoute) && d.Severity == diagnostics.SeverityWarning {
			left = append(left, d.Path)
		}
	}
	if len(left) != 1 || left[0] != "slides[7]" {
		t.Errorf("warnings left = %v, want only the other slide's", left)
	}
}

// Two layouts of one name on different masters resolve to the primary
// master's (the template repeats "Custom Slide (White)" per master).
func TestNamedLayoutRepeatedAcrossMastersTakesThePrimary(t *testing.T) {
	a := drawnFixture()
	dup := a.Layouts[0]
	dup.ID = "slideLayout9"
	dup.MasterPath = "ppt/slideMasters/slideMaster2.xml"
	for i := range a.Layouts {
		a.Layouts[i].MasterPath = "ppt/slideMasters/slideMaster1.xml"
	}
	a.Layouts = append(a.Layouts, dup)
	if lm := namedLayoutPreferPrimary(a, "Wide Content"); lm == nil || lm.ID != "slideLayout2" {
		t.Fatalf("resolved to %+v, want the primary master's layout", lm)
	}
	// The copy with a solid background beats one on a picture, whichever master
	// it sits on: the name says what page the author means.
	a.Layouts[len(a.Layouts)-1].BackgroundHex = "FFFFFF"
	if lm := namedLayoutPreferPrimary(a, "Wide Content"); lm == nil || lm.ID != "slideLayout9" {
		t.Fatalf("resolved to %+v, want the solid-background layout", lm)
	}
}

// The breadth finding offers a content layout to a drawn slide, and says
// meta.layout_map binds a kind deck-wide (go-slide-creator-jrfnd).
func TestLayoutBreadthOffersContentLayoutsToDrawnSlidesAndNamesLayoutMap(t *testing.T) {
	a := drawnFixture()
	// No title-only layout to offer first: only content layouts are left.
	a.Layouts = a.Layouts[:len(a.Layouts)-1]
	more := make([]types.LayoutMetadata, 0, 4)
	for i := 0; i < 4; i++ {
		lm := a.Layouts[0]
		lm.ID, lm.Name = fmt.Sprintf("slideLayout3%d", i), fmt.Sprintf("Wide Variant %d", i)
		more = append(more, lm)
	}
	a.Layouts = append(a.Layouts, more...)
	onLightGround(a)
	input, result := breadthDeck(t, 8)
	NoteNarrowLayoutBreadth(result, input, a)
	got := breadthFindings(result)
	if len(got) != 1 {
		t.Fatalf("want one breadth finding, got %+v", result.Diagnostics)
	}
	if !strings.Contains(got[0].Message, "meta.layout_map") {
		t.Errorf("message does not name meta.layout_map: %s", got[0].Message)
	}
	for _, name := range namedBreadthLayouts(result) {
		if name == "Two Columns" || name == "Sidebar" || name == "Picture and text" {
			t.Errorf("proposed %q, which a drawn slide cannot sit on", name)
		}
	}
}
