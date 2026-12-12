package fitfindings

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
)

// go-slide-creator-rijnv: VERTICAL_IMBALANCE on a pattern slide names the edit
// that removes it; with nothing to edit it stays advisory.
func TestSupportingBandAloneOnASlideCarriesTheSwapToItsFullSlideTwin(t *testing.T) {
	safe := pptx.RectEmu{X: 0, Y: 1000000, CX: 9000000, CY: 5000000}
	ink := []pptx.RectEmu{{X: 0, Y: 1000000, CX: 9000000, CY: 1200000}}
	slide := &deckinput.SlideInput{}
	for compact, full := range map[string]string{"process-flow-compact": "process-flow", "before-after-compact": "before-after"} {
		f := lowerBandFinding(ink, safe, slide, 0, compact)
		if f == nil || f.Fix == nil || f.Fix.Kind != "swap_pattern" || f.Fix.Params["to"] != full {
			t.Errorf("%s: fix = %+v, want swap_pattern to %s", compact, f, full)
		}
	}
	// kpi-inline changes the values' shape: no mechanical swap, advisory stays.
	if f := lowerBandFinding(ink, safe, slide, 0, "kpi-inline"); f == nil || f.Fix.Kind != "add_detail_or_resize" {
		t.Errorf("kpi-inline keeps the advisory fix: %+v", f)
	}
}

func TestKPIInlineTwinFollowsTheCellCountAndTranslatesTheStyle(t *testing.T) {
	p := &deckinput.PatternInput{Name: "kpi-inline", Values: []byte(`[{"big":"1","small":"a"},{"big":"2","small":"b"},{"big":"3","small":"c"},{"big":"4","small":"d"}]`), Overrides: []byte(`{"style":"tinted","big_size":40}`)}
	to, ovr, ok := kpiNupTwin(p)
	if !ok || to != "kpi-4up" || ovr["style"] != "tiles" || ovr["big_size"] != float64(40) {
		t.Errorf("twin = %q %v %v", to, ovr, ok)
	}
	p.Overrides = []byte(`{"style":"solid"}`)
	if _, ovr, _ := kpiNupTwin(p); len(ovr) != 0 {
		t.Errorf("solid has no kpi-Nup name and is dropped: %v", ovr)
	}
	p.Values = []byte(`[{"big":"1","small":"a"}]`)
	if _, _, ok := kpiNupTwin(p); ok {
		t.Error("one cell has no kpi-Nup twin")
	}
}

func TestVerticalImbalanceCarriesAnExecutableFixForAPatternSlide(t *testing.T) {
	safe := pptx.RectEmu{X: 0, Y: 1000000, CX: 9000000, CY: 5000000}
	// A block in the top fifth: a 3in band empty beneath it.
	ink := []pptx.RectEmu{{X: 0, Y: 1000000, CX: 9000000, CY: 1000000}}

	slide := &deckinput.SlideInput{Pattern: &deckinput.PatternInput{Name: "card-grid"}}
	f := CheckVerticalImbalance(ink, safe, slide, 0, "card-grid", 0)
	if f == nil {
		t.Fatal("expected VERTICAL_IMBALANCE")
	}
	if f.Fix == nil || f.Fix.Kind != "set_vertical_align" || f.Fix.Params["align"] != "center" {
		t.Fatalf("fix = %+v, want set_vertical_align align=center", f.Fix)
	}
	if !patterns.FixKindIsExecutable(f.Fix.Kind) {
		t.Errorf("%s must be a registered executable kind", f.Fix.Kind)
	}

	centred := &deckinput.SlideInput{Pattern: &deckinput.PatternInput{Name: "card-grid", VerticalAlign: "center"}}
	if f := CheckVerticalImbalance(ink, safe, centred, 0, "card-grid", 0); f == nil || f.Fix.Kind != "add_detail_or_resize" {
		t.Errorf("a block already centred has no placement edit left: %+v", f)
	}
	raw := &deckinput.SlideInput{}
	if f := CheckVerticalImbalance(ink, safe, raw, 0, "", 0); f == nil || f.Fix.Kind != "add_detail_or_resize" {
		t.Errorf("a raw grid keeps the advisory fix: %+v", f)
	}
}
