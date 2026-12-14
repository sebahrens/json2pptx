package main

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/policy/inlinemarkup"
	"github.com/sebahrens/json2pptx/internal/render"
	"github.com/sebahrens/json2pptx/svggen"
)

// capabilitiesResponse is the JSON output for the get_capabilities tool.
//
// The response carries both the rich json2pptx-specific envelope (runtime,
// changelog_url, mcp_tools_available, deprecated_fields) and the standardized
// cross-server envelope (tool_list, registry, deprecations, vocabularies,
// features) that mirrors svggen-mcp's get_capabilities. Agents can parse
// either shape; the standardized fields enable drift detection across both
// MCP servers without server-specific code paths.
type capabilitiesResponse struct {
	SchemaVersion      string         `json:"schema_version"`
	SkillSchemaVersion string         `json:"skill_schema_version"`
	ToolVersion        string         `json:"tool_version"`
	ChangelogURL       string         `json:"changelog_url"`
	MCPToolsAvailable  []mcpToolEntry `json:"mcp_tools_available,omitempty"`
	// ToolList is the cross-server-aligned tool catalog: each entry carries
	// {name, description}. Mirrors svggen-mcp's tool_list. Populated by
	// calling every registered tool's constructor.
	ToolList []capabilitiesToolListEntry `json:"tool_list,omitempty"`
	// Registry groups the canonical names of every registered chart, diagram,
	// and pattern this server can render. Mirrors svggen-mcp's registry block
	// (which leaves patterns empty since it has no pattern engine).
	Registry         capabilitiesRegistry          `json:"registry,omitzero"`
	DeprecatedFields []capabilitiesDeprecatedField `json:"deprecated_fields,omitempty"`
	// Deprecations is the cross-server-aligned deprecation list. Today it is
	// the same content as DeprecatedFields; the alias exists so agents can
	// read a single key name on both MCP servers.
	Deprecations []capabilitiesDeprecatedField `json:"deprecations,omitempty"`
	Features     capabilitiesFeatures          `json:"features,omitzero"`
	Runtime      capabilitiesRuntime           `json:"runtime,omitzero"`
	// Deployment is what the server picked up: config file, template
	// directories in search order, default template, asset roots, tools, each
	// with its source and whether it exists (`json2pptx config show`,
	// home-masked). Only when the deployment section is requested.
	Deployment   *deploymentReport        `json:"deployment,omitempty"`
	Vocabularies capabilitiesVocabularies `json:"vocabularies,omitzero"`
	ErrorCodes   []string                 `json:"error_codes,omitempty"`
	// CLIOnlyCommands lists dispatchable CLI commands that have no MCP tool,
	// each with the reason it is CLI-only. This is the reverse of the per-tool
	// mcp_only_reason carried in mcp_tools_available[]: an agent that wants a
	// capability absent from the MCP catalog can discover here whether a CLI
	// command covers it and why it was not exposed as a tool.
	CLIOnlyCommands []capabilitiesCLIOnlyCommand `json:"cli_only_commands,omitempty"`
	// SectionsIncluded echoes the projection this response carries, so an agent
	// can tell an omitted section from an empty one (go-slide-creator-5pta).
	SectionsIncluded []string `json:"sections_included,omitempty"`
}

// capabilitiesCLIOnlyCommand describes one dispatchable CLI command that
// intentionally has no MCP tool counterpart.
type capabilitiesCLIOnlyCommand struct {
	Name          string `json:"name"`
	CLIOnlyReason string `json:"cli_only_reason"`
}

// capabilitiesToolListEntry is the cross-server-aligned tool descriptor used
// by the standardized `tool_list` field. Mirrors svggen-mcp's tool_list entry.
type capabilitiesToolListEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// capabilitiesRegistry groups the registered chart, diagram, and pattern
// names so agents can ask one question to discover what the server can
// render. Mirrors svggen-mcp's registry block.
type capabilitiesRegistry struct {
	Charts   []string `json:"charts"`
	Diagrams []string `json:"diagrams"`
	Patterns []string `json:"patterns"`
}

// runtimeDirUnconfigured is the explicit value reported in the runtime block
// for templates_dir / output_dir when the caller supplied no directory context,
// so an empty path is never silently emitted as "".
const runtimeDirUnconfigured = "(not configured)"

// capabilitiesRuntime exposes environment-dependent state that complements
// the static feature flags: whether write operations are gated on, whether
// render dependencies are installed, which directories the server uses, and
// a schema fingerprint that changes when the contract surface changes.
type capabilitiesRuntime struct {
	SettingsWriteEnabled bool     `json:"settings_write_enabled"`
	RenderAvailable      bool     `json:"render_available"`
	RenderMissingCmds    []string `json:"render_missing_commands"`
	TemplatesDir         string   `json:"templates_dir"`
	OutputDir            string   `json:"output_dir"`
	SchemaFingerprint    string   `json:"schema_fingerprint"`
	// RenderCacheBytes is what the on-disk render cache currently occupies.
	// Artifacts accumulate under the temp dir on a long-lived server, and an
	// agent had no way to see how much it was using (go-slide-creator-dpys).
	// The cache is bounded — see RenderCachePolicy — so this is visibility,
	// not a chore.
	RenderCacheBytes  int64  `json:"render_cache_bytes"`
	RenderCachePolicy string `json:"render_cache_policy"`
}

