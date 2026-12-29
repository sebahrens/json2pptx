---
title: "Layout catalog: every kind, pattern, chart and diagram, and how to see it"
type: documentation
summary: "json2pptx guide to layout catalog"
status: active
last_updated: "2026-10-25"
tags: [json2pptx, deck-authoring]
---

## Layout catalog: every kind, pattern, chart and diagram, and how to see it

What the engine can draw, in one place, so a visual is chosen from the full
menu and not from the three an agent remembers. The live source is always the
product (`list_slide_kinds`, `list_patterns`, `show_pattern`,
`list_templates fields:"full"`); this page is the map of it. Back to the
[hub](README.md); the message-first index is
[visual-vocabulary.md](visual-vocabulary.md), the slide-level recipes are in
[split-and-complex-layouts.md](split-and-complex-layouts.md), and the segment
rules are in [slide-estate-and-segments.md](slide-estate-and-segments.md).

## 1. How to explore

| You want | Call | Returns |
|---|---|---|
| The kind catalogue, one line each | `list_slide_kinds()` | Live kinds with `summary`, `required_fields`, `typical_fields` |
| Fields, budgets, forms, a copy-ready example | `list_slide_kinds(kinds:["decision"], fields:["example","budgets","compositions"])` | `budgets[] {field, max_chars, max_items, basis}`, `compositions[] {pattern, layout, reason}`, `example` |
| How a kind renders, before authoring | `list_slide_kinds(kinds:["cycle","pillars"], preview:true, template:"…")` | up to 4 kinds as images (`previews[].image_content_index`); the `cycle` kind returns one image per style |
| Candidates for a sentence you want to prove | `recommend_visual(intent, template, preview:true)` | ranked `candidates[]`, each with a `data_contract` and a runnable `next_tool_call`; `deckspec` form when a kind exists, raw `raw_json2pptx` slide otherwise; `candidates:["compose:a+b"]` previews a split |
| The pattern catalogue | `list_patterns(fields:"full")` | `groups[]` by category; `use_when`, `cells`, `composes_with`, `role_on_slide`, `density_class` |
| One pattern's contract | `show_pattern(name)` | `schema` (values / overrides / cell_overrides), `text_budget_guide`, `example_values`, `use_when` / `not_when`, `composes_with` |
| Chart and diagram types with their data shapes | `list_templates(template, fields:"full")` | `chart_capabilities[]`, `diagram_capabilities[]` (the CLI counterpart is `skill-info`) |
| A template's layouts as pictures | `list_templates(template, fields:"full")` → `layout_summaries[]`; thumbnails under `templates/previews/<template>/<layoutID>.png` | 320px PNG per layout, committed |
| A gallery of every pattern on every template | CLI `json2pptx preview-patterns -templates-dir templates -output assets/pattern-previews` | local PNGs (gitignored); the MCP never returns pattern previews as paths |

`show_pattern`, `list_slide_kinds`, `recommend_visual` and `plan_deck` are in
the default `deckspec` profile, together with `explain_deck_spec` and
`list_deck_archetypes`. `list_patterns` and `expand_pattern` remain hidden
but callable by name (`get_started(tool:"expand_pattern")` returns its schema).

## 2. DeckSpec kinds

Every kind takes `title`, an optional `takeaway` (with `takeaway_placement:
band | beside`, plus `annotation` and `takeaway_anchor` on a `chart_insight`
bar or line chart), `source`, `notes`, `id`, and — where a
row names alternatives — the composition overrides `pattern:` / `layout:`
(one of `list_slide_kinds fields:["compositions"]`; anything else is
`SEMANTIC_PATTERN_NOT_AVAILABLE`). "Degrades to" is what the compiler emits
when the content leaves the visual's bounds, always with a finding at the
field that caused it.

