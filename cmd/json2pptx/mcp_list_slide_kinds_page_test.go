package main

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// go-slide-creator-rzdmr: fields:["brief"] without kinds returned 55.9 KB, every
// kind's field table. It now returns a page of kinds, names the rest and hands
// back the call for the next page; naming the kinds is unchanged.
func TestListSlideKindsBriefWithoutKindsIsPaged(t *testing.T) {
	res, err := handleListSlideKinds(context.Background(), makeRequest(map[string]any{"fields": []any{"brief"}}))
	if err != nil || res.IsError {
		t.Fatalf("list_slide_kinds failed: %v", err)
	}
	var out struct {
		SlideKinds     []slideKindListEntry `json:"slide_kinds"`
		KindsRemaining []string             `json:"kinds_remaining"`
		NextToolCall   struct {
			Tool         string         `json:"tool"`
			ArgsTemplate map[string]any `json:"args_template"`
		} `json:"next_tool_call"`
	}
	structuredInto(t, res.StructuredContent, &out)
	raw, _ := json.Marshal(res.StructuredContent)
	if len(raw) > 20*1024 {
		t.Errorf("a page of briefs is %d bytes, want at most 20 KiB", len(raw))
	}
	total := len(semantic.AllSlideKinds())
	if len(out.SlideKinds) != slideKindDetailPageSize || len(out.SlideKinds)+len(out.KindsRemaining) != total {
		t.Fatalf("page has %d kinds with %d remaining, want %d in total", len(out.SlideKinds), len(out.KindsRemaining), total)
	}
	if out.NextToolCall.Tool != "list_slide_kinds" || out.NextToolCall.ArgsTemplate["kinds"] == nil {
		t.Fatalf("no next_tool_call for the next page: %+v", out.NextToolCall)
	}
	for _, k := range out.SlideKinds {
		if k.Brief == nil {
			t.Errorf("%s: a paged entry carries no brief", k.Kind)
		}
	}

	// The next page is the call as given: it names kinds, so it is not paged again.
	var args map[string]any
	wire, _ := json.Marshal(out.NextToolCall.ArgsTemplate)
	if err := json.Unmarshal(wire, &args); err != nil {
		t.Fatal(err)
	}
	next, err := handleListSlideKinds(context.Background(), makeRequest(args))
	if err != nil || next.IsError {
		t.Fatalf("next page failed: %v", err)
	}
	var page2 struct {
		SlideKinds     []slideKindListEntry `json:"slide_kinds"`
		KindsRemaining []string             `json:"kinds_remaining"`
	}
	structuredInto(t, next.StructuredContent, &page2)
	if len(page2.SlideKinds) == 0 || page2.KindsRemaining != nil {
		t.Errorf("the named-kinds page returned %d kinds and kinds_remaining %v", len(page2.SlideKinds), page2.KindsRemaining)
	}
}