// mcpToolEntry describes an MCP tool with its version and classification
// metadata. The classification fields (kind, phase, side-effects, CLI
// counterpart, primitive_alternatives) are merged in by mcpToolCatalog from
// toolClassifications() so agents can distinguish composable primitives from
// opinionated workflow facades without parsing tool descriptions.
type mcpToolEntry struct {
	Name    string `json:"name"`
	AddedIn string `json:"added_in"`
	// Kind is "primitive", "workflow_facade", or "diagnostic".
	Kind string `json:"kind"`
	// Phase is the workflow stage: "discovery", "plan", "vary", "render",
	// "repair", or "settings".
	Phase string `json:"phase"`
	// MutatesState is true when the tool persists server-side state.
	MutatesState bool `json:"mutates_state"`
	// WritesFiles is true when the tool produces artifact files on disk.
	WritesFiles bool `json:"writes_files"`
	// RenderDependency is true when the tool needs LibreOffice + ImageMagick.
	RenderDependency bool `json:"render_dependency"`
	// APIKeyDependency is true when the tool uses ANTHROPIC_API_KEY by default.
	APIKeyDependency bool `json:"api_key_dependency"`
	// CLICounterpart is the closest CLI subcommand.
	CLICounterpart string `json:"cli_counterpart,omitempty"`
	// MCPOnlyReason explains why a tool has no 1:1 CLI subcommand.
	MCPOnlyReason string `json:"mcp_only_reason,omitempty"`
	// PrimitiveAlternatives lists the primitives a workflow_facade composes.
	PrimitiveAlternatives []string `json:"primitive_alternatives,omitempty"`
	// InCoreProfile is true when the tool is advertised by the "core"
	// MCP tool profile. Tools with false are only listed when the server runs
	// with --tools=all (or JSON2PPTX_MCP_TOOLS=all).
	InCoreProfile bool `json:"in_core_profile"`
}

// capabilitiesVocabularies exposes categorical enums and vocabularies so agents
// can discover valid values programmatically instead of parsing tool descriptions.
type capabilitiesVocabularies struct {
	// RepairFixKinds is the EXECUTABLE vocabulary: the kinds repair_slide
	// applies. AdvisoryFixKinds is the rest — kinds a finding can name whose
	// remedy is an authoring decision, which repair_slide reports as
	// advisory_fix_kind rather than executing (go-slide-creator-ui4c).
	RepairFixKinds []string `json:"repair_fix_kinds"`
	// RepairFixKindParams documents each executable kind's params (kept out of
	// repair_slide's tool description to hold tools/list small).
	RepairFixKindParams map[string]string   `json:"repair_fix_kind_params"`
	AdvisoryFixKinds    []string            `json:"advisory_fix_kinds"`
	FitFindingCodes     []string            `json:"fit_finding_codes"`
	ContentTypes        []string            `json:"content_types"`
	SlideTransitions    []string            `json:"slide_transitions"`
	TransitionSpeeds    []string            `json:"transition_speeds"`
	BuildAnimations     []string            `json:"build_animations"`
	ChartTypes          []string            `json:"chart_types"`
	DiagramTypes        []string            `json:"diagram_types"`
	PlaceholderAliases  map[string][]string `json:"placeholder_aliases"`
	PatternNames        []string            `json:"pattern_names"`
	PatternAliases      map[string]string   `json:"pattern_aliases"`
}

// capabilitiesDeprecatedField describes a deprecated JSON input field.
type capabilitiesDeprecatedField struct {
	Path        string `json:"path"`
	Replacement string `json:"replacement"`
	RemovedIn   string `json:"removed_in,omitempty"`
}

// capabilitiesFitReport describes fit_report support and per-tool defaults.
type capabilitiesFitReport struct {
	Supported bool            `json:"supported"`
	DefaultIn map[string]bool `json:"default_in"`
}

// capabilitiesAssetLimits exposes the per-asset-kind size caps the engine
// enforces on local SVG/raster files (icon.path, image_value.path,
// background.image, GridImageInput.path) and inline SVG markup
// (icon.svg_data). Soft-cap breaches emit ASSET_TOO_LARGE at warning severity;
// hard-cap breaches emit it at error severity. Each pair is overridable via
// the matching env var so operators can tighten or relax limits without
// recompiling.
type capabilitiesAssetLimits struct {
	SVGSoftBytes        int64  `json:"svg_soft_bytes"`
	SVGHardBytes        int64  `json:"svg_hard_bytes"`
	RasterSoftBytes     int64  `json:"raster_soft_bytes"`
	RasterHardBytes     int64  `json:"raster_hard_bytes"`
	SVGSoftEnv          string `json:"svg_soft_env"`
	SVGHardEnv          string `json:"svg_hard_env"`
	RasterSoftEnv       string `json:"raster_soft_env"`
	RasterHardEnv       string `json:"raster_hard_env"`
	FindingCodeOnBreach string `json:"finding_code_on_breach"`
}