| Kind | Draws | Forms the content selects | Degrades to |
|---|---|---|---|
| `title` | cover: `title` ≤42, `subtitle` ≤44, optional `eyebrow` kicker, `audience` / `presenter` / `date` (one byline under the subtitle, or in a layout slot named for it) and `image` (fills the layout's picture slot; on a layout without one it is dropped with an advisory CONTENT_DROPPED, not a refusal); a layout bound to `title` with an `image` slot takes a slide that has a picture | `SEMANTIC_LAYOUT_ROUTE` only if it stays on the pattern | — |
| `section` | numbered divider (01, 02 …) with an optional one-line `question` (what this part answers) under the title; `show_chapters: true` instead draws the chapter list with this one highlighted; `appendix: true` or a title like Appendix / Backup / Q&A is unnumbered and uncounted | — | — |
| `agenda` | the contents page: `sections` (2–10, strings or `{title, subtitle}`), `current` (1-based or title) bolds the live section and dims the rest | a subtitle over 120 chars → `agenda-with-images` rows (3–6) | numbered bullets |
| `executive_summary` | 3–5 `points[] {lead, support}` over a `bottom_line` band (`exec-summary`); on a projected deck (`viewing_mode` not `read`) a summary that does not fit one column at the readable floor is redrawn as two columns on one slide (points dealt over `body` and `body_2`, the band as the takeaway) when both columns then hold the floor, else it continues or is refused as before | — | bullets |
| `kpi_snapshot` | 2–6 `kpis[] {value, label, delta, comparator ≤24, image?}` (`kpi-Nup`); 2–3 cards allow values ≤16 characters with measured one-line fit at ≥18pt, 4–6 allow ≤12 | count picks `kpi-2up` … `kpi-6up`; values hold 12 digits at 5, 9 at 6 | bullets |
| `stat` | one `value` ≤20 with `label`, `context` (`stat-hero`) | — | content slide |
| `chart_insight` | `chart {type, title, data}` (typed `data` fields: `highlight`, `sort`, `orientation`, `data_labels`, `annotations` such as a `reference_line` benchmark; `list_slide_kinds` `item_schema` declares them, and the kind's example carries a highlighted bar and a reference line; bar charts over one category list in `regions` share one order and no per-chart accent unless told) beside 1–6 `insights[]` and / or one `insight` so-what callout (`chart-insights-split`, 65/35; 75/25 when the text is sparse). With no `insights[]`, the single sentence is a full-height takeaway panel beside a native chart. The bullet column is headed "Key Insights" (the pattern's `insights_title` default) and the kind does not expose the field; when that label is wrong for the slide, use `regions` (`chart` + `text` with its own `heading`) | `layout: two-column` for a native chart and a longer list | — |
| `bridge` | 3–10 `columns[] {label ≤40, type: total \| delta \| subtotal, value}`; `unit` ≤8, `caption` ≤60 (`waterfall-bridge`); a label wraps to two lines (the label band grows, the bars give height up) and is reported (`BODY_TOO_LONG`, measured column width and the characters that fit) only past that | a subtotal may omit `value` | bullets |
| `table` | `headers` (≤6) × `rows` (≤9 data rows; 10 logical with the header), `column_alignments`, positive relative `column_widths` (one per header), `column_types`, `highlight_column`, `highlight_rows` (indexes or cell texts: tinted, bold; `[]` highlights nothing, unset highlights the row the title or takeaway names), `totals_row`; a cell may be `{content, bold?, emphasis?: good\|bad\|neutral, text_color?, fill?}` and `**bold**` renders bold | — | `table_rows_truncated` with `split_at_row`, never a silent cut |
| `comparison` | `columns[] {header, items[]}` | 2 balanced columns → `comparison-2col` (`connectors`, `highlight_column`, `highlight_row`); 3–5, or an unbalanced pair (items, or a pros / cons split that differs) → `stylish-panels` (two lists, not row-aligned; `highlight_column` by header gives one panel the accent header); `pros` / `cons` become ✓ / ✗ items, so a mark follows the meaning, while `markers: tick-cross` on plain items marks the left column ✓ and the right ✗; 6–12 → `card-grid` | bullets |
| `option_matrix` | 2–6 `criteria` (`{label, scale: harvey \| rag \| text}`) × 2–6 `options[] {name, detail ≤80, scores[]}`, `recommended` (one or a list), `decisive_criterion`, `highlight_label`, `corner_label` (`table-highlight`); a text score wraps in its cell (up to 48 characters with 3 criteria, 40 / 32 / 26 with 4 / 5 / 6) | a score the cell cannot hold, or a matrix outside 2–6, becomes a native `table` with the recommended row marked, and the finding names the cell (`options[i].scores[j]`, its length and the limit) | scored bullets only when no table can hold it; never split across slides (the verified cut, usually removing a detail line, is the remedy) |
| `decision` | `options` + `recommendation` band | 3–4 each with a `detail` of 80–180 chars (≤60 label) → side-by-side cards (`card-grid`); 5–6, or 3–4 with shorter or no details (short cards read as large empty boxes, `SPARSE_FILL`) → numbered boxes (`numbered-step-strip`); exactly 2 or 7–12, each with a `detail` → cards (`card-grid`) | recommendation lead-in over bullets |
| `matrix_2x2` | `x_axis` ≤16, `y_axis` ≤60, `quadrants` (each `header`, `body`, `items` ≤4 bullets of ≤40, `highlight`) (4, clockwise from top left: top-left, top-right, bottom-right, bottom-left; or `top_left` … by position), `x_low` / `x_high` / `y_low` / `y_high` ≤11, one `highlight` | — | bullets naming each quadrant |
| `risk_heatmap` | 1–20 `items[] {name ≤40, likelihood, impact}` on 3 × 3 or `size: 5`; `likelihood_levels` / `impact_levels` relabel the axes | — | bullets |
| `framework` | `framework: swot \| porters_five_forces \| bmc` with `sections` keyed by part (swot: strengths, weaknesses, opportunities, threats; five forces: rivalry, new_entrants, substitutes, buyer_power, supplier_power; bmc: the nine canvas blocks), or `framework: parts` with `parts` (2–6 of `{name, description}`, or `"Name: description"`) for a framework of your own | bmc → `bmc-canvas`; swot / five forces → native diagram; parts → `labeled-rows` (one row per part, name on a tab pointing into its description) | grouped bullets when a part is missing or the parts pass the row budgets (name 24 characters, description 300) |
| `architecture` | 3–6 `tiers[] {name, items[] ≤12}` + 0–3 `rails` (`arch-stack`) | — | bullets |
| `pillars` | 3–12 `pillars[] {title, body[]?, image?}` | alone → `stylish-panels` (3–5) or `card-grid` (6–12, body items joined, ≤160 chars; a list of bare titles, 3–12, draws as `card-grid` tiles with no body, never a filler one); with `objective` + `foundation` (string, or 1–3 levels, each a band or a row of cells) → `strategy-house` with `beam` and `roof_badges` | bullets |
| `cycle` | `phases` (each may set `status: done` or `planned` in `ring` / `figure_eight`, independently of `highlight`; + `center`, `highlight`, `intake`, `left_label` / `right_label`, `left_count`) | `style`: `ring` 4–8 (default), `nodes` 3–8, `intake` 1–3 + 3–8, `figure_eight` 4–8 (full width only), `radial` 4–8 (`center` required), `concentric` 3–5 | numbered list |
| `process` | `steps` (strings or `{label, description, type, lane, image?}`) | with descriptions → `numbered-step-strip`: 3–4 short descriptions (≤90 characters) as chevrons with the detail under each, 5–6 as numbered rows (a six-row description holds about 100 characters; a column under a chevron is too narrow past four); bare labels → flow (3–8, `process-flow`; 7–8 bend onto two rows); `type: decision` steps → diamonds in the flow; short labels → `process-flow-compact` band; a `lane` (actor) on every step → `swimlane` (2–6 lanes; `lanes: [..]` declares them up front, in drawing order, so a role that only supports steps still gets its (empty) lane; otherwise the order of first action, 2–8 steps, one column each, no decisions; otherwise the flow with the actor as a prefix and a degrade finding) | bullets (validate reports which shape drew: `SEMANTIC_LAYOUT_ROUTE` info, `details.shape`, no score cost) |
| `timeline` | 3–10 `milestones[] {label ≤60, date ≤30, end_date, phase ≤40, body ≤200}` (`timeline-horizontal`; 8–10 stops are label ≤40 + date ≤20 only, side margins 3pt) | an `end_date` or `phase` on any stop turns the line into a Gantt: range bars (up to 14 rows), a diamond for a stop with no end, a phase row with a summary bar over each run of one `phase` | dated bullets |
| `roadmap` | 3–6 `phases[] {name, date_label, description \| items, milestone, milestone_at (start\|end), active}` + 0–4 `parallel_tracks`, `parallel_label`, `current_phase` (`phase-roadmap`) | — | bullets |
| `org` | `nodes[] {id, name, title, parent}`; ≤16 nodes, ≤5 levels, ≤8 reports per node, one or more roots (`org-chart`, native shapes; a wide tier shrinks the boxes, a single chain steps down the slide width; a node that cannot fit is named in the fit finding) | — | indented list |
| `team` | 1–8 `members[] {name, role, bio, photo \| photo_label}` (`team-bios`) | — | bullets |
| `quote` | `quotes[] {text, name, role}`; or the one-quote shorthand `quote` + `attribution` + `role` | 1 → `pull-quote`; 2–8 → `quote-cluster` | bullets for missing names or over-budget copy |
| `image_case` | `image {path \| url, alt, fit}`, `callouts[] {label, x, y}`, `eyebrow`, `heading`, `body`, ≤5 `bullets`, ≤3 `metrics`, `caption`, `image_width_pct` 30–60, `image_side` (`image-text-split`) | — | content slide |
| `next_steps` | 2–6 `actions[] {action ≤90, owner ≤40, date ≤20}` + 0–5 `decisions` (≤200), `decisions_label`, `lead` (`next-steps`). With four asks and no owners, write only `decisions` (a title and a "— supporting line" each): they become the numbered rows and any actions sit beneath; never invent an owner or date. A phase prefix repeated in every action ("Before the pilot: …") belongs in `date` (≤20 chars); with no `owner` and no `date` the slide is a bare numbered list, so give every action an owner (a role is enough) when the source names one. Actions that fall into 3–6 phases with several items each are a `roadmap` | owner / date columns drop when no action has one | bullets |
| `plain_list` | 3–8 `items[] {lead ≤120, support ≤200}`, a bold lead over its support; no numbers or status markers (not `agenda`, `checklist` or `sources`). Three to five items with support draw as rows or cards, six to eight short ones (lead ≤50, support ≤130) as a card grid, longer ones as bullet groups at body size | — | the body placeholder's bullets |
| `closing` | the template's closing layout: short title + subtitle, or a few bullets (the subtitle leads them; on a template body that would leave the page empty they are drawn as numbered next-steps rows); optional `image` fills the layout's picture slot (on a layout without one it is dropped with an advisory CONTENT_DROPPED; an unasked-for slot is dropped silently); a layout bound to `closing` takes the slide it fits | `SEMANTIC_LAYOUT_ROUTE` only if it stays on the pattern | — |
| `regions` | one title over 2–4 typed regions (`chart`, `stat`, `kpis`, `table`, `timeline`, `image`, `text`, `cycle`, `process`, `option_matrix`, `risk_heatmap`, `bridge`), `arrangement` one of ten | see [slide-estate-and-segments.md](slide-estate-and-segments.md) | — |
| `layout_page` | `layout` (name or id from `examine_template`) + `slots` by placeholder id: text, bullet list, `{lead?, bullets, plain?}` (a lead paragraph over a list; `plain: true` writes the lines with no glyph and no hanging indent, where the default gives a multi-line list the template glyph and leaves one line plain), `{path, alt}`, chart, table, or one of the layout's own text boxes (listed with role `title`, `label` or `body`; filling it replaces the sample words, an unfilled one keeps them); `list_slide_kinds(kinds:["layout_page"], template)` lists layouts with their slots in reading order (rows top to bottom, left to right), each with its type, budget, font size, position `r<row>c<col>` and role (`figure` for a stat layout's big number, `caption of <picture>`); a box too short for one line at the readable floor (asp-fonts' 8pt foot strips) is page furniture and not listed, and `layout_pages_no_boxes` names the layouts left with no box (`"<id> <name>"`: photo intros, art dividers, blanks), which a `layout_page` can still name with `slots` empty | the named layout, boxes filled by slot; compiles to a raw `layout_id` + `content` slide | unknown layout / slot, wrong value shape, over-budget text (reported, never dropped silently) |
| `stencil` | `stencil` id from the template's pack + `values` by slot path (`steps[{heading, body}]`); `show_stencil` lists ids, slots, item counts and an example | the designer's native-shape slide; slots checked for fit and contrast | refused on a bad slot or item count |
| `big_statement` | `statement` ≤220 + `context` ≤140 (a plain line under it, not an attribution) + optional `image`; a template layout bound to the kind (`layout_hints` `kind` + `slots`, or a hint-less layout named and shaped like one; a layout with no title placeholder takes only a titleless slide) takes the slide it fits, else a plain statement block | `SEMANTIC_LAYOUT_ROUTE` only if it stays on the pattern | bullets |
| `photo_grid` | 2–4 `items[{image, heading, body?}]`; a bound layout holding exactly that many takes it, else a row of pictures over captions | `SEMANTIC_IMAGE_MISSING` for an item without a picture | bullets |
| `panel_bars` | 2–6 shared `categories` × 2–5 `panels[] {title ≤40, values, unit ≤30, suffix ≤8, delta ≤10}`: a native bar per category in every panel, each panel scaled to its own maximum (different units are fine), a `delta` pill under the panel | `SEMANTIC_PATTERN_DEGRADED` for a panel whose values do not match the categories, a negative value or a count outside the range | one bullet per panel keeping every value |
| `raw_json2pptx` | a raw slide verbatim: a `pattern`, a `compose` envelope or a `shape_grid` | the escape hatch for raw-only patterns and the svggen / native diagrams | — |

Additional kinds use measured fit refusals rather than degrading to bullets.

| Kind | Content contract | Pattern | Fit behavior |
|---|---|---|---|
| `raci` | `roles` 2–9 and `activities` 3–10 `{activity, scores}`; each score R/A/C/I/-, R/A (combined) or blank (a score list shorter than `roles` leaves the last roles blank) (an en or em dash is read as blank; drawn as –), at most one A per row (none is a SEMANTIC_DENSITY warning, no owner invented); caption-size legend of the letters in use (`legend: false` drops it). | `raci-matrix` | Measured fit refusal; preserve required content |
| `status_board` | `columns` 1–5, `rows` 3–10 `{workstream, statuses, value?, emphasis?, trend?, comment?}`; red/amber/green per column (`grey` = not assessed), trend up/flat/down; `status_labels` puts a word beside each dot, `value_header` adds a plain value column (`value_headers` + `rows[].values`, up to three), `first_header` / `comment_header` rename Workstream / Comment, `emphasis` tints a (breached) row. Used status inks require contrast; optional `rag_colors`; a caption-size legend names the ratings and trend arrows in use (none for worded ratings without a trend; `legend: false` drops it). | `status-board` | Measured fit refusal; preserve required content |
| `checklist` | `items` 3–10 `{label, state?: done\|open\|blocked, detail?}`; a state has text and a symbol (`state_labels` renames the words, `show_state_words: false` drops them), no state draws a plain marker and no status text. | `checklist` | Measured fit refusal; preserve required content |
| `prose_2col` | Exactly two `columns`, each `{heading?, paragraphs}` with 1–4 paragraphs; running prose rather than bullet fragments. | `prose-2col` | Measured fit refusal; preserve required content |
| `ipo_flow` | Exactly three `boxes` `{heading, bullets}`; 2–5 bullets per input/process/output box. | `ipo-flow` | Measured fit refusal; preserve required content |
| `three_horizons` | Exactly three `horizons` `{title, timeframe, items}`; 1–4 initiatives per band. | `three-horizons` | Measured fit refusal; preserve required content |
| `sources` | `entries` 4–16 `{text, url?}`; numbered appendix references, set at 14pt, or 12pt for a long list. | `sources-list` | Measured fit refusal; preserve required content |
| `timeline_vertical` | `stops` 3–8 `{date, title, detail?}`; optional `alternating`, `highlight`. A timeline region also accepts `orientation: vertical` with 3–7 dated milestones and no ranges. | `timeline-vertical` | Measured fit refusal; preserve required content |
| `maturity` | `rows` 3–8 `{label ≤60, current 1–5, target? 1–5}`, optional `levels` (five names ≤16 chars) | `maturity-ladder` | Measured fit refusal; preserve required content |
| `maturity_stages` | `stages` 3–6 `{label ≤40, description ≤180, metric? ≤8, current?}`; a staircase of solid steps, `metric` ("~40%") set big in the numeral's place, "We are here" over the `current` step. | `journey-maturity-model` | Measured fit warnings; preserve required content |
| `iceberg` | `visible` 1–4 and `hidden` 2–7 `{label ≤60, detail? ≤140}`, `visible_label`, `hidden_label`, `hidden_share` 1–99 (written in the mass); a small tip above the waterline, a larger mass below it, a leader from each callout to the ice. | `iceberg` | Measured fit refusal; preserve required content |
| `layer_flow` | `layers` 2–5 `{label ≤32, rows 1–4 {name? ≤40, text ≤150} or text ≤170}`, optional `lead` `{label ≤30, items 1–4 ≤90}`; stacked blocks with a down arrow from each to the next, the last block in the accent, the lead a pentagon pointing into the stack. | `layer-flow` | Measured fit refusal; preserve required content |
| `share_bars` | `bars` 3–8 `{label, value, callout?}`, optional `unit`, `highlight`; bar length is value over the largest, one callout per bar. | `horizontal-bar-with-callouts` | Measured fit warnings; preserve required content |
| `spectrum` | `left_label`, `right_label`, 2–6 `markers` `{label, position?}`; position 0–1 on every marker or on none (none spaces them evenly in the order written: an ordinal scale), optional highlight. | `spectrum` | Measured fit refusal; preserve required content |
| `issue_tree` | `nodes` 3–15 `{id, parent?, label, edge?, status?, value?}`; one or more roots, parent before child, 2–4 levels; branch label on the connector; status confirmed/rejected/open is written as a word. | `issue-tree` | Measured fit refusal; preserve required content |
| `decision_tree` | Same explicit node contract, 2–4 levels, labelled branches and optional outcome value; a layout that does not fit names the node. | `decision-tree` | Measured fit refusal; preserve required content |
| `stakeholder_map` | `points` 2–12 `{label, x, y, size?, status?}`, x/y 0–100, size 1–40; supporter/neutral/sceptical/blocker status (sceptical is an amber diamond, the others circles) and a compact used-status legend; `x_axis_label`, `y_axis_label`; `quadrant_labels` (4, clockwise from top left; default Keep satisfied / Manage closely / Keep informed / Monitor, dropped only when the points leave no room). | `stakeholder-map` | Measured fit refusal; preserve required content |
| `bullet_chart` | `rows` 3–8 `{label, actual, target, unit?}`; finite nonnegative actual, positive target; actual bar and target tick on a shared row scale. | `progress-list` | Measured fit refusal; preserve required content |
| `image_hero` | `image` with exactly one path/url, `headline` ≤160, optional eyebrow; only the headline is drawn (the slide `title` is filed in the speaker notes when it differs); `band: top\|bottom\|left` (default bottom). Full-slide image with native dark scrim and readable white text. Optional `takeaway` / `source` (≤200 each) stay inside the band; photo-overlapping automatic footer chrome is suppressed. The deck-level `meta.source` / `source` default is not stamped on the photo. On the raw path, slide source and takeaway route into the same band; use `values.takeaway` instead of an external pattern callout. Use sparingly for opening or transitions. | `image-hero` | Measured fit refusal; preserve required content |
| `fishbone` | `effect`, `categories`; Cause-and-effect analysis with 2–6 named cause categories | `fishbone-framework` | Measured fit refusal; preserve required content |
| `heatmap` | `row_labels`, `col_labels`, `values` (+ `direction`, `column_directions`, `scale`, `highlight_rows`, `decimals`); Labeled rectangular numeric heatmap with at most 8 rows and columns | `numeric-heatmap` | Measured fit refusal; preserve required content |
| `nine_box_talent` | `employees`; Talent portfolio with explicit low/medium/high performance and potential | `talent-nine-box` | Measured fit refusal; preserve required content |
| `pestel` | `political`, `economic`, `social`, `technological`, `environmental`, `legal`; All six PESTEL dimensions with 1–5 explicit implications each | `pestel-framework` | Measured fit refusal; preserve required content |
| `pyramid` | `tiers`; Stacked trapezoid hierarchy (3-5 tiers); a tier written `Label: description` whose description does not fit inside keeps the label in the tier and sets the description beside it | `pyramid` | Measured fit refusal; preserve required content |
| `value_chain` | `steps`; Horizontal value chain: equal-width step columns each with a label box on top and a description below; supports per-step highlight | `value-chain` | Measured fit refusal; preserve required content |
| `venn` | `circles`, `overlap?`; Two or three overlapping sets with explicit item lists | `venn-framework` | Measured fit refusal; preserve required content |

The consulting additions are listed with contracts and selection guidance in
[Consulting visual additions](consulting-visual-additions.md): RACI, status
boards, prose, IPO, three horizons, sources, checklists, vertical timelines,
spectra, issue/decision trees, bullet progress, image heroes and seven
framework hosts. Live `list_slide_kinds` examples remain authoritative.

Three kinds that are easy to miss and change a deck's quality: `agenda`
(a real contents page with the current section marked — use it on 12+ slide
decks instead of hand-numbered bullets), `decision` with two detailed options
(a pair of cards is the cleanest "A or B" slide), and `process` steps with
`type: decision` (the one branching flow the engine draws).

```yaml
meta:
  title: Catalog examples
  template: midnight-blue
  date: October 2026
  source: Illustrative
slides:
  - kind: agenda
    title: Three questions, one decision
    current: 2
    sections:
      - {title: Where the cost went, subtitle: "The EUR 7.0M EBITDA walk, 2023 to 2025"}
      - {title: What holds and what does not, subtitle: "Price durability, volume, raw materials"}
      - {title: The bid we recommend, subtitle: "Scope, price and the conditions"}
  - kind: decision
    title: Co-delivery is the only option that transfers capability inside the deadline
    options:
      - label: Advisory only
        detail: EUR 0.9M. Bank staff deliver; the regulator's June 2027 date is at risk if hiring slips.
      - label: Co-delivery
        detail: EUR 2.1M. Joint team from day one; 16 FTE hired into the second line by March 2027.
        recommended: true
    recommendation: Approve co-delivery at EUR 2.1M and the hiring plan behind it.
  - kind: process
    title: Every change passes one risk gate before release
    steps:
      - Request
      - Impact assessment
      - {label: "Risk above appetite?", type: decision}
      - Approve
      - Release
      - Post-release check
    takeaway: The gate is the only step that can send a change back.
  - kind: pillars
    title: Four pillars take risk governance from "needs improvement" to effective
    objective: Risk governance rated effective by June 2027
    beam: One integrated risk report to the board, monthly
    pillars:
      - {title: Appetite, body: [Cascaded to BU limits, KRIs with owners]}
      - {title: Controls, body: [Independent testing, Quarterly attestation]}
      - {title: Second line, body: [44 FTE, Challenge recorded]}
      - {title: Data, body: [One loss database, Incident taxonomy]}
    foundation:
      - 1,200 control owners trained by June 2027
      - [People, Platform, Policies]
    takeaway: The beam is the deliverable the board sees every month.
```

Decks of six slides or more need an `executive_summary`; these catalog
snippets stay short on purpose.

```yaml
meta:
  title: Catalog examples (continued)
  template: midnight-blue
  date: October 2026
  source: Illustrative
slides:
  - kind: bridge
    title: EUR 6.5M of the EUR 7.0M EBITDA gain since 2023 is price
    unit: EUR M
    caption: 2023 to 2025
    columns:
      - {label: EBITDA 2023, type: total, value: 24.0}
      - {label: Price, type: delta, value: 6.5}
      - {label: Volume, type: delta, value: 3.2}
      - {label: Raw material, type: delta, value: -4.1}
      - {label: Opex, type: delta, value: 1.4}
      - {label: EBITDA 2025, type: total, value: 31.0}
    takeaway: If half the price gain unwinds, run-rate EBITDA falls by about EUR 3M.
  - kind: chart_insight
    title: Compute is 48% of run cost, so FinOps guardrails protect the saving
    chart:
      type: donut
      title: Run cost by component (%)
      data:
        categories: [Compute, Storage, Licences, Support, Network]
        values: [48, 21, 17, 9, 5]
        highlight: [Compute]
    insight: Every 10% of idle compute removed is EUR 150k a year.
    insights:
      - Compute scales with the load window; the 1.5 h target halves it
      - Licences are fixed until the 2028 renewal
  - kind: timeline
    title: Two of three clearers migrated; the third has eleven months
    milestones:
      - {label: Mandate published, date: Mar 2024}
      - {label: Wave 1 live, date: Jun 2025, body: Two clearers migrated}
      - {label: Wave 2, date: Nov 2025, end_date: Jun 2026, body: Third clearer and the custody book}
      - {label: Deadline, date: May 2027}
```

### Steering kinds onto a brought template (`meta.layout_map`)


Default routing (go-slide-creator-qoirm): with no `layout` and no `meta.layout_map`, a slide drawn by a pattern sits on the template's own layout when one has a title, a content zone that fits and a plain light page (the colour comes from the rendered background, never from the layout's name); the synthesized Blank + Title is the fallback. Body slides on another ground move to the same-named layout on the deck's ground. Role defaults (go-slide-creator-qslw4): a `section` takes the Section Divider, a `closing` the Closing layout, and a two-column `comparison` that fills the template's own Two Content layout takes it (a highlighted column or row keeps the pattern); one info `SEMANTIC_LAYOUT_ROUTE` (`details.route` `roles`) names a comparison, statement or quote placed this way. A `next_steps` or `decision` slide stays drawn: a Closing layout holds a title and a line, not its rows. `meta.layout_map: []` keeps the synthesized canvas. A logo the layout draws in the corner of the content zone narrows the zone before the exhibit is drawn.

