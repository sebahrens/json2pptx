package patterns

import (
	"encoding/json"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"strings"
	"testing"
)

func TestNextStepsValidate(t *testing.T) {
	p := &nextSteps{}
	ok := &NextStepsValues{Actions: []NextStepsAction{{Action: "A"}, {Action: "B", Owner: "COO", Date: "Oct"}}}
	if err := p.Validate(ok, nil, nil); err != nil {
		t.Fatalf("valid payload: %v", err)
	}
	for name, v := range map[string]*NextStepsValues{
		"one action":    {Actions: []NextStepsAction{{Action: "A"}}},
		"seven actions": {Actions: make([]NextStepsAction, 7)},
		"empty action":  {Actions: []NextStepsAction{{Action: "A"}, {Owner: "COO"}}},
		"long owner":    {Actions: []NextStepsAction{{Action: "A"}, {Action: "B", Owner: strings.Repeat("x", nextStepsOwnerMax+1)}}},
		"six decisions": {Actions: []NextStepsAction{{Action: "A"}, {Action: "B"}}, Decisions: []string{"a", "b", "c", "d", "e", "f"}},
		"long decision": {Actions: []NextStepsAction{{Action: "A"}, {Action: "B"}}, Decisions: []string{strings.Repeat("x", nextStepsDecisionMax+1)}},
	} {
		if err := p.Validate(v, nil, nil); err == nil {
			t.Errorf("%s: want a validation error", name)
		}
	}
}

