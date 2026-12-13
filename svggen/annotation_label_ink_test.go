package svggen

import (
	"regexp"
	"testing"
)

// go-slide-creator-5peeu: a reference-line label is written in an ink that
// reads on the page. The label code set the fill colour, which text never
// reads, so a pale line colour printed its label in the page text colour.
func TestReferenceLabelInkIsContrastChecked(t *testing.T) {
	data := singleBar([]any{"FY23", "FY24", "FY25"}, []any{0.84, 0.97, 1.06}, map[string]any{
		"annotations": []any{map[string]any{"kind": "reference_line", "value": 1.4, "label": "Benchmark", "color": "#F5E96B"}},
	})
	doc, err := Render(&RequestEnvelope{Type: "bar_chart", Data: data, Output: OutputSpec{Width: 640, Height: 300}})
	if err != nil {
		t.Fatal(err)
	}
	re := regexp.MustCompile(`<text[^>]*;fill:(#[0-9a-fA-F]{6})"><tspan[^>]*>Benchmark`)
	m := re.FindStringSubmatch(string(doc.Content))
	if m == nil {
		t.Fatalf("no Benchmark label with an explicit fill in the SVG")
	}
	ink := MustParseColor(m[1])
	if got := ink.ContrastWith(MustParseColor("#FFFFFF")); got < diagramInkMinimum-0.05 {
		t.Errorf("label ink %s has contrast %.2f on white, want >= %.1f", m[1], got, diagramInkMinimum)
	}
}
