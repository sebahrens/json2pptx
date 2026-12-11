package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"unicode"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/deckplan"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/stencil"
)

// show_stencil: discovery of a template's stencil pack (docs/STENCILS.md).
// One tool covers both jobs, listing and detail, to stay inside the tool
// profiles' budgets: without id it lists the pack, with id it returns the
// slot schema and a copy-ready slide.

func mcpShowStencilTool() mcp.Tool {
	return mcp.NewTool("show_stencil",
		mcp.WithDescription("List a template's stencils (native-shape slides); with id, show its slots and an example slide."),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaShowStencil)),
		mcp.WithString("template", mcp.Required(), mcp.Description("Template name.")),
		mcp.WithString("id", mcp.Description("Stencil id; omit to list.")),
	)
}

// outputSchemaShowStencil is show_stencil's success shape (showStencilResult).
var outputSchemaShowStencil = json.RawMessage(`{
  "type": "object",
  "properties": {
    "template": {"type": "string"},
    "stencils": {"type": "array", "items": {"type": "object"}},
    "stencil": {"type": "object"},
    "example_values": {"type": "object"},
    "deckspec_slide": {"type": "object"},
    "raw_slide": {"type": "object"},
    "note": {"type": "string"},
    "next_tool_call": {"type": "object"}
  },
  "required": ["template"]
}`)

type stencilListEntry struct {
	ID          string               `json:"id"`
	Kind        string               `json:"kind,omitempty"`
	Description string               `json:"description,omitempty"`
	Slots       int                  `json:"slots"`
	Collections []stencil.Collection `json:"collections,omitempty"`
	Valid       bool                 `json:"valid"`
	// ExampleValues is set by list_slide_kinds kinds:["stencil"], where the
	// DeckSpec profile (no show_stencil) reads a stencil's slots.
	ExampleValues map[string]any `json:"example_values,omitempty"`
}

type showStencilResult struct {
	Template string `json:"template"`
	// Stencils is set when no id was asked for.
	Stencils []stencilListEntry `json:"stencils,omitempty"`
	// Stencil, ExampleValues and the slide examples are set for one id.
	Stencil       *stencil.Info                `json:"stencil,omitempty"`
	ExampleValues map[string]any               `json:"example_values,omitempty"`
	DeckSpecSlide map[string]any               `json:"deckspec_slide,omitempty"`
	RawSlide      map[string]any               `json:"raw_slide,omitempty"`
	Note          string                       `json:"note,omitempty"`
	NextToolCall  *patterns.ToolCallSuggestion `json:"next_tool_call,omitempty"`
}

// stencilPackForTemplate loads the pack beside a named template; ok is false
// when the template cannot be resolved.
func stencilPackForTemplate(name, templatesDir string) (pack *stencil.Pack, ok bool, err error) {
	path, cleanup, rerr := resolveTemplatePath(name, templatesDir)
	if rerr != nil {
		return nil, false, nil
	}
	defer cleanup()
	pack, err = stencil.LoadTemplatePack(path)
	return pack, true, err
}

// stencilListEntries lists a pack's stencils; withExamples adds each valid
// stencil's example slot values.
func stencilListEntries(pack *stencil.Pack, withExamples bool) []stencilListEntry {
	out := []stencilListEntry{}
	for _, info := range pack.List() {
		e := stencilListEntry{
			ID: info.ID, Kind: info.Kind, Description: info.Description,
			Slots: len(info.Slots), Collections: info.Collections, Valid: info.Valid,
		}
		if withExamples && info.Valid {
			if st, ok := pack.Get(info.ID); ok {
				e.ExampleValues = st.ExampleValues()
			}
		}
		out = append(out, e)
	}
	return out
}

// addStencilsToSlideKinds answers list_slide_kinds kinds:["stencil"] with the
// named template's stencil ids and example values: the DeckSpec profile does
// not list show_stencil, and a stencil slide needs an id.
func (mc *mcpConfig) addStencilsToSlideKinds(result map[string]any, request mcp.CallToolRequest) {
	name := strings.TrimSpace(request.GetString("template", ""))
	if name == "" {
		result["stencils_note"] = "Pass template to list its stencil ids and example values."
		return
	}
	noteStencilTemplatesDir(mc.templatesDir)
	pack, resolved, err := stencilPackForTemplate(name, mc.templatesDir)
	switch {
	case !resolved || err != nil:
		result["stencils_note"] = "Template " + name + " is not registered or its stencil pack is unreadable."
	case pack == nil:
		result["stencils_note"] = "Template " + name + " has no stencil pack: use another kind."
	default:
		result["stencils"] = stencilListEntries(pack, true)
		result["stencils_note"] = "Set stencil to one id and values to its example_values shape; every slot of a kept item needs text."
	}
}

