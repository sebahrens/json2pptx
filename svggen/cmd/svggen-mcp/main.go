// Package main provides an MCP (Model Context Protocol) server for svggen diagram rendering.
//
// Usage:
//
//	svggen-mcp              # Start MCP server over stdio
//	svggen-mcp --version    # Print version
//
// The server exposes six tools:
//   - render_diagram: Render a diagram to SVG or PNG
//   - list_diagram_types: List all available diagram types
//   - validate_diagram: Validate diagram input without rendering
//   - get_diagram_schema: Get the data schema for a specific diagram type
//   - get_capabilities: Returns schema_version, tool list, registered chart
//     and diagram types, deprecations, and feature flags for drift detection
//   - get_started: Returns the recommended ordered MCP-call sequence for a
//     stated task (render, preflight-render, embed-in-deck)
package main

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"sort"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	// Import root package to auto-register all diagram types via init().
	"github.com/sebahrens/json2pptx/svggen"
	"github.com/sebahrens/json2pptx/svggen/core"
)

// version is the MCP server version, sourced from the svggen library so the
// server, the get_capabilities response, and the library all report a single
// value.
const version = svggen.Version

// maxOutputDimension caps render_diagram width and height in pixels.
const maxOutputDimension = 8192

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "--version", "version":
			fmt.Println("svggen-mcp " + version)
			return
		case "--help", "-h", "help":
			fmt.Fprintln(os.Stderr, "Usage: svggen-mcp [--version|--help]")
			fmt.Fprintln(os.Stderr, "")
			fmt.Fprintln(os.Stderr, "Start an MCP server over stdio for SVG diagram rendering.")
			return
		}
	}

	// Logging goes to stderr so stdio transport stays clean.
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	if err := run(); err != nil {
		slog.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run() error {
	s := server.NewMCPServer(
		"svggen",
		version,
		server.WithToolCapabilities(false),
	)

	s.AddTool(renderDiagramTool(), handleRenderDiagram)
	s.AddTool(listDiagramTypesTool(), handleListDiagramTypes)
	s.AddTool(validateDiagramTool(), handleValidateDiagram)
	s.AddTool(getDiagramSchemaTool(), handleGetDiagramSchema)
	s.AddTool(getCapabilitiesTool(), handleGetCapabilities)
	s.AddTool(getStartedTool(), handleGetStarted)

	slog.Info("starting svggen MCP server", "version", version)

	return server.ServeStdio(s)
}

// --- Tool definitions ---

func renderDiagramTool() mcp.Tool {
	return mcp.NewTool("render_diagram",
		mcp.WithDescription("Render a diagram or chart to SVG or PNG format. Supports 25 registered types: butterfly_chart, mekko_chart, combo_chart, bar_chart, line_chart, small_multiples_chart, pie_chart, donut_chart, area_chart, radar_chart, scatter_chart, bubble_chart, stacked_bar_chart, stacked_area_chart, grouped_bar_chart, funnel_chart, gauge_chart, treemap_chart, waterfall, org_chart, gantt, timeline, venn, matrix_2x2, fishbone."),
		mcp.WithString("type",
			mcp.Required(),
			mcp.Description("Diagram type: a canonical name (e.g., bar_chart, pie_chart, org_chart, gantt, timeline, waterfall, venn, matrix_2x2, fishbone) or an alias (bar, pie, funnel, gauge, treemap, org, matrix). Use list_diagram_types for the full list with aliases."),
		),
		mcp.WithObject("data",
			mcp.Required(),
			mcp.Description("Diagram-specific data payload. Structure varies by type. Use get_diagram_schema for the expected format."),
		),
		mcp.WithString("format",
			mcp.Description("Output format: svg (default) or png."),
			mcp.Enum("svg", "png"),
		),
		mcp.WithNumber("width",
			mcp.Description("Output width in pixels (default: 800, max: 8192; larger values return INVALID_VALUE)."),
		),
		mcp.WithNumber("height",
			mcp.Description("Output height in pixels (default: 600, max: 8192; larger values return INVALID_VALUE)."),
		),
		mcp.WithString("title",
			mcp.Description("Diagram title (optional)."),
		),
		mcp.WithObject("style",
			mcp.Description("Optional style overrides. Supports palette (name or custom colors), font settings, etc."),
		),
		mcp.WithBoolean("dry_run",
			mcp.Description("When true, run the diagram's layout and labeling pass and return ONLY structured findings (chart.tick_thinned, chart.label_clipped, chart.legend_overflow_dropped, chart.label_truncated, chart.scatter_label_skipped, etc.) without producing SVG or PNG bytes. Useful for preview-time visual feedback before committing to a full render. Output is JSON {valid:bool, findings:[...]}."),
		),
	)
}

func listDiagramTypesTool() mcp.Tool {
	return mcp.NewTool("list_diagram_types",
		mcp.WithDescription("List all available diagram types that can be rendered. Returns an array of {name, aliases?} entries — name is the canonical registered ID (e.g., \"bar_chart\"); aliases enumerates other accepted names (e.g., [\"bar\"]) that resolve to the same renderer."),
	)
}

func validateDiagramTool() mcp.Tool {
	return mcp.NewTool("validate_diagram",
		mcp.WithDescription("Validate diagram input data without rendering. Returns whether the input is valid and any validation errors."),
		mcp.WithString("type",
			mcp.Required(),
			mcp.Description("Diagram type to validate against."),
		),
		mcp.WithObject("data",
			mcp.Required(),
			mcp.Description("Diagram data to validate."),
		),
	)
}

func getDiagramSchemaTool() mcp.Tool {
	return mcp.NewTool("get_diagram_schema",
		mcp.WithDescription("Get the expected data schema and canonical example values for a specific diagram type. Returns example_values with both a minimal example (smallest valid input) and a realistic example (representative shape and content). Mirrors the example_values field returned by json2pptx-mcp.show_pattern so agents can reuse the same exemplar pattern across both tools."),
		mcp.WithString("type",
			mcp.Required(),
			mcp.Description("Diagram type to get schema for."),
		),
	)
}

func getCapabilitiesTool() mcp.Tool {
	return mcp.NewTool("get_capabilities",
		mcp.WithDescription("Returns this svggen-mcp server's schema version, the live tool list, registered chart and diagram types, per-type chart_capabilities and diagram_capabilities (limits, density behavior, label strategy, required/optional fields — sourced from the svggen package, the single source of truth shared with json2pptx-mcp's get_chart_capabilities/get_diagram_capabilities), deprecations, and feature flags. Use this once per session to detect contract drift without re-reading SKILL.md. Compare schema_version across sessions — a change means the rendering or validation contract may have shifted."),
	)
}

// --- Tool handlers ---

//nolint:gocyclo // structured error envelopes per parameter inflate branch count
func handleRenderDiagram(_ context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	diagramType, err := request.RequireString("type")
	if err != nil {
		return emitErrorResult(diagnostic{
			Code:     CodeRequired,
			Message:  "type is required",
			Path:     "type",
			Severity: "error",
			Fix:      &fix{Kind: "provide_value", Params: map[string]any{"path": "type"}},
			NextToolCall: &toolCallSugg{
				Tool:         "list_diagram_types",
				ArgsTemplate: map[string]any{},
			},
		})
	}

	// Check diagram type exists
	reg := svggen.DefaultRegistry()
	d := reg.Get(diagramType)
	if d == nil {
		return emitErrorResult(diagnostic{
			Code:     CodeUnknownDiagramType,
			Message:  fmt.Sprintf("unknown diagram type %q — use list_diagram_types to see available types", diagramType),
			Path:     "type",
			Severity: "error",
			Fix: &fix{
				Kind:   "replace_value",
				Params: map[string]any{"path": "type", "invalid_value": diagramType},
			},
			NextToolCall: &toolCallSugg{
				Tool:         "list_diagram_types",
				ArgsTemplate: map[string]any{},
			},
			Details: map[string]any{"type": diagramType},
		})
	}

	// Extract data
	args := request.GetArguments()
	dataRaw, ok := args["data"]
	if !ok {
		return emitErrorResult(diagnostic{
			Code:     CodeRequired,
			Message:  "data is required",
			Path:     "data",
			Severity: "error",
			Fix:      &fix{Kind: "provide_value", Params: map[string]any{"path": "data"}},
			NextToolCall: &toolCallSugg{
				Tool:         "get_diagram_schema",
				ArgsTemplate: map[string]any{"type": diagramType},
			},
			Details: map[string]any{"pattern": diagramType},
		})
	}
	dataMap, ok := dataRaw.(map[string]any)
	if !ok {
		return emitErrorResult(diagnostic{
			Code:     CodeInvalidType,
			Message:  "data must be a JSON object",
			Path:     "data",
			Severity: "error",
			Fix:      &fix{Kind: "replace_value", Params: map[string]any{"path": "data"}},
			NextToolCall: &toolCallSugg{
				Tool:         "get_diagram_schema",
				ArgsTemplate: map[string]any{"type": diagramType},
			},
			Details: map[string]any{"pattern": diagramType},
		})
	}

	// Build request envelope
	req := &svggen.RequestEnvelope{
		Type: diagramType,
		Data: dataMap,
	}

	// Optional title
	if title, err := request.RequireString("title"); err == nil && title != "" {
		req.Title = title
	}

	// Optional dimensions, capped at maxOutputDimension. An uncapped
	// 20000x20000 request produced a 26668px SVG, and a 12000px PNG took 11 s
	// and 5.4 MB of base64 (go-slide-creator-7w2ed).
	for _, dim := range []struct {
		name string
		dst  *int
	}{{"width", &req.Output.Width}, {"height", &req.Output.Height}} {
		v, ok := args[dim.name].(float64)
		if !ok || v <= 0 {
			continue
		}
		if v > maxOutputDimension {
			return emitErrorResult(diagnostic{
				Code:     CodeInvalidValue,
				Message:  fmt.Sprintf("%s %g exceeds the maximum output dimension %d px", dim.name, v, maxOutputDimension),
				Path:     dim.name,
				Severity: "error",
				Fix: &fix{Kind: "replace_value", Params: map[string]any{
					"path": dim.name, "invalid_value": v, "max": maxOutputDimension,
				}},
				Details: map[string]any{"pattern": diagramType},
			})
		}
		*dim.dst = int(v)
	}

	// Optional style — reject invalid payloads with a structured error.
	if styleRaw, ok := args["style"]; ok {
		styleMap, ok := styleRaw.(map[string]any)
		if !ok {
			return emitErrorResult(diagnostic{
				Code:     CodeInvalidType,
				Message:  "style must be a JSON object",
				Path:     "style",
				Severity: "error",
				Fix:      &fix{Kind: "replace_value", Params: map[string]any{"path": "style"}},
				Details:  map[string]any{"pattern": diagramType},
			})
		}
		styleJSON, err := json.Marshal(styleMap)
		if err != nil {
			return emitErrorResult(diagnostic{
				Code:     CodeInvalidValue,
				Message:  fmt.Sprintf("failed to encode style: %v", err),
				Path:     "style",
				Severity: "error",
				Fix:      &fix{Kind: "replace_value", Params: map[string]any{"path": "style"}},
				Details:  map[string]any{"pattern": diagramType, "go_error": err.Error()},
			})
		}
		var style svggen.StyleSpec
		if err := json.Unmarshal(styleJSON, &style); err != nil {
			return emitErrorResult(diagnostic{
				Code:     CodeInvalidValue,
				Message:  fmt.Sprintf("invalid style payload: %v", err),
				Path:     "style",
				Severity: "error",
				Fix:      &fix{Kind: "replace_value", Params: map[string]any{"path": "style"}},
				Details:  map[string]any{"pattern": diagramType, "go_error": err.Error()},
			})
		}
		req.Style = style
	}

	// Determine format
	format := "svg"
	if f, err := request.RequireString("format"); err == nil && f != "" {
		format = f
	}

	// Dry-run path: run layout/labeling but return only findings.
	if dryRun, _ := args["dry_run"].(bool); dryRun {
		return runDryRender(req)
	}

	// Render
	result, err := svggen.RenderMultiFormat(req, format)
	if err != nil {
		// Prefer structured validation errors when the renderer surfaces them.
		if vErrs := svggen.GetValidationErrors(err); len(vErrs) > 0 {
			return emitErrorResult(convertValidationErrors(diagramType, vErrs)...)
		}
		return emitErrorResult(diagnostic{
			Code:     CodeRenderFailed,
			Message:  fmt.Sprintf("render failed: %v", err),
			Path:     "data",
			Severity: "error",
			Fix:      &fix{Kind: "replace_value", Params: map[string]any{"path": "data"}},
			NextToolCall: &toolCallSugg{
				Tool:         "get_diagram_schema",
				ArgsTemplate: map[string]any{"type": diagramType},
			},
			Details: map[string]any{
				"pattern":  diagramType,
				"go_error": err.Error(),
			},
		})
	}

	switch format {
	case "svg":
		if result.SVG == nil {
			return emitErrorResult(diagnostic{
				Code:     CodeRenderFailed,
				Message:  "no SVG output generated",
				Path:     "format",
				Severity: "error",
				Fix:      &fix{Kind: "replace_value", Params: map[string]any{"path": "data"}},
				Details:  map[string]any{"pattern": diagramType, "format": "svg"},
			})
		}
		return mcp.NewToolResultText(string(result.SVG.Content)), nil

	case "png":
		if result.PNG == nil {
			return emitErrorResult(diagnostic{
				Code:     CodeRenderFailed,
				Message:  "no PNG output generated",
				Path:     "format",
				Severity: "error",
				Fix:      &fix{Kind: "replace_value", Params: map[string]any{"path": "data"}},
				Details:  map[string]any{"pattern": diagramType, "format": "png"},
			})
		}
		encoded := base64.StdEncoding.EncodeToString(result.PNG)
		return &mcp.CallToolResult{
			Content: []mcp.Content{
				mcp.ImageContent{
					Type:     "image",
					Data:     encoded,
					MIMEType: "image/png",
				},
			},
		}, nil

	default:
		return emitErrorResult(diagnostic{
			Code:     CodeInvalidValue,
			Message:  fmt.Sprintf("unsupported format %q", format),
			Path:     "format",
			Severity: "error",
			Fix: &fix{
				Kind: "replace_value",
				Params: map[string]any{
					"path":          "format",
					"invalid_value": format,
					"allowed":       []string{"svg", "png"},
				},
			},
			Details: map[string]any{"pattern": diagramType},
		})
	}
}

// diagramTypeEntry is the per-type record returned by list_diagram_types.
// Name is the canonical registered ID; Aliases enumerates other names the
// registry will also accept (e.g., "bar" for "bar_chart"). Agents should
// prefer Name in new code; Aliases is provided so existing JSON payloads
// using the short form continue to be recognized as valid.
type diagramTypeEntry struct {
	Name    string   `json:"name"`
	Aliases []string `json:"aliases,omitempty"`
}

// runDryRender executes svggen's layout/labeling pass and returns the
// findings as JSON {valid, findings, error?}. It is the dry_run handler for
// render_diagram, factored out so handleRenderDiagram stays within gocognit
// limits.
func runDryRender(req *svggen.RequestEnvelope) (*mcp.CallToolResult, error) {
	findings, dryErr := svggen.DryRender(req)
	type dryRunResult struct {
		Valid    bool             `json:"valid"`
		Findings []svggen.Finding `json:"findings"`
		Error    string           `json:"error,omitempty"`
	}
	res := dryRunResult{
		Valid:    dryErr == nil,
		Findings: findings,
	}
	if dryErr != nil {
		res.Error = dryErr.Error()
	}
	out, mErr := json.MarshalIndent(res, "", "  ")
	if mErr != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal dry_run result: %v", mErr)), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}

func handleListDiagramTypes(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	types := svggen.Types()
	sort.Strings(types)

	entries := make([]diagramTypeEntry, 0, len(types))
	for _, t := range types {
		entry := diagramTypeEntry{Name: t}
		if aliases := svggen.Aliases(t); len(aliases) > 0 {
			entry.Aliases = aliases
		}
		entries = append(entries, entry)
	}

	output, err := json.MarshalIndent(entries, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal types: %v", err)), nil
	}

	return mcp.NewToolResultText(string(output)), nil
}

func handleValidateDiagram(_ context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	diagramType, err := request.RequireString("type")
	if err != nil {
		return mcp.NewToolResultError("type is required"), nil
	}

	reg := svggen.DefaultRegistry()
	d := reg.Get(diagramType)
	if d == nil {
		return mcp.NewToolResultError(fmt.Sprintf("unknown diagram type %q", diagramType)), nil
	}

	args := request.GetArguments()
	dataRaw, ok := args["data"]
	if !ok {
		return mcp.NewToolResultError("data is required"), nil
	}
	dataMap, ok := dataRaw.(map[string]any)
	if !ok {
		return mcp.NewToolResultError("data must be a JSON object"), nil
	}

	req := &svggen.RequestEnvelope{
		Type: diagramType,
		Data: dataMap,
	}

	// validationResult envelope matches SKILL.md: {valid, errors?: [...]}.
	// The field is named "errors" (not "diagnostics") to align with
	// validate_pattern's envelope and avoid collision with the render-time
	// "diagnostics" channel inside json2pptx.
	type validationResult struct {
		Valid  bool         `json:"valid"`
		Errors []diagnostic `json:"errors,omitempty"`
	}

	// Validate envelope
	if err := req.Validate(); err != nil {
		errs := svggen.GetValidationErrors(err)
		var diags []diagnostic
		if len(errs) > 0 {
			diags = convertValidationErrors(diagramType, errs)
		} else {
			// Non-structured error from envelope validation — wrap it.
			diags = []diagnostic{{
				Code:     CodeParseFailed,
				Message:  err.Error(),
				Path:     "data",
				Severity: "error",
				Details:  map[string]any{"pattern": diagramType},
			}}
		}
		output, _ := json.MarshalIndent(validationResult{
			Valid:  false,
			Errors: diags,
		}, "", "  ")
		return mcp.NewToolResultText(string(output)), nil
	}

	// Validate against diagram-specific rules
	if err := d.Validate(req); err != nil {
		errs := svggen.GetValidationErrors(err)
		var diags []diagnostic
		if len(errs) > 0 {
			diags = convertValidationErrors(diagramType, errs)
		} else {
			// Non-structured error — wrap it.
			diags = []diagnostic{{
				Code:     CodeInvalidValue,
				Message:  err.Error(),
				Path:     "data",
				Severity: "error",
				Details:  map[string]any{"pattern": diagramType},
			}}
		}
		output, _ := json.MarshalIndent(validationResult{
			Valid:  false,
			Errors: diags,
		}, "", "  ")
		return mcp.NewToolResultText(string(output)), nil
	}

	output, _ := json.MarshalIndent(validationResult{Valid: true}, "", "  ")
	return mcp.NewToolResultText(string(output)), nil
}

func handleGetDiagramSchema(_ context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	diagramType, err := request.RequireString("type")
	if err != nil {
		return mcp.NewToolResultError("type is required"), nil
	}

	reg := svggen.DefaultRegistry()
	d := reg.Get(diagramType)
	if d == nil {
		return mcp.NewToolResultError(fmt.Sprintf("unknown diagram type %q — use list_diagram_types to see available types", diagramType)), nil
	}

	// Resolve aliases (bar, pie, org, matrix, ...) to the canonical registered
	// name so the example lookup and the reported type match what renders.
	diagramType = d.Type()

	// Build a minimal example by looking up known schemas.
	schema := getSchemaForType(diagramType)

	// exampleValues mirrors the show_pattern.example_values field returned by
	// json2pptx-mcp so agents can use the same key across both tools. It carries
	// two flavours: a minimal example (smallest valid input the diagram accepts)
	// and a realistic example (representative shape and content).
	type exampleValuesEnvelope struct {
		Minimal   any `json:"minimal,omitempty"`
		Realistic any `json:"realistic,omitempty"`
	}

	type schemaResult struct {
		Type          string                 `json:"type"`
		Description   string                 `json:"description"`
		Example       any                    `json:"example,omitempty"`        // deprecated: use example_values.realistic; retained for back-compat
		ExampleValues *exampleValuesEnvelope `json:"example_values,omitempty"` // canonical examples matching show_pattern.example_values
		DataSchema    any                    `json:"data_schema,omitempty"`
	}

	result := schemaResult{
		Type:        diagramType,
		Description: schema.description,
		Example:     schema.realistic,
	}

	if schema.minimal != nil || schema.realistic != nil {
		result.ExampleValues = &exampleValuesEnvelope{
			Minimal:   schema.minimal,
			Realistic: schema.realistic,
		}
	}

	// Include the machine-readable data schema when the diagram provides one.
	if ds, ok := d.(svggen.DiagramWithSchema); ok {
		result.DataSchema = ds.DataSchema()
	}

	output, _ := json.MarshalIndent(result, "", "  ")
	return mcp.NewToolResultText(string(output)), nil
}

// diagramSchema holds description and example data for a diagram type. Both a
// minimal and a realistic example are surfaced so agents can either bootstrap
// with the smallest valid payload or copy a representative shape.
type diagramSchema struct {
	description string
	minimal     any
	realistic   any
}

// --- Structured diagnostic types (unified contract with internal/diagnostics) ---
//
// The diagnostic struct mirrors internal/diagnostics.Diagnostic so that agents
// see an identical JSON envelope from svggen and json2pptx surfaces:
//
//   { "code", "message", "path", "severity", "fix", "next_tool_call", "details" }
//
// Because svggen is a separate Go module that cannot import internal/, the
// struct is duplicated here at the MCP boundary.

// errorResult is the unified envelope returned by handlers when one or more
// structured diagnostics must be surfaced via mcp.NewToolResultError. It is
// the same shape as the validation result returned by handleValidateDiagram
// so agents can parse error payloads uniformly across all svggen-mcp tools.
type errorResult struct {
	Valid       bool         `json:"valid"`
	Diagnostics []diagnostic `json:"diagnostics"`
}

// emitErrorResult marshals one or more diagnostics into the unified envelope
// and returns it as an MCP tool error. The single-string payload format is
// the JSON envelope itself — never a doubly-encoded JSON-in-a-string.
func emitErrorResult(diags ...diagnostic) (*mcp.CallToolResult, error) {
	output, _ := json.MarshalIndent(errorResult{Valid: false, Diagnostics: diags}, "", "  ")
	return mcp.NewToolResultError(string(output)), nil
}

// diagnostic is a single machine-readable issue matching the
// internal/diagnostics.Diagnostic JSON shape.
type diagnostic struct {
	Code         string         `json:"code"`                     // SCREAMING_SNAKE_CASE code, e.g. "REQUIRED"
	Message      string         `json:"message"`                  // human-readable description
	Path         string         `json:"path,omitempty"`           // JSON path, e.g. "data.series[0].values"
	Severity     string         `json:"severity"`                 // "error", "warning", "info"
	Fix          *fix           `json:"fix,omitempty"`            // optional structured remediation
	NextToolCall *toolCallSugg  `json:"next_tool_call,omitempty"` // machine-readable next MCP tool call
	Details      map[string]any `json:"details,omitempty"`        // additional context (pattern, value, etc.)
}

// Canonical SCREAMING_SNAKE_CASE diagnostic codes emitted by svggen-mcp.
//
// These match the casing convention used by json2pptx-mcp (internal/diagnostics
// codes such as MISSING_PARAMETER, INVALID_JSON, TEMPLATE_NOT_FOUND) so agents
// dispatching on diagnostic.code can use a single equality check across both
// MCP servers. Prior to json2pptx schema 4.23.0 (the deck-engine schema_version;
// svggen-mcp reports its own schema_version, svggen.Version), svggen-mcp
// emitted lowercase_snake codes
// (required, invalid_type, …); the legacy → canonical mapping is surfaced via
// get_capabilities.deprecations for the deprecation window.
const (
	CodeRequired           = "REQUIRED"
	CodeInvalidType        = "INVALID_TYPE"
	CodeInvalidFormat      = "INVALID_FORMAT"
	CodeInvalidValue       = "INVALID_VALUE"
	CodeUnknownField       = "UNKNOWN_FIELD"
	CodeParseFailed        = "PARSE_FAILED"
	CodeConstraint         = "CONSTRAINT"
	CodeUnknownDiagram     = "UNKNOWN_DIAGRAM"
	CodeUnknownDiagramType = "UNKNOWN_DIAGRAM_TYPE"
	CodeRenderFailed       = "RENDER_FAILED"
)

// legacyCodeAliases maps the pre-json2pptx-4.23.0 lowercase_snake codes svggen-mcp used
// to emit to the canonical SCREAMING_SNAKE codes the server emits today. It is
// surfaced through get_capabilities.deprecations so agents that branched on the
// old casing know exactly which new code to dispatch on. Order is alphabetical
// by legacy code for stable output.
var legacyCodeAliases = []struct {
	Legacy    string
	Canonical string
}{
	{"constraint", CodeConstraint},
	{"invalid_format", CodeInvalidFormat},
	{"invalid_type", CodeInvalidType},
	{"invalid_value", CodeInvalidValue},
	{"parse_failed", CodeParseFailed},
	{"render_failed", CodeRenderFailed},
	{"required", CodeRequired},
	{"unknown_diagram", CodeUnknownDiagram},
	{"unknown_diagram_type", CodeUnknownDiagramType},
	{"unknown_field", CodeUnknownField},
}

// fix matches internal/diagnostics.Fix / patterns.FixSuggestion JSON shape.
type fix struct {
	Kind   string         `json:"kind"` // e.g. "provide_value", "align_series"
	Params map[string]any `json:"params,omitempty"`
}

// toolCallSugg matches patterns.ToolCallSuggestion JSON shape.
type toolCallSugg struct {
	Tool         string         `json:"tool"`
	ArgsTemplate map[string]any `json:"args_template"`
}

// codeMap normalizes svggen core SCREAMING_SNAKE codes to the canonical
// svggen-mcp diagnostic code (also SCREAMING_SNAKE). The mapping is identity
// today — the table exists so future renames inside svggen core can be
// absorbed at the MCP boundary without changing the agent-visible code.
var codeMap = map[string]string{
	core.ErrCodeRequired:       CodeRequired,
	core.ErrCodeInvalidType:    CodeInvalidType,
	core.ErrCodeInvalidFormat:  CodeInvalidFormat,
	core.ErrCodeInvalidValue:   CodeInvalidValue,
	core.ErrCodeUnknownField:   CodeUnknownField,
	core.ErrCodeParseFailed:    CodeParseFailed,
	core.ErrCodeConstraint:     CodeConstraint,
	core.ErrCodeUnknownDiagram: CodeUnknownDiagram,
}

// convertValidationError maps a svggen core.ValidationError to a diagnostic
// at the MCP boundary, producing the same JSON shape as
// internal/diagnostics.Diagnostic. The svggen internal type is unchanged.
func convertValidationError(diagramType string, ve core.ValidationError) diagnostic {
	code := ve.Code
	if mapped, ok := codeMap[ve.Code]; ok {
		code = mapped
	}

	path := ve.Field
	if path == "" {
		path = "data"
	}

	d := diagnostic{
		Code:     code,
		Message:  ve.Message,
		Path:     path,
		Severity: "error", // all svggen validation failures are errors
		Fix:      inferFix(ve),
		Details:  map[string]any{"pattern": diagramType},
	}

	// Attach next_tool_call so agents can recover without prose-parsing.
	// Shape errors (missing field, wrong type/format) point at
	// get_diagram_schema for schema discovery; constraint errors point at
	// validate_diagram so the agent can re-check after applying the fix.
	switch ve.Code {
	case core.ErrCodeRequired, core.ErrCodeInvalidType, core.ErrCodeInvalidFormat:
		d.NextToolCall = &toolCallSugg{
			Tool: "get_diagram_schema",
			ArgsTemplate: map[string]any{
				"type": diagramType,
			},
		}
	case core.ErrCodeConstraint:
		d.NextToolCall = &toolCallSugg{
			Tool: "validate_diagram",
			ArgsTemplate: map[string]any{
				"type": diagramType,
				"data": "<provide corrected data>",
			},
		}
	}

	// Carry the invalid value in details when available.
	if ve.Value != nil {
		d.Details["value"] = ve.Value
	}

	return d
}

// inferFix derives a structured fix suggestion from the svggen validation error
// code and field context. Returns nil when no actionable fix can be inferred.
//
// Fix kinds are constrained to the chart-finding enum documented in
// skills/generate-deck/SKILL.md for validate_diagram:
//
//	align_series, truncate_or_split, replace_value, explicit_scale, reduce_items
//
// Capacity-class constraint errors (too many items/series/slices/etc.) map to
// truncate_or_split. Log/log-scale constraint errors map to explicit_scale.
// Required-field and unknown-field errors that have no natural mapping into
// the chart enum either fall back to replace_value (when supplying a value at
// the path is the obvious remediation) or return nil.
func inferFix(ve core.ValidationError) *fix {
	switch ve.Code {
	case core.ErrCodeRequired:
		// A missing required field can be remediated by supplying a value at
		// the path — closest match in the chart-finding enum is replace_value.
		return &fix{
			Kind:   "replace_value",
			Params: map[string]any{"path": ve.Field},
		}
	case core.ErrCodeInvalidType, core.ErrCodeInvalidFormat, core.ErrCodeInvalidValue:
		params := map[string]any{"path": ve.Field}
		if ve.Value != nil {
			params["invalid_value"] = ve.Value
		}
		return &fix{Kind: "replace_value", Params: params}
	case core.ErrCodeConstraint:
		msg := strings.ToLower(ve.Message)
		field := strings.ToLower(ve.Field)

		// Log/log-scale constraint violations (e.g., negative value on log
		// scale, monotonic-scale violations) map to explicit_scale.
		if strings.Contains(field, "scale") || strings.Contains(msg, "log scale") ||
			strings.Contains(msg, "log-scale") || strings.Contains(msg, "logarithmic") {
			return &fix{
				Kind:   "explicit_scale",
				Params: map[string]any{"path": ve.Field},
			}
		}

		// Capacity-class constraints: too many items/series/categories/etc.
		// We treat both "field is a count-bearing collection" (items, stages,
		// slices, layers, categories, points) and "message indicates a max
		// was exceeded" as capacity hits — agents should truncate or split.
		isCountField := strings.Contains(field, "items") || strings.Contains(field, "stages") ||
			strings.Contains(field, "slices") || strings.Contains(field, "layers") ||
			strings.Contains(field, "categories") || strings.Contains(field, "points")
		isCapacityMsg := strings.Contains(msg, "exceed") || strings.Contains(msg, "too many") ||
			strings.Contains(msg, "maximum") || strings.Contains(msg, "max ")
		if isCountField || isCapacityMsg {
			return &fix{
				Kind:   "truncate_or_split",
				Params: map[string]any{"path": ve.Field},
			}
		}

		// Series/values length-mismatch constraints map to alignment.
		if strings.Contains(field, "series") || strings.Contains(field, "values") {
			return &fix{
				Kind:   "align_series",
				Params: map[string]any{"path": ve.Field},
			}
		}

		return nil
	case core.ErrCodeUnknownField:
		// Removing an unknown key has no analogue in the chart-finding enum,
		// so emit no fix kind. The diagnostic message still identifies the
		// stray key for the agent.
		return nil
	default:
		return nil
	}
}

// convertValidationErrors converts a slice of core.ValidationError into diagnostics.
func convertValidationErrors(diagramType string, errs []core.ValidationError) []diagnostic {
	diagnostics := make([]diagnostic, len(errs))
	for i, ve := range errs {
		diagnostics[i] = convertValidationError(diagramType, ve)
	}
	return diagnostics
}

// --- get_capabilities ---

// capabilitiesToolEntry describes a single MCP tool surfaced in the capabilities response.
type capabilitiesToolEntry struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// capabilitiesDeprecation describes a deprecated input field, tool, or behavior.
// The list is empty today; populate it when adding new deprecations so agents
// can detect them programmatically.
type capabilitiesDeprecation struct {
	Path        string `json:"path"`
	Replacement string `json:"replacement"`
	RemovedIn   string `json:"removed_in,omitempty"`
}

// capabilitiesFeatures advertises optional server features so agents can branch
// on capability rather than version-sniffing.
type capabilitiesFeatures struct {
	DryRender        bool `json:"dry_render"`
	StructuredErrors bool `json:"structured_errors"`
}

// capabilitiesResponse is the JSON shape returned by handleGetCapabilities.
// The schema mirrors json2pptx-mcp's get_capabilities at the field level
// (schema_version, tool_list, registry, vocabularies, deprecations, features)
// so agents can parse both responses uniformly.
//
// chart_types / diagram_types are retained for backwards compatibility; new
// code should read registry.charts and registry.diagrams which carry the
// same content under the standardized field names.
type capabilitiesResponse struct {
	SchemaVersion string                  `json:"schema_version"`
	ToolList      []capabilitiesToolEntry `json:"tool_list"`
	ChartTypes    []string                `json:"chart_types"`
	DiagramTypes  []string                `json:"diagram_types"`
	// ChartCapabilities and DiagramCapabilities expose per-type limits
	// (max_series, max_points, max_categories, max_nodes, max_depth),
	// overflow/density behavior, label strategy, required/optional fields, and
	// authoring surface. Values come from svggen.ChartCapabilities() and
	// svggen.DiagramCapabilitiesReady() — the same single source of truth that
	// backs json2pptx-mcp's get_chart_capabilities / get_diagram_capabilities,
	// so agents can fetch capability metadata directly from the renderer
	// without a json2pptx round-trip.
	ChartCapabilities   []svggen.ChartCapability   `json:"chart_capabilities"`
	DiagramCapabilities []svggen.DiagramCapability `json:"diagram_capabilities"`
	// Registry mirrors json2pptx-mcp's registry block. patterns is intentionally
	// empty because svggen-mcp owns chart/diagram rendering, not pattern
	// composition — keeping the key present means agents can read the same
	// shape from both servers.
	Registry capabilitiesRegistry `json:"registry"`
	// Vocabularies mirrors json2pptx-mcp's vocabularies block. fix_kinds
	// enumerates the chart-finding remediation enum that validate_diagram and
	// render_diagram emit; finding_codes enumerates the chart.* and diagram.*
	// findings the renderer can surface.
	Vocabularies capabilitiesVocabularies  `json:"vocabularies"`
	Deprecations []capabilitiesDeprecation `json:"deprecations"`
	Features     capabilitiesFeatures      `json:"features"`
}

// capabilitiesRegistry mirrors json2pptx-mcp's registry block so agents can
// read one shape across both MCP servers. svggen-mcp leaves patterns empty.
type capabilitiesRegistry struct {
	Charts   []string `json:"charts"`
	Diagrams []string `json:"diagrams"`
	Patterns []string `json:"patterns"`
}

// capabilitiesVocabularies advertises the vocabularies that drive svggen-mcp
// diagnostics: the fix_kinds returned on validation errors and the chart.*
// finding_codes surfaced during render. Mirrors json2pptx-mcp's vocabularies
// shape at the field level (subset — json2pptx adds content_types, etc.).
type capabilitiesVocabularies struct {
	FixKinds     []string `json:"fix_kinds"`
	FindingCodes []string `json:"finding_codes"`
}

// buildSvggenRegistry classifies the live svggen registry into the
// standardized {charts, diagrams, patterns} shape. Patterns is empty.
func buildSvggenRegistry() capabilitiesRegistry {
	charts, diagrams := classifyRegisteredTypes()
	return capabilitiesRegistry{
		Charts:   charts,
		Diagrams: diagrams,
		Patterns: []string{},
	}
}

// buildSvggenDeprecations enumerates retired surfaces that agents may still
// have wired up. Each entry uses path = "diagnostic.code:<legacy>" so the
// existing {path, replacement, removed_in} shape carries the legacy →
// canonical code mapping during the deprecation window. The casing migration
// landed in json2pptx schema 4.23.0; the legacy lowercase codes are still accepted by
// downstream consumers as aliases but will be removed once the deprecation
// window closes.
func buildSvggenDeprecations() []capabilitiesDeprecation {
	out := make([]capabilitiesDeprecation, 0, len(legacyCodeAliases))
	for _, a := range legacyCodeAliases {
		out = append(out, capabilitiesDeprecation{
			Path:        "diagnostic.code:" + a.Legacy,
			Replacement: a.Canonical,
		})
	}
	return out
}

// buildSvggenVocabularies returns the chart-finding fix kinds and finding
// codes exposed by svggen. Both slices are sorted for stable output.
func buildSvggenVocabularies() capabilitiesVocabularies {
	fixKinds := []string{
		svggen.FixKindAlignSeries,
		svggen.FixKindExplicitScale,
		svggen.FixKindIncreaseCanvas,
		svggen.FixKindReduceItems,
		svggen.FixKindReplaceValue,
		svggen.FixKindTruncateOrSplit,
	}
	sort.Strings(fixKinds)
	findingCodes := []string{
		svggen.FindingAllZeroSeries,
		svggen.FindingWideRangeLinear,
		svggen.FindingCapacityExceeded,
		svggen.FindingCurrencyPrefixDefaulted,
		svggen.FindingDiagramItemsDropped,
		svggen.FindingDiagramTextOverlap,
		svggen.FindingDiagramRegionOverflow,
		svggen.FindingQuadrantPositionDefaulted,
		svggen.FindingInvalidNumeric,
		svggen.FindingInvalidTimeFormat,
		svggen.FindingLabelClipped,
		svggen.FindingLabelEllipsized,
		svggen.FindingLabelTruncated,
		svggen.FindingLegendOverflowDropped,
		svggen.FindingNegativeOnLog,
		svggen.FindingNegativePieSlice,
		svggen.FindingOrgChartDepthPruned,
		svggen.FindingOverflowSuppressed,
		svggen.FindingPercentScaleAmbiguous,
		svggen.FindingPlotAreaCollapsed,
		svggen.FindingFlatRange,
		svggen.FindingPointOutOfRange,
		svggen.FindingScatterLabelSkipped,
		svggen.FindingTickThinned,
		svggen.FindingWaterfallTotalMismatch,
		svggen.FindingZeroSumPie,
		svggen.FindingOrgChartNodesInvalid,
		svggen.FindingGlyphMissing,
		svggen.FindingFunnelStageIncrease,
	}
	sort.Strings(findingCodes)
	return capabilitiesVocabularies{
		FixKinds:     fixKinds,
		FindingCodes: findingCodes,
	}
}

// toolCatalog enumerates every tool registered in run() with a one-line
// description. Keep this in sync with the s.AddTool calls — the
// TestGetCapabilities_ToolListMatchesRegisteredTools test enforces parity.
func toolCatalog() []capabilitiesToolEntry {
	entries := []capabilitiesToolEntry{
		{
			Name:        "render_diagram",
			Description: "Render a diagram or chart to SVG or PNG. Supports dry_run for layout-only findings.",
		},
		{
			Name:        "list_diagram_types",
			Description: "List all available diagram/chart types with their aliases.",
		},
		{
			Name:        "validate_diagram",
			Description: "Validate a diagram payload without rendering. Returns structured {valid, errors} envelope.",
		},
		{
			Name:        "get_diagram_schema",
			Description: "Get the expected data schema and canonical example_values (minimal + realistic) for a specific diagram type. Mirrors show_pattern.example_values from json2pptx-mcp.",
		},
		{
			Name:        "get_capabilities",
			Description: "Returns schema version, tool list, chart/diagram types, deprecations, and feature flags.",
		},
		{
			Name:        "get_started",
			Description: "Returns the recommended ordered MCP-call sequence for a stated task (render, preflight-render, embed-in-deck).",
		},
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name < entries[j].Name })
	return entries
}

// classifyRegisteredTypes splits the canonical registered types into chart-
// style and diagram-style buckets. Canonical names ending in "_chart" (or the
// historical "waterfall" chart) are charts; everything else is a diagram.
// Both slices are sorted for stable output.
func classifyRegisteredTypes() (chartTypes, diagramTypes []string) {
	all := svggen.Types()
	for _, t := range all {
		if isChartType(t) {
			chartTypes = append(chartTypes, t)
		} else {
			diagramTypes = append(diagramTypes, t)
		}
	}
	sort.Strings(chartTypes)
	sort.Strings(diagramTypes)
	return chartTypes, diagramTypes
}

// isChartType reports whether a canonical svggen registry name is a chart
// (vs. a diagram). The classification mirrors svggen/init.go: anything
// suffixed "_chart" plus the historical "waterfall" series chart.
func isChartType(canonicalName string) bool {
	if strings.HasSuffix(canonicalName, "_chart") {
		return true
	}
	return canonicalName == "waterfall"
}

func handleGetCapabilities(_ context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	chartTypes, diagramTypes := classifyRegisteredTypes()

	resp := capabilitiesResponse{
		SchemaVersion:       svggen.Version,
		ToolList:            toolCatalog(),
		ChartTypes:          chartTypes,
		DiagramTypes:        diagramTypes,
		ChartCapabilities:   svggen.ChartCapabilities(),
		DiagramCapabilities: svggen.DiagramCapabilitiesReady(),
		Registry:            buildSvggenRegistry(),
		Vocabularies:        buildSvggenVocabularies(),
		Deprecations:        buildSvggenDeprecations(),
		Features: capabilitiesFeatures{
			// render_diagram supports dry_run.
			DryRender: true,
			// validate_diagram and render_diagram emit unified {code, message,
			// path, severity, fix, next_tool_call, details} diagnostics.
			StructuredErrors: true,
		},
	}

	out, err := json.MarshalIndent(resp, "", "  ")
	if err != nil {
		return mcp.NewToolResultError(fmt.Sprintf("failed to marshal capabilities: %v", err)), nil
	}
	return mcp.NewToolResultText(string(out)), nil
}
