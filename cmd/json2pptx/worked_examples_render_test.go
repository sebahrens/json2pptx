package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/safeyaml"
)

// The worked decks render on shipped templates without a regression finding
// and clear the quality gate, as the playbooks do (go-slide-creator-hmjpp).
func TestWorkedExamplesRender(t *testing.T) {
	if testing.Short() {
		t.Skip("renders the worked example decks")
	}
	base, err := filepath.Abs("../../examples/semantic")
	if err != nil {
		t.Fatal(err)
	}
	for _, ex := range workedExamples {
		for _, template := range []string{"midnight-blue", "modern-template"} {
			t.Run(ex.name+"/"+template, func(t *testing.T) {
				raw, err := os.ReadFile(filepath.Join("..", "..", ex.file))
				if err != nil {
					t.Fatal(err)
				}
				var spec map[string]any
				if err := safeyaml.Unmarshal(raw, &spec); err != nil {
					t.Fatal(err)
				}
				spec["meta"].(map[string]any)["template"] = template
				out := renderDeckSpecCall(t, newTestMC(t), map[string]any{"spec": spec, "base_dir": base})
				if !out.Success || out.PptxPath == "" {
					t.Fatalf("render failed: %s %+v", out.Error, out.Diagnostics)
				}
				if out.Quality == nil || out.Quality.StructuralScore < 80 {
					t.Errorf("quality gate: %+v", out.Quality)
				}
				for _, d := range out.Diagnostics {
					for _, code := range []string{"BASELINE_MISALIGN", "EXHIBIT_TOO_SMALL", "diagram_render_failed", "TITLE_OVERFLOW"} {
						if strings.Contains(d.Code, code) {
							t.Errorf("regression: %+v", d)
						}
					}
				}
			})
		}
	}
}
