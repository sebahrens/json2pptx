package main

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// A layout_page slide names a template layout and fills its boxes by slot name
// (go-slide-creator-jeehr). It renders through the raw layout_id + content path:
// the slide equals the one a raw slide with the same content produces.

func layoutPageSlide(layout string, slots map[string]any) semantic.SlideSpec {
	return semantic.SlideSpec{Kind: semantic.KindLayoutPage, Body: map[string]any{
		"layout": layout, "title": "Depot upgrades on schedule", "slots": slots,
	}}
}

func layoutPageCodes(cr *semantic.CompileResult) map[string]string {
	out := map[string]string{}
	for _, d := range cr.Diagnostics {
		out[d.Code] = d.Message
	}
	return out
}

func TestLayoutPageMatchesTheEquivalentRawSlide(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	img := writeBigPNG(t, t.TempDir())
	slots := map[string]any{
		"image": map[string]any{"path": img, "alt": "The dock"},
		"body":  "Dock doors are open by Q3.",
	}
	byName, _, cr := renderSpecOnBig(t, fx, layoutPageSlide("Picture Left", slots))
	if len(cr.Diagnostics) != 0 {
		t.Fatalf("a clean layout_page raised findings: %+v", cr.Diagnostics)
	}
	byID, _, _ := renderSpecOnBig(t, fx, layoutPageSlide("slideLayout65", slots))
	raw, _, _ := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindRawJSON2pptx, Body: map[string]any{"slide": map[string]any{
		"layout_id": "slideLayout65",
		"content": []any{
			map[string]any{"placeholder_id": "title", "type": "text", "text_value": "Depot upgrades on schedule"},
			map[string]any{"placeholder_id": "body", "type": "text", "text_value": "Dock doors are open by Q3."},
			map[string]any{"placeholder_id": "image", "type": "image", "image_value": map[string]any{"path": img, "alt": "The dock"}},
		},
	}}})
	want := lastSlideXML(raw)
	for name, pkg := range map[string]*bigPackage{"by name": byName, "by id": byID} {
		got := lastSlideXML(pkg)
		if got != want {
			t.Errorf("layout_page %s differs from the raw slide:\n got %.600s\nwant %.600s", name, got, want)
		}
		for _, s := range []string{"Depot upgrades on schedule", "Dock doors are open by Q3."} {
			if !strings.Contains(got, s) {
				t.Errorf("layout_page %s lacks %q", name, s)
			}
		}
	}
}

func TestLayoutPageFillsChartAndTableBoxes(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	chart := map[string]any{"type": "bar", "data": map[string]any{"categories": []any{"A", "B"}, "series": []any{map[string]any{"name": "S", "values": []any{1, 2}}}}}
	_, _, cr := renderSpecOnBig(t, fx, layoutPageSlide("Chart + Text", map[string]any{"chart": chart, "body": "Reads left to right."}))
	if len(cr.Diagnostics) != 0 {
		t.Errorf("chart box: %+v", cr.Diagnostics)
	}
	table := map[string]any{"headers": []any{"Site", "Doors"}, "rows": []any{[]any{"North", "4"}, []any{"South", "6"}}}
	pkg, _, cr := renderSpecOnBig(t, fx, layoutPageSlide("Table + Text", map[string]any{"table": table, "body": "Two sites."}))
	if len(cr.Diagnostics) != 0 {
		t.Errorf("table box: %+v", cr.Diagnostics)
	}
	if xml := lastSlideXML(pkg); !strings.Contains(xml, "North") || !strings.Contains(xml, "Two sites.") {
		t.Errorf("table slide lacks its cells or text: %.400s", xml)
	}
}

func TestLayoutPageReportsWhatItWouldDrop(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	cases := []struct {
		name   string
		layout string
		slots  map[string]any
		code   string
		want   string
	}{
		{"unknown layout", "Pictur Left", map[string]any{"body": "x"}, "SEMANTIC_PATTERN_NOT_AVAILABLE", "did you mean \"Picture Left\""},
		{"unknown slot", "Picture Left", map[string]any{"bodyy": "x"}, "SEMANTIC_UNKNOWN_FIELD", "did you mean \"body\""},
		{"wrong shape", "Picture Left", map[string]any{"image": "a string"}, "SEMANTIC_FIELD_TYPE", "DROPPED"},
		{"over budget", "slideLayout34", map[string]any{"body": strings.Repeat("word ", 400)}, "SEMANTIC_DENSITY", "characters"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck"}, Slides: []semantic.SlideSpec{layoutPageSlide(tc.layout, tc.slots)}}
			input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
			if err != nil {
				t.Fatal(err)
			}
			bindSemanticKindLayouts(input, cr, RenderOptions{OutputDir: t.TempDir(), ResolvedTemplatePath: fx.WriteFile(t, "big.pptx"), StrictFit: "off"})
			if msg := layoutPageCodes(cr)[tc.code]; !strings.Contains(msg, tc.want) {
				t.Errorf("want %s containing %q, got %+v", tc.code, tc.want, cr.Diagnostics)
			}
		})
	}
}

