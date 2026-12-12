package slides

import (
	"encoding/json"
	"testing"
)

// go-slide-creator-yuw4b: three or four described steps are a run, drawn as
// chevrons with the descriptions under them, not as a list of stacked boxes.
func TestCompileProcess_DescribedStepsDrawChevrons(t *testing.T) {
	for _, n := range []int{3, 4} {
		steps := make([]any, n)
		for i := range steps {
			steps[i] = map[string]any{"label": []string{"Intake", "Review", "Decision", "Handover"}[i], "description": "The business unit logs the request with a sponsor."}
		}
		slide, _, err := CompileProcess(Input{Title: "Process", Body: map[string]any{"steps": steps}})
		if err != nil {
			t.Fatal(err)
		}
		if slide.Pattern == nil || slide.Pattern.Name != "numbered-step-strip" {
			t.Fatalf("%d steps: pattern %+v, want numbered-step-strip", n, slide.Pattern)
		}
		var vals struct {
			Style string `json:"style"`
		}
		if err := json.Unmarshal(slide.Pattern.Values, &vals); err != nil {
			t.Fatal(err)
		}
		if vals.Style != "chevron" {
			t.Errorf("%d described steps: style %q, want chevron", n, vals.Style)
		}
	}
}
