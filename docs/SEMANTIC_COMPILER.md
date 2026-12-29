# Semantic Compiler Target State

The semantic compiler is a first-class authoring layer inside `json2pptx`. It lets agents write compact YAML/JSON that describes deck intent and content, then compiles that spec to the existing raw `PresentationInput` model and renders through the normal json2pptx engine.

```text
semantic YAML/JSON
  → internal/semantic parse + validate
  → archetype defaults + rhythm policy
  → compile to raw PresentationInput + SourceMap
  → existing validation / generation / output validation
  → semantic diagnostics mapped back to source fields
```

## Why it lives in json2pptx

The compiler depends on renderer-owned knowledge: pattern schemas and exemplars, template capability analysis, deck rhythm rules, fit findings, repair fix kinds, and output validation. Host applications may provide defaults, storage, and product workflow, but they should call the json2pptx semantic surface rather than reimplementing pattern selection or shape-grid construction.

## Authoring contract

Semantic specs accept YAML and JSON:

Deck-level intent lives under `meta`; each slide is a `kind`-tagged payload whose remaining fields are the kind's content (see `list_slide_kinds` / `json2pptx semantic schema` for the per-kind fields). A larger, test-verified example lives at [examples/semantic/qbr.yaml](../examples/semantic/qbr.yaml).

```yaml
meta:
  title: Q2 Business Review
  subtitle: Momentum improving, execution risk remains
  archetype: qbr
  audience: board
  template: midnight-blue

slides:
  - kind: title
    title: Q2 Business Review
    subtitle: Momentum improving, execution risk remains
  - kind: kpi_snapshot
    title: Quarter at a glance
    takeaway: Growth recovered, but margin remains below target.
    kpis:
      - { value: "$12.4M", label: "Revenue" }
      - { value: "61%", label: "Gross margin" }
  - kind: decision
    title: Approve EMEA sales capacity
    takeaway: Add enterprise sales capacity now to convert EMEA pipeline.
    recommendation: Add four enterprise AEs in Q3.
    options:
      - label: Hold current coverage
        detail: Accept slower EMEA conversion.
      - label: Add four enterprise AEs
        detail: Hire in Q3 to convert the EMEA pipeline.
        recommended: true
```

Initial archetypes:

- `board_update`
- `qbr`
- `sales_pitch`
- `strategy_proposal`
- `project_roadmap`
- `market_analysis`

Initial slide kinds:

- `title`
- `section`
- `executive_summary`
- `kpi_snapshot`
- `chart_insight`
- `comparison`
- `option_matrix`
- `table`
- `stat`
- `timeline`
- `matrix_2x2`
- `risk_heatmap`
- `cycle`
- `framework`
- `image_case`
- `process`
- `roadmap`
- `decision`
- `next_steps`
- `closing`
- `regions`
- `stencil`
- `big_statement`
- `photo_grid`
- `panel_bars`
- `raw_json2pptx`

### Slide kind → compiled visual

Each content-bearing kind compiles to the named pattern its plan advertises (the same pattern `semantic explain` reports), so explain and compile stay in lock-step. When a payload falls outside the pattern's shape the slide **degrades** to a safe content slide (title + readable bullets — never a Go `map[...]` dump) and semantic validation emits a `SEMANTIC_DENSITY` advisory naming the count that caused the degradation. A `kpi_snapshot` additionally degrades to the bullet fallback when an individual metric value is too long for the compact KPI cards (e.g. `CHF 142.3M` exceeds the big-number budget): a value that satisfies the schema but not the rendered card is lowered to readable bullets rather than emitted as raw JSON the renderer would reject.

