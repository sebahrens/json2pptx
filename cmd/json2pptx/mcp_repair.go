package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textdist"
	"github.com/sebahrens/json2pptx/internal/visualqa"
)

// --- Response types ---

// repairSlideOutput is the top-level response for repair_slide.
type repairSlideOutput struct {
	PatchedDeck             json.RawMessage `json:"patched_deck,omitempty"`
	DeckID                  string          `json:"deck_id,omitempty"`
	ChangedSlides           *[]int          `json:"changed_slides,omitempty"`
	SourceDeckID            string          `json:"source_deck_id,omitempty"`
	SemanticSourceUnchanged bool            `json:"semantic_source_unchanged,omitempty"`
	AppliedFixes            []appliedFix    `json:"applied_fixes"`
	Revision                string          `json:"revision"`
	// Findings is the FindingEnvelope of residual post-patch fit findings for
	// the repaired slide. It is always present (never omitted) so an agent can
	// branch on findings.ok deterministically; findings.findings[] is empty
	// when the patch left no residual issues. This replaces the legacy
	// new_findings []FitFinding array — see docs/AGENT_DIAGNOSTICS.md.
	Findings diagnostics.FindingEnvelope `json:"findings"`
}

// appliedFix reports whether a single fix directive was successfully applied.
type appliedFix struct {
	Kind    string `json:"kind"`
	Applied bool   `json:"applied"`
	Message string `json:"message,omitempty"`

	// Code is a machine-readable error code populated on non-applied results
	// (e.g. "kind_not_supported"). Empty on success.
	Code string `json:"code,omitempty"`

	// SupportedKinds is the full list of fix kinds the engine accepts. Populated
	// when Code is "kind_not_supported" or "advisory_fix_kind" so agents can
	// recover without a separate get_capabilities round-trip.
	SupportedKinds []string `json:"supported_kinds,omitempty"`

	// Alternatives are executable fix kinds that address the same defect as a
	// registered advisory kind. Populated only when Code ==
	// "advisory_fix_kind" (go-slide-creator-ui4c).
	Alternatives []string `json:"alternatives,omitempty"`

	// DidYouMean names a close registered kind for an unknown spelling, or the
	// kind that can reach a target when this one cannot (wrong_kind_for_target).
	DidYouMean string `json:"did_you_mean,omitempty"`

	// NextToolCall is a machine-readable suggestion for the agent to recover
	// from a non-applied result (e.g. call get_capabilities to discover the
	// current vocabulary). Omitted when there is no actionable next step.
	NextToolCall *patterns.ToolCallSuggestion `json:"next_tool_call,omitempty"`
}

// repairFixInput is one fix directive from the caller.
type repairFixInput struct {
	Kind   string         `json:"kind"`
	Params map[string]any `json:"params,omitempty"`
}

// --- Tool definition ---

