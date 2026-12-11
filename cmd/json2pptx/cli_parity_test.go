package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// mcpToCLI maps every MCP tool name to its CLI subcommand counterpart.
// The parity test below asserts that this table covers all MCP tools and
// that every listed CLI command is recognized by the binary.
var mcpToCLI = map[string]string{
	// Tools with direct CLI subcommands
	"generate_presentation":        "generate",
	"read_presentation":            "read",
	"export_deck":                  "export",
	"validate_input":               "validate",
	"list_templates":               "skill-info",
	"list_patterns":                "patterns list",
	"show_pattern":                 "patterns show",
	"validate_pattern":             "patterns validate",
	"expand_pattern":               "patterns expand",
	"expand_patterns":              "patterns expand", // batch is an MCP convenience; CLI users loop with the singular subcommand
	"list_icons":                   "icons",
	"list_assets":                  "list-assets",
	"preview_icon":                 "preview-icon",
	"table_density_guide":          "tables",
	"get_capabilities":             "capabilities",
	"resolve_theme":                "resolve-theme",
	"recommend_pattern":            "recommend-pattern",
	"preview_presentation_plan":    "preview",
	"preview_slide_wireframe":      "preview-wireframe",
	"repair_slide":                 "repair",
	"repair_slides_batch":          "repair",   // [MCP-only] CLI users loop with 'json2pptx repair' for each slide
	"submit_visual_review":         "inspect",  // [MCP-only] records a host/manual review verdict; CLI users inspect with 'json2pptx inspect'
	"propose_repairs":              "repair",   // [MCP-only] CLI users translate findings to fixes manually and invoke 'json2pptx repair'
	"auto_repair":                  "repair",   // [MCP-only] CLI users chain 'json2pptx generate' / 'validate' / 'repair' manually
	"make_deck":                    "generate", // [MCP-only] cold-start facade; CLI users assemble JSON and call 'json2pptx generate' manually
	"score_deck":                   "score",
	"score_candidates":             "score-candidates",
	"inspect_slide_images":         "inspect",
	"render_slide_image":           "render-slide",
	"render_slide_image_from_json": "render-slide-from-json",
	"render_deck_thumbnails":       "render-thumbnails",
	"purge_render_cache":           "purge-render-cache",
	"list_template_settings":       "template-settings list",
	"register_template_setting":    "template-settings register",
	"delete_template_setting":      "template-settings delete",
	"get_data_format_hints":        "data-format-hints",
	"get_shape_catalog":            "shape-catalog",
	"get_chart_capabilities":       "skill-info", // detailed chart_capabilities array is inlined in skill-info, not `capabilities`
	"get_diagram_capabilities":     "skill-info", // detailed diagram_capabilities array is inlined in skill-info, not `capabilities`
	"analyze_deck_rhythm":          "analyze-rhythm",
	"plan_deck":                    "plan-deck",
	"recommend_visual":             "recommend-visual",
	"get_input_schema":             "input-schema",
	"validate_presentation_output": "validate-output",
	"get_started":                  "get-started",
	"describe_finding":             "describe-finding",
	"audit_palette":                "audit-palette",
	"examine_template":             "examine-template",
	"apply_deck_patch":             "repair",            // [MCP-only] pure deck JSON transform; CLI users edit the JSON directly or invoke 'json2pptx repair'
	"show_stencil":                 "validate-stencils", // [MCP-only] stencil pack discovery; CLI authors read the pack with validate-stencils --json
	// Semantic compiler tools (compact DeckSpec authoring)
	"validate_deck_spec":   "semantic validate",
	"compile_deck_spec":    "semantic compile",
	"render_deck_spec":     "semantic render",
	"explain_deck_spec":    "semantic explain",
	"list_deck_archetypes": "semantic schema", // archetype enum is embedded in `semantic schema`
	"list_slide_kinds":     "semantic kinds",
}

