package main

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/testutil/templatefixture"
	"strings"
	"sync"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
)

// exemplarDeck is one titled slide per registered pattern, at its exemplar
// values.
func exemplarDeck(t *testing.T) PresentationInput {
	t.Helper()
	deck, err := buildExemplarDeck()
	if err != nil {
		t.Fatal(err)
	}
	return deck
}

func buildExemplarDeck() (PresentationInput, error) {
	var deck PresentationInput
	for _, p := range patterns.Default().List() {
		ex, ok := p.(patterns.Exemplar)
		if !ok {
			continue
		}
		values, err := json.Marshal(ex.ExemplarValues())
		if err != nil {
			return deck, fmt.Errorf("marshal exemplar %s: %w", p.Name(), err)
		}
		if p.Name() == "image-hero" {
			var imageValues map[string]any
			if err := json.Unmarshal(values, &imageValues); err != nil {
				return deck, err
			}
			if err := bindIllustrativeHeroImage(imageValues); err != nil {
				return deck, err
			}
			values, err = json.Marshal(imageValues)
			if err != nil {
				return deck, err
			}
		}
		deck.Slides = append(deck.Slides, titledPatternSlide(p.Name(), values))
	}
	return deck, nil
}

// The patterns' points are designed on the 13.33 x 7.5in slide. On
// business-template's 14.7 x 8.3in slide the same points left eleven
// exemplars underused and scqa-summary lopsided; the grids now follow the
// canvas (shapegrid.Grid.CanvasScale), so every full-slide exhibit uses the
// larger content area as it uses the standard one (go-slide-creator-ttpae).
// midnight-blue holds the standard slide to the same bar.
func TestExemplarDeckUsesTheContentArea(t *testing.T) {
	balance := map[string]bool{
		patterns.ErrCodeSlideUnderused:      true,
		patterns.ErrCodeHorizontalImbalance: true,
		patterns.ErrCodeVerticalImbalance:   true,
	}
	templates := []string{"business-template", "midnight-blue"}
	if testing.Short() {
		templates = templates[:1]
	}
	for _, tpl := range templates {
		for _, f := range exemplarDeckFitFindings(t, tpl) {
			if balance[f.Code] && supportingBandPatterns[f.Pattern] == "" && !exemplarCeilingThin(f) {
				t.Errorf("%s: %s exemplar: %s: %s", tpl, f.Pattern, f.Code, f.Message)
			}
		}
	}
}

// exemplarsThinAtTheCeiling are the patterns whose exemplar still spans
// 45-55% of the content area after growth: SLIDE_UNDERUSED's ceiling reason
// (type at the ceiling, span under 55%) now reports a pattern slide there
// (go-slide-creator-jbugk), and these are the ones whose rows are not yet
// grown by the composition policy (follow-up bead). A new entry needs a
// reason; a pattern that grows past the band leaves the list.
var exemplarsThinAtTheCeiling = map[string]bool{
	"process-flow": true, "value-chain": true, "decision-tree": true, "issue-tree": true,
	"prose-2col": true, "sources-list": true, "status-board": true, "process-grid-2row": true,
}

// exemplarCeilingThin reports whether f is the ceiling-reason SLIDE_UNDERUSED
// of a pattern in exemplarsThinAtTheCeiling.
func exemplarCeilingThin(f patterns.FitFinding) bool {
	if f.Code != patterns.ErrCodeSlideUnderused || f.Fix == nil || !exemplarsThinAtTheCeiling[f.Pattern] {
		return false
	}
	_, ceiling := f.Fix.Params["type_ceiling_pt"]
	return ceiling
}

// exemplarDeckFitFindings is the fit report of the exemplar deck on a
// template, collected once per test binary: the two tests below both read
// business-template's, and one collection is every exemplar expanded and
// measured (go-slide-creator-efhg2). The findings are shared; read them only.
func exemplarDeckFitFindings(t *testing.T, tpl string) []patterns.FitFinding {
	t.Helper()
	findings, err := cachedExemplarFindings(tpl)
	if err != nil {
		t.Fatal(err)
	}
	return findings
}

