package main

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

var semanticPathPart = regexp.MustCompile(`^([A-Za-z_][A-Za-z_0-9]*|\[[0-9]+\])`)

// semanticPointer only accepts unambiguous field/index paths into the actual
// stored spec. A source-map ancestor such as slides[2].kpis can point at an
// entire array, so callers must also check the target type before suggesting
// a replace operation.
func semanticPointer(path string) (string, bool) {
	if strings.Contains(path, `\`) {
		// A member name with a dot or bracket in it (a slot named item_2.image).
		return specPointer(path), true
	}
	var segments []string
	for path != "" {
		path = strings.TrimPrefix(path, ".")
		part := semanticPathPart.FindString(path)
		if part == "" {
			return "", false
		}
		path = path[len(part):]
		if strings.HasPrefix(part, "[") {
			part = part[1 : len(part)-1]
		}
		segments = append(segments, strings.ReplaceAll(strings.ReplaceAll(part, "~", "~0"), "/", "~1"))
		if path != "" && !strings.HasPrefix(path, ".") && !strings.HasPrefix(path, "[") {
			return "", false
		}
	}
	if len(segments) == 0 {
		return "", false
	}
	return "/" + strings.Join(segments, "/"), true
}

func semanticPatchSuggestion(deckID string, ops []any) *patterns.ToolCallSuggestion {
	return &patterns.ToolCallSuggestion{
		Tool:         "validate_deck_spec",
		ArgsTemplate: map[string]any{"deck_id": deckID, "patch": ops},
	}
}

// bindSuggestedPatch pins a repair to the revision that was evaluated. On a
// stored draft, field edits can address existing flat slides by stable ID.
// Leave structural patches in their verified index order, since a later
// operation may address an index created by an earlier one.
func bindSuggestedPatch(call *patterns.ToolCallSuggestion, src specSource, outcome deckOutcome) {
	if call == nil || outcome.DeckID == "" || outcome.Revision < 1 {
		return
	}
	ops, ok := call.ArgsTemplate["patch"].([]any)
	if !ok || call.ArgsTemplate["deck_id"] != outcome.DeckID {
		return
	}
	call.ArgsTemplate["expected_revision"] = outcome.Revision
	if !outcome.Stored {
		prefixUnstoredPatch(call, src)
		return
	}
	call.ArgsTemplate["patch"] = stableSlidePatch(ops, outcome.State)
}

func stableSlidePatch(ops []any, state *deckState) []any {
	if state == nil {
		return ops
	}
	stable := make([]any, 0, len(ops))
	for _, raw := range ops {
		op, ok := raw.(map[string]any)
		if !ok {
			return ops
		}
		copied := make(map[string]any, len(op))
		for key, value := range op {
			copied[key] = value
			path, ok := value.(string)
			if (key != "path" && key != "from") || !ok {
				continue
			}
			fixed, safe := stableSlideFieldPath(path, state)
			if !safe {
				return ops
			}
			copied[key] = fixed
		}
		stable = append(stable, copied)
	}
	return stable
}

func stableSlideFieldPath(path string, state *deckState) (string, bool) {
	if path == "/slides" {
		return path, false
	}
	after, flat := strings.CutPrefix(path, "/slides/")
	if !flat {
		return path, true
	}
	index, field, nested := strings.Cut(after, "/")
	if !nested || field == "id" {
		return path, false
	}
	i, err := strconv.Atoi(index)
	if err != nil || i < 0 || i >= len(state.Slides) {
		return path, true
	}
	id := state.Slides[i].ID
	if _, numeric := strconv.Atoi(id); id == "" || numeric == nil {
		return path, true
	}
	return "/slides/" + escapePointerSegment(id) + "/" + field, true
}

// semanticNodeAt resolves a semantic source path against the stored spec,
// returning its JSON pointer and current value.
func semanticNodeAt(data []byte, path string) (string, any, bool) {
	pointer, ok := semanticPointer(path)
	if !ok {
		return "", nil, false
	}
	node, found := pointerNodeAt(data, pointer)
	return pointer, node, found
}

// pointerNodeAt is the value at a JSON Pointer of the stored spec.
func pointerNodeAt(data []byte, pointer string) (any, bool) {
	canonical, _ := canonicalSpec("spec.json", data)
	var node any
	if json.Unmarshal(canonical, &node) != nil {
		return nil, false
	}
	parts, err := parsePointer(pointer)
	if err != nil {
		return nil, false
	}
	for _, part := range parts {
		switch current := node.(type) {
		case map[string]any:
			var exists bool
			node, exists = current[part]
			if !exists {
				return nil, false
			}
		case []any:
			index, err := strconv.Atoi(part)
			if err != nil || index < 0 || index >= len(current) {
				return nil, false
			}
			node = current[index]
		default:
			return nil, false
		}
	}
	return node, true
}

// semanticPatchOps builds the DeckSpec patch that resolves a finding at path:
// a rewrite of a string field (naming the raw budget when one is known), or —
// for a list with a max_items budget — the removals that bring it within it
// (go-slide-creator-pi6ea). params are the finding's raw fix params.
func semanticPatchOps(data []byte, path, code string, params map[string]any) []any {
	pointer, node, ok := semanticNodeAt(data, path)
	if !ok {
		return nil
	}
	if bareCode(code) == string(diagnostics.CodeSemanticUnknownField) {
		return unknownFieldOps(data, pointer, node, params)
	}
	switch v := node.(type) {
	case string:
		return []any{map[string]any{"op": "replace", "path": pointer, "value": rewriteHint(code, params)}}
	case []any:
		limit, ok := intFixParam(params, "max_items")
		if !ok || limit < 1 || limit >= len(v) {
			return nil
		}
		// Remove from the end so each pointer is still valid when applied.
		ops := make([]any, 0, len(v)-limit)
		for i := len(v) - 1; i >= limit; i-- {
			ops = append(ops, map[string]any{"op": "remove", "path": pointer + "/" + strconv.Itoa(i)})
		}
		return ops
	}
	return nil
}

// unknownFieldOps is the patch for a key the kind does not read: a move to the
// key it was meant to be, or removal when it holds no populated collection.
// A rewrite of the key's value
// (go-slide-creator-vihnl) left the key where it was, and the same error came
// back.
func unknownFieldOps(data []byte, pointer string, node any, params map[string]any) []any {
	if params["fix_kind"] == "rename_field" && params["destination"] == "prose_columns" {
		// This one field anchors the repair for all four findings, so grouped
		// suggestions carry the migration only once.
		slide, anchor := strings.CutSuffix(pointer, "/left_body")
		if !anchor {
			return nil
		}
		return proseColumnOps(data, slide)
	}
	if params["fix_kind"] == "rename_field" && params["destination"] == "/meta/chart_output" {
		const target = "/meta/chart_output"
		if node != "native" && node != "picture" {
			return nil
		}
		meta, _ := pointerNodeAt(data, "/meta")
		if _, ok := meta.(map[string]any); !ok {
			return nil
		}
		current, exists := pointerNodeAt(data, target)
		if !exists {
			return []any{map[string]any{"op": "move", "from": pointer, "path": target}}
		}
		if current == node {
			return []any{map[string]any{"op": "remove", "path": pointer}}
		}
		return nil // The two authored settings conflict and require a deck-wide choice.
	}
	if name, _ := params["did_you_mean"].(string); name != "" {
		if replace, _ := params["replace_value"].(bool); replace {
			// The finding names a wrong value (a layout box id), not a wrong key.
			return []any{map[string]any{"op": "replace", "path": pointer, "value": name}}
		}
		target := siblingPointer(pointer, name)
		// Never overwrite a key the author also wrote.
		if _, taken := pointerNodeAt(data, target); !taken {
			return []any{map[string]any{"op": "move", "from": pointer, "path": target}}
		}
	}
	// Validation can confirm that a removal clears a finding, but it cannot
	// establish that the chart data or other authored entries are disposable.
	list, _ := node.([]any)
	object, _ := node.(map[string]any)
	if len(list) > 0 || len(object) > 0 {
		return nil
	}
	return []any{map[string]any{"op": "remove", "path": pointer}}
}

// proseColumnOps migrates a complete pair without replacing authored columns
// or guessing where partial or malformed input should go.
func proseColumnOps(data []byte, slidePointer string) []any {
	raw, _ := pointerNodeAt(data, slidePointer)
	slide, _ := raw.(map[string]any)
	if _, exists := slide["columns"]; exists {
		return nil
	}
	var columns []any
	var removals []any
	for _, side := range []string{"left", "right"} {
		titleKey, bodyKey := side+"_title", side+"_body"
		heading, _ := slide[titleKey].(string)
		body, _ := slide[bodyKey].(string)
		if strings.TrimSpace(heading) == "" || strings.TrimSpace(body) == "" {
			return nil
		}
		columns = append(columns, map[string]any{"heading": heading, "paragraphs": []any{body}})
		for _, key := range []string{titleKey, bodyKey} {
			removals = append(removals, map[string]any{"op": "remove", "path": slidePointer + "/" + key})
		}
	}
	return append([]any{map[string]any{"op": "add", "path": slidePointer + "/columns", "value": columns}}, removals...)
}

// siblingPointer is the pointer of the member called name beside the one at
// pointer.
func siblingPointer(pointer, name string) string {
	return pointer[:strings.LastIndexByte(pointer, '/')+1] + escapePointerSegment(name)
}

func rewriteHint(code string, params map[string]any) string {
	if params["repair"] == "composition" {
		// No single field's cut clears a shared cell (go-slide-creator-ifcng).
		return "<composition-level repair for " + code + ": this field shares its box with the rest of the slide's text; shorten it and drop a bullet or row, or give the slide more room>"
	}
	hint := "<rewrite this field to resolve " + code + " while preserving meaning"
	if n, ok := intFixParam(params, "max_chars"); ok && n > 0 {
		hint += "; at most " + strconv.Itoa(n) + " characters"
	} else if n, ok := intFixParam(params, "max_length"); ok && n > 0 {
		hint += "; at most " + strconv.Itoa(n) + " characters"
	} else if n, ok := intFixParam(params, "max_words"); ok && n > 0 {
		hint += "; at most " + strconv.Itoa(n) + " words"
	}
	return hint + ">"
}

func intFixParam(params map[string]any, key string) (int, bool) {
	f, ok := numericValue(params[key])
	return int(f), ok
}

// semanticFixParams keeps a raw fix's budgets and measurements (max_chars,
// max_items, threshold_pct, …) and drops its raw-model locators, which address
// the compiled PresentationInput rather than the DeckSpec the author edits.
// fix_kind records the raw kind the params belong to.
func semanticFixParams(kind string, raw map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range raw {
		switch k {
		case "path", "target_path", "raw_path", "slide_index", "slide", "pointer", "kind":
			continue
		}
		out[k] = v
	}
	// A shared grid cell's max_chars budgets the whole cell; the DeckSpec
	// patch edits one field, so it carries that field's own budget, or none
	// when the repair is composition-level (go-slide-creator-ifcng).
	if n, ok := out["field_max_chars"]; ok || out["repair"] == "composition" {
		if cell, had := out["max_chars"]; had {
			out["cell_max_chars"] = cell
		}
		delete(out, "max_chars")
		delete(out, "field_max_chars")
		if ok {
			out["max_chars"] = n
		}
	}
	delete(out, "edit_text")
	if len(out) == 0 {
		return nil
	}
	if kind != "" {
		out["fix_kind"] = kind
	}
	return out
}

// Make a parser's unknown-kind error actionable without asking the agent to
// scrape the prose list of kinds from its message. The same enrichment is used
// by validation and render, whose parse failures have different outer shapes.
func enrichSemanticKindDiagnostics(ds []diagnostics.Diagnostic) {
	var available []string
	for i := range ds {
		d := &ds[i]
		if d.Code == diagnostics.CodeSemanticUnknownArchetype {
			// The registered archetypes, as a list an agent can choose from.
			names := make([]string, 0, 8)
			for _, a := range semantic.AllArchetypes() {
				names = append(names, string(a))
			}
			if d.Details == nil {
				d.Details = make(map[string]any)
			}
			d.Details["available"] = names
			continue
		}
		if d.Code != diagnostics.CodeSemanticUnknownKind {
			continue
		}
		if unknownRegionKindRE.MatchString(d.Message) {
			// A REGION kind: the choices are the region kinds, not the slide
			// kinds — f-deals-pitch was told `bridge` was available because
			// this list held the slide kinds (go-slide-creator-ptazs).
			regionKinds := append([]string(nil), slides.RegionKinds...)
			if d.Details == nil {
				d.Details = make(map[string]any)
			}
			d.Details["available"] = regionKinds
			d.Fix = &diagnostics.Fix{Kind: "choose_kind", Params: map[string]any{"available": regionKinds}}
			d.NextToolCall = &patterns.ToolCallSuggestion{Tool: "list_slide_kinds", ArgsTemplate: map[string]any{"kinds": []any{string(semantic.KindRegions)}}}
			continue
		}
		if available == nil {
			for _, kind := range semantic.AllSlideKinds() {
				available = append(available, string(kind))
			}
		}
		if d.Details == nil {
			d.Details = make(map[string]any)
		}
		d.Details["available"] = available
		d.Fix = &diagnostics.Fix{Kind: "choose_kind", Params: map[string]any{"available": available}}
		d.NextToolCall = &patterns.ToolCallSuggestion{Tool: "list_slide_kinds", ArgsTemplate: map[string]any{}}
		// The nearest kind, and for a chart or diagram type the kind that hosts
		// it (go-slide-creator-t0c1m). The next call then asks for that kind
		// alone rather than the whole catalogue.
		m := unknownKindRE.FindStringSubmatch(d.Message)
		if m == nil {
			continue
		}
		s := semantic.SuggestKind(m[1])
		if s.DidYouMean == "" {
			continue
		}
		params := map[string]any{"did_you_mean": string(s.DidYouMean)}
		// With a kind to use, the list of every kind is noise: the next call
		// returns the one that matters.
		delete(d.Details, "available")
		if s.HostedType != "" {
			params["hosted_type"], params["hosted_as"] = s.HostedType, s.HostedAs
		}
		d.Fix = &diagnostics.Fix{Kind: "choose_kind", Params: params}
		d.NextToolCall = &patterns.ToolCallSuggestion{Tool: "list_slide_kinds", ArgsTemplate: map[string]any{"kinds": []any{string(s.DidYouMean)}}}
	}
}

// unknownKindRE reads the rejected kind out of an unknown-kind message.
var unknownKindRE = regexp.MustCompile(`^unknown slide kind "([^"]*)"`)

