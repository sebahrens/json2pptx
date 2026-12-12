package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// go-slide-creator-rijnv / v3rqf: a space finding that names an executable fix
// kind names one repair_slide applies, and the finding is gone afterwards.
func applyFindingFix(t *testing.T, input *PresentationInput, f patterns.FitFinding) {
	t.Helper()
	if f.Fix == nil || !patterns.FixKindIsExecutable(f.Fix.Kind) {
		t.Fatalf("%s must carry an executable fix, got %+v", f.Code, f.Fix)
	}
	res := applyRepairFix(input, 0, repairFixInput{Kind: f.Fix.Kind, Params: f.Fix.Params})
	if !res.Applied {
		t.Fatalf("%s: %s did not apply: %s", f.Code, f.Fix.Kind, res.Message)
	}
	input.Slides[0].ShapeGrid = nil
}

func TestKPIInlineAloneSwapsToItsKPINupTwinAndTheFindingClears(t *testing.T) {
	input := geomSlides(t, `[{"layout_id":"content","pattern":{"name":"kpi-inline","values":[{"big":"$4.2M","small":"ARR"},{"big":"127%","small":"NRR"},{"big":"12d","small":"Sales cycle"}],"overrides":{"style":"tinted"}}}]`)
	fs := findingsByCode(collectGeometryFindings(input, nil, 0, 0, nil), patterns.ErrCodeSlideUnderused)
	if len(fs) != 1 {
		t.Fatalf("want one SLIDE_UNDERUSED, got %+v", fs)
	}
	if fs[0].Fix.Kind != "swap_pattern" || fs[0].Fix.Params["to"] != "kpi-3up" {
		t.Fatalf("fix = %+v, want swap_pattern to kpi-3up", fs[0].Fix)
	}
	applyFindingFix(t, input, fs[0])
	if got := input.Slides[0].Pattern.Name; got != "kpi-3up" {
		t.Fatalf("pattern = %q", got)
	}
	if after := findingsByCode(collectGeometryFindings(input, nil, 0, 0, nil), patterns.ErrCodeSlideUnderused); len(after) != 0 {
		t.Fatalf("finding survived its own fix: %+v", after)
	}
}

func TestImageTextSplitExhibitTooSmallWidensThePictureAndTheFindingClears(t *testing.T) {
	input := geomSlides(t, `[{"layout_id":"content","pattern":{"name":"image-text-split","values":{"heading":"Proof","body":"The pilot cut cycle time.","image":{"path":"proof.png"}},"overrides":{"image_width_pct":30}}}]`)
	fs := findingsByCode(collectGeometryFindings(input, nil, 0, 0, nil), patterns.ErrCodeExhibitTooSmall)
	if len(fs) != 1 {
		t.Fatalf("want one EXHIBIT_TOO_SMALL, got %+v", fs)
	}
	if fs[0].Fix.Kind != "set_image_width_pct" {
		t.Fatalf("fix = %+v, want set_image_width_pct", fs[0].Fix)
	}
	applyFindingFix(t, input, fs[0])
	if after := findingsByCode(collectGeometryFindings(input, nil, 0, 0, nil), patterns.ErrCodeExhibitTooSmall); len(after) != 0 {
		t.Fatalf("finding survived its own fix (%s): %+v", input.Slides[0].Pattern.Overrides, after)
	}
}
