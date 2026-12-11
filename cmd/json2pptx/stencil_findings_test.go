package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/stencil"
	"github.com/sebahrens/json2pptx/internal/stencil/stenciltest"
	"github.com/sebahrens/json2pptx/internal/testutil"
)

// stencilFindingDeck writes a copy of midnight-blue with a one-stencil pack
// (a "slot:heading" text box) and returns a one-slide deck that fills it.
func stencilFindingDeck(t *testing.T, shape string, text string) (*PresentationInput, string) {
	t.Helper()
	src, err := os.ReadFile(filepath.Join(testutil.TemplatesDir(), "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(t.TempDir(), "brand.pptx")
	if err := os.WriteFile(tpl, src, 0o600); err != nil {
		t.Fatal(err)
	}
	pack := stenciltest.Build([]stenciltest.Slide{{Name: "box", Notes: "stencil: box", Shapes: shape}})
	if err := os.WriteFile(stencil.PackPathFor(tpl), pack, 0o600); err != nil {
		t.Fatal(err)
	}
	input := &PresentationInput{TemplatePath: tpl, Slides: []SlideInput{
		{Stencil: &deckinput.StencilInput{ID: "box", Values: map[string]any{"heading": text}}},
	}}
	return input, tpl
}

func stencilFindings(t *testing.T, input *PresentationInput, tpl string) []patterns.FitFinding {
	t.Helper()
	analysis, err := analyzeTemplateLayouts(tpl)
	if err != nil {
		t.Fatal(err)
	}
	return collectStencilFindings(input, analysis.Layouts, &analysis.Theme)
}

func findingWithCode(fs []patterns.FitFinding, code string) *patterns.FitFinding {
	for i := range fs {
		if fs[i].Code == code {
			return &fs[i]
		}
	}
	return nil
}

const darkFill = `<a:solidFill><a:schemeClr val="dk1"/></a:solidFill>`

// darkOnDark is a slot whose text colour (tx1) equals its fill (dk1).
func darkOnDark() string {
	return strings.Replace(stenciltest.Text(2, "slot:heading", "Plan", darkFill), `val="bg1"`, `val="tx1"`, 1)
}

func TestStencilSlotOverflowReportsValuePath(t *testing.T) {
	shape := stenciltest.Text(2, "slot:heading", "Plan", stenciltest.SchemeFill)
	long := strings.Repeat("Scope the engagement and staff it with the right people. ", 6)
	input, tpl := stencilFindingDeck(t, shape, long)
	f := findingWithCode(stencilFindings(t, input, tpl), patterns.ErrCodeFitOverflow)
	if f == nil {
		t.Fatal("overlong slot text produced no fit_overflow finding")
	}
	if f.Path != "/slides/0/stencil/values/heading" {
		t.Errorf("path = %q, want /slides/0/stencil/values/heading", f.Path)
	}
	if f.Fix == nil || f.Fix.Params["max_chars"] == nil {
		t.Errorf("finding has no max_chars fix: %+v", f.Fix)
	}

	input.Slides[0].Stencil.Values["heading"] = "Plan"
	if got := findingWithCode(stencilFindings(t, input, tpl), patterns.ErrCodeFitOverflow); got != nil {
		t.Errorf("short text must fit, got %s", got.Message)
	}
}

func TestStencilSlotContrastAgainstFill(t *testing.T) {
	input, tpl := stencilFindingDeck(t, darkOnDark(), "Plan")
	f := findingWithCode(stencilFindings(t, input, tpl), patterns.ErrCodeStencilLowContrast)
	if f == nil {
		t.Fatal("dark text on a dark fill was not reported")
	}
	if f.Path != "/slides/0/stencil/values/heading" {
		t.Errorf("path = %q", f.Path)
	}

	// Light text on the same dark fill reads.
	ok := stenciltest.Text(2, "slot:heading", "Plan", darkFill)
	input, tpl = stencilFindingDeck(t, ok, "Plan")
	if got := findingWithCode(stencilFindings(t, input, tpl), patterns.ErrCodeStencilLowContrast); got != nil {
		t.Errorf("light text on dark fill flagged: %s", got.Message)
	}

	// contrast_check=false skips it.
	input, tpl = stencilFindingDeck(t, darkOnDark(), "Plan")
	off := false
	input.Slides[0].ContrastCheck = &off
	if got := findingWithCode(stencilFindings(t, input, tpl), patterns.ErrCodeStencilLowContrast); got != nil {
		t.Errorf("contrast_check=false still flagged: %s", got.Message)
	}
}

func TestStencilValuesRefusedAtValuePath(t *testing.T) {
	shape := stenciltest.Text(2, "slot:heading", "Plan", stenciltest.SchemeFill)
	input, tpl := stencilFindingDeck(t, shape, "Plan")

	input.Slides[0].Stencil.Values["bogus"] = "x"
	f := findingWithCode(stencilFindings(t, input, tpl), "INVALID_SLIDE")
	if f == nil || f.Path != "/slides/0/stencil/values/bogus" || f.Action != "refuse" {
		t.Fatalf("unknown slot finding = %+v", f)
	}

	delete(input.Slides[0].Stencil.Values, "bogus")
	delete(input.Slides[0].Stencil.Values, "heading")
	f = findingWithCode(stencilFindings(t, input, tpl), "INVALID_SLIDE")
	if f == nil || f.Path != "/slides/0/stencil/values/heading" {
		t.Fatalf("missing slot finding = %+v", f)
	}

	input.Slides[0].Stencil.ID = "nope"
	f = findingWithCode(stencilFindings(t, input, tpl), "INVALID_SLIDE")
	if f == nil || f.Path != "/slides/0/stencil/id" || !strings.Contains(f.Message, "box") {
		t.Fatalf("unknown id finding = %+v", f)
	}
}

func TestStencilFindingsReachFitCollector(t *testing.T) {
	input, tpl := stencilFindingDeck(t, darkOnDark(), "Plan")
	analysis, err := analyzeTemplateLayouts(tpl)
	if err != nil {
		t.Fatal(err)
	}
	fs := collectFitFindings(input, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, &analysis.Theme)
	if findingWithCode(fs, patterns.ErrCodeStencilLowContrast) == nil {
		t.Errorf("collectFitFindings dropped the stencil finding: %d findings", len(fs))
	}
}
