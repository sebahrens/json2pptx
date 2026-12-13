package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
)

// TestNarrowTextBox covers go-slide-creator-s1f4t: the 0.39in chip of gbif-45
// "Title 3" (355188 EMU on a 2x slide, 24pt readable floor) cannot hold "01",
// while a wide box with one long word is a wrapping matter and is left alone.
func TestNarrowTextBox(t *testing.T) {
	const ins = 91440
	nb, ok := narrowTextBox(355188, ins, ins, 24, []string{"01"}, "Arial")
	if !ok || nb.word != "01" || nb.neededPt <= nb.usablePt {
		t.Fatalf("0.39in chip: got %+v ok=%v, want narrow for %q", nb, ok, "01")
	}
	if nb.widthIn < 0.38 || nb.widthIn > 0.40 {
		t.Errorf("width = %.3fin, want 0.39", nb.widthIn)
	}
	if _, ok := narrowTextBox(3000000, ins, ins, 12, []string{"https://example.org/a/very/long/path/that/cannot/break"}, "Arial"); ok {
		t.Error("a 3.3in box with one long word is not a narrow box")
	}
	if _, ok := narrowTextBox(355188, ins, ins, 12, []string{"1"}, "Arial"); ok {
		t.Error("a single digit at 12pt fits the chip and must be written")
	}
	if _, ok := narrowTextBox(355188, ins, ins, 24, nil, "Arial"); ok {
		t.Error("no words, no verdict")
	}
}

// TestPreflightStaysQuietForTextTheRenderDrops keeps validate and generate
// agreeing: a box too narrow for the text is reported once, by the render's
// CONTENT_DROPPED, not also as a predicted shrink.
func TestPreflightStaysQuietForTextTheRenderDrops(t *testing.T) {
	in := TextAutofitPreflightInput{Path: "/slides/0/content/1", Paragraphs: []string{"01"}, WidthEMU: 355188, HeightEMU: 1429534, FontSizeHPt: 3600, FontName: "Arial", TextRole: tokens.TextRoleBody, ViewingMode: tokens.ParseViewingMode(""), Frame: 2}
	if got := DetectTextAutofitPreflight(in); len(got) != 0 {
		t.Errorf("narrow box: %d findings, want none", len(got))
	}
}

// TestRefusalAdviceNamesBoxBudgetAndWayOut covers go-slide-creator-7hskf: a
// refused text carries the box, the size it renders at, how many characters
// read in the box at the minimum, and a way out.
func TestRefusalAdviceNamesBoxBudgetAndWayOut(t *testing.T) {
	params := textfit.Params{WidthEMU: 3200000, HeightEMU: 420000, FontSizeHPt: 1800, FontName: "Arial", Paragraphs: []string{"Riverside wash plant adds capacity from the third quarter of the year"}, PlaceholderInsets: true}
	f := patterns.FitFinding{ValidationError: patterns.ValidationError{
		Path: "/slides/0/content/3",
		Code: patterns.ErrCodeTextBelowReadableMin,
		Fix:  &patterns.FixSuggestion{Kind: "reduce_text", Params: map[string]any{"actual_pt": 9.9, "min_pt": 12.0}},
	}}
	addRefusalBoxParams(&f, nil, params, 1200)
	ctx := &singlePassContext{}
	advice := ctx.refusalAdvice(f, nil)
	for _, want := range []string{"box 3.50 x 0.46in", "characters render at 9.9pt, minimum 12pt", "shorten the text to at most", "or choose a layout with a text box at least 3.5 x"} {
		if !strings.Contains(advice, want) {
			t.Errorf("advice %q lacks %q", advice, want)
		}
	}
	fits, _ := f.Fix.Params[paramFitsChars].(int)
	total, _ := f.Fix.Params[paramTextChars].(int)
	if fits <= 0 || fits >= total {
		t.Fatalf("fits_chars = %d of %d, want a proper budget", fits, total)
	}
	// The budget is honest: that many characters do read, one more word does not.
	p := params
	p.Paragraphs = []string{strings.TrimSpace(params.Paragraphs[0][:fits])}
	res, err := textfit.Calculate(p)
	if err != nil || res.Overflow || (res.FontScale > 0 && p.FontSizeHPt*res.FontScale/100000 < 1200) {
		t.Errorf("text cut to %d characters must read at 12pt: %+v err=%v", fits, res, err)
	}
	// A box that cannot read any text at its own size says so.
	tiny := params
	tiny.HeightEMU = 120000 // 9pt tall: no line of 12pt reads in it
	g := f
	g.Fix = &patterns.FixSuggestion{Kind: "reduce_text", Params: map[string]any{"actual_pt": 9.9, "min_pt": 12.0}}
	addRefusalBoxParams(&g, nil, tiny, 1200)
	if got := ctx.refusalAdvice(g, nil); !strings.Contains(got, "cannot hold readable text of any length") {
		t.Errorf("a box whose own size is under the minimum: %q", got)
	}
}
