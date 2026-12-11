# Template Guide

For agent discovery, call `list_templates` first to obtain the seven canonical
role bindings and their template-rendered layout thumbnails. Then call
`recommend_visual` with the selected `template` and content counts. Each
candidate includes compact capacity/support metadata and, when available, a
template-specific preview path. Every candidate's `example.layout_id` /
`example.layout_preview_png_path` point at the shipped thumbnail of the layout
it renders on (bundled templates ship `templates/previews/<template>/<layout>.png`,
regenerated with `make template-previews`); placeholder candidates use it as
their `preview_png_path`. `example.metadata_only=true` means no renderer
preview was available; treat the recommendation as structural evidence and run
rendered inspection before approval.

The supported default workflow is: understand the brief, examine the selected
template (including local user-provided paths), plan message and composition,
generate a draft, render every slide to pixels, inspect those pixels, repair,
and render/inspect the current revision again. Structural scores describe input
quality and never constitute visual approval. If render or inspection tooling is
missing, report `draft_needs_visual_review`; do not silently mark completion.

Reference for template selection, layout capabilities, and placeholder naming in go-slide-creator.

> **Canonical doc — template *usage*.** This is the authoritative reference for
> *using* a template from JSON (placeholder IDs, layout tags, layout→slide-type
> mapping). Other docs should link here rather than restate these rules. For
> *authoring or validating* a template (mandatory layouts, theme requirements,
> conformance checks), see the companion canonical doc
> [docs/TEMPLATE_SPEC.md](../../docs/TEMPLATE_SPEC.md).

`template_path` accepts `.pptx`, `.potx` and `.potm` files; the deck is always written as a presentation.

## Placeholder IDs

All placeholders use **normalized canonical IDs**. The binary automatically normalizes OOXML placeholder names at load time, so JSON input and skill-info output always use these IDs:

| Canonical ID | OOXML `ph.Type` | Description |
|---|---|---|
| `title` | `title`, `ctrTitle` | Slide title (one per layout) |
| `subtitle` | `subTitle` | Subtitle (typically on title slides) |
| `legal_disclosure` | Native text type retained | Explicit disclosure text, separate from ordinary subtitle/body |
| `body` | `body`, `obj` (or implicit) | Primary body/content area (leftmost) |
| `body_2` | `body`, `obj` | Second body placeholder (by X position) |
| `body_3` | `body`, `obj` | Third body placeholder |
| `image` | `pic` | Primary image placeholder (leftmost) |
| `image_2` | `pic` | Second image placeholder |
| `table`, `table_2` | `tbl` | Table placeholders (leftmost first) |
| `chart`, `chart_2` | `chart` | Chart placeholders (leftmost first) |
| `Section Number` | `body` | Auto-filled `01`, `02`, … for section dividers; omit from authored content (`auto_filled: true` in template discovery) |

**Numbering rule:** The first placeholder in each role has no suffix. Subsequent placeholders are suffixed `_2`, `_3`, etc., ordered left-to-right by X offset (top-to-bottom as tiebreaker).

**Each role is numbered on its own.** `body_N` counts only text slots (`body` / `obj` / untyped), so picture, table and chart placeholders with a lower `idx` never shift it: on a layout with four pictures and four text boxes, `body` ... `body_4` are the four text boxes and `image` ... `image_4` the pictures. `examine_template` and `list_templates` report exactly these ids. Duplicate or empty shape names in the template are renamed by shape identity, never by name.

**`idx:N`:** any placeholder can also be addressed by its OOXML placeholder index, `{"placeholder_id": "idx:13"}`, whatever its name. Use it for a slot the canonical ids do not separate. An unknown index fails validation and lists the valid `idx:N` values. Layouts that omit `idx` on a text placeholder are renumbered in discovery only; address those by canonical id.

**Layout aliases `three-column` / `four-column` / `five-column`** (also `3-col`, `4col`, ...) resolve to a native layout with that many side-by-side text placeholders (a layout tagged `columns-N` wins; picture, chart and table slots disqualify a layout). Templates without one report the alias as unavailable: use `regions` or a pattern instead.

**Utility placeholders** (`dt`, `ftr`, `sldNum`, `hdr`) retain their original OOXML names and are not content-addressable.

When discovery exposes `legal_disclosure` with role `disclosure`, address it
explicitly and preserve the required wording and native styling. Use the
separate `subtitle` for the main subtitle. Do not substitute bullets, tables
or charts into the legal slot or infer this role from a small font. A missing
legal slot needs a suitable layout or template repair, not fuzzy fallback.
An empty reported content zone means no free content band remains.

### Legacy OOXML names (aliases)

Raw OOXML names like `Title 1`, `Content Placeholder 2`, `Text Placeholder 3` are accepted as legacy aliases in `placeholder_id`. The resolver maps them to the corresponding semantic role. However, always prefer canonical IDs (`title`, `body`, `body_2`) in new JSON input -- they are stable across templates.

## Layout Tags

Each layout receives classification tags based on its placeholder structure and display name. Use these tags to select the right layout for your slide type.

### Structural tags (from placeholder analysis)

