# Style Defaults

Deck-level defaults let you set table styling and shape grid cell styling once at the top of a deck JSON file, instead of repeating it on every slide. Defaults are shallow-applied to every matching block before validation or conversion — so they work with all entry points (CLI `generate`, MCP `generate_presentation`, `validate`, and `dry_run`).

## Font sizes are whole points

Generated decks carry whole-point font sizes only, in native text and in embedded chart and diagram SVGs. Every computed size (title fit, table and shape shrink, type scale, frame scale) is rounded **down** to a whole point before it is measured or written, so text that fit still fits; an authored fractional size (`13.5`) is written as the whole point below it (`13`). A fractional readability floor is rounded so that no written size falls under the floor that applies to it. A stored `normAutofit fontScale`, where one is still written, is applied by the renderer and is not a written size.

## Supported Kinds (V1)

| Kind | JSON key | Applies to |
|------|----------|------------|
| `table_style` | `defaults.table_style` | Every `type:"table"` content block and every table embedded in a `shape_grid` cell |
| `cell_style` | `defaults.cell_style` | Every `shape` in a `shape_grid` cell |

`cell_style` (and a cell's `named_style`) reach the cell's own `shape` only. Shapes stacked in a cell's `layers` are drawing parts (ring segments, badges) and keep exactly the fill, line and text they are written with.

## Syntax

Add a top-level `"defaults"` object alongside `"slides"`:

```json
{
  "template": "midnight-blue",
  "defaults": {
    "table_style": {
      "use_table_style": true,
      "style_id": "@template-default",
      "borders": "all",
      "striped": true
    },
    "cell_style": {
      "geometry": "roundRect",
      "fill": "accent1"
    }
  },
  "slides": [ ... ]
}
```

### `table_style` Fields

These mirror the `style` object on a table (`TableStyleInput`):

| Field | Type | Description |
|-------|------|-------------|
| `header_background` | string | Semantic color for the header row background (e.g. `"accent1"`) |
| `borders` | string | Border mode: `"all"`, `"horizontal"` (rules between rows), `"vertical"` (rules between columns), `"outer"` (a frame round the table only), `"none"` (any other value is reported as `UNKNOWN_ENUM` and draws the full grid) |
| `striped` | bool | Alternate row shading |
| `use_table_style` | bool | Enable OOXML table style rendering |
| `style_id` | string | Table style GUID or `"@template-default"` sentinel |

### `cell_style` Fields

These mirror `ShapeSpecInput`, the shape definition on a grid cell:

| Field | Type | Description |
|-------|------|-------------|
| `geometry` | string | Preset geometry name (e.g. `"roundRect"`, `"rect"`) |
| `fill` | string/object | Semantic color string or `{"color": "...", "alpha": N}` |
| `line` | string/object | Outline specification |
| `text` | object | Default text properties |
| `rotation` | number | Rotation in degrees |
| `adjustments` | object | Geometry adjustment handles |
| `flip_h` | boolean | Mirror the outline left to right (a chevron / arrow points left); text stays upright |
| `icon` | object | Icon overlay specification |

## Swap-Only Semantics

Defaults use **swap-only** (shallow) merge — there is no deep merge of nested objects.

The rule: if a block sets a field inline, that field wins entirely. If a field is absent (zero value), the default fills it in.

```json
{
  "defaults": {
    "table_style": {
      "borders": "all",
      "striped": true,
      "style_id": "@template-default"
    }
  },
  "slides": [{
    "content": [{
      "type": "table",
      "table_value": {
        "headers": ["A", "B"],
        "rows": [["1", "2"]],
        "style": {
          "borders": "none"
        }
      }
    }]
  }]
}
```

Result for this table:
- `borders` = `"none"` — inline wins
- `striped` = `true` — filled from default (not set inline)
- `style_id` = `"@template-default"` — filled from default (not set inline)

If a table has **no** `style` object at all, the entire default is adopted as a single unit.

## Engine Table Defaults (no style authored)

An omitted `style_id` inherits the template's declared default table style. A non-empty definition controls header and body colors, fills, borders and boldness, without engine formatting drawn over it. An explicit GUID selects that style instead. This applies to placeholder tables, grid tables and nested grids, including deck-level defaults.

When the selected style has no formatting definition, the renderer draws the consulting fallback below using theme colors. `header_background`, `borders` and `striped` override only their own appearance property; `use_table_style: true` suppresses these local appearance overrides when the template defines the style.

| Aspect | Default | Opt out |
|--------|---------|---------|
| Header row | **no fill** (never a solid black or accent bar), 11pt bold text color (`dk1`) over a 1pt `dk1` rule | `header_background` (e.g. `"accent1"`, `"lt2"`) adds a header fill only; `use_table_style: true` with a template that defines its style, or an explicit template `style_id`, leaves the engine default |
| Body rows | 12pt, separated by 0.5pt `dk1`-at-15% hairline rules; no vertical rules, no rule under the last row | set `borders` (`"all"`, `"horizontal"`, `"vertical"`, `"outer"`, `"none"`) for the legacy grid rules |
| Banding | **no zebra stripes** | `striped: true` |
| First column | bold (the row label) when it is a label column: every filled cell is single-line, at most 48 characters and not a bulleted list; a column of lists or sentences stays regular | a cell's `bold: false` |
| Numeric columns | right-aligned (data and header) — applies to every table, not only the engine default | `column_types` unset; a column whose every non-empty cell reads as a number (`24.1`, `+4%`, `$1.2M`, `2.8x`, `(3.0)`); opt out with `column_types` or a per-column `column_alignments` entry |
| Total row | bold with a 1pt `dk1` top rule | first cell is `Total` / `Totals` / `Grand total` / `Sum` / `Subtotal` (case-insensitive) — and the DeckSpec `totals_row: true` styles only a row so labelled (with none, an advisory says so and no row is restyled); rename the label to opt out |
| Row height | content-driven minimum (one line at the table font plus insets, with a 0.4in floor); when the rows would overflow the frame at that floor the table drops to the compact pitch (line height plus insets, about 0.3in at 12pt; see `table_rows_truncated` in [FIT_FINDINGS.md](FIT_FINDINGS.md)) before any row is hidden; rows are never stretched to fill the placeholder, and the table is top-anchored under the title | — |

Type size: all styles start at 12pt rows / 11pt header. Selecting a template style changes appearance without increasing text size or row height. Wide tables are capped at the 18pt-equivalent width budget (18pt × 4 / columns), so a default table stays at 12pt up to six columns and shrinks from seven, never below the 10pt table readability floor; the `table_font_scaled` finding and the validate-time preflight predict the same sizes. TDR density limits (header plus data rows ≤ 10, cols ≤ 6) are unchanged.

**`header_background`, `borders` and `striped` are additive** (go-slide-creator-87eu0): each changes only its own aspect on top of the engine default. A `header_background` alone fills the header row and keeps the 12pt / 11pt type, the horizontal rules (no vertical rules, no outer frame) and the unbanded rows; `borders: "all"` or `striped: true` opt in to the grid or zebra stripes individually. Header text on a filled header is `lt1` or `dk1`, whichever contrasts more with the resolved fill (scheme names resolve through the template theme, hex values directly); without a theme, dark scheme names (`accent1`–`accent6`, `dk1`, `dk2`, `tx1`, `tx2`) get `lt1`.

## Application Order

Defaults are applied **after** JSON unmarshal but **before** struct validation or conversion into internal types. The call sequence is:

1. JSON → `PresentationInput` (including `split_slide` expansion)
2. **`applyDefaults()`** — fills missing fields from `defaults`
3. Struct validation / type coercion
4. Generation pipeline

This means defaults participate in all downstream validation (fit-report, strict-fit checks, etc.) exactly as if the author had written them inline.

## Scope Rules

- **Per-deck only**: defaults apply within a single JSON input file. There is no cross-deck inheritance in V1.
- **No cascade**: defaults do not cascade into nested structures beyond the immediate target. For example, `cell_style` applies to `shape_grid` cell shapes but does not reach into a table embedded inside that cell — use `table_style` for that.
- **Nested sub-grids count**: a `shape_grid` cell whose content is a nested `grid` is still part of the shape grid, so `cell_style` and `table_style` reach the shapes and tables inside it, at any depth.

## Namespace: `@template-default` Sentinel

The `style_id` field accepts the special value `"@template-default"`, which resolves to the template's declared default table style GUID at generation time (see `internal/template/table_style_resolver.go`).

Resolution rules:
- `"@template-default"` → template's `tableStyles.xml` `def` attribute, falling back to the engine default GUID if the template declares none
- `"{GUID}"` present in the template → template spelling (GUID hex-letter case is ignored)
- Empty string → template default, the same resolution as `"@template-default"`

The `@template-default` sentinel lives in a separate namespace from user-authored style IDs — there is no collision risk with OOXML GUIDs.

If the resolved GUID has no non-empty `<a:tblStyle>` definition in the template, the output keeps that GUID but renders the table explicitly in the engine default look above (bold header on an accent1 fill, its text lt1 or tx1 by contrast, over a 1pt rule; hairline row rules, no zebra); `header_background` swaps the fill (`none` leaves the header unfilled). A template whose default style is a bare grid (no header row, e.g. a designer file's "No Style, Table Grid") gets the same engine look instead of a black grid when no `style_id` is authored. When a defined template style's own header text does not reach 3:1 on its fill (white on tan), the header and totals text switch to the better of lt1 / tx1. This prevents an empty style list or portability-only stub from leaving the table visually plain. Defined template styles remain in control.

**Validation:** a `style_id` must be empty, the `@template-default` sentinel, or a well-formed OOXML table style GUID (`{8-4-4-4-12}` hex, e.g. `{5C22544A-7EE6-4342-B048-85BDC9FD1C3A}`). Any other value — a typo or a string containing XML metacharacters such as `"&<` — is rejected with an `INVALID_PARAMETER` validation error and is never emitted into slide XML or `ppt/tableStyles.xml` (the renderer drops it defensively even when validation is skipped). A well-formed GUID that the template does not declare is allowed but produces the advisory `unknown_table_style_id` warning. Both are reported at the field the author wrote: `/slides/N/content/M/table_value/style/style_id` (`…/cells/C/table/style/style_id` in a grid cell), or — once, however many tables adopt it — `/defaults/table_style/style_id` when the value is the deck default. A constrained-mode `design_mode_violation` on a default is addressed the same way — see [Colours in constrained design mode](#colours-in-constrained-design-mode).

## Colours in constrained design mode

`design_mode: "constrained"` (the default) keeps a deck on the template's theme: a colour is a scheme name (`accent1`–`accent6`, `dk1`, `dk2`, `lt1`, `lt2`, `tx1`, …), and a raw hex value is refused with `design_mode_violation` (error, fix `use_semantic_color` naming the nearest scheme colour). `design_mode: "free"` accepts hex everywhere. The rule is about the value, not where it sits (go-slide-creator-gpbjx):

- **A table is one thing wherever it is.** `style.header_background` and a cell's `conditional.fill` answer to the rule in a placeholder (`table_value`, or the legacy `value`), in a `shape_grid` cell (`table`) and in a nested sub-grid. The hex forms the fields accept are for free mode.
- **So is everything else that takes a colour**: a cell `shape` (`fill`, `line`, `text.color`), `accent_bar`, `icon`, `image` overlay / text, a row `connector`, a chart or diagram `style.colors` / `style.background` (in a placeholder, a grid cell, a `composite` cell's `sub_diagram`, a `compose` segment, or under the legacy `value` key), a `composite` cell's `text`, and a pattern's colour `overrides` (on the slide, in a grid cell, in a `compose` segment at any depth). A nested `grid` is checked like the grid it sits in.
- **A value adopted from `defaults` is the default's.** A hex `defaults.table_style.header_background` or `defaults.cell_style.fill` / `line` / `text.color` is reported at `/defaults/table_style/header_background`, `/defaults/cell_style/fill` (…) — once, however many tables or cells adopt it. A table or cell that writes its own value is reported at its own field.

Paths are JSON Pointers at the offending field ([PATH_GRAMMAR.md](PATH_GRAMMAR.md)): `/slides/N/content/M/table_value/style/header_background`, `/slides/N/content/M/table_value/rows/r/c/conditional/fill`, `/slides/N/shape_grid/rows/R/cells/C/table/rows/r/c/conditional/fill`, `…/cells/C/grid/rows/R/cells/C/table/…`, `…/cells/C/composite/text/fill`, `…/cells/C/pattern/overrides/<key>`, `/slides/N/compose/segments/S/diagram/style/colors/i`. Every surface gives the same verdict: `validate`, `validate_input`, `generate` (with or without `--dry-run`), `generate_presentation`, and a DeckSpec `raw_json2pptx` slide.

The same check refuses an absolute font size on grid text (`…/shape/text/size`, fix `remove_field`); a grid stamped `source: "pattern:<name>"` keeps the expander's sizes, at every depth of that grid.

## Template Surface Properties

Templates expose two additional style-related properties via their embedded metadata (`ppt/go-slide-creator-metadata.json`). These are **not** user-settable in the input JSON — they are authored into the template and consumed automatically by the generator and pattern system.

### `surface_tints`

A map of surface roles to scheme color names. Patterns use `ResolveSurface(role)` to pick background fills that harmonize with the template's visual identity.

| Role       | Purpose                                        | Typical Value |
|------------|------------------------------------------------|---------------|
| `subtle`   | Lightest tint (alternate row, card background) | `"lt2"`       |
| `paper`    | Card/panel background                          | `"lt1"`       |
| `elevated` | Raised surface for contrast                    | `"lt2"`       |
| `inverse`  | Dark surface for high-contrast sections        | `"dk2"`       |

### `data_palette`

An ordered list of scheme color names for chart series. `svggen` uses this to ensure chart colors match the template's visual identity instead of using a fixed order.

Example (from midnight-blue):
```json
["accent1", "accent2", "accent3", "accent4", "accent6", "accent5"]
```

All 9 bundled templates define both `surface_tints` and `data_palette`.

## Per-Cell Conditional Formatting

A table cell can carry a `conditional` block that tints it when the cell's own
content satisfies a rule:

```json
{"content": "On track", "conditional": {"rule": "equals", "threshold": "On track", "fill": "accent3"}}
```

| `rule` | Matches when | `threshold` |
|---|---|---|
| *(omitted)* / `always` | always — the plain "highlight this cell" form | — |
| `positive` | the cell reads as a number > 0 | — |
| `negative` | the cell reads as a number < 0 (accounting parentheses count) | — |
| `threshold` / `gte` | cell ≥ threshold | number (a numeric string is accepted) |
| `lte` | cell ≤ threshold | number |
| `between` | lo ≤ cell ≤ hi, in either order | two-number array, e.g. `[0, 5]` |
| `equals` | the cell's text matches, ignoring case and padding — or the numbers match, so `50` matches `"50%"` | string or number |
| `contains` | the threshold appears in the cell's text, ignoring case | non-empty string |

`fill` is a scheme color (`accent3`) or, in `design_mode: "free"`, a 6-digit hex
([constrained mode refuses hex](#colours-in-constrained-design-mode)); it renders as a 20% tint,
so the cell's own text stays legible. A rule the cell does NOT satisfy leaves it
with the table's normal fill.

Numbers are read out of the cell's text, so `"+4%"`, `"(3.2)"` and
`"EUR 1,186.4"` all compare; a percent sign is a unit, not a scale, so a
threshold for `"50%"` is written `50`.

**Diagnostics.** A rule outside the list above, or a threshold the rule cannot
use (a word where a number is compared, a `between` without two bounds), is an
`INVALID_PARAMETER` error at
`/slides/N/content/M/table_value/rows/r/c/conditional/rule` / `…/threshold`
(`/slides/N/shape_grid/rows/R/cells/C/table/rows/r/c/conditional/…` for a
grid-cell table, which gets the same checks) with the allowed list and a
`did_you_mean` for a typo. Before go-slide-creator-6hlu a string threshold
aborted the entire deck at parse time with a Go type error, and the rule itself
was never evaluated — a cell tagged `negative` was tinted whatever it said.

## What Is NOT Defaultable

In V1, only `table_style` and `cell_style` are supported. The following are **not** part of the defaults system:

- Slide-level properties (background, transition, speaker notes)
- Content-level font size overrides
- Chart or diagram styling
- Pattern parameters
- Footer configuration
- Theme overrides
- Surface tints and data palette (template-authored, not user-settable)

## Example: Multi-Table Deck with Defaults

This is a realistic pattern for agent-generated decks with many tables:

```json
{
  "template": "midnight-blue",
  "defaults": {
    "table_style": {
      "use_table_style": true,
      "style_id": "@template-default"
    }
  },
  "slides": [
    {
      "slide_type": "content",
      "content": [
        {
          "placeholder_id": "title",
          "type": "text",
          "text_value": "Revenue by Region"
        },
        {
          "placeholder_id": "body",
          "type": "table",
          "table_value": {
            "headers": ["Region", "Revenue", "Growth"],
            "rows": [
              ["North America", "$12.4M", "+8%"],
              ["Europe", "$8.7M", "+5%"],
              ["Asia-Pacific", "$6.2M", "+14%"]
            ]
          }
        }
      ]
    },
    {
      "slide_type": "content",
      "content": [
        {
          "placeholder_id": "title",
          "type": "text",
          "text_value": "Cost Breakdown"
        },
        {
          "placeholder_id": "body",
          "type": "table",
          "table_value": {
            "headers": ["Category", "Amount"],
            "rows": [
              ["Engineering", "$4.2M"],
              ["Marketing", "$2.1M"],
              ["Operations", "$1.8M"]
            ],
            "style": {
              "borders": "horizontal"
            }
          }
        }
      ]
    }
  ]
}
```

In this deck:
- The first table has no inline `style` — it gets the full `table_style` default (`use_table_style: true`, `style_id: "@template-default"`).
- The second table sets `borders: "horizontal"` inline — that field wins, but `use_table_style` and `style_id` are still filled from defaults.

## Implementation

- Type definitions: `cmd/json2pptx/json_schema.go` (`DefaultsInput`, `PresentationInput`)
- Application logic: `cmd/json2pptx/defaults.go` (`applyDefaults`, `applyTableStyleDefaults`, `applyShapeGridDefaults`, `applyCellStyleDefaults`)
- Tests: `cmd/json2pptx/defaults_test.go`
- Sentinel resolution: `internal/template/table_style_resolver.go` (`ResolveTableStyleID`)

## Measured native matrix styling

RACI and status-board patterns use a measured native-table font floor of
12pt for headers and body. This internal floor is not an authorable density
bypass; ordinary raw tables retain the table-density limits. Cell
`text_color` is explicit ink and is validated like other authored colours.
Grid `col_rule` defaults to no rule; when set, its 0.75pt dk1-at-30% seam is
decoration and does not raise density. Compact sibling text equalisation
preserves display figures and heading roles.
