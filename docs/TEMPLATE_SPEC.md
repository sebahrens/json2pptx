# Template Specification

Template analysis resolves each selected layout through its own
`slideLayout -> slideMaster -> theme` relationship chain for the template
profile (master and theme paths). Colours and fonts used for layout parsing,
validation, pattern expansion and rendering come from the layout's own theme:
the one its slide master names in its relationships, never zip order or the
file name `theme1.xml`. Template-level values (`analysis.Theme`, the fallback
for a layout whose chain cannot be resolved) come from the primary slide master
(first in `presentation.xml` `sldMasterIdLst`); a layout on a master with a
different theme carries its own (`LayoutMetadata.Theme`, `ThemeInfo.ForLayout`),
which generation, contrast, chart palettes, slide-level pattern expansion and the fit report (status colours, stencil, contrast prediction, chart dry render, footer line) use, per slide (a slide with no layout_id through the layout generation will pick).
The layout's effective scheme-slot map (its own `<p:clrMapOvr>`
`overrideClrMapping`, else its master's `<p:clrMap>`) rides with it
(`LayoutMetadata.ColorMap`) and is `ThemeInfo.ColorMap` of `ForLayout`. Masters on different themes are still reported by `template-check`
(check 19). Layout order and file
names are not role bindings. The reusable profile is keyed by the template's
content SHA-256 plus the profile parser version and records effective slide
dimensions, canonical role bindings, inherited placeholder geometry and text
styles, master/theme paths, and ambiguity or unusable-geometry diagnostics.

Dimensions and placeholder coordinates are stored in EMUs (914,400 EMUs per
inch). Font sizes are stored in hundredths of a point. Consumers must not mix
these units or infer a 16:9 canvas when the package declares 4:3 or another
aspect ratio.

This document defines what a json2pptx-compatible PPTX template must contain. Templates that conform to this spec work out of the box with the generator, the layout selector, and the MCP agent. Templates that violate mandatory rules will fail `json2pptx template-check`.

A template may be a `.pptx`, `.potx` or `.potm` package; the generated deck is always written as a presentation (`presentation.main+xml`), and a `.potm` macro project is not carried into it. A template NAME (`--template NAME`) resolves any of the three in `--templates-dir` (`.pptx` wins over `.potx` over `.potm` of the same name), exactly the set `--template-path` accepts. Slide shows (`.ppsx`), macro-enabled decks (`.pptm`) and legacy binary files are refused by name and by path with one message ("unsupported extension ...; save the file as .pptx or .potx first"). A master without `p:txStyles` (typical of LibreOffice-converted and POI files) is read with theme fonts and defaults rather than refused, and an ISO 29500 Strict package (`purl.oclc.org` namespaces and relationship types, `conformance="strict"`, percentages written `50%`) is converted to Transitional when it is opened, so the generated deck is wholly Transitional; `validate-output` blocks any part that still names a `purl.oclc.org` namespace (`OPC_STRICT_NAMESPACE`).

> **Canonical doc — template *authoring & validation*.** This is the
> authoritative reference for *building or validating* a template (mandatory
> layouts, placeholder naming, theme requirements, conformance checks). Other
> docs should link here rather than restate these rules. For *using* a template
> from JSON (placeholder IDs, layout tags, layout→slide-type mapping), see the
> companion canonical doc
> [skills/template-deck/TEMPLATE_GUIDE.md](../skills/template-deck/TEMPLATE_GUIDE.md).
> Templates with many layouts: [LARGE_TEMPLATES.md](LARGE_TEMPLATES.md).

## Mandatory Layouts

Every template must contain **all** of the following layouts. Layout names are matched case-insensitively; common synonyms are accepted (noted in parentheses).

| # | Layout Role | Accepted Names | Required Placeholders | Classification Tags |
|---|-------------|---------------|----------------------|-------------------|
| 1 | **Title Slide** | `Title Slide` | `title` (type `ctrTitle` or `title`) + `subtitle` | `title-slide` |
| 2 | **One Content** | `One Content`, `Content` | `title` + a `body` placeholder (type body or content; the idx is not checked) | `content` |
| 3 | **Two Content** | `Two Content`, `Comparison` | `title` + at least two body/content placeholders side by side (idx not checked); three or more columns are tagged `columns-N` instead | `content`, `two-column`, `comparison` |
| 4 | **Section Divider** | `Section Divider`, `Section Header` | `title`; a section-number frame is recommended (see Section Number Placeholder) | `section-header` (also from `type="secHead"`) |
| 5 | **Blank** | `Blank` | _(none)_ | `blank` |
| 6 | **Blank + Title** | `Blank + Title`, `Blank Layout`; a native `Title Only` (`type="titleOnly"`) also counts | `title` only (no body, no subtitle, no picture, chart or table) | `blank-title` (plus `title-slide` on layouts named Blank; a Title Only layout carries `title-only` instead). A layout of one visible title near the top (at most 1.6in tall, no subtitle, body, picture, chart or table) whose name is neither a cover, section, closing, ending nor agenda name is read as Title Only by structure (nasa-helio "3_Title and Content", "Two Content"), so drawn content uses it and nothing binds to a body that is not there |
| 7 | **Closing** | `Closing`, `Thank You`, `End Slide` | `title` (type `ctrTitle` or `title`); only the title is checked, a `subtitle` is recommended | `closing` |

**Notes:**
- If a mandatory layout is missing, `template-check` reports an error and exits non-zero, except where the engine can do without the role, which is a `WARN`: `Two Content` and `Blank + Title` when the template has a content layout to derive them from (generation synthesizes the layout, finding `layout_synthesized`), and `Section Divider`, `Blank` and `Closing` when a title or content layout resolves (the warning names the layout generation really gives the role: the canonical resolver's answer, so Blank is "Blank + Title", and for a divider or closing page the layout the scorer picks for one). A missing `subtitle` on Title Slide and a missing `title` on Section Divider or Closing are `WARN`s too: the cover joins its subtitle to the title, and a Section Divider or Closing layout whose only text slot is the section-number frame (a body box of 6 characters or fewer) or, for Closing, a subtitle is skipped for the role (no title slot to carry the heading), so the warning names the layout the role binds to instead; a divider with a body or subtitle box of its own keeps the role and carries its title there. `Valid` stays false only for what the engine cannot use: no Title Slide or One Content that resolves, no Two Content or Blank + Title with nothing to derive it from.
- **Title Slide** and **One Content** must also resolve through the generator's `layout_id` aliases `title` and `content`: the layout needs the `title-slide` tag without `closing` / `blank-title`, or the `content` tag without `two-column` / `section-header`. A template whose only `content`-tagged layout is Two Content, or whose only `title-slide`-tagged layout is Closing, fails `template-check` even though a layout "shares" the tag. A One Content layout whose first-level body font is so large that the body holds fewer than 100 characters loses its `content` tag; the FAIL detail names the body size and capacity.
- The engine can synthesize `Two Content` and `Blank + Title` from other layouts when missing, but native layouts are always preferred. Synthesis logs a `WARN` ("template missing layout capabilities, synthesizing"), and `validate-template` reports which capability is synthesized (`synthesized_two_column`, `synthesized_blank_title`).
- A template with no content layout to derive from (blank layouts only, a master with no placeholders, one or two layouts) still renders a whole deck: generation draws `Title Slide`, `Title and Content`, `Section Header`, `Closing` and `Blank + Title` on the plainest layout's background and chrome (the base is a layout with no content placeholders: the one with the least artwork across the content area first, so a primary master covered in colour swatches gives way to a plain blank layout of another master, then the primary master). Title and body sit at the master's placeholder positions when it declares them, else at margins derived from the slide size; a title that starts inside a full-width header band is held inside that band (its box ran past the band's lower edge), and a logo or picture the base layout or its master draws inside the title box pushes the box to the widest span clear of it, so the title never starts under the logo (synthesis wears the plainest base layout, a layout flagged busy last; the white ink on a navy band is the layout-band contrast pass, which reads bands on the layout and on the master); type sizes are the master's, held to a share of the slide height. One deck-level `layout_synthesized` finding names every layout drawn this way and the base layout (`fix.params.layout_ids`, `base_layout_id`). `validate-template` still fails such a template: native layouts are what make it a template. When the `title` role has no layout named like a cover, the layout that carries a subtitle wins over a section divider, and a title slide that lands on a divider folds its subtitle into the title. A cover or closing slide never lands on a layout with no title placeholder (a variety-scored pick fell on `Blank` and dropped the title), and its title / subtitle box that runs over artwork baked into the layout's background picture (a logo block along the bottom edge, found by `background_art.go`) ends at the top of that artwork, so the vertically centred text centres in the art-free region.
- Layout geometry the engine reads from the file: a layout that draws a designer's sample chart, table or diagram as a static graphic frame (not a placeholder) is never chosen automatically, and every section divider of a deck takes one layout; a layout whose title or main body (the largest text placeholder) is rotated (`orient="vert"`, a vertical `bodyPr`, a quarter-turned title or body) is a vertical-text layout whatever its `type`, never a content layout or a synthesis base; a rotated side label, row label or thin rule in a small text placeholder beside a horizontal title and body does not make it one; a title wholly left or right of the body column (the layout's own, else the One Content body) is a side title whatever its height, so drawn content takes the column beside it; a title-only layout's content column ends at the title's right edge when the One Content body shares both of the title's edges and the mirrored margin would run over 5% of the slide past them; a logo-sized block of artwork in a corner of the content area is cleared by a column or top cut; `CONTENT_OVER_CHROME` judges artwork by its ink: a triangle, right triangle, diagonal stripe (with their flips and rotation) or a custom shape of one straight-segment path is a polygon, other geometry its bounding box (MS Facet's art leaves the content column clear); a template whose `p:sldSz` is zero, negative or outside 914,400-51,206,400 EMU is refused on open. The layout that hosts drawn content (a pattern, table or diagram: `blank-title` and its aliases) is the plainest canvas: a title-only layout that carries a designer's sample charts or tables, a full-bleed photograph or large artwork across the content area ranks after a plain one (even on another master, then the title style of the template's content layouts breaks ties), and when every native title-only layout is such a canvas while a content layout is cleaner, a clean `Blank + Title` is derived from that content layout (`layout_synthesized`); a synthesis base is chosen the same way, so it is not a photograph layout. `CONTENT_OVER_CHROME` measures a layout picture by the pixels it draws (the opaque bounding box of its PNG or SVG), not by a frame with a transparent margin; rotated, flipped or cropped pictures keep their frame.
- A layout with artwork or a photograph spread over the page (a busy layout) keeps content off the art in two steps. The content frame becomes the largest rectangle of the frame the layout's pictures and picture-filled shapes leave free, when that keeps at least 55% of it (aspect 0.8 to 6); a slide that does not fit the carved frame (generation refuses it, or a blocking finding such as `TEXT_BELOW_READABLE_MIN` names it) falls back to the full frame, so the carve never costs a slide that rendered without it. Where no such rectangle exists, a content slide (not a cover, section or closing layout, and not a slide with a background of its own) gets a scrim: one panel behind the content frame, the takeaway band and the source line (when present) plus a 0.1in pad, filled with the page colour at 88% opacity (the layout's solid background, else the tone that decides ink on its gradient or picture, else the theme `bg1`), with no outline, above the background art and below every placeholder and exhibit. A title box that art crosses by 0.1in or more gets a panel of its own, whether or not the body is carved (picture-filled freeforms count by their bounding box). Exhibit inks and neutral surfaces resolve against the panel colour. The deck-level `CONTENT_OVER_CHROME` finding is then `info` ("content sits on a scrim over background artwork"), not `review`. Plain layouts and shipped templates are unchanged.
- Layout order within the PPTX file does not matter — layouts are matched by name and tag.