// unknownRegionKindRE recognises a regions slide's unknown REGION kind, whose
// choices are the region kinds (internal/semantic.validateRegion).
var unknownRegionKindRE = regexp.MustCompile(`^unknown region kind "`)

// findingFixParams returns a finding's raw action and its DeckSpec-safe params.
func findingFixParams(r *diagnostics.Remediation) (diagnostics.Action, map[string]any) {
	if r == nil || r.Primary == nil {
		return "", nil
	}
	kind, _ := r.Primary.Params["kind"].(string)
	if kind == "" {
		kind = string(r.Primary.Action)
	}
	return r.Primary.Action, semanticFixParams(kind, r.Primary.Params)
}

// trimEnvelopeForMCP drops what an MCP DeckSpec response repeats: the CLI
// describe command (the tool is describe_finding, offered as next_tool_call),
// and that next_tool_call on every finding of a code after the first
// (go-slide-creator-c2j5b).
func trimEnvelopeForMCP(envelope *diagnostics.FindingEnvelope) {
	foldAuthorCannotAct(envelope)
	described := map[string]bool{}
	for i := range envelope.Findings {
		f := &envelope.Findings[i]
		f.DescribeCommand = ""
		if f.NextToolCall == nil || f.NextToolCall.Tool != "describe_finding" {
			continue
		}
		if described[f.Code] {
			f.NextToolCall = nil
			continue
		}
		described[f.Code] = true
	}
}