// TestEveryMCPToolHasCLI asserts that every tool registered in the MCP server
// has a corresponding entry in mcpToCLI.
func TestEveryMCPToolHasCLI(t *testing.T) {
	tools := mcpToolNames()
	for _, tool := range tools {
		if _, ok := mcpToCLI[tool]; !ok {
			t.Errorf("MCP tool %q has no CLI counterpart in mcpToCLI table", tool)
		}
	}
}

// TestToolClassificationMatchesCLIParityTable proves the cli_counterpart field
// carried in get_capabilities (toolClassifications) agrees with the mcpToCLI
// parity table that the CLI-help drift tests enforce. This is the drift gate
// required by the acceptance criteria: the classification metadata and the
// CLI-counterpart mapping cannot silently diverge.
func TestToolClassificationMatchesCLIParityTable(t *testing.T) {
	classes := toolClassifications()
	for tool, cli := range mcpToCLI {
		c, ok := classes[tool]
		if !ok {
			t.Errorf("tool %q is in mcpToCLI but has no classification", tool)
			continue
		}
		if c.CLICounterpart != cli {
			t.Errorf("tool %q: classification cli_counterpart=%q but mcpToCLI=%q — keep them in sync",
				tool, c.CLICounterpart, cli)
		}
	}
}

// TestCLISubcommandsExist verifies that each CLI command listed in the parity
// table is recognized by the dispatch function (prints help rather than
// "unknown command").
func TestCLISubcommandsExist(t *testing.T) {
	// Build the binary once.
	binary := buildTestBinary(t)

	seen := make(map[string]bool)
	for _, cliCmd := range mcpToCLI {
		// Extract the top-level subcommand (first word).
		topLevel := strings.Fields(cliCmd)[0]
		if seen[topLevel] {
			continue
		}
		seen[topLevel] = true

		t.Run(topLevel, func(t *testing.T) {
			cmd := exec.Command(binary, topLevel, "-h") //nolint:gosec // test runs the binary this package builds, with fixed arguments
			cmd.Env = append(os.Environ(), "HOME=/tmp")
			out, _ := cmd.CombinedOutput()
			// -h should produce usage text, not "unknown command".
			if strings.Contains(string(out), "unknown command") {
				t.Errorf("CLI subcommand %q not recognized: %s", topLevel, string(out))
			}
		})
	}
}

// buildTestBinary returns the package's shared json2pptx test binary.
func buildTestBinary(t *testing.T) string {
	t.Helper()
	return sharedTestBinary(t)
}

// TestHelpListsMCPOnlyTools verifies that `json2pptx help` advertises an
// "MCP-only" section so agents shelling out to the CLI know which capabilities
// require the MCP server. Currently expand_patterns (batch) is the only true
// MCP-only entry, and recommend-visual has documented CLI parity gaps.
func TestHelpListsMCPOnlyTools(t *testing.T) {
	binary := buildTestBinary(t)

	cmd := exec.Command(binary, "help") //nolint:gosec // test runs the binary this package builds, with fixed arguments
	cmd.Env = append(os.Environ(), "HOME=/tmp")
	out, _ := cmd.CombinedOutput()
	outStr := string(out)

	mustContain := []string{
		"MCP-only tools",
		"expand_patterns",
		"[MCP-only]",
		"CLI parity gaps",
		"recommend-visual",
	}
	for _, want := range mustContain {
		if !strings.Contains(outStr, want) {
			t.Errorf("help output missing %q\n--- output ---\n%s", want, outStr)
		}
	}
}

