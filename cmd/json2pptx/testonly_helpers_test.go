package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"sort"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Helpers used only by tests; kept out of production code so that
// deadcode reports nothing for this package (go-slide-creator-zqlyw).

func handleValidatePattern(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return (&mcpConfig{}).handleValidatePattern(ctx, request)
}

// handleListSlideKinds serves list_slide_kinds without a server config: the
// CLI's `semantic kinds` reads the same catalogue through it.
func handleListSlideKinds(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return (&mcpConfig{cache: newBudgetTemplateCache()}).handleListSlideKinds(ctx, request)
}

// runJSONDryRun validates JSON input against the template without generating
// a PPTX file. It checks layout_id references, placeholder_id references,
// and content types. A non-empty designModeOverride replaces input.DesignMode
// after parsing so the CLI flag wins over the JSON field. When strictUnknownKeys
// is true, unknown JSON keys are reported as errors (matching MCP
// strict_unknown_keys=true semantics) instead of warnings.
func runJSONDryRun(jsonPath, templateOverride, templatesDir, configPath, designModeOverride string, strictUnknownKeys bool) error {
	return runJSONDryRunTo(jsonPath, templateOverride, templatesDir, configPath, designModeOverride, strictUnknownKeys, os.Stdout)
}

func runJSONDryRunTo(jsonPath, templateOverride, templatesDir, configPath, designModeOverride string, strictUnknownKeys bool, writer io.Writer) error {
	return runJSONDryRunWithOptions(jsonPath, templateOverride, templatesDir, configPath, designModeOverride, strictUnknownKeys, generationOptions{}, writer)
}

func dryRenderSpec(
	spec *types.DiagramSpec,
	themeColors []types.ThemeColor,
	bodyFont string,
	strictFit string,
	path string,
	gridSurface bool,
) []patterns.FitFinding {
	return dryRenderSpecInBounds(spec, themeColors, bodyFont, strictFit, path, gridSurface, types.BoundingBox{})
}

// rememberDeckSource is rememberDeck carrying the full template source, so a
// bring-your-own template survives on the handle (go-slide-creator-b7qqg.8).
func (mc *mcpConfig) rememberDeckSource(existingID string, base, spec []byte, filename string, src deckTemplateSource) (string, bool) {
	h := newDeckHandleFor(spec, filename, src.Template)
	h.TemplatePath = src.TemplatePath
	h.BaseDir = src.BaseDir
	if h.TemplatePath != "" {
		h.Template = ""
	}
	if existingID != "" {
		if filename == "" {
			// newDeckHandleFor gives an unnamed new deck a default filename;
			// for an existing deck omission instead means retain its name.
			h.Filename = ""
		}
		if !mc.deckHandles.Update(existingID, base, h) {
			return existingID, bytes.Equal(h.Spec, base)
		}
		return existingID, true
	}
	return mc.deckHandles.Save(h), true
}

func tableBoundaryCrossesSpan(rows [][]TableCellInput, boundary int) bool {
	for i, row := range rows[:boundary] {
		for _, cell := range row {
			if cell.RowSpan > 1 && i+cell.RowSpan > boundary {
				return true
			}
		}
	}
	return false
}

// cliSlideError is the error for deck content the pipeline cannot place: a
// content item without a type, an overlay with no target, a layout no slide
// type can use (INVALID_SLIDE). A wrapped error that states its own code keeps
// it — "slide 2: shape_grid: <pattern error>" stays a pattern error. The
// shared pipeline files return these to every command that reads a deck, so
// the code is stated here rather than by each caller; an untyped one reached
// the CLI as INTERNAL, whose remediation is "retry" (go-slide-creator-u1c9c).
func cliSlideError(format string, args ...any) error {
	return cliCodedUnlessWrapped(diagnostics.CodeInvalidSlide, format, args...)
}

// previewPatternsMCPRecipe lists, in call order, the MCP tools an agent composes
// to reproduce one tile of the CLI-only `preview-patterns` gallery: discover a
// pattern, learn its value schema + example_values, expand it against a template
// theme into a shape_grid, then render that single-slide JSON to a PNG. The agent
// loops this over the patterns/templates it cares about and assembles its own
// preview manifest from the returned image hashes.
//
// This is the single source of truth behind the preview-patterns CLIOnlyReason
// (surfaced in get_capabilities().cli_only_commands) and the TOOLS.md
// "Composition recipes" section. TestPreviewPatternsCompositionRecipe asserts
// every step is a registered MCP tool and is named on both surfaces, so the
// documented composition path cannot drift away from the tool catalog.
func previewPatternsMCPRecipe() []string {
	return []string{
		"list_patterns",
		"show_pattern",
		"expand_pattern",
		"render_slide_image_from_json",
	}
}

// cliFlagSetNames returns the sorted flag set names the convention table
// covers.
func cliFlagSetNames() []string {
	names := make([]string, 0, len(cliConventions()))
	for name := range cliConventions() {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// acceptedArgNames returns every argument name a tool accepts: the names its
// schema declares, plus the sibling aliases and legacy undeclared names.
func acceptedArgNames(tool mcp.Tool) []string {
	seen := map[string]bool{}
	for _, n := range toolArgNames(tool) {
		seen[n] = true
	}
	for alias := range mcpArgAliasTargets[tool.Name] {
		seen[alias] = true
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// mcpOnlyToolNames returns the sorted names of every registered MCP tool that
// has no 1:1 CLI subcommand — i.e. its classification carries a non-empty
// MCPOnlyReason. This is the single source of truth for the "MCP-only tools"
// list that the CLI help, README, and skills/generate-deck/TOOLS.md must agree
// on; the discovery-doc drift tests assert each of these surfaces lists every
// name returned here.
func mcpOnlyToolNames() []string {
	var names []string
	for name, c := range toolClassifications() {
		if c.MCPOnlyReason != "" {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// validToolKinds is the closed set of accepted Kind values.
func validToolKinds() map[string]bool {
	return map[string]bool{
		toolKindPrimitive:      true,
		toolKindWorkflowFacade: true,
		toolKindDiagnostic:     true,
	}
}

// validToolPhases is the closed set of accepted Phase values.
func validToolPhases() map[string]bool {
	return map[string]bool{
		toolPhaseDiscovery: true,
		toolPhasePlan:      true,
		toolPhaseVary:      true,
		toolPhaseRender:    true,
		toolPhaseRepair:    true,
		toolPhaseSettings:  true,
	}
}

// outputPathLockCount reports how many paths currently have a lock entry.
func outputPathLockCount() int {
	outputPathLocks.mu.Lock()
	defer outputPathLocks.mu.Unlock()
	return len(outputPathLocks.locks)
}
