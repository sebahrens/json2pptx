package svggen

import (
	"regexp"
	"testing"
)

// go-slide-creator-m97j8 (Fable pass): a reference-line label is never bare
// text on a bar. With the benchmark below every bar there is no clear spot on
// the line inside the plot, so the plot gives up right-margin room and the label sits beside the line end (chip only if that fails); with room (a benchmark
// above the bars) it is placed clear of every bar and needs no chip.
func TestReferenceLabelNeverBareOnABar(t *testing.T) {
	cases := []struct {
		name     string
		bench    float64
		wantChip bool
	}{
		{"benchmark below every bar", 0.78, false},
		{"benchmark above every bar", 1.4, false},
	}
	chipRe := regexp.MustCompile(`fill="rgba\(255,255,255,\.9176`)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data := singleBar([]any{"FY22", "FY23", "FY24", "FY25"}, []any{0.84, 0.89, 0.97, 1.06}, map[string]any{
				"annotations": []any{map[string]any{"kind": "reference_line", "value": tc.bench, "label": "Benchmark", "style": "dashed"}},
			})
			doc, err := Render(&RequestEnvelope{Type: "bar_chart", Data: data, Output: OutputSpec{Width: 640, Height: 300}})
			if err != nil {
				t.Fatal(err)
			}
			if chip := chipRe.MatchString(string(doc.Content)); chip != tc.wantChip {
				t.Errorf("label chip drawn = %v, want %v", chip, tc.wantChip)
			}
		})
	}
}
