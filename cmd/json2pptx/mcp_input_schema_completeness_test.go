package main

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func publishedInputSchema(t *testing.T, tool mcp.Tool) map[string]any {
	t.Helper()
	wire, err := json.Marshal(tool)
	if err != nil {
		t.Fatalf("marshal %s: %v", tool.Name, err)
	}
	var envelope struct {
		InputSchema map[string]any `json:"inputSchema"`
	}
	if err := json.Unmarshal(wire, &envelope); err != nil {
		t.Fatalf("decode %s: %v", tool.Name, err)
	}
	return envelope.InputSchema
}

func schemaProperty(t *testing.T, schema map[string]any, name string) map[string]any {
	t.Helper()
	props, _ := schema["properties"].(map[string]any)
	prop, _ := props[name].(map[string]any)
	if prop == nil {
		t.Fatalf("missing %s property in schema", name)
	}
	return prop
}

func TestSemanticToolInputSchemaChoiceAndEnums(t *testing.T) {
	for _, tool := range []mcp.Tool{mcpValidateDeckSpecTool(), mcpRenderDeckSpecTool(), mcpExplainDeckSpecTool()} {
		t.Run(tool.Name, func(t *testing.T) {
			schema := publishedInputSchema(t, tool)
			if tool.Name == "validate_deck_spec" {
				spec := schemaProperty(t, schema, "spec")
				defs, _ := spec["$defs"].(map[string]any)
				if len(defs) == 0 {
					t.Fatal("published full DeckSpec lost its definitions")
				}
			}
			patch := schemaProperty(t, schema, "patch")
			items, _ := patch["items"].(map[string]any)
			if !reflect.DeepEqual(items["required"], []any{"op", "path"}) {
				t.Errorf("patch item required = %v", items["required"])
			}
			op := schemaProperty(t, items, "op")
			if !reflect.DeepEqual(op["enum"], []any{"replace", "add", "remove", "move", "copy"}) {
				t.Errorf("patch op enum = %v", op["enum"])
			}
			if tool.Name != "explain_deck_spec" {
				strict := schemaProperty(t, schema, "strict")
				if !reflect.DeepEqual(strict["enum"], []any{"off", "warn", "strict"}) {
					t.Errorf("strict enum = %v", strict["enum"])
				}
			}
		})
	}
	compile := publishedInputSchema(t, mcpCompileDeckSpecTool())
	if !reflect.DeepEqual(schemaProperty(t, compile, "strict")["enum"], []any{"off", "warn", "strict"}) {
		t.Error("compile_deck_spec strict enum missing")
	}
	render := publishedInputSchema(t, mcpRenderDeckSpecTool())
	if !reflect.DeepEqual(schemaProperty(t, render, "output_validation")["enum"], []any{"off", "warn", "strict"}) {
		t.Error("render_deck_spec output_validation enum missing")
	}
}

func TestPublishedListAndHintItemSchemas(t *testing.T) {
	for _, tt := range []struct {
		tool mcp.Tool
		arg  string
		want string
	}{
		{mcpRepairSlideTool(), "fixes", "object"},
		{mcpRepairSlidesBatchTool(), "fixes", "object"},
		{mcpScoreDeckTool(), "slide_indices", "integer"},
		// An index or a slide id (go-slide-creator-1w3uo).
		{mcpRenderDeckThumbnailsTool(), "slide_indices", "integer|string"},
	} {
		t.Run(tt.tool.Name+"/"+tt.arg, func(t *testing.T) {
			prop := schemaProperty(t, publishedInputSchema(t, tt.tool), tt.arg)
			items, _ := prop["items"].(map[string]any)
			got := fmt.Sprint(items["type"])
			if union, ok := items["type"].([]any); ok {
				names := make([]string, len(union))
				for i, n := range union {
					names[i] = fmt.Sprint(n)
				}
				got = strings.Join(names, "|")
			}
			if got != tt.want {
				t.Errorf("%s.items.type = %v, want %s", tt.arg, items["type"], tt.want)
			}
		})
	}
	for _, tool := range []mcp.Tool{mcpRecommendPatternTool(), mcpRecommendVisualTool()} {
		hints := schemaProperty(t, publishedInputSchema(t, tool), "content_hints")
		for _, name := range []string{"item_count", "has_chart", "has_metrics", "columns", "density_hint"} {
			_ = schemaProperty(t, hints, name)
		}
		if tool.Name == "recommend_visual" {
			for _, name := range []string{"data_points", "series_count", "audience"} {
				_ = schemaProperty(t, hints, name)
			}
		}
	}
}

func TestDeckInputSchemasWithRestrictedClient(t *testing.T) {
	withToolProfile(t, toolProfileDeckSpec)
	s := newJSON2PPTXMCPServer(newTestMC(t), toolProfileDeckSpec)
	raw, _ := listToolsOverWire(t, s)
	var wire struct {
		Result struct {
			Tools []struct {
				Name        string
				InputSchema map[string]any
			}
		}
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"explain_deck_spec": true, "render_deck_spec": true, "validate_deck_spec": true, "score_deck": true}
	for _, tool := range wire.Result.Tools {
		if !want[tool.Name] {
			continue
		}
		delete(want, tool.Name)
		t.Run(tool.Name, func(t *testing.T) {
			for _, key := range []string{"oneOf", "anyOf", "allOf", "not", "if", "then", "else"} {
				if _, exists := tool.InputSchema[key]; exists {
					t.Fatalf("client rejected %s at schema root", key)
				}
			}
			fields := map[string]any{"spec": []any{"object", "string"}, "deck_id": "string"}
			if tool.Name == "score_deck" {
				fields["presentation"] = "object"
			} else {
				fields["patch"] = "array"
				fields["expected_revision"] = "integer"
				fields["restore"] = "integer"
				fields["dry_run"] = "boolean"
				fields["fork"] = "boolean"
			}
			for field, typ := range fields {
				if prop := schemaProperty(t, tool.InputSchema, field); !reflect.DeepEqual(prop["type"], typ) {
					t.Errorf("%s has type %v, want %v", field, prop["type"], typ)
				}
			}
		})
	}
	if len(want) != 0 {
		t.Fatalf("tools absent from wire listing: %v", want)
	}
}

func TestDeckInputHandlersRejectMultipleSources(t *testing.T) {
	mc := newTestMC(t)
	args := map[string]any{"spec": "slides: []", "deck_id": "test"}
	for _, handler := range []func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error){mc.handleValidateDeckSpec, mc.handleRenderDeckSpec, mc.handleExplainDeckSpec, mc.handleScoreDeck} {
		result := mustCall(t, handler, args)
		if !result.IsError || !strings.Contains(textContent(result), "AMBIGUOUS_INPUT") {
			t.Errorf("expected ambiguous-input error, got %s", textContent(result))
		}
	}
}
