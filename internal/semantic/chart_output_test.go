package semantic

import "testing"

// go-slide-creator-lbbhn: meta.chart_output reaches the compiled deck's
// top-level chart_output, and an unknown value is refused.
func TestMetaChartOutputCarriedToCompiledDeck(t *testing.T) {
	spec, err := ParseJSON([]byte(`{"meta":{"title":"T","chart_output":"native"},"slides":[{"kind":"section","title":"S"}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	input, _, cerr := Compile(spec, CompileOptions{DefaultTemplate: "midnight-blue", OutputFilename: "out.pptx"})
	if cerr != nil {
		t.Fatalf("compile: %v", cerr)
	}
	if input.ChartOutput != "native" {
		t.Errorf("compiled ChartOutput = %q, want native", input.ChartOutput)
	}

	plain, _ := ParseJSON([]byte(`{"meta":{"title":"T"},"slides":[{"kind":"section","title":"S"}]}`))
	input, _, cerr = Compile(plain, CompileOptions{DefaultTemplate: "midnight-blue", OutputFilename: "out.pptx"})
	if cerr != nil {
		t.Fatalf("compile: %v", cerr)
	}
	if input.ChartOutput != "" {
		t.Errorf("an unset meta.chart_output leaked %q into the deck", input.ChartOutput)
	}

	bad, _ := ParseJSON([]byte(`{"meta":{"title":"T","chart_output":"vector"},"slides":[{"kind":"section","title":"S"}]}`))
	if !hasCodeAt(t, bad, "SEMANTIC_REQUIRED", "meta.chart_output") {
		t.Error("no SEMANTIC_REQUIRED at meta.chart_output for an unknown value")
	}
}
