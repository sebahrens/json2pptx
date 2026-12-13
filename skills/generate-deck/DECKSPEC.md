# Semantic DeckSpec authoring

Read when authoring or revising a DeckSpec. `list_slide_kinds` is the
live catalogue (a line and required fields per kind); for a kind you
use, `kinds:["<kind>"]` returns its full summary, typical fields and example,
`fields:["brief"]` its field signatures and text budgets (`"item_schema"`:
canonical fields and descriptions, `aliases` named once;
`"compositions"`: pattern / layout overrides and, with `template`, the
template layouts a kind takes by name; `"item_schema_full"`: closed schema).

## Plan the narrative

Write the storyline first ([QUALITY.md](QUALITY.md)). `plan_deck` with
`format:"deckspec"` drafts it from the brief: `deck_spec` holds the kinds
with `__FILL__` titles (and `meta.date`), `slots[]` each slot's `path`,
guidance and routed facts, `unplaced_facts` every clause no slot holds, and
`constraints[]` the deck instructions ("8 slides", "with an agenda"). A
sentence naming a kind (bridge, heat map, loop, team, options, roadmap, a series)
becomes that kind, in brief order, facts in its fields. "Ask:" is the one closer; the cover title is the brief's deck name.
A `##` memo is read by section; a brief listing slides gets one per item; `budget_note`
says how the budget went (no agenda or dividers under 12 slides unless
asked).
Send `spec` (a JSON object or YAML/JSON string) with `meta` and either flat `slides[]` or chapter-based
`structure: {cover, auto_agenda, sections:[{title, slides:[]}], closing}`,
never both. Chapters add numbered dividers;
`meta.chrome.section_crumb: true` puts the section in the footer,
`meta.chrome.tracker: true` above each content title (`false` declines
chapters and `SEMANTIC_RHYTHM_SECTIONING`, from 13 body slides). A section (or `section` slide) with
`appendix: true` is back matter: an unnumbered divider (later chapters keep
their numbers), outside `auto_agenda`, crumb "Appendix: <title>"; dividers
titled Appendix, Backup, Annex, Q&A or Thank you need no flag. Appendix
slides skip the rhythm run checks and number A1, A2, …; `{total}` counts the
main deck only.

When the request explicitly asks to exercise native layouts, put canonical
layout IDs in `meta.required_layouts` (not `recommend_visual`'s
`required_layout`, a capability label). Check
`explain_deck_spec.layout_coverage.{requested,assigned,missing}` and add a
compatible *narrative* slide per missing layout, never an empty one. Template precedence is the same on every DeckSpec tool
(validate, render, compile, explain; CLI `semantic … --template`): the
call's `template` > `meta.template` > `template_path` > the `deck_id`'s
bound > archetype default. `template_path` + `base_dir` work on every tool here (CLI: `semantic … --template-path`). A `template` that differs from
`meta.template` replaces it for that call only (`warnings[]` says so);
patch `/meta/template` to keep it. `explain_deck_spec` is read-only: with
`template` on an unbound `deck_id` it plans on that template without
binding the deck; validate / render bind it. With
no template and no `meta.archetype`, validate and render fail
`TEMPLATE_NOT_FOUND` at `/meta/template` (name one of the three above).
`meta.waivers: [{code, reason}]` waives `NO_EXECUTIVE_SUMMARY`,
`CLOSING_WITHOUT_NEXT_STEPS`, `TITLE_NOT_ACTION` or `takeaway_missing`.
Archetypes: `list_deck_archetypes`.

`meta.chrome.sticker` (≤20 chars), or slide `sticker`, adds a title-safe tag.
A `section` with `show_chapters: true` highlights the current chapter.
`meta.chrome` controls confidentiality, client/project labels, date, page
numbers and section crumbs; page numbers, `meta.date` and, with sections,
the tracker are on by default. A footer line wider than its slot drops
`project_code`, then the date, before any ellipsis: `CHROME_TRUNCATED`
(`dropped`, `max_chars`).
`meta.viewing_mode` and `meta.accent_strategy` set reading scale and
accent rhythm (enums; others `SEMANTIC_REQUIRED`); `meta.chart_output: native` = chart_insight bar/line/pie editable. Every kind can
carry `notes` and `source` (9pt source line, beside
a pattern's own attribution; `meta.source` is the default,
`source: ""` opts out; missing → `DATA_WITHOUT_SOURCE` at `slides[N].source`).
`meta.type_scale`: `compact`, `comfortable` (default) or `presentation`, body
bullets too (`TEXT_SIZE_OFF_TARGET` if unmet); `pattern` is a string.

