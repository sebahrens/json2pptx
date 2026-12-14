package main

import (
	"context"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// templateFontGate keeps the template font_map layer coherent for one MCP tool
// call. The measurer resolves a family through a process-wide alias table
// (fontcache.SetTemplateAliases, installed by analyzeAndInstallFonts), and a
// resolved face is cached by family name, so two renders of templates with
// different font_map entries cannot interleave: the second analysis would
// replace the first's layer mid-measurement (go-slide-creator-syp2x). Threading
// the layer through every measuring call site (textfit, shapegrid, patterns,
// svggen) is a far larger change, so a tool call holds the gate from its first
// analysis to its last measurement and calls on different templates run one
// after the other. Calls within one request are unaffected: the gate is taken
// once, at the tool boundary, never by the analysis itself.
var templateFontGate sync.Mutex

// withTemplateFontGate runs handler holding templateFontGate.
func withTemplateFontGate(handler server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		templateFontGate.Lock()
		defer templateFontGate.Unlock()
		return handler(ctx, req)
	}
}
