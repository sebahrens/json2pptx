// mcp_examine_template.go implements the examine_template MCP tool — the
// inline counterpart to the `json2pptx examine-template` CLI subcommand. Where
// the CLI materialises a directory of artifacts (report.json, per-layout XML /
// SVG / PNG, conformance.json, …), the MCP tool returns the full
// examine.Report as StructuredContent: the same report.json shape (nested
// FindingEnvelope under "findings", slide dims, theme, canonical_coverage,
// derivable_layouts, and layouts[] with font-aware max_chars, bounds in inches,
// z-order, and derived content zones), with no on-disk side effects.
//
// MCP mode is deliberately side-effect-free: it never writes a directory and
// accepts no out param for asset materialisation. Agents that need the rendered
// artifacts shell out to the CLI; agents that only need the capability facts
// read them straight off this response.
//
// The tool accepts a template in one of two mutually-exclusive forms:
//
//   - template_name — a registered/embedded template resolved through the shared
//     lookup path (flag → env → user home → ./templates → embedded). This is the
//     default and unchanged historical behaviour.
//   - template_path — a guarded local .pptx path. It lets an MCP-only agent
//     inspect a not-yet-registered template file. The path is validated against
//     the allowed root (base_dir, falling back to the server CWD): it must,
//     after ~/$ENV expansion and symlink resolution, be a regular .pptx file
//     contained within base_dir. Anything escaping that root (a ".." traversal
//     or a symlink/absolute path pointing outside) is rejected with a clear
//     INVALID_PATH forbidden-path diagnostic instead of being inspected.
package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/examine"
	"github.com/sebahrens/json2pptx/internal/template"
)

func mcpExamineTemplateTool() mcp.Tool {
	return mcp.NewTool("examine_template",
		mcp.WithDescription(`Examine a PPTX template and return its capability report inline (writes no files). Use it before authoring on a user-provided template.

Report: template, sha256, aspect_ratio, slide size, theme (fonts, colors), masters[], canonical_coverage (title-slide / section-divider / one-content / qa-closing), derivable_layouts[] (use addressable_as as layout_id only when non-null), layouts[] (canonical type/family, kinds[] a slide takes there, content_zone, placeholders[] with role, font_pt, max_chars, bounds, content_example), unreached_layouts[] (no kind lands there) with draft_layout_map (confirm, paste into meta.layout_map), grid, and findings (TPL.LAYOUT.MISSING_ROLE when a canonical family is absent).

Supply EXACTLY ONE of template_name (a registered template) or template_path (a local .pptx inside base_dir or the server CWD; an escape returns INVALID_PATH).`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaExamineTemplate)),
		mcp.WithString("template_name",
			mcp.Description("Registered template name (list_templates lists them). This OR template_path."),
		),
		mcp.WithString("template_path",
			mcp.Description("Local .pptx to inspect, resolved against base_dir (else the server CWD); must stay inside it. This OR template_name."),
		),
		mcp.WithString("base_dir",
			mcp.Description("Absolute directory template_path resolves against and must stay inside. Default: the server CWD."),
		),
		mcp.WithString("fields",
			mcp.Description("summary (default, under 8 KB: families, kind routing, unreached layouts, draft_layout_map), full (layouts[]; page with page_size) or index (layout_index rows: id, name, tags, placeholders id:type:idx; layouts then empty)."),
			mcp.Enum(examineFieldsSummary, "full", listFieldsIndex),
		),
		mcp.WithArray("layouts",
			mcp.Description("Only these layout ids or names."),
			mcp.WithStringItems(),
		),
		mcp.WithArray("tags",
			mcp.Description("Only layouts with any of these tags."),
			mcp.WithStringItems(),
		),
		mcp.WithString("name_contains",
			mcp.Description("Only layouts whose name contains this."),
		),
		mcp.WithString("cursor",
			mcp.Description("layout_page.next_cursor of the previous page."),
		),
		mcp.WithNumber("page_size",
			mcp.Description("Layouts per page (1-200); omit for all."),
		),
		mcp.WithArray("layout_descriptions",
			mcp.Description("Describe layouts template_hints asked about: [{layout_id, description <=60 chars: ground, imagery, use}]."),
			mcp.Items(map[string]any{"type": "object", "properties": map[string]any{"layout_id": map[string]any{"type": "string"}, "description": map[string]any{"type": "string"}}}),
		),
		mcp.WithBoolean("strict",
			mcp.Description("true: metadata warnings fail validation too."),
			mcp.DefaultBool(false),
		),
	)
}