| Tag | Rule |
|---|---|
| `title-slide` | Visible title, no body/image/chart placeholders |
| `content` | Visible title + at least one usable body placeholder, excluding section dividers with a Section Number frame |
| `title-hidden` | Title placeholder off-screen (Y < 0), body present |
| `title-at-bottom` | Title in lower 50% of slide, body present |
| `compact-title` | A `title-at-bottom` layout whose title slot only fits a short single-line title (visible title `max_chars` < 35). Keep titles terse here — long section titles overflow. Emitted alongside `title-at-bottom`; read per-layout `max_chars` for the exact budget. |
| `two-column` | 2+ body placeholders side-by-side (X gap > 10%) |
| `comparison` | Same as two-column (both tags applied together) |
| `image-left` | Image placeholder beside text, on the left (body, subtitle, or title) |
| `image-right` | Image placeholder beside text, on the right (body, subtitle, or title) |
| `full-image` | Large image with no side-by-side text area |
| `chart-capable` | Contains chart placeholder |
| `blank` | No placeholders |
| `blank-title` | Exactly one visible title and no subtitle/body/image/chart placeholder, on a layout whose name contains "blank" (e.g. `Blank + Title`); also carries `title-slide`. Base for `blank-title` virtual layouts and shape-grid / pattern slides |

### Semantic tags (from layout display name)

| Tag | Matched keywords |
|---|---|
| `quote` | quote, quotation |
| `statement` | statement |
| `big-number` | number, metric, kpi, stats, statistic |
| `section-header` | section, divider, break, transition |
| `agenda` | agenda, outline, contents, overview |
| `timeline-capable` | timeline, process, roadmap, milestone |
| `icon-grid` | icon, grid, matrix |
| `closing` | closing, close, final, conclusion, end (word boundary) |
| `thank-you` | thank, thanks, q&a, questions |

## Layout-to-Slide-Type Mapping

Use the **canonical ID** in `layout_id`:

| Slide type | Canonical `layout_id` | Placeholders |
|---|---|---|
| Title slide | `title` | `title`, `subtitle` |
| Content | `content` | `title`, `body` |
| Two-column | `two-column` | `title`, `body`, `body_2` |
| Section divider | `section` | `title`, `body` |
| Image slide | `slide_type: "image"` (no `layout_id`) | Only `modern` ships picture layouts (`image-left` / `image-right` / full-image); on the other templates an image slide lands on the full-width One Content layout and the picture fills its `body` whole (top-left anchored, never cropped). Author the picture as `placeholder_id` `image` or `body` — a missing one is remapped (info `placeholder_remapped`). Never a column of Two Content or a title-less layout |
| Comparison | `slide_type: "comparison"` | `title`, `body`, `body_2` on Two Content; the first bullet of each column renders as a bold column header (the option name). No divider or verdict — prefer the `comparison-2col` / `before-after` pattern (info `COMPARISON_PREFER_PATTERN`) |
| Chart slide | `content` | `title`, `body` (charts render as SVG in body) |
| Closing | `closing` | `title`, `subtitle` |
| Blank + Title | `blank-title` | `title` only (body goes in `shape_grid`) |
| Blank (empty canvas) | `blank-canvas` | none — `shape_grid`/`pattern` only, no title |
| Blank (legacy alias) | `blank` | resolves to `blank-title`; prefer the explicit IDs above |

> **Two blank roles.** Templates ship two distinct blank layouts: a **Blank + Title** title canvas (target with `blank-title`) and a truly empty **Blank** canvas with no placeholders (target with `blank-canvas`). The legacy `blank` ID resolves to **Blank + Title** for backward compatibility (it falls back to the empty Blank only when no Blank + Title exists). Use `blank-title` or `blank-canvas` to pick a role unambiguously.

Canonical names are a vocabulary, not a guarantee that every template has every layout. Check `list_templates.canonical_layout_availability` (available/unavailable names) before pinning an optional alias such as `image-left`, `image-right`, `quote`, or `agenda`; detailed discovery also supplies `canonical_layout_ids`. An unavailable name yields a validation/generation error with available canonical alternatives.

## Discovering Templates at Runtime

Use `json2pptx skill-info` to discover templates and their capabilities:

```bash
# List available templates
json2pptx skill-info --mode=list

# Get layout names and supported types
json2pptx skill-info --mode=compact --template=midnight-blue

# Get full placeholder details per layout
json2pptx skill-info --mode=full --template=midnight-blue
```

The `full` mode output shows normalized placeholder IDs, character limits, and EMU dimensions for each layout. Use `max_chars` to stay within placeholder capacity.

### Layout hints in large templates