// capabilitiesFeatures describes feature flags the server supports.
type capabilitiesFeatures struct {
	StrictFit            []string                   `json:"strict_fit"`
	CompactResponses     bool                       `json:"compact_responses"`
	FitReport            capabilitiesFitReport      `json:"fit_report"`
	StrictUnknownKeys    bool                       `json:"strict_unknown_keys"`
	NamedPatterns        bool                       `json:"named_patterns"`
	TemplateSettings     bool                       `json:"template_settings"`
	SupportsInlineMarkup []string                   `json:"supports_inline_markup"`
	SupportsSpeakerNotes bool                       `json:"supports_speaker_notes"`
	OutputValidation     []string                   `json:"output_validation"`
	PlaceholderPolicy    []string                   `json:"placeholder_policy"`
	Compose              composeFeatureCapabilities `json:"compose"`
	// ComposeEnvelope is a top-level boolean signaling that recommend_visual
	// can return Category=="compose" candidates and that ComposeInput is a
	// supported slide-input envelope. Mirrors the detailed Compose struct so
	// agents can capability-gate without inspecting nested fields.
	ComposeEnvelope bool `json:"compose_envelope"`
	// BaseDir lists the MCP tools that accept the `base_dir` parameter for
	// portable resolution of relative local-asset paths (image_value.path,
	// background.image, shape_grid image/icon paths). When absent, the server
	// falls back to its process CWD (legacy behaviour). Agents that need
	// reproducible behaviour across launch configurations should always send
	// an absolute base_dir.
	BaseDir []string `json:"base_dir"`
	// AssetLimits exposes the per-kind size caps enforced on icons, images,
	// and slide-background assets. Agents that pre-validate user inputs can
	// reject oversized assets locally instead of round-tripping through the
	// server.
	AssetLimits capabilitiesAssetLimits `json:"asset_limits"`
	// DeckChrome advertises the top-level `chrome` block (deck-wide footer
	// chrome with confidentiality / client / project / date composites plus
	// page numbers and section crumb). Surfaced as an explicit flag so agents
	// can discover the feature without scanning the generate_presentation
	// description.
	DeckChrome capabilitiesFeatureFlag `json:"deck_chrome"`
	// PageNumbers advertises the `chrome.page_numbers` sub-block (format
	// templates with {current}/{total} placeholders and per-slide-type skip
	// list).
	PageNumbers capabilitiesFeatureFlag `json:"page_numbers"`
	// SectionStructure advertises the top-level `structure` block
	// (`cover` / `closing` / `auto_agenda` / `sections[]`) that expands into a
	// flat slide sequence with auto-generated dividers. Mutually exclusive
	// with top-level `slides`.
	SectionStructure capabilitiesFeatureFlag `json:"section_structure"`
	// SectionCrumb advertises the `chrome.section_crumb` boolean that surfaces
	// the current section title in the footer. Requires a populated structure
	// block to be useful.
	SectionCrumb capabilitiesFeatureFlag `json:"section_crumb"`
	// DesignMode advertises the presentation-level `design_mode` field. It is a
	// FIELD, not a tool argument; the design_mode_violation refusal points an
	// agent here to learn where it belongs (go-slide-creator-g0er).
	DesignMode capabilitiesFeatureFlag `json:"design_mode"`
	// QualityModes truth-labels the auto_repair / make_deck quality regimes: the
	// default deterministic loop (static + render-fit findings only) and the
	// opt-in visual_qa phase (render → inspect_slide_images → repair, plus
	// optional palette audit). Lets agents discover the visual_qa parameter and
	// its preconditions without parsing the tool descriptions.
	QualityModes    capabilitiesQualityModes `json:"quality_modes"`
	FeatureVersions map[string]string        `json:"feature_versions"`
}

// capabilitiesQualityModes describes the auto_repair / make_deck inspection
// regimes so agents can capability-gate the opt-in visual_qa phase.
type capabilitiesQualityModes struct {
	Default       string   `json:"default"`
	Modes         []string `json:"modes"`
	VisualQAOptIn bool     `json:"visual_qa_opt_in"`
	Version       string   `json:"version"`
	UsageHint     string   `json:"usage_hint"`
}

// capabilitiesFeatureFlag is the standard descriptor for an opt-in JSON-input
// feature: whether it is supported, the schema version it became available in,
// and a one-line authoring hint pointing agents at the JSON field that turns
// it on. Used by deck_chrome, page_numbers, section_structure, and
// section_crumb so agents can capability-gate each without parsing tool
// descriptions or SKILL.md.
type capabilitiesFeatureFlag struct {
	Supported bool   `json:"supported"`
	Version   string `json:"version"`
	UsageHint string `json:"usage_hint"`
}