// TestHelpListsAllMCPOnlyTools is the drift gate for the "MCP-only tools"
// section of `json2pptx help`: every tool whose classification carries an
// MCPOnlyReason (the single source of truth via mcpOnlyToolNames) must be
// advertised in help, so agents shelling out to the CLI learn which
// capabilities require the MCP server. If a future MCP-only tool is added
// without listing it here, this test fails loudly.
func TestHelpListsAllMCPOnlyTools(t *testing.T) {
	binary := buildTestBinary(t)

	cmd := exec.Command(binary, "help") //nolint:gosec // test runs the binary this package builds, with fixed arguments
	cmd.Env = append(os.Environ(), "HOME=/tmp")
	out, _ := cmd.CombinedOutput()
	outStr := string(out)

	mcpOnly := mcpOnlyToolNames()
	if len(mcpOnly) == 0 {
		t.Fatal("mcpOnlyToolNames() returned empty — classification source of truth is broken")
	}
	for _, tool := range mcpOnly {
		if !strings.Contains(outStr, tool) {
			t.Errorf("help output omits MCP-only tool %q (must be listed under 'MCP-only tools')\n--- output ---\n%s", tool, outStr)
		}
	}
}

// TestHelpListsAllDispatchableSubcommands ensures every CLI subcommand
// recognized by the dispatcher is also documented in the Commands section of
// `json2pptx help`. Subcommands missing from help are invisible to agents that
// scan help text for available commands.
func TestHelpListsAllDispatchableSubcommands(t *testing.T) {
	binary := buildTestBinary(t)

	cmd := exec.Command(binary, "help") //nolint:gosec // test runs the binary this package builds, with fixed arguments
	cmd.Env = append(os.Environ(), "HOME=/tmp")
	out, _ := cmd.CombinedOutput()
	outStr := string(out)

	// Top-level CLI commands wired in main.dispatch (excluding aliases for
	// version/help and the implicit-generate flag fallback).
	subcommands := []string{
		"generate", "read", "serve", "mcp", "validate", "validate-template",
		"template-check", "validate-output", "patterns", "icons", "tables",
		"skill-info", "capabilities", "get-started", "input-schema",
		"resolve-theme", "recommend-pattern", "preview", "preview-wireframe",
		"repair", "score", "score-candidates", "inspect", "analyze-rhythm",
		"plan-deck", "recommend-visual", "render-slide", "render-slide-from-json",
		"render-thumbnails", "template-settings", "data-format-hints",
		"preview-patterns", "shape-catalog", "audit-palette", "describe-finding",
		"version",
	}
	for _, sub := range subcommands {
		if !strings.Contains(outStr, sub) {
			t.Errorf("help output omits subcommand %q (must be listed so agents discover it)\n--- output ---\n%s", sub, outStr)
		}
	}
}

// TestResolveThemeCLI_OverrideJSON verifies that `resolve-theme -override`
// accepts inline JSON and forwards it as the resolve_theme MCP tool's
// `theme_override` parameter — the new CLI surface for the same per-deck
// override agents already get over MCP.
func TestResolveThemeCLI_OverrideJSON(t *testing.T) {
	binary := buildTestBinary(t)

	cmd := exec.Command(binary, "resolve-theme", //nolint:gosec // test runs the binary this package builds, with fixed arguments
		"-template", "midnight-blue",
		"-templates-dir", "../../templates",
		"-override", `{"colors":{"accent1":"#336699"}}`,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("resolve-theme -override failed: %v\n%s", err, out)
	}

	outStr := string(out)
	// The applied override echo confirms the flag reached the handler.
	if !strings.Contains(outStr, `"applied_theme_override"`) {
		t.Errorf("expected applied_theme_override in output, got: %s", outStr[:min(400, len(outStr))])
	}
	// The post-override accent1 must appear in the colors map.
	if !strings.Contains(strings.ToLower(outStr), "#336699") {
		t.Errorf("expected #336699 in output (post-override accent1), got: %s", outStr[:min(400, len(outStr))])
	}
}

