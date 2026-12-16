package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/types"
)

// plainListSlide compiles a plain_list that names a layout; its slide is a
// plain page of text on the canonical content layout (go-slide-creator-5fap4).
func plainListSlide(t *testing.T, layoutName string) (*CompileResult, *deckinput.PresentationInput) {
	t.Helper()
	input, result := compileOne(t, KindPlainList, map[string]any{
		"title": "Five documents back the case",
		"items": []any{
			map[string]any{"lead": "Policy", "support": "The rule"},
			map[string]any{"lead": "Standard", "support": "The measure"},
			map[string]any{"lead": "Guide", "support": "The how"},
			map[string]any{"lead": "Template", "support": "The form"},
			map[string]any{"lead": "Checklist", "support": "The steps"},
			map[string]any{"lead": "Register", "support": "The log of every exception granted, with the owner who approved it, the date it lapses and the control that replaces it, kept for the audit trail."},
		},
		"layout": layoutName,
	})
	return result, input
}

// A plain page of text that names a layout with a title and a content zone
// sits on it, like a drawn slide (go-slide-creator-5fap4, struggles #1).
func TestNamedLayoutTakesAPlainPageOfText(t *testing.T) {
	a := drawnFixture()
	result, in := plainListSlide(t, "Wide Content")
	if !textPageSlide(&in.Slides[0]) {
		t.Fatalf("plain_list did not compile to a plain page of text: %+v", in.Slides[0])
	}
	if BindNamedLayouts(result, in, a) != 1 || in.Slides[0].LayoutID != "slideLayout2" {
		t.Fatalf("plain_list not on the requested layout: %q; %+v", in.Slides[0].LayoutID, result.Diagnostics)
	}
}

// A layout the slide cannot sit on is refused, and the advisory validation
// raised without the template is rewritten to say why and to name the template
// layouts that can host the slide.
func TestRefusedLayoutNamesTheLayoutsThatCanHostTheSlide(t *testing.T) {
	a := drawnFixture()
	result, in := plainListSlide(t, "Picture and text")
	result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: result.IR.slidePath(0) + ".layout",
		Severity: diagnostics.SeverityWarning, Message: "validation advisory",
	})
	if BindNamedLayouts(result, in, a) != 0 {
		t.Fatalf("a picture layout took the text page")
	}
	DropAcceptedLayoutAdvisories(result, in, a)
	var got *diagnostics.Diagnostic
	for i := range result.Diagnostics {
		if result.Diagnostics[i].Code == string(diagnostics.CodeSemanticPatternNotAvailable) {
			got = &result.Diagnostics[i]
		}
	}
	if got == nil {
		t.Fatalf("advisory dropped for a layout that was refused: %+v", result.Diagnostics)
	}
	for _, want := range []string{`"Picture and text"`, "holds a picture placeholder", `"Wide Content"`} {
		if !strings.Contains(got.Message, want) {
			t.Errorf("advisory %q does not mention %s", got.Message, want)
		}
	}
	if strings.Contains(got.Message, `can sit on: "Picture and text"`) {
		t.Errorf("advisory offers the refused layout: %s", got.Message)
	}
	allowed, _ := got.Fix.Params["allowed"].([]string)
	if got.Fix == nil || len(allowed) == 0 {
		t.Fatalf("no allowed layouts in the fix: %+v", got.Fix)
	}
}

// An accepted layout drops the advisory entirely.
func TestAcceptedLayoutDropsTheAdvisory(t *testing.T) {
	a := drawnFixture()
	result, in := plainListSlide(t, "Wide Content")
	result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticPatternNotAvailable), Path: result.IR.slidePath(0) + ".layout",
		Severity: diagnostics.SeverityWarning, Message: "validation advisory",
	})
	BindNamedLayouts(result, in, a)
	DropAcceptedLayoutAdvisories(result, in, a)
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticPatternNotAvailable) {
			t.Errorf("advisory kept for a layout the slide sits on: %s", d.Message)
		}
	}
}

// A name that two masters share resolves to the layout of the deck's own
// layout family, not to nothing (the router used to ignore such a name).
func TestRepeatedLayoutNameResolvesToTheDeckFamily(t *testing.T) {
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Bounds: drawnBox(450000, 300000, 8200000, 900000)}
	body := drawnBody("body", 1, drawnBox(450000, 1300000, 8200000, 3300000))
	mk := func(id, master string, plain bool) types.LayoutMetadata {
		lm := types.LayoutMetadata{ID: id, Name: "Custom Slide", MasterPath: master, Placeholders: []types.PlaceholderInfo{title, body},
			BackgroundHex: "#FFFFFF", Tags: []string{"content"}}
		lm.BackgroundUnknown = !plain
		return lm
	}
	a := &types.TemplateAnalysis{SlideWidth: drawnSlideW, SlideHeight: drawnSlideH, Layouts: []types.LayoutMetadata{
		mk("slideLayout2", "", false),                                  // first master: a picture ground
		mk("slideLayout12", "ppt/slideMasters/slideMaster2.xml", true), // second master: plain
	}}
	result, in := plainListSlide(t, "Custom Slide")
	if BindNamedLayouts(result, in, a) != 1 || in.Slides[0].LayoutID != "slideLayout12" {
		t.Fatalf("slide on %q, want the plain family's layout; %+v", in.Slides[0].LayoutID, result.Diagnostics)
	}
}

// go-slide-creator-5fap4: the breadth finding says which layout each slide is
// on now (validate and render agree with the .pptx) and carries a ready
// meta.layout_map for the layouts no kind reaches.
func TestBreadthFindingNamesTheCurrentLayoutAndCarriesTheLayoutMap(t *testing.T) {
	a := implicitFixture()
	pic := func(id string, idx int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Index: idx, Type: types.PlaceholderImage}
	}
	a.Layouts = append(a.Layouts,
		implicitLayout1("slideLayout10", "Title Only"),
		implicitLayout1("slideLayout11", "Trio Images", pic("picture_1", 1), pic("picture_2", 2), pic("picture_3", 3)),
	)
	input, result := breadthDeck(t, 8)
	for i := range input.Slides {
		input.Slides[i].LayoutID = "slideLayout2"
	}
	NoteNarrowLayoutBreadth(result, input, a)
	got := breadthFindings(result)
	if len(got) != 1 {
		t.Fatalf("want one breadth finding, got %+v", result.Diagnostics)
	}
	d := got[0]
	if !strings.Contains(d.Message, `now on "One Content"`) {
		t.Errorf("message does not name the layout the slide is on: %s", d.Message)
	}
	slides, _ := d.Details["slides"].([]any)
	first, _ := slides[0].(map[string]any)
	if first["current_layout"] != "One Content" {
		t.Errorf("details.slides[0].current_layout = %v", first["current_layout"])
	}
	if d.Fix == nil || d.Fix.Kind != "add_layout_map" || d.Fix.Params["path"] != "/meta/layout_map" {
		t.Fatalf("no paste-ready layout_map fix: %+v (unreached %v)", d.Fix, UnreachedLayouts(a))
	}
	entries, _ := d.Fix.Params["value"].([]LayoutMapEntry)
	if len(entries) == 0 || entries[0].Layout == "" || entries[0].Kind == "" {
		t.Errorf("fix value = %+v", d.Fix.Params["value"])
	}
	if !strings.Contains(d.Message, "ready meta.layout_map") {
		t.Errorf("message does not point at the snippet: %s", d.Message)
	}
}
