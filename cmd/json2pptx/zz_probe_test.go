package main

import (
	"fmt"
	"testing"
)

func TestZZProbe(t *testing.T) {
	s := strictArgsTestServer(t)
	res := callToolViaServer(t, s, "validate_deck_spec", map[string]any{"spec": map[string]any{"meta": map[string]any{"title": "x"}, "slides": []any{map[string]any{"kind": "title", "title": "Hi"}}}, "template": "midnight-blue"})
	fmt.Printf("ERR=%v\nSC=%T %.800v\nTEXT=%.600s\n", res.IsError, res.StructuredContent, res.StructuredContent, resultText(res))
}
