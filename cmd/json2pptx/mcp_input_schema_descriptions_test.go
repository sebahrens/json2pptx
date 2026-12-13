package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// go-slide-creator-frjks: the raw fields the generate_presentation description
// no longer names are explained by get_input_schema.
func TestInputSchemaExplainsTheRawFieldsToolTextDropped(t *testing.T) {
	result, err := handleGetInputSchema(context.Background(), makeRequest(map[string]any{}))
	if err != nil || result.IsError {
		t.Fatalf("get_input_schema: %v %v", err, result)
	}
	var resp inputSchemaResponse
	if err := json.Unmarshal([]byte(firstText(result)), &resp); err != nil {
		t.Fatal(err)
	}
	defs, _ := resp.Schema["$defs"].(map[string]any)
	for _, tc := range []struct{ typ, field, want string }{
		{"SlideInput", "transition", "fade"},
		{"SlideInput", "transition_speed", "fast"},
		{"SlideInput", "build", "bullets"},
		{"ShapeGridInput", "col_gap", "overrides gap"},
		{"ShapeGridInput", "row_gap", "overrides gap"},
		{"ShapeGridInput", "vertical_align", "auto (top when"},
		{"GridCellInput", "inset_top", "pulled in"},
		{"ShapeSpecInput", "text", "inset_left"},
		{"PresentationInput", "accent_strategy", "section-keyed"},
	} {
		def, _ := defs[tc.typ].(map[string]any)
		props, _ := def["properties"].(map[string]any)
		prop, _ := props[tc.field].(map[string]any)
		if desc, _ := prop["description"].(string); !strings.Contains(desc, tc.want) {
			t.Errorf("%s.%s description = %q, want it to say %q", tc.typ, tc.field, desc, tc.want)
		}
	}
}
