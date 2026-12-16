package semantic

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func threeColumnDeck(highlight string) string {
	return `
meta: {title: Options}
slides:
  - kind: comparison
    title: Build, buy or partner
    highlight_column: ` + highlight + `
    columns:
      - {header: Build, items: [Slow, Costly]}
      - {header: Buy, items: [Fast, Pricey]}
      - {header: Partner, items: [Mixed, Shared]}
`
}

func TestComparisonHighlightColumnOnThreeColumns(t *testing.T) {
	for _, d := range Check("c.yaml", []byte(threeColumnDeck("Buy")), StrictnessWarn) {
		if d.Path == "slides[0].highlight_column" {
			t.Errorf("a header on 3 columns was refused or ignored: %s %s", d.Code, d.Message)
		}
	}
	var got *diagnostics.Diagnostic
	for _, d := range Check("c.yaml", []byte(threeColumnDeck("Rent")), StrictnessWarn) {
		if d.Path == "slides[0].highlight_column" {
			d := d
			got = &d
		}
	}
	if got == nil || got.Code != string(diagnostics.CodeSemanticReferenceUnresolved) || !strings.Contains(got.Message, `"Buy"`) {
		t.Fatalf("an unknown header must name the choices, got %+v", got)
	}
}
