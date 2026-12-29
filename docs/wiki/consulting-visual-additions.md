---
title: "Consulting visual additions"
type: documentation
summary: "Native consulting visuals, chart contracts, and authoring alternatives"
status: active
last_updated: "2026-10-17"
tags: [json2pptx, consulting-visuals]
---

# Consulting visual additions

Choose the form from the claim; back to the [catalog](layout-catalog.md),
[visual vocabulary](visual-vocabulary.md) and [segment guide](slide-estate-and-segments.md).
`list_slide_kinds(kinds:[chosen], fields:["example","item_schema_full"])`
is the live closed contract. For a raw pattern use `show_pattern(name)`.
These forms preserve authored text and refuse geometry that cannot hold it.
Native shapes/text/tables stay editable; SVG charts are pictures, not Office
chart objects.
Built-in image-hero kind, pattern and gallery previews, `make_deck` examples
and composition recipes use an illustrative operations image. Replace it
with your own image when authoring a deck;
missing authored paths still produce an asset error. The hero composition
uses the full-slide `blank` layout so its headline stays inside the image band.

## Native kinds and their matching patterns

| Kind → pattern | Use and bounds |
|---|---|
| `raci` → `raci-matrix` | `roles` 2–9 and `activities` 3–10 `{activity, scores}`; each score R/A/C/I/-, R/A (combined) or blank (a score list shorter than `roles` leaves the last roles blank) (an en or em dash is read as blank; drawn as –), at most one A per row (none is a SEMANTIC_DENSITY warning, no owner invented); caption-size legend of the letters in use (`legend: false` drops it). |
| `status_board` → `status-board` | `columns` 1–5, `rows` 3–10 `{workstream, statuses, value?, values?, emphasis?, trend?, comment?}; `first_header`, `comment_header` rename those headers, `value_headers` + `values` give up to three value columns`; red/amber/green per column (`grey` = not assessed), trend up/flat/down; `status_labels` puts a word beside each dot, `value_header` adds a plain value column, `emphasis` tints a (breached) row. Used status inks require contrast; optional `rag_colors`; a caption-size legend names the ratings and trend arrows in use (none for worded ratings without a trend; `legend: false` drops it). |
| `checklist` → `checklist` | `items` 3–10 `{label, state?: done|open|blocked, detail?}`; a state has text and a symbol (`state_labels` renames the words, `show_state_words: false` drops them), no state draws a plain marker and no status text. |
| `prose_2col` → `prose-2col` | Exactly two `columns`, each `{heading?, paragraphs}` with 1–4 paragraphs; running prose rather than bullet fragments. |
| `ipo_flow` → `ipo-flow` | Exactly three `boxes` `{heading, bullets}`; 2–5 bullets per input/process/output box. |
| `three_horizons` → `three-horizons` | Exactly three `horizons` `{title, timeframe, items}`; 1–4 initiatives per band. |
| `sources` → `sources-list` | `entries` 4–16 `{text, url?}`; numbered appendix references, set at 14pt, or 12pt for a long list. |
| `timeline_vertical` → `timeline-vertical` | `stops` 3–8 `{date, title, detail?}`; optional `alternating`, `highlight`. A timeline region also accepts `orientation: vertical` with 3–7 dated milestones and no ranges. |
| `maturity` → `maturity-ladder` | `rows` 3–8 `{label ≤60, current 1–5, target? 1–5}`, optional `levels` (five names ≤16): reached levels in a mid tint of the primary fill, the current level solid, the target level outlined; a target at or below current keeps the mid tint under its outline. |
| `maturity_stages` → `journey-maturity-model` | `stages` 3–6 `{label, description?, metric?, current?}`: a staircase that climbs, one step per stage; `metric` (a share or score such as ~40%) is set in the numeral's place. |
| `iceberg` → `iceberg` | `visible` 1–4, `hidden` 2–7 `{label, detail?}`, optional `hidden_share` (percent, written in the mass): the tip above the waterline against the larger mass below it. |
| `layer_flow` → `layer-flow` | `layers` 2–5 `{label, rows? [{name?, text}], text?}`, optional `lead` `{label, items}`: blocks with an arrow from each to the next; the lead feeds the whole stack. |
| `share_bars` → `horizontal-bar-with-callouts` | `bars` 3–8 `{label, value, callout?}`: bar length is the share, one callout per bar. |
| `spectrum` → `spectrum` | `left_label`, `right_label`, 2–6 `markers` `{label, position?}`; position 0–1 on every marker or on none (none spaces them evenly in the order written), optional highlight. |
| `issue_tree` → `issue-tree` | `nodes` 3–15 `{id, parent?, label, edge?, status?, value?}`; one or more roots, parent before child, 2–4 levels; branch label on the connector; status confirmed/rejected/open is written as a word. |
| `decision_tree` → `decision-tree` | Same explicit node contract, 2–4 levels, labelled branches and optional outcome value; a layout that does not fit names the node. |
| `stakeholder_map` → `stakeholder-map` | `points` 2–12 `{label, x, y, size?, status?}`, x/y 0–100, size 1–40; supporter/neutral/sceptical/blocker status (sceptical is an amber diamond, the others circles) and a compact used-status legend; `x_axis_label`, `y_axis_label`; `quadrant_labels` (4 names ≤30, clockwise from top left, `""` omits one; default Keep satisfied / Manage closely / Keep informed / Monitor, the mixed pair swapping when influence runs across). |
| `bullet_chart` → `progress-list` | `rows` 3–8 `{label, actual, target, unit?}`; finite nonnegative actual, positive target; actual bar and target tick on a shared row scale. |
| `image_hero` → `image-hero` | `image` with exactly one path/url, `headline` ≤160, optional eyebrow; only the headline is drawn (the slide `title` is filed in the speaker notes when it differs); `band: top|bottom|left` (default bottom). Full-slide image with native dark scrim and readable white text. Optional `takeaway` / `source` (≤200 each) stay inside the band; photo-overlapping automatic footer chrome is suppressed. The deck-level `meta.source` / `source` default is not stamped on the photo. On the raw path, slide source and takeaway route into the same band; use `values.takeaway` instead of an external pattern callout. Use sparingly for opening or transitions. |

