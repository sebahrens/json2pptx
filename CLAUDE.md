# json2pptx

Go CLI and library for generating PowerPoint presentations from structured JSON input.

## Quick Reference

```bash
# Build
make                                    # Build all binaries
go build ./cmd/json2pptx                # Build just the main CLI

# Test
go test ./...                           # All tests
go test ./internal/generator/...        # Specific package
cd svggen && go test ./...              # SVG generation (separate module; root go.mod replace)

# Lint (MUST pass before committing) — use make lint: it pins the version CI runs
make lint

# Generate a deck
json2pptx generate -json examples/basic-deck.json -template midnight-blue -templates-dir templates -output /tmp/out

# Convert to images (needs LibreOffice + ImageMagick)
pptx2jpg -input /tmp/out/basic-deck.pptx -output /tmp/slides/ -density 150

# Validate
json2pptx validate examples/basic-deck.json
json2pptx validate-template templates/midnight-blue.pptx
```

## Before Committing

Always run this checklist before declaring work complete:

1. `make lint` -- lints BOTH modules with the golangci-lint version CI runs, pinned in `.golangci-version`. Do not run a bare `golangci-lint` off PATH: versions disagree about real findings (v2.8.0's gosec raises G602 where v2.12.2 does not), so a local pass on the wrong version is not evidence CI will pass
2. `go test ./...` -- all tests pass in main module
3. `cd svggen && go test ./...` -- all tests pass in svggen module
4. `go build ./cmd/json2pptx` -- binary builds cleanly
5. **Skill / docs / code sync verified** -- see policy below

## Skill, Docs, and Code Sync (mandatory)

The agent-facing skill (`skills/generate-deck/SKILL.md`), the contributor-facing docs (`docs/FIT_FINDINGS.md`, `docs/PATTERNS.md`, `docs/STYLE_DEFAULTS.md`, `docs/INPUT_FORMAT.md`) and the agent wiki (`docs/wiki/`, whose YAML blocks and `examples/semantic/playbooks/` decks are validated by `internal/semantic` tests) are part of this repo. They are not external. Any change that alters an agent-visible or contributor-visible surface MUST update them in the same commit.

**Surfaces that count as agent-facing (require SKILL.md update):**

- CLI / MCP response shapes for `generate`, `validate`, `validate_input`, `expand_pattern`, `show_pattern`, `list_patterns`, `list_templates`, `analyze_deck_rhythm`, `recommend_visual`, `plan_deck`, `repair_slide`
- Fit-report finding codes, severities, action semantics (`fix.kind` and `params`)
- JSON-schema additions to slide / pattern / overrides shapes (new fields, new enum values)
- Template metadata fields readable from the engine (e.g., `accent_usage_guide`, `color_roles`)
- Recommendation message formats from `analyze_deck_rhythm`

**Surfaces that count as contributor-facing (require `docs/` update):**

- New finding codes -> `docs/FIT_FINDINGS.md`
- New pattern overrides, new pattern authoring contract rules -> `docs/PATTERNS.md`
- Deck-level defaults, swap semantics, scope rules -> `docs/STYLE_DEFAULTS.md`
- Top-level JSON shape changes -> `docs/INPUT_FORMAT.md`
- DeckSpec kind fields, split-layout recipes, MCP call sequence, bead references a page cites as "pending" -> `docs/wiki/` (the page that describes the surface; `docs/wiki/README.md` lists them)

**The rule (symmetric):**

1. Code change to an agent-facing surface without `skills/generate-deck/SKILL.md` update in the same commit is incomplete.
2. SKILL.md or `docs/` change describing non-existent code is incomplete -- either land the code in the same commit or revert the doc change.
3. Pre-commit / pre-PR check: open SKILL.md and grep for any string the diff added or removed (finding code, response field, override key). If it should be there and isn't, update SKILL.md before declaring done.

**Exemption:** If a code change is a pure refactor (rename, reorganization) with no agent-visible behavior change, add a commit trailer `Skill-Sync-Exempt: <reason>` (reason ≥ 20 chars). Heuristic CI checks honor the trailer; reviewers verify the claim.

**Why:** drift here is silent. The engine keeps working, but agents stop using new capabilities and start citing removed ones. A single PR that breaks sync costs more to fix later than the seconds it took to update SKILL.md alongside the code.

## Project Structure

```
cmd/
  json2pptx/      # Main CLI (generate, validate, serve, mcp)
  pptx2jpg/       # PPTX to JPG conversion via LibreOffice
  mktemplate/     # Template creation helper
  debugcolors/    # Theme color debug tool
  templatecaps/   # Template capabilities inspector
  validatepptx/   # PPTX validation tool
  testrand/       # Random deck generator for testing
  qualitybench/   # Quality benchmark runner
  templatepreviews/ # Regenerates templates/previews (make template-previews)

internal/
  generator/      # Core PPTX generation engine (slide_preparation, text_contrast, shapes)
  pptx/           # Low-level OOXML manipulation (XML types, fills, bullets)
  template/       # Template parsing (themes, fonts, layouts)
  shapegrid/      # Shape grid layout engine
  types/          # Shared data types (Presentation, Slide, Template)
  api/            # HTTP API server
  layout/         # Layout matching and selection
  textfit/        # Text fitting and overflow handling
  pagination/     # Slide pagination / content splitting
  pipeline/       # Generation pipeline orchestration
  visualqa/       # Visual QA agent integration
  resource/       # Embedded resource handling
  onboard/        # onboard-template: draft layout catalog, contact sheet
  stencil/        # Template stencil packs (<template>.stencils.pptx)
  imagepack/      # Image packs (list_assets)
  semantic/       # DeckSpec semantic kinds and layout routing
  examine/        # examine_template layout index
  layoutpreview/  # Per-layout preview rendering
  config/         # Configuration
  testrand/       # Random test data generation
  testutil/       # Test helpers
  utils/          # Utilities

svggen/           # SVG chart/diagram generation (separate Go module, wired in by a replace directive in the root go.mod; go.work is gitignored)
  charts.go       # Bar, line, pie, etc.
  contrast.go     # WCAG contrast calculations
  style.go        # Theme-aware styling

templates/        # Shipped PPTX templates (see templates/embed.go for the full list)
examples/         # Example JSON input decks (+ diagrams/, semantic/)
```

## Key Architectural Decisions

- **Template-driven**: All visual identity comes from `.pptx` template files. The engine never hardcodes colors/fonts.
- **Semantic colors**: JSON uses scheme names (`accent1`, `lt2`, `dk1`) not hex. The engine resolves via the template's theme.
- **Contrast enforcement**: `internal/generator/text_contrast.go` auto-fixes low-contrast text on layout backgrounds (WCAG AA). Shape grid text that fails contrast is auto-fixed too: the authored colour is replaced by a literal hex and `contrast_autofixed` (info) says so (see `docs/FIT_FINDINGS.md`, `contrast_autofixed`).
- **SVG for charts/diagrams**: The `svggen/` module renders charts as SVG, embedded as native SVG with a PNG fallback (default; `--chart-png` forces PNG).
- **Shape grids**: Complex layouts (BMC, KPI dashboards, timelines) use `shape_grid` in JSON, rendered by `internal/shapegrid/`.
- **Named patterns**: Reusable `shape_grid` skeletons in `internal/patterns/` that expand at generation time. See [docs/PATTERNS.md](docs/PATTERNS.md) for the authoring guide.
- **Fit findings**: Content overflow and density diagnostics emitted by `validate -fit-report` and MCP `generate_presentation(fit_report=true)`. See [docs/FIT_FINDINGS.md](docs/FIT_FINDINGS.md) for the code catalog, action semantics, and scope rules.
- **Style defaults**: Deck-level `defaults` block for `table_style` and `cell_style`, shallow-applied before validation. See [docs/STYLE_DEFAULTS.md](docs/STYLE_DEFAULTS.md) for swap-only semantics, scope rules, and the `@template-default` sentinel.

## Testing Notes

- Golden file tests use `testdata/` directories within packages
- Font metrics differ across platforms (macOS vs Linux CI) -- some tests use `t.Logf` instead of `t.Errorf` for font-dependent assertions
- `svggen/` is a separate module -- run its tests with `cd svggen && go test ./...`
- CI runs on GitHub Actions (`.github/workflows/ci.yml`); its `changes` job (`scripts/ci_changed_paths.sh`) skips jobs whose inputs a push did not touch, and `scripts/affected_packages.sh` narrows the `test`, `corpus-headless` and `render-integration` jobs to the packages (and generation-reaching changes) the push affects, with a full run nightly and on go.mod/workflow/CI-script changes (`make test-changed` is the local equivalent): lint and security need Go changes, the svggen jobs need `svggen/` changes, and a push of only the bead export or the shard tables runs none of the heavy jobs

## Templates

`templates/` ships these templates, all embedded in the binary: `atlas-multimaster`, `harbor-artwork`, `midnight-blue`, `studio-rail`, `warm-coral`. `atlas-multimaster`, `harbor-artwork` and `studio-rail` are designer-grade synthetic templates generated by `cmd/mktemplate` (`designer.go`, `designer_defs.go`; regenerate with `go run ./cmd/mktemplate -designer -outdir templates`): 35-52 layouts, several masters (one dark), picture placeholders, artwork inside the content zone, wide non-Calibri fonts, rail/low/narrow geometry. All five receive full cross-template test coverage. A local gitignored `templates/p-style.pptx` joins cross-template tests when present but is never embedded. Each has its own theme colors, fonts, and slide layouts. Use `json2pptx validate-template` to inspect; for a large designer template use `json2pptx onboard-template` (see [docs/TEMPLATE_SPEC.md](docs/TEMPLATE_SPEC.md)).

Template rules are documented in two canonical docs — link to them rather than restating their detail here:

- **Using a template** (placeholder IDs, layout tags, layout→slide-type mapping) → [skills/template-deck/TEMPLATE_GUIDE.md](skills/template-deck/TEMPLATE_GUIDE.md)
- **Authoring / validating a template** (mandatory layouts, theme requirements, conformance checks) → [docs/TEMPLATE_SPEC.md](docs/TEMPLATE_SPEC.md)

## Common Patterns

Quick reference only — the full placeholder/layout catalog lives in [skills/template-deck/TEMPLATE_GUIDE.md](skills/template-deck/TEMPLATE_GUIDE.md).

- Slide types: `title`, `content`, `section`, `two-column`, `blank`, `chart`, `diagram`, `image`, `comparison`
- Placeholder IDs: `title`, `subtitle`, `body`, `body_2` (portable across templates)
- Content types: `text`, `bullets`, `chart`, `diagram`, `table`, `image`, `body_and_bullets`, `body_and_lead`, `bullet_groups`

### Named Patterns (registered in `internal/patterns/`)

Descriptions and parameters are not copied here: run `json2pptx patterns list` / `json2pptx patterns show <name>`, or the MCP tools `list_patterns` / `show_pattern`; the authoring guide is [docs/PATTERNS.md](docs/PATTERNS.md). A test (`TestPatternDocumentationMatchesRegistry`) keeps this name list equal to the registry:

`agenda`, `agenda-with-images`, `arch-stack`, `before-after`, `before-after-compact`, `bmc-canvas`, `capability-heatmap`, `card-grid`, `chart-insights-split`, `checklist`, `comparison-2col`, `concentric-rings`, `contact-directory`, `cycle-figure-eight`, `cycle-intake`, `cycle-nodes`, `cycle-ring`, `decision-tree`, `driver-tree`, `dual-org-ladder`, `exec-summary`, `fishbone-framework`, `framework-grid`, `hero-detail`, `horizontal-bar-with-callouts`, `iceberg`, `icon-row`, `image-hero`, `image-text-split`, `ipo-flow`, `issue-tree`, `journey-maturity-model`, `kpi-2up`, `kpi-3up`, `kpi-4up`, `kpi-5up`, `kpi-6up`, `kpi-inline`, `labeled-rows`, `layer-flow`, `matrix-2x2`, `maturity-ladder`, `metric-list`, `next-steps`, `numbered-step-strip`, `numeric-heatmap`, `org-chart`, `pestel-framework`, `phase-roadmap`, `process-flow`, `process-flow-compact`, `process-grid-2row`, `progress-list`, `prose-2col`, `pull-quote`, `pyramid`, `quote-cluster`, `raci-matrix`, `radial-hub`, `risk-heatmap`, `roadmap-phased`, `scqa-summary`, `sources-list`, `spectrum`, `stakeholder-map`, `stat-hero`, `state-shift-hub`, `status-board`, `strategy-house`, `stylish-panels`, `swimlane`, `table-highlight`, `talent-nine-box`, `team-bios`, `text-sidebar`, `three-horizons`, `timeline-horizontal`, `timeline-vertical`, `value-chain`, `venn-framework`, `waterfall-bridge`

### Key Top-Level Fields

- `accent_strategy` — controls accent color rotation: `"primary"` (default), `"rotate"`, `"section-keyed"`
- `compose` — slide-level nested pattern composition envelope (multiple patterns on one slide)

### Composition Awareness

- Use `plan_deck` MCP tool as the recommended entry point for new decks (produces a structured slide plan)
- Use `analyze_deck_rhythm` MCP tool to detect visual monotony, accent imbalance, and missing emphasis
- Use `recommend_visual` MCP tool to rank candidate layouts/patterns/charts for a given slide intent


## Beads Issue Tracker

This project uses **bd (beads)** for issue tracking. Run `bd prime` for full workflow context; use `bd ready` / `bd show <id>` / `bd update <id> --claim` / `bd close <id>` for everyday work. Use `bd` for ALL task tracking (not TodoWrite or markdown TODO lists) and `bd remember` for persistent knowledge.

The canonical command reference and the mandatory session-close checklist (including the required `git push` at session end) live in [CONTRIBUTING.md](CONTRIBUTING.md#beads-command-and-session-close-reference) — follow it before ending any session.