Named layouts and dark covers (TPLBIND, ARTLAYOUT). `variant: dark` on a `title`, `section` or `closing` slide takes the template's dark cover, divider or closing layout, found by measurement; a template without one keeps the slide's layout and says so in a warning. A named layout binds `title`, `section` and `closing` slides by its title frame (a subtitle frame included), and a layout with no placeholders but a headline-sized text box can be named too. `plain_list`, `pillars` and the process kinds map item by item onto the layout's heading + text grids and icon rows; `team` folds `role` into the bio when the layout has no role box. A refusal says what was measured (the box, the size and the budget), not only that the layout cannot hold the slide. A table that cannot hold its rows at the readable floor continues on an automatic `(cont.)` slide with its header row repeated, and the result's `warnings` name it; a refused render writes no deck.

`examine_template` lists each layout's `kinds[]` and `unreached_layouts[]` (both lists are always present; `unreached_layouts` is empty when every content layout is reached, as on a template whose other pages are covers, title-only, blank or photo-only), and `draft_layout_map` drafts one `{kind, layout, slots}` entry per unreached layout from its box positions (pictures paired with the text nearest them; decorative one-character boxes skipped). Confirm or fix the entries and set them as `meta.layout_map`: a kind with a mapped entry uses only its mapped layouts. `slots` maps a slot of the kind (`list_slide_kinds(kinds:[k])` `layout_slots`, N from 1; the `fields` projection lists payload fields, not slots) to a box id (`list_slide_kinds(kinds:["layout_page"], template)`); omit it to derive. An unknown layout, box or slot, or a box of the wrong type, is refused with the nearest name (a slot with a dot in its name is addressed as the member, `/meta/layout_map/0/slots/item_2.image`, and `items[1].heading` is suggested as `item_2.heading`); a vertical-text layout is refused (the `layout_pages` listing marks it `vertical_text`); a name that several layouts share lists their ids; a slide the mapped layout cannot hold keeps its pattern with a `SEMANTIC_LAYOUT_ROUTE` warning. `box_shapes` (and `slot_shapes` in the `layout_page` listing) show one value shape per box type: text, bullets, picture `{path, alt}`, chart `{type, data}`, table `{headers, rows}`.

