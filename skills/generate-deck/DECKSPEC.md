# Semantic DeckSpec authoring

`list_slide_kinds` is the live catalogue; `kinds:["<kind>"]` returns a kind's summary,
fields and example,
`fields:["brief"]` its field signatures and text budgets (`"item_schema"`:
canonical fields and descriptions, `aliases` named once;
`"compositions"`: overrides and, with `template`, the layouts a kind
takes by name; `"item_schema_full"`: closed schema).

## Plan the narrative

Write the storyline first ([QUALITY.md](QUALITY.md)). `plan_deck` with
`format:"deckspec"` drafts it from the brief: `deck_spec` holds the kinds
with `__FILL__` titles (and `meta.date`), `slots[]` each slot's `path`,
guidance and routed facts, `unplaced_facts` every clause no slot holds, and
`constraints[]` the deck instructions ("8 slides", "with an agenda"). A
sentence naming a kind (bridge, heat map, loop, team, options, roadmap, a series)
becomes that kind, in brief order, facts in its fields. "Ask:" is the one closer; the cover title is the brief's deck name.
A `##` memo is read by section; a brief listing slides gets one each; `budget_note`
says how the budget went (no agenda or dividers under 12 slides unless asked).
Send `spec` (JSON object or YAML/JSON string) with `meta` and either flat `slides[]` or chapter-based
`structure: {cover, auto_agenda, sections:[{title, slides:[]}], closing}`,
never both. Chapters add numbered dividers;
`meta.chrome.section_crumb: true` puts the section in the footer,
`tracker: true` above content titles (`false` declines
chapters and `SEMANTIC_RHYTHM_SECTIONING`, from 13 body slides). A section (or `section` slide) with
`appendix: true` is back matter: an unnumbered divider (chapters keep
their numbers), outside `auto_agenda`, crumb "Appendix: <title>"; dividers
titled Appendix, Backup, Annex, Q&A, Thank you need no flag. Appendix
slides skip rhythm checks and number A1, A2, …; `{total}` counts the main deck.

To exercise native layouts, list canonical
layout IDs in `meta.required_layouts`. Check
`explain_deck_spec.layout_coverage.{requested,assigned,missing}` and add a
*narrative* slide per missing layout (never empty). Template precedence is the same on every DeckSpec tool
(CLI `semantic … --template`): the
call's `template` > `meta.template` > `template_path` > the `deck_id`'s
bound > archetype default. `template_path` + `base_dir` work on every tool. A `template` differing from
`meta.template` replaces it for that call only; patch `/meta/template` to keep it. `explain_deck_spec` is read-only: with
`template` on an unbound `deck_id` it plans unbound; validate / render bind it. With no template and no `meta.archetype`, validate and render fail
`TEMPLATE_NOT_FOUND` at `/meta/template` (name one).
`meta.waivers: [{code, reason}]` (`INPUT.` ok) waives `NO_EXECUTIVE_SUMMARY`,
`CLOSING_WITHOUT_NEXT_STEPS`, `TITLE_NOT_ACTION` or `takeaway_missing`.

`meta.chrome.sticker` (≤20 chars) or slide `sticker`: a title-safe tag.
A `section` with `show_chapters: true` highlights the current chapter. `variant: dark` (title/section/closing) takes the template's dark layout; none: kept, warned.
`meta.chrome` sets confidentiality, client/project labels, date, page
numbers, section crumbs; page numbers, `meta.date` and, with sections,
the tracker are on by default. A footer line wider than its slot drops
`project_code`, then the date, before an ellipsis: `CHROME_TRUNCATED`. No footer placeholders: the date gets its own box.
`meta.viewing_mode`, `meta.accent_strategy` set reading scale, accent
rhythm (enums); `meta.language` (BCP 47); `meta.navigator: false` drops the framework strip; `meta.chart_output: native`: chart_insight bar/line/pie editable. `meta.allow_placeholder_text`: lorem ok. Every kind can
carry `notes` and `source` (10pt source line beside
a pattern's attribution; `meta.source` defaults it,
`source: ""` opts out; missing → `DATA_WITHOUT_SOURCE` at `slides[N].source`).
`meta.type_scale`: `compact` (shrinks), `comfortable` (default), `presentation` (alone grows above template size), body
bullets too (else `TEXT_SIZE_OFF_TARGET`); `pattern` is a string.