## Validation and content budgets

The kind schema is closed: unknown fields are dropped and reported as
`SEMANTIC_UNKNOWN_FIELD`; a wrong JSON type is `SEMANTIC_FIELD_TYPE`. Numbers in text
positions render as plain decimals; quote literals such as `"1.10"`.
`SEMANTIC_REFERENCE_UNRESOLVED`: a `recommended`, `decisive_criterion`,
`highlight_column` or agenda `current` matched nothing. Placeholder copy the
product wrote (`__FILL__`, "Replace with …", an `<instruction>` value) is a
blocking `SEMANTIC_WEAK_CONTENT` anywhere, `meta` included. Run
`validate_deck_spec` before rendering and fix findings at their `path`.

Visuals have content limits: an out-of-range visual degrades to bullets or
another content layout, reported as `SEMANTIC_PATTERN_DEGRADED` at
each over-budget item with the budget in `remediation.primary.params`
(`max_chars`, or `min_items` / `max_items`). `SEMANTIC_DENSITY`
advises; the visual stays. Shorten, split or change the count; never truncate facts. After render, `explanation_summary.pattern` confirms the
visual landed.

Text budgets are live data: `list_slide_kinds` `fields:["budgets"]` (or
`["brief"]`) returns `budgets[] {field, max_chars, max_chars_per_line,
max_lines, min_items, max_items, basis, note}`. `basis: "measured"` budgets
(`title`, `subtitle`, `takeaway`) are measured on `template`, else the
tightest shipped template (`budget_basis.templates`); `basis: "fixed"`
budgets hold everywhere; `note` states the tighter lengths at higher item
counts, and a finding's `max_chars` is the length for the slide's own count.
Call it with your template before writing titles/takeaways. What the
numbers do not say:

| Kind | Authoring consequence |
|---|---|
| `executive_summary` | 3–5 points `{lead, support}`; a plain string spans the width. Conclusion band: `bottom_line`. Over budget: bullets. |
| `kpi_snapshot` | 2–6 KPIs with a `comparator` (alias `vs`, e.g. "vs plan +4 pts"). 2–3 accept ≤16 characters if they fit at ≥18pt; 4–6 accept ≤12. Narrow templates: five hold ~11 digits, six ~9. |
| `chart_insight` | One implication: `insights[]` (1–6), scalar `insight`, else `takeaway` as an 18pt so-what. Every series needs one unquoted number per category (`CHART_SERIES_LENGTH_MISMATCH`, `CHART_VALUE_NOT_NUMERIC`). `chart.value_format` {style, decimals 0–3, input_scale}. `chart.data` takes `highlight`, `sort`, `orientation`, `data_labels`, `annotations` (`reference_line` {value, label}); `regions` charts over one category list share order. |
| `comparison` | 2 balanced columns of ≤10 rows compare; 3–5 columns (or an unbalanced pair) are panels; 6–12 cards; beyond that, bullets. `pros`/`cons` draw ✓/✗. Two columns take `connectors: true` (a today → target badge per row), `highlight_column` (`left` / `right` / a header) or `highlight_row` (0-based index or cell text), not both; panels ignore them. |
| `table` | ≤6 headers × 9 body rows; `column_widths: [1, 3]` gives relative widths; `highlight_rows` (index or cell text), `**bold**` cells. A row that cannot fit is `table_rows_truncated` (error): split at `split_at_row`. |
| `option_matrix` | 2–6 criteria × 2–6 options; `scale` per criterion (`{label, scale}`: `harvey` 0–4, `rag`, `text`). `recommended` takes one option (name or index) or a list; a higher-scoring rival is `SEMANTIC_RECOMMENDATION_OUTSCORED`. A long `text` score wraps; past 26–48 characters a native table marks the recommended row. 6 options need ~271pt. |
| `decision` | 3–6 options are numbered boxes; exactly 2, or 7–12, each with a detail, are cards. Mark the recommended option `recommended: true` (or name it in slide-level `recommended`); two or more read "Recommended: A and B" when no `recommendation` is written. The ask goes in `recommendation`. |
| `team` | 1–8 people, each with a role; a `photo` (path / url, or `{path|url, alt}`) or an initials `photo_label`. |
| `image_case` | Picture + body, ≤5 bullets, ≤3 metrics. ≤6 `callouts: [{label, x, y, units?}]`: fractions 0–1 or `units: "px"`; `OVERLAY_TARGET_CROPPED` → `image.focal_point: {x,y}` or `fit: "contain"`. `image_width_pct` 30–60 (default 45). No picture yet: `placeholder:photo` (`PLACEHOLDER_IMAGE`) or omit (`SEMANTIC_IMAGE_MISSING`); both block readiness. |
| `framework`, `matrix_2x2` | Every canonical part (SWOT, Five Forces, BMC; four headed quadrants and both axes) or the slide degrades to grouped bullets. |
| `risk_heatmap` | 1–20 `items` `{name, likelihood, impact}` on a 3 × 3 (`size: 5`: 5 × 5); a level is `low` / `medium` / `high`, 1–`size` or a `likelihood_levels` / `impact_levels` label. |
| `timeline`, `roadmap` | 3–10 milestones (8–10: label, date only); an `end_date` makes bars to scale (≤7). A roadmap: 3–6 phases (`milestone` ≤60 marks a phase); `parallel_tracks` (0–4, ≤90 each): bars under the phases. |
| `big_statement`, `photo_grid` | `statement` ≤220 + `context` ≤140; 2–4 `items` `{image, heading, body?}`. A layout from `layout_hints`, its placeholders, or `meta.layout_map` (WORKFLOW.md) takes what fits, or the one in `layout` (title-only: a pattern): `SEMANTIC_LAYOUT_ROUTE` kept the pattern; `SEMANTIC_LAYOUT_BREADTH_NARROW` names slides to try. `quality.native`: placeholder share. |
| `layout_page` | A template page: `layout` + `slots` by box id: `"text"`, `["bullet"]`, `{path, alt}`, chart `{type, data}`, table `{headers, rows}`; a raw `content` item holds it as `text_value`, `bullets_value`, `image_value`, `chart_value`, `table_value`. `list_slide_kinds(kinds:["layout_page"], template)` lists boxes. |
| `stencil` | `stencil` id + `values` by slot path, from `list_slide_kinds(kinds:["stencil"], template)`. Slots are fit-checked (`fit_overflow`, `STENCIL_LOW_CONTRAST`). |
| `stat` | One value; `unit` at 40% size on the baseline. |
| `agenda` | 2–10 sections; `current` bolds one, dims the rest. |
| `quote` | One named speaker is a pull quote; 2–8 a cluster (two paired columns); missing names degrade to bullets. |
| `bridge` | 3–10 columns; a total off the running sum by >0.5% is `SEMANTIC_BRIDGE_TOTAL_MISMATCH`. |
| `pillars` | 3–12 titles, `body` optional (6–12 cards; a house max 6). A house needs `objective`+`foundation` (a string or 1–3 levels of a band or 2–5 cells), takes `beam`; else panels. |
| `org` | ≤16 nodes, 5 levels, ≤8 reports each, several roots ok; larger trees degrade to attributed bullets. |
| `architecture` | 3–6 tiers; a tier's `items` (1–12, ≤40 characters each) are drawn one block each, a `description` as one line. |
| `cycle` | `style`: `ring` (4–8) / `nodes` (3–8) one loop, `intake` (+1–3 `intake` steps), `figure_eight` two loops (full width), `radial` round a `center`, `concentric` nested (3–5). One `highlight`; ring/figure-eight phases take `status: done|planned` (planned: dashed outline). |
| `process` | Described steps: 3–4 short = chevrons, 5–6 = numbered rows (label ≤60, detail ≤100 at six); bare labels or 7–8: flow boxes (≤80). `lane` on every step: swimlane; `lanes` names actors up front. `SEMANTIC_LAYOUT_ROUTE`: fell to bullets. |
| `next_steps` | The closer: 2–6 `actions` `{action, owner?, date?}`, 0–5 `decisions`. Keep `closing` for a Q&A page; its title budget depends on the template. |

Additional native kinds: `plain_list` (3–8 `items` `{lead, support?}` at body size, no numbers or status; not agenda, checklist or sources), `raci`, `status_board`, `checklist`, `prose_2col`,
`ipo_flow`, `three_horizons`, `sources`, `timeline_vertical`, `spectrum`,
`maturity`, `issue_tree`, `decision_tree`, `bullet_chart`, `image_hero`. Framework hosts:
`venn`, `fishbone`, `pestel`, `nine_box_talent`, `heatmap`, `value_chain`,
`pyramid`. Query their closed schemas/examples before authoring. They refuse
text that cannot fit at the readable floor; `sources` permits 10pt appendix
copy. `heatmap` takes `direction`, `highlight_rows`.

