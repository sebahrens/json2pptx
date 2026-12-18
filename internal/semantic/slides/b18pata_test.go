package slides

import (
	"encoding/json"
	"strings"
	"testing"
)

// go-slide-creator-jy4s9: stand-in names are reported, real names are not.
func TestTeamPlaceholderNames(t *testing.T) {
	body := teamBody(person("Consultant 1", "Lead", ""), person("Maria Okafor", "Partner", ""), "Team member 2", person("TBD", "", ""))
	got := TeamPlaceholderNames(body)
	want := []string{"members[0].name", "members[2]", "members[3].name"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("placeholder paths = %v, want %v", got, want)
	}
	if got := TeamPlaceholderNames(teamBody(person("Maria Okafor", "", ""), person("Jun Park", "", ""))); len(got) != 0 {
		t.Errorf("real names flagged: %v", got)
	}
}

// go-slide-creator-y6wo8: "Name: description" strings become a label and its
// description instead of one long bold label.
func TestArchitectureSplitsNameAndDescription(t *testing.T) {
	tiers := ArchitectureTiers(map[string]any{"tiers": []any{
		"Risk governance: who oversees, decides, challenges",
		"Plain label",
		map[string]any{"label": "Risk appetite: what the board will accept"},
		map[string]any{"label": "Keep: this", "description": "stays"},
		"An unusually long opening clause of seven words: stays whole",
	}})
	if len(tiers) != 5 {
		t.Fatalf("tiers = %d, want 5", len(tiers))
	}
	if tiers[0].Label != "Risk governance" || tiers[0].Description != "who oversees, decides, challenges" {
		t.Errorf("string tier = %+v", tiers[0])
	}
	if tiers[1].Label != "Plain label" || tiers[1].Description != "" {
		t.Errorf("plain tier = %+v", tiers[1])
	}
	if tiers[2].Label != "Risk appetite" || tiers[2].Description != "what the board will accept" {
		t.Errorf("label-only object tier = %+v", tiers[2])
	}
	if tiers[3].Label != "Keep: this" || tiers[3].Description != "stays" {
		t.Errorf("tier with its own description was split: %+v", tiers[3])
	}
	if tiers[4].Description != "" {
		t.Errorf("a long clause before the colon is not a name: %+v", tiers[4])
	}
}

// go-slide-creator-y6wo8: framework: parts draws any 2-6 named parts as
// labeled rows, one per part, and degrades to bullets past the budgets.
func TestFrameworkPartsCompileToLabeledRows(t *testing.T) {
	body := map[string]any{"framework": "parts", "title": "Five elements", "parts": []any{
		map[string]any{"name": "Governance", "description": "Board sets appetite"},
		"Appetite: what the board accepts",
		map[string]any{"label": "Taxonomy", "detail": "One list of categories"},
	}}
	slide, links, err := CompileFramework(Input{Body: body, Title: "Five elements"})
	if err != nil {
		t.Fatal(err)
	}
	if slide.Pattern == nil || slide.Pattern.Name != "labeled-rows" {
		t.Fatalf("pattern = %+v, want labeled-rows", slide.Pattern)
	}
	var values struct {
		Rows []struct{ Label, Body string }
	}
	if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
		t.Fatal(err)
	}
	if len(values.Rows) != 3 || values.Rows[1].Label != "Appetite" || values.Rows[1].Body != "what the board accepts" {
		t.Errorf("rows = %+v", values.Rows)
	}
	linked := false
	for _, l := range links {
		linked = linked || strings.HasSuffix(l.SemanticPath, ".parts")
	}
	if !linked {
		t.Errorf("no source link for parts: %+v", links)
	}
	if got := FrameworkPattern(body); got != "labeled-rows" {
		t.Errorf("FrameworkPattern = %q", got)
	}

	body["parts"] = []any{map[string]any{"name": "Only", "description": "one"}}
	if FrameworkOverBudget(body) == "" {
		t.Error("one part should be over budget")
	}
	slide, _, err = CompileFramework(Input{Body: body, Title: "x"})
	if err != nil || slide.Pattern != nil {
		t.Errorf("over-budget parts should degrade to bullets, got pattern %+v err %v", slide.Pattern, err)
	}
}