## Validation and content budgets

The kind schema is closed: unknown fields are dropped and reported as
`SEMANTIC_UNKNOWN_FIELD`; a wrong JSON type is `SEMANTIC_FIELD_TYPE`. Numbers in text
positions render as plain decimals; quote `"1.10"`.
`SEMANTIC_REFERENCE_UNRESOLVED`: a `recommended`, `decisive_criterion`, `highlight_column` or agenda `current` matched nothing. Placeholder copy (`__FILL__`, "Replace with …", `<instruction>`) is a
blocking `SEMANTIC_WEAK_CONTENT` anywhere (`meta` too).

An out-of-range visual degrades to bullets or
another content layout, reported as `SEMANTIC_PATTERN_DEGRADED` at
each over-budget item with the budget in `remediation.primary.params`
(`max_chars`, or `min_items` / `max_items`). `SEMANTIC_DENSITY` warns, even in `regions`; it renders. Shorten, split or change the count; never truncate facts.

Text budgets are live: `list_slide_kinds` `fields:["budgets"]` (or `["brief"]`) returns `budgets[]` (`field`, `max_chars`, `max_lines`, `min_items`,
`max_items`, `basis`, `note`). `basis: "measured"` budgets
(`title`, `subtitle`, `takeaway`) are measured on `template`, else the
tightest shipped template (`budget_basis.templates`); `basis: "fixed"`
budgets hold everywhere; `note` states the tighter lengths at higher item
counts, and a finding's `max_chars` is the length for the slide's own count.
Call it with your template before writing titles/takeaways. What the
numbers do not say:

| Kind | Authoring consequence |
|---|---|
| `executive_summary` | 3–5 points `{lead, support}` (a string spans the width), a `bottom_line` band; too dense to read at one column on a projected deck: two columns. |
| `kpi_snapshot` | 2–6 KPIs with a `comparator` (alias `vs`, e.g. "vs plan +4 pts"). 2–3 accept ≤16 characters if they fit at ≥18pt; 4–6 accept ≤12. |
| `chart_insight` | `insights[]` (1–6), `insight`, else `takeaway`. Series: one unquoted number per category (`CHART_*`). `chart.value_format` {style, decimals 0–3, input_scale}. `chart.data` takes `highlight`, `sort`, `orientation`, `data_labels`, `data_rows`, `annotations` (`reference_line` {value, label}; `reference_band` {axis y|x, from, to, label}; `marker` {x, y, label}; `bracket` {from, to, label}; callout `x`: category or 0-based index); stacked_bar/area `normalize:"percent"` = 100% stack; series names keep colour deck-wide. `series[]` `type:"line"` = a rate-axis line (combo); line `style:"dashed"`, null = gap. |
| `comparison` | 2 balanced columns of ≤10 rows compare; 3–5 columns (or unbalanced) are panels; 6–12 cards; else bullets. `pros`/`cons` draw ✓/✗. Two columns take `connectors: true`, `highlight_column` (`left` / `right` / a header; panels: a header) or `highlight_row` (0-based index or cell text), not both. |
| `table` | ≤8 headers × 9 body rows; `header_groups: [{label, span}]` puts a group row over the headers; `column_widths: [1, 3]`; `totals_row` is boolean; `highlight_rows` (index or cell text; `[]` none, unset: the row the title names), `**bold**` marks a span; cell `bold: false` opts out. Rows that do not fit continue on the next slide (group row, header, widths repeat); `split_at_row` sets the break. |
| `option_matrix` | 2–6 criteria × 2–6 options; `scale` per criterion (`{label, scale}`: `harvey` 0–4, `rag`, `text`). `recommended` takes one option (name or index) or a list; a higher-scoring rival: `SEMANTIC_RECOMMENDATION_OUTSCORED`. A long `text` score wraps; past 26–48 characters a native table marks the recommended row. |
| `decision` | 3–6 options: numbered boxes; exactly 2 or 7–12 with details: cards. Mark the winner `recommended: true` or slide-level `recommended`; 2+ read "Recommended: A and B" if no `recommendation`. Approvals ("resolutions", Approve options) show no winner. |
| `team` | 1–8 people, each with a role; a `photo` (path / url, or `{path|url, alt}`) or an initials `photo_label`. |
| `image_case` | Picture + body, ≤5 bullets, ≤3 metrics. ≤6 `callouts: [{label, x, y, units?}]`: fractions 0–1 or `units: "px"`; `OVERLAY_TARGET_CROPPED` → `image.focal_point: {x,y}` or `fit: "contain"`. `image_width_pct` 30–60. No picture yet: `placeholder:photo` (`PLACEHOLDER_IMAGE`) or omit (`SEMANTIC_IMAGE_MISSING`); both block. |
| `framework`, `matrix_2x2` | Every canonical part (SWOT, Five Forces, BMC; four headed quadrants and both axes) or the slide degrades to grouped bullets. A quadrant takes `items` (≤4), `highlight`. |
| `panel_bars` | 2–6 `categories` × 2–5 `panels` `{title, values, unit?, suffix?, delta?}`: a bar per category, each panel its own zero-based scale (values ≥0), `delta` ≤10 (`+8pp`) a pill under it. Never mix units on one chart axis. |
| `risk_heatmap` | 1–20 `items` `{name, likelihood, impact}` on a 3 × 3 (`size: 5`: 5 × 5); a level is `low` / `medium` / `high`, 1–`size` or a `likelihood_levels` / `impact_levels` label. |
| `timeline`, `roadmap` | 3–10 milestones (8–10: label, date only); an `end_date` or `phase` makes a Gantt (≤14 rows): bars to scale, no end = diamond, a `phase` run sits under a summary bar. A roadmap: 3–6 phases (`milestone` ≤60 marks a phase); `parallel_tracks` (0–4, ≤90): bars under the phases. |
| `big_statement`, `photo_grid` | `statement` ≤220 + `context` ≤140; 2–4 `items` `{image, heading, body?}`. A layout from `layout_hints`, its placeholders, or `meta.layout_map` (WORKFLOW.md) takes what fits, or `layout`: `SEMANTIC_LAYOUT_ROUTE` kept the pattern; `SEMANTIC_LAYOUT_BREADTH_NARROW` names slides to try. |
| `layout_page` | `layout` + `slots` by id (+ `subtitle`): `"text"` or `["bullet", ["sub"]]` (`**bold**` ok), `{path,alt}`, chart `{type,data,alt}`, table `{headers,rows,alt}`, `{lead?,bullets,plain?}` (`plain:true`: no glyphs), or a layout text box (fill replaces its sample words); a raw `content` item holds `*_value`: text, bullets, image, diagram, table. |
| `stencil` | `stencil` id + `values` by slot path, from `list_slide_kinds(kinds:["stencil"], template)`. |
| content kinds | `subtitle` (≤140): lead line in the layout's subtitle box, else under the title, taking body height. `==phrase==`: accent run. |
| `stat` | One value; `unit` at 40% size. |
| `agenda` | 2–10 sections; `current` (1-based integer or section title) bolds one, dims the rest. |
| `quote` | One named speaker is a pull quote; 2–8 a cluster (two columns; 4: 2 × 2); no names: bullets. |
| `bridge` | 3–10 columns; a total >0.5% off the running sum is `SEMANTIC_BRIDGE_TOTAL_MISMATCH`. |
| `pillars` | 3–12 titles, `body` optional (6–12 cards; house ≤6). A house needs `objective`+`foundation` (a string or 1–3 levels of a band or 2–5 cells), takes `beam`; else panels. |
| `org` | ≤16 nodes, 5 levels, ≤8 reports each; labels ≤80 (≤40 at 8 leaves); more: bullets. |
| `architecture` | 3–6 tiers; a tier's `items` (1–12, ≤40 characters) are one block each, a `description` one line. |
| `cycle` | `style`: `ring` (4–8) / `nodes` (3–8) one loop, `intake` (+1–3 `intake` steps), `figure_eight` two loops (full width), `radial` round a `center`, `concentric` nested (3–5). One `highlight`; ring/figure-eight phases take `status: done|planned`. |
| `process` | `image` per step, KPI or pillar: picture slots take it, else a picture row; `icon` (`list_icons` name) draws a glyph disc instead; `image` wins; unknown: `ICON_BUNDLED_NAME_UNKNOWN`. Described steps: 3–4 short = chevrons, 5–6 = numbered rows (label ≤60, detail ≤100 at six); bare labels or 7–8: flow boxes (≤80). `lane` on every step: swimlane; `lanes` names actors up front. `SEMANTIC_LAYOUT_ROUTE`: fell to bullets. |
| `next_steps` | The closer: 2–6 numbered `actions` `{action, owner?, date?}`, 0–5 `decisions`. Keep `closing` for Q&A. |