func (mc *mcpConfig) handleExamineTemplate(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	strict := false
	if v, err := request.RequireBool("strict"); err == nil {
		strict = v
	}

	args := request.GetArguments()
	templateName, _ := args["template_name"].(string)
	rawTemplatePath, _ := args["template_path"].(string)

	templatePath, cleanup, errResult := mc.resolveExamineTemplateSource(request, templateName, rawTemplatePath)
	if errResult != nil {
		return errResult, nil
	}
	defer cleanup()

	var described *layoutDescriptionResult
	if inputs := parseLayoutDescriptions(args["layout_descriptions"]); len(inputs) > 0 {
		var derr error
		if described, derr = storeLayoutDescriptions(templatePath, mc.outputDir, inputs); derr != nil {
			return api.MCPSimpleError(diagnostics.CodeTemplateError, fmt.Sprintf("layout_descriptions: %v", derr)), nil
		}
	}

	reader, err := template.OpenTemplate(templatePath)
	if err != nil {
		return api.MCPSimpleError(diagnostics.CodeTemplateError, fmt.Sprintf("failed to open template: %v", err)), nil
	}
	defer func() { _ = reader.Close() }()

	report, err := examine.Examine(reader, examine.Options{TemplatePath: templatePath, Strict: strict})
	if err != nil {
		return api.MCPSimpleError(diagnostics.CodeTemplateError, fmt.Sprintf("examine-template: %v", err)), nil
	}

	selector := parseLayoutSelector(request)
	index, summary := false, true
	if f, ok := args["fields"].(string); ok && f != "" {
		switch strings.ToLower(strings.TrimSpace(f)) {
		case examineFieldsSummary:
		case "full":
			summary = false
		case listFieldsIndex:
			index, summary = true, false
		default:
			return argInvalidValue("examine_template", "INVALID_PARAMETER", "fields", fmt.Sprintf("invalid fields %q: must be summary, full or index", f), "string", examineFieldsSummary, nil), nil
		}
	}
	offset, pageSize, pErrField, pErrMsg := paginationParams(request)
	if pErrMsg != "" {
		return argInvalidValue("examine_template", "INVALID_PARAMETER", pErrField, pErrMsg, "", nil, nil), nil
	}
	_, hasPageSize := args["page_size"]
	_, hasCursor := args["cursor"]
	paged := hasPageSize || hasCursor

	var payload any = report
	if described != nil {
		payload = struct {
			*examine.Report
			LayoutDescriptions *layoutDescriptionResult `json:"layout_descriptions"`
		}{report, described}
	}
	if summary && !selector.active() && !paged {
		s := buildExamineSummary(report)
		s.LayoutDescriptions = described
		return mcpOK(ctx, s)
	}
	if index || selector.active() || paged {
		resp := projectExamineLayouts(report, selector, index, paged, offset, pageSize)
		resp.LayoutDescriptions = described
		payload = resp
	}

	return mcpOK(ctx, payload)
}

// resolveExamineTemplateSource resolves the template source from exactly one of
// template_name (registered/embedded lookup) or template_path (guarded local
// path). It returns the resolved path plus a cleanup function (a no-op except
// for embedded templates extracted to a temp file), or a structured error
// result the caller must return unchanged. The cleanup function is always
// non-nil and safe to defer even on the error path.
func (mc *mcpConfig) resolveExamineTemplateSource(request mcp.CallToolRequest, templateName, rawTemplatePath string) (string, func(), *mcp.CallToolResult) {
	path, cleanup, d := mc.resolveTemplateSource(request, "examine_template", "template_name", "template_path", templateName, rawTemplatePath)
	if d != nil {
		return "", func() {}, api.MCPDiagnosticsError([]diagnostics.Diagnostic{*d})
	}
	return path, cleanup, nil
}

// examineLayoutResponse is the examine report with its layouts narrowed:
// layouts[] filtered (fields full) or emptied in favour of layout_index
// (fields index), plus layout_page with the matched total and next cursor.
type examineLayoutResponse struct {
	examine.Report
	LayoutIndex []layoutIndexEntry `json:"layout_index,omitempty"`
	LayoutPage  *layoutPage        `json:"layout_page,omitempty"`
	// LayoutDescriptions is the outcome of layout_descriptions, when sent.
	LayoutDescriptions *layoutDescriptionResult `json:"layout_descriptions,omitempty"`
}

// projectExamineLayouts applies the layout selector, fields projection and
// paging to a report (go-slide-creator-iefpx).
func projectExamineLayouts(report *examine.Report, sel layoutSelector, index, paged bool, offset, pageSize int) examineLayoutResponse {
	picked := make([]examine.LayoutReport, 0, len(report.Layouts))
	for i := range report.Layouts {
		l := &report.Layouts[i]
		if sel.match(l.ID, l.Name, l.Tags, layoutAlts(l)...) {
			picked = append(picked, *l)
		}
	}
	page := &layoutPage{Total: len(picked)}
	if paged {
		start, end, next := paginationSlice(len(picked), offset, pageSize)
		picked = picked[start:end]
		page.NextCursor = next
	}
	out := examineLayoutResponse{Report: *report, LayoutPage: page}
	if index {
		out.LayoutIndex = make([]layoutIndexEntry, 0, len(picked))
		for i := range picked {
			out.LayoutIndex = append(out.LayoutIndex, indexFromReport(&picked[i]))
		}
		out.Layouts = []examine.LayoutReport{}
		out.Profile = nil
	} else {
		out.Layouts = picked
	}
	return out
}
