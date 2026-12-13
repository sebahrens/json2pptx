package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

func prose2ColFindings(t *testing.T, template, columns string) string {
	t.Helper()
	dir := t.TempDir()
	deck := `{"template":"` + template + `","type_scale":"presentation","slides":[{"layout_id":"blank-title","content":[{"placeholder_id":"title","type":"text","text_value":"Demand shifted to managed services"}],"pattern":{"name":"prose-2col","values":{"columns":` + columns + `}}}]}`
	input, report := filepath.Join(dir, "in.json"), filepath.Join(dir, "r.json")
	if err := os.WriteFile(input, []byte(deck), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runJSONModeDeck(jsonModeRun{JSONPath: input, JSONOutputPath: report, TemplatesDir: testutil.TemplatesDir(), OutputDir: dir, StrictFit: "off", OutputValidation: "strict", Options: generationOptions{FitReport: true, VerboseFit: true}}); err != nil {
		t.Fatal(err)
	}
	out, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// TestProse2ColPresentationScaleOutcome covers go-slide-creator-iw8fg: the
// presentation-scale step to 18pt fills the frame when the copy is a column's
// worth, and a slide of two sentences, which no type size fills, is still
// reported as underused instead of the size step being taken for a fix.
func TestProse2ColPresentationScaleOutcome(t *testing.T) {
	t.Parallel()
	sparse := `[{"heading":"What changed","paragraphs":["Demand has shifted toward managed services."]},{"heading":"What follows","paragraphs":["Build delivery capacity before adding new markets."]}]`
	full := `[{"heading":"What changed","paragraphs":["Demand has shifted toward managed services across every region we serve, led by the largest accounts.","Renewal rates for the managed tier now exceed the product tier by nine points.","Three competitors have announced similar bundles for the coming year."]},{"heading":"What follows","paragraphs":["Build delivery capacity before adding new markets, starting with the two regions that carry most of the demand.","Hire the first twelve engineers this quarter and move the pricing review forward.","Report progress against the renewal target at every monthly review."]}]`
	for _, tpl := range []string{"midnight-blue", "modern-template"} {
		if got := prose2ColFindings(t, tpl, sparse); !strings.Contains(got, "SLIDE_UNDERUSED") {
			t.Errorf("%s: two sentences cover a fifth of the slide at any size; the underused finding must stay", tpl)
		}
		got := prose2ColFindings(t, tpl, full)
		for _, code := range []string{"SLIDE_UNDERUSED", "EXHIBIT_FLOATING"} {
			if strings.Contains(got, code) {
				t.Errorf("%s: a column's worth of prose at the presentation step still raises %s", tpl, code)
			}
		}
	}
}
