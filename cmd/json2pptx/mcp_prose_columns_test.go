package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestFlatProseColumnsRepairPreservesHandoverText(t *testing.T) {
	const left = "Before handing over an unresolved case, the outgoing lead records what the customer reported, which checks have already been completed, and what the team promised to do next. The receiving lead reads the record back and confirms who will call the customer."
	const right = "When an urgent case arrives after the local team has gone offline, the duty lead checks the shared record before contacting the customer. If recovery cannot be verified, the case stays open until a named person accepts the next action and confirms the callback window."
	wantColumns := []any{
		map[string]any{"heading": "Day shift", "paragraphs": []any{left}},
		map[string]any{"heading": "Night shift", "paragraphs": []any{right}},
	}
	for _, name := range []string{"complete", "existing columns", "partial"} {
		t.Run(name, func(t *testing.T) {
			mc := newTestMC(t, withDeckHandles())
			slide := map[string]any{"id": "s10", "kind": "prose_2col", "title": "Shift handover protocols", "source": "Operations register",
				"left_title": "Day shift", "left_body": left, "right_title": "Night shift", "right_body": right}
			switch name {
			case "existing columns":
				slide["columns"] = wantColumns
			case "partial":
				delete(slide, "right_body")
			}
			spec := map[string]any{"meta": map[string]any{"title": "Service Recovery Review", "template": "studio-rail"}, "slides": []any{slide}}
			result := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, map[string]any{"spec": spec}))
			var repair map[string]any
			count := 0
			for _, f := range result.Findings {
				if f.Code != "INPUT.SEMANTIC_UNKNOWN_FIELD" || f.Path == nil ||
					(!strings.HasPrefix(*f.Path, "/slides/0/left_") && !strings.HasPrefix(*f.Path, "/slides/0/right_")) {
					continue
				}
				count++
				if f.NextToolCall == nil || f.NextToolCall.ArgsTemplate["patch"] == nil {
					continue
				}
				if name != "complete" {
					t.Fatalf("must preserve existing or partial content, got %+v", f.NextToolCall)
				}
				ops, _ := f.NextToolCall.ArgsTemplate["patch"].([]any)
				if len(ops) != 5 || !f.PatchVerified {
					t.Fatalf("expected a verified migration, got %+v", f)
				}
				add, _ := ops[0].(map[string]any)
				if add["op"] != "add" || add["path"] != "/slides/s10/columns" || !reflect.DeepEqual(add["value"], wantColumns) {
					t.Fatalf("migration changed prose or target: %+v", add)
				}
				repair = f.NextToolCall.ArgsTemplate
			}
			if count == 0 || (name == "complete" && repair == nil) {
				t.Fatalf("missing diagnosis or migration: %+v", result.Findings)
			}
			if repair != nil {
				revised := deckSpecEnvelope(t, mustCall(t, mc.handleValidateDeckSpec, repair))
				if !revised.OK {
					t.Fatalf("migrated slide failed validation: %+v", revised.Findings)
				}
			}
		})
	}
}