Prefer `list_slide_kinds` canonical field names over the `aliases` it lists.

## Several visuals on one slide

Use `kind: regions` for 2–4 related chart / stat / kpis / table / timeline /
image / text / cycle / process / option_matrix / risk_heatmap / bridge regions, with bounded `size_pct` shares. Budgets: `list_slide_kinds`;
example: `examples/semantic/regions.yaml`. A stacked region holds one visual's worth; leave its
share unset (raised to what its kind reads in; text stacked with a stat /
kpis / timeline takes what it needs). On a readability refusal
raise `size_pct` or cut; on `chart.plot_area_collapsed` put the chart
beside, not above.

## Render and revise

Use `validate_deck_spec` → `render_deck_spec`. `success: true` means a file
was written; `deterministic_ready` that diagnostics, output validation and
the quality gate cleared; `publishable` stays false until a current
all-slide visual verdict is approved. The CLI exits 0 for a clean,
unreviewed render, not for a strict-mode blocker. Resolve `diagnostics[]`,
`deterministic_blocking_reasons[]` and the gate before review (a verdict
never clears blockers). Edit the spec at a diagnostic's `path`
(a JSON Pointer; the string a patch takes) and keep the DeckSpec as the
source of truth. Validate and render report the same findings for one spec
and template ([FINDINGS.md](FINDINGS.md)): text generation would shrink below
its floor is an `error` at validate too. A refused render (`success: false`)
carries the first blocking finding's patch as its top-level `next_tool_call`:
a verified removal, a rewrite of the named field within its budget, or the
slide's text layout (`/slides/N/layout: "content"`). A finding inside a
`raw_json2pptx` slide carries the raw code at the field inside it
(`INVALID_SLIDE` at `/slides/N/slide/overlays/0`).

Validation, explain, and render return a `deck_id` handle. Send `deck_id`
instead of `spec` (never both), with an optional ordered
`patch:[{op, path, value | from}]` (`replace`, `add`, `remove`, `move`,
`copy`; all apply or none). A slide is addressed by index or by its `id`
(`/slides/s4/title`; a stored deck assigns `s1`, `s2`, … to slides without
one; CLI `semantic render` assigns the same ids and records them in
`<deck>.pptx.authoring.json` (`slide_ids`), so `render-slide --slide-id s3`
and `render-thumbnails --slides s4,0` work unless `--no-manifest` was set).
`changed_slides` lists the 0-based slides that LOOK different (on render, since
the last), so re-render those; `slide_changes[]`
classifies every affected slide (`edited | inserted | restyled | moved |
renumbered | notes_only | same_look | removed`); `stored: false` means the patch was not
kept (a refused render, or `dry_run: true`). `validate_deck_spec` also reads
the store (`read: "spec" | "history" | "diff:A..B" | <slide id>`; `diff:A`
compares A with the current one; each side is read on the template
it was validated or rendered on), finds or replaces text
(`find`, `replace`), restores a revision and its template (`restore: N`) and forks
(`fork: true`). A whole spec sent again is the next revision of its
`deck_id` when its title, template and slide `id`s match a stored deck
(`fork: true`: new deck). Handles are process-local and expire after an hour; keep
the source spec. An explicit `output_filename` may overwrite an earlier file
(check `overwrote`).

`raw_json2pptx` is an escape hatch inside a DeckSpec. Its
`slide` must be a structurally valid raw slide with renderable content, its
`pattern` values pass the pattern schema, and `meta.design_mode` constrains
it like a raw deck (a raw hex fill or absolute font size is refused in
constrained mode). For a visual beyond semantic reach, query the
chosen kind's `compositions`; an override the kind or payload cannot
take reports `SEMANTIC_PATTERN_NOT_AVAILABLE`. Use a minimal raw slide
(also for a multi-region slide: WORKFLOW.md → spatial planning), not a
lowered deck.

Compiler architecture and schema:
[docs/SEMANTIC_COMPILER.md](../../docs/SEMANTIC_COMPILER.md).

`table.totals_row` is boolean; agenda `current` is a 1-based integer or a section title.
