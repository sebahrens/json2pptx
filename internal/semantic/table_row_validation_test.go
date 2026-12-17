package semantic

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestTableObjectRowsWithoutMatchingHeaders(t *testing.T) {
	const raw = `
slides:
- kind: table
  title: Open and closed cases by team
  columns: [Team, Open, Closed, Lead, Priority]
  rows:
    - [North, "41", "119", Ellis, High]
    - {content: South}
    - {content: "37"}
    - {content: Chen}
    - {content: Medium}
    - {Team: West, Open: "38"}
    - {cells: [East, "20", "140", Avery, Medium]}
    - {values: [Central, "20", "140", Avery, Medium]}
`
	ds := Check("table.yaml", []byte(raw), StrictnessWarn)
	var got int
	for _, d := range ds {
		if !strings.HasPrefix(d.Path, "slides[0].rows[") {
			continue
		}
		got++
		path := fmt.Sprintf("slides[0].rows[%d]", got)
		if d.Path != path || d.Code != diagnostics.CodeInvalidParameter || d.Severity != diagnostics.SeverityError ||
			d.Fix != nil || !strings.Contains(d.Message, "array in header order") || !strings.Contains(d.Message, "exact header labels") {
			t.Errorf("expected a non-destructive row finding at %s, got %+v", path, d)
		}
	}
	if got != 4 {
		t.Fatalf("expected one finding per unbound row, got %d: %+v", got, ds)
	}
}
