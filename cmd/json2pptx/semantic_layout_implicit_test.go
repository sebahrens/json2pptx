package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/testutil/bigtemplate"
)

// Kinds bind to a template's own layouts without layout_hints
// (go-slide-creator-x6csu): midnight-blue carries none, and its Two Content
// layout takes a two-point executive summary in its two body placeholders.

func twoPointSummary() semantic.SlideSpec {
	return semantic.SlideSpec{Kind: semantic.KindExecutiveSummary, Body: map[string]any{
		"title": "Two moves decide the year",
		"points": []any{
			map[string]any{"lead": "Fix retention first.", "support": "Churn rose to 3.1%."},
			map[string]any{"lead": "Hold the enterprise motion.", "support": "55% of new bookings."},
		},
		"bottom_line": "Fund a retention pod in Q3.",
	}}
}

func renderOnShipped(t *testing.T, name string, slide semantic.SlideSpec) (*bigPackage, *semantic.CompileResult) {
	t.Helper()
	spec := &semantic.DeckSpec{Meta: semantic.DeckMeta{Title: "Deck", Template: name}, Slides: []semantic.SlideSpec{slide}}
	input, cr, err := semantic.Compile(spec, semantic.CompileOptions{Strict: semantic.StrictnessOff})
	if err != nil {
		t.Fatal(err)
	}
	path, err := filepath.Abs(filepath.Join("..", "..", "templates", name+".pptx"))
	if err != nil {
		t.Fatal(err)
	}
	ro := RenderOptions{OutputDir: t.TempDir(), ResolvedTemplatePath: path, StrictFit: "off"}
	bindSemanticKindLayouts(input, cr, ro)
	res, cleanup, err := RunPresentation(context.Background(), input, ro)
	if cleanup != nil {
		defer cleanup()
	}
	if err != nil {
		t.Fatalf("render refused the deck: %v", err)
	}
	data, err := os.ReadFile(res.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	return readBigPackage(t, data), cr
}

func TestExecutiveSummaryLandsInTheShippedTwoContentLayout(t *testing.T) {
	for _, name := range []string{"midnight-blue", "studio-rail", "atlas-multimaster", "warm-coral"} {
		t.Run(name, func(t *testing.T) {
			pkg, cr := renderOnShipped(t, name, twoPointSummary())
			// A clean bind on the layout raises no route finding (nothing for
			// the author to act on); the placeholders prove the route.
			for _, d := range cr.Diagnostics {
				if d.Code == string(diagnostics.CodeSemanticLayoutRoute) {
					t.Errorf("a clean bind raised %s: %s", d.Code, d.Message)
				}
			}
			xml := lastSlideXML(pkg)
			if strings.Count(xml, "<p:ph ") < 2 || !strings.Contains(xml, `<p:ph type="body"`) {
				t.Errorf("two-point summary kept its drawn route (placeholders=%d)", strings.Count(xml, "<p:ph "))
			}
			for _, want := range []string{"Fix retention first.", "Hold the enterprise motion.", "Fund a retention pod in Q3."} {
				if !strings.Contains(xml, want) {
					t.Errorf("slide lacks %q", want)
				}
			}
		})
	}
}

// A comparison stays drawn: its header rules and highlight read as an exhibit
// and the plain two-column body does not.
func TestComparisonStaysDrawnOnShippedTemplates(t *testing.T) {
	_, cr := renderOnShipped(t, "midnight-blue", semantic.SlideSpec{Kind: semantic.KindComparison, Body: map[string]any{
		"title": "Build versus buy",
		"columns": []any{
			map[string]any{"header": "Build", "items": []any{"Control", "12 months"}},
			map[string]any{"header": "Buy", "items": []any{"Dependency", "3 months"}},
		},
	}})
	for _, d := range cr.Diagnostics {
		if strings.Contains(d.Message, "rendered on template layout") {
			t.Errorf("comparison bound without a hint: %s", d.Message)
		}
	}
}

// A hintless designer template's chart layout takes a chart-only slide.
func TestChartLandsOnAHintlessChartLayout(t *testing.T) {
	opts := bigtemplate.DefaultOptions()
	opts.Hints = false
	fx := bigtemplate.MustBuild(t, opts)
	chart := map[string]any{"type": "bar", "data": map[string]any{"categories": []any{"FY23", "FY24"}, "series": []any{map[string]any{"name": "Cost", "values": []any{0.9, 1.06}}}}}
	pkg, _, _ := renderSpecOnBig(t, fx, semantic.SlideSpec{Kind: semantic.KindChartInsight, Body: map[string]any{"title": "Cost rose 26%", "chart": chart}})
	// A clean bind raises no route finding (f9a477e4); the slide's layout and
	// content prove it.
	if rels := lastSlideRels(pkg); !strings.Contains(rels, layoutRel(fx, "chart")) {
		t.Errorf("chart slide kept its drawn route on a hintless template with a chart layout: %s", rels)
	}
	xml := lastSlideXML(pkg)
	if !strings.Contains(xml, "Cost rose 26%") || (!strings.Contains(xml, "<p:pic>") && !strings.Contains(xml, "<p:graphicFrame>")) {
		t.Error("the chart slide lacks its title or the chart")
	}
}