func mcpRepairSlideTool() mcp.Tool {
	return withPresentationOrDeckIDChoice(mcp.NewTool("repair_slide",
		mcp.WithDescription(`Apply Fix.Kind directives to one 0-based slide in a raw presentation or stored deck_id. A raw deck_id repair updates the stored raw deck; a DeckSpec deck_id compiles read-only and never edits the semantic source.

Returns applied_fixes and post-patch findings. Stateless and DeckSpec-sourced calls return patched_deck. Raw-handle calls return deck_id + changed_slides instead; request return_deck:true to include patched_deck.

Fixes accept optional path (RFC 6901 JSON Pointer) to target an element; otherwise the first match is used.

Executable kinds: `+strings.Join(repairFixKinds(), ", ")+`. Each kind's params: get_capabilities sections:["vocabularies"] → repair_fix_kind_params.

Non-applied outcomes: an unknown kind returns kind_not_supported and supported_kinds, with next_tool_call get_capabilities{sections:["vocabularies"]} — or, with did_you_mean, repair_slide retrying the corrected kind; a registered advisory kind returns advisory_fix_kind with guidance and executable alternatives — follow those; do not retry the same kind.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaRepairSlide)),
		mcp.WithObject("presentation",
			mcp.Description(`Full presentation definition. Same schema as generate_presentation.`),
			mcp.Properties(map[string]any{
				"template": map[string]any{"type": "string", "description": "Template name"},
				"slides":   map[string]any{"type": "array", "description": "Array of slide definitions", "items": map[string]any{"type": "object"}},
			}),
		),
		mcp.WithString("deck_id", mcp.Description("Stored raw presentation or DeckSpec handle, alternative to presentation. A raw handle is updated in place and normally returns only changed_slides; a DeckSpec handle is compiled read-only and returns a patched raw deck.")),
		mcp.WithBoolean("return_deck", mcp.Description("With a raw deck_id, include the full patched_deck in the response. Default false to keep one-slide revisions small; stateless and DeckSpec-sourced calls always return the deck.")),
		mcp.WithNumber("slide_index",
			mcp.Description("0-based index of the rendered slide to repair: a finding's slide_number - 1."),
			mcp.Required(),
		),
		mcp.WithString("expected_revision", mcp.Description("Optional revision precondition: the `revision` string from the response that produced these fixes (a repair plan, or a prior repair_slide response). A stale revision rejects the mutation.")),
		mcp.WithArray("fixes",
			mcp.Description(`Array of fix directives: [{"kind":"reduce_text","params":{"max_items":5}}, ...]. Each directive has a "kind" (string) and optional "params" (object).`),
			mcp.Required(),
			mcp.Items(map[string]any{"type": "object", "required": []string{"kind"}, "additionalProperties": false,
				"properties": map[string]any{"kind": map[string]any{"type": "string"}, "params": map[string]any{"type": "object"}}}),
		),
	))
}

// --- Handler ---

func (mc *mcpConfig) handleRepairSlide(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	jsonStr, sourceDeckID, paramErr := mc.presentationForTool("repair_slide", request)
	if paramErr != nil {
		return paramErr, nil
	}

	// Parse the deck.
	var input PresentationInput
	if err := strictUnmarshalJSON([]byte(jsonStr), &input); err != nil {
		return argInvalidJSON("presentation", fmt.Sprintf("invalid JSON: %v", err), "object", nil, nil), nil
	}
	applyDefaults(&input)
	if structDiags := expandStructureForRepair(&input); len(structDiags) > 0 {
		return api.MCPDiagnosticsError(structDiags), nil
	}
	currentRevision := presentationRevision(&input)
	if expected, err := request.RequireString("expected_revision"); err == nil && expected != "" && expected != currentRevision {
		return argInvalidValue("repair_slide", "STALE_REVISION", "expected_revision", fmt.Sprintf("stale revision: got %s, current is %s", expected, currentRevision), "string", currentRevision, nil), nil
	}

	// Validate required fields.
	if errResult := validateRepairBoundary(&input); errResult != nil {
		return errResult, nil
	}

	// Extract slide_index.
	slideIdx, err := extractSlideIndex(request, len(input.Slides))
	if err != nil {
		return argInvalidValue("repair_slide", "INVALID_PARAMETER", "slide_index", err.Error(), "integer", 0, nil), nil
	}

	// Extract fixes array.
	fixes, err := extractFixes(request)
	if err != nil {
		return argInvalidValue("repair_slide", "INVALID_PARAMETER", "fixes", err.Error(), "array", []any{map[string]any{"kind": "reduce_text"}}, nil), nil
	}
	if len(fixes) == 0 {
		return argRequired(request, "repair_slide", "fixes", "array", []any{map[string]any{"kind": "reduce_text", "params": map[string]any{"max_items": 5}}}, nil), nil
	}

	// Apply each fix to the target slide. A path a fix carries may be the
	// authored pointer a finding reported or the engine's locator; the fix
	// code works on the locator.
	originalSlideCount := len(input.Slides)
	authored := newAuthoredPaths(&input)
	var applied []appliedFix
	for _, fix := range fixes {
		fix.Params = authored.enginePathParams(fix.Params, slideIdx)
		result := applyRepairFix(&input, slideIdx, fix)
		applied = append(applied, result)
	}
	// The patched deck is the expanded slide list (a split_slide entry has
	// become its pages), so that list is what the findings below address.
	deckinput.ClearSlideOrigins(input.Slides)

	// Resolve template for post-patch fit findings.
	var newFindings []patterns.FitFinding
	templatePath, templateCleanup, err := resolveTemplatePath(input.Template, mc.templatesDir)
	if err == nil {
		defer templateCleanup()
		reader, err := template.OpenTemplate(templatePath)
		if err == nil {
			defer func() { _ = reader.Close() }()
			layouts, err := template.ParseLayouts(reader)
			if err == nil {
				slideWidth, slideHeight := template.ParseSlideDimensions(reader)
				theme := template.ParseTheme(reader)
				allFindings := collectFitFindings(&input, layouts, slideWidth, slideHeight, &theme)
				// Splits emit contiguous sibling pages. Include every emitted
				// page, not just the first, but exclude unaffected deck siblings.
				newFindings = authored.fitFindings(filterFindingsForRepairPages(allFindings, slideIdx, len(input.Slides)-originalSlideCount+1))
			}
		}
	}

	// Marshal the patched deck.
	patchedJSON, err := json.Marshal(input)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal patched deck: %v", err)), nil
	}

	output := repairSlideOutput{
		SourceDeckID: sourceDeckID,
		AppliedFixes: applied,
		Revision:     presentationRevision(&input),
		Findings: diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{
			Subcommand:  "repair_slide",
			Template:    input.Template,
			InputSHA256: diagnostics.ComputeInputSHA256([]byte(jsonStr)),
		}, diagnostics.FromFitFindings(newFindings)),
	}
	returnDeck, _ := request.GetArguments()["return_deck"].(bool)
	if sourceDeckID != "" {
		source, ok := mc.deckHandles.Load(sourceDeckID)
		if !ok {
			return argInvalidValue("repair_slide", "STALE_REVISION", "deck_id", "the source deck expired during repair; resend the presentation", "string", sourceDeckID, nil), nil
		}
		if source.RawPresentation != nil {
			changed := changedSlideIndices(source, patchedJSON)
			output.ChangedSlides = &changed
			var remembered bool
			output.DeckID, remembered = mc.rememberRawDeck(sourceDeckID, []byte(jsonStr), patchedJSON)
			if !remembered {
				return argInvalidValue("repair_slide", "STALE_REVISION", "deck_id", "the stored raw deck changed or expired during repair; retry with its current revision", "string", sourceDeckID, nil), nil
			}
			if returnDeck {
				output.PatchedDeck = patchedJSON
			}
		} else {
			output.SemanticSourceUnchanged = true
			output.PatchedDeck = patchedJSON
		}
	} else {
		output.PatchedDeck = patchedJSON
	}

	retryDeck := output.DeckID
	if retryDeck == "" && output.SemanticSourceUnchanged {
		retryDeck = sourceDeckID
	}
	retargetDidYouMeanRetries(output.AppliedFixes, fixes, slideIdx, retryDeck)

	return mcpOK(ctx, output)
}

// --- Fix application ---

// applyRepairFix applies a single fix directive to the input, returning the result.
func applyRepairFix(input *PresentationInput, slideIdx int, fix repairFixInput) appliedFix {
	if kind, ok := repairKinds[fix.Kind]; ok {
		return kind.apply(input, slideIdx, fix)
	}
	return unappliedFix(fix.Kind)
}

// unappliedFix explains a kind applyRepairFix did not handle. A registered
// advisory kind is not a caller mistake — findings legitimately emit it — so it
// answers with the kind's guidance and the executable kinds that address the
// same defect, instead of the bare "kind_not_supported" that stalled the
// documented repair loop (go-slide-creator-ui4c).
func unappliedFix(kind string) appliedFix {
	out := appliedFix{
		Kind:           kind,
		Applied:        false,
		Code:           "kind_not_supported",
		Message:        fmt.Sprintf("fix kind %q is not supported", kind),
		SupportedKinds: repairFixKinds(),
		NextToolCall: &patterns.ToolCallSuggestion{
			Tool:         "get_capabilities",
			ArgsTemplate: map[string]any{"sections": []string{"vocabularies"}},
		},
	}
	if info, ok := patterns.FixKind(kind); ok && info.Class == patterns.FixClassAdvisory {
		out.Code = "advisory_fix_kind"
		out.Message = info.Guidance
		out.Alternatives = info.Alternatives
	} else if match, _ := textdist.Within(strings.ToLower(kind), patterns.AllFixKinds(), 4); match != "" {
		out.DidYouMean = match
		out.Message += fmt.Sprintf("; did you mean %q?", match)
		// A likely typo is fixed by retrying with the corrected kind, not by
		// reading the vocabulary (go-slide-creator-z3pbp).
		out.NextToolCall = &patterns.ToolCallSuggestion{
			Tool:         "repair_slide",
			ArgsTemplate: map[string]any{"fixes": []any{map[string]any{"kind": match}}},
		}
	}
	return out
}

// retargetDidYouMeanRetries completes an unknown-kind retry suggestion with the
// call's own slide, deck and params, so it replays verbatim.
func retargetDidYouMeanRetries(applied []appliedFix, fixes []repairFixInput, slideIdx int, deckID string) {
	for i := range applied {
		a := &applied[i]
		if a.DidYouMean == "" || a.NextToolCall == nil || a.NextToolCall.Tool != "repair_slide" || i >= len(fixes) {
			continue
		}
		fix := map[string]any{"kind": a.DidYouMean}
		if len(fixes[i].Params) > 0 {
			fix["params"] = fixes[i].Params
		}
		args := map[string]any{"slide_index": slideIdx, "fixes": []any{fix}}
		if deckID != "" {
			args["deck_id"] = deckID
		} else {
			args["presentation"] = "<the same presentation>"
		}
		a.NextToolCall = &patterns.ToolCallSuggestion{Tool: "repair_slide", ArgsTemplate: args}
	}
}

// applySwapLayout changes the slide's layout_id.
func applySwapLayout(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	layoutID := stringParam(params, "layout_id", "")
	if layoutID == "" {
		return appliedFix{Kind: "swap_layout", Applied: false, Message: "layout_id parameter is required"}
	}

	input.Slides[slideIdx].LayoutID = layoutID
	return appliedFix{Kind: "swap_layout", Applied: true}
}

// applyUseOneOf replaces a specific field value on the slide.
func applyUseOneOf(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	value := stringParam(params, "value", "")

	if value == "" {
		return appliedFix{Kind: "use_one_of", Applied: false, Message: "value parameter is required"}
	}

	slide := &input.Slides[slideIdx]

	// Handle common paths.
	switch path {
	case "layout_id":
		slide.LayoutID = value
		return appliedFix{Kind: "use_one_of", Applied: true}
	case "transition":
		slide.Transition = value
		return appliedFix{Kind: "use_one_of", Applied: true}
	case "transition_speed":
		slide.TransitionSpeed = value
		return appliedFix{Kind: "use_one_of", Applied: true}
	case "build":
		slide.Build = value
		return appliedFix{Kind: "use_one_of", Applied: true}
	default:
		// For content-level paths, try to match placeholder_id.type
		for i := range slide.Content {
			ci := &slide.Content[i]
			if path == fmt.Sprintf("content[%d].type", i) || path == ci.PlaceholderID+".type" {
				ci.Type = value
				return appliedFix{Kind: "use_one_of", Applied: true}
			}
		}
		return appliedFix{Kind: "use_one_of", Applied: false, Message: fmt.Sprintf("path %q not recognized for slide-level use_one_of", path)}
	}
}

// contentMatchesPath reports whether a content item at the given slide/content
// index matches the provided JSON Pointer path. Matches by placeholder name
// (e.g. "/slides/0/content/body") or by array index (e.g. "/slides/0/content/1").
func contentMatchesPath(slideIdx, contentIdx int, placeholderID, path string) bool {
	// Match by placeholder name.
	if path == slidepath.Content(slideIdx, placeholderID) {
		return true
	}
	// Match by array index.
	if path == slidepath.ContentIndex(slideIdx, contentIdx) {
		return true
	}
	// Also match if path is a sub-path (e.g. "/slides/0/content/body/text").
	byName := slidepath.Content(slideIdx, placeholderID)
	if slidepath.HasPrefix(path, byName) {
		return true
	}
	return slidepath.HasPrefix(path, slidepath.ContentIndex(slideIdx, contentIdx))
}

// applyAutofixVisual accepts a visual QA finding and applies the first
// successful fix from the category's mapped fix kinds. The params must include
// "category" (the visual QA finding category). Additional params are forwarded
// to the underlying fix kind handler.
func applyAutofixVisual(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	category := stringParam(params, "category", "")
	if category == "" {
		return appliedFix{Kind: "autofix_visual", Applied: false, Message: "category parameter is required (visual QA finding category)"}
	}

	candidates := visualqa.SuggestedFixesForCategory(category)
	if len(candidates) == 0 {
		return appliedFix{Kind: "autofix_visual", Applied: false, Message: fmt.Sprintf("no repair mapping for visual QA category %q", category)}
	}

	// Try each candidate fix kind in order until one succeeds.
	for _, candidate := range candidates {
		// Merge candidate params with caller-supplied params (caller wins).
		mergedParams := make(map[string]any)
		for k, v := range candidate.Params {
			mergedParams[k] = v
		}
		for k, v := range params {
			if k == "category" {
				continue // don't forward the category itself
			}
			mergedParams[k] = v
		}

		result := applyRepairFix(input, slideIdx, repairFixInput{
			Kind:   candidate.Kind,
			Params: mergedParams,
		})
		if result.Applied {
			return appliedFix{
				Kind:    "autofix_visual",
				Applied: true,
				Message: fmt.Sprintf("applied %s for %s category", candidate.Kind, category),
			}
		}
	}

	return appliedFix{
		Kind:    "autofix_visual",
		Applied: false,
		Message: fmt.Sprintf("none of the candidate fixes %v succeeded for category %q", fixKindNames(candidates), category),
	}
}

// fixKindNames extracts the kind names from a slice of SuggestedFix.
func fixKindNames(fixes []visualqa.SuggestedFix) []string {
	names := make([]string, len(fixes))
	for i, f := range fixes {
		names[i] = f.Kind
	}
	return names
}

// --- Helpers ---

// expandStructureForRepair turns a deck authored with structure into the
// slides it renders, for a tool that edits one rendered slide and returns the
// expanded deck (go-slide-creator-tfnk7): the cover, agenda, dividers and
// section slides become the deck's slides — slide_index counts them — and the
// block is dropped, since a deck carries structure or slides, not both. The
// slides keep their origin, so a path a fix carries may still name
// /structure/sections/0/slides/1/….
func expandStructureForRepair(input *PresentationInput) []diagnostics.Diagnostic {
	if input.Structure == nil {
		return nil
	}
	if ds := applyStructureExpansion(input); len(ds) > 0 {
		return ds
	}
	input.Structure = nil
	return nil
}

// validateRepairBoundary checks required fields for repair_slide.
func validateRepairBoundary(input *PresentationInput) *mcp.CallToolResult {
	var diags []diagnostics.Diagnostic
	if input.Template == "" {
		diags = append(diags, diagnostics.Diagnostic{
			Code: "REQUIRED", Path: "/template", Message: "template is required",
			Severity: diagnostics.SeverityError,
		})
	}
	if len(input.Slides) == 0 {
		diags = append(diags, diagnostics.Diagnostic{
			Code: "REQUIRED", Path: "/slides", Message: "at least one slide is required",
			Severity: diagnostics.SeverityError,
		})
	}
	if diagnostics.HasErrors(diags) {
		return api.MCPDiagnosticsError(diags)
	}
	return nil
}

// extractSlideIndex extracts and validates the slide_index parameter.
func extractSlideIndex(request mcp.CallToolRequest, slideCount int) (int, error) {
	args := request.GetArguments()
	raw, ok := args["slide_index"]
	if !ok {
		return 0, fmt.Errorf("slide_index is required")
	}

	// MCP passes numbers as float64.
	var idx int
	switch v := raw.(type) {
	case float64:
		idx = int(v)
	case json.Number:
		i, err := v.Int64()
		if err != nil {
			return 0, fmt.Errorf("slide_index must be an integer, got %v", raw)
		}
		idx = int(i)
	default:
		return 0, fmt.Errorf("slide_index must be a number, got %T", raw)
	}

	if idx < 0 || idx >= slideCount {
		return 0, fmt.Errorf("slide_index %d out of range (deck has %d slides, valid range 0-%d)", idx, slideCount, slideCount-1)
	}
	return idx, nil
}

// extractFixes extracts the fixes array from the request.
func extractFixes(request mcp.CallToolRequest) ([]repairFixInput, error) {
	args := request.GetArguments()
	raw, ok := args["fixes"]
	if !ok {
		return nil, fmt.Errorf("fixes is required")
	}

	// Re-marshal and unmarshal to handle the various shapes MCP might send.
	data, err := json.Marshal(raw)
	if err != nil {
		return nil, fmt.Errorf("fixes: %w", err)
	}

	var fixes []repairFixInput
	if err := json.Unmarshal(data, &fixes); err != nil {
		return nil, fmt.Errorf("fixes must be an array of {kind, params?} objects: %w", err)
	}

	return fixes, nil
}

// filterFindingsForSlide returns findings whose path references the given slide index.
func filterFindingsForSlide(findings []patterns.FitFinding, slideIdx int) []patterns.FitFinding {
	prefix := slidepath.Slide(slideIdx)
	var filtered []patterns.FitFinding
	for _, f := range findings {
		if slidepath.HasPrefix(f.Path, prefix) {
			filtered = append(filtered, f)
		}
	}
	return filtered
}

func filterFindingsForRepairPages(findings []patterns.FitFinding, first, count int) []patterns.FitFinding {
	var filtered []patterns.FitFinding
	for _, finding := range findings {
		index := slidepath.SlideIndex(finding.Path)
		if index >= first && index < first+count {
			filtered = append(filtered, finding)
		}
	}
	return filtered
}

// intParam extracts an integer parameter (0 when absent).
func intParam(params map[string]any, key string) int {
	return anyToInt(params[key], 0)
}

// stringParam extracts a string parameter with a default.
func stringParam(params map[string]any, key string, defaultVal string) string {
	if params == nil {
		return defaultVal
	}
	if v, ok := params[key].(string); ok {
		return v
	}
	return defaultVal
}

// setValueAtPath writes a string at a path produced by findValueStrings.
func setValueAtPath(root any, path string, value string) bool {
	segs := splitValuePath(path)
	cur := root
	for i, seg := range segs {
		last := i == len(segs)-1
		if idx, isIdx := seg.index(); isIdx {
			list, ok := cur.([]any)
			if !ok || idx < 0 || idx >= len(list) {
				return false
			}
			if last {
				list[idx] = value
				return true
			}
			cur = list[idx]
			continue
		}
		m, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		if last {
			m[seg.key] = value
			return true
		}
		cur = m[seg.key]
	}
	return false
}

// valuePathSeg is one segment of a pattern-values path: a map key or a list index.
type valuePathSeg struct {
	key   string
	idx   int
	isIdx bool
}

func (s valuePathSeg) index() (int, bool) { return s.idx, s.isIdx }

// splitValuePath parses "cells[2].label" into its segments.
func splitValuePath(path string) []valuePathSeg {
	var out []valuePathSeg
	for _, part := range strings.Split(path, ".") {
		for part != "" {
			open := strings.IndexByte(part, '[')
			if open < 0 {
				out = append(out, valuePathSeg{key: part})
				break
			}
			if open > 0 {
				out = append(out, valuePathSeg{key: part[:open]})
			}
			closeIdx := strings.IndexByte(part[open:], ']')
			if closeIdx < 0 {
				break
			}
			n := 0
			for _, c := range part[open+1 : open+closeIdx] {
				if c < '0' || c > '9' {
					n = -1
					break
				}
				n = n*10 + int(c-'0')
			}
			out = append(out, valuePathSeg{idx: n, isIdx: true})
			part = part[open+closeIdx+1:]
		}
	}
	return out
}

// applyRenameField renames a JSON field on the slide. The fix params contain
// "from" (the unknown key) and "to" (the correct key). Works at slide level,
// content level, and pattern values level by re-marshaling the slide JSON.
func applyRenameField(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	from := stringParam(params, "from", "")
	to := stringParam(params, "to", "")

	if from == "" || to == "" {
		return appliedFix{Kind: "rename_field", Applied: false, Message: "from and to parameters are required"}
	}

	slide := &input.Slides[slideIdx]

	// Try pattern values first.
	if slide.Pattern != nil && len(slide.Pattern.Values) > 0 {
		if renamed, ok := renameJSONKey(slide.Pattern.Values, from, to); ok {
			slide.Pattern.Values = renamed
			slide.ShapeGrid = nil // force re-expansion
			return appliedFix{Kind: "rename_field", Applied: true, Message: fmt.Sprintf("renamed %q to %q in pattern values", from, to)}
		}
	}

	// Try slide-level fields via round-trip.
	slideJSON, err := json.Marshal(slide)
	if err != nil {
		return appliedFix{Kind: "rename_field", Applied: false, Message: fmt.Sprintf("failed to marshal slide: %v", err)}
	}
	if renamed, ok := renameJSONKey(slideJSON, from, to); ok {
		// Decode into a fresh slide and replace: unmarshalling onto the existing
		// one leaves the OLD field set, because the renamed JSON does not
		// mention it and encoding/json only writes what it finds. That would
		// leave slide_type:"closing" next to the layout_id the rename just
		// created, and the finding the fix clears would come straight back
		// (go-slide-creator-ejh5u).
		var updated SlideInput
		if err := json.Unmarshal(renamed, &updated); err != nil {
			return appliedFix{Kind: "rename_field", Applied: false, Message: fmt.Sprintf("failed to unmarshal renamed slide: %v", err)}
		}
		*slide = updated
		return appliedFix{Kind: "rename_field", Applied: true, Message: fmt.Sprintf("renamed %q to %q", from, to)}
	}

	return appliedFix{Kind: "rename_field", Applied: false, Message: fmt.Sprintf("field %q not found on slide", from)}
}

// renameJSONKey renames a top-level key in a JSON object. Returns the updated
// JSON and true if the rename occurred.
func renameJSONKey(raw json.RawMessage, from, to string) (json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, false
	}
	val, ok := obj[from]
	if !ok {
		return nil, false
	}
	delete(obj, from)
	obj[to] = val
	result, err := json.Marshal(obj)
	if err != nil {
		return nil, false
	}
	return result, true
}

// applyReshapeValue replaces a field's value with a restructured version.
// The fix params contain "path" (the field name) and "value" (the replacement
// value in the target shape). This is used when a value has the wrong
// structure (e.g., an array where an object is expected).
func applyReshapeValue(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	rawValue, hasValue := params["value"]

	if path == "" {
		return appliedFix{Kind: "reshape_value", Applied: false, Message: "path parameter is required"}
	}
	if !hasValue {
		return appliedFix{Kind: "reshape_value", Applied: false, Message: "value parameter is required"}
	}

	slide := &input.Slides[slideIdx]

	// Try pattern values first.
	if slide.Pattern != nil && len(slide.Pattern.Values) > 0 {
		var valuesMap map[string]any
		if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
			return appliedFix{Kind: "reshape_value", Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
		}
		if _, exists := valuesMap[path]; exists {
			valuesMap[path] = rawValue
			newValues, err := json.Marshal(valuesMap)
			if err != nil {
				return appliedFix{Kind: "reshape_value", Applied: false, Message: fmt.Sprintf("failed to marshal updated values: %v", err)}
			}
			slide.Pattern.Values = newValues
			slide.ShapeGrid = nil // force re-expansion
			return appliedFix{Kind: "reshape_value", Applied: true, Message: fmt.Sprintf("reshaped %q in pattern values", path)}
		}
	}

	return appliedFix{Kind: "reshape_value", Applied: false, Message: fmt.Sprintf("field %q not found in pattern values", path)}
}

// applyProvideValue sets a field in pattern values to a value supplied by the agent.
func applyProvideValue(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	rawValue, hasValue := params["value"]

	if path == "" {
		return appliedFix{Kind: "provide_value", Applied: false, Message: "path parameter is required"}
	}
	if !hasValue {
		return appliedFix{Kind: "provide_value", Applied: false, Message: "value parameter is required"}
	}

	slide := &input.Slides[slideIdx]
	if slide.Pattern != nil && len(slide.Pattern.Values) > 0 {
		var valuesMap map[string]any
		if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
			return appliedFix{Kind: "provide_value", Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
		}
		valuesMap[path] = rawValue
		newValues, err := json.Marshal(valuesMap)
		if err != nil {
			return appliedFix{Kind: "provide_value", Applied: false, Message: fmt.Sprintf("failed to marshal updated values: %v", err)}
		}
		slide.Pattern.Values = newValues
		slide.ShapeGrid = nil
		return appliedFix{Kind: "provide_value", Applied: true, Message: fmt.Sprintf("set %q in pattern values", path)}
	}

	return appliedFix{Kind: "provide_value", Applied: false, Message: "slide has no pattern values to update"}
}

// applyReplaceValue replaces a field value in pattern values with a new value
// supplied by the agent (typically to bring it within valid bounds).
func applyReplaceValue(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	rawValue, hasValue := params["value"]

	if path == "" {
		return appliedFix{Kind: "replace_value", Applied: false, Message: "path parameter is required"}
	}
	if !hasValue {
		return appliedFix{Kind: "replace_value", Applied: false, Message: "value parameter is required"}
	}

	slide := &input.Slides[slideIdx]
	if fix, handled := replacePatternValueAtPointer(input, slideIdx, path, rawValue); handled {
		return fix
	}
	if slide.Pattern != nil && len(slide.Pattern.Values) > 0 {
		var valuesMap map[string]any
		if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
			return appliedFix{Kind: "replace_value", Applied: false, Message: fmt.Sprintf("pattern %q takes its values as a list, not an object, so name the value by pointer (e.g. /slides/%d/pattern/values/0/small): %v", slide.Pattern.Name, slideIdx, err)}
		}
		if _, exists := valuesMap[path]; !exists {
			return appliedFix{Kind: "replace_value", Applied: false, Message: fmt.Sprintf("field %q not found in pattern values", path)}
		}
		valuesMap[path] = rawValue
		newValues, err := json.Marshal(valuesMap)
		if err != nil {
			return appliedFix{Kind: "replace_value", Applied: false, Message: fmt.Sprintf("failed to marshal updated values: %v", err)}
		}
		slide.Pattern.Values = newValues
		slide.ShapeGrid = nil
		return appliedFix{Kind: "replace_value", Applied: true, Message: fmt.Sprintf("replaced %q in pattern values", path)}
	}

	return appliedFix{Kind: "replace_value", Applied: false, Message: "slide has no pattern values to update"}
}

// applyRenumberBullets rewrites a bullets list so every entry carries a
// sequential "N. " prefix — the shape the renderer turns into OOXML
// auto-numbering, which strips the prefixes and draws one marker. A list that
// is partly numbered otherwise prints the author's numbers beside the layout's
// bullet glyph (go-slide-creator-6or2).
//
// Passing strip: true removes the prefixes instead, for an author who decides
// the list is not ordered after all.
func applyRenumberBullets(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	targetPath := stringParam(params, "path", "")
	strip, _ := params["strip"].(bool)

	slide := &input.Slides[slideIdx]
	modified := false
	for i := range slide.Content {
		ci := &slide.Content[i]
		if targetPath != "" && !contentMatchesPath(slideIdx, i, ci.PlaceholderID, targetPath) {
			continue
		}
		switch {
		case ci.BulletsValue != nil:
			if renumberBulletList(*ci.BulletsValue, strip) {
				modified = true
			}
		case ci.BodyAndBulletsValue != nil:
			if renumberBulletList(ci.BodyAndBulletsValue.Bullets, strip) {
				modified = true
			}
		}
	}
	if !modified {
		return appliedFix{Kind: "renumber_bullets", Applied: false, Message: "no bullets list at that path"}
	}
	if strip {
		return appliedFix{Kind: "renumber_bullets", Applied: true, Message: "removed the typed number prefixes"}
	}
	return appliedFix{Kind: "renumber_bullets", Applied: true, Message: "numbered the bullets from 1; the engine now draws the numbers"}
}

// renumberBulletList rewrites a bullet slice in place and reports whether it
// changed anything.
func renumberBulletList(bullets []string, strip bool) bool {
	if len(bullets) == 0 {
		return false
	}
	changed := false
	for i, bullet := range bullets {
		text := strings.TrimSpace(bullet)
		if _, rest, ok := pptx.ParseNumberedPrefix(text); ok {
			text = strings.TrimSpace(rest)
		}
		if text == "" {
			continue
		}
		next := text
		if !strip {
			next = fmt.Sprintf("%d. %s", i+1, text)
		}
		if next != bullets[i] {
			bullets[i] = next
			changed = true
		}
	}
	return changed
}

// applyReduceItems truncates an array field in pattern values to max_items.
func applyReduceItems(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	maxItems := intParam(params, "max_items")

	if path == "" {
		return appliedFix{Kind: "reduce_items", Applied: false, Message: "path parameter is required"}
	}
	if maxItems <= 0 {
		return appliedFix{Kind: "reduce_items", Applied: false, Message: "max_items parameter must be > 0"}
	}

	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil || len(slide.Pattern.Values) == 0 {
		return appliedFix{Kind: "reduce_items", Applied: false, Message: "slide has no pattern values"}
	}

	var valuesMap map[string]any
	if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
		return appliedFix{Kind: "reduce_items", Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
	}

	arr, ok := valuesMap[path].([]any)
	if !ok {
		return appliedFix{Kind: "reduce_items", Applied: false, Message: fmt.Sprintf("field %q is not an array", path)}
	}
	if len(arr) <= maxItems {
		return appliedFix{Kind: "reduce_items", Applied: false, Message: fmt.Sprintf("%q already has %d items (max %d)", path, len(arr), maxItems)}
	}

	if refusal, blocked := guardDroppedItems("reduce_items", slide, slideIdx, path, arr[maxItems:], maxItems, params); blocked {
		return refusal
	}

	valuesMap[path] = arr[:maxItems]
	newValues, err := json.Marshal(valuesMap)
	if err != nil {
		return appliedFix{Kind: "reduce_items", Applied: false, Message: fmt.Sprintf("failed to marshal updated values: %v", err)}
	}
	slide.Pattern.Values = newValues
	slide.ShapeGrid = nil
	return appliedFix{Kind: "reduce_items", Applied: true, Message: fmt.Sprintf("reduced %q from %d to %d items", path, len(arr), maxItems)}
}

// guardDroppedItems is the fact-loss guard for list-truncating repairs
// (reduce_items, resize_list). It flattens the items that would be dropped and
// refuses the mutation when they carry a protected fact — a number, unit,
// negation, or qualifier (the same losesProtectedFacts vocabulary that guards
// reduce_text / shorten_title / reduce_cell_text). The refusal proposes a
// split_pattern repair that moves the overflow items to a continuation slide
// instead of deleting them. confirm_semantic_change: true bypasses the guard.
func guardDroppedItems(kind string, slide *SlideInput, slideIdx int, path string, dropped []any, keep int, params map[string]any) (appliedFix, bool) {
	if boolParam(params, "confirm_semantic_change", false) {
		return appliedFix{}, false
	}
	var parts []string
	for _, item := range dropped {
		parts = collectItemText(item, parts)
	}
	if !losesProtectedFacts(strings.Join(parts, " "), "") {
		return appliedFix{}, false
	}
	refusal := appliedFix{Kind: kind, Applied: false, Code: "semantic_review_required"}

	// Only propose a split the pattern will actually accept. A pattern with a
	// minimum item count may have no legal split at all — exec-summary needs
	// three points, so a four-point slide has none — and advertising one led
	// the agent from this refusal straight into a hard validation error
	// (go-slide-creator-qtjl).
	split, ok := legalPatternSplit(slide, slideIdx, path, keep)
	if !ok {
		refusal.Message = fmt.Sprintf(
			"dropping %d item(s) from %q would remove a number, unit, negation, or qualifier, and this pattern cannot be split without leaving a half it rejects (its own minimum item count); move the overflow onto a new slide under a pattern sized for it, shorten the items instead, or pass confirm_semantic_change: true",
			len(dropped), path)
		return refusal, true
	}
	refusal.Message = fmt.Sprintf(
		"dropping %d item(s) from %q would remove a number, unit, negation, or qualifier; split the slide instead (split_pattern at %d moves the rest to a continuation slide) or pass confirm_semantic_change: true",
		len(dropped), path, split)
	refusal.NextToolCall = &patterns.ToolCallSuggestion{
		Tool: "repair_slide",
		ArgsTemplate: map[string]any{
			"slide_index": slideIdx,
			"fixes": []any{map[string]any{
				"kind":   "split_pattern",
				"params": map[string]any{"path": path, "first": split},
			}},
		},
	}
	return refusal, true
}

// collectItemText appends every string leaf of a pattern-values item (string,
// object, or nested array) to parts, in a deterministic key order.
func collectItemText(item any, parts []string) []string {
	switch v := item.(type) {
	case string:
		return append(parts, v)
	case float64:
		return append(parts, strconv.FormatFloat(v, 'f', -1, 64))
	case []any:
		for _, e := range v {
			parts = collectItemText(e, parts)
		}
	case map[string]any:
		keys := make([]string, 0, len(v))
		for k := range v {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			parts = collectItemText(v[k], parts)
		}
	}
	return parts
}

// applyAddItems is a placeholder for the add_items fix kind. Since the repair
// tool cannot generate content, the agent must supply the items via the "items"
// param. If not provided, returns applied=false with guidance.
func applyAddItems(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	rawItems, hasItems := params["items"]

	if path == "" {
		return appliedFix{Kind: "add_items", Applied: false, Message: "path parameter is required"}
	}
	if !hasItems {
		return appliedFix{Kind: "add_items", Applied: false, Message: "items parameter is required (array of items to append)"}
	}

	newItems, ok := rawItems.([]any)
	if !ok {
		return appliedFix{Kind: "add_items", Applied: false, Message: "items parameter must be an array"}
	}

	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil || len(slide.Pattern.Values) == 0 {
		return appliedFix{Kind: "add_items", Applied: false, Message: "slide has no pattern values"}
	}

	var valuesMap map[string]any
	if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
		return appliedFix{Kind: "add_items", Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
	}

	existing, ok := valuesMap[path].([]any)
	if !ok {
		existing = []any{}
	}
	valuesMap[path] = append(existing, newItems...)
	newValues, err := json.Marshal(valuesMap)
	if err != nil {
		return appliedFix{Kind: "add_items", Applied: false, Message: fmt.Sprintf("failed to marshal updated values: %v", err)}
	}
	slide.Pattern.Values = newValues
	slide.ShapeGrid = nil
	return appliedFix{Kind: "add_items", Applied: true, Message: fmt.Sprintf("added %d items to %q", len(newItems), path)}
}

// applyResizeList adjusts an array field in pattern values to exactly count items.
// Truncates if too many; returns not-applied if too few (agent must supply items).
func applyResizeList(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")
	count := intParam(params, "count")

	if path == "" {
		return appliedFix{Kind: "resize_list", Applied: false, Message: "path parameter is required"}
	}
	if count <= 0 {
		return appliedFix{Kind: "resize_list", Applied: false, Message: "count parameter must be > 0"}
	}

	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil || len(slide.Pattern.Values) == 0 {
		return appliedFix{Kind: "resize_list", Applied: false, Message: "slide has no pattern values"}
	}

	var valuesMap map[string]any
	if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err != nil {
		return appliedFix{Kind: "resize_list", Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
	}

	arr, ok := valuesMap[path].([]any)
	if !ok {
		return appliedFix{Kind: "resize_list", Applied: false, Message: fmt.Sprintf("field %q is not an array", path)}
	}

	if len(arr) == count {
		return appliedFix{Kind: "resize_list", Applied: false, Message: fmt.Sprintf("%q already has exactly %d items", path, count)}
	}

	if len(arr) > count {
		if refusal, blocked := guardDroppedItems("resize_list", slide, slideIdx, path, arr[count:], count, params); blocked {
			return refusal
		}
		valuesMap[path] = arr[:count]
	} else {
		return appliedFix{Kind: "resize_list", Applied: false, Message: fmt.Sprintf("%q has %d items but needs %d; provide additional items via add_items", path, len(arr), count)}
	}

	newValues, err := json.Marshal(valuesMap)
	if err != nil {
		return appliedFix{Kind: "resize_list", Applied: false, Message: fmt.Sprintf("failed to marshal updated values: %v", err)}
	}
	slide.Pattern.Values = newValues
	slide.ShapeGrid = nil
	return appliedFix{Kind: "resize_list", Applied: true, Message: fmt.Sprintf("resized %q from %d to %d items", path, len(arr), count)}
}

// applyRemoveKey removes a key from pattern values or overrides.
func applyRemoveKey(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	key := stringParam(params, "key", "")

	if key == "" {
		return appliedFix{Kind: "remove_key", Applied: false, Message: "key parameter is required"}
	}

	slide := &input.Slides[slideIdx]

	// Try pattern overrides first (cell_overrides keys are typically the target).
	if slide.Pattern != nil && len(slide.Pattern.Overrides) > 0 {
		var overridesMap map[string]json.RawMessage
		if err := json.Unmarshal(slide.Pattern.Overrides, &overridesMap); err == nil {
			if _, exists := overridesMap[key]; exists {
				delete(overridesMap, key)
				newOverrides, err := json.Marshal(overridesMap)
				if err == nil {
					slide.Pattern.Overrides = newOverrides
					slide.ShapeGrid = nil
					return appliedFix{Kind: "remove_key", Applied: true, Message: fmt.Sprintf("removed %q from pattern overrides", key)}
				}
			}
		}
	}

	// Try pattern values.
	if slide.Pattern != nil && len(slide.Pattern.Values) > 0 {
		var valuesMap map[string]json.RawMessage
		if err := json.Unmarshal(slide.Pattern.Values, &valuesMap); err == nil {
			if _, exists := valuesMap[key]; exists {
				delete(valuesMap, key)
				newValues, err := json.Marshal(valuesMap)
				if err == nil {
					slide.Pattern.Values = newValues
					slide.ShapeGrid = nil
					return appliedFix{Kind: "remove_key", Applied: true, Message: fmt.Sprintf("removed %q from pattern values", key)}
				}
			}
		}
	}

	return appliedFix{Kind: "remove_key", Applied: false, Message: fmt.Sprintf("key %q not found in pattern values or overrides", key)}
}

// applyRemoveField removes a field from the slide's pattern values.
func applyRemoveField(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	path := stringParam(params, "path", "")

	if path == "" {
		return appliedFix{Kind: "remove_field", Applied: false, Message: "path parameter is required"}
	}

	slide := &input.Slides[slideIdx]

	// Try pattern values.
	if slide.Pattern != nil && len(slide.Pattern.Values) > 0 {
		if removed, ok := removeJSONKey(slide.Pattern.Values, path); ok {
			slide.Pattern.Values = removed
			slide.ShapeGrid = nil
			return appliedFix{Kind: "remove_field", Applied: true, Message: fmt.Sprintf("removed %q from pattern values", path)}
		}
	}

	// Try slide-level removal via round-trip.
	slideJSON, err := json.Marshal(slide)
	if err != nil {
		return appliedFix{Kind: "remove_field", Applied: false, Message: fmt.Sprintf("failed to marshal slide: %v", err)}
	}
	if removed, ok := removeJSONKey(slideJSON, path); ok {
		if err := json.Unmarshal(removed, slide); err != nil {
			return appliedFix{Kind: "remove_field", Applied: false, Message: fmt.Sprintf("failed to unmarshal slide: %v", err)}
		}
		return appliedFix{Kind: "remove_field", Applied: true, Message: fmt.Sprintf("removed %q from slide", path)}
	}

	return appliedFix{Kind: "remove_field", Applied: false, Message: fmt.Sprintf("field %q not found", path)}
}

// removeJSONKey removes a top-level key from a JSON object. Returns the updated
// JSON and true if the key was found and removed.
func removeJSONKey(raw json.RawMessage, key string) (json.RawMessage, bool) {
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, false
	}
	if _, ok := obj[key]; !ok {
		return nil, false
	}
	delete(obj, key)
	result, err := json.Marshal(obj)
	if err != nil {
		return nil, false
	}
	return result, true
}

// boolParam extracts a boolean parameter with a default.
func boolParam(params map[string]any, key string, defaultVal bool) bool {
	if params == nil {
		return defaultVal
	}
	if v, ok := params[key].(bool); ok {
		return v
	}
	return defaultVal
}

// replacePatternValueAtPointer sets the value a JSON Pointer names below a
// pattern's values (/slides/3/pattern/values/0/small), whether the values are
// an object or a list (kpi-3up, timeline-horizontal, ...). handled is false
// when path is not such a pointer, so the caller falls back to the top-level
// field name.
func replacePatternValueAtPointer(input *PresentationInput, slideIdx int, path string, value any) (appliedFix, bool) {
	const kind = "replace_value"
	if !strings.HasPrefix(path, "/") {
		return appliedFix{}, false
	}
	rest := path
	if below, under := cutPrefixPath(path, slidepath.Slide(slideIdx)); under {
		rest = below
	}
	object, tokens, ok := patternValuePointer(rest)
	if !ok || len(tokens) == 0 || tokens[0] == "" {
		return appliedFix{}, false
	}
	var result appliedFix
	found, err := editPattern(&input.Slides[slideIdx], object, func(p *PatternInput) error {
		var values any
		if err := json.Unmarshal(p.Values, &values); err != nil {
			return fmt.Errorf("failed to parse pattern values: %w", err)
		}
		missing := appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("%s does not exist in the pattern's values", path)}
		parent, _, whole := descend(values, tokens[:len(tokens)-1])
		last := tokens[len(tokens)-1]
		switch t := parent.(type) {
		case map[string]any:
			if _, exists := t[last]; !whole || !exists {
				result = missing
				return nil
			}
			t[last] = value
		case []any:
			i, err := strconv.Atoi(last)
			if !whole || err != nil || i < 0 || i >= len(t) {
				result = missing
				return nil
			}
			t[i] = value
		default:
			result = missing
			return nil
		}
		encoded, err := json.Marshal(values)
		if err != nil {
			return fmt.Errorf("failed to marshal updated values: %w", err)
		}
		p.Values = encoded
		result = appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("replaced %s in pattern values", path)}
		return nil
	})
	if !found {
		return appliedFix{}, false
	}
	if err != nil {
		return appliedFix{Kind: kind, Applied: false, Message: err.Error()}, true
	}
	return result, true
}
