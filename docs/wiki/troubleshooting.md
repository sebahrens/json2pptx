---
title: "Troubleshooting"
type: documentation
summary: "json2pptx guide to troubleshooting"
status: active
last_updated: "2026-10-18"
tags: [json2pptx, deck-authoring]
---

## Troubleshooting

Findings, refusals and renders that surprised agents in the journey runs, with
the fix that worked. `describe_finding(code)` explains any code; the full
catalogue is [`docs/FIT_FINDINGS.md`](https://github.com/sebahrens/json2pptx/blob/main/docs/FIT_FINDINGS.md) and the agent digest
[`skills/generate-deck/FINDINGS.md`](https://github.com/sebahrens/json2pptx/blob/main/skills/generate-deck/FINDINGS.md).
Back to the [hub](README.md).

## Authoring errors

| You see | It means | Do |
|---|---|---|
| `SEMANTIC_UNKNOWN_FIELD … content is DROPPED; did you mean "items"?` | The kind's schema is closed; your key is not in it | Rename to the suggested key (`comparison.columns[].items`, not `rows`/`bullets`; `architecture.rails`, not `cross_cutting`; `table.headers`, not `columns` is accepted as an alias). Check with `list_slide_kinds kinds:[kind] fields:["item_schema"]`. |
| `SEMANTIC_UNKNOWN_KIND "kpi_snapshot"` on a region | Region kinds are `chart / stat / kpis / table / timeline / image / text / cycle / process / option_matrix / risk_heatmap / bridge` | `kpi_snapshot` → `kpis`, `chart_insight` → `chart`, `image_case` → `image` ([slide-estate-and-segments.md](slide-estate-and-segments.md)). |
| `cycle region: style figure_eight needs the full slide width` | A figure eight in a side-by-side region | `style: ring` there (it draws a legend when narrow), or `arrangement: rows`; raw: a vertical `compose` with the figure eight on top. |
| `SEMANTIC_PATTERN_DEGRADED … degrades to a bullet list`, with `max_chars` / `max_items` | The visual's budget is exceeded; the engine will draw bullets instead | Shorten to the budget, cut an item, or split — never accept the degradation silently. Executive summary: 3–5 points, ~52 characters per lead; process: label ≤ 60 and description ≤ 180 (rows) or 80 together (flow boxes); KPI values: 2–3 cards ≤16 characters with measured one-line fit at ≥18pt; 4–6 cards ≤12 characters. Process regions have their own limits: 3–6 steps, label ≤40 and description ≤80. |
| `SEMANTIC_WEAK_CONTENT` | `__FILL__`, "Replace with …", or a file name containing "placeholder" | Write the real copy; rename the asset. |
| `SEMANTIC_IMAGE_MISSING` / `IMAGE_PATH` | The picture is not where the path says | CLI: paths resolve against the spec file's directory; MCP: against `base_dir`. Never ship a labelled placeholder frame. |
| `SEMANTIC_DENSITY … table has N rows including the header; the renderer lays out about 10 per slide (a few more where the template frame is tall) and continues the rest` | More than nine data rows | Move the tail to an appendix table or split as `<title> (2/2)`. A one-line cell with a comma list of 3+ items counts extra only past 48 characters. |
| `table_rows_truncated … split the table at row N` | Even the compact row pitch cannot hold the rows in this frame | Split at `split_at_row`; keep both halves' headers. |
| `INVALID_PARAMETER … table row 6 spans 7 columns but headers define 6` | A YAML flow list with an unquoted comma inside a cell | Quote cells that contain commas: `"Market model v1: size, growth, segments"`. |
| `CHART_SERIES_LENGTH_MISMATCH` | One value missing in a series | One number per category per series. |
| `SEMANTIC_TAKEAWAY_PLACEMENT` | `takeaway_placement: annotation` on a slide with no bar/line chart, or an unknown value | Use `beside` or `band` (`fix.params.allowed`). |
| `SEMANTIC_TAKEAWAY_REPETITIVE` (info) | Over half the content slides end in the takeaway band, or a takeaway repeats its title | Drop takeaways the title already states; vary the rest with `takeaway_placement`. No kind requires a takeaway. |
| `SEMANTIC_RHYTHM_MONOTONY` | Three slides of one visual family in a row (a table, a team grid and next steps are three families, not text) | Change the middle slide's kind; a split table titled `(2/2)` counts once. |
| `SEMANTIC_RHYTHM_DENSITY` | Three dense slides in a row | Put a section divider or a lighter slide before the slide `evidence.insert_before` names, or move a lighter slide there. |
| `SEMANTIC_RHYTHM_SECTIONING` | 13+ body slides and no dividers | Use `structure.sections` with `auto_agenda`; `meta.chrome.tracker: false` says the deck runs without chapters. |
| `SEMANTIC_REFERENCE_UNRESOLVED` | `recommended` / `decisive_criterion` names nothing | Match an option `name` or a criterion `label` exactly. |

## Rendering surprises (the tools said fine)

| You see in the image | Why | Do |
|---|---|---|
| Waterfall opening bar is a stub; line chart starts at the data minimum | An authored `data.y_min` zooms the axis (non-negative data starts at zero by default since `go-slide-creator-929jm`) | Remove `y_min`, or keep it and say "axis from N" in the heading; `chart.axis_not_zero` flags a `y_min` that hides more than half of the smallest bar. |
| Footer lost its project code or date, or ends in "…" | The footer line is wider than the template's slot: `CHROME_TRUNCATED` names the dropped fields and `max_chars` | Shorten `meta.chrome.client` / `confidentiality` to the budget, or remove the field you can spare (`go-slide-creator-m2tlt`). |
| A short bullet list leaves most of the slide empty | Under `type_scale` comfortable / presentation the engine sets up to six points at the template's own body size and centres the list when it still fills under half the placeholder (a body whose layout declares its size for level 1 only is written at that size on the level it uses); an authored `vertical_align` or `font_size` is kept | Add the evidence the slide lacks, turn the points into a pattern, or merge with a neighbouring slide; `VERTICAL_IMBALANCE` / `SPARSE_PLACEHOLDER` still name what remains. |
| Right column of a `regions` slide floats high; lower half empty | A `stat`, `chart`, `image` or `table` over a `text` region is balanced for you (the text takes its measured height, the exhibit the rest); other pairs keep their `size_pct` shares | Give the taller-needing region the larger `size_pct`, or pair the stat with a `text` region. |
| Four KPI cards with the bottom half of the slide empty | kpi-4up row is content-sized | Use `regions` with a chart beside the number, or six KPIs, or a `stat`. |
| Complete SVG/PNG shrinks into a square | Cell-level `fit: "contain"` selected a square frame | Remove the cell's `fit`, put `fit: "contain"` inside `image`, and use explicit full-slide bounds on an image-only grid. [Recipe](slide-estate-and-segments.md#7-a-complete-slide-supplied-as-svg-or-png). |
| Source border or edge labels disappear | Default `image.fit: "cover"` crops a mismatched aspect ratio | Use `image.fit: "contain"`; inspect all four borders and label readability after rendering. Unused space is expected if source and slide aspects differ. |
| SVG grid-image generation fails at the fallback PNG | The source could not be rasterized | Check the SVG and install `rsvg-convert` or `resvg`. Native SVG includes a real PNG fallback; non-native strategies embed PNG. A PNG source bypasses SVG conversion. |
| Screenshot at a third of the width | `image_case` default picture column (45%) | `image_width_pct: 55` or `60` — and shorten the body, or the narrower text column drops the eyebrow below 12pt (`TEXT_BELOW_READABLE_MIN`). |
| Status board text small in validation, or the verified fix is `layout: content` | Per-option `detail` lines on a dense matrix | One-line details fit at five options on every shipped template (`go-slide-creator-dwha2`); six need about 271pt of row height — shorten the details to one line, or drop them on the sixth row. |
| A short pattern floats in the top half of the slide | Only compose segments, region cells and blocks with explicit `bounds` / `vertical_align` stay content-sized; a pattern alone that needs under 70% of the area is scaled as a whole | If it still looks thin, give the slide a second zone (`regions`, a KPI band) rather than padding the text ([slide-estate-and-segments.md](slide-estate-and-segments.md) §4). |
| `TEXT_BELOW_READABLE_MIN` after shared autofit | One overflowing peer can shrink shorter cells at the same original size; the finding identifies the driver and the affected cell | Repair the reported source text or composition. With several drivers, shorten each or change the layout; a single-field character budget cannot promise to fix them all. Already undersized authored text needs its own font-size or layout correction. |
| `diagram.region_overflow` on grouped values or a callout | Requested text cannot fit clear of other labels within the chart frame at readable size | Reduce series or categories, split the chart, shorten the callout or use fewer annotations, or give it a larger frame. Keep the labels and the chart's evidence legible. |
| Removing a milestone made roadmap text smaller | Lane height depends on the milestone row | Keep a milestone row, or use the kind's `phases` with fewer deliverables. |
| Second template: title wraps to three lines | Serif face / capitals eat the budget | Rewrite within `list_slide_kinds fields:["brief"] template:"<second template>"` budgets (a template that is not registered: `template_path`). |

## Tooling and discovery

| Problem | Do |
|---|---|
| `plan_deck` left facts unplaced or chose a kind you disagree with | Fixed routing in `go-slide-creator-xbwlt`; what remains in `unplaced_facts` is your checklist, and the kind table in [visual-vocabulary.md](visual-vocabulary.md) is the tie-breaker. |
| `recommend_visual` returned no split candidate / ranked KPI cards for a status board / only `content` for a finding slide | Name the candidate: `candidates: ["regions"]`, `["table-highlight"]`, `["labeled-rows"]` (fixed in `go-slide-creator-ux1fl`). |
| A raw pattern's fields are unknown | `show_pattern(name)` — in the default profile — returns the schema and `example_values`. |
| Your local spec drifted from the stored deck | `validate_deck_spec {deck_id, read: "spec"}`. |
| `deck_id` expired (one hour) or the server restarted | Send the spec again; keep the source spec yourself. |
| Thumbnail responses are large or truncated | `known_hashes` for unchanged slides; `slide_indices` for the rest; `density: 100` only for the slide you cannot read. |
| No render tooling (`runtime.render_available: false`) | Deliver as **unreviewed** and say so; do not approve. |