// TestResolveThemeCLI_OverrideFile verifies that -override accepts an @path
// reference so agents can keep large theme overrides in a file instead of
// shell-quoting them inline.
func TestResolveThemeCLI_OverrideFile(t *testing.T) {
	binary := buildTestBinary(t)

	dir := t.TempDir()
	overridePath := dir + "/theme.json"
	if err := os.WriteFile(overridePath, []byte(`{"colors":{"accent1":"#aabbcc"}}`), 0o600); err != nil {
		t.Fatalf("failed to write override file: %v", err)
	}

	cmd := exec.Command(binary, "resolve-theme", //nolint:gosec // test runs the binary this package builds, with fixed arguments
		"-template", "midnight-blue",
		"-templates-dir", "../../templates",
		"-override", "@"+overridePath,
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("resolve-theme -override @file failed: %v\n%s", err, out)
	}

	if !strings.Contains(strings.ToLower(string(out)), "#aabbcc") {
		t.Errorf("expected #aabbcc in output (post-override accent1), got: %s",
			string(out)[:min(400, len(out))])
	}
}

// dispatchCommandNames extracts the command literals from main.dispatch()'s
// switch by parsing main.go, so the reverse parity tests measure against the
// commands the binary actually recognizes rather than a hand-maintained list.
// Alias forms (--version, -V, -h, --help) are filtered out — they share a
// classification entry with their canonical command.
func dispatchCommandNames(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "main.go", nil, 0)
	if err != nil {
		t.Fatalf("failed to parse main.go: %v", err)
	}

	var names []string
	ast.Inspect(f, func(n ast.Node) bool {
		fn, ok := n.(*ast.FuncDecl)
		if !ok || fn.Name.Name != "dispatch" {
			return true
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			cc, ok := n.(*ast.CaseClause)
			if !ok {
				return true
			}
			for _, expr := range cc.List {
				lit, ok := expr.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				name := strings.Trim(lit.Value, `"`)
				if strings.HasPrefix(name, "-") {
					continue // alias form (e.g. --version, -h)
				}
				names = append(names, name)
			}
			return true
		})
		return false
	})
	return names
}

// TestCLICommandClassificationCoversDispatch keeps cliCommandClassifications()
// in lockstep with the dispatch switch in both directions: every command
// main.dispatch() recognizes must be classified (so a new subcommand cannot
// bypass the reverse parity gate by being absent), and the map must not carry a
// stale entry for a command dispatch no longer recognizes.
func TestCLICommandClassificationCoversDispatch(t *testing.T) {
	dispatched := dispatchCommandNames(t)
	if len(dispatched) == 0 {
		t.Fatal("no dispatch commands parsed from main.go — AST extraction is broken")
	}

	classes := cliCommandClassifications()
	inDispatch := make(map[string]bool, len(dispatched))
	for _, cmd := range dispatched {
		inDispatch[cmd] = true
		if _, ok := classes[cmd]; !ok {
			t.Errorf("dispatch command %q has no entry in cliCommandClassifications() — classify it so the reverse parity gate covers it", cmd)
		}
	}
	for cmd := range classes {
		if !inDispatch[cmd] {
			t.Errorf("cliCommandClassifications() has %q but main.dispatch() does not recognize it — remove the stale entry", cmd)
		}
	}
}

// TestEveryCLICommandHasMCPParityOrException is the reverse of
// TestEveryMCPToolHasCLI: every agent-facing CLI command must either mirror an
// MCP tool (appear as a counterpart in the mcpToCLI parity table) or carry an
// explicit CLIOnlyReason. Server-lifecycle / meta commands are exempt via
// AgentFacing=false. This catches a CLI-only surface (preflight,
// validate-template, template-check, preview-patterns, or a future command)
// drifting away from the MCP catalog without a documented reason.
func TestEveryCLICommandHasMCPParityOrException(t *testing.T) {
	// CLI commands that have an MCP counterpart: invert mcpToCLI to the set of
	// top-level CLI subcommands the MCP catalog mirrors.
	withMCP := map[string]bool{}
	for _, cli := range mcpToCLI {
		top := strings.Fields(cli)[0]
		withMCP[top] = true
	}

	for cmd, class := range cliCommandClassifications() {
		if !class.AgentFacing {
			// Lifecycle / meta command — exempt. It must not also claim a
			// CLIOnlyReason (that field is only for agent-facing CLI-only commands).
			if class.CLIOnlyReason != "" {
				t.Errorf("command %q is not agent-facing (lifecycle/meta) but carries a CLIOnlyReason — drop the reason", cmd)
			}
			continue
		}
		hasMCP := withMCP[cmd]
		hasReason := class.CLIOnlyReason != ""
		switch {
		case hasMCP && hasReason:
			t.Errorf("command %q has an MCP counterpart in mcpToCLI yet also claims a CLIOnlyReason — a command with MCP parity must not be marked CLI-only", cmd)
		case !hasMCP && !hasReason:
			t.Errorf("agent-facing CLI command %q has no MCP counterpart and no CLIOnlyReason — add an MCP tool with a mcpToCLI mapping, or document the exception with a CLIOnlyReason in cliCommandClassifications()", cmd)
		}
	}
}