// mcpToolCatalog returns the full list of MCP tools with version metadata,
// sorted by name. Keep this in sync with the s.AddTool calls in runMCP.
func mcpToolCatalog() []mcpToolEntry {
	entries := []mcpToolEntry{
		// Tools from 1.0.0
		{Name: "generate_presentation", AddedIn: "1.0.0"},
		{Name: "list_templates", AddedIn: "1.0.0"},
		{Name: "get_data_format_hints", AddedIn: "1.0.0"},
		{Name: "get_chart_capabilities", AddedIn: "1.0.0"},
		{Name: "get_diagram_capabilities", AddedIn: "1.0.0"},
		{Name: "validate_input", AddedIn: "1.0.0"},
		// Tools from 2.0.0
		{Name: "recommend_pattern", AddedIn: "2.0.0"},
		{Name: "list_patterns", AddedIn: "2.0.0"},
		{Name: "show_pattern", AddedIn: "2.0.0"},
		{Name: "validate_pattern", AddedIn: "2.0.0"},
		{Name: "expand_pattern", AddedIn: "2.0.0"},
		{Name: "list_icons", AddedIn: "2.0.0"},
		{Name: "table_density_guide", AddedIn: "2.0.0"},
		{Name: "resolve_theme", AddedIn: "2.0.0"},
		{Name: "render_slide_image", AddedIn: "2.0.0"},
		{Name: "render_deck_thumbnails", AddedIn: "2.0.0"},
		{Name: "score_deck", AddedIn: "2.0.0"},
		{Name: "preview_presentation_plan", AddedIn: "2.0.0"},
		{Name: "repair_slide", AddedIn: "2.0.0"},
		{Name: "list_template_settings", AddedIn: "2.0.0"},
		{Name: "register_template_setting", AddedIn: "2.0.0"},
		{Name: "delete_template_setting", AddedIn: "2.0.0"},
		{Name: "get_capabilities", AddedIn: "2.0.0"},
		// Tools from 2.4.0
		{Name: "get_shape_catalog", AddedIn: "2.4.0"},
		// Tools from 2.8.0
		{Name: "read_presentation", AddedIn: "2.8.0"},
		// Tools from 3.1.0
		{Name: "analyze_deck_rhythm", AddedIn: "3.1.0"},
		{Name: "plan_deck", AddedIn: "3.1.0"},
		{Name: "recommend_visual", AddedIn: "3.1.0"},
		// Tools from 4.2.0
		{Name: "get_input_schema", AddedIn: "4.2.0"},
		// Tools from 4.6.0
		{Name: "validate_presentation_output", AddedIn: "4.6.0"},
		// Tools from 4.7.0
		{Name: "inspect_slide_images", AddedIn: "4.7.0"},
		// Tools from 4.8.0
		{Name: "expand_patterns", AddedIn: "4.8.0"},
		// Tools from 4.9.0
		{Name: "score_candidates", AddedIn: "4.9.0"},
		// Tools from 4.11.0
		{Name: "get_started", AddedIn: "4.11.0"},
		// Tools from 4.19.0
		{Name: "render_slide_image_from_json", AddedIn: "4.19.0"},
		// Tools from 4.20.0
		{Name: "preview_slide_wireframe", AddedIn: "4.20.0"},
		// Tools from 4.24.0
		{Name: "propose_repairs", AddedIn: "4.24.0"},
		// Tools from 4.30.0
		{Name: "describe_finding", AddedIn: "4.30.0"},
		// Tools from 4.32.0
		{Name: "preview_icon", AddedIn: "4.32.0"},
		// Tools from 4.33.0
		{Name: "repair_slides_batch", AddedIn: "4.33.0"},
		// Tools from 4.34.0
		{Name: "auto_repair", AddedIn: "4.34.0"},
		// Tools from 4.35.0
		{Name: "make_deck", AddedIn: "4.35.0"},
		// Tools from 4.40.0
		{Name: "audit_palette", AddedIn: "4.40.0"},
		// Tools from 4.41.0
		{Name: "examine_template", AddedIn: "4.41.0"},
		// Tools from 4.46.0
		{Name: "apply_deck_patch", AddedIn: "4.46.0"},
		// Tools from 4.58.0 — semantic compiler (compact DeckSpec authoring)
		{Name: "validate_deck_spec", AddedIn: "4.58.0"},
		{Name: "compile_deck_spec", AddedIn: "4.58.0"},
		{Name: "render_deck_spec", AddedIn: "4.58.0"},
		{Name: "explain_deck_spec", AddedIn: "4.58.0"},
		{Name: "list_deck_archetypes", AddedIn: "4.58.0"},
		{Name: "list_slide_kinds", AddedIn: "4.58.0"},
		// Tools from 4.59.0 — host/manual visual review completion path
		{Name: "submit_visual_review", AddedIn: "4.59.0"},
		// Tools from 4.64.0
		{Name: "purge_render_cache", AddedIn: "4.64.0"},
		// Tools from 4.72.0
		{Name: "export_deck", AddedIn: "4.72.0"},
		// Tools from 5.2.0
		{Name: "list_assets", AddedIn: "5.2.0"},
		// Tools from 5.3.0
		{Name: "show_stencil", AddedIn: "5.3.0"},
	}
	// Merge the per-tool classification metadata so every entry is
	// self-describing. A missing classification leaves Kind/Phase empty;
	// TestEveryRegisteredToolIsClassified catches that.
	classifications := toolClassifications()
	core := coreToolSet()
	for i := range entries {
		entries[i].InCoreProfile = core[entries[i].Name]
		c, ok := classifications[entries[i].Name]
		if !ok {
			continue
		}
		entries[i].Kind = c.Kind
		entries[i].Phase = c.Phase
		entries[i].MutatesState = c.MutatesState
		entries[i].WritesFiles = c.WritesFiles
		entries[i].RenderDependency = c.RenderDependency
		entries[i].APIKeyDependency = c.APIKeyDependency
		entries[i].CLICounterpart = c.CLICounterpart
		entries[i].MCPOnlyReason = c.MCPOnlyReason
		entries[i].PrimitiveAlternatives = c.PrimitiveAlternatives
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries
}

// mcpToolNames returns the sorted list of all registered MCP tool names.
// Keep this in sync with the s.AddTool calls in runMCP.
func mcpToolNames() []string {
	catalog := mcpToolCatalog()
	names := make([]string, len(catalog))
	for i, e := range catalog {
		names[i] = e.Name
	}
	return names
}

// buildDeprecatedFields returns deprecated JSON input fields with their
// replacements. This is the structured version of buildDeprecations().
func buildDeprecatedFields() []capabilitiesDeprecatedField {
	return []capabilitiesDeprecatedField{
		{
			Path:        "slides[].content[].value",
			Replacement: "Use typed field: text_value, bullets_value, table_value, chart_value, diagram_value, image_value, body_and_bullets_value, or bullet_groups_value",
			RemovedIn:   "3.0.0",
		},
		{
			Path:        "slides[].content[].placeholder (raw OOXML name)",
			Replacement: "Use portable placeholder_id: title, subtitle, body, body_2",
			RemovedIn:   "3.0.0",
		},
		{
			Path:        "MCP parameter: json_input (string form)",
			Replacement: "Removed. Use presentation (object form) on generate_presentation, validate_input, repair_slide, preview_presentation_plan, score_deck",
			RemovedIn:   "2.10.0",
		},
		{
			Path:        "MCP parameter: values/overrides/cell_overrides/callout (string forms) and values_object/overrides_object/cell_overrides_object/callout_object (_object suffix)",
			Replacement: "Removed. Use object parameters: values, overrides, cell_overrides, callout on validate_pattern, expand_pattern",
			RemovedIn:   "2.10.0",
		},
	}
}

func mcpGetCapabilitiesTool() mcp.Tool {
	return mcp.NewTool("get_capabilities",
		mcp.WithDescription("Returns schema version, skill_schema_version, feature flags, and deprecated fields. Compare schema_version across sessions — a major bump means breaking changes.\n\n`sections` selects runtime, features, deprecations, vocabularies, registry, tools, error_codes, deployment (config, template dirs, default template and tools in effect), cli, or all. Default: runtime, features, deprecations (~8 KB vs ~84 KB for all). tools/list already provides the tool catalogue; CLI commands are not callable over MCP. schema_version, skill_schema_version, tool_version and changelog_url are always present; runtime.schema_fingerprint is present when runtime is selected (including the default). sections_included echoes the selection."),
		mcp.WithArray("sections",
			mcp.Description("Capability sections to return (enum). Default: [runtime, features, deprecations]. A comma-separated string is also accepted."),
			mcp.Items(map[string]any{"type": "string", "enum": capSectionsKnown}),
		),
		mcp.WithString("output_schema",
			mcp.Description("A tool name: return only {tool, output_schema}, that tool's result schema. tools/list omits output schemas unless the server runs with --output-schemas."),
		),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaGetCapabilities)),
	)
}