// authorCannotActCodes are notes about the template's own chrome or about what
// the engine already did: nothing in the spec changes them. They are reported
// once per response, as one finding that counts the slides it covers
// (go-slide-creator-jbu6e), not once per slide.
var authorCannotActCodes = map[string]bool{"contrast_autofixed": true}

// foldAuthorCannotAct folds every finding of an author-cannot-act code into
// the first of that code: it keeps its message, counts the rest in occurrences
// and lists each address in paths, and none of them carries a call to make.
func foldAuthorCannotAct(envelope *diagnostics.FindingEnvelope) {
	first := map[string]int{}
	kept := envelope.Findings[:0]
	for _, f := range envelope.Findings {
		code := bareCode(f.Code)
		if !authorCannotActCodes[code] || f.Severity == diagnostics.SeverityError {
			kept = append(kept, f)
			continue
		}
		path, _ := f.Evidence["path"].(string)
		at, seen := first[code]
		if !seen {
			f.NextToolCall, f.Remediation = nil, nil
			if f.Occurrences == 0 {
				f.Occurrences = 1
			}
			if path != "" {
				f.Paths = append(f.Paths, path)
			}
			first[code] = len(kept)
			kept = append(kept, f)
			continue
		}
		head := &kept[at]
		head.Occurrences += max(f.Occurrences, 1)
		if path != "" {
			head.Paths = append(head.Paths, path)
		}
	}
	envelope.Findings = kept
	for _, at := range first {
		if f := &envelope.Findings[at]; f.Occurrences == 1 {
			f.Occurrences, f.Paths = 0, nil
		}
	}
}