// TestCLIOnlyCommandsSurfacedInCapabilities proves the CLIOnlyReason exceptions
// actually reach get_capabilities().cli_only_commands (and therefore the
// `json2pptx capabilities` CLI, which shares buildCapabilitiesResult), mirroring
// how mcp_only_reason surfaces on mcp_tools_available[]. The acceptance criteria
// requires the documented exception to live in capabilities, not just the test.
func TestCLIOnlyCommandsSurfacedInCapabilities(t *testing.T) {
	resp := getCapabilitiesResult(t)

	got := make(map[string]string, len(resp.CLIOnlyCommands))
	for _, c := range resp.CLIOnlyCommands {
		if c.Name == "" {
			t.Errorf("cli_only_commands entry has empty name: %+v", c)
		}
		if c.CLIOnlyReason == "" {
			t.Errorf("cli_only_commands entry %q has empty cli_only_reason", c.Name)
		}
		got[c.Name] = c.CLIOnlyReason
	}

	classes := cliCommandClassifications()
	// Every CLI-only command in the classification is surfaced.
	for name, class := range classes {
		if class.CLIOnlyReason == "" {
			continue
		}
		if _, ok := got[name]; !ok {
			t.Errorf("cli_only command %q is missing from get_capabilities().cli_only_commands", name)
		}
	}
	// No extras: everything surfaced is a classified CLI-only command.
	for name := range got {
		if classes[name].CLIOnlyReason == "" {
			t.Errorf("get_capabilities().cli_only_commands lists %q but it has no CLIOnlyReason in the classification", name)
		}
	}
}

// TestPreviewPatternsCompositionRecipe is the "document and test the supported
// composition path" gate for go-slide-creator-kx6x. preview-patterns stays
// CLI-only (a batch gallery needing the full render toolchain), but the
// per-pattern equivalent is reproducible over MCP. This test proves the
// documented recipe is real and non-drifting across three surfaces at once:
//
//  1. every tool named in previewPatternsMCPRecipe() is a registered MCP tool
//     (so a tool rename cannot leave the recipe pointing at a dead step),
//  2. the preview-patterns CLIOnlyReason — surfaced in
//     get_capabilities().cli_only_commands — names every recipe step, and
//  3. skills/generate-deck/TOOLS.md documents the recipe (a "Composition
//     recipes" heading plus every recipe tool by name).
func TestPreviewPatternsCompositionRecipe(t *testing.T) {
	recipe := previewPatternsMCPRecipe()
	if len(recipe) == 0 {
		t.Fatal("previewPatternsMCPRecipe() is empty — the documented composition path has no steps")
	}

	// 1. Every recipe step must be a registered MCP tool.
	registered := make(map[string]bool)
	for _, name := range mcpToolNames() {
		registered[name] = true
	}
	for _, tool := range recipe {
		if !registered[tool] {
			t.Errorf("preview-patterns recipe names %q but it is not a registered MCP tool — fix the recipe or the tool name", tool)
		}
	}

	// 2. The CLIOnlyReason that reaches get_capabilities must name every step.
	reason := cliCommandClassifications()["preview-patterns"].CLIOnlyReason
	if reason == "" {
		t.Fatal("preview-patterns has no CLIOnlyReason — it must stay documented as CLI-only")
	}
	for _, tool := range recipe {
		if !strings.Contains(reason, tool) {
			t.Errorf("preview-patterns CLIOnlyReason omits recipe step %q — keep the rationale in sync with previewPatternsMCPRecipe()", tool)
		}
	}

	// 3. TOOLS.md must document the recipe under a Composition-recipes heading.
	doc := readDiscoveryDoc(t, "../../skills/generate-deck/TOOLS.md")
	if !strings.Contains(doc, "Composition recipes") {
		t.Error("skills/generate-deck/TOOLS.md must document the supported MCP composition path under a 'Composition recipes' heading")
	}
	for _, tool := range recipe {
		if !strings.Contains(doc, tool) {
			t.Errorf("skills/generate-deck/TOOLS.md composition recipe omits recipe step %q", tool)
		}
	}
}