// toolOutputSchemaResult answers get_capabilities output_schema:"<tool>".
func toolOutputSchemaResult(ctx context.Context, name string) (*mcp.CallToolResult, error) {
	ctor, ok := toolConstructors()[name]
	if !ok {
		return argInvalidValue("get_capabilities", "INVALID_PARAMETER", "output_schema",
			fmt.Sprintf("unknown tool %q", name), "string", "render_deck_spec", nil), nil
	}
	tool := ctor()
	var schema any
	if len(tool.RawOutputSchema) > 0 {
		if err := json.Unmarshal(tool.RawOutputSchema, &schema); err != nil {
			return api.MCPSimpleError("INTERNAL", fmt.Sprintf("output schema of %s does not parse: %v", name, err)), nil
		}
	}
	result, err := api.MCPSuccessResult(ctx, map[string]any{
		"schema_version": SchemaVersion, "skill_schema_version": SchemaVersion, "tool_version": Version,
		"changelog_url": "docs/SCHEMA_CHANGELOG.md", "sections_included": []string{},
		"tool": name, "output_schema": schema,
	})
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal the output schema: %v", err)), nil
	}
	return result, nil
}

func (mc *mcpConfig) handleGetCapabilities(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if raw, present := request.GetArguments()["output_schema"]; present {
		name, ok := raw.(string)
		if !ok || strings.TrimSpace(name) == "" {
			return argInvalidValue("get_capabilities", "INVALID_PARAMETER", "output_schema",
				"output_schema must be a tool name", "string", "render_deck_spec", nil), nil
		}
		return toolOutputSchemaResult(ctx, strings.TrimSpace(name))
	}
	sections, err := parseCapabilitySections(request)
	if err != nil {
		return argInvalidValue("get_capabilities", "INVALID_PARAMETER", "sections", err.Error(),
			"array", capSectionsDefault, nil), nil
	}
	return buildCapabilitiesResultFor(ctx, mc.templatesDir, mc.outputDir, sections)
}

// buildCapabilitiesResult constructs the full capabilities response. It is
// shared by the MCP handler and the CLI subcommand.
func buildCapabilitiesResult(ctx context.Context, templatesDir, outputDir string) (*mcp.CallToolResult, error) {
	return buildCapabilitiesResultFor(ctx, templatesDir, outputDir, sectionSet([]string{capSectionAll}))
}

