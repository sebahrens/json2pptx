package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/safeyaml"
)

// ---------------------------------------------------------------------------
// Semantic MCP tools — the compact DeckSpec authoring surface
//
// These tools expose internal/semantic (the compact semantic deck-spec model)
// over MCP so an agent can validate, compile, render, and explain a deck spec
// without dropping down to the raw PresentationInput model. They are thin
// adapters over the same internal/semantic entry points the `json2pptx
// semantic` CLI subcommands use (semantic_cmd.go), so the two surfaces cannot
// drift in behavior.
//
// The semantic surface is the recommended default for authoring NEW decks: a
// spec is shorter, the compiler chooses patterns/layouts and enforces rhythm,
// and render findings are mapped back to the semantic source paths the author
// wrote. The raw tools (generate_presentation, validate_input, …) remain the
// lower-level escape hatch and stay fully available.
// ---------------------------------------------------------------------------

// semanticSpecBytes extracts the `spec` argument as raw document bytes plus a
// filename whose extension selects the parser. A JSON object is marshaled to
// JSON bytes (filename "spec.json"); a string is passed through verbatim as
// YAML (filename "spec.yaml" — YAML is a JSON superset, so inline JSON text
// also parses). A missing or empty spec, or a value of the wrong type, yields a
// structured arg-validation error result.
func semanticSpecBytes(tool string, request mcp.CallToolRequest) ([]byte, string, *mcp.CallToolResult) {
	raw, ok := request.GetArguments()["spec"]
	if !ok || raw == nil {
		return nil, "", argRequired(request, tool, "spec", "object|string", map[string]any{
			"meta":   map[string]any{"title": "My Deck", "archetype": "strategy_proposal"},
			"slides": []any{map[string]any{"kind": "title", "title": "My Deck"}},
		}, nil)
	}
	switch v := raw.(type) {
	case string:
		if strings.TrimSpace(v) == "" {
			return nil, "", argRequired(request, tool, "spec", "object|string", nil, nil)
		}
		return []byte(v), stringSpecFilename(v), nil
	case map[string]any:
		if len(v) == 0 {
			return nil, "", argRequired(request, tool, "spec", "object|string", nil, nil)
		}
		b, err := json.Marshal(v)
		if err != nil {
			return nil, "", argInvalidValue(tool, "INVALID_PARAMETER", "spec", fmt.Sprintf("spec object could not be encoded: %v", err), "object|string", nil, nil)
		}
		return b, "spec.json", nil
	default:
		return nil, "", argInvalidValue(tool, "INVALID_PARAMETER", "spec",
			fmt.Sprintf("spec must be a JSON object (the DeckSpec) or a YAML/JSON string, got %T", raw), "object|string", nil, nil)
	}
}

// stringSpecFilename picks the parser for a spec sent as a string. Text that
// starts with { or [ and is neither valid JSON nor valid YAML is a JSON slip (an
// unescaped quote, a missing comma): it goes to the JSON parser so the error
// carries line and column, not the YAML decoder's "did not find expected , or
// }" (go-slide-creator-a6r0q). A mapping whose first key is not quoted is
// YAML flow style, never JSON, so its slip gets the YAML error and position
// (go-slide-creator-9yfhq). Everything else keeps the YAML path.
func stringSpecFilename(s string) string {
	t := strings.TrimSpace(s)
	if t == "" || (t[0] != '{' && t[0] != '[') || json.Valid([]byte(t)) || unquotedFirstKey(t) {
		return "spec.yaml"
	}
	var doc any
	if safeyaml.Unmarshal([]byte(s), &doc) == nil {
		return "spec.yaml"
	}
	return "spec.json"
}

// unquotedFirstKey reports whether t is a flow mapping whose first key does
// not start with a double quote: {meta: {...}} is YAML, {"meta": ...} is JSON.
func unquotedFirstKey(t string) bool {
	if t[0] != '{' {
		return false
	}
	rest := strings.TrimLeft(t[1:], " \t\r\n")
	return rest != "" && rest[0] != '"' && rest[0] != '}'
}

// semanticOptionalString reads an optional string-typed MCP argument,
// distinguishing absence from a present-but-wrong-type value. An absent (or
// JSON-null) argument returns ("", false, nil) so the caller can apply its
// default. A value present with any non-string JSON type fails fast with a
// structured INVALID_PARAMETER result instead of being silently dropped — the
// covert-leniency bug where {"strict": true} quietly defaulted to warn. A
// present string (including "") returns (value, true, nil).
func semanticOptionalString(tool, path string, request mcp.CallToolRequest) (string, bool, *mcp.CallToolResult) {
	raw, ok := request.GetArguments()[path]
	if !ok || raw == nil {
		return "", false, nil
	}
	s, ok := raw.(string)
	if !ok {
		return "", false, argInvalidValue(tool, "INVALID_PARAMETER", path,
			fmt.Sprintf("%s must be a string, got %T", path, raw), "string", nil, nil)
	}
	return s, true, nil
}

// semanticOptionalBool reads an optional bool-typed MCP argument, failing fast
// on a present-but-wrong-type value rather than silently treating it as false.
// An absent (or JSON-null) argument returns (false, nil).
func semanticOptionalBool(tool, path string, request mcp.CallToolRequest) (bool, *mcp.CallToolResult) {
	raw, ok := request.GetArguments()[path]
	if !ok || raw == nil {
		return false, nil
	}
	b, ok := raw.(bool)
	if !ok {
		return false, argInvalidValue(tool, "INVALID_PARAMETER", path,
			fmt.Sprintf("%s must be a boolean, got %T", path, raw), "boolean", nil, nil)
	}
	return b, nil
}

// semanticStrictArg parses the optional `strict` advisory-rule strictness
// argument, defaulting to warn when absent. A present-but-wrong-type value or an
// unrecognized string yields a structured arg-validation error result rather
// than silently falling back to warn.
func semanticStrictArg(tool string, request mcp.CallToolRequest) (semantic.Strictness, *mcp.CallToolResult) {
	s, present, errRes := semanticOptionalString(tool, "strict", request)
	if errRes != nil {
		return "", errRes
	}
	if !present || s == "" {
		return semantic.StrictnessWarn, nil
	}
	strictness, perr := parseStrictness(s)
	if perr != nil {
		return "", argInvalidValue(tool, "INVALID_PARAMETER", "strict", perr.Error(), "string", "warn", nil)
	}
	return strictness, nil
}

// deckSpecArg declares the required `spec` argument carrying the DeckSpec
// OUTLINE: meta, and slides as objects with a `kind` from the registered enum.
//
// The full closed schema — per-kind oneOf variants, each with
// additionalProperties:false — is 17KB, and embedding it in all four spec tools
// put it twice in the core listing and four times in the full one, saying the
// same thing each time (go-slide-creator-uhaq). It lives on validate_deck_spec,
// the tool the workflow already says to call before rendering; everywhere else
// the outline plus the pointer to list_slide_kinds carries the same information
// an agent can act on. The payload contract itself is unchanged: an unknown
// field is rejected by the compiler as SEMANTIC_UNKNOWN_FIELD whichever tool
// receives it.
func deckSpecArg(desc string) mcp.ToolOption {
	return mcp.WithObject("spec",
		mcp.Required(),
		mcp.Description(desc+deckSpecOutlineNote),
		withDeckSpecSlimOutline(),
	)
}

// deckSpecOrHandleArg is deckSpecArg for the tools that also accept a deck_id:
// spec is not strictly required, because naming a stored deck is the
// other way to say which deck the call is about (go-slide-creator-voxp). The
// handler requires exactly one of the two and says so when neither or both
// arrive.
func deckSpecOrHandleArg(desc string) mcp.ToolOption {
	return mcp.WithObject("spec",
		mcp.Description(desc+" Send this OR deck_id, not both."+deckSpecOutlineNote),
		withDeckSpecSlimOutline(),
	)
}

// deckSpecFullSchemaArg is deckSpecOrHandleArg carrying the FULL closed schema.
// Exactly one tool uses it: validate_deck_spec, where a client that validates
// arguments can check a deck before anything is rendered.
func deckSpecFullSchemaArg(desc string) mcp.ToolOption {
	return mcp.WithObject("spec",
		mcp.Description(desc+" Send this OR deck_id, not both."+deckSpecSchemaNote),
		withDeckSpecSchema(),
	)
}

// deckSpecSchemaNote is the tail of the description on the tool that carries the
// full schema.
const deckSpecSchemaNote = " Closed schema; unknown fields: SEMANTIC_UNKNOWN_FIELD. Prose: list_slide_kinds."

// deckSpecOutlineNote is the tail everywhere else: the shape is declared, the
// per-kind contract is one call away, and the contract still binds.
const deckSpecOutlineNote = " Schema: DeckSpec outline. list_slide_kinds gives kinds (kinds:[chosen] examples, fields:[brief] or [item_schema] fields), then validate_deck_spec. Unknown fields: SEMANTIC_UNKNOWN_FIELD."

// withDeckSpecSlimOutline is withDeckSpecOutline with meta reduced to a bare
// object: render / explain / compile carry the slide-kind enum and the
// slides-XOR-structure rule, and validate_deck_spec's spec documents meta
// (1.8 KB that each of those tools repeated).
func withDeckSpecSlimOutline() mcp.PropertyOption {
	full := withDeckSpecOutline()
	return func(schema map[string]any) {
		full(schema)
		if props, ok := schema["properties"].(map[string]any); ok {
			props["meta"] = map[string]any{"type": "object", "description": "Deck metadata (title, template, \u2026); validate_deck_spec's spec documents every field."}
		}
	}
}

// withDeckSpecOutline merges the DeckSpec outline into the property schema.
func withDeckSpecOutline() mcp.PropertyOption {
	return func(schema map[string]any) {
		// semanticSpecBytes accepts an object or a YAML/JSON document string.
		// Object-only keywords below remain applicable only to object values.
		schema["type"] = []string{"object", "string"}
		for k, v := range semantic.OutlineInlineSchema() {
			switch k {
			case "type", "description", "title":
				continue
			}
			schema[k] = v
		}
		admitSpecDocumentString(schema)
	}
}

// admitSpecDocumentString makes the spec property's object-only composition
// keywords accept the documented YAML/JSON string form too. "type" already
// lists string, but the root oneOf (slides XOR structure) did not: for a
// string, "required" is vacuously true, so each branch's "not required" fails,
// no branch matches, and a validating MCP host rejected the string before it
// reached the server (go-slide-creator-b7qqg.5). Each branch now applies to
// objects only, and one more branch admits the string.
func admitSpecDocumentString(schema map[string]any) {
	branches, ok := schema["oneOf"].([]any)
	if !ok {
		return
	}
	out := make([]any, 0, len(branches)+1)
	for _, b := range branches {
		branch, ok := b.(map[string]any)
		if !ok {
			out = append(out, b)
			continue
		}
		guarded := make(map[string]any, len(branch)+1)
		for k, v := range branch {
			guarded[k] = v
		}
		guarded["type"] = "object"
		out = append(out, guarded)
	}
	schema["oneOf"] = append(out, map[string]any{
		"type":        "string",
		"minLength":   1,
		"description": "The DeckSpec as a YAML or JSON document string.",
	})
}

// withDeckSpecSchema merges the compact, reference-preserving DeckSpec schema
// into the property, keeping the property's own type/description.
func withDeckSpecSchema() mcp.PropertyOption {
	return func(schema map[string]any) {
		schema["type"] = []string{"object", "string"}
		for k, v := range semantic.CompactSchemaAt("#/properties/spec") {
			switch k {
			case "type", "description", "title":
				continue
			}
			schema[k] = v
		}
		admitSpecDocumentString(schema)
	}
}

// withSpecOrDeckIDChoice documents the input forms on a client-compatible
// object schema. resolveSpecSource enforces the choice and patch dependency.
func withSpecOrDeckIDChoice(tool mcp.Tool) mcp.Tool {
	schema := map[string]any{
		"type":       "object",
		"properties": tool.InputSchema.Properties,
	}
	if len(tool.InputSchema.Required) > 0 {
		schema["required"] = tool.InputSchema.Required
	}
	if len(tool.InputSchema.Defs) > 0 {
		schema["$defs"] = tool.InputSchema.Defs
	}
	if tool.InputSchema.AdditionalProperties != nil {
		schema["additionalProperties"] = tool.InputSchema.AdditionalProperties
	}
	raw, err := json.Marshal(schema)
	if err != nil {
		panic(fmt.Sprintf("%s input schema: %v", tool.Name, err))
	}
	tool.RawInputSchema = raw
	// mcp-go selects RawInputSchema only when the structured Type is empty.
	// Keep Properties for in-process argument discovery and parity checks.
	tool.InputSchema.Type = ""
	return tool
}

// --- validate_deck_spec -----------------------------------------------------

