package main

import (
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
)

// annotateTool fills a tool's annotations from its classification. A tool with
// no classification entry still gets a title and the conservative default
// (TestEveryRegisteredToolIsClassified keeps that set empty).
func annotateTool(tool *mcp.Tool) {
	if tool == nil {
		return
	}
	c, classified := toolClassifications()[tool.Name]

	// Read-only means "does not modify the caller's environment". A regenerable
	// preview cache does not: list_templates writes one by default and is still
	// the first call of the workflow.
	readOnly := classified && !c.MutatesState && (!c.WritesFiles || c.CacheWritesOnly)
	destructive := !classified || c.Destructive
	idempotent := classified && !c.NonIdempotent
	// The server touches its own templates and output directories; the only
	// tools that reach anything external are the ones that call a vision API.
	openWorld := c.APIKeyDependency

	tool.Annotations = mcp.ToolAnnotation{
		Title:           toolTitle(tool.Name),
		ReadOnlyHint:    &readOnly,
		DestructiveHint: &destructive,
		IdempotentHint:  &idempotent,
		OpenWorldHint:   &openWorld,
	}
}

// toolTitle renders a tool name as a short human label: "list_templates" →
// "List templates".
func toolTitle(name string) string {
	if name == "" {
		return ""
	}
	words := strings.Split(name, "_")
	for i, w := range words {
		if i == 0 && w != "" {
			words[i] = strings.ToUpper(w[:1]) + w[1:]
			continue
		}
		words[i] = toolTitleWord(w)
	}
	return strings.Join(words, " ")
}

// toolTitleWord keeps known acronyms and file types upper-cased in a title.
func toolTitleWord(w string) string {
	switch w {
	case "pptx", "svg", "json", "json2pptx", "kpi", "qa", "mcp":
		return strings.ToUpper(w)
	}
	return w
}