// buildCapabilitiesResultFor is buildCapabilitiesResult projected to the
// requested sections. The CLI subcommand asks for everything; the MCP handler
// passes what the caller requested (go-slide-creator-5pta).
func buildCapabilitiesResultFor(ctx context.Context, templatesDir, outputDir string, sections capabilitySections) (*mcp.CallToolResult, error) {
	codes := diagnostics.AllCodes()
	sort.Strings(codes)

	renderAvail, renderMissing := render.DependencyStatus()

	resolvedTemplatesDir, resolvedOutputDir := resolveRuntimeDirs(templatesDir, outputDir)

	deprecations := buildDeprecatedFields()
	resp := capabilitiesResponse{
		SchemaVersion:      SchemaVersion,
		SkillSchemaVersion: SchemaVersion,
		ToolVersion:        Version,
		ChangelogURL:       "docs/SCHEMA_CHANGELOG.md",
		MCPToolsAvailable:  mcpToolCatalog(),
		ToolList:           buildToolList(),
		Registry:           buildRegistry(),
		DeprecatedFields:   deprecations,
		Deprecations:       deprecations,
		Features: capabilitiesFeatures{
			StrictFit:        []string{"off", "warn", "strict"},
			CompactResponses: true,
			FitReport: capabilitiesFitReport{
				Supported: true,
				DefaultIn: map[string]bool{
					"validate_input":            true,
					"preview_presentation_plan": true,
					"generate_presentation":     false,
				},
			},
			StrictUnknownKeys:    true,
			NamedPatterns:        true,
			TemplateSettings:     true,
			SupportsInlineMarkup: inlinemarkup.SupportedTags,
			SupportsSpeakerNotes: true,
			OutputValidation:     []string{"off", "warn", "strict"},
			PlaceholderPolicy:    []string{"off", "warn", "strict"},
			Compose:              composeCapabilities(),
			ComposeEnvelope:      true,
			BaseDir: []string{
				"generate_presentation",
				"validate_input",
				"preview_presentation_plan",
				"render_slide_image_from_json",
				"score_deck",
				"auto_repair",
				"make_deck",
				"examine_template",
			},
			AssetLimits: buildAssetLimits(),
			DeckChrome: capabilitiesFeatureFlag{
				Supported: true,
				Version:   "2.8.0",
				UsageHint: "Set top-level chrome:{confidentiality,client_name,project_code,footer_date,page_numbers,section_crumb,tracker}. Composites into a deck-wide footer; auto-suppressed on title/closing slides. tracker:true sets the current section name above each content slide's title (from structure.sections or the preceding section slide).",
			},
			DesignMode: capabilitiesFeatureFlag{
				Supported: true,
				Version:   "2.11.0",
				UsageHint: "Set presentation.design_mode:\"free\" (a FIELD of the presentation object, not a tool argument) to honor hand-set shape_grid text sizes and non-theme fills. The default \"constrained\" refuses them with design_mode_violation.",
			},
			PageNumbers: capabilitiesFeatureFlag{
				Supported: true,
				Version:   "2.8.0",
				UsageHint: "Set chrome.page_numbers:{enabled,format,skip}. format supports {current}/{total} placeholders; default skip is [\"title\",\"closing\"]. Requires the deck chrome block.",
			},
			SectionStructure: capabilitiesFeatureFlag{
				Supported: true,
				Version:   "2.7.0",
				UsageHint: "Set top-level structure:{cover,closing,auto_agenda,sections[]} (each section has title + slides[]). Expands into a flat slide sequence with auto-generated section dividers. Mutually exclusive with top-level slides.",
			},
			SectionCrumb: capabilitiesFeatureFlag{
				Supported: true,
				Version:   "2.8.0",
				UsageHint: "Set chrome.section_crumb:true to append the current section.title to the footer line on that section's CONTENT slides (\"Confidential — Acme | Sept 2026 | Market context\"). Section dividers keep the plain line — they already announce the section in display type — and cover/agenda/closing slides are outside any section. On a flat slides[] deck the running section is the preceding section slide's title, exactly as chrome.tracker uses it.",
			},
			QualityModes: capabilitiesQualityModes{
				Default:       qualityModeDeterministic,
				Modes:         []string{qualityModeDeterministic, qualityModeVisualQA},
				VisualQAOptIn: true,
				Version:       "4.43.0",
				UsageHint:     "auto_repair / make_deck default to the deterministic loop (static + render-fit findings, no rendering or API key). Pass visual_qa:{enabled:true} to add the opt-in vision/heuristic visual refinement phase (needs libreoffice + magick; ANTHROPIC_API_KEY for vision, else heuristic fallback). The response's visual_qa.requirements reports resolved preconditions and cost. quality_mode reports the regime that ACTUALLY ran (alias of quality.actual); the quality block ({requested, actual, inspection_mode?, fallback_reasons[]?}) separates the requested mode from the one that ran, so a requested-but-skipped visual phase reads deterministic rather than overstating rigor. A present-but-malformed visual_qa fails fast with INVALID_PARAMETER.",
			},
			FeatureVersions: map[string]string{
				"strict_fit":               "2.0.0",
				"compact_responses":        "2.0.0",
				"fit_report":               "2.0.0",
				"strict_unknown_keys":      "2.0.0",
				"named_patterns":           "2.0.0",
				"template_settings":        "2.0.0",
				"supports_inline_markup":   "2.5.0",
				"supports_speaker_notes":   "2.5.0",
				"output_validation":        "4.6.0",
				"placeholder_policy":       "4.51.0",
				"compose":                  "4.10.0",
				"compose_envelope":         "4.11.0",
				"base_dir":                 "4.25.0",
				"asset_limits":             "4.33.0",
				"deck_chrome":              "2.8.0",
				"design_mode":              "2.11.0",
				"page_numbers":             "2.8.0",
				"section_structure":        "2.7.0",
				"section_crumb":            "2.8.0",
				"quality_modes":            "4.43.0",
				"template_aware_recommend": "4.44.0",
				"template_aware_plan":      "4.45.0",
				"tool_classification":      "4.47.0",
			},
		},
		Runtime: capabilitiesRuntime{
			SettingsWriteEnabled: settingsWriteAllowed(),
			RenderAvailable:      renderAvail,
			RenderMissingCmds:    nonNilStrings(renderMissing),
			TemplatesDir:         resolvedTemplatesDir,
			OutputDir:            resolvedOutputDir,
			SchemaFingerprint:    schemaFingerprint(),
			RenderCacheBytes:     render.CacheBytes(),
			RenderCachePolicy:    render.ArtifactCleanupPolicy,
		},
		Vocabularies:    buildVocabularies(),
		ErrorCodes:      codes,
		CLIOnlyCommands: buildCLIOnlyCommands(),
	}
	if sections.has(capSectionDeployment) {
		resp.Deployment = deploymentForWire(templatesDir)
	}
	applyCapabilitySections(&resp, sections)

	mcpResult, err := api.MCPSuccessResult(ctx, resp)
	if err != nil {
		return api.MCPSimpleError("INTERNAL", "failed to marshal capabilities response"), nil
	}
	return mcpResult, nil
}

