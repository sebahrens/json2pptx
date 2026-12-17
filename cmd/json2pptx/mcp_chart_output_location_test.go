package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestMisplacedChartOutputUsesDeckSetting(t *testing.T) {
	const fixture = `{
		"meta":{"title":"Pilot expansion","template":"studio-rail","source":"Operations pilot log"},
		"slides":[
			{"kind":"title","title":"Pilot expansion","subtitle":"Board decision deck"},
			{"kind":"chart_insight","id":"weekly-cases","title":"Weekly completed cases rose through the pilot",
			"chart_output":"native","chart":{"type":"bar","data":{"categories":["W1","W2","W3","W4"],
			"series":[{"name":"Completed cases","values":[42,48,51,63]}]}},"insight":"Weekly throughput rose from 42 to 63 completed cases.",
			"source":"Operations pilot log"}]}`
	for _, tc := range []struct {
		name, existing, wantOp string
		invalid, oldShape      bool
	}{
		{name: "relocate to meta", wantOp: "move"},
		{name: "original flat chart attempt", wantOp: "move", oldShape: true},
		{name: "preserve matching setting", existing: "native", wantOp: "remove"},
		{name: "preserve conflicting setting", existing: "picture"},
		{name: "invalid preference", invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			spec := decodeSpecObject(t, fixture)
			meta := spec["meta"].(map[string]any)
			slide := spec["slides"].([]any)[1].(map[string]any)
			if tc.existing != "" {
				meta["chart_output"] = tc.existing
			}
			if tc.invalid {
				slide["chart_output"] = "editable"
			}
			if tc.oldShape {
				// The round-five pilot attempt misplaced the chart data as well.
				slide["chart"] = map[string]any{
					"type": "bar", "categories": []any{"W1", "W2", "W3", "W4"},
					"series": []any{map[string]any{"name": "Completed cases", "data": []any{42, 48, 51, 63}}},
				}
			}
			initial := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
			at := slices.IndexFunc(initial.Findings, func(f diagnostics.Finding) bool {
				return f.Path != nil && *f.Path == "/slides/1/chart_output"
			})
			if at < 0 {
				t.Fatalf("no finding on misplaced chart_output: %+v", initial.Findings)
			}
			finding := initial.Findings[at]
			if !strings.Contains(finding.Message, "meta.chart_output") || !strings.Contains(finding.Message, "deck-wide") {
				t.Errorf("missing deck-wide guidance: %q", finding.Message)
			}
			call := finding.NextToolCall
			if tc.wantOp == "" {
				if finding.PatchVerified || (call != nil && call.ArgsTemplate["patch"] != nil) {
					t.Fatalf("must leave the authored preference for review, got %+v", call)
				}
				return
			}
			if !finding.PatchVerified || call == nil || call.Tool != "validate_deck_spec" {
				t.Fatalf("expected verified validation patch, got %+v", finding)
			}
			ops, _ := call.ArgsTemplate["patch"].([]any)
			if len(ops) != 1 {
				t.Fatalf("expected one safe operation, got %+v", ops)
			}
			op, _ := ops[0].(map[string]any)
			if op["op"] != tc.wantOp {
				t.Fatalf("patch = %+v, want %s", op, tc.wantOp)
			}
			if tc.wantOp == "move" && (op["path"] != "/meta/chart_output" || op["from"] != "/slides/weekly-cases/chart_output") {
				t.Fatalf("expected movement from the slide to meta.chart_output, got %+v", op)
			}
			revised := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, call.ArgsTemplate))
			if slices.ContainsFunc(revised.Findings, func(f diagnostics.Finding) bool {
				return f.Path != nil && *f.Path == "/slides/1/chart_output"
			}) {
				t.Fatal("suggested patch did not clear the misplaced field")
			}
			if tc.name == "relocate to meta" {
				rendered := renderDeckSpec(t, mc, map[string]any{"deck_id": revised.DeckID})
				if rendered.Template != "studio-rail" || !strings.Contains(readZipText(t, rendered.PptxPath, "ppt/slides/slide2.xml"), "<c:chart") {
					t.Fatal("patch did not preserve the authored template and editable chart preference")
				}
			}
		})
	}
}