func cachedExemplarFindings(tpl string) ([]patterns.FitFinding, error) {
	entry, _ := exemplarFitFindings.LoadOrStore(tpl, &exemplarFitEntry{})
	cached := entry.(*exemplarFitEntry)
	cached.once.Do(func() {
		a, err := templatefixture.ReadTemplateAnalysis(tpl)
		if err != nil {
			cached.err = err
			return
		}
		deck, err := buildExemplarDeck()
		if err != nil {
			cached.err = err
			return
		}
		cached.findings = collectFitFindings(&deck, a.Layouts, a.SlideWidth, a.SlideHeight, &a.Theme)
	})
	return cached.findings, cached.err
}

type exemplarFitEntry struct {
	once     sync.Once
	findings []patterns.FitFinding
	err      error
}

var exemplarFitFindings sync.Map

// underusedSweepTemplates are the templates the exemplar sweep measures:
// -short takes the two whose exemplars sat nearest their thresholds
// (business-template's larger slide, modern-template's light Poppins).
var underusedSweepTemplates = []string{"business-template", "modern-template", "midnight-blue", "warm-coral", "forest-green", "modern", "modern-yellow", "blue-corporate", "abstract", "p-style"}

// exemplarUnderusedMargin is how far over its SLIDE_UNDERUSED threshold every
// full-slide exemplar must sit, as a share of the content area.
const exemplarUnderusedMargin = 0.015

// exemplarLowerBandMargin is how far under the lower third
// (slideLowerBandMaxFrac) the empty band beneath every full-slide exemplar
// must stay, as a share of the content area: the band moves by a point or so
// with the template's face, like the coverage does.
const exemplarLowerBandMargin = 0.01

// Every full-slide exemplar clears its SLIDE_UNDERUSED threshold by
// exemplarUnderusedMargin on every template. Coverage is measured from glyph
// widths, so it moves by a point or so with the template's face and with any
// change to a metric: exemplars that sat 0.3–1.4 points over their threshold
// (timeline-horizontal, image-text-split, driver-tree, value-chain) were one
// rounding from being reported, and value-chain was 0.1 under on a local
// template (go-slide-creator-am8kr). A pattern that falls inside the margin
// here needs sizing, or its ink counted as the eye sees it — not a lower
// threshold.
func TestExemplarsClearTheUnderusedThreshold(t *testing.T) {
	templates := underusedSweepTemplates
	if testing.Short() {
		templates = templates[:2]
	}
	for _, tpl := range templates {
		if tpl == "p-style" && !testutil.LocalTemplateAvailable(tpl) {
			t.Logf("optional template %s not present or disabled; skipped", tpl)
			continue
		}
		a := loadTemplateAnalysis(t, tpl)
		deck := exemplarDeck(t)
		measured := 0
		thinnest := slideUsage{Frac: 1}
		held, widest := 0, slideUsage{}
		// One measurement of the deck serves both rules: each reads the same
		// usage of a slide.
		collectGeometry(&deck, a.Layouts, a.SlideWidth, a.SlideHeight, &a.Theme, func(u slideUsage) {
			if supportingBandPatterns[u.Pattern] != "" {
				return
			}
			measured++
			if u.Frac-u.Threshold < thinnest.Frac-thinnest.Threshold {
				thinnest = u
			}
			if u.Frac < u.Threshold+exemplarUnderusedMargin {
				t.Errorf("%s: %s exemplar covers %.1f%% of the content area against a %.0f%% threshold: under the %.1f-point margin",
					tpl, u.Pattern, 100*u.Frac, 100*u.Threshold, 100*exemplarUnderusedMargin)
			}
			// Coverage is not the whole rule: a block that clears its threshold
			// may still be a strip over an empty lower third
			// (slideLowerBandMaxFrac). Every full-slide exemplar clears that
			// too, by exemplarLowerBandMargin — the kpi-Nup rows, a value-chain
			// and a process-flow are grown into the free height
			// (go-slide-creator-i7yju, -kgfs1).
			if heroStatementPatterns[u.Pattern] {
				return
			}
			held++
			if u.LowerBand > widest.LowerBand {
				widest = u
			}
			if u.LowerBand > slideLowerBandMaxFrac-exemplarLowerBandMargin {
				t.Errorf("%s: %s exemplar leaves the lower %.1f%% of the content area empty: within %.0f points of the third that is reported",
					tpl, u.Pattern, 100*u.LowerBand, 100*exemplarLowerBandMargin)
			}
		})
		if measured < 40 {
			t.Errorf("%s: only %d exemplars were measured", tpl, measured)
		}
		if held < 40 {
			t.Errorf("%s: only %d exemplars were held to the lower-third rule", tpl, held)
		}
		// And none reports its own pattern as sparse.
		sparse := map[string]bool{
			patterns.ErrCodeSlideUnderused:       true,
			patterns.ErrCodeVerticalImbalance:    true,
			patterns.ErrCodeSparseSingleRowFlow:  true,
			patterns.ErrCodeFlowDiamondNoContent: true,
		}
		for _, f := range exemplarDeckFitFindings(t, tpl) {
			if sparse[f.Code] && supportingBandPatterns[f.Pattern] == "" && !exemplarCeilingThin(f) {
				t.Errorf("%s: %s exemplar: %s: %s", tpl, f.Pattern, f.Code, f.Message)
			}
		}
		t.Logf("%s: widest lower band %s at %.1f%%", tpl, widest.Pattern, 100*widest.LowerBand)
		t.Logf("%s: thinnest exemplar %s at %.1f%% against %.0f%%", tpl, thinnest.Pattern, 100*thinnest.Frac, 100*thinnest.Threshold)
	}
}

