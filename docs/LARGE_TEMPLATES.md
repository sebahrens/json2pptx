# Large designer templates

A designer template can carry 50-90 layouts: colour variants, photo variants,
three- to six-up grids, team and stat layouts. This page is the one place that
says how such a template is onboarded, how its layouts are addressed and
chosen, and what the engine does to a large package. It points at, and does not
repeat, the field-by-field schema in
[TEMPLATE_SPEC.md#layouthints](TEMPLATE_SPEC.md#layouthints) and the
placeholder / tag tables in
[skills/template-deck/TEMPLATE_GUIDE.md](../skills/template-deck/TEMPLATE_GUIDE.md).

## What the engine guarantees without a catalog

Without a `layout_hints` catalog a template works as before: the classifier
tags each layout from its placeholders and display name, the seven mandatory
roles resolve (see [TEMPLATE_SPEC.md](TEMPLATE_SPEC.md#mandatory-layouts)) and
every other layout is reachable by `slideLayoutN` or its display name. The
catalog is what makes the rest of a big template usable on purpose instead of
by classifier guess: stable names, named slots, declared variants, a selection
policy, and layouts bound to semantic kinds. Nothing in it is required.

## Onboarding path (author or integrator)

1. **Conformance.** `json2pptx validate-template <template>` (or
   `template-check`) must have no FAIL. Fix WARNs that name a real problem;
   waive a known one with `--allow "<check name prefix>"`. The checks that
   matter most for a big template are variant-aware: duplicate signatures,
   canonical-name and title-geometry checks skip a layout declared with
   `variant_of`; one theme per package (`Theme: all slide masters share one
   theme`); a dark master is confirmed by the identity colour-map WARN. The
   full table is in [TEMPLATE_SPEC.md](TEMPLATE_SPEC.md#conformance-checking).
2. **Draft the catalog.** `json2pptx onboard-template <template> --out onboarding`.
   It writes `onboarding/layout_hints.draft.json` and a contact sheet under
   `onboarding/contact-sheet/`: paged PNGs (`sheet-01.png`, ... about nine
   layouts per page) plus `index.html` and `index.md`, which link the pages and
   list every layout. It changes nothing in the template. Thumbnails come from
   the layout-preview renderer (LibreOffice and ImageMagick). Without one, or
   with `--no-preview`, the pages and the index show slot wireframes and say
   why; layouts that fail to render are flagged on the sheet, never fatal.
   `--dpi` sets the render density; the summary (`--json`) lists
   `contact_sheet_pages`.
3. **Review against the sheet.** Open the PNG pages: every layout grouped by
   family (layouts without one under one roles heading), each slot outlined and
   labelled `slot name idx N [placeholder id]`, the caption naming the layout,
   alias, family, role, confidence and what needs review.
   Fix aliases, kinds, slot names, `family` / `variant_of` / `selection` in the
   sidecar and set `"reviewed": true` on every entry you checked. Layouts the
   tool could not classify are listed under `unclassified`; describe them by
   hand or leave them addressable by `slideLayoutN` only. Re-runs keep reviewed
   entries and report `drift` (layouts added, removed or changed).
4. **Embed.** `json2pptx onboard-template <template> --out onboarding --apply`
   writes `layout_hints` into `ppt/go-slide-creator-metadata.json` (other
   metadata keys are kept) and re-validates it. A stale key, an alias that
   collides with a canonical id, a duplicate slot name or any other
   contradiction is `TEMPLATE_LAYOUT_HINT_INVALID`. `--apply` refuses (exit 2,
   nothing embedded) while any layout is still listed under `unclassified` or
   `to review`: review it, or pass `--accept-unreviewed` to embed the draft as
   it stands (the summary then warns, and the entries stay unreviewed). Add
   `--output branded.pptx` to write the result to a new file and leave the
   designer's original untouched; on Windows a replace that fails because
   PowerPoint has the file open is retried once, then the lock is named.
   `--sidecar` writes `layout_hints` to `<template>.metadata.json` beside the
   template instead (other keys of that file are kept; the `.pptx` is not
   modified), the form to use for a designer's file you must not rewrite.
   The draft types layouts the classifier tagged `quote`, `statement` or
   `big-number` (a few frames) and names their slots in the kind's own
   vocabulary (`statement`, `context`; `quote`, `attribution`; `value`,
   `label`, `context`; largest frame first), never types a layout whose title
   sits beside its content as `table` or `chart`, and writes `preferred_for` on
   the layout a tied role (`AMBIGUOUS_CANONICAL_ROLE`) already resolves to. The
   summary ends with the kinds no layout is bound to: those slides draw or use
   the template's plain layouts.
5. **Gate it.** Template build pipelines run
   `json2pptx onboard-template <template> --check` (exit non-zero when a layout
   is undescribed or the catalog names a layout that is gone) and
   `json2pptx examine-template <template> --gate`.
6. **Smoke test.** Render a short deck with the template (title, section, a
   content slide, a layout-native kind, closing) and look at every slide.

Authoring checklist: unique, stable shape names; a `Title Only` layout; every
variant declared with `variant_of`; no fixed text in decoration shapes; sample
slides removed or harmless (they are never copied to the output); the title
bigger than the body on content layouts; a section-number frame on each divider;
`hf` flags set only where a layout opts out of the footer.

## Addressing a layout: `layout_id`

`layout_id` is resolved in this order, first match wins:

1. `slideLayoutN` (exact).
2. A canonical id (`title`, `content`, `two-column`, `section`, `closing`,
   `blank-title`, `blank-canvas`, ...), a portable alias (`3-col`, `sidebar-right`,
   ...) or a catalog `aliases` entry (case-insensitive).
3. The layout display name, case- and whitespace-insensitive.

A display name shared by several layouts (multi-master templates repeat them) is
an error that lists the candidate ids; use `slideLayoutN` then. An unknown id
lists `name (slideLayoutN)` pairs. A canonical id always wins over a display
name. Catalog aliases survive reordering and renumbering of layouts;
`slideLayoutN` does not, so prefer an alias in decks that outlive the template.

Ranking among candidates, for a canonical id and for auto selection:

- A layout whose `preferred_for` or `kind` names the canonical id outranks the
  rest.
- Layouts with `deprecated: true`, `selection: "never"` or `"explicit-only"`
  (the default for a layout with `variant_of`) are never auto-selected and never
  chosen by a canonical id; an alias, display name or `slideLayoutN` still
  reaches them (a deprecated one reports the info finding `LAYOUT_DEPRECATED`).
- Equal heuristic scores break on: base before variant, then a layout whose role
  matches the slide type (section-header for a section slide, content for a
  content slide, a side picture frame for an image slide, the cover for a title
  slide), then fewest content slots for a canonical id, then the lowest layout
  number. The result never depends on the order of the archive.
- A title across the bottom or down a side of a layout is reserved from its own
  edge; when what is left is under a quarter of the slide tall or 40% wide, a
  pattern, `shape_grid` or `compose` slide on it reports
  `LAYOUT_GEOMETRY_UNSUITABLE` (the layout, not the content, is the cause).

## Addressing a placeholder: `placeholder_id`

- Canonical ids: `title`, `subtitle`, `body`, `body_2`, ..., `image`, `image_2`,
  `table`, `chart`. Each role is numbered on its own, left to right then top to
  bottom, so `body_N` counts text slots only and picture, table and chart slots
  never shift it. `examine_template` and `list_templates` report exactly these
  ids.
- `idx:N`: the OOXML placeholder index, whatever the slot's name. An unknown
  index fails validation and lists the valid `idx:N` values.
- Catalog slot names: a `slots` entry (`{"stat_1.value": {"idx": 11}}`) makes
  `stat_1.value` a valid `placeholder_id` on that layout.
- Legacy OOXML shape names (`Content Placeholder 2`) still resolve; do not author
  new decks with them.

## Choosing a layout-native kind or a pattern

A catalog entry with `kind` and `slots` binds a DeckSpec kind (`team`,
`kpi_snapshot`, `stat`, `quote`, `image_case`, `big_statement`, `photo_grid`,
`title`, `closing`) to
that layout; a slide the layout fits renders into its placeholders, any other slide keeps the pattern
drawing and reports `SEMANTIC_LAYOUT_ROUTE`. Rules and slot names: [TEMPLATE_SPEC.md](TEMPLATE_SPEC.md#binding-a-kind-to-a-layout).
Use a layout-native kind when the template's own design is the point (photo
team grid, designed stat page); use a pattern when the content is a diagram or
the template has no matching layout. Native-shape slides drawn by a designer are
stencils: [STENCILS.md](STENCILS.md) (`<template>.stencils.pptx`,
`validate-stencils`, slide `stencil` block, DeckSpec kind `stencil`, MCP
`show_stencil`).

## Agent path over MCP

`get_started(task: "onboard-template")` returns the call sequence. In short:
`examine_template` with `template_path` and `base_dir` (a template the server
has not registered; `template_path` is also accepted by `list_templates`,
`validate_deck_spec`, `render_deck_spec`, `plan_deck` and `recommend_visual`);
`describe_finding` for each finding; a smoke deck through `render_deck_spec`;
`render_deck_thumbnails` and a look at the slides. The catalog itself is drafted
with the CLI (`onboard-template` needs the filesystem and a renderer), not over
MCP.

A 50+ layout template is read in two steps: `examine_template` with
`fields: "index"` returns one row per layout (`layout_index`: id, name, tags,
placeholders as `id:type:idx`), optionally narrowed with `layouts`, `tags` or
`name_contains` and paged with `page_size` / `cursor` (`layout_page.next_cursor`);
a second call with `layouts: [<id>]` returns the detail (placeholders with role,
font size, `max_chars`, bounds, and `catalog` with `intended_use`, aliases, slots,
`family`, `variant_of`, `selection`). A placeholder's `id` is the `placeholder_id`
generation accepts (`title`, `body`, `body_2`, `image`, `chart`, `table`), not the
shape's OOXML name, and `content_example` is a ready `content[]` for a raw slide
on the layout. `list_templates` takes the same
`fields: "index"` for one template. Layout preview PNGs come from the same
renderer as the contact sheet and are cached under `~/.cache/json2pptx/layout-previews`;
`read_only: true` on `list_templates` writes none.

## What generation does to a large package

- **Input formats.** `.pptx`, `.potx` and `.potm` are read; the output is always
  a presentation main part, and a `.potm` macro project is not carried over.
- **Template slides are dropped.** The template's own slides, notes, comments,
  comment authors, thumbnail and VBA project are not copied. Media, charts,
  embeddings, diagrams, ink, tags and drawings that only those slides reached
  are pruned, so a 90-layout template with sample slides does not carry its
  sample photos into every deck. Media a layout or master uses stays.
- **Sections and custom shows.** The `p14` section list and `custShowLst` of
  `presentation.xml` name the dropped slides and are removed.
- **Large parts are copied byte for byte.** A part of 1 MiB or more compressed
  is copied with its compressed bytes unchanged under a deterministic header
  instead of being re-deflated; smaller parts are recompressed as before.
- **Limits.** A template part over 100 MiB uncompressed is refused on input; the
  generated deck is checked against a 1 GiB total. An MCP deck resource over
  64 MiB is not served as a blob: read the file from the output directory.
- **Theme and masters.** Colours and fonts come from the theme of the primary
  master (first in `sldMasterIdLst`); layouts on another master are resolved
  against it, and `template-check` warns when masters carry different themes.
- **Text case.** Authored text renders in the case it was written: runs carry
  `cap="none"`, so a master that sets `cap="all"` does not upper-case body text,
  tables or footers.
- **Footer.** Each slot is the layout's own `dt` / `ftr` / `sldNum` placeholder,
  else the master's; text size starts at the template's declared size (8-14pt).
  A layout opts out with `<p:hf>` (`sldNum="0"`, `dt="0" ftr="0"`); a master's
  `<p:hf>` is ignored. Details: [TEMPLATE_SPEC.md](TEMPLATE_SPEC.md#canonical-placeholder-names).
- **Images.** Stock images come from named packs (`"path": "<pack>:<name>"`,
  `json2pptx list-assets`, MCP `list_assets`): [INPUT_FORMAT_ADVANCED.md](INPUT_FORMAT_ADVANCED.md#image-packs-packname).