// A guessed slot or field on layout_page drops its content but the page is
// drawn: the finding is a warning on a successful result, not an error that
// reads as a failed render (go-slide-creator-8lvt3).
func TestLayoutPageDroppedGuessIsAWarning(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	slide := layoutPageSlide("Picture Left", map[string]any{"bodyy": "x", "body": "kept text of the page"})
	slide.Body["content"] = "a guessed field"
	spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck"}, Slides: []semantic.SlideSpec{slide}}
	input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
	if err != nil {
		t.Fatal(err)
	}
	bindSemanticKindLayouts(input, cr, RenderOptions{OutputDir: t.TempDir(), ResolvedTemplatePath: fx.WriteFile(t, "big.pptx"), StrictFit: "off"})
	for _, d := range cr.Diagnostics {
		if d.Severity == "error" {
			t.Errorf("a dropped guess on layout_page is a blocking error: %+v", d)
		}
	}
	unknown := 0
	for _, d := range semantic.Validate(spec, semantic.StrictnessWarn) {
		if d.Code == "SEMANTIC_UNKNOWN_FIELD" {
			unknown++
			if d.Severity != "warning" {
				t.Errorf("%s is %s, want warning: %s", d.Path, d.Severity, d.Message)
			}
		}
	}
	if unknown == 0 {
		t.Error("the dropped field is not reported at all")
	}
	for _, d := range cr.Diagnostics {
		if d.Code == "SEMANTIC_UNKNOWN_FIELD" && d.Severity != "warning" {
			t.Errorf("%s is %s, want warning: %s", d.Path, d.Severity, d.Message)
		}
	}
}

// Title and section layouts take the title treatment of the layout's own type.
func TestLayoutPageTakesTheSlideTypeOfItsLayout(t *testing.T) {
	fx := bigtemplate.MustBuild(t, bigtemplate.DefaultOptions())
	for layout, want := range map[string]string{"slideLayout4": "title", "slideLayout34": "section", "slideLayout8": "content"} {
		spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck"}, Slides: []semantic.SlideSpec{layoutPageSlide(layout, map[string]any{})}}
		input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
		if err != nil {
			t.Fatal(err)
		}
		bindSemanticKindLayouts(input, cr, RenderOptions{OutputDir: t.TempDir(), ResolvedTemplatePath: fx.WriteFile(t, "big.pptx"), StrictFit: "off"})
		var got string
		for _, sl := range input.Slides {
			got = sl.SlideType
		}
		if got != want {
			t.Errorf("%s: slide_type = %q, want %q", layout, got, want)
		}
	}
}

// The layout override is accepted on every kind (go-slide-creator-wqy69): a
// kind that never listed compositions no longer reports it as unknown.
func TestLayoutOverrideIsAcceptedOnEveryKind(t *testing.T) {
	for _, k := range semantic.AllSlideKinds() {
		if k == semantic.KindRawJSON2pptx {
			continue
		}
		found := false
		for _, f := range semantic.PayloadFieldNames(k) {
			found = found || f == "layout"
		}
		if !found {
			t.Errorf("kind %s does not accept layout", k)
		}
	}
	mc := newTestMC(t)
	spec := `{"meta":{"title":"T","template":"midnight-blue"},"slides":[{"kind":"big_statement","title":"Cut cost","statement":"Cost falls 20%","layout":"Title Only"},{"kind":"big_statement","title":"Cut cost","statement":"Cost falls 20%","layout_id":"x"}]}`
	env := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
	var sawBad bool
	for _, f := range env.Findings {
		if strings.HasSuffix(f.Code, "SEMANTIC_UNKNOWN_FIELD") && f.Path != nil && strings.Contains(*f.Path, "slides[0]") {
			t.Errorf("layout on big_statement reported unknown: %+v", f)
		}
		if strings.HasSuffix(f.Code, "SEMANTIC_UNKNOWN_FIELD") && strings.Contains(f.Message, "layout_page") {
			sawBad = true
		}
	}
	if !sawBad {
		t.Errorf("layout_id on a kind does not point at layout / layout_page: %+v", env.Findings)
	}
}

// On a shipped template the kind validates and renders, and list_slide_kinds
// with a template lists the layouts with their slots.
func TestLayoutPageOnAShippedTemplate(t *testing.T) {
	mc := newTestMC(t)
	spec := `{"meta":{"title":"T","template":"midnight-blue"},"slides":[{"kind":"layout_page","layout":"One Content","title":"Three upgrades are on schedule","slots":{"body":["Dock doors open in Q3","Scanners arrive in Q4","Training starts in Q2"]}}]}`
	var render struct {
		PPTXPath string `json:"pptx_path"`
	}
	structuredInto(t, mustCall(t, mc.handleRenderDeckSpec, map[string]any{"spec": spec}).StructuredContent, &render)
	if render.PPTXPath == "" {
		t.Fatal("render returned no file")
	}
	if _, err := os.Stat(render.PPTXPath); err != nil {
		t.Fatal(err)
	}
	var kinds struct {
		LayoutPages []struct {
			Layout string
			Slots  map[string]string
		} `json:"layout_pages"`
	}
	structuredInto(t, mustCall(t, mc.handleListSlideKinds, map[string]any{"kinds": []any{"layout_page"}, "template": "midnight-blue"}).StructuredContent, &kinds)
	found := false
	for _, p := range kinds.LayoutPages {
		if p.Layout == "One Content" && p.Slots["body"] != "" && p.Slots["title"] != "" {
			found = true
		}
	}
	if !found {
		t.Errorf("layout_pages lacks One Content with title and body: %+v", kinds.LayoutPages)
	}
}

var _ = context.Background
var _ = deckinput.SlideInput{}