// Counting a pattern's open columns by slot must not hide a sparse slide: the
// bare forms of the patterns counted that way since go-slide-creator-am8kr
// still report.
func TestBareOpenColumnPatternsStillReportUnderused(t *testing.T) {
	a := loadTemplateAnalysis(t, "midnight-blue")
	for name, values := range bareOpenColumnFixtures {
		deck := PresentationInput{Slides: []SlideInput{titledPatternSlide(name, json.RawMessage(values))}}
		reported := false
		for _, f := range collectGeometryFindings(&deck, a.Layouts, a.SlideWidth, a.SlideHeight, &a.Theme) {
			reported = reported || f.Code == patterns.ErrCodeSlideUnderused
		}
		// A bare timeline alone on a slide is zoomed (shapegrid ComposeZoom,
		// go-slide-creator-cyyiy): its taller slots clear the coverage
		// threshold, and the row of short labels is reported as the sparse
		// single-row flow it is.
		if !reported && name == "timeline-horizontal" {
			reported = detectSparseSingleRowFlow(deck.Slides[0].Pattern, 0) != nil
		}
		if !reported {
			t.Errorf("a bare %s must still report SLIDE_UNDERUSED", name)
		}
	}
}

var bareOpenColumnFixtures = map[string]string{
	"value-chain":         `{"steps":[{"label":"Extraction"},{"label":"Processing"},{"label":"Manufacturing"},{"label":"Distribution"},{"label":"Retail"}]}`,
	"timeline-horizontal": `[{"label":"Discovery"},{"label":"Pilot"},{"label":"Scale-up"},{"label":"Run"}]`,
}