## 3. Patterns, by family

"Via" names the kind that compiles to the pattern; **raw** means the pattern
has no kind and is authored as a `raw_json2pptx` slide with the block from
`show_pattern(name)` (`recommend_visual` returns such a slide ready to run).
Counts and budgets live in the pattern's `schema` and `text_budget_guide`;
the one-line descriptions with every override are in the repository's
`CLAUDE.md` table.

**Opening, summary and closing**

| Pattern | Via | Draws |
|---|---|---|
| `exec-summary` | `executive_summary` | 3–5 bold lead-ins, each with one supporting sentence, rules between, optional bottom-line band (`overrides.takeaway_emphasis: bar \| band`) |
| `scqa-summary` | raw | Situation / Complication / Question / Answer as four tab-labelled rows, the Answer emphasised |
| `agenda`, `agenda-with-images` | `agenda` | numbered contents list; rows with an image slot per section |
| `text-sidebar` | raw | foreword page: 1–4 paragraphs + ≤6 bullets beside a tinted or accent sidebar carrying one key message (`sidebar_side`, `sidebar_style`, `sidebar_width_pct`) |
| `next-steps` | `next_steps` | numbered action rows (action / owner / date) over a "Decisions requested" band |

**Numbers**

| Pattern | Via | Draws |
|---|---|---|
| `kpi-2up` … `kpi-6up` | `kpi_snapshot` | big-number cards with caption and optional `comparator`; an open row alone on a slide grows its dividers to half the area |
| `kpi-inline` | raw, **segment only** | one content-sized KPI bar; alone on a slide it reports `SLIDE_UNDERUSED` |
| `stat-hero` | `stat` | one oversized number, label, context |
| `hero-detail` | raw | one dominant metric (`hero {value, label}`) over 2–4 `details[] {title, body}` cards; `values.detail_title_color: dk1` keeps the headings neutral |
| `metric-list` | raw | vertical "by the numbers": 3–7 `items[] {label, value, detail}`, right-aligned accent values, one `highlight` row, takeaway band |
| `chart-insights-split` | `chart_insight` | chart panel + insights column with optional headline number and so-what |
| `horizontal-bar-with-callouts` | `share_bars` | 3–8 ranked `bars[] {label, value, callout}` with a per-bar insight callout column (`unit`, `max_value`); the callout column drops when none is given |
| `waterfall-bridge` | `bridge` | floating delta bars with computed subtotals |

