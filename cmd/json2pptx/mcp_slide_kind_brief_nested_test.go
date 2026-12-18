package main

import "testing"

// smnyh: the pillars foundation takes a nested list (a level that is a row of
// cells); the brief says so before an author joins the enablers into one band.
func TestBriefStatesTheNestedFoundationList(t *testing.T) {
	r := listSlideKindBudgets(t, map[string]any{"kinds": []any{"pillars"}, "fields": []any{"brief"}})
	for _, k := range r.SlideKinds {
		if k.Kind != "pillars" {
			continue
		}
		if got, want := k.Brief["foundation"], "string | list of (string | list of string)"; got != want {
			t.Errorf("foundation brief = %q, want %q", got, want)
		}
		return
	}
	t.Fatal("no pillars entry")
}