| Kind | Pattern | Payload | Fits the visual when |
|------|---------|---------|----------------------|
| `kpi_snapshot` | `kpi-2up`…`kpi-6up` | `kpis: [{value,label,delta?,comparator?,image?}]` | 2–6 KPIs; `value` ≤12 chars is a hard maximum — on one line five KPIs hold the full 12 digits and six about 9 on the narrowest shipped template (`list_slide_kinds` budgets measures `kpis[].value` per template and count; a longer value is `BODY_TOO_LONG` with `max_chars`); `label` ≤80 chars (past 40 it wraps in its card); `delta` and `comparator` (alias `vs`, "vs plan +4 pts") ≤40 chars each renders as its own line under the caption |
| `chart_insight` | `chart-insights-split` | `chart: {type,data,value_format?}`, `insights: [string]`, `insight?: string` | 1–6 bullets, with one scalar `insight` as the so-what callout. A usable chart with no bullets and one sentence (`insight`, else `takeaway`, at most 160 characters) is a native chart slide with that sentence as `takeaway`, set `beside` (`takeaway_placement: band` puts it under the chart), so the chart is never silently dropped and the slide is not reported `takeaway_missing`. A scalar `insight` beside a different `takeaway` keeps the pattern |
| `comparison` | `comparison-2col` | `columns: [{title, items:[string]}, …]`, `connectors?`, `highlight_column?` (`left` / `right` / a header), `highlight_row?` (0-based index or cell text) | exactly 2 columns with equal, non-empty item counts (≤10 rows); `connectors` and `highlight_column` compile to the pattern's `overrides`, `highlight_row` to `rows[i].highlight` (a row or a column, not both); on 3+ columns the three are `SEMANTIC_PATTERN_NOT_AVAILABLE` |
| `stencil` | *no pattern: a raw slide's `stencil` block (docs/STENCILS.md)* | `stencil` (id), `values?` (slot paths), `title?`, `takeaway?` | the pack lives beside the template, so slots are checked at validate / render by the fit report (`INVALID_SLIDE` for a slot the stencil lacks, `fit_overflow`, `STENCIL_LOW_CONTRAST`), not by the compiler; plan layout `blank-title`, passthrough rhythm |
| `big_statement` | a one-cell shape grid (statement in bold display type, 40pt down to 28pt by length and centred vertically, `context` as a plain 18–20pt line under it; never a pull-quote, which would read as a person's attribution) | `statement`, `context?`, `image?`, `title?`, `takeaway?` | statement ≤220 chars, context ≤140; else bullets (`SEMANTIC_PATTERN_DEGRADED`) |
| `photo_grid` | *one shape grid: a row of pictures over a row of captions* | `items: [{image, heading, body?}]`, `title?`, `takeaway?` | 2–4 items, heading ≤60 chars, body ≤160; a missing picture is a pale block and `SEMANTIC_IMAGE_MISSING` |
| `panel_bars` | *one shape grid: a label column, a heading per panel, a row per category with a native bar and value label in every panel's cell (each panel scaled to its own maximum), a pill per panel under its last row* | `categories: [string]`, `panels: [{title, values, unit?, suffix?, delta?}]`, `title?`, `takeaway?` | 2–6 categories (≤40 chars), 2–5 panels (title ≤40, unit ≤30, delta ≤10, suffix ≤8), one finite value ≥0 per category; else one bullet per panel keeping every value (`SEMANTIC_PATTERN_DEGRADED`). The bars are layers of one grid, so rows line up across panels and each bar is an editable shape |
| `stat` | `stat-hero` | `value`, `label` (+ `unit?`, `context?`, `source?`) | the number ≤20 chars, label ≤80, unit ≤10, context ≤120, source ≤80 |
| `timeline` | `timeline-horizontal` | `milestones: [{label, date?, end_date?, body?}]` | 3–10 milestones; label ≤60 chars, date ≤30, body ≤200 (8–10 milestones: label ≤40, date ≤20, no body, no `end_date`); with any `end_date` the dates must be readable as dates (`2026-03`, `Mar 2026`, `Q1 2026`, …) to be drawn to scale |
| `matrix_2x2` | `matrix-2x2` | `x_axis`, `y_axis`, `quadrants: [{header, body?}] x4` | exactly 4 headed quadrants and both axes named; header ≤80 chars, body ≤200, x axis ≤16, y axis ≤60, axis end ≤11 |
| `framework` (`bmc`) | `bmc-canvas` | `sections: {key_partners…revenue_streams}` | all 9 cells present; ≤10 items each, ≤200 chars per item |
| `risk_heatmap` | `risk-heatmap` | `items: [{name, likelihood, impact}]`, `size?` (3 or 5), `likelihood_label?`, `impact_label?`, `likelihood_levels?`, `impact_levels?` (the legend wording, `tier_labels`, is a raw-pattern field) | 1–20 risks, name ≤40 chars, every level on the grid (`low` / `medium` / `high`, 1–size, or a level label); otherwise bullets that keep each risk's two ratings |
| `cycle` | by `style`: `ring` → `cycle-ring`, `nodes` → `cycle-nodes`, `intake` → `cycle-intake`, `figure_eight` → `cycle-figure-eight`, `radial` → `radial-hub`, `concentric` → `concentric-rings` | `phases: [string \| {label, description?, highlight?, status?}]` (aliases `steps`, `items`), `style?`, `center?` (a string or `{label, sublabel?}`), `highlight?` (a phase's label or 1-based position), `intake?` (style `intake`), `left_label?`, `right_label?`, `left_count?` (style `figure_eight`) | the style's count (ring, figure_eight, radial 4–8; nodes, intake 3–8; concentric 3–5; intake steps 1–3) and the pattern's own text budgets, checked by the pattern's validator; `radial` needs `center`. Unset, `style` is `ring`, `nodes` for three phases, `intake` when `intake` steps are given. Otherwise a numbered list, with `SEMANTIC_PATTERN_DEGRADED` at the list or the over-long field. A field the style does not draw (`center` on `figure_eight` / `concentric`, `left_label` off `figure_eight`, `intake` off `intake`) is `SEMANTIC_UNKNOWN_FIELD`. Also a `regions` kind (`figure_eight` only where the region spans the slide's width) |
| `framework` (`swot`, `porters_five_forces`) | *native diagram, no pattern* | `sections: {strengths…threats}` / `{rivalry…buyers}` | all 4 / all 5 parts present |
| `image_case` | `image-text-split` | `body` or `bullets` (+ `image?` (`fit: contain` keeps a whole screenshot), `callouts?: [{label, x, y, units?}]`, `eyebrow?`, `heading?`, `metrics?`, `caption?`, `image_side?`, `image_width_pct?`) | body ≤300 chars, eyebrow ≤30, heading ≤80, ≤5 bullets ≤140 each, ≤3 metrics, ≤6 callouts with a label ≤40; `image_width_pct` 30–60 (default 45) reaches the pattern's `overrides.image_width_pct` — a wide `contain` screenshot wants 55–60 — and a value outside the range is `SEMANTIC_FIELD_TYPE` |
| `decision` | `numbered-step-strip` / `card-grid` | `options: [{label, detail?, recommended?}]`, `recommendation`, `recommended?` | 3–6 options (label ≤60 chars, detail ≤180), exactly 2 each with a detail, or 7–12 each with a detail (label ≤80, detail ≤160) |
| `next_steps` | `next-steps` | `actions: [{action, owner?, date?}]` (aliases `next_steps`, `steps`), `decisions?: [string or {title, description}]`, `decisions_label?`, `actions_label?` (an empty string hides a header), `lead?` (`actions`\|`decisions`) | 2–6 actions (action ≤90, owner ≤40, date ≤20; owner and date optional) and 0–5 decisions ≤160. Decisions lead (numbered cards, title plus a supporting line written "Title — line" or as an object, the action table beneath, actions optional) when there are decisions and at most one action, as many decisions as actions, or over three; `lead: actions` keeps the action table first. Otherwise bullets that keep owner, date and each decision. `plan_deck format:"deckspec"` closes on it; `closing` stays the plain Q&A page |
| `pillars` | `strategy-house` / `stylish-panels` / `card-grid` (6–12, or any 3–12 list with a title-only pillar, no house frame; body items joined, ≤160 chars; a bare title is a tile) | `pillars: [{title, body?: [string]}]`, `objective?`, `foundation?` (a string, or a list of levels each a string or a list of strings), `beam?`, `roof_badges?` | 3–12 pillars (a house and panels hold 3–5); a house when `objective` and `foundation` are both given: ≤3 foundation levels, ≤5 cells per split level (≤40 chars each, bands ≤140), cell counts that share a column grid with the pillars. `foundation[i]` and `foundation[i][j]` map to the same paths in the compiled `pattern.values` |
| `process` | `numbered-step-strip` / `process-flow` / `swimlane` | `steps: [{label, description?, type?, lane?}]` | 3–6 described steps (label ≤60 chars, description ≤180), or 3–8 bare / branching ones (≤80 per box at every count: 7–8 steps are drawn on two rows of four); a `lane` (alias `actor`) on every step draws a `swimlane` (2–6 lanes by first appearance, 2–8 steps, text within the pattern budget, no `type`) |
| `roadmap` | `phase-roadmap` | `phases: [{name, date_label?, description?, items?, active?, milestone?, milestone_at?}]`, `parallel_tracks?: [string]` (alias `workstreams`), `parallel_label?` | 3–6 named phases (name ≤40, date_label ≤30, description ≤160 with its items, milestone ≤60) and 0–4 parallel tracks ≤90 each (label ≤24), which compile to the pattern's `parallel_tracks` / `parallel_label` bars under the phases; past any budget the slide degrades to bullets that keep the milestones and an "In parallel: …" line, each over-long field reported at its own path |
| `regions` | *one shape grid; nested `stat-hero` / `kpi-Nup` / `timeline-horizontal` per region* | `arrangement`, `regions: [{kind, size_pct?, heading?, source?, …}]`, `gap?`, `divider?` | 2–3 regions (`columns`/`rows`), 2–3 for `main_left`/`main_right`/`main_top`/`main_bottom` (a main pane, then one side pane or a stack of two; `regions[0].size_pct` is the main pane's own share, the `size_pct` of `regions[1..]` split the side, and shares that do not sum to 100 are scaled to it (a preference, never a refusal); a wrong count points to `columns` / `rows` with `size_pct` for a two-pane split), exactly 3 (`tiles_over_panels`), or exactly 4 (`quad`/`main_left_3`/`main_top_3`); each share 15–85%. Region kinds: `chart`, `stat`, `kpis` (2–4), `table` (≤4×5, positive relative `column_widths`; up to 6 columns in a full-width region — a `rows` arrangement or the main band of `main_top` / `main_bottom` — and up to 9 lines, header included, in a full-height one — a `columns` arrangement or the main column of `main_left` / `main_right`), `timeline` (3–7; a milestone with no label or a non-string value is an error at its path, never dropped at render: as for `roadmap` phases, a list under `milestone` is `SEMANTIC_FIELD_TYPE`), `image`, `text`, `cycle` (3–8 phases depending on style), `process` (3–6 steps, label ≤40 and description ≤80), and the exhibits of three slide kinds, each compiled to the pattern its slide kind uses and refused (no bullet degrade) when the pattern cannot draw it: `option_matrix` (`criteria`, `options`, `scale?`, `recommended?`, `decisive_criterion?`; `table-highlight`), `risk_heatmap` (`items`, `size?`, axis labels and levels; `risk-heatmap`) and `bridge` (`columns`, `unit?`, `caption?`; `waterfall-bridge`), so an exhibit and its evidence share one slide (go-slide-creator-qt3n6). `gap` is a finite nonnegative point value; `divider` adds decorative pane rules. No degrade: a region outside its budget is an error at `slides[i].regions[k]`. A `kpis` region renders through `kpi-Nup` like `kpi_snapshot` (an open strip for plain value + label metrics), steps its type down to fit its share (40/14 → 28/12 → 24/12pt), and when even that does not fit is refused with an error `fit_overflow` at `slides[i].regions[k]` from both `validate_deck_spec` and `render_deck_spec`. The compiled grid and the grids nested in it carry `source: "compiler:regions"`, so their heading rows, gaps and unsized text follow the canvas on a larger slide like a pattern's (12 → 13, 14 → 15pt on a 14.7in-wide slide); the stamp waives no design-mode rule and a `raw_json2pptx` grid has none. The stack of a `main_left` / `main_right` arrangement carries `source: "compiler:regions-stack"`: when the engine expands it, a `text` region stacked with a pattern region (`stat`, `kpis`, `timeline`) or a `chart` region (which takes the text's slack, never under 45% of the stack) is measured in its real column and takes the height the writer needs to store it unshrunk (plus 4pt), and the pattern region takes the rest of the main region's extent — a `stat` grows its figure to that cell and is centred in it. Short text therefore leaves no blank band under its bullets; text that needs more than its share takes it from the pattern region only while the text is then readable and the pattern still fits what is left (never under 35% for a stat, 30% for `kpis`, 45% for a timeline, +10% under a heading; an authored smaller share is kept), otherwise the split stays as authored and the finding names the text (go-slide-creator-18dqh). In a `columns` arrangement that holds a `cycle` region, a region only as tall as its content is centred on the ring's centre line instead of hanging from the top of its column: a `text` region as one text block (heading first), a `kpis` / `stat` / `timeline` region by its pattern's `vertical_align: "center"`, and one under a `heading` — or a `table` — as a centred nested grid of the heading row and a content row capped at the visual's band (110 / 150 / 130pt, a table 34pt per line); a `chart` or an `image` fills the column (go-slide-creator-7q1yc, go-slide-creator-n3q0o). In `main_left` / `main_right` led by a `cycle` region the same placement uses `bottom` for the upper region of the stack and `top` for the lower one, so the two meet at the stack's seam beside the ring, and the stack carries no `compiler:regions-stack` stamp (the re-split would move the seam to the column's foot; go-slide-creator-tgfdn) |

`option_matrix` compiles to `table-highlight` within its 2–6 × 2–6 bounds and to a scored bullet list outside them. `table` compiles to a native table content block styled by the template's own table style (a layout, not a pattern), and to bullets when there is no header row. `comparison` compiles to `comparison-2col` for a balanced pair, `stylish-panels` for 3–5 columns (each a titled panel with its own bullets), `card-grid` for 2–5 columns those cannot hold and for 6–12 columns whose items join to at most 160 characters (the pattern arranges the cards from their count — 7 as 4 + 3 — so an odd count is not a fallback), and bullets beyond that. `executive_summary` compiles to the `exec-summary` pattern at 3–5 points and to a plain content slide (bullets) otherwise; its plan advertises the pattern only when the payload will actually reach it. `architecture` compiles to `arch-stack` for 3–6 tiers that fit the pattern's label/detail/rail budgets, and to a bullet list carrying every word outside them (never a truncation, and never a blocking maxLength). A tier's `items` pass through as the pattern's `components` — one block each inside the tier band — when there are 1–12 of them, each within 40 characters; a longer list, or one with an over-long name, is joined into the tier's one-line `description` as before, and an explicit `description` always wins over `items` (go-slide-creator-6h1fy). `stat` compiles to `stat-hero` — one number, the words beneath it, and optionally a context line and a source — and to a content slide carrying every word past any of those budgets; its `label` defaults to the slide title, since an author who wrote only a title meant it as the words under the number, and its `source` is left to the slide's attribution band rather than repeated as a bullet. `timeline` compiles to `timeline-horizontal` for 3–7 dated milestones and to a dated bullet list outside them; a payload where any milestone carries an `end_date` is compiled with `style: gantt`, because the pattern rejects an end date in any other style and a milestone that spans a period is a bar rather than a dot. The gantt places every milestone on a shared, labelled time axis: a range is a bar from the start of `date` to the end of `end_date`, a milestone without `end_date` is a diamond marker at its date, and a value that is not a date (`"Autumn"`) gets no bar and reports `TIMELINE_DATE_UNPARSEABLE` at the slide's milestones (go-slide-creator-o34er; it used to draw one identical full-width bar per milestone). `roadmap` keeps `phase-roadmap`: phases with workstreams are a different slide from dates on a line. `matrix_2x2` compiles to `matrix-2x2` when it has four headed quadrants and two named axes, and to a bullet list otherwise — one that names each quadrant's position and both axes with their ends, because a quadrant stripped of where it sits on the axes has lost the point of the slide. Its `quadrants` list is read clockwise from the top left. `framework` is the one kind that reaches a native diagram: `bmc` compiles to the `bmc-canvas` pattern, while `swot` and `porters_five_forces` compile to the native OOXML diagram of that name in a one-cell shape grid on `blank-title` — so their plan advertises a layout only, which is what compile emits. All three degrade to bullets grouped under each part's own heading when a part is missing: a SWOT without its threats is not a SWOT, and an empty quadrant reads as a rendering bug rather than as missing content. `image_case` compiles to `image-text-split` — a picture beside the story and up to three result metrics — and to a content slide past the column's budgets, where the caption or the image's alt text stands in for the picture that cannot come with it. A picture with nothing said about it is a plain image slide rather than a case study, and is refused by the kind and by the pattern alike. `process` compiles to `numbered-step-strip` when its steps carry descriptions — a bold label over its own detail line — and to `process-flow` when they are bare labels or the process branches (`type: decision`), which is what the diamonds are for. The two used to be one path: the description was concatenated onto the label and centred in a flow box at ~9pt reversed out of solid accent (go-slide-creator-61up). `decision` compiles to `numbered-step-strip` (stacked-box) for 3–6 options to a two-card `card-grid` for exactly two that each carry a detail, and to a `card-grid` the pattern arranges from the count for 7–12 that each carry a detail (label ≤80, detail ≤160), with the `recommendation` in the pattern's callout band beneath them; outside those it keeps the content slide it has always produced — the recommendation as a lead-in over option bullets. The ask is the slide a board deck exists for, and it used to be the plainest page in it (go-slide-creator-4ndv). Structural kinds (`title`, `section`, `closing`) and the `raw_json2pptx` escape hatch carry no pattern either. The explain↔compile parity gate (`internal/semantic.TestExplainCompileParity`) asserts every kind's advertised pattern equals the one compile emits.

**Takeaways are optional and placed (go-slide-creator-7m8fu).** No kind requires a `takeaway`: the action title carries the point, and a takeaway is for the "so what" the title does not already say (`SEMANTIC_TAKEAWAY_REQUIRED` was removed). Every kind that takes a `takeaway` also takes `takeaway_placement`:

| Placement | Drawn as | Available on |
|---|---|---|
| `band` | the line under the content: accent bar + 14pt bold text | every kind; the default except on `chart_insight` |
| `beside` | one 5% tinted panel right of the exhibit, spanning the exhibit's painted height (top to bottom edge; no shorter than its text) with the 16-18pt text centred in it; the exhibit keeps 72% of the content width. On `chart_insight` the takeaway becomes the lead line of the insights panel (`chart-insights-split` `so_what` with `overrides.so_what_lead`), above the insights, with no band (with no insights the chart is native and takes the same full-height panel) | `chart_insight` (default), `table` (≤5 columns), `bridge` (≤7 columns), `kpi_snapshot` (≤4), `comparison` (≤3 columns), `option_matrix` (≤4 criteria), `process` / `timeline` (≤5), `pillars` (≤4), `matrix_2x2`, `risk_heatmap`, `architecture`, `org` |
| `annotation` | an emphasised callout on the chart, with a leader to one data point; the callout is wrapped inside the plot and kept off the bars, series lines and value labels | `chart_insight` with an upright `bar` / `grouped_bar` / `line` chart |

`takeaway_anchor` names the data point of an `annotation`: a category label, or `{category, series}`. Unset, it is the highlighted category, else the last one, on the highlighted (else first) series. The takeaway is at most 90 characters as an annotation and 120 beside an exhibit. A placement that does not fit is not an error: the slide takes the next one (`annotation` → `beside` → `band`) and `SEMANTIC_TAKEAWAY_PLACEMENT_FALLBACK` (info, `details {requested, used, reason}`) says so; the default `beside` of a `chart_insight` gives way silently (a distinct `insight` already holds the panel's callout, or the insights and the takeaway together pass 300 characters). An unknown value, or `annotation` on a slide with no chart that takes one, is the error `SEMANTIC_TAKEAWAY_PLACEMENT` with `fix.params {allowed, did_you_mean}`. One note per deck, `SEMANTIC_TAKEAWAY_REPETITIVE` (info), fires when more than half of at least four content slides end in the band, or a takeaway shares three quarters of its words with its title. On the raw layer `beside` is the slide field `takeaway_placement: "beside"` (the chrome frame then reports `takeaway_beside: true`; a panel under 130pt or text over 7 lines falls back to the band with the fit finding `takeaway_beside_no_fit`), and an annotation is a chart `data.annotations[]` callout with `emphasis: true`.

For `executive_summary` and visual `decision` slides, the bottom-line or recommendation callout is the slide's conclusion. A slide carries one conclusion band (go-slide-creator-zvu7c): when the exec-summary pattern or a numbered-option / paired-card decision visual renders, a `takeaway` written beside `bottom_line` / `recommendation` is moved to the speaker notes (`Takeaway: …`, after any authored `notes`) instead of stacking a second near-duplicate band, and validation emits `SEMANTIC_DUPLICATE_CALLOUT` — "repeats" for near-duplicate wording, "moved to the speaker notes" for a distinct one. If the executive-summary bottom line alone exceeds its 160-character pattern budget, the slide degrades to bullets with the bottom line and takeaway both retained.

Layouts (go-slide-creator-ngbnf, go-slide-creator-maq6l): `table`, `org` and the `framework` kind's SWOT / five-forces diagrams host their native table / org chart / framework shapes in a one-cell shape grid on `blank-title`, the layout every pattern kind uses, so the title keeps one position and size across the deck (`TestDeckSpecContentKindsShareTitleGeometry` asserts one layout and one title xfrm per deck on midnight-blue and p-style). A plain `closing` (no bullets) compiles to the template's own `closing` layout rather than the cover; a closing title over 40 characters emits the advisory `SEMANTIC_DENSITY` (a template-blind length; the measured budget for a template is `list_slide_kinds` `budgets`). An `agenda` with subtitles stays the numbered `agenda` pattern (`values.subtitles`) with the `current` section highlighted; `agenda-with-images` is used only on request or for a subtitle over 120 characters. An `image_case` with no `image` / `photo` / `screenshot` emits `SEMANTIC_IMAGE_MISSING` even with `image_label` / `placeholder`. Draft rendering draws a placeholder under warn/off; the finding blocks delivery readiness until an image is supplied or a text-only kind is used.

An `agenda`'s `title` is optional: without one the slide renders the default title "Agenda" (the title a structure-mode deck's generated agenda carries) and raises no `MISSING_TITLE` (go-slide-creator-y81vn). Render diagnostics always carry a `semantic_path`: a slide-level finding with no source link names the slide (`slides[2]`, or its structure-mode locator), and `MISSING_TITLE` names the field to write (`slides[2].title`); only a deck-level finding has none.

A roadmap phase's `items[]` render as native bullets under its description, not one ` · `-joined paragraph (the bullet fallback still joins them onto the phase's line). An `option_matrix` whose `recommended` option sums below another option on its Harvey or RAG scale emits the advisory `SEMANTIC_RECOMMENDATION_OUTSCORED`, unless the recommendation wins or ties the `decisive_criterion`. `SEMANTIC_RHYTHM_SECTIONING` counts body slides only (cover, agenda, closing excluded) and fires above 12, so a 12- or 13-slide proposal whose brief dictated its slides is one chapter (it was 10, `plan_deck`'s default `slide_budget`; `go-slide-creator-th6o9`). An explicit `meta.chrome.tracker: false` declines chapters at any length: the parser records it (`ChromeSpec.TrackerDeclined`), because a plain `false` is otherwise indistinguishable from an absent key. `SEMANTIC_RHYTHM_DENSITY` names its run in the message and `evidence.run`, and the slide to break it in front of in `evidence.insert_before` (the run's third slide): insert a section divider or a lighter slide there.

**Layout-native kinds (go-slide-creator-w5h5k).** A template can bind a layout to a kind in its `layout_hints` (`kind` plus `slots`; see docs/TEMPLATE_SPEC.md, "Binding a kind to a layout"). The compiler does not see the template: every slide compiles to its pattern, and the render step, which has loaded the template's metadata, calls `semantic.BindKindLayouts` to recompile the slides whose kind the template binds onto the first bound layout that fits (`team`, `stat`, `quote`, `kpi_snapshot`, `image_case`, `big_statement`, `photo_grid`, `title`, `closing`, `chart_insight`, `table`, `comparison`, `executive_summary`; the last two on `columns` layouts). A layout fits when it has a slot for every field the slide carries (a field with no slot would be dropped, so the slide keeps its pattern, unless it folds: a `title` slide's `subtitle` becomes its eyebrow line, an `image_case`'s `metrics`, `bullets` and `caption` go into its `body` slot), exactly as many indexed entries as the slide has, and room (`max_chars`) for every text. A layout one field short leaves the slide on its pattern, and `SEMANTIC_LAYOUT_ROUTE` is then a warning whose `details.drop_fields` names the fields to drop. A `layout` override that names a bound layout (hint key, alias or display name) asks for that layout. A slide with a `pattern` override, or claimed by `meta.required_layouts`, keeps what it has. A `layout` override that names one of the template's own title-only layouts (display name or id) on a pattern-drawn slide draws the pattern on that layout (`semantic.BindNamedLayouts`, `SEMANTIC_LAYOUT_ROUTE` info); a layout with content placeholders is refused with a warning. Implicit (hint-less) layouts are taken from the primary master only, so a deck stays on one master family. The synthesized `Blank + Title` layout is cloned from the best content layout (its background, logo and accent shapes, content placeholders removed), so a designer template's brand shows on pattern-drawn slides. A slide of a bindable kind that stays on its pattern gets `SEMANTIC_LAYOUT_ROUTE` (`details.route` `pattern` with `reason`); a clean bind on a layout raises nothing (the author cannot act on it); a template that binds no kinds is untouched, byte for byte.

**Visual families.** Monotony runs are counted over `visual_family`: `structural`, `text`, `kpi`, `chart`, `comparison`, `process`, `timeline`, `table`, `cards`, `list`, `raw`. `table` (the `table` kind and a `regions` slide led by a table), `cards` (`team`) and `list` (`next_steps`) used to be `text`, so two tables, the team grid and the closer read as four text slides.

**Continued exhibits are one unit.** Slides whose titles mark them as parts of one exhibit — `Savings by lever (1/2)` and `(2/2)`, `[2 of 3]`, or a trailing `(cont.)` — count once in `SEMANTIC_RHYTHM_MONOTONY`, so splitting a table as `SEMANTIC_DENSITY` advises does not create a run; the monotony message now names the run (`slides[4] to slides[6]`). A slide sitting between two parts (up to three slides apart; typically a `section` divider added to break a run) is reported at that slide as the warning `SEMANTIC_RHYTHM_CONTINUATION_SPLIT`: move it before the first part or after the last.

**Combined recommendations** (go-slide-creator-3hcw6). `option_matrix.recommended` takes one option (name or 0-based index) or a list; the first resolved row is emitted as `table-highlight`'s `highlight_row` and the rest as `highlight_rows`, so a single value compiles byte-for-byte as before. `decision` marks options with `options[].recommended: true` or names them in a slide-level `recommended` (label, index, or list) — at least one is required, more than one is a combined recommendation. With two or more recommended options and no authored `recommendation` / `takeaway`, the band reads `Recommended: A and B` (`slides.CombinedRecommendation`), mapped back to `options` (decision) or `recommended` (option_matrix); authored wording is never replaced. An `option_matrix` whose `highlight_label` flags the rows rather than choosing them (`Breached`, `Red`, `Needs decision`: anything not reading as recommended / preferred / selected / chosen / proposed / pick / best) gets no generated band (go-slide-creator-4666k). `SEMANTIC_RECOMMENDATION_OUTSCORED` compares one recommended row only.

**Callouts on a picture** (go-slide-creator-n3j96). `image_case.callouts` compile to slide `overlays[]` of kind `callout` whose `to` is an `anchor_image` point on the pattern's picture — grid row 0, column 0, or column 1 when `image_side` is `right` — with no `from`: the engine places each label beside its target inside the picture's frame and resolves the picture even when a `caption` nests it one grid down. Each overlay is source-mapped to `slides[i].callouts[j]`, in dotted and JSON Pointer form, so `OVERLAY_TARGET_CROPPED` lands on the authored callout. The content and two-column fallbacks cannot anchor to a picture and keep the labels as bullets. `recommend_visual` answers a callout intent ("screenshot with callouts", "annotated screenshot") with `image_case` first, and its `next_tool_call` recipe carries `callouts` on a sample screenshot the server writes to `<tmp>/json2pptx-samples/` (callouts need a real picture; replace `image.path` with yours). A `regions` image region draws no callouts: `callouts` there is refused (`SEMANTIC_UNKNOWN_FIELD`) with a pointer to `image_case`.

**Text budgets** (go-slide-creator-iubjb). `internal/semantic/slides/budgets.go` is the table of fixed per-field budgets, built from the constants the compilers enforce (`semantic.KindFieldBudgets`). `list_slide_kinds` returns it per kind as `budgets[]` (`basis: "fixed"`) when `template` or `fields: ["budgets"]` is requested, ahead of the `measured` budgets for `title`, `subtitle` and `takeaway`: the title placeholders of the layout a kind renders on (cover, section, closing, and the tighter of One Content and Blank + Title for everything else — the numbers `examine_template` reports) and the takeaway band the takeaway fit finding measures (`takeawayBandBudget`). With no template the tightest across the embedded templates is reported, leaving out a template whose content title is a vertical rail (it states its own number with `template`); a title counts as within budget only when the wrap regime did not have to rescue it (no TITLE_OVERFLOW autofix notice). Three tests hold the statements together: `TestKindBudgetsAgreeWithSchemaDescriptions` (every fixed budget is stated in its field's schema description), `TestKindBudgetsAgreeWithFindings` (a field one character over is reported quoting that number) and `TestSlideKindBudgetsAgreeWithRenderFindings` (on every template, copy inside the measured budgets draws no title or takeaway finding, and the takeaway and stat-stack findings quote the reported budgets). `TestKindSummariesStateOnlyBudgetedLengths` keeps a summary from quoting a length the budgets do not carry.

**Example previews** (go-slide-creator-ueopl). `list_slide_kinds(kinds: [1–4], template, preview: true)` returns each named kind's `example` as an MCP image: the example wrapped in a one-slide DeckSpec, compiled and run by the function `render_deck_spec` uses (`renderSpecPreview`, `cmd/json2pptx/mcp_preview_recipe.go`), with the image cached under the slide's visible identity. `previews[]` maps each kind to its image block and carries the `content_hash` `render_deck_thumbnails(density: 72)` reports for the same spec; `TestListSlideKindsPreviewMatchesRenderDeckSpec` holds the two equal and `TestPreviewRecipesCoverEveryKind` holds every kind's example to a one-slide deck. `recommend_visual(preview: true)` does the same for each leading candidate's `next_tool_call`.

**Pattern reachability.** `internal/semantic/reach.go` maps every registered pattern to the kind that compiles to it, or to `""` when no kind does. `semantic.UnreachablePatterns()` drives SKILL.md's "Patterns DeckSpec cannot reach" table and `cmd/json2pptx.TestPatternReachCoversTheRegistry` fails the build when a newly registered pattern has no entry — so a pattern cannot ship without someone saying whether a spec author can reach it, and the published table cannot drift from the code. A kind's `compositions` (published by `list_slide_kinds`, and what `validateCompositionOverride` accepts) lists only patterns THAT kind compiles to: a cross-kind suggestion there would validate clean and then silently do nothing, which is the failure the override reporting exists to prevent, so those suggestions live in the kind's summary instead. A listed override is honoured only when the slide compiles to it: `normalizeSlide` trial-compiles the slide with `slides.Input.Override` set, every kind compiler routes `layout: content` to its native fallback and a multi-pattern kind routes a requested pattern to that pattern's compiler, and an override the payload cannot take keeps the compiler's own plan and is reported as `SEMANTIC_PATTERN_NOT_AVAILABLE` with the reason (go-slide-creator-vj549). `TestEveryListedCompositionCompilesAsReported` holds every kind's `compositions[]` to this.

**Kind lookup projections** (go-slide-creator-l6mcj, -mvdt5). `list_slide_kinds` without `kinds` is the catalogue (summary, required and typical fields; no example). `kinds:[…]` adds each named kind's example; `fields` selects detail instead: `brief` (`slideKindBrief`: each canonical field as a one-line signature, with `budgets`; under 3 KB per kind, `TestSlideKindLookupIsCompact`), `item_schema` (`semantic.KindItemSchemaCompact`: canonical fields only, each alias named once in an `aliases` annotation — top-level aliases from `RequiredAliases` and "Alias for X." fields, entry-key aliases from the `keyGroups` declarations in `payload_fields.go`; an alternative of another shape stays a field), `item_schema_full` (`semantic.KindItemSchema`, the closed contract with every alias as a property, for validators), `budgets`, `compositions`, `example`. `TestCompactItemSchemaListsEachFieldOnce` holds the compact schema's fields plus aliases equal to the expanded schema's keys, at the top level and in every list entry.

**Closed payload contract.** `internal/semantic/payload_fields.go` (`kindPayloadFields`) lists, per kind, every payload key the compiler reads — canonical names, accepted aliases, the `pattern`/`layout` composition overrides, list-entry keys, and the chart object keys (`type`, `title`, `data`). It generates the per-kind `Slide_<kind>` schema variants (`additionalProperties: false`, closed entry/chart schemas) and drives `validateUnknownFields`: any other key would be dropped silently, so validation emits `SEMANTIC_UNKNOWN_FIELD` at the exact path (`slides[i].<key>`, `slides[i].<list>[j].<key>`, `slides[i].chart.<key>`) — a blocking `error` at every strictness level (including `--strict off`), with a `rename_field` fix carrying `did_you_mean` when a known key is within a small edit distance. Chart data is checked at `slides[i].chart.data` (not the non-existent `chart.series`): a missing or series-less `data` emits a `SEMANTIC_DENSITY` advisory whose `fix` (`provide_value`) carries `path`, `expected_shape` (`{categories:[…], series:[{name, values:[…]}]}`, or `{categories, values}` for pie/donut), and an `example`. `list_slide_kinds` publishes the variant as `item_schema` plus a copy-ready `example` per kind (`kind_examples.go`; every example validates clean under strict).

The `raw_json2pptx` escape hatch is structurally validated before it is passed through (`internal/semantic.validateRawEscapeHatch`, gating both `validate` and `compile`). The `slide` payload is decoded strictly as a raw `deckinput.SlideInput`: it must be a JSON object, carry no unknown fields (`DisallowUnknownFields` — a typo'd key surfaces as a blocking `SEMANTIC_UNKNOWN_FIELD` rather than being silently dropped), set a `slide_type` or `layout_id`, and carry renderable content (`content`, `shape_grid`, `pattern`, or `compose`). The `blank` slide_type is exempt from the content requirement (a deliberate content-free canvas). Failures are hard `SEMANTIC_REQUIRED`/`SEMANTIC_UNKNOWN_FIELD` errors at `slides[i].slide`, so a malformed escape-hatch payload fails fast at validate/compile time instead of compiling to an empty slide. `swimlane` has no kind of its own and is reached this way: its arrows connect the step columns left to right, so give every step its own column (empty strings in the other lanes) or state the order in `values.flow` as `[lane, step]` pairs; lanes that share a column with no `flow` are reported as `SWIMLANE_FLOW_AMBIGUOUS` by `validate_deck_spec`'s fit findings.

## Surfaces

CLI:

```bash
json2pptx semantic validate --spec deck.yaml
json2pptx semantic validate --spec deck.yaml --template warm-coral  # measure on the template you will render on
json2pptx semantic compile --spec deck.yaml --out compiled.json
json2pptx semantic compile --spec deck.yaml --envelope          # compiled_json + diagnostics
json2pptx semantic render --spec deck.yaml --out deck.pptx
json2pptx semantic explain --spec deck.yaml
json2pptx semantic schema
```

DeckSpec accepts either flat `slides[]` or a chapter form:

```yaml
meta:
  title: Quarterly review
  required_layouts: [title, content, section, closing]
structure:
  cover: {kind: title, title: Quarterly review}
  auto_agenda: true
  sections:
    - title: Performance
      slides:
        - {kind: kpi_snapshot, title: Momentum, kpis: [{value: 42, label: Wins}], takeaway: Execution accelerated}
  closing: {kind: closing, title: Decisions}
```

Structured expansion inserts section dividers and carries source paths and
section crumbs into the compiled deck. `meta.required_layouts` is applied after
narrative planning; `semantic explain` exposes
`layout_coverage.{requested,assigned,missing}`. These are assignable canonical
layout names, not the broader feasibility labels in
`recommend_visual.template_support.required_layout` (such as `full-image` or
`grid base`).

### One finding set for validate and render

`semantic validate` and `validate_deck_spec` do not predict a render: they run
the same compiled-spec run `semantic render` / `render_deck_spec` make, into a
scratch directory that is removed, and report that run's diagnostics. For one
spec revision and one template the two tools therefore return the same findings
(code, path, severity), and `validate` is `ok` exactly when the render would be
`deterministic_ready`. `TestDeckSpecFindingParityCorpus` asserts it over the
shipped examples, every slide kind and the agent-journey decks on every shipped
template.

- **Template.** Findings are measured on a template. Precedence is the
  call's `template` (`--template`, the HTTP `?template=`) > `meta.template` >
  a `template_path` > the template a `deck_id` is bound to > the archetype
  default. The rule is the same on every DeckSpec tool — `validate_deck_spec`,
  `render_deck_spec`, `compile_deck_spec` and `explain_deck_spec`, their
  `semantic validate|render|compile|explain --template` commands and the HTTP
  compile and render endpoints (go-slide-creator-fjuhm; compile and explain
  used to let `meta.template` win). A `template` argument that differs from `meta.template` replaces
  it for that call only (go-slide-creator-ifkxs): the response's `template`
  is the argument, `template_source` is `template argument`, and `warnings[]`
  says `template argument "X" overrides meta.template "Y" for this call only`
  and how to keep it (`set meta.template to it`); only the MCP tools add the
  patch that does so — the CLI and HTTP caller edits the spec it sent
  (go-slide-creator-7kh6y). The spec and the deck's binding keep the pin,
  so the next call without the argument is back on it. `explain_deck_spec` /
  `semantic explain` name the archetype's default as `template` when nothing
  else sets one; with no archetype either there is none, and the answer says
  so in `warnings[]` (stderr on the CLI) instead of leaving the field out
  without a word. A render in that state fails with `TEMPLATE_NOT_FOUND`
  reading `no template: the spec pins none …; set meta.template or pass
  template`. The validate envelope
  echoes `template` and `template_source` (`template argument`,
  `meta.template`, `deck_id`, `archetype default`) and adds a `warnings[]`
  entry when the spec pins none. A `deck_id` is bound by the first call that
  names a template and follows `meta.template`; a later call naming a
  different template is evaluated on it for that call only (with a warning),
  so a deck's template changes only by a patch to `/meta/template`.
  `fork: true` with that patch binds the new `deck_id` to the new template and
  leaves the source deck's binding alone; `restore` follows the restored
  revision's `meta.template`.
- **Several templates in one call.** `validate_deck_spec` takes
  `templates: ["midnight-blue", "warm-coral"]` (or `["all"]`, every template
  shipped with the server; at most 16) and adds
  `template_results[{template, ok, summary, findings[]}]`: the spec's verdict
  on each, with that template's errors and warnings as
  `{code, severity, path, slide_number?, occurrences?, message}` (notes are
  counted in `summary`). The call's own findings, `template` and `deck_id`
  binding are those of the template it would have used without the argument;
  a listed name that is not a template is that entry's one
  `TEMPLATE_NOT_FOUND` finding.
- **Severity.** A finding blocks exactly when its severity is `error`
  (`blocking: true`); see
  [FIT_FINDINGS.md](FIT_FINDINGS.md#severity-and-blocking-on-the-deckspec-surfaces).
  `semantic validate` and `semantic render` exit 0 exactly when no blocking
  finding remains (render: and the deck was written), whatever
  `--output-validation` is; `ok` in the printed result agrees with the exit
  status. A deck with blocking findings is still written when generation succeeds; a refused render writes no deck.
- **Raw slides.** A `raw_json2pptx` slide's pattern values and chart / diagram
  data are checked against the contracts generation enforces, and each failure
  is reported inside the raw slide, e.g.
  `/slides/2/slide/pattern/values/current` or
  `/slides/2/slide/content/1/diagram_value/data/primary/2/highlight`.
  The pattern check is the renderer's own decoder (`deckinput.DecodePattern`),
  for the slide's `pattern` and for a pattern in a grid cell, so the code and
  the field are the ones `validate_input` gives the same slide in a raw deck:
  `invalid_shape` at `…/slide/pattern/values`, `UNKNOWN_PATTERN` at
  `…/slide/pattern/name` (or `…/slide/shape_grid/rows/R/cells/C/pattern/name`),
  `PATTERN_ERROR` at `…/slide/pattern` only for a fault of the block as a
  whole. Enum values are checked (`UNKNOWN_ENUM` at
  `…/slide/transition`), a content block the layout would drop is
  `CONTENT_DROPPED` at `…/slide/content/M`, and an asset that does not resolve
  is reported at the field that names it. The two deck-content policies apply
  to the compiled deck as they do to a raw one: a value the template owns in
  constrained mode is `design_mode_violation` at
  `…/slide/shape_grid/rows/R/cells/C/shape/fill`, and text that carries emoji
  is `no_emoji_violation` at `…/slide/content/M/text_value` (for a slide of
  another kind, at the DeckSpec field the source map traces the text to).
- **Refusals.** A refused render reports the fit findings on every slide, not
  only the first refused paragraph, and folds per-field refusals under the
  slide's capacity finding (`symptoms[]`).

### One address per finding

Every finding of `validate_deck_spec`, `render_deck_spec`, `semantic validate`
and `semantic render` is addressed in the spec the author sent:

| field | meaning |
|-------|---------|
| `path` | JSON Pointer (RFC 6901, 0-based) into the authored spec: the notation a `patch` uses. It always resolves. In the structure form it reads `/structure/sections/1/slides/0/kpis`. |
| `missing_path` | The field the finding is about when the spec does not have it (a required field, a takeaway to add). `path` is then its nearest existing parent. |
| `slide_number` | 1-based position of the slide in the rendered deck, generated agenda and dividers counted. The one index meant for a person; "slide N" in a message is this number. Absent on a deck-level finding and on an entry that spans slides. |
| `slide_id` (render), `evidence.slide_id` (validate) | The stored deck's stable slide id. |
| `debug` | Locators into the compiled deck (`raw_path`, `cell_path`, `fix_path`), for a maintainer. Nothing outside `debug` names an object the author did not write. |

These surfaces report no `semantic_path`, `raw_path`, `slide_index`, `where` or
`evidence.path`. Messages, `deterministic_blocking_reasons` and `error` name a
location by the same pointer (`BODY_TOO_LONG at /slides/1`). A finding the
source map cannot trace to a field is placed on its slide. Inside the pipeline
a path keeps the dotted form the semantic package writes
(`slides[2].kpis[0].label`); it is converted once, on the way out
(`cmd/json2pptx/semantic_paths.go`), and `TestEveryDeckSpecFindingPathResolves`
checks every emitted path against the spec that produced it. The HTTP
`POST /api/v1/semantic/validate` and `/compile` endpoints run the spec-level
check only and report it in the same form (`path`, `missing_path`,
`slide_number`, `blocking`; no `evidence.path`): the server injects the
shaping into `internal/api` as `ServerConfig.SemanticFindings`.

### Everything knowable in the first response

A spec with a blocking spec-level error (an unknown kind, a misspelled key, an
invalid `meta.archetype`, a chart series one value short) does not compile.
The tools still evaluate what the errors do not touch
(`cmd/json2pptx/semantic_salvage.go`):

- a key with a `did_you_mean` is read under the name it was meant to have, so
  what followed from its being dropped is not reported as a second cause (a
  comparison that "degrades" because its third column wrote `bulets`);
- any other unknown key is left out, as the compiler leaves it out, and a
  finding that follows from it carries `evidence.caused_by` (the key's
  pointer) and says so;
- a slide that still has an error is left out of the run, with every finding
  known about it;
- an invalid `meta` field is left out.

What remains is compiled and rendered into the scratch directory, and its
findings are reported at the authored paths. `warnings[]` says what was done:
`misspelled keys read as their did_you_mean (takeway → takeaway at
/slides/2)` and `checks_not_run: /slides/4 did not compile: their fit and the
deck-wide checks (rhythm, quality gate) wait for those
errors`. The deck-wide checks are skipped only when
a slide was left out. A refused `render_deck_spec` / `semantic render` reports
the same set.

A list reports every item over a text budget in one response, each at its own
path with the length measured and the length that fits (`evidence.measured`,
`evidence.allowed`, `remediation.primary.params.max_chars`): decision option
labels and details, process steps, and executive-summary leads and supports
(the readable budget for the point count). Process steps that carry a
description, in a count the numbered rows hold (3–6), are measured against a
row — label 60, description 180, `params.from: numbered-step-strip` — which is
the budget `list_slide_kinds` states; any other process is measured against
the flow box's readable length for the step count, less the label. A budget
that tightens with the item count is stated in the budget table at the most
the field ever holds, with the tighter lengths in its `note`
(`executive_summary` lead, support and bottom line; the `process` flow box);
a finding quotes the length for the slide's own count, which
`TestKindBudgetsAgreeWithFindings` checks against the note. A count finding
names its range in `min_items` / `max_items`. `SEMANTIC_RHYTHM_MONOTONY` and `SEMANTIC_RHYTHM_DENSITY`
list the slides of their run in `evidence.run`; the density finding adds
`evidence.insert_before`. `QUALITY_GATE` names the
criterion that failed in `evidence.criterion` and every advisory counted
against it in `evidence.counted[] {code, path}`.

`TestTwelveFlawDraftCleanInThreeRoundTrips` replays the review's twelve-flaw
draft with an agent that only applies findings: it is clean on the third
validate on every shipped template (it took seven).

### One entry per cause

Findings with the same code and the same cause are one entry with
`occurrences` and `paths`; a slide that fell back from its visual lists the
fit findings about the fallback under `symptoms`. See
[FIT_FINDINGS.md](FIT_FINDINGS.md#severity-and-blocking-on-the-deckspec-surfaces).
An MCP response leaves out `describe_command`, and `validate_deck_spec`
leaves out `category` (the code starts with it). `describe_finding` is offered
as `next_tool_call` only on a blocking finding that carries no remedy of its
own, once per code.

### One remedy per finding

A finding says each thing once (go-slide-creator-micna, -vihnl, -4mmvb;
`cmd/json2pptx/semantic_remedy.go`):

| where | what |
|-------|------|
| `message` | What is wrong and what to do, in the fields of the spec. |
| `remediation.primary` (`recommended_edit` on a render diagnostic) | `action` and the facts it must meet in `params`: `max_chars`, `max_words`, `max_items`, `min_items`, `max_rows`, `row`, `did_you_mean`, `hosted_type`, `hosted_as`, `expected_shape`, `example`, `available`, `allowed`, `original`, `samples`, and on `SEMANTIC_PATTERN_DEGRADED` `from` (the pattern whose budget the slide missed; a value of the slide's `pattern` field). No prose, no patch, no compiled-deck locator. A collapsed entry's budget is one value when every item shares it and a list in the order of `paths` when they differ. |
| `next_tool_call` | The `validate_deck_spec` patch (`deck_id` + `patch`) when there is one. |
| `patch_verified: true` | The patch is complete as written and the server applied it to the spec and validated the result: this finding is gone, nothing blocks that did not block before, and no slide lost its visual in exchange. |

Actions: `apply_patch` (a complete patch is in `next_tool_call`; it is always
`patch_verified` on the MCP tools), `shorten_text` (`max_chars` /
`max_words`), `reduce_items` (`max_items` / `min_items`), `split_slide`
(`max_rows`, `row`), `replace_value` (a value to write or choose). A patch
whose value is an `<instruction>` is a rewrite for the author to complete and
carries no flag; applied as it is, the instruction is refused as placeholder
copy.

A complete patch is tried before it is offered, and one that does not clear
its finding is not offered — the finding then carries its message and its
facts. The patches:

- an unknown key: `move` to its `did_you_mean`, else `remove` (never a rewrite
  of the unknown key's value);
- a list over its `max_items`: the removals from the end;
- a template that is not found, with a near name: the `replace`;
- text the slide does not draw (`CONTENT_DROPPED`), or an optional second line
  a layout has no room for: its removal;
- an over-full slide (`BODY_TOO_LONG`, `TEXT_BELOW_READABLE_MIN`,
  `fit_overflow`, `density_exceeded` that blocks): the removal that clears it
  and keeps most. The candidates are, in that order, one optional line of one
  list entry (`detail`, `description`, `body`, `support`, `bio`, `subtitle`,
  `comparator`) or the takeaway; that optional line of every entry of a list
  (`removing the 5 detail lines under /slides/3/options (128 characters)
  clears this and keeps every entry`); the last entry of a list; and — first
  of all, when the finding sits on a list inside the slide — that list's
  entries. The takeaway is a candidate on every kind: none requires one
  (go-slide-creator-7m8fu). Within a group they are validated cheapest first
  on the slide alone (at most 8, the cheapest list-wide cut and entry always
  among them, on at most two slides per response) and the one that clears it
  is validated in the deck.
  Every one of these deletes authored text, so none is a repair: the message
  ends `— editorial cut, not a repair (it deletes authored text; your decision,
  not applied): removing /slides/7/options/0/detail (37 characters: "…") would
  clear this; the rest fits as written`, or, when the limit is the number of
  rows, `the limit here is the number of points: 4 fit, so removing
  /slides/1/points/4 would clear this`. No `next_tool_call` patch and no
  `patch_verified` is attached: a verified patch keeps every quantity,
  qualification, comparator, alternative, commitment and source
  (go-slide-creator-0njvv);
- last, the switch to the kind's own text layout (`add /slides/i/layout`),
  which keeps every word and gives up the visual. When a cut was found and
  the switch works too, the message names it as the alternative.

A response spends at most 24 validations on this. The CLI and the HTTP
endpoints have no stored deck: they report the remediation's facts and no
patch. `render_deck_spec` called with a `template_path` offers complete
patches untried (no flag), since a trial would not resolve the file.
`TestEveryEmittedPatchClearsItsFinding` applies every patch offered for a
corpus of flawed decks — rewrites filled with text at the stated budget — and
validates again.

### Findings in the words of the spec

A fit finding is written by the pattern a slide compiled to. On a kind's slide
it is reworded before it is reported (`cmd/json2pptx/semantic_wording.go`; a
`raw_json2pptx` slide keeps the pattern's wording, since its author wrote the
pattern):

- the `<pattern>: <pattern>` lead comes off;
- a value the pattern names (`steps[3].body`) is located in the spec by the
  text it carries and written as its pointer (`/slides/1/options/3/detail`),
  which also becomes the finding's `path`; a budget the sentence states
  ("holds about 36 … characters") becomes `max_chars`;
- the pattern's words for its items become the kind's (`steps` / `bodies` →
  `options` / `details` on a decision);
- advice that names a control the kind does not have is replaced by what the
  kind can do: no `show_legend`, `max_height_pct`, "dots or chevron style" or
  `explain_deck_spec`; a timeline is told that a body is not drawn while a
  milestone has an `end_date`;
- a readability finding reads `text renders at 10.8pt, below the 12pt
  minimum: the slide holds more than fits at a readable size`, without text
  roles and autofit percentages, and when the text that shrank is the
  layout's own (`"RECOMMENDED"`, `"Decisions requested"`) it says so and
  names what controls it (`recommended: true`, `decisions_label`);
- a callout the picture's crop hides (`OVERLAY_TARGET_CROPPED`) is "this
  callout", not "overlay 0 on shape_grid image cell [0,0]".

`TestDeckSpecAdviceNamesOnlyFieldsOfTheKind` scans every message, symptom,
remediation and recommended edit a corpus raises through both tools: a
snake_case word in it is a field of the slide's kind
(`semantic.PayloadVocabulary`), a tool, or a gate criterion.
`TestEveryKindRendersAtItsDocumentedCounts` renders every kind at the
smallest and largest count it documents on every shipped template.
`knownCountRefusals` — the counts a layout does not hold — is empty: rows and
house bands give up padding before a documented count is refused.

### Unknown kinds and keys

An unknown `kind` names the kind to use: the nearest spelling, the kind a
common word means (`kpi` → `kpi_snapshot`), or — when the name is a chart or
diagram type — the kind that hosts it (`funnel` → `chart_insight` with
`chart {type: "funnel", data: {categories, values}}`; `swot` → `framework`; a
diagram with no kind of its own → `raw_json2pptx`). The finding carries
`remediation.primary.params.did_you_mean` (and `hosted_type`, `hosted_as`),
and `next_tool_call` asks `list_slide_kinds` for that kind alone;
`evidence.available` lists every kind only when nothing is close. An unknown
key gets `did_you_mean` whenever there is a close match by spelling or by word
family (`bulets` / `bullets` → `items`, `stages` → `steps`, `metrics` →
`kpis`), whichever pass found it. An unknown archetype lists
`evidence.available`.

### Placeholder copy

Placeholder strings the product itself emits are registered in
`internal/policy/placeholder` (`Registered()`, `Detect`): the `__FILL__` token
of plan drafts and pattern skeletons, the recommend_visual recipes' action
title, alt text, sample source and body copy (built with `RecipeActionTitle`,
`RecipeAltText`, `RecipeSampleSource` and `RecipeCopy(slot)`; marker
`recipe_copy` matches a whole field that is "Replace with " and a registered
slot, so authored copy opening with those words is not caught), and any text
field that is nothing but an `<instruction>` (every `args_template` hint and
suggested-patch value). A producer that adds placeholder wording registers it
there; detection reads the registry. Every recommend_visual recipe carries the
registered action title — a DeckSpec-kind recipe too, in place of the kind
example's own title — so one rule holds for all of them
(`assertRecipeValidates`, `assertRecipeRenders`): as handed out a recipe
validates to `ok:false` blocked by its placeholders and nothing else; with
them written over it validates and renders without an error. In any text field of a DeckSpec — `meta` included — a registered
placeholder is a `SEMANTIC_WEAK_CONTENT` finding with `evidence.placeholder`
naming the marker. It is a blocking error on the DeckSpec surfaces whatever
`strict` is: the deck is still written, `deterministic_ready` is false and
`deterministic_blocking_reasons` leads with `exemplar_content`. Authored filler
(`TBD`, `lorem ipsum`) stays a warning.

### Waiving storyline findings

```yaml
meta:
  title: Seed round
  archetype: sales_pitch          # does not call for an executive summary
  waivers:
    - code: CLOSING_WITHOUT_NEXT_STEPS
      reason: The brief fixes seven slides; the ask is made verbally.
```

`meta.waivers[]` takes `{code, reason}` for the storyline codes
`NO_EXECUTIVE_SUMMARY`, `CLOSING_WITHOUT_NEXT_STEPS`, `TITLE_NOT_ACTION` and
`takeaway_missing`; any other code, a repeated code or an empty reason is a
blocking `SEMANTIC_REQUIRED` at `meta.waivers[i]`. A waived finding stays in
the list as an `info` with `waived: <reason>` and is left out of the score and
the gate. A registered archetype whose defaults are not executive
(`sales_pitch`, `project_roadmap`, `market_analysis`) waives
`NO_EXECUTIVE_SUMMARY` without a `waivers` entry. Validate and render results
record what was waived under `waivers[]` as `{code, reason, source, findings}`,
`source` being `meta.waivers` or `meta.archetype`. Without a waiver nothing
changes.

Pass `--spec -` to read the spec from stdin (e.g. `… --spec - < deck.yaml`), portable across platforms. Each subcommand's `-h`/`--help` prints usage and exits **0**, so automated probes can introspect the surface without treating help as a failure.

`semantic compile` writes the raw `PresentationInput` JSON by default. Add `--envelope` to emit a structured result instead — `{ok, slide_count, template, warnings, findings, compiled_json}` — so a compile-only flow surfaces non-blocking diagnostics (density, rhythm, raw-pattern preflight) without a separate `validate` run. This mirrors the HTTP `POST /api/v1/semantic/compile?include_compiled_json=true` response shape. A blocking parse/compile failure still emits the (`ok:false`) envelope and exits non-zero.

MCP:

- `validate_deck_spec`
- `compile_deck_spec`
- `render_deck_spec`
- `explain_deck_spec`
- `list_deck_archetypes`
- `list_slide_kinds`

### Revising a stored deck (`deck_id`)

`validate_deck_spec` and `render_deck_spec` store the spec they act on and
return its `deck_id`. A revision then sends `deck_id` (not `spec`) plus a
`patch`. The handle is per-process and expires an hour after its last stored
revision.

**Slide ids.** Every slide accepts an optional `id` (a letter, then letters,
digits, `_` or `-`; at most 40 characters; unique in the deck). It never
renders. On first store, slides without one are assigned `s1`, `s2`, …; an
assigned id is never reused. An id survives inserts, removals and moves, and
it replaces the index in a patch path: `/slides/s4/title` and
`/slides/3/title` address the same slide while it sits at index 3. Index
addressing keeps working. A malformed or duplicate authored id is a
`SEMANTIC_FIELD_TYPE` error at `slides[i].id`; a patch that would duplicate
an id is refused. The structured form gets ids on `cover`, `closing` and
every `sections[].slides[]` entry; generated agenda and divider slides have
none.

**Patch ops** (`[{op, path, value | from}]`, applied in order, all or
nothing):

| op | effect |
|----|--------|
| `replace` | Set an existing field or array element. Replacing a whole slide keeps its id unless the new slide names one. |
| `add` | Create a field; in an array, insert before the index or id named (`-` appends). |
| `remove` | Delete a field or element. |
| `move` | Read `from`, remove it there, add it at `path`. As in RFC 6902 `path` is resolved after the removal: `{"op":"move","from":"/slides/5","path":"/slides/7"}` puts the slide at index 7 of the result. |
| `copy` | Add a deep copy of `from` at `path`. A copied slide gets a new id. |

**What is stored.** Responses carry `stored` and `revision`.

- `render_deck_spec`: the patch is transactional with the render. A refused
  render (`success:false`) stores nothing and reports `stored:false`; the
  suggested `next_tool_call` patch then carries the unstored ops, so it
  applies to the deck as stored. A spec sent in the call (no `deck_id`) is
  still stored when its render is refused, so it can be patched into shape.
- `validate_deck_spec`: stores whatever parses, findings or not — the way to
  keep an edit that does not render yet.
- `dry_run: true` (either tool): run the patch, store nothing.
- `fork: true`: store the result under a new `deck_id` (history starts at
  revision 1, slide ids are kept); the source deck is left as it was.
- `restore: N`: start from kept revision `N` instead of the current one; a
  `patch` applies on top and the result is a new revision. Up to 50 revisions
  are kept per handle.

**What changed.** `changed_slides` is always present. It lists the 0-based
slides that look different from the baseline — for `validate_deck_spec` the
stored revision the call started from, for `render_deck_spec` the last
rendered revision (so every slide on a first render, and edits validated
since the last render count). `slide_changes` classifies every affected
slide as `{id, index, slide_number, change, was_index?}`:

| change | meaning | in `changed_slides` |
|--------|---------|---------------------|
| `edited` | Visible content differs (includes a section divider whose chapter number changed). | yes |
| `inserted` | New since the baseline. | yes |
| `restyled` | Same content; `meta`, structure options or the template changed, and the slide renders differently. | yes |
| `moved` | Same content, reordered relative to its neighbours. | no |
| `renumbered` | Same content and order; index shifted by an insert or removal. | no |
| `notes_only` | Only speaker notes differ. | no |
| `same_look` | The slide's spec differs (a replaced kind, a field the render ignores) but the rendered slide is identical: the swap landed, no thumbnail to pull. | no |
| `removed` | Gone since the baseline (no `index`). | no |

On a render the list follows the rendered slides (`go-slide-creator-o477e`).
Each slide of the written PPTX has a digest of the slide part and everything it
renders with (layout, master, theme, media; not notes), the same digest that
identifies its thumbnail. A slide whose digest equals the one it had in the
last rendered revision looks the same and is not listed as `edited` or
`restyled`, whatever the spec says changed: removing
`meta.chrome.project_code` lists the slides that print the footer, not the
cover that has none. Without both digests (a `validate_deck_spec` call, a deck
whose slides the engine continued onto extra pages) the classes follow the
spec alone, so a deck-level edit restyles every slide.

After a successful render `next_tool_call` asks `render_deck_thumbnails` for
`changed_slides` only (the whole deck when every slide changed) and is absent
when a re-render changed nothing visible.

**A spec sent again.** A `spec` sent in the call continues a stored deck
instead of starting a new `deck_id` when that deck is bound to the same
template, has the same `meta.title`, and the spec's slides carry its ids:
every slide of the spec has its own `id`, and at least half of the larger id
set is common to both. The call is then the deck's next revision (history note
`spec sent again`), `changed_slides` is measured as for a patch, and the
thumbnails step carries `known_hashes`; the response stays the full one. The
same spec sent twice is one revision. `fork: true` with a spec always starts a
new `deck_id`; `dry_run: true` stores nothing. A spec without slide ids is not
matched: read the stored spec back (`read: "spec"`) to get the assigned ones.

The validating render `validate_deck_spec` runs is not a render of the deck: it
writes into a scratch directory, marks no revision as rendered and leaves the
last-render baseline alone (it stores the spec as any validate does, and
nothing under `dry_run`). A render on a template the `deck_id` is not bound to
(a one-off `template` argument) keeps the binding and the revision, and reports
every slide as `restyled`; so does the next render back on the bound template,
because the baseline is what was last rendered.

**Compact patch responses.** A `deck_id` + `patch` (or `restore`) render of a
deck that has rendered before returns the verdict, the change list, every
blocking diagnostic, and the scores, plan rows and findings of the slides in
`changed_slides`; `diagnostics_omitted` counts what was left out and
`verbose: true` returns the full response. Other renders are unchanged and
include `slides[{id, index, slide_number, kind}]`. Render diagnostics carry
`slide_id`; validate findings carry `evidence.slide_id`.

**Slide ids on the image tools.** `render_deck_thumbnails` `slide_indices`
takes slide ids beside 0-based indices (`[4, "costs"]`), and
`render_slide_image` takes `slide_id` in place of `slide_index`; each
returned slide carries `id` beside `index`. The CLI spells it
`render-thumbnails --slides costs,3` and `render-slide --slide-id costs`.
The image tools see a `.pptx`, so ids resolve against that exact file (by
sha256): the table of contents `render_deck_spec` recorded when it wrote it,
or the `<deck>.pptx.authoring.json` sidecar `semantic render` wrote. The CLI
assigns the ids `render_deck_spec` assigns — the author's id, else the next
free `s<N>` in authored order — records them in the sidecar's `slide_ids`
(one per rendered slide, `""` for a generated agenda or divider) and lists
them in its result's `slides[]` (`{id, index, slide_number, kind}`); the spec
file is not rewritten, and `--no-manifest` writes neither. An unknown id is refused before rendering
with the ids the deck has; a file nothing is known about has no ids.

**Images the client already holds.** `render_deck_thumbnails` takes
`known_hashes`: the `slides[].content_hash` values of an earlier render (of
this revision or a previous one). A slide whose pixels still hash to one of
them comes back as `{index, id, path, content_hash, unchanged: true}` with no
image block (`path` is the content-addressed PNG, which `submit_visual_review`
takes as `image_path`); the others are returned as usual, and a hash that matches
nothing is ignored. A full-deck pass after a one-slide patch of a seven-slide
deck is 32 KB instead of 232 KB. `include_base64_json` honours it too. The CLI
spells it `render-thumbnails --known-hashes <hash>,<hash>`: the manifest lists
`content_hash` per slide, an unchanged slide has `unchanged: true` and no
`path`, and its file from the earlier run is left in place.

The server sends the hashes itself on a repeat pass. Each
`render_deck_thumbnails` response is remembered per `pptx_path` (the
`content_hash` of every slide it returned, with the density they were rendered
at; 24 h, per server process). The `next_tool_call` of the next
`render_deck_spec` / `generate_presentation` for that file — or for a new
artifact of the same deck — is then
`render_deck_thumbnails {pptx_path, known_hashes: [...]}` over the whole deck
in place of `{pptx_path, slide_indices: changed_slides}`: one call returns an
image for each slide whose pixels changed and a hash-only entry for the rest,
which is every `content_hash` `submit_visual_review` needs. `density` is added
when the held hashes were not rendered at the default 50 (a `content_hash` is
a pixel hash, so it only matches at the same density). With no thumbnails
delivered yet, or more than 50 held hashes, the call names `slide_indices` as
before.

**Reading small text.** At the default density 50 an image block is 667 px
wide and 12 pt body text cannot be judged. A response whose image blocks are
narrower than the 1280 px delivery width carries
`larger_render: {when, tool: "render_deck_thumbnails", args_template:
{pptx_path, slide_indices, density: 100}}`: render the one slide again with
the existing `slide_indices` and `density` arguments. Density 100 fills the
1280 px block (about twice the linear size); a higher density adds pixels to
`slides[].path` on disk, not to the block. There is no crop argument.

**Reading the store** (`validate_deck_spec`; these return without validating
or storing):

- `read: "spec"` → `spec`, the stored DeckSpec with ids.
- `read: "<slide id or 0-based index>"` → `slide` and `slide_ref`.
- `read: "history"` → `revisions[{revision, time, tool, note, changes}]` and
  `slides[{id, index, slide_number, kind, title, last_changed, last_change}]`:
  the last revision that changed each slide, and how.
- `read: "diff:A..B"` → `diff {from, to, changes[]}`: how kept revision B
  differs from kept revision A, for any two revisions (`diff:A` compares A
  with the current one; `diff:5..1` reads backwards). `changes[]` rows are
  `slide_changes` rows with B's indices (a removed slide has only
  `was_index`); an `edited` row also lists `fields`, the slide's top-level
  fields that differ. `changed_slides` holds the indices that look different
  and `summary` counts the classes. A revision the handle no longer keeps is
  refused with the kept range. Each revision records the template it was last
  validated or rendered on (the deck's own, or the call's `template`
  argument), and each side of a diff is read on its own: a template change
  made by an argument shows as `restyled` slides, like one written to
  `meta.template`, and `summary` ends `(template A → B)`. A history row is
  classified the same way.
- `find: "9.4"` → `hits[{path, slide_id, index, excerpt}]` and `hit_count`
  over every string and number in the spec (meta, titles, bodies, chart data,
  notes). Text matches ignore ASCII case; a query that starts or ends with a
  digit matches whole numbers only (`9.4` finds `$9.4m`, not `19.4` or
  `9.45`). `id`, `kind`, `type`, `pattern`, `layout`, `template` and
  `archetype` values are not searched.
- `find` + `replace` rewrites every hit as one patch, then validates and
  stores it like any patch. A numeric hit is replaced only by a numeric
  replacement; otherwise it is reported with `skipped`.

HTTP:

- `GET /api/v1/semantic/schema`
- `POST /api/v1/semantic/validate`
- `POST /api/v1/semantic/compile` (add `?include_compiled_json=true` for the raw deck)
- `POST /api/v1/semantic/render` — compile and render to `.pptx` through the same runner as `json2pptx semantic render` / `render_deck_spec` (raw spec body, or multipart with a `spec` part plus an optional bring-your-own `template` .pptx and `assets` files); the runner is injected into `internal/api` from `cmd/json2pptx` at server wiring time. See `docs/api/README.md` (Render)

## Package layout

```text
internal/
  deckinput/        # importable raw PresentationInput model
  semantic/
    spec.go         # DeckSpec, DeckMeta, SlideSpec, typed slide payloads
    yaml.go         # YAML/JSON parsing
    validate.go     # semantic validation gates
    ir.go           # normalized DeckIR / SlideIR
    archetypes.go   # default rhythm and deck-shape policies
    rhythm.go       # density and visual-family checks
    compile.go      # DeckSpec → deckinput.PresentationInput
    sourcemap.go    # raw JSON pointer → semantic path mapping
    explain.go      # compiler decision explanations
    schema.go       # semantic JSON Schema export
```

`cmd/json2pptx` owns the CLI and MCP adapters. The raw render runner is factored so semantic render and existing raw generation use the same validation/generation/output-validation path. This includes asset resolution: a `raw_json2pptx` escape-hatch slide can carry image/icon URLs or relative asset paths, so `semantic render` runs the same guarded URL download and relative-path resolution `generate` does, resolving relative paths against the **spec's own directory**. Unreachable URLs or missing/oversized/wrong-extension local assets are rejected with the same `URL_FETCH_FAILED` / `IMAGE_PATH` / `BACKGROUND_IMAGE_PATH` diagnostics, so the escape hatch behaves identically under `render` and `generate`.

## Diagnostics and repair

Semantic validation returns the shared `FindingEnvelope` from `internal/diagnostics`. Findings are addressed in the authored spec (`/slides/2/kpis/1/label`; see [One address per finding](#one-address-per-finding)). When a compiled raw deck triggers a fit or output-validation finding, the compiler maps the raw JSON pointer back through its `SourceMap` (exact match first, then nearest ancestor) and keeps the generated pointer under `debug.raw_path`. The semantic slide index is recovered from the raw `slides[N]` prefix even when no mapping exists, so a finding always carries at least a slide-level locator. For the common density/overflow failures — an overlong metric label/value, an overfull KPI snapshot, an overlong takeaway, a dense comparison side, or a crowded roadmap phase list — the finding also carries a `recommended_edit` (`shorten_text`, `split_slide`, `reduce_items`, `simplify_side`, or `split_phases`) so an agent repairs the semantic source it authored rather than the generated shape_grid JSON.

### Post-compile raw preflight

After lowering a `DeckSpec` to a raw `PresentationInput`, `Compile` runs a **post-compile raw preflight** (`internal/semantic/preflight.go`) over every emitted pattern slide and every pattern nested in a shape-grid cell (a `regions` slide's stat or timeline), whose findings map to the region that wrote it. It applies the same pattern-validation gate the renderer enforces in `expandPattern` (via the reusable `deckinput.ValidatePattern` helper) without expanding the grid, so a slide whose lowered pattern would be rejected at render — for example a KPI cell value that exceeds the `kpi-Nup` big-number budget, or a list with the wrong item count — is caught **at compile/validate time** instead of failing deep in generation. Preflight findings are error severity and block the compile (no `PresentationInput` is emitted), each mapped back through the `SourceMap` to the semantic source path with the raw pattern pointer retained under `debug.raw_path` and a `recommended_edit` attached for the length/count failures. Because this runs inside `Compile`, it applies uniformly to `compile_deck_spec`, `render_deck_spec`, and the HTTP `compile`/`render` endpoints. The `kpi_snapshot` length degradation above pre-empts the preflight for the one kind that has a natural bullet fallback; other kinds surface the blocking preflight finding so the author edits the offending field.

Agents should repair semantic YAML/JSON first. Raw `PresentationInput` and `repair_slide` remain available for mechanical fixes and advanced escape-hatch workflows.

## Implementation beads

The implementation is tracked under epic `go-slide-creator-m0jg` with child beads `go-slide-creator-m0jg.1` through `go-slide-creator-m0jg.14`.

## Consulting visual additions

See [the consulting wiki catalog](https://github.com/sebahrens/json2pptx/blob/main/docs/wiki/consulting-visual-additions.md) for
new kind-to-pattern routes, closed input contracts, native layout/chrome
options and Mekko/combo/butterfly chart data. Live `list_slide_kinds` examples
and `item_schema_full` are authoritative. Typed hosts retain validation and
source paths rather than accepting arbitrary diagram fields.

## Content-aware composition controls

Chart objects in `chart_insight` and `regions` accept `value_format` alongside `type`, `title` and `data`: `{style: percent, input_scale: fraction, decimals: 1}` prints 0.25 as 25.0% on both value ticks and labels. Currency uses `style: currency` with `prefix: "€"`; compact notation uses `style: compact`. The object is closed; decimals range from 0 to 3. Omitted formatting keeps the existing defaults.

Two attributed `quote` voices compile to two equal, editable columns with shared attribution baselines; one uses `pull-quote`, 3–8 keep the existing cluster. Copy outside the pattern budgets still reports its source-mapped fallback.

Pictures accept `focal_point: {x: 0.1, y: 0.5}` in source fractions. A cover crop follows that subject, including image-case and region compilation, headshots, and source-image callout anchors. Omit it for the centered default.

Criteria-based vendor/option comparisons use `table-highlight`, preserving all options and criteria; two-column alternatives are omitted for that contract. Planning ranks mapped text capacity and compatible alternatives, and does not turn rollout quantities such as “40 teams” into biographies. Variety includes visual motifs. Card grids try legal arrangements against actual text and frame dimensions when rows/columns are absent; authored dimensions are preserved. Post-expansion open-card warnings check the measured block before using character guidance.

A runnable five-slide example is [`examples/semantic/layout_creativity.yaml`](../examples/semantic/layout_creativity.yaml), combining a named quote pair, percent-formatted chart and focal crop.
