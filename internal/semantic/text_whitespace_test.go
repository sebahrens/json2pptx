package semantic

import "testing"

func TestParseCollapsesAuthoredWhitespace(t *testing.T) {
	spec, ds := ParseJSON([]byte(`{"meta":{"title":"A  deck ","template":"midnight-blue"},"slides":[
	  {"kind":"title","title":"Our  purpose,  values","subtitle":"All-staff  leadership\t conference "},
	  {"kind":"pillars","title":"P","pillars":[{"title":"A  b","body":["Why   we exist","10 %"]}]},
	  {"kind":"big_statement","title":"T","statement":"First  line\n  - nested  item"}]}`))
	if ds.HasErrors() {
		t.Fatalf("parse: %v", ds)
	}
	if spec.Meta.Title != "A deck" {
		t.Errorf("meta title = %q", spec.Meta.Title)
	}
	s0 := spec.Slides[0]
	if s0.Body["title"] != "Our purpose, values" || s0.Body["subtitle"] != "All-staff leadership conference" {
		t.Errorf("title slide = %q / %q", s0.Body["title"], s0.Body["subtitle"])
	}
	p := spec.Slides[1].Body["pillars"].([]any)[0].(map[string]any)
	if p["title"] != "A b" || p["body"].([]any)[0] != "Why we exist" {
		t.Errorf("pillar = %v", p)
	}
	if got := p["body"].([]any)[1]; got != "10 %" {
		t.Errorf("a single no-break space must stay, got %q", got)
	}
	if got := spec.Slides[2].Body["statement"]; got != "First line\n  - nested item" {
		t.Errorf("multi-line text lost its indent or kept a run: %q", got)
	}
}

func TestParseKeepsSpacingOfMarkupFields(t *testing.T) {
	spec, ds := ParseJSON([]byte(`{"meta":{"title":"T"},"slides":[{"kind":"title","title":"T","image":"a  b.png"}]}`))
	if ds.HasErrors() {
		t.Fatalf("parse: %v", ds)
	}
	if got := spec.Slides[0].Body["image"]; got != "a  b.png" {
		t.Errorf("image path altered: %q", got)
	}
}