func mcpValidateDeckSpecTool() mcp.Tool {
	return withSpecOrDeckIDChoice(mcp.NewTool("validate_deck_spec", withToolOptions([]mcp.ToolOption{
		mcp.WithDescription(`Validate with a scratch render on the reported template. Findings with blocking:true prevent approval. patch_verified:true means the suggested patch cleared its finding in a trial. Validation can store a draft even when ok=false. Check stored and revision. Use dry_run:true to skip storage. Read or find alone only queries the draft. Before retrying edits, read the current spec or history.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaValidateDeckSpec)),
		deckSpecFullSchemaArg("The DeckSpec: a JSON object ({meta, slides:[{kind, …}]}) or a YAML/JSON string."),
	}, deckHandleToolParams("validate_deck_spec"), []mcp.ToolOption{
		mcp.WithString("read",
			mcp.Description(`Return the stored deck instead of validating: "spec", "history", "diff:2..5", or a slide id / index.`),
		),
		mcp.WithString("find",
			mcp.Description("Text or number to locate in the spec; alone it returns hits[{path, slide_id, index, excerpt}]."),
		),
		mcp.WithString("replace",
			mcp.Description("With find: rewrite every hit as one stored patch, then validate."),
		),
		mcp.WithString("strict",
			mcp.Description("Advisory strictness (default warn)."),
			mcp.Enum("off", "warn", "strict"),
		),
		mcp.WithString("template",
			mcp.Description("Template to measure on; overrides meta.template for this call."),
		),
		mcp.WithString("template_path"),
		mcp.WithArray("templates", mcp.WithStringItems(),
			mcp.Description(`Also measure on these, or ["all"]: template_results[{template, ok, summary, findings}].`),
		),
		mcp.WithString("base_dir",
			mcp.Description("Root for relative asset paths, as on render_deck_spec."),
		),
	})...))
}

// validateDeckSpecArgs reads validate_deck_spec's strictness, template and
// template_path arguments.
func validateDeckSpecArgs(request mcp.CallToolRequest) (strictness semantic.Strictness, argTemplate, rawTemplatePath string, errRes *mcp.CallToolResult) {
	if strictness, errRes = semanticStrictArg("validate_deck_spec", request); errRes != nil {
		return
	}
	if argTemplate, _, errRes = semanticOptionalString("validate_deck_spec", "template", request); errRes != nil {
		return
	}
	rawTemplatePath, _, errRes = semanticOptionalString("validate_deck_spec", "template_path", request)
	return
}

func (mc *mcpConfig) handleValidateDeckSpec(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	src, errRes := mc.resolveSpecSource("validate_deck_spec", request)
	if errRes != nil {
		return errRes, nil
	}
	// The read side of the deck store: read-back, history and find return
	// what the server holds without validating it (go-slide-creator-83kru,
	// yxf1k, rq1z9).
	readArgs, errRes := parseDeckStoreReadArgs("validate_deck_spec", request)
	if errRes != nil {
		return errRes, nil
	}
	if res, handled := mc.deckSpecReadResult(ctx, "validate_deck_spec", readArgs, src); handled {
		return res, nil
	}
	var replaced []deckFindHit
	if readArgs.Replace != nil {
		if src, replaced, errRes = replaceInSpecSource("validate_deck_spec", src, readArgs); errRes != nil {
			return errRes, nil
		}
	}
	data, filename := src.Data, src.Filename
	strictness, argTemplate, rawTemplatePath, errRes := validateDeckSpecArgs(request)
	if errRes != nil {
		return errRes, nil
	}

	parsedSpec, parseDiags := semantic.Parse(filename, data)
	// Check() sees only the spec. Everything else an agent ships — a wrapped
	// title, a pattern that needs more height than the template gives it, a raw
	// slide whose pattern rejects a key — is found by rendering, so validate
	// renders: the same run render_deck_spec makes, into a scratch directory
	// (go-slide-creator-05wn, go-slide-creator-3rn3s). A spec with blocking
	// spec-level errors is still evaluated, with the errors set aside
	// (go-slide-creator-ipahe).
	eval, ds := evaluateSpecFindings(filename, data, strictness, func(spec *semantic.DeckSpec, _ []byte) specEvaluation {
		return mc.evaluateDeckSpec(withKeepValidatedRun(ctx), request, src, spec, strictness, argTemplate, rawTemplatePath)
	})
	envelope := diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{
		Subcommand:  "validate_deck_spec",
		InputSHA256: diagnostics.ComputeInputSHA256(data),
		Template:    eval.Template,
	}, ds)
	stampEnvelopeFindings(&envelope, eval.Diagnostics)
	// A spec that parses is stored even when it has findings, so the next
	// patch can fix them; dry_run stores nothing (go-slide-creator-j77xe). The
	// scratch render above stored nothing and marked nothing as rendered: this
	// commit is the call's only write, and it binds the deck to the first
	// template a call named for it (go-slide-creator-2dit4).
	outcome := mc.commitDeck(deckCommit{
		Tool: "validate_deck_spec", Src: src, Spec: data, Filename: filename,
		Template:  validateBinding(eval, rawTemplatePath),
		Store:     parsedSpec != nil && !parseDiags.HasErrors() && !src.DryRun,
		Evaluated: eval.Identity,
	})
	if outcome.Stale {
		return mc.staleDeckSpecResult(src), nil
	}
	// One remedy per finding; a patch that is complete as written is tried on
	// the spec before it is offered (go-slide-creator-micna, -vihnl).
	remedies := newRemedyContext(filename, data, outcome.DeckID)
	remedies.run = mc.specTrialRunner(ctx, request, src, strictness, argTemplate, rawTemplatePath)
	remedies.before = trialFindingsOfSpecCheck(ds)
	if eval.Evaluated {
		remedies.before = trialFindings(eval.Diagnostics)
	}
	remedies.gateUnknown = eval.RunFailed
	remedies.remedyEnvelope(&envelope, eval.Diagnostics)
	for i := range envelope.Findings {
		f := &envelope.Findings[i]
		bindSuggestedPatch(f.NextToolCall, src, outcome)
		if path, ok := f.Evidence["path"].(string); ok {
			if id := outcome.State.slideIDForPath(path); id != "" {
				f.Evidence["slide_id"] = id
			}
		}
	}
	trimEnvelopeForMCP(&envelope)
	for i := range envelope.Findings {
		// The code carries its namespace; a second copy on every finding is
		// 300 bytes of a twelve-flaw response (go-slide-creator-c2j5b).
		envelope.Findings[i].Category = ""
	}
	// One address per finding: a JSON Pointer into the spec the author sent,
	// and the slide's 1-based number (go-slide-creator-pilpn).
	shapeEnvelopeFindings(&envelope, eval.Diagnostics, newSpecDoc(filename, data))
	// The other templates the call asked about, each as its blocking findings
	// and warnings (go-slide-creator-ifkxs).
	templateResults, errRes := mc.templateResults(ctx, request, src, strictness, eval, envelope)
	if errRes != nil {
		return errRes, nil
	}

	// A note about the template's own drawing is reported once per deck_id
	// (go-slide-creator-jbu6e).
	warnings := eval.Warnings
	if n := mc.quietRepeatedFindings(outcome.DeckID, &envelope); n > 0 {
		warnings = append(slices.Clone(warnings), repeatedNotesWarning(n))
	}

	// Hand back a handle so the next call in the loop — a render, or a patched
	// re-validate — does not have to re-upload the spec (go-slide-creator-voxp).
	severities := make([]string, len(envelope.Findings))
	for i, f := range envelope.Findings {
		severities[i] = string(f.Severity)
	}
	resp := deckSpecEnvelopeResponse{
		FindingEnvelope:    envelope,
		DiagnosticsSummary: summarizeSeverities(severities, len(severities) > 0),
		TemplateSource:     eval.TemplateSource,
		Warnings:           warnings,
		Waivers:            eval.Waivers,
		Layouts:            eval.Layouts,
		TemplateResults:    templateResults,
		DeckID:             outcome.DeckID,
		Stored:             outcome.Stored,
		Revision:           outcome.Revision,
		ChangedSlides:      outcome.Changed,
		SlideChanges:       outcome.Changes,
	}
	if outcome.Stored && outcome.Revision <= 1 && eval.Evaluated && src.Handle == nil {
		resp.TemplateHints = mc.templateBriefHints(eval.Template)
	}
	if readArgs.Replace != nil {
		resp.setHits(replaced)
	}
	mcpResult, err := api.MCPSuccessResult(ctx, resp)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal validate_deck_spec response: %v", err)), nil
	}
	// A spec that cannot even be decoded (malformed document, wrong container
	// or field type) is a failed call, not a validation verdict on a deck:
	// flag it so hosts that branch on isError see it (go-slide-creator-6p9mm).
	// A decodable spec with invalid content stays an ok=false verdict.
	if parsedSpec == nil {
		mcpResult.IsError = true
	}
	return mcpResult, nil
}

// validateBinding is the template a validate_deck_spec call binds to an
// unbound deck_id: the named template, or the bring-your-own file a
// template_path argument measured on.
func validateBinding(eval specEvaluation, rawTemplatePath string) deckTemplateSource {
	hash := eval.TemplateHash
	if eval.Choice.OneOff {
		hash = ""
	}
	if rawTemplatePath != "" && eval.TemplatePath != "" && !eval.Choice.OneOff && eval.Choice.Bind == "" {
		return deckTemplateSource{TemplatePath: eval.TemplatePath, BaseDir: eval.BaseDir, Hash: hash}
	}
	return deckTemplateSource{Template: eval.Choice.Bind, BaseDir: eval.BaseDir, Hash: hash}
}

// specEvaluation is what validate_deck_spec learned by running the spec.
type specEvaluation struct {
	// Evaluated reports that the spec compiled and Diagnostics is its finding
	// set; false leaves the caller with the spec-level diagnostics.
	Evaluated   bool
	Diagnostics []semanticDiagnostic
	// Template is the template the findings were measured on; TemplateSource
	// says what chose it.
	Template       string
	TemplateSource string
	// Identity is Template in the form a handle's template identity takes:
	// the path of a bring-your-own file rather than its base name.
	Identity string
	// TemplatePath / BaseDir are the bring-your-own file and the root it was
	// vetted in, for the deck handle.
	TemplatePath string
	BaseDir      string
	// TemplateHash is the digest of the template file the run used
	// (go-slide-creator-qhhgv).
	TemplateHash string
	Warnings     []string
	Waivers      []findingWaiver
	Layouts      []string
	Choice       specTemplateChoice
	// CompileFailed reports that the spec did not compile: Diagnostics are the
	// compile diagnostics and nothing was rendered.
	CompileFailed bool
	// RunFailed reports that the run was refused or failed, so the checks made
	// on a finished deck (the quality gate) did not run.
	RunFailed bool
	// Salvaged reports that the spec has blocking spec-level errors and
	// Diagnostics also carry the findings of the rest of it
	// (go-slide-creator-ipahe).
	Salvaged bool
}

// evaluateDeckSpec compiles a parsed spec and runs it exactly as
// render_deck_spec would, returning that run's diagnostics.
func (mc *mcpConfig) evaluateDeckSpec(ctx context.Context, request mcp.CallToolRequest, src specSource, spec *semantic.DeckSpec, strictness semantic.Strictness, argTemplate, rawTemplatePath string) specEvaluation {
	choice := resolveSpecTemplateMCP(spec.Meta.Template, argTemplate, rawTemplatePath, src)
	spec = choice.evaluated(spec)
	eval := specEvaluation{Choice: choice, TemplateSource: choice.Source, Warnings: choice.Warnings}
	eval.Template = explainSpecWithTemplate(spec, choice.Default).Template

	input, compileResult, err := semantic.Compile(spec, semantic.CompileOptions{Strict: strictness, DefaultTemplate: choice.Default})
	if err != nil || input == nil {
		// A spec that does not compile reports what render reports for it: the
		// compile diagnostics, which include the post-compile preflight that
		// the spec-level check does not run.
		eval.CompileFailed = true
		if err != nil && compileResult != nil {
			eval.Evaluated = true
			eval.Diagnostics = buildSemanticRenderFailure(compileResult, err).Diagnostics
		}
		return eval
	}
	eval.Evaluated = true
	eval.Template, eval.Identity = input.Template, input.Template

	// validate must say what render will say (go-slide-creator-rs4h).
	if designViolations := compiledDesignModeDiagnostics(input); len(designViolations) > 0 {
		appendCompiledDesignModeDiags(compileResult, input)
		eval.Diagnostics = buildSemanticRenderFailure(compileResult, blockingDesignModeError(designViolations)).Diagnostics
		return eval
	}

	byo := (src.TemplatePath != "" && argTemplate == "" || rawTemplatePath != "") && spec.Meta.Template == ""
	if input.Template == "" && !byo {
		// No template anywhere: nothing to render on. Report what does not
		// depend on one and say that the rest did not run.
		eval.TemplateSource = ""
		eval.Diagnostics = templateFreeDiagnostics(compileResult, mc.templatesDir)
		return eval
	}

	dir, removeDir, dirErr := trialRenderDir()
	if dirErr != nil {
		d := diagnostics.Diagnostic{Code: string(diagnostics.CodeOutputDir), Message: "validate_deck_spec could not create its scratch directory: " + dirErr.Error(), Severity: diagnostics.SeverityError}
		eval.Diagnostics = []semanticDiagnostic{semanticDiagFromCompile(d)}
		return eval
	}
	defer removeDir()
	run := mc.runCompiledDeckSpec(ctx, "validate_deck_spec", request, src, spec, input, compileResult, specRunOptions{
		ArgTemplate:      argTemplate,
		RawTemplatePath:  rawTemplatePath,
		OutputDir:        dir,
		OutputFilename:   "validate.pptx",
		OutputValidation: "strict",
		Start:            time.Now(),
	})
	eval.TemplateHash = run.TemplateHash
	if run.TemplatePath != "" {
		eval.Template, eval.Identity = filepath.Base(run.TemplatePath), byoTemplateIdentity(run.TemplatePath)
		eval.TemplatePath, eval.BaseDir = run.TemplatePath, run.BaseDir
	} else if src.TemplatePath == "" {
		// A named template stores the root too: a render by deck_id resolves
		// the deck's relative images against it (go-slide-creator-1oq7q).
		eval.BaseDir = run.BaseDir
	}
	if run.Early != nil {
		// The run could not start (an unresolvable template): render answers
		// with these findings alone, so validate does too.
		eval.Diagnostics = earlyRunDiagnostics(run, input, compileResult)
		return eval
	}
	eval.Diagnostics = run.Result.Diagnostics
	eval.Waivers = run.Result.Waivers
	eval.Layouts = run.Result.Layouts
	eval.RunFailed = !run.Result.OK
	// validate says what render says: the run's own notices (a slide that
	// continues on a "(cont.)" page, grid warnings) are not dropped
	// (go-slide-creator-hcwrh).
	eval.Warnings = append(eval.Warnings, run.Result.Warnings...)
	if spec.Meta.Template == "" && choice.Source != "deck_id" {
		eval.Warnings = append(eval.Warnings, unpinnedTemplateWarning(eval.Template, choice.Source))
	}
	return eval
}

// earlyRunDiagnostics is the finding set of a run that could not start (an
// unresolvable template), shared by validate_deck_spec and render_deck_spec so
// both report the same one: the early findings plus the deck-level storyline
// findings. Those read only the compiled slides, so they are measured without
// a template: a patch that fixes the template must not be charged with them
// when they surface on the next call (go-slide-creator-k6g7p).
func earlyRunDiagnostics(run specRunOutcome, input *PresentationInput, cr *semantic.CompileResult) []semanticDiagnostic {
	out := []semanticDiagnostic{}
	for _, d := range run.EarlyDiagnostics {
		out = append(out, semanticDiagFromCompile(d))
	}
	return withStorylineFindings(out, input, cr)
}

// withStorylineFindings adds the deck-level storyline findings to the findings
// of a run that stopped before it had a template; every such early return
// (MCP, CLI and HTTP render) goes through it.
func withStorylineFindings(have []semanticDiagnostic, input *PresentationInput, cr *semantic.CompileResult) []semanticDiagnostic {
	story := collectStorylineFindings(authoredView(input))
	return mergeStaticDiagnostics(have, finishFitDiagnostics(cr.SourceMap, cr.IR, story))
}

// templateResult is a spec's verdict on one template: whether it renders
// ready there, and the findings that block or warn. Notes (info) are counted
// in the summary and left out.
type templateResult struct {
	Template string                  `json:"template"`
	OK       bool                    `json:"ok"`
	Summary  string                  `json:"summary"`
	Findings []templateResultFinding `json:"findings,omitempty"`
}

type templateResultFinding struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	Path        string `json:"path"`
	SlideNumber int    `json:"slide_number,omitempty"`
	Occurrences int    `json:"occurrences,omitempty"`
	Message     string `json:"message"`
}

// maxTemplateResults bounds how many templates one call measures on.
const maxTemplateResults = 16

// templateResults evaluates the spec on every template the call's templates
// argument lists. The call's own template, when listed, is reported from the
// evaluation already made.
func (mc *mcpConfig) templateResults(ctx context.Context, request mcp.CallToolRequest, src specSource, strictness semantic.Strictness, own specEvaluation, ownEnvelope diagnostics.FindingEnvelope) ([]templateResult, *mcp.CallToolResult) {
	raw, present := request.GetArguments()["templates"]
	if !present || raw == nil {
		return nil, nil
	}
	list, ok := raw.([]any)
	if !ok || len(list) == 0 {
		return nil, argInvalidValue("validate_deck_spec", diagnostics.CodeInvalidParameter, "templates",
			`templates must be a non-empty list of template names, or ["all"]`, "array", []any{"midnight-blue", "warm-coral"}, nil)
	}
	var names []string
	for _, v := range list {
		name, isText := v.(string)
		name = strings.TrimSpace(name)
		if !isText || name == "" {
			return nil, argInvalidValue("validate_deck_spec", diagnostics.CodeInvalidParameter, "templates",
				`templates must be a non-empty list of template names, or ["all"]`, "array", []any{"midnight-blue", "warm-coral"}, nil)
		}
		if name == "all" {
			names = append(names, embeddedTemplateNames()...)
			continue
		}
		names = append(names, name)
	}
	seen := map[string]bool{}
	out := make([]templateResult, 0, len(names))
	doc := newSpecDoc(src.Filename, src.Data)
	// A deck-level storyline finding does not depend on the template: the
	// envelope reports it once, and no template entry repeats it
	// (go-slide-creator-jbu6e).
	shared := map[string]bool{}
	for _, f := range ownEnvelope.Findings {
		if code := bareCode(f.Code); deckLevelStoryline[code] {
			shared[code] = true
		}
	}
	for _, name := range names {
		if seen[name] || len(out) == maxTemplateResults {
			continue
		}
		seen[name] = true
		if name == own.Template {
			out = append(out, summarizeTemplateResult(name, ownEnvelope, shared))
			continue
		}
		eval, ds := evaluateSpecFindings(src.Filename, src.Data, strictness, func(spec *semantic.DeckSpec, _ []byte) specEvaluation {
			return mc.evaluateDeckSpec(ctx, request, src, spec, strictness, name, "")
		})
		envelope := diagnostics.BuildEnvelope(diagnostics.EnvelopeOptions{Subcommand: "validate_deck_spec", Template: name}, ds)
		shapeEnvelopeFindings(&envelope, eval.Diagnostics, doc)
		out = append(out, summarizeTemplateResult(name, envelope, shared))
	}
	return out, nil
}

// deckLevelStoryline are the findings about the deck's storyline, the same on
// every template.
var deckLevelStoryline = map[string]bool{
	patterns.ErrCodeNoExecutiveSummary:      true,
	patterns.ErrCodeClosingWithoutNextSteps: true,
}

// summarizeTemplateResult reduces one template's finding envelope, already
// addressed in the authored spec, to its verdict.
func summarizeTemplateResult(name string, envelope diagnostics.FindingEnvelope, shared map[string]bool) templateResult {
	res := templateResult{Template: name, OK: envelope.OK, Summary: envelope.Summary}
	for _, f := range envelope.Findings {
		if f.Severity == diagnostics.SeverityInfo || f.Path == nil || shared[bareCode(f.Code)] {
			continue
		}
		entry := templateResultFinding{Code: f.Code, Severity: string(f.Severity), Path: *f.Path, Occurrences: f.Occurrences, Message: f.Message}
		if f.SlideNumber != nil {
			entry.SlideNumber = *f.SlideNumber
		}
		res.Findings = append(res.Findings, entry)
	}
	return res
}

// specTrialRunner returns the function that validates a variant of the call's
// spec exactly as the call's own spec is validated: same template choice, same
// strictness, a scratch render. It stores nothing.
func (mc *mcpConfig) specTrialRunner(ctx context.Context, request mcp.CallToolRequest, src specSource, strictness semantic.Strictness, argTemplate, rawTemplatePath string) func([]byte) ([]trialFinding, bool) {
	return func(spec []byte) ([]trialFinding, bool) {
		trial := src
		trial.Data, trial.Filename = spec, jsonSpecFilename(src.Filename)
		eval, ds := evaluateSpecFindings(trial.Filename, spec, strictness, func(parsed *semantic.DeckSpec, _ []byte) specEvaluation {
			return mc.evaluateDeckSpec(ctx, request, trial, parsed, strictness, argTemplate, rawTemplatePath)
		})
		if eval.Evaluated {
			return trialFindings(eval.Diagnostics), true
		}
		return trialFindingsOfSpecCheck(ds), true
	}
}

// templateFreeDiagnostics is the finding set of a compiled deck with no
// template to render on: its compile diagnostics and one blocking finding at
// meta.template, because render refuses such a spec. No fit finding is
// measured: geometry on no template is not a measurement
// (go-slide-creator-yg9p9).
func templateFreeDiagnostics(cr *semantic.CompileResult, templatesDir string) []semanticDiagnostic {
	var diags []semanticDiagnostic
	for _, d := range cr.Diagnostics {
		diags = append(diags, semanticDiagFromCompile(d))
	}
	missing := semanticTemplateDiagnostic("", templatesDir, diagnostics.CodeTemplateNotFound, errTemplateNameNotFound)
	missing.Message = "no template: the spec pins none, the call names none and meta.archetype is unset; set meta.template, pass the template argument (CLI: --template), or pass template_path"
	diags = append(diags, semanticDiagFromCompile(*missing))
	return diags
}

// deckSpecEnvelopeResponse is the validate_deck_spec envelope plus the deck
// handle fields. The envelope is inlined, so every field agents already branch
// on keeps its place at the top level.
type deckSpecEnvelopeResponse struct {
	diagnostics.FindingEnvelope
	// TemplateSource says what chose the envelope's template: "meta.template",
	// "template argument", "deck_id" or "archetype default"
	// (go-slide-creator-2dit4).
	TemplateSource string `json:"template_source,omitempty"`
	// DiagnosticsSummary counts the findings that ask for an edit (errors,
	// warnings) against those that only inform.
	DiagnosticsSummary *diagnostics.DiagnosticsSummary `json:"diagnostics_summary,omitempty"`
	// Warnings are call-level notes that are not findings on the deck: an
	// unpinned template, an argument the spec overrides.
	Warnings []string `json:"warnings,omitempty"`
	// Waivers records the storyline findings the deck waived.
	Waivers []findingWaiver `json:"waivers,omitempty"`
	// Layouts is each slide's host layout, or why a pattern draws it.
	Layouts []string `json:"layouts,omitempty"`
	// TemplateResults is the spec's verdict on each template the call listed in
	// templates (go-slide-creator-ifkxs).
	TemplateResults []templateResult `json:"template_results,omitempty"`
	DeckID          string           `json:"deck_id,omitempty"`
	// TemplateHints is the template's layout_map and brand risks, on a deck's
	// first validate: agents that never pass template to get_started still
	// learn what the template draws (go-slide-creator-rzdmr).
	TemplateHints *getStartedTemplate `json:"template_hints,omitempty"`
	// Stored says whether deck_id now holds the spec this call acted on, and
	// Revision which revision that is (go-slide-creator-j77xe).
	Stored   bool `json:"stored"`
	Revision int  `json:"revision,omitempty"`
	// ChangedSlides lists the 0-based slides that look different from the
	// stored revision the call started from; SlideChanges classifies every
	// affected slide (go-slide-creator-v5e9h). ChangedSlides is always present.
	ChangedSlides []int         `json:"changed_slides"`
	SlideChanges  []slideChange `json:"slide_changes,omitempty"`

	// Read results (read / find / replace).
	Spec      json.RawMessage     `json:"spec,omitempty"`
	Slide     json.RawMessage     `json:"slide,omitempty"`
	SlideRef  *slideRef           `json:"slide_ref,omitempty"`
	Hits      *[]deckFindHit      `json:"hits,omitempty"`
	HitCount  *int                `json:"hit_count,omitempty"`
	Revisions []deckRevisionEntry `json:"revisions,omitempty"`
	Slides    []deckSlideHistory  `json:"slides,omitempty"`
	// Diff answers read "diff:A..B": revision B against revision A.
	Diff *deckRevisionDiff `json:"diff,omitempty"`
}

// replaceInSpecSource applies find + replace to the call's spec as one edit
// and returns the rewritten hits (go-slide-creator-yxf1k).
func replaceInSpecSource(tool string, src specSource, a deckStoreReadArgs) (specSource, []deckFindHit, *mcp.CallToolResult) {
	canonical, name := canonicalSpec(src.Filename, src.Data)
	var doc any
	if err := json.Unmarshal(canonical, &doc); err != nil {
		return src, nil, argInvalidValue(tool, diagnostics.CodeInvalidParameter, "find",
			fmt.Sprintf("the spec could not be decoded for find: %v", err), "string", nil, nil)
	}
	next := 0
	if src.Handle != nil {
		next = src.Handle.NextSlideID
	}
	assignSlideIDs(doc, next)
	withIDs, err := json.Marshal(doc)
	if err != nil {
		return src, nil, argInvalidValue(tool, diagnostics.CodeInvalidParameter, "find",
			fmt.Sprintf("the spec could not be re-encoded: %v", err), "string", nil, nil)
	}
	hits, ops := findInSpec(doc, specDeckState(name, withIDs, src.Template), a.Find, a.Replace)
	if len(ops) == 0 {
		return src, hits, nil
	}
	rewritten, err := json.Marshal(doc)
	if err != nil {
		return src, nil, argInvalidValue(tool, diagnostics.CodeInvalidParameter, "replace",
			fmt.Sprintf("the rewritten spec could not be re-encoded: %v", err), "string", nil, nil)
	}
	src.Data, src.Filename = rewritten, name
	src.RawPatch = append(append([]any{}, src.RawPatch...), ops...)
	return src, hits, nil
}

// --- compile_deck_spec ------------------------------------------------------

// compileDeckSpecResponse is the compact result of compile_deck_spec. By
// default it reports only the compiled-deck summary and any diagnostics; the
// full raw PresentationInput JSON is included under compiled_json ONLY when the
// caller passes include_compiled_json=true (the compiled deck can be large).
type compileDeckSpecResponse struct {
	OK           bool                 `json:"ok"`
	SlideCount   int                  `json:"slide_count,omitempty"`
	Template     string               `json:"template,omitempty"`
	Warnings     []string             `json:"warnings,omitempty"`
	Diagnostics  []semanticDiagnostic `json:"diagnostics,omitempty"`
	CompiledJSON json.RawMessage      `json:"compiled_json,omitempty"`
	Error        string               `json:"error,omitempty"`
}

func mcpCompileDeckSpecTool() mcp.Tool {
	return mcp.NewTool("compile_deck_spec",
		mcp.WithDescription(`Compile a semantic DeckSpec into raw PresentationInput. Returns {ok, slide_count, template, diagnostics[]} without the full deck by default; include_compiled_json=true adds compiled_json for validate_input or generate_presentation. Parse errors use a finding envelope; unknown kinds include available kinds and a discovery call. Other blocking failures return ok=false with diagnostics. Specs that name layouts are bound to the selected template before raw export.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaCompileDeckSpec)),
		deckSpecArg("The semantic DeckSpec to compile, as a JSON object ({meta:{…}, slides:[{kind, …}]}). A raw YAML/JSON string is also accepted."),
		mcp.WithString("strict",
			mcp.Description("Advisory-rule strictness: off, warn (default), or strict."),
			mcp.Enum("off", "warn", "strict"),
		),
		mcp.WithString("template",
			mcp.Description("Template to compile for; overrides meta.template for this call. Use list_templates to discover names."),
		),
		mcp.WithBoolean("include_compiled_json",
			mcp.Description("When true, include the full compiled raw PresentationInput under compiled_json. Defaults to false (compact output)."),
		),
	)
}

func (mc *mcpConfig) handleCompileDeckSpec(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	data, filename, errRes := semanticSpecBytes("compile_deck_spec", request)
	if errRes != nil {
		return errRes, nil
	}
	strictness, errRes := semanticStrictArg("compile_deck_spec", request)
	if errRes != nil {
		return errRes, nil
	}
	templateName, _, errRes := semanticOptionalString("compile_deck_spec", "template", request)
	if errRes != nil {
		return errRes, nil
	}
	includeJSON, errRes := semanticOptionalBool("compile_deck_spec", "include_compiled_json", request)
	if errRes != nil {
		return errRes, nil
	}

	doc := newSpecDoc(filename, data)
	spec, parseDiags := semantic.Parse(filename, data)
	if parseDiags.HasErrors() {
		ds := parseDiags.ToDiagnostics()
		enrichSemanticKindDiagnostics(ds)
		result := api.MCPDiagnosticsError(ds)
		if envelope, ok := result.StructuredContent.(diagnostics.FindingEnvelope); ok {
			shapeEnvelopeFindings(&envelope, nil, doc)
			result.StructuredContent = envelope
		}
		return result, nil
	}

	// The template argument replaces meta.template for this call, as it does
	// on validate_deck_spec and render_deck_spec (go-slide-creator-fjuhm).
	choice := resolveSpecTemplateMCP(spec.Meta.Template, templateName, "", specSource{})
	spec = choice.evaluated(spec)

	input, result, err := semantic.Compile(spec, semantic.CompileOptions{
		Strict:          strictness,
		DefaultTemplate: templateName,
	})
	if err != nil {
		res := compileDeckSpecResponse{OK: false, Error: err.Error(), Warnings: choice.Warnings}
		if result != nil {
			for _, d := range result.Diagnostics {
				res.Diagnostics = append(res.Diagnostics, semanticDiagFromCompile(d))
			}
		}
		shapeRenderDiagnostics(res.Diagnostics, doc)
		return semanticSuccessOrInternal(ctx, "compile_deck_spec", res)
	}

	if hasTemplateLayoutChoice(result.IR) {
		if err := mc.bindCompileDeckLayouts(input, result); err != nil {
			d := semanticTemplateDiagnostic(input.Template, mc.templatesDir, templateResolutionCode(err), err)
			d.Message += ". Select the template by name, or use render_deck_spec with template_path for a local template."
			result.Diagnostics = append(result.Diagnostics, *d)
		}
	}

	// Constrained mode is enforced here too: the raw_json2pptx escape hatch
	// carries an author's slide payload straight through, so the same
	// shape_grid must get the same verdict whichever path compiled it
	// (go-slide-creator-rs4h).
	designViolations := compiledDesignModeDiagnostics(input)

	res := compileDeckSpecResponse{OK: len(designViolations) == 0, SlideCount: len(input.Slides), Template: input.Template, Warnings: choice.Warnings}
	if result != nil {
		for _, d := range result.Diagnostics {
			res.Diagnostics = append(res.Diagnostics, semanticDiagFromCompile(d))
		}
	}
	for _, d := range specDesignModeViolations(designViolations, result) {
		res.Diagnostics = append(res.Diagnostics, semanticDiagFromCompile(d))
	}
	shapeRenderDiagnostics(res.Diagnostics, doc)
	if err := blockingDesignModeError(designViolations); err != nil {
		res.Error = err.Error()
		return semanticSuccessOrInternal(ctx, "compile_deck_spec", res)
	}
	// A blocking diagnostic is never beside ok:true: placeholder copy the
	// product itself emitted compiles, and still is not a deck
	// (go-slide-creator-327g6).
	if blocking := blockingFindingReasons(res.Diagnostics); len(blocking) > 0 {
		res.OK = false
		res.Error = "the spec compiles but is not ready: " + strings.Join(blocking, "; ")
		return semanticSuccessOrInternal(ctx, "compile_deck_spec", res)
	}
	if includeJSON {
		raw, err := json.Marshal(input)
		if err != nil {
			return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal compiled deck: %v", err)), nil
		}
		res.CompiledJSON = raw
	}
	return semanticSuccessOrInternal(ctx, "compile_deck_spec", res)
}

func hasTemplateLayoutChoice(ir *semantic.DeckIR) bool {
	if len(ir.LayoutMap) > 0 {
		return true
	}
	for _, slide := range ir.Slides {
		name, _ := slide.Body["layout"].(string)
		name = strings.TrimSpace(name)
		if name != "" && !layout.IsCanonicalName(strings.ToLower(name)) {
			return true
		}
	}
	return false
}

// bindCompileDeckLayouts applies the same template binding as rendering when
// the author names a layout. A missing template is reported before exporting
// raw JSON, which otherwise cannot carry an unresolved semantic layout name.
func (mc *mcpConfig) bindCompileDeckLayouts(input *PresentationInput, result *semantic.CompileResult) error {
	path, cleanup, err := resolveTemplatePath(input.Template, mc.templatesDir)
	if err != nil {
		return err
	}
	defer cleanup()
	analysis, err := analyzeAndInstallFonts(path, mc.cache)
	if err != nil {
		return err
	}
	applyDefaults(input)
	resolveInputNamedSettingsForDir(mc.templatesDir, input)
	bindSemanticAnalyzedLayouts(input, result, analysis, path)
	return nil
}

// --- render_deck_spec -------------------------------------------------------

// renderDeckSpecResponse is the compact result of render_deck_spec: the target
// one-call flow from a semantic spec to a rendered .pptx. It carries the
// artifact path, a quality summary, render/compile diagnostics mapped back to
// the semantic source paths the author wrote, and an explanation summary of the
// compiler's planned decisions.
type renderDeckSpecResponse struct {
	OK                   bool   `json:"ok"`
	Success              bool   `json:"success"`
	PptxPath             string `json:"pptx_path,omitempty"`
	Overwrote            bool   `json:"overwrote,omitempty"`
	DeterministicReady   *bool  `json:"deterministic_ready,omitempty"`
	Publishable          *bool  `json:"publishable,omitempty"`
	ManualReviewRequired *bool  `json:"manual_review_required,omitempty"`

	BlockingReasons              []string             `json:"blocking_reasons,omitempty"`
	DeterministicBlockingReasons []string             `json:"deterministic_blocking_reasons,omitempty"`
	Template                     string               `json:"template,omitempty"`
	SlideCount                   int                  `json:"slide_count,omitempty"`
	ContentHash                  string               `json:"content_hash,omitempty"`
	DurationMs                   int64                `json:"duration_ms,omitempty"`
	Quality                      *QualityScore        `json:"quality_summary,omitempty"`
	Warnings                     []string             `json:"warnings,omitempty"`
	Diagnostics                  []semanticDiagnostic `json:"diagnostics,omitempty"`
	// DiagnosticsSummary rolls the deck's findings up into those that ask for
	// an edit (errors, warnings) and those that only inform, counted before a
	// compact patch response drops unchanged slides' infos.
	DiagnosticsSummary *diagnostics.DiagnosticsSummary `json:"diagnostics_summary,omitempty"`
	// Waivers records the storyline findings the deck waived (meta.waivers or
	// its archetype) and how many findings each turned into an advisory.
	Waivers     []findingWaiver           `json:"waivers,omitempty"`
	Explanation *semantic.DeckExplanation `json:"explanation_summary,omitempty"`
	Error       string                    `json:"error,omitempty"`

	// DiagnosticsOmitted counts the diagnostics a compact patch response left
	// out: non-blocking findings on slides the patch did not change.
	DiagnosticsOmitted int `json:"diagnostics_omitted,omitempty"`

	// DeckID is the handle for the spec this render used. Send it as deck_id on
	// the next call instead of re-uploading the spec (go-slide-creator-voxp).
	DeckID string `json:"deck_id,omitempty"`
	// Stored says whether deck_id now holds the spec this call rendered: a
	// refused patched render and a dry run store nothing. Revision numbers the
	// stored spec (go-slide-creator-j77xe).
	Stored   bool `json:"stored"`
	Revision int  `json:"revision,omitempty"`
	// ChangedSlides names the 0-based slides that LOOK different from the last
	// rendered revision (every slide on a first render), so only those
	// thumbnails need pulling. Always present. SlideChanges classifies every
	// affected slide, including the ones that only moved, were renumbered or
	// had their notes edited (go-slide-creator-v5e9h).
	ChangedSlides []int         `json:"changed_slides"`
	SlideChanges  []slideChange `json:"slide_changes,omitempty"`
	// Slides is the deck's table of contents: id, index and slide_number per
	// slide (go-slide-creator-1w3uo). A compact patch response leaves it out;
	// slide_changes already names every slide whose index moved.
	Slides          []slideRef            `json:"slides,omitempty"`
	ChartExhibits   []render.ChartExhibit `json:"chart_exhibits,omitempty"`
	renderedSources []int

	// compact selects the patch-render encoding of the two summaries; see
	// MarshalJSON.
	compact bool
	// NextToolCall chains the loop: the first blocking diagnostic's fix, else
	// render_deck_thumbnails for the changed slides (go-slide-creator-z3pbp).
	NextToolCall *patterns.ToolCallSuggestion `json:"next_tool_call,omitempty"`
	// ReviewContract is the submit_visual_review argument shape, when the render is
	// deterministically ready to be reviewed
	// (go-slide-creator-e0qsy).
	ReviewContract string `json:"review_contract,omitempty"`
}

// semanticRenderToMCP adapts the CLI-shaped semanticRenderResult into the MCP
// render response, attaching the planned-decisions explanation and exposing the
// artifact path as pptx_path / the ok flag as success (the stable field names
// agents already branch on for generate_presentation).
func semanticRenderToMCP(r semanticRenderResult, explanation *semantic.DeckExplanation) renderDeckSpecResponse {
	severities := make([]string, len(r.Diagnostics))
	for i, d := range r.Diagnostics {
		severities[i] = d.Severity
	}
	return renderDeckSpecResponse{
		DiagnosticsSummary:   summarizeSeverities(severities, len(r.Diagnostics) > 0),
		OK:                   r.OK,
		Success:              r.OK,
		PptxPath:             r.OutputPath,
		Overwrote:            r.Overwrote,
		DeterministicReady:   r.DeterministicReady,
		Publishable:          r.Publishable,
		ManualReviewRequired: r.ManualReviewRequired,

		BlockingReasons:              r.BlockingReasons,
		DeterministicBlockingReasons: r.DeterministicBlockingReasons,
		Template:                     r.Template,
		SlideCount:                   r.SlideCount,
		renderedSources:              r.renderedSources,
		ContentHash:                  r.ContentHash,
		DurationMs:                   r.DurationMs,
		Quality:                      r.Quality,
		Warnings:                     r.Warnings,
		Diagnostics:                  r.Diagnostics,
		Waivers:                      r.Waivers,
		Explanation:                  explanation,
		Error:                        r.Error,
	}
}

func mcpRenderDeckSpecTool() mcp.Tool {
	return withSpecOrDeckIDChoice(mcp.NewTool("render_deck_spec", withToolOptions([]mcp.ToolOption{
		mcp.WithDescription(`Compile a DeckSpec and render it to a .pptx — the recommended one-call path for a NEW deck. Returns {success, pptx_path, deterministic_ready, publishable, blocking_reasons[], quality_summary, diagnostics[], waivers[], explanation_summary, chart_exhibits[]}. Use chart_exhibits format and edit_data to decide whether each delivered exhibit supports PowerPoint Edit Data. success/ok mean the artifact was WRITTEN; deterministic_ready means no blocking diagnostic (severity error, blocking:true) remains, and deterministic_blocking_reasons names each by code and path. publishable also needs an approved all-slide visual verdict and is false on a fresh render: render every slide with render_deck_thumbnails, inspect the images, then record the verdict with submit_visual_review. diagnostics are validate_deck_spec's findings for the same spec and template, at JSON Pointer paths; quality_summary is an input heuristic (0-100, basis="input"; not a visual verdict). Parse/template errors use a finding envelope; other failures use success=false. Check stored and revision before retrying edits. dry_run:true writes a separate preview PPTX without saving the spec.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaRenderDeckSpec)),
		deckSpecOrHandleArg("The DeckSpec to render: a JSON object ({meta:{…}, slides:[{kind, …}]}) or a YAML/JSON string. Resent with the same title, template and slide ids, it is the next revision of its deck_id."),
	}, deckHandleToolParams("render_deck_spec"), []mcp.ToolOption{
		mcp.WithBoolean("verbose",
			mcp.Description("true: full summaries on a patch render (default: changed slides only)."),
		),
		mcp.WithString("strict",
			mcp.Description("Advisory-rule strictness: off, warn (default), or strict."),
			mcp.Enum("off", "warn", "strict"),
		),
		mcp.WithString("template",
			mcp.Description("Template for this call; overrides meta.template (patch /meta/template to keep it). The first named binds the deck_id."),
		),
		mcp.WithString("template_path",
			mcp.Description("Local .pptx to render with (a template the server lacks), inside base_dir. Not with template; meta.template wins. Check its layouts first: examine_template(template_path=...)."),
		),
		mcp.WithString("base_dir",
			mcp.Description("Absolute directory that asset paths in the spec and template_path resolve against and stay inside. Default: the deck_id's last render root, else the server CWD."),
		),
		mcp.WithString("output_validation",
			mcp.Description("Post-generation output validation (default strict: refuses to emit a deck with text overflow)."),
			mcp.Enum("off", "warn", "strict"),
		),
		mcp.WithString("output_filename",
			mcp.Description("Filename for the rendered .pptx (path components stripped, .pptx added). Omitted: derived from meta.title and a spec digest, so re-rendering is idempotent. overwrote:true reports a replaced file."),
		),
	})...))
}

// renderOutputValidationArg reads render_deck_spec's output_validation
// argument; it defaults to strict.
func renderOutputValidationArg(request mcp.CallToolRequest) (string, *mcp.CallToolResult) {
	v, present, errRes := semanticOptionalString("render_deck_spec", "output_validation", request)
	if errRes != nil {
		return "", errRes
	}
	if !present || v == "" {
		return "strict", nil
	}
	parsed, perr := parseOutputValidation(v)
	if perr != nil {
		return "", argInvalidValue("render_deck_spec", "INVALID_PARAMETER", "output_validation",
			fmt.Sprintf("invalid output_validation %q: must be off, warn, or strict", v), "string", "strict", nil)
	}
	return parsed, nil
}

func (mc *mcpConfig) handleRenderDeckSpec(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	src, errRes := mc.resolveSpecSource("render_deck_spec", request)
	if errRes != nil {
		return errRes, nil
	}
	if err := ctx.Err(); err != nil {
		return api.MCPSimpleError(diagnostics.CodeGenerationFailed, err.Error()), nil
	}
	data, filename := src.Data, src.Filename
	verbose, errRes := semanticOptionalBool("render_deck_spec", "verbose", request)
	if errRes != nil {
		return errRes, nil
	}
	strictness, errRes := semanticStrictArg("render_deck_spec", request)
	if errRes != nil {
		return errRes, nil
	}
	templateName, _, errRes := semanticOptionalString("render_deck_spec", "template", request)
	if errRes != nil {
		return errRes, nil
	}
	// A handle remembers the template it is bound to. Without this,
	// re-rendering a stored deck without repeating the template argument would
	// silently restyle it (go-slide-creator-voxp).
	argTemplate := templateName
	rawTemplatePath, _, errRes := semanticOptionalString("render_deck_spec", "template_path", request)
	if errRes != nil {
		return errRes, nil
	}

	outputFilename, _, errRes := semanticOptionalString("render_deck_spec", "output_filename", request)
	if errRes != nil {
		return errRes, nil
	}

	outputValidation, errRes := renderOutputValidationArg(request)
	if errRes != nil {
		return errRes, nil
	}

	startTime := time.Now()
	var choice specTemplateChoice
	var run specRunOutcome
	finish := func(res renderDeckSpecResponse) (*mcp.CallToolResult, error) {
		return mc.finishSpecRequest(ctx, request, src, res, choice, &run, strictness, argTemplate, rawTemplatePath, verbose)
	}

	// Parse the spec. A parse error is fatal and has no source map yet, so the
	// findings carry their native semantic paths.
	spec, parseDiags := semantic.Parse(filename, data)
	if parseDiags.HasErrors() {
		mc.logRenderEvent(ctx, mcp.LoggingLevelWarning, "deck spec parse failed", map[string]any{"tool": "render_deck_spec"})
		// The findings validate_deck_spec reports for the same spec: every
		// spec-level problem in one pass, and the findings of the slides the
		// errors do not touch (go-slide-creator-ipahe).
		eval, ds := evaluateSpecFindings(filename, data, strictness, func(reduced *semantic.DeckSpec, _ []byte) specEvaluation {
			return mc.evaluateDeckSpec(ctx, request, src, reduced, strictness, argTemplate, rawTemplatePath)
		})
		return specFailureResult(filename, data, eval, ds), nil
	}

	// meta.template outranks the template / template_path arguments. That was
	// silent: an agent that passed template=X rendered Y and never knew why
	// (go-slide-creator-6p9mm). Say which one won and how to switch.
	choice = resolveSpecTemplateMCP(spec.Meta.Template, argTemplate, rawTemplatePath, src)
	spec = choice.evaluated(spec)
	templateName = choice.Default

	// The handle keeps the guarded template_path and its root even when the
	// spec does not compile, so the next validate measures on the file and
	// not on "no template" (go-slide-creator-k2v61).
	if bd, tp, d := semanticRenderRoots(request, src, argTemplate, rawTemplatePath, spec.Meta.Template); d == nil {
		run.BaseDir, run.TemplatePath = bd, tp
	}

	mc.logRenderEvent(ctx, mcp.LoggingLevelInfo, "deck render started", map[string]any{
		"tool": "render_deck_spec", "slide_count": semantic.ExpandedSlideCount(spec), "template": spec.Meta.Template,
	})

	// The explanation is a pure projection of the plan and works even when the
	// spec still carries advisory findings, so compute it up front.
	explanation := explainSpecWithTemplate(spec, templateName)

	// Validate + compile to a raw PresentationInput. Blocking findings abort the
	// render with the diagnostics surfaced on the result.
	input, compileResult, err := semantic.Compile(spec, semantic.CompileOptions{
		Strict:          strictness,
		DefaultTemplate: templateName,
	})
	if err != nil {
		mc.logRenderEvent(ctx, mcp.LoggingLevelWarning, "deck spec compilation failed", map[string]any{"tool": "render_deck_spec"})
		failure := buildSemanticRenderFailure(compileResult, err)
		// A spec that does not compile still reports the findings of the slides
		// its errors do not touch, as validate_deck_spec does.
		if eval, ok := salvagedEvaluation(filename, data, strictness, func(reduced *semantic.DeckSpec, _ []byte) specEvaluation {
			return mc.evaluateDeckSpec(ctx, request, src, reduced, strictness, argTemplate, rawTemplatePath)
		}); ok {
			failure.Diagnostics = eval.Diagnostics
			failure.Warnings = append(failure.Warnings, eval.Warnings...)
			failure.Waivers = eval.Waivers
		}
		return finish(semanticRenderToMCP(failure, &explanation))
	}

	reconcileExplanationWithCompiled(&explanation, input)

	// Constrained mode is enforced before rendering: the raw_json2pptx escape
	// hatch passes an author's slide payload through unchanged, and the same
	// payload is refused by generate_presentation (go-slide-creator-rs4h).
	if designViolations := compiledDesignModeDiagnostics(input); len(designViolations) > 0 {
		mc.logRenderEvent(ctx, mcp.LoggingLevelWarning, "deck render refused by design mode", map[string]any{"tool": "render_deck_spec"})
		appendCompiledDesignModeDiags(compileResult, input)
		failure := buildSemanticRenderFailure(compileResult, blockingDesignModeError(designViolations))
		return finish(semanticRenderToMCP(failure, &explanation))
	}

	// Run the compiled deck through the shared runner. validate_deck_spec calls
	// the same function with a scratch output directory, which is what makes
	// its findings this render's findings (go-slide-creator-3rn3s).
	run = mc.runCompiledDeckSpec(ctx, "render_deck_spec", request, src, spec, input, compileResult, specRunOptions{
		ArgTemplate:       argTemplate,
		RawTemplatePath:   rawTemplatePath,
		OutputDir:         mc.outputDir,
		OutputFilename:    outputFilename,
		DefaultOutputSpec: specWithoutSlideIDs(data),
		OutputValidation:  outputValidation,
		Start:             startTime,
		Stage:             true,
	})
	run.ChartNative = input != nil && input.ChartOutput == "native"
	defer run.Staged.discard()
	if err := cmp.Or(ctx.Err(), run.StageError); err != nil {
		return api.MCPSimpleError(diagnostics.CodeGenerationFailed, err.Error()), nil
	}
	if run.Early != nil {
		if len(run.EarlyDiagnostics) == 0 {
			return run.Early, nil
		}
		// The finding envelope validate_deck_spec returns for the same run.
		eval := specEvaluation{Diagnostics: collapseDiagnostics(earlyRunDiagnostics(run, input, compileResult))}
		ds := envelopeDiagnostics(eval.Diagnostics)
		enrichSemanticKindDiagnostics(ds)
		return specFailureResult(filename, data, eval, ds), nil
	}
	// Layouts are bound by the run: name the host it chose, as validate's
	// layouts list does (go-slide-creator-i2djn).
	reconcileExplanationWithHosts(&explanation, compileResult)
	if !run.Result.OK {
		mc.logRenderEvent(ctx, mcp.LoggingLevelWarning, "deck render failed", map[string]any{"tool": "render_deck_spec"})
		return finish(semanticRenderToMCP(run.Result, &explanation))
	}
	res := semanticRenderToMCP(run.Result, &explanation)
	res.PptxPath = run.Staged.destination
	result, err := finish(res)
	if err == nil && result != nil && !result.IsError {
		mc.logRenderEvent(ctx, mcp.LoggingLevelInfo, "deck render finished", map[string]any{
			"tool": "render_deck_spec", "slide_count": len(input.Slides), "pptx_path": res.PptxPath,
			"duration_ms": time.Since(startTime).Milliseconds(),
		})
	}
	// The deck itself, as a resource a host can read without touching the
	// server's filesystem (go-slide-creator-fx52).
	return withDeckResourceLink(result, res.PptxPath), err
}

// finishSpecRequest resolves the stored binding and constructs the render response.
func (mc *mcpConfig) finishSpecRequest(ctx context.Context, request mcp.CallToolRequest, src specSource, res renderDeckSpecResponse, choice specTemplateChoice, run *specRunOutcome, strictness semantic.Strictness, argTemplate, rawTemplatePath string, verbose bool) (*mcp.CallToolResult, error) {
	byoTemplatePath, assetBaseDir, templateHash := run.TemplatePath, run.BaseDir, run.TemplateHash
	// The handle keeps the template it is bound to; only the first call
	// that names one binds it (go-slide-creator-2dit4).
	stored := deckTemplateSource{Template: choice.Bind, BaseDir: assetBaseDir}
	if byoTemplatePath != "" && !choice.OneOff && choice.Bind == "" {
		stored = deckTemplateSource{TemplatePath: byoTemplatePath, BaseDir: assetBaseDir}
	}
	if !choice.OneOff {
		stored.Hash = templateHash
	}
	if choice.OneOff && src.TemplatePath != "" {
		// A bound bring-your-own template was vetted against its own root.
		stored.BaseDir = ""
	}
	// A call rendered on a template the deck is not bound to leaves a file
	// that looks unlike the bound template's: the change list and the
	// last-render baseline are measured on what was actually rendered.
	renderIdentity := ""
	if choice.OneOff {
		renderIdentity = cmp.Or(byoTemplateIdentity(byoTemplatePath), res.Template)
	}
	if byoTemplatePath != "" {
		res.Template = filepath.Base(byoTemplatePath)
	}
	fin := renderDeckSpecFinish{Src: src, Run: run, Template: stored, RenderIdentity: renderIdentity, TemplateWarnings: choice.Warnings, Verbose: verbose}
	if src.DryRun && res.OK {
		fin.PreviewReplay = previewReplay(request.GetArguments(), src)
	}
	fin.Evaluated = cmp.Or(byoTemplateIdentity(byoTemplatePath), res.Template)
	if rawTemplatePath == "" {
		fin.Trial = mc.specTrialRunner(ctx, request, src, strictness, argTemplate, "")
	}
	return mc.finishRenderDeckSpec(ctx, res, fin)
}

// --- explain_deck_spec ------------------------------------------------------

func mcpExplainDeckSpecTool() mcp.Tool {
	return withSpecOrDeckIDChoice(mcp.NewTool("explain_deck_spec", withToolOptions([]mcp.ToolOption{
		mcp.WithDescription(`Explain the compiler's planned decisions for a semantic deck spec (DeckSpec) WITHOUT compiling or rendering. Returns {title, archetype, template, rhythm, rhythm_warnings[], slides[{index, kind, role, visual_family, density, title, takeaway, pattern, layout, alternatives[{pattern,layout,reason}]}]}: the resolved archetype/template, deck-rhythm advisories, selected composition, and supported alternatives for each slide. Use during planning to preview how the spec reads and which visuals it will pick. A spec that cannot be parsed returns a structured error envelope. Mirrors the ` + "`json2pptx semantic explain`" + ` CLI.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaExplainDeckSpec)),
		deckSpecOrHandleArg("The DeckSpec to explain: a JSON object ({meta:{…}, slides:[{kind, …}]}) or a YAML/JSON string."),
		mcp.WithString("template",
			mcp.Description("Template to plan for; overrides meta.template for this call. Read-only: it never binds the deck_id (validate_deck_spec / render_deck_spec do)."),
		),
		mcp.WithString("template_path"),
		mcp.WithString("base_dir"),
	}, deckHandleToolParams("explain_deck_spec"))...))
}

func (mc *mcpConfig) handleExplainDeckSpec(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	src, errRes := mc.resolveSpecSource("explain_deck_spec", request)
	if errRes != nil {
		return errRes, nil
	}
	data, filename, deckID := src.Data, src.Filename, src.DeckID
	argTemplate, _, errRes := semanticOptionalString("explain_deck_spec", "template", request)
	if errRes != nil {
		return errRes, nil
	}

	rawTemplatePath, _, errRes := semanticOptionalString("explain_deck_spec", "template_path", request)
	if errRes != nil {
		return errRes, nil
	}

	spec, parseDiags := semantic.Parse(filename, data)
	if parseDiags.HasErrors() {
		return api.MCPDiagnosticsError(parseDiags.ToDiagnostics()), nil
	}

	// One template precedence for every DeckSpec tool: the call's template,
	// then meta.template, then the deck_id's (go-slide-creator-fjuhm). The
	// explanation is of that call; the deck's binding is left as it is.
	choice := resolveSpecTemplateMCP(spec.Meta.Template, argTemplate, rawTemplatePath, src)
	explanation := explainSpecWithTemplate(choice.evaluated(spec), choice.Default)
	// A template file (the call's template_path, else the deck_id's) plans the
	// deck when the spec pins no template of its own (go-slide-creator-vobk1).
	_, byoPath, byoDiag := semanticRenderRoots(request, src, argTemplate, rawTemplatePath, spec.Meta.Template)
	if byoDiag != nil {
		return api.MCPDiagnosticsError([]diagnostics.Diagnostic{*byoDiag}), nil
	}
	if byoPath != "" {
		explanation.Template = filepath.Base(byoPath)
	}
	warningsFor := func(deckID string) []string {
		warnings := append([]string(nil), choice.Warnings...)
		if w := explainUnboundWarning(spec.Meta.Template, argTemplate, src); w != "" && deckID != "" {
			warnings = append(warnings, w)
		}
		if explanation.Template == "" {
			warnings = append(warnings, explainNoTemplateWarning)
		}
		if len(warnings) == 0 {
			return nil
		}
		return warnings
	}
	commit := deckCommit{Tool: "explain_deck_spec", Src: src, Spec: data, Filename: filename, Store: !src.DryRun}
	if explanation.Template == "" {
		outcome := mc.commitDeck(commit)
		if outcome.Stale {
			return mc.staleDeckSpecResult(src), nil
		}
		resp := explainDeckSpecResponse{
			DeckExplanation: explanation,
			DeckID:          outcome.DeckID,
			ChangedSlides:   outcome.Changed,
			Warnings:        warningsFor(cmp.Or(outcome.DeckID, deckID)),
		}
		return api.MCPSuccessResult(ctx, resp)
	}
	var cache types.TemplateCache
	if mc.cache != nil {
		cache = mc.cache
	}
	var layouts []types.LayoutMetadata
	var templateDiagnostic *diagnostics.Diagnostic
	if byoPath != "" {
		analysis, aerr := getOrAnalyzeTemplate(byoPath, cache)
		if aerr != nil {
			return mcpErrorWithNext("TEMPLATE_ERROR", fmt.Sprintf("failed to analyze template_path %q: %v", rawTemplatePath, aerr), nextCallListTemplates()), nil
		}
		layouts = analysis.Layouts
	} else {
		layouts, templateDiagnostic = semanticTemplateLayouts(explanation.Template, mc.templatesDir, cache)
	}
	if templateDiagnostic == nil {
		reconcileExplanationTemplateCoverage(&explanation, layouts)
	} else {
		return api.MCPDiagnosticsError([]diagnostics.Diagnostic{*withTemplateRetry(templateDiagnostic, request, "explain_deck_spec", "template")}), nil
	}
	outcome := mc.commitDeck(commit)
	if outcome.Stale {
		return mc.staleDeckSpecResult(src), nil
	}
	resp := explainDeckSpecResponse{
		DeckExplanation: explanation,
		DeckID:          outcome.DeckID,
		ChangedSlides:   outcome.Changed,
		Warnings:        warningsFor(cmp.Or(outcome.DeckID, deckID)),
	}
	mcpResult, err := api.MCPSuccessResult(ctx, resp)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal explain_deck_spec response: %v", err)), nil
	}
	return mcpResult, nil
}

// explainUnboundWarning says that explain_deck_spec planned on the call's
// template without binding the deck to it. validate_deck_spec and
// render_deck_spec bind an unbound deck_id to the template they are called
// with; explain is a read-only planning view and does not, so the next call on
// the deck_id without a template falls back to the archetype default. Unsaid,
// that read as the handle forgetting the template (go-slide-creator-jrrp4).
// Empty when the spec pins a template or the deck is already bound: those
// cases have their own notices in resolveSpecTemplate.
func explainUnboundWarning(metaTemplate, argTemplate string, src specSource) string {
	if argTemplate == "" || metaTemplate != "" || src.Template != "" || src.TemplatePath != "" {
		return ""
	}
	return fmt.Sprintf("this plan is for %q, but explain_deck_spec is read-only and leaves the deck_id unbound: validate_deck_spec or render_deck_spec with template binds it, as does patch [{\"op\":\"add\",\"path\":\"/meta/template\",\"value\":%q}]", argTemplate, argTemplate)
}

// explainNoTemplateWarning says why an explanation carries no template: the
// spec pins none, the call named none, the deck_id is bound to none and the
// spec has no archetype to take a default from. The field was simply absent,
// which read as the tool withholding the name of a default that does not
// exist (go-slide-creator-7kh6y).
const explainNoTemplateWarning = "no template: the spec pins none, this call names none and meta.archetype is unset, so there is no default to name; this plan is template-independent, and a render needs meta.template, meta.archetype or the template argument"

// explainSpecWithTemplate explains a spec as Compile reads it: its
// meta.template (already replaced by the call's template argument, see
// resolveSpecTemplate), then the caller's selected or remembered template,
// then the archetype default already supplied by ExplainSpec.
func explainSpecWithTemplate(spec *semantic.DeckSpec, defaultTemplate string) semantic.DeckExplanation {
	explanation := semantic.ExplainSpec(spec)
	if spec.Meta.Template == "" && defaultTemplate != "" {
		explanation.Template = defaultTemplate
	}
	return explanation
}

// reconcileExplanationWithCompiled makes the render's explanation_summary
// report what was actually compiled. The plan keeps a visual kind's
// blank-title layout and visual family even when the slide degraded to a
// content or two-column slide, so an agent checking "did the visual land"
// read the pre-degrade answer. Only a 1:1 slide mapping is reconciled.
func reconcileExplanationWithCompiled(explanation *semantic.DeckExplanation, input *PresentationInput) {
	if explanation == nil || input == nil || len(explanation.Slides) != len(input.Slides) {
		return
	}
	for i := range explanation.Slides {
		planned := &explanation.Slides[i]
		compiled := input.Slides[i]
		if compiled.Pattern == nil && compiled.ShapeGrid == nil {
			planned.Pattern = ""
		}
		layout := compiled.LayoutID
		if layout == "" {
			layout = compiled.SlideType
		}
		if planned.Layout == "blank-title" && layout != "" && layout != "blank-title" {
			planned.Layout = layout
			if planned.VisualFamily != semantic.FamilyChart {
				planned.VisualFamily = semantic.FamilyText
			}
		}
	}
}

// reconcileExplanationWithHosts names, per slide, the template layout that
// hosts it once the run has bound layouts (compileResult.Hosts), so render's
// explanation and validate's layouts list report one source.
func reconcileExplanationWithHosts(explanation *semantic.DeckExplanation, cr *semantic.CompileResult) {
	if explanation == nil || cr == nil {
		return
	}
	for _, h := range cr.Hosts {
		if h.Slide < 1 || h.Slide > len(explanation.Slides) || h.Layout == "" {
			continue
		}
		explanation.Slides[h.Slide-1].Layout = h.Layout
	}
}

// explainDeckSpecResponse is the explanation plus the deck handle fields.
type explainDeckSpecResponse struct {
	semantic.DeckExplanation
	DeckID        string `json:"deck_id,omitempty"`
	ChangedSlides []int  `json:"changed_slides,omitempty"`
	// Warnings say when the call's template replaced the spec's or the
	// deck's own (go-slide-creator-fjuhm).
	Warnings []string `json:"warnings,omitempty"`
}

// --- list_deck_archetypes ---------------------------------------------------

// archetypeListEntry is one row of list_deck_archetypes: the archetype name, a
// one-line summary, the template the archetype prefers when none is pinned, and
// whether it expects a synthesis/decision slide (the executive flag).
type archetypeListEntry struct {
	Archetype       string `json:"archetype"`
	Summary         string `json:"summary"`
	DefaultTemplate string `json:"default_template,omitempty"`
	Executive       bool   `json:"executive"`
}

func mcpListDeckArchetypesTool() mcp.Tool {
	return mcp.NewTool("list_deck_archetypes",
		mcp.WithDescription(`List the deck archetypes the semantic compiler recognizes for DeckSpec.meta.archetype. Returns {archetypes:[{archetype, summary, default_template, executive}]}: the archetype biases template choice, default slide rhythm, and whether the deck is expected to carry a synthesis/decision slide. Call this when authoring a NEW deck spec to pick the archetype that matches your purpose. The full enum is also embedded in `+"`json2pptx semantic schema`"+`.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaListDeckArchetypes)),
	)
}

func handleListDeckArchetypes(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	out := make([]archetypeListEntry, 0)
	for _, a := range semantic.AllArchetypes() {
		info, _ := semantic.LookupArchetype(a)
		def := semantic.DefaultsFor(a)
		out = append(out, archetypeListEntry{
			Archetype:       string(a),
			Summary:         info.Summary,
			DefaultTemplate: semantic.DefaultTemplateFor(a),
			Executive:       def.Executive,
		})
	}
	mcpResult, err := api.MCPSuccessResult(ctx, map[string]any{"archetypes": out})
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal list_deck_archetypes response: %v", err)), nil
	}
	return mcpResult, nil
}

// --- list_slide_kinds -------------------------------------------------------

// slideKindListEntry is one row of list_slide_kinds: the kind discriminator, a
// one-line summary, and the required/typical payload fields for that kind.
type slideKindListEntry struct {
	Kind            string              `json:"kind"`
	Summary         string              `json:"summary"`
	RequiredFields  []string            `json:"required_fields,omitempty"`
	RequiredAliases map[string][]string `json:"required_aliases,omitempty"`
	TypicalFields   []string            `json:"typical_fields,omitempty"`
	// ItemSchema is the schema an author reads for one slide of this kind:
	// every canonical field once, the accepted alternative spellings named in
	// an "aliases" annotation on it (go-slide-creator-l6mcj).
	ItemSchema map[string]any `json:"item_schema,omitempty"`
	// ItemSchemaFull is the closed JSON Schema a validator needs: every key
	// the compiler reads, aliases included; additionalProperties:false.
	ItemSchemaFull map[string]any `json:"item_schema_full,omitempty"`
	// Example is a minimal copy-ready slide of this kind (including "kind")
	// (image_case is a draft awaiting an image, as its summary explains). The catalogue leaves it
	// out (it was half of a 22 KB response); naming kinds returns it
	// (go-slide-creator-mvdt5).
	Example map[string]any `json:"example,omitempty"`
	// LayoutSlots lists the slots a template layout bound to this kind declares
	// (layout_hints kind + slots); present when kinds are named
	// (go-slide-creator-w5h5k).
	LayoutSlots string `json:"layout_slots,omitempty"`
	// TemplateLayouts names the template's own layouts a slide of this kind
	// binds to; a slide's layout may name one (go-slide-creator-0asdh).
	TemplateLayouts []string `json:"template_layouts,omitempty"`
	// Brief maps each canonical payload field to a one-line signature (type,
	// entry keys, required); budgets ride beside it. Present with
	// fields:["brief"] — the cheap lookup of one kind's fields
	// (go-slide-creator-l6mcj).
	Brief map[string]string `json:"brief,omitempty"`
	// Compositions are the values this kind's optional "pattern" / "layout"
	// override accepts, with the reason each exists. The override silently did
	// nothing for anything outside this list, and the list was not published
	// anywhere, so an agent varying a monotonous run had no way to know what it
	// could ask for (go-slide-creator-u5az).
	Compositions []slideKindComposition `json:"compositions,omitempty"`
	// ComposedExample is a copy-ready raw_json2pptx slide whose compose
	// envelope puts several supporting views that prove ONE title on one
	// slide (dominant chart + KPI region + timeline footer). It rides only the
	// raw_json2pptx row and only when kinds names raw_json2pptx, so the
	// compact catalog stays small. Same source as skill-info's last compose
	// example (go-slide-creator-tknmi).
	ComposedExample map[string]any `json:"composed_example,omitempty"`
	// Budgets are the kind's per-field text budgets: title, subtitle and
	// takeaway measured on the requested template (or the tightest of the
	// shipped ones), then the fixed budgets the compiler enforces. Present
	// only when a template or fields:["budgets"] is requested
	// (go-slide-creator-iubjb).
	Budgets []slideKindBudget `json:"budgets,omitempty"`
}

// slideKindComposition is one composition a kind can be asked for.
type slideKindComposition struct {
	Pattern string `json:"pattern,omitempty"`
	Layout  string `json:"layout,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

const chartAuthoringHint = `Charts default to pictures. Set meta.chart_output="native" for editable bar, grouped bar, line and pie. Other types or unsupported options stay pictures.`

const slideKindDiscoveryHint = `Start with {}. Then send kinds:["chart_insight"] or other chosen kinds for examples. Scope fields:["brief"] or ["item_schema"] to those kinds. Broad detail can exceed the client window.`

func mcpListSlideKindsTool() mcp.Tool {
	return mcp.NewTool("list_slide_kinds",
		mcp.WithDescription(`Discover DeckSpec slide kinds. `+slideKindDiscoveryHint+` `+chartAuthoringHint+` Without kinds: one line per kind with its required_fields. With kinds: each named kind's full summary, typical_fields and copy-ready example. fields selects detail instead: brief (each canonical field's one-line signature, with budgets), item_schema (canonical fields with descriptions, aliases named once), budgets (per-field text budgets; title, subtitle and takeaway measured on template, else the tightest across shipped templates), compositions (pattern/layout overrides), example, item_schema_full (closed JSON Schema with every alias, for validators). kinds:["raw_json2pptx"] also returns composed_example: one slide whose compose envelope puts several views under one title.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaListSlideKinds)),
		mcp.WithArray("kinds",
			mcp.Description("Exact kind names to return, e.g. [\"kpi_snapshot\"]. Omit for all."),
			mcp.Items(map[string]any{"type": "string"}),
		),
		mcp.WithArray("fields",
			mcp.Description("Detail to include."),
			mcp.Items(map[string]any{"type": "string", "enum": []string{"brief", "item_schema", "budgets", "compositions", "example", "item_schema_full"}}),
		),
		mcp.WithString("cursor", mcp.Description("Continuation from next_tool_call for paged detail. Replay the call with the same fields and template selector.")),
		mcp.WithString("template",
			mcp.Description("Template name; adds measured budgets, and with kinds:[\"stencil\"] its stencil ids."),
		),
		mcp.WithString("template_path"),
		mcp.WithString("base_dir", mcp.Description("Root for template_path.")),
		mcp.WithBoolean("preview",
			mcp.Description("true: also return an image of each named kind's example (kinds: 1-4) as render_deck_spec renders it on template."),
		),
	)
}

// slideKindCompositions lists the compositions a kind's pattern / layout
// override accepts. The example payload drives the planner, so the list is the
// one a caller authoring that kind would actually be offered.
func slideKindCompositions(k semantic.SlideKind) []slideKindComposition {
	body, _ := semantic.KindExample(k)["body"].(map[string]any)
	if body == nil {
		body = semantic.KindExample(k)
	}
	candidates := semantic.SlideAlternatives(k, body)
	if len(candidates) == 0 {
		return nil
	}
	out := make([]slideKindComposition, 0, len(candidates))
	for _, c := range candidates {
		out = append(out, slideKindComposition{Pattern: c.Pattern, Layout: c.Layout, Reason: c.Reason})
	}
	return out
}

// slideKindBudgetSource resolves the measured budgets a request asks for: the
// named template's, or the tightest across the shipped templates when budgets
// are requested without one. wanted is false when the request asks for none.
func (mc *mcpConfig) slideKindBudgetSource(request mcp.CallToolRequest, budgetsField bool) (measured templateTextBudgets, basis *slideKindBudgetBasis, wanted bool, errRes *mcp.CallToolResult) {
	name := strings.TrimSpace(request.GetString("template", ""))
	if rawPath := strings.TrimSpace(request.GetString("template_path", "")); rawPath != "" {
		path, cleanup, d := mc.resolveTemplateSource(request, "list_slide_kinds", "template", "template_path", name, rawPath)
		if d != nil {
			return measured, nil, false, api.MCPDiagnosticsError([]diagnostics.Diagnostic{*d})
		}
		defer cleanup()
		analysis, err := getOrAnalyzeTemplate(path, mc.cache)
		if err != nil {
			return measured, nil, false, mcpErrorWithNext("TEMPLATE_ERROR", fmt.Sprintf("failed to analyze template_path %q: %v", rawPath, err), nextCallListTemplates())
		}
		return measureOnTemplate(analysis), &slideKindBudgetBasis{Template: filepath.Base(path),
			Note: "measured budgets (title, subtitle, takeaway) are this template's; fixed budgets hold on every template."}, true, nil
	}
	if name == "" {
		if !budgetsField {
			return measured, nil, false, nil
		}
		tightest, names, err := tightestShippedBudgets()
		if err != nil {
			return measured, nil, false, api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to measure the shipped templates: %v", err))
		}
		return tightest, &slideKindBudgetBasis{Templates: names,
			Note: "measured budgets (title, subtitle, takeaway) are the tightest across these templates, a vertical title rail left out; pass template for one template's own."}, true, nil
	}
	path, cleanup, err := resolveTemplatePath(name, mc.templatesDir)
	if err != nil {
		return measured, nil, false, mc.templateMissingResult(request, "list_slide_kinds", "template", name)
	}
	defer cleanup()
	analysis, err := getOrAnalyzeTemplate(path, mc.cache)
	if err != nil {
		return measured, nil, false, mcpErrorWithNext("TEMPLATE_ERROR", fmt.Sprintf("failed to analyze template %q: %v", name, err), nextCallListTemplates())
	}
	return measureOnTemplate(analysis), &slideKindBudgetBasis{Template: strings.TrimSuffix(name, ".pptx"),
		Note: "measured budgets (title, subtitle, takeaway) are this template's; fixed budgets hold on every template."}, true, nil
}

// slideKindTemplateLayouts is the menu of the template's own layouts a slide's
// layout may name, for a call that names a template and asks for kinds or
// compositions; nil otherwise, or when the template cannot be read (the
// budget source has already reported that).
func (mc *mcpConfig) slideKindTemplateLayouts(request mcp.CallToolRequest, kindFilter, fieldFilter map[string]bool) *semantic.TemplateLayoutMenu {
	analysis := mc.slideKindTemplateAnalysis(request, kindFilter, fieldFilter)
	if analysis == nil {
		return nil
	}
	menu := semantic.TemplateLayoutsFor(analysis)
	semantic.ApplyStoredToMenu(&menu, analysis)
	return &menu
}

// slideKindTemplateAnalysis is the analysed template a list_slide_kinds call
// names, for a call that names kinds or compositions; nil otherwise.
func (mc *mcpConfig) slideKindTemplateAnalysis(request mcp.CallToolRequest, kindFilter, fieldFilter map[string]bool) *types.TemplateAnalysis {
	name := strings.TrimSpace(request.GetString("template", ""))
	rawPath := strings.TrimSpace(request.GetString("template_path", ""))
	if (name == "" && rawPath == "") || (kindFilter == nil && !fieldFilter["compositions"]) {
		return nil
	}
	var path string
	if rawPath != "" {
		resolved, cleanup, d := mc.resolveTemplateSource(request, "list_slide_kinds", "template", "template_path", name, rawPath)
		if d != nil {
			return nil
		}
		defer cleanup()
		path = resolved
	} else {
		resolved, cleanup, err := resolveTemplatePath(name, mc.templatesDir)
		if err != nil {
			return nil
		}
		defer cleanup()
		path = resolved
	}
	analysis, err := getOrAnalyzeTemplate(path, mc.cache)
	if err != nil {
		return nil
	}
	return analysis
}

func (mc *mcpConfig) handleListSlideKinds(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	kindFilter, errRes := slideKindListSelection(request, "kinds", false)
	if errRes != nil {
		return errRes, nil
	}
	fieldFilter, errRes := slideKindListSelection(request, "fields", true)
	if errRes != nil {
		return errRes, nil
	}
	// Detail for every kind at once was 56 KB (go-slide-creator-rzdmr).
	explicitKinds := kindFilter
	kindFilter, paged, errRes := pageSlideKindDetail(request, kindFilter, fieldFilter)
	if errRes != nil {
		return errRes, nil
	}
	measured, budgetBasis, withBudgets, errRes := mc.slideKindBudgetSource(request, fieldFilter["budgets"] || fieldFilter["brief"])
	if errRes != nil {
		return errRes, nil
	}
	wantPreview, errRes := previewArg("list_slide_kinds", request)
	if errRes != nil {
		return errRes, nil
	}
	if wantPreview {
		if refusal := slideKindPreviewRefusal(request, explicitKinds); refusal != nil {
			return refusal, nil
		}
	}
	layoutMenu := mc.slideKindTemplateLayouts(request, kindFilter, fieldFilter)
	out := slideKindEntries(kindFilter, fieldFilter, withBudgets, measured, layoutMenu)
	takeaway := map[string]any{"font_pt": 14, "max_lines": 1}
	if !withBudgets {
		// With budgets each kind's takeaway row carries the measured length.
		takeaway["note"] = "One 14pt line (BODY_TOO_LONG if it wraps)."
	}
	result := map[string]any{"slide_kinds": out, "takeaway_budget": takeaway}
	if kindFilter["stencil"] {
		mc.addStencilsToSlideKinds(result, request)
	}
	if kindFilter["layout_page"] {
		addLayoutPagesToSlideKinds(result, mc.slideKindTemplateAnalysis(request, kindFilter, fieldFilter))
	}
	if fieldFilter["brief"] {
		result["brief_note"] = slideKindBriefNote
	}
	if layoutMenu != nil && len(layoutMenu.TitleOnly) > 0 {
		result["title_only_layouts"] = layoutMenu.TitleOnly
	}
	if paged != nil {
		result["kinds_remaining"] = paged.remaining
		result["page_note"] = fmt.Sprintf("Broad detail can exceed the client's response window. Request only the kinds you need, or follow next_tool_call for the %d remaining kinds (this page: %d).", len(paged.remaining), len(out))
		result["next_tool_call"] = paged.next
	}
	if explicitKinds == nil && paged == nil {
		result["detail"] = slideKindDiscoveryHint
	}
	if withBudgets {
		// budget_basis carries what the measured numbers are the tightest of.
		takeaway["note"] = "BODY_TOO_LONG past max_chars; budget_basis says what it was measured on."
		if measured.Takeaway.MaxChars > 0 {
			takeaway["max_chars"] = measured.Takeaway.MaxChars
		}
		result["budget_basis"] = budgetBasis
	}
	// Each selected kind's example, rendered as render_deck_spec renders it
	// (go-slide-creator-ueopl).
	var previewImages []api.MCPImage
	if wantPreview {
		names := make([]string, len(out))
		for i := range out {
			names[i] = out[i].Kind
		}
		result["previews"], previewImages = mc.renderPreviews(ctx, kindPreviewRequests(names, strings.TrimSpace(request.GetString("template", ""))))
	}
	mcpResult, err := previewableResult(ctx, result, previewImages)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal list_slide_kinds response: %v", err)), nil
	}
	return mcpResult, nil
}

// slideKindDetailPageSize is how many kinds a detail request without kinds
// returns: about 11 KB of fields:["brief"].
const slideKindDetailPageSize = 10

// slideKindPage is what a paged detail request leaves for the next call.
type slideKindPage struct {
	remaining []string
	next      *patterns.ToolCallSuggestion
}

// pageSlideKindDetail limits unfiltered detail requests to one catalogue page.
func pageSlideKindDetail(request mcp.CallToolRequest, kindFilter, fieldFilter map[string]bool) (map[string]bool, *slideKindPage, *mcp.CallToolResult) {
	heavy := fieldFilter["brief"] || fieldFilter["item_schema"] || fieldFilter["item_schema_full"] || fieldFilter["compositions"]
	rawCursor, hasCursor := request.GetArguments()["cursor"]
	cursor, isString := rawCursor.(string)
	if hasCursor && (!isString || (cursor != "" && (kindFilter != nil || !heavy))) {
		return nil, nil, argInvalidValue("list_slide_kinds", "INVALID_PARAMETER", "cursor",
			"cursor is a string from next_tool_call for a detail request without kinds", "string", "", nil)
	}
	if kindFilter != nil || !heavy {
		return kindFilter, nil, nil
	}
	offset, errField, errMsg := paginationOffset(request)
	all := semantic.AllSlideKinds()
	if errMsg != "" || offset >= len(all) {
		if errMsg == "" {
			errField, errMsg = "cursor", "cursor is outside the slide kind catalogue"
		}
		return nil, nil, argInvalidValue("list_slide_kinds", "INVALID_PARAMETER", errField, errMsg, "string", "", nil)
	}
	start, end, next := paginationSlice(len(all), offset, slideKindDetailPageSize)
	page := make(map[string]bool, end-start)
	for _, kind := range all[start:end] {
		page[string(kind)] = true
	}
	if next == "" {
		return page, nil, nil
	}
	remaining := make([]string, 0, len(all)-end)
	for _, kind := range all[end:] {
		remaining = append(remaining, string(kind))
	}
	fields := make([]string, 0, len(fieldFilter))
	for f := range fieldFilter {
		fields = append(fields, f)
	}
	sort.Strings(fields)
	args := map[string]any{"cursor": next, "fields": fields}
	// Replay the submitted selectors, including the base for a relative path.
	for _, key := range []string{"template", "template_path", "base_dir"} {
		if value := request.GetString(key, ""); strings.TrimSpace(value) != "" {
			args[key] = value
		}
	}
	return page, &slideKindPage{remaining: remaining, next: &patterns.ToolCallSuggestion{Tool: "list_slide_kinds", ArgsTemplate: args}}, nil
}

// slideKindPreviewRefusal is the refusal for a preview request that cannot be
// rendered: one on a template_path, or one that does not name 1 to
// maxPreviewImages kinds. nil when the request can be previewed.
func slideKindPreviewRefusal(request mcp.CallToolRequest, kindFilter map[string]bool) *mcp.CallToolResult {
	if strings.TrimSpace(request.GetString("template_path", "")) != "" {
		return argInvalidValue("list_slide_kinds", "INVALID_PARAMETER", "preview",
			"preview renders on a registered template: drop template_path or preview", "boolean", false, nil)
	}
	if len(kindFilter) == 0 || len(kindFilter) > maxPreviewImages {
		return argInvalidValue("list_slide_kinds", "INVALID_PARAMETER", "kinds",
			fmt.Sprintf("preview renders one image per kind: name 1 to %d kinds", maxPreviewImages), "array", []string{"kpi_snapshot"},
			&patterns.ToolCallSuggestion{Tool: "list_slide_kinds", ArgsTemplate: map[string]any{"kinds": []string{"kpi_snapshot"}, "preview": true}})
	}
	return nil
}

// slideKindEntries builds the list_slide_kinds rows for the selected kinds.
func slideKindEntries(kindFilter, fieldFilter map[string]bool, withBudgets bool, measured templateTextBudgets, layoutMenu *semantic.TemplateLayoutMenu) []slideKindListEntry {
	out := make([]slideKindListEntry, 0)
	for _, k := range semantic.AllSlideKinds() {
		if kindFilter != nil && !kindFilter[string(k)] {
			continue
		}
		entry := slideKindEntry(k, kindFilter, fieldFilter)
		if withBudgets {
			entry.Budgets = slideKindBudgets(k, measured)
		}
		if layoutMenu != nil {
			entry.TemplateLayouts = layoutMenu.ByKind[string(k)]
			if note := layoutMenu.Stored[string(k)]; note != "" && entry.LayoutSlots != "" {
				entry.LayoutSlots += " " + note
			}
		}
		out = append(out, entry)
	}
	return out
}

// slideKindEntry builds one list_slide_kinds row: the catalogue fields, the
// example when kinds are named (or asked for), and the detail fields names.
func slideKindEntry(k semantic.SlideKind, kindFilter, fieldFilter map[string]bool) slideKindListEntry {
	info, _ := semantic.LookupKind(k)
	entry := slideKindListEntry{
		Kind:           string(k),
		Summary:        info.Summary,
		RequiredFields: info.RequiredFields,
		TypicalFields:  info.TypicalFields,
	}
	// The catalogue is for choosing: one line per kind and the fields it
	// cannot do without, under either spelling. The rest of the summary (count
	// bounds, what the kind degrades to) and the typical fields come with the
	// kinds the agent then names (go-slide-creator-mvdt5).
	if kindFilter == nil && len(fieldFilter) == 0 {
		entry.Summary = catalogueKindSummary(k, info.Summary)
		entry.TypicalFields = nil
		entry.RequiredAliases = catalogueAliases(k, info.RequiredAliases)
		return entry
	}
	if k == semantic.KindChartInsight {
		entry.Summary += " " + chartAuthoringHint + " Show a single-period plan as a point or in text. Use a line for a benchmark that applies throughout."
	}
	// A named kind is for authoring; an explicit fields list returns what it
	// names.
	if (kindFilter != nil && len(fieldFilter) == 0) || fieldFilter["example"] {
		entry.Example = semantic.KindExample(k)
	}
	if kindFilter != nil && len(fieldFilter) == 0 {
		entry.LayoutSlots = semantic.KindSlotVocabulary(k)
	}
	if !fieldFilter["item_schema"] && !fieldFilter["brief"] {
		// item_schema names each canonical field's aliases itself, and
		// the brief leaves them out.
		entry.RequiredAliases = info.RequiredAliases
	}
	if fieldFilter["brief"] {
		entry.Brief = slideKindBrief(k)
	}
	if fieldFilter["item_schema"] {
		entry.ItemSchema = semantic.KindItemSchemaCompact(k)
	}
	if fieldFilter["item_schema_full"] {
		entry.ItemSchemaFull = semantic.KindItemSchema(k)
	}
	if fieldFilter["compositions"] {
		entry.Compositions = slideKindCompositions(k)
	}
	if k == semantic.KindRawJSON2pptx && kindFilter[string(k)] {
		entry.ComposedExample = composedProofSlideExample()
	}
	return entry
}

func slideKindListSelection(request mcp.CallToolRequest, arg string, detail bool) (map[string]bool, *mcp.CallToolResult) {
	retryCatalog := &patterns.ToolCallSuggestion{Tool: "list_slide_kinds", ArgsTemplate: map[string]any{}}
	raw, present := request.GetArguments()[arg]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, argInvalidValue("list_slide_kinds", "INVALID_PARAMETER", arg, arg+" must be an array of strings", "array", nil, retryCatalog)
	}
	allowed := make(map[string]bool)
	if detail {
		for _, f := range []string{"brief", "item_schema", "item_schema_full", "compositions", "budgets", "example"} {
			allowed[f] = true
		}
	} else {
		for _, k := range semantic.AllSlideKinds() {
			allowed[string(k)] = true
		}
	}
	selected := make(map[string]bool, len(items))
	for i, item := range items {
		name, ok := item.(string)
		if !ok || !allowed[name] {
			return nil, argInvalidValue("list_slide_kinds", "INVALID_PARAMETER", fmt.Sprintf("%s[%d]", arg, i),
				fmt.Sprintf("unknown %s value %v", arg, item), "string", nil, retryCatalog)
		}
		selected[name] = true
	}
	return selected, nil
}

// semanticSuccessOrInternal marshals a compact semantic result (which may carry
// ok=false for a parse/compile/render failure) as an MCP success result, since
// the failure detail lives inside the structured payload rather than the MCP
// error channel. Only a marshal failure surfaces as an INTERNAL error.
// semanticSuccessOrInternal returns a producing tool's result. render_deck_spec
// and compile_deck_spec are the only callers, and both are asked to produce an
// artifact, so MCPResultFor marks a payload that reports ok:false as an error
// (go-slide-creator-swak).
func semanticSuccessOrInternal(ctx context.Context, tool string, v any) (*mcp.CallToolResult, error) {
	mcpResult, err := api.MCPResultFor(ctx, v)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal %s response: %v", tool, err)), nil
	}
	return mcpResult, nil
}

// templatePrecedenceWarning explains a template_path argument the spec's
// meta.template overrides; empty when nothing was overridden. (A template
// argument overrides meta.template: see resolveSpecTemplate.)
func templatePrecedenceWarning(metaTemplate, argTemplatePath string) string {
	if metaTemplate == "" || argTemplatePath == "" {
		return ""
	}
	return fmt.Sprintf("template_path %q was ignored: the spec pins meta.template %q, which wins over a template file (template > meta.template > template_path > archetype default); remove meta.template to render with the file", argTemplatePath, metaTemplate)
}

// completeRenderDeckSpecResponse adds the template-precedence warning and the
// next step of the render loop (go-slide-creator-6p9mm, go-slide-creator-z3pbp).
// earlierPptx is the deck's previous artifact, whose delivered thumbnails a
// repeat pass need not resend.
func completeRenderDeckSpecResponse(ctx context.Context, res *renderDeckSpecResponse, templateWarnings []string, earlierPptx ...string) {
	if len(templateWarnings) > 0 {
		res.Warnings = append(append([]string(nil), templateWarnings...), res.Warnings...)
	}
	if !res.OK || res.PptxPath == "" {
		// A refused render still has a next step: the blocking diagnostic's
		// patch (go-slide-creator-b7qqg.4).
		if !res.OK {
			res.NextToolCall = firstBlockingSemanticCall(res.Diagnostics)
		}
		return
	}
	ready := res.DeterministicReady != nil && *res.DeterministicReady
	res.NextToolCall = renderNextToolCall(ctx, ready, firstBlockingSemanticCall(res.Diagnostics), res.PptxPath, res.ChangedSlides, earlierPptx...)
	// Shown on a deck's first render, before any submit; a revision render
	// stays compact (get_started carries it too).
	if ready && (len(earlierPptx) == 0 || earlierPptx[0] == "") {
		res.ReviewContract = reviewSubmitContract()
	}
}

// renderDeckSpecFinish is what finishRenderDeckSpec needs besides the result.
type renderDeckSpecFinish struct {
	Src      specSource
	Template deckTemplateSource
	Run      *specRunOutcome
	// RenderIdentity is the template this call rendered on when that is not
	// the template the deck is bound to (a one-off template argument).
	RenderIdentity string
	// Evaluated is the template this call rendered on, as a template
	// identity; the revision records it (go-slide-creator-oqu4a).
	Evaluated string
	// TemplateWarnings explain the template choice (go-slide-creator-2dit4).
	TemplateWarnings []string
	Verbose          bool
	PreviewReplay    *patterns.ToolCallSuggestion
	// Trial validates a variant of the spec as validate_deck_spec would; nil
	// when the render used a template file a trial would not resolve.
	Trial func([]byte) ([]trialFinding, bool)
}

// finishRenderDeckSpec commits the rendered spec to the deck store and
// completes the response: handle, revision, change classes, semantic patch
// suggestions and the next step.
func (mc *mcpConfig) finishRenderDeckSpec(ctx context.Context, res renderDeckSpecResponse, f renderDeckSpecFinish) (*mcp.CallToolResult, error) {
	src := f.Src
	// A patch is transactional with its render: a refused render leaves the
	// stored deck as it was, and a dry run stores nothing either way
	// (go-slide-creator-j77xe). A spec sent in the call still gets a handle
	// when its render is refused, so it can be patched into shape.
	commit := deckCommit{
		Tool: "render_deck_spec", Src: src, Spec: src.Data, Filename: src.Filename, Template: f.Template,
		Store:           !src.DryRun && (res.OK || (!src.mutated() && !renderRebindsAssetRoot(src, f.Template))),
		renderedSources: res.renderedSources,
		AgainstRender:   true,
		RenderIdentity:  f.RenderIdentity,
		Evaluated:       f.Evaluated,
	}
	outcome := mc.commitSpecRender(ctx, &res, commit, f.Run)
	if outcome.PublishError != nil {
		return api.MCPSimpleError(diagnostics.CodeGenerationFailed, outcome.PublishError.Error()), nil
	}
	if outcome.Stale {
		return mc.staleDeckSpecResult(src), nil
	}
	if res.OK && src.DryRun {
		rememberPreviewReview(ctx, res.PptxPath, res.ContentHash, f.PreviewReplay)
	}
	res.DeckID, res.Stored, res.Revision = outcome.DeckID, outcome.Stored, outcome.Revision
	res.ChangedSlides, res.SlideChanges = outcome.Changed, outcome.Changes
	res.Slides = outcome.State.refs()
	if res.OK {
		res.Slides = outcome.RenderedState.refs()
	}
	res.Diagnostics = collapseDiagnostics(res.Diagnostics)
	// A note about the template's own drawing is reported once per deck_id
	// (go-slide-creator-jbu6e).
	if kept, n := mc.quietRepeatedDiagnostics(res.DeckID, res.Diagnostics); n > 0 {
		res.Diagnostics = kept
		res.Warnings = append(slices.Clone(res.Warnings), repeatedNotesWarning(n))
	}
	if res.OK && !src.DryRun {
		// Image tools resolve slide IDs against the bytes we published.
		storeRenderedSlides(res.ContentHash, res.Slides)
	}
	remedies := newRemedyContext(src.Filename, src.Data, res.DeckID)
	remedies.run, remedies.before, remedies.gateUnknown = f.Trial, trialFindings(res.Diagnostics), !res.OK
	remedies.remedyDiagnostics(res.Diagnostics)
	for i := range res.Diagnostics {
		d := &res.Diagnostics[i]
		bindSuggestedPatch(d.NextToolCall, src, outcome)
		d.SlideID = outcome.State.slideIDForPath(d.SemanticPath)
	}
	shapeRenderDiagnostics(res.Diagnostics, newSpecDoc(src.Filename, src.Data))
	// The deck as it was before this call: the one deck_id named, or the one
	// a spec sent again was recognised as a revision of.
	earlier := src.Handle
	if earlier == nil {
		earlier = outcome.Continued
	}
	earlierPptx := ""
	if earlier != nil {
		earlierPptx = earlier.RenderedPptx
	}
	completeRenderDeckSpecResponse(ctx, &res, f.TemplateWarnings, earlierPptx)
	// A patch on a deck the agent has already seen rendered gets the compact
	// response; a first render keeps the full one.
	renderedBefore := earlier != nil && earlier.Rendered != nil
	narrowThumbnailCall(ctx, &res, renderedBefore)
	if renderedBefore && (len(src.RawPatch) > 0 || src.Restore > 0) && !f.Verbose {
		compactRenderResponse(&res)
	}
	return semanticSuccessOrInternal(ctx, "render_deck_spec", res)
}

// A render's asset root is part of the deck binding. A failed render
// may store a new draft, but must leave an existing binding intact.
func renderRebindsAssetRoot(src specSource, requested deckTemplateSource) bool {
	return src.Handle != nil && requested.BaseDir != "" && requested.BaseDir != src.Handle.BaseDir
}

// commitSpecRender checks and updates the deck revision while publishing the
// candidate. Slide keys come from private bytes before locking the destination.
func (mc *mcpConfig) commitSpecRender(ctx context.Context, res *renderDeckSpecResponse, commit deckCommit, run *specRunOutcome) deckOutcome {
	if !res.OK {
		return mc.commitDeck(commit)
	}
	staged := run.Staged
	commit.RenderedPptx = staged.destination
	commit.renderKeys = renderedSlideKeys(staged.path)
	// The staged bytes are exactly what publication renames into place. Inspect
	// these bytes so another writer cannot replace the artifact underneath us.
	if res.Explanation != nil {
		chartSources := make(map[int]bool)
		for _, slide := range res.Explanation.Slides {
			chartSources[slide.Index] = slide.VisualFamily == semantic.FamilyChart ||
				slide.Kind == semantic.KindBulletChart || slide.Kind == semantic.KindShareBars
		}
		chartPages := chartSources
		if len(res.renderedSources) > 0 {
			chartPages = make(map[int]bool)
			for page, source := range res.renderedSources {
				chartPages[page] = chartSources[source]
			}
		}
		exhibits, err := render.ChartExhibits(staged.path, chartPages)
		if err != nil {
			res.Warnings = append(res.Warnings, "Chart exhibit evidence unavailable: "+err.Error())
		} else {
			res.ChartExhibits = exhibits
		}
	}
	unlock, err := lockOutputPathContext(ctx, staged.destination)
	if err != nil {
		return deckOutcome{PublishError: err}
	}
	defer unlock()
	commit.Publish = func() error {
		overwrote, err := staged.publishLocked(ctx)
		res.Overwrote = overwrote
		return err
	}
	out := mc.commitDeck(commit)
	if !out.Stale && out.PublishError == nil && !commit.Src.DryRun {
		var chartSlides []int
		for _, exhibit := range res.ChartExhibits {
			if !exhibit.EditData {
				chartSlides = append(chartSlides, exhibit.SlideIndex)
			}
		}
		storeRenderGateFor(res.ContentHash, res.DeterministicBlockingReasons, chartSlides, run.ChartNative)
		mc.validatedRuns.put(run.CacheEntry)
		if run.TemplateSnapshot != nil {
			mc.templateSnapshots.keep(run.TemplateHash, run.TemplateSnapshot)
		}
	}
	return out
}

// narrowThumbnailCall uses review coverage to choose the next step of a
// render with no visual edits. A new PPTX hash still needs evidence.
func narrowThumbnailCall(ctx context.Context, res *renderDeckSpecResponse, renderedBefore bool) {
	call := res.NextToolCall
	if call == nil || call.Tool != "render_deck_thumbnails" {
		return
	}
	if len(res.ChangedSlides) == 0 || len(res.ChangedSlides) >= res.SlideCount {
		delete(call.ArgsTemplate, "slide_indices")
	}
	if len(res.ChangedSlides) != 0 || !renderedBefore || res.ContentHash == "" || res.SlideCount == 0 {
		return
	}
	key := thumbnailReviewKey{thumbnailSession(ctx), res.ContentHash}
	covered, approved := thumbnailReviewEvidence(key)
	if approved {
		res.NextToolCall = nil
	} else if missing := thumbnailReviewMissing(key, res.SlideCount, nil); len(missing) == 0 {
		res.NextToolCall = nextCallSubmitVisualReview(res.PptxPath, res.ContentHash)
	} else if len(covered) > 0 {
		call.ArgsTemplate["slide_indices"] = missing
	}
}

// compactRenderResponse trims a patch render's response to what the patch
// changed (go-slide-creator-veqn2). Measured on an eight-slide deck, 88% of a
// 7-9 KB revision response repeated the slide list, per-slide scores and
// composition alternatives of slides that had not changed. The compact form
// keeps the verdict, the change list, every blocking diagnostic, and the
// scores, explanation rows and findings of the slides that look different;
// verbose:true returns the full response.
func compactRenderResponse(res *renderDeckSpecResponse) {
	visual := make(map[int]bool, len(res.ChangedSlides))
	for _, i := range res.ChangedSlides {
		if i >= 0 && i < len(res.renderedSources) {
			i = res.renderedSources[i]
		}
		visual[i] = true
	}
	res.Slides = nil
	if res.Explanation != nil {
		var rows []semantic.SlideExplanation
		for _, row := range res.Explanation.Slides {
			if visual[row.Index] {
				row.Alternatives = nil
				rows = append(rows, row)
			}
		}
		if len(rows) == 0 {
			res.Explanation = nil
		} else {
			compact := *res.Explanation
			compact.Slides = rows
			res.Explanation = &compact
		}
	}
	if res.Quality != nil {
		compact := *res.Quality
		compact.SlideScores = nil
		for _, score := range res.Quality.SlideScores {
			if visual[score.SlideNumber-1] {
				compact.SlideScores = append(compact.SlideScores, score)
			}
		}
		res.Quality = &compact
	}
	kept := res.Diagnostics[:0:0]
	for _, d := range res.Diagnostics {
		blocking := d.Blocking || d.Severity == "error" || d.Action == "refuse"
		onChanged := d.SlideIndex == nil || visual[*d.SlideIndex]
		// A note about the host's preview fonts is the same on every revision
		// and was on the first render.
		if strings.HasSuffix(d.Code, "FONT_SUBSTITUTED_IN_PREVIEW") {
			onChanged = false
		}
		for _, m := range d.members {
			// A folded entry is kept when any slide it stands for changed.
			onChanged = onChanged || m.SlideIndex == nil || visual[*m.SlideIndex]
		}
		if blocking || onChanged {
			kept = append(kept, d)
		}
	}
	res.DiagnosticsOmitted = len(res.Diagnostics) - len(kept)
	res.Diagnostics = kept
	res.compact = true
}

// MarshalJSON writes a compact patch render with the summaries reduced to the
// fields a revision reads: the scores and gate verdict without the fixed
// criteria and evidence blocks, and the changed slides' plan rows without the
// deck-wide rhythm tables. Both decode into the full types.
func (r renderDeckSpecResponse) MarshalJSON() ([]byte, error) {
	type plain renderDeckSpecResponse
	if !r.compact {
		return json.Marshal(plain(r))
	}
	type compactGate struct {
		Passed  bool     `json:"passed"`
		Reasons []string `json:"reasons"`
	}
	type compactQuality struct {
		Score           float64        `json:"score"`
		Basis           string         `json:"basis"`
		SlideScores     []SlideQuality `json:"slide_scores,omitempty"`
		Issues          []string       `json:"issues,omitempty"`
		Scope           string         `json:"scope"`
		StructuralScore int            `json:"structural_score,omitempty"`
		QualityGate     *compactGate   `json:"quality_gate,omitempty"`
	}
	type compactExplanation struct {
		Slides []semantic.SlideExplanation `json:"slides"`
	}
	out := struct {
		plain
		Quality     *compactQuality     `json:"quality_summary,omitempty"`
		Explanation *compactExplanation `json:"explanation_summary,omitempty"`
	}{plain: plain(r)}
	if q := r.Quality; q != nil {
		out.Quality = &compactQuality{
			Score: q.Score, Basis: q.Basis, SlideScores: q.SlideScores, Issues: q.Issues,
			Scope: q.Scope, StructuralScore: q.StructuralScore,
		}
		if q.QualityGate != nil {
			out.Quality.QualityGate = &compactGate{Passed: q.QualityGate.Passed, Reasons: q.QualityGate.Reasons}
		}
	}
	if r.Explanation != nil {
		out.Explanation = &compactExplanation{Slides: r.Explanation.Slides}
	}
	return json.Marshal(out)
}

// Catalogue purposes are authored for choosing, not the opening nouns of a
// long authoring contract. Keep the detailed summary on named-kind requests.
var catalogueKindPurposes = map[semantic.SlideKind]string{
	"agenda":            "Contents, current section",
	"architecture":      "System tiers, rails",
	"big_statement":     "One large statement",
	"bridge":            "Walk from one number to another",
	"bullet_chart":      "Actuals vs targets",
	"chart_insight":     "Chart and takeaway",
	"checklist":         "Done/open/blocked",
	"closing":           "Closing line, ask",
	"comparison":        "Options side by side",
	"cycle":             "Loops, hubs, rings",
	"decision":          "Options, recommendation",
	"decision_tree":     "Branching decisions",
	"executive_summary": "Key conclusions, ask",
	"fishbone":          "Causes by category",
	"framework":         "SWOT, forces, BMC",
	"heatmap":           "Numeric colour grid",
	"image_case":        "Photo and evidence",
	"image_hero":        "Photo, headline",
	"layout_page":       "Named layout boxes",
	"ipo_flow":          "Inputs, process, outputs",
	"issue_tree":        "Root cause, question tree",
	"kpi_snapshot":      "Several key metrics",
	"matrix_2x2":        "Position on two axes",
	"maturity":          "Capability levels",
	"maturity_stages":   "Stages climbing, with figures",
	"iceberg":           "Visible tip, hidden mass",
	"layer_flow":        "Blocks with an arrow between",
	"share_bars":        "Bars sized by share",
	"next_steps":        "Actions, owners, dates",
	"plain_list":        "List with bold leads",
	"nine_box_talent":   "Performance, potential",
	"option_matrix":     "Score options by criteria",
	"org":               "Reporting lines, governance",
	"pestel":            "Six external forces",
	"panel_bars":        "Panels of bars, one measure each",
	"photo_grid":        "2–4 captioned photos",
	"pillars":           "Pillars and foundation",
	"process":           "Steps or decisions",
	"prose_2col":        "Two-column prose",
	"pyramid":           "Tiers, base to apex",
	"quote":             "Attributed quotes",
	"raci":              "Who does what per activity (RACI)",
	"raw_json2pptx":     "Raw slide payload",
	"regions":           "Exhibit and its meaning",
	"risk_heatmap":      "Likelihood and impact, not a table",
	"roadmap":           "Phases, dates, milestones",
	"section":           "Chapter divider, its question",
	"sources":           "Numbered references",
	"spectrum":          "Appetite levels, not bullet columns",
	"stakeholder_map":   "Influence vs interest",
	"stat":              "One headline number",
	"stencil":           "Designer shapes",
	"status_board":      "Workstream RAG",
	"table":             "Exact figures grid",
	"team":              "People, roles, bios",
	"three_horizons":    "Now, next, later bets",
	"timeline":          "Dated milestones",
	"timeline_vertical": "Dated vertical stops",
	"title":             "Cover with audience and date",
	"value_chain":       "Value-chain steps",
	"venn":              "Overlapping sets",
}

func catalogueKindSummary(kind semantic.SlideKind, summary string) string {
	if purpose := catalogueKindPurposes[kind]; purpose != "" {
		return purpose
	}
	return cutSummaryAtWord(oneLineSummary(summary), 90)
}

// catalogueAliases keeps the first two accepted spellings of each required
// field; kinds:[name] lists them all.
func catalogueAliases(k semantic.SlideKind, in map[string][]string) map[string][]string {
	if in == nil || !catalogueAliasKinds[k] {
		return nil
	}
	out := make(map[string][]string, len(in))
	for field, aliases := range in {
		if len(aliases) > 2 {
			aliases = aliases[:2]
		}
		out[field] = aliases
	}
	return out
}

// catalogueAliasKinds are the kinds whose catalogue row names an alias: the
// two where agents most often write the other spelling (steps for phases,
// metrics for kpis). The default catalogue is held to a byte cap
// (onboarding_slide_kinds_bytes), so every other kind's aliases come with
// kinds:[name] or fields:["item_schema"].
var catalogueAliasKinds = map[semantic.SlideKind]bool{semantic.KindCycle: true, semantic.KindKPISnapshot: true}

// summarizeSeverities is the diagnostics_summary of a response: nil when the
// response has no finding at all (the field stays out of a clean response).
func summarizeSeverities(severities []string, any bool) *diagnostics.DiagnosticsSummary {
	if !any {
		return nil
	}
	return diagnostics.SummarizeSeverities(severities)
}
