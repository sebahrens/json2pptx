package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

// jbu6e: a finding about the template's own chrome is true of every call on a
// deck, so it is reported once per deck_id and counted afterwards.
func TestTemplateChromeContrastNoteIsReportedOncePerDeck(t *testing.T) {
	mc := newTestMC(t, withDeckHandles())
	id := mc.deckHandles.Save(&deckHandle{Spec: []byte(`{"meta":{"title":"T"},"slides":[]}`), Filename: "d.json"})
	if id == "" {
		t.Fatal("no deck handle stored")
	}
	chrome := "auto-fixed low-contrast text on chrome: #5A2111 → #FFF8F3 (on #1A0F0B, ratio 1.5 → 17.9)"
	envelope := func() diagnostics.FindingEnvelope {
		return diagnostics.FindingEnvelope{
			Summary: "2 infos",
			Findings: []diagnostics.Finding{
				{Code: "INPUT.contrast_autofixed", Severity: diagnostics.SeverityInfo, Message: chrome},
				{Code: "INPUT.contrast_autofixed", Severity: diagnostics.SeverityInfo, Message: "auto-fixed low-contrast text on shape_grid: #FFFFFF → #000000 (on #D4463A, ratio 4.4 → 4.7)"},
			},
		}
	}

	first := envelope()
	if n := mc.quietRepeatedFindings(id, &first); n != 0 || len(first.Findings) != 2 {
		t.Fatalf("the first report must show everything: dropped %d, left %d", n, len(first.Findings))
	}
	second := envelope()
	n := mc.quietRepeatedFindings(id, &second)
	if n != 1 || len(second.Findings) != 1 || strings.Contains(second.Findings[0].Message, " on chrome: ") {
		t.Fatalf("the chrome note repeated: dropped %d, left %+v", n, second.Findings)
	}
	if second.Summary != "1 info" {
		t.Errorf("summary = %q, want %q", second.Summary, "1 info")
	}
	if !strings.Contains(repeatedNotesWarning(n), "1 template-chrome contrast note") {
		t.Errorf("count line = %q", repeatedNotesWarning(n))
	}
	// A note about the author's own shape grid is theirs to act on: always shown.
	if second.Findings[0].Message == "" || !strings.Contains(second.Findings[0].Message, "shape_grid") {
		t.Errorf("an authored-element contrast note was dropped: %+v", second.Findings)
	}
	// Another deck starts afresh, and a call with nothing stored repeats nothing.
	other := mc.deckHandles.Save(&deckHandle{Spec: []byte(`{"meta":{"title":"U"},"slides":[]}`), Filename: "e.json"})
	fresh := envelope()
	if n := mc.quietRepeatedFindings(other, &fresh); n != 0 {
		t.Errorf("a different deck_id dropped %d notes", n)
	}
	unstored := envelope()
	if n := mc.quietRepeatedFindings("", &unstored); n != 0 || len(unstored.Findings) != 2 {
		t.Errorf("a dry run dropped %d notes", n)
	}
}
