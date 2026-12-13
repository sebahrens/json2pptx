package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func kpiListSlide(t *testing.T) PresentationInput {
	t.Helper()
	values := []map[string]any{
		{"big": "$4.2M", "small": strings.Repeat("annual recurring revenue ", 6)},
		{"big": "31%", "small": "Gross margin"},
		{"big": "2%", "small": "Churn"},
	}
	raw, _ := json.Marshal(values)
	return PresentationInput{Template: "midnight-blue", Slides: []SlideInput{{
		LayoutID: "blank-title",
		Pattern:  &PatternInput{Name: "kpi-3up", Values: raw},
	}}}
}

func smallOf(t *testing.T, input PresentationInput, i int) string {
	t.Helper()
	var vals []map[string]any
	if err := json.Unmarshal(input.Slides[0].Pattern.Values, &vals); err != nil {
		t.Fatalf("values: %v", err)
	}
	s, _ := vals[i]["small"].(string)
	return s
}

// go-slide-creator-ody6f: replace_value reaches a value of an array-valued
// pattern by pointer.
func TestRepairReplaceValue_ArrayValuedPatternPointer(t *testing.T) {
	input := kpiListSlide(t)
	result := applyRepairFix(&input, 0, repairFixInput{Kind: "replace_value",
		Params: map[string]any{"path": "/slides/0/pattern/values/0/small", "value": "ARR"}})
	if !result.Applied {
		t.Fatalf("not applied: %s", result.Message)
	}
	if got := smallOf(t, input, 0); got != "ARR" {
		t.Errorf("small = %q, want ARR", got)
	}
	missing := applyRepairFix(&input, 0, repairFixInput{Kind: "replace_value",
		Params: map[string]any{"path": "/slides/0/pattern/values/9/small", "value": "x"}})
	if missing.Applied {
		t.Error("an index past the list must not apply")
	}
}

// go-slide-creator-f0bnw: reduce_text shortens the pattern value INPUT.max_length names.
func TestRepairReduceText_PatternValuePointer(t *testing.T) {
	input := kpiListSlide(t)
	result := applyRepairFix(&input, 0, repairFixInput{Kind: "reduce_text",
		Params: map[string]any{"max_length": 40, "path": "/slides/0/pattern/values/0/small"}})
	if !result.Applied {
		t.Fatalf("not applied: %s", result.Message)
	}
	if got := []rune(smallOf(t, input, 0)); len(got) > 40 {
		t.Errorf("small is %d chars, want <= 40", len(got))
	}
}

// go-slide-creator-ltphp: the split_at_row params table_rows_truncated emits are accepted.
func TestRepairSplitAtRow_TruncationParams(t *testing.T) {
	rows := make([]any, 0, 25)
	for i := 0; i < 25; i++ {
		rows = append(rows, []string{"a", "b"})
	}
	raw, _ := json.Marshal(map[string]any{"template": "midnight-blue", "slides": []any{map[string]any{
		"layout_id": "slideLayout2",
		"content": []any{
			map[string]any{"placeholder_id": "title", "type": "text", "text_value": "T"},
			map[string]any{"placeholder_id": "body", "type": "table", "table_value": map[string]any{"headers": []string{"A", "B"}, "rows": rows}},
		},
	}}})
	var input PresentationInput
	if err := json.Unmarshal(raw, &input); err != nil {
		t.Fatal(err)
	}
	result := applyRepairFix(&input, 0, repairFixInput{Kind: "split_at_row",
		Params: map[string]any{"hidden_rows": 12, "split_at_row": 13, "visible_rows": 13}})
	if !result.Applied {
		t.Fatalf("not applied: %s", result.Message)
	}
}
