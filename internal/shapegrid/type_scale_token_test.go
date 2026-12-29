package shapegrid

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// go-slide-creator-b7qqg.15: comfortable growth filled the spare height of a
// narrow, tall row-label cell and grew a label the pattern had sized to fit
// into a mid-word break ("PRODUCTI / ON"). Growth may never push a word past
// the atomic-token share of its line.
func TestTypeScaleGrowthKeepsLabelWordsWhole(t *testing.T) {
	// A 125pt x 190pt cell: the 12pt label already uses more than the
	// atomic-token share of its ~97pt line, so growth (which the spare height
	// would otherwise push to the 14pt body cap, where PRODUCTION needs 94pt)
	// must leave it alone.
	text := `{"paragraphs":[{"content":"PRODUCTION","size":12,"bold":true}]}`
	if got := firstScaledSize(t, resolvedScaledShape(t, "comfortable", text, 125, 190)); got != 12 {
		t.Errorf("label grown to %.2fpt; want it held at 12pt", got)
	}
	// With room to spare the same label still grows, but only while it keeps
	// inside the atomic-token width.
	const widthPt, heightPt = 180.0, 190.0
	spec := resolvedScaledShape(t, "comfortable", text, widthPt, heightPt)
	got := firstScaledSize(t, spec)
	if got <= 12 {
		t.Errorf("roomy label not grown: %.2fpt", got)
	}
	tb, err := ResolveTextInput(spec.Text)
	if err != nil {
		t.Fatal(err)
	}
	insets := pptx.EffectiveTextInsets(tb, pptx.RectEmu{CX: PtToEMU(widthPt), CY: PtToEMU(heightPt)})
	allowed := float64(PtToEMU(widthPt)-insets[0]-insets[2]) * textfit.AtomicTokenWidthPct / 100
	w, err := textfit.MeasureStyledLineWidth("PRODUCTION", "Liberation Sans", got, true)
	if err != nil {
		t.Fatal(err)
	}
	if float64(w) > allowed+1 {
		t.Errorf("grown to %.2fpt: PRODUCTION is %d EMU wide, over the %.0f EMU atomic-token width", got, w, allowed)
	}
}

// A KPI value is one token even when it contains a space ("12 days").
func TestTokenGrowthCapTreatsKPIValueAsOneToken(t *testing.T) {
	width := PtToEMU(120)
	value := []scaleParagraph{{text: "12 days", fontPt: 20, role: "kpi-value", bold: true}}
	words := []scaleParagraph{{text: "12 days", fontPt: 20, role: "body", bold: true}}
	if kv, body := tokenGrowthCap(value, width, width), tokenGrowthCap(words, width, width); kv >= body {
		t.Errorf("kpi-value cap %.2f should be tighter than the per-word cap %.2f", kv, body)
	}
	// A token already wider than its line does not stop growth.
	wide := []scaleParagraph{{text: "Supercalifragilisticexpialidocious", fontPt: 30, role: "body"}}
	if c := tokenGrowthCap(wide, PtToEMU(60), PtToEMU(60)); c < 1e9 {
		t.Errorf("overflowing token capped growth at %.2f", c)
	}
}

// A word that sat inside the shape margin may not grow into it, and a heading
// with a number in it is not a display figure (go-slide-creator-jc65y).
func TestGrowthKeepsWordsInsideTheMargin(t *testing.T) {
	p := scaleParagraph{}
	if got := p.tokenLine(100, 150, 120); got != 120 {
		t.Errorf("word inside the margin: line = %v, want 120", got)
	}
	if got := p.tokenLine(130, 150, 120); got != 150 {
		t.Errorf("word wider than the margin: line = %v, want 150", got)
	}
	for text, want := range map[string]bool{"FY26 management accounts": false, "Customer churn study, Q3": false, "12 months": true, "EUR 410m": true} {
		if got := isDisplayFigure(text); got != want {
			t.Errorf("isDisplayFigure(%q) = %v, want %v", text, got, want)
		}
	}
}

// A pointed step's margin is half protected: its text rectangle already stops
// short of the point.
func TestMarginedWidthOfPointedSteps(t *testing.T) {
	tb := &pptx.TextBody{Insets: pptx.ShapeTextInsets()}
	bounds := pptx.RectEmu{CX: PtToEMU(80), CY: PtToEMU(40)}
	rect := marginedWidth("rect", bounds, tb, [4]int64{})
	for _, g := range []string{"homePlate", "chevron"} {
		if got := marginedWidth(g, bounds, tb, [4]int64{}); got != rect+pptx.ShapeTextInsetEMU {
			t.Errorf("%s: margined width %d, want %d", g, got, rect+pptx.ShapeTextInsetEMU)
		}
	}
}
