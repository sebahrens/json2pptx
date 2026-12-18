package main

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
)

func TestSectionQuestionTitleRemedy(t *testing.T) {
	const question = "Who will take responsibility when a customer calls back after the original response team has finished its shift?"
	for _, tc := range []struct {
		name, existing string
		wantOps        int
	}{
		{name: "move full question into empty field", wantOps: 2},
		{name: "question already preserved", existing: `,"question":"` + question + `"`, wantOps: 1},
		{name: "different existing question", existing: `,"question":"What is the escalation policy?"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(`{"meta":{"title":"Service recovery review","template":"studio-rail"},"slides":[{"kind":"section","title":"` + question + `"` + tc.existing + `}]}`)
			envelope := diagnostics.FindingEnvelope{Findings: []diagnostics.Finding{{
				Code: "FIT.TITLE_TRUNCATED", Evidence: map[string]any{"path": "slides[0].title"},
				Remediation: &diagnostics.Remediation{Primary: &diagnostics.RemediationAction{
					Action: diagnostics.ActionShortenText, Params: map[string]any{"max_chars": 13},
				}},
			}}}
			rc := newRemedyContext("deck.json", data, "deck_1")
			rc.remedyEnvelope(&envelope, nil)
			f := envelope.Findings[0]
			if tc.wantOps == 0 {
				if f.NextToolCall != nil || !strings.Contains(f.Message, "already has a question field") {
					t.Fatalf("conflict should require a manual edit: %+v", f)
				}
				return
			}
			// The patch ends in a title the author has to write, so it is not
			// offered as a call (go-slide-creator-smnyh); the advice names the
			// question to keep.
			if f.NextToolCall != nil || f.PatchVerified || !strings.Contains(f.Message, "full wording") {
				t.Fatalf("expected advice to keep the question and no placeholder patch: %+v", f)
			}
			ops := sectionQuestionPatchForTest(t, rc)
			if len(ops) != tc.wantOps || !patchIsTemplate(ops) {
				t.Fatalf("unexpected patch: %+v", ops)
			}
			titleOp := ops[len(ops)-1].(map[string]any)
			if titleOp["op"] != "replace" || titleOp["path"] != "/slides/0/title" {
				t.Fatalf("expected a title rewrite template: %+v", titleOp)
			}
			titleOp["value"] = "Handoff"
			patched, ok := rc.applyOps(ops)
			if !ok {
				t.Fatalf("invalid patch: %+v", ops)
			}
			got, _ := pointerNodeAt(patched, "/slides/0/question")
			if got != question {
				t.Fatalf("patch lost the original question: %q", got)
			}
		})
	}
}

// sectionQuestionPatchForTest is the patch the section-question remedy plans
// for the slide-0 title of its data.
func sectionQuestionPatchForTest(t *testing.T, rc *remedyContext) []any {
	t.Helper()
	target := &remedyTarget{code: "TITLE_TRUNCATED", hintCode: "FIT.TITLE_TRUNCATED", path: "slides[0].title", raw: map[string]any{"max_chars": 13}}
	ops, applies := rc.sectionQuestionOps(target, "slides[0].title", target.raw)
	if !applies {
		t.Fatal("the section-question remedy does not apply")
	}
	return ops
}
