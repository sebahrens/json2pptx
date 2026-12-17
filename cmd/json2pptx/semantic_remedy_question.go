package main

import (
	"fmt"
	"strings"
)

// sectionQuestionOps keeps a divider's authored question intact while the
// author supplies a short heading. It declines to replace a separate question.
func (rc *remedyContext) sectionQuestionOps(t *remedyTarget, path string, params map[string]any) ([]any, bool) {
	container := slideContainer(path)
	if container == "" || dottedPath(path) != container+".title" {
		return nil, false
	}
	_, raw, _ := rc.nodeAt(container)
	slide, _ := raw.(map[string]any)
	title, _ := slide["title"].(string)
	if slide["kind"] != "section" || !strings.HasSuffix(strings.TrimSpace(title), "?") {
		return nil, false
	}
	if question, exists := slide["question"]; exists && question != title {
		t.questionAdvice = " Keep both authored questions. The section already has a question field, so choose where to place the full title question before shortening the title."
		return nil, true
	}
	if t.questionAdvice == "" {
		t.questionAdvice = " Keep the full wording in the section's question field, write a short title, and check the question in the rendered divider."
	}
	pointer, _, _ := rc.nodeAt(path)
	hint := "<write a short section heading>"
	if n, ok := intFixParam(params, "max_chars"); ok && n > 0 {
		hint = fmt.Sprintf("<write a short section heading using words of at most %d characters>", n)
	}
	var ops []any
	if _, exists := slide["question"]; !exists {
		ops = append(ops, map[string]any{"op": "add", "path": siblingPointer(pointer, "question"), "value": title})
	}
	ops = append(ops, map[string]any{"op": "replace", "path": pointer, "value": hint})
	return ops, true
}