// A pattern grid, and the sub-grids the pattern nested in its cells, resolve
// at the slide's canvas scale; an authored grid keeps its points.
func TestGridCanvasScale(t *testing.T) {
	a := loadTemplateAnalysis(t, "business-template")
	p, _ := patterns.Default().Get("image-text-split")
	values, err := json.Marshal(p.(patterns.Exemplar).ExemplarValues())
	if err != nil {
		t.Fatal(err)
	}
	ctx := patterns.ExpandContext{Theme: a.Theme, SlideWidth: a.SlideWidth, SlideHeight: a.SlideHeight}
	grid, _, err := expandPattern(&PatternInput{Name: "image-text-split", Values: values}, ctx, patterns.Default())
	if err != nil {
		t.Fatal(err)
	}
	nested := 0
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil && cell.Grid != nil {
				nested++
				if cell.Grid.Source != grid.Source {
					t.Errorf("nested grid source = %q, want the pattern's %q", cell.Grid.Source, grid.Source)
				}
			}
		}
	}
	if nested == 0 {
		t.Fatal("image-text-split no longer nests a grid: pick another pattern for this test")
	}
	if got := gridCanvasScale(grid, a.SlideWidth, a.SlideHeight); got < 1.09 || got > 1.11 {
		t.Errorf("pattern grid on business-template: canvas scale %v, want ~1.10", got)
	}
	if got := gridCanvasScale(grid, 12192000, 6858000); got != 1 {
		t.Errorf("pattern grid on the standard slide: canvas scale %v, want 1", got)
	}
	if got := gridCanvasScale(&ShapeGridInput{}, a.SlideWidth, a.SlideHeight); got != 1 {
		t.Errorf("authored grid: canvas scale %v, want 1", got)
	}

	// A regions slide is a grid the semantic compiler builds by hand: it and
	// the grids it nests (a region under its heading) carry the compiler's
	// stamp and follow the canvas too (go-slide-creator-o9n8u).
	spec := map[string]any{
		"meta": map[string]any{"title": "Deck", "template": "business-template"},
		"slides": []any{map[string]any{
			"kind": "regions", "title": "Two regions", "arrangement": "columns",
			"regions": []any{
				map[string]any{"kind": "text", "heading": "Left", "body": "One paragraph."},
				map[string]any{"kind": "text", "heading": "Right", "body": "Another paragraph."},
			},
		}},
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		t.Fatal(err)
	}
	parsed, diags := semantic.ParseJSON(raw)
	if parsed == nil {
		t.Fatalf("parse regions spec: %+v", diags)
	}
	compiled, _, err := semantic.Compile(parsed, semantic.CompileOptions{})
	if err != nil || compiled == nil {
		t.Fatalf("compile regions spec: %v", err)
	}
	var check func(g *ShapeGridInput, depth int) int
	check = func(g *ShapeGridInput, depth int) int {
		n := 1
		if got := gridCanvasScale(g, a.SlideWidth, a.SlideHeight); got < 1.09 || got > 1.11 {
			t.Errorf("regions grid at depth %d (source %q): canvas scale %v, want ~1.10", depth, g.Source, got)
		}
		for _, row := range g.Rows {
			for _, cell := range row.Cells {
				if cell != nil && cell.Grid != nil {
					n += check(cell.Grid, depth+1)
				}
			}
		}
		return n
	}
	for _, slide := range compiled.Slides {
		if slide.ShapeGrid != nil {
			if n := check(slide.ShapeGrid, 0); n < 3 {
				t.Errorf("regions slide compiled to %d grid(s), want the outer grid and one per headed region", n)
			}
			return
		}
	}
	t.Fatal("the regions slide compiled to no shape_grid")
}

// validate_deck_spec gives a sparse-slide advisory the advice render gives as
// its recommended_edit (go-slide-creator-le9d0), never a finding with nothing
// to do.
func TestValidateDeckSpecCarriesSparseSlideAdvice(t *testing.T) {
	spec := map[string]any{
		"meta": map[string]any{"title": "Deck", "template": "midnight-blue"},
		"slides": []any{
			map[string]any{"kind": "title", "title": "Pilot review", "subtitle": "Steering committee"},
			map[string]any{"kind": "stat", "title": "The pilot pays back within the first week", "value": "7", "label": "days", "source": "Illustrative"},
		},
	}
	res, err := testValidateDeckSpec(context.Background(), makeRequest(map[string]any{"spec": spec}))
	if err != nil || res.IsError {
		t.Fatalf("validate_deck_spec failed: %v %v", err, res)
	}
	var env diagnostics.FindingEnvelope
	structuredInto(t, res.StructuredContent, &env)
	for _, f := range env.Findings {
		if !strings.HasSuffix(f.Code, patterns.ErrCodeSlideUnderused) {
			continue
		}
		if f.Remediation == nil || f.Remediation.Primary == nil || f.Remediation.Primary.Action != semantic.EditAddDetailOrMerge {
			t.Fatalf("SLIDE_UNDERUSED remediation = %+v, want the %s advice", f.Remediation, semantic.EditAddDetailOrMerge)
		}
		if hint, _ := f.Remediation.Primary.Params["hint"].(string); !strings.HasPrefix(hint, "Add useful detail") {
			t.Errorf("hint = %q, want render's recommended_edit hint", hint)
		}
		return
	}
	t.Fatalf("a one-digit stat slide should report SLIDE_UNDERUSED; findings: %+v", env.Findings)
}
