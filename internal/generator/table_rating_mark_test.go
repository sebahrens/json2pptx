package generator

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-73kyc: a coloured rating dot is set larger than its words,
// without making the row taller.
func TestRatingDotIsDrawnLargerThanItsWords(t *testing.T) {
	config := TableRenderConfig{DefaultSize: 1400}
	got := generateDataCellContent(types.TableCell{Content: "● Amber", TextColor: "#AD6700"}, false, config, 1)
	for _, want := range []string{`sz="2100"`, `<a:t>●</a:t>`, `sz="1400"`, `<a:t> Amber</a:t>`, `<a:spcPts val="1680"/>`} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %s in %s", want, got)
		}
	}
	plain := generateDataCellContent(types.TableCell{Content: "● note"}, false, config, 1)
	if strings.Contains(plain, `sz="2100"`) {
		t.Errorf("an uncoloured bullet is not a rating mark: %s", plain)
	}
}