// repairFixKinds returns the sorted executable fix kinds — the ones
// applyRepairFix can actually apply. The vocabulary lives in
// internal/patterns/fix_kinds.go so findings, repair_slide, propose_repairs and
// get_capabilities cannot drift apart (go-slide-creator-ui4c);
// TestRepairFixKindsMatchApplySwitch pins it against the switch.
func repairFixKinds() []string {
	return patterns.ExecutableFixKinds()
}

// advisoryFixKinds returns the sorted advisory fix kinds: kinds a finding may
// name whose remedy needs an authoring decision.
func advisoryFixKinds() []string {
	return patterns.AdvisoryFixKinds()
}

// deprecationWarnings scans a parsed PresentationInput for usage of deprecated
// fields and returns human-readable warning strings. Agents can use these to
// migrate decks before the removal version.
func deprecationWarnings(input *PresentationInput) []string {
	var warnings []string
	for i, slide := range input.Slides {
		for j, ci := range slide.Content {
			if ci.UsesLegacyValue() {
				warnings = append(warnings, fmt.Sprintf(
					"slides[%d].content[%d]: uses deprecated 'value' field (removed in 3.0.0) — use typed field (%s_value) instead",
					i, j, ci.Type,
				))
			}
		}
	}
	return warnings
}

// buildVocabularies constructs the vocabularies section from authoritative sources.
func buildVocabularies() capabilitiesVocabularies {
	// Chart types from svggen registry.
	chartTypes := svggen.Types()
	sort.Strings(chartTypes)

	// Diagram types from svggen capabilities (ready only — stubs excluded).
	diagCaps := svggen.DiagramCapabilitiesReady()
	diagramTypes := make([]string, 0, len(diagCaps))
	for _, d := range diagCaps {
		diagramTypes = append(diagramTypes, d.Type)
	}
	sort.Strings(diagramTypes)

	// Pattern names and aliases from the default registry.
	reg := patterns.Default()
	patternList := reg.List()
	patternNames := make([]string, 0, len(patternList))
	for _, p := range patternList {
		patternNames = append(patternNames, p.Name())
	}

	// Placeholder aliases grouped by portable name.
	placeholderAliases := map[string][]string{
		"title":    {"Title 1", "Title"},
		"subtitle": {"Subtitle 2", "Subtitle"},
		"body":     {"Content Placeholder 1", "Text Placeholder 1"},
		"body_2":   {"Content Placeholder 2", "Text Placeholder 2"},
		"body_3":   {"Content Placeholder 3", "Text Placeholder 3"},
	}

	return capabilitiesVocabularies{
		RepairFixKinds:      repairFixKinds(),
		RepairFixKindParams: repairFixKindParams,
		AdvisoryFixKinds:    advisoryFixKinds(),
		FitFindingCodes:     patterns.AllFitFindingCodes(),
		ContentTypes:        generator.AllContentTypes(),
		SlideTransitions:    canonicalTransitions(),
		TransitionSpeeds:    canonicalTransitionSpeeds,
		BuildAnimations:     canonicalBuilds,
		ChartTypes:          chartTypes,
		DiagramTypes:        diagramTypes,
		PlaceholderAliases:  placeholderAliases,
		PatternNames:        patternNames,
		PatternAliases:      reg.Aliases(),
	}
}

// toolConstructors returns every registered MCP tool's constructor keyed by
// the tool name returned by that constructor. Keep this map in lockstep with
// the s.AddTool calls in runMCP and the entries in mcpToolCatalog —
// TestMCPToolList_MatchesCatalog enforces the parity.
func toolConstructors() map[string]func() mcp.Tool {
	ctors := []func() mcp.Tool{
		mcpGenerateTool,
		mcpListTemplatesTool,
		mcpGetDataFormatHintsTool,
		mcpGetChartCapabilitiesTool,
		mcpGetDiagramCapabilitiesTool,
		mcpValidateTool,
		mcpRecommendPatternTool,
		mcpRecommendVisualTool,
		mcpListPatternsTool,
		mcpShowPatternTool,
		mcpShowStencilTool,
		mcpValidatePatternTool,
		mcpExpandPatternTool,
		mcpExpandPatternsTool,
		mcpListIconsTool,
		mcpGetShapeCatalogTool,
		mcpTableDensityGuideTool,
		mcpResolveThemeTool,
		mcpRenderSlideImageTool,
		mcpRenderSlideImageFromJSONTool,
		mcpRenderDeckThumbnailsTool,
		mcpPurgeRenderCacheTool,
		mcpScoreDeckTool,
		mcpScoreCandidatesTool,
		mcpInspectSlideImagesTool,
		mcpPreviewPlanTool,
		mcpPreviewSlideWireframeTool,
		mcpRepairSlideTool,
		mcpRepairSlidesBatchTool,
		mcpProposeRepairsTool,
		mcpSubmitVisualReviewTool,
		mcpAutoRepairTool,
		mcpMakeDeckTool,
		mcpListTemplateSettingsTool,
		mcpRegisterTemplateSettingTool,
		mcpDeleteTemplateSettingTool,
		mcpAnalyzeDeckRhythmTool,
		mcpPlanDeckTool,
		mcpGetCapabilitiesTool,
		mcpGetStartedTool,
		mcpGetInputSchemaTool,
		mcpReadPresentationTool,
		mcpExportDeckTool,
		mcpValidateOutputTool,
		mcpDescribeFindingTool,
		mcpListAssetsTool,
		mcpPreviewIconTool,
		mcpAuditPaletteTool,
		mcpExamineTemplateTool,
		mcpApplyDeckPatchTool,
		mcpValidateDeckSpecTool,
		mcpCompileDeckSpecTool,
		mcpRenderDeckSpecTool,
		mcpExplainDeckSpecTool,
		mcpListDeckArchetypesTool,
		mcpListSlideKindsTool,
	}
	out := make(map[string]func() mcp.Tool, len(ctors))
	for _, c := range ctors {
		t := c()
		out[t.Name] = c
	}
	return out
}