### Blank layout and full-slide images

The existing **Blank** layout also hosts complete SVG/PNG slides through a raw
`shape_grid` image cell; it needs no picture placeholder or additional layout.
For an image-only grid, explicit slide-relative bounds
`{"x": 0, "y": 0, "width": 100, "height": 100}` use the package's actual slide
extent and bypass the content-area clamp. Every non-null cell must contain an
image; mixed content and content-relative pattern bounds retain their normal
limits. This placement rule adds no template conformance requirement.

Leave cell `fit` unset for a rectangular frame; nested `image.fit` selects
`contain` (complete centred source) or `cover` (centred crop). Cell-level
`fit: "contain"` retains the square-frame behavior. See the
[full-slide input specification and runnable SVG/PNG example](INPUT_FORMAT.md#full-slide-svg-or-png-images)
for SVG fallback requirements and verification. When checking a template,
render the example and inspect the complete source border on all four sides.

## Optional Layouts

These layouts are recognized and utilized when present but are not required:

| Layout Role | Accepted Names | Tags |
|-------------|---------------|------|
| Agenda | `Agenda`, `Table of Contents` | `agenda` |
| Quote | `Quote`, `Quotation` | `quote` |
| Statement | `Statement` | `statement` |
| Image Left | `Picture with Caption` (image on left) | `image-left` |
| Image Right | `Picture with Caption` (image on right) | `image-right` |

**Other structural tags.** The classifier also emits tags that no mandatory
layout requires but that steer layout selection when a template has them:
`comparison` (always paired with `two-column` — every Two Content layout
carries it), `title-at-bottom` (visible title in the lower half, body present),
`compact-title` (a `title-at-bottom` title slot that fits fewer than 35
characters), `title-hidden` (off-slide title, body present), `full-image`
(large picture with no text beside it) and `chart-capable` (chart
placeholder). The rule for each tag is in the
[TEMPLATE_GUIDE structural-tag table](../skills/template-deck/TEMPLATE_GUIDE.md#structural-tags-from-placeholder-analysis).

## Placeholder Naming Convention

Placeholders are identified by the `cNvPr` name attribute in the slide layout XML. The generator resolves placeholders by canonical name (via the normalizer), so templates must use recognizable names.

### Canonical Placeholder Names

| Canonical Name | XML Placeholder Type | Purpose |
|---------------|---------------------|---------|
| `title` | `type="title"` or `type="ctrTitle"` | Slide title |
| `subtitle` | `type="subTitle"` | Subtitle (title and closing slides) |
| `legal_disclosure` | `subTitle`, `body`, `obj`, or implicit text placeholder | Explicit legal/disclosure text, separate from ordinary subtitle/body capacity |
| `body` | `type="body"` (idx 1) | Primary content area |
| `body_2` | `type="body"` (idx 2) | Second column (two-column layouts) |
| `Section Number` | `type="body"` (by name) | Section number display on divider layouts |
| `dt` | `type="dt"` | Date field (utility, not content) |
| `ftr` | `type="ftr"` | Footer field (utility, not content) |
| `sldNum` | `type="sldNum"` | Slide number field (utility, not content) |

The footer line (`footer.left_text` and the `chrome` fields) is drawn in one
box that starts at the `dt` placeholder's left edge and runs across `ftr`,
stopping short of `sldNum`; the page number takes the `sldNum` slot. A `dt`
parked wholly outside the slide (the usual way to hide the date) is not an
anchor: the line then starts at the visible `ftr` placeholder and takes its
width, as it does when the master has no `dt`. Size `ftr` for the line you
expect: `CHROME_TRUNCATED` reports how many characters the slot holds.

Footer policy (go-slide-creator-sx8m7). Each slot is the layout's own
placeholder when it positions one, else the master's. The line and the page
number start at the text size that placeholder declares (layout first, then
master; clamped to 8–14pt) and shrink from there; colour and alignment stay
generator-managed so footers keep their contrast. A layout that merely has no
`dt` / `ftr` / `sldNum` still carries the footer, drawn at the master's slots —
most layouts of the bundled templates rely on this. To opt a layout out, give
it a `<p:hf>`: `sldNum="0"` hides the page number, `dt="0" ftr="0"` hides the
footer line (the generator reports a warning naming the layout). A master's
`<p:hf>` is ignored: it is a default for new slides, and bundled masters set
flags to 0 while expecting chrome.

### Section Number Placeholder

An explicitly named `legal_disclosure` (or `Legal Disclosure`, matched
case-insensitively with surrounding whitespace ignored) retains its native
OOXML type, font, alignment and geometry. It does not satisfy a mandatory ordinary
subtitle/body requirement. Supply a separate ordinary subtitle on Title Slide
and Closing layouts. Small fonts or incidental names such as `legal notes`
do not imply this role. Inspection reports its role as `disclosure` and
reserves its text band from the content zone.

The `Section Number` placeholder on section divider layouts has specific requirements:

- **Frame**: a body placeholder named `"Section Number"` (matched case-insensitively), a `section_number` / `section_no` / `large_number` alias, or any body frame the classifier detects by role (display-size font, "section" + "number" in the name) — the same frames the engine routes the ordinal into, so PowerPoint default names such as `Text Placeholder 7` are fine. `template-check` judges every section-header layout, not only the first; a divider with no frame is a `WARN` (the ordinal then falls back to the first body placeholder), not a failure. The CI gate (`GATE.SECTION_NUMBER_MISSING`) still requires a frame on each section divider.
- **Stat numerals are not section numbers**: a display-size body slot that only its font size marks (no alias, no "section number" name) on a layout that also has another usable text slot, or a second display-size slot, gets the placeholder role `stat`: an ordinary fillable slot (a headline figure) that the semantic layout map, the layout preview and the content frame treat as content. Only a divider's lone large slot, or one named so, is the section number (go-slide-creator-7gekr).
- **Position**: Upper-right quadrant of the slide is recommended; it is a design guideline and not checked (bundled `abstract` places its number lower right by design). Alignment and color below are likewise recommendations.
- **Minimum width**: 2,743,200 EMU (3 inches) — must fit two-digit numbers (`template-check` warns when narrower)
- **Font size**: Large display type appropriate to the template. Sizes are hundredths of a point: 9,600 = 96pt; 13,600 = 136pt. The structural role heuristic uses 9,000 (90pt), not a mandatory conformance minimum. Preserve existing template typography; `template-check` does not enforce a section-number font-size threshold.
- **Alignment**: Right-aligned
- **Color**: Should use an accent color from the theme (typically `accent1`)

**Auto-numbering.** The engine assigns a running section number (`01`, `02`, …) to
each section-divider slide and injects it automatically. It routes the number to
the layout's section-number frame whenever one is present — detected via the
canonical `section_number` placeholder role, a `section_number` / `section_no` /
`large_number` alias ID, or the conventional `Section Number` name — so the digit
lands in the large decorative numeral instead of any small body slot. If the
layout has no section-number frame, the number falls back to the `body`
placeholder (preserving behavior for templates that display the number inline).
Auto-injection is skipped when the section slide already carries body, bullets,
table, media, or slot content; authored body text uses the tagline slot normally.

**Optional tagline body.** A section divider may carry an extra `body`
placeholder alongside `Section Number` (for a section tagline or sub-label).
Because auto-numbering targets the `Section Number` frame, the `body` slot is
never overwritten by the running number and is free for optional tagline text;
it is treated as ordinary body text (caps/autofit), not boosted to section-title
size. The tagline slot must not overlap the title or Section Number frame.
`modern-template` keeps its tagline body below the title; templates need not
drop such a slot to be conformant. A divider with a Section Number frame is
never tagged `content`, even if its tagline body is large enough to hold text.

## Typography Constraints

### Body Text
- Default font size for body placeholders: **18–24pt** (1,800–2,400 hundredths of a point)
- The generator's text fitting system (overflow levels P0–P5) assumes this range. Templates with body fonts outside this range may produce unexpected fit behavior.

### Title Text
- Default font size for title placeholders: **28–44pt** (2,800–4,400 hundredths of a point)
- No strict enforcement — varies by layout role.
- Capitalisation: the engine renders authored text in the case it was written. A `cap="all"` or `cap="small"` in a master or layout title style is neutralised at fill time (runs carry `cap="none"`) and the title is measured in that case, so templates need not avoid it, but it has no effect on generated slides.

### Fonts
- Templates should embed or reference fonts available on the target rendering system
- The theme must define both `majorFont` (titles) and `minorFont` (body text)

## Theme Requirements

Every template's theme (`ppt/theme/theme1.xml`) must define:

| Element | Description |
|---------|-------------|
| **12 scheme colors** | `dk1`, `dk2`, `lt1`, `lt2`, `accent1`–`accent6`, `hlink`, `folHlink` |
| **Major font** | Used for titles (`a:majorFont`) |
| **Minor font** | Used for body text (`a:minorFont`) |

### Color Contrast

- `dk1` and `dk2` must be dark colors (luminance < 50%)
- `lt1` and `lt2` must be light colors (luminance > 50%)
- The generator enforces WCAG AA contrast between text and backgrounds; templates with poor scheme-color contrast will trigger automatic adjustments.

## Aspect Ratio

- Common **16:9** canvas: 12,192,000 × 6,858,000 EMU
- Also supported: **4:3** (9,144,000 × 6,858,000 EMU)
- The actual canvas comes from `p:sldSz` in `ppt/presentation.xml`, including non-standard ratios. Do not infer it from a layout name or the optional metadata file.

### Frame scale (poster, oversize and very small canvases)

Patterns and semantic kinds are designed in points on the 13.33 × 7.5in reference slide (type ladder 28/18/14/12/10pt). On a slide outside the tolerance of that size the engine derives one factor `k` (`shapegrid.FrameScaleFor`) from `p:sldSz` and the template's own body size (`ContentZone.BodyPt`), expands every engine-built grid in the **reference frame** (slide, content frame, gutter and body size divided by `k`), resolves it there unchanged, and multiplies the finished geometry and every point quantity by `k`: cell rectangles, text sizes, insets, spacing, line and connector widths, the 12pt readability floor, and TEXT_BELOW_READABLE_MIN / EXHIBIT_TEXT_SMALL thresholds. Tables and native diagrams are written in the reference frame and their XML scaled; svggen diagrams render at the reference size and are placed at the real one.

- Base = slide height / 540pt for a landscape slide; for a portrait slide `hr^0.8 * wr^0.2` (height and width ratios), so an A4 page stays at 1.
- If the template sets body text larger than its slide implies (body per 540pt above the 20pt of the shipped templates), `k` is raised by up to 1.25x of the square root of that ratio; a template with tiny body text is not followed down.
- `k` is exactly 1 (output byte-identical) for bases in [0.7, 1.3) (this includes the 10in 16:9 and 4:3 sizes): all shipped templates. The older canvas scale (`shapegrid/canvas.go`, up to 1.3x) still handles a slide just above the reference, such as business-template.
- Not scaled yet: the slide title / body placeholders (template sizes), the source line and takeaway band, footers, placeholder tables and diagrams.

A pattern the reference frame refuses (a floor, a cell overrun, a label that
would wrap mid-word in a narrow portrait frame) or that generation then refuses
is expanded again one ladder step lower (`shapegrid.FrameStepScale`: 75%, 50%,
25%, then 0% of the distance from k to 1), and the largest k that fits wins; the
last step is the unscaled behaviour, so a canvas never loses a slide because of
its framing. The engine-drawn source line, section tracker and slide takeaway
band, native diagrams, tables, and the single-cell grid the semantic compiler
hosts them in scale with k too; template-owned placeholder text stays as the
template sets it.

## Metadata (Optional)

Templates may include an embedded metadata file at `ppt/go-slide-creator-metadata.json`:

```json
{
  "version": "1.0",
  "name": "Template Name",
  "description": "Brief description",
  "surface_tints": {
    "subtle": "lt2",
    "paper": "lt1",
    "elevated": "lt2",
    "inverse": "dk2"
  },
  "data_palette": ["accent1", "accent2", "accent3", "accent4", "accent6", "accent5"],
  "semantic_accents": {
    "positive": "accent4",
    "negative": "accent2",
    "neutral": "accent5"
  },
  "accent_usage_guide": {
    "accent1": "#2E5090 primary emphasis: headers, bands, key figures; carries white text (7.9:1)",
    "accent4": "#FFC000 near-background tint: subtle surfaces only, never text, thin rules or chart series"
  },
  "grid": {
    "margin_pct": 6,
    "columns": 12,
    "gutter_pt": 10,
    "title_gap_pt": 18
  }
}
```

Metadata is optional. When absent, the engine infers properties from the theme and layout structure.

### SurfaceTints

Maps surface roles to scheme color names. Patterns call `ResolveSurface(role)` to select tinted background fills that harmonize with the template. All four roles should be defined:

| Role       | Purpose                                                | Recommended Values |
|------------|--------------------------------------------------------|--------------------|
| `subtle`   | Lightest tint — alternate rows, card backgrounds       | `"lt2"` or a light accent |
| `paper`    | Card/panel surface — slightly off-white                | `"lt1"` |
| `elevated` | Raised surface — shadows or slight contrast step       | `"lt2"` or a muted accent |
| `inverse`  | Dark surface — high-contrast sections, headers         | `"dk2"` |

Values must be valid scheme color names (`dk1`, `dk2`, `lt1`, `lt2`, `accent1`–`accent6`). The engine resolves them through the template's theme at generation time.

When `surface_tints` is absent from metadata, patterns fall back to hardcoded defaults (`"lt1"` / `"lt2"`).

### DataPalette

An ordered list of scheme color names controlling chart series coloring. `svggen` uses this to ensure chart colors match the template's visual identity rather than using a fixed `accent1`–`accent6` ordering.

```json
"data_palette": ["accent1", "accent2", "accent5", "accent3", "accent6", "accent4"]
```

The list should contain 6 entries (one per accent slot). The ordering determines which accent is used for the first, second, third (etc.) chart series. Templates can reorder to put their most visually distinct accents first.

When `data_palette` is absent, chart series take a tonal ladder built from `accent1` instead of the raw accent slots: (1) `accent1` itself, the emphasised series; (2) a light neutral grey; (3) a darker neutral grey; (4) a tint of `accent1`; (5) a shade of `accent1` (a second tint when the accent is already dark); (6) a mid neutral grey. Each step is placed by its contrast against the chart background (2.1, 3.2, 5 or 8 : 1), so neighbouring series differ by a luminance ratio of at least 1.45 and stay distinguishable in greyscale and for colour-blind readers; accent steps keep the accent's hue and saturation (the same lumMod / lumOff tint family the patterns and native diagrams use), neutral steps are `dk1` over the background. The ladder's order is kept as it is. An `accent1` below 2:1 on the background is darkened to its nearest visible shade first.

When `data_palette` is declared, that is the series sequence. At render time, automatic chart colors with less than 2:1 contrast on the effective chart background are skipped; visible theme colors and dark/light theme slots fill the six series positions. When a chart uses fewer series than the palette holds, a palette color within ΔE 25 (CIE76) of one already assigned is moved later so neighbouring series stay distinguishable on single-hue templates (theme `dk2` / `dk1`, a shade of the first color, then grey fill in when the palette runs out of distinct colors); a chart that needs every palette slot keeps the declared order unless two neighbouring colours of the palette are within ΔE 25 of each other, when it takes the tonal ladder of `accent1` instead and reports `chart.palette_indistinguishable` (`template-check` warns about such a palette). Explicit author-supplied chart colors are preserved. `list_templates` keeps the authored `data_palette` ordering and reports near-background accents separately in `color_roles.near_background_accents`.

### AccentUsageGuide

One line per accent (`accent1`–`accent6`) stating its intended role and what text it can carry, surfaced by `list_templates` (`fields="full"`, CLI `skill-info --mode compact`) so agents pick accents with intent. Every bundled template authors all six lines (a corpus test enforces it). When a template has no guide — a bring-your-own template such as one without a metadata part — `list_templates` derives one from the theme's measured contrast (primary / secondary fill, white-text safety, near-background tints) and sets `accent_usage_guide_derived: true`; treat a derived guide as contrast facts only, not brand intent.

`color_roles.primary_fill` / `secondary_fill` name the first accents that carry white body text (4.5:1), then large text (3:1), then a qualifying `dk2` / `dk1`; they are not always `accent1`, and patterns use the same slot as their default accent (`ExpandContext.DefaultAccent`). `color_roles.ink_on_accent` gives, per accent, the readable text colour for a fill of that accent (`lt1` when white passes 4.5:1, else `dk2` / `dk1`) and its ratio.

### Grid

The template's grid system (go-slide-creator-5ms8c). Every key is optional; an omitted key takes the engine default, so a template without a `grid` block renders exactly as before. `ParseLayouts` attaches the grid to every parsed layout, so generation, `validate` / fit-report, previews and `score_deck` all apply the same values.

| Key | Range | Default | What the engine does with it |
|-----|-------|---------|------------------------------|
| `margin_pct` | 0–25 | the reference one-content layout's title left edge | Left / right content margin as a percentage of the slide width. Pattern and `shape_grid` zones, the chrome content column (content placeholders, placeholder charts / diagrams / tables, the takeaway and source bands) and the content-size estimate patterns use when the caller passes no layout bounds are narrowed to it (never widened over template artwork); the content frame's left edge follows it. |
| `columns` | 0–24 | 12 | Advisory column count for agents sizing their own `shape_grid` columns; reported, not enforced. |
| `gutter_pt` | 0–72 | 8 | Default column / row gap of any raw `shape_grid` and of a `compose` envelope that sets no `gap` / `col_gap` / `row_gap` of its own. Pattern-internal gaps scale with it — see below. |
| `title_gap_pt` | 0–144 | 18 | Gap between the bottom of a measured, top-anchored title's text and the start of the body zone (`reserveMeasuredTitle`); also the content top of a template whose reference layout has no body placeholder. A value above 18 also shortens the content-size estimate patterns use without layout bounds. |

Out-of-range values are reported by `validate-template` as `TEMPLATE_GRID_INVALID` and ignored (the default applies). `list_templates` (`fields="full"`, CLI `skill-info`) and `examine-template` (report.json `grid`, report.md "Grid" section, and the CLI summary) print the effective values, `declared` (the keys the template authors) and the `content_frame`: the reference one-content layout's title bottom, body top (the body line) and left / right edges in points — the lines `grid_violation` checks rendered content against (see [FIT_FINDINGS.md](FIT_FINDINGS.md#grid_violation)).

**Pattern-internal gaps.** Every named pattern authors its gaps (card gutters, column / row gaps, gaps its content sizing subtracts) against the engine's 8pt gutter. A declared `gutter_pt` scales all of them by `gutter_pt / 8` through `ExpandContext.Gap` (`internal/patterns/grid_gap.go`), in the emitted `gap` / `col_gap` / `row_gap` and in the measurement alike, so a 12pt gutter opens a kpi-Nup's 12pt card gap to 18pt and bmc-canvas's 4pt cell gap to 6pt, and text is sized against the gaps it will render with. Gaps that are part of a pattern's drawing stay fixed: hairline / sentinel gaps of 1pt or less, matrix-2x2 axis arrows, state-shift-hub's hub ring, the kpi icon-to-value offset, comparison-2col's connector channel, swimlane's connector channels (sized against its step budget) and the takeaway band's air (chrome, shared with `ResolveChromeFrame`). Pattern authors: wrap any new gap constant as `ctx.Gap(x)` wherever it is emitted or measured.

**Chart frames.** A chart or diagram placed in a grid cell (raw `shape_grid`, `chart-insights-split`, compose segments) is separated from its neighbours by the scaled gutter. A placeholder chart / diagram is clamped to the chrome content column, which a declared `margin_pct` narrows, even when its placeholder transform is inherited from the layout.

Without grid metadata — every bundled template today — the scale is exactly 1 and the frames are unchanged, so output is byte-identical to an engine without the keys.

### FontMap

`font_map` tells fit measurement which open face stands in for a family the template uses but the host may not have: `"font_map": {"Corp Serif": {"family": "Gelasio", "exact": false, "class": "serif", "margin_pct": 12}}`. Keys are family names (case-insensitive); `family` is the face to measure with, `exact` marks it a real metric twin (the family is then not reported as `FONT_SUBSTITUTED`), `class` is `sans` / `serif` / `mono`, `margin_pct` (1-50) sets the width reserve. It wins over the deployment config's `font_map` and the built-in aliases, and can live in a sidecar like any key. See `docs/FIT_FINDINGS.md`, "Font stand-ins".
### AccentFill

`"accent_fill": "brand-exact"` (embedded metadata or sidecar) keeps a solid accent fill behind a pattern label at its exact hex and gives the label the first theme ink (`lt1`, `dk2`, `dk1`) that clears 4.5:1 on it; only when none does, the default shade-first rule applies. Absent means the default (deepen the accent until `lt1` reads). Other values are ignored with a `validate-template` warning. See `docs/PATTERNS.md`, "Solid accent fills".

### AgentNotes

`agent_notes` is a string of at most 1200 bytes: what an agent should know once it has chosen this template and that no layout hint says ("91 layouts: address them by name; icons live in set X; take covers from the pack at Y"). `examine_template` returns it as `agent_notes` and `get_started` takes `template` and puts it first among its `notes`; the compact `list_templates` never carries it, so the listing budget is unchanged. Past 1200 bytes the engine cuts it there and `validate-template` warns (`TEMPLATE_METADATA_PARSE`, "agent_notes is N bytes"). It can be set in the metadata sidecar (`<template>.metadata.json`), so the `.pptx` stays unmodified. The text is the author's: the engine adds nothing around it.

### LayoutHints

`layout_hints` is an object keyed by layout: a `slideLayoutN` id or the layout's display name (case and whitespace ignored). Every key must match a layout of the template; a stale key, two keys for one layout, or any other contradiction below fails `validate-template` / template analysis with `TEMPLATE_LAYOUT_HINT_INVALID`. Without `layout_hints`, nothing changes.

```json
"layout_hints": {
  "slideLayout11": {"family": "content", "aliases": ["plain-content"], "intended_use": "One text column under a title"},
  "slideLayout14": {"family": "content", "variant_of": "plain-content", "variant": {"image": "right"}, "selection": "auto"},
  "slideLayout20": {"kind": "stat", "intended_use": "Three headline numbers", "max_chars": 180,
                    "slots": {"stat_1.value": {"idx": 11, "role": "value", "max_chars": 8}, "stat_1.caption": {"idx": 12}}},
  "slideLayout30": {"deprecated": true}
}
```

| Field | Effect |
|-------|--------|
| `preferred_for` | Content tags added to the layout. For a canonical `layout_id` (`content`, `two-column`, ...) a layout whose `preferred_for` or `kind` names that id outranks every other candidate. |
| `max_bullets` | Replaces the computed bullet capacity. |
| `max_chars` | The layout's body-text budget: replaces the computed character capacity of its body / content placeholders, shared in proportion to their computed capacity. A slot's own `max_chars` overrides its placeholder. Feeds truncation warnings, `max_chars` in validate / examine output and layout scoring. |
| `deprecated` | Never auto-selected and never chosen by a canonical `layout_id`; `slideLayoutN`, a display name or an alias still addresses it. |
| `aliases` | Stable `layout_id` values for this layout (case-insensitive). Must not equal a canonical layout id, a portable alias (`2-col`, `sidebar-right`, ...), a generated id or any `slideLayoutN`, and must be unique across the template. Declare aliases on a `slideLayoutN` key (a display name shared by several layouts is rejected). |
| `kind` | The semantic kind the layout natively serves; shown by `examine-template` and matched like `preferred_for` for canonical resolution. A DeckSpec slide of a kind in the table below renders into the layout when its `slots` fit (see "Binding a kind to a layout"). |
| `intended_use` | One line saying when to use the layout; shown by `examine-template` (`layouts[].catalog`). |
| `intended_use_source` | `vision` when an agent described the layout from its picture (`examine_template` `layout_descriptions`), `measured` when the engine wrote the line from measured facts for an unlabelled layout (a numbered, repeated or contradicted name). A vision line replaces the layout name on agent-facing surfaces as "description (id)" and adds a readable alias. Stored in the sidecar, or for an embedded template in `<output folder>/layout-labels/<name>-<hash>.json` (the user cache only when there is no output folder). |
| `slots` | `{name: {idx, role?, max_chars?}}`: names the placeholder with that OOXML `idx`. The name works as `placeholder_id` on the layout (validate and generate); `idx` must exist on the layout and names and idx values are unique. |
| `family`, `variant_of`, `variant` | Groups layouts that are colour / photo / count variants of one base. `variant_of` takes an alias, a `slideLayoutN` id or a display name of the base (no cycles, no family without a base). `variant` is descriptive: `tone` light / dark, `image` none / left / right / full, `count`. |
| `selection` | `auto`, `explicit-only` or `never`. Default `auto` for a base layout and `explicit-only` for a layout with `variant_of`. Anything but `auto` keeps the layout out of auto selection and canonical resolution; it is used only when addressed by `layout_id`. A variant that sets `selection: "auto"` competes in auto selection but a canonical id and equal scores still prefer the base, then the lowest layout number. |
| `reviewed` | `true` marks an entry a person checked: `onboard-template` keeps it verbatim on every re-run. No effect on layout resolution. |

Equal selection scores and equal canonical candidates resolve to the lowest `slideLayoutN`, never to archive order.

#### Binding a kind to a layout

A layout whose hint sets `kind` to one of the kinds below, with `slots` naming the placeholders each field fills, renders DeckSpec slides of that kind natively: the slide's fields go into the named placeholders (titles into a slot named `title`) instead of the kind's pattern drawing them. A slide no bound layout fits keeps its pattern, and `SEMANTIC_LAYOUT_ROUTE` says why it stayed on the pattern (a clean bind raises nothing). Templates with no bound kinds render exactly as before.

**Without hints** (go-slide-creator-x6csu): for a kind no hint binds, the compiler reads the layouts' placeholders (`internal/semantic/layout_implicit.go`): a title plus one chart placeholder (and at most one body) is a `chart_insight` layout, a title plus a table placeholder (at most one body) a `table` layout, a title plus a picture and one body an `image_case` layout, a title plus two or more bodies an `executive_summary` / `prose_2col` layout (column i in the i-th body by idx). Base layouts come before names that mark a variant (dark, alt, inverse, light), then the fewest-empty-slots rule. An explicit hint for the kind replaces these. Gated by what the renders showed: `comparison` stays drawn on a plain two-column body (its header rules and highlight read as an exhibit, the plain body does not) but binds to a layout built for one: a heading placeholder over a text placeholder in each column (`headerPairs`; the header goes in the heading, the items in the text, cern-potx-21 "Subtitle and Comparison"), which a `prose_2col` heading or a two-point `executive_summary` lead also use; as do `quote` and `agenda` (the drawn quote bar and numbered rows beat a plain body paragraph). A tagged layout (quote, statement, big-number) also binds, and every derived text slot is measured against its placeholder's frame and type size (`internal/semantic/slides/slot_fit.go`): text that fits no size between the placeholder's own and 80% of it is a miss; a big figure (a stat or KPI value) may shrink to 60% of its placeholder's size to stay on one line, and the bound slide carries the smallest size any figure needs for all of them as `font_size` (the render's own fit wraps "$48M" in a narrow column instead of shrinking it: iowa-32's Three Column Stat Layout now takes a KPI slide). `team` and `photo_grid` bind without a hint only where each field has its own placeholder (a name and a bio, or a name, a role and a bio, under each picture: `layout_implicit_signature.go`); one text box per person has no name / role / bio hierarchy and rendered worse than the drawn cards, so that case still needs a hint, or the layout named in `layout`. A named layout takes every kind its boxes hold. A title plus a lead line, a text column and a picture is an `image_case` layout (the lead is the heading); a title-less picture plus one text box is a `big_statement` layout. Vertical-text layouts never bind. `examine_template` lists `kinds` per layout and `unreached_layouts`. A multi-body stat layout (purdue-56 "BodySlide-3Column-Stat": a strip, then a heading, a 60pt value, a label and a description per column) is read from geometry (`statColumns` in `layout_implicit_stat.go`): the bodies sharing a left edge are one figure, its value is the body set at least 1.4 times larger than the rest, the label the body under it and the `delta` the body under that; a `kpi_snapshot` with that many KPIs, each with a `delta`, binds (a figure without a description would stand half empty, so such a slide stays drawn), and the layout takes no column kind. A quote or statement layout with no title placeholder takes a slide that has no title (a title would have nowhere to go); a titled slide keeps its pattern. A picture page with one text body takes an `image_case` heading as the bold lead of that body (a bullet group). A zenodo-style BIG_NUMBER layout (the 120pt figure is the title placeholder) stays unbound: the stat's own title would be lost. A slide that does not fit such a layout keeps its pattern with no finding. Lists (go-slide-creator-fdjlj, `internal/semantic/layout_implicit_content.go`): `next_steps` with plain actions (no owner or date; decisions sit under a bold header) binds only where the drawn rows cannot hold it (more than 6 actions, an action over 90 characters: five or six one-line steps end at half height of warm-coral's body and the rows number them large and span the page, go-slide-creator-ymvem), or where the slide names a layout; a `checklist` with no states and such a list bind to the layout the engine picks for a plain `content` slide (title above the body, lightest background, not an appendix or overview, the largest body as the slot) as bullets or bullet groups, only when the text fills 50% of that body's frame: a sparser list reads emptier than the drawn rows and stays drawn (go-slide-creator-xrsxv: the generator sets body text at 16-20pt whatever the template says, so a template whose body type is larger, 24-28pt, keeps it where the list fits at it: the bound item carries that size as `font_size`, `ListPlan` in `slot_fit.go`). A list that still fills under 70% of its frame is spaced to fill it (go-slide-creator-l5o31): the bound item carries `paragraph_space`, the space before each further paragraph, at most 1.0 times the type size (`listMaxSpace` in `slot_fit.go`), so a five-line list in a tall placeholder reads filled and a list that already fills 70% is untouched; the 50% floor is checked after the spacing, and the text's own box (its widest line by its stacked height) must cover 30% of the frame (`MinInk`; go-slide-creator-rb3e5): five one-phrase lines in a wide frame read as an empty page and stay drawn. A bound summary's leads run at the template body size and the support lines one step below it (`planGroups`), and `paragraph_space` on a `bullet_groups` item widens the space before each group. A list over 80 words (`bodyWordBudget`: the body placeholder's BODY_TOO_LONG line) stays drawn, since the drawn rows are not held to it (go-slide-creator-vy4az); text is counted per script (Han and kana: one word per two characters, go-slide-creator-o8okz). An `agenda` binds to a layout built for one (title beside the body); on the plain page it keeps its numbered rows, because an unnumbered list on a third of the page reads worse (go-slide-creator-qnql8), except a subtitled agenda of 6 or more sections, whose subtitles the drawn rows cannot hold: that binds to the plain page as bold titles over their subtitles, with the fill test waived (`agenda_subtitled`, go-slide-creator-1m4sv). A body or column placeholder that states no type size is measured at 18pt, not left unbounded; a layout the classifier tags `title-slide`, `section-header` or `closing` takes no column kind (go-slide-creator-d2u9l). On a slide with a takeaway or source line the text is fitted and raised against the frame less the band the generator reserves (`KindLayout.BelowBand`, go-slide-creator-4hh6d); the fill tests still judge it against the full frame, since a list that leaves the page empty does so with or without a takeaway. A named layout (the slide's `layout`) waives the fill test, and a refusal that is only emptiness says so (go-slide-creator-0asdh). A one-body statement layout takes a `big_statement` only with no context and no shrink: the context would be a second paragraph in the statement's style (go-slide-creator-hy6ix). A `closing` slide takes the template's ending layout when it has one (tagged `closing`, or tagged `title-slide` with a name containing ending, closing, thank, goodbye or farewell; a title and at most one text placeholder), rather than the body layout the generator would pick, where the subtitle is a lone bullet (go-slide-creator-cppu2). A `closing` slide whose asks are bullets binds the same way as `closing_asks` (the subtitle is the paragraph above them), or draws them as the numbered rows of the next-steps pattern when the body would leave the page empty or the template has no content layout to bind them to (go-slide-creator-uov2r). An `executive_summary` of two or more points binds the same way when no column layout fits: one list (a point with a support line is a bullet group, the lead in bold with its support under it), the bottom line in the takeaway band (go-slide-creator-x6csu). The columns of a derived column layout are measured too and must fill 50% of their frame, so two short points in two tall columns stay drawn. A `chart_insight` of a bar, grouped bar, line or pie chart in a deck with `meta.chart_output: native` binds to the plain Title + Content page (chart alone; a lone `insight` is the takeaway band's sentence already) or the Two Content layout (chart left, `insights` as bullets right): the chart is an editable chart part in the body placeholder (go-slide-creator-lbbhn). A picture deck never uses these layouts for a chart. A plain `comparison` on Two Content was rendered on kent-126, purdue-56, iowa-32, glasgow-39 and sc-case009-56 and stays drawn (header rules lost). A `table` binds to the plain Title + Content page as a native table in the body frame (go-slide-creator-k9xyl): the generator now grows a table in a placeholder to the type the placeholder sets or inherits (layout, then the master's body style, level 1; the same size the body-text policy reads, held to 14-20pt and to at least the drawn grid's ceiling under the deck's type scale), so on midnight-blue, forest-green and warm-coral it is set at 20pt/18.3pt like the drawn grid and within 2% of its height (`TestPlaceholderTableReachesTheDrawnGridTypeAndHeight`). It binds only where the body frame is within 5% of the zone a drawn grid takes (title bottom to footer top, less the chrome gap; `bodyFillsDrawnZone` in `layout_implicit_content.go`) and the layout's title is set at the size of the title-only layout's, and not when the slide's takeaway sits beside the table (the drawn composition). Measured where it does not: a local designer template's body frame (not shipped; the figures hold for that file only) was 87.5% of the zone (5 rows: 3.12M against 3.57M EMU tall, both 20pt; 7 rows: the native table stays 12pt because the 12pt table already fills 74% of the frame, the drawn one grows to 20pt), modern-yellow 83%, modern-template 84%, modern 88%, business-template 90%, blue-corporate (a native table sits 13% shorter), and abstract's One Content title is 28pt and letter-spaced against its title-only layout's 44pt; they keep the drawn table. A table-typed placeholder layout still binds, preferring the one that holds the table alone over "Table + Text". Most designer templates put their chart, table and picture layouts on a secondary master. A deck stays in one master family (go-slide-creator-ff73t): a layout on another master is not used, except where that master is the primary's twin (`secondaryFamilyTest` in `layout_implicit.go`): the same theme colours, fonts and colour map, the same solid background as the primary's body pages, and its title box within 4pt of one of theirs (the proxy for artwork the analysis does not carry: a different master draws a header band or side panel the title is set on). A twin master's layout is a variant, tried after the primary master's, and applies to the kinds bound from placeholders (chart, table, picture, tagged quote / statement / stat layouts), not to the plain-page list kinds. Of the multi-master e2e templates it admits a chart layout on poi-aascu-73 and none on z10k-cc0-61, usu-text-123, kent-126 or sc037-37 (z10k-cc0-61's table layout sits on a navy header band and fails the title-box test). The render result's `quality.native` reports `slides`, `placeholder_slides` and `text_in_placeholders_pct`. A content layout whose body placeholder sits under narrow side artwork (a quarter inch or more of overlap across a left or right edge) is not picked for these text kinds: they keep their drawn form, because the `CHROME_COLLISION` such a body raises is one the author cannot clear when the kind chose the layout. Likewise a derived layout whose own rules (connectors or line shapes, read as `LayoutMetadata.RuleRegions`, not as decor) run through the zone a takeaway, bottom line or source line takes below the content frame is not bound for a slide that carries one: the band would be drawn across the rules, so the slide keeps its drawn form (go-slide-creator-zslnv, iowa-32 "Four Column Text Layout"). A slide that names a layout in `layout` which the deck's own catalog does not bind (a layout on another master, a colour family, a second page of text) binds to it when that layout's own placeholders hold the slide's kind, by the same rules and with the fill test waived; a layout that cannot hold the slide is a warning naming it, and `examine_template` `layout_families[].kinds` and `list_slide_kinds` `template_layouts` list those layouts (go-slide-creator-0asdh). A page of text whose body sits under side artwork is not a candidate for the deck's own page of text; a sibling page without artwork is.
**Text-only and badge signatures** (go-slide-creator-5ncpx, `layout_implicit_text.go`, `layout_implicit_signature.go`): a one- or two-character placeholder (a numeral or icon-font glyph) is a badge: it is left unfilled and does not keep a picture page from binding. A title over a heading-and-text pair per column, three or more columns, is a `pillars` layout (bound only where the slide names the layout; the deck's own catalogue keeps the drawn pillars); a title over figure-sized values (36pt or more, at least 1.4 times their labels) with no other text is a `kpi_snapshot` layout. A subtitle strip above picture cards is not a card's text; a text counts as a picture's caption only when it sits under that picture; texts that do not pair one to one leave the page unbound. A title plus one picture and no text is a `title` layout the slide names (never bound unnamed); a chart with a small heading strip over its text is a `chart_insight` layout. A layout named cover or title slide is not a content page for `unreached_layouts`. Quote layouts have no signature: the quote tag is the only reliable mark. Where no kind fits (icon grids, picture-only walls, multi-picture pages with more texts than pictures), the layout stays reachable through `layout_page` and its slot map, not through a kind.

**Title, table and statement checks** (`layout_implicit_title.go`, `slides/layout_bound_fit.go`; go-slide-creator-sj7r7, -du959, -emmis, -141fa): a derived layout carries its visible title placeholder as a measured frame (`KindLayout.Title`), and a slide whose title the frame cannot hold is a miss, so the slide falls to the next layout or its drawn form instead of failing at render: the title is measured with the render's own fit (`generator.MeasureTitleFit`: no overflow, nothing below the comfort size, as `title_wraps` / `TITLE_OVERFLOW` judge it) and must stay within two lines at the size written (the `TITLE_TOO_LONG` limit); a slide that names the layout keeps the first two tests and waives the line limit. A derived table layout measures the slide's table against its table (or body) frame with the table preflight (`generator.DetectTablePreflight`): a frame that would drop rows (`table_rows_truncated`) is a miss. A layout the classifier tags `title-at-bottom` or `title-hidden`, or whose title placeholder ends above the slide's top edge, is built for a quote or a statement and binds only those kinds unnamed; a named layout may bind any kind. A hidden title (frame off the slide) is still filled, for the outline and screen readers, but no title fit, `TITLE_OVERFLOW`, `title_wraps` or readable-size finding is measured against it (`generator.HiddenTitlePlaceholder`). The statement of a `big_statement` and the quote of a `quote` go in the body set in the largest type (then the largest frame; file order on a tie), the context or attribution in the smaller one, whatever their placeholder order (`largestFirst`).

| `kind` | Slot names (indexed entries count from 1) | One layout per |
|--------|-------------------------------------------|----------------|
| `team` | `title`, `member_N.name` / `.role` / `.bio` / `.photo` (or `member_N.text`: name, role and bio, one per line) | member count (a 3-person and a 4-person layout) |
| `kpi_snapshot` (`kpi`) | `title`, `kpi_N.value` / `.label` / `.delta` / `.comparator` (or `kpi_N.text`) | KPI count |
| `stat` | `title`, `value`, `label`, `context` | - |
| `quote` | `title`, `quote`, `attribution`, `role` | one quote |
| `image_case` (`image-text`) | `title`, `image`, `eyebrow`, `heading`, `body`, `bullets`, `metrics`, `caption` | - |
| `chart_insight` (`chart`) | `title`, `chart` (the chart placeholder), `body` (the insights as bullets) | with and without a text placeholder |
| `table` | `title`, `table` (the table placeholder) | - |
| `comparison`, `executive_summary` (`columns`) | `title`, `body`, `body_2`, `body_3` ... (column i: the header or lead as the first paragraph, its items or support as bullets) | column count |
| `prose_2col` (`columns`) | `title`, `body`, `body_2` (column i: the heading in bold, then its running paragraphs with no bullet glyph) | - |
| `big_statement` (`statement`) | `title`, `statement`, `context`, `image` | - |
| `photo_grid` | `title`, `item_N.image` / `.heading` / `.body` (or `item_N.text`: heading and body) | item count |
| `title` (`cover`) | `title`, `subtitle`, `eyebrow`, `image` | with and without a cover picture |
| `closing` (`conclusion`) | `title`, `subtitle`, `bullets`, `image` | with and without a picture |

A layout fits a slide only when it has a slot for every field the slide carries (a field without a slot would be dropped, unless it folds: a `title` slide's `subtitle` becomes the eyebrow line; an `image_case`'s `metrics` and `bullets` go into the `body` slot, its `caption` after the body text; when one field is all that is missing, `SEMANTIC_LAYOUT_ROUTE` is a warning with `details.drop_fields`), exactly as many `member_N` / `kpi_N` / `item_N` entries as the slide has, and `max_chars` room for each text; a photo slot the slide has no picture for stays empty, except on `title` and `closing`: a layout that declares an `image` slot fits only a slide with an `image` (declare a second layout without the slot for the plain cover / closing). Slot names must name a placeholder `idx` of the layout, like any other `slots` entry. `callouts` on an `image_case` slide, and a `connectors` / `highlight_*` on a `comparison`, have no slots, so such a slide keeps its pattern. A slide whose `layout` names a layout bound to its kind (hint key, alias or display name) is rendered on that one. Several layouts may declare the same kind (base layouts first, `explicit-only` and variant ones after, each in layout-id order; of those that fit, the one leaving the fewest slots empty wins); a `stat` layout may name its slots `stat_1.value` / `stat_1.caption`; the families `chart`, `table`, `image-text` and `columns` that `onboard-template` drafts bind the kinds above; deprecated and `selection: "never"` layouts are skipped; spellings `kpi`, `statement`, `imagecase`, `people`, `cover` and `conclusion` are accepted. A `title` or `closing` slide takes an optional `image` (a path / url or `{path|url, alt}`) that fills the layout's picture slot (`image`; on a layout without one the picture is dropped with an advisory `CONTENT_DROPPED`, not refused); a picture slot the slide did not ask for is dropped from the slide without a `PLACEHOLDER_UNFILLED` note.

#### Onboarding a template

The end-to-end walkthrough (conformance, draft, review, embed, gate, plus `layout_id` / `placeholder_id` resolution and what generation does to a large package) is [LARGE_TEMPLATES.md](LARGE_TEMPLATES.md); this section is the reference for the command's outputs.

Nobody hand-writes `layout_hints` for 50-90 layouts; `json2pptx onboard-template <template.pptx> --out onboarding` drafts them and renders a contact sheet to review. It never modifies the template unless `--apply` is given.

| Output | Content |
|--------|---------|
| `onboarding/layout_hints.draft.json` | The sidecar: `layout_hints` (one entry per layout), `entries` (per layout: key, name, structural `signature`, canonical `role`, `confidence` 0-1, `status`), `families`, `review` (low confidence, base/variant doubts, alias collisions), `unclassified` (no canonical role and no structural tag: described by nobody, never guessed) and `drift`. |
| `onboarding/contact-sheet/index.html`, `index.md` | Every layout grouped by family and role: the rendered preview (LibreOffice + ImageMagick, via the layout preview renderer) with each slot outlined and labelled `slot name · idx N · placeholder id`, confidence, alias, variant and selection. Layouts that fail to render and a missing renderer are reported on the sheet; the run never aborts for one layout, and without a renderer the sheet shows slot wireframes only. |

What is drafted per layout: an `aliases` slug of the display name (omitted when it would collide with a canonical id, a role name, a generated id or another alias), a `kind` only from non-canonical words (a kind equal to a canonical id would outrank every other candidate, so the draft never changes selection by itself), a one-line `intended_use`, `slots` named from the authored shape names with their `idx`, role and measured `max_chars`, and `family` / `variant_of` / `variant` / `selection` for layouts whose display names share a stem once tone, colour, version and trailing-number words are removed ("Content", "Content Dark", "Content Photo 2"): the plainest member is the base, the others are `explicit-only` variants. A layout whose name stem is unique gets no family, so a template with one layout per role is drafted without any selection change. Typing detail (go-slide-creator-gj1lm): `quote` is proposed for a layout the classifier tagged `quote` (it is already a candidate for the canonical id), `statement` and `big-number` (up to three content frames, as `stat`) likewise, and the slots of a typed layout use the kind's vocabulary (`slides.KindSlotVocabulary`) with the largest text frame first; a layout whose title sits beside its content never gets `table` or `chart`; each role reported as `AMBIGUOUS_CANONICAL_ROLE` gets `preferred_for` on the layout it already resolves to. `--apply --sidecar` writes the catalog to `<template>.metadata.json` instead of the template.

### Storing the kind-to-layout mapping (`--layout-map`)

`onboard-template` also stores which layout each DeckSpec kind lands on, once per template, so later sessions and smaller models reuse it without restating `meta.layout_map`. The geometry default keeps working without it; the stored map only steers.

1. `json2pptx onboard-template <template.pptx> --layout-map-draft draft.json` writes `{"layout_map": [...], "never": []}`: the `draft_layout_map` `examine_template` reports, a starting point.
2. Look at the pages (the contact sheet), keep the entries that fit, correct slots, and list in `never` the layout ids or names never to select automatically (vertical text, legacy variants). A bare array of entries is accepted too.
3. `json2pptx onboard-template <template.pptx> --layout-map draft.json` checks every entry exactly as `meta.layout_map` is checked (unknown layout, box or slot; a box of the wrong type; a vertical-text layout; a box used twice) and refuses an entry whose layout is in `never`. It then renders one probe slide per remaining entry: the kind's copy-ready example reduced to the fields the entry gives a box, and again with each mapped box's text stretched to 90% of its character budget. An entry is stored only when the probe slide lands on the layout and raises no error, overflow, truncation, collision, contrast or dropped-content finding. It prints `stored` or `rejected` with the reason per entry, writes the sidecar, and exits non-zero when nothing was stored. `--json` prints the same as JSON. Re-running replaces the sidecar with what the last run stored.

The sidecar is `<template>.layoutmap.json` beside the `.pptx` (as `<template>.stencils.pptx` is): `{"version": 1, "template_sha256": "...", "layout_map": [{"kind", "layout", "slots"?}], "never": [...]}`. Commit it with the template. When the template file's hash no longer matches `template_sha256` the sidecar is ignored with one info `SEMANTIC_LAYOUT_ROUTE` finding at `/meta` (re-run the command to verify and store again); it is never an error. The shipped templates ship none.

Compile: for a kind the deck's `meta.layout_map` has no entry for, the stored entries apply exactly as if written there (an authored entry for the kind wins), and one info finding says the stored map applied. Layouts in `never` get selection `never` while the template is analysed, so no kind, breadth proposal or automatic choice lands on them; a slide can still name one in `layout`. `examine_template` returns `stored_layout_map` and `stored_never`; `list_slide_kinds(kinds:[k], template)` lists the stored layouts for the kind and appends `Stored for this template: Layout (slot=box, ...)` to `layout_slots`.

Workflow: run the command, open the sheet, fix the entries in the sidecar and set `"reviewed": true` on each one you checked. A re-run never overwrites a reviewed entry (it is copied verbatim and reported `kept-reviewed`), merges an unreviewed hand-written entry with the proposal (declared fields win) and matches layouts by display name and signature, so reordering or renumbering the layouts keeps every entry and reports no drift; `drift` lists layouts added, removed or changed since the last run. `--apply` (alias `--write`) embeds `layout_hints` in `ppt/go-slide-creator-metadata.json` (every other metadata key is kept) and re-validates it. It refuses (exit 2, nothing embedded) while a layout is still in `unclassified` or `review` unless `--accept-unreviewed` is given (the run then warns and the entries stay unreviewed); `--output FILE` writes the result there and leaves the input untouched. `--check` writes nothing and exits non-zero when the embedded catalog does not describe every layout (or names a layout that is gone), for template build pipelines. `reviewed` is a `layout_hints` field the engine ignores at generation time.

### Metadata sidecar (use a designer file unmodified)

The metadata above can also live outside the `.pptx`, so a designer's file is never rewritten. A sidecar is a JSON document of the same schema as the embedded part (every key: `layout_hints`, `semantic_accents`, `surface_tints`, `data_palette`, `grid`, and any key added later). It is merged over the embedded part field by field, the sidecar winning: objects merge key by key at every depth (one `layout_hints` entry, or one `semantic_accents` key, can be overridden alone), any other value replaces. Sources, nearest wins:

1. `--metadata FILE` (on `generate`, `semantic validate|compile|render`, `validate-template`, `examine-template`, `onboard-template`);
2. `<template>.metadata.json` beside the template (the extension is compared case-insensitively);
3. `<template-name>.json` in the first directory that has it: `$JSON2PPTX_TEMPLATE_METADATA_DIR` (a path list), the per-OS config directory's `template-metadata/` (see `json2pptx paths`), the legacy `~/.json2pptx/template-metadata/`.

The merged result is validated like an embedded part (a stale `layout_hints` key is `TEMPLATE_LAYOUT_HINT_INVALID`, naming the layout), and the sidecar's content is part of the template's cache identity. `validate-template` and `examine-template` list the merged sources (`metadata_sources`) when a sidecar contributed. `onboard-template` reads the merged metadata, so `--check` counts sidecar entries as described; `--apply` still embeds into the `.pptx` (or `--output`). The `layoutmap.json` sidecar below is separate: it holds the verified kind-to-layout map and never-list; `layout_hints` selection `never` in a metadata sidecar has the same effect.

A template shipped in the binary takes a sidecar the same way: `templates/<name>.metadata.json` is embedded next to the `.pptx` (`templates/embed.go`) and written beside the extracted copy, so it is read as source 2 whether the template comes from a `--templates-dir` or from the binary. `templates/business-template.metadata.json` reorders `data_palette` so every neighbouring pair differs by at least `svggen.MinSeriesDeltaE` (go-slide-creator-mo6sm); the `.pptx` is unchanged.

### Layout-name vocabulary (any language)

A layout's display name is one of the signals that tag it (`quote`, `statement`, `big-number`, `team`, `mockup`, `section-header`, `agenda`, `timeline-capable`, `icon-grid`, `closing`, `thank-you`) and give it a canonical role (a `closing` or `thank-you` name makes it Closing, `section-header` makes it Section Divider). One table (`internal/layoutvocab`) holds the words for every consumer: the template classifier, canonical layout resolution (`title` finds a cover by name), the semantic binder (the ending layout for `closing`, layouts for another purpose such as appendix or contact, dark / light variants) and `onboard-template`'s family stems. English, German, French, Italian and Spanish words are built in, so "Abschluss", "Kapiteltrenner", "Zitat", "Grosse Zahlen", "Inhaltsverzeichnis", "Clôture", "Chiusura" or "Cierre" are read like "Closing", "Section Divider", "Quote", "Big Data" and "Agenda". Names are compared lower-cased with accents folded (`Übersicht` = `ubersicht`); a word is matched as a substring, and a word written `=word` only as a whole word (`=end` matches "End slide", never "Agenda"). Structure still wins over names (blank and divider roles come from placeholders and `sldLayout` type first, see above); the name is the fallback.

A template that names its layouts in another way extends the table without a rebuild. Words are added only, never removed, and the roles are the tag names above plus `cover`, `blank`, `ending`, `purpose`, `variant`, `tone-dark` and `tone-light`:

- per template, in the metadata part or a sidecar: `"layout_keywords": {"closing": ["abschlussfolie"], "section-header": ["=trenner"]}`;
- per deployment: the `layout_vocab` key of the config file (same shape, see `docs/CONFIG.md`), a `layout-vocab.json` in a config directory, or the JSON file named by `JSON2PPTX_LAYOUT_VOCAB`.

`onboard-template` prints, per layout, the tags its name alone earned (`name_tags` in `--json`), so a wrong one is visible; fix it with `layout_keywords`, or override the layout with `layout_hints` (`preferred_for` tags, `selection`), which stay the escape hatch.

### Layout-map sidecar lookup and staleness

`<template>.layoutmap.json` is looked up beside the template (extension case-insensitive), then as `<template-name>.json` in `$JSON2PPTX_LAYOUTMAP_DIR`, the config directory's `layoutmaps/` and the legacy `~/.json2pptx/layoutmaps/`, so a read-only or shared templates directory can carry one. It records the file hash and a `layout_fingerprint` (layout names and placeholder boxes): a re-save that changes the hash but not the layouts keeps the sidecar in force. When a sidecar exists but matches neither, it is ignored and every route reports `TEMPLATE_LAYOUTMAP_STALE` (review): the never-list is not in force until `onboard-template --layout-map` verifies and stores it again.

### Template Conformance Check

Run `json2pptx template-check` to verify metadata completeness:

```bash
json2pptx template-check templates/midnight-blue.pptx
```

The checker FAILs when a `surface_tints` value is neither a scheme color name nor 6-digit hex, or a `data_palette` entry is not a theme slot name (`dk1`, `dk2`, `lt1`, `lt2`, `accent1`–`accent6`, `hlink`, `folHlink`; hex is not resolved for charts). It WARNs when `surface_tints` is present but omits one of the four roles. At generation time an invalid surface tint falls back to the pattern's default instead of being written into slide XML.

On One Content and Two Content layouts, the visible title font must be larger than the first-level body font. `template-check` reports a typography warning when the body is the same size or larger; layouts with unresolved font sizes are not judged by this check.

## Conformance Checking

Run the conformance checker against any template:

```bash
json2pptx template-check <template.pptx>
json2pptx template-check --json <template.pptx>   # machine-readable output
json2pptx template-check --strict <template.pptx> # WARNs also exit non-zero
json2pptx template-check --allow "Mandatory layout" <template.pptx>  # suppress WARNs by check-name prefix
```

`--allow <check>` (repeatable, also on `validate-template`) drops WARN checks whose `check` name equals or starts with the given text (case-insensitive); a FAIL is never suppressed, so waiving a warning cannot hide an unrelated failure. The corpus allow-list (`internal/template/testdata/conformance_allowlist.json`) is per check the same way: each entry names the exact `checks` it waives and every other FAIL or WARN on that template still fails the corpus test.

The checker reports the checks below, one table row per check name in the report. Checks that can fire for many layouts (naming, duplicates, geometry, typography, static text, overlap, layering, tags) report **one WARN per check** that lists the affected layouts (the first five plus a count), so a catalog template yields a handful of warnings.

| Check name in the report | Severity | Rule |
|---|---|---|
| `Mandatory layout: <Role>` | FAIL (WARN for a synthesizable or substitutable role) | All 7 mandatory layouts are present (by name, tag, **or canonical-role classification**); Title Slide and One Content must additionally resolve as `layout_id` `title` / `content` (see Mandatory Layouts notes). Each role is reported as the layout generation binds for its canonical `layout_id` (`layout.ResolveCanonicalLayout`: metadata role, base before variant, name hint, a title above its body slots, fewest content slots, lowest layout number; `two-column` skips agenda / stat / team / image-grid layouts while a plain text-column pair exists), the same layout the profile's `role_bindings` names (go-slide-creator-mbyvl) |
| `<Role>: has <type> placeholder` | FAIL (WARN for Title Slide subtitle, Section Divider and Closing title) | Each mandatory layout has its required placeholder types (title; subtitle on Title Slide; body on One Content) |
| `<Role>: minimum <N> body placeholders` | FAIL | Two Content has at least two body/content placeholders |
| `Layout name matches canonical role: <Role>` | WARN | A role has no canonically named layout; the one layout chosen for the role (highest confidence, then file order) should be renamed in place (e.g. "Cover Slide" to "Title Slide"). Other variants of a role are never asked to rename, and a layout whose `layout_hints` entry sets `variant_of` is not considered at all |
| `Duplicate layout signature` | WARN | Two or more layouts share the **same canonical role, structural signature and name family** (name minus digits and punctuation, so "Title and Content 01" / "02"). Layouts with different names (dark, photo, colour variants) and layouts whose `layout_hints` entry sets `variant_of` are intentional and are not flagged |
| `Section Divider: has Section Number placeholder` | WARN | Every section-header layout has a section-number frame (see Section Number Placeholder) |
| `Section Number: minimum width (3 inches)` | WARN | The section-number frame is at least 2,743,200 EMU wide |
| `Slide size: p:sldSz present and within OOXML range` | FAIL | `p:sldSz` is present and `cx` / `cy` are within 914,400-51,206,400 EMU |
| `Placeholders within slide canvas` | WARN | Placeholders extending more than 1% past the right or bottom edge (negative coordinates are ignored) |
| `Footer placeholder set complete or absent` | WARN | The resolved `dt`, `ftr`, and `sldNum` slots appear together, or not at all (one aggregated check) |
| `Footer placeholders at the page bottom` | WARN | No `dt` / `ftr` / `sldNum` slot sits above two thirds of the slide height or under the layout's own body (a Google Slides / Canva export keeping the master's 10 x 7.5 in footer coordinates on a 20 in page); the engine ignores such a slot as the footer band and draws deck chrome at the bottom margin |
| `No conflicting structural tags` | WARN | A layout is not classified as both `content` and `section-header` |
| `Text placeholders do not overlap` | WARN | Title, subtitle, and body/content placeholders do not intersect by at least 1 mm in both dimensions and 2% of the smaller slot (section-number frames and picture/text overlays excluded) |
| `Image does not cover title` | WARN | An image placeholder that overlaps a title precedes it in the layout shape tree |
| `Content title larger than body` | WARN | A visible title on One Content or Two Content is larger than first-level body text when both sizes resolve; layouts named as One / Two Content are judged even when an oversized body font stops the classifier recognising the role; a `stat` display numeral, section number, eyebrow or footer slot is not body text and is ignored |
| `Content title geometry consistent` | WARN | The title of every One Content, Two Content and Blank + Title layout matches the first One Content title in x, y, width, height (+-0.1in) and vertical anchor, so headlines do not jump between slides |
| `No fixed text in layout shapes` | WARN | No non-placeholder layout shape carries text that would be copied onto every slide (a "Confidential" label on 90 layouts is one WARN) |
| `Theme: slide master theme relationship resolves` | FAIL | Every slide master's theme relationship resolves (a dangling rel fails) |
| `Theme: theme part present` | FAIL | A `ppt/theme/theme*.xml` part exists |
| `Theme: theme part parses` | FAIL | The first theme part parses |
| `Theme: major font (titles) defined` | FAIL | The raw `a:fontScheme` has a non-empty major latin typeface (no silent default to Calibri) |
| `Theme: minor font (body) defined` | FAIL | The same for the minor (body) typeface |
| `Theme: scheme colors are 6-digit hex` | FAIL | Every scheme color is a valid 6-digit hex value (`GGHHII` fails instead of being dropped) |
| `Theme: all 12 scheme colors defined` | FAIL | The theme defines all 12 scheme colors |
| `Theme: <slot> is dark (luminance < 50%)` / `Theme: <slot> is light (luminance > 50%)` | WARN | Polarity: `dk1` / `dk2` are dark, `lt1` / `lt2` are light |
| `Theme: accent1 visible on lt1 (contrast >= 2:1)` | WARN | `accent1` has at least 2:1 contrast against `lt1`; it can still be intentional on a dark surface, but should not lead charts on the light canvas |
| `Metadata: surface_tints and data_palette colors valid` | FAIL | `surface_tints` values are scheme names or hex; `data_palette` entries are theme slot names (see Template Conformance Check above) |
| `Metadata: surface_tints defines all four roles` | WARN | `surface_tints`, when present, defines `subtle`, `paper`, `elevated`, `inverse` |
| `Metadata: data_palette neighbours distinguishable` | WARN | Two neighbouring `data_palette` colours (resolved through the theme) differ by less than 25 CIE76 delta E; a chart that draws every slot then takes the tonal ladder of `accent1` and reports `chart.palette_indistinguishable` |
| `Theme: all slide masters share one theme` | WARN | Two slide masters reference themes with different colours or fonts (identical copies are fine); each layout resolves against its own master's theme |
| `Master color map is the identity (tx1=dk1, bg1=lt1)` | WARN | A slide master's `<p:clrMap>` remaps `tx1` / `bg1` / `tx2` / `bg2` (a dark master with `bg1="dk1" tx1="lt1"`); the remapped attributes are named so the author can confirm the dark master is intended |