func (mc *mcpConfig) handleShowStencil(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name, err := request.RequireString("template")
	if err != nil {
		return argRequired(request, "show_stencil", "template", "string", "midnight-blue", nextCallRetry("show_stencil", "template")), nil
	}
	id, _ := request.GetArguments()["id"].(string)
	noteStencilTemplatesDir(mc.templatesDir)
	pack, resolved, err := stencilPackForTemplate(name, mc.templatesDir)
	if !resolved {
		return mcpErrorWithNext("TEMPLATE_NOT_FOUND", templateNotFoundError(name, mc.templatesDir), &patterns.ToolCallSuggestion{Tool: "list_templates", ArgsTemplate: map[string]any{}}), nil
	}
	if err != nil {
		return mcpErrorWithNext("INTERNAL", "stencil pack unreadable: "+err.Error(), nil), nil
	}
	out := showStencilResult{Template: name}
	if pack == nil {
		out.Note = "template has no stencil pack (" + stencil.PackSuffix + " beside the template)"
		out.Stencils = []stencilListEntry{}
		return stencilResult(ctx, out)
	}
	if id == "" {
		out.Stencils = stencilListEntries(pack, false)
		out.NextToolCall = &patterns.ToolCallSuggestion{Tool: "show_stencil", ArgsTemplate: map[string]any{"template": name, "id": "<stencil id>"}}
		return stencilResult(ctx, out)
	}
	st, ok := pack.Get(id)
	if !ok {
		return mcpStructuredError("INVALID_PARAMETER", "id", fmt.Sprintf("unknown stencil %q; available: %s", id, strings.Join(pack.IDs(), ", ")), nil,
			&patterns.ToolCallSuggestion{Tool: "show_stencil", ArgsTemplate: map[string]any{"template": name}}), nil
	}
	info := st.Describe()
	values := st.ExampleValues()
	out.Stencil = &info
	out.ExampleValues = values
	out.DeckSpecSlide = map[string]any{"kind": "stencil", "title": "<headline>", "stencil": id, "values": values}
	out.RawSlide = map[string]any{"layout_id": "blank-title", "content": []any{map[string]any{"placeholder_id": "title", "type": "text", "text_value": "<headline>"}},
		"stencil": map[string]any{"id": id, "values": values}}
	out.Note = "Every slot of every kept item needs text; sample text shows the capacity. A collection listed droppable accepts fewer items than count."
	if !info.Valid {
		out.Note = "stencil is invalid and cannot render: run json2pptx validate-stencils on the pack."
	}
	return stencilResult(ctx, out)
}

func stencilResult(ctx context.Context, out showStencilResult) (*mcp.CallToolResult, error) {
	res, err := api.MCPSuccessResult(ctx, out)
	if err != nil {
		return mcpErrorWithNext("INTERNAL", fmt.Sprintf("failed to marshal response: %v", err), nil), nil
	}
	return res, nil
}

// plannedSlideName is a planned slide's pattern (raw plan) or kind (DeckSpec
// plan) with its index.
type plannedSlideName struct {
	index int
	name  string
}

// planStencilHints returns the stencils of the template's pack whose kind
// hint (process, cycle, timeline, ...) is a word of the brief or part of a
// planned slide's pattern / kind name, so plan_deck can point at the
// designer's native-shape version of a planned visual. nil without a
// template, a pack or a match.
func planStencilHints(templateName, templatesDir, brief string, planned []plannedSlideName) []deckplan.StencilHint {
	if templateName == "" {
		return nil
	}
	pack, _, err := stencilPackForTemplate(templateName, templatesDir)
	if err != nil || pack == nil {
		return nil
	}
	words := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(brief), func(r rune) bool { return !unicode.IsLetter(r) }) {
		words[w] = true
	}
	var out []deckplan.StencilHint
	for _, info := range pack.List() {
		kind := strings.ToLower(info.Kind)
		if kind == "" || !info.Valid {
			continue
		}
		hint := deckplan.StencilHint{ID: info.ID, Kind: info.Kind, Description: info.Description}
		for _, p := range planned {
			if strings.Contains(strings.ToLower(p.name), kind) {
				hint.Slides = append(hint.Slides, p.index)
			}
		}
		if len(hint.Slides) == 0 && !words[kind] {
			continue
		}
		out = append(out, hint)
		if len(out) == 6 {
			break
		}
	}
	return out
}
