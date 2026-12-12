package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A status board can carry the rating word beside the dot, one rating column,
// a plain value column and an emphasised (breached) row; the older form with
// none of these keeps its dot-only cells and legend (go-slide-creator-5tmqp).
func TestStatusBoardWordsValueColumnAndEmphasis(t *testing.T) {
	p, _ := Default().Get("status-board")
	expand := func(doc string) *jsonschema.TableInput {
		t.Helper()
		values := p.NewValues()
		if err := json.Unmarshal([]byte(doc), values); err != nil {
			t.Fatal(err)
		}
		if err := p.Validate(values, nil, nil); err != nil {
			t.Fatalf("Validate: %v", err)
		}
		grid := mustExpand(t, p, ExpandContext{}, values, nil)
		return grid.Rows[0].Cells[0].Table
	}
	table := expand(`{"columns":["Rating"],"value_header":"Actual","status_labels":{"red":"Breached"},"rows":[{"workstream":"Credit","statuses":["green"],"value":"2.1 pct","emphasis":false},{"workstream":"Cyber","statuses":["red"],"value":"2 open","emphasis":true},{"workstream":"Conduct","statuses":["amber"],"value":"37"}]}`)
	if got := strings.Join(table.Headers, "|"); got != "Workstream|Actual|Rating" {
		t.Fatalf("headers = %s", got)
	}
	if got := table.Rows[1][1].Content; got != "2 open" {
		t.Fatalf("value cell = %q", got)
	}
	for i, want := range []string{"● Green", "● Breached", "● Amber"} {
		cell := table.Rows[i][2]
		if cell.Content != want || cell.TextColor == "" {
			t.Fatalf("rating cell %d = %+v, want %q with ink", i, cell, want)
		}
	}
	if table.Rows[1][0].Conditional == nil || table.Rows[0][0].Conditional != nil {
		t.Fatalf("only the emphasised row is tinted: %+v / %+v", table.Rows[1][0].Conditional, table.Rows[0][0].Conditional)
	}
	if table.MinimumFontSize < 1400 {
		t.Fatalf("worded board should set type above the 12pt floor, got %d", table.MinimumFontSize)
	}
	old := expand(`{"columns":["Scope","Delivery"],"rows":[{"workstream":"A","statuses":["green","amber"]},{"workstream":"B","statuses":["red","red"]},{"workstream":"C","statuses":["amber","green"]}]}`)
	if old.Rows[0][1].Content != "●" || old.Rows[0][1].Conditional != nil || old.MinimumFontSize < 1200 {
		t.Fatalf("existing spec must keep its cells (and the 12pt floor or more: a short board takes the next body step, go-slide-creator-yuw4b): %+v", old.Rows[0][1])
	}
}