Exit codes:
- **0**: All checks pass (WARN findings do not fail the check unless `--strict` is given)
- **1**: One or more mandatory checks failed

### Known Exceptions

Bundled designer templates pass `template-check` with zero FAIL and zero WARN findings (`internal/template/testdata/conformance_allowlist.json` has no exceptions). Check 18 (`Content title geometry consistent`, go-slide-creator-kyk01) is the one that needed repairs, below. `abstract` accent1 was deepened from `#E9E6DF` to warm neutral `#8E8172` so it is visible on the white canvas. `blue-corporate` now has a native date placeholder alongside its footer and page-number placeholders. Check 18 (go-slide-creator-kyk01) aligned the content-family titles: `abstract` One Content adopted the Two Content / Blank + Title title box (and the body moved to the same top and full width); `business-template` One Content and Blank + Title adopted Two Content's title box (One Content's subtitle now sits between title and body); `blue-corporate` Blank + Title adopted its One Content title box. `modern-template` was repaired the same way, so the allow-list is empty.

`modern-template.pptx` previously lacked `Two Content`, `Blank`, and `Blank + Title`. Those layouts were authored into the template directly via OOXML edits (preserving all embedded media byte-for-byte) and `modern-template` is no longer allow-listed.

`abstract.pptx` previously lacked a subtitle on Title Slide, was missing `Two Content`, `Blank`, and `Blank + Title`, and its Section Divider had no `Section Number` placeholder. The Title Slide was edited to add a subtitle; `Section Break 1` was renamed to `Section Divider` and a `Section Number` placeholder was added; `Introduction` was renamed to `One Content`; new `Two Content`, `Blank`, and `Blank + Title` layouts were authored. All embedded SVG decorations preserved byte-for-byte; `abstract` is no longer allow-listed.