// TestNextStepsDecisionLed pins the decision-led composition
// (go-slide-creator-v1yc5): up to five decisions are the numbered rows, each a
// bold title over a supporting line with no owner or date column, and the
// actions are a band beneath; actions are optional.
func TestNextStepsDecisionLed(t *testing.T) {
	p := &nextSteps{}
	ovr := &NextStepsOverrides{Lead: "decisions"}
	vals := &NextStepsValues{
		Decisions:       []string{"Approve the operating model", "Fund the hub", "Appoint the lead", "Confirm the appetite"},
		DecisionDetails: []string{"One owner per service line", "Phase one only"},
		Actions:         []NextStepsAction{{Action: "Circulate the paper"}},
	}
	if err := p.Validate(vals, ovr, nil); err != nil {
		t.Fatalf("four decisions and one action: %v", err)
	}
	if err := p.Validate(&NextStepsValues{Decisions: []string{"a", "b", "c", "d", "e"}}, ovr, nil); err != nil {
		t.Fatalf("five decisions alone: %v", err)
	}
	if err := p.Validate(&NextStepsValues{Actions: []NextStepsAction{{Action: "A"}, {Action: "B"}}}, ovr, nil); err == nil {
		t.Error("lead decisions without decisions must fail")
	}
	if err := p.Validate(vals, nil, nil); err == nil {
		t.Error("one action without lead decisions must fail (2-6 actions)")
	}
	grid, err := p.Expand(ExpandContext{}, vals, ovr, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Decision-led: the label row and four cards (three gaps between them)
	// come first, then the action table (header, rule, row).
	if len(grid.Rows) != 1+4+3+1+1+2 {
		t.Fatalf("rows = %d", len(grid.Rows))
	}
	var cols []float64
	if err := json.Unmarshal(grid.Columns, &cols); err != nil || len(cols) != 2 {
		t.Fatalf("columns = %s, want number/text (no owner or date)", grid.Columns)
	}
	text := string(grid.Rows[1].Cells[1].Shape.Text)
	if !strings.Contains(text, "Approve the operating model") || !strings.Contains(text, "One owner per service line") {
		t.Errorf("first card = %s, want title and supporting line", text)
	}
	if size := maxTextSize(t, grid.Rows[1].Cells[1].Shape.Text); size < 18 {
		t.Errorf("decision card set at %vpt, want 18pt or more", size)
	}
	if table := string(grid.Rows[len(grid.Rows)-1].Cells[1].Shape.Text); !strings.Contains(table, "Circulate the paper") {
		t.Errorf("last row = %s, want the action", table)
	}
}

// The labels rename the visible headers and an empty one hides it
// (go-slide-creator-8n3ai).
func TestNextStepsLabelsRenameAndHide(t *testing.T) {
	p := &nextSteps{}
	str := func(s string) *string { return &s }
	vals := p.ExemplarValues().(*NextStepsValues)
	render := func(dec, act *string) string {
		v := *vals
		v.DecisionsLabel, v.ActionsLabel = dec, act
		return mustJSON(t, mustExpand(t, p, ExpandContext{}, &v, nil))
	}
	if g := render(nil, nil); !strings.Contains(g, "Decisions requested") || !strings.Contains(g, "Next actions") {
		t.Errorf("default labels missing: %s", g)
	}
	if g := render(str("The ask"), str("Plan")); !strings.Contains(g, "The ask") || !strings.Contains(g, "Plan") || strings.Contains(g, "Decisions requested") {
		t.Errorf("renamed labels not drawn: %s", g)
	}
	if g := render(str(""), str("")); strings.Contains(g, "Decisions requested") || strings.Contains(g, "Next actions") {
		t.Errorf("empty labels must hide the headers: %s", g)
	}
}

// TestNextStepsLayout pins design review C6 (go-slide-creator-7lzdh): numbered
// rows (action · owner · date) under a header, 0.5pt rules, no tiles, and a
// decisions band with a left accent rule — no outline, no fill.
func TestNextStepsLayout(t *testing.T) {
	grid, err := (&nextSteps{}).Expand(ExpandContext{}, (&nextSteps{}).ExemplarValues(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cols []float64
	if err := json.Unmarshal(grid.Columns, &cols); err != nil || len(cols) != 4 {
		t.Fatalf("columns = %s, want number/action/owner/date", grid.Columns)
	}
	// Actions-led: header, (rule, row) x3, a gap, the label row and two cards
	// with the gap between them.
	if len(grid.Rows) != 1+2*3+1+1+2+1 {
		t.Fatalf("rows = %d", len(grid.Rows))
	}
	for i := 1; i <= 5; i += 2 {
		if grid.Rows[i].MaxHeight != nextStepsRulePt {
			t.Errorf("row %d is not a 0.5pt rule", i)
		}
	}
	for _, c := range grid.Rows[2].Cells {
		if string(c.Shape.Fill) != `"none"` {
			t.Errorf("action cell fill = %s, want none", c.Shape.Fill)
		}
	}
	// The decisions are numbered cards in a 5% tint, set at 18pt or more.
	card := grid.Rows[len(grid.Rows)-1].Cells
	if len(card) != 2 || card[1].ColSpan != 3 || string(card[1].Shape.Fill) == `"none"` {
		t.Fatalf("decision card = %+v, want a tinted numeral and a tinted text spanning the table", card)
	}
	if size := maxTextSize(t, card[1].Shape.Text); size < scaleLeadPt {
		t.Errorf("decision card at %vpt, want at least %vpt", size, scaleLeadPt)
	}
	if !strings.Contains(string(card[1].Shape.Text), "Nominate an executive sponsor") {
		t.Errorf("card text = %s", card[1].Shape.Text)
	}
	label := grid.Rows[len(grid.Rows)-4].Cells[0].Shape.Text
	if !strings.Contains(string(label), "Decisions requested") {
		t.Errorf("label row = %s", label)
	}
}

func TestNextStepsDropsEmptyColumns(t *testing.T) {
	grid, err := (&nextSteps{}).Expand(ExpandContext{}, &NextStepsValues{Actions: []NextStepsAction{{Action: "A", Date: "Oct"}, {Action: "B"}}}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var cols []float64
	if err := json.Unmarshal(grid.Columns, &cols); err != nil || len(cols) != 3 {
		t.Fatalf("columns = %s, want number/action/date (no owner column)", grid.Columns)
	}
	if last := grid.Rows[len(grid.Rows)-1]; len(last.Cells) != 3 {
		t.Errorf("no decisions: the last row should be an action row, got %d cells", len(last.Cells))
	}
}

// The owner column holds its longest label on one line with room for a
// renderer's wider face (go-slide-creator-bhoo3). "Executive committee"
// filled the fixed 22% column of a narrow content area: one line here, two in
// a face 12% wider, in a row one line tall — the cell a renderer shrinks
// alone. The column widens for it, short owners keep 22%, and a label too
// long for the 30% cap leaves the column alone and gets a row for its wrap.
func TestNextStepsOwnerColumnHoldsItsLongestLabel(t *testing.T) {
	ctx := areaCtx(824, 325) // a narrow 824 x 325pt content area
	ownerPct := func(owners ...string) (float64, []float64) {
		t.Helper()
		vals := &NextStepsValues{}
		for _, o := range owners {
			vals.Actions = append(vals.Actions, NextStepsAction{Action: "Approve the budget", Owner: o, Date: "15 Oct"})
		}
		lay := layoutNextSteps(ctx, vals, &NextStepsOverrides{})
		return lay.cols[lay.ownerCol], lay.rowPt
	}
	short, shortRows := ownerPct("CRO", "CEO")
	if short != nextStepsOwnerPct {
		t.Errorf("short owners: column = %.0f%%, want the %.0f%% base", short, nextStepsOwnerPct)
	}
	if shortRows[0] != shortRows[1] {
		t.Errorf("short owners: rows of %.0fpt and %.0fpt, want one height", shortRows[0], shortRows[1])
	}
	const long = "Executive committee chair"
	ownerText := nextStepsOwnerCell(long, 14, 0).Shape.Text
	if labelHoldsLine(ctx.themeFonts(), ownerText, 824*nextStepsOwnerPct/100) {
		t.Fatalf("%q holds its line in the %.0f%% column: the probe no longer exercises the widening", long, nextStepsOwnerPct)
	}
	wide, _ := ownerPct(long, "CEO")
	if wide <= nextStepsOwnerPct || wide > nextStepsOwnerMaxPct {
		t.Errorf("a long owner: column = %.0f%%, want it widened within %.0f–%.0f%%", wide, nextStepsOwnerPct, nextStepsOwnerMaxPct)
	}
	if !labelHoldsLine(ctx.themeFonts(), ownerText, 824*wide/100) {
		t.Errorf("the widened %.0f%% column does not hold %q on one line with the render slack", wide, long)
	}
	capped, cappedRows := ownerPct("Group executive committee chairs", "CEO")
	if capped != nextStepsOwnerPct {
		t.Errorf("a label past the cap: column = %.0f%%, want the %.0f%% base", capped, nextStepsOwnerPct)
	}
	if cappedRows[0] <= cappedRows[1] {
		t.Errorf("a label past the cap wraps: its row (%.0fpt) should be taller than a one-line row (%.0fpt)", cappedRows[0], cappedRows[1])
	}
}

func TestNextStepsSingleDecisionAndActionUseCompactBlocks(t *testing.T) {
	p := &nextSteps{}
	vals := &NextStepsValues{
		Decisions: []string{"Approve expansion to two sites"},
		Actions:   []NextStepsAction{{Action: "Run the next pilot", Owner: "Jordan Lee", Date: "15 March"}},
	}
	grid, err := p.Expand(ExpandContext{}, vals, &NextStepsOverrides{Lead: "decisions"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(grid.Rows) != 2 || len(grid.Rows[0].Cells) != 1 || len(grid.Rows[1].Cells) != 1 {
		t.Fatalf("expected two full-width blocks: %+v", grid.Rows)
	}
	decision := string(grid.Rows[0].Cells[0].Shape.Text)
	action := string(grid.Rows[1].Cells[0].Shape.Text)
	for _, want := range []string{"Approve expansion to two sites", `"size":28`} {
		if !strings.Contains(decision, want) {
			t.Errorf("decision block missing %q: %s", want, decision)
		}
	}
	for _, want := range []string{"Run the next pilot", "Jordan Lee · 15 March", `"size":18`, `"size":14`} {
		if !strings.Contains(action, want) {
			t.Errorf("action block missing %q: %s", want, action)
		}
	}
}

// An owner that wraps keeps its column's full margins, so it starts under the
// header: the column widens to hold its longest word (go-slide-creator-lhfc0).
func TestNextStepsOwnerWordKeepsColumnMargins(t *testing.T) {
	ctx := themeCtx()
	owners := []string{"CIO / Procurement", "Head of Data Platform"}
	const areaW = 424.0
	cell := func(s string) *jsonschema.GridCellInput { return nextStepsOwnerCell(s, scaleSubheadPt, 0) }
	pct := nextStepsMetaColPct(ctx, areaW, nextStepsOwnerPct, nextStepsOwnerMaxPct, owners, cell)
	if !wordKeepsMargins(ctx.themeFonts(), cell("Procurement").Shape.Text, areaW*pct/100) {
		t.Errorf("owner column %v%% narrows the margins of \"Procurement\"", pct)
	}
	if wordKeepsMargins(ctx.themeFonts(), cell("Procurement").Shape.Text, 80) {
		t.Error("an 80pt column cannot keep full margins around \"Procurement\"")
	}
}
