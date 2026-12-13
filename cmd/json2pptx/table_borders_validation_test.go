package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// "vertical" and "outer" were documented border modes the renderer does not
// have; any value outside all / horizontal / none draws the full grid, and
// that is now said at validate time (go-slide-creator-ditmw).
func TestTableBordersUnknownValueIsReported(t *testing.T) {
	for _, tc := range []struct {
		borders string
		want    bool
	}{
		{"", false}, {"all", false}, {"horizontal", false}, {"none", false},
		{"vertical", true}, {"outer", true}, {"bogus", true},
	} {
		item := ContentInput{Type: "table", TableValue: &jsonschema.TableInput{
			Headers: []string{"A", "B"},
			Rows:    [][]jsonschema.TableCellInput{{{Content: "1"}, {Content: "2"}}},
			Style:   &jsonschema.TableStyleInput{Borders: tc.borders},
		}}
		var found *diagnostics.Diagnostic
		for _, d := range validateTableContent(item, 0, 0, nil, nil, nil) {
			if d.Code == diagnostics.CodeUnknownEnum {
				d := d
				found = &d
			}
		}
		if (found != nil) != tc.want {
			t.Errorf("borders %q: reported=%v, want %v", tc.borders, found != nil, tc.want)
			continue
		}
		if found != nil && (found.Severity != diagnostics.SeverityWarning || found.Fix == nil) {
			t.Errorf("borders %q: diagnostic = %+v", tc.borders, found)
		}
	}
}