A template's metadata can add stable `layout_id` aliases, named slots (usable as `placeholder_id`), an `intended_use` line, a `family` / `variant_of` catalog and a `selection` policy per layout. `examine-template` shows them under each layout's `catalog`. Layouts marked `deprecated`, `explicit-only` or `never` (and declared variants by default) are never auto-selected or chosen by a canonical id; address them by alias, display name or `slideLayoutN`. Authoring rules: [TEMPLATE_SPEC.md](../../docs/TEMPLATE_SPEC.md#layouthints).

**Onboarding a template with many layouts.** Run `json2pptx onboard-template <template.pptx> --out onboarding` (CLI; a template is not modified unless `--apply`): it drafts `layout_hints` (aliases, families and variants from name stems, slot labels from shape names, a selection policy) into `onboarding/layout_hints.draft.json` and renders `onboarding/contact-sheet/index.html`, every layout with each slot outlined and labelled `name · idx · id`. Review it, set `"reviewed": true` on the entries you checked (re-runs keep them and report added / removed / changed layouts), list what it could not classify by hand, then `--apply` to embed the catalog and validate it. `--check` exits non-zero when the template has layouts its catalog does not describe. Details: [TEMPLATE_SPEC.md](../../docs/TEMPLATE_SPEC.md#onboarding-a-template).

## Example: Selecting a Layout by Canonical ID

> **Important:** prefer canonical IDs in `layout_id` (e.g., `"title"`, `"content"`, `"section"`). Resolution order: exact `slideLayoutN`, canonical id or alias, then a layout display name (`"Six Content"`; case- and whitespace-insensitive). A display name shared by several layouts (multi-master templates repeat them) is an error that lists the candidate ids; use `slideLayoutN` there. An unknown `layout_id` error lists `name (slideLayoutN)` pairs. A canonical id always wins over a display name, and picks the same layout whatever order the template's layouts are stored in: the one with the fewest content slots, then the lowest layout number.

> **`layout_id` and `slide_type` are different vocabularies.** `slide_type` is a HINT for auto-selection and accepts only `title`, `content`, `section`, `two-column`, `blank`, `chart`, `diagram`, `image`, `comparison`. Canonical layout names outside that list — `closing`, `quote`, `agenda`, `image-left`, `image-right`, `blank-title`, `blank-canvas`, the two-column variants — PIN a layout and go in `layout_id`. Writing one in `slide_type` is reported as `UNKNOWN_ENUM` with a `rename_field` fix pointing at `layout_id`, which `repair_slide` can apply.

```json
{
  "template": "midnight-blue",
  "slides": [
    {
      "layout_id": "title",
      "content": [
        {"placeholder_id": "title", "type": "text", "text_value": "Q1 2026 Review"},
        {"placeholder_id": "subtitle", "type": "text", "text_value": "Strategy Team"}
      ]
    },
    {
      "layout_id": "content",
      "content": [
        {"placeholder_id": "title", "type": "text", "text_value": "Key Metrics"},
        {"placeholder_id": "body", "type": "bullets", "bullets_value": ["Revenue +15%", "DAU +22%", "Churn -3%"]}
      ]
    },
    {
      "layout_id": "two-column",
      "content": [
        {"placeholder_id": "title", "type": "text", "text_value": "Comparison"},
        {"placeholder_id": "body", "type": "bullets", "bullets_value": ["Before: manual", "Slow turnaround"]},
        {"placeholder_id": "body_2", "type": "bullets", "bullets_value": ["After: automated", "Real-time"]}
      ]
    }
  ]
}
```

## Content Types

### text

Plain text. Value: `string` (via `text_value`; the untyped `value` field is deprecated — do not use it).

### bullets

Bullet list. Value: `string[]` (via `bullets_value`; the untyped `value` field is deprecated — do not use it).

### body_and_bullets

Body paragraph followed by bullet points in the same placeholder.

```json
{"placeholder_id": "body", "type": "body_and_bullets", "body_and_bullets_value": {
  "body": "Overview paragraph without bullet marker",
  "bullets": ["First point", "Second point"],
  "trailing_body": "Optional closing paragraph"
}}
```

### bullet_groups

Grouped bullets with per-group headers and body text. Useful for structured content like feature categories or team responsibilities.

```json
{"placeholder_id": "body", "type": "bullet_groups", "bullet_groups_value": {
  "body": "Optional introductory paragraph",
  "groups": [
    {"header": "Group A", "body": "Optional description", "bullets": ["Item 1", "Item 2"]},
    {"header": "Group B", "bullets": ["Item 3", "Item 4"]}
  ],
  "trailing_body": "Optional closing paragraph"
}}
```

### table

Tables inherit the template’s defined default style at 12pt body / 11pt headers. Omit styling to keep it; empty definitions use the consulting fallback.

```json
{"placeholder_id": "body", "type": "table", "table_value": {
  "headers": ["Metric", "Q1", "Q2"],
  "rows": [["Revenue", "$10M", "$12M"], ["Growth", "8%", "15%"]],
  "column_alignments": ["l", "r", "r"]
}}
```

| Field | Type | Description |
|---|---|---|
| `headers` | `string[]` | Column headers |
| `rows` | `(string \| {content, col_span, row_span})[][]` | Row data — cells can be plain strings or objects for spanning |
| `style` | `object` | `header_background` (scheme colour; hex only with `design_mode: "free"`), `borders` (`"horizontal"`, `"all"`, `"none"`), `striped` (bool). Omit `style` to inherit the template default. `style_id` (GUID, case-insensitive, or `"@template-default"`) selects a style; `use_table_style: true` suppresses local appearance overrides. Style choice keeps compact typography (see `docs/STYLE_DEFAULTS.md`) |
| `column_alignments` | `string[]` | Per-column alignment: `"l"`, `"c"`, `"r"` |

### chart

SVG chart rendered into a placeholder. Value: `ChartSpec` (via `chart_value`; the untyped `value` field is deprecated — do not use it).

```json
{"placeholder_id": "body", "type": "chart", "chart_value": {
  "type": "bar",
  "title": "Revenue by Quarter",
  "data": {"categories": ["Q1", "Q2", "Q3"], "series": [{"name": "Revenue", "values": [10, 15, 22]}]}
}}
```

**Chart types** (19 types, use the short name in `type`):

| Type | Description |
|---|---|
| `bar` | Vertical bar chart |
| `line` | Line chart with markers |
| `pie` | Pie chart with segments |
| `donut` | Donut chart (pie with center hole) |
| `area` | Area chart (filled line) |
| `radar` | Radar/spider chart |
| `scatter` | Scatter plot (X-Y data) |
| `stacked_bar` | Stacked bar chart |
| `bubble` | Bubble chart (scatter + size) |
| `stacked_area` | Stacked area chart |
| `grouped_bar` | Grouped bar chart (side-by-side) |
| `small_multiples` | 2–6 line panels, one per named series, on a shared y scale (`data.y_scale: "independent"` opts out, labelled) |
| `waterfall` | Waterfall/bridge chart |
| `funnel` | Funnel chart |
| `gauge` | Gauge/speedometer |
| `treemap` | Hierarchical treemap |
| `mekko_chart` | Variable-width columns with stacked composition within each category |
| `combo_chart` | Shared categories with bar series and line series |
| `butterfly_chart` | Opposing horizontal bars for paired category comparisons |

See the [three chart contracts](../../docs/wiki/consulting-visual-additions.md#three-chart-contracts) for data fields and examples.

### diagram

Native OOXML or SVG diagram rendered into a placeholder. Value: `DiagramSpec` (via `diagram_value`; the untyped `value` field is deprecated — do not use it).

```json
{"placeholder_id": "body", "type": "diagram", "diagram_value": {
  "type": "timeline",
  "data": {"milestones": [{"date": "2026-Q1", "label": "Launch"}, {"date": "2026-Q3", "label": "Scale"}]}
}}
```

**Diagram types** (21 types):

| Type | Rendering | Description |
|---|---|---|
| `timeline` | SVG | Timeline with milestones |
| `process_flow` | Native OOXML | Step-by-step process flow |
| `pyramid` | Native OOXML | Layered pyramid diagram |
| `venn` | SVG | Venn diagram (2-4 sets) |
| `swot` | Native OOXML | SWOT analysis 2x2 |
| `org_chart` | SVG | Organization chart |
| `gantt` | SVG | Gantt chart with tasks |
| `matrix_2x2` | SVG | 2x2 matrix (e.g., BCG) |
| `porters_five_forces` | Native OOXML | Porter's Five Forces |
| `house_diagram` | Native OOXML | House/temple diagram |
| `business_model_canvas` | Native OOXML | Business Model Canvas |
| `value_chain` | Native OOXML | Value chain diagram |
| `nine_box_talent` | Native OOXML | 9-Box talent grid |
| `kpi_dashboard` | Native OOXML | Grid of KPI metric cards |
| `heatmap` | Native OOXML | Color-coded heatmap grid |
| `fishbone` | SVG | Fishbone/Ishikawa diagram |
| `pestel` | Native OOXML | PESTEL analysis |
| `panel_layout` | Native OOXML | Flexible panel layout (set `data.layout` to `"columns"`, `"rows"`, `"stat_cards"`, or `"stylish_panels"`). Each `panels[]` entry accepts an `icon` (bundled name, inline `svg_data`, data URI, or `.svg` path; optional `fill`) embedded as native SVG. |
| `icon_columns` | Native OOXML | Alias for `panel_layout` with `layout: "columns"` |
| `icon_rows` | Native OOXML | Alias for `panel_layout` with `layout: "rows"` |
| `stat_cards` | Native OOXML | Alias for `panel_layout` with `layout: "stat_cards"` |

### image

Image embedded in a placeholder. Value: `ImageInput` (via `image_value`; the untyped `value` field is deprecated — do not use it).

```json
{"placeholder_id": "image", "type": "image", "image_value": {"path": "assets/photo.jpg", "alt": "Team photo"}}
```

Supports `path` (local file) or `url` (HTTP/HTTPS download).

For an SVG or PNG that already contains the entire slide, use a `blank` layout
and a one-cell `shape_grid` with `bounds: {"x": 0, "y": 0, "width": 100, "height": 100}`.
Leave the cell's `fit` unset: its image frame then spans the actual template slide,
including rectangular widescreen canvases. Put `"fit": "contain"` **inside the
`image` object** to preserve the entire source, or use `"cover"` to fill the slide
with a centred crop. A cell-level `fit: "contain"` deliberately creates a square
frame and is unsuitable for a full-slide image. With SVG strategy `native`, SVG sources remain vector images
with a rendered PNG fallback (requires `rsvg-convert` or `resvg`); non-native
strategies embed PNG for grid images. Omit title/content
items when the source already contains the complete slide. See the
[full-slide example and fit explanation](../../docs/INPUT_FORMAT.md#full-slide-svg-or-png-images)
and [runnable SVG/PNG deck](../../examples/full-slide-images.json).


With no `fit`, a native **picture** placeholder cover-crops the image to its
frame: the image keeps its aspect ratio but may lose its outer edges, and a crop
that discards more than 30% of an axis reports `IMAGE_HEAVY_CROP`. A **body /
content** placeholder (every template without a picture layout) keeps the whole
image instead — scaled to fit and anchored to the placeholder's top-left corner,
so a portrait photo in One Content's wide body is never cut to a horizontal
band. A picture that reaches the footer band (a full-bleed layout) suppresses
that slide's footer text and page number (`CHROME_OVER_IMAGE`). Use `fit: "contain"` for screenshots,
diagrams or other required source evidence so the whole image remains visible,
centered within the native frame without stretching. Do not cover-crop labels
or required facts. Inspect the rendered page: contain preserves the image but
does not guarantee that template text over the picture has readable contrast.
If the source labels become too small at the fitted scale, choose a larger native
frame or a different layout. A complete but unreadable diagram is not acceptable.

```json
{"placeholder_id": "image", "type": "image", "image_value": {"path": "assets/process.png", "alt": "Complete process diagram", "fit": "contain"}}
```

If a photo layout overlays text on required evidence, do not force that pairing.
When the slide count permits, put the exact title/subtitle on a separate native
text layout and the untouched source on a native full-image page with only its
`image` item populated. Omit title/subtitle items on that evidence page so they
cannot cover labels or connectors. Inspect its fitted scale: even full-slide
contain can leave small source labels, requiring enlarged detail pages or a
faithful editable diagram alongside the complete original. Never silently add
pages to a fixed-count deck.

The [tested two-page example](../../tests/quality/evidence/connectors/midnight-blue/source-aware-evidence-route.json)
uses `modern` layouts `slideLayout4` and `slideLayout1`; these IDs are specific to
that template. Discover appropriate native text/full-image layouts for another
template rather than copying the IDs or assuming a full-image alias exists.
This is an explicit authoring choice, not an automatic repair or approval of
the original overlaid/half-width composition. Do not dim the source, add a scrim,
or use a cover-cropped grid image as a substitute for whole-source contain.

When the actual editable source data is available, the
[tested three-page companion example](../../tests/quality/evidence/connectors/midnight-blue/readable-source-companion-route.json)
adds a native editable swimlane between the text page and complete original.
It preserves every actor, activity, empty cell and handoff from the source
fixture, with explicit 20pt lane/activity text. Treat the original screenshot
as an overview, not the readable detail page. Do not invent missing source data
or reconstruct ambiguous relationships from pixels. Verify the rendered labels,
cell associations and arrows; the example's font size is not a universal fit
guarantee. This route also requires the requested slide count to permit extra
pages and does not waive defects in the original composition.

## Footer Configuration

Enable slide footers at the presentation level:

```json
{
  "template": "midnight-blue",
  "footer": {"enabled": true, "left_text": "Acme Corp | Confidential"},
  "slides": [...]
}
```

| Field | Type | Description |
|---|---|---|
| `enabled` | `boolean` | Master switch — must be `true` to inject footers |
| `left_text` | `string` | Left footer text (e.g., company name, confidentiality notice) |

## Theme Overrides

Override template colors and fonts at the presentation level:

```json
{
  "template": "midnight-blue",
  "theme_override": {
    "colors": {"accent1": "#FF6600", "dk1": "#1A1A1A"},
    "title_font": "Georgia",
    "body_font": "Verdana"
  },
  "slides": [...]
}
```

| Field | Type | Description |
|---|---|---|
| `colors` | `map[string]string` | Override theme color slots (e.g., `accent1`-`accent6`, `dk1`, `lt1`); values must be 6-digit hex (`#RRGGBB`), otherwise validation fails with `invalid_color` |
| `title_font` | `string` | Override title font family |
| `body_font` | `string` | Override body font family |

## Slide-Level Fields

| Field | Type | Description |
|---|---|---|
| `speaker_notes` | `string` | Speaker notes text for the slide |
| `source` | `string` | Source attribution displayed on slide |
| `transition` | `string` | Slide transition type |
| `transition_speed` | `string` | Transition speed |
| `build` | `string` | Build animation for content |

## Patch Operations

Incrementally modify a presentation without regenerating all slides:

```json
{
  "base": {
    "template": "midnight-blue",
    "slides": [
      {"layout_id": "title", "content": [{"placeholder_id": "title", "type": "text", "text_value": "Original Title"}]},
      {"layout_id": "content", "content": [{"placeholder_id": "title", "type": "text", "text_value": "Slide 2"}]}
    ]
  },
  "operations": [
    {"op": "replace", "slide_index": 0, "slide": {"layout_id": "title", "content": [{"placeholder_id": "title", "type": "text", "text_value": "Updated Title"}]}},
    {"op": "add", "slide_index": 2, "slide": {"layout_id": "content", "content": [{"placeholder_id": "title", "type": "text", "text_value": "New Slide"}]}},
    {"op": "remove", "slide_index": 1}
  ]
}
```

| Op | Description |
|---|---|
| `replace` | Replace slide at `slide_index` with `slide` |
| `add` | Insert `slide` at `slide_index` (shifts subsequent slides right) |
| `remove` | Remove slide at `slide_index` (shifts subsequent slides left) |

Operations are applied in order. Adjust indices for preceding add/remove ops.

## Shape Grid

The `shape_grid` field on a slide places a grid of preset geometry shapes (rectangles, rounded rectangles, chevrons, etc.) using a row/column layout engine. Use it for consulting-style layouts: process flows, 2x2 matrices, numbered panels, KPI cards, and any custom arrangement that placeholders can't express.

### Slide Setup

Set `slide_type` to `"blank"` (or `"virtual"`) and omit `layout_id`. The engine auto-selects a blank layout with title and computes grid bounds below the title area:

```json
{
  "slide_type": "blank",
  "content": [
    {"placeholder_id": "title", "type": "text", "text_value": "Slide Title"}
  ],
  "shape_grid": { ... }
}
```

### Grid Structure

| Field     | Type                | Default      | Description |
|-----------|---------------------|--------------|-------------|
| `bounds`  | `{x, y, width, height}` | Auto-derived | Bounding rectangle as slide percentages (0-100) |
| `gap`     | `number`            | 8            | Uniform gap between cells, in typographic points. Typical values 4-12. |
| `col_gap` | `number`            | `gap`        | Column gap override, in points. |
| `row_gap` | `number`            | `gap`        | Row gap override, in points. Cumulative: 5 rows × `row_gap: 10` = 50pt of vertical space consumed. On data-dense slides use 1-3. |
| `columns` | `number \| number[]` | Cell count   | Equal columns (`3`) or explicit widths (`[30, 40, 30]`) |
| `rows`    | `GridRowInput[]`    | ---          | Array of row definitions |

Each row has `cells` (array of cell objects), an optional `height` (percentage of grid height; 0 = equal split), and an optional `auto_height` (boolean; estimate height from text content). Rows can also have a `connector` object to draw lines or arrows between adjacent cells.

#### Row Connector

| Field   | Type   | Default  | Description |
|---------|--------|----------|-------------|
| `style` | string | `"line"` | `"arrow"` (with arrowhead) or `"line"` (plain) |
| `color` | string | `"000000"` | Hex color **only** (e.g., `"2E5090"`). ⚠️ Scheme refs (e.g., `"accent1"`) are not yet supported for connector colors and will corrupt the PPTX output (tracked in P0-1). |
| `width` | number | `1.0` | Line width in points |
| `dash`  | string | `"solid"` | `"solid"`, `"dash"`, `"dot"`, `"lgDash"`, `"dashDot"` |

Connector semantics: the chain runs left-to-right through every **visible** cell occupying the row — including a `row_span` cell from an earlier row, which fans out to each child row once. Cells with no visible fill and no outline (spacers, empty placeholders, unboxed text labels) are skipped. Endpoints at different heights (a spanning parent vs. a child) are drawn as elbow connectors, not diagonals.

### Cell Definition

Each cell holds one of `shape`, `table`, `icon`, `image`, or `diagram` (mutually exclusive). Optional `col_span` / `row_span` for merged cells (default 1). Optional `fit` controls shape scaling: `"contain"` (fit in cell preserving 1:1 ratio), `"fit-width"` (match cell width), `"fit-height"` (match cell height), or omit for stretch (default). An empty/null cell leaves the grid position blank.

Optional `accent_bar` adds a decorative bar alongside the cell:

| Field      | Type   | Default    | Description |
|------------|--------|------------|-------------|
| `position` | string | `"left"`   | `"left"`, `"right"`, `"top"`, `"bottom"` |
| `color`    | string | `"accent1"`| Hex color or scheme ref |
| `width`    | number | `4.0`      | Bar thickness in points |

### Icon Cell

Place a bundled SVG icon or custom SVG file in a grid cell. Exactly one of `name`, `path`, or `url` must be set.

| Field      | Type   | Description |
|------------|--------|-------------|
| `name`     | string | Bundled icon name (e.g., `"chart-pie"`, `"filled:alert-circle"`) |
| `path`     | string | File path to a custom SVG icon (relative to JSON input directory) |
| `url`      | string | HTTP/HTTPS URL to download an SVG icon from |
| `fill`     | string | Fill color override (hex, e.g., `"#FF0000"`). Only for bundled icons. |
| `position` | string | Position relative to text in shape: `"left"`, `"top"`, `"center"`. Auto-detected if empty. |

Icons can also be nested inside a shape cell using `"shape": {"geometry": "roundRect", "fill": "accent1", "icon": {"name": "shield"}}` to overlay an icon on a filled shape.

### Image Cell

Embed a raster image (PNG, JPG) in a grid cell with optional overlay and text.

| Field     | Type   | Description |
|-----------|--------|-------------|
| `path`    | string | File path to the image |
| `url`     | string | HTTP/HTTPS URL to download the image from |
| `alt`     | string | Alt text for accessibility |
| `overlay` | object | Semi-transparent overlay: `{"color": "000000", "alpha": 0.4}` |
| `text`    | object | Text label on top of image: `{"content": "...", "size": 14, "bold": true, "color": "FFFFFF", "align": "ctr", "vertical_align": "b"}` |

### Shape Properties

| Field         | Type               | Default   | Description |
|---------------|---------------------|-----------|-------------|
| `geometry`    | `string`            | ---       | Preset name: `rect`, `roundRect`, `ellipse`, `diamond`, `triangle`, `hexagon`, `chevron`, `rightArrow`, `star5`, `plus`, `donut`, `flowChartProcess`, `flowChartDecision`, `flowChartTerminator` |
| `fill`        | `string \| object`  | none      | `"#hex"`, scheme name (`accent1`, `lt1`, `dk2`, etc.), `"none"`, or `{"color": "...", "alpha": 0.5}` |
| `line`        | `string \| object`  | none      | Same color syntax, or `{"color": "...", "width": 2, "dash": "dash"}` |
| `text`        | `string \| object`  | ---       | Plain string or full text object (see below) |
| `icon`        | `object`            | ---       | Optional icon overlay: `{"name": "shield", "fill": "#FFFFFF"}` (see Icon Cell) |
| `rotation`    | `number`            | 0         | Rotation in degrees |
| `flip_h`      | `boolean`           | false     | Mirror the outline left to right (a chevron / arrow points left); text stays upright |
| `adjustments` | `map[string]int64`  | ---       | OOXML adjustment values for geometry tweaking |

#### Fill: Theme Color Names

Use these scheme names for template-consistent colors: `accent1`-`accent6`, `dk1`, `dk2`, `lt1`, `lt2`, `tx1`, `tx2`, `bg1`, `bg2`, `hlink`, `folHlink`.

#### Text Object

| Field            | Type     | Default   | Description |
|------------------|----------|-----------|-------------|
| `content`        | `string` | ---       | Text content (supports `\n` for line breaks, `<b>`, `<i>`, `<u>` inline) |
| `size`           | `number` | ---       | Font size in points |
| `bold`           | `boolean`| `false`   | Bold text |
| `italic`         | `boolean`| `false`   | Italic text |
| `align`          | `string` | `"ctr"`   | Horizontal: `"l"`, `"ctr"`, `"r"` |
| `vertical_align` | `string` | `"ctr"`   | Vertical: `"t"`, `"ctr"`, `"b"` |
| `color`          | `string` | ---       | `"#hex"` or scheme name |
| `font`           | `string` | `"+mn-lt"`| Font name or theme reference |
| `inset_top` / `inset_bottom` / `inset_left` / `inset_right` | `number` | 14.17 (0.5 cm) | Text insets in points; each side defaults to the uniform 0.5 cm shape margin, an authored side replaces only that side |

### Example: Process Flow (Chevron Header + Detail Cards)

```json
{
  "slide_type": "blank",
  "content": [
    {"placeholder_id": "title", "type": "text", "text_value": "Our Process"}
  ],
  "shape_grid": {
    "gap": 3,
    "columns": 4,
    "rows": [
      {
        "height": 22,
        "cells": [
          {"shape": {"geometry": "chevron", "fill": "accent1", "text": {"content": "Discover", "bold": true, "color": "lt1", "align": "ctr", "vertical_align": "ctr"}}},
          {"shape": {"geometry": "chevron", "fill": "accent1", "text": {"content": "Design", "bold": true, "color": "lt1", "align": "ctr", "vertical_align": "ctr"}}},
          {"shape": {"geometry": "chevron", "fill": "accent1", "text": {"content": "Deliver", "bold": true, "color": "lt1", "align": "ctr", "vertical_align": "ctr"}}},
          {"shape": {"geometry": "chevron", "fill": "accent1", "text": {"content": "Sustain", "bold": true, "color": "lt1", "align": "ctr", "vertical_align": "ctr"}}}
        ]
      },
      {
        "cells": [
          {"shape": {"geometry": "roundRect", "fill": "lt2", "text": {"content": "Stakeholder interviews\nCurrent state assessment", "align": "l", "vertical_align": "t", "inset_top": 8, "inset_left": 6, "inset_right": 6}}},
          {"shape": {"geometry": "roundRect", "fill": "lt2", "text": {"content": "Solution architecture\nRoadmap development", "align": "l", "vertical_align": "t", "inset_top": 8, "inset_left": 6, "inset_right": 6}}},
          {"shape": {"geometry": "roundRect", "fill": "lt2", "text": {"content": "Agile implementation\nChange management", "align": "l", "vertical_align": "t", "inset_top": 8, "inset_left": 6, "inset_right": 6}}},
          {"shape": {"geometry": "roundRect", "fill": "lt2", "text": {"content": "Performance monitoring\nKnowledge transfer", "align": "l", "vertical_align": "t", "inset_top": 8, "inset_left": 6, "inset_right": 6}}}
        ]
      }
    ]
  }
}
```

### Example: 2x2 Matrix with Column Spanning Header

```json
{
  "slide_type": "blank",
  "content": [
    {"placeholder_id": "title", "type": "text", "text_value": "Priority Matrix"}
  ],
  "shape_grid": {
    "gap": 4,
    "columns": 2,
    "rows": [
      {
        "height": 15,
        "cells": [
          {"col_span": 2, "shape": {"geometry": "roundRect", "fill": "accent1", "text": {"content": "Impact vs Effort", "bold": true, "color": "lt1", "align": "ctr", "vertical_align": "ctr"}}}
        ]
      },
      {
        "cells": [
          {"shape": {"geometry": "roundRect", "fill": "accent1", "text": {"content": "Quick Wins\n\nHigh Impact / Low Effort", "color": "lt1", "align": "l", "vertical_align": "t", "inset_top": 10, "inset_left": 10}}},
          {"shape": {"geometry": "roundRect", "fill": "accent2", "text": {"content": "Strategic Bets\n\nHigh Impact / High Effort", "color": "lt1", "align": "l", "vertical_align": "t", "inset_top": 10, "inset_left": 10}}}
        ]
      },
      {
        "cells": [
          {"shape": {"geometry": "roundRect", "fill": "lt2", "text": {"content": "Fill-Ins\n\nLow Impact / Low Effort", "align": "l", "vertical_align": "t", "inset_top": 10, "inset_left": 10}}},
          {"shape": {"geometry": "roundRect", "fill": "lt2", "text": {"content": "Deprioritize\n\nLow Impact / High Effort", "align": "l", "vertical_align": "t", "inset_top": 10, "inset_left": 10}}}
        ]
      }
    ]
  }
}
```

### Tips

- **Gaps**: Use `gap: 3`-`6` for clean spacing. Use `row_gap` / `col_gap` for asymmetric spacing.
- **Column widths**: `columns: [8, 92]` creates a narrow numbering column + wide content column.
- **Row heights**: Set `height` on header rows (e.g., `18`-`22`) and leave content rows at 0 (equal split).
- **Text insets**: Always set `inset_top`, `inset_left`, `inset_right` (6-12pt) on content-heavy shapes to avoid text touching edges.
- **Theme colors**: Prefer scheme names (`accent1`, `lt2`) over hex codes for template portability.
- **Design mode**: The default `design_mode: "constrained"` rejects raw hex colors and absolute `size` values in shape text, which is why the examples above use scheme colors and template-managed sizes. Set `"design_mode": "free"` at the deck level only when an explicit hex color or point size is intentional.

## Character Limits

Each placeholder has a `max_chars` value computed from its physical dimensions and default font size. Exceeding this limit causes text overflow or auto-shrinking.

Guidelines:
- **Title**: typically 60-350 chars depending on layout
- **Subtitle**: typically 25-120 chars
- **Body**: typically 400-1000 chars (varies widely by layout)

Always check the `max_chars` from `skill-info --mode=full` for the specific template and layout you are using.

## Slide Background

Any slide can have a custom background image:

```json
{
  "layout_id": "title",
  "background": {"image": "assets/hero.jpg", "fit": "cover", "overlay": {"color": "dk1", "alpha": 0.6}},
  "content": [
    {"placeholder_id": "title", "type": "text", "text_value": "Title Over Image"}
  ]
}
```

Use `"url"` instead of `"image"` to download from a URL. Fit modes: `"cover"` (default, fills slide), `"stretch"`, `"tile"`.

For an illustrative full-slide photo with text crossing bright detail, a
background overlay can improve contrast while retaining the original image
bytes. Inspect the selected native layout first. When using this alternative,
omit the authored `image` placeholder item: native pictures paint above the
background overlay and would hide its effect. Keep the native text placeholders
and exact wording. The example's opacity is a tested starting point, not a
contrast guarantee; theme colors and photo highlights vary. Render and inspect
every title/subtitle and image edge again. `cover` can crop a mismatched aspect
ratio; the overlay also reduces highlight brightness and fine-detail visibility.
Do not use this photographic treatment for required diagrams, screenshots or
images whose original tones must remain faithful. Choose a non-overlapping,
sufficiently large image layout for those sources instead.

## Font Size Override

Override the template default font size on any text-based content item:

```json
{"placeholder_id": "title", "type": "text", "text_value": "Big Title", "font_size": 72}
```

### Dense source text and readable continuations

Complete source text can still be unreadable: a successful generation or a
`max_chars` estimate does not establish usable body type. When required wording
cannot be shortened, preserve its full sentences, order and nested hierarchy.
Choose a roomier native layout or author continuation pages when the requested
slide count permits. Do not silently add pages to a fixed-count deck.

For equally sized plain bullet columns, `repair_slide` supports
`split_bullets` with `max_items`: a positive per-column item budget, not a line
budget. It keeps parent/child groups together and coordinates column boundaries.
Unsupported compound lists or oversized groups need explicit sibling slides.
Keep non-bullet composition and native layout; retain notes/source on page one.

For the tested dense native-layout cases, an intentional `font_size: 18` body
override plus a three-item budget produced readable continuations without
discarding source. These are starting values, not universal requirements or
proof of fit. JSON font sizes are in points. Use absolute sizing only when
intentional (`design_mode: "free"`); preserve required template/user typography,
and never apply a body override to titles or legal disclosures indiscriminately.

Regenerate and inspect every continuation at full slide resolution. Verify the
actual emitted type size after autofit, complete wording (including numbers,
units and qualifiers), indentation, wrapping and spacing. Adjust the layout or
budget if needed. Safe continuation pages do not approve the original dense
single-page version.
