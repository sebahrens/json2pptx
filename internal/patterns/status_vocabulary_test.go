package patterns

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A fourth neutral rating, grey, reads "not assessed": its own word and ink,
// never the worst status of an emphasised row (go-slide-creator-id8ra).
func TestStatusBoardGreyIsANeutralNotAssessedRating(t *testing.T) {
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
	table := expand(`{"columns":["A","B"],"status_labels":{"grey":"Not assessable"},"rows":[{"workstream":"X","statuses":["green","grey"]},{"workstream":"Y","statuses":["grey","grey"],"emphasis":true},{"workstream":"Z","statuses":["amber","grey"]}]}`)
	if got := table.Rows[0][2].Content; got != "● Not assessable" {
		t.Errorf("grey cell = %q, want the author's word", got)
	}
	if got, want := table.Rows[0][2].TextColor, "#6B7280"; got != want {
		t.Errorf("grey ink = %q, want the neutral status colour %s", got, want)
	}
	green := expand(`{"columns":["A"],"status_labels":{},"rows":[{"workstream":"X","statuses":["green"],"emphasis":true},{"workstream":"Y","statuses":["green"]},{"workstream":"Z","statuses":["red"]}]}`)
	grey := table.Rows[1][0].Conditional
	if grey == nil || green.Rows[0][0].Conditional == nil || grey.Fill == green.Rows[0][0].Conditional.Fill {
		t.Errorf("an all-grey emphasised row must tint grey, not green: grey=%+v green=%+v", grey, green.Rows[0][0].Conditional)
	}
	plain := expand(`{"columns":["A"],"rows":[{"workstream":"X","statuses":["grey"]},{"workstream":"Y","statuses":["green"]},{"workstream":"Z","statuses":["red"]}]}`)
	if got := plain.Rows[0][1].Content; got != "●" {
		t.Errorf("an unworded grey cell is the dot alone, got %q", got)
	}
}

// A checklist can rename its state words or drop them: the dot colour alone
// carries the state (go-slide-creator-id8ra).
func TestChecklistStateWordsCanBeRenamedOrHidden(t *testing.T) {
	out, err := expandVisual(t, "checklist", `{"state_labels":{"open":"Not assessable","done":"Verified"},"items":[{"label":"One","state":"done"},{"label":"Two","state":"open"},{"label":"Three","state":"blocked"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	// The words sit in the status column beside each label
	// (go-slide-creator-m273o), not after it behind a dash.
	for _, want := range []string{`"content":"Verified"`, `"content":"Not assessable"`, `"content":"blocked"`} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in %s", want, out)
		}
	}
	out, err = expandVisual(t, "checklist", `{"show_state_words":false,"items":[{"label":"One","state":"done"},{"label":"Two","state":"open"},{"label":"Three","state":"blocked"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, " — ") {
		t.Errorf("show_state_words:false still prints state words: %s", out)
	}
}