Additional native kinds: `plain_list` (3–8 `items` `{lead, support?}` support draws rows/cards; not agenda, checklist or sources), `raci`, `status_board`, `checklist`, `prose_2col`,
`ipo_flow`, `three_horizons`, `sources`, `timeline_vertical`, `spectrum`,
`maturity`, `issue_tree`, `decision_tree`, `bullet_chart`, `image_hero`. Drawn:
`maturity_stages` 3–6 `stages` `{label, metric?, description?, current?}`;
`iceberg` 1–4 `visible`, 2–7 `hidden` `{label, detail?}`, `hidden_share`;
`layer_flow` 2–5 `layers` `{label, rows:[{name?, text}] | text}`, `lead` `{label, items}`;
`share_bars` 3–8 `bars` `{label, value, callout?}` (length = value). Hosts:
`venn`, `fishbone`, `pestel`, `nine_box_talent`, `heatmap`, `value_chain`,
`pyramid`. They refuse text that cannot fit at the readable floor; `sources` permits 10pt appendix copy. `heatmap`: `direction`, `highlight_rows`, `decimals`.

## Several visuals on one slide

Use `kind: regions` for 2–4 related chart / stat / kpis / table / timeline /
image / text / cycle / process / option_matrix / risk_heatmap / bridge regions, with bounded `size_pct` shares. Budgets: `list_slide_kinds`;
example: `examples/semantic/regions.yaml`. A stacked region holds one visual; leave its share unset (raised to what its kind needs). On a readability refusal
raise `size_pct` or cut; on `chart.plot_area_collapsed` put the chart beside.

## Render and revise

Use `validate_deck_spec` → `render_deck_spec`. `success: true` means a file
was written; `deterministic_ready` that no diagnostic blocks and output
validation cleared; `publishable` stays false until a current
all-slide visual verdict is approved. Resolve `diagnostics[]`,
`deterministic_blocking_reasons[]` before review (a verdict
never clears blockers). Edit the spec at a diagnostic's `path`
(a JSON Pointer) and keep the DeckSpec the source of truth. Validate and render report the same findings for one spec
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
(`/slides/s4/title`; id-less slides get `s1`, `s2`, …; CLI `semantic render` does too, recording `slide_ids` in
`<deck>.pptx.authoring.json` unless `--no-manifest`, so `render-slide --slide-id s3` works).
Send the `revision` you read as `expected_revision` when editing a handle.
A stale revision returns `STALE_REVISION` and a call to read the current draft.
Read it before rebasing the edit. A validation failure can still store a draft,
so inspect `stored` and `revision` before retrying a patch.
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
(`fork: true`: new deck). Handles are process-local and expire after an hour. An explicit `output_filename` may overwrite an earlier file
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

Compiler and schema: [docs/SEMANTIC_COMPILER.md](../../docs/SEMANTIC_COMPILER.md).