// buildToolList returns the standardized {name, description} catalog used by
// the cross-server-aligned tool_list field. Order mirrors mcpToolCatalog (by
// name) so output is deterministic.
func buildToolList() []capabilitiesToolListEntry {
	ctors := toolConstructors()
	catalog := mcpToolCatalog()
	out := make([]capabilitiesToolListEntry, 0, len(catalog))
	for _, e := range catalog {
		c, ok := ctors[e.Name]
		if !ok {
			// Defensive: a name in the catalog without a constructor is a
			// programmer error. Surface it as an empty description rather
			// than dropping the entry so the missing tool is visible.
			out = append(out, capabilitiesToolListEntry{Name: e.Name})
			continue
		}
		t := c()
		out = append(out, capabilitiesToolListEntry{
			Name:        t.Name,
			Description: t.Description,
		})
	}
	return out
}

// buildAssetLimits resolves the current asset-size caps (soft and hard, for
// SVG and raster) by calling the same helpers used to enforce them at
// resolve time, so the advertised numbers can never disagree with the
// enforced numbers.
func buildAssetLimits() capabilitiesAssetLimits {
	svg := svgSizeLimits()
	raster := rasterSizeLimits()
	return capabilitiesAssetLimits{
		SVGSoftBytes:        svg.SoftBytes,
		SVGHardBytes:        svg.HardBytes,
		RasterSoftBytes:     raster.SoftBytes,
		RasterHardBytes:     raster.HardBytes,
		SVGSoftEnv:          envMaxSVGSoftBytes,
		SVGHardEnv:          envMaxSVGHardBytes,
		RasterSoftEnv:       envMaxRasterSoftBytes,
		RasterHardEnv:       envMaxRasterHardBytes,
		FindingCodeOnBreach: diagnostics.CodeAssetTooLarge,
	}
}

// buildCLIOnlyCommands returns the dispatchable CLI commands that have no MCP
// tool, sorted by name, drawing on the same cliCommandClassifications() source
// of truth that the reverse parity gate enforces. Surfacing this list makes the
// CLIOnlyReason discoverable to agents, symmetric with the mcp_only_reason
// carried per MCP tool.
func buildCLIOnlyCommands() []capabilitiesCLIOnlyCommand {
	classes := cliCommandClassifications()
	names := cliOnlyCommandNames()
	out := make([]capabilitiesCLIOnlyCommand, 0, len(names))
	for _, name := range names {
		out = append(out, capabilitiesCLIOnlyCommand{
			Name:          name,
			CLIOnlyReason: classes[name].CLIOnlyReason,
		})
	}
	return out
}

// buildRegistry returns the standardized chart/diagram/pattern registry used
// by the cross-server-aligned registry field. Pulls from the same sources
// as buildVocabularies so the two cannot drift.
func buildRegistry() capabilitiesRegistry {
	voc := buildVocabularies()
	return capabilitiesRegistry{
		Charts:   voc.ChartTypes,
		Diagrams: voc.DiagramTypes,
		Patterns: voc.PatternNames,
	}
}

// nonNilStrings returns an empty slice for a nil one. A nil slice marshals to
// JSON null, but the wire schema declares this field as an array — a validating
// MCP client rejects the response over it (go-slide-creator-vtqo).
func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// resolveRuntimeDirs reports the templates and output directories as an agent
// should read them. An empty dir means the caller has no runtime context (e.g. a
// programmatic invocation); that is reported explicitly rather than as a blank
// string, so "unconfigured" is distinguishable from a resolved path. The CLI and
// MCP entry points both pass non-empty defaults, so the sentinel only surfaces
// for direct callers that omit the context.
//
// Shared by get_capabilities and get_started, which must not describe the same
// server differently (go-slide-creator-a7fh).
func resolveRuntimeDirs(templatesDir, outputDir string) (templates, output string) {
	templates = templatesDir
	switch {
	case templates == "":
		templates = runtimeDirUnconfigured
	default:
		dir, embedded := resolveTemplatesDir(templates)
		if embedded {
			templates = "(embedded)"
		} else {
			templates = dir
		}
	}
	output = outputDir
	if output == "" {
		output = runtimeDirUnconfigured
	}
	return templates, output
}