`blue-corporate.pptx` previously had no native Title Slide, Section Divider lacked a title placeholder, and `Blank` / `Blank + Title` were missing. Pre-flight classification (`internal/template/ClassifyCanonicalRole`) found two One Content duplicates (`Title`, `Title and content 01`, both signature `body+title` @ 0.85) and a structurally-section-divider layout (`Section break with image 01`, signature `body*2[side-by-side]` @ 0.90). The repair: `Title` was repurposed into a `Title Slide` (its huge 80pt body became `ctrTitle`, the small uppercase header became `subTitle` idx=1), `Title and content 01` was renamed to `One Content` (canonical-name fix), `Section break with image 01` was renamed to `Section Divider` and its first body placeholder was retyped to `title` while the second was renamed `Section Number` (idx=11, 208pt accent body — already structurally a section number per the existing `##` prompt, 3.94" wide ≥ 3"). New `Two Content` (slideLayout5), `Blank` (slideLayout6), and `Blank + Title` (slideLayout7) layouts were authored, registered in `slideMaster1.xml.rels` (rId6–rId8) + `sldLayoutIdLst` and `[Content_Types].xml`. All 4 embedded SVG decorations preserved byte-for-byte; `blue-corporate` is no longer allow-listed.

`modern.pptx` previously lacked `Two Content`, `Section Divider`, `Blank`, `Blank + Title`, and `Closing`. Pre-flight classification (`internal/template/ClassifyCanonicalRole`) identified two layouts that already structurally matched canonical roles — `Title + subtitle` (signature `subtitle+title` @ 0.95 → Title Slide) and `Content 1` (signature `body+title` @ 0.85 → One Content) — and two more that could be repurposed in place: `Table` (signature `title` @ 0.85 → Title Slide ambiguity, no usable body, fitting candidate for Section Divider repurpose) and `Content 3` (signature `body+image+title` @ 0.85 → One Content duplicate, dark photographic backdrop fitting a Closing visual identity). Repair: `Title + subtitle` was renamed to `Title Slide`; `Content 1` was renamed to `One Content` (the implicit-body placeholder retyped explicitly to `body` idx=1); `Table` was repurposed as `Section Divider` (tbl/dt/ftr/sldNum placeholders dropped, a `Section Number` body placeholder added in the upper-right at 3.7" wide × 136pt accent1 right-aligned with `##` prompt, and the title repositioned to the left of the section number); `Content 3` was repurposed as `Closing` (body idx=10 retyped to `subTitle` idx=1; slide4 — which uses this layout for its "THANK YOU" content — was updated in lockstep to keep its placeholder type aligned). New layouts authored: `Two Content` (slideLayout7, title + body idx=1 + body_2 idx=2 side-by-side), `Blank` (slideLayout8, empty `spTree`), `Blank + Title` (slideLayout9, title only). New layouts registered in `slideMaster1.xml.rels` (rId8/rId9/rId10), `sldLayoutIdLst` (ids 2147483700/701/702), and `[Content_Types].xml`. All 4 embedded media assets (hdphoto1.wdp, image1.png, image2.png, image3.png) preserved byte-for-byte (SHA-256 manifest verified pre/post repair). `modern` is no longer allow-listed.

`business-template.pptx` previously had no native `Two Content`, `Section Divider`, `Blank`, `Blank + Title`, or `Closing` layouts; `Title Slide` lacked a `subtitle`. Pre-flight classification (`internal/template/ClassifyCanonicalRole`) flagged four One Content candidates (`BLANK - Left LARGE Logo` @ `body+title` 0.85, `UNKNOWN IF USED 01` @ `body*2+title` 0.85, `Basic Page` @ `body+subtitle+title` 0.85) and one Title Slide candidate (`Custom Layout` @ `title` 0.85). Repair: `Custom Layout` renamed to `Title Slide` (subTitle idx=1 authored below the title; title widened to full width and repositioned at y=2.2M EMU + cy=2.2M EMU so 2-line wraps no longer collide with the subtitle); `Basic Page` renamed to `One Content` (body idx 14 → 1; sample slide3 updated in lockstep); `UNKNOWN IF USED 01` repurposed as `Section Divider` (already had a 208pt `##` body idx=13 in the upper-right at 4.94" wide — meets all template-spec thresholds — its cNvPr renamed to `Section Number` and lvl1pPr given `algn="r"` + accent1 solidFill; the extraneous 4.97" × 1.55" body idx=14 description was removed because it overflowed at text-fit P4 density and is not part of the canonical Section Divider role); `BLANK - Left LARGE Logo` repurposed as `Closing` (body idx=10 retyped to `subTitle` idx=1; slide1 updated in lockstep; and crucially, the layout's decorative bottom-right "My Consulting Company" Futura TextBox — which was also named `Title 1` and was being picked up by the engine as the title shape, routing slide titles to the wrong position — was renamed to `Company Branding`). New `Two Content` (slideLayout5, type=twoObj, title + body idx=1 + body_2 idx=2 side-by-side at 18pt), `Blank` (slideLayout6, type=blank), and `Blank + Title` (slideLayout7, type=titleOnly) layouts authored, registered in `slideMaster1.xml.rels` (rId6/rId7/rId8), `sldLayoutIdLst` (ids 2147483800/801/802), and `[Content_Types].xml`. The single embedded asset (`ppt/media/image1.emf`, sha256=8e815842b0d2622a657c6a18186292e8c3fb9a94ffc5cb558ac2961da02a2159) and `docProps/thumbnail.jpeg` (sha256=08fce7b6d96b7444b9eba655bcbf9ce9ffa8fe1447fc55df8be5cee990ea7f5c) preserved byte-for-byte in that repair. `business-template` is no longer allow-listed.

Portability follow-up (`go-slide-creator-a73sq`): removed the fixed "My Consulting Company" shapes from the Closing and One Content layouts, plus the sample logo image and its now-unused EMF relationship/content type. Layout IDs and placeholders remain unchanged. `template-check` now warns on non-placeholder text in any layout shape.

`modern-yellow.pptx` previously had `dk1=#FFFFFF` (theme polarity wrong — body text rendered white-on-white), Title Slide lacked `subtitle`, and `Two Content`, `Section Divider`, `Blank`, `Blank + Title`, `Closing` were all missing. Pre-flight classification (`internal/template/ClassifyCanonicalRole`) found two layouts that already structurally matched canonical roles — `111_Custom Layout` (signature `title` @ 0.85 → Title Slide) and `51_Custom Layout` (signature `body+title` @ 0.85 → One Content) — plus one layout (`42_Custom Layout`, two body placeholders, no title, no canonical role) whose existing `##` body placeholder in the upper-right was already structurally a Section Number, and one layout (`69_Custom Layout`, body only with decorative semicircle, no canonical role) that had no fitting canonical repurpose. Repair: `111_Custom Layout` renamed to `Title Slide` with a subtitle placeholder added below the title; `42_Custom Layout` repurposed as `Section Divider` (body idx=101 retyped to `title`; body idx=100 cNvPr renamed to `Section Number` — already had the `##` prompt + 208pt font at 4.88" wide upper-right — added right-align + accent1 fill; layout type set to `secHead`); `51_Custom Layout` renamed to `One Content` (body idx changed from 11 → 1 to satisfy canonical-placeholder gate; sample slide3 updated in lockstep); `69_Custom Layout` renamed to `Statement` (go-slide-creator-an1n) so its name-based classifier tag is `statement` rather than an empty tag set — it has no canonical role, so it stays a non-mandatory decorative single-body card; its decorative shapes are preserved and its `slideLayout4` ID is unchanged so existing `layout_id` pins still resolve. New `Two Content` (slideLayout5, type=twoObj), `Blank` (slideLayout6, type=blank), `Blank + Title` (slideLayout7, type=titleOnly), `Closing` (slideLayout8, ctrTitle + subTitle) layouts authored, registered in `slideMaster1.xml.rels` (rId6–rId9), `sldLayoutIdLst` (ids 2147483800–803), and `[Content_Types].xml`. Theme `dk1.lastClr` swapped from `FFFFFF` → `000000` so dk1 actually renders as the dark text colour (lt1 unchanged at `FFFFFF`, master clrMap unchanged). No `ppt/media/*` assets exist in this template (the only binary, `docProps/thumbnail.jpeg`, was preserved byte-for-byte; sha256=74f15ab92c943e7a908c4640d4ad8d7c8eaa74a94d9eb2930843235225ecdb20). `modern-yellow` is no longer allow-listed.

### Programmability

Templates fall into two categories:

- **Programmable** (regenerable from `cmd/mktemplate`): `forest-green`, `midnight-blue`, `warm-coral`.
- **Designer-grade synthetic** (regenerable from `cmd/mktemplate`, `designer.go` / `designer_defs.go`; they reproduce the structural mechanisms of large designer files with original artwork): `atlas-multimaster`, `harbor-artwork`, `studio-rail`. Their theme faces are ones the engine embeds metrics for, so every host (macOS, the Linux CI image with only Liberation, DejaVu and Carlito) measures and wraps them identically: Lora (a serif display major) and Poppins Light (a face wider than Calibri) plus Arial; a face the host merely happens to install (Georgia, Verdana, Trebuchet MS) would measure differently per machine and break the sha-keyed corpus allow-lists.
- **Designer-owned** (must be repaired in place — `mktemplate` cannot reproduce embedded decorative assets, custom layout shapes, or intentional theme polarities): `abstract`, `blue-corporate`, `business-template`, `modern`, `modern-template`, `modern-yellow`.

See [TEMPLATE_ANALYSIS.md](TEMPLATE_ANALYSIS.md) for the full per-template matrix, current conformance status, and the in-place repair workflow for designer templates.

## CI Template Gate

Beyond `template-check`, every PR that touches `templates/`, `internal/template/`,
or `internal/examine/` runs the **template gate** (`.github/workflows/templates.yml`).
The gate runs `json2pptx examine-template <tpl> --gate` against every file in
`templates/` and **fails the build** if any of these hold for any template:

| Gate code | Fails when |
|-----------|-----------|
| `GATE.LAYOUT_EMPTY_TAGS` | A layout carries no classification tags (tag-based selection can never reach it). |
| `GATE.CANONICAL_COVERAGE_INCOMPLETE` | A content-bearing canonical family is missing — coverage must include all four of `title-slide`, `section-divider`, `one-content`, `qa-closing` — or the `one-content` family is covered only by Two Content (no One Content layout). |
| `GATE.SECTION_NUMBER_MISSING` | A section-divider layout has no section-number frame: neither a placeholder named `Section Number` nor a body frame detected by role. (Title placeholders are not name-checked: the normalizer maps every title / ctrTitle placeholder to `title` at generation, so `Title 1` passes.) |
| `GATE.ERROR_FINDING` | The examination emitted any error-severity finding. |
| `GATE.TEMPLATE_CHECK_FAIL` | `template-check` reports any FAIL (one violation per failed check), so the gate never passes a template the conformance checker rejects. |
| `GATE.PROFILE_ERROR` | The template profile reports an error-severity diagnostic (`LAYOUT_RELATIONSHIP_INVALID`, including a dangling master → theme relationship, or `UNUSABLE_GEOMETRY`). |

`--gate` writes a `gate.json` verdict (`{template, passed, violations[]}`) into the
examination output directory and exits non-zero on any violation; the run always
leaves the full `examination/` tree (including annotated SVGs) behind, which the
workflow uploads as the `template-examination` artifact so reviewers can visually
inspect a template change. The gate is implemented in `internal/examine/gate.go`
and is distinct from the report's `findings` envelope: the three structural checks
are gate-only (the report surfaces missing coverage as a *warning*), the next
check folds in any error-severity finding the report already carries, and the last
two fold in every `template-check` FAIL and every error-severity profile diagnostic.

`validate-template` likewise folds every `template-check` FAIL into its findings
as an error-severity `TPL.TEMPLATE_ERROR` (message prefixed `template-check FAIL:`),
so `valid` is `false` and the command exits non-zero for a template that cannot
generate; `valid` no longer reflects only the optional metadata JSON. Every WARN
is folded in too, as a warning-severity `TPL.TEMPLATE_ERROR` (prefix
`template-check WARN:`), so its warning count matches `template-check`;
`validate-template --strict` sets `valid` to `false` and exits non-zero while any
unsuppressed conformance WARN remains (`--allow` suppresses as above).

Each `validate-template` layout carries `placeholder_count` (every placeholder in the layout part, title included) and its layout part id in the text output. `validate-template --layouts-detail` (or `--verbose` for the shorter form) lists every placeholder: canonical id, `idx`, type, `max_chars` and, with `--layouts-detail`, the authored shape name (`shape_name`; duplicated names such as six `Content Placeholder 9` shapes are canonicalised to `body`, `body_2`, ...) and the box in points (`x_pt`, `y_pt`, `width_pt`, `height_pt`).

Run the gate locally before opening a template PR:

```bash
json2pptx examine-template <your-template.pptx> --out ./examination --gate
```

## Creating a New Template

1. Start from an existing conformant template (e.g., `midnight-blue.pptx`)
2. Modify theme colors, fonts, and layout styling in PowerPoint
3. Ensure all 7 mandatory layouts are present with correct placeholder names
4. Run `json2pptx template-check <your-template.pptx>` to verify
5. Optionally add metadata at `ppt/go-slide-creator-metadata.json`
6. Test with `json2pptx generate -json examples/basic-deck.json -template <name>`
7. For a template with about 20 or more layouts, follow [LARGE_TEMPLATES.md](LARGE_TEMPLATES.md) to onboard a `layout_hints` catalog.
8. Run `json2pptx examine-template <your-template.pptx> --gate` — the same gate CI enforces (see [CI Template Gate](#ci-template-gate))
9. To run your template through the repository's cross-template tests without renaming it, put it in `templates/local/` (gitignored) or list its directory in `JSON2PPTX_TEST_TEMPLATES_DIR`; known failures of that template go in a `<name>.test-exceptions.json` beside it (see `docs/TESTING.md`, "Adding your own templates to the test corpus"). To read its title, subtitle and takeaway budgets, `json2pptx semantic kinds <kind> --template-path <file>` (or `list_slide_kinds` with `template_path`) measures them on the file itself.