Except source appendices and dense numeric-matrix value captions, native
text is measured at ≥12pt. A contract's
maximum count does not promise that every maximum-length field fits together;
shorten the copy or allocate a larger frame when a measured refusal occurs.
RACI/status matrices retain all rows at the readable floor; ordinary raw
native tables keep their existing density limits.

Seven framework host kinds expose the existing diagram families directly:
`venn`, `fishbone`, `pestel`, `nine_box_talent`, `heatmap`, `value_chain`,
`pyramid`. Their closed data fields and examples come from the corresponding
pattern; use live discovery rather than placing arbitrary diagram data in a
kind. `venn` takes an optional `overlap: {label, items?}`, the area every set
shares: it is drawn in the accent with its label, and an overlap with nothing
named in it stays a neutral tint, so name it whenever it carries the point. Set
labels and items grow with the circles (subhead and body steps at least), and
`fishbone` sets causes up to 16pt when every one fits, stepping down to 12pt.
A quantitative heatmap differs from `risk_heatmap`'s likelihood × impact.
The ramp is a tint of the template's `accent1`, never a fixed colour, and the strongest tint marks the worse end: `direction` (`higher_is_better` / `higher_is_worse` / `neutral`, default neutral = darker is higher) sets it for the grid and `column_directions` per column, so cost and on-time rate can share one grid; `scale` is `grid` (one range) or `column` (each column alone, the default once a direction is set); `highlight_rows` (0-based) frames the rows a title names; a directed heatmap prints a key in the corner ("Darker = worse" for higher_is_worse, "Darker = lower" for higher_is_better, where the low values are the worse end); `decimals` (0-4) prints every cell with that many decimals so a source figure 0.750 keeps its zeros, unset prints the fewest that show each value exactly. Its row and column labels have a 12pt minimum. Numeric values use the dense-caption
role (10pt minimum); the default native pipeline writes them at 12pt.
Crowded or long labels are refused instead of shortened silently. Stakeholder
labels also have a 12pt minimum. The vertical plotting domain reserves marker-radius
padding so valid 0%/100% positions stay clear of axis text; coordinates and
diameters remain authored. Placements that cannot keep markers and labels clear
are refused. Fishbone frameworks refuse actual SVG content
loss; the general raw diagram family retains its own contract.

## Three chart contracts

These are available as chart types inside `chart_insight`, chart regions,
raw chart content or diagram segments. Use `list_templates(fields:"full")`
for capability details and examples.

| Type | Data |
|---|---|
| `mekko_chart` | `segments` 2–8 `{name, width, parts}`; positive width weights, each with 2–6 matching named `{name, value}` parts, nonnegative values and positive total. Width encodes segment scale; heights encode each segment's 100% composition. |
| `combo_chart` | Shared `categories` 2–12 (the only required key) and `series` `[{name, values, type?: "bar"\|"line"}]` (1–3 bars, 1–2 lines; the older `bars` / `lines` lists work, not both), one finite value per category; optional `bar_unit` / `line_unit` label the axes. `secondary_axis: true` labels a separate right scale (required when the units differ); `highlight` names a bar series. |
| `butterfly_chart` | `categories` 2–12 with `left` and `right` named series, finite nonnegative values; mirrored bars use one common scale and centred category labels. |

Labels remain at 12pt or the frame is refused. Do not compress a full-size
chart into a tiny segment to defeat that guard. Authored one-series legends
or vertical gridlines on bar/line-family charts produce `REDUNDANT_LEGEND`
/ `CHART_VERTICAL_GRIDLINES` advice; intentional style is retained.

A `spectrum` is a supporting band. Pair it with the argument it qualifies in
a composition; recommendation recipes include that companion explicitly.
The standalone semantic kind remains available and still reports sparse use.

## Flow alternatives

Sankey is not supported. For origin/destination shares, use `stacked_bar`
with named series and categories. For net movement from opening to closing,
use a waterfall (`bridge`) with explicitly signed drivers and reconciled
totals. If both questions matter, use two slides; neither alternative claims
to preserve a many-to-many flow topology.

## Native layout and chrome choices

Use `two-column-60-40`, `two-column-40-60`, `two-column-70-30` or
`two-column-30-70`; `sidebar-right` / `sidebar-left` select 70/30 and 30/70.
`stacked`, `stacked-60-40`, `stacked-40-60` split top/bottom while preserving
title/footer chrome. `image-left` / `image-right` derive from native
columns when no dedicated layout exists. Unsupported three/four/five-column
aliases return an actionable alternative; use `regions` or a named pattern.
Content `heading` reserves a styled heading above any native content type.
Agenda aliases `contents`, `outline` and `toc` resolve to an available agenda
host by its tags; a missing host is not advertised.

A semantic deck can set `meta.chrome.sticker: Preliminary` (≤20 characters)
or override it with slide `sticker`. A `section` with `show_chapters: true`
uses a chapter agenda with the current section highlighted. Keep these labels
short enough to clear the title and tracker on both templates.
