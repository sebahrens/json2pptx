package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sebahrens/json2pptx/internal/semantic"
)

// ---------------------------------------------------------------------------
// Argument-shape forgiveness (go-slide-creator-57uj7)
//
// First-time agents lose their first calls to argument shapes the server could
// have understood: a bare DeckSpec at the root of validate_deck_spec, a legacy
// slide-type name in list_slide_kinds, pptx_path on score_deck. The shapes
// below are rewritten before the strict check, and each rewrite is reported as
// a call-level note in the response's warnings so the agent learns the
// canonical form.
// ---------------------------------------------------------------------------

// bareDeckSpecTools take {spec | deck_id}; a DeckSpec sent as the arguments is
// wrapped into spec.
var bareDeckSpecTools = map[string]bool{
	"validate_deck_spec": true,
	"render_deck_spec":   true,
	"explain_deck_spec":  true,
}

// legacySlideKindNames maps the slide-type names of the older vocabulary (and
// of general presentation talk) to the DeckSpec kinds that now cover them.
var legacySlideKindNames = map[string][]string{
	"content":         {"plain_list", "executive_summary"},
	"bullets":         {"plain_list"},
	"bullet":          {"plain_list"},
	"text":            {"plain_list", "prose_2col"},
	"two-column":      {"prose_2col", "comparison"},
	"two_column":      {"prose_2col", "comparison"},
	"section_divider": {"section"},
	"divider":         {"section"},
	"title_slide":     {"title"},
	"cover":           {"title"},
	"chart":           {"chart_insight", "bullet_chart"},
	"chart_slide":     {"chart_insight"},
	"diagram":         {"process", "cycle", "architecture"},
	"blank":           {"big_statement"},
	"image":           {"image_hero", "image_case"},
	"photo":           {"image_hero", "photo_grid"},
	"kpi":             {"kpi_snapshot", "stat"},
	"metrics":         {"kpi_snapshot"},
	"agenda_slide":    {"agenda"},
	"summary":         {"executive_summary"},
	"conclusion":      {"closing", "next_steps"},
	"thank_you":       {"closing"},
	"qa":              {"closing"},
	"swot":            {"framework"},
	"gantt":           {"roadmap", "timeline"},
	"matrix":          {"matrix_2x2", "option_matrix"},
	"quote_slide":     {"quote"},
}

// argShapeMiddleware installs the rewrites. It runs after the alias
// middleware and before the strict check.
func argShapeMiddleware(mc *mcpConfig) server.ToolHandlerMiddleware {
	return func(next server.ToolHandlerFunc) server.ToolHandlerFunc {
		return func(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			args, ok := request.Params.Arguments.(map[string]any)
			if !ok || len(args) == 0 {
				return next(ctx, request)
			}
			rewritten, notes := reshapeArgs(mc, request.Params.Name, args)
			if len(notes) == 0 {
				return next(ctx, request)
			}
			request.Params.Arguments = rewritten
			res, err := next(ctx, request)
			if res != nil {
				addCallNotes(res, notes)
			}
			return res, err
		}
	}
}

// reshapeArgs returns args rewritten to the canonical shape of tool, with one
// note per rewrite; the original map when nothing applied.
func reshapeArgs(mc *mcpConfig, tool string, args map[string]any) (map[string]any, []string) {
	switch {
	case bareDeckSpecTools[tool]:
		return wrapBareDeckSpec(tool, args)
	case tool == "list_slide_kinds":
		return mapLegacyKindNames(args)
	case tool == "submit_visual_review":
		return reviewDeckIDToPath(mc, args)
	case tool == "score_deck":
		return scorePptxPathToDeckID(mc, args)
	}
	return args, nil
}

// wrapBareDeckSpec moves a DeckSpec sent at the root (it has slides or meta,
// and neither spec nor deck_id) into the spec argument. Every root key the tool
// declares (template, base_dir, ...) stays where it is.
func wrapBareDeckSpec(tool string, args map[string]any) (map[string]any, []string) {
	if _, ok := args["spec"]; ok {
		return args, nil
	}
	if _, ok := args["deck_id"]; ok {
		return args, nil
	}
	_, hasSlides := args["slides"]
	_, hasMeta := args["meta"]
	if !hasSlides && !hasMeta {
		return args, nil
	}
	declared := toolDeclaredArgSet(tool)
	spec := map[string]any{}
	out := map[string]any{}
	for k, v := range args {
		if declared[k] {
			out[k] = v
		} else {
			spec[k] = v
		}
	}
	out["spec"] = spec
	return out, []string{fmt.Sprintf("the DeckSpec was sent at the root of the arguments; it was wrapped into the spec argument. Send {\"spec\": {\"meta\": {...}, \"slides\": [...]}} (or a deck_id) to %s next time.", tool)}
}

// toolDeclaredArgSet is the set of argument names the tool's schema declares,
// resolved from the registered tool definitions.
func toolDeclaredArgSet(tool string) map[string]bool {
	set := map[string]bool{}
	var t mcp.Tool
	switch tool {
	case "validate_deck_spec":
		t = mcpValidateDeckSpecTool()
	case "render_deck_spec":
		t = mcpRenderDeckSpecTool()
	case "explain_deck_spec":
		t = mcpExplainDeckSpecTool()
	default:
		return set
	}
	for _, n := range declaredArgNames(t) {
		set[n] = true
	}
	return set
}