**Comparison and decision**

| Pattern | Via | Draws |
|---|---|---|
| `comparison-2col` | `comparison` (2 cols) | aligned rows under optional headers; `connectors`, `highlight_column` / `highlight_row`, `overrides.style: tiles` |
| `before-after` | raw | two states with a transition chevron: `before {header, items[]}`, `after {…}`; `overrides.style: panels`, `overrides.emphasis` |
| `before-after-compact` | raw, **segment only** | the same for brief lists, content-sized |
| `stylish-panels` | `comparison` (3–5) / `pillars` | titled columns with an accent rule and open bullets; one `highlight` column; `overrides.style: ribbon`; `pillars` with four titled items and `comparison` with four columns draw the same panels on purpose (go-slide-creator-ijhzk): one pattern, two vocabularies, pick by what the slide says (parts of a whole, or options set against each other) |
| `card-grid` | `comparison` (6–12) / `decision` (2, 7–12) | 2–12 titled cards; a short last row stays short (7 = 4 + 3); `overrides.style: filled` |
| `table-highlight` | `option_matrix` | criteria × options with Harvey balls, RAG dots or text, recommended row, decisive column, legend |
| `matrix-2x2` | `matrix_2x2` | four tinted quadrant fields with dark axis bars; `overrides.style: open \| tiles` |
| `capability-heatmap` | raw | 3–8 function columns of 1–6 activity cells filled by rating tier (2–4 tiers) with a legend; `overrides.header_fill: accent` |
| `risk-heatmap` | `risk_heatmap` | likelihood × impact grid, risks placed by band |

