# Fit Findings

## Review a wrapped divider question

When a section title wraps but still fits, the informational `title_wraps`
finding asks for visual review and carries `preserve_text: true`. Keep the
full question. If the rendered text overflows, use a roomier layout or put
the complete wording in the section's `question` field.

## Text on a full grid

On a `blank-title` slide, use the title placeholder and put body labels inside
the grid. A separate body placeholder can overlap the first cell of a stretched
grid. Check the rendered labels against their cell fills, especially when using
dark theme colors.

## Chart targets for a single period

In a semantic DeckSpec, set `meta.chart_output` to `native` for an editable chart and plot the
observed series. Put a target that applies to just one period in a visible
insight, for example “Q4 revenue reached $48m against a Q4 plan of $42m.”
A zero is an observation. Keep genuine zeros and never insert them to make
a sparse series editable. A line chart can show gaps with `null` in picture
output. Bars require numeric observations.

## Repair actual source loss

CLI JSON error reports retain source-loss findings in the existing `fit_findings`
array, including the code, authored path, `refuse` action, and original repair
parameters. Strict preflight refusals retain their findings there too. The error
report still has `success:false`, the command still fails, and no new output path
is advertised. Unrelated errors do not acquire source-loss findings.

Runtime `text_trimmed`, `readability_trimmed`, and `table_rows_truncated`
refuse publication in every fit mode, retaining the authored content path and
repair guidance. `warn` and `off` do not authorize dropping required content.
The public table `split_slide` remediation retains the renderer's
`split_at_row`, `visible_rows`, and `hidden_rows` parameters.

Preserve all required source content and the requested total slide count.
Use explicit continuations only when that count allows them; otherwise revise
the layout or return the capacity constraint. A refused input or an older
destination file is not a newly generated, visually approved deck.

Direct generation rejects actual paragraph or table-row loss detected during rendering, before publishing the output file, in every `strict_fit` mode (default, `warn`, `off`, and `strict`). These actual-source checks are independent of optional preflight warning policy. A `table_rows_truncated` error includes the content path and `split_at_row` guidance. Refusal preserves an existing destination and removes the temporary archive. MCP exposes the original source-loss code and content path in its existing finding envelope, with the public `split_slide` remediation action and original row-split parameters. A fitting table still renders as a native editable table. Generation success alone is not a readability, editability, or visual-approval verdict.

Fit findings are structured diagnostics emitted when generated slide content may not render correctly — text overflowing placeholders, shapes falling outside slide bounds, or tables exceeding density limits. They are surfaced via the MCP `generate_presentation` tool (text-fit findings detected by `strict_fit` are merged into `fit_findings` unconditionally when `strict_fit != "off"`; the full preflight detector set runs when `fit_report=true`) and the CLI `json2pptx generate -json` and `validate -fit-report` commands (the JSON output's `fit_findings` always includes the active `strict_fit` findings).

**Render-time chart findings reach the report too.** A chart or diagram in a content placeholder raises the same `chart.*` findings while it is actually being drawn; those used to be collected for tables and dropped for diagrams, so what the renderer gave up was reported nowhere (go-slide-creator-p142). Both sides now go through one conversion (`generator.SvggenFindingsToFit`), so a dry-run finding and the same finding raised at render agree on code, message and action. They differ in path: the preflight names the field (`/slides/1/content/1/diagram_value/data/quadrants/0`), the render the content item it drew (`/slides/1/content/1`).

**Each finding is listed once (go-slide-creator-t3k06).** Findings with the same code, action and message at one path, or at a path and one of its ancestors, are one finding; the one at the more specific path is kept. Every surface that joins preflight and render findings applies this rule through one function (`patterns.DedupeFindings`): the fit report of `validate` / `validate_input` and `generate` / `generate_presentation`, `validate_deck_spec` / `render_deck_spec`, `auto_repair`, and `score_deck` / `json2pptx score`, whose scorer applies it again to whatever list it is given. Before this, the exact-path rule let a diagram note through twice wherever both passes ran, and `score_deck` applied no rule at all to slide findings: every note both passes report (a diagram note, the `TEXT_SIZE_OFF_TARGET` template-size note) was listed twice in `per_slide[].findings`, counted twice in `summary.top_codes` and, when it carries a weight, charged twice. Findings with the same code and message at unrelated paths stay separate: they are different shapes.

Nominal x-axis categories are never tick-thinned: the renderer tries two-line wrapping, then rotation up to 90°. If even vertical labels collide it emits actionable `chart.capacity_exceeded`; if a bounded label band ellipsizes at least half the category names or creates identical stubs, `chart.label_ellipsized` has action `shrink_or_split`. Both suggest `horizontal-bar-with-callouts` or splitting the categories. `chart.tick_thinned` remains possible for time/numeric ticks.

**Chart / diagram dry-render.** `validate_input` and `preview_presentation_plan` also drive svggen's layout/labeling pass for every `chart_value` / `diagram_value` content item **and every diagram surface embedded in a slide's `shape_grid` or in a named pattern's expanded grid (e.g. `chart-insights-split`, paths rooted at `/slides/{i}/pattern`)** — cell `diagram`s, composite cell `sub_diagram`s, and diagrams inside recursively nested sub-grids — merging the resulting `chart.*` / `diagram.*` findings (e.g. `chart.tick_thinned`, `chart.label_clipped`, `chart.legend_overflow_dropped`, `chart.plot_area_collapsed` (also emitted, with action `shrink_or_split` and `fix.kind: truncate_or_split` carrying `max_panels_per_slide`, by a `small_multiples` chart whose panels cannot meet the readability floors in any grid on its placeholder; and, with `fix.kind: increase_canvas` carrying `height_ratio` (at least that multiple of its height), `plot_height_px` and `min_plot_height_px`, by a vertical bar / line / area chart whose plot left under its title, legend, axis labels and value-label headroom is shorter than 2 tick-label lines when labelled or 4.8 with a value axis — a chart stacked in a short region; place it beside the other content, enlarge it or split the slide), `diagram.org_chart_depth_pruned`, `diagram.items_dropped`) into the fit-finding stream. Dry renders use the resolved template placeholder or post-fit grid-cell frame, matching generation; an unresolvable frame falls back to svggen's default. `diagram.items_dropped` refuses the slide because authored content would disappear. Every emitted path is a JSON Pointer into the authored input: content findings use `/slides/{i}/content/{j}/chart_value` or `/diagram_value`; shape-grid findings use the same slidepath convention (e.g. `/slides/0/shape_grid/rows/1/cells/2/diagram`). When svggen reports a renderer-derived field or a generated pattern cell, the path falls back to the nearest authored ancestor, such as `/slides/0/pattern`. Non-chart diagram findings use `diagram.*` codes, even if svggen's shared labeling engine internally names them `chart.*`. Agents see render-time chart issues at validate / preview time without paying for full generation. The strict-fit severity ladder applies identically to the generate path. The svggen top-level helper is `svggen.DryRender(req) ([]Finding, error)`; the corresponding MCP entry point is `render_diagram` with `dry_run: true`.

`diagram.text_overlap` is emitted after svggen draws text. It names both
intersecting strings when their measured text boxes overlap substantially;
`validate --fit-report` and `validate_input` expose it as
`RENDER.diagram.text_overlap`. Shorten one label or give the chart more space.
Diagonal tick labels are excluded from this check until their rotated text
outlines can be measured reliably.

Venn intersection captions are fitted to the region they label, not a
rectangle: every line must lie inside the lens (or the three-circle pairwise /
triple region) over its full height, at a size no smaller than the placement
floor. The renderer shrinks to that floor, re-breaks lines, moves a
three-circle caption along its region and widens the overlap (up to 0.40 for
two circles, 0.50 for three) when `overlap_ratio` is not authored. A caption
that still cannot fit is drawn best-effort and reported as
`diagram.region_overflow` (review, `fix.kind` `shorten_labels`, field
`intersections.<key>`, `params.label`, and `params.overlap_ratio` when a wider
authored overlap would fit it).

`diagram.quadrant_position_defaulted` (review, 5 points, `fix.kind`
`replace_value` with `params.field` `data.quadrants[i].position` and
`params.value` the quadrant it was drawn in) is one finding per `matrix_2x2`
quadrant whose `position` is given and is not `top-left`, `top-right`,
`bottom-left` or `bottom-right` (underscores accepted), or is missing while
another quadrant of the list names one: list order can then land on a quadrant
another entry claimed. A list in which **no** quadrant names a position is not
reported: it is read in list order — top-left, top-right, bottom-left,
bottom-right, the order of `quadrant_labels` — which is a documented way to
author the matrix (go-slide-creator-t3k06; it used to report all four quadrants,
twenty points off a correct slide). Each finding has its own executable fix, so
they are not folded into one.

Native OOXML diagrams use a companion preflight. It measures BMC, value-chain,
panel, and heatmap copy against the same fixed-font cell proportions as their
PowerPoint shape builders, and applies measured density ceilings to the other
native framework layouts. It emits `RENDER.diagram.text_overlap`,
`RENDER.diagram.text_below_readable_min`, or the existing heatmap label finding
before PowerPoint autofit shrinks text to an unreadable size.
A native diagram is never also dry-rendered as an svggen picture, with `chart_output` `native` or `picture` and in a placeholder or a grid cell: its findings are the companion preflight's alone (`TestNativeDiagramsAreNotAnalysedAsPictures`, every native type; go-slide-creator-h4jqf).

### `table_rows_truncated`

The native table renderer reports this finding when authored rows would be absent
from the generated deck. Its action is `refuse`, with error severity and the
authored content item's JSON Pointer (for example, `/slides/0/content/0`).
A finding about a shape stacked in a cell's `layers` is reported at `/slides/N/shape_grid/rows/R/cells/C/layers/I` (its text at `…/layers/I/shape/text`), and `reduce_cell_text` takes that path as `cell_path`.
A `shape_grid` table cell reports it at `/slides/N/shape_grid/rows/R/cells/C/table`;
validate predicts it in the cell generation lays out (the content zone below the
title, not the default slide bounds), and generation refuses the slide instead of
writing "...and N more rows" (go-slide-creator-fn2ka).
The `split_at_row` fix supplies `split_at_row` and `row` (the same rows-per-page,
the one `density_exceeded` names for that table, so applying either clears both),
`visible_rows` (what the frame holds), and `hidden_rows`. Split the source into complete tables rather than deleting the hidden
rows. A successful fitting table remains native and editable.

Actual row loss blocks publication in every fit mode; refusal preserves an existing
destination and removes the temporary output. Predicted findings are useful repair
guidance, but do not replace the renderer's actual-content check.

**Continuation before refusal (go-slide-creator-vbs4p).** A render (CLI `semantic render`,
MCP `render_deck_spec`, HTTP, `generate`) that would refuse a table because its frame holds
too few rows (a tall title, a band or a corner logo shortened the body) continues the
table instead: the rows the frame holds stay, the rest move to an automatic continuation slide
right after it (title + ` (cont.)`, header row repeated, same layout, source and footer), and
no row is lost. A frame that holds no row at all hands the whole table to the next slide and
leaves "Table continues on the next slide." in its cell, when something else shares the slide;
a table that is the whole slide and holds no row stays a refusal. The result's `warnings`
say `slide N: the table did not fit its frame ... N row(s) continue on slide N+1`; findings
keep the DeckSpec path of the slide the author wrote (the continuation slide has no path of its own).
The renderer also splits a drawn shape-grid slide whose text would render below the readable
floor into two slides (`(cont.)`) before it ever shrinks it: between rows, or between cells when the grid is a single row of two or more plain cells (no spans; columns a count or one width per cell). An option matrix (`table-highlight`, DeckSpec `option_matrix`) never splits: its options are one comparison, so it keeps the refusal and its verified cut (remove a detail line). A pattern whose halves its own contract rejects (a 5-phase `phase-roadmap` would leave 3 + 2) does not split either.
Pages of a continued table are made equal (14 rows on a 12-row frame draw 7 + 7, not 12 + 2), and a table whose only row is a stack of lines (a bulleted cell) deals those lines over continuation slides, each cell cut at the middle of its own lines. A pattern whose text needs more height than its frame allocates at the written readable size (`BODY_TOO_LONG`, "text needs Npt ... only Mpt is allocated") continues the same way; `prose-2col` deals its paragraphs, in reading order, back into two columns on each of two slides. A `kind: regions` rows slide whose frame is too shallow to give a chart its plot and a text a readable share (chart plus text, three regions at most, unauthored shares) is arranged as columns at expansion, where each region keeps the whole body height; findings on such a slide anchor at the slide, not the region.
At most 24 continuations per deck; past that the refusal stands. Predicted
`table_rows_truncated` in the fit report is unchanged: it still tells the author where a split would go. The verdict follows the render: `validate`, `validate_input` and `generate -dry-run` do not refuse a table the render would continue, and keep the refusal (an error at the table) only for a table that cannot continue.

**Measured fit, not logical rows (go-slide-creator-a0vmu).** `density_exceeded` for logical rows
(`TDRMaxRows`) is dropped when the table's frame is known and the renderer's own row plan holds
every row at the readable floor: wrapped cells in a narrower body no longer block a table that
renders readably. A table the plan cannot hold keeps the finding.

The same measured test applies to width (go-slide-creator-v2vu8): up to `TDRWideCols` (8) columns whose words fit their widths drop the `reduce_columns` finding, and a `header_groups` row counts as one logical row.
**Compact pitch before truncation.** Before any row is hidden, the renderer
re-measures the table at the compact row pitch — the text's own line height plus
the cell insets, about 0.3in at the 12pt engine default — instead of the 0.4in
default floor. A table whose rows fit at that pitch renders every row there, with
no finding (it is a row-height decision like row growth, not content loss); one
that fits at the default pitch keeps it, so existing decks do not change; one
that overflows even the compact pitch reports `table_rows_truncated` as above,
keeping the rows the compact pitch affords. Row-count font scaling never takes
default 12pt tables below 12pt; style selection does not change that floor:
a table that needs smaller text is split, not made unreadable. Validate predicts from the same row
plan. The static density caps follow the compact pitch: `TDRMaxRows` is 10
logical rows (header included; `density_exceeded` on the raw path,
`SEMANTIC_DENSITY` on a DeckSpec `table`, `table_density_guide.limits.max_rows`),
which the shortest shipped body holds with a takeaway band. Rows whose text wraps
still grow past the pitch, so the measured plan — not the cap — decides
(go-slide-creator-plg7r).

## Output-Validation Findings — Separate Category

This document catalogs **fit findings** (`patterns.FitFinding`) emitted by the layout/textfit/chart preflight and runtime. They are distinct from **output-validation findings** (`pptx.Finding`) emitted by `internal/pptx.OutputValidator` after the `.pptx` is serialized, and from **visual-QA findings** emitted by the `slide-visual-qa` Haiku skill from rendered screenshots:

| | Fit findings | Output-validation findings | Visual-QA findings |
|---|---|---|---|
| Source type | `patterns.FitFinding` (`internal/patterns/fit_finding.go`) | `pptx.Finding` (`internal/pptx/output_validator.go`) | JSON `findings[]` block emitted by `skills/slide-visual-qa/SKILL.md` |
| When emitted | Before / during render (text overflow, density, chart layout) | After write, against the serialized package | After render-to-image, from screenshot inspection |
| Severity values | `action` ∈ `refuse` / `shrink_or_split` / `review` / `info` | `severity` ∈ `blocking` / `warning` | `severity` ∈ `blocking` / `warning` / `info` |
| Code prefixes | bare codes (`placeholder_overflow`), `chart.*`, `BODY_TOO_LONG`, etc. (this document) | `OPC_*` (package integrity) and `OOXML_*` (content validity) | aesthetic codes (`ACCENT_OVERLOAD`, `BASELINE_MISALIGN`, `MISSING_TAKEAWAY`, `CHART_BORDER`, `CHART_VERTICAL_GRIDLINES`, `REDUNDANT_LEGEND`, `NON_TABULAR_NUMS`, `EYEBROW_NO_CAPS`) plus the screenshot-rendering categories listed in the skill |
| MCP response field | `fit_findings[]` on the success envelope | error envelope `findings[]` (strict mode) or `output_validation_findings[]` (warn mode) | not an MCP tool — consumed by `auto_repair` after the skill runs |
| Repair path | `repair_slide` with a `Fix.Kind` directive | `repair_slide` with a directive chosen per finding's `code` + `scope` | mapped to `repair_slide` directives via `internal/visualqa/repair_map.go` |

Output-validation codes are the "zero needs repair" contract: in strict mode (the default) a blocking `OPC_*` or `OOXML_*` finding fails generation outright. See [the raw authoring path](../skills/generate-deck/RAW_PATH.md#diagnose-and-repair) for the response protocol. Authoritative code list: `opcCodeMap` and `ooxmlCodeMap` in `internal/pptx/output_validator.go`.

Visual-QA codes are subjective image-derived findings. They never block generation; they raise the bar from "renders correctly" to "looks consulting-grade." The full catalog of aesthetic codes is below in the [Visual-QA Aesthetic Findings](#visual-qa-aesthetic-findings) section.

## Finding Structure

Every finding is a `FitFinding` (defined in `internal/patterns/fit_finding.go`) that embeds `ValidationError`. In JSON output, all fields are flattened to the top level:

```json
{
  "pattern": "placeholder",
  "path": "/slides/0/content/body",
  "code": "placeholder_overflow",
  "message": "text overflows placeholder by 42% (360pt frame, autofit=none); overflow persists at minimum font scale",
  "fix": { "kind": "reduce_text" },
  "action": "shrink_or_split",
  "measured": { "width_emu": 7772400, "height_emu": 6515100 },
  "allowed": { "width_emu": 7772400, "height_emu": 4572000 },
  "overflow_ratio": 1.42
}
```

### Fields

| Field | Type | Description |
|-------|------|-------------|
| `pattern` | string | Source context: `"placeholder"`, `"table"`, `"shape_grid"` |
| `path` | string | JSON Pointer (RFC 6901) to the offending element in the deck that was sent, e.g. `/slides/2/content/1`, `/slides/1/base/content/0` (a `split_slide`), `/structure/sections/0/slides/2/content/1`, `/slides/6/pattern/values/2/small`. It resolves there; a field to add is named by the pointer it will have. See [PATH_GRAMMAR.md](PATH_GRAMMAR.md). |
| `slide_number` | int | 1-based number of the rendered slide the finding is on (a `split_slide` page and a `structure` deck's agenda and dividers count). `repair_slide.slide_index` is this number minus one. Absent on a deck-level finding. |
| `debug` | object | `debug.locator`: the engine's own path when it differs from `path` — the expanded slide index, the cell of a pattern or `compose` grid, `/slides/N/chrome`, `/slides/N/rendered_shapes/ID/…`. For a maintainer; `repair_slide` accepts it as `path` / `cell_path` too. |
| `code` | string | Machine-readable code (see catalog below) |
| `message` | string | Human-readable description |
| `fix` | object | Structured remediation: `{kind, params?}`. The kind is either **executable** (`repair_slide` applies it — `get_capabilities().vocabularies.repair_fix_kinds`) or **advisory** (the remedy is an authoring decision — `advisory_fix_kinds`). See [Fix-kind classes](#fix-kind-classes). |
| `action` | string | Recommended severity/remediation action |
| `measured` | object | Actual content extent in EMU (omitted when N/A) |
| `allowed` | object | Available frame extent in EMU (omitted when N/A) |
| `overflow_ratio` | float | `measured / allowed` as a fraction (omitted when 0) |
| `next_tool_call` | object | Machine-readable MCP tool suggestion: `{tool, args_template}` (omitted for `info` findings) |
| `segment_index` | integer | 0-based child segment index inside a compose envelope when the finding is attributable to one (omitted otherwise). Populated for compose-emitted findings (`COMPOSE_HORIZONTAL_TRUNCATION`, `COMPOSE_SEGMENT_BOUNDS_IGNORED`, `COMPOSE_SEGMENT_EXPAND_FAILED`) and for per-cell findings whose merged-grid row/col falls inside a segment's `row_range`/`col_range` (see `preview_presentation_plan` → `resolved_slides[].expanded_compose`). |

### Fix-kind classes

Every `fix.kind` belongs to one of two vocabularies, both registered in `internal/patterns/fix_kinds.go` and advertised by `get_capabilities().vocabularies`:

- **executable** (`repair_fix_kinds`) — `repair_slide` applies it mechanically from `fix.params`: `reduce_text`, `shorten_title`, `reduce_cell_text`, `split_at_row`, `split_pattern`, `swap_layout`, `swap_pattern`, `reshape_grid`, `set_pattern_style`, `set_max_height_pct`, `set_vertical_align`, `set_image_width_pct`, `use_one_of`, `replace_color`, `use_semantic_color`, `rename_field`, `reshape_value`, `provide_value`, `replace_value`, `reduce_items`, `add_items`, `resize_list`, `remove_key`, `remove_field`, `autofix_visual`.
- **advisory** (`advisory_fix_kinds`) — the remedy needs an authoring decision or a human eye, so no mechanical edit exists: `add_detail_or_resize`, `adopt_pattern`, `consolidate_accents`, `fix_structure`, `grow_pattern`, `increase_gap`, `increase_row_height`, `provide_data`, `provide_native_format`, `provide_numeric_value`, `reduce_columns`, `remap_placeholder`, `remove_emoji`, `remove_field_or_switch_pattern`, `replace_placeholder`, `reposition_shape`, `restore_visual`, `review`, `review_layout`, `rewrite_field`, `set_design_mode_free`, `shrink_text`, `truncation_summary`.

The distinction is load-bearing for the repair loop. Sent to `repair_slide`, an advisory kind returns `{applied: false, code: "advisory_fix_kind", message: "<the decision to make>", alternatives: [executable kinds addressing the same defect]}` — not `kind_not_supported`, which reads as a caller mistake. `propose_repairs` routes them into `advisory[]` (with `guidance` and `alternatives`) and counts them in `summary.advisory_findings`, instead of burying them in `unmapped[]` as `fix_kind_not_repairable:<kind>`.

On a well-formed deck most remaining fix-carrying findings are advisory — `cell_underfilled`, `SPARSE_FILL` and `SLIDE_UNDERUSED` are all "this slide has room for more argument", which no edit can supply. A repair loop that ends with advisory findings only has finished, not failed.

Adding a kind means registering it: `TestEveryEmittedFixKindIsRegistered` fails on an unregistered kind, `TestRepairFixKindsMatchApplySwitch` pins the executable list against `applyRepairFix`, and `TestAdvisoryFixKindsCarryGuidance` requires every advisory kind to carry actionable guidance.

### `next_tool_call` Envelope

Findings with action `refuse`, `shrink_or_split`, or `review` include a `next_tool_call` object that tells agents exactly which MCP tool to call next, without requiring them to infer the protocol from prose. The envelope has two fields:

| Field | Type | Description |
|-------|------|-------------|
| `tool` | string | MCP tool name, e.g. `"repair_slide"` or `"recommend_visual"` |
| `args_template` | object | Template for the tool arguments — agents can invoke directly or merge with additional context |

Routing logic:
- Fix kinds in the `repair_slide` vocabulary (`reduce_text`, `split_at_row`, `shorten_title`, `replace_color`, `use_semantic_color`, `split_pattern`, `swap_layout`, `use_one_of`) → `next_tool_call.tool = "repair_slide"`
- `swap_pattern` and `adopt_pattern` fix kinds → `next_tool_call.tool = "recommend_visual"` with `args_template: {intent: "<...>", content_hints: {item_count: N}}` in every tool profile (`item_count` is omitted when the fix carries no count)
- Findings with action `"info"` never have `next_tool_call`

Example:

```json
{
  "code": "placeholder_overflow",
  "path": "/slides/0/content/body",
  "fix": { "kind": "reduce_text" },
  "action": "shrink_or_split",
  "next_tool_call": {
    "tool": "repair_slide",
    "args_template": { "slide_index": 0, "fixes": [{ "kind": "reduce_text" }] }
  }
}
```

## Actions

Actions indicate severity and recommended remediation. They are ranked from most to least severe:

| Rank | Action | Meaning |
|------|--------|---------|
| 3 | `refuse` | Content cannot be rendered correctly. In `strict` mode, generation is blocked. |
| 2 | `shrink_or_split` | Content overflows significantly. Agent should reduce text, split the slide, or restructure. |
| 1 | `review` | Content may not render ideally. Human or agent review recommended but not blocking. |
| 0 | `info` | Informational signal. No action required. |

The `ActionRank(action)` function returns these numeric ranks. Unknown actions return -1.

### Severity and blocking on the DeckSpec surfaces

`validate_deck_spec`, `render_deck_spec`, `json2pptx semantic validate` and
`json2pptx semantic render` use one severity model (go-slide-creator-x9rhq):

- A finding **blocks** exactly when its `severity` is `error`, and every
  finding states it: `blocking: true` / `false` on a render diagnostic and on
  an envelope finding. Nothing reported as `warning` or `info` blocks.
- A fit finding is an `error` exactly when the default quality gate blocks on
  it alone (`deterministic.BlocksGate`): action `refuse` or `shrink_or_split`;
  a substantive `review` defect (`BODY_TOO_LONG` as a measured fit, not the 80-word count; `NODE_LABEL_TOO_LONG`, `SLIDE_NEARLY_EMPTY`,
  `LOW_CONTRAST_HIGHLIGHT`, and `TEXT_BELOW_READABLE_MIN` measured on authored
  or generated text); `takeaway_missing`; `accent_overload`;
  `NO_EXECUTIVE_SUMMARY` and `CLOSING_WITHOUT_NEXT_STEPS`. Every other fit
  finding is an `info`. The raw surfaces (`validate_input`,
  `generate_presentation`, `score_deck`) keep the action-derived severity.
- A gate criterion that no single finding accounts for — the score floor, the
  action-title share, the composition floor, the problem-slide share — is
  reported as one advisory [`QUALITY_GATE`](#quality_gate) warning at `slides`.
- `deterministic_blocking_reasons` names each blocking finding as
  `CODE at path` (`CODE at a, b, c (+N more)` when one code blocks in several
  places), `path` being the finding's JSON Pointer; `deterministic_ready` is
  true exactly when there is none. A deck that still carries placeholder copy
  the product itself emitted leads the list with `exemplar_content`.
  `semantic render` exits 0 exactly when the deck was written and none
  remains, and its printed `ok` agrees with the exit status;
  `semantic validate` / `validate_deck_spec` report `ok: false` for the same
  specs.
- `describe_finding` adds `blocks` (`always` / `sometimes` / `never`) and
  `blocks_when` to each code, derived from the same rule. Its `severity` field
  stays the action rank.

Both validate tools obtain their findings by running the render into a scratch
directory, so for one spec revision and template they report the render's own
diagnostics: same code, path and severity (go-slide-creator-3rn3s).

**Address.** On these surfaces a finding's `path` is a JSON Pointer (0-based)
into the spec that was sent and always resolves in it; `missing_path` names a
field to add; `slide_number` is the slide's 1-based deck position; pointers
into the compiled deck (`raw_path`, `cell_path`) appear only under `debug`.
Messages and blocking reasons use the same pointer notation, and "slide N" in
a message is the finding's `slide_number` (go-slide-creator-pilpn).

**One entry per cause.** Findings with the same code and the same cause are
one entry: `path` and the message are the first finding's, `occurrences`
counts them and `paths` lists each; `evidence.measured` / `allowed` / `text` are lists
in the order of `paths` when they differ per item, as are the budgets in
`remediation.primary.params` (`max_chars: [60, 65, 59]`), and the suggested
patch covers every item, each with its own budget. A blocking finding folds only with findings that say the
same thing about another item (four entries with the same misspelled key); an
advisory also folds across slides and across the text it quotes (six topic
titles). A blocking `TEXT_BELOW_READABLE_MIN` folds only within its slide: text
under its floor is repaired slide by slide against that slide's measurement,
and an entry for two slides had no `slide_number` and `"measured": null`
(go-slide-creator-llxzd). The fit findings that measure a slide's text volume (`BODY_TOO_LONG`,
`SLIDE_TEXT_DENSE`, `TEXT_SIZE_OFF_TARGET`, `TEXT_BELOW_READABLE_MIN`,
`density_exceeded`) are listed under `symptoms` of the `SEMANTIC_PATTERN_DEGRADED`
or `SEMANTIC_DENSITY` finding on the same slide, which becomes an `error` when
one of them blocks: they describe the fallback the slide renders as, and go
when its cause is fixed (go-slide-creator-c2j5b). Such a symptom is named by
its code alone — "trim the bullets to 80 words" is not the remedy for a
summary with one point too many — and a finding at the slide's `takeaway`,
`title` or `source` is never a symptom: it is about that field whatever the
body renders as.

**Caps warn, measurement refuses** (go-slide-creator-evhyx). A text length or
item count over a kind's budget is a warning (`SEMANTIC_DENSITY`,
`SEMANTIC_PATTERN_DEGRADED`), never a refusal: a `regions` heading over 60
characters, a region unit, caption, text body or bullet list, a table region over
its rows and columns, a cycle region label, and an image callout label all warn and
render. A region the pattern behind it cannot draw at all (a KPI count outside
2-4, a stat or KPI value past the card's schema `maxLength`, a risk level off its
scale, a timeline under 3 milestones) is still an error, because the
slide would not compile. Only measured overflow (`TEXT_BELOW_READABLE_MIN`,
`text_trimmed`, `table_rows_truncated`) refuses.

**Remedy.** A finding states its remedy once: the message in the fields of the
spec, `remediation.primary` (`recommended_edit` on a render diagnostic) as an
action and its budgets with no prose and no patch, and `next_tool_call` as the
patch. `patch_verified: true` marks a patch the server applied to the spec and
validated before offering it; a complete patch that does not clear its finding
is not offered. `evidence.action` (the raw surfaces' grading) and the fix's
`hint` are not reported here. The rules, the patches that are tried and the
search for the smallest cut that clears an over-full slide are in
[SEMANTIC_COMPILER.md](SEMANTIC_COMPILER.md#one-remedy-per-finding).

**Waivers.** A storyline finding (`NO_EXECUTIVE_SUMMARY`,
`CLOSING_WITHOUT_NEXT_STEPS`, `TITLE_NOT_ACTION`, `takeaway_missing`) named in
the DeckSpec's `meta.waivers` with a reason becomes an `info` with
`waived: <reason>` and no longer counts toward the score or the gate. A
registered archetype that does not expect a synthesis slide (`sales_pitch`,
`project_roadmap`, `market_analysis`) waives `NO_EXECUTIVE_SUMMARY` by itself.
The result's `waivers[]` records each one as `{code, reason, source, findings}`
(go-slide-creator-oh3qr). An advice code (a rhythm or repetition note, the
template's chrome, a layout or exhibit suggestion: `waivableAdvisoryCodes`) is
silenced instead: it leaves `findings` and the waiver entry counts it; a
blocking finding is never waived through one (go-slide-creator-jbu6e).

**Root causes.** When a slide's pattern, compose envelope or shape grid
carries a `BODY_TOO_LONG` capacity finding and its fields are refused as
`TEXT_BELOW_READABLE_MIN`, the capacity finding is the one blocking finding
for that slide: it is reported at the slide's DeckSpec path with severity
`error`, and the per-field refusals are listed under it as `symptoms[]`
(`evidence.symptoms` in the envelope) instead of as separate errors.

**Remedies in order of what they keep (go-slide-creator-u8orh).** The verified
patch of an over-full slide is the first of these that clears it: one optional
line of one entry, the optional line of every entry of a list (an
`option_matrix` keeps its board and every option without its `detail` lines),
the last entry of a list, and only then the switch to the kind's text layout,
which gives up the visual; the message names that switch as the alternative
when a cut was found. No kind requires a takeaway (`SEMANTIC_TAKEAWAY_REQUIRED`
was removed, go-slide-creator-7m8fu), so removing the slide's takeaway is a
candidate on every kind and a remedy the message may list. A `table-highlight`
(`option_matrix`) capacity finding now reads `… — shorten the option details,
drop them or the slide's takeaway, or use fewer options or criteria` (the `needs about Npt` it opens with is the table's least height:
rows at 4pt of padding, a slim legend, the tag beside its name and no
unworded RAG legend, go-slide-creator-dwha2; a five-row board with one-line
details no longer reaches it on any shipped template), its `evidence.measured.font_pt` is the size the over-full table
shrinks to by its actual shortfall (11.8pt for a board 5pt too tall, where it
read 6.5pt), and option `detail` lines from four options are a finding only
where the table does not fit the measured content area.

### Sort invariant

Every `fit_report` / `findings` array crosses serialization boundaries in the canonical order

  `(action_rank desc, slide_index asc, code asc)`

so `findings[0]` is always the most important fix and the order is deterministic across runs and tools. Implemented by `patterns.SortCanonical`. The invariant is asserted at every gate that emits findings (validate / generate / preview / score / repair) — see `cmd/json2pptx/mcp_response_fingerprint_test.go` for the cross-tool test.

Deck-level findings whose path does not match `/slides/N/...` (slide index extracts to `-1`) sort before slide 0 at equal severity.

## Finding Codes

### `SECTION_NUMBER_SEQUENCE_MISMATCH`

**Action:** `refuse`

**Fix kind:** `provide_value`

**Emitted at:** fit/content preflight (`validate -fit-report`, preview, generate, MCP equivalents)

A section divider contains an authored numeric value in a section-number alias
(`section_number`, `section_no`, `large_number`, or the resolved body fallback)
that contradicts its automatic 1-based position. Leading zeroes are normalized,
so `1` and `01` both satisfy the first divider. Non-numeric labels such as
`PART II` remain valid custom numbering and are not overwritten.

The finding reports `expected`, `actual`, `section_index`, and `slide_index`.
Remove the authored number to let the engine inject it, or change it to the
expected value.

Strict generation refuses this finding. Warn-mode generation instead changes
the authored numeric label to the expected sequence value before rendering and
reports `SECTION_NUMBER_RENUMBERED` with action `info`; custom non-numeric
labels remain untouched.

### `SECTION_NUMBER_RENUMBERED`

**Action:** `info`

**Emitted at:** warn-mode generation when a numeric section number is corrected

The generated deck contains the corrected number. This finding replaces the
corresponding `SECTION_NUMBER_SEQUENCE_MISMATCH` refusal in the generation
response, so callers can distinguish an applied correction from an unresolved
authoring error.

### `INPUT_CONTROL_CHARS_REMOVED`

**Action:** `info`

**Emitted at:** decode time, reported by the fit/content preflight (`validate -fit-report`, preview, generate, MCP equivalents); HTTP `/api/v1/convert` reports it as a `stats.warnings[]` string prefixed with the code

Invisible bidi embedding / override / isolate controls (U+202A–U+202E,
U+2066–U+2069) and byte-order marks (U+FEFF) are removed from every JSON
string value before the deck is decoded. They spoof the reading order of
rendered text, and a bidi control followed by an emoji or symbol and a
combining mark crashed the text shaper (go-slide-creator-7oz3c). One finding
per changed string; `path` is the JSON Pointer of the string value. The
directional marks U+200E / U+200F / U+061C are legitimate in right-to-left
prose and are kept. Remove the characters from the source so it matches the
rendered slide.

### `MISSING_TITLE`

**Action:** `review` (info in the envelope), also for a content-bearing untitled canvas

**Fix kind:** `provide_value`

A content slide has no machine-recognized audience-facing title. For a
`blank-canvas` slide carrying a pattern, shape grid, compose tree, chart,
diagram, image, or other argument content, set the slide-level `headline`.
That field renders as a theme-aware title in a reserved band above the visual.
An empty blank interstitial is exempt. So is a slide on an explicit `layout_id` whose
layout has no title placeholder (an artwork page): the template gives it
nowhere to put one (go-slide-creator-pjtvk). A true blank canvas still takes
a `headline`, except in a template none of whose own layouts has a title placeholder
(specvista-30): its blank canvases are not scored as missing titles.

`SLIDE_NEARLY_EMPTY`'s body word count does not apply to a slide on an explicit
`layout_id` whose only slot is its title (a "Title Only" layout used as designed)
(go-slide-creator-giizb). A `layout_page` slide is judged against the layout it
names (go-slide-creator-7hvey, go-slide-creator-6zkh0): `SLIDE_NEARLY_EMPTY`
does not apply when the layout's text boxes (body, content, subtitle) together
hold fewer than 48 characters (a Blank, a title-only layout, a 25-character
stat box: the page is as full as the layout allows), and `MISSING_TITLE` does
not apply when the layout has no title placeholder, even in a template that has
titled layouts. A raw slide on the same layouts keeps both findings. A finding grouped over several slides ("N like this in
the deck") now lists them: "(slides 3, 5, 6)".

### `PATTERN_UNKNOWN_FIELD`

**Action:** `refuse`
**Pattern:** the slide's pattern
**Fix kind:** `rename_field` (with `did_you_mean`) or `remove_field`
**Emitted at:** pattern input inspection — `validate` / `validate_input` / `generate` / `expand_pattern`

A key in a pattern's `values` / `overrides` / `cell_overrides` is never read by the pattern, so the text written under it never reaches the slide. The check is empirical, not schema-guessing: the raw payload is decoded with the pattern's **own** decoder, re-marshalled, and compared against what the caller wrote. A key is reported only when its content is demonstrably absent from the decoded value, so the tolerated aliases (a KPI cell's `{value, label}` for `{big, small}`, the `"$4.2M | ARR"` string shorthand) never trip it, and an object whose schema declares no properties — a chart's map-form `data`, keyed by series name — is never judged at all.

Keys **inside a cell** count too: `values[0].bogus` on kpi-3up, `values.cells[2].bodySize` on card-grid. Every pattern whose values are a list of cells declares the element as `oneOf{shorthand string, object}`, and the field names live in the object branch; the inspector used to ask the `oneOf` itself, get nothing back, and read that as "free-form — nothing here can be unknown", so a typo inside a cell was dropped in silence and the deck validated clean (go-slide-creator-4cqh). `json2pptx patterns validate` reports the same findings and exits non-zero on them, so a pattern payload cannot be told it is valid while a field of it is being discarded.

`did_you_mean` names a property the caller has **not** already filled, preferring one in the same slide vocabulary (`title` → `role`, `label` → `name`, `columns` → `rows`), one that contains the unknown name (`date` → `date_label`), one within edit distance, and — failing all of those — the single required property still missing. When nothing is close, `fix.params.allowed` carries the property list instead.

```json
{
  "code": "PATTERN_UNKNOWN_FIELD",
  "path": "/slides/0/pattern/values/members/0/title",
  "message": "team-bios: unknown field \"title\" at values.members[0].title is dropped — its content never reaches the slide; did you mean \"role\"?",
  "fix": { "kind": "rename_field", "params": { "path": "/slides/0/pattern/values/members/0/title", "from": "title", "to": "role", "did_you_mean": "role" } },
  "next_tool_call": { "tool": "show_pattern", "args_template": { "name": "team-bios" } },
  "action": "refuse"
}
```

Its shape-level sibling is `invalid_shape`, emitted when the payload's JSON type is one the pattern cannot read at all. Both name the expected shape in schema terms — never a Go type — and carry a copy-ready `example` where one can be derived from what the caller wrote:

```json
{
  "code": "invalid_shape",
  "path": "/slides/0/pattern/values/steps/0",
  "message": "process-flow: values.steps[0] must be an object {label, type?}; got the string \"A\". Example: {\"label\":\"A\"}",
  "fix": { "kind": "reshape_value", "params": { "path": "/slides/0/pattern/values/steps/0", "expected": "object", "got": "string", "example": { "label": "A" } } },
  "action": "refuse"
}
```

A wrapper object around the array a pattern wants is called out by name, because the edit is one unwrap:

```json
{
  "code": "invalid_shape",
  "path": "/slides/0/pattern/values",
  "message": "timeline-horizontal: values must be an array of objects {label, body?, date?, end_date?}, not an object wrapping one; the key \"stops\" is never read — send its value as values directly",
  "fix": { "kind": "reshape_value", "params": { "path": "/slides/0/pattern/values", "expected": "array", "got": "object", "unwrap_key": "stops", "items": 3 } },
  "action": "refuse"
}
```

### `TEXT_OVER_IMAGE_UNVERIFIED`

**Action:** `info` for three lines that fit, `review` for wrapping in a one-line box; `shrink_or_split` when the measured title needs shortening
**Fix kind:** `provide_value`
**Emitted at:** preflight (validate / preview / score)

A slide sets `background.image` (or `background.url`) with no `background.overlay`, and puts text on it. The contrast pass reads a **solid** background fill — `extractLayoutBackgroundColor` parses `<p:bg><p:bgPr><a:solidFill>` — so an image background is invisible to it: a photo has no single colour to compute a ratio against. The template's own title colour then lands wherever the picture happens to be dark or light, and nothing reports it.

At render time, text over an authored native picture whose pixels no single theme ink reads across gets a translucent theme-colour panel between the picture and the text instead of a warning: the finding is then `info` with `fix.params.scrim_color` and `scrim_alpha`. Only a picture no panel calms stays a `shrink_or_split` warning. Text over a layout's own picture artwork (a group of layout shapes) is judged against the sampled art tone, and a title placeholder is left alone.

The finding is advisory because only the author knows whether the photo is uniform under the text. Silent slides: a picture-only slide (no text), and a slide that has already opted out with `contrast_check: false`.

```json
{
  "path": "/slides/1/background",
  "code": "TEXT_OVER_IMAGE_UNVERIFIED",
  "message": "slide 2 puts text on a background image with no overlay — a photo has no single colour, so the contrast pass cannot check the text against it and the template's own title colour may land on a dark part of the picture",
  "fix": { "kind": "provide_value", "params": { "path": "/slides/1/background/overlay", "value": { "color": "dk1", "alpha": 0.45 }, "hint": "add a scrim over the photo; the contrast pass then judges the text against the scrim colour" } },
  "action": "review"
}
```

The same code (path `/slides/N/background`, fix `provide_value` of a solid `background.color`) is also emitted, as an `info` finding judged **once per deck** (the first slide that uses such a layout; the message names every such layout, `fix.params.also_slides` the other slides; its fix is "set a plain layout": `layout` on those slides or `meta.layout_map`, go-slide-creator-49v2s, go-slide-creator-y5u85), when the slide's **layout** paints a gradient, picture or other non-solid background (or a `<p:bgRef>` into a non-solid theme fill style) and the slide sets no background of its own. The layout then has no single canvas colour, so the contrast pass makes no swap against it and never falls back to the master's colour. Solid `<p:bgPr>` fills and `<p:bgRef idx="1001">` (the first, solid theme fill style) resolve normally, read through the slide master's `<p:clrMap>` and the layout's `<p:clrMapOvr>`.

**Text over a native picture.** Populated text whose placeholder overlaps an authored picture frame (a title on a full-bleed picture layout) is no longer left to the template's own ink. Generation reads the pixels under the text frame (cover crop or contain, as placed) and judges the text against their mean colour like any author-chosen background: the contrast pass snaps to the template palette (`lt1` / `dk2` / `dk1`), recorded as a contrast swap, and no finding is left when one ink clears the large-text bar against both the darkest and the lightest tenth of those pixels. When no single ink does (a photo dark on one side and light on the other under the text) the finding is `shrink_or_split` (severity `warning`) and the text keeps its colour: move the text, pick a layout with a text panel, or crop the photo. A picture whose pixels cannot be read (SVG, unreadable file) keeps the `review` finding. Preflight (`validate`) cannot read pixels and still reports the overlap at `review`.

With an overlay present, the scrim decides the text's background: at `alpha` ≥ 0.35 the contrast pass judges the text against the scrim colour rather than falling back to the layout's fill.

### `IMAGE_ASSET_UNAVAILABLE`

**Action:** `refuse`
**Fix kind:** `provide_value`
**Emitted at:** render (generate / render_deck_spec / score_deck / auto_repair)

An authored picture reached generation but could not be embedded, so its frame renders empty: the file is missing, outside the allowed image roots (`ALLOWED_IMAGE_PATHS`), unreadable, or its bytes carry no recognised image signature (PNG, JPEG, GIF, BMP, TIFF, WebP raster magic, or an `<svg` root for `.svg`), or the raster does not decode as a PNG or JPEG (a BMP or WebP, a truncated or header-only file, a zero-sized one, or one above 100 megapixels). It covers pattern images (`image_case` / `image-text-split`, headshots, …), `shape_grid` image cells at any nesting depth (`cells[].grid`), content `image_value` pictures and slide background images. The path names the field the author wrote — `/slides/0/pattern/values/image`, not the expanded grid cell.

It is refuse-class: `deterministic_ready` is false and the quality gate fails, so a deck that still holds a stand-in is a draft. Unlike a missing file (an `IMAGE_PATH` input error before anything is written) the deck IS written, so `success` stays true; the result must not read as clean, so the CLI `generate` summary and report carry `deterministic_ready: false` with `deterministic_blocking_reasons` (`PLACEHOLDER_IMAGE at <path>`), `quality.issues` names the blocking finding, and stderr logs `deck is not final` (also with `--partial` and every `--strict-fit` mode). Raw preflight (`validate -fit-report`, `validate_input`) refuses it before render.

The path is the authored field where one exists: a raw content image is `/slides/N/content/M/image_value`, a `shape_grid` image cell `/slides/N/shape_grid/rows/R/cells/C/image`, a pattern picture `/slides/N/pattern/values/image/path`. The DeckSpec tools address the slide that compiled to it (`/slides/N`) because a kind's picture is one field of a compiled slide; `score_deck` and `generate_presentation` on a stored `deck_id` report the compiled deck's own pointer. Replace the value with a real image sized to the box aspect that `examine_template` reports for the picture placeholder (`aspect_ratio`, `image_px` at 150 dpi) or that the `layout_page` slot listing shows (`picture 1.78:1, 2000x1125 px`).

```json
{
  "path": "/slides/0/pattern/values/image",
  "code": "IMAGE_ASSET_UNAVAILABLE",
  "message": "shape_grid image \"/abs/screens/dashboard.png\" could not be embedded (file content is not a recognised image format); the frame renders empty",
  "fix": { "kind": "provide_value", "params": { "path": "/slides/0/pattern/values/image", "hint": "supply an existing image file (relative paths resolve against base_dir) or a reachable http(s) url, or remove the image field" } },
  "action": "refuse"
}
```

### `PLACEHOLDER_IMAGE`

**Action:** `refuse`
**Fix kind:** `provide_value`
**Emitted at:** raw preflight (`validate -fit-report`, MCP `validate_input`, `generate` with a fit report), render (generate / render_deck_spec / score_deck) and `validate_deck_spec` / `semantic validate`

A picture was written as `placeholder:<name>` (for example `placeholder:photo`; the name is lower-case letters, digits and hyphens, up to 24) wherever a picture path is accepted: a DeckSpec `image` field (string or `{path}`), a `layout_page` picture slot, a pattern image (`image_case`, `image-text-split`, ...), a content `image_value.path`, or a `shape_grid` image cell. The engine draws a neutral wireframe picture (the template's `lt2` field and `dk2` strokes, two diagonals, a sun-and-mountains glyph and the word PLACEHOLDER) at the exact size of the box, so cover never crops it and `IMAGE_HEAVY_CROP` does not fire. No file is read and nothing is fetched. A malformed value (`placeholder:Not A Name`) is `IMAGE_PATH` at validation and `IMAGE_ASSET_UNAVAILABLE` at render. It is not accepted as a slide background: `placeholder:photo` there is refused as `BACKGROUND_IMAGE_PATH` with its own message.

It is refuse-class: `deterministic_ready` is false and the quality gate fails, exactly like a missing asset, so a deck that still holds a stand-in is a draft. The path is the authored field. Replace the value with a real image sized to the box aspect that `examine_template` reports for the picture placeholder (`aspect_ratio`, `image_px` at 150 dpi) or that the `layout_page` slot listing shows (`picture 1.78:1, 2000x1125 px`).

```json
{
  "path": "/slides/0/slots/image",
  "code": "PLACEHOLDER_IMAGE",
  "message": "picture \"placeholder:photo\" is a placeholder stand-in drawn at the box size; it must be replaced with a real image before the deck ships",
  "fix": { "kind": "provide_value", "params": { "path": "/slides/0/slots/image", "hint": "replace the placeholder value with a real image path, url or <pack>:<name> (list_assets), sized to the box aspect shown in examine_template" } },
  "action": "refuse"
}
```

### `IMAGE_HEAVY_CROP`

**Action:** `review`
**Fix kind:** `provide_value`
**Emitted at:** render (generate / render_deck_spec / score_deck)

A content `image_value` placed with **cover** — `fit: "cover"`, or no `fit` in a genuine picture placeholder — whose frame aspect differs so much from the picture that more than 30% of its width or height is cropped away. `fix.params.discarded_pct` is the share lost on the worse axis. A portrait photo cover-cropped into a wide frame keeps a horizontal band of the subject (go-slide-creator-dk5sk).

When an image pack is installed, `fix.params.alternatives` lists up to three `{ref, discard_pct}` pack images that crop less in this frame (same ranking as `list_assets` with `aspect`). When the frame is full-bleed (at least 90% of the slide width or height) `fit: "contain"` would letterbox a band, so `fix.params.value` is omitted, `fix.params.path` is the `image_value` itself, and the repair is a picture or crop of the frame's aspect (go-slide-creator-h5zc7).

With no `fit`, an image in a **body / content** placeholder (every template without a picture layout) is never cropped: it is scaled to fit the placeholder whole and anchored to its top-left corner, so this finding does not fire there.

```json
{
  "path": "/slides/4/content/1",
  "code": "IMAGE_HEAVY_CROP",
  "message": "image in placeholder \"image\": the picture placeholder's default cover fit crops away 63% of the picture to fill the frame",
  "fix": { "kind": "provide_value", "params": { "path": "/slides/4/content/1/image_value/fit", "value": "contain", "discarded_pct": 63, "hint": "use fit contain to keep the whole picture, or supply a crop whose aspect matches the frame" } },
  "action": "review"
}
```

### `PLACEHOLDER_UNFILLED`

**Action:** `review`
**Fix kind:** `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

The slide's layout has a picture, chart, table, media, clip-art or diagram placeholder that no content item fills (one image supplied for a two-picture layout). The slot is dropped from the slide: the layout's prompt text ("Click icon to add picture") never ships and nothing draws an empty frame, but that part of the slide is blank. `fix.params` names the `placeholder` and its `type`; supply content for the slot or pick a layout with fewer such slots (go-slide-creator-rlzgv).

**One finding per slide and slot kind, also at validate time (go-slide-creator-g5v2f).** A four-picture layout given one photo reports `3 of 4 pic placeholders` once, not three times: `fix.params` carries `placeholder` (first), `placeholders` (all, when several), `unfilled`, `slots` (how many the layout has), `area_pct` (the share of the slide the empty frames cover) and `large` (true from 25% of the slide: a blank half, not a spare frame). `validate --fit-report` / `validate_input(fit_report)` raise it from the layout's slots against the slide's content items, before any render (`fitfindings.CollectUnfilledSlotFindings`); the render-time finding has the same message and path, so the two are one finding. When the template has sibling layouts of the same canonical type that carry the slide with exactly the slots it fills, the fix is the executable `swap_layout` (`params.layout_id` = the closest layout, `params.candidates`, at most three); otherwise advisory `review`. The action stays `review`: dropping a slot is a legitimate text-only choice, so it never blocks generation. A picture slot the slide did not ask for (`title` / `closing` kinds, layout-bound kinds) stays silent.

```json
{
  "path": "/slides/2",
  "code": "PLACEHOLDER_UNFILLED",
  "message": "slide 3: the layout's pic placeholder \"Picture Placeholder 12\" has no content and was dropped, leaving that part of the slide empty",
  "fix": { "kind": "review", "params": { "placeholder": "Picture Placeholder 12", "type": "pic", "hint": "supply content for the slot, or pick a layout with fewer picture / chart / table slots" } },
  "action": "review"
}
```

### `STICKER_DROPPED`

**Action:** `review`
**Fix kind:** `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

The slide's `sticker` (the short status tag drawn above the title) does not fit: the layout's title starts at or near the top edge, so there is no band above it inside the template's safe area, or the tag would start left of the title. The deck still renders; the sticker is left out and the title is not moved (before, one such slide failed the whole deck with `GENERATION_FAILED` and no file was written, go-slide-creator-8vuc3). `fix.params.path` names the field to remove. Fix: remove the sticker, state the status in the title or eyebrow, or choose a layout with room above the title.

```json
{
  "path": "/slides/1",
  "code": "STICKER_DROPPED",
  "message": "slide 2: sticker \"Preliminary\" does not fit above the layout's title and was omitted",
  "fix": { "kind": "review", "params": { "path": "/slides/1/sticker", "hint": "remove the sticker, state the status in the title or eyebrow, or pick a layout with room above the title" } },
  "action": "review"
}
```

### `OVERLAY_TARGET_CROPPED`

**Action:** `review`
**Fix kind:** `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

A slide overlay endpoint uses `anchor_image` to target a point on a `shape_grid` image cell's source picture, and the cover crop of that cell's frame trims the point away (a 1600×900 screenshot cover-filled into a square shows only source x 0.219–0.781). The engine never points the overlay at a different part of the picture: an `arrow` / `line` is omitted, a `callout` keeps its label (wording unchanged) without its leader, and a `badge` is placed at the nearest visible picture edge. `fix.params.visible_x` / `visible_y` give the source interval the frame shows (go-slide-creator-kkc5t).

Fix: set the image cell's `image.fit` to `"contain"` (the whole picture stays visible), give the cell a frame closer to the picture's aspect, or move the target inside the visible interval.

On the DeckSpec path the finding is addressed to the callout that was authored: an `image_case` callout the crop hides reports at `slides[i].callouts[j]` (fix: `image.fit: "contain"`, or move the callout's `x` / `y`).

```json
{
  "path": "/slides/2/overlays/0/to/anchor_image",
  "code": "OVERLAY_TARGET_CROPPED",
  "message": "overlay 0: image target (0.080, 0.200) on shape_grid image cell [0,0] is cropped away — the frame shows source x 0.219–0.781, y 0.000–1.000; the leader was omitted; the label is kept",
  "fix": { "kind": "review", "params": { "path": "/slides/2/overlays/0/to/anchor_image", "visible_x": [0.21875, 0.78125], "visible_y": [0, 1], "hint": "set the image cell's image.fit to \"contain\" to keep the whole picture, give the cell a frame closer to the picture's aspect, or move the target inside the visible interval" } },
  "action": "review"
}
```

### `CHROME_OVER_IMAGE`

**Action:** `info`
**Fix kind:** `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

An inserted content picture reaches into the footer band (typically a full-bleed picture layout such as a designer template's Title Only). Chrome text colour is resolved against the layout background, so the engine samples the photo's own pixels under the footer slots (go-slide-creator-ruub9): when the layout's footer ink (or a theme text colour) clears WCAG AA against their mean and keeps 3:1 against the lightest or darkest tenth, the footer text and page number are drawn in it and no finding is emitted. Only when no ink clears the photo, or its pixels cannot be read (SVG pictures, grid images), the engine omits the footer text, page number and date on that slide — as it does on title and closing slides — instead of drawing them unverified (go-slide-creator-3bph8). A picture that stays above the footer band keeps the chrome.

```json
{
  "path": "/slides/4",
  "slide_number": 5,
  "debug": { "locator": "/slides/4/chrome" },
  "code": "CHROME_OVER_IMAGE",
  "message": "slide 5: footer text / page number omitted because a picture covers the footer band and their contrast against the photo cannot be verified",
  "fix": { "kind": "review", "params": { "hint": "accept the omission on a full-bleed photo slide, or use a layout whose picture frame stops above the footer band" } },
  "action": "info"
}
```

The same protection uses the final placed frame for raster and SVG grid
images (native SVG and PNG fallback). A contained image above the footer
keeps chrome; an image covering the footer band suppresses it. Full-slide
image heroes carry authored source/takeaway text inside their scrim.

### `CONTENT_OVER_CHROME`

**Action:** `review`
**Fix kind:** `set_max_height_pct` (executable, when a height cap clears the artwork) or `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

Drawn content on the finished slide — a pattern's or `shape_grid`'s shapes, a table, a picture — crosses artwork the layout or master draws (a logo tab, an edge stripe, a header or footer band) or the top of the footer chrome, by more than 0.05in on both axes (go-slide-creator-jw11a). The content frame already keeps drawn content out of the artwork, so this fires on what the frame could not prevent: a `shape_grid` with explicit `bounds`, a frame the template profile misread, a table taller than its row budget. One finding per slide, for the largest crossing; content wholly inside a panel the layout draws, a full-bleed picture over the footer (`CHROME_OVER_IMAGE`) and a `Sticker` are not reported. Populated placeholders that carry a frame of their own on the slide, titles and subtitles included, are judged too (a title box running under the logo at the top right, go-slide-creator-ey0g9); a title is no longer slid into a content column a quarter of the canvas or more from its own edge, which is what pushed it under the logo on tiled native layouts.

**Busy layout** (go-slide-creator-vp9ll). A content slide on a layout whose artwork is spread over the page (cut-out figures and brush strokes in every corner: picture and picture-filled shapes covering a quarter of the slide; or a background picture whose content area, the middle 80% by rows 15% to 55%, is at least 45% off its commonest colour and 5% edge) has no clear region the frame could keep content out of: the frame reserves side stripes and footer blocks, not scattered art. It is reported once per deck, at path `/slides`, with `fix.params.layout` naming the layout and `chrome` set to `background artwork spread over the page`; the fix is `review`: use a plainer layout of the same template for content slides. The layout picker already ranks a busy layout after a plain one for the same content role. Cover, section and closing layouts are not reported (art there is the design), and a flat or gradient background, or art confined to the edges (a logo block, a footer band), is not busy. A picture is also busy when it is a photograph: a picture behind the page (the background fill, or a picture shape over 60% of the slide on the layout or its master) whose luminance, after a row-plus-column fit, deviates 24 or more with at least 6 tone bins of 16 occupied (a soft photo has no edges for the first measure; a flat, two-tone or gradient brand background does not reach it). A master picture under a layout panel that is at least half opaque is not counted. When the layout's pictures and picture-filled shapes leave a rectangle of the content frame free that keeps at least 55% of the frame (aspect 0.8 to 6), the content frame becomes that rectangle and the finding is not raised; a slide that does not fit the carved frame (generation refuses it, or a blocking finding names it) falls back to the full frame. Otherwise the frame stays and the content sits on a scrim: one body panel in the layout's page colour (88% opacity, no outline, below every shape of the slide) covering the content frame and the takeaway band and source line when present, plus 0.1in; the title box gets a panel of its own whenever art crosses it by 0.1in or more (picture-filled freeforms count by their bounding box), also under a carved frame, and a carved frame's takeaway and source bands get one when art crosses them and the finding is `info` with the message "content sits on a scrim over background artwork" (same code, path and `fix.params`, `fix.kind` `review`). A slide with a background of its own and the cover, section and closing layouts get no panel. The finding also covers a blank-title / title-only layout (a synthesized `Blank + Title` carries its base layout's art). `fix.params`: `shape` (the element), `chrome` (the artwork), `overlap_in`, `hint`, and `max_height_pct` when capping the pattern's height clears the artwork and leaves at least half the content frame (`repair_slide` applies it; artwork beside the content gets `review`, no cap); with explicit bounds the fix is `review` — move the bounds inside the content area. Composition fault: 25 points, counted toward the problem-slide share.

```json
{
  "path": "/slides/4",
  "code": "CONTENT_OVER_CHROME",
  "message": "slide 5: shape \"Exhibit row\" crosses the template's artwork \"Picture 15\" by 1.69in; move the content inside the content area (a raw shape_grid: its bounds), or use a layout whose artwork leaves the area free",
  "fix": { "kind": "review", "params": { "shape": "shape \"Exhibit row\"", "chrome": "artwork \"Picture 15\"", "overlap_in": 1.69 } },
  "action": "review"
}
```

**Pictures are measured by their ink** (go-slide-creator-1qvx4). A layout or master picture (a logo exported with a transparent margin) counts only where its pixels are: the bounding box of the non-transparent part of its PNG or SVG. Content that stops short of the visible logo raises nothing; content over the logo still does. A rotated, flipped or cropped picture, or one whose image cannot be read, keeps its frame.

### `CHROME_TRUNCATED`

**Action:** `review`
**Fix kind:** `rewrite_field` (advisory)
**Emitted at:** preflight (validate / validate_input / validate_deck_spec / score_deck) and render (generate / render_deck_spec), as one finding

The left footer line — `chrome.confidentiality`, `project_code`, `client_name`, `footer_date`, an enabled `footer.left_text` and any `section_crumb` — is one line of text in the template's footer slot (the footer placeholder, short of the page number and of any template artwork in the band; where the layout declares a date placeholder the date is separate and the line is measured against the footer placeholder without it; a template declaring no footer placeholders keeps the engine footer, from the date slot across the footer slot, with the date in an engine-drawn box of its own at the right end of that span, so the line is measured without it). The line is measured with the theme body font at the 8pt footer floor against the slot of every slide that carries it. It used to be ellipsized from the right, so a proposal rendered "Confidential — Project Falcon | Meridian Capital…" on every slide, the date gone and the client's name cut, with no finding (go-slide-creator-m2tlt).

A line that does not fit now gives up fields by priority before anything is cut:

1. `project_code` (the title slide carries the project name);
2. `footer_date`;
3. only then an ellipsis, on the slides where the remaining line is still too wide.

Where the layout has its own footer placeholder and it is tall enough for two lines at 8pt, the line wraps before any field is dropped or cut: up to three lines, the box growing by at most one line about its centre (a narrow rail slot, go-slide-creator-xf18a). `max_chars` is still the one-line budget.

The confidentiality marking, the client name and `footer.left_text` are never dropped. The decision is made **per footer slot**: every slide whose slot has the same width drops the same fields, so the content slides of a deck read alike even when a section crumb makes some lines longer; a layout with a narrower slot (a section divider beside its artwork) decides for itself and does not cost the other slides their project code. Each distinct outcome is one deck-level finding — usually exactly one.

`path` is `/chrome` (`/meta/chrome` on a DeckSpec), or `/footer/left_text` for a legacy footer with no `chrome` block, which has nothing to drop and is reported when it is cut. `fix.params`:

| Param | Meaning |
|---|---|
| `dropped` | Fields removed, in drop order (`["project_code"]`, `["project_code","footer_date"]`); absent when nothing could be dropped |
| `truncated` | `true` when the line is still cut with an ellipsis on these slides |
| `max_chars` | How many characters of the full line fit the slot at 8pt (the tightest of these slides) |
| `line_chars` | Length of that full line |
| `slides` | 1-based slides sharing the slot |

Preflight reads the slot from the template file the way generation does, so validation predicts the finding the render reports and the two collapse into one.

**Score (go-slide-creator-qhgm8).** The finding belongs to no slide, and `score_deck` / `json2pptx score` used to drop every finding whose path is not under `/slides/N`: the deck was scored as if the footer were whole. It is now listed in `deck_findings[]` — `{code, severity, message, fix, class, path, slides, points}`, with `slides` the 0-based `per_slide` indices it names — costs its review weight (5 points) **once** on `overall_score`, and is counted in `summary.top_codes`. It is not copied onto each slide: one footer line cut on twelve slides is one fact about the deck, and twelve slide findings would make every slide a problem slide and fail `max_problem_slides_pct` on a single advisory. The same holds for any other finding with a deck-level path (a template synthesis note, `RENDER_EVIDENCE_INCOMPLETE`, which costs its 25 points there); a finding with a deck-level path that names exactly one slide in `fix.params.slides` is charged to that slide's `per_slide` entry instead. The `quality` block of `render_deck_spec` / `semantic render` takes the same deduction, so a deck with a cut footer no longer reads 100. With `slide_indices`, `score_deck` renders only the chosen slides, renumbered from 1; the render-side footer finding of that subset would cite those numbers and not fold into the preflight one, so it is dropped and the preflight finding — measured on the whole deck, in the deck's own numbering — is kept when it names a scored slide.

```json
{
  "path": "/chrome",
  "code": "CHROME_TRUNCATED",
  "message": "footer line \"Confidential — Project Falcon | Meridian Capital Partners | October 2026\" is 72 characters but the template's footer slot holds 56 at 8pt on slides 2-12: project_code was dropped there so the rest renders in full; shorten the footer fields to 56 characters, or remove the field you can spare",
  "fix": { "kind": "rewrite_field", "params": { "path": "/chrome", "dropped": ["project_code"], "truncated": false, "max_chars": 56, "line_chars": 72, "slides": [2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12] } },
  "action": "review"
}
```

Remedy: shorten the fields until the line is at most `max_chars` characters and everything renders again; or choose what goes yourself by removing the field you can spare; or accept the drop.

### `LAYOUT_TEXT_DUPLICATED`

**Action:** `info`
**Fix kind:** `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

A text content block repeats a text the slide's layout already prints (go-slide-creator-pew5q): a closing layout whose static text box reads `corp.com` while the slide's subtitle also says `corp.com`, so the page shows it twice. The comparison is against the non-placeholder text shapes of the layout and of the master it shows, folded for case and whitespace; a slide keeps only a layout's placeholder shapes, so the static text never appears on the slide to be compared. The block is drawn anyway. `fix.params` carries `placeholder_id`, `layout_id`, `text` and a `hint` (clear the block). The same equality on `footer.left_text` is resolved without a finding: the footer line is not drawn a second time (a generation warning says so). A title-slide `byline` that states a date the cover layout already prints (`March 2026` baked into the artwork; `15 March 2026` and `March 15, 2026` match it, matched by month and year) is resolved the same way: that date is left out of the byline (`Jane Doe | 15 March 2026` becomes `Jane Doe`), the finding's `path` is the slide's `/byline` and `text` is the date (go-slide-creator-4gpoz).

```json
{
  "path": "/slides/1/content/1",
  "code": "LAYOUT_TEXT_DUPLICATED",
  "message": "slide 2: \"corp.com\" is already printed by layout \"slideLayout72\", so it shows twice",
  "fix": { "kind": "review", "params": { "placeholder_id": "subtitle", "layout_id": "slideLayout72", "text": "corp.com", "hint": "clear this content block so the layout's own text is the only copy" } },
  "action": "info"
}
```

### `TITLE_FRAGMENTED`

A sentence on a narrow title rail breaks into many short lines. A short
stack can be intentional. For a longer headline, compare a wider native
title layout using the same wording and inspect the rendered body and
source again. On a slide whose rail layout you pinned the engine will not move it: the finding is then a `warning` and its message and `fix.params.suggested_layout_id` name the wider layout that holds the headline in two lines (the repair adds it as `layout`). On an unpinned slide the engine moves the headline itself. `list_slide_kinds` states a rail template's two-line budget on its top-title layouts (a longer headline moves off the rail), not the rail's stacked-line capacity.
The slide loses 15 points. This advisory stays outside the problem-slide share.

### `SUBTITLE_WRAPS`

**Action:** `info`
**Fix kind:** `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

A title-slide or closing subtitle still needs more than one line after the engine widened its placeholder to the title's width (same left edge) and joined date tokens ("15 November 2026") with non-breaking spaces so a wrap never strands the year (go-slide-creator-9bmaz). The cover and the closer are the first and last thing the reader sees; keep the dateline to one line.

```json
{
  "path": "/slides/0/content/1",
  "code": "SUBTITLE_WRAPS",
  "message": "slide 1: subtitle needs 2 lines at 24pt even at the title's width; shorten the subtitle to one line (about 35 characters), e.g. \"Proposal to the Executive Committee\", or move the rest into the body",
  "fix": { "kind": "review", "params": { "path": "/slides/0/content/1", "max_chars": 35, "fits_on_one_line": "Proposal to the Executive Committee", "hint": "shorten the subtitle to one line (about 35 characters), e.g. \"Proposal to the Executive Committee\", or move the rest into the body" } },
  "action": "info"
}
```

The finding states the size and width it measured: a renderer that shrinks text to its box (LibreOffice honours `normAutofit` on open; PowerPoint applies it on edit) can show the subtitle on one line even so, which is why it is an `info` that costs nothing and carries the concrete one-line wording (`fix.params.max_chars`, `fits_on_one_line`) instead of only the fact that it wraps (go-slide-creator-y5u85).

### `COVER_BYLINE_NOT_PLACED`

**Action:** `review`
**Fix kind:** `review`
**Emitted at:** render (generate / render_deck_spec / score_deck)

A title-slide `byline` could not be set clear of the layout (go-slide-creator-4gpoz). The engine puts the byline in the layout's byline slot, else in a text box under the subtitle, and moves it clear of a wrapped subtitle and of the layout's other text placeholders. `fix.params.cause` says what happened: `no_room_below_subtitle` (no space under the subtitle before the bottom margin) and `overprints_sibling` (the text box would overprint another text placeholder) both drop the byline; `overprints_subtitle` keeps the layout's byline slot in place under a wrapped subtitle it has no room to move below, so the two overprint. Fix: shorten the subtitle, put the byline text into the subtitle, or choose a title layout with room for a byline.

```json
{
  "path": "/slides/0/byline",
  "code": "COVER_BYLINE_NOT_PLACED",
  "message": "slide 1: cover byline not placed: there is no room below the subtitle, so the byline was dropped",
  "fix": { "kind": "review", "params": { "path": "/slides/0/byline", "cause": "no_room_below_subtitle", "hint": "shorten the subtitle, move the byline text into the subtitle, or choose a title layout with room for a byline" } },
  "action": "review"
}
```

### `COMPARISON_PREFER_PATTERN`

**Action:** `info`
**Fix kind:** `swap_pattern` (`params: {from, to, alternatives, layout_id}`)
**Emitted at:** preflight (validate / preview / score)

A slide sets `slide_type: "comparison"`. It renders on the template's Two Content layout: `body` and `body_2` bullet lists, the first bullet of each promoted to a bold column header (the option names) — but no divider, connector or verdict row, so it reads close to a plain two-column slide (go-slide-creator-gndpw). The named patterns are the designed comparison: `comparison-2col` for options side by side, `before-after` for a change of state.

```json
{
  "path": "/slides/9/slide_type",
  "code": "COMPARISON_PREFER_PATTERN",
  "message": "slide 10: slide_type \"comparison\" renders two plain bullet columns under bold option headers; the comparison-2col (or before-after) pattern draws a designed comparison",
  "fix": { "kind": "swap_pattern", "params": { "from": "slide_type:comparison", "to": "comparison-2col", "alternatives": ["before-after"], "layout_id": "blank-title" } },
  "action": "info"
}
```

### `placeholder_overflow`

**Action:** `shrink_or_split`
**Pattern:** `placeholder`
**Fix kind:** `reduce_text`

Text in a body or content placeholder overflows its frame. Emitted only when all three conditions hold simultaneously:

1. **Significant overshoot** — measured height exceeds frame height by >15% (the `overflowThreshold` constant filters measurement noise).
2. **No autofit** — the placeholder's OOXML autofit mode is `noAutofit` or absent. When `normAutofit` or `spAutoFit` is active, PowerPoint auto-shrinks text, so the finding is suppressed.
3. **Unfixable at min scale** — even at the minimum autofit font scale, `textfit.Calculate` still reports overflow. If hypothetically adding normAutofit would fix it, the finding is not emitted.

```json
{
  "pattern": "placeholder",
  "path": "/slides/0/content/body",
  "code": "placeholder_overflow",
  "message": "text overflows placeholder by 42% (360pt frame, autofit=none); overflow persists at minimum font scale",
  "fix": { "kind": "reduce_text" },
  "action": "shrink_or_split",
  "measured": { "width_emu": 7772400, "height_emu": 6515100 },
  "allowed": { "width_emu": 7772400, "height_emu": 4572000 },
  "overflow_ratio": 1.42
}
```

**Unbreakable word (go-slide-creator-9fgdk).** A word is never broken inside, for any placeholder. Generation shrinks a title, body or label whose widest word is wider than its line (inside the layout shape's own text rectangle: a SWOT circle holds text in the square inscribed in it; and inside the paragraph's `marL`/`marR`) until the word fits, down to the autofit floor (60% by default). A word that still does not fit at the floor emits `placeholder_overflow` with `action: shrink_or_split`, `fix.kind: reduce_text`, `fix.params: {word, min_font_pt}` and the message "the word ... is wider than its ... placeholder even at ...pt and breaks inside"; shorten the word or use a wider layout. The size is written into the runs (a bare `normAutofit` scale is re-shrunk by LibreOffice by height alone), and the title line-balancing margin is skipped when it would squeeze a line below the widest word.

### `title_wraps`

**Action:** `info` for the pre-flight notice, `shrink_or_split` (an error) when the measured title only fits below the comfort size
**Pattern:** `placeholder`
**Fix kind:** `review` for a fitting section title, otherwise `shorten_title`

An ordinary two-line title in a box tall enough for it produces no finding. The informational finding is reserved for three or more lines that still fit; a title wrapping inside a one-line box needs review. This keeps normal action titles from consuming the per-slide finding budget ahead of substantive contrast or fit findings. The budget itself ranks `refuse` above `shrink_or_split`, `review`, and `info` before truncating.

Titles are never ellipsized by the generator. A wrap notice describes the lines at the template font, not lost text; measured fit decides whether shortening is required.

The wrap notice measures at the size generation actually writes: the template title size times the measured autofit scale baked into the run (a 44pt title that fits at 90% renders at 39pt: baked sizes are rounded down to a whole point). Measuring at the unscaled template size reported titles that render on one line as wrapping — 22 of 28 slides on `sovereign-ai-strategy` / midnight-blue (go-slide-creator-fabz4). The one-line threshold is rounded, not truncated, so an exactly-one-line 48pt title is not reported. On content slides a title that renders on three or more lines is reported as `TITLE_TOO_LONG` instead.

**Measured escalation (go-slide-creator-vjwn).** Titles are also measured against the resolved title placeholder with the template's inherited title style (master size, all-caps, line spacing; canonical `layout_id`s such as `"content"` are resolved) using exact glyph widths — the same measurement the generator applies at render time. When the title only fits below the comfort size (80% of the template title size, capped at 32pt for large display titles) or only with reduced line spacing, `title_wraps` is emitted with `action: shrink_or_split`, `fix.kind: shorten_title` and `fix.params: {current_chars, max_chars, fit_scale_pct}` (`max_chars` = longest prefix that fits at the comfort size). When it cannot fit at all, `TITLE_OVERFLOW` is emitted instead. `validate` and the generate `quality` score use the same verdict, and they now say it in the same words: the validate-time diagnostic is the very same finding converted to a diagnostic, carrying the identical code (`title_wraps` / `TITLE_OVERFLOW`), path and message, so the findings envelope collapses the two into one entry instead of reporting one wrapped title twice under two codes (`max_length` no longer appears for titles). The measured verdict is now the **only** title-length rule:

- The 60-character score fallback is gone. An unmeasurable title scores clean rather than against a number nothing renders; `HEADLINE_TOO_LONG` (12 words) is the fallback lint for that case, and it stands down for any title the measurement covered.
- The `max_chars` reported for a **title** placeholder (`validate_input` / `generate -dry-run` `slides[].placeholders[]`, discovery `layout_summaries[]` / `layouts[]`, `examine_template` `report.json`) is the **measured capacity at the comfort size** for the resolved font, not the geometric area estimate. The estimate said 29 characters for a Blank+Title box that renders ~100, so agents aimed at a target no slide ever used (go-slide-creator-jcph). The number is a property of the box, not of the current text: `len(title) <= max_chars` now means exactly "no title finding".
- `fix.params.max_chars` on a flagged title stays the longest word-prefix of *that* title which fits, so it is a shortening target that is guaranteed to fit and is never above the placeholder's capacity in practice.

**One title size per layout family (go-slide-creator-0amle).** Content titles that share a layout title size are one family. When any title of a family shrinks or wraps, generation sets every title of the family at the smallest size any of them was fitted to (never below the floor), so a deck does not run 30pt, 33pt and 39pt titles on one layout. Rail titles and titles with an authored `font_size` stay out. A title held in a short box by overlap instead of wrapping joins its family at that size (go-slide-creator-32fzf).

**Titles stay clear of template artwork (go-slide-creator-32fzf).** On a content layout the title box is clipped off a full-width band behind it that ends in its lower half, off small marks at its top and off shapes that rise into its lower half, unless that would leave less than 400000 EMU or half the box; `validate` measures the clipped box. The running label and eyebrow move down under artwork at the top of the title box, leaving 4pt. A title whose template states no inherited size is written with the layout or master run size. `validate` measures the same family size, so the `title_wraps` notice and `TITLE_TOO_LONG` line count use the size generation writes. Titles never block: this only chooses a common size.

The measurement no longer requires an explicit `layout_id`. A slide that gives only `slide_type` — or a compiled DeckSpec slide, which never carries a `layout_id` — is measured against the layout **the heuristic selector will actually pick**, resolved in deck order with the same running context generation uses. Before this the same 112-character title produced the measured verdict with `layout_id: "content"` and the legacy `title too long (112 chars, max 60)` with `slide_type: "content"`, scoring 85 and 70 for the same deck; on the DeckSpec path — the one `get_started` recommends — no title was measured at all (go-slide-creator-t64e). Placeholder-existence validation still uses the author's own `layout_id`: the generator auto-maps placeholder IDs, so validating against a predicted layout would invent `placeholder_not_found` errors.

```json
{
  "pattern": "placeholder",
  "path": "/slides/1/content/title",
  "code": "title_wraps",
  "message": "title wraps to multiple lines (36pt font, 9.1\" wide placeholder)",
  "fix": { "kind": "shorten_title" },
  "action": "review",
  "measured": { "width_emu": 8229600, "height_emu": 731520 },
  "allowed": { "width_emu": 8229600, "height_emu": 548640 },
  "overflow_ratio": 1.33
}
```

### `TITLE_TRUNCATED`

**Action:** `shrink_or_split` (a warning; never blocks, go-slide-creator-4qn3m)
**Pattern:** `placeholder`
**Fix kind:** `shorten_title`

A divider title in a left rail (studio-rail) whose longest word cannot stand whole in the rail at 28pt is drawn past the rail, in the open field left of the section number, and is measured there; the finding is raised only if it still does not fit.

A section-divider title cannot fit its title box at 28pt or larger without losing text or compressing line spacing — or without breaking a single word across lines. Divider titles shrink until their longest word (all-caps, weight and letter spacing included, against the box's written insets, with the shape writer's word slack — 20% for a host-dependent face such as a theme's licensed display face) fits on one line; a word too wide even at 28pt raises this finding, naming the word, in validate and generate instead of rendering as `PERFORMAN / CE` (go-slide-creator-akues). The generator preserves the full title and reports `fix.params.max_chars` from the shared measured word-prefix estimator; the title still renders in full. Shorten the heading or choose a divider with a larger title box. Decorative section numbers are not subject to this title policy.

### `TITLE_OVERFLOW`

**Action:** `shrink_or_split`
**Pattern:** `placeholder`
**Fix kind:** `shorten_title`

**Titles never block (go-slide-creator-soiwq).** In a one-line title box the stacked body below yields up to 30% of its height, so a long title wraps at the layout size before it shrinks (`validate` measures the same box). A content-slide title longer than its placeholder holds is wrapped, not refused: it takes two lines, the title box grows downward into the gap above the content when that zone has room (about 6pt, never into a placeholder that starts inside the box), and the type then shrinks as far as the 20pt floor (`TitleWrapFloorHPt`) at the placeholder's real insets, with no line-spacing squeeze. Every content title of the deck is then set at the smallest size any of them needed, so the titles of one deck share one size; a deck whose titles all fit is untouched. A title with an authored `font_size`, a non-title placeholder and the cover, divider, closing and blank layouts keep the older shrink-only fit.

- **Info, `action: info`, no fix:** the title was autofixed (wrap, growth, shared size). The message gives the lines, the size and the template size.
- **Warning, `action: shrink_or_split`, `fix.kind: shorten_title`:** the title overflows even wrapped at the 20pt floor. It still renders and never blocks the deck (not `BlocksGate`, not a validate error); `fix.params.max_chars` is the longest word-prefix that fits at the floor.

The older measurement (60% floor, comfort scale, leading squeeze) described next applies to the shapes above that keep the shrink-only fit.

The title does not fit its title placeholder even at the minimum autofit size (60% font scale, or the readability floor if higher, plus the maximum 20% line-spacing reduction). Title placeholders on generated slides usually inherit their geometry from the layout and their font size, all-caps and line spacing from the slide master's `titleStyle`; the measurement resolves all of these (e.g. a template with 45pt, `cap="all"`, 80% line spacing) and measures with exact glyph widths.

Emitted at render time (generate) and predicted by preflight (`validate --fit-report`, `validate_input`, preview), which share the same measurement. When the title fits by shrinking, the generator writes the reduced size (and any line-spacing reduction) explicitly into the title runs instead of relying on `<a:normAutofit fontScale>` — LibreOffice ignores the stored scale and re-shrinks by compressing line spacing, which made long title lines collide.

**Leading of a wrapped title (go-slide-creator-vxnfu).** A mixed-case title that wraps to more than one line is measured and written at no less than 90% of single spacing (`<a:lnSpc><a:spcPct val="90000"/>` on the paragraph), whatever the layout declares. Display layouts often ship 75–80% for one short line at 66–80pt; an authored two- or three-line closing statement set at that leading puts the descenders of one line on the ascenders of the next. A one-line title keeps the template's leading, and so does an all-caps title, which has no descenders (a line-spacing reduction is floored at 85% there, at 90% for mixed case). Where the floor is above the template's leading, a large display title may shrink to its comfort size (32pt for a 66pt title) instead of stopping at 60% and spilling out of its box. Preflight builds its measurement through the same params (`generator.applyWrappedTitleLeading`, `textfit.Params.WrappedLineSpacing`), as does the measured title bottom that starts the content zone.

`fix.params`: `current_chars`, `max_chars` (longest word-prefix length that fits at the minimum size), `font_pt` (template size), `min_font_pt`.

```json
{
  "pattern": "placeholder",
  "path": "/slides/1/content/title",
  "code": "TITLE_OVERFLOW",
  "message": "title (212 chars) does not fit its 11.4\"x1.2\" title placeholder even at 27pt (template size 45pt); lines will collide or spill",
  "fix": { "kind": "shorten_title", "params": { "current_chars": 212, "max_chars": 118, "font_pt": 45, "min_font_pt": 27 } },
  "action": "shrink_or_split"
}
```

### `slide_bounds_overflow`

**Action:** `shrink_or_split`
**Pattern:** `shape_grid`
**Fix kind:** `reposition_shape`

A JSON-authored shape's center falls outside the slide rectangle. Uses center-based threshold (not corner-based) to avoid false positives from 1-EMU rounding. Only checks shapes authored in JSON input — layout-inherited shapes are excluded.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/2/shape_grid/rows/1/cells/0",
  "code": "slide_bounds_overflow",
  "message": "shape center (10058400, 7315200) EMU falls outside slide bounds (9144000 x 6858000) vertically",
  "fix": { "kind": "reposition_shape" },
  "action": "shrink_or_split",
  "measured": { "width_emu": 4572000, "height_emu": 3429000 },
  "allowed": { "width_emu": 9144000, "height_emu": 6858000 }
}
```

### `footer_collision`

**Action:** `review` (default) or `refuse` (strict mode)
**Pattern:** `shape_grid`
**Fix kind:** `reposition_shape`

A JSON-authored shape intrudes into the footer reserved area. The action depends on the `strict_fit` setting: `"strict"` produces `refuse`, `"warn"` produces `review`, `"off"` suppresses entirely.

Only fires when the slide's resolved layout declares a footer placeholder (date, footer text, or slide number). This prevents false positives on layouts that use heuristic fallback positioning.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/3/shape_grid/rows/2/cells/0",
  "code": "footer_collision",
  "message": "shape bottom edge (6400000 EMU) intrudes 142000 EMU into footer area (top=6258000 EMU)",
  "fix": { "kind": "reposition_shape" },
  "action": "review",
  "measured": { "width_emu": 4572000, "height_emu": 3429000 },
  "allowed": { "width_emu": 4572000, "height_emu": 2829000 }
}
```

### `title_collision`

**Action:** `review` (default) or `refuse` (strict mode)
**Pattern:** `shape_grid`
**Fix kind:** `reposition_shape`

A JSON-authored shape's top edge starts above the resolved content zone's title bottom edge — the grid intrudes upward into the title chrome. This is the title-side mirror of `footer_collision`. The action depends on the `strict_fit` setting: `"strict"` produces `refuse`, `"warn"` produces `review`, `"off"` suppresses entirely.

Preflight resolves shape_grid geometry through the **same** layout-aware helper generation uses (`resolveGridGeometry` → `resolveGridBounds`), so the cell coordinates evaluated here match what renders. This is what lets preflight catch the title-overlap class — most commonly a "title at bottom, body/content placeholder above it" layout (roles flipped relative to size) whose virtual-layout fallback anchors the grid above the title — instead of only surfacing it after LibreOffice rendering.

Only fires when a title-anchored content zone was resolved for the slide (`LayoutDeclaresTitle`). Slides whose zone is a generic fallback with no title anchor are skipped.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/0/shape_grid/rows/0/cells/0",
  "code": "title_collision",
  "message": "shape top edge (400000 EMU) intrudes 880160 EMU into title area (bottom=1280160 EMU)",
  "fix": { "kind": "reposition_shape" },
  "action": "review",
  "measured": { "width_emu": 4000000, "height_emu": 2000000 },
  "allowed": { "width_emu": 4000000, "height_emu": 1119840 }
}
```

### `sparse_layout`

**Action:** `review`
**Pattern:** `shape_grid`
**Fix kind:** `adopt_pattern` for raw grids

Visible content covers less than 40% of the resolved grid area — the slide is mostly empty. Filled cells and non-text visuals count at their drawn size; unfilled text uses its measured wrapped height. A full-bleed painted card row is not sparse merely because each label is short.

It is the estimate for an **author-sized raw grid**. A slide-level named pattern, a `compose` envelope and a grid whose cells hold nothing but nested patterns (a compose written as a grid) size their own cells and are not judged by it; they are measured by [`SLIDE_UNDERUSED`](#slide_underused) and `SPARSE_FILL`, on resolved ink. A ring at 60% beside three labelled rows read as "27% of grid area" here on a slide that is visibly full (go-slide-creator-2ym44). In a grid that mixes authored cells with a cell-level `pattern`, the nested pattern is expanded as generation expands it and its content counts (it used to read as an empty cell: 3–5%); a grid whose nested pattern cannot be expanded is not measured.

The raw-grid fix params include `filled_pct`, `filled_slots`, `grid_rows`, and `grid_cols`, so `recommend_visual` can use the actual structure. The measured/allowed extents retain area-equivalent heights (visible area divided by grid width), not raw newline estimates.

Native SWOT, PESTEL, KPI-dashboard, and house diagrams also use this code when measured text ink occupies under 40% of their allocated height. KPI-dashboard and house diagrams are automatically content-sized from the top of their region; `swot` and `pestel` cells share the whole region (go-slide-creator-2ul0b). These findings use the diagram type as `pattern` and recommend `add_detail_or_resize`, not a shape-grid repair; adding meaningful detail or choosing a shorter diagram region resolves the remaining whitespace.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/1/shape_grid",
  "code": "sparse_layout",
  "message": "visible content covers 25% of grid area — slide is mostly empty",
  "fix": { "kind": "adopt_pattern", "params": { "filled_pct": 0.25, "filled_slots": 2, "grid_rows": 1, "grid_cols": 2 } },
  "action": "review",
  "measured": { "height_emu": 1270000 },
  "allowed": { "height_emu": 5080000 },
  "overflow_ratio": 0.25
}
```

### `pattern_underfilled`

**Action:** `review`
**Pattern:** `shape_grid` (authored raw grid)
**Fix kind:** `swap_pattern`

An authored raw grid has less than 50% of its declared slots populated. Pattern and compose expanders may pad rows for alignment, so their slots are not interpreted as missing content; those slides use resolved-ink findings instead. The fix suggests using `recommend_visual` to find a better-fitting layout for the item count.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/2/shape_grid",
  "code": "pattern_underfilled",
  "message": "shape_grid: 1 of 3 slots filled (33%) — grid is underpopulated",
  "fix": { "kind": "swap_pattern", "params": { "filled_pct": 0.33, "filled_slots": 1, "total_slots": 3, "reason": "reshape_grid" } },
  "action": "review",
  "overflow_ratio": 0.33,
  "next_tool_call": { "tool": "recommend_visual", "args_template": { "intent": "<one sentence: what this slide should show>", "content_hints": { "item_count": 1 } } }
}
```

### `pattern_overcrowded`

**Action:** `review`
**Pattern:** pattern name (e.g. `card-grid`, `kpi-4up`)
**Fix kind:** `split_pattern`

A pattern grid exceeds the pattern's recommended maximum cell count. The fix suggests splitting across two slides using `split_pattern`, with params indicating the recommended split point.

The limit counts **grid cells**, not the pattern's items: a pattern that draws each item as a stack of cells (`timeline-horizontal`'s dots layout emits a date, a dot and a label per stop) carries a limit scaled accordingly. Cells that carry no content are not counted: `comparison-2col`, `icon-row` and `card-grid` count only their text cells (rule rows, the open icon row and a ragged row's spacers are not content; `card-grid`'s limit is 12), and `comparison-2col`'s `connectors` gutter (one badge or spacer per row) is excluded, so a 3-row comparison with headers and connectors is not reported (go-slide-creator-csclk.111).

`comparison-2col` and `before-after` fire above 22 cells (10 rows of two text cells plus headers): a 4-5 row comparison reads well, and the patterns measure their own readable fit (`BODY_TOO_LONG`) (go-slide-creator-jbu6e). The finding is advice: `meta.waivers` accepts `pattern_overcrowded`.

On a raw `shape_grid` slide the params carry `first` / `second` (the cell split point). On a named-pattern slide they are omitted: those counts are in grid cells, while `repair_slide` splits a pattern slide by its `pattern.values` array, so it halves that list instead.

```json
{
  "pattern": "card-grid",
  "path": "/slides/3/shape_grid",
  "code": "pattern_overcrowded",
  "message": "card-grid: 12 cells exceeds recommended max of 8 — consider splitting",
  "fix": { "kind": "split_pattern", "params": { "filled_slots": 12, "recommended_max": 8, "title_part_2": "(continued)" } },
  "action": "review",
  "overflow_ratio": 1.5,
  "next_tool_call": { "tool": "repair_slide", "args_template": { "slide_index": 3, "fixes": [{ "kind": "split_pattern", "params": { "title_part_2": "(continued)" } }] } }
}
```

### `SPARSE_SINGLE_ROW_FLOW`

**Action:** `review`
**Pattern:** `process-flow` or `timeline-horizontal`
**Fix kind:** `swap_pattern`

A slide-level single-row sequence pattern — `process-flow`, or the default single-row `dots` style of `timeline-horizontal` — of 3–6 cells whose average per-cell text is below the sparse threshold (~40 chars) and which is the slide's only content. Both patterns size the row to its text (a `process-flow` step is as tall as its label needs, capped under a third of the content height), so the slide shows one short band of a few words and is otherwise empty.

The finding used to say the boxes "stretch to fill the slide" and offered `max_height_pct` as a remedy. Neither has been true since `process-flow` steps became content-sized (go-slide-creator-xb06p, go-slide-creator-pfyeg): a height cap does not change the row. The fault it reports now is the one that is rendered — bare labels alone on a slide (go-slide-creator-tm46l).

The check reads `slide.pattern` directly, so it fires only for a standalone slide-level pattern. Not reported:

- compose envelopes and nested cell patterns — a second zone shares the slide;
- a `process-flow` on two rows (`overrides.rows: 2` with four or more steps; seven or eight steps are outside the 3–6 range anyway);
- the multi-row `chevron` and `gantt` timeline styles;
- a pattern the author placed with `bounds` / `max_height_pct` (a deliberate composition, though the cap itself does not resize the row).

On a DeckSpec slide the finding is worded in the slide kind's own fields (go-slide-creator-d6wvb): a `process` slide pinned to the flow (`pattern: "process-flow"`) is told to remove `pattern` and give each step a `description` (the slide is then a numbered strip), a `timeline` to give each milestone a `body` or to sit in a region of a `regions` slide; neither names a pattern or `compose`, and the remediation is `add_detail_or_merge` with a hint instead of the pattern swap below.

The fix is a `swap_pattern` suggestion ranked toward `numbered-step-strip` (a detail line per step uses the height the bare labels leave empty), with `process-grid-2row` (two parallel tracks) and `phase-roadmap` (dated milestones with descriptions) as alternatives; pairing the row with a second zone in a `compose` envelope also clears it. `fix.params` carry `from`, `item_count`, `avg_chars`, `reason: "single_row_sparse"`, and `suggested: [{to, rationale}, …]`.

```json
{
  "pattern": "process-flow",
  "path": "/slides/3/pattern",
  "code": "SPARSE_SINGLE_ROW_FLOW",
  "message": "slide 4: process-flow is the slide's only content: one row of 4 short cells (avg 6 chars), sized to its text, so most of the slide stays empty — give each step a detail line (numbered-step-strip), use process-grid-2row / phase-roadmap, or pair the row with a second zone (compose)",
  "fix": { "kind": "swap_pattern", "params": { "from": "process-flow", "item_count": 4, "avg_chars": 6, "reason": "single_row_sparse", "suggested": [{ "to": "numbered-step-strip", "rationale": "ordered steps with a per-step detail zone fill the vertical space" }] } },
  "action": "review",
  "next_tool_call": { "tool": "recommend_visual", "args_template": { "intent": "<one sentence: what this slide should show>", "content_hints": { "item_count": 4 } } }
}
```

### `OVERTALL_FLOW_LANE` (retired)

Retired on 2026-10-04 (go-slide-creator-0l7dr); the code is no longer emitted and `describe_finding` does not know it. It reported a slide-level `timeline-horizontal` lane over half the content height whose "boxes stretch vertically around a few words", in the cases [`SPARSE_SINGLE_ROW_FLOW`](#sparse_single_row_flow) does not cover: a `max_height_pct` cap of 50 or more, or a row of seven or more stops, whose lane it estimated at 100% of the content height.

Rendered in every style, capped and uncapped, nothing is drawn that way:

- **Uncapped** — `dots`, `chevron` and `gantt` are each sized to their text and placed by the composition policy; a seven-stop `dots` timeline is a 16pt line of dots over one line of labels, not a full-height lane.
- **Capped** (`max_height_pct` / `bounds`) — the rows spread to fill the capped area, top-anchored, while the dots, chevrons and labels keep their size. The dots used to grow with their row — 16pt dots drawn 55pt across under `max_height_pct: 60` — which was a rendering fault, fixed in the pattern (go-slide-creator-r684y), not something a finding should ask the author to route around.

What a sparse timeline does leave on the slide is reported as it is drawn: `SPARSE_SINGLE_ROW_FLOW` (3–6 uncapped cells), [`SLIDE_UNDERUSED`](#slide_underused) (the content covers too little of the safe area, with its own wording for a capped block) and `VERTICAL_IMBALANCE` (excess trailing whitespace below a block).

### `FLOW_DIAMOND_NO_CONTENT`

**Action:** `review`
**Pattern:** `process-flow`
**Fix kind:** `swap_pattern`
**Class:** `pattern_choice`

A standalone `process-flow` carries at least one decision diamond (`steps[].type: "decision"`) but has no supporting content zone. `process-flow` draws one path through its steps — on one row, or bent onto two rows from seven steps — and no branch, so nothing on the slide says what the yes/no outcomes of the decision are. The detector reads `slide.pattern` directly, so compose envelopes and nested cell patterns are exempt (a second zone carries the explanation).

The fix is a `swap_pattern` suggestion toward `numbered-step-strip` (per-step detail) or `compose` (pair the flow with an explanatory panel). `fix.params` carry `from`, `diamond_count`, `reason: "decision_without_branch_zone"`, and `suggested: [{to, rationale}, …]`.

```json
{
  "pattern": "process-flow",
  "path": "/slides/3/pattern",
  "code": "FLOW_DIAMOND_NO_CONTENT",
  "message": "slide 4: process-flow has 1 decision diamond(s) but no supporting content zone to explain the branch outcomes — process-flow draws one path through its steps and no yes/no branches; add an explanatory zone via compose, or switch to numbered-step-strip with per-step detail",
  "fix": { "kind": "swap_pattern", "params": { "from": "process-flow", "diamond_count": 1, "reason": "decision_without_branch_zone", "suggested": [{ "to": "numbered-step-strip", "rationale": "per-step detail zone explains each decision outcome" }] } },
  "action": "review"
}
```

### `TOC_FLOWCHART_VOCAB`

**Action:** `review`
**Pattern:** `process-flow` / `process-flow-compact` / `swimlane` / `timeline-horizontal`
**Fix kind:** `swap_pattern`
**Class:** `pattern_choice`

An agenda / table-of-contents slide is drawn with sequential flowchart vocabulary. The slide's title must match the agenda vocabulary (`agenda`, `table of contents`, `what we'll cover` / `what we will cover`) **and** the slide-level pattern must be one of the flowchart families. A contents list is not a sequence with arrows; the flowchart vocabulary implies a causal/temporal order the agenda does not have.

The fix is a `swap_pattern` suggestion toward `agenda` (numbered section list) or `numbered-step-strip` in `toc` style. `fix.params` carry `from`, `reason: "toc_as_flowchart"`, and `suggested: [{to, rationale}, …]`.

```json
{
  "pattern": "process-flow",
  "path": "/slides/1/pattern",
  "code": "TOC_FLOWCHART_VOCAB",
  "message": "slide 2: agenda / table-of-contents slide (\"Agenda\") is drawn with process-flow flowchart vocabulary — a contents list is not a sequence with arrows; use the agenda pattern or numbered-step-strip in 'toc' style",
  "fix": { "kind": "swap_pattern", "params": { "from": "process-flow", "reason": "toc_as_flowchart", "suggested": [{ "to": "agenda", "rationale": "numbered section list is the canonical agenda / table-of-contents layout" }] } },
  "action": "review"
}
```

### `MATRIX_AXIS_IMBALANCE`

**Action:** `review`
**Pattern:** `shape_grid`
**Fix kind:** `autofix_visual`
**Class:** `rendering`

A `shape_grid` cell whose text-bearing shape is rotated within ~15° of 90°/270° and spans rows or columns (an axis band). Rotating the whole band flips its width/height about its center, so a narrow-tall axis band renders wide-short (or vice versa) and intrudes into the adjacent quadrants/cells — the J2P-MATRIX-005 anti-pattern. This is a rendering-geometry smell, not a pattern-choice one: `matrix-2x2` now renders axis labels with `vert270` text direction in an **unrotated** band, so the check guards against regressions and hand-authored rotated bands.

The fix is `autofix_visual`: set the band shape's rotation to 0 and rotate only the text via `vert: "vert270"` so the fill geometry is never transformed. `fix.params` carry `reason: "rotated_band_aspect_flip"`, `rotation_deg`, and `guidance`.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/7/shape_grid/rows/1/cells/0/shape",
  "code": "MATRIX_AXIS_IMBALANCE",
  "message": "slide 8: a spanning text band is rotated 270° — rotating the band flips its width/height about its center, so it renders wide-short (or tall-narrow) and intrudes into the adjacent cells; render the label with vert text direction (vert270) in an unrotated band instead of rotating the shape",
  "fix": { "kind": "autofix_visual", "params": { "reason": "rotated_band_aspect_flip", "rotation_deg": 270, "guidance": "set the band shape rotation to 0 and rotate only the text via vert=\"vert270\" (vertical text direction) so the fill geometry is never transformed" } },
  "action": "review"
}
```

### `grid_diagram_narrow`

**Action:** `review`
**Fix kind:** `reshape_grid`

A complex diagram (org_chart, fishbone, swot, heatmap, etc.) is placed in a grid cell whose width is less than 50% of the slide width. At this width, dense diagram labels and structural elements become illegible. The finding is emitted at generation time (not pre-flight) because it requires resolved cell bounds.

The code also carries the **heatmap label-density** case (go-slide-creator-3rkpt): a heatmap dense enough that a row or column label does not fit the box it is drawn into has that label shortened with an ellipsis, and the finding names the grid (`heatmap is 14x14 (196 cells), so 28 label(s) do not fit …`) with `fix.kind: reduce_text` and `fix.params: {diagram_type, rows, columns, cells, labels_shortened}`. Labels used to be drawn at full length into a one-cell-tall box, so they wrapped over their neighbours into unreadable mush while every gate reported success. A heatmap whose labels fit is untouched and emits nothing.

```json
{
  "path": "/slides/0/shape_grid/rows/0/cells/1/diagram",
  "code": "grid_diagram_narrow",
  "message": "complex org_chart diagram (8 items) in narrow grid cell (width 33% of slide) may be illegible — consider a wider cell or full-width layout",
  "fix": { "kind": "reshape_grid", "params": { "diagram_type": "org_chart", "complexity": 8, "cell_width_pct": 33.3, "cell_width_emu": 4064000, "threshold_emu": 6096000 } },
  "action": "review",
  "measured": { "width_emu": 4064000, "height_emu": 0 },
  "allowed": { "width_emu": 6096000, "height_emu": 0 },
  "overflow_ratio": 1.5
}
```

### `diagram_aspect_mismatch`

**Action:** `review`
**Fix kind:** `reshape_grid`
**Emitted at:** preflight + render time

A diagram with **both** explicit `DiagramSpec.Width` and `Height` has a render-frame aspect ratio that differs from those pinned (authored) dimensions by more than 25%. Because the explicit dimensions fix the rendered SVG aspect regardless of the frame, the chart is either stretched or letterboxed, both of which read as visual noise. The agent action is to widen/shorten the cell, set `cell.fit` to `contain` / `fit-width` / `fit-height`, or change the explicit `diagram.width` / `diagram.height` to match the frame.

This finding does **not** fire for diagrams with unset or single-axis (`width`-only / `height`-only) dimensions: the renderer resolves the missing dimension(s) from the render frame (via `ResolveDiagramRenderDimensions`), so the rendered SVG adopts the frame aspect and there is nothing to flag. Natural-aspect diagram types (`timeline`, `gantt`, `org_chart`) also lay out into the supplied frame, so nothing is flagged for them either (the former `diagram_aspect_conflict` code is retired and no longer emitted).

**Authored vs effective evidence.** The flagged deviation is the **authored** aspect vs the **post-fit render frame** (the frame the SVG is actually sized into — what render emits). The fix params carry four independent aspect signals so an agent can tell apart an authoring mistake (authored dims fight the cell) from a fit-driven render mismatch:

- `authored_width` / `authored_height` / `authored_aspect` — the explicit dimensions the spec pinned.
- `effective_width` / `effective_height` / `effective_aspect` + `dimension_source` — the dimensions the resolver produced for the frame. For an explicit spec these equal the authored dims and `dimension_source` is `"explicit"`.
- `cell_width_emu` / `cell_height_emu` / `cell_aspect` — the **original (pre-fit)** cell allocation.
- `render_width_emu` / `render_height_emu` / `render_aspect` — the **post-fit** frame; `fit_adjusted` is `true` when a `cell.fit` reshaped the cell into a different frame.

When `fit_adjusted` is `true`, the message additionally reports the original cell aspect so the fit's effect is visible.

```json
{
  "path": "/slides/0/shape_grid/rows/0/cells/0/diagram",
  "code": "diagram_aspect_mismatch",
  "message": "bar_chart authored aspect 1.33 (explicit 800×600) differs from the rendered cell aspect 0.50 by 62% — chart will be stretched or letterboxed; resize the cell, set cell.fit, or change diagram.width/height",
  "fix": { "kind": "reshape_grid", "params": { "diagram_type": "bar_chart", "authored_width": 800, "authored_height": 600, "authored_aspect": 1.333, "effective_width": 800, "effective_height": 600, "effective_aspect": 1.333, "dimension_source": "explicit", "cell_width_emu": 3000000, "cell_height_emu": 6000000, "cell_aspect": 0.5, "render_width_emu": 3000000, "render_height_emu": 6000000, "render_aspect": 0.5, "fit_adjusted": false, "deviation": 0.625 } },
  "action": "review",
  "measured": { "width_emu": 3000000, "height_emu": 6000000 },
  "allowed": { "width_emu": 800, "height_emu": 600 },
  "overflow_ratio": 0.375
}
```

> The example above assumes the `bar_chart` carries explicit `diagram.width: 800` / `diagram.height: 600` and no `cell.fit` (so `cell_*` and `render_*` coincide). With a `cell.fit`, `render_*` reflects the post-fit frame and `fit_adjusted` is `true`. `measured` is the post-fit render frame; `allowed` is the effective render dimensions.

### `diagram_clamped`

**Action:** `review`
**Fix kind:** `swap_layout`
**Emitted at:** render time

A diagram placeholder's width or height was below the engine's minimum threshold and was clamped up. The diagram renders but may look different than expected because the original dimensions were too small. The deterministic agent action is to switch to a wider layout via `repair_slide`.

```json
{
  "path": "/slides/1/content/body",
  "code": "diagram_clamped",
  "message": "diagram placeholder width clamped: 2000000 EMU → 3048000 EMU minimum",
  "fix": { "kind": "swap_layout", "params": { "dimension": "width", "original_emu": 2000000, "clamped_emu": 3048000 } },
  "action": "review",
  "next_tool_call": { "tool": "repair_slide", "args_template": { "slide_index": 1, "fixes": [{ "kind": "swap_layout", "params": { "dimension": "width", "original_emu": 2000000, "clamped_emu": 3048000 } }] } }
}
```

### `diagram_render_failed`

**Action:** `refuse`
**Fix kind:** `review` (no auto-fix)
**Emitted at:** validate (always — with or without `--fit-report` / `fit_report`), preview, and render time

Diagram rendering failed entirely. The chart or diagram cannot be drawn: an unknown type (`stacked-bar` for `stacked_bar` — the message carries the renderer's "did you mean"), or data the renderer rejects.

Plain validation reports it: `json2pptx validate deck.json` and `validate_input(fit_report: false)` dry-render every chart and diagram and answer invalid with this finding at the chart's path (`/slides/{i}/content/{j}/chart_value` or `…/diagram_value`), so the failure is not something only `--fit-report` reveals (go-slide-creator-gr64x). `json2pptx generate` exits non-zero and removes the deck when the generator reports it, at every `--strict-fit` level (`off`, `warn`, `strict`) and with `--partial`: a slide with a grey "Data unavailable" box in place of its chart is not written. The MCP `generate_presentation` response keeps reporting it as a `refuse` finding with a failing quality gate.

A missing `rsvg-convert` / `resvg` is not a `diagram_render_failed` (go-slide-creator-x1f6j): grid-cell and pattern diagrams generate anyway, their PNG drawn by the built-in rasteriser from the same layout, and the generate response carries one non-blocking warning naming the two tools. With either tool installed the output is unchanged. SVG files supplied as `shape_grid` image cells still need one of the tools.

At validate / preview time the chart dry-render emits this code with `action: refuse` for diagrams inside a `shape_grid` cell or a pattern-expanded grid (e.g. `chart-insights-split`), because generate aborts the whole deck on those instead of inserting a placeholder. The path is the cell's JSON Pointer (`/slides/{i}/shape_grid/rows/{r}/cells/{c}/diagram`, or `/slides/{i}/pattern/rows/{r}/cells/{c}/diagram` for pattern-embedded charts) and `fix.params.reason` carries the svggen error generate would report. This is review-only — no deterministic auto-fix is available. The agent must inspect the diagram data and decide whether to simplify the diagram, change its type, or regenerate the slide.

```json
{
  "path": "/slides/2/content/body",
  "code": "diagram_render_failed",
  "message": "diagram render failed, placeholder image inserted: SVG parse error",
  "fix": { "kind": "review", "params": { "diagram_type": "org_chart", "reason": "SVG parse error" } },
  "action": "review"
}
```

### `DIAGRAM_REGION_TOO_SMALL`

**Action:** `refuse`
**Fix kind:** advisory `simplify_or_enlarge_diagram`
**Emitted at:** validate (`--fit-report` / `validate_input(fit_report)`) and generate

A native diagram (`swot`, `pestel`, `business_model_canvas`, `heatmap`, `value_chain`, `nine_box_talent`, `kpi_dashboard`, `process_flow`, `pyramid`, `house_diagram`, `porters_five_forces`, `panel_layout` and its `icon_columns` / `icon_rows` / `stat_cards` aliases) placed in a `shape_grid` cell or `compose` segment is drawn by the same bounded builders as in a body placeholder, sized to the region (go-slide-creator-3grgs). The region is laid out at its actual size first, and when generation's written-scale readability rule would refuse a shape in it — text whose stored autofit takes it below the 7pt floor — the placement is refused rather than published as an illegible canvas. `generate` aborts with the same message; `validate` reports it first at the diagram's path. Dense canvases may correctly refuse a half-width slot; the remedy is room, not a forced shrink.

`fix.params`: `diagram_type`, `region_width_emu`, `region_height_emu`, `shapes_below_floor`, `actual_pt` (smallest written size), `min_pt` (7), `alternatives`, and — when a region up to 3× larger in each dimension renders readably — `min_width_emu` / `min_height_emu` (also in `allowed`). `measured` is the region.

```json
{
  "path": "/slides/0/shape_grid/rows/0/cells/0/diagram",
  "pattern": "pestel",
  "code": "DIAGRAM_REGION_TOO_SMALL",
  "message": "native pestel in a 4.4×4.9in region renders 6 shape(s) at 2.2pt, below the 7pt floor generation publishes; it needs about 6.6×7.3in — enlarge the region, place the diagram in a body placeholder, or remove items",
  "fix": { "kind": "simplify_or_enlarge_diagram", "params": { "diagram_type": "pestel", "region_width_emu": 4023360, "region_height_emu": 4480560, "shapes_below_floor": 6, "actual_pt": 2.2, "min_pt": 7, "min_width_emu": 6035040, "min_height_emu": 6720840, "alternatives": ["give the diagram a larger shape_grid cell or compose segment (fix.params.min_width_emu / min_height_emu)", "place it in a body placeholder as content diagram_value", "remove low-priority items"] } },
  "action": "refuse"
}
```

### `chart_value_coerced`

**Action:** `review`
**Pattern:** chart type (e.g. `bar`, `line`)
**Fix kind:** `provide_numeric_value`

A non-numeric value in the chart data map was coerced to zero. The finding indicates a likely data error — the original value and its type are included in the fix params.

```json
{
  "pattern": "bar",
  "path": "/slides/0/content/1",
  "code": "chart_value_coerced",
  "message": "slide 1, content 2: non-numeric value for \"Revenue\" coerced to 0 (was string: N/A)",
  "fix": { "kind": "provide_numeric_value", "params": { "column": "Revenue", "original_value": "N/A", "original_type": "string" } },
  "action": "review"
}
```

### `chart_shape_inferred`

**Action:** `review`
**Pattern:** chart type (e.g. `gauge`, `radar`)
**Fix kind:** `provide_native_format`

The chart received flat key-value data but expects a structured format (e.g. `series` array for multi-series charts, or nested objects for gauge). The engine inferred the structure, but the result may not be what was intended.

```json
{
  "pattern": "gauge",
  "path": "/slides/1/content/0",
  "code": "chart_shape_inferred",
  "message": "slide 2, content 1: gauge chart received flat data; expected gauge format",
  "fix": { "kind": "provide_native_format", "params": { "chart_type": "gauge", "expected_format": "gauge" } },
  "action": "review"
}
```

### `chart_native_fallback`

**Action:** `info`
**Pattern:** chart type (`bar_chart`, `grouped_bar_chart`, `line_chart`, `pie_chart`)
**Fix kind:** `review`

The deck sets `chart_output: "native"` (or `--chart-output native`) and this chart is one of the types the native writer covers, but it carries an option a native chart cannot express: `data.annotations`, `data.footnote`, `data.orientation: "horizontal"`, a `data_labels.format`, a `highlight` over several series, `style.colors`, or any other `data` key outside the supported set. The chart is drawn as the usual picture; nothing is lost, it is just not editable in PowerPoint. `fix.params.reason` names the option. A chart type native output does not cover (stacked, area, donut, waterfall, ...) also stays a picture, with this finding and `reason` "native charts cover bar, grouped bar, line and pie only", so `chart_output: native` is never silently ignored. The short names `bar`, `grouped_bar`, `line` and `pie` are the same charts as `bar_chart`, ... and are written natively.

```json
{
  "path": "/slides/3/content/1",
  "code": "chart_native_fallback",
  "message": "chart_output native: this bar_chart stays a picture: data.footnote cannot be drawn as a native chart",
  "fix": { "kind": "review", "params": { "chart_type": "bar_chart", "reason": "data.footnote cannot be drawn as a native chart" } },
  "action": "info"
}
```

### `chart_data_empty`

**Action:** `refuse`
**Pattern:** chart type
**Fix kind:** `provide_data`

The chart's data map is empty — the output would be a blank chart placeholder. This is a `refuse`-level finding because a blank chart is never the intended result.

```json
{
  "pattern": "bar",
  "path": "/slides/0/content/0",
  "code": "chart_data_empty",
  "message": "slide 1, content 1: bar data is empty; output will be blank",
  "fix": { "kind": "provide_data", "params": { "chart_type": "bar" } },
  "action": "refuse"
}
```

### `CHART_OVERLOADED`

**Action:** `review`
**Fix kind:** `reduce_items` (params: `current_categories`, `max_categories`; pies / donuts also `use_type: "bar"`)

A `chart_value` has more categories than a reader can follow: 12 for an axis chart, 8 when the labels average 24+ characters, and 7 slices for a pie or donut in any spelling (`pie`, `pie_chart`, `donut`, `donut_chart`, `doughnut` — the `_chart` form used to fall through to the 12-category ceiling, go-slide-creator-ihlsr). Directive keys of a flat data map (`highlight`, `sort`, `orientation`, `data_labels`, `group_small_below_pct`) are not counted as categories. For a pie the message and `use_type` point at a sorted, labelled `bar_chart`, or keeping the top slices and grouping the rest into "Other".

```json
{
  "code": "CHART_OVERLOADED",
  "path": "/slides/1/content/1",
  "message": "slide 2: pie_chart has 8 slices (slices below a few percent cannot be labelled) — a pie reads only up to 7; use bar_chart (sorted, labelled) for this many categories, or keep the top 6 slices and group the rest into \"Other\"",
  "fix": { "kind": "reduce_items", "params": { "current_categories": 8, "max_categories": 7, "use_type": "bar" } },
  "action": "review"
}
```

### `chart.axis_not_zero`

**Action:** `info`
**Pattern:** `bar_chart` / `area_chart` / `waterfall` (the chart type that drew it)
**Fix kind:** `replace_value` (params: `field` = `data.y_min`, `authored`, `smallest_bar`, `hidden_share`, `diagram_type`)

Bar-family, line, area and waterfall charts start their value axis at zero whenever no plotted value (for a waterfall, no running total) is negative. An authored `data.y_min` above zero zooms the axis on purpose; the chart is drawn as authored and keeps its value axis so the truncation is visible. This finding reports a `y_min` that hides more than half of the smallest bar drawn from the baseline — a bar, a stack, a filled band or a waterfall total — because the reader then sees less than half of that bar's length. Remove `y_min` for a zero baseline, or keep the zoom when the steps rather than the totals are the point. (A `y_min` that would cut a bar entirely is rejected at validation instead, naming `data.y_min`.)

```json
{
  "code": "chart.axis_not_zero",
  "field": "data.y_min",
  "message": "y_min 20 starts the value axis above zero and hides 83% of the smallest bar (\"2023 EBITDA\" = 24); the axis is kept so the truncation is visible — remove y_min for a zero baseline",
  "fix": { "kind": "replace_value", "params": { "field": "data.y_min", "authored": 20, "smallest_bar": 24, "hidden_share": 0.83, "diagram_type": "waterfall" } },
  "severity": "info"
}
```

### `chart.palette_indistinguishable`

**Action:** `info`
**Pattern:** the chart type that drew it
**Fix kind:** `review` (params: `reason`)

A template's `data_palette` (or an authored `style.data_palette`) is drawn in its declared order when a chart uses every slot. When two neighbouring colours of that palette differ by less than `svggen.MinSeriesDeltaE` (25, CIE76 delta E) the series would read as one colour (two slate blues, near-identical greys), so a chart that draws every palette slot (as many series or pie / donut slices as the palette has colours) takes the accent-derived palette (theme accents in order, shaded to 3:1 and separated by shades where they are too close) instead, and this finding says so. Charts with fewer series are unaffected: svggen already reorders the slots so the series in use stay apart. `template-check` warns about such a palette once (`Metadata: data_palette neighbours distinguishable`); the cure is to reorder or replace `data_palette` in the template metadata. It never blocks generation.

```json
{
  "code": "chart.palette_indistinguishable",
  "field": "style.data_palette",
  "message": "the template's data_palette has neighbouring series colours that differ by only 16 (CIE76 delta E, minimum 25), so the chart uses a palette derived from the theme accents instead",
  "fix": { "kind": "review", "params": { "reason": "template data_palette neighbours are not distinguishable" } },
  "severity": "info"
}
```

### `chart.waterfall_total_mismatch`

**Action:** `review`
**Pattern:** `waterfall`
**Fix kind:** `replace_value` (params: `index`, `authored`, `running_sum`)

A waterfall `total` or `subtotal` point disagrees with the running sum of the bars before it by more than 0.5%. The bar is still drawn at the authored value, so the walk visibly does not add up. Correct the total, or add the increase/decrease step that explains the gap. (Increase/decrease direction always comes from `type`, not the sign of `value`.)

```json
{
  "code": "chart.waterfall_total_mismatch",
  "field": "points[2].value",
  "message": "waterfall total \"T\" is 99 but the bars before it sum to 15 (off by 84); the bar is drawn at the authored value",
  "fix": { "kind": "replace_value", "params": { "index": 2, "authored": 99, "running_sum": 15 } },
  "severity": "warning"
}
```

### `diagram.org_chart_nodes_invalid`

**Action:** `review`
**Pattern:** `org_chart`
**Fix kind:** `replace_value` (params: `issues` — one string per problem, `diagram_type`)

An org chart's flat `nodes` array has a `parent` that matches no `id`, a duplicate `id`, a node that is its own parent, or a parent cycle — or a node has neither `name` nor `title` (typically written with `label`, which the org chart does not read) and draws as an empty box. Structural problems are repaired by drawing the node under the top node, so the chart renders, but its hierarchy is not the one authored. Fix each listed node.

```json
{
  "code": "diagram.org_chart_nodes_invalid",
  "message": "org chart: nodes[1].parent \"missing\" matches no node id; drawn under the top node",
  "fix": { "kind": "replace_value", "params": { "issues": ["nodes[1].parent \"missing\" matches no node id; drawn under the top node"], "diagram_type": "org_chart" } },
  "severity": "warning"
}
```

### `diagram.data_key_ignored`

**Action:** `review`
**Pattern:** `business_model_canvas`
**Fix kind:** `review` (params: `field`, `diagram_type`, `accepted` — the nine documented keys, `did_you_mean` when a close accepted spelling exists)
**Emitted at:** native diagram preflight — `validate` / `validate_input` / `preview_presentation_plan`; generate also logs it

A native `business_model_canvas` reads its nine sections under any accepted spelling — the documented `key_partners`, `key_activities`, `key_resources`, `value_propositions`, `customer_relations`, `channels`, `customer_segments`, `cost_structure`, `revenue_streams`, plus synonyms such as `customer_relationships` / `value_proposition` (two spellings of one section are merged, canonical first). Any other key in `data` (or `data.boxes`) is never drawn, so its text would vanish from the slide; this finding names it instead (go-slide-creator-b7qqg.17). `title` / `subtitle` / `boxes` are not reported.

```json
{
  "code": "diagram.data_key_ignored",
  "path": "/slides/0/content/1/diagram_value/data/customer_relatons",
  "message": "business_model_canvas: data key \"customer_relatons\" is not a canvas section and is not drawn — its content never reaches the slide; did you mean \"customer_relations\"?",
  "fix": { "kind": "review", "params": { "field": "customer_relatons", "diagram_type": "business_model_canvas", "did_you_mean": "customer_relations", "accepted": ["key_partners", "..."] } },
  "action": "review"
}
```

### `chart.glyph_missing`

**Action:** `review`
**Pattern:** any chart or diagram (non-chart diagrams use the same `chart.glyph_missing` code)
**Fix kind:** `replace_value` (params: `characters` — up to 12 sample characters, `missing_count`, `scripts`)

Drawn text contains characters the embedded chart font has no glyph for (typically CJK, emoji or Arabic). svggen estimates their widths (one em for East Asian wide characters and emoji, 0.6em otherwise), so wrapping, overlap and truncation for that text are approximate, and the viewer substitutes a system font whose metrics may differ. One finding per chart. Check the rendered slide; if the substitute font is missing on the target machine the characters show as boxes.

```json
{
  "code": "chart.glyph_missing",
  "message": "3 text item(s) use 16 character(s) the embedded chart font has no glyph for (ا ب ح ر ع ل م キ ス テ ト 日; scripts: Arabic, Han, Katakana, emoji/symbols); their widths are estimated, ...",
  "fix": { "kind": "replace_value", "params": { "characters": ["ا", "キ", "日"], "missing_count": 16, "scripts": ["Arabic", "Han", "Katakana", "emoji/symbols"] } },
  "severity": "warning"
}
```

### `chart.funnel_stage_increase`

**Action:** `review`
**Pattern:** `funnel_chart`
**Fix kind:** `replace_value` (params: `stage_indices` — 0-based indices of the widening stages, `diagram_type`)

A funnel stage is larger than the stage above it. A funnel reads as progressive narrowing, so a widening stage is either a data error or the wrong chart (use a bar chart for unordered stage sizes). The funnel still renders as authored.

```json
{
  "code": "chart.funnel_stage_increase",
  "message": "funnel: 1 stage(s) are larger than the stage above them (\"B\" (100) > \"A\" (1)); a funnel should narrow — check the values or use a bar chart",
  "fix": { "kind": "replace_value", "params": { "stage_indices": [1], "diagram_type": "funnel_chart" } },
  "severity": "warning"
}
```

A gauge whose `value` lies outside `[min, max]` reports the existing `chart.point_out_of_range` (fix kind `explicit_scale`, params `value`, `min`, `max`): the value bar (the needle, with `style: "dial"`) is pinned at the nearest end of the range while the label prints the real value. A timeline `date` string that neither parses nor serves as the item's label reports `chart.invalid_time_format` (fix kind `replace_value`, params `invalid_dates`); when no item has a parseable date the items are spaced evenly in authored order and no date axis is drawn.

A timeline event label is never shortened while it can be shown whole (go-slide-creator-ze6qs). The svggen timeline sets one label block per item (name, date, description) on a leader from its mark; a block that would run into its neighbour moves to the other side of the axis, then to a lane further out, then slides sideways, then narrows; the type is never stepped down. Only when all of those fail is a label cut with an ellipsis. In a box too short for its label lanes the track gives up air and then lanes (see `docs/INPUT_FORMAT.md`, Timeline); a label that would still fall outside the box is not drawn, and neither is its leader — it is reported under the same code and severity with the message `timeline label "…" is not drawn: the diagram's box is too short for its label lanes even at the tightest spacing` and `fix.params.truncated: ""` (go-slide-creator-aqc39). That cut is source loss, so it is reported as `chart.label_truncated` (`diagram.label_truncated` in a fit report) with severity `shrink_or_split` rather than the advisory `info` other label truncations carry, at the item's own path (`…/diagram_value/data/items/2` from validate; the render pass keeps renderer findings on the content item), with `fix.kind: "truncate_or_split"` and `fix.params: {original, truncated, font_size, diagram_type: "timeline"}`. Validate (dry render) and render report the same labels. The `left` / `right` / `below` `label_position` values keep their per-label fit and report a truncation at the same severity.

### `CHART_PLACEHOLDER_EMPTY`

**Action:** `review`
**Pattern:** `chart-insights-split`
**Fix kind:** — (no auto-fix; agent must supply a chart or swap patterns)

The `chart-insights-split` pattern was expanded without a `chart` spec, so the left chart panel collapses and the insights column renders full-width. Emitted from the pattern's `PostExpandWarnings` hook so it appears in `preview_presentation_plan` and `generate_presentation` fit reports. Use this finding to either (a) supply a chart, or (b) switch to an insights-only pattern (e.g. `card-grid`, `pull-quote`).

```json
{
  "pattern": "chart-insights-split",
  "path": "/slides/2/pattern",
  "code": "CHART_PLACEHOLDER_EMPTY",
  "message": "slide 3: chart-insights-split: chart-insights-split rendered insights-only; provide a chart spec to fill the left panel",
  "action": "review"
}
```

### `TIMELINE_DATE_UNPARSEABLE`

**Action:** `review`
**Pattern:** `timeline-horizontal` (`style: "gantt"`; the DeckSpec `timeline` kind compiles to it when a milestone has an `end_date`)
**Fix kind:** — (no auto-fix; the agent rewrites the dates or changes the style)

Gantt style places each stop on a shared time axis from its `date` and `end_date`: a range is a bar from the start of `date` to the end of `end_date`, and a stop without `end_date` is a diamond marker. A value that cannot be placed — text that is not a date (`"Summer"`, `"TBD"`), an `end_date` before its `date`, an empty `date`, or a yearless date (`"Q3"`) beside stops that name a year — gets **no bar**: the row keeps its label and its date text. One finding per slide names every value, as `values[i].date` / `values[i].end_date`. It used to render as a full-width bar identical to every other stop's, with nothing reported (go-slide-creator-o34er).

Accepted forms: `2026-03-15`, `2026-03`, `2026`, `Mar 2026`, `5 Mar 2026`, `Mar 5, 2026`, `Q1 2026`, `H1 2026`, and the yearless `Mar`, `Apr 30`, `Q2`, `H1` when **no** stop names a year.

```json
{
  "pattern": "timeline-horizontal",
  "path": "/slides/2/pattern",
  "code": "TIMELINE_DATE_UNPARSEABLE",
  "message": "slide 3: timeline-horizontal: timeline-horizontal gantt draws no bar for a stop whose dates it cannot place on the time axis (values[1].date \"Autumn\" is not a date) — write dates as 2026-03-15, 2026-03, Mar 2026, Q1 2026, H1 2026 or 2026 (every stop with a year, or every stop without), or use dots style for stops that are not dated",
  "action": "review"
}
```

### `TIMELINE_SPACING_EVEN`

**Action:** `review`
**Pattern:** `timeline-horizontal` (dots style; the DeckSpec `timeline` kind compiles to it)
**Fix kind:** — (no auto-fix; the agent shortens the text, merges close stops or says the spacing is not to scale)

A dots timeline whose dates all parse and are unevenly spaced is placed by elapsed time. When no type step holds the stops placed by date (1990, 2024, 2025, 2026: the last three stand within two years of each other and their boxes collide), the timeline falls back to equal columns, which says every interval is the same length. One finding per slide says so. It is not raised when `overrides.spacing` is `even` (an explicit choice) or when the stops are placed by date. Before this finding the fallback was silent (go-slide-creator-6dgbv).

```json
{
  "pattern": "timeline-horizontal",
  "path": "/slides/2/pattern",
  "code": "TIMELINE_SPACING_EVEN",
  "message": "slide 3: timeline-horizontal: timeline-horizontal draws these stops at equal spacing although their dates are not equally far apart, because they cannot be placed by date at a readable size — shorten the labels or bodies, use fewer stops or merge stops that fall close together, or set the title to say the spacing is not to scale",
  "action": "review"
}
```

### `fit_overflow`

**Action:** `shrink_or_split` (mapped from internal `unfittable`)
**Pattern:** `table`, `shape_grid`
**Fix kind:** `split_at_row` (table data cells), `reduce_text` (table headers), `reduce_cell_text` (shape_grid cells), `increase_row_height` (advisory; shape_grid rows)

**Action `info` on shape_grid cells: text left to a stored autofit scale (go-slide-creator-217cd).** Generation writes a shrink into the text sizes wherever it can, so a shape renders at one size in every renderer. It cannot where the shrunk size would fall under the grid's 12pt floor (text authored at 12pt or less that overflows its cell) or a run carries a size of its own: such a shape keeps `<a:normAutofit fontScale>`, which PowerPoint applies and LibreOffice ignores — it fits each shape again by itself — so the sizes differ between renderers. While the result stays above the readability floor (`TEXT_BELOW_READABLE_MIN` otherwise, at `refuse`) one advisory per slide names the cells (none on a slide already refused for unreadable text); it blocks nothing and costs no points. `path` is the cell that shrinks most; `fix.kind` is `reduce_cell_text` with `cell_path` and `max_chars` for that cell, `cells` (every affected cell path, including same-size siblings that take the row's shared scale), `font_scale` (the smallest stored scale, 0–1), `written_pt` and `fitted_pt` (the size written and the size PowerPoint shows). On a pattern slide the path points at the authored pattern.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/1/shape_grid/rows/2/cells/1/shape/text",
  "code": "fit_overflow",
  "message": "7 cells hold more text than fits at the 12pt written: a stored shrink (down to 92%, about 11.0pt) fits them in PowerPoint, and LibreOffice and other renderers ignore it and re-fit each shape themselves, so the sizes differ between renderers — shorten the text or give it more room",
  "fix": { "kind": "reduce_cell_text", "params": { "cell_path": "/slides/1/shape_grid/rows/2/cells/1", "cells": ["/slides/1/shape_grid/rows/1/cells/0", "…"], "font_scale": 0.92, "written_pt": 12, "fitted_pt": 11, "max_chars": 102 } },
  "action": "info"
}
```

Text exceeds the height available to it. The `split_at_row` fix includes a `row` parameter suggesting where to split the table.

On a **named pattern that measures its own area** it is the pattern's refusal, at `refuse`: a `kpi-Nup` row whose area (a DeckSpec `kpis` region, a compose segment, a grid cell, author `bounds`) cannot hold a 24pt value over a 12pt caption even without its vertical text margin. The path is the pattern's `values` (`/slides/0/shape_grid/rows/0/cells/0/pattern/values` for a nested pattern; a DeckSpec finding maps to `slides[i].regions[k]`), there is no fix kind — the message names the height needed and the height available — and generation refuses the slide with the same message, so validate and render agree (go-slide-creator-uj9zq). It replaces the info-level row finding ("row content ~93pt exceeds max_height 66pt") such a row used to get while its number was drawn over its label.

`cycle-figure-eight` refuses the same way when its area is under 580pt wide or 140pt tall (a horizontal 50% or 60% compose segment, a nested cell): two lobes with a label column either side do not fit, and the pattern does not draw a broken figure. Its finding does carry a fix — `swap_pattern` with `params.suggested: [{"from": "cycle-figure-eight", "to": "cycle-ring", "rationale": …}]` — because `cycle-ring` draws the same phases as one ring with a numbered legend in a narrow area; the message also names the other way out, a full-width (vertical) compose segment (go-slide-creator-7io2h).

```json
{
  "pattern": "kpi-4up",
  "path": "/slides/0/shape_grid/rows/0/cells/0/pattern/values",
  "code": "fit_overflow",
  "message": "kpi-4up: 4 KPIs need 58pt of height for the minimum 24pt value over a 12pt caption, but their area is 27pt tall — give the region or segment more height (a larger size_pct), shorten the captions, drop the delta / comparator lines, or use kpi-inline",
  "action": "refuse"
}
```

On a **table** whose frame is known (a `shape_grid` cell, or a body placeholder on a resolved layout), each cell is wrapped at the renderer's content-aware column width and judged against the most lines its row could take while every other row keeps its minimum height. Table rows grow with their content, so the old equal "row share" of the frame refused cells that render cleanly ("needs 4 lines @ 14pt; cell allows 3" on the sovereign-ai risk table, go-slide-creator-fabz4). Whole-table overflow is predicted from the renderer's own row plan as `table_rows_truncated`. Without a known frame the legacy slide-proportion estimate applies.

On a **shape_grid cell** it is emitted only when the wrapped text does not fit **even at the smallest autofit shrink the renderer applies** (`textcapacity.AutofitFloorScale`, 20%) — i.e. text is genuinely clipped. A cell the renderer merely shrinks into (density >110% but `fits`) renders every word; the defect there is the resulting size, reported as `TEXT_BELOW_READABLE_MIN` at `refuse` (generation refuses the same written run). Reporting the shrink itself as `refuse` refused the project's own showcase decks — `business-model-canvas` scored 62 with 4 refusals on cells whose bullets are fully visible (go-slide-creator-lmpu). The fix is `reduce_cell_text` with the cell's own `cell_path` and `max_chars` budget — apply it verbatim. `reduce_text` walks *content items* and cannot reach grid text, so aiming it at a cell answers `code: "wrong_kind_for_target"` with `did_you_mean: "reduce_cell_text"` and a corrected `next_tool_call` (go-slide-creator-9zof). A **grid row** whose content exceeds its `max_height` is measured the way the writer measures it: the paragraph estimate (line heights at one factor) flags the row, and the finding is dropped when the row is placed at its cap and the writer stores every text cell of it with no autofit shrink there — a `kpi-4up` row its pattern had sized to the writer's own fit was reported as "needs about 119pt of height and has 107pt" on a slide whose lower half was empty (go-slide-creator-18dqh). A row the writer does shrink, a row with a cell it cannot measure, and a capped row a stretched grid resolved taller than its cap keep the estimate. Such a row is not itself a text target: its finding carries the advisory `increase_row_height` (guidance + `reshape_grid` / `reduce_cell_text` alternatives), while each overfull cell in it carries its own executable fix.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/0/shape_grid/rows/0/cells/0/shape/text",
  "code": "fit_overflow",
  "message": "text needs 174 chars @ 11pt; cell allows 90 (193% of capacity)",
  "fix": { "kind": "reduce_cell_text", "params": { "cell_path": "/slides/0/shape_grid/rows/0/cells/0", "max_chars": 90 } },
  "action": "refuse"
}
```

```json
{
  "pattern": "table",
  "path": "/slides/0/content/0/table_value/rows/3/1",
  "code": "fit_overflow",
  "message": "text needs 4 lines @ 12pt; cell allows 2",
  "fix": { "kind": "split_at_row", "params": { "row": 4 } },
  "action": "shrink_or_split",
  "measured": { "height_emu": 609600 },
  "allowed": { "height_emu": 370840 },
  "overflow_ratio": 1.64
}
```

### `density_exceeded`

**Action:** `shrink_or_split` (mapped from internal `unfittable`)
**Pattern:** `table`
**Fix kind:** `split_at_row`

Table has more cells than the TDR (Table Density Ratio) ceiling allows for the computed font size. The ceiling varies by font size: 60 cells at 18pt, 80 at 14pt, 100 at 12pt, 120 at 10pt.

```json
{
  "pattern": "table",
  "path": "/slides/0/content/0",
  "code": "density_exceeded",
  "message": "table has 72 cells (8 rows × 9 cols) at 12pt; TDR ceiling is 60",
  "fix": { "kind": "split_at_row", "params": { "row": 4 } },
  "action": "shrink_or_split"
}
```

### `cell_underfilled`

**Action:** `info` or `review`
**Pattern:** `shape_grid`
**Fix kind:** `add_detail_or_resize`

A raw shape-grid text cell uses under 35% of its measured capacity. Empty cells and short captions/KPI values are exempt because their character counts do not describe visual completeness. Named patterns and compose segments also omit this signal: their expanders, not the author, determine cell sizes and padding; `SLIDE_UNDERUSED`/`SPARSE_FILL` assess their visible ink instead. Capacity is estimated by `internal/textcapacity` from resolved cell geometry and font size.

The finding is aggregated **once per slide** at `/slides/N/shape_grid`, with `fix.params.cells` identifying the sparse cells. It is informational by default. If at least three cells are underfilled and the measured text cells together use under 30% of their total capacity, its action becomes `review` and its severity `warning`.

At or above 35% per cell, no underfill hit is recorded. Text that cannot fit even after autofit produces `fit_overflow` separately.

`strict_fit` interaction: `cell_underfilled` never blocks generation. Its maximum severity is `warning` and its strongest action is `review`, which is never promoted to `refuse` regardless of `strict_fit` mode.

See also: [PATTERNS.md Cell Capacity Contract](PATTERNS.md) for pattern-level capacity guidance.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/1/shape_grid",
  "code": "cell_underfilled",
  "severity": "warning",
  "message": "the shape grid carries only 20% of its text capacity across 3 cells (sparsest 18%) — the slide is mostly empty; add detail or use a smaller grid",
  "fix": { "kind": "add_detail_or_resize", "params": { "cells": [{ "path": "/slides/1/shape_grid/rows/0/cells/0/shape/text", "chars": 54, "density_pct": 18 }, { "path": "/slides/1/shape_grid/rows/0/cells/1/shape/text", "chars": 42, "density_pct": 21 }, { "path": "/slides/1/shape_grid/rows/0/cells/2/shape/text", "chars": 50, "density_pct": 20 }], "underfilled_cells": 3, "measured_text_cells": 3, "min_density_pct": 18, "slide_fill_pct": 20, "slide_mostly_empty": true } },
  "action": "review"
}
```

### `accent_overload`

**Action:** `review`
**Pattern:** `shape_grid`
**Fix kind:** `consolidate_accents`

Emitted by `DetectStructuralSmells`, which the shared fit collection (`validate -fit-report`, `validate_input`, dry-run and `generate_presentation`) runs on every **authored** `shape_grid` — pattern and compose expansions are exempt, since their fills are the expander's contract — when a single slide's `shape_grid` uses more than two distinct accent semantic fills (`accent1` … `accent6`). The cap is two so that a slide can still draw a paired comparison (current vs. proposed, before vs. after) without losing focus, but three or more accents on one slide reads as visual noise — the audience cannot tell which item is the argument.

Mechanics:

- Only semantic accent names count. Hex fills are ignored here (the hex/scheme mixing check is a separate finding). Neutrals like `lt1`, `dk1`, `lt2` are not accents and do not count.
- Object-form fills with tint/shade modifiers (`{"color": "accent1", "lumMod": 75000}`) count as the same hue as the bare scheme name — three `accent1` tints are still one accent.
- The fix suggestion's `params.accents_used` lists the distinct accents found, and the recommended remedy is to pick one base accent and use `cell_accent_mode` (`alternate` or `progressive`) when a grid genuinely needs item-level differentiation.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/2/shape_grid",
  "code": "accent_overload",
  "severity": "warning",
  "message": "slide 3: shape_grid uses 4 distinct accent hues (accent1, accent2, accent3, accent4); max 2 — pick one base accent and use cell_accent_mode for within-slide variety",
  "fix": {
    "kind": "consolidate_accents",
    "params": {
      "accents_used": ["accent1","accent2","accent3","accent4"],
      "max_accents": 2,
      "guidance": "keep at most two accent hues per slide; use cell_accent_mode (alternate/progressive) for grids that need item differentiation"
    }
  },
  "action": "review"
}
```

### `stacked_tables`

**Action:** `review`
**Pattern:** `shape_grid`
**Fix kind:** `increase_gap`

Emitted by `DetectStructuralSmells` (same scope as `accent_overload`: authored grids only) when two consecutive rows both hold a table and the grid's effective row gap (`row_gap`, else `gap`, else the 8pt default) is below 4pt, so the tables read as one run-on table. `params` carries `current_pt` and `minimum_pt`. Raise `row_gap`, merge the tables, or split the slide. Nested cell sub-grids are checked too; their findings carry the nested path (`.../cells/N/grid/rows/a:b`).

### `divider_too_thin`

**Action:** `review`
**Pattern:** `shape_grid`
**Fix kind:** `increase_gap` or `increase_row_height`

Emitted by `DetectStructuralSmells` for an authored grid whose effective row gap is below 3pt (`increase_gap`, one finding per crushed row pair) or whose row has an explicit `height` below 4% of the slide (`increase_row_height`). Nested cell sub-grids are checked with their own gap and paths. `mixed_fill_scheme` and `accent_overload` also count fills inside nested sub-grids.

### `mixed_fill_scheme`

**Action:** `review`
**Pattern:** `shape_grid`
**Fix kind:** `use_semantic_color`

Emitted by `DetectStructuralSmells` when one authored grid mixes hex fills (other than black/white) with semantic scheme fills. Hex fills do not follow a template swap, so the slide stops being portable. Convert the hex fills to scheme names. `fix.params.value` carries a scheme color the grid already uses, so the `repair_slide` call in `next_tool_call` rewrites every hex fill in the grid to it; pass a different `value` (or a per-cell `path`) to choose another.

### `FILLED_SHAPE_OUTLINED`

**Action:** `info`
**Pattern:** `shape_grid` (or `card-grid`)
**Fix kind:** `remove_outline` (advisory)

Emitted by `DetectStructuralSmells` (same scope as `accent_overload`: authored grids only, nested sub-grids included) for every shape whose `fill` is opaque (not `"none"`, `alpha` ≥ 50) and whose `line` is visible (not `"none"`). One finding per shape, at `.../cells/N/shape/line`. Card-grid emits it through `PostExpandWarnings` (path `/slides/N/pattern`) when its `border` (`subtle` / `accent`), `line_color` or `line_width` override draws a border round its always-filled cards.

A stroke round a filled box adds a second contour and doubles the visual noise; outlined boxes beside filled ones read as a rendering bug (go-slide-creator-pgdkp). Pattern expanders never draw one: they separate filled shapes with the grid's white gutters over neutral `dk1` tints (4% / 8% / 16%) and keep strokes for rules only — 0.5pt row dividers, a 1pt header underline or a 2–3pt `accent_bar`. The outline still renders as authored; drop the `line` (or set it to `"none"`) and let the gap or a second tint separate the shapes.

```json
{
  "pattern": "shape_grid",
  "path": "/slides/3/shape_grid/rows/0/cells/1/shape/line",
  "code": "FILLED_SHAPE_OUTLINED",
  "message": "slide 4: filled shape at /slides/3/shape_grid/rows/0/cells/1 also has an outline; drop the line and separate filled shapes with the grid gap (white gutters) or two neutral tints",
  "fix": { "kind": "remove_outline", "params": { "path": "/slides/3/shape_grid/rows/0/cells/1/shape/line", "key": "line" } },
  "action": "info"
}
```

### `CHROME_COLLISION`

**Action:** `review`
**Pattern:** `template`
**Fix kind:** none

Emitted at preflight when authored content targets a body/media placeholder that substantially overlaps opaque, non-placeholder artwork inherited from its layout or master. Side artwork that occupies less than 40% of slide width is checked; full-slide background panels and tiny intersections are ignored. The generator reserves tall side artwork in both placeholder and shape-grid content zones, so this finding flags a defective or cramped template rather than claiming the final content still overlaps. Repair the template's placeholder/art geometry or choose a different layout.

### `chrome_band_no_fit`

**Action:** `review`
**Pattern:** *(none — slide-level)*
**Fix kind:** `swap_layout` (`params.layout_id` = the template's One Content layout; omitted when the slide is already on it)

Emitted by `validate_input`, the CLI dry-run / `validate -fit-report`, and every other preflight surface that runs the structural detectors when a slide carries a `takeaway` or `source` whose band cannot be placed on the slide's layout. The band stack is derived from the template profile (`template.ResolveChromeFrame`), not slide-size percentages:

- **Horizontal extent** = the union of the layout's body / content / picture / chart / table placeholders (`x .. x+cx`), narrowed around tall opaque master/layout side artwork; layouts without a content placeholder borrow the One Content layout's column.
- **Bottom** = the top of the layout's footer chrome (min Y of the visible `dt` / `ftr` / `sldNum` placeholders, layout first, else slide master) minus a gap. Without footer placeholders the bottom margin line is used.
- Where a band of tiled artwork crosses the lower half of the page, the source note and takeaway sit above the band, with the content, when the page has room for that; otherwise below it.
- The source note sits at the bottom, the takeaway above it; body/chart/table placeholders on the slide are shrunk so they stop above the band.

The band **does not fit** when the stack would climb into the title, or — on layouts with their own content placeholders — would leave under 20% of the slide height for content. Generation then **skips the band** (and logs a warning) rather than overlapping the title or footers. Move the slide to a roomier layout, drop the source note, or fold the takeaway into the title/body.

```json
{
  "path": "/slides/2/takeaway",
  "code": "chrome_band_no_fit",
  "message": "slide 3: the takeaway/source band does not fit layout \"slideLayout4\" (it would overlap the title or leave too little room for content); the band is skipped at render",
  "fix": { "kind": "swap_layout", "params": { "layout_id": "slideLayout2" } },
  "action": "review"
}
```

At render time the same code is also emitted when slide content (a chart, table, picture or text placeholder with its own frame, as on a native layout) occupies the strip a band would take (go-slide-creator-x7mws). Each band first moves to the nearest strip of its own columns that no slide content occupies; only when there is none is it skipped, with `chrome_band_no_fit` at `/slides/N/takeaway` or `/slides/N/source` and a render warning, so a band is never drawn across a chart's bars or a tile's labels. A strip between two content rows counts only when it holds the band plus 0.15in of clearance from the content on each side (go-slide-creator-k24hn): a gap as tall as the band would butt it against the captions above and below, so the band goes below the lowest content or is skipped; the finding's message names the content the band would have covered at its template position. The fix is a layout with a free strip (a body column), or folding the takeaway into the title.

The resolved frame per layout (content area, takeaway band, source band, footer top, `fits`) is visible up front in `examine_template`'s `layouts[].profile_geometry`. It is the frame of a slide with a one-line takeaway and a source line: the takeaway band is reserved by the takeaway's measured line count (31pt for one line, 48pt for one that wraps; go-slide-creator-me53q), so a slide whose takeaway wraps has 17pt less content height than `profile_geometry` shows, and `chrome_band_no_fit` is judged on the band the slide's own takeaway needs.

### `takeaway_missing`

**Action:** `review`
**Pattern:** *(none — slide-level)*
**Fix kind:** `provide_value`

Emitted by `validate_input` and the CLI dry-run (as a warning), and by the shared fit-report collector every surface calls — `score_deck`, `auto_repair`, `validate_deck_spec`, `render_deck_spec`, `generate_presentation(fit_report=true)` — as a `review` finding (go-slide-creator-cti7s). Before that it reached only `validate_input`, so `score_deck`'s `require_takeaway_on_charts` gate criterion counted findings that never arrived and could not fire. The two copies share path, code and message, so `validate_input`'s envelope carries one. It fires when a slide argues from data but says nothing about what the data means. The takeaway is the slide's headline answer — a single sentence that tells the audience the "so what". A chart or 2x2 without one forces the audience to derive the argument themselves, which they rarely do correctly.

Triggers when **all** of the following hold:

- `slide.takeaway` is empty (or whitespace-only)
- The slide has at least one of: a `chart` content item, a `diagram` content item whose `diagram_value.type` is chart-shaped (bar, line, area, scatter, bubble, pie, donut, stacked_bar, grouped_bar, waterfall, funnel, radar, gauge, treemap), or a **pattern marked `data_visual` in its taxonomy**
- The slide **title** is not itself the takeaway — a title of six words or more containing a finite verb ("Prioritise the four initiatives in the top-right quadrant"), or a sentence-case title of six words or more with a verb from the action-title lexicon after its first word, suppresses the finding, because asking for a second sentence saying the same thing is noise
- The title is not an action title either: a title `TITLE_NOT_ACTION` accepts as a claim (a number, a verb from its lexicon, or a sentence-case sentence) is not asked for a takeaway as well (go-slide-creator-7m8fu; before, "Hub consolidation scores best on payback and risk" passed `TITLE_NOT_ACTION` and still drew `takeaway_missing`)
- A `chart-insights-split` with a `values.so_what` callout counts as the takeaway, and so does an emphasised callout annotation on the chart (`data.annotations[] {kind: "callout", emphasis: true}`, what DeckSpec `takeaway_placement: "annotation"` compiles to)

`data_visual` is the pattern's own declaration that its job is to argue from data, exposed on `PatternTaxonomy` and returned by `show_pattern` / `list_patterns`. It currently covers `chart-insights-split`, `waterfall-bridge`, `horizontal-bar-with-callouts`, `table-highlight` and `matrix-2x2`. It replaced a `matrix-` name-prefix test that fired on exactly one pattern and never on `chart-insights-split` — the pattern that embeds a chart — nor on the two charts drawn as shape grids (go-slide-creator-g2cy). It is deliberately narrower than `category: "data-display"`: a card grid and an icon row display content without making a quantitative claim, and a 2x2 makes one while being structural.

The verb test is biased toward false negatives: a title with a verb the check does not know keeps its nudge, which is the old behaviour, while a wrong suppression silently removes the signal.

It never blocks generation, but it fails `score_deck`'s quality gate (reason `N chart/matrix slide(s) missing takeaway (require_takeaway_on_charts)`) while `require_takeaway_on_charts` is true, the default. Add a one-sentence `takeaway` to the slide; it renders as the takeaway band — 14pt bold `dk1` text on a 5% neutral tint, no bar, no outline — in the layout-derived band above the footer placeholders, above the source note row, with 16pt of air above and 12pt below (see `chrome_band_no_fit`).

```json
{
  "path": "/slides/3/takeaway",
  "code": "takeaway_missing",
  "severity": "warning",
  "message": "slide 4: this slide argues from data — set a takeaway headline (or make the title a full sentence) so the audience knows the 'so what'",
  "fix": { "kind": "provide_value", "params": { "field": "takeaway" } },
  "action": "review"
}
```

### `takeaway_beside_no_fit`

**Action:** `info`
**Pattern:** *(none — slide-level)*
**Fix kind:** `use_one_of`

A slide whose takeaway was set beside the exhibit got the band under the content instead (go-slide-creator-7m8fu, gh5tj). Beside is the default for an exhibit kind with a takeaway (a table of up to 4 columns, a bridge of up to 5, KPIs, a comparison of short columns (at most 4 items a column and 240 characters in all; longer columns keep the band so they stay equal and wide), an option matrix, pillars, a matrix, a heat map, an architecture) and an authored `takeaway_placement: "beside"` asks for it on any kind that holds it. Beside, the exhibit keeps 72% of the content width and the takeaway takes the rest less a 20pt gap, set as one "what it means" panel: the lead sentence in bold, then up to 3 support points from the remaining lines or sentences of the takeaway (a multi-line takeaway; no extra field), all at 18pt when the text stays within 6 lines and 16pt otherwise, on the 5% neutral tint with no bar or stroke, its corners as the template draws them. The panel spans the exhibit's painted height (top edge to bottom edge of the chart, table or matrix; never past the content rows, so never over the source line) with the text centred in it, and is never shorter than its text (go-slide-creator-d4qrt). The frame falls back to the band when that side panel would be narrower than 130pt on the slide's layout, when its laid-out text is taller than the content area, or when the layout has no content area to split. A takeaway that falls back to the band is drawn as one line. The slide renders either way; the finding only says which placement was drawn. Shorten the takeaway to keep it beside the exhibit, or set `takeaway_placement` to `"band"` to state the outcome (and to opt out of the default). The frame reports the outcome as `takeaway_beside: true` when the side panel is used.

A DeckSpec slide reports the fallbacks its kind can foresee earlier, as `SEMANTIC_TAKEAWAY_PLACEMENT_FALLBACK` (a table of more than five columns, a takeaway over 120 characters); this finding is the measured one, per template.

```json
{
  "path": "/slides/3/takeaway_placement",
  "code": "takeaway_beside_no_fit",
  "severity": "info",
  "message": "slide 4: the takeaway does not fit beside the exhibit on this layout (its side panel is too narrow or too short for the text), so it is drawn as the band under the content; shorten the takeaway to keep it beside, or set takeaway_placement to \"band\"",
  "fix": { "kind": "use_one_of", "params": { "path": "/slides/3/takeaway_placement", "allowed": ["band"], "requested": "beside", "used": "band" } },
  "action": "info"
}
```

### `HEADLINE_TOO_LONG`

**Action:** `review`
**Pattern:** *(none — content lint)*
**Fix kind:** `shorten_title`

Emitted when a title-class placeholder (`title`, `headline`, `ctrTitle`) carries more than 12 whitespace-separated words **and the title could not be measured against a resolved title placeholder**. Single-line headlines at 36–40pt fit roughly 12 words across a 16:9 slide; longer ones wrap or shrink. Advisory only — never blocks render.

The word count is a proxy for "does this headline wrap?". Where the answer has actually been measured — any slide whose layout resolves, which includes every slide with a `layout_id`, a canonical layout name, or a predictable `slide_type` — the measured verdict (`title_wraps` / `TITLE_OVERFLOW`) is the only title-length finding, and this check stands down. Before that an agent saw `title too long (106 chars, max 60)` from the quality score, `headline is 13 words; trim to 12 or fewer` from this lint, and `max_chars: 29` in the placeholder metadata — three numbers for one question, with no single target to aim at (go-slide-creator-jcph).

Mechanics:

- Word counting splits on whitespace via `strings.Fields`, so punctuation attached to a word does not inflate the count.
- The check runs on `text` content items whose `placeholder_id` matches a title slot; non-title text is checked against `BODY_TOO_LONG` instead.
- It is skipped for any title the measured check covered, so the two never report the same headline.
- `fix.params` carry `current_words` and `max_words` so agents can decide between hand-trim and `repair_slide(kind=shorten_title)`.

```json
{
  "path": "/slides/0/content/title",
  "code": "HEADLINE_TOO_LONG",
  "message": "slide 1: headline is 20 words; trim to 12 or fewer for readability",
  "fix": { "kind": "shorten_title", "params": { "current_words": 20, "max_words": 12 } },
  "action": "review"
}
```

### `BODY_TOO_LONG`

**Action:** `review`
**Pattern:** content lint or pattern post-expand warning
**Fix kind:** `reduce_text` for content lint; `rewrite_field` (advisory, `params.max_chars`) for a pattern warning that names one value and its budget; other pattern warnings may have no fix object

Content lint emits this code when a single `text`, `bullets`, `body_and_bullets`, or `bullet_groups` block exceeds 80 whitespace-separated words. That word count is a proxy, not a measurement: the text still renders (wrapped and shrunk to the readable floor), so this instance is an `info` that never blocks and cannot lose text; it keeps its score weight (20) and says to split the slide (go-slide-creator-miavv). Where the text would be lost or unreadable, other findings block: `text_trimmed` (trailing paragraphs cut), `TEXT_BELOW_READABLE_MIN` measured on authored text, the 200-paragraph cap below. Bullet items are aggregated per content block, so a 10-bullet list of 10-word bullets trips the budget. Pattern post-expand checks also emit this code for geometry-specific budgets, which may be measured in characters, lines, or rendered fit. For `card-grid`, the character limit is the same template- and font-aware body-only number shown in `expand_pattern.cell_budgets[].max_chars`. Follow the finding's path, message, and unit; do not apply the 80-word limit to a pattern warning.

```json
{
  "path": "/slides/2/content/body",
  "code": "BODY_TOO_LONG",
  "message": "slide 3: body text is 120 words; trim to 80 or fewer (audiences read at most 5 lines per slide)",
  "fix": { "kind": "reduce_text", "params": { "current_words": 120, "max_words": 80 } },
  "action": "review"
}
```

For pattern warnings, shorten the named value to the limit in its message, reduce the pattern's item density, or split the content. These warnings do not necessarily provide `fix.params.max_words`.

**A pattern warning that names one value sits on that value** (go-slide-creator-qu29q). On a raw deck a text-budget warning (`BODY_TOO_LONG`, `HEADLINE_TOO_LONG`, `TEXT_EXCEEDS_SHAPE`) whose sentence names a value — `values[2].big`, `steps[3].label` — has the value's JSON Pointer as its `path` (`/slides/N/pattern/values/2/big`, `/slides/N/pattern/values/steps/3/label`), and when the sentence states a character budget ("holds about 9 characters") the finding carries it as the advisory fix `{"kind": "rewrite_field", "params": {"path": …, "max_chars": 9, "pattern": "kpi-6up"}}`. It used to sit at `/slides/N/pattern` with the budget in the sentence only. The pointer uses the key the author wrote (`…/2/value` for a KPI cell written `{value, label}`); a value the authored JSON does not hold as its own node (a `"Big | Small"` string cell) is addressed at the deepest node that exists (`…/values/2`) and carries no `max_chars`, since the budget is that of a part of the string. A warning that names no value (a column that is too tall) stays at `/slides/N/pattern`. `validate -fit-report`, `generate` and the MCP preview build the finding with one function (`patternWarningFinding`), so they agree; DeckSpec findings are unchanged (the spec field's pointer and `max_chars`, as before).

```json
{
  "pattern": "kpi-6up",
  "path": "/slides/0/pattern/values/3/big",
  "code": "BODY_TOO_LONG",
  "message": "slide 1: kpi-6up: kpi-6up values[3].big cannot fit on one line at the 16pt minimum in a 106pt-wide card, which holds about 9 characters like these, so the row's values are written at 14pt — shorten the metric, move/remove its icon, or use fewer KPI cards",
  "fix": { "kind": "rewrite_field", "params": { "path": "/slides/0/pattern/values/3/big", "max_chars": 9, "pattern": "kpi-6up" } },
  "action": "review"
}
```

**`phase-roadmap`: a height budget per field** (go-slide-creator-x1124, go-slide-creator-dlfm6). A roadmap — with or without `parallel_tracks` — pins every row in points and tightens padding before type (see [PATTERNS.md](PATTERNS.md)). When the rows still do not fit the content area (after any takeaway / source band or pattern callout), each over-long description gets its own finding at `/slides/N/pattern/values/phases/I/description` — "phases[1].description is 107 characters; beside 2 parallel tracks and the milestone row this content area (238pt high) holds about 45 description characters per phase (2 lines)" — with `fix` `{"kind": "rewrite_field", "params": {"path": …, "max_chars": 45, "pattern": "phase-roadmap"}}`; the budget is measured in the phase's column, so a description cut to it fits. When no description is the cause (too many tracks for the area), one finding sits at the last track, `/slides/N/pattern/values/parallel_tracks/K`, and says how many tracks the area has room for; it carries no `max_chars`, because shortening that track does not help. A roadmap without tracks whose descriptions are not the cause reports once at the last phase, `/slides/N/pattern/values/phases/K`, with the height the rows need. These replace the per-phase-count budgets for that slide, which would only repeat a larger number.

**Paragraph cap (action `refuse`).** A single content block that renders more than 200 paragraphs into one placeholder (authored text lines, bullets, and the body / header / lead-out paragraphs of the bullet-bearing types) is refused with `BODY_TOO_LONG` at action `refuse`, replacing the review-level word-budget finding for that block. `fix` is `{kind: "reduce_text", params: {current_paragraphs, max_paragraphs: 200, strategy: "split"}}`: split the content across slides (go-slide-creator-8hg02).

### `NODE_LABEL_TOO_LONG`

**Action:** `review` (a substantive review defect: it blocks the default quality gate like the `BODY_TOO_LONG` it used to be reported as)
**Pattern:** `cycle-nodes`, `radial-hub` with `overrides.labels: "inside"`
**Fix kind:** `remove_key` (executable) — `params: {key: "labels", path: "overrides.labels", hint}`
**Emitted at:** preflight and generation, from the pattern's `PostExpandWarnings`

A label set **inside** a circle — a `cycle-nodes` node, a `radial-hub` satellite — does not fit it at the 12pt floor in the template's face: a word breaks, or the label runs past the circle's text square (go-slide-creator-ptf78). The schema's 14-character limit for an inside label is necessary, not sufficient: `"Infrastructure"` is 14 characters in one word and wider than a satellite. It used to be reported as a generic `BODY_TOO_LONG` whose only remedy was prose.

The finding sits on the value (`/slides/N/pattern/values/steps/1/label`, `…/values/spokes/1/label`) and carries a fix `repair_slide` applies as written: `remove_key` with `key: "labels"` removes `overrides.labels`, so the labels return to their default place **outside** the ring (a legend beside it when the area is too narrow for two label columns), where the same text fits. `next_tool_call` names that `repair_slide` call. The other remedy is authoring: keep the labels inside and shorten the label to one or two short words.

A slide-level pattern carries the fix. Inside a `compose` segment the finding is reported at `/slides/N/compose` with its `segment_index` and no fix (`repair_slide` edits the slide's own pattern block): remove the segment pattern's `overrides.labels` by hand. `expand_pattern` reports the same code and fix in its diagnostics. A centre label (`center.label`) that does not fit the ring or the hub has no outside place and stays `BODY_TOO_LONG`.

```json
{
  "pattern": "cycle-nodes",
  "path": "/slides/1/pattern/values/steps/1/label",
  "code": "NODE_LABEL_TOO_LONG",
  "message": "slide 2: cycle-nodes: cycle-nodes steps[1].label does not fit its 105pt node at 12pt on 2 lines (a word breaks or the label runs past the circle); keep inside labels to two short words, or remove overrides.labels so the labels stand \"outside\" the ring",
  "fix": { "kind": "remove_key", "params": { "key": "labels", "path": "overrides.labels", "hint": "removes overrides.labels: the labels move to their default place outside the ring" } },
  "action": "review"
}
```

The same `remove_key` fix is on the two `cycle-nodes` validation errors that refuse inside labels outright (more than 5 steps, a label over 14 characters); they used to name `remove_field` with a dotted path `repair_slide` could not apply.

### `BULLET_NESTING_DEEP`

**Action:** `review`
**Pattern:** *(none — content lint)*
**Fix kind:** `reduce_text`

Emitted when a bullet list nests more than two levels deep. Depth is measured per bullet from leading whitespace: each tab counts as one indent unit; every two leading spaces count as one indent unit. The base level is 1 for `bullets` / `body_and_bullets` content items and 2 for bullets inside a `bullet_groups` header (header is level 1, bullets render at level 2). Depth 3 or deeper triggers the finding.

**The indent is what the renderer reads too.** A bullet's leading whitespace sets the paragraph's OOXML `lvl` (base level + depth, clamped at 4), and the whitespace is stripped from the text, so a nested bullet inherits the slide master's smaller size and secondary glyph. Both sides read the depth through the same parser (`pptx.BulletIndentDepth`) so the lint and the render cannot drift: this finding used to describe nesting the renderer ignored, emitting every paragraph at `lvl="0"` with the glyph left-aligned and the text pushed right, which read as a typo (go-slide-creator-gyfl).

```json
{
  "path": "/slides/4/content/body",
  "code": "BULLET_NESTING_DEEP",
  "message": "slide 5: bullets nest 3 levels; flatten to 2 or fewer — deep nesting reads as visual noise",
  "fix": { "kind": "reduce_text", "params": { "current_depth": 3, "max_depth": 2 } },
  "action": "review"
}
```

### `NUMBERED_LIST_NOT_APPLIED`

**Action:** `review`
**Pattern:** *(none — content lint)*
**Fix kind:** `renumber_bullets`

Emitted when a bullets list carries typed `"N. "` prefixes that are not an ordered list, so the author's numbers print beside the layout's own bullet glyph: `• 1. First do this` (go-slide-creator-6or2).

A list is ordered when EVERY entry carries a prefix and the numbers count up by one with no gaps. That is the shape an author writing an ordered list produces, and it cannot be reached by accident. It renders with one marker per item and draws no finding:

- **from 1** — auto-numbered: `<a:buAutoNum type="arabicPeriod"/>` on every paragraph, with the typed prefixes removed from the text;
- **from a later number** (`["4. …", "5. …", "6. …"]`, steps continued from the previous slide) — the typed numbers stay in the text and the layout's glyph is dropped (`<a:buNone/>`), so the list reads 4, 5, 6 (go-slide-creator-zdzk2). It is not auto-numbered with `startAt`: PowerPoint continues a list only when every paragraph repeats the same `startAt`, and LibreOffice restarts at `startAt` on each such paragraph ("4. 4. 4."), so the typed number is the one form every renderer draws the same.

Anything else keeps the text verbatim, glyph included, and draws this finding:

- a partially numbered list (`["1. …", "…", "3. …"]`)
- a list that repeats a number or skips one
- a list of one item (a single line opening with a number is prose — `"2024. A big year"` — and is exempt entirely)

The same rule holds outside placeholders. In `shape_grid` text, two or more consecutive lines numbered 1, 2, 3 … are auto-numbered; a lone `"2. Enabler bar: funded first"`, a run that starts above 1 and a number after an unnumbered line keep the number as typed (they used to be stripped to an auto-numbered paragraph that rendered "1."). Titles, body text and table cells never convert a leading number.

`repair_slide(kind: "renumber_bullets", params: {path})` renumbers the list from 1; `params: {path, strip: true}` removes the prefixes instead.

```json
{
  "path": "/slides/2/content/body",
  "code": "NUMBERED_LIST_NOT_APPLIED",
  "message": "slide 3: 2 of 3 bullets start with a typed \"N. \" but the list does not count up by one on every bullet, so the numbers print beside the layout's bullet glyph as a double marker — number every bullet consecutively (from 1 the engine supplies the numbers; from a later number the typed ones replace the glyph) or drop the prefixes",
  "fix": { "kind": "renumber_bullets", "params": { "path": "/slides/2/content/body", "prefixed": 2, "total": 3, "expected_format": "1. , 2. , 3. …" } },
  "action": "review"
}
```

### `LOW_CONTRAST_HIGHLIGHT`

**Action:** `review`
**Pattern:** `value-chain`
**Fix kind:** *(none — an authoring choice)*

Emitted when a pattern's AUTHORED highlight colour does not read as a highlight against the structure it sits in. Value-chain steps are the accent's Lighter 80% swatch (go-slide-creator-x5m8f; a neutral `dk1` 16% tint before it); against that base the bar is 1.6:1 of lightness contrast (the tonal system's `tonalEmphasisMin`, which every shipped template's own accent clears against its swatch), below which the highlighted step merges into the chain.

Contrast between two scheme slots is template-dependent, which is what made this invisible: value-chain's old fixed default of `accent2` on `dk2` measured 1.48:1 on warm-coral, where the highlighted step was indistinguishable from its neighbours (go-slide-creator-ah5s). The DEFAULT is chosen by that measurement — the first of `accent1`, `accent2` … `accent6`, `dk2` that clears the bar — so it cannot fail; only an authored `highlight_color` can, and it is honoured rather than overridden.

```json
{
  "path": "/slides/1/pattern",
  "code": "LOW_CONTRAST_HIGHLIGHT",
  "message": "slide 2: value-chain: value-chain highlight_color \"accent3\" reads at 1.59:1 against the step fill (the accent's Lighter 80% swatch) — below 1.6:1 the highlighted step is not distinguishable from its neighbours; omit highlight_color to let the engine pick an accent that clears the bar",
  "action": "review"
}
```

### `STENCIL_LOW_CONTRAST`

**Action:** `review`
**Pattern:** *(none — stencil slide, see `docs/STENCILS.md`)*
**Fix kind:** *(none — pick another stencil or restyle the slot in the pack)*

Emitted at `/slides/{i}/stencil/values/{slot path}` when a filled slot's text colour (its first run's `solidFill`, else the shape style's font colour, else `tx1`) fails WCAG AA for its size against the fill behind it: the slot's own fill, else the topmost earlier stencil shape that contains it, else the slide background. Stencil shapes are cloned as drawn, so unlike `shape_grid` text the renderer never recolours them (no `contrast_predicted` / `contrast_autofixed` counterpart). Gradient, picture and translucent colours are not measured; `contrast_check: false` on the slide skips it.

Stencil slots also use existing codes at the same value path, measured with the shape grid's font metrics against the slot's text frame (shape size minus insets) at the authored size: `fit_overflow` (`shrink_or_split`, `fix.params.max_chars`) when the text needs more height than the slot has and the slot has no `normAutofit` (or not even the 25% shrink floor fits); `TEXT_BELOW_READABLE_MIN` when the authored size, or the size `normAutofit` is predicted to shrink to, is under the viewing-mode floor. `spAutoFit` slots grow and are not reported.

```json
{
  "path": "/slides/2/stencil/values/steps/1/heading",
  "code": "STENCIL_LOW_CONTRAST",
  "message": "slot \"steps[1].heading\" text #0D1B2A on the slot's fill (#0D1B2A) has contrast 1.0:1, below the 4.5:1 WCAG AA minimum; the renderer does not recolour stencil shapes — pick another stencil or restyle the slot in the pack",
  "action": "review"
}
```

### `SWIMLANE_FLOW_AMBIGUOUS`

**Action:** `review`
**Pattern:** `swimlane`
**Fix kind:** *(none — an authoring choice)*

Emitted when a `swimlane` step column holds a step in more than one lane and `values.flow` is not set. The arrows are then derived — down each column, top lane first, then on to the next column — which is the process only when every column holds one step. Three teams authored side by side (`Submit request` / `Triage` in column 0, `Receive update` / `Investigate` / `Fix bug` in column 1, …) drew `Fix bug → Approve fix`, and nothing said the order could be stated (go-slide-creator-v786r).

Either give every step its own column (one non-empty entry per column, empty strings in the other lanes), or keep the layout and state the order in `values.flow` as `[lane, step]` pairs (both 0-based), one per step in the order the process visits them. `flow` is validated: each pair must name a non-empty step and may not repeat the pair before it.

```json
{
  "path": "/slides/3/pattern",
  "code": "SWIMLANE_FLOW_AMBIGUOUS",
  "message": "slide 4: swimlane: swimlane step column 0 holds a step in 2 lanes and values.flow is not set, so the arrows run down each column, top lane first, then on to the next column — which is the process only by accident; give every step its own column (empty strings elsewhere), or state the order in values.flow as [lane, step] pairs, e.g. [[0,0],[1,0],[1,1]]",
  "action": "review"
}
```

### `MISSING_ALT_TEXT`

**Action:** `review`
**Pattern:** *(none — accessibility lint)*
**Fix kind:** `provide_value`

Emitted when a visual has no `alt` text (empty or whitespace-only): an image or icon asset sourced from `path`, `url`, or `svg_data`, or a chart, diagram or table. Bundled built-in icons referenced by `IconInput.name` are exempt — the qualified bundled name itself supplies an implicit caption (`preview_icon` returns it via the `alt` field).

The lint walks six surfaces:

- `slide.content[].image_value` (`ImageInput.Path` / `ImageInput.URL`)
- `slide.shape_grid.rows[].cells[].image` (`GridImageInput.Path` / `GridImageInput.URL`)
- `slide.shape_grid.rows[].cells[].icon` (cell-level `IconInput`)
- `slide.shape_grid.rows[].cells[].shape.icon` (shape-overlay `IconInput`)
- `slide.content[].chart_value` / `slide.content[].diagram_value`, and the `diagram` key of an author-written `shape_grid` cell
- `slide.content[].table_value`, and the `table` key of an author-written `shape_grid` cell

A chart, diagram or table always renders, with a description derived from its own payload when the author wrote none (`"Bar chart, Quarterly revenue ($M). 4 categories, 1 series (Revenue), values from 34 to 48."`, `"Process flow. 5 steps."`, `"Table, 4 columns by 5 rows. Columns: Segment, FY25 revenue, FY26 revenue, Change."`). The finding says the derivation is in use, not that the visual is broken — only the author knows what the visual is FOR.

**Pattern-expanded cells are exempt.** The fit-report walker expands named patterns into a `shape_grid` before the lint runs, so a `table-highlight` or `chart-insights-split` slide carries cells the author never wrote and cannot annotate. Grid-level `diagram` and `table` cells are therefore only checked on slides whose `shape_grid` is the author's own. Grid `image` and `icon` cells need no such gate — a pattern's placeholder assets carry no `path` / `url` / `svg_data`, so the source test already exempts them.

The finding never blocks render — it appears as a `review` action so agents that optimize only for `passes validation` cannot ship visually-fine but accessibility-incomplete decks. Because the action is `review`, `score_deck` deducts 5 points per occurrence from the affected slide's score (and from the overall correctness axis), creating scoring pressure to set alt text.

`fix.params` carry the asset `kind` (`image_value`, `image`, or `icon`) and the `source` field (`path`, `url`, or `svg_data`) so an agent can route the fix to the right authoring surface. For a chart, diagram or table the `kind` is `chart` / `diagram` / `table` and `on` names the payload field to set `alt` on (`chart_value`, `diagram_value`, `table_value`, `diagram`, `table`) — there is no `source`, because the visual is generated rather than loaded.

```json
{
  "path": "/slides/0/content/0/image_value",
  "code": "MISSING_ALT_TEXT",
  "message": "slide 1: image_value sourced from path is missing alt text — set alt for screen-reader accessibility",
  "fix": {
    "kind": "provide_value",
    "params": { "field": "alt", "kind": "image_value", "source": "path" }
  },
  "action": "review"
}
```

```json
{
  "path": "/slides/0/content/1/diagram_value",
  "code": "MISSING_ALT_TEXT",
  "message": "slide 1: diagram has no alt text — a screen reader gets the description derived from its data; set alt to one sentence saying what it shows",
  "fix": {
    "kind": "provide_value",
    "params": { "field": "alt", "kind": "diagram", "on": "diagram_value" }
  },
  "action": "review"
}
```

### `DUPLICATE_TITLE`

**Action:** `review`
**Pattern:** *(none — deck-level content lint)*
**Fix kind:** `shorten_title`

Emitted when two or more content slides share the same title text after case-folding and collapsing whitespace runs. The earliest occurrence is treated as canonical and is not annotated — every later slide in the duplicate group carries the finding so agents can target the renaming work without re-touching the original.

Slide selection:

- Title slides (cover, "Thank You", "Q&A") and section dividers are exempt — these slide types legitimately repeat phrasing across decks and sections.
- A slide is treated as a content slide when (a) its `slide_type` is set to anything other than `title` / `section`, or (b) it carries a `shape_grid`, `pattern`, or `compose` block, or (c) `inferSlideType` does not classify it as `title` / `section`.
- An empty or whitespace-only title is ignored; the finding requires non-empty text.
- Pages after the first of a `split_slide` table are exempt: they share the author's title by construction (and carry a default ` ({page}/{total})` marker), and `DECK_MONOTONY` counts them as one exhibit.

`fix.params` carry `duplicate_of_slide` (1-based slide number of the earliest occurrence), `duplicate_slide_numbers` (sorted 1-based slide numbers of every slide in the group), `duplicate_count` (group size), and `placeholder_id` (the title placeholder the duplicate text lives on) so the agent can quickly compose a rename without re-walking the deck.

```json
{
  "path": "/slides/4/content/title",
  "code": "DUPLICATE_TITLE",
  "message": "slide 5: title duplicates slide 3 (3 slides share this title: 3, 5, 8); rename so each headline announces a distinct point",
  "fix": {
    "kind": "shorten_title",
    "params": {
      "duplicate_of_slide": 3,
      "duplicate_slide_numbers": [3, 5, 8],
      "duplicate_count": 3,
      "placeholder_id": "title"
    }
  },
  "action": "review"
}
```

### `TITLE_NOT_ACTION`

**Action:** `review`
**Pattern:** *(none — content lint)*
**Fix kind:** `review` (advisory)

A content slide's title is not an action title (go-slide-creator-d830i, go-slide-creator-kuurd). Three checks, named in `fix.params.reason`:

- `too_long` — more than 15 words: an action title states one claim and holds on two lines.
- `stock_label` — a generic label: Overview, Summary, Executive summary, Key metrics, Key findings, Next steps, Background, Recommendations, Results, Options, Roadmap, … or a short (at most four words) `<topic> overview / analysis / update / summary / highlights / metrics / review / results / deep dive` title ("Revenue Overview", "Margin Analysis").
- `no_verb_or_number` — no digit and no verb from the action-title lexicon (an `-ed` / `-s` form counts) at any length. Titles of six words or more written in sentence case are taken as sentences even when the verb is outside the lexicon (the check is biased toward false negatives). A continuation marker — "(1/2)", "(cont.)" — is not a number in the claim.
- `topic_label` — the same test on a slide that sets a `takeaway`, for a bare label of **at most four words** ("Savings funnel", "Monthly spend trend", "Savings by lever (1/2)"). A two- or three-word label over a takeaway is still a slide without a headline; six of them scored 100 (go-slide-creator-wwmod). The message tells the author to promote the takeaway to the title.

`too_long` and `stock_label` apply even when the slide sets a `takeaway`; a longer topic phrase with a takeaway stays acceptable (the DeckSpec title + takeaway convention), only the short label is reported. Exempt: cover, section, title-type and blank slides; `agenda`, `agenda-with-images` and `next-steps` pattern slides (the DeckSpec `next_steps` closer, "Next steps", is a label by convention); navigation titles (Agenda, Contents, Appendix, Q&A, Thank you, …); and a short label (four words or fewer) on the deck's last slide — a courtesy closer is judged by `CLOSING_WITHOUT_NEXT_STEPS` instead.

**Relaxed where the title box is small (go-slide-creator-qqaeu).** `no_verb_or_number` and `topic_label` are not reported when the slide resolves to a layout whose title box holds fewer than about eight words (under 48 characters by `TitleBudgetChars`, the figure `list_slide_kinds` budgets shows): a 30-character box can only carry a topic, and the check no longer asks for what the layout cannot hold. `too_long` and `stock_label` still apply.

Review weight: 5 points on the slide. It is exempt from the problem-slide share; it is advice and never blocks by default: `score_deck`'s gate criterion `max_topic_title_pct` (default 0 = off; opt in with e.g. 25) fails a deck when more than that share of its slides — and at least two — carry the finding (reason `N of M slides lack an action title (X%, TITLE_NOT_ACTION) — exceeds max_topic_title_pct 25`). `fix.params` carry `placeholder_id`, `current_words`, `max_words` (15), `reason` and a `hint`.

```json
{
  "path": "/slides/2/content/0",
  "code": "TITLE_NOT_ACTION",
  "message": "slide 3: title \"Market Overview\" is a stock label, not the slide's point — state the conclusion the slide proves",
  "fix": { "kind": "review", "params": { "placeholder_id": "title", "current_words": 2, "max_words": 15, "reason": "stock_label" } },
  "action": "review"
}
```

### `DATA_WITHOUT_SOURCE`

**Action:** `review`
**Pattern:** *(none — content lint; the message names the data pattern)*
**Fix kind:** `provide_value` (`params.field: "source"`)
**Emitted at:** preflight (validate / preview / score / generate `fit_report`), from the authored slide before pattern or compose expansion

A slide shows data but cites no source (go-slide-creator-cuszt). Data means a `chart` content item, a chart-shaped `diagram`, a `table` with a digit in any body cell, or one of the numeric patterns: `chart-insights-split`, `waterfall-bridge`, `horizontal-bar-with-callouts`, `kpi-2up` … `kpi-6up`, `kpi-inline`, `stat-hero`, `hero-detail`, `metric-list` (also as a `compose` segment), a `table-highlight` whose text-scale cells hold a figure (`"$1.2m"`, `"25k"` — DeckSpec `option_matrix` with `scale: "text"`), a comparison that sets figures against each other (go-slide-creator-0d9xy: a `comparison-2col` row with a figure on both sides — `"€320k fee"` against `"€410k fee"`, `"4 weeks"` against `"5 weeks"` — or a `stylish-panels` / `card-grid` with a figure in every panel or card body, the renderings a DeckSpec `comparison` of three or more columns compiles to; a figure is a money amount, a percentage or scaled number, or a count with its noun, and a calendar year is not one), or any of these inside `shape_grid` cells, nested grids and cell-hosted patterns (DeckSpec `table` and `regions` compile to grids; go-slide-creator-q2emv, go-slide-creator-1jtn7). Qualitative patterns (`matrix-2x2`, Harvey / RAG `table-highlight`, `capability-heatmap`), comparisons in words or with a figure on one side only, word-only tables, and title / section slides are exempt. The same rule decides which slides take the deck default below. A slide counts as sourced when `slide.source` is set, **or** a `chart-insights-split` / `stat-hero` carries `values.source` (input normalisation lifts that value into `slide.source`, merged with an existing slide source, duplicates dropped, so it renders in the same source zone as every other source), **or** a `chart_value` carries a `footnote` (rendered at the chart's bottom), **or** the deck sets a default: raw top-level `source` / DeckSpec `meta.source` is applied by input normalisation to every data slide that has none of the above (go-slide-creator-mp2p4). Review weight: 5 points on the slide, emitted by `validate_input`, `validate_deck_spec` (mapped to `slides[N].source`) and `score_deck`; it is not a gate criterion and does not count toward the problem-slide share. `fix.params.data` names what was found (`"a chart"`, `"a table of figures"`, `"a matrix of figures"`, `"a comparison of figures"`, `"the kpi-4up pattern"`). On the DeckSpec path the finding maps to `semantic_path` `slides[N].source`.

**The source zone.** Every source on a generated slide renders once, in the chrome frame's source band: 10pt italic, the text colour (`tx1`) muted to ~60% (`lumMod 60000` / `lumOff 40000`), left-aligned on the content column (same 0.1in text inset as the title and footer), directly above the footer. The band is reserved before content is laid out, so patterns centre in the space above it, and it keeps at least 12pt between itself and the takeaway band or the content above. A pattern expanded on its own (`expand_pattern`, no chrome) still draws its `values.source` in its grid.

```json
{
  "path": "/slides/2/source",
  "code": "DATA_WITHOUT_SOURCE",
  "message": "slide 3: shows the kpi-4up pattern but cites no source — set the slide's source (origin and base, or \"Illustrative\") so the numbers can be traced",
  "fix": { "kind": "provide_value", "params": { "field": "source", "data": "the kpi-4up pattern" } },
  "action": "review"
}
```

### `QUALITY_GATE`

**Severity:** `warning` (advisory: keeps its score, never blocks)
**Emitted at:** `validate_deck_spec`, `render_deck_spec`, `semantic validate`, `semantic render`; reported on `slides`

Not a fit finding. The DeckSpec surfaces report it when the quality gate fails
on a criterion no single finding accounts for: the structural score is under
`min_score`, more than `max_topic_title_pct` of the slides lack an action
title, the composition score is under `min_composition_score`, or more than
`max_problem_slides_pct` of the slides carry findings. A slide counts toward that share only for an actionable finding: warning/error, a substantive review defect or a composition fault. `SLIDE_UNDERUSED`, `SPARSE_*`, `TYPE_HIERARCHY_FLAT`, `TITLE_ORPHAN` and the other infos never count, and a deck of fewer than 12 slides needs at least five such slides as well as the percentage (go-slide-creator-gpsyz). An approving `submit_visual_review` clears a gate reason whose findings are judgement calls (type scale, title shape, airiness, composition faults, a score or share lost on those); P0/P1/substantive reasons, content drops and exemplar copy keep `reviewed_deterministic_blockers`. The message is the
gate's own sentence (a score reason ends `(lost on: slide N (index i) CODE -points: <fix>; ...)`, the three costliest findings, each with its remedy; the problem-slide-share and substantive-review reasons carry the same list when the score reason does not) followed by the advisories counted (the first six); every
other gate failure is carried by the finding that caused it
(go-slide-creator-x9rhq). `evidence.criterion` names the criterion
(`min_score`, `max_topic_title_pct`, `min_composition_score`,
`max_problem_slides_pct`) and `evidence.counted[]` lists every advisory
counted as `{code, path}` — findings of the same response, whose fixes clear
the gate.

```json
{
  "code": "QUALITY_GATE",
  "severity": "warning",
  "blocking": false,
  "path": "/slides",
  "message": "quality gate: 2 of 5 slides lack an action title (40%, TITLE_NOT_ACTION) — exceeds max_topic_title_pct 25 — advisories counted: TITLE_NOT_ACTION at /slides/1/title, TITLE_NOT_ACTION at /slides/3/title",
  "evidence": {
    "criterion": "max_topic_title_pct",
    "counted": [
      {"code": "TITLE_NOT_ACTION", "path": "/slides/1/title"},
      {"code": "TITLE_NOT_ACTION", "path": "/slides/3/title"}
    ]
  }
}
```

### `NO_EXECUTIVE_SUMMARY`

**Action:** `review`
**Pattern:** *(none — deck-level storyline)*
**Fix kind:** `adopt_pattern` (advisory; `params.pattern: "exec-summary"`, `params.kind: "executive_summary"`)
**Emitted at:** preflight (every surface that calls the shared fit collector), reported on `/slides/1`

A deck of six or more slides has no executive summary (go-slide-creator-kuurd): no `exec-summary` or `scqa-summary` pattern (DeckSpec `executive_summary` compiles to one, also as a `compose` segment) and no slide whose title contains "executive summary", "summary", "key takeaways", "at a glance" or "bottom line". A consulting deck opens with the whole answer. Fails `score_deck`'s gate criterion `require_storyline` (reason `deck storyline incomplete (require_storyline: NO_EXECUTIVE_SUMMARY)`); exempt from the problem-slide share. On the DeckSpec surfaces it is a blocking `error` unless waived by `meta.waivers` or by a non-executive `meta.archetype` (`sales_pitch`, `project_roadmap`, `market_analysis`), in which case it is an `info` carrying `waived`.

```json
{
  "path": "/slides/1",
  "code": "NO_EXECUTIVE_SUMMARY",
  "message": "deck of 9 slides has no executive summary — open with the whole answer (3-5 lead-in statements) right after the title slide, or, when the brief calls for none, waive it with meta.waivers: [{\"code\":\"NO_EXECUTIVE_SUMMARY\",\"reason\":\"<why the brief rules it out>\"}]",
  "fix": { "kind": "adopt_pattern", "params": { "pattern": "exec-summary", "kind": "executive_summary", "position": 1 } },
  "action": "review"
}
```

### `CLOSING_WITHOUT_NEXT_STEPS`

**Action:** `review`
**Pattern:** *(none — deck-level storyline)*
**Fix kind:** `adopt_pattern` (advisory; `params.pattern: "next-steps"`, `params.kind: "next_steps"`)
**Emitted at:** preflight, reported on the closing slide's title

The last slide of a deck of three or more is a courtesy closer — titled "Thank you", "Thanks", "Questions", "Any questions?", "Q&A" or "Discussion" — and the deck never states its ask: no `next-steps` pattern slide (DeckSpec `next_steps`) and no slide title containing "next step", "decision", "we ask", "the ask", "approve", "call to action" or "action plan" (go-slide-creator-kuurd). Fails `score_deck`'s gate criterion `require_storyline`; exempt from the problem-slide share. On the DeckSpec surfaces it is a blocking `error` unless `meta.waivers` names it with a reason. End on the ask, or retitle the closer as the action ("Approve the pilot budget by 15 March to launch in Q3").


A DeckSpec `next_steps` slide counts even when it degraded to a bullet list (an action over its 90-character budget): the slide still lists the actions, and `SEMANTIC_PATTERN_DEGRADED` names the field to shorten, so the closer is not reported as stating no next steps (go-slide-creator-0cnjg).
```json
{
  "path": "/slides/8/content/0",
  "code": "CLOSING_WITHOUT_NEXT_STEPS",
  "message": "slide 9: the deck closes on \"Thank you\" and never states its next steps — end on the ask: owners, dates and the decisions requested",
  "fix": { "kind": "adopt_pattern", "params": { "pattern": "next-steps", "kind": "next_steps" } },
  "action": "review"
}
```

### `SLIDE_TEXT_DENSE`

**Action:** `review`
**Pattern:** *(none — content lint)*
**Fix kind:** `split_bullets` (`params.max_items: 6`) for a plain-bullet wall, `rewrite_field` (advisory) otherwise
**Emitted at:** preflight, reported on the densest body item

A content slide's placeholder body text is a wall (go-slide-creator-fle6s): any of

- more than **six bullets** in one placeholder;
- more body words on the slide than the viewing-mode budget — **80** for `viewing_mode: "present"` (the default; the same budget as one placeholder's `BODY_TOO_LONG`, so a `reduce_text` repair clears both), **110** for `"read"`;
- a bullet that wraps past **two lines** at the size generation renders the placeholder (template size, density-normalised), measured when the template's layouts resolve.

Body text means `text`, `bullets`, `body_and_bullets`, `body_and_lead` and `bullet_groups` items other than titles and subtitles; pattern text is budgeted by each pattern's own `BODY_TOO_LONG` checks. `fix.params.limits` lists the limits tripped (`bullets`, `words`, `long_bullets`) beside `words` / `max_words`, `bullets` / `max_bullets` and `long_bullets` / `max_lines_per_item`. Review weight: 5 points, and it counts toward the problem-slide share. Split the slide or cut the bullets that restate the title.

```json
{
  "path": "/slides/1/content/1",
  "code": "SLIDE_TEXT_DENSE",
  "message": "slide 2: text wall — 7 bullets (max 6); an audience reads a slide at a glance, so split it or cut to the points that prove the title",
  "fix": { "kind": "split_bullets", "params": { "limits": ["bullets"], "bullets": 7, "max_bullets": 6, "max_items": 6, "words": 63, "max_words": 80 } },
  "action": "review"
}
```

### `TITLE_TOO_LONG`

**Action:** `review`
**Pattern:** `placeholder`
**Fix kind:** `shorten_title`

A content slide's title fits its placeholder but renders on three or more lines at the size generation writes. A headline over two lines stops reading as one claim. It replaces the `title_wraps` notice for that title; titles that do not fit comfortably are still `title_wraps` (`shrink_or_split`) or `TITLE_OVERFLOW`. Cover and section titles are exempt (go-slide-creator-d830i). `fix.params`: `current_chars`, `rendered_lines`, `max_lines` (2) and `max_chars` — the longest word prefix that fits in two lines.

**Rail titles (go-slide-creator-40rym).** A title that stands in a side rail column (a left-edge title beside the content) wraps by design and grows down its own column. For it `TITLE_TOO_LONG` and the `title_wraps` notice are not emitted; only an overflow (`TITLE_OVERFLOW`) is reported. It shrinks down to 11pt before a word would break mid-word, and a title-role `TEXT_BELOW_READABLE_MIN` never blocks the deck (titles never block).

### `TEXT_EXCEEDS_SHAPE`

**Action:** `review` for predicted overflow below 2×; **`shrink_or_split` (blocking)** for predicted overflow at least 2× or a measured pattern failure
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `widen_shape_text_area` (advisory; patch the pattern or grid)
**Emitted at:** preflight (validate / preview / score), deterministic geometry — from a pattern's own `PostExpandWarnings` — and, for native diagrams, at preflight and generation from the written shapes

**Two sources, two confidences (go-slide-creator-rxkt).**

| Source | What it knows | Action |
|--------|---------------|--------|
| The deterministic geometry detector (below) | It *estimates* the text box from the authored size and preset geometry. A 15% deficit may render correctly after shrinkage, but a 2× deficit is too large to leave as informational. | `review` below 2×; `shrink_or_split` at 2× or more |
| A pattern's `PostExpandWarnings` | The pattern has *measured* that the text cannot fit at its own readable floor, after giving up every adjustment it has (`numbered-step-strip` surrenders notch depth first, then type size down to 12pt; `process-grid-2row` widens its row-label column to 22%, then shrinks the label to 12pt; `icon-row`, `matrix-2x2`, `process-grid-2row`, `process-flow[-compact]` and `numbered-step-strip` stacked-box / toc also report `BODY_TOO_LONG` when their rows' written fit exceeds the template's content area, measured after any takeaway / source band; `stat-hero` steps its figure down to 28pt and its label to 14pt before reporting `BODY_TOO_LONG` for a segment or cell too small for it). The mid-word break is certain. | `shrink_or_split` — **the default quality gate fails** |

That split is what lets the gate block a real defect without failing decks that render correctly. Before it, a deck whose chevrons rendered as "Internationalisatio / n programme" scored 85 with `quality_gate.passed = true`.

**Native diagrams (go-slide-creator-v74wv).** A native diagram (`pyramid`, `value_chain`, ... in a body placeholder, `shape_grid` cell or `compose` segment) writes its text at fixed sizes, so a word wider than its shape cannot be shrunk away. validate lays the diagram out with the generator's own builders in the placeholder / region it gets and scans the written shapes (`pptx.UnfitWords`: each word at its written size and stored autofit shrink against the preset's text rectangle less the written insets and the paragraph's `marL` / `marR`); generation runs the same scan on the group it writes. Both report one finding per diagram at the authored diagram path (`.../diagram_value` or `.../diagram`), `pattern` = the diagram type, `fix.kind` `widen_shape_text_area` with `params` `diagram_type`, `words` (every broken word), `word` / `required_pt` / `available_pt` (the worst), `hint`. Action follows the geometry detector: `review` below 2×, `shrink_or_split` at 2× or more.

**What the writer saves is not reported.** The margin clamp gives a word that does not fit inside the 0.5 cm margin the margin back, with 5% of room over its measured width (20% when the template's face is host-dependent and measured in the Liberation Sans stand-in — LibreOffice draws Segoe UI as the much wider Verdana): a word handed exactly its width wrapped its last glyph ("Desig / n"). A paragraph's `marL` / `marR` count against the line. A normAutofit body above 12pt shrinks (never below 12pt or 60%) until its widest word fits, so the geometry detector does not report a word that shrink rescues. A clamp that takes every margin to zero writes explicit zero insets instead of falling back to the renderer's 0.1" default.

A word in a shape_grid shape's text is wider than the text rectangle the shape's preset geometry leaves after text insets, so the renderer breaks it mid-word or the shape outline clips it. The widest whitespace-delimited word of every paragraph (single glyphs such as arrows are ignored) is measured with the template body font at the size the renderer uses (authored size floored to 12pt, default 14pt, bold honoured) and compared with the geometry's text width per ECMA-376 `presetShapeDefinitions`: `chevron` keeps `w − 2·min(w,h)·adj`, `homePlate` `w − min(w,h)·adj/2`, `diamond` / `triangle` / `flowChartDecision` `w/2`, `ellipse` `w·0.707`, `hexagon` / `octagon` their inset rectangles, `trapezoid` `w − 2·(w/3)·adj/maxAdj` (`maxAdj = 50000·w/min(w,h)`), everything else the full width. The uniform 0.5 cm shape text margin applies on each side unless the text authors that `inset_*` side, clamped as the writer clamps a shape too narrow for its widest word (so a word that fits the bare text rectangle is never reported). Charts, tables and images are not measured.

Grids produced by named patterns are expanded first (paths rooted at `/slides/{i}/pattern`), and nested sub-grids are resolved inside their parent cell like the renderer does. One finding is emitted per slide: `path` is the first offending cell, `fix.params.cells` lists every offending cell path, and `word` / `required_pt` / `available_pt` / `geometry` describe the highest overflow ratio. If even the narrowest glyph cannot fit, `minimum_glyph_pt` and `patch_path` identify the non-convergent case: lower `pattern.max_height_pct` (or explicit `pattern.bounds.height`, which takes precedence) for pointed shapes, change pointed step types to `step`, or widen/change raw-grid geometry. No `repair_slide` call is offered because its text-reduction directive cannot change this geometry.

```json
{
  "pattern": "numbered-step-strip",
  "path": "/slides/6/pattern/values/steps/0/label",
  "slide_number": 7,
  "debug": { "locator": "/slides/6/pattern/rows/0/cells/0/shape/text" },
  "code": "TEXT_EXCEEDS_SHAPE",
  "message": "5 shapes have words wider than their text area (Attract, Convert, Onboard, Retain, Advocate); worst: \"Advocate\" needs 59pt but the chevron shape leaves 0pt of text width after geometry and insets — it will break mid-word or be clipped",
  "fix": { "kind": "widen_shape_text_area", "params": { "cells": ["/slides/6/pattern/rows/0/cells/0/shape/text", "…"], "word": "Advocate", "required_pt": 59.2, "available_pt": 0, "geometry": "chevron", "patch_path": "/slides/6/pattern/max_height_pct", "hint": "even one glyph cannot fit: widen the text area by reducing the height of this pointed shape or changing its geometry; shortening the label alone cannot work" } },
  "action": "shrink_or_split",
  "measured": { "width_emu": 751840, "height_emu": 0 },
  "allowed": { "width_emu": 0, "height_emu": 0 }
}
```

### `PATTERN_CONTENT_MISMATCH`

**Action:** `review`
**Pattern:** the pattern that was asked for
**Fix kind:** `swap_pattern` (`params: {from, to}`)
**Emitted at:** preflight, from the authored `slides[].pattern.values`

Every other check asks whether the content **fits**. This one asks whether it **belongs**. The calibration corpus's `B07_wrong_pattern` draws three KPIs as a timeline and a four-month implementation plan as a 2×2 quadrant matrix: the field counts are right, nothing overflows, and a human graded the deck 30/100 while every geometric detector saw a clean slide.

Three rules, each requiring **every** item to match so a single odd entry cannot trip it:

| Pattern | Fires when | Swap to |
|---------|-----------|---------|
| `timeline-horizontal` | 3+ stops where every `label` is a measurement (`$48M`, `118%`, `41d`) and no `date` is a period — the axes are inverted | `kpi-Nup` sized to the stop count |
| `matrix-2x2` | all four quadrant headers name points in time (`January`, `Q3`, `2026`) — a 2×2 shows two dimensions crossing, and dates run along one | `phase-roadmap` |
| `process-flow` / `process-flow-compact` / `pyramid` | 3+ items where every step label or tier is a short (≤3-word) label carrying a figure (`EMEA $12M`) — measurements side by side, not stages that follow one another | `kpi-Nup` sized to the item count |

What deliberately does **not** fire, because a false mismatch on a conforming deck is worse than a miss (the previous attempt at this signal, `pattern_overcrowded`, fired on every conforming timeline and 2×2 alike — go-slide-creator-wrsb):

- A **bare number** is a count, not a measure: a timeline stop reading `2026` or `3` is fine.
- A timeline of metrics against **real periods** (`$12M` at `Q1`) is a trend, and is correct.
- **One** named stop among measurements, or one non-date quadrant among three dates, clears the rule.
- A process step that **mentions** a figure in prose ("Collect the first $1M in deposits") is still a step; only short label-plus-figure items count.
- Fewer than 3 items is too few to judge.

```json
{
  "pattern": "timeline-horizontal",
  "path": "/slides/2/pattern",
  "code": "PATTERN_CONTENT_MISMATCH",
  "message": "slide 3: every stop on this timeline is a measurement (\"$48M\") against a label that is not a period (\"Revenue\") — this is a set of metrics, not a sequence in time",
  "fix": { "kind": "swap_pattern", "params": { "from": "timeline-horizontal", "to": "kpi-3up" } },
  "action": "review"
}
```

### `HOUSE_SHAPE_FORCED`

**Action:** `info`
**Pattern:** `strategy-house` (also reached from the DeckSpec `pillars` kind)
**Fix kind:** none — the message names the edit
**Emitted at:** preflight, from the pattern's `PostExpandWarnings`

A strategy house whose content was pressed into the default one-band, equal-pillar shape (go-slide-creator-qad87). The house renders; the finding is a nudge that the pillar count and the levels should follow the content. Two rules:

| Fires when | Suggests |
|-----------|----------|
| a foundation band (the `foundation` string, or a string level of a listed foundation) splits on `·` `•` `\|` `;` `,` `/` `+` `&` into 3–5 items that are each short (≤30 characters, ≤4 words) — `"People · Technology · Data"` | writing that level as a list of cells: `"foundation": [["People","Technology","Data"]]` |
| a pillar has no `body` while another pillar carries 3 or more bullets | giving it its own points, merging it into a neighbour, or moving it to the beam or a foundation level |

A band that reads as one statement (`"Governance, security and cost tracking for every production agent"`) does not fire, nor does an empty pillar beside one- and two-bullet neighbours.

```json
{
  "pattern": "strategy-house",
  "path": "/slides/4/pattern",
  "code": "HOUSE_SHAPE_FORCED",
  "message": "slide 5: strategy-house: strategy-house foundation joins 3 separate items into one band; give each its own box by writing the level as a list — \"foundation\": [[\"People\",\"Technology\",\"Data\"]] — or keep the band if they are one idea",
  "action": "info"
}
```

A strategy house also reports `BODY_TOO_LONG` from the same hook when its levels need more height than its region has: first when the gable has to flatten below the pitch that reads as a roof, then when the pillar rows are squeezed and their text is written smaller. Shorten the pillars, drop a level, or give the house a taller region (a full slide rather than a `compose` segment).

### `SPARSE_FILL`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `add_detail_or_resize` (advisory by design: on a pattern slide the finding comes from structural canvases — `bmc-canvas`, `matrix-2x2`, `journey-maturity-model`, `pyramid` — where a `max_height_pct` cap that clears it flattens the figure to a 25–35% strip, so the remedy is content, go-slide-creator-rijnv)
**Emitted at:** preflight, deterministic geometry

A filled shape covering more than **10% of the slide area** holds text whose estimated wrapped block (word-wrapped at the shape's text width, 1.2 line height) covers less than **20% of the shape** — a large, mostly empty coloured box (e.g. `kpi-3up` cards with one number, tall process boxes with a two-word label). Fills of `none` / transparent, alpha below 20%, or the background colours `lt1` / `bg1` / white do not count as filled. One finding per slide; `fix.params.cells` lists the offending shapes and `max_text_area_pct` the densest of them. Fix by adding detail, capping the grid height (`bounds` / `max_height_pct`), or switching to a compact / unfilled variant. A `trapezoid` or `triangle` shape (a `pyramid` tier) is a silhouette whose sloped flanks are the form, and is never reported (go-slide-creator-qjk6z). A shape whose text includes a figure set at 28pt or more (a KPI card framing its value) is a display card and is not judged by text area.

```json
{
  "pattern": "kpi-3up",
  "path": "/slides/8/pattern/values/0",
  "slide_number": 9,
  "debug": { "locator": "/slides/8/pattern/rows/0/cells/0/shape" },
  "code": "SPARSE_FILL",
  "message": "3 filled shape(s) each cover >10% of the slide (up to 19%) but their text fills only 7–13% of the box — large, mostly empty blocks",
  "fix": { "kind": "add_detail_or_resize", "params": { "cells": ["/slides/8/pattern/rows/0/cells/0/shape", "…"], "max_text_area_pct": 13, "hint": "add detail, cap the grid height (bounds / max_height_pct), or use a compact / unfilled variant" } },
  "action": "review"
}
```

### `SLIDE_CONTINUED`

A slide that did not fit one frame was split by generation onto `(cont.)` pages that validate did not predict (for example a `regions` slide with a bridge beside text). Warning severity, action `review`, never blocking; 25 composition points and a quality-gate reason. The message names the remedy: `takeaway_placement: beside` or a chart region for a bridge, otherwise fewer or shorter items. Table continuations are intended and not reported (go-slide-creator-hcwrh).

### `SLIDE_UNDERUSED`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `add_detail_or_resize` (advisory); for `process-flow-compact` / `before-after-compact` alone on a slide, `swap_pattern` (`params.to` the full-slide twin `process-flow` / `before-after`, which take the same values; go-slide-creator-rijnv). `kpi-inline` alone also swaps, to `kpi-Nup` with N = its cell count (2-6; same cell values; `overrides.style` `tinted` becomes `tiles`, `solid` is dropped, params carry the translated `overrides`). `spectrum` stays advisory: its one-axis markers have no mechanical two-axis `matrix-2x2` form
**Emitted at:** preflight, deterministic geometry

The union of the slide's content "ink" covers too little of the safe content area (the layout's content zone below the title, as used for `bounds_relative_to_content_area`). This does not count white space between distant elements or count overlapping rectangles twice. Ink is every filled shape with content, every image / icon / diagram / composite cell, a table's planned rows (not its cell: a table is written at its row heights from the top of the cell), accent bars, and — for unfilled text shapes — the estimated text block placed by the text's `align` / `vertical_align`. For the open-by-default patterns (`icon-row`, `quote-cluster`, `comparison-2col`, `stylish-panels`, `before-after[-compact]`, `matrix-2x2`, `framework-grid`, `dual-org-ladder`) and the row lists (`agenda`, `swimlane`, `next-steps`, `numbered-step-strip`) and the open columns of `value-chain` (descriptions), `timeline-horizontal` (dates and descriptions), `driver-tree` (annotations), the circular family (`radial-hub`, `cycle-ring`, `cycle-nodes`, `cycle-intake`, `cycle-figure-eight`, `concentric-rings`: the label rows beside the figure) and `image-text-split` (the text column) an unfilled text cell or standalone icon counts as its content-sized grid slot — the rectangle the tile it replaced filled — including when the pattern is a compose segment. `hero-detail`'s default detail cards — open text beside an accent rule as tall as the card — count as their slot too (`ruledColumnPatterns`: the rule draws the column's edge the way the card fill did); the hero figure above them counts by its glyphs (go-slide-creator-0e0en). `swimlane` has no threshold of its own any more: its step tiles take a share of their lane's height, so a six-step, three-lane flow covers 32–34% on every shipped template and two lanes of bare steps (~26%) still report. An explicitly text-empty filled card is not counted as content and can also receive `SPARSE_FILL`; a fill-only shape with no text field can still be deliberate chrome. Slides that also put content into a non-title placeholder are skipped (the grid then shares the area); a near-empty placeholder slide is `SLIDE_NEARLY_EMPTY`'s business, not this one. Content-sized blocks (KPI rows, before-after panels, card grids) are middle-anchored with equal bands above and below by design and are judged only by their ink share, against a 20% threshold (`kpi-*`, `card-grid`, `before-after`, `before-after-compact`, `strategy-house`, `process-flow`, `arch-stack`, `comparison-2col`; content-sized time-line strips — `phase-roadmap`, `timeline-horizontal` — 22%, a `spectrum` axis 18%, so a three-phase roadmap or four-stop timeline with one-line descriptions passes while bare phase names / labels still report (go-slide-creator-e17xy); other patterns 29%, author-capped bands 45%): boxes are never stretched to fill the zone, so the former "KPI row leaves a 0.75in empty band" clause (and its `largest_empty_band_in` param) is gone (go-slide-creator-wntyw). On DeckSpec renders, the finding maps to the semantic slide and recommends adding useful detail, choosing a denser kind, or merging slides.

**A figure drawn from layers (go-slide-creator-2ym44).** The circular family draws a ring, hub, loop or nest of circles out of the layers of one cell. The figure is the unit — a ring of six nodes reads as one shape the size of its circle, not as six discs — so that cell counts as the bounding rectangle of its layers (`figureCellPatterns`), on a slide of its own, in a compose segment and in a grid cell alike. Counted disc by disc, a six-spoke hub covered 24–28% of a content area it visibly fills. The rectangle is as large as the figure is drawn: a ring capped to a strip, or a small hub beside one figure, still reports.

**Never claims a ceiling the type has not reached (go-slide-creator-y5u85).** The ceiling variant measures the type the slide renders at (`fix.params.rendered_pt`). Within a step of the ceiling it says so ("its type at the ceiling"); with smaller type it says "at 12pt type, under the 18pt this deck's type scale allows here" and its hint names the concrete fix: fewer or shorter items let the type step up, or give the exhibit a companion, add the item that completes it, or merge the slide.

**At the type ceiling (go-slide-creator-jbugk).** The ceiling a grown text may reach follows the template's own body placeholder size (`ContentZone.BodyPt`, plumbed once through `ExpandContext` and the grid): 18pt on a 20pt-body template, 14pt on a narrow one, 20pt for a table (`generator.TableGrowCeilingFor`). A raw grid, table or regions slide whose content spans under 55% of the content area's height with its type already at that ceiling reports `SLIDE_UNDERUSED` with `fix.params.type_ceiling_pt`; a named pattern or compose slide is placed by the composition policy and judged by the coverage rule below, and a compact deck, a hero statement and `sources-list` (a reference list set small by design, as for `EXHIBIT_TEXT_SMALL`) are exempt.

**Pattern slides at the ceiling (go-slide-creator-jbugk, W2-FILL-4).** A pattern slide whose block still spans 45-55% of the content area after the composition policy's growth is reported with this reason (`type_ceiling_pt` in the params). Under 45% the coverage and lower-band rules speak; a `compose` slide is placed on purpose and is not judged. The fix is executable (`swap_pattern` to the full-slide twin) only where a twin exists; otherwise it is advisory and the gate does not count it. Sparse single-row `card-grid` (2-4 cards with bodies) now draws neutral panels at 55-65% of the height, a lone `kpi-Nup` row grows its values to 54/60pt, and a sparse `timeline-horizontal` grows to date 28 / label 18 / body 14, so these report less often.

**A pattern nested in a grid cell** (`rows[].cells[].pattern`) is measured as generation expands it, here and in `VERTICAL_IMBALANCE` / `HORIZONTAL_IMBALANCE`. Unexpanded, its cell read as empty and a slide half filled by a card-grid reported 5% coverage. A slide whose nested pattern cannot be expanded is not judged.

**The threshold depends on whether the author imposed a restrictive size cap** (`fix.params.band_capped_by`):

| `band_capped_by` | threshold | why |
|---|---|---|
| `author` | 45% | the slide sets restrictive `bounds` or `max_height_pct`, so loosening the cap is actionable |
| `pattern` | 29% (20% for the content-sized box patterns `kpi-*`, `card-grid`, `before-after`, `before-after-compact`, `strategy-house`, `process-flow`, `arch-stack`, `comparison-2col`; 22% for the time-line strips `phase-roadmap` and `timeline-horizontal`; 15% for the hero statements `stat-hero` and `pull-quote`, whose white space is the composition) | the pattern derived its height from its content; visible ink rather than padded slots determines sparsity |
| `none` | 29% | a raw grid or a pattern with explicit full-area bounds has no restrictive cap; add content or combine zones, not raise a nonexistent cap |

**Exemplar margin (go-slide-creator-am8kr).** Coverage is measured from glyph widths, so it moves by a point or so with the template's face and with any change to a metric. Every pattern exemplar must clear its threshold by 1.5 points on every shipped template (`TestExemplarsClearTheUnderusedThreshold`), so a wobble cannot report a pattern's own example.

Fires for e.g. an insights-only `chart-insights-split`, a `kpi-inline` capped to a thin band, or a four-stop `timeline-horizontal` (10% of the zone).

**A block over an empty lower third (go-slide-creator-i7yju, go-slide-creator-kgfs1).** Coverage is not the whole rule: a row of KPI cards covers 26–36% of the zone, a row of three short cards or a `before-after-compact` about as much — well over their 20% threshold — while a third of the slide is blank under them, and because the block sits centred `VERTICAL_IMBALANCE` does not name it either. The owner's rule is general — *a slide whose lower third or more is an empty band must not score 100 silently* — and so is the check: every pattern, `compose` block and raw `shape_grid` on a slide with a known content zone is also reported when the band beneath its last ink is **a third or more of the content area** (`slideLowerBandMaxFrac`, and at least 1.25in; the area ends above a takeaway band). It is not added to a slide that already reports `SLIDE_UNDERUSED` by coverage, `VERTICAL_IMBALANCE` (a table reports there, from the same third) or `SPARSE_SINGLE_ROW_FLOW` (a `process-flow` or dots `timeline-horizontal` of short labels), so one empty band costs one finding; `stat-hero` and `pull-quote` are exempt (the white space around one figure or quote is the composition), and a slide with body-placeholder content is not judged. A pattern slide with no full-slide twin carries the executable fix `set_vertical_align` (`align: center`) instead of `add_detail_or_resize` (go-slide-creator-ivzyl): a block the author centred with balanced margins (within 10% of the content area) is accepted as short by its content and is not reported; the fix removes the finding when applied (`TestAThinBlockLowerThirdFindingCentresWhenApplied`).

**What counts as ink (go-slide-creator-1goi6).** Both rules above read the drawn content, not the grid slot it stands in. An open column (every pattern in `openColumnPatterns`) has no tile, so its slot counts only from its top down to the bottom of the text in it (`slotToText`; `before-after` and `icon-row` grow into free height with larger type and spaced bullets, go-slide-creator-9j2tw; `value-chain` grows its type and deepens filled description panels until the chain fills 70% of the area, the text balanced in them, go-slide-creator-v6uh9): four columns of three short bullets in slots grown to the full height used to count as 100% and now measure what they draw. The text block measure also includes each paragraph's `space_after` (the air a pattern spends between bullets), so a column that spreads its bullets is measured as tall as it renders. Open `stylish-panels` columns whose type cannot step up further spend the spare height on that air (at most 1x the body size, up to 85% of the content area; not on pillar tiles or a `compact` deck), and a heading that would end on a lone word no longer keeps a sparse set at the smallest type step when that step leaves the panels under 70% of the area.

What keeps a full-slide pattern clear of it (`TestExemplarsClearTheUnderusedThreshold` holds every full-slide exemplar a point under the third on every template, as well as to its coverage margin): an open kpi-Nup row alone on a slide is grown into the free height and leaves about 28% beneath it; a `value-chain` and a `process-flow` whose steps are sentences have their rows grown to the same 28% (see [PATTERNS.md](PATTERNS.md), `shapegrid.Grid.ComposeBand`). Every other full-slide pattern whose block needs under 70% of the area is scaled as a whole towards it — rows at most 1.6×, type up to two steps while it fits (`shapegrid.Grid.ComposeZoom`, go-slide-creator-cyyiy). What reports: KPI `overrides.style: "tiles"` (tiles keep their content height), one row of short cards, a two-line comparison, and the supporting bands alone on a slide — `kpi-inline`, `before-after-compact` and `process-flow-compact` (by coverage), which are meant for a compose segment or a regions cell. `fix.params`: `empty_band_in`, `empty_band_pct`, `empty_band_side` (`below`), `threshold_pct` (33), `band_capped_by` (`pattern`, `author` or `none`) and a `hint` for the pattern or the cap: add what completes the exhibit, add a takeaway, set the block over a second zone, raise the cap, or move a supporting band into a compose segment.

```json
{
  "pattern": "kpi-3up",
  "path": "/slides/2",
  "code": "SLIDE_UNDERUSED",
  "message": "the KPI row leaves the lower 38% of the content area empty (1.9in; limit 33%) — the slide reads as a strip over a blank band",
  "fix": { "kind": "add_detail_or_resize", "params": { "empty_band_in": 1.9, "empty_band_pct": 38, "empty_band_side": "below", "threshold_pct": 33, "band_capped_by": "pattern", "hint": "use the band: give each KPI a delta or comparator line, add a takeaway, or set the row over a chart, table or text zone (compose / the regions kind); an open kpi-Nup row alone on a slide is grown into the free height, so leave overrides.style and vertical_align unset" } },
  "action": "review"
}
```

The measure is the same on every slide size because a pattern's point sizes follow the canvas (`shapegrid.Grid.CanvasScale`, see [PATTERNS.md](PATTERNS.md)): on a 14.7 x 8.3in designer slide the exemplar of every full-slide pattern is free of this finding and of the imbalance findings, as on the standard slide (`TestExemplarDeckUsesTheContentArea`). `process-flow-compact` alone on a slide still reports: it is a supporting band.

On the DeckSpec surfaces the finding carries the same advice in both tools: `validate_deck_spec` / `semantic validate` report it with `remediation.primary` `{action: "add_detail_or_merge", params: {hint}}`, the kind and hint `render_deck` gives as `recommended_edit` (go-slide-creator-le9d0). A DeckSpec author sees ONE code for an under-filled slide: `SPARSE_FILL`, `SPARSE_PLACEHOLDER` and `sparse_layout` are reported as `SLIDE_UNDERUSED`, once per slide, with a remedy drawn from the deck (the adjacent thin slide to combine with, or the kind's empty optional fields; go-slide-creator-5ovie). `raw_json2pptx` slides, `generate -fit-report` on raw JSON and waivers by the old code keep them as aliases. Whichever producer raised it, the DeckSpec message states one measure: `slide content covers N% of the safe content area (threshold T%) — <reason>`, N being the share of the layout's content zone the slide's content covers (`SPARSE_FILL`: with the empty insides of the large blocks it names taken out; `SPARSE_PLACEHOLDER`: the body placeholder is the zone; `sparse_layout`: grid area over zone area), and the raw findings carry it as `fix.params.content_area_pct` / `threshold_pct` beside their own numbers. The slide's own `SLIDE_UNDERUSED` outranks an alias of it. The remedy always names something concrete: the adjacent thin slide to combine with (a `regions` slide), else a fuller kind for the slide's own (`stat` to `kpi_snapshot`, `plain_list` to `pillars`, `roadmap` to `timeline`, and so on; `fullerKinds`) plus the optional fields it left empty (go-slide-creator-2wl9u).

```json
{
  "path": "/slides/3",
  "code": "SLIDE_UNDERUSED",
  "message": "slide content covers 12% of the safe content area (threshold 45%) — the bounds / max_height_pct cap leaves too little rendered content",
  "fix": { "kind": "add_detail_or_resize", "params": { "content_area_pct": 12, "threshold_pct": 45, "band_capped_by": "author", "hint": "raise or remove the bounds / max_height_pct cap on this slide, add a supporting zone, or merge with another slide" } },
  "action": "review"
}
```

A circular figure (`cycle-ring`, `cycle-nodes`, `cycle-intake`, `cycle-figure-eight`, `radial-hub`, `concentric-rings`) whose ink runs 85% of the content width is bound by its aspect: its ceiling (55% of the height) finding is not reported, since larger type or a larger figure would not fill the rest.

### `grid_violation`

**Action:** `info` by default; `review` when the deck sets a top-level `grid`
**Pattern:** *(none)*
**Fix kind:** `reposition_shape` (advisory: `params.field` = `title_baseline` / `content_top` / `left_margin`, `params.frame` = `template` / `deck_grid`, `current_emu`, `target_emu`)
**Emitted at:** preflight (validate fit-report, `score_deck`, generate fit findings)

Rendered content does not start on the deck's grid lines, so the content jumps when flipping through the deck (go-slide-creator-5ms8c). Every content slide is checked on what it actually renders: the title placeholder it fills (its bottom against the title baseline), the first body / content placeholder it fills (top against the content top, left edge — after generation's side-artwork clamp — against the left edge), its `shape_grid` / pattern block (the top-left of the resolved cells) and its takeaway band (left edge). Unfilled template placeholders are not measured. Slides without a `layout_id` are measured on the layout generation predicts for them. Title, section and closing slides, layouts tagged title-slide / section-header / closing, and true blank canvases are exempt.

**Frame.** By default the frame is the template's content frame (`list_templates` / `examine-template` `grid.content_frame`): the reference one-content layout's title bottom, its body placeholder top (the body line native bullets start on) and its title left edge, moved in with side artwork and narrowed to the template metadata `grid.margin_pct` when declared. Tolerances are one 12pt line for tops and 6pt for left edges, and the finding is `info` (weight 0): `score_deck` lists it without lowering the score. When the deck sets a top-level `grid`, that grid is the frame, the tolerance is the legacy 0.05in, findings are `review`, and pattern / shape-grid blocks are not re-checked (generation snaps them to the deck grid).

**A slide is judged against the layout it sits on (go-slide-creator-7kpcz).** The reference layout's frame is the default, but a slide on a layout with its own title and body geometry (a side-by-side cover, a quote layout, a picture layout) is measured against that layout's frame: its title bottom, the top and left edge of the body placeholder the slide fills (after the side-artwork clamp) and the metadata margin. The designer's geometry is the design, so the placeholders themselves never deviate from it; a `shape_grid` / pattern block or takeaway band that misses the layout's own body line still does. The title-baseline and placeholder checks therefore only fire for the reference layout against a narrower metadata margin.

A slide on a layout with **no body placeholder** (Title Only) that draws a `shape_grid` / pattern block is judged against that layout's own content zone (the top a block placed on it starts at), not the body line of the reference layout or of its multi-column siblings (go-slide-creator-st2t0): the body line is a line that layout does not have.

A sparse content-sized pattern block that the placement policy composed at the optical centre of the content area (see [PATTERNS.md](PATTERNS.md#content-sized-heights-and-vertical-centring-authoring-contract)) is not checked for `content_top`: its top is off the body line on purpose. Its left edge is still checked.

Typical hits: a slide on a layout whose body placeholder sits off the reference layout's body line; an explicit `bounds` box; full-area patterns on templates whose body placeholder sits more than 9pt below the title box (some designer files sit 19-28pt below it) — they start at the title-box line so dense patterns keep their height (see `vertical_align` in [INPUT_FORMAT.md](INPUT_FORMAT.md)).

### `VERTICAL_IMBALANCE`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `set_vertical_align` (executable, `params.align: "center"`) on a pattern slide whose block is not already `center` / `stretch`; otherwise `add_detail_or_resize` (advisory)
**Emitted at:** preflight, deterministic geometry

**Body placeholder variant (go-slide-creator-yuw4b).** A bullet list in a body placeholder that fills 25-50% of the placeholder's height now reports `VERTICAL_IMBALANCE` (action `review`) with the executable fix `set_vertical_align` (`params.align: "center"`, `params.content` index, `params.placeholder_id`); `repair_slide` writes `content[].vertical_align: "center"` and the finding clears (`TestPlaceholderImbalanceFixClearsTheFinding`). An item that already carries `vertical_align` is skipped, and so is a list the engine itself centres: with no explicit `font_size` under the `comfortable` / `presentation` type scale a list of up to six paragraphs grows to the template body size and, when it still fills under half of the placeholder, is centred (`generator.SparseBodyPlan`), so the finding judges the fill the engine produces and a centred list is not reported (`TestEngineCentredBulletsRaiseNoVerticalImbalance`). DeckSpec slides (every kind but `raw_json2pptx`) do not raise it: the author has no `vertical_align` field there. Below 25% the advisory `SPARSE_PLACEHOLDER` is unchanged.

The slide's grid content hugs one edge of the safe content area: the empty band above or below the ink is at least 1.25in and at least 30% of the zone height larger than the band on the other side — an empty band above a roadmap, or a row of cards pinned to the top (go-slide-creator-u9xfy). Centred content with equal margins is balanced and is not reported; slides with body placeholder content are skipped.

The check reads the **measured ink position**, not the pattern (go-slide-creator-wwmod):

- The content area ends above the slide's `takeaway` band, so empty space between the content and the takeaway counts.
- A block whose top sits on the template's body line (`ContentZone.BodyTop`, within 6pt) hangs from the line native body text starts on (go-slide-creator-e17xy). The band below it is not reported while it is under **40%** of the content area; at 40% or more — content in the top half only — it is reported like any other lopsided slide. A block the layout centres or stretches is unaffected.
- A block at the top and a conclusion band at the bottom with an empty band of 40% or more of the area **between** them is reported too (`empty_band_side` `between`).
- **A table counts as its planned rows (go-slide-creator-i7yju).** A table cell used to count as the whole cell, so a `table` slide of four rows over an empty lower half read as a full slide and scored 100. The ink is now the height generation plans for the rows (`generator.GenerateTableXML`). A table under a type scale (`comfortable` / `presentation`; every DeckSpec `table` slide) that fills under 70% of its cell is grown first (go-slide-creator-ik7hh): body type 12 -> 14pt (16pt under `presentation`) while no cell gains a wrapped line, then row pitch up to 1.6x towards 78% of the cell, then placed at the optical centre (45% of the spare height above). A table in a template's table placeholder grows towards the placeholder's own text size (14-18pt) and stays on the body line (go-slide-creator-5del1). `compact` and raw grids without a scale keep the table at 12pt from the top, and the ink walker reads the grown plan, so what is reported is what is drawn. A table that is still short has no other placement, so a slide holding one is held to a **third** rather than 40%: it is reported when a third or more of the content area is empty beneath the last ink (four data rows leave 56–59% on the shipped templates). The `hint` then names the table's remedies — add the rows that complete the picture, set the table beside a text or chart region (the `regions` kind / `compose`), or move it onto a slide with other content — instead of `vertical_align`, which does not stretch a table.

It is independent of `SLIDE_UNDERUSED`: a small centred figure is sparse and balanced, a row of cards over an empty lower half is lopsided whether or not it is sparse, and a slide can carry both. `fix.params`: `empty_band_in`, `empty_band_pct` (share of the content area), `empty_band_side` (`above` / `below` / `between`) and a `hint`.

**Score:** a composition fault when it carries an executable fix: it costs **25 points** on its slide (a slide carrying one scores below the gate's `min_score` 80); it does not block by itself, and it counts toward the problem-slide share. An imbalance whose fix is advisory names no edit the agent can apply, so it costs the review weight (5) and does not count toward the share (go-slide-creator-a527w). See [Composition faults](#composition-faults).

### `HORIZONTAL_IMBALANCE`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `add_detail_or_resize`
**Emitted at:** preflight, deterministic geometry

The slide's grid content fills one side of the content area: the empty band left or right of the ink is at least 40% of the area's width and at least 30% of that width larger than the band on the other side (go-slide-creator-wwmod; the journey slide "Savings funnel", four numbered rows whose text ended mid-slide — `numbered-step-strip` now gives such one-line bodies a detail column, so the pattern itself no longer produces it). Text counts at its measured block width — never at its grid slot — and filled shapes, images and charts at their bounds, so a row layout whose sentences reach across the slide is balanced and the same layout with a short phrase per row is not. Reported only when the slide has no `VERTICAL_IMBALANCE`; slides with body placeholder content are skipped. `fix.params`: `empty_band_in`, `empty_band_pct`, `empty_band_side` (`left` / `right`) and a `hint`. Composition fault: 25 points.

### `TEXT_WRAPS_NARROW`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `shorten_or_restructure`
**Emitted at:** preflight, deterministic geometry

A paragraph in a narrow box wraps into a column of fragments: **5 or more lines** averaging **at most 3 words a line**, wrapped at the width the shape's geometry and insets leave, with the same font metrics as `TEXT_EXCEEDS_SHAPE` (go-slide-creator-wwmod; eight flow boxes that each validated under the 80-character budget and rendered as five or six lines of two words). A list of short bullets is many one-line paragraphs and is not a hit; a long paragraph in a wide column runs eight to twelve words a line and is not a hit. One finding per slide: `fix.params.cells` lists every box, `max_lines` the tallest, `fit_lines` (4) the line count a label still scans at, and `max_words` the paragraph length that fits in `fit_lines` at the narrowest box. Composition fault: 25 points.

Three more params say where and how far to act (go-slide-creator-pfyeg): `paths` is the authored location of each box, in the order of `cells` — on a pattern slide the pattern value that carries the box's text (`/slides/3/pattern/values/steps/5/label`), on a slide whose grid the author wrote (or when no single value carries the text) the cell itself; `texts` is the paragraph each box holds; and `max_boxes` is how many boxes the row holds once each is wide enough for the text to wrap to `fit_lines` lines (the row's span, shared between boxes that keep their text margin and the gap between them; always below the current count, and absent when the box is alone in its row). A `process-flow` of 7–8 steps no longer draws this finding by default: it is laid on two rows of four (`overrides.rows: 1` restores the single row).

**On a DeckSpec slide** (`validate_deck_spec` / `render_deck_spec`) the advice is in the message, which ends "a column of fragments, not a label: cut each box to a label, or use fewer boxes so each is wider" and names no raw pattern. `remediation.primary` is `shorten_text` with `params.max_words` and `params.max_boxes`; there is no `params.hint`. The finding sits on the items behind the boxes: `path` is the first and `paths` lists them all (`/slides/8/steps/0` … for a process slide; an item rather than one of its fields when a box joins a label and a description), with `occurrences` their count. `evidence.pattern` is the pattern the kind compiled to (absent on an entry that spans slides): to use fewer boxes of the same visual, split the slide and set each part's `pattern` to it.

### `SIBLING_SIZE_MISMATCH`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `shorten_or_restructure`
**Emitted at:** preflight, deterministic geometry

Cells that are peers in one grid row — authored with the same paragraph sizes and weights, as column headers and card titles are — render at visibly different font sizes: the smallest more than 8% below the largest (go-slide-creator-wwmod; the option-matrix headers "Deployment speed" and "Commercial traction" beside "Energy use"). The rendered size is the authored size times the autofit scale generation stores on the shape. A shrink that same-size siblings of one row share is not stored as a scale: it is written into their text sizes (14pt at 90% is written as 12pt on every cell of the group: sizes are whole points, rounded down), because LibreOffice ignores a stored `fontScale` and would shrink only the long label; a group with text the shrink would take under 12pt keeps the stored scale (go-slide-creator-5x4w4). For the rest: for a one-line label in a box that holds one line and carries no stored scale, the check also allows for a renderer whose font runs up to 12% wider than the measured face, because such a label wraps there and is shrunk by the renderer while its shorter neighbours are not. One finding per slide, on the row with the widest spread. `fix.params`: `cells` (each `path`, `text`, `written_pt`, `rendered_pt`, `shrunk`), `longest`, `authored_pt`, `min_pt`, `max_pt` and a `hint`. Composition fault: 25 points.

`written_pt` is the size the slide XML carries for the cell — its run size times the autofit scale stored on the shape — and `rendered_pt` the size a renderer is expected to draw (`min_pt` / `max_pt` are the row's smallest and largest `rendered_pt`). They differ only for the re-fit case above: such a cell is written at its full size with no stored scale, and the message says so — "…is written at 18.0pt on one line of a box that holds one line, within 12% of its width — a renderer whose font runs wider wraps it and shrinks it to about 16.2pt…" — where a shrink the file holds reads "…is shrunk to about 12.6pt to fit its box…". The re-fit `hint` adds the cure a raw grid has: make the row tall enough for two lines, so a wrap costs a line and not the size. The message used to state the expected re-fit as done (go-slide-creator-bhoo3: "is shrunk to about 16.2pt" on a cell the file and LibreOffice both set at 18pt); `TestSiblingSizeFindingReportsTheWrittenSize` holds `written_pt` to the generated XML. The patterns no longer leave a label in that state where they can avoid it — the sparse-block type step, `comparison-2col` and `next-steps` size the row or column for the wrap ([PATTERNS.md](PATTERNS.md), "A one-line label gets room for a renderer's wrap") — so on a pattern slide the finding means the rows had no height to give: shorten the label. `table-highlight` (the `option_matrix` kind) no longer draws it for its header row: the row is as tall as its labels need at the width a renderer may leave them, so a label that wraps there has its second line and every header keeps the one header size (go-slide-creator-4fz04).

### `EXHIBIT_FLOATING`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `add_detail_or_resize` (advisory: the remedy is another exhibit or a merge, never invented content)
**Emitted at:** preflight, deterministic geometry

The drawn exhibit floats: the bounding box of its ink (filled shapes, text blocks, images, charts) spans no more than 46% of the content frame's height and leaves at least 18% of that height empty above it and at least 18% below it (go-slide-creator-5q717, go-slide-creator-rvdsy: pillars, a short value chain and a three-label flow sat mid-slide between two blank bands and scored 100). A block hung from the top or sitting on the bottom is not floating; `VERTICAL_IMBALANCE` and the lower-third `SLIDE_UNDERUSED` name those. Skipped: slides with body placeholder content, compose slides, hero statements (`stat-hero`, `pull-quote`, a `big_statement`), supporting bands and slides without a known content frame. `fix.params`: `content_share_pct` (the box's area as a share of the frame), `content_height_pct`, `empty_above_in`, `empty_below_in`, `max_height_pct`, `hint`. Composition fault: 25 points, counts toward the problem-slide share. No shipped exemplar and no deck under `examples/`, `examples/semantic/` or the playbooks raises it (`TestExemplarsDoNotFloatOrReadSmall`; a 49%-tall value chain or process flow sits just inside the limit).

### `EXHIBIT_TEXT_SMALL`

**Action:** `review`
**Pattern:** the slide's pattern (empty for raw `shape_grid`)
**Fix kind:** `add_detail_or_resize` (advisory)
**Emitted at:** preflight, deterministic geometry

The exhibit's typical text (the median by characters, at the size the writer stores) is far smaller than its room would carry: the whole drawing could be scaled up by `min(frame width / ink width, frame height / ink height)`, and the text scaled that much, capped at the deck's type ceiling (`tokens.GrowBodyCeilingPt`: type scale and the template's own body size), would be at least a third larger than it is. A drawing that already fills the frame has no room and is not reported. Skipped as in `EXHIBIT_FLOATING`, and `sources-list`, whose small type is by design. `fix.params`: `text_pt`, `could_be_pt`, `content_share_pct`, `type_ceiling_pt`, `hint`. Composition fault: 15 points, counts toward the problem-slide share.

### Composition faults

`VERTICAL_IMBALANCE`, `HORIZONTAL_IMBALANCE`, `TEXT_WRAPS_NARROW`, `SIBLING_SIZE_MISMATCH`, `EXHIBIT_FLOATING` (25), `EXHIBIT_TEXT_SMALL` (15) and `footer_collision` (content on the footer band; fixed by another layout or fewer items, so it asks for no invented content) are the faults an expert sees at a glance and the score used to miss (go-slide-creator-wwmod: five agent journeys reached 100 on slides with content in the top half only, flow boxes of two-word lines and headers at two sizes). They share one scoring rule, `deterministic.CompositionFaultWeight`:

- **25 points** on the slide instead of the review weight of 5, so a slide carrying one scores at most 75 — below `min_score` (80). `TITLE_FRAGMENTED` and `EXHIBIT_TEXT_SMALL` each cost **15 points**. Only the latter counts toward the problem-slide share. For `EXHIBIT_TEXT_SMALL`, a slide carrying only it scores 85, above the gate, and still counts as a problem slide (`TestCompositionFaultsScoreBelowGateWithoutBlocking`). A `VERTICAL_IMBALANCE` with no executable fix is the exception: review weight, outside the share.
- Except for `TITLE_FRAGMENTED` and unfixable vertical imbalance, these faults **count toward the problem-slide share** (`max_problem_slides_pct`, and the breadth penalty on `overall_score`), so three such slides in a deck of six fail the gate through a `QUALITY_GATE` finding that names them. The two whitespace faults were held out of the share while content-sized blocks hung from the body line by default (the calibration corpus's best deck carried three and a human graded it good); the placement policy now composes those blocks (go-slide-creator-yhzxt, [PATTERNS.md](PATTERNS.md)), that deck is clean, and a block that still reports is a fault like the others (`TestCalibrationRanking`, `TestWhitespaceImbalanceCountsTowardProblemShare`).
- They **do not block by themselves**: on the DeckSpec surfaces each is an `info`, never an `error`. One weak slide in a sound deck is reported and costs points; it does not stop `deterministic_ready`.

Sparseness alone is not a composition fault: `SLIDE_UNDERUSED`, `SPARSE_FILL` and `SPARSE_PLACEHOLDER` stay outside the problem-slide share, and cost no points while their fix is advisory (`add_detail_or_resize`: the remedy is more content the author may not have); `layout_synthesized`, the engine's own choice, costs none either (go-slide-creator-rvdsy). The labelled set `cmd/json2pptx/testdata/quality_labelled/` (weak slides rebuilt from the journeys, good slides with the same content) is scored by `TestLabelledSlidesScoreOnTheRightSideOfTheGate`: add a slide there when calibrating a threshold.

### `SPARSE_PLACEHOLDER`

**Action:** `review`
**Pattern:** *(none — placeholder content)*
**Fix kind:** `add_detail_or_resize`
**Emitted at:** preflight

A slide whose only content besides the title is one text / bullets body, in a body placeholder at least 35% of the slide tall, where the measured text (placeholder font and size) fills under 25% of the placeholder height — four short bullets stuck to the top of an empty slide (go-slide-creator-u9xfy). Slides with a grid, pattern, chart, table or image are laid out by that content and are skipped. `fix.params`: `text_height_pct`, `threshold_pct` and a `hint` (turn the points into a pattern, add evidence or a takeaway, or merge the slide). Exempt from the gate's problem-slide share.

### `CONTENT_DROPPED`

**Action:** `review`; `refuse` for hard drops (`fix.params.cause` `placeholder_not_found` / `placeholder_occupied`)

`fix.params.cause: "no_picture_slot"` (`shrink_or_split`, a warning that does not block the quality gate or `validate`): a title or closing slide's picture on a layout with no picture placeholder; the message names the kinds that carry a picture (`image_hero`, `image_case`, `layout_page` on a picture layout). A `title` / `closing` slide with a picture and no `layout` is moved to the template's cover picture layout first (go-slide-creator-miywk).

**Pattern:** *(none — shared content-drop diagnostic)*
**Fix kind:** `review` (no deterministic auto-fix)

The single, shared signal for **any** path that fails to place author-provided content. Today several paths can drop content — a slide skipped in `--partial` mode, a content block with no available placeholder, a column that did not fit, an unknown payload field stripped during semantic parsing. Each used to drop silently (or only as a free-text warning); `CONTENT_DROPPED` turns every such drop into one consistent, machine-actionable finding so an agent sees the loss and can repair it.

The drop has *already happened* by the time the finding is emitted — it is advisory (action `review`) except for the hard drops described below, which refuse. The fix carries `params.locator` (a short label for what was dropped — `"slide 4"`, `"content block 3"`, `"left column"`) and `params.reason` (why placement failed) so an agent can route the repair without re-deriving the cause. There is no single deterministic auto-fix (fix kind `review`, mirroring `diagram_render_failed`): the agent restructures or splits the slide, or fixes the underlying spec error.

Emitted today from the partial-mode slide-skip path in slide conversion, from the **multi-visual collision** path in image preparation — when two or more visual content blocks (chart / table / image / diagram) resolve to the *same* placeholder, only the first is rendered and each subsequent one is dropped (rather than silently overlapping the first at identical bounds), each with its own `CONTENT_DROPPED` finding pointing at `/slides/{i}/content/{n}` and a `reason` suggesting the author split the slide or use `compose` to give each visual its own region — from the **text-block collision** path in text population — when two text blocks (text / bullets / body_and_bullets / bullet_groups) resolve to the same placeholder, the first is kept and each later one is dropped with a `reason` naming the first block (on `two-column` / `comparison` slides a second non-text `body` block is first routed to a free `body_2`, so the left column no longer vanishes) — and from the **missing-placeholder** path (see below). Other drop paths (dense-pattern section-divider overflow) adopt the same `patterns.ContentDropped(path, locator, reason)` constructor as they are hardened.

#### Hard drops: `params.cause = "placeholder_not_found"` / `"placeholder_occupied"`

Two drop causes are **not** advisory; both are source loss and carry `action: "refuse"` (severity `error`):

- **`placeholder_not_found`** — a content block targets a `placeholder_id` the resolved layout does not declare. Params: `placeholder_id`, `layout_id`, `available`.
- **`placeholder_occupied`** — a content block resolves to a placeholder another block already fills (the text-block and multi-visual collision paths above; typically a second body block on a one-body layout). Params: `placeholder_id`, `layout_id`, `kept_block` (0-based index of the block that kept the slot).

An advisory cause shares the code: **`placeholder_is_chrome`** (action `review`) — a text block addressed a footer, slide-number or date placeholder (`Footer Placeholder 4`, `Slide Number Placeholder 13`) while the deck footer is on. The footer replaces those slots, so the text is removed; `fix.params.use` names `footer.left_text` and `footer.page_number_format`. Chrome placeholders are no longer offered in a placeholder-not-found message's `available` list (go-slide-creator-seerq).

Both also carry `fix.params.options = ["split_slide", "choose_layout", "retarget_placeholder", "merge_blocks"]` — the concrete remedies in the order to try them. A third case has the same code and path without the `fix`: two blocks with different `placeholder_id`s that reach one placeholder through a fallback (a picture on `body` over a text block there) are `CONTENT_DROPPED` at the second block.

**A hard drop refuses the deck, on every surface, before a file is written** (go-slide-creator-ni65k). Under `output_validation: "strict"` (the default):

- `validate` / `validate_input` and `generate -dry-run` report the finding as an error at `/slides/N/content/M` — with or without the fit report. They read it from generation's own run with nothing written (`generator.GenerationRequest.NoWrite`), not from a second resolver, so the block they name is the block a render drops.
- `generate` exits non-zero and `generate_presentation` returns an error; the failure's findings are the `CONTENT_DROPPED` findings, one per dropped block, and no file is written (an existing file at the output path is left as it was). They used to write the deck without the block and answer `success: false`.
- `render-slide-from-json` and the DeckSpec validate / render pair report it the same way; in a DeckSpec the path is inside the raw slide (`/slides/N/slide/content/M`).

Under `output_validation: "warn"` / `"off"`, and for CLI `generate --partial`, the deck is written without the block as before and the finding is emitted. Under `warn` / `off` `success` stays `true`; `--partial` with strict validation answers `success: false` and the human CLI path exits non-zero. `placeholders_used` excludes the dropped placeholder, which appears in the `placeholders_dropped` array on that slide's entry in `slides[]`.

Auto layout selection avoids the common trigger: when a slide has a title plus body text (bullets, body, or a title slide's subtitle), layouts without a separate slot for each block (a title-less Statement layout, a title-only "Blank + Title") are only chosen when no suitable layout can host both.

Every other `CONTENT_DROPPED` cause (partial-mode slide skips) stays advisory and leaves `success` untouched.

```json
{
  "path": "/slides/3/content/1",
  "code": "CONTENT_DROPPED",
  "message": "author-provided content dropped (content block 2 (image)): placeholder_id \"body\" does not exist in layout \"slideLayout5\", so the content was not rendered",
  "fix": {
    "kind": "review",
    "params": {
      "cause": "placeholder_not_found",
      "placeholder_id": "body",
      "layout_id": "slideLayout5",
      "available": ["title", "subtitle"],
      "locator": "content block 2 (image)",
      "reason": "placeholder_id \"body\" does not exist in layout \"slideLayout5\", so the content was not rendered"
    }
  },
  "action": "review"
}
```

```json
{
  "path": "/slides/3",
  "code": "CONTENT_DROPPED",
  "message": "author-provided content dropped (slide 4): skipped in partial mode: slide 4: layout_id is required (no template layouts available for auto-selection)",
  "fix": {
    "kind": "review",
    "params": {
      "locator": "slide 4",
      "reason": "skipped in partial mode: slide 4: layout_id is required (no template layouts available for auto-selection)"
    }
  },
  "action": "review"
}
```

### `UNSUPPORTED_INLINE_MARKUP`

**Action:** `review`
**Pattern:** `inline_markup`
**Fix kind:** `remove_key`

The renderer understands a fixed inline-markup vocabulary — `<b>`, `<i>`, `<u>`, `<sup>`, `<sub>` — and passes anything else straight through to the text run, so an unsupported tag **prints literally on the slide**. This used to be silent: a deck using `<a>`, `<color>` or `<code>` validated clean and shipped visible XML-ish garbage.

The finding is advisory (`review`): the deck renders, it just renders the tag as text. It fires once per offending string, naming every distinct unsupported tag in it. `fix.params` carries both `unsupported` (what was found) and `supported` (the full vocabulary) so an agent can repair without a second lookup.

The scan walks **every** authored string in the input — typed fields, raw overrides, shape grids, pattern values — via the shared `internal/policy/textwalk` traversal the no-emoji policy uses, so it cannot miss a field that policy already reaches. Strings with no `<` are skipped, so ordinary prose costs nothing.

`<sup>` / `<sub>` are supported precisely because footnote markers are near-universal in consulting decks; they render as real OOXML baseline shifts (`a:rPr baseline="30000"` / `"-25000"`), not as text.

```json
{
  "path": "/slides/0/content/1/bullets_value/1",
  "code": "UNSUPPORTED_INLINE_MARKUP",
  "message": "slides[0].content[1].bullets_value[1] uses inline tag(s) <a>, <code>, <color> which the renderer does not support — they print literally on the slide; supported tags are <b>, <i>, <u>, <sup>, <sub>",
  "fix": {
    "kind": "remove_key",
    "params": {
      "path": "/slides/0/content/1/bullets_value/1",
      "unsupported": ["a", "code", "color"],
      "supported": ["b", "i", "u", "sup", "sub"],
      "hint": "remove the tag, or express the intent with a supported one (a footnote marker is <sup>1</sup>)"
    }
  },
  "action": "review"
}
```

### `CUSTOM_COLOR_DROPPED`

**Action:** `info`
**Pattern:** `design_mode`
**Fix kind:** `set_design_mode_free`

Advisory signal that a diagram's **data payload** embeds raw hex colors in per-item fields (e.g. `pyramid` `levels[].color`) which the engine ignores in **constrained** design mode (the default) — the diagram renders with the template scheme instead. Unlike the documented `diagram_value.style.colors` / `style.background` surface (which constrained mode *refuses* as a `design_mode_violation`, blocking generation), these data-embedded colors are not part of the validated override surface, so they were previously dropped **silently**. This finding turns that drop into a visible, machine-actionable signal.

The drop is intended behavior in constrained mode (brand consistency), so the finding never blocks generation (action `info`). The fix carries `params.dropped_colors` (the raw hex values that were ignored) and `params.path` (the diagram data path). On the MCP boundary the equivalent diagnostic is emitted at `warning` severity with a `next_tool_call` suggesting `generate_presentation` with `design_mode: "free"` — rerun in free mode to honor the custom colors. Scheme-color names (`accent1`, `dk1`, …) inside the same data payload are allowed and never reported.

```json
{
  "path": "/slides/2/content/0/diagram_value/data",
  "code": "CUSTOM_COLOR_DROPPED",
  "message": "slide 3: pyramid data embeds custom color(s) #FF0000, #00FF00 — constrained mode (default) renders with the template scheme and ignores them; rerun with design_mode \"free\" to honor custom colors",
  "fix": {
    "kind": "set_design_mode_free",
    "params": {
      "path": "/slides/2/content/0/diagram_value/data",
      "dropped_colors": ["#FF0000", "#00FF00"]
    }
  },
  "action": "info"
}
```

### `contrast_predicted`

**Action:** `info`
**Pattern:** *(none — preflight)*
**Fix kind:** `replace_color`

Preflight prediction that the renderer's contrast auto-fix pass would replace a text color to meet WCAG AA for its size: 4.5:1 for normal text, 3:1 only for text ≥18pt or ≥14pt bold. Emitted by `validate` and `preview_presentation_plan` (and downstream tools like `repair_slide` / `score_candidates`) using theme colors and JSON content — no PPTX rendering. Shape-grid prediction takes the slide's shape list from the function generation takes it from (`resolveShapeGrid`) — connectors, cells, tables, grouped cells, image labels, native diagrams, accent bars and nested grids, at the flat index and with the bytes generation writes — and runs the **same contrast pass** over it, including the smallest run in a cell, the white-text-safe allowlist, and sibling-cell color grouping. Only media is left out: a diagram cell that renders to an image is not rendered and icons are not resolved, neither of which is a shape. Each entry of the list carries the authored element behind it (`ShapeGridResult.ShapeSources`: a cell's `shape/text`, `composite/text/text`, `table`, `diagram`, `image/text`, `image/overlay` or `accent_bar`, a row's `connector`, a `links` entry, or the grid for a row rule), so a decision the pass reports at `shape_grid/shapes/{n}` is reported at the authored path. A pattern nested in a grid cell is expanded first, on a copy, exactly as generation expands it (`expandNestedCellPatternsInBounds`, in the slide's content rectangle), so the list includes the pattern's shapes; a decision on one of them is reported under the authored `…/cells/{c}/pattern`, with no single-cell fix (go-slide-creator-x54jd). One shared group decision produces one finding, without an unsafe single-cell repair suggestion.

The prediction expands a slide's patterns — the slide-level `pattern`, a `compose` envelope and patterns nested in grid cells — in the context generation expands them in: one constructor (`slideExpandContext`) builds it for both, with the template's metadata (`semantic_accents`, `surface_tints`, `grid`), both theme fonts, the content rectangle and the accent position. The metadata travels with the parsed theme (`types.ThemeInfo.Metadata`, attached by `template.ParseTheme`), so a tool that parses only the theme (`repair_slide`, `apply_patch`, `score_deck`, preview) no longer expands a `semantic_accent` pattern in a different colour than generation. The deck's `theme_override` is applied before anything is predicted, as generation applies it; `validate` and `validate_input` used to predict against the template's own colours and miss the swap an overridden colour causes (go-slide-creator-sw78d). `TestValidateExpandsPatternsLikeGeneration` and the integration `TestExpansionParityCorpus` compare the predicted shapes with the generated ones byte for byte.

The detector walks shape-grid cells with authored text colors (on `shape.text` or a paragraph in `shape.text.paragraphs`). Solid fill colors are resolved through the theme; object-form `lumMod` / `lumOff` / `alpha` modifiers are composed over the effective canvas first. Transparent cells (`fill: "none"` or no fill) are checked against the effective slide background: authored color or sufficiently opaque scrim, then layout/master solid fill, then `lt1`. A photo without a sufficiently opaque scrim and unsupported gradient/picture fills have no single measurable color and are skipped. A transparent cell whose literal text colour is (near-)identical to that canvas (ratio < 1.1, e.g. white `"1"` spacer labels on a white slide) is treated as deliberately hidden and left alone; a scheme colour that happens to match is still fixed (go-slide-creator-z668n). `contrast_check: false` suppresses both predictions and render-time swaps for that slide.

A placeholder with no fill of its own is judged against the band the layout or master draws beneath it (a title on a rail, a banner), read from the template file the layout came from (`generator.PredictBandUnderPlaceholder`), exactly as generation does (go-slide-creator-dkqrg); a picture or gradient band is left alone by both, so a cream title on a dark rail is predicted no swap even when the slide background is overridden to white.

Three rules keep the swaps honest (go-slide-creator-z668n), identically at render and preflight time:

- **Large text** is ≥18pt, or ≥14pt bold — one shared definition (`patterns.TextContrastThreshold`) with the pattern ink fix that runs at expansion time, so pattern-written ink is never re-judged against a different bar.
- **Marginal swaps are skipped.** When the authored colour already clears 3:1 and the best replacement raises the ratio by less than 1.2×, the authored colour stays (white on midnight-blue's `accent2` reads 4.43; black would read only 4.74).
- **One text colour per fill per slide.** Once a cell's colour X on fill F is replaced by Y, every other shape-grid cell on that slide still showing X on F gets Y too, so a 20pt heading does not stay white beside a 13pt label that went black on the same orange. Each extra cell carries its own `shape_grid` swap.

The detector also walks **placeholder text**. Nothing in the JSON names that text's colour — it is the template's, resolved from the layout or master's `txStyles`, including the layout color-map override and OOXML luminance/tint/shade/alpha modifiers. It checks the placeholder's own solid fill first (`source: "placeholder_fill"`), then a background the slide sets itself (`source: "slide_background"`), then a resolvable layout/master solid fill (`source: "template_background"`), matching the renderer's snap-to-palette versus hue-preserving replacement. A placeholder gradient that fails at any resolved stop emits `contrast_unresolved` instead of claiming a single-color swap. Preflight applies the same section-number injection rule as generation: a numbered section slide checks its decorative number even when the JSON omits that content item. Unmapped template prompt text is not predicted because generation clears it. The authored background follows the renderer's own rule (`background.color`, or the scrim colour when an overlay is opaque enough to decide what the text sits on); `contrast_check: false` suppresses the finding.

When footer/page-number chrome is enabled, preflight also checks its default `tx1` text against the layout's own solid background and color-map override (`source: "chrome"`). It uses the same decision as generation, including template theme overrides and per-layout chrome skips. Chrome has no authored text-color field to repair, so this finding has no `replace_color` suggestion.

`fix.params.replacement_mode` discloses which branch of the algorithm produced the color:

- `flip` — the foreground is a pure neutral (literal white/black, or scheme `lt1`/`bg1`/`dk1`/`tx1`); it is snapped to the first template color that meets WCAG AA normal (4.5:1), tried in order `lt1`, `dk2`, `dk1`, then a darker/lighter shade of the fill hue (falling back to the first meeting AA large 3:1). Preferring `dk2` keeps the fix inside the template palette instead of literal `#000000`. This is why white text on a light accent predicts a clean dark theme color rather than a muddy mid-gray. Render-time swaps are logged at `WARN` with before/after colors and ratios.
- `lerp` — any other foreground on a template background; it is darkened or lightened toward black/white via `EnsureContrast` until it clears the ratio its text size requires. Shape-grid text never lerps: a failing grid colour of any hue snaps to the palette like a neutral (`flip`), because a lerped accent label came out an off-palette tint (a pale salmon from `accent2`).

**Provenance affects the replacement** (go-slide-creator-s7wmh). For placeholder text on a background the AUTHOR introduced — `background.color`, or an opaque scrim — the template's text colour was never chosen against it, so the fix snaps to the palette. On the template's own background the hue is intentional and can be preserved by a `lerp`. Shape-grid text uses the same run-size threshold whether its cell has a solid fill or inherits the slide background, and always snaps to the palette. Before this rule a navy title on an author-set black lerped to a mid-grey at exactly the WCAG floor and rendered barely visible; it now snaps to the template's `lt1` (ratio 1.5 → 21).

```json
{
  "path": "/slides/1/shape_grid/rows/0/cells/0/shape/text",
  "code": "contrast_predicted",
  "message": "predicted: low-contrast text will be auto-replaced — #FFFFFF → #1A1A1A (on #FFE8D4, ratio 1.3 → 14.7)",
  "fix": {
    "kind": "replace_color",
    "params": {
      "original_color": "#FFFFFF",
      "predicted_replacement": "#1A1A1A",
      "background_color": "#FFE8D4",
      "contrast_ratio_before": 1.3,
      "contrast_ratio_after": 14.7,
      "replacement_mode": "flip",
      "source": "shape_grid"
    }
  },
  "action": "info"
}
```

### `contrast_unresolved`

**Action:** `refuse`
**Pattern:** *(none — placeholder-fill preflight)*
**Fix kind:** *(none — a text-color replacement is not guaranteed to work)*

The placeholder's own fill cannot be verified or auto-fixed safely. A gradient may have a stop or interpolated color where inherited text fails WCAG AA, or a gradient stop may be unresolvable. A translucent solid fill over an unmeasurable canvas also cannot produce a trustworthy ratio. For example, a title-slide subtitle is white on a gradient from navy to orange: dark text would fix the orange end but fail on navy. Where gradient colors are available, the finding names the worst color and ratio; it never offers a `replace_color` fix. Add a sufficiently opaque backdrop behind the text or change the whole gradient, then inspect a rendered slide. It is included in generation findings even without the optional full fit report.

When the auto-fix leaves text below 3:1 against its surface (no theme ink reads there), a `contrast_unresolved` finding at action `review` accompanies the `contrast_autofixed` record and counts at composition-fault weight (25) in the deck score (go-slide-creator-0q0io). On a dark page (a master mapping `bg1` to `dk1`/`dk2`, or a measured dark canvas) patterns re-ink text against the canvas and replace neutral surfaces with tints of it; see docs/PATTERNS.md.

### `contrast_autofixed`

**Action:** `info`
**Fix kind:** `replace_color`

Text color was automatically replaced to meet WCAG AA contrast requirements against the resolved background. For `shape_grid` cells the background is the *effective* fill: `alpha` (composited over the theme `lt1`) and `lumMod`/`lumOff` modifiers on the solid fill are applied before the ratio is computed, so a light accent tint is not mistaken for the saturated base accent. This is informational — the fix has already been applied. The `fix.params` include the original and replacement colors, the background color, the contrast ratios before and after the swap, and the text surface `source`.

A native table whose text colour comes from its table style (the table carries only a `tableStyleId`) is judged against the style's own fills: when the header (or totals row, or body) ink fails 3:1 on the style's fill it is replaced with an explicit template ink and reported here at the table's content path with `source` `table style header`, `table style totals` or `table style body`. A placeholder title or body over a picture the layout itself draws (not only a slide-sized group or `<p:bg>`) is judged against that picture, not the page colour, and keeps the template ink while it reads at 90% of the WCAG bar against the picture's mean (white on a mid-tone photo is the design, not a defect).

In `generate` / `generate_presentation` / `score_deck` responses a `contrast_predicted` finding is dropped once the render recorded the same swap (same slide, same from / to / background colours) as `contrast_autofixed`, and a slide's `contrast_autofixed` records that carry no executable fix are folded into one finding whose message counts the surfaces ("auto-fixed low-contrast text on 4 surfaces of this slide, e.g. …"). Records with a `replace_color` fix stay separate. Before this a deck reported each swap twice — ~50 info lines on one 28-slide deck (go-slide-creator-fabz4). In `validate_deck_spec` / `render_deck_spec` a swap on the template's own chrome (message "… on chrome: …") is reported on the first call for a `deck_id` only; later calls leave it out and the response `warnings` counts the notes left out (go-slide-creator-jbu6e).

The DeckSpec render surfaces (`render_deck_spec`, `semantic render`, `POST /api/v1/semantic/render`) report the forecast, so that render and `validate_deck_spec` list the same findings: a swap that `contrast_predicted` already names (same slide, same from / to / background colours) is not repeated as `contrast_autofixed`. A swap generation made that no forecast names is reported there as `contrast_autofixed`, at the `semantic_path` a forecast for that element would carry; before, such a swap was reported by neither (go-slide-creator-sw78d).

The finding's `path` locates the swap so an agent can map it back to the offending element. For a swap on one `shape_grid` shape the path is the authored element that produced the shape — a cell's `shape/text`, `composite/text/text`, `image/text`, a `table`, and so on — the same path `contrast_predicted` names for that shape at validate time (`generator.AttributeGridSwaps` maps the pass's flat shape index through `SlideSpec.RawShapeSources`, go-slide-creator-i1x53). On a `pattern` slide the path is under `/slides/{i}/pattern`, inside a nested cell pattern under `…/cells/{c}/pattern`, and on a DeckSpec slide `semantic_path` is the slide or field the source map links it to. Only a shape with no authored element (a row rule) keeps the flat index `"/slides/{i}/shape_grid/shapes/{n}"`. A `replace_color` fix is attached when the element is a raw grid cell whose authored text names the replaced color (`fix.params.path` is that text, `from` the authored color) — the rule validate uses. For template layout text (the `lstStyle`/`run` sources) the path is the slide-level `"/slides/{i}"`. An `lstStyle` swap is made and reported only for the list levels the placeholder's text sits on (`a:pPr lvl`, level 1 when absent): a low-contrast colour a template declares on a level no paragraph uses is left as written and draws no finding, which is also what `contrast_predicted` models (go-slide-creator-6s2w4). `contrast_predicted` pairs every level the content's paragraphs will sit on — a top-level bullet on the master's first bulleted level, an indented sub-bullet one level below its parent — each at that level's own colour and size, so a low-contrast colour on a deeper level a sub-bullet does use is predicted as well as swapped (go-slide-creator-50xzk). Deck chrome — the footer line and the page number — is reported at `"/slides/{i}/chrome"` with `source: "chrome"`. The owning slide index is derived from `path` like every other finding. `fix.params.source` names the surface: `shape_grid`, `shape_grid_group`, `lstStyle`, `run`, `chrome`, `slide_text`, `layout-lstStyle` or `master-txStyles`.

`shape_grid_group` is one decision covering several sibling cells (go-slide-creator-tnx3e): cells that start from the same text colour AND whose fills are one visual family (pairwise contrast ≤ 3:1 — progressive tints of an accent, say) are decided together, against the worst fill in the group, so a tinted stack cannot come out white on one tier and black on the next. `fix.params.cells` counts the cells the decision moved, the path is the grid (`/slides/{i}/shape_grid`) rather than a single shape, and the ratios are measured against that worst fill. The candidate order prefers a tonal shade of the fill's own hue over the palette's near-black when the palette misses the bar narrowly. Cells whose fills are not alike keep their per-cell decisions.

**The painted ground** (go-slide-creator-v577l). The page colour does not describe a gradient shape, a patterned title band, a side rail, a picture or translucent decoration. `template.Ground` composites the page background and the master/layout shapes behind each text frame; where that differs from the page colour, placeholders, engine text (running section label, cover byline, takeaway, source note) and unfilled `shape_grid` text are judged against it, using the sample of median luminance, so a small mark does not flip the ink. Over a gradient or picture the template's own ink is kept while it reaches 90% of the bar; over a flat colour the plain WCAG bar applies; text that inherits no colour at all is read as `tx1`. A large gradient that paints the page without a `<p:bg>` is measured into the layout's background bands, so grid tables and diagrams take light ink on a dark one. Engine boxes report `source: "slide_text"`.

**Text over a panel** (go-slide-creator-dqtmb). An unfilled `shape_grid` text box drawn on top of another filled shape of the grid (a step row's words over the row panel) is judged against that panel, blended over the ground when translucent, at the normal text bar.

**One ink on the open ground** (go-slide-creator-cvt6e). On a picture or gradient ground the tone differs from box to box, so a last pass gives each slide one ink for the text that sits on no fill of its own: the colour the template writes there (its title's ink, else `tx1`), unless that falls under 2:1 on most of the text area, then the opposite theme extreme. Black and white are never mixed box by box; accent-coloured figures and labels that miss 3:1 on the darkest or lightest tenth of their ground, and dark rules that would vanish, take the same ink. Text on a card or picture, and pages of one colour, are left as they were; the swaps are reported as `contrast_autofixed`.

The last two are INHERITED text (go-slide-creator-ucmgr): a placeholder whose runs and list style state no color at all takes it from the layout's placeholder `lstStyle`, or failing that from the master's `txStyles`, in both cases through the layout's `clrMapOvr`. The earlier pass could not see that case — there was no color in the slide to rewrite — so a section divider whose override turns the master's `tx1` into white put white bullets on a white background and reported nothing. The resolved color is now checked against the background the slide actually shows, and when it fails, an explicit color is written onto the slide's runs and the swap is reported at `/slides/{i}` like any other layout-text swap. Each list level the text sits on is resolved from its own level of the layout list style or the master style and judged at that level's size; only the runs on a failing level are recoloured, a level the slide's own list style colours is left to the `lstStyle` fix, and one colour fixed alike on several levels is reported once (go-slide-creator-50xzk). The replacement is a template text colour (`lt1`, `dk2`, `dk1`, then a shade of the background), which is also what `contrast_predicted` announces for an inherited colour.

A background the AUTHOR set — `background.color`, or a scrim opaque enough to decide what the text sits on — changes how the swap is chosen rather than whether one happens: the template's text colour was chosen against the template's background, so on the author's background there is no hue intent to preserve and the fix snaps to the palette (go-slide-creator-s7wmh). Template backgrounds are unaffected; `shape_grid` cells always snap to the palette (go-slide-creator-z668n).

Chrome is injected as `schemeClr tx1`, so a layout that inverts its color map (`<a:overrideClrMapping tx1="lt1">`, as a designer section divider does) would otherwise draw the footer in the slide's own background color. Scheme colors are now resolved through the layout's override wherever the engine reasons about them — the background, the slide's text, and chrome alike — and chrome is pinned to an explicit palette color when the default would fall below WCAG AA (go-slide-creator-hln7). When nothing in the template's palette reads better than the default, no swap is claimed: the response carries a warning naming the layout and the ratio instead.

```json
{
  "path": "/slides/3/shape_grid/rows/0/cells/2/shape/text",
  "code": "contrast_autofixed",
  "message": "auto-fixed low-contrast text: #FFFFFF → #1A1A1A (on #E8A838, ratio 1.6 → 14.7)",
  "fix": {
    "kind": "replace_color",
    "params": {
      "original_color": "#FFFFFF",
      "replacement_color": "#1A1A1A",
      "background_color": "#E8A838",
      "contrast_ratio_before": 1.6,
      "contrast_ratio_after": 14.7,
      "source": "shape_grid"
    }
  },
  "action": "info"
}
```

### `placeholder_remapped`

**Action:** `info`
**Pattern:** `placeholder`
**Fix kind:** `remap_placeholder`

A content placeholder ID from the input was resolved to a different usable placeholder on the layout. The remapping is non-destructive — the content still renders — but agents should consider authoring the resolved ID directly to avoid the implicit rewrite. Section dividers are not a safe example: their body slots may contain decorative section numbers, so a `subtitle` without a real subtitle placeholder is rejected rather than remapped.

Emitted both pre-flight (from `preview_presentation_plan` / `generate_presentation` with `fit_report: true`) and at render time. The pre-flight emission walks every placeholder whose `resolved_id` differs from its `input_id`; the render-time emission fires when the generator's semantic-tier fallback resolves a virtual placeholder ID (today: `subtitle` → body-class placeholder).

```json
{
  "pattern": "placeholder",
  "path": "/slides/2/content/0/placeholder_id",
  "code": "placeholder_remapped",
  "message": "slide 3: placeholder \"subtitle\" remapped to \"body_2\" for layout \"two-column\"",
  "fix": {
    "kind": "remap_placeholder",
    "params": {
      "from": "subtitle",
      "to": "body_2"
    }
  },
  "action": "info"
}
```

### `unresolved_placeholder`

**Action:** `review` (warning by default; `refuse`/error under `placeholder_policy: "strict"`)
**Category:** `POLICY`
**Fix kind:** `replace_placeholder`

A user-visible string still holds the `__FILL__` skeleton placeholder that `plan_deck` emits for agent-supplied content. Skeletons are draft scaffolding: `__FILL__` is a non-empty string, so the deck stays structurally valid (`valid: true`), but a finished deck must not ship the token. The scan is JSON-based (marshal + recursive string walk, mirroring the no-emoji policy; implemented in `internal/policy/placeholder`), so it covers placeholder text values, bullets, speaker notes, shape_grid cell text, table cells, chart/diagram labels, and pattern values in one pass.

Controlled by the `placeholder_policy` parameter on `validate_input` and `generate_presentation` (CLI: `--placeholder-policy` on `validate`):

- `warn` (default) — report each token with its JSON path as a warning; validation/generation still succeeds.
- `strict` — promote unresolved tokens to errors that fail validation and refuse generation. Use for publishable/gated output.
- `off` — skip the scan entirely.

Preflight (`generate -preflight`) always runs the scan at warning severity in its `POLICY` stage.

```json
{
  "code": "unresolved_placeholder",
  "path": "/slides/0/content/0/text_value",
  "severity": "warning",
  "message": "slides[0].content[0].text_value still holds the unresolved skeleton placeholder \"__FILL__\" — replace it with real content before publishable generation (pass placeholder_policy=strict to block on it)",
  "fix": {
    "kind": "replace_placeholder",
    "params": {
      "path": "/slides/0/content/0/text_value",
      "token": "__FILL__",
      "hint": "overwrite the __FILL__ token with the slide's real content — plan_deck skeletons are scaffolding, not finished text"
    }
  }
}
```

### `RENDER_EVIDENCE_INCOMPLETE`

**Action:** `refuse` (default; `review` when `allow_degraded_scoring` is set)
**Category:** `RENDER`
**Fix kind:** none (not source-repairable)

Emitted by the scoring facades (`score_deck`, `auto_repair`, `make_deck`) — **not** by the `validate -fit-report` pipeline — when the render pass that backs the deterministic score fails to complete. The render pass (`collectRenderFindings`) generates the deck to a temp directory so the score can capture render-time effects (contrast swaps, autofit shrink, pagination, clamping); when slide conversion, temp-dir creation, or generation fails, the render finding set is empty. That empty set must not be read as a clean render, so this synthetic finding makes the failure explicit. As a `refuse` finding it counts toward the P0 gate criterion, so it blocks `score_deck`'s `quality_gate` and `auto_repair`/`make_deck`'s `gate_passed`.

The facades also surface a structured `render_evidence` block (`{complete:false, stage, detail, degraded}`) alongside the finding. With `allow_degraded_scoring: true`, the finding drops to advisory (`review`) and `render_evidence.degraded` is set, but `evidence_complete` stays false and the facades' final `output_validation` still blocks a structurally invalid deck. See the skill's [Validation evidence on the repair facades](../skills/generate-deck/SKILL.md) for the response contract.

```json
{
  "code": "RENDER_EVIDENCE_INCOMPLETE",
  "action": "refuse",
  "message": "render-time validation evidence is incomplete: the \"generate\" stage failed (…); reported findings reflect static analysis only and may miss render-time defects (contrast swaps, autofit shrink, pagination, clamping)"
}
```

### `TEXT_SIZE_OFF_TARGET`

The `info` about a normalised size is worded as what the slide gets, never as a change to the template: "body text normalised to 20.0pt for this slide's content density; the template's body size (18.0pt) is unchanged and no edit is needed" (go-slide-creator-y5u85).

An explicit pattern size that is off the type scale (`header_size` 20, `body_size` 16) is written on a step (18, 14); the `info` finding names the requested and the written size, so the snap is never silent (go-slide-creator-jbugk).


Generated placeholder body text uses a density-based nominal range: 16–20pt
for up to six paragraphs, 14–18pt for seven to nine, and 12–16pt for ten or
more. A template size that holds the text without a shrink is kept as the layout
declares it (a designer's 14pt or 24pt body is not re-sized, and a short list is
not grown above it unless `type_scale: presentation` asks; go-slide-creator-it378).
Only a template size that overflows is normalised, before autofit, with an
`info` finding in preflight and generation. If measured autofit still pushes the effective size outside
the range, the finding is `review` with a `reduce_text` suggestion; shorten or
split the content. Explicit author font-size overrides and display placeholders
above 40pt retain their requested size. A body size the template itself declares
and the engine leaves unshrunk is the layout's design, not an off-target size
(go-slide-creator-7kpcz): 24pt on a divider layout, the size a short list grows
to under `comfortable` / `presentation`, or the 12pt of a box drawn for small
text. Only a size above the template's own, or one that autofit shrank, is
`review`. A body placeholder whose layout declares `noAutofit` is never shrunk by
the renderer, so the preflight predicts no shrink (and no `TEXT_BELOW_READABLE_MIN`)
for it either.

The deck `type_scale` (`meta.type_scale`) moves the target inside that range
for plain body placeholders (go-slide-creator-a527w): `compact` sets the range's
low end (16 / 14 / 12pt), `presentation` its high end (20 / 18 / 16pt) as far as
the placeholder holds the text without shrink, `comfortable` and an unset scale
keep the density target. A slide that cannot reach the presentation size gets
this code at `info` (message `type_scale presentation asks for Npt body text;
this slide holds it at Mpt`), in preflight and generation alike, unless the
`review` finding above already reports the size.

### `TEXT_BELOW_READABLE_MIN`

**Action:** `review` for generic predictions; `refuse` for generated normalized ordinary native body text, written `shape_grid` runs and the fit report's prediction of them, and embedded diagram (SVG) text, below their floor
**Fix kind:** advisory `reduce_text`; publication refusals use source-preserving `split_bullets` when supported, otherwise manual continuation guidance

Text ends up below the readability floor for its role in the deck's `viewing_mode` (go-slide-creator-vbic). Floors come from `tokens.MinReadableHPt`:

| Role | `present` (default) | `read` |
|------|--------------------|--------|
| title | 20pt | 20pt |
| body / card-title / card-body | 12pt | 10pt / 12pt / 9pt |
| caption (KPI labels, deltas, chips) / footnote | 10pt | 7pt |
| kpi-value | 18pt | 18pt |

Emitted from two fit sites, each tagging its text role:

- **Placeholders (validate AND generate):** autofit reports title / body text below the floor. Generation additionally refuses normalized ordinary native body text whose populated run sizes, combined with stored autofit, fall below the floor. Smaller populated child runs count; unused list levels and empty prompts do not. This publication guard applies even with `strict_fit: off`, preserves the authored source and any existing output file, and never silently expands a fixed slide count. Supported plain-bullet sources receive a grouped, source-preserving split suggestion; other sources require manual source-complete continuations or a suitable layout. Explicit author size overrides, disclosure/display roles, and generic pattern or chart predictions are outside this narrow guard. The policy does not change the fitted size or trim text. Preflight and generation read the master's `bodyStyle`, including size, line spacing and paragraph space-before; generic predictions remain advisory.
- **shape_grid cells (fit report / preflight):** the renderer writes cell text at its authored size with `<a:normAutofit/>` and shrinks every paragraph by one factor when the text overflows the cell. The fit report predicts that factor by measuring the cell's paragraphs in its text rectangle and reports the paragraph furthest below its floor. The factor is the stored autofit scale of the same shape writer generation uses — measured, for a named pattern's shapes, in the theme face the pattern sized them in when that face is host-independent (Calibri as its metric clone Carlito, Lora, Poppins Light, Arial), otherwise in Liberation Sans; rotated text along its line (go-slide-creator-ohhb2) — so every predicted shrink below a floor is reported (there is no longer a 0.85 reporting threshold), and cells of nested sub-grids — a stacked `chart-insights-split` column, the `image-text-split` text column, legends — are measured inside their parent cell less the 4pt sub-grid inset, as generation lays them out. A pattern nested in a grid cell (a DeckSpec `regions` slide's `stat-hero` or `timeline-horizontal`) is expanded at the bounds and theme generation gives it and its cells measured too; the finding path names the authored pattern (`…/cells/C/pattern/rows/…`) and `fix.params.pattern` its name (go-slide-creator-fn2ka). Before go-slide-creator-bzh34 neither was checked, so validate called slides clean that generation then refused. The prediction is `refuse` (severity `error`): generation reads the same stored scale off the same shape and refuses the run, so an advisory let `validate` approve decks `generate` then refused (go-slide-creator-b7qqg.3). The effective size uses generation's integer arithmetic (written hundredths × stored `fontScale`, truncated), so a paragraph a hair under its floor is refused by both or neither. `fix` is `reduce_cell_text` with the cell's `cell_path`, `max_chars` and the refused `paragraph_text`. `max_chars` budgets the whole cell, so a predicted (autofit-shrink) finding also names the field to cut: the check cuts each of the cell's paragraphs (longest first, keeping at least half), re-runs itself on the slide — re-expanding its pattern — and reports the first that clears as `edit_text` with its own `field_max_chars`; when none clears, `repair: "composition"` (fewer rows / bullets, shorter detail, more room or the native layout) and `edit_text` names the longest field without a budget (go-slide-creator-ifcng). Roles are inferred per paragraph: a lone one- or two-digit index marker (`1`, `04.`, `(2)`, an axis or step number) → `caption`; ≥24pt text containing a digit → `kpi-value` (a marker with a caption paragraph counts); bold → `card-title`; ≤40 chars → `caption`; else `card-body`. Display-size words are not KPI values.
- **shape_grid written runs (generate):** the same source roles are carried, per paragraph, to the written grid shapes. A populated run whose written size times stored autofit falls below its role's floor, or a populated frame with no usable area after its insets, refuses publication in every `strict_fit` mode with `/slides/N/rendered_shapes/ID/paragraphs/P`, no `fix`, and the source and any existing destination preserved. Native template chrome carries no grid role and is not checked here.
- **Embedded diagrams (svggen, validate dry-render AND generate):** a chart or diagram placed in a placeholder or grid cell is held to the same `viewing_mode` body floor as native text, measured at its placed size (SVG points × placement scale). The renderer scales the diagram's whole type model until its smallest role reaches the floor and sets the same placed floor as the fitters' shrink limit, so a dense diagram draws its labels at the floor (and may report `diagram.text_overlap` / `chart.label_clipped`) rather than at 7–11pt. Text a diagram still draws below the floor is measured, not predicted, so it refuses like written native runs; `fix.kind` is `simplify_or_enlarge_diagram` with `actual_pt` / `min_pt`. Standalone `render_diagram` output (no placement) is unaffected (go-slide-creator-h3x1i).
- **Rendered OOXML shapes (generate / render_deck_spec):** the generator also reads stored `fontScale` values after writing the slide. A finding from this pass locates the exact `p:cNvPr` shape in the PPTX as `/slides/N/rendered_shapes/ID`. That is a rendered-shape locator, not a place in the deck: on a raw-deck surface it is `debug.locator`, and the finding's `path` is the element that wrote the shape when the generator knows it (a grid cell's `shape/text`, the pattern value the cell shows) and the slide otherwise. The pass has no paragraph semantics and holds text to the body floor, except grid paragraphs that carry a source role: the written-run check above judges those, so a KPI caption under its figure is held to the caption floor, not body (go-slide-creator-ntvhh). On a DeckSpec `matrix_2x2` slide, a unique axis-end label additionally maps to the authored `x_low` / `x_high` / `y_low` / `y_high` semantic field.
- **DeckSpec (`validate_deck_spec` / `render_deck_spec`):** a pattern slide's grid prediction is `error` in `validate_deck_spec` with `path` naming the authored field whose text the refused paragraph carries (`/slides/0/tiers/0/items` — the source map stops at pattern values, so the paragraph text identifies the field) and `evidence.measured.font_pt` / `evidence.allowed.min_font_pt`, with the paragraph that was measured in `evidence.text` (the words without the pattern's inline tags, at most 120 characters). `render_deck_spec` gives a static prediction the same three facts in `evidence`, as its generation refusal has them. On a `raw_json2pptx` slide the payload is the author's own pattern, so `path` is the pattern value the paragraph carries (`/slides/9/slide/pattern/values/workstreams/1/name`; the parent object when a cell joins two of its values) and every unreadable cell of the slide is in the one response: the source map links any pointer of such a slide to `/slides/N/slide`, which named no value and folded the cells into one entry, so the next one surfaced on the following render (go-slide-creator-llxzd). Its message is `text renders at 10.8pt, below the 12pt minimum: the slide holds more than fits at a readable size`; when the paragraph is one the layout writes (a `RECOMMENDED` badge, the `Decisions requested` label) it says so and names what controls it, instead of asking the author to shorten it (go-slide-creator-vg73u). A field with a budget of its own (`edit_text`'s field, `field_max_chars`) gets a rewrite to that budget: `remediation.primary` is `shorten_text {max_chars}` and `next_tool_call` the patch; a 12-character eyebrow is never asked to fit a 532-character cell budget. A composition-level repair has no rewrite: the server looks for the smallest removal that clears the slide and offers it as a `patch_verified` patch, and failing that the kind's native-layout composition (`{"op":"add","path":"/slides/N/layout","value":"content"}`), also only when applying it clears the finding (go-slide-creator-vihnl, -4mmvb; see [SEMANTIC_COMPILER.md](SEMANTIC_COMPILER.md#one-remedy-per-finding)). A render refusal no longer collapses into `error`: `render_deck_spec` keeps it as a diagnostic with `code`, `severity: "error"`, `action: "refuse"`, `path`, `debug.raw_path` (the `rendered_shapes` locator), `evidence` (`measured`, `allowed`, `role`, `viewing_mode`, `measurement_source`, `text`), `next_tool_call` (also set top level) and `patch_verified`. Folded under a slide's capacity finding as a symptom, the refusal keeps its path and sentence, and the capacity finding keeps the measurement but not the paragraph's text: that text is one symptom, not the cause (go-slide-creator-b7qqg.4).
- **Native diagrams (validate AND generate):** a stored shrink below the 7pt footnote floor on a native diagram shape (`business_model_canvas`, `swot`, `nine_box_talent`, `porters_five_forces`, `pyramid`, …) refuses generation. When that refusal is raised, its path is rewritten from the shape id to the authored `/slides/N/content/J/diagram_value` and `pattern` names the diagram type. `validate --fit-report` / `validate_input(fit_report)` with a template lays the five diagram types above out in that template's placeholder with the generator's own builders and runs the same written-scale scan (`generator.NativeDiagramReadabilityPreflight`), so a pair generate refuses carries this code at `refuse` / `error` first (go-slide-creator-y72c3; parity pinned by `TestNativeDiagramReadabilityValidateGenerateParity`). The builders size their cells to measured text before any shrink is stored (go-slide-creator-zbo58): BMC row and stack splits, SWOT header bands, Porter's box heights and the pyramid apex width follow the text, and card bodies under a same-fill header keep the 0.5 cm margin on their visible edges but only the 0.05in OOXML default at the header seam.
- **Native diagram body text is 12pt, and a shrink carries a measured budget (go-slide-creator-6ne1m, go-slide-creator-35rsq).** `porters_five_forces`, `nine_box_talent`, `business_model_canvas`, `pestel`, `value_chain` and `pyramid` write their body text at the 12pt body step (they wrote 9–11pt, which no check saw because nothing was shrunk). Each lays itself out from measured text and gives up, in order: width (Porter's top and bottom boxes become bands with the factors beside the header on a region at least 690pt wide; nine-box cells set names in up to three columns, PESTEL segments and the two wide BMC cells set bullets in two), then top / bottom padding (the uniform 0.5 cm, then 10 / 7 / 5pt — `nativeVerticalPadSteps`, the patterns' row padding steps; left and right margins never), and only then type, as a stored autofit scale. `business_model_canvas` gives up type for all nine sections together: every section body is written at the one size (in whole-point steps under 12pt) at which all of them fit, declared on the runs and marked `fontScale="100000"`, so the stacked half-height cells are not set smaller than their neighbours and LibreOffice, which ignores a stored scale and refits only the shapes that overflow, draws the same sizes PowerPoint does; its section bodies are also measured with the bullets' hanging indent taken off the line, which the writer's own autofit measure leaves out (go-slide-creator-7ee4f); the finding's context then reads `set below the body size so that every section fits at one size`. A diagram whose layout had to shrink raises this finding on each shrunk shape as before, with these extra `fix.params`: `diagram_type`; `budget_item` (`factor` / `name` / `bullet` / `item` / `level`); `max_items_per_<container>` (`max_items_per_force`, `_cell`, `_section`, `_segment`, `_activity`, `_pyramid`) — how many one-line items every container holds at once at `budget_pt` (12) in this region; and `max_chars_per_item` — the length at which the writer starts a second line in the narrowest item column. The message ends `; at 12pt this <type> holds N one-line <item>s per <container> of about M characters each` (or `has no room for a <item> in every <container>: give it a larger region`). `pattern` names the diagram type. The budget is measured with the writer's own estimator in the template's placeholder, in the template's body face when that face is host-independent; N items of M characters are written with no shrink (`TestNativeShrinkCarriesAMeasuredBudget`). In a `shape_grid` cell or `compose` segment the same sentence is a generate warning at the cell's path, since the finding there names a rendered shape. Porter's draws every factor it is given: the list used to be cut at four (three for rivalry) with nothing reported.

Every generation refusal of this family (`TEXT_BELOW_READABLE_MIN`, `text_trimmed`, `readability_trimmed`, `table_rows_truncated`) names the authored slide (1-based), its layout name and pattern / diagram, and the authored path in the CLI error and the MCP diagnostic message, e.g. `slide 2 (layout "One Content", diagram "business_model_canvas") at /slides/1/content/1/diagram_value: …` (go-slide-creator-ygaln). CLI `generate --partial` drops the refused slide, regenerates the rest and reports a `CONTENT_DROPPED` (`review`) at `/slides/N` whose `fix.params` carry `cause` (the refusal code) and `refused_path`; it never drops the last remaining slide. `semantic render --partial` does the same for a DeckSpec (go-slide-creator-ptnuz); without it the first refused slide fails the deck, no file is written, the error names that slide and the diagnostics list every other refused slide at its own path, so one render shows the whole fix list. `generate_presentation` and `render_deck_spec` have no partial mode and return the refusal. `validate` / `validate_input` and `generate -dry-run` report the same refusal as an error at the same path, with or without the fit report: they run generation with nothing written and report what it refuses (go-slide-creator-ni65k). The failure's findings are the located refusal alone — CLI `generate` used to add a second `GENERATION_FAILED` finding carrying the same message.

Each refused text carries the same repair in its message, in the one response: `[box 3.50 x 0.46in (body_2), 131 characters render at 14.0pt, minimum 24pt; shorten the text to at most 78 characters, or put it in the unused placeholder "body_3" (6.10 x 2.00in)]`, or, when no larger free placeholder exists, `or choose a layout with a text box at least W x Hin`; a box that cannot read any text at its own size says so; a refusal that asks to preserve all source states the budget as `one slide of this box reads at most N characters` and never says to shorten. The character budget is measured with the fit that refused the text: its paragraphs, spacings, indents and insets, as the smaller of two ways to shorten it (trailing paragraphs dropped, or every paragraph cut by the same share), so a text cut to it by either route is not refused; the box named for a layout change is rounded up, is larger than the refused one, and when no box up to four times as tall holds the text the advice says so instead of naming one (go-slide-creator-avsad). Every path in the response, the `Also` list included, is the authored slide's, also after `--partial` dropped an earlier slide (go-slide-creator-7hskf). A text a template's own leading would shrink (a 180% line spacing on a lone caption) is measured at the 120% line height when it is one line in all; a density raise that does not hold without a shrink keeps the template's size, in `validate` as in the render (the prediction no longer applies the master's first-paragraph space-before). A content placeholder the takeaway band would cut to under half its height (the lower tile row of a dashboard layout) keeps its layout frame instead of being squeezed to a few points; the band is placed in free area or reported as `chrome_band_no_fit` (go-slide-creator-wf9da). A text whose widest word cannot be set whole at the readable minimum in a box under 1.2 em wide (a 0.39in decorative chip) is not written. A portable id (`body`, `body_2`) that resolves to such a box is first routed to the text placeholder that holds the text (swapping with a block whose own text fits the narrow box), with an info `placeholder_remapped` at `/slides/N/content/M/placeholder_id`; `validate` makes the same move. Where no placeholder holds the text, a `CONTENT_DROPPED` warning (`shrink_or_split`, so it blocks ready; `fix.params.cause: "box_too_narrow"`, with the box width and the width the word needs) names the block at `/slides/N/content/M`, in `validate` and in generate alike, and no `placeholder_overflow` is raised for it; the box is left as the layout draws it (go-slide-creator-s1f4t, go-slide-creator-kyo6b).

A strategy house's pillar bullets are judged as card body copy whatever their length: the length rule that reads a paragraph of 40 characters or fewer as a caption (10pt floor) no longer applies to them, so six pillars of five 40-character bullets, which shrink to 10.3pt, are refused exactly as five 44-character bullets were (`TEXT_BELOW_READABLE_MIN`, 12pt floor in `present`). The per-bullet `BODY_TOO_LONG` budget is measured at that floor on every shipped template (six pillars, no roof: 50 / 34 / 26 / 22 / 20 characters for 1 to 5 bullets; with a roof: 38 / 26 / 22 / 20 / 16; five pillars at 5 bullets: 36), and show_pattern's `text_budget_guide` lists 3 to 6 columns with that per-bullet figure at three bullets a pillar (go-slide-creator-tqis1, go-slide-creator-4o5sf).

A generation that refuses unreadable native text names every such text at once (go-slide-creator-7hskf): the first is the refusal, each further one is another `TEXT_BELOW_READABLE_MIN` diagnostic whose message starts `slide N:` and whose path is the content block, so one render shows the whole fix list instead of one slide per attempt. The fit that decides the shrink counts the OOXML default insets (0.1in left and right, 0.05in top and bottom), does not count space-before on a text box's first paragraph, and takes a placeholder's size from its layout's own level-1 style before the master's: a short one-line text in a one-line box (a 16pt kicker in a 0.49in box) keeps its size, and a box too small for its text (9pt tall) is reported instead of left to render at 2pt (go-slide-creator-wf9da).

`fix.params`: `strategy` (`split` when the text has more than 3 paragraphs, else `shorten`), `role`, `actual_pt`, `min_pt`, `viewing_mode`.

```json
{
  "path": "/slides/2/shape_grid/rows/0/cells/0/shape/text",
  "code": "TEXT_BELOW_READABLE_MIN",
  "message": "caption text renders at 7.4pt, below the 10pt minimum for viewing_mode \"present\" (cell text overflows; autofit shrinks 12pt to ~7.4pt); shorten the text",
  "fix": { "kind": "reduce_cell_text", "params": { "cell_path": "/slides/2/shape_grid/rows/0/cells/0", "max_chars": 40, "strategy": "shorten", "role": "caption", "actual_pt": 7.4, "min_pt": 10, "viewing_mode": "present", "measurement_source": "predicted", "paragraph_text": "Net revenue retention" } },
  "action": "refuse"
}
```

### Input-validation and render-time codes

These codes are advertised in `get_capabilities().vocabularies.fit_finding_codes`
and described in full by `describe_finding` / `json2pptx describe-finding <code>`.
Pattern-input codes (`min_items` … `unknown_key`) come from `Pattern.Validate` and
address the pattern object, e.g. `/slides/0/pattern/values/cells/3/header` or
`/slides/0/pattern/callout`; `refuse` means generation is blocked until fixed.

| Code | Action | Emitted at | Meaning and remedy |
|------|--------|------------|--------------------|
| `UNKNOWN_ENUM` | `refuse` | validate | An enum field received a value outside its allowed set. Use a value from `fix.params.allowed` (or the `get_capabilities` vocabularies). |
| `unknown_layout_id` | `refuse` | validate | `layout_id` is not one of the template's `canonical_layout_ids`. Pick one from `list_templates`. |
| `unknown_table_style_id` | `refuse` | validate | A table `style_id` is not in the template's `table_styles`. Pick one from `list_templates`, or drop it for the template default. |
| `hex_fill_non_brand` | `review` | validate | A `#RRGGBB` shape fill matches no theme or brand-allowlisted color. Use a scheme name (`accent1`…`accent6`, `lt1`/`dk1`, `lt2`/`dk2`) or register the hex via `register_template_setting`. |
| `callout_unsupported` | `refuse` | validate / expand | `pattern.callout` is set on a pattern without callout support (e.g. `kpi-3up`). Remove the callout or switch to a pattern listed in `fix.params.supports_callout_patterns`. |
| `min_items` | `refuse` | validate / expand | A pattern list is shorter than its minimum. Add items or pick a smaller pattern via `recommend_pattern`. |
| `max_items` | `refuse` | validate / expand | A pattern list is longer than its maximum. Trim items, split the slide, or pick a denser pattern. |
| `count_mismatch` | `refuse` | validate / expand | A fixed-arity pattern list has the wrong count (e.g. `bmc-canvas` needs exactly 9 cells). Resize the list to the stated count. |
| `required` | `refuse` | validate / expand | A required pattern field is missing. Supply it; `show_pattern <name>` lists the required fields. |
| `wrong_pattern` | `refuse` | validate / expand | The content's shape (e.g. item count) fits another pattern better. Swap to a pattern in `fix.params.suggested` (confirm with `recommend_pattern`) or reshape the content. |
| `empty_value` | `refuse` | validate / expand | A required pattern field is empty or whitespace-only. Supply real text, or remove the field if it is optional. |
| `out_of_range` | `refuse` | validate / expand | A numeric pattern field (or `cell_overrides` index) is outside its `[min,max]`. Use a value inside the stated range. |
| `unknown_key` | `refuse` | validate / expand | A pattern `values` / `cell_overrides` object carries a key outside the schema. Remove it or use the closest legal key from the message. |
| `text_overflow` | `review` | render | Text still overflows its placeholder after trimming trailing paragraphs. Shorten via `repair_slide` `reduce_text` or split the slide. |
| `no_autofit_overflow` | `review` | render | Text overflows a `noAutofit` placeholder, so PowerPoint cannot shrink it. Shorten the text or use a layout whose placeholder autofits. |
| `table_font_scaled` | `review` | render | A table's font was scaled down to the minimum readable floor to fit. Trim rows/columns, or accept the small font. |
| `column_width_deficit` | `review` | render | Authored table column widths could not be distributed into the available width, so widths fell back to a uniform floor. Make widths sum to the table width, or omit them. |
| `table_text_low_contrast` | `review` | render | A table cell's authored `text_color` does not read on its fill (or on the page when the cell is unfilled); the colour is kept, not repaired. Pick a colour that clears 4.5:1 (3:1 for large text) or omit it. |

## Scope Rules

Fit findings are scoped to **JSON-authored content only**. Content inherited from template layouts or masters is never checked.

### What is checked

- **Placeholder text** — body, content, and title placeholders populated from `slides[].content[]`
- **Shape grid cells** — shapes and tables authored in `slides[].shape_grid`
- **Pattern slides** — `slides[].pattern` is expanded once before the detectors run, so a named pattern is measured exactly like the equivalent hand-authored grid. Inside the engine its findings are rooted at `/slides/N/pattern/rows/R/cells/C/...` (the deck has no `shape_grid` at that index); a surface reports each at the pattern value the cell shows (`/slides/N/pattern/values/2/small`, or `/slides/N/pattern` when no one value is behind it) and keeps the cell as `debug.locator`. There is no cell in the deck JSON to edit, so the remedy is to shorten the pattern's own values: `reduce_cell_text` takes the value's pointer, or the cell locator, as `cell_path` and edits the value. Before go-slide-creator-adur the whole text-density and readability family skipped pattern slides, so the surface the skill recommends reported "no issues" on decks whose body text renders at 4-8pt.
- **Compose envelopes** — `slides[].compose` is expanded the same way
- **Content-level tables** — tables in `slides[].content[]` with `type: "table"`

### What is excluded

- **Layout-inherited shapes** — shapes that come from the template's slide layout or master are never checked. Callers filter these before passing to detectors.
- **Decorative shapes** — shapes with `role: "background"` or `role: "decor"` are skipped by `slide_bounds_overflow`, `footer_collision`, and `title_collision`. These are intentionally placed at edges or off-slide.
- **Sparse grids** — `sparse_layout` fires when the resolved visible cell area (fills, visuals, and measured text ink) of an author-sized raw grid is under 40% of the grid bounds area. Bounds are authoritative (never shrink). Named patterns, compose envelopes and grids made only of nested patterns are measured by `SLIDE_UNDERUSED` instead.
- **Autofit placeholders** — `placeholder_overflow` is suppressed when the placeholder has `normAutofit` or `spAutoFit` set, because PowerPoint will auto-shrink text to fit.
- **Layouts without footer** — `footer_collision` only fires when the slide's resolved layout declares a footer placeholder (dt, ftr, or sldNum). No finding is emitted on layouts using heuristic fallback positioning.
- **Shared geometry** — `slide_bounds_overflow`, `footer_collision`, and `title_collision` resolve shape_grid cell coordinates through the same layout-aware helper (`resolveGridGeometry` → `resolveGridBounds`) generation uses, so preflight evaluates the geometry that will actually render. `title_collision` only fires when a title-anchored content zone could be resolved for the slide. The text-density findings (`fit_overflow`, `cell_underfilled`) and the `strict_fit` gate resolve shape_grid cells through this **same** helper: `generateFitReport`/`evaluateStrictFit` are passed the resolved template layouts and slide dimensions, so a shape_grid cell is measured against the content-zone / virtual-layout bounds it will render into rather than generic full-slide defaults. CLI `generate`, MCP `generate_presentation` (the `strict_fit` gate), `validate -fit-report`, MCP `validate_input`, and `preview_presentation_plan` therefore agree on shape_grid fit findings and strict-refusal behavior. When no template can be resolved (e.g. `validate -fit-report` on a deck whose template name does not resolve), the report falls back to generic default bounds.

## Fix Kinds

Each finding includes a structured `fix` object with a machine-readable `kind`:

| Kind | Params | Description |
|------|--------|-------------|
| `reduce_text` | — | Shorten the text content to fit the available space |
| `shorten_title` | — | Shorten the title to avoid wrapping |
| `reposition_shape` | — | Move or resize the shape to stay within bounds |
| `split_at_row` | `row: int` | Split the table at the suggested row index |
| `split_pattern` | `filled_slots: int`, `recommended_max: int`, `first: int`, `second: int`, `title_part_2: string` | Split an overcrowded pattern grid across two slides |
| `swap_pattern` | `filled_pct: float`, `filled_slots: int`, `total_slots: int`, `reason: string` | Switch to a different pattern that better fits the content count |
| `use_one_of` | `available: string`, `did_you_mean?: string` | Replace the value with one of the listed alternatives |
| `replace_color` | `original_color: string`, `replacement_color: string`, `background_color: string`, `contrast_ratio_before: float`, `contrast_ratio_after: float` | Text color was auto-replaced for WCAG AA contrast compliance |
| `grow_pattern` | `filled_pct: float`, `bounds_height: int`, `content_height: int` | Content occupies too little of the available bounds — add more content or use a smaller pattern |
| `provide_data` | `chart_type: string` | Chart data is empty — provide data values |
| `provide_numeric_value` | `column: string`, `original_value: string`, `original_type: string` | A non-numeric chart value was coerced to zero — provide a numeric value |
| `provide_native_format` | `chart_type: string`, `expected_format: string` | Chart data shape was inferred — provide data in the native format |
| `add_detail_or_resize` | `current_density_pct: int` | Cell is underfilled — add more text content or use a smaller grid pattern |
| `remap_placeholder` | `from: string`, `to: string` | Author the resolved placeholder ID directly to avoid the engine's implicit remap |

## Per-Slide Finding Budget

To limit optional advice on dense decks, the default target is **5 findings per slide**. Refusals and `CONTENT_DROPPED` findings always remain visible, even when they alone exceed that target. Remaining slots are filled by:

1. **Severity** — `refuse` > `shrink_or_split` > `review` > `info`
2. **Actionability** — findings with a `fix` object rank above those without

When optional advice is suppressed, a `findings_truncated` summary counts only that omitted advice. Mandatory findings never count as suppressed:

```json
{
  "path": "/slides/2",
  "code": "findings_truncated",
  "message": "8 more findings suppressed on this slide; use verbose_fit to see all",
  "action": "info"
}
```

To bypass the budget and see all findings, pass `verbose_fit: true` (MCP) or `--verbose-fit` (CLI).

## Accessing Fit Findings

### MCP (generate_presentation)

Pass `fit_report: true` in the tool input. Findings appear in the response under `fit_findings`:

```json
{
  "file_path": "/tmp/out/deck.pptx",
  "fit_findings": [ ... ]
}
```

Pass `verbose_fit: true` to return all findings without the per-slide budget limit.

### CLI (validate)

```bash
json2pptx validate -fit-report examples/basic-deck.json
json2pptx validate -fit-report -verbose-fit examples/basic-deck.json
```

Findings are printed to stderr grouped by slide. Exit code is nonzero only if any finding has action `refuse`.

### Compact Responses

Responses are always compact JSON; the server still advertises `experimental.compact_responses: {}` and still honours the client capability and the deprecated `MCP_COMPACT_RESPONSES=1` environment variable, but neither changes anything.

Placeholder-copy findings quote where the sample originated and retain the
registered marker identity in `evidence.placeholder`. Repeated occurrences of
one marker can be grouped; distinct marker identities remain separate so their
authored fields and repair calls stay attributable.

## Measured layout review findings

These advisory findings use resolved geometry, written text sizes or known
semantic roles. They never clear a readability/content-loss blocker. Unknown
geometry is omitted; unlike roles and units are not compared. Fix kinds
`review_layout` and `align_top_insets` are authoring advice, not automatic
mutations. Their params include measured cell/slide paths and a hint.

### `TYPE_HIERARCHY_FLAT`

**Action:** `review`. A measured title is within 2pt of body size, or a known
caption is no smaller than body. Native placeholder roles are explicit;
raw grids compare only clear display headings with prose, excluding KPI
figures and 14pt card subheads. Restore the intended hierarchy.
A placeholder whose role is `stat` (a display numeral), `section_number`, `eyebrow` or footer-family chrome is not body text: it never sets the body size here, nor in `validate-template`'s `Content title larger than body` (go-slide-creator-fp84f).

DeckSpec slides (every kind but `raw_json2pptx`) do not raise the grid-heading variant: a kind's compiler owns the heading size (next_steps sets its bold "Decisions requested" lines at the 18pt of the plain action rows, apart by the accent rule; chart_insight and photo_grid size the heading a step above the body), so the author has no lever; the pattern owner fixes the sizes.

The message quotes the measured sizes and the patch ("set the heading to at least N pt or the prose to at most M pt"). What the diagnostics hide on a kind slide is not charged either: the score, `quality.slide_scores[].issues` and the gate leave it out, so a deck is never failed on a finding no diagnostic names, and it never makes a slide a problem slide (go-slide-creator-gpsyz).

### `PANE_FILL_IMBALANCE`

**Action:** `review`. Comparable sibling prose panes differ by more than
0.4 in measured ink/frame fill. Visual and KPI panes are not empty prose.
Rebalance shares or move text; params identify both cells and ratios.

### `EXHIBIT_TOO_SMALL`

**Action:** `review`. The only image/chart has less than 35% of the content
area. Enlarge its share or use a dedicated slide. Area is the frame, not a
claim that text inside an image is legible.

**Fix kind:** `set_image_width_pct` (executable, `params.pct` 30-60) on an
`image-text-split` slide, sized from the measured frame (the 4:3 picture's
area grows with the square of the column width) and rounded up to 5. It
sets `overrides.image_width_pct`, which also pins the column against the
pattern's own text-driven narrowing. `review_layout` (advisory) stays for
every other source (native placeholders, raw grids, charts, other patterns)
and when no width up to 60 reaches the share (go-slide-creator-v3rqf).

### `GUTTER_INCONSISTENT`

**Action:** `info`. Across at least three comparable content slides,
automatic horizontal/vertical gaps differ by over 4pt from their deck
median. Explicit grid bounds/gaps are intentional and exempt. Params name
the outlier slide and measured/median gutters.

### `NUMBER_FORMAT_INCONSISTENT`

**Action:** `info`. The same known currency/unit context mixes decimal or
grouping separators, currency placement or unit spelling. Explicit units
in KPI/prose strings and table headers provide context; different currencies
and scales are separate. Ambiguous separators are not guessed. Params list
conflicting formats/slides and a `formatter_hint`.

### `TITLE_ORPHAN`

**Action:** `info`. Measured title/heading wrapping ends with one word or
separates a number from its unit. Rewrite the heading or use a non-breaking
space for the number/unit pair; revalidate against the actual template.
A one-word last line is judged on the title as generation writes it: at the
layout title's own width, size and font, and not reported when generation's
line balancing (a right margin on the title) already repairs it. When the
template's title font is not installed on the host, the measure is a
substituted face and the coarser check applies; that check adds the title's
own letter spacing (`spc`, e.g. 3pt) to every glyph, since a tracked
title wraps earlier than its bare glyph widths say. When a non-breaking space
between the last two words (or between a number and its unit) repairs the wrap,
the finding carries it: `fix.params.suggested_title` (a DeckSpec finding:
`remediation.primary.params.suggested_title`) is the heading with that space in
place, so an agent applies the repair by setting the title to it. Not offered
for all-caps titles or a multi-paragraph heading, where the agent rewrites.
A title in a side column (a rail layout) wraps down the column by design, so a
short last line there is not reported; a number parted from its unit still is.

### `DETACHED_LABEL`

**Action:** `review`. A known KPI/hero sublabel is farther than 1.5× its
actual grid gap from its parent, or closer to another element. It applies
within the same native grid, including nested patterns. Move the label
toward the reported parent; params give the measured gap and threshold.

### `CONTINUATION_UNDERFILLED`

**Action:** `review`. An identified table continuation uses under half its
content frame, measured with the renderer's real row plan. Rebalance or
merge pages while retaining merged row groups. `split_slide` balances
unmerged continuations where legal and preserves source row offsets. The
message names the page size that spreads the rows evenly over the existing
pages, and `fix.params.split_at_row` carries it (go-slide-creator-d3o31).

### `STATUS_COLORS_INDISTINCT`

**Action:** `review`. Two actually used RAG colours on a known status
matrix have CIE76 deltaE below 20 after theme resolution. Unused palette
slots do not trigger it. Choose distinct inks and retain labelled legends.

## Visual-QA Aesthetic Findings

These codes are emitted by the `slide-visual-qa` Haiku skill (see [`skills/slide-visual-qa/SKILL.md`](../skills/slide-visual-qa/SKILL.md)) from screenshot inspection of rendered slides. Most are image-derived. `BASELINE_MISALIGN` also has a measured engine check; authored `REDUNDANT_LEGEND` and `CHART_VERTICAL_GRIDLINES` overrides have chart-engine advice. Screenshot inspection still checks the final result. Skill output is a JSON block of the shape `{"findings": [{"slide_index", "code", "severity", "detail"}]}`, consumed by `auto_repair` and other automation.

These findings never block generation. They raise the bar from "renders correctly" to "looks consulting-grade." Severity vocabulary differs from engine fit findings: visual-QA uses `blocking` / `warning` / `info` (matching output-validation findings), not `refuse` / `shrink_or_split` / `review` / `info`.

### `ACCENT_OVERLOAD`

**Severity:** `warning`

More than 2 distinct accent hues visible on a single slide, counting only accent fills (not background, neutrals, or text). Three or more accents on one slide reads as visual noise — the audience cannot tell which item carries the argument.

Engine has a related precondition `accent_overload` (lowercase) that checks accent counts in `shape_grid` JSON, but it only sees what JSON authors named. The visual-qa code catches cases where rendered swatches differ from the JSON (template defaults bleeding through, image content, etc.).

```json
{ "slide_index": 3, "code": "ACCENT_OVERLOAD", "severity": "warning", "detail": "3 distinct accent hues visible: coral, teal, gold" }
```

### `BASELINE_MISALIGN`

**Severity:** `warning`

Engine action `review`: same-role peers in one row whose measured first baselines differ by >2pt, with cell paths and `align_top_insets`. Visual QA can also report the raster symptom.

Body text in adjacent grid cells of a sibling pattern (`card-grid`, `kpi-*`, `comparison-2col`, `team-bios`, …) does not sit on the same horizontal baseline. Visible misalignment between sibling cards breaks the "one row, one beat" reading rhythm.

```json
{ "slide_index": 7, "code": "BASELINE_MISALIGN", "severity": "warning", "detail": "left KPI body baseline ~12px above right KPI body" }
```

### `MISSING_TAKEAWAY`

**Severity:** `info`

A slide carrying a chart or 2×2 matrix is missing a visually-distinct takeaway / "so what" line (the engine's takeaway band: bold dark text near the bottom of the slide). Without this band the audience has to derive the argument from the chart, which they rarely do correctly.

Engine has a parallel `takeaway_missing` (lowercase, action `review`) that fires when `slide.takeaway` is empty on chart/matrix slides; the visual-qa code catches cases where the takeaway text is present but the band is invisible (rendered with low contrast, off-slide, etc.).

```json
{ "slide_index": 5, "code": "MISSING_TAKEAWAY", "severity": "info", "detail": "bar-chart slide has no takeaway band" }
```

### `CHART_BORDER`

**Severity:** `warning`

A chart is rendered with a visible outer border framing the plot area. Borders add ink, frame the chart as decorative artwork, and clash with executive-style "data only" composition.

```json
{ "slide_index": 4, "code": "CHART_BORDER", "severity": "warning", "detail": "bar chart has a 1pt dk2 border around the plot area" }
```

### `CHART_VERTICAL_GRIDLINES`

**Severity:** `warning`

A bar or line chart is rendered with vertical gridlines along the value axis. Vertical gridlines on bar charts double-encode the bar lengths, and on most line charts they add ink without adding read accuracy. Executive style is horizontal gridlines only.

```json
{ "slide_index": 4, "code": "CHART_VERTICAL_GRIDLINES", "severity": "warning", "detail": "bar chart shows vertical gridlines at 25/50/75/100" }
```

### `REDUNDANT_LEGEND`

**Severity:** `warning`

A single-series chart (one bar/line/area series) carries a legend. A legend with one entry is pure noise — the title or axis label already names the series.

```json
{ "slide_index": 6, "code": "REDUNDANT_LEGEND", "severity": "warning", "detail": "single-series line chart shows a 1-entry legend ('Revenue')" }
```

### `NON_TABULAR_NUMS`

**Severity:** `warning`

Numeric labels (data labels, KPI numbers, table cells) are not right-aligned or do not use tabular figure spacing, so digit columns wobble between rows. Executive style requires tabular alignment so the audience can compare magnitudes by column position.

```json
{ "slide_index": 2, "code": "NON_TABULAR_NUMS", "severity": "warning", "detail": "KPI cards show ragged number widths ('1,243', '987', '12,408')" }
```

### `EYEBROW_NO_CAPS`

**Severity:** `info`

A slide carries an eyebrow / category line above the title that renders in regular body case instead of ALL-CAPS or with noticeably tighter letter spacing. Eyebrows that look like body text fail to anchor the slide as part of a section.

```json
{ "slide_index": 8, "code": "EYEBROW_NO_CAPS", "severity": "info", "detail": "eyebrow 'market context' renders in title case, no caps or letter-spacing distinction" }
```

### Missing image assets in DeckSpec

`SEMANTIC_IMAGE_MISSING` identifies `path: /slides/N` and `missing_path: /slides/N/image` whenever an `image_case` lacks an image, including labelled draft placeholders and the bundled example. `warn` and `off` allow a draft artifact, but DeckSpec delivery findings are blocking errors: deterministic readiness and publication remain false even after visual approval. Strict validation refuses the draft. Supply `image` / `photo` / `screenshot`, or use a text-only slide kind. Placeholder labels never satisfy this requirement.

`table.totals_row` accepts a boolean; strings such as `"true"` receive `SEMANTIC_FIELD_TYPE` at the field. Agenda `current` and its aliases accept a section title or a 1-based integer; fractional positions are invalid. Both full and compact per-kind schemas express these types.

## Additional `describe_finding` reference

The entries below complete the live `describe_finding` catalogue beyond the
fit guidance above. It includes operational, input, template, asset and rendering
diagnostics as well as fit advice; these codes are not all emitted by the fit
pass. Follow each entry's trigger and remedy. A review finding is not permission
to bypass a refusal, discard content, or lower the readability floor.

Generated from the canonical registry. After changing registry metadata, run
`go test ./cmd/json2pptx -run '^TestFitFindingsDocCoversDescribeCatalog$' -update-fit-appendix`.

## DECK_MONOTONY: when it fires and what blocks

Rule (go-slide-creator-rp0cu, u2xzy, tmd0n):

- A run is consecutive argument slides (title, section and appendix back-matter slides never join) with one **shape**: the pattern name, else the content types they carry.
- Text and picture slides are told apart by their **design**: the layout the slide is RESOLVED to, whether the author wrote `layout_id` or the engine chose it, reduced to its placeholder geometry (same box count, types and positions within 0.15 in). Colour variants of one layout are one design; writing `layout_id` on some slides, or alternating the ids of same-geometry layouts, does not end a run. The same generated output always gets the same verdict.
- Four or five slides of one shape raise `review`; six or more raise `refuse` (blocking), unless the run's charts or diagrams differ in type. Parts of one continued exhibit (`(1/2)`, `(cont.)`) count once.
- `describe_finding DECK_MONOTONY` reports `blocks: sometimes`: advisory below six slides, an error from six. The composition axis of the quality gate (`composition < min_composition_score`) applies the same design identity.

## One line in a one-line box keeps its native size (go-slide-creator-mbm0x)

A placeholder box exactly one line high (an 18pt body in 276999 EMU = 0.30in, as `sc037-37` slideLayout2 and `dstk-253` slideLayout102/117/214/215/232-237 draw it) has no room for its default 0.05in top and bottom insets. PowerPoint still draws a single line there at its own size (the box has no autofit; the line overlaps the insets), so the fit does the same: one paragraph that fits the box width on one line, in a box at least one line high, stays at the placeholder's size and raises no `TEXT_BELOW_READABLE_MIN`. A text that wraps to a second line, several paragraphs, or a box shorter than one line are unchanged and shrink or refuse as before. The slot budget `list_slide_kinds` states (`text <=N`) and the refusal therefore agree for these boxes.

## A body drawn in the reserved column is not cut to a sliver (go-slide-creator-ywevq)

The horizontal chrome clamp cuts a body, content or picture placeholder to the content frame, which excludes side artwork and the title column of a side-title layout. A box that keeps under a quarter of its width inside that frame was drawn in the reserved column itself, so it keeps the frame the template drew. `dstk-253` slideLayout102 puts a 22pt body (584200..6096000) under a title panel; the frame starts at 5717283, the clamp left a 378717 EMU (30pt) strip, and one word measured at 60% was refused as `TEXT_BELOW_READABLE_MIN` ("text renders at 10.8pt"). A box that keeps a quarter or more of its width is cut as before, and text that wraps or overflows its box still shrinks or refuses.

## Font stand-ins: the alias map, `FONT_SUBSTITUTED` and the width margins (go-slide-creator-x5oj9, -98hz8, -a5aoi)

Fit measurement needs the face a template renders in. A family the host lacks is measured with a stand-in, resolved in this order: the family itself on the host; its **alias** (built in, or from `font_map`); a face of the family's class (a serif with no twin is measured with Liberation Serif, Times New Roman or DejaVu Serif, a monospace with Liberation Mono, Courier New or DejaVu Sans Mono, never silently with a sans); then the embedded Liberation Sans.

Built-in aliases (case- and whitespace-insensitive): Calibri -> Carlito (embedded, exact), Calibri Light -> Carlito (embedded, near match), Cambria -> Caladea, Times New Roman -> Liberation Serif, Courier New -> Liberation Mono (host fonts, exact), Georgia -> Gelasio (host font, near match), Arial / Helvetica / Arimo / Liberation Sans -> embedded Liberation Sans (exact). **A family is reported as substituted only when its face is a stand-in**: an exact metric twin, Arial in any case included, is not (`textfit.FontSubstituted`, `textfit.MeasureRun` and `fontcache.Resolve` agree, `fontcache.Exact` is the one predicate; `borderlineSubstitutedTitle`'s 1.03 tolerance and the second Arial list in title balancing are gone). Only the embedded twins (Calibri, Arial) measure the same on every host (`HostIndependent`); the others measure with whatever the host installed **unless the face is pinned**: `HostIndependent` is also true for a family whose own file, or whose exact `font_map` twin's file, resolves from a pinned directory (`$JSON2PPTX_FONT_DIRS`, `fonts.dirs`, the data fonts directory; not the OS font directories). Autofit shrink, driver-tree and BMC measuring then use that face instead of the Liberation Sans stand-in, and generated bytes are the same on every deployment that ships the same font files; a near-match alias is a stand-in and never qualifies (go-slide-creator-26hrr). The template layer of `font_map` is process-wide; MCP tool calls hold one gate so concurrent calls on different templates do not mix layers (go-slide-creator-syp2x).

`font_map` overrides and extends the table: family -> `{family, exact, class, margin_pct}`. `family` is the face to measure with, `exact: true` declares it a real metric twin (no `FONT_SUBSTITUTED`), `class` is `sans`, `serif` or `mono`, `margin_pct` (1-50) replaces the width reserve. Layers, nearest wins: the template's metadata `font_map` (embedded part or sidecar, applied per analysis), the deployment config's `font_map` (or `JSON2PPTX_FONT_MAP`, a JSON object of the same shape, which replaces the file's), the built-ins. The template layer is process-wide: a server measuring several templates sets it per render.

**`FONT_SUBSTITUTED` lists every stand-in once**, not only the two theme fonts: the theme title/body fonts and each typeface a layout placeholder resolves to (`+mj-lt` / `+mn-lt` follow the theme), each family in its first spelling, with the face it is measured in.

**Width margins follow the stand-in.** A measurement in a stand-in keeps a reserve because the real face's widths are a guess: a must-not-break token (a KPI value, a label word) may take `100 - 2*margin` percent of its width (`textfit.AtomicTokenWidthPt`, driver-tree and body-zone labels), a title reserves `margin` percent of its width in the body-zone reservation. The default margin is 10 (so tokens keep the former 80%); a family of class `mono` reserves 25 because a monospace face is far wider than the sans stand-in; `margin_pct` sets it per family. An exact face keeps no margin.

**The preview-font finding (info, once per deck, go-slide-creator-5fap4; its entry is in the reference below)** says the same fact for the agent that looks at previews: a template typeface is not installed for the renderer behind `render_deck_thumbnails`, so the preview shows a stand-in face while the .pptx names the real font and PowerPoint shows it. It names up to three fonts with the face each is previewed in, costs no score points, and is not a defect of the deck: leave a little room on tight lines, which wrap differently in the stand-in.

**Layout steering (go-slide-creator-5fap4).** An explicit `layout` that names a layout of the template is honoured for every kind whose layout has a title and a content zone: a drawn kind (pattern, shape grid, composition) and a plain page of text (`plain_list`, a kind that fell back to bullets) both sit on it, the unused body placeholders are not emitted. A name repeated across masters resolves to the layout of the deck's own layout family with a solid ground. Only a layout that cannot host the slide (a picture, chart or table placeholder, or a content zone under 55% of the slide width) is refused, and the pattern-not-available advisory (reference below) then says why and names the template layouts that can (`fix.params.allowed`). `get_started(task: brief, template)` returns `template.layout_map`, a paste-ready `meta.layout_map` for the layouts no kind reaches, and the layout-breadth finding (reference below) carries the same value as `fix.params.value`; the product never applies a map by itself. The deck's layout family is the template's primary master, unless that master has no plain page of text (every title-and-body layout of it sits on a picture, a gradient or sample artwork): then it is the master that has one, the lightest ground first. Title, section, content and closing layouts, and the synthesized Blank + Title, all come from that master.

**Brand risks.** `get_started(task: brief, template)` also returns `template.brand_risks`: static text and logo pictures the template draws on the layouts of the deck's family (each with `layouts` of `of` showing it, `where` master, layouts or `unused_master`: third-party text or a logo on a master no layout of the deck uses, in the file but not drawn on slides; small unnamed pictures count as logos). The deck cannot remove the drawn ones. A risk with `role: "template_mark"` is drawn by the template's own master: it is the template's brand mark, carried on every slide, and needs no decision (mention it once, do not ask the user). An entry without a role (drawn by some layouts only) is worth one line to the user in case the name is not theirs.

<!-- BEGIN GENERATED: describe_finding reference -->

### `AMBIGUOUS_CANONICAL_ROLE`

Two template layouts tie for a canonical role.

- **Severity:** review
- **When emitted:** Template profiling assigns equal confidence to multiple layouts for one role.
- **Action:** Inspect the competing layouts and set an explicit canonical role binding.

### `AMBIGUOUS_INPUT`

The request could be interpreted more than one way.

- **Severity:** refuse
- **When emitted:** Two mutually exclusive inputs were supplied (e.g. both inline JSON and a file path for the same argument).
- **Action:** Supply exactly one of the conflicting inputs. Check the message for which inputs collided.

### `ASSET_PATH_ENV_UNSET`

An asset path requires an environment variable that is not set.

- **Severity:** refuse
- **When emitted:** An asset is referenced via an env-rooted path but the named environment variable is unset.
- **Action:** Set the environment variable named in the message. Or reference the asset with a direct path instead of an env-rooted one.

### `ASSET_TOO_LARGE`

An asset exceeds the maximum allowed size.

- **Severity:** refuse
- **When emitted:** An icon or image asset's byte size exceeds the configured cap (see get_capabilities for the limit).
- **Action:** Recompress or downscale the asset to fit under the limit. Use a vector (SVG) icon instead of a large raster image.

### `CANCELLED`

The caller cancelled an in-progress render.

- **Severity:** refuse
- **When emitted:** The MCP request context is cancelled while preparing or returning slide images.
- **Action:** Retry the render if slide images are still needed.

### `CHART_SCOPED_PLAN_OBSERVATIONS`

A quarter-specific plan series contains numeric observations in other quarters.

- **Severity:** review
- **When emitted:** A series named for a single quarter, such as Q4 Plan, includes numeric values, including zero, in other quarters. Strict validation promotes this review to an error.
- **Action:** For a single-quarter target, put the target with its period and units in a visible insight and remove the scoped series from the multi-quarter chart. Keep the remaining series as a native editable chart. For a plan or benchmark that genuinely applies across periods, use a label that describes that scope and retain the measured zeros.

### `CHART_SERIES_LENGTH_MISMATCH`

A chart series has a different number of values than the chart has categories.

- **Severity:** refuse
- **When emitted:** chart validation finds a series whose values array is shorter or longer than categories. The renderer plots the values it has and leaves the rest of the categories empty, so a truncated array — the most likely slip after editing a chart by hand — used to ship as a confidently wrong chart that every gate called clean.
- **Action:** Give every series exactly one value per category. Use zero only for a measured zero. For a missing observation, use a line chart gap or omit the category.

### `CHART_VALUE_NOT_NUMERIC`

A chart value is not a number.

- **Severity:** refuse
- **When emitted:** chart validation finds a quoted figure ("10"), a null, or an object where a number belongs. The chart then renders as an empty plot with a format-error label.
- **Action:** Write the values unquoted: [10, 20, 30], not ["10", "20", "30"]. Supply the measured value, omit the category, or use a line chart gap.

### `CHROME_OFF_SLIDE`

A footer, date or slide-number box lies outside the slide.

- **Severity:** review
- **When emitted:** Output validation finds a dt / ftr / sldNum placeholder written with an explicit box that reaches beyond the slide's edges, so the page number is clipped or missing.
- **Action:** Regenerate the deck; if the template's own footer geometry is the cause, fix its footer placeholders.

### `DANGLING_REL`

A PPTX relationship points to a missing part.

- **Severity:** refuse
- **When emitted:** OPC validation resolves a relationship target that does not exist.
- **Action:** Repair the relationship target or regenerate the affected slide.

### `DEFAULT_TEMPLATE_NOT_FOUND`

The configured default template resolves in no templates directory.

- **Severity:** review
- **When emitted:** `json2pptx config show` finds a default_template that matches no template in any configured templates directory or the bundled set.
- **Action:** Name a template that list_templates offers, or add the missing .pptx to a templates directory. Run `json2pptx config show` again to confirm the warning is gone.

### `DUPLICATE_ID`

A slide repeats a shape identifier.

- **Severity:** refuse
- **When emitted:** OOXML validation finds duplicate non-visual property IDs.
- **Action:** Assign unique shape IDs or regenerate the slide.

### `DUPLICATE_LAYOUT_ID`

A slide master or layout id is used more than once.

- **Severity:** refuse
- **When emitted:** Output validation finds one id on two <p:sldMasterId> / <p:sldLayoutId> entries.
- **Action:** Give every master and layout entry a unique id or regenerate the package.

### `DUPLICATE_REL_ID`

A PPTX relationships file reuses an ID.

- **Severity:** refuse
- **When emitted:** OPC validation finds two relationships with the same identifier.
- **Action:** Assign unique relationship IDs or regenerate the package.

### `DUPLICATE_SLIDE_ID`

presentation.xml repeats a slide id.

- **Severity:** refuse
- **When emitted:** OPC validation finds two <p:sldId> entries with the same id.
- **Action:** Give every <p:sldId> a unique id or regenerate the package.

### `EMPTY_REQUIRED_ATTR`

A required OOXML attribute is empty.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a mandatory attribute with no value.
- **Action:** Supply the required value or regenerate the affected shape.

### `FILE_NOT_FOUND`

A referenced file does not exist.

- **Severity:** refuse
- **When emitted:** A file path argument (deck JSON or an asset) cannot be opened.
- **Action:** Check the path; prefer an absolute path. Confirm the file exists and is readable by the process.

### `FILE_READ_ERROR`

An input file named on the command line could not be read.

- **Severity:** refuse
- **When emitted:** The CLI validate path cannot open or read the deck JSON it was given (missing path, wrong permissions, a directory).
- **Action:** Check the path exists and is a readable file, not a directory. Prefer an absolute path; a relative one resolves against the process working directory.

### `FONT_SUBSTITUTED_IN_PREVIEW`

A template font is not installed for the preview renderer; previews show a stand-in face, PowerPoint shows the real one.

- **Severity:** review
- **When emitted:** Once per deck, when a typeface of the template (a theme font or the face of a layout placeholder) is not installed on the host that renders the previews (render_deck_thumbnails, LibreOffice). The finding names up to three such fonts and the face the preview uses. It describes the preview only: the .pptx names the real font, so PowerPoint shows it. It never costs score points.
- **Action:** Do not treat the different face in a preview as a defect of the deck, and do not edit the template or the text because of it. Titles or body lines that wrap differently in the preview than in PowerPoint are the one visible effect: leave a little room on tight lines. To get faithful previews, install the font (json2pptx fonts, JSON2PPTX_FONT_DIRS or fonts.dirs) or map it to an installed face with font_map.

### `HEURISTIC_INSPECTION_FAILED`

A slide's heuristic inspection could not run (e.g. the image failed to decode).

- **Severity:** review
- **When emitted:** The pure-Go heuristic inspector (used when ANTHROPIC_API_KEY is unset) could not decode a slide image, so it produced no findings for that slide. The result is degraded — absence of findings does not mean the slide is clean.
- **Action:** Re-render the slide to a valid PNG/JPG and re-inspect. For a full vision-backed inspection, set ANTHROPIC_API_KEY.

### `ICON_AMBIGUOUS`

An icon name matches more than one bundled icon.

- **Severity:** refuse
- **When emitted:** An icon name resolves to multiple bundled icons across icon sets.
- **Action:** Use the fully-qualified icon name from fix.params / evidence.suggestions. Disambiguate by prefixing the icon set.

### `ICON_BUNDLED_NAME_UNKNOWN`

A bundled icon name is not in the catalog.

- **Severity:** refuse
- **When emitted:** An icon name does not match any bundled icon.
- **Action:** List icons and pick a known name. Check evidence.suggestions for the closest valid names.

### `ICON_FILL_IGNORED_ON_INLINE`

An icon `fill` was ignored because inline `svg_data` is set.

- **Severity:** review
- **When emitted:** An icon supplies both inline svg_data and a fill color; the engine cannot recolor pre-rendered SVG markup, so fill is dropped.
- **Action:** Pre-color the inline svg_data markup directly. Or remove svg_data and use name/path with fill instead.

### `ICON_LIST`

Listing the available icons failed.

- **Severity:** refuse
- **When emitted:** The bundled icon catalog cannot be enumerated.
- **Action:** Retry the request. If it persists, report the failure with the input_sha256.

### `ICON_MISSING`

An icon reference is empty.

- **Severity:** refuse
- **When emitted:** An icon entry supplies none of name, path, or svg_data.
- **Action:** Supply exactly one of name, path, or svg_data on the icon entry.

### `ICON_NOT_FOUND`

The requested icon could not be found.

- **Severity:** refuse
- **When emitted:** An icon name or path does not resolve to a bundled icon or a readable file.
- **Action:** List icons and use a known name; check evidence.suggestions for near matches. For a file icon, confirm the path exists.

### `ICON_PATH`

An icon path argument is invalid.

- **Severity:** refuse
- **When emitted:** An icon path cannot be used (a general path failure not covered by a more specific ICON_PATH_* code).
- **Action:** Supply a valid icon path, or use a bundled icon name instead. List bundled icons via the icons command.

### `ICON_PATH_EXT_INVALID`

An icon path has an unsupported file extension.

- **Severity:** refuse
- **When emitted:** An icon path's extension is not one of the allowed image/SVG types.
- **Action:** Use a .svg or .png asset. Convert the source asset to a supported format.

### `ICON_PATH_SYMLINK_ESCAPE`

An icon path resolves through a symlink that escapes the allowed root.

- **Severity:** refuse
- **When emitted:** Symlink resolution of an icon path lands outside the asset root.
- **Action:** Store the asset directly under the asset root rather than behind a symlink. Reference the real file location.

### `ICON_PATH_TRAVERSAL`

An icon path attempts directory traversal outside the allowed root.

- **Severity:** refuse
- **When emitted:** An icon path contains ".." segments that escape the asset root.
- **Action:** Place the asset under the allowed asset root. Reference it with a relative path that does not contain "..".

### `IDEMPOTENCY_CONFLICT`

An idempotency_key was reused for a request whose content changed.

- **Severity:** refuse
- **When emitted:** generate_presentation, auto_repair, or make_deck receives an idempotency_key that already cached a successful response, but the new request's normalized fingerprint differs from the original. Replaying would return a deck for the wrong content, so the server refuses.
- **Action:** Use a fresh idempotency_key when the deck/outline or any other argument changes — the key is a retry token, not a request id. To replay the original result, restore the exact input that produced it (evidence.original_fingerprint identifies it).

### `ILLEGAL_XML_CHAR`

Slide text contains an illegal XML character.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a character forbidden by XML 1.0.
- **Action:** Remove or replace the control character in the source text.

### `IMAGEMAGICK_TIMEOUT`

ImageMagick exceeded its render deadline and was killed.

- **Severity:** refuse
- **When emitted:** A PDF→PNG conversion subprocess ran past its bounded deadline and its process group was terminated.
- **Action:** Retry the render (pass force=true). If it recurs, lower the render density or skip image rendering and ship the .pptx without thumbnails.

### `IMAGEMAGICK_UNAVAILABLE`

ImageMagick is required for this operation but is not available.

- **Severity:** refuse
- **When emitted:** An image conversion step needs ImageMagick and it is not installed or not on PATH.
- **Action:** Install ImageMagick and ensure convert/magick is on PATH. Skip image conversion if only the .pptx is needed.

### `INSPECT_DISABLED`

Visual inspection is disabled.

- **Severity:** refuse
- **When emitted:** inspect is invoked while the visual-QA backend is disabled or unconfigured.
- **Action:** Enable and configure the inspect backend. Skip inspection if the visual-QA agent is unavailable.

### `INTERNAL`

An unexpected internal error occurred.

- **Severity:** refuse
- **When emitted:** An unhandled server-side failure surfaces; the operation could not complete.
- **Action:** Retry the request. If it persists, report the failure with the input_sha256 for correlation.

### `INVALID_ARG`

A tool argument is missing or invalid.

- **Severity:** refuse
- **When emitted:** An MCP argument-error path receives no more specific diagnostic code.
- **Action:** Correct the field named in the finding and retry with the expected type or value.

### `INVALID_COLOR`

An OOXML color value is invalid.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a malformed direct color value.
- **Action:** Use a valid six-digit RGB color or a supported theme color.

### `INVALID_DECK_SPEC`

The DeckSpec stored under deck_id could not be parsed or compiled.

- **Severity:** refuse
- **When emitted:** A raw-deck tool (generate, validate, repair) is given a semantic deck_id whose stored DeckSpec no longer parses, fails semantic compilation, or compiles to a presentation that cannot be encoded.
- **Action:** Run validate_deck_spec on the deck_id, fix the reported semantic diagnostics with a patch, and retry the raw-deck tool.

### `INVALID_GRID`

A shape_grid is structurally invalid.

- **Severity:** refuse
- **When emitted:** Dry-run / preflight finds a shape_grid whose rows, columns, or cell spans do not form a valid grid.
- **Action:** Fix the grid's rows/cols and cell row_span/col_span so cells tile the grid without gaps or overlaps. Start from a known-good skeleton via expand_pattern, then edit values.

### `INVALID_IMAGE`

An image supplied for inspection is invalid.

- **Severity:** refuse
- **When emitted:** inspect_slide_images receives an unreadable or malformed image.
- **Action:** Supply a valid PNG/JPG image. Re-render the slide to images before inspecting.

### `INVALID_JSON`

The JSON payload could not be parsed.

- **Severity:** refuse
- **When emitted:** The deck JSON or request body is not syntactically valid JSON.
- **Action:** Fix the syntax error at the reported offset (unbalanced braces, trailing commas, unquoted keys). Validate the document with a JSON linter before resubmitting.

### `INVALID_KEY`

An object contains a key the schema does not allow.

- **Severity:** refuse
- **When emitted:** Strict key checking finds an unknown or misspelled field on a slide, content item, or value object.
- **Action:** Remove or rename the offending key at evidence.path. Check get_input_schema for the allowed field names at that level.

### `INVALID_PARAMETER`

A supplied argument has the wrong type or an illegal value.

- **Severity:** refuse
- **When emitted:** Argument validation finds a parameter present but malformed (wrong JSON type or out-of-range value).
- **Action:** Correct the value at evidence.path to match evidence.expected_type. Consult get_input_schema for the parameter's accepted shape.

### `INVALID_PATH`

A JSON path or file path argument is malformed or unresolvable.

- **Severity:** refuse
- **When emitted:** A path argument cannot be parsed or does not resolve to a node/file.
- **Action:** Supply a valid path; for files prefer an absolute path. For JSON pointers, confirm each segment exists in the document.

### `INVALID_SCHEME`

A color references an invalid theme scheme slot.

- **Severity:** refuse
- **When emitted:** OOXML validation finds an unknown scheme color name.
- **Action:** Use a valid theme scheme color such as accent1 or dk1.

### `INVALID_SLIDE`

A slide object is structurally invalid.

- **Severity:** refuse
- **When emitted:** A slide cannot be interpreted — e.g. it has no resolvable layout_id/slide_type or malformed content.
- **Action:** Give the slide a valid layout_id or slide_type and well-formed content[]. Compare the slide against get_input_schema.

### `INVALID_SLIDE_INDEX`

A slide index argument is out of range.

- **Severity:** refuse
- **When emitted:** A tool references a slide index that does not exist in the deck.
- **Action:** Use a 0-based index inside [0, slide_count). Read the deck length first if you are unsure how many slides exist.

### `INVALID_STRUCTURE`

The deck-level "structure" envelope could not be expanded into a slide sequence.

- **Severity:** refuse
- **When emitted:** A deck uses the top-level "structure" field (cover / closing / sections / auto_agenda) and its shape is invalid — e.g. a section with no slides, or a malformed cover block.
- **Action:** Fix the structure block named in the message; each section needs a title and at least one slide. Call get_input_schema for the structure envelope's exact shape, or drop to a flat top-level "slides" array instead.

### `INVALID_TABLE`

A table has invalid OOXML structure.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a malformed table grid, row, or cell.
- **Action:** Correct table dimensions or regenerate the table.

### `LAYOUT.MISSING_ROLE`

The template has no layout for one of the four canonical content families (title slide, section divider, one-content, Q&A / closing).

- **Severity:** review
- **When emitted:** examine_template reports TPL.LAYOUT.MISSING_ROLE once per absent family, with details.family and details.expected_layout_type; the finding is a warning, not a refusal.
- **Action:** Slide kinds that need the missing family cannot resolve a native layout: title, section and closing slides fall back to synthesis where supported, otherwise pick another kind. Add a layout of that family to the template (the get_started(task=onboard-template) sequence lists the required roles) and re-run examine_template.

### `LAYOUT.PLACEHOLDER_OFF_SLIDE`

A text placeholder's frame lies partly outside the slide.

- **Severity:** review
- **When emitted:** examine_template finds a title, subtitle, body or content placeholder whose frame extends past a slide edge by more than 1 percent of that side while still overlapping the slide, or a title frame wholly off the slide (its text cannot be seen); other frames wholly off the slide are treated as parked and skipped.
- **Action:** Do not target the listed layouts for slides whose text matters: the part outside the slide is clipped. Fix the placeholder frame in the template.

### `LAYOUT.STATIC_TEXT`

A layout or master draws static text on every slide that uses it.

- **Severity:** review
- **When emitted:** examine_template finds text in a non-placeholder shape of a layout or master (a third-party logo word, a confidentiality footer, a promotional card); decorative glyphs without a letter or digit are not counted. One finding per template lists the parts and their text, also on layouts[].static_text and masters[].static_text.
- **Action:** Avoid layouts whose static text does not belong in the deck, or ask the template owner to remove the shape; it cannot be overridden from a slide. A footer that fits the deck (a copyright line) needs no action.

### `LAYOUT_DEPRECATED`

The slide addresses a layout its template marks deprecated.

- **Severity:** info
- **When emitted:** slide.layout_id (a slideLayoutN id, an alias or a display name) resolves to a layout whose layout_hints entry sets deprecated: true. Deprecated layouts are never chosen by auto selection or by canonical ids such as content, but an explicit address still works.
- **Action:** Drop layout_id to let auto selection choose a current layout, or use a canonical id such as content. Keep the explicit layout_id if the old layout is intended; the finding is informational.

### `LAYOUT_DERIVED`

An asymmetric two-column slide was derived from a template layout.

- **Severity:** info
- **When emitted:** A slide requests two-column-wide-narrow or two-column-narrow-wide. Generation keeps the native Two Content layout's styling and outer bounds but resizes its body columns to 65/35 or 35/65 with at least a 0.3-inch gutter.
- **Action:** No action is needed if the derived geometry fits the content. Use two-column for the template's native balanced column widths.

### `LAYOUT_GEOMETRY_UNSUITABLE`

The slide's layout leaves too little room around its title for a pattern, shape_grid or compose block.

- **Severity:** review
- **When emitted:** Preflight resolves the content zone of the slide's explicit layout (the area between its title, footer and side art) and finds it under a quarter of the slide tall or under 40% of its width. A title across the bottom or down one side of the layout is reserved from its own edge, so only a layout that is mostly title, or art, still gets here. The cause is the layout's geometry, not the content: shrinking the content does not help.
- **Action:** Pick a layout whose title is a band across the top: set layout_id to blank-title (fix.params.layout_id) or a canonical id such as content. Or keep the layout and give the slide a block that fits the area left (fix.params.area_in), such as a short list or a single stat.

### `LAYOUT_RELATIONSHIP_INVALID`

A template layout has an invalid master or theme relationship.

- **Severity:** refuse
- **When emitted:** Template profiling cannot resolve a layout's relationships.
- **Action:** Repair the layout's OOXML relationship targets or use a conforming template.

### `LAYOUT_UNRESOLVABLE`

No layout in this template can host the slide's declared slide_type.

- **Severity:** review
- **When emitted:** Layout auto-selection finds no layout matching the slide's type — the template is missing that role entirely (e.g. only Title Slide and Blank are present). A pattern / shape_grid / compose slide then falls back to the template's blank canvas with a warning, since those need only a canvas; any other slide refuses, because there is nowhere to put its placeholders.
- **Action:** Set slide.layout_id explicitly to one of fix.params.candidates — the layouts this template actually declares. Or pick a template that declares the role: call list_templates and check canonical_layout_ids, or examine_template for the missing-role findings. For a pattern or shape_grid slide the canvas fallback is usually acceptable; the finding tells you the placement was not the engine's first choice.

### `LAYOUT_VERTICAL_TEXT`

The slide's layout sets vertical text, so its title or body renders rotated.

- **Severity:** info
- **When emitted:** slide.layout_id (a slideLayoutN id, an alias or a display name) resolves to a layout whose title or body placeholder is vertical (type vertTx or vertTitleAndTx, a vertical bodyPr or orient=vert). Such layouts are never chosen by auto selection, as a fallback or by a canonical id; only naming one reaches it.
- **Action:** Drop layout_id, or use a canonical id such as content, so a horizontal layout is chosen. Keep the layout only for vertical-script text (CJK) the template meant it for.

### `LIBREOFFICE_TIMEOUT`

LibreOffice exceeded its render deadline and was killed.

- **Severity:** refuse
- **When emitted:** A PPTX→PDF conversion subprocess ran past its bounded deadline; its process group was terminated so it could not hold the render lock indefinitely.
- **Action:** Retry the render (pass force=true) — a single wedged conversion is often transient. If it recurs, the LibreOffice environment is likely stuck: restart it, or skip image rendering and ship the .pptx without thumbnails.

### `LIBREOFFICE_UNAVAILABLE`

LibreOffice is required for this operation but is not available.

- **Severity:** refuse
- **When emitted:** A PPTX→image step needs LibreOffice and it is not installed or not on PATH.
- **Action:** Install LibreOffice and ensure the soffice binary is on PATH. Skip image conversion if only the .pptx is needed.

### `MALFORMED_XML`

A PPTX XML part is malformed.

- **Severity:** refuse
- **When emitted:** OPC validation cannot parse a package XML part.
- **Action:** Regenerate or repair the malformed XML part.

### `MISSING_CONTENT_TYPE`

A PPTX part has no content type.

- **Severity:** refuse
- **When emitted:** OPC validation finds a part without a matching content-type declaration.
- **Action:** Add the correct content-type declaration or regenerate the package.

### `MISSING_CONTENT_TYPE_OVERRIDE`

A required PPTX content-type override is absent.

- **Severity:** refuse
- **When emitted:** OPC validation finds a part that needs an explicit override.
- **Action:** Add the missing override to [Content_Types].xml or regenerate the package.

### `MISSING_ELEMENT`

A required OOXML element is absent.

- **Severity:** refuse
- **When emitted:** PPTX package validation cannot find a mandatory XML element.
- **Action:** Regenerate the affected part with the required element.

### `MISSING_PARAMETER`

A required tool or CLI argument was not supplied.

- **Severity:** refuse
- **When emitted:** Argument validation finds a required parameter absent or empty.
- **Action:** Supply the parameter named in evidence.path. Replay the call in next_tool_call with the missing field filled in; example_value shows a valid value.

### `MISSING_PART`

A required PPTX package part is missing.

- **Severity:** refuse
- **When emitted:** OPC validation cannot find a referenced package part.
- **Action:** Regenerate the deck or restore the missing part and its relationship.

### `MULTIPLE_CURRENT_STAGES`

More than one journey stage is marked current.

- **Severity:** review
- **When emitted:** A journey-maturity pattern has multiple stages with current=true.
- **Action:** Mark exactly one stage current so the progress marker is unambiguous.

### `OOXML_CHROME_OFF_SLIDE`

A footer, date or slide-number box lies outside the slide.

- **Severity:** review
- **When emitted:** Output validation finds a dt / ftr / sldNum placeholder written with an explicit box that reaches beyond the slide's edges, so the page number is clipped or missing.
- **Action:** Regenerate the deck; if the template's own footer geometry is the cause, fix its footer placeholders.

### `OOXML_DUPLICATE_ID`

A slide repeats a shape identifier.

- **Severity:** refuse
- **When emitted:** OOXML validation finds duplicate non-visual property IDs.
- **Action:** Assign unique shape IDs or regenerate the slide.

### `OOXML_EMPTY_REQUIRED_ATTR`

A required OOXML attribute is empty.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a mandatory attribute with no value.
- **Action:** Supply the required value or regenerate the affected shape.

### `OOXML_ILLEGAL_XML_CHAR`

Slide text contains an illegal XML character.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a character forbidden by XML 1.0.
- **Action:** Remove or replace the control character in the source text.

### `OOXML_INVALID_COLOR`

An OOXML color value is invalid.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a malformed direct color value.
- **Action:** Use a valid six-digit RGB color or a supported theme color.

### `OOXML_INVALID_SCHEME`

A color references an invalid theme scheme slot.

- **Severity:** refuse
- **When emitted:** OOXML validation finds an unknown scheme color name.
- **Action:** Use a valid theme scheme color such as accent1 or dk1.

### `OOXML_INVALID_TABLE`

A table has invalid OOXML structure.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a malformed table grid, row, or cell.
- **Action:** Correct table dimensions or regenerate the table.

### `OOXML_LOW_FALLBACK_DPI`

An SVG fallback image is below 96 DPI at display size.

- **Severity:** review
- **When emitted:** Output validation measures a low-resolution PNG fallback for an SVG picture.
- **Action:** Regenerate the fallback PNG at 96 DPI or higher for its displayed size.

### `OOXML_SLIDE_COUNT_MISMATCH`

Slide references and slide files disagree in count.

- **Severity:** refuse
- **When emitted:** OOXML validation compares presentation slide IDs with package slide parts.
- **Action:** Regenerate the presentation or repair the slide list and relationships.

### `OOXML_ZERO_EXTENT`

A shape has zero width or height.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a zero-sized shape extent.
- **Action:** Give the shape positive dimensions.

### `OPC_DANGLING_REL`

A PPTX relationship points to a missing part.

- **Severity:** refuse
- **When emitted:** OPC validation resolves a relationship target that does not exist.
- **Action:** Repair the relationship target or regenerate the affected slide.

### `OPC_DUPLICATE_LAYOUT_ID`

A slide master or layout id is used more than once.

- **Severity:** refuse
- **When emitted:** Output validation finds one id on two <p:sldMasterId> / <p:sldLayoutId> entries.
- **Action:** Give every master and layout entry a unique id or regenerate the package.

### `OPC_DUPLICATE_REL_ID`

A PPTX relationships file reuses an ID.

- **Severity:** refuse
- **When emitted:** OPC validation finds two relationships with the same identifier.
- **Action:** Assign unique relationship IDs or regenerate the package.

### `OPC_DUPLICATE_SLIDE_ID`

presentation.xml repeats a slide id.

- **Severity:** refuse
- **When emitted:** OPC validation finds two <p:sldId> entries with the same id.
- **Action:** Give every <p:sldId> a unique id or regenerate the package.

### `OPC_MALFORMED_XML`

A PPTX XML part is malformed.

- **Severity:** refuse
- **When emitted:** OPC validation cannot parse a package XML part.
- **Action:** Regenerate or repair the malformed XML part.

### `OPC_MISSING_CONTENT_TYPE`

A PPTX part has no content type.

- **Severity:** refuse
- **When emitted:** OPC validation finds a part without a matching content-type declaration.
- **Action:** Add the correct content-type declaration or regenerate the package.

### `OPC_MISSING_CONTENT_TYPE_OVERRIDE`

A required PPTX content-type override is absent.

- **Severity:** refuse
- **When emitted:** OPC validation finds a part that needs an explicit override.
- **Action:** Add the missing override to [Content_Types].xml or regenerate the package.

### `OPC_MISSING_ELEMENT`

A required OOXML element is absent.

- **Severity:** refuse
- **When emitted:** PPTX package validation cannot find a mandatory XML element.
- **Action:** Regenerate the affected part with the required element.

### `OPC_MISSING_PART`

A required PPTX package part is missing.

- **Severity:** refuse
- **When emitted:** OPC validation cannot find a referenced package part.
- **Action:** Regenerate the deck or restore the missing part and its relationship.

### `OPC_SLIDE_SIZE_INVALID`

The deck's slide size is outside the OOXML range.

- **Severity:** refuse
- **When emitted:** Output validation finds a p:sldSz zero, negative or outside 914400..51206400 EMU, which PowerPoint does not open.
- **Action:** Use a template with a valid slide size.

### `OPC_STRICT_NAMESPACE`

The deck still carries ISO 29500 Strict namespaces.

- **Severity:** refuse
- **When emitted:** Output validation finds a purl.oclc.org namespace or relationship type in a part, so the package mixes Strict and Transitional vocabularies and PowerPoint cannot be expected to open it.
- **Action:** Regenerate the deck with this engine version, which converts a Strict template to Transitional, or re-save the template as Transitional.

### `OPC_TEMPLATE_MAIN_CONTENT_TYPE`

The deck declares its presentation part as a template.

- **Severity:** refuse
- **When emitted:** Output validation finds /ppt/presentation.xml declared with a .potx / .potm template content type.
- **Action:** Declare the part as presentation.main+xml in [Content_Types].xml or regenerate the deck.

### `OUTPUT_DIR`

The output directory is missing or not writable.

- **Severity:** refuse
- **When emitted:** The engine cannot create or write to the requested output directory.
- **Action:** Pass a writable --output directory. Check directory permissions and available disk space.

### `OUTPUT_VALIDATION_ERROR`

The generated PPTX failed structural output validation.

- **Severity:** refuse
- **When emitted:** Post-generation validate-output finds the produced .pptx structurally invalid.
- **Action:** Report the failure with the offending deck for diagnosis. Re-run with a simpler deck to isolate the slide that triggers it.

### `OVERLAY_FAILED`

Rendering an annotated overlay failed.

- **Severity:** refuse
- **When emitted:** A preview/examine overlay (the annotated SVG/PNG) could not be produced.
- **Action:** Retry; the underlying report is still produced without the overlay. Check that the overlay inputs (layout geometry) resolved.

### `PATCH_ERROR`

A deck patch could not be applied to the presentation.

- **Severity:** refuse
- **When emitted:** apply_deck_patch / the dry-run patch path fails while applying an operation — usually a path that does not exist in the target deck, or an operation shape the patch format does not accept.
- **Action:** Re-read the target deck and confirm every patch path resolves against it (slide indices are 0-based). Apply the operations one at a time to find which one fails; the message carries the underlying error.

### `PATTERN_ERROR`

A pattern failed to expand.

- **Severity:** refuse
- **When emitted:** Pattern expansion returns an error from bad values or an internal failure.
- **Action:** Validate the pattern values with validate_pattern. Inspect the contract via show_pattern and correct the values.

### `READ_FAILED`

The input deck or a referenced file could not be read.

- **Severity:** refuse
- **When emitted:** Reading the deck JSON or a referenced file fails (I/O error or permissions).
- **Action:** Check the path and file permissions. Confirm the deck JSON is present and well-formed.

### `RENDER_FAILED`

Rendering the deck to PPTX or images failed.

- **Severity:** refuse
- **When emitted:** A render step (OOXML assembly or image conversion) returns an error.
- **Action:** Read the message for the failing render stage. For image output, confirm LibreOffice and ImageMagick are available. If the message says LibreOffice produced no PDF, the deck is not the problem: close any open LibreOffice window and retry the call.

### `REQUIRED`

A required field of the request payload is absent or empty.

- **Severity:** refuse
- **When emitted:** Payload validation (preview, patch, repair, dry-run) finds a required field missing — e.g. a presentation with no template, or with an empty slides array.
- **Action:** Supply the field named in the finding's path. For "template", call list_templates to pick a valid name; for "slides", supply at least one slide object.

### `RESUME_TOKEN_MISMATCH`

The resume token does not match the current deck or loop state.

- **Severity:** refuse
- **When emitted:** An auto-repair or make-deck continuation receives a stale or unrelated token.
- **Action:** Restart the loop with the current deck and its matching resume token.

### `RESUME_TOKEN_NOT_FOUND`

The resume_token is unknown or has expired.

- **Severity:** refuse
- **When emitted:** An auto-repair or make-deck continuation passes a resume_token the server has no live session for (never issued, expired, or evicted).
- **Action:** Start a fresh run without resume_token; resumable sessions are short-lived, so resume promptly.

### `ROTATED_ACCENT_UNREADABLE`

accent_strategy=rotate cycles through the template's safe accents only; some theme accents are excluded as unreadable under lt1 body text or reserved for negative meaning.

- **Severity:** review
- **When emitted:** A deck uses accent_strategy=rotate on a template where at least one theme accent cannot carry normal-size lt1 text (and no dark ink reads on it) or is the negative semantic accent. Reported once per deck at path /accent_strategy (semantic: meta.accent_strategy), listing the pattern slides that rotate and the safe set they cycle through.
- **Action:** Informational: rotation already spreads slides evenly over the safe set, so no fill is unreadable. If the safe set is too small to give real variety, use accent_strategy primary (or section-keyed for chaptered decks) instead of rotate. Supply an explicit accent/semantic_accent on a pattern when its colour carries meaning.

### `SEMANTIC_BRIDGE_TOTAL_MISMATCH`

A bridge total contradicts the running sum of the columns before it.

- **Severity:** review
- **When emitted:** semantic validation walks a bridge's columns and finds a "total" column after deltas whose value differs from the running sum by more than rounding (0.5% of the larger magnitude). The waterfall draws the authored total, so the walk visibly does not add up. Promoted to an error under strict validation.
- **Action:** Correct the total at path, or the deltas before it, so the walk adds up. Use a "subtotal" column with no value to have the engine compute the running total.

### `SEMANTIC_CLAIM_MISMATCH`

A figure cited in a title, takeaway or insight disagrees with the exhibit data beside it, or with a labelled figure elsewhere in the deck.

- **Severity:** review
- **When emitted:** semantic validation reads the figures with a unit (percent, points, multiples, money) from a slide's title, subtitle, takeaway, insight(s), bottom_line and recommendation, and finds one that (a) names a KPI tile, stat or table figure of the same slide, or a chart's own change (growth between two points, compound annual growth, multiple), and states a different number; or (b) names a labelled figure of another slide for the same period, or repeats another slide's claim with a different number. Rounding is tolerated (the less precise figure's last digit plus 2%). Years, bare counts and page numbers carry no unit and are never read; a figure that names nothing the deck shows is left alone. details.claim, details.evidence_path, details.evidence and details.evidence_value point at both sides; details.scope is slide or deck. Also read: executive_summary points and bullets as claims; bridge columns (values, running totals, total-to-total change) and option_matrix details as evidence; a highest, lowest, best or worst claim about categories of a chart with one labelled series, which must name the extreme categories of that series (best and worst only when the series name settles whether more is better; the basis is never guessed). details.unit is ranking for these. At most 8 per deck. Info only: never blocks, not promoted by strict validation.
- **Action:** Check the claim against details.evidence_path and correct whichever side is wrong: the number in the text, or the data. If the two figures measure different things (another basis or period), say so in the text or relabel the exhibit, then ignore the finding.

### `SEMANTIC_COMPARISON_MARKER_POLARITY`

A two-column comparison puts crosses on the highlighted right column.

- **Severity:** review
- **When emitted:** A comparison-2col slide combines tick-cross markers with a highlight resolved to the right column.
- **Action:** Apply details.patch to remove the markers and keep the column emphasis.

### `SEMANTIC_DUPLICATE_CALLOUT`

The takeaway competes with this slide's own conclusion band.

- **Severity:** review
- **When emitted:** An executive_summary takeaway sits beside bottom_line (or recommendation), or a decision takeaway beside recommendation. A slide has one conclusion band: a repeated takeaway is shown once, and on the exec-summary / numbered-option visuals a distinct takeaway is moved to the speaker notes instead of rendering as a second stacked band. Also emitted across slides: a slide whose takeaway or title repeats the takeaway (or bottom_line) of the slide right before it; the path is the repeating field. Also emitted when a content slide's list (items, points or bullets) shares two or more lines, or at least 60% of its words, with the list of the slide right before it (a plain list that restates the executive summary); details.patch removes the later slide.
- **Action:** Drop the takeaway: the bottom line or recommendation is the slide's conclusion. Or merge what the takeaway adds into the bottom line / recommendation.

### `SEMANTIC_EVIDENCE_VISUAL_MISSING`

A market-analysis deck has no data-bearing evidence visual.

- **Severity:** review
- **When emitted:** deck-rhythm analysis finds a market_analysis deck of at least five slides with no chart_insight, table, kpi_snapshot, bridge, or sourced stat. Promoted to an error under strict validation.
- **Action:** Add a chart_insight, table, kpi_snapshot, bridge, or sourced stat that supports a claim in the narrative. Use source on the slide so readers can assess the evidence.

### `SEMANTIC_EXHIBIT_AVAILABLE`

A table or list has the structure of a kind that draws it; fix.params.value is that slide.

- **Severity:** review
- **When emitted:** semantic validation finds a table or list with a clear structural signature: R/A/C/I cells by role (raci), likelihood and impact columns (risk_heatmap), a reports-to column (org), two named poles with positions (spectrum), or a question over sub-questions (issue_tree); a table of figures over periods (chart_insight, a line chart); a likelihood/impact table with long names or mitigation columns (names shortened, the other columns move to notes); pillars whose lines read role plus accountable, responsible, consulted or informed (raci); and a roadmap whose phases are one short sentence each (drawn as a light strip; fix.params.value adds `items` deliverables to earn the chevron-and-box design). Fires for the table and list signatures only when the replacement slide itself validates. Info only: never blocks, not promoted by strict validation.
- **Action:** To draw it, replace the slide at the path with fix.params.value (edit the labels and title first). To keep the table or list, ignore the finding.

### `SEMANTIC_LAYOUT_BREADTH_NARROW`

A deck sits on one or two template layouts while the template has several unused content layouts that fit its slides.

- **Severity:** review
- **When emitted:** template-aware compile on a template the caller brought (never one shipped in the binary) finds a deck of at least six body slides on at most two distinct layouts, with at least three unused content-bearing layouts (a title and a body, picture, chart or table placeholder) on the template's primary master. details.slides names up to three slides, the layout each would take (a layout its kind binds to, else a layout a drawn slide can sit on) and the field to add (`missing_path`); details.field is `layout`; details.slides[].current_layout is the layout the slide sits on now; when the template has layouts no kind reaches, fix.params.value is a ready meta.layout_map (also details.layout_map) to add at /meta/layout_map, kept to the deck's own layout family. Info only: never blocks, not promoted by strict validation.
- **Action:** Set the named slide's `layout` to the layout details.slides[].layout names, when the slide's content fits it. Or paste fix.params.value as meta.layout_map (drop the entries you will not use) so the kinds land on the template's own page designs. Ignore the finding when one layout is the deck's design on purpose.

### `SEMANTIC_LAYOUT_ROUTE`

Says whether a slide of a layout-bindable kind rendered on a template layout or on its pattern.

- **Severity:** review
- **When emitted:** the template's layout_hints bind a layout to the slide's kind (team, stat, quote, kpi_snapshot, image_case, big_statement, photo_grid, title, closing, chart_insight, table, comparison, executive_summary). raised only when the slide stays on its pattern (details.route "pattern"; details.reason says why): info, or a warning when one field short (details.drop_fields: the fields to drop). A slide a bound layout takes, with its fields folded into the slots it has, loses nothing and raises nothing. A process slide gets one only when its steps fall back to bullets (details.shape "bullets"); a slide that draws arrow steps, numbered rows, a flow diagram or a swimlane raises nothing, since the author cannot act on a note that it drew as expected. Templates that bind no kind emit it for process only.
- **Action:** To use the layout, bring the slide within it: its member / kpi / item count, a field it has a slot for, text within the slot's max_chars. To keep the pattern on a slide a layout would take, set the slide's pattern or layout override. A pattern-drawn slide that names a template layout with a title sits on it whatever the size of its content zone (the pattern fills the zone, unfilled body placeholders are not emitted; a zone under 55% x 30% of the slide is a warning that gives its measured size, and text that cannot reach the readable floor there is refused by measurement); a layout with a picture, chart or table placeholder is refused with a warning naming layouts that fit (details.fits). A layout the author named (`layout` or meta.layout_map) is never refused over its title: the title wraps or shrinks, and an info at `/slides/N/title` says it does not fit the layout's title frame.

### `SEMANTIC_PATTERN_NOT_AVAILABLE`

A slide's pattern / layout override names a composition its kind cannot compile to, so the override is ignored.

- **Severity:** review
- **When emitted:** semantic validation finds a "pattern" or "layout" on a slide whose value is not one of that kind's compositions. A `layout` that names a layout of the template is honoured for every kind whose layout has a title and a content zone (the unused body placeholders are dropped), so the finding stays only where the layout cannot host the slide: its message then says why and names the template layouts that can (fix.params.allowed). Otherwise the compiler keeps its own choice and the override does nothing; before this code it did nothing SILENTLY, so an agent varying a monotonous run (analyze_deck_rhythm's "break this run") could not tell its attempt had been dropped. Promoted to an error under strict validation.
- **Action:** Use one of the values in fix.params.allowed, which is the list for this kind. Call list_slide_kinds and read the kind's compositions[] to see every pattern / layout it accepts and why each exists. Or remove the override and let the compiler choose — that is what is happening either way.

### `SEMANTIC_RECOMMENDATION_OUTSCORED`

An option matrix's recommended option scores below another option, so the slide argues against its own recommendation.

- **Severity:** review
- **When emitted:** semantic validation finds an option_matrix whose recommended option's total score (Harvey 0–4 or RAG red/amber/green, summed across criteria) is below another option's. Text-scale matrices and rows with an unreadable score are not compared. The slide still renders. Promoted to an error under strict validation.
- **Action:** Check the scores: a recommendation normally leads the matrix it closes. If it wins on one decisive criterion, set decisive_criterion so the highlighted column says why. Otherwise recommend the option that scores highest.

### `SEMANTIC_REFERENCE_LINE_AVAILABLE`

A chart_insight names a benchmark, target or budget figure in its text that its chart does not draw; fix.params.value is the reference line to add.

- **Severity:** review
- **When emitted:** semantic validation finds a chart_insight whose insights, insight or takeaway name a figure within 28 characters of "benchmark", "target", "budget", "goal", "threshold", "industry average", "peer average", "best-in-class" or "plan:" / "plan of", the figure lies between a third of the chart's lowest value and three times its highest and is not one of its values, the chart is an upright bar or line chart, and chart.data.annotations holds no reference_line. At most two per deck. Info only: never blocks, never lowers the score or the gate, not promoted by strict validation.
- **Action:** To draw the line, set the chart's `data.annotations` (fix.params.path) to fix.params.value, a `reference_line` {value, label}; edit the label first if it reads badly. To keep the figure as text, ignore the finding.

### `SEMANTIC_REFERENCE_UNRESOLVED`

A slide field names an option, criterion, or section that does not exist on the slide, so its highlight or marker is not drawn.

- **Severity:** review
- **When emitted:** semantic validation finds an option_matrix recommended / decisive_criterion (or their aliases) that matches no option name or criterion label and is not an in-range 0-based index, or an agenda current section that is neither an in-range 1-based number nor a section title. The slide still renders, without the highlight. Promoted to an error under strict validation.
- **Action:** Use the exact option name / criterion label / section title (case-insensitive), or an in-range index. Or remove the reference if nothing should be highlighted.

### `SEMANTIC_REQUIRED`

A required field is missing from the semantic deck spec.

- **Severity:** refuse
- **When emitted:** semantic validation finds a required field absent — e.g. meta.title, a slide's kind-specific required payload, or a chart_insight series.
- **Action:** Add the field named in missing_path to the semantic spec (path is the object it belongs in). Consult the semantic schema (json2pptx semantic schema) for the required fields of each slide kind.

### `SEMANTIC_REQUIRED_LAYOUT_DUPLICATE`

meta.required_layouts lists the same canonical layout more than once.

- **Severity:** refuse
- **When emitted:** semantic validation normalizes canonical layout IDs and finds a duplicate.
- **Action:** Remove the duplicate value; one constraint covers the whole deck.

### `SEMANTIC_REQUIRED_LAYOUT_MISSING`

A required layout lacks a compatible slide or is unavailable in the selected template.

- **Severity:** refuse
- **When emitted:** layout-coverage planning cannot assign a required canonical layout safely, or template analysis cannot resolve that canonical layout.
- **Action:** Add a semantic slide compatible with the missing layout, then re-run semantic explain. If the template lacks the layout, choose a compatible template or remove that requirement. Keep the story outline intact; do not replace it with one generated slide per layout.

### `SEMANTIC_REQUIRED_LAYOUT_UNKNOWN`

meta.required_layouts contains an unknown canonical layout ID.

- **Severity:** refuse
- **When emitted:** semantic validation finds a required_layouts value outside the canonical layout vocabulary.
- **Action:** Use one of the canonical layout IDs listed in the finding.

### `SEMANTIC_RHYTHM_CONTINUATION_SPLIT`

Another slide sits between the parts of a continued exhibit.

- **Severity:** review
- **When emitted:** two slides whose titles mark them as parts of one exhibit ("Savings by lever (1/2)" and "(2/2)", or a trailing "(cont.)") are separated by up to three other slides, typically a section divider inserted to break a run. The parts are one unit of the argument, and a divider between them labels the second part with the wrong section. Promoted to an error under strict validation.
- **Action:** Move the slide in between before the first part or after the last part. Continuation parts never count as a monotony run, so no divider is needed between them.

### `SEMANTIC_RHYTHM_DENSITY`

Three or more consecutive slides are content-dense.

- **Severity:** review
- **When emitted:** deck-rhythm analysis finds a run of 3+ adjacent heavy-density slides, which fatigues the audience. The message and evidence.run name the slides of the run; evidence.insert_before is the slide to break it in front of (the run's third). A run whose slides are all evidence (tables, charts, regions), the last possibly the recommendation they support, is one argument: the message says to keep the order and lighten the heaviest exhibit and carries no evidence.insert_before. A table of at most 20 cells (header included), a regions slide of at most 70 words, and an option_matrix of at most 12 cells and 80 words count as medium, not heavy; the message names the heaviest exhibit with its word count. Promoted to an error under strict validation.
- **Action:** Insert a lighter slide (a section divider, a single statistic, or a pull quote) before the slide evidence.insert_before names, or move a lighter slide there. Split a dense slide's content across two slides so each carries less.

### `SEMANTIC_RHYTHM_MONOTONY`

Three or more consecutive slides share the same visual family.

- **Severity:** review
- **When emitted:** deck-rhythm analysis finds a run of 3+ adjacent slides that compile to the same visual family (e.g. three KPI slides back-to-back), which reads as monotonous. A table, a card grid (team) and numbered action rows (next_steps) are families of their own, not text. The parts of a continued exhibit (titles ending (1/2), (2/2) or (cont.)) count once, so a table split across two slides is not a run of two. Promoted to an error under strict validation.
- **Action:** Vary the slide kinds across the run, or move a section divider into the middle of it. Reorder slides so similar treatments are not adjacent.

### `SEMANTIC_RHYTHM_SECTIONING`

A long deck has no section dividers to break it into chapters.

- **Severity:** review
- **When emitted:** deck-rhythm analysis finds a deck of more than 12 body slides (cover, agenda, closing and other structural slides not counted) with no section/transition slide (a raw_json2pptx slide with slide_type section, or on a layout named for a section, counts). Not emitted when meta.chrome sets tracker: false. Promoted to an error under strict validation.
- **Action:** Add one or more `section` slides to group the deck into chapters. Or set meta.chrome.tracker: false when the deck is meant to run without chapters.

### `SEMANTIC_RHYTHM_SYNTHESIS`

An executive deck carries no synthesis or decision slide.

- **Severity:** review
- **When emitted:** deck-rhythm analysis finds an executive-archetype deck (e.g. board_update, qbr, strategy_proposal) with no executive_summary or decision slide to land the message. Promoted to an error under strict validation.
- **Action:** Add an `executive_summary` slide near the front or a `decision` slide near the end.

### `SEMANTIC_RHYTHM_THIN_SLIDES`

Adjacent thin slides make one idea and could be one slide.

- **Severity:** review
- **When emitted:** deck-rhythm analysis finds two or more adjacent text-led content slides that each carry under 40 words of body (title, source and notes excluded) and make one idea: the same kind, or a shared topic word in their titles. Covers, dividers, the ask, one-statement slides, charts, tables and slides that already compose several views never count. The message and evidence.run name the slides. A warning, never blocking, and the engine never merges slides. Promoted to an error under strict validation.
- **Action:** Merge the named slides into one `regions` slide: the exhibit wide, a 'what it means' text region narrow. Or keep them apart only if each makes its own claim; then give each a fuller body.

### `SEMANTIC_SPLIT_AVAILABLE`

A slide's content proves one message with two views; the compiler draws a table or KPI slide with a takeaway over 280 characters as a regions slide (details.applied), and offers the other cases as fix.params.value.

- **Severity:** review
- **When emitted:** semantic validation finds (a) a chart, bridge, kpi_snapshot or stat slide followed by a plain_list or executive_summary slide that quotes two or more of its figures; (b) a kpi_snapshot of one to three KPIs under a takeaway of 90 characters or more; (c) a plain_list that quotes two or more figures; (d) a table of three rows or fewer under a takeaway of 90 characters or more. Cases (b) and (d) with a takeaway over 280 characters, a table of at most 4 columns and cells of at most 40 characters are applied by the compiler itself (details.applied true, details.opt_out: takeaway_placement band keeps the slide as written); the rest are offered. Offers fire only when the replacement slide itself validates, and at most three times per deck. Info only: never blocks, never lowers the score or the gate, not promoted by strict validation.
- **Action:** To draw the split, replace the slide at fix.params.path with fix.params.value (edit the stat label and the lines first); when fix.params.remove is set, delete that following slide, whose content the replacement carries. To keep the slides as they are, ignore the finding: a second conclusion belongs on its own slide.

### `SEMANTIC_TAKEAWAY_PLACEMENT`

A slide's takeaway_placement or takeaway_anchor cannot be used as written.

- **Severity:** refuse
- **When emitted:** semantic validation finds a takeaway_placement that is not band, beside or annotation; annotation on a slide with no chart that takes one (only a chart_insight with a bar or line chart does); or a takeaway_anchor naming a category or series the chart does not have. fix.params.did_you_mean / allowed list what the slide accepts.
- **Action:** Set takeaway_placement to one of fix.params.allowed: beside (a callout next to the exhibit) or band (the line under it) on a slide without a chart. For takeaway_anchor, name one of the chart's categories (and, as {category, series}, one of its series), or drop it to point at the last category.

### `SEMANTIC_TAKEAWAY_REPETITIVE`

The deck's takeaways read as one repeated device.

- **Severity:** review
- **When emitted:** once per deck, when more than half of its content slides carry a takeaway drawn as the bottom band (details.band_slides of details.content_slides), or when a takeaway repeats its slide's title nearly verbatim (details.restating lists those slides). The verdict of a comparison, option_matrix, pillars, matrix_2x2, risk_heatmap or framework slide is one per exhibit and is not counted. Info only. No kind requires a takeaway: the action title carries the point.
- **Action:** Apply details.patch (remove ops for /slides/N/takeaway) or fix.params.paths: it drops each takeaway that repeats its title, then enough band takeaways to leave at most half the content slides with one. Keep one only where the exhibit needs a "so what" the title does not state. Vary what is left: takeaway_placement beside puts the conclusion next to the exhibit, annotation draws it on a chart.

### `SEMANTIC_TITLE_COUNT`

A count word in the title differs from the number of items in the list it names.

- **Severity:** review
- **When emitted:** semantic validation finds a count word or numeral in a slide title ("Three decisions", "5 risks") followed by the name of one of the slide's own lists whose length differs. Skips "top three", "three of", ordinals like "Phase 2" and names matching no list. Info only: never blocks, not promoted by strict validation.
- **Action:** Change the count in the title to the number of items shown, or add or remove items so the slide matches the title. If the title counts a subset on purpose ("the three that matter"), ignore the finding.

### `SEMANTIC_UNKNOWN_ARCHETYPE`

meta.archetype is not one of the registered deck archetypes.

- **Severity:** refuse
- **When emitted:** semantic validation finds meta.archetype set to a value outside the registered archetype vocabulary.
- **Action:** Set meta.archetype to a registered archetype, or remove it. List the registered archetypes via json2pptx semantic schema.

### `SEMANTIC_UNKNOWN_FIELD`

A field in the semantic deck spec is not recognized (top-level, meta, slide payload, list entry, or chart object).

- **Severity:** refuse
- **When emitted:** semantic parsing finds a top-level key other than meta or slides (most often a stale spec using deck instead of meta), or validation finds a slide payload key, list-entry key (e.g. slides[i].kpis[j].valeu), or chart key that the kind's compiler never reads. This is a blocking error at every strictness level because the content would otherwise be dropped silently. The path names the dropped key; fix.params.did_you_mean names the likely intended key.
- **Action:** Rename the unknown field to the suggested key (fix.params.did_you_mean, e.g. deck -> meta, takeawy -> takeaway), or remove it. A semantic deck spec has exactly two top-level fields: meta and slides; each slide kind accepts exactly the fields in list_slide_kinds item_schema (see json2pptx semantic schema).

### `SEMANTIC_UNKNOWN_KIND`

A slide declares a kind that is not in the semantic vocabulary.

- **Severity:** refuse
- **When emitted:** semantic validation finds a slide whose kind is missing or not one of the registered slide kinds.
- **Action:** Set the slide's kind at path to remediation.primary.params.did_you_mean when it is given; hosted_type says the name was a chart or diagram type and that kind hosts it. Otherwise choose from evidence.available. List the registered kinds via json2pptx semantic schema.

### `SEMANTIC_VISUAL_FAMILY_NARROW`

A longer deck uses too few non-structural visual families.

- **Severity:** review
- **When emitted:** deck-rhythm analysis finds a deck of at least seven slides with fewer than three distinct non-structural visual families. Structural and raw passthrough slides do not count. Promoted to an error under strict validation.
- **Action:** Use compatible semantic kinds from another family, such as chart_insight, timeline, process, comparison, or kpi_snapshot. Choose the family because it expresses the slide's evidence or relationship, rather than adding decoration.

### `SEMANTIC_WEAK_CONTENT`

A field still contains placeholder or filler text.

- **Severity:** review
- **When emitted:** semantic validation finds placeholder markers (TBD, lorem ipsum, TODO, FIXME, placeholder) in a text field: a warning, promoted to an error under strict validation. Placeholder copy the product itself emitted — a plan draft's __FILL__, a recommend_visual recipe's "Replace with the action title …", alt text or sample source, a suggested patch's "<…>" hint — is a blocking error in any text field, meta included; evidence.placeholder names the marker and render_deck_spec leads deterministic_blocking_reasons with "exemplar_content".
- **Action:** Replace the placeholder text at path (every entry of paths, when given) with real content.

### `SETTINGS_ERROR`

A template-settings operation failed.

- **Severity:** refuse
- **When emitted:** Reading or writing template settings returns an error.
- **Action:** Check the settings store path and permissions. Retry the operation.

### `SETTINGS_WRITE_DISABLED`

Writing template settings is disabled.

- **Severity:** refuse
- **When emitted:** A write to template settings is attempted while settings writes are disabled by configuration.
- **Action:** Enable settings writes in the server configuration. Run in an environment that permits settings writes.

### `SLIDE_COUNT_MISMATCH`

Slide references and slide files disagree in count.

- **Severity:** refuse
- **When emitted:** OOXML validation compares presentation slide IDs with package slide parts.
- **Action:** Regenerate the presentation or repair the slide list and relationships.

### `SLIDE_SIZE_INVALID`

The deck's slide size is outside the OOXML range.

- **Severity:** refuse
- **When emitted:** Output validation finds a p:sldSz zero, negative or outside 914400..51206400 EMU, which PowerPoint does not open.
- **Action:** Use a template with a valid slide size.

### `STALE_REVISION`

The deck changed since this call loaded it, so the request was not applied.

- **Severity:** refuse
- **When emitted:** A deck_id patch loses a race with another call on the same handle, repair_slide gets an expected_revision that is no longer current, a stored deck expires mid-call, or generate_presentation replays an idempotency_key cached for an earlier revision.
- **Action:** Reload the deck by deck_id (no patch) to get its current revision, re-apply the edit, and retry; for generate_presentation use a fresh idempotency_key.

### `STRICT_FIT`

Strict-fit mode refused the deck because content overflows.

- **Severity:** refuse
- **When emitted:** generate runs with strict_fit enabled and a fit finding carries a refuse-level action.
- **Action:** Fix the underlying fit finding (split or shorten the offending content). Or lower strict-fit to warn to allow the engine's shrink/truncate fallback.

### `STRICT_NAMESPACE`

The deck still carries ISO 29500 Strict namespaces.

- **Severity:** refuse
- **When emitted:** Output validation finds a purl.oclc.org namespace or relationship type in a part, so the package mixes Strict and Transitional vocabularies and PowerPoint cannot be expected to open it.
- **Action:** Regenerate the deck with this engine version, which converts a Strict template to Transitional, or re-save the template as Transitional.

### `STRUCTURE_AND_SLIDES`

The deck sets both "structure" and "slides", which are mutually exclusive.

- **Severity:** refuse
- **When emitted:** A presentation carries the top-level "structure" envelope AND a top-level "slides" array. structure expands INTO a slide sequence, so supplying both is ambiguous.
- **Action:** Keep "structure" and remove "slides" to let the envelope generate the sequence (cover, sections, dividers, closing). Or keep "slides" and remove "structure" to author the flat sequence yourself.

### `STYLE_NOT_FOUND`

A referenced named style is not defined.

- **Severity:** refuse
- **When emitted:** A table/cell style_id or named style cannot be resolved against the template.
- **Action:** List the template's styles via list_templates and pick one. Or drop the style reference to fall back to the template default.

### `SVG_INVALID_ROOT`

Inline SVG data has an invalid root element.

- **Severity:** refuse
- **When emitted:** svg_data does not begin with a valid <svg> root element.
- **Action:** Ensure the markup is a well-formed SVG document with an <svg> root.

### `SVG_PARSE_ERROR`

Inline SVG data could not be parsed.

- **Severity:** refuse
- **When emitted:** SVG XML parsing fails on the supplied svg_data.
- **Action:** Fix the SVG markup; validate it with an SVG tool.

### `SVG_UNSAFE_XML`

Inline SVG contains unsafe XML (DTD, entities, or external references).

- **Severity:** refuse
- **When emitted:** The SVG safety scan finds disallowed XML constructs that could trigger entity expansion or external fetches.
- **Action:** Remove DOCTYPE/entity declarations and external references from the SVG. Sanitize the SVG with a trusted tool before embedding.

### `TEMPLATES_DIR`

The templates directory is missing or unreadable.

- **Severity:** refuse
- **When emitted:** The configured templates directory does not exist or cannot be listed.
- **Action:** Pass a valid --templates-dir (MCP: templates_dir). Confirm the directory exists and contains .pptx files.

### `TEMPLATES_DIR_MISSING`

A templates directory named by the operator's configuration does not exist.

- **Severity:** review
- **When emitted:** `json2pptx config show` finds a templates directory set by a flag, an environment variable or the config file that is not on disk; templates in it are not offered. A directory chosen by the OS layout is not reported.
- **Action:** Create the directory, or correct the --templates-dir flag, the environment variable or the config-file entry that names it. Run `json2pptx config show` again to confirm the warning is gone.

### `TEMPLATE_ASPECT_RATIO_INVALID`

The metadata aspect_ratio is not in WIDTH:HEIGHT form.

- **Severity:** review
- **When emitted:** validate-template finds an aspect_ratio that does not match a numeric WIDTH:HEIGHT pattern (e.g. "16:9"). The default 16:9 is used instead.
- **Action:** Set aspect_ratio to a numeric ratio like "16:9" or "4:3" in the template metadata.

### `TEMPLATE_CANVAS_RESCALED`

The template's layouts were drawn for a canvas far smaller than its slide size and were scaled to the slide.

- **Severity:** review
- **When emitted:** Template analysis finds masters and layouts whose shapes fill a standard design canvas (for example 10 x 7.5 in) that is at most 60% of the slide's width and 80% of its height (p:sldSz, for example 20 x 11.25 in). Read as authored, every frame the engine builds content in would sit in the slide's top-left corner; the engine scales the layouts' geometry, indents and text sizes to the slide instead, in memory and in the written deck (the template file is not changed).
- **Action:** No action is needed to render: content fills the slide. Check the first render for pictures in layouts, which are scaled with the layout and may be stretched. To remove the finding, re-save the template in its design tool at the slide size it declares, or set the slide size to the layouts' canvas.

### `TEMPLATE_CHECK_WARNING`

A template-check WARN: the template works, but a convention or quality check did not pass.

- **Severity:** review
- **When emitted:** validate-template folds each template-check WARN into its findings (message prefixed template-check WARN:); a FAIL stays TEMPLATE_ERROR.
- **Action:** Read the check named in details.check and fix the template if the behaviour it describes matters. Silence an accepted warning with validate-template --allow; --strict fails on any warning left.

### `TEMPLATE_ERROR`

The template could not be parsed or is structurally invalid.

- **Severity:** refuse
- **When emitted:** Template parsing fails — corrupt archive, missing theme, or unreadable slide layouts.
- **Action:** Run validate-template to see the structural problem. Re-export the template, or fall back to a bundled template.

### `TEMPLATE_GRID_INVALID`

A template metadata grid value is out of range and is ignored.

- **Severity:** review
- **When emitted:** validate-template finds a grid key outside its accepted range: margin_pct 0-25, columns 0-24, gutter_pt 0-72, title_gap_pt 0-144. The engine ignores that key and applies its default (placeholder-derived margin, 12 columns, 8pt gutter, 18pt title gap).
- **Action:** Set the key inside its range in the template metadata's grid block, or remove it to take the engine default.

### `TEMPLATE_LAYOUTMAP_STALE`

A layout-map sidecar exists for the template but is ignored, so its never-list and stored layout map are not in force.

- **Severity:** review
- **When emitted:** Template analysis finds a <template>.layoutmap.json (beside the template, or in JSON2PPTX_LAYOUTMAP_DIR or the config layoutmaps/ directory) that was verified against different layouts than the file now has (its template_sha256 and layout_fingerprint both differ), or that cannot be read. Every layout the reviewer excluded is selectable again.
- **Action:** If the template legitimately changed, re-run json2pptx onboard-template <template.pptx> --layout-map <file> to verify the entries against the new file and store them again. If only the file was re-saved, restore the original or re-run the same command; a re-save that keeps the layouts unchanged does not trigger this finding.

### `TEMPLATE_LAYOUT_HINT_INVALID`

A layout hint in the metadata is malformed or contradicts the template's layouts.

- **Severity:** review
- **When emitted:** validate-template finds a layout_hints entry with an empty key, a negative max_bullets or max_chars, or one that contradicts the template: a key that matches no layout, a colliding alias, a slot idx the layout lacks, or an unknown variant_of or selection. The contradicting entries fail validation.
- **Action:** Give every layout_hints entry a non-empty layout key. Set max_bullets and max_chars to non-negative integers (0 means "no hint"). Key each hint by a layout's slideLayoutN id or display name, keep aliases unique and distinct from canonical layout ids, and point slots and variant_of at things the template has.

### `TEMPLATE_MAIN_CONTENT_TYPE`

The deck declares its presentation part as a template.

- **Severity:** refuse
- **When emitted:** Output validation finds /ppt/presentation.xml declared with a .potx / .potm template content type.
- **Action:** Declare the part as presentation.main+xml in [Content_Types].xml or regenerate the deck.

### `TEMPLATE_METADATA_PARSE`

The template's embedded metadata file could not be read or parsed.

- **Severity:** review
- **When emitted:** validate-template reads ppt/go-slide-creator-metadata.json and finds it missing, unreadable, or not valid JSON. The template still works using inferred defaults.
- **Action:** Regenerate the template's metadata with mktemplate, or fix the malformed JSON in ppt/go-slide-creator-metadata.json. If the template was hand-authored without metadata, ignore this warning — layout capabilities are inferred from the slide layouts.

### `TEMPLATE_METADATA_VERSION`

The template metadata declares a version outside the supported range.

- **Severity:** review
- **When emitted:** validate-template parses the metadata version and finds it below the minimum or above the maximum supported by this build.
- **Action:** Re-export the template with a compatible tool version, or edit the "version" field in the metadata to a supported value. Upgrade json2pptx if the template was produced by a newer release.

### `TEMPLATE_NOT_FOUND`

The named template could not be found in the templates directory.

- **Severity:** refuse
- **When emitted:** Template resolution cannot find a .pptx matching the requested template name.
- **Action:** Call list_templates and pick a listed name. Confirm --templates-dir points at the directory holding the .pptx files.

### `TEMPLATE_SECTION_NUMBER_NAMING`

A section-header layout has a decorative number placeholder that is not named "Section Number".

- **Severity:** review
- **When emitted:** validate-template finds, on a section-header layout, a small high-position body placeholder with a large font (the signature of a decorative number frame) that is not named "Section Number". The engine's normalizer skips shapes named "Section Number"; a misnamed one is treated as body text and corrupted.
- **Action:** Rename the placeholder to "Section Number" in the template's slide layout so the engine preserves it. If the placeholder is genuinely body text, ignore this warning.

### `UNKNOWN_PARAMETER`

A tool call supplied an argument the tool does not accept.

- **Severity:** refuse
- **When emitted:** Every MCP tool call is checked against the tool's input schema before the handler runs; an argument name the schema does not declare is rejected instead of being silently ignored (e.g. plan_deck slide_count, whose real name is slide_budget).
- **Action:** Rename the argument at evidence.path to fix.params.did_you_mean (also named in the message), or remove it. The message lists every accepted argument; tools/list carries the full input schema.

### `UNKNOWN_PATTERN`

A pattern name is not registered.

- **Severity:** refuse
- **When emitted:** Pattern expansion receives a name not present in the pattern registry.
- **Action:** Call list_patterns and pick a registered name. Use recommend_pattern to find a pattern that fits the content.

### `UNKNOWN_TABLE_STYLE_ID`

A table references a style_id the template does not define.

- **Severity:** refuse
- **When emitted:** Table generation cannot find the requested style_id in the template's table_styles registry.
- **Action:** Pick a style_id from list_templates → table_styles. Or omit style_id to use the template default.

### `UNKNOWN_THEME_COLOR`

A semantic color name is not part of the template theme.

- **Severity:** refuse
- **When emitted:** Color resolution receives a scheme name outside the accent1..accent6 / lt1 / dk1 / lt2 / dk2 set.
- **Action:** Use a valid scheme name; run resolve-theme to inspect the template's palette. Avoid raw hex unless the template's brand allowlist permits it.

### `UNSUPPORTED`

The requested operation or option is not supported.

- **Severity:** refuse
- **When emitted:** A tool receives an operation or feature it does not implement (e.g. an unknown deck-patch op kind).
- **Action:** Use one of the supported values listed in fix.params.allowed. Check get_capabilities for the supported operation set.

### `UNSUPPORTED_MODE`

The requested score_deck mode is not implemented.

- **Severity:** refuse
- **When emitted:** score_deck receives mode 'with_heuristics' (reserved) or an unrecognized mode.
- **Action:** Omit mode to use 'deterministic'; for vision-based visual QA render thumbnails and call inspect_slide_images.

### `UNUSABLE_GEOMETRY`

A template body placeholder has no usable bounds.

- **Severity:** refuse
- **When emitted:** Template profiling resolves zero or negative body-placeholder dimensions.
- **Action:** Give the body placeholder positive dimensions in the template.

### `URL_FETCH_FAILED`

A remote asset URL could not be fetched.

- **Severity:** refuse
- **When emitted:** An http(s) asset fetch fails — network error, non-200 status, or timeout.
- **Action:** Check the URL and network reachability. Download the asset and reference it by local path instead.

### `URL_RESOLVER_INIT`

The URL asset resolver failed to initialize.

- **Severity:** refuse
- **When emitted:** The remote-asset resolver cannot start (e.g. cache directory or configuration problem).
- **Action:** Check the resolver's cache directory and permissions. Retry; reference assets locally if remote fetch is unavailable.

### `VALIDATION_FAILED`

Input validation failed with at least one error-severity finding.

- **Severity:** refuse
- **When emitted:** validate_input (or the validate gate before generation) reports an error-severity problem.
- **Action:** Read each finding in the envelope and fix it. Re-run validate until ok is true, then generate.

### `VISION_INSPECTION_FAILED`

A slide's vision inspection failed, so it produced no findings.

- **Severity:** refuse
- **When emitted:** A Claude vision call during inspect_slide_images (or the visual_qa loop) returned an API error, a transport/decode failure, or malformed output for that slide. The slide was NOT inspected — zero findings here means the inspection failed, not that the slide is clean.
- **Action:** Treat the inspection as inconclusive for the affected slide(s) named in inspection_status / failed_slide_count — do not ship on the basis of zero findings. Retry the inspection; if it recurs, fall back to the heuristic inspector (unset ANTHROPIC_API_KEY) to degrade gracefully.

### `VISION_TIMEOUT`

A vision inspection API call exceeded its deadline.

- **Severity:** refuse
- **When emitted:** A Claude vision request during inspect_slide_images (or the visual_qa loop) ran past its per-request or total inspection deadline.
- **Action:** Retry the inspection — a single stalled API call is usually transient. If it recurs, reduce parallelism or fall back to the heuristic inspector (unset ANTHROPIC_API_KEY) to degrade gracefully.

### `WEAK_CONTENT`

A slide still carries exemplar copy instead of the deck's content.

- **Severity:** refuse
- **When emitted:** A slide's text matches known placeholder copy — lorem ipsum, "Click to add title", "Presentation Title", a masked number like "XX%" or "$X.XM", a whole value of "TBD" / "N/A" outside a table or matrix cell (where n/a, na, none, a dash and x are answers), or a pattern's own exemplar label ("Card 1", "Description 2"). Structural strings (placeholder IDs, geometry names) are exempt. A template sample deck or round trip sets allow_placeholder_text (DeckSpec meta.allow_placeholder_text) to make it a review finding; never for a shipped deck. It is the raw-deck twin of the semantic compiler's SEMANTIC_WEAK_CONTENT, which only ever saw DeckSpec input.
- **Action:** Replace the named strings with the deck's real message — the finding lists up to three samples per slide. A make_deck skeleton is exemplar by design: fill it in with repair_slide before shipping (it reports content_status: exemplar_skeleton for the same reason).

### `ZERO_EXTENT`

A shape has zero width or height.

- **Severity:** refuse
- **When emitted:** OOXML validation finds a zero-sized shape extent.
- **Action:** Give the shape positive dimensions.

### `accent_dominance`

One accent color is used on nearly every accented slide, so accent carries no signal.

- **Severity:** review
- **When emitted:** score_deck finds a single accent dominating the share of accented slides. The message names the accent and its share.
- **Action:** On a chaptered deck set the deck-level "accent_strategy" to "section-keyed"; inside grid slides vary cells with overrides.cell_accent_mode. Use "rotate" only when the template's safe-accent set is large: it cycles through the accents light text reads on, and validation reports the excluded ones once (ROTATED_ACCENT_UNREADABLE). Or set per-slide accents deliberately, reserving one accent for emphasis.

### `chart.all_zero_series`

A chart series contains only zero values and would render as a flat line.

- **Severity:** review
- **When emitted:** svggen dry-render finds a series whose values are all zero.
- **Action:** Verify the data — all-zero series often signals a column mismatch. Or drop the series from the chart.

### `chart.auto_log_scale_applied`

Legacy svggen finding for an automatically applied log scale (no longer emitted).

- **Severity:** info
- **When emitted:** Only in reports generated before the bar-chart linear-default change.
- **Action:** Regenerate the chart: current svggen keeps bar lengths linear unless style.scale is explicitly log.

### `chart.currency_prefix_defaulted`

Currency formatting omitted the currency symbol or code.

- **Severity:** review
- **When emitted:** svggen receives style.value_format.style=currency without prefix and renders the generic ¤ marker instead of guessing a currency.
- **Action:** Set style.value_format.prefix to the intended symbol or code, such as $, €, £, or USD.

### `chart.flat_range`

A narrow line trend occupies less than 15% of the plotted axis.

- **Severity:** review
- **When emitted:** A line chart has a nonconstant compressed range and a tighter axis bound preserves every value.
- **Action:** Consider setting fix.params.field (data.y_min or data.y_max) to fix.params.value; retain a zero baseline when the absolute comparison matters.

### `chart.invalid_numeric`

Chart data contains a value that cannot be parsed as a number.

- **Severity:** review
- **When emitted:** svggen dry-render finds a non-numeric value in a numeric column.
- **Action:** Replace the value with a numeric one in chart_value.data. For missing values, decide between 0, null gap, or omitting the entry.

### `chart.negative_on_log`

A log-scale chart received a negative or zero value, which has no logarithm.

- **Severity:** review
- **When emitted:** svggen dry-render finds a non-positive value plotted on a logarithmic axis.
- **Action:** Remove non-positive values from the data. Or switch to a linear axis via the chart style.

### `chart.negative_pie_slice`

A pie/donut chart received negative slice values, which were excluded.

- **Severity:** review
- **When emitted:** Chart rendering drops slices below zero because a part-to-whole chart cannot show a negative share.
- **Action:** Remove or correct the negative values, or use a bar or waterfall chart for signed data.

### `chart.overflow_suppressed`

Chart elements that would overflow the cell were suppressed.

- **Severity:** review
- **When emitted:** svggen layout pass drops or clips elements that would extend beyond the cell.
- **Action:** Widen the chart cell. Or reduce data/series count so the chart fits.

### `chart.percent_scale_ambiguous`

Percent formatting had to guess whether the values are fractions or percentage points.

- **Severity:** review
- **When emitted:** svggen receives style.value_format.style=percent without an explicit input_scale (or input_scale=auto). Warning when a formatted value exceeds 1 (preserved as percentage points: 41.2 → 41.2%); info when every value is within [-1,1] (read as fractions: 0.25 → 25%). fix.params names the field, the assumed scale and the options.
- **Action:** Set style.value_format.input_scale to "percentage_points" when the numbers are already percents (0.25 → 0.25%, 41.2 → 41.2%). Or set it to "fraction" when 1 means 100% (0.412 → 41.2%, 1.2 → 120%).

### `chart.scatter_label_skipped`

Scatter-plot point labels were skipped because they would overlap.

- **Severity:** info
- **When emitted:** svggen layout pass omits scatter point labels to avoid overlap.
- **Action:** Accept the omission, or remove duplicates so fewer labels collide.

### `chart.wide_range_linear`

A bar chart has a wide value range; the linear axis preserves bar-length encoding and value labels are enabled.

- **Severity:** review
- **When emitted:** Positive values in a non-stacked bar chart span at least 1000x and style.scale is not log.
- **Action:** Keep the linear axis and visible value labels if exact magnitudes matter. Split the data into separate charts when the small bars need to be compared visually. Set style.scale to log only if a logarithmic comparison is intentional; the axis will be labelled.

### `chart.zero_sum_pie`

A pie/donut chart's slices sum to zero, producing a blank chart.

- **Severity:** refuse
- **When emitted:** svggen dry-render finds the sum of all pie slice values equals zero.
- **Action:** Ensure at least one slice has a non-zero value. Or switch chart type if all-zero is intended.

### `chart_data_not_editable`

The listed slides contain chart pictures without PowerPoint Edit Data.

- **Severity:** info
- **When emitted:** submit_visual_review finds a chart picture in the reviewed artifact. Slide indices start at zero.
- **Action:** If editability is required, set meta.chart_output to native. Move unsupported annotations into visible slide text and preserve the original data. Render again, check chart_exhibits for edit_data and review the new file. Disclose any charts that remain pictures.

### `density_monotony`

Every slide carries a similar content density, so the deck has no visual pacing.

- **Severity:** review
- **When emitted:** score_deck's density coefficient of variation across slides is low — content-heavy and content-light slides are not mixed.
- **Action:** Alternate dense slides with light ones: follow a table or dense grid with a stat-hero, pull-quote, or section divider. Call analyze_deck_rhythm for the per-slide density figures behind this score.

### `diagram.text_below_readable_min`

Diagram text is below the readable size floor.

- **Severity:** review
- **When emitted:** Native diagram preflight predicts text too small to read at presentation size.
- **Action:** Shorten labels, reduce diagram density, or increase its bounds.

### `duplicate_title`

Two or more slides carry the same title.

- **Severity:** review
- **When emitted:** score_deck's composition pass finds repeated slide titles, which makes the deck hard to navigate and suggests an unsplit topic.
- **Action:** Differentiate the titles with a subtopic suffix ("Pricing — Plans", "Pricing — Margins"). If the slides genuinely duplicate each other, merge them.

### `invalid_color`

A pattern override or theme_override has an invalid color.

- **Severity:** refuse
- **When emitted:** Validation rejects a pattern fill/line color, or a theme_override.colors value that is not six hex digits.
- **Action:** Use a six-digit hex color (#RRGGBB); pattern overrides also accept a supported theme scheme color name.

### `invalid_enum`

A pattern field has an unsupported enum value.

- **Severity:** refuse
- **When emitted:** Pattern validation finds an unknown style, border, accent mode, or chart type.
- **Action:** Use one of the allowed values named in the finding's message.

### `legacy_authoring_form`

A content item uses the legacy "value" field instead of the typed field for its content type.

- **Severity:** review
- **When emitted:** Validation finds "value" on a content item whose type has a dedicated typed field. It still works, but the typed field is the supported authoring form.
- **Action:** Rename "value" to the typed field the message names for this content type.

### `length_mismatch`

Chart categories and values have different lengths.

- **Severity:** refuse
- **When emitted:** Pattern validation finds a secondary chart whose category count differs from its value count.
- **Action:** Supply one category for each value or omit categories.

### `missing_title_budget`

A title-shortening repair needs a measured or explicit character budget.

- **Severity:** review
- **When emitted:** repair_slide receives shorten_title without max_chars, max_length, or max_words. The former 50-character default could leave a short but wrapped title unchanged, creating a repair loop.
- **Action:** Use max_chars from the title_wraps or TITLE_OVERFLOW finding's fix.params. Or supply an explicit max_length after reviewing the title and its placeholder. Do not retry the same parameterless fix; it will not change the title.

### `navigation_requires_authoring`

Bullet continuation cannot safely shift numeric slide destinations.

- **Severity:** refuse
- **When emitted:** split_bullets would expand a deck containing internal numeric slide links, or navigation cannot be inspected safely.
- **Action:** Author sibling slides explicitly and update numeric destinations for every internal slide link; preserve all source text and render every resulting page. Do not bypass the navigation refusal.

### `no_emoji_violation`

Deck content contains an emoji codepoint, which is rejected everywhere in the input.

- **Severity:** refuse
- **When emitted:** The boundary validator in validate_input / generate_presentation finds an emoji or pictographic character in any authored string — icon fields, pattern values, shape text, titles, bullets, headers, captions, table cells.
- **Action:** Remove the emoji from the field named in the finding's path. For an icon, use a bundled SVG icon name instead (call list_icons), or supply path / url / svg_data. Plain Unicode symbols outside the emoji range (arrows like → and ←) are still allowed in text, but not in icon fields.

### `palette_drift`

Rendered colors drift from the template theme palette.

- **Severity:** review
- **When emitted:** The palette audit finds a rendered color outside its allowed theme-color tolerance.
- **Action:** Inspect the reported color pair and replace the drifting color with the nearest intended theme color.

### `pattern_run`

The same pattern repeats across several consecutive slides, flattening the deck's rhythm.

- **Severity:** review
- **When emitted:** score_deck finds a run of consecutive slides using one pattern. The message names the pattern, the run length, and the slide index range.
- **Action:** Swap one slide in the run to a different pattern; call recommend_visual for the slide's intent to rank alternatives. An emphasis slide (stat-hero, pull-quote) in the middle of a run breaks it effectively.

### `redundant_field`

Both a typed content field and the legacy "value" field are set; the typed field wins and "value" is ignored.

- **Severity:** review
- **When emitted:** A content item carries e.g. both text_value and value. The engine uses the typed field, so the "value" content never renders.
- **Action:** Remove the "value" field and keep the typed one named in the message (text_value, bullets_value, table_value, chart_value, …). If the "value" content is the one you wanted, move it into the typed field.

### `save_preview`

The reviewed PowerPoint is a preview. Save a delivery copy before sharing it.

- **Severity:** info
- **When emitted:** submit_visual_review identifies a dry-run artifact, even if all its slides were approved.
- **Action:** Follow next_tool_call when available, or repeat the render with dry_run set to false. Review the saved artifact and confirm publishable is true before handoff.

### `semantic_review_required`

A text-shortening repair was refused because it would have removed meaning.

- **Severity:** review
- **When emitted:** reduce_text / shorten_title detect that the truncation point would drop a number, unit, negation, or qualifier — changing what the sentence claims — so the fix is reported un-applied rather than silently altering the meaning.
- **Action:** Rewrite the text yourself so it fits without losing the number, unit, or negation. Or split the content across two slides / cells so the full sentence survives. Do not re-request the same automatic truncation; it will refuse again for the same reason.

### `style_collision`

Two style sources set the same property on one element, so one silently loses.

- **Severity:** review
- **When emitted:** Validation finds an explicit per-element style that collides with a deck-level default or a table style — e.g. a cell_style default and an inline cell style setting the same fill.
- **Action:** Decide which source should own the property and remove it from the other. Prefer the deck-level "defaults" block for deck-wide choices and inline styles only for genuine exceptions.

<!-- END GENERATED: describe_finding reference -->

## Infos, score and gate; findings never cut (go-slide-creator-y5u85)

- **Infos never lower `score_deck` or the gate.** The engine's own notes (`layout_synthesized`, `placeholder_remapped`, `contrast_autofixed`, `contrast_predicted`, `grid_violation`) and the deck-level `CONTENT_OVER_CHROME` note for a layout whose artwork is spread over the page cost 0 points whatever their action. A measured crossing of drawn content over artwork (a shape over a logo tab, measured on the layout picture's drawn pixels) keeps its 25 points.
- **Section dividers, agenda, title and closing slides earn nothing toward rhythm.** They neither form nor interrupt a pattern run and do not count in the repetition index or the density variation, so padding a deck with dividers no longer raises the composition score.
- **Findings are never cut in the text block.** The text content of a tool result is a 1 KiB synopsis of `structuredContent`; an error or warning keeps its whole message there (up to 480 bytes), an info is cut at a sentence boundary (160 bytes), `blocking_reasons` and the gate's reasons are never cut, and errors and warnings are listed before infos. The remedy rides in `fix` (the fix kind or remediation action) beside the message.
- **`diagnostics_summary: {actionable, informational}`** on `validate_deck_spec` and `render_deck_spec` counts the errors and warnings (they ask for an edit) against the infos. The text synopsis also carries `score`, `gate_passed`, `gate_reasons` and, for `score_deck`, `costliest` (the three findings that cost the most points, with slide and points).
- **Namespaced and bare codes.** `validate_deck_spec` reports the namespaced code of the shared finding envelope (`INPUT.TITLE_ORPHAN`, `INPUT.layout_synthesized`, `GRID.pattern_overcrowded`); `render_deck_spec` diagnostics report the bare code (`TITLE_ORPHAN`). They name the same finding: `describe_finding` and `meta.waivers[].code` accept both forms, and the parity tests compare them with the namespace stripped. Dropping the prefix on `validate_deck_spec` would change the envelope's schema-validated code pattern, so it is left as a versioned-contract decision.
