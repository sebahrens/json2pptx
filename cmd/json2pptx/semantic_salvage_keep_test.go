package main

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// go-slide-creator-57tg0: two findings of one code at one path keep the
// blocking one, whichever comes first.
func TestSalvageKeepPrefersTheBlockingDuplicate(t *testing.T) {
	warn := diagnostics.Diagnostic{Code: "SEMANTIC_FIELD_TYPE", Path: "slides[1].unit", Severity: diagnostics.SeverityWarning, Message: "drops the wrong-typed value"}
	fail := diagnostics.Diagnostic{Code: "SEMANTIC_FIELD_TYPE", Path: "slides[1].unit", Severity: diagnostics.SeverityError, Message: "bridge unit must be a string"}
	for name, order := range map[string][]diagnostics.Diagnostic{"warning first": {warn, fail}, "error first": {fail, warn}} {
		res := &salvageResult{}
		for _, d := range order {
			res.keep(d)
		}
		if len(res.Kept) != 1 || res.Kept[0].Severity != diagnostics.SeverityError {
			t.Errorf("%s: kept %+v, want the single error", name, res.Kept)
		}
	}
}