**Structure and frameworks**

| Pattern | Via | Draws |
|---|---|---|
| `arch-stack` | `architecture` | 3–6 tier lanes with a pentagon label tab, one block per component, side rails |
| `strategy-house` | `pillars` (+ objective + foundation) | roof, optional beam, 3–6 pillars, 1–3 foundation levels |
| `pyramid` | `pyramid` | 3–5 stacked trapezoid tiers (`cell_accent_mode` per tier) |
| `framework-grid` | raw | 2–6 dimension rows (`rows[] {label, cards[] {title, body}}`), a pentagon tab pointing into a pale band of 1–4 cards; one `highlight` row; `overrides.style: open \| tiles` |
| `bmc-canvas` | `framework: bmc` | the nine-cell Business Model Canvas |
| `labeled-rows` | raw | 2–6 rows of a keyword tab (WHAT / WHY / HOW; `label_style: tab \| tinted \| filled \| text`) beside 1–4 lines of body |
| `driver-tree` | raw | `root {label, unit}` → 2–4 `branches[] {label, unit, leaves[], annotation}` with elbow connectors |
| `value-chain` | `value_chain` | 4–10 step columns with per-step descriptions and one highlight; grows when alone |
| `concentric-rings` | `cycle` (`concentric`) | 3–5 nested rings with a side label ladder |

**Sequence and time**

| Pattern | Via | Draws |
|---|---|---|
| `process-flow` | `process` (bare labels / `type: decision`) | interlocking chevrons with numerals, diamonds for decisions, one solid step; `overrides.style: tinted \| solid`, `overrides.rows` |
| `process-flow-compact` | `process` (short labels) / raw, **segment only** | one content-sized band of arrows |
| `numbered-step-strip` | `process` (with descriptions) / `decision` (3–6) | `chevron` / `stacked-box` / `toc` styles, per-step detail, optional `icon` |
| `process-grid-2row` | raw | two parallel lanes (`lanes[]`) of 3–6 phase chevrons with `column_headers` and `outcomes` |
| `swimlane` | raw | actor lanes as pale bands, steps as pentagons in time order, arrows only on lane changes, `highlight: [lane, step]` |
| `timeline-horizontal` | `timeline` | dots, chevron or `gantt` style on a labelled axis |
| `phase-roadmap` | `roadmap` | one band of phase chevrons over date / description panels, milestones, parallel tracks |
| `roadmap-phased` | raw | workstream rows with `bars` from `start` to `end` on a shared time axis, lanes for overlaps, `milestone` markers, `current_phase` |
| `journey-maturity-model` | `maturity_stages` | ascending staircase of 3–6 stages in a tonal ladder, the `current` stage solid with a "We are here" pointer; a stage `metric` replaces its numeral |
| `layer-flow` | `layer_flow` | 2–5 stacked blocks (label tab + rows), a down arrow between blocks, optional lead column pointing into the stack |

**Loops and hubs**

| Pattern | Via | Draws |
|---|---|---|
| `cycle-ring` | `cycle` (`ring`) | 4–8 ring segments with numbered badges, labels outside; under about 450pt of width a numbered legend beside the ring |
| `cycle-nodes` | `cycle` (`nodes`) | 3–8 circles joined by curved arrows; `overrides.labels: legend \| inside`, `direction`, `arrows: none` |
| `cycle-intake` | `cycle` (`intake`) | 1–3 intake arrows feeding a loop that starts at 9 o'clock; stacks in a narrow area |
| `cycle-figure-eight` | `cycle` (`figure_eight`) | two coupled lobes; needs ≥580pt of width — refused in a side-by-side segment with `swap_pattern` → `cycle-ring` |
| `radial-hub` | `cycle` (`radial`) | solid hub + 4–8 spoke satellites; `overrides.labels: inside \| legend` |
| `state-shift-hub` | raw | central hub with 3–4 numbered today / future pairs on an arc |

**People, voice and pictures**

| Pattern | Via | Draws |
|---|---|---|
| `team-bios` | `team` | 1–8 member cards with photo or initials |
| `contact-directory` | raw | 1–4 groups of up to 24 people in rows of 3–5, headshot or initials disc + name + title |
| `dual-org-ladder` | raw | two org columns of 2–4 paired roles with a centre arrow (joint venture, engagement team); `overrides.style: lines \| tiles` |
| `pull-quote` | `quote` (1) | italic quote with attribution and optional headshot |
| `quote-cluster` | `quote` (2–8) | Two paired columns for two voices and a 2 by 2 for four, otherwise a 3-column grid of attributed quotes; `overrides.style: bubble \| tile` |
| `image-text-split` | `image_case` | photo cover-cropped beside eyebrow / heading / body / bullets / metrics |
| `icon-row` | raw | 3–5 icons over captions; `overrides.style: tile` |
| `labeled-rows` | `framework: parts` | 2–6 named parts, each a pentagon tab with the name pointing into its description; the row count follows the content |