// TestResolveThemeCLI_VariationUnknown verifies that -variation errors with
// a helpful message when the registry has no matching preset. This guards
// the extension point: as soon as a built-in variation is registered, the
// flag works; until then, unknown names produce a clear error rather than
// silently being ignored.
func TestResolveThemeCLI_VariationUnknown(t *testing.T) {
	binary := buildTestBinary(t)

	cmd := exec.Command(binary, "resolve-theme", //nolint:gosec // test runs the binary this package builds, with fixed arguments
		"-template", "midnight-blue",
		"-templates-dir", "../../templates",
		"-variation", "no-such-variation",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error for unknown variation, got success: %s", string(out))
	}
	if !strings.Contains(string(out), "unknown variation") {
		t.Errorf("expected 'unknown variation' in error, got: %s", string(out))
	}
}

// TestResolveThemeCLI_OverrideAndVariationMutuallyExclusive verifies the CLI
// rejects passing both flags so users don't get a silent winner.
func TestResolveThemeCLI_OverrideAndVariationMutuallyExclusive(t *testing.T) {
	binary := buildTestBinary(t)

	cmd := exec.Command(binary, "resolve-theme", //nolint:gosec // test runs the binary this package builds, with fixed arguments
		"-template", "midnight-blue",
		"-templates-dir", "../../templates",
		"-override", `{"colors":{"accent1":"#336699"}}`,
		"-variation", "dark",
	)
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected error when both -override and -variation are set, got success: %s", string(out))
	}
	if !strings.Contains(string(out), "mutually exclusive") {
		t.Errorf("expected 'mutually exclusive' in error, got: %s", string(out))
	}
}

// TestValidateFormatJSON verifies that -format=json produces the same
// dryRunOutput shape as the MCP validate_input tool.
func TestValidateFormatJSON(t *testing.T) {
	binary := buildTestBinary(t)

	// Use a minimal valid example.
	examplePath := "../../examples/basic-deck.json"
	if _, err := os.Stat(examplePath); err != nil {
		t.Skip("examples/basic-deck.json not available")
	}

	cmd := exec.Command(binary, "validate", "-format=json", "-templates-dir", "../../templates", examplePath) //nolint:gosec // test runs the binary this package builds, with fixed arguments
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("validate -format=json failed: %v\n%s", err, out)
	}

	// The output should be valid JSON containing dryRunOutput keys (valid, slides).
	// The "diagnostics" key is omitempty so may not appear for a valid deck.
	outStr := strings.TrimSpace(string(out))
	if !strings.Contains(outStr, `"valid"`) {
		t.Errorf("expected valid key in -format=json output, got: %s", outStr[:min(200, len(outStr))])
	}
	if !strings.Contains(outStr, `"slides"`) {
		t.Errorf("expected slides key in -format=json output (dryRunOutput shape), got: %s", outStr[:min(200, len(outStr))])
	}
	if !strings.Contains(outStr, `"slide_count"`) {
		t.Errorf("expected slide_count key in -format=json output, got: %s", outStr[:min(200, len(outStr))])
	}
}