// mapLegacyKindNames replaces a legacy slide-type name in kinds with the kinds
// that cover it, so the call returns the contracts instead of an error.
func mapLegacyKindNames(args map[string]any) (map[string]any, []string) {
	raw, ok := args["kinds"].([]any)
	if !ok {
		return args, nil
	}
	known := knownSlideKindNames()
	var notes []string
	var kinds []any
	seen := map[string]bool{}
	add := func(name string) {
		if !seen[name] {
			seen[name] = true
			kinds = append(kinds, name)
		}
	}
	for _, item := range raw {
		name, isStr := item.(string)
		if !isStr || known[name] {
			if isStr {
				add(name)
			} else {
				kinds = append(kinds, item)
			}
			continue
		}
		suggestions, legacy := legacySlideKindNames[strings.ToLower(strings.TrimSpace(name))]
		if !legacy {
			kinds = append(kinds, item)
			continue
		}
		for _, s := range suggestions {
			add(s)
		}
		notes = append(notes, fmt.Sprintf("%q is not a DeckSpec kind; showing %s instead.", name, strings.Join(suggestions, ", ")))
	}
	if len(notes) == 0 {
		return args, nil
	}
	out := copyArgs(args)
	out["kinds"] = kinds
	return out, notes
}

// scorePptxPathToDeckID answers score_deck{pptx_path} for a deck this server
// rendered: the path names a stored deck's artifact, so its deck_id is used.
func scorePptxPathToDeckID(mc *mcpConfig, args map[string]any) (map[string]any, []string) {
	path, ok := args["pptx_path"].(string)
	if !ok || strings.TrimSpace(path) == "" || mc == nil || mc.deckHandles == nil {
		return args, nil
	}
	if _, has := args["deck_id"]; has {
		return args, nil
	}
	id := mc.deckHandles.FindByRenderedPptx(path)
	if id == "" {
		return args, nil
	}
	out := copyArgs(args)
	delete(out, "pptx_path")
	out["deck_id"] = id
	return out, []string{fmt.Sprintf("score_deck scores a stored deck, not a file: pptx_path %q is the artifact of deck_id %q, which was scored instead.", path, id)}
}

func copyArgs(args map[string]any) map[string]any {
	out := make(map[string]any, len(args))
	for k, v := range args {
		out[k] = v
	}
	return out
}

func knownSlideKindNames() map[string]bool {
	known := map[string]bool{}
	for _, k := range semantic.AllSlideKinds() {
		known[string(k)] = true
	}
	return known
}

// addCallNotes appends notes to the warnings of a JSON object result, in both
// its text block and its structured content. A result that is not a JSON
// object is left alone.
func addCallNotes(res *mcp.CallToolResult, notes []string) {
	for i, c := range res.Content {
		tc, ok := c.(mcp.TextContent)
		if !ok {
			continue
		}
		var doc map[string]any
		dec := json.NewDecoder(bytes.NewReader([]byte(tc.Text)))
		dec.UseNumber()
		if err := dec.Decode(&doc); err != nil || doc == nil {
			return
		}
		existing, _ := doc["warnings"].([]any)
		for _, n := range notes {
			existing = append(existing, n)
		}
		doc["warnings"] = existing
		raw, err := json.Marshal(doc)
		if err != nil {
			return
		}
		tc.Text = string(raw)
		res.Content[i] = tc
		if res.StructuredContent != nil {
			res.StructuredContent = doc
		}
		return
	}
}

// argUsageHints answers an argument an agent plausibly reaches for that a tool
// does not take, with the argument that does the job (to) and the reason. An
// empty to means no argument does it; the message still says what to do.
type argUsageHint struct {
	to      string
	message string
}

var argUsageHints = map[string]map[string]argUsageHint{
	"explain_deck_spec": {
		"strict": {message: "explain_deck_spec is read-only and has no strictness setting; pass strict to validate_deck_spec or render_deck_spec"},
	},
	"render_deck_spec": {
		"allow_validation_errors": {to: "output_validation", message: "spec errors always block a render; output_validation:\"warn\" lets a deck with output findings (text overflow) through"},
		"allow_errors":            {to: "output_validation", message: "spec errors always block a render; output_validation:\"warn\" lets a deck with output findings (text overflow) through"},
	},
	"validate_deck_spec": {
		"allow_validation_errors": {message: "validate_deck_spec only reports; it never refuses a spec, so there is nothing to allow"},
	},
}

// usageHintFor returns the hint for an unknown argument of tool.
func usageHintFor(tool, arg string) (argUsageHint, bool) {
	h, ok := argUsageHints[tool][arg]
	return h, ok
}

// reviewDeckIDToPath answers submit_visual_review{deck_id, base_dir}: the
// review is of a file, and a stored deck knows the file its last render wrote.
func reviewDeckIDToPath(mc *mcpConfig, args map[string]any) (map[string]any, []string) {
	_, hasID := args["deck_id"]
	_, hasDir := args["base_dir"]
	if !hasID && !hasDir {
		return args, nil
	}
	out := copyArgs(args)
	delete(out, "base_dir")
	var notes []string
	if id, _ := out["deck_id"].(string); id != "" {
		delete(out, "deck_id")
		if p, _ := out["pptx_path"].(string); p == "" && mc != nil && mc.deckHandles != nil {
			if h, ok := mc.deckHandles.Load(id); ok && h.RenderedPptx != "" {
				out["pptx_path"] = h.RenderedPptx
				notes = append(notes, fmt.Sprintf("submit_visual_review reviews a file: pptx_path was taken from the last render of deck_id %q.", id))
			}
		}
	}
	delete(out, "deck_id")
	notes = append(notes, "submit_visual_review takes pptx_path, not deck_id or base_dir.")
	return out, notes
}