Raw-only patterns: `before-after`, `before-after-compact`,
`capability-heatmap`, `contact-directory`, `driver-tree`, `dual-org-ladder`,
`framework-grid`, `hero-detail`, `icon-row`,
`kpi-inline`, `metric-list`,
`process-grid-2row`, `roadmap-phased`, `scqa-summary`,
`state-shift-hub`, `swimlane`, `text-sidebar`.

A raw-only pattern inside a DeckSpec:

```yaml
meta:
  title: Vendor selection
  template: warm-coral
  date: October 2026
  source: Atlas Retail RFP scoring, September 2026
slides:
  - kind: raw_json2pptx
    slide:
      slide_type: content
      layout_id: blank-title
      content:
        - placeholder_id: title
          type: text
          text_value: Vendor B leads on the two criteria that decide migration risk
      pattern:
        name: horizontal-bar-with-callouts
        values:
          unit: pts
          max_value: 100
          bars:
            - {label: Vendor B, value: 84, callout: "Strongest migration tooling; reference site live in 11 months"}
            - {label: Vendor A, value: 76, callout: "Lowest licence cost; weakest on skills availability"}
            - {label: Vendor C, value: 61, callout: "Best APIs; no regulated-industry reference in Europe"}
            - {label: Vendor D, value: 42, callout: "Lagging on security certifications"}
```

**Storing the mapping with the template.** Once confirmed, the mapping need not travel in every deck: `json2pptx onboard-template <template.pptx> --layout-map-draft draft.json` writes the draft, and `--layout-map draft.json` (after you edit it; it may also carry `never: [layout ids or names]`) checks each entry as `meta.layout_map` is checked, renders one probe slide per entry and stores only the clean ones in `<template>.layoutmap.json` beside the template, printing `stored` or `rejected` and the reason per entry (exit non-zero when nothing is stored). A deck with no `meta.layout_map` entry for a kind then uses the stored one (an authored entry wins; one info `SEMANTIC_LAYOUT_ROUTE` at `/meta` says so), `examine_template` shows `stored_layout_map`, and `list_slide_kinds(kinds:[k], template)` lists the stored layouts. A sidecar that matches neither the file hash nor the layout fingerprint (a re-save that keeps the layouts still matches) is ignored, and every route reports the review finding `TEMPLATE_LAYOUTMAP_STALE`. Format and probe rules: `docs/TEMPLATE_SPEC.md`.

### Additional native contracts

These patterns complete the catalogue. Use `show_pattern(name)` for their
closed values/overrides schemas and `expand_pattern` for actual fit.

| Pattern | Via | Draws |
|---|---|---|
| `fishbone-framework` | `fishbone` | Cause-and-effect analysis with 2–6 named cause categories |
| `kpi-3up` | `kpi_snapshot` | Three big-number KPI cards with short captions |
| `kpi-4up` | `kpi_snapshot` | Four big-number KPI cards with short captions |
| `kpi-5up` | `kpi_snapshot` | Five big-number KPI cards with short captions |
| `numeric-heatmap` | `heatmap` | Labeled rectangular numeric heatmap with at most 8 rows and columns |
| `pestel-framework` | `pestel` | All six PESTEL dimensions with 1–5 explicit implications each |
| `talent-nine-box` | `nine_box_talent` | Talent portfolio with explicit low/medium/high performance and potential |
| `venn-framework` | `venn` | Two or three overlapping sets with explicit item lists |

## 4. Charts and diagrams

Charts render as native SVG with a PNG fallback. Author them in a
`chart_insight`, a `chart` region, or a `diagram` compose segment, with
`{type, title, data}`:

| Comparison (Zelazny) | Types | Data shape |
|---|---|---|
| Time series, few periods | `bar`, `grouped_bar`, `stacked_bar` | `{categories, series[{name, values}]}`; `data.highlight` names the bar(s) or series the title argues (default: the last period); `data.orientation: horizontal` for ranked items |
| Time series, many points | `line`, `area`, `stacked_area` (`data.as_area` draws an area series as bars) | same; markers drop past 12 points |
| One measure, 2–6 groups, same periods | `small_multiples` | same; one panel per series on a shared y domain (`data.y_scale: independent` opts out) |
| Component of a whole | `pie`, `donut` (≤6 slices; `group_small_below_pct` folds the tail), `treemap` | `{categories, values}` |
| Correlation | `scatter`, `bubble` | `{points[{x, y, size, label}]}` |
| A walk between totals | `waterfall` | `{points[{label, value, type: total \| increase \| decrease \| subtotal}]}`; totals checked to 0.5% |
| Stages, funnels, gauges | `funnel` (`steps`), `gauge` (`bullet` style), `radar` | per type; funnel `data.highlight` takes stage names or zero-based indices: selected stages use the primary fill, the rest neutral; see `chart_capabilities` |
| Variable-width composition, mixed bar/line, mirrored bars | `mekko_chart`, `combo_chart`, `butterfly_chart` | [Consulting chart contracts](consulting-visual-additions.md#three-chart-contracts); labels remain at 12pt or refuse. |

Grouped bars stagger close value labels and bold highlighted values. Series
highlights select the series palette; a category-name highlight bolds that
category's values while preserving the series colours and legend. If labels
cannot fit the frame without collisions, `diagram.region_overflow` asks for
fewer series or categories, a split chart, or a larger frame. Annotation
callouts move their text and leaders clear of existing labels; reference
labels reserve space first, regardless of input order. A callout that cannot
fit reports the same refusal: shorten it, reduce annotations, or enlarge the
frame.

Diagrams: svggen `timeline`, `venn`, `org_chart`, `gantt`, `matrix_2x2`,
`fishbone`; native OOXML `process_flow`, `pyramid`, `swot`,
`porters_five_forces`, `house_diagram`, `business_model_canvas`,
`value_chain`, `nine_box_talent`, `kpi_dashboard`
(`metrics[].good_direction`), `heatmap`, `pestel`, `panel_layout`,
`icon_columns`, `icon_rows`, `stat_cards`. All 21 render inside a compose
segment or a grid cell as well as alone. Where a kind or pattern draws the
same family (`framework`, `pillars`, `matrix_2x2`, `cycle`, `org`), prefer it:
it is validated field by field and patched by path.

## 5. Chrome, emphasis and reading scale

- `meta.accent_strategy`: `primary` (one accent throughout, the default),
  `rotate` (accent steps per slide), `section-keyed` (one accent per chapter).
  Within a slide, emphasis is always one thing: a `highlight` phase, bar,
  row, column or option; grid patterns take `cell_accent_mode: uniform |
  alternate | progressive`.
- `meta.viewing_mode`: `present` (spoken over, larger type, less on a page) or
  `read` (a pre-read or leave-behind; denser, complete sentences).
- `meta.chart_output`: `picture` (the default: charts are SVG pictures) or
  `native` (bar, line and pie charts in a placeholder become editable
  PowerPoint chart parts with an embedded workbook; anything the native
  writer cannot draw stays a picture with `chart_native_fallback`). A
  `chart_insight` of such a chart lands on the template's Title + Content
  (chart alone) or Two Content (chart and insights) layout; a drawn pattern
  never holds a native chart. Real PowerPoint behaviour (repair prompt, Edit
  Data) is unverified: only python-pptx, `validatepptx` and LibreOffice have
  opened these decks.
- `meta.chrome`: `confidentiality`, `client`, `project_code`, `date`, page
  numbers, `tracker: true` (section name above every content title),
  `section_crumb: true` (section in the footer). Page numbers, the date and
  the tracker are on by default; `CHROME_TRUNCATED` reports what a narrow
  footer dropped.
- `meta.archetype` (`board_update`, `qbr`, `sales_pitch`,
  `strategy_proposal`, `project_roadmap`, `market_analysis`) sets a default
  template and whether the rhythm checks expect a synthesis slide; see
  [deck-archetypes.md](deck-archetypes.md).

## 6. Choosing a layout

Two choices stack. The slide's *content* is picked first (a kind, then a
pattern or a native form); the template's *layout* it lands on follows from
that, and an author who knows the rule can predict it and override it.

