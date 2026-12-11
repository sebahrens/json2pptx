package main

import (
	"encoding/json"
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
