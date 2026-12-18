package main

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
)

// A patch is offered only when every value it writes is one the author could
// apply as it stands (go-slide-creator-smnyh).
func TestPatchIsConcrete(t *testing.T) {
	replace := func(v any) []any {
		return []any{map[string]any{"op": "replace", "path": "/slides/0/title", "value": v}}
	}
	for name, ops := range map[string][]any{
		"hint":     replace("<rewrite this field to resolve INPUT.SEMANTIC_CLAIM_MISMATCH while preserving meaning>"),
		"empty":    replace(""),
		"blank":    replace("  "),
		"nested":   replace(map[string]any{"items": []any{"<the point>"}}),
		"fill":     replace("__FILL__ later"),
		"no value": {map[string]any{"op": "replace", "path": "/slides/0/title"}},
		"none":     nil,
	} {
		if patchIsConcrete(ops) {
			t.Errorf("%s: an unusable patch was called concrete", name)
		}
	}
	for name, ops := range map[string][]any{
		"scale":  {map[string]any{"op": "add", "path": "/slides/2/scale", "value": "text"}},
		"remove": {map[string]any{"op": "remove", "path": "/slides/2/detail"}},
		"move":   {map[string]any{"op": "move", "from": "/slides/2/a", "path": "/slides/2/b"}},
		"text":   replace("Cut the cost by EUR 90k"),
	} {
		if !patchIsConcrete(ops) {
			t.Errorf("%s: a complete patch was refused", name)
		}
	}
}

// A finding whose only patch is an <instruction> keeps its field and budget
// and carries no next_tool_call.
func TestRemedyOmitsATemplatePatch(t *testing.T) {
	tgt := &remedyTarget{
		code: "TITLE_NOT_ACTION", hintCode: "INPUT.TITLE_NOT_ACTION",
		raw: map[string]any{"max_chars": 60},
		ops: []any{map[string]any{"op": "replace", "path": "/slides/0/title", "value": rewriteHint("INPUT.TITLE_NOT_ACTION", map[string]any{"max_chars": 60})}}, template: true,
	}
	action, call := tgt.remedy("deck-1")
	if call != nil {
		t.Fatalf("a placeholder patch was offered as next_tool_call: %+v", call)
	}
	if action == nil || action.Action != diagnostics.ActionShortenText {
		t.Fatalf("the budget must remain on the finding, got %+v", action)
	}
	concrete := &remedyTarget{code: "X", hintCode: "X", ops: []any{map[string]any{"op": "remove", "path": "/slides/0/detail"}}}
	if _, call := concrete.remedy("deck-1"); call == nil || call.Tool != "validate_deck_spec" {
		t.Fatalf("a complete patch must still be offered, got %+v", call)
	}
}

func TestFoldAuthorCannotActCountsTheSlides(t *testing.T) {
	finding := func(id, code, path string) diagnostics.Finding {
		return diagnostics.Finding{ID: id, Code: code, Severity: diagnostics.SeverityInfo, Message: "auto-fixed low-contrast text on chrome",
			Evidence:     map[string]any{"path": path},
			NextToolCall: &patterns.ToolCallSuggestion{Tool: "describe_finding"}}
	}
	env := &diagnostics.FindingEnvelope{Findings: []diagnostics.Finding{
		finding("a", "INPUT.contrast_autofixed", "/slides/0"),
		{ID: "b", Code: "INPUT.TITLE_NOT_ACTION", Severity: diagnostics.SeverityWarning, Message: "title"},
		finding("c", "INPUT.contrast_autofixed", "/slides/3"),
		finding("d", "INPUT.contrast_autofixed", "/slides/5"),
	}}
	foldAuthorCannotAct(env)
	if len(env.Findings) != 2 {
		t.Fatalf("%d findings left, want the chrome note once and the title finding", len(env.Findings))
	}
	head := env.Findings[0]
	if head.Occurrences != 3 || len(head.Paths) != 3 || head.NextToolCall != nil {
		raw, _ := json.Marshal(head)
		t.Fatalf("folded finding = %s", raw)
	}
	if env.Findings[1].Code != "INPUT.TITLE_NOT_ACTION" {
		t.Errorf("an actionable finding was folded: %+v", env.Findings[1])
	}
}

func TestLinkedByParentRefusesATreeSplit(t *testing.T) {
	tree := []any{map[string]any{"id": "a"}, map[string]any{"id": "b", "parent": "a"}}
	if !linkedByParent(tree) {
		t.Error("a tree's nodes name their parents")
	}
	if linkedByParent([]any{map[string]any{"id": "a"}, map[string]any{"id": "b"}}) {
		t.Error("independent items are not a tree")
	}
}

// Unreadable option-matrix scores are one cause with one concrete fix: the
// matrix's scale, set once (go-slide-creator-smnyh).
func TestUnreadableMatrixScoresOfferOneScaleOp(t *testing.T) {
	data := []byte(`{"meta":{"title":"T"},"slides":[{"kind":"title","title":"T"},{"kind":"option_matrix","title":"x","criteria":["Cost"],"options":[{"name":"A","scores":["EUR 180k"]},{"name":"B","scores":["EUR 90k"]}],"scale":"harvey"}]}`)
	envelope := diagnostics.FindingEnvelope{Findings: []diagnostics.Finding{{
		Code: "INPUT.SEMANTIC_PATTERN_DEGRADED", Evidence: map[string]any{"path": "slides[1].options[0].scores[0]"},
		Remediation: &diagnostics.Remediation{Primary: &diagnostics.RemediationAction{
			Action: diagnostics.ActionReplaceValue, Params: map[string]any{"kind": "restore_visual", "from": "table-highlight", "reason": "score_unreadable", "scale": "text"},
		}},
	}}}
	newRemedyContext("deck.json", data, "deck_1").remedyEnvelope(&envelope, nil)
	call := envelope.Findings[0].NextToolCall
	if call == nil {
		t.Fatalf("no patch offered: %+v", envelope.Findings[0])
	}
	ops, _ := call.ArgsTemplate["patch"].([]any)
	if len(ops) != 1 {
		t.Fatalf("want one op for the whole matrix, got %v", ops)
	}
	op := ops[0].(map[string]any)
	if op["op"] != "add" || op["path"] != "/slides/1/scale" || op["value"] != "text" {
		t.Errorf("op = %v", op)
	}
}