**The procedure.** State the message in one sentence. Look the sentence up in
[visual-vocabulary.md](visual-vocabulary.md) for the kind, then read that
kind's contract with `list_slide_kinds(kinds:["<kind>"], fields:["brief",
"compositions"], template:"<name>")`: the budgets measured on that template,
the compositions the `pattern:` / `layout:` override accepts, and, with a
template named, `template_layouts` (the template's own layouts the kind binds
to) and `title_only_layouts`. When two forms compete, `recommend_visual(intent,
template, preview:true)` ranks them and returns a runnable `next_tool_call`.
Then vary the deck: run `analyze_deck_rhythm` on the draft and change the kind
of a slide whose neighbours draw the same structure.

**How a template's layout is bound.** Generation resolves each canonical
`layout_id` (`title`, `content`, `two-column`, `section`, `blank`, ...) against
the template's own layouts (`layout.ResolveCanonicalLayout`), and
`json2pptx template-check` reports the same layout per role, so what a check
says is what a deck gets. Among the layouts that carry the role the choice is,
in order:

1. a layout whose metadata names the role, then the base layout before a
   declared variant, then a name that matches the role;
2. **a title above its body slots**: a title-at-bottom variant ("Title and
   Content" with the title below the content) ranks after one with the title on
   top, whatever its slot count;
3. the fewest content slots beyond the title and chrome;
4. the lowest layout number, so the choice never depends on the order of the
   files in the package.

`two-column` adds one rule: it takes a *plain pair of text columns* (a title,
at least two body panes side by side, no picture, chart or table slot). A
layout that merely has two side-by-side boxes, an agenda, a big-number or stat
row, a team grid, an image grid, a quote or a statement, is skipped while a plain
pair exists; a template with only such layouts still resolves to one of them.

**Which layout a slide scores best on** (a slide that does not pin `layout_id`):
the content decides. A plain content slide is penalised on a layout that gives
it more text columns than it fills (one paragraph on "Three Content" leaves two
thirds of the page empty) and on a layout whose widest body is under about
55% of the template's body frame when the slide carries a table or prose.
Two-column and comparison slides score full only on a plain text-column host.
Slides that address columns on purpose (`regions`, bullet groups, slots) are not
penalised for using them.

**Which layout hosts each slide.** `validate_deck_spec` and `render_deck_spec`
return `layouts[]`, one line per slide after the cover, from the same run that
renders the deck (validate predicts what render writes). `3 table: One Content`
means the table sits in that layout's own table box (editable, in the
template's frame). `4 kpi_snapshot: drawn on Blank + Title (why; try layout:
"A", "B")` means a pattern draws the content on that page; the reason is the
binder's own refusal, shortened (a body far larger than the text, a title the
layout's frame cannot hold, a takeaway beside a table: `takeaway_placement:
band` hosts it natively, state marks on a checklist, `meta.chart_output:
native` for a chart in a body), and `try layout:` names up to two layouts, each
in quotes exactly as `layout` takes it, and only when a better one exists: one
whose own boxes hold the kind, or a page to draw on when the reason says the
current layout is the problem (never when the drawn form is the better one).
They differ in their boxes and `layout` would take them (the binder is run on a copy
of the slide, fill gates included; a drawn slide may also be named onto a plain
content layout, where the pattern is drawn in the body's zone). Naming one is
the agent's choice: a layout with side artwork can collide with the exhibit, so
look at the render. A table binds to a layout's body frame when the frame spans
85% of the zone the drawn table takes (it was 95%: designer templates' own
content frames are 87-92% and the native table, a tenth shorter, reads the
same).

**Overriding.** `layout: <name>` on any kind pins a layout the kind binds (the
names are `template_layouts`); a pattern-drawn slide takes a title-only layout by
name. A template whose own layout is better than the default choice should say
so with a `layout_hints` entry (see `docs/TEMPLATE_SPEC.md`), not by renaming
layouts around the rule above.

## Additional authoring controls

Chart objects in `chart_insight` and chart regions accept `value_format` beside `type`, `title` and `data`. Use `{style: percent, input_scale: fraction, decimals: 1}` for 0.25 → 25.0%, `{style: currency, prefix: "€"}` for currency, or `{style: compact}` for short magnitudes. Value-axis ticks and data labels use the same notation. Log bar/grouped-bar charts keep reference lines and callouts; nonpositive coordinates and unsupported log trendlines produce explicit diagnostics.

Two attributed voices now use two equal `quote-cluster` columns with aligned attribution rows. One voice remains a pull quote and 3–8 keep the existing cluster. Missing names or excessive copy still report a source-mapped fallback. Automatic `card-grid` rows/columns are measured choices rather than a fixed lookup by count; explicit dimensions keep their authored arrangement.

An unreached layout is drafted or explained (go-slide-creator-wqb5j): a page of two or more pictures with no text (a trio of images, a gallery) drafts a `photo_grid` whose items carry only `item_N.image`; a title-less page with one text box (a caption page) drafts a `big_statement`. A layout holding two charts or two tables has no kind (`chart_insight` and `table` fill one box), so it gets no draft entry and `unbound_reasons` (keyed by layout name, absent when every unreached layout is drafted) says why.
