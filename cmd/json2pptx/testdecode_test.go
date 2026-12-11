package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

// firstText is the text of a tool result's first content block. It panics, as
// the inline type assertion it replaces did, when the block is not text.
func firstText(res *mcp.CallToolResult) string {
	return res.Content[0].(mcp.TextContent).Text
}

// structuredBytes is a tool result's StructuredContent re-encoded as JSON.
func structuredBytes(t *testing.T, res *mcp.CallToolResult) []byte {
	t.Helper()
	b, err := json.Marshal(res.StructuredContent)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	return b
}

// structuredText is a tool result's structured content as JSON text.
func structuredText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	return string(structuredBytes(t, res))
}

func structuredJSON(t *testing.T, res *mcp.CallToolResult, v any) {
	t.Helper()
	if res == nil || res.IsError {
		t.Fatalf("unexpected tool error: %+v", res)
	}
	text := firstText(res)
	if err := json.Unmarshal([]byte(text), v); err != nil {
		t.Fatalf("failed to parse response: %v", err)
	}
}

func mcpResultText(result *mcp.CallToolResult) (string, bool) {
	if result == nil || len(result.Content) == 0 {
		return "", false
	}
	tc, ok := result.Content[0].(mcp.TextContent)
	if !ok {
		return "", false
	}
	return tc.Text, true
}

// structuredInto re-encodes a tool result's StructuredContent into v.
func structuredInto(t *testing.T, sc any, v any) {
	t.Helper()
	b, err := json.Marshal(sc)
	if err != nil {
		t.Fatalf("marshal StructuredContent: %v", err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("unmarshal StructuredContent into %T: %v", v, err)
	}
}

func resultText(res *mcp.CallToolResult) string {
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	if res.StructuredContent != nil {
		if raw, err := json.Marshal(res.StructuredContent); err == nil {
			b.Write(raw)
		}
	}
	return b.String()
}

// textContent extracts the text from the first MCP content block.
func textContent(result *mcp.CallToolResult) string {
	for _, c := range result.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			return tc.Text
		}
	}
	return ""
}
