# Schema Changelog

- **Unreleased: six KPI cards stand as two rows of three (behaviour).** `kpi-6up` with `style: "cards"` (what `kpi_snapshot` compiles six KPIs to) bends onto two rows when that sets its values at least 1.3 times as large as one row does; one row keeps short areas, icon cells and the `open` / `tiles` styles. Six values hold the full 12 characters there.
- **Unreleased: `SEMANTIC_LAYOUT_BREADTH_NARROW` `details.slides[]` names the `layout` field to add as `missing_path` (was `field`)**, the key every other finding uses for a field the spec does not have.
- **Unreleased: one row of quotes sits in the middle of the page (go-slide-creator-kfmgb; behaviour).** A `quote-cluster` of up to three quotes takes the larger exhibit type but only the row height that type needs (grown for air, its top-anchored cells reached the foot of the area), takes the content layout where the `blank-title` page sets its title elsewhere, and does not move a `content` slide to a taller body or choose the deck's drawn page on its own.
- **Unreleased: exhibits start past edge artwork (go-slide-creator-shunc; behaviour).** A content zone that reached a thin stripe or panel on a side of the slide (a template whose title stands on the other side) now takes the left and right edges of the takeaway / source bands. No shipped template changes.
- **Unreleased: labeled-rows widens its label column before `BODY_TOO_LONG` (go-slide-creator-j9px6; behaviour).** When the rows are taller than the content area at the smallest type and `label_width_pct` is not set, the label column widens (up to 32%) so keywords and sublabels stop wrapping; the finding is raised only when no width fits.
- **Unreleased: tighter insight spacing before a continuation page (go-slide-creator-zv0bl; behaviour).** A `chart-insights-split` headline / so-what column still short of its content area at the compact sizes now closes the space after the insights title and between bullets (to 2pt) instead of splitting onto a `(cont.)` page.
- **Unreleased: native title on an image-hero photo (go-slide-creator-wco0r; behaviour).** A title authored beside an `image-hero` pattern is set in white on an 85% black scrim (the headline band, or a panel of the same black under the title) instead of the template's page ink.
- **Unreleased: compositions leave a title rail (go-slide-creator-27fuv; behaviour).** A `pattern` / `compose` / `shape_grid` slide on `layout_id: "content"` or `"blank-title"` that resolves to a side-rail title now takes the template's title-across-top host whenever one keeps at least half the rail page's content area (was 70%, then 85% of the zone), so sibling slides share the normal horizontal title. A hand-drawn `shape_grid` (no `pattern` / `compose`) cannot refit its cells and moves only when the host keeps 85% of the zone. Concrete `slideLayoutN` ids are unchanged; the reported `kpis[].value` budgets are measured on the page the row lands on (narrowest shipped template: five KPIs 8 digits; `kpi-5up` 9, `kpi-6up` 7).
- **Unreleased: `contrast_predicted` covers text over panels (behaviour).** Validation now forecasts the text-colour repairs generation makes where one shape's text lies on another shape of the grid.
- **Unreleased: status rows are not "Recommended"; one takeaway weight and anchor; next-steps owners and heatmap alignment (go-slide-creator-4666k, -kt9b4, -lhfc0).** Behaviour only. An `option_matrix` whose `highlight_label` flags rows (`Breached`) no longer gets a generated "Recommended: A and B" band, and a tinted table row's label keeps the left edge of the plain rows. Every takeaway band is bold and vertically centred, including `exec-summary`'s `bottom_line`. The `next-steps` owner column widens so a long word does not narrow its margins; `numeric-heatmap` centres values and column headers.
- **Unreleased — review fixes to drawn exhibits (go-slide-creator-mvziq, -l1okv, -73kyc).** `issue-tree` / `decision-tree` boxes take the standard 0.5 cm side inset and follow their text in height (a tree of two or three leaves is set at 28pt); their root, the `org-chart` root and the `fishbone` effect head are painted in `color_roles.primary_fill` instead of accent1. The first `process-flow` arrow is inset like the chevrons after it. `maturity-ladder` is one ramp of the primary fill with a solid target outline. `status-board` rating dots, and any table cell that opens with `●` and sets `text_color`, are drawn at 1.5 times the text size; the board's key dots carry their rating colours. `horizontal-bar-with-callouts` value labels on grey bars use dk1. No schema or finding-code changes.
- **Unreleased: lone chart takeaways, single-series colour, numbered initials, text over panels (go-slide-creator-dqtmb; behaviour).** A `chart_insight` with a chart and one sentence (`insight`, else `takeaway`) and no `insights[]` now compiles to a native chart slide with `takeaway` and `takeaway_placement: "beside"` (the full-height panel), not `chart-insights-split` `so_what`. A single-series chart without a highlight is drawn in `color_roles.primary_fill`. Initials of a name ending in a number keep it (`C1`, `C2`). Text in an unfilled grid box over a filled panel is contrast-checked against that panel.
- **Unreleased: one ink on picture and gradient grounds; short-page chevrons (go-slide-creator-cvt6e; behaviour).** Unfilled text on a picture or gradient page takes one ink per slide instead of black or white box by box (`docs/FIT_FINDINGS.md`, `contrast_autofixed`). A `numbered-step-strip` chevron row with step bodies keeps room for its two lines on a short page.
- **Unreleased: full-height side takeaway (go-slide-creator-d4qrt; behaviour).** A takeaway beside an exhibit is one panel spanning the exhibit's painted top and bottom edges, text vertically centred, 18pt bold up to 6 lines and 16pt beyond (was a content-sized 14pt box at the top). The larger type needs more room, so a very long `beside` takeaway falls back to the band (`takeaway_beside_no_fit`) sooner.
- **Unreleased: one highlight colour, quiet dark panels (go-slide-creator-2dy9q; behaviour).** Chart highlights (bar, pie, funnel, series, matrix quadrant) and waterfall chart deltas use `color_roles.primary_fill` instead of the first series colour / `accent1`; on warm-coral a highlighted column is now the brown `accent2`, matching the waterfall-bridge pattern and tables, not the orange `accent1` that white text does not clear 4.5:1 on. Authored chart colours are unchanged. On a dark page whose `bg2` is a saturated colour, panels are translucent `lt1` steps of the ground.
- **Unreleased: one takeaway treatment, visible panel borders (go-slide-creator-kcqsd).** Behaviour only; no field changed. The slide takeaway (under the exhibit or `beside` it) and every pattern takeaway / callout are 14pt bold text on a flat 5% tint with the same padding (`bar` and `subtle` both name it); the side panel is level with the exhibit's top. A row's `rule: "sides"` draws solid 1.5pt borders in `tx2` (was a 0.75pt `dk1` 30% hairline). `agenda` sets 18pt items whenever its rows fit. A takeaway reserves 31pt (one line) or 48pt (two).
- **Unreleased: image case and section structure on designer layouts (behaviour, additive, go-slide-creator-qcxei).** `image_value` takes `caption`, a line under the picture. An `image_case` on a picture-and-text layout draws its text column (kicker, heading, body, bullets, large metrics) in the text frame instead of folding everything into the body. A section question is placed below or beside its title, above it only when nothing else holds it. Takeaway and source stay above a tiled artwork band. `image-text-split` no longer cuts its picture wider than 3:1 to make room for metrics: they close the text column.
- **Unreleased: no thin left/top edge strips on cards (go-slide-creator-cpqzp).** Behaviour only; no field was added or removed. `cell_overrides` `accent_bar` now draws a whole accent outline; `card-grid` `accent-stripe` is an outlined card; takeaway bands, callouts and the beside panel draw no accent bar; default card, tile and sidebar rules along a top or left edge are gone (accent headings and figures carry the colour); `metric-list` and `table-highlight` highlighted rows are told apart by their tint; `pull-quote` `accent_side` places a large accent quote mark instead of a rule.
- **Unreleased: template loader robustness (go-slide-creator-y8zu0).** New finding code `TPL.TEMPLATE_CHECK_WARNING` (warning): `validate-template` reports each template-check WARN under it instead of `TPL.TEMPLATE_ERROR`, which now means a failure only. Templates whose XML parts are UTF-16 (LE/BE with BOM) load and render; an OLE compound file (encrypted / password-protected, or binary `.ppt`) is refused with a message saying so instead of "not a ZIP archive".
- **Unreleased: default beside takeaway and five-card grids (go-slide-creator-lyura).** Behaviour only. A takeaway the compiler set beside an exhibit returns to the band when the narrowed column would raise `TEXT_WRAPS_NARROW` (a 2x2 matrix on a side-rail template). `card-grid` keeps five cards with three-line headings in one row only when the row fills half the area (shallower rows: two lines), else 3 + 2.
- **Unreleased: venn overlap; larger venn and fishbone type (go-slide-creator-rjdn1, -6kv5c).** DeckSpec `venn` / `venn-framework` / `venn` diagram data take an optional `overlap` `{label, items?}`: the area all sets share. A venn overlap with no label or items is drawn in a neutral tint instead of the solid accent. Venn labels and items scale with circle size (up to 22pt / 16pt) and each set's block is centred in its exclusive area. `fishbone` causes are set up to 16pt (heads one step larger) when every cause fits, category tabs are wider and bones lean 35 degrees. No finding code changes.
- **Unreleased: stage type growth (go-slide-creator-i9qb1).** Behaviour only. `ipo-flow` and `three-horizons` type grows up to the 28pt display step (compact decks keep 14/12pt); `ipo-flow` boxes are at least 58% of the content height (was 62%) and grow with their text; the `three-horizons` staircase takes at least 84% of it, with timeframes along the base of the steps.
- **Unreleased: exhibit geometry (go-slide-creator-2ul0b, -8pwsh, -j9uzo).** Behaviour only, no schema change. `swot` and `pestel` grids fill their region and set 16/14pt when every cell holds it (else 14/12pt). A two-category `fishbone` gives each category its own column, one above and one below the spine, and category heads are a step larger than causes where they fit. `ipo-flow` (`ipo_flow`) boxes are sized to their text (at least 62% of the frame, clear of the EXHIBIT_FLOATING and SLIDE_UNDERUSED floors), centred, with headings aligned.
- **Unreleased: quote layouts, photo heroes, semantic accents (go-slide-creator-f3kp9, -tlb1y, -ujjgn; behaviour).** A `quote` bound to a template quote layout is set in typographic quotes at a display size (36 or 32pt where it fits) with the attribution as a smaller, secondary line. `image-hero` draws only the headline (`values.title` goes to the speaker notes) and no longer takes the deck-level source default. A default exhibit or figure colour that steps off a dark page skips the template's `semantic_accents` negative and positive accents.
- **Unreleased: designer layouts are used more, and the title stays put (go-slide-creator-4z16h, -53a7v, -h68ts).** A prose column's running paragraphs are now measured against a layout's text box, so `prose_2col` (and any column text) lands on a two-content page when it fills and fits it. `image_case` with an `eyebrow` binds to a picture-and-content page (the eyebrow leads the heading line: `Case study · Heading`). `SEMANTIC_LAYOUT_BREADTH_NARROW` is raised on shipped designer templates too (eight or more unused content layouts). Drawn slides only rotate onto pages that set the title in one frame; where the template's canvas has its title in a narrow side rail (studio-rail) they sit on its wide-title page. No new field or code.
- **Unreleased: vocabulary pack: table header groups, matrix lists, Gantt phases (go-slide-creator-v2vu8).** Raw table input and the DeckSpec `table` kind take `header_groups: [{label, span}]` (alias `column_groups`; a bare string spans one column): a group row of spanning labels above the column headers, repeated with the header row on every continuation page. A table of up to 8 columns is no longer flagged `density_exceeded` for width when its columns hold their content (measured); a group row counts as a row. `matrix_2x2` / `matrix-2x2` quadrants take `items` (<=4 bullets of <=40 chars) and `highlight`; axis labels keep their limits. `timeline` / `timeline-horizontal` stops take `phase` (<=40): a run of one phase sits under a phase row with a summary bar; a Gantt holds up to 14 rows (dots style stays 10).
- **Unreleased: `SEMANTIC_CLAIM_MISMATCH` (go-slide-creator-atrj6).** New info finding (never blocks, not promoted by strict): a figure with a unit cited in a title, takeaway or insight differs beyond rounding from a KPI tile, table cell or chart change on the same slide, or from a labelled figure elsewhere in the deck; `details {claim, unit, period, scope, evidence_path, evidence, evidence_value}`. Years, counts and page numbers are never read.
- **Unreleased: a lead line under the title on content kinds (go-slide-creator-f99vp).** Every DeckSpec content kind (one with `takeaway`; not `title`, `section`, `closing`, `layout_page`, which read their own `subtitle`) and the raw slide take an optional `subtitle` (≤140 characters), the one-line framing or unit sentence under an action title. On a layout with a subtitle box it fills that box; otherwise it is drawn at the subtitle step (14pt) under the title text (heading the content column when the title sits in a side rail), and the grid zone or the native body placeholders start below it, so the body gives up that height and nothing overlaps. Where the layout leaves no room for a line the text goes to the speaker notes and the render warns. Raw slide field `subtitle` (new); no finding. Pinned by `TestLeadLineKindsTakeSubtitle`, `TestReserveLead`.
- **Unreleased: inline accent phrase `==phrase==` (go-slide-creator-f2bzu).** In a title, bullet, body text, card or pattern text, `==phrase==` sets the phrase in the template's `accent1` (the `**bold**` rules: an opener followed by white space or `=` stays literal, `\==` is a literal `==`; it nests with `**bold**`). The markup converts to an internal `<accent>…</accent>` span, now in `capabilities.supports_inline_markup`; a table cell takes the words without the colour, and a title used as a running tracker or footer crumb is plain words. The accent run goes through the same contrast check as any coloured run, so a phrase whose accent fails against its ground is darkened in its hue or swapped for a template ink. Pinned by `TestConvertAccentMarkup`, `TestCreateFormattedRunsAccentFill`.
- **Unreleased: bubble / scatter labels that cannot be placed are numbered with a key (go-slide-creator-en5go).** A point label that finds no spot beside its point (leader lines included) is no longer dropped: the point gets a number (on the bubble, else beside it) and a key listing `n  label` takes a free corner of the plot, for up to 12 labels. `chart.scatter_label_skipped` (info) then reports how many were numbered; only labels the key cannot carry are still reported as skipped, and above 15 labelled points no labels are drawn as before.

- **Unreleased: chart annotation and series vocabulary, second part (go-slide-creator-a9jid).** `reference_band` and `marker` are drawn on horizontal bar charts (value band = vertical stripe, `axis: "x"` = row band, the marker ring encloses the bar end and its value label) instead of being reported as dropped. New annotation kind `bracket` {from, to (category names or indices), label} over two vertical bars, for a multiplier or delta ("2.4x"); the value axis gains 20% headroom when a bracket is present and the kind is rejected naming the field when an edge matches no category. A `line_chart` series takes `style: "solid" | "dashed" | "dotted"` and `null` values, which leave a gap in the line (DeckSpec validation no longer reports `CHART_VALUE_NOT_NUMERIC` for a null in a line series; area charts still refuse it). `bar_chart` and `grouped_bar_chart` series take `point_colors` (hex or scheme name per value) and `label_points` (categories or indices labelled although value labels are off). `stacked_area_chart` takes `data.normalize: "percent"` like `stacked_bar_chart`. A `marker` annotation takes `number` for a numbered badge. Bar-family charts take `data.data_rows` [{label, values}] printed under the category axis (vertical bars; horizontal charts report it as not drawn). A `waterfall_chart` point takes `segments` [{name, value}] (parts that must sum to the bar) and the chart takes `annotations` (`reference_line`, `bracket`, `marker`). An annotation's `axis` value is no longer read as exemplar copy by `WEAK_CONTENT`.
- **Unreleased: chart series keep one colour per entity; reference bands, point markers and 100% stacks (go-slide-creator-th1xq, -a9jid).** A series name that appears in two or more multi-series charts of a deck (bar, grouped / stacked bar, line, area, stacked area; placeholder charts, shape-grid cells and patterns alike, matched case-insensitively) is pinned to one palette slot for the whole deck, so `[Actual, Plan, Forecast]`, `[Forecast, Actual, Plan]`, `[Plan, Actual]` and a later chart that adds a fourth series draw each series in the same colour; a name used by one chart takes the lowest slot its chart leaves free, a deck whose charts share no series name is unchanged, and a chart with `style.colors`, `data.colors` or a series `color` keeps its own. New chart annotation kinds beside `reference_line`, `trendline` and `callout`: `reference_band` {axis `y` (default; `from` / `to` in value-axis units) or `x` (`from` / `to` as category names or 0-based indices, inclusive), label?, color?} shades a range behind the data, and `marker` {x (category name or index), y, label?, color?} rings one data point; both draw on vertical bar and line charts, an `x` band naming a category the chart lacks is rejected naming the field, and a logarithmic bar chart refuses them like any unsupported kind. `stacked_bar` takes `data.normalize: "percent"`: each category's segments become their share of that category's total on a 0-100% axis with % labels (values must be >= 0).

- **Unreleased: `onboard-template --derive-brand` (go-slide-creator-2lzcn).** For a deck whose brand lives on its slides under a stock theme, `onboard-template --derive-brand --output <file> <deck.pptx>` writes a copy with the slides' typefaces, palette and page colours harvested into its theme, colour map and Title Slide / Section Header layouts, and prints each inference (`--json`: `{output, brand}`). The ordinary `onboard-template` run reports `brand_on_slides` (additive, omitted otherwise) when that applies. A layout declared `type="title"` with one picture slot now classifies as Title Slide.
- **Unreleased: `canonical_coverage` lists dark cover pages (go-slide-creator-qcknr).** `examine_template` / `examine-template` `canonical_coverage.<family>` gains `dark_layouts` (additive, omitted when empty) for `title-slide`, `section-divider` and `qa-closing`: the layout names drawn on one solid dark page, i.e. the pages `variant: dark` on a title, section or closing slide moves to.
- **Unreleased: per-item `image` on `process`, `pillars` and `kpi_snapshot` (go-slide-creator-gusih).** A step, pillar or KPI object takes an optional `image` (a path or url string, or `{path|url, alt, fit?, focal_point?}`, as on `photo_grid`). A template layout whose `layout_hints` slots name `step_N.image`, `pillar_N.image` or `kpi_N.image` takes the pictures into its picture placeholders; a layout the compiler derives (an icon-row of one picture per step, a grid of one picture per heading-over-text group, a big-number layout with one picture per figure) binds them without hints. Where no layout binds, 2–6 items draw as a row of pictures over captions (a plain shape grid; an item with no picture among pictured ones is a pale block). A process that branches or runs in lanes, a pillars slide with a house frame, and more than six items keep their pattern and do not draw the pictures. Slides with no picture are unchanged.
- **Unreleased: `panel_bars` kind (go-slide-creator-566v3).** DeckSpec adds `panel_bars`: `categories` (2–6 row names shared by every panel) and `panels` (2–5 `{title, values, unit?, suffix?, delta?}`; one value ≥0 per category). Each panel is scaled to its own maximum, so panels may carry different units; `delta` (≤10 chars, `+8pp`, `2.3x`, `-6wks`) is a pill under its panel. Drawn as one native shape grid so rows align across panels; a payload the grid cannot hold degrades to one bullet per panel (`SEMANTIC_PATTERN_DEGRADED`, `from: panel-bars`). `small_multiples` stays lines-only.

- **Unreleased: editorial cuts are described, not offered as verified patches (go-slide-creator-0njvv).** The smallest removal that clears an over-full slide (an optional line, the takeaway, the last list entry) deletes authored text, so the finding message now ends `— editorial cut, not a repair (…): removing <path> (<n> characters: "<text>") would clear this` and carries no `next_tool_call` patch and no `patch_verified`. Executable patches still keep every fact.
- **Unreleased: `semantic kinds layout_page --template` lists slot ids (go-slide-creator-ibrzj).** The CLI now prints (and `--format json` returns as `layout_pages`) every layout of the template with its slot ids and what each takes, as list_slide_kinds already did.
- **Unreleased: `allow_placeholder_text` (go-slide-creator-en10b).** Raw top-level `allow_placeholder_text` and DeckSpec `meta.allow_placeholder_text` (bool, default false) downgrade `WEAK_CONTENT` from refuse to review for a template sample deck or a round trip; not for shipped decks.
- **Unreleased: the drawn exhibits have a DeckSpec route (go-slide-creator-kqxee).** New kinds `maturity_stages` (`journey-maturity-model`, existing but raw-only; stages gain an optional `metric` ≤8 chars that replaces the numeral), `share_bars` (`horizontal-bar-with-callouts`, existing but raw-only) and, over two new patterns, `iceberg` (`visible` 1–4 above a waterline, `hidden` 2–7 below it, optional `hidden_share`) and `layer_flow` / `layer-flow` (`layers` 2–5 label tabs with rows and a down arrow between blocks, optional `lead` column). `recommend_visual` ranks them for "maturity stages", "hidden vs visible", "support functions then core", "layered architecture" and "bars sized by share". The catalogue ceiling in `TestOnboardingPayloadBudgets` rises 400 bytes for the four kinds.
- **Unreleased: per-slide host layouts; native tables in designer content frames (go-slide-creator-esqnl).** `validate_deck_spec` and `render_deck_spec` (and `semantic render`) return `layouts[]`: `N kind: <layout>` for a slide a layout's own boxes hold, `N kind: drawn on <page> (<why>; try layout: A | B)` for a pattern-drawn one; the reason is the layout binder's refusal (previously silent on templates without hints) and the layouts are ones `layout` takes under the binder's fit gates. The body-frame reach for a native `table` drops from 95% to 85% of the drawn zone, so a table sits in a designer template's own content layout (frames 87-92% of the zone) instead of on the canvas; other kinds keep their drawn form.
- **Unreleased: chart palettes follow the theme accents; native honours short chart names; pies keep authored order (go-slide-creator-6eakk, -tpv23).** A template without `data_palette` charts its accents in theme order, shaded to 3:1 against the plot background and separated by shades where two are too close, instead of accent1 plus a grey ramp. `chart_output: native` now writes `bar`, `grouped_bar`, `line` and `pie` (the short names the DeckSpec chart slots use) as native charts, and a chart type it cannot draw raises `chart_native_fallback` (info). Pie and donut slices keep the authored order unless `data.sort` is `desc` or `asc` (the default was `desc`). Heatmap and pyramid cell values take a literal AA ink when neither `dk1` nor `lt1` reaches 4.5:1 on a mid tint; the Porter high-intensity tint is Lighter 46%.
- **Unreleased: static layout text boxes and `variant: dark` (go-slide-creator-5va5s, -tt9qx, -efyk9).** A designer layout's own text boxes (a `p:sp` with words that is no placeholder: a headline, a tagline, a label drawn on the layout) are listed as `layout_page` slots, in reading order after the placeholders, named by the shape's name in lower case with underscores (`Text Box 12` is `text_box_12`; a shared name takes the shape id as a suffix). `list_slide_kinds` `layout_pages[].slots` shows each as `text <=budget <size>pt, layout text box (<role>) now reading "<sample>"`, role `title` (28pt and larger), `label` (a short line at 20pt or less) or `body`. Filling one REPLACES the layout's sample words: the output layout carries the box as a placeholder (same frame, body properties and type, which draw nothing on a slide that does not carry it) and the slide fills it; a slide that leaves it unfilled keeps the layout's words. A `title`, `section` or `closing` slide that names a layout with no placeholders writes its title into the layout's title-like box and its subtitle or byline into the next box, never over the artwork; a layout with no title-like box keeps the refusal. New field `variant` (`dark`) on `title`, `section` and `closing`: the template's dark layout of that role (the page's own colour measured, luminance at most 0.2), the exact colour twin of the layout the slide would sit on when there is one, else the first dark layout of the role on the same master; a template with none keeps the slide where it is with a `SEMANTIC_LAYOUT_ROUTE` warning; a slide that names its `layout` keeps it. A placeholder-less colour twin ("Purple - Photo Intro Dark") now takes the role of its twins ("Blue - Photo Intro Light") by name once the colour family and tone are left out. Shipped-template output bytes are unchanged.

- **Unreleased — diagnostics: infos cost nothing, remedies are never cut (go-slide-creator-y5u85).** `layout_synthesized`, `placeholder_remapped`, `contrast_autofixed`, `contrast_predicted`, `grid_violation` and the deck-level `CONTENT_OVER_CHROME` layout-artwork note cost no score points; a measured crossing keeps its 25. Dividers, agenda, title and closing slides no longer count toward pattern runs, repetition or density variation. A gate reason that traces to points ends `(lost on: slide N (index i) CODE -points: <fix>; ...)` (three costliest, each with its remedy). The text block of a tool result keeps an error or warning message whole and cuts an info at a sentence boundary; `validate_deck_spec` and `render_deck_spec` gain `diagnostics_summary: {actionable, informational}`; the text synopsis gains `score`, `gate_passed`, `gate_reasons` and `costliest`. `SLIDE_UNDERUSED` (ceiling variant) states the rendered type size and never claims a ceiling it has not reached; `TEXT_SIZE_OFF_TARGET` info no longer reads as the engine shrinking the template; `SUBTITLE_WRAPS` carries `fix.params.max_chars` and the one-line wording; `TEXT_OVER_IMAGE_UNVERIFIED` for layouts with a non-solid background is one finding per deck with the fix "set a plain layout".
- **Unreleased — sparse pillars hug their content; the score floor names its deductions; the breadth finding offers plain layouts (go-slide-creator-1mvzr).** `pillars` (stylish-panels `overrides.fill`) no longer stretches its tiles to 80% of the content area: a tile is its written need plus 12pt, and on a narrow content area short bullets rise to the 14pt body step under an 18pt heading before the ladder shrinks them; dense pillars are unchanged. The quality-gate reason `score N < min_score M` now ends `(lost on: slide 4 (index 3) CODE -N; ...)` (the three costliest findings, plus the breadth penalty when it applies) and every `score_deck` per-slide finding carries `points` (what it cost its slide; omitted at zero). `SEMANTIC_LAYOUT_BREADTH_NARROW` no longer counts or offers layouts on a picture, gradient or busy page, and words a proposal as `(slide 2, now on another layout) could use "X"` so it is not read as where the slide sits. No new finding code.
- **Unreleased — one accent, one colour across patterns (go-slide-creator-10knj).** A solid accent fill under pattern text is deepened for light ink (`a:shade`) whenever `lt1` misses 4.5:1 on it, whatever the label size; the driver-tree root, the cycle-nodes highlight and the concentric-rings core now do it like journey-maturity-model, decision-tree and strategy-house did, instead of drawing the raw accent. Only templates whose accent1 is mid-tone (lt1 between 1.8:1 and 4.5:1) change, and then only their solid accent fills.
- **Unreleased — semantic Success / Error roles never share a colour (go-slide-creator-38go8).** With no `semantic_accents` naming them, svggen takes the theme accent nearest green / red only within 60 degrees of that hue and only if it is not a grey; when either role has none, or both land on the same accent, the unnamed roles use one non-hue convention (Success = solid `accent1`, Error = the text ink dk1), so gauge bands, Gantt progress and today lines and status matrices never draw both in one colour. Roles a template names are honoured as before.
- **Unreleased — `chart.palette_indistinguishable` (go-slide-creator-q8ny1).** A chart that draws every slot of a declared `data_palette` whose neighbouring colours differ by less than 25 CIE76 delta E takes the tonal ladder of `accent1` and reports this info finding; `template-check` adds the WARN `Metadata: data_palette neighbours distinguishable`.

- **Unreleased — placeholder pictures reach the raw preflight (go-slide-creator-k8u2t).** `validate -fit-report` and MCP `validate_input` raise `PLACEHOLDER_IMAGE` at the authored field (content `image_value`, `shape_grid` image cell, pattern `values`); CLI `generate` (summary and `--json-output-report`) carries `deterministic_ready: false` and `deterministic_blocking_reasons` when a refuse-class finding remains, with `success` still true because the deck is written; `placeholder:<name>` as a slide background is refused as `BACKGROUND_IMAGE_PATH` with its own message. get_input_schema describes `transition`, `transition_speed`, `build`, `col_gap`, `row_gap`, grid `vertical_align`, cell `inset_top` / `inset_bottom`, shape `text` insets and `accent_strategy`. render_deck_thumbnails' `next_tool_call` lists every remaining slide, not one page of them.
- **Unreleased — `meta.layout_map` (go-slide-creator-bmuwc, go-slide-creator-ssfjp).** DeckSpec `meta.layout_map` is a list of `{kind, layout, slots?}`: slides of a bindable kind land on the named template layout, `slots` mapping a slot of the kind to a box id (omitted: derived from the layout's boxes). An unknown kind, layout, slot or box, a box that cannot hold the slot (`SEMANTIC_FIELD_TYPE`), a missing required slot, a duplicate entry and two slots on one box are errors with `did_you_mean`; a slide the mapped layout cannot hold keeps its pattern with a `SEMANTIC_LAYOUT_ROUTE` warning. `examine_template` returns `draft_layout_map` (one entry per unreached layout, from box geometry) and `box_shapes` (one shape per box type: text, bullets, picture, chart, table); the `layout_page` listing of `list_slide_kinds` returns the same shapes as `slot_shapes`.

- **Unreleased — stored layout map (go-slide-creator-bmuwc).** `json2pptx onboard-template <template> --layout-map <file.json>` verifies `{layout_map:[{kind, layout, slots?}], never:[...]}` with the checks `meta.layout_map` gets plus one probe slide per entry, and writes the clean entries to `<template>.layoutmap.json` beside the template (`{version, template_sha256, layout_map, never}`); `--layout-map-draft <file>` writes the `draft_layout_map` as a starting file. A DeckSpec with no `meta.layout_map` entry for a kind uses the stored one (an authored entry wins) and says so once in an info `SEMANTIC_LAYOUT_ROUTE` at `/meta`; layouts in `never` are never auto-selected or proposed by `SEMANTIC_LAYOUT_BREADTH_NARROW`. A sidecar whose `template_sha256` no longer matches the file is ignored with one info finding. `examine_template` adds `stored_layout_map` and `stored_never` (omitted without a sidecar); `list_slide_kinds` with a template lists the stored layouts and names the stored binding in `layout_slots`. No new tool or finding code; shipped templates carry no sidecar.

- **Unreleased — DeckSpec kind `layout_page`; `layout` on every kind.** New kind `layout_page` (`layout` name or id, `slots` by placeholder id, optional `title` / `takeaway`) fills a named template layout's boxes and compiles to a raw `layout_id` + `content` slide; `list_slide_kinds(kinds: ["layout_page"], template)` lists layouts with slot types and budgets. Every kind accepts the `layout` override; `layout_id`, `layout_name` and similar keys name `layout` and `layout_page` in `SEMANTIC_UNKNOWN_FIELD`.

- **Unreleased — layout_map / layout_page finding corrections (da-review-20261213).** A `layout_page` chart `{type, data, alt}` and table `{headers, rows, alt}` slot carry `alt` into the description; a `slots.title` that is not text is reported at `/slides/N/slots/title` and the slide's own `title` fills the box. A `meta.layout_map` slot whose name holds a dot or bracket is addressed as the member (`/meta/layout_map/0/slots/item_2.image`), suggestions use the slot numbering (`items[1].heading` is `item_2.heading`), and a mapping onto a vertical-text layout is an error; the `list_slide_kinds` `layout_pages` listing marks such layouts `vertical_text: true`. A layout name that several layouts share, or a misspelt one whose nearest name is shared, lists the candidate ids (fix `use_one_of` with just those ids); a unique nearest name is a verified `replace` patch. A `SEMANTIC_LAYOUT_ROUTE` warning for a kind mapped to several layouts gives one reason per layout and names missing boxes as slots (`item_3.image`). Typed step numbers (`1.`, `2)`, `Step 4:`) on `next_steps` actions are dropped before the rows or the auto-numbered list number them, and an auto-numbered placeholder list whose template level has no indent hangs the number.

- **Unreleased — placeholder pictures (go-slide-creator-gic39).** A picture path `placeholder:<name>` (for example `placeholder:photo`) is accepted wherever a picture is (DeckSpec `image`, `layout_page` picture slots, pattern images, `image_value.path`, `shape_grid` image cells); the engine draws a neutral theme-coloured stand-in at the exact box size, and the new refuse-class finding `PLACEHOLDER_IMAGE` keeps the deck from shipping as final. `examine_template` picture placeholders carry `aspect_ratio` and `image_px` (150 dpi); the `layout_page` slot listing gives `picture <aspect>:1, <w>x<h> px`.

- **Unreleased — covers and dividers carry their message (go-slide-creator-zbsi4).** DeckSpec `title` takes `audience`, `presenter` and `date`, joined into one byline (`audience · presenter · date`) that lands in a layout placeholder named for the presenter, author, speaker or date, else a 16pt textbox stacked under the subtitle in its width and alignment; a title layout whose own artwork (and master) covers under 1.5% of the slide and a cover with no picture gets a solid `accent1` band along the left edge (else the bottom edge) so a plain cover is no longer a bare headline. DeckSpec `section` takes `question` (one line, what this part answers), drawn under the divider's title, which gives up the strip and is bottom-anchored; behind `show_chapters` the question goes to the speaker notes. Raw slide fields `byline`, `cover_accent` and `section_line` carry them (the 5.7.0 input fingerprint is restamped from `293435c25d5ead69` to `b89bc7169469039c`). The `list_slide_kinds` catalogue lines say what a kind beats (`spectrum` over bullet columns, `risk_heatmap` over a table, `bridge` for a from-to number, `org`, `raci`), and `get_started(brief)` carries `cut_detail`: detail that does not fit goes to `notes` or an `appendix: true` section, and `recommend_visual` is run on list slides. A deck rendered with no footer config no longer panics when a sticker or byline asks for the layout's chrome ink. Output bytes change for the `title` and `section` kinds that use the new fields and for `title` slides on plain layouts (accent band).

- **Unreleased — built-in templates cut to five.** The built-in templates `abstract`, `blue-corporate`, `business-template`, `forest-green`, `modern`, `modern-template` and `modern-yellow` were removed, leaving `midnight-blue`, `warm-coral`, `studio-rail`, `atlas-multimaster` and `harbor-artwork`; a removed name gets the normal template-not-found error, with no aliases.

- **2026-12-12 — Schema 5.7.0 · Designer templates, conceptual kinds, sparse-slide fill.** Input fingerprint: `ed6ecde9dcc7924e`.
  - **Raw input:** a content item takes `vertical_align` (`top` | `center` | `bottom`), the body placeholder's anchor; a content item takes `paragraph_space` (points between paragraphs, 0–36; the layout binder sets it so a native list fills its placeholder); `set_vertical_align` also applies to a content item (`params.content` index or `params.placeholder_id`) and `VERTICAL_IMBALANCE` has a body-placeholder variant (25-50% fill, advisory weight) with that fix.
  - **New finding:** `CONTENT_OVER_CHROME` (drawn content crosses template artwork or the footer band; `fix.kind` `set_max_height_pct` on a pattern slide where a cap clears it, otherwise review; composition-fault weight 25).
  - **Findings that changed:** lower-third `SLIDE_UNDERUSED` on a pattern slide carries `fix.kind` `set_vertical_align` (centre) and a centred block is not reported; `SLIDE_UNDERUSED` also fires for a table, raw grid or regions slide under 55% of the content height at the type ceiling; `TEXT_SIZE_OFF_TARGET` names an explicit pattern size that is off the type scale; a process slide emits a `SEMANTIC_LAYOUT_ROUTE` info with `details.shape` (arrow steps, numbered rows, flow diagram, swimlane, bullets); architecture budgets are reported per tier, description and rail at the item's own path; broken text budgets are reported together under the authored field names.
  - **New findings (exhibit scale):** `EXHIBIT_FLOATING` (a drawn exhibit no taller than 45% of the content frame with at least 18% empty above and below; weight 25) and `EXHIBIT_TEXT_SMALL` (exhibit text that the room around the drawing would let read at least 1.33× larger; weight 15); both are review findings with the advisory `add_detail_or_resize` fix and measured `fix.params`. `SEMANTIC_LAYOUT_ROUTE` on a `process` slide is raised only when the steps fall back to bullets; the placeholder `VERTICAL_IMBALANCE` and the grid-heading `TYPE_HIERARCHY_FLAT` are not raised on DeckSpec kind slides, where the author has no field to act on them. `meta.chart_output: native` gives `chart_insight` an editable chart on the template's own content layout.
  - **Quality score:** airiness advisories without an executable fix and `layout_synthesized` no longer deduct; `footer_collision` costs the composition-fault weight (25, was 5).
  - **DeckSpec kinds:** new kind `maturity` (pattern `maturity-ladder`: 3–8 rows `{label, current 1–5, target?}`, optional level names); `process` takes `lanes[]` (declared swimlane actors, an empty lane is drawn) and draws 5–6 described steps as numbered rows; `comparison` `pros` / `cons` render as tick and cross rows and an unbalanced pair draws as two lists; `pillars` takes 3–12 entries with an optional body (title-only entries draw as tiles); `spectrum` `markers[].position` is optional (all or none; none spaces them evenly); `checklist` `state` is optional; `org` draws as a native chart (pattern `org-chart`: up to 16 nodes, 5 levels, 8 reports, several roots; a node that cannot fit is refused by name); `decision_tree` / `issue_tree` take 2–4 levels and several roots; `raci` takes 2–9 roles; `timeline` takes 3–10 stops (8–10 are label and date only); `big_statement` draws its statement as display type; `meta.chart_output` (`picture` | `native`) reaches the compiled deck.
  - **Patterns:** new `org-chart` and `maturity-ladder`; `card-grid` `cells[].body` is optional and a bare string is a header; `stylish-panels` takes 2–5 panels; `status-board` adds `first_header`, `comment_header`, `value_headers` and `rows[].values` (up to three value columns); `waterfall-bridge` prints its unit on the first value label only.
  - **Timeline:** `timeline-horizontal` takes `overrides.spacing` (`even` | `time`); a dots timeline whose dates all parse, run in order and are unevenly spaced is placed by elapsed time automatically, with stops alternating above and below the axis when neighbours would touch, and falls back to even columns when it cannot fit (`spacing: time` then warns `TIMELINE_DATE_UNPARSEABLE` or `BODY_TOO_LONG`).
  - **Layout binding:** `prose_2col`, support-line `executive_summary` points (within 80 words), `comparison` on a heading-over-text layout and `kpi_snapshot` on a stat layout write into the template's own placeholders; a twin secondary master's chart, table and picture layouts are usable when its title box sits where the primary's does; side-by-side compose panes and regions columns size to measured need, and native compose panes take the deck `type_scale`.
  - **Route findings and tables:** `SEMANTIC_LAYOUT_ROUTE` is raised only when a slide stays on its pattern (a clean layout bind raises nothing), and an `executive_summary` slide satisfies `NO_EXECUTIVE_SUMMARY` however it is drawn; a DeckSpec `table` renders as a native table in the body placeholder on templates whose body frame matches the drawn zone (midnight-blue, forest-green, warm-coral), and a table in a body placeholder grows to the inherited body size; `kpi_snapshot` binds to multi-body stat layouts and titleless `quote` / `big_statement` slides to quote and statement layouts.
  - **Layouts:** the `layout` override on a pattern-backed slide accepts the name or id of one of the template's title-only layouts; dense `next_steps`, `agenda` and state-less `checklist` slides render into the template's own Title + Content body placeholder when the measured fit holds; the synthesized title-only layout is cloned from the template's content layout and keeps its background, logo and accents; layouts stay on the deck's primary master; drawn exhibits are wrapped in one group named `Exhibit`.
  - **Tables and charts:** the default table has an accent header with contrast-checked text; cell `emphasis` good / bad / neutral maps to green / red / grey tints on every template; a null in a bar, stacked-bar or grouped-bar series is a gap; a series legend that fits takes one row.
  - **Type and fill:** growth ceilings follow the template's body size and content width; a heading stays one scale step above its body (28/18 or 18/14); tables grow to 20pt; title fit measures the weight that is written.
  - **Responses:** `render_deck_spec` carries `review_contract` on a deck's first ready render and `get_started` states the review-submit shape; `submit_visual_review` accepts `slide_index` as an alias of `index`; `slide_changes` gains class `same_look`; `list_templates` `canonical_layout_availability` gains `note`; title budgets in `list_slide_kinds` equal what validation enforces on the layout the slide compiles onto; `plan_deck` routes a memo's conceptual sections by shape; CLI `semantic render` adds `written`.
  - **Kind fill:** `arch-stack`, `comparison-2col` and pillars reach the 18pt body step when the frame allows; one `arch-stack` rail is drawn as a labelled bar across the top and tiers carry no edge stripe; six bare `process` stages draw as two rows of chevrons; `raci` sizes role columns to the longest header word and refuses a word no step holds with `BODY_TOO_LONG` at `values.roles[i]` (`fix.kind` `reduce_text`); a closing with bullets keeps its `subtitle` as the lead, and short `checklist`, `agenda`, `next_steps` and closing lists stay drawn instead of binding to a body placeholder. `stylish-panels` gains `overrides.fill` (boolean): bodies become tinted tiles and the block takes about 80% of the content area; the `pillars` kind sets it. `raci` tables grow their rows and type to share the body. A text kind is not bound onto a content layout whose body placeholder sits under narrow side artwork (it keeps its drawn form), so it no longer raises a `CHROME_COLLISION` the author cannot clear.
  - **Third-party templates:** `--template NAME` resolves `.pptx`, `.potx` and `.potm` in the templates directory (slide-show, macro `.pptm` and legacy binary files are refused with one message by name and by path); ISO Strict packages and masters without `txStyles` are read; blank-only and master-only templates synthesize title, section, closing, content and blank-title layouts (one `layout_synthesized` finding); vertical-text layouts are never content layouts; rotated footer placeholders are side strips.
  - **Dark, photo and busy pages:** on a dark, gradient or picture page exhibit surfaces are tints of the page and text is re-inked against them (tables, row bands and takeaways included); placeholder text is judged against the layout band under it; `contrast_unresolved` is also raised at review (composition-fault weight 25) for text still under 3:1; `TEXT_OVER_IMAGE_UNVERIFIED` for an unknown layout background is one info per layout (`also_slides`); a layout whose artwork or photograph spreads over the page raises one deck-level `CONTENT_OVER_CHROME` at `/slides` (`fix.params.layout`), ranks after plain layouts, and its content keeps to the largest art-free rectangle or sits on a page-colour scrim (the finding is then info).
  - **Canvas size:** on slides well outside the 13.33×7.5in reference (posters, 20in exports) patterns, tables, diagrams, the source line and the takeaway band are laid out in a reference frame and scaled uniformly; a slide that does not fit steps the scale down instead of being refused; readability floors are judged at the slide's own scale.
  - **CLI and gate:** `semantic render --partial` skips a slide that cannot be drawn and reports it as `CONTENT_DROPPED`; `QUALITY_GATE` `evidence.counted` names the path a finding is reported at; a natively bound table cites the deck `meta.source`; `EXHIBIT_TEXT_SMALL` alone leaves a slide at 85.
  - **Review fixes (2026-12-13):** new review finding `table_text_low_contrast` (an authored table cell `text_color` that does not read on its fill or the page; kept, not repaired); a table `style.borders` outside `all` / `horizontal` / `none` is a warning `UNKNOWN_ENUM` (`vertical` and `outer` were never drawn; the docs no longer list them); the render-time contrast pass repairs literal sRGB placeholder text like scheme colours; tables, charts (picture and native) and the source line read on a layout with a dark background under a light colour map; a native pie drops negative slices like the picture; the readability scan judges text at the slide frame scale on a small canvas.
  - **Table borders (go-slide-creator-ditmw):** `style.borders` `"vertical"` (rules between columns only) and `"outer"` (a frame round the table only) are drawn, on every grid column and span; they are in the input schema enum with `all`, `horizontal` and `none`, and no longer raise `UNKNOWN_ENUM`; other values still do.
  - **Review fixes (gentext):** `split_slide` pages carry a default `" ({page}/{total})"` title marker when `title_suffix` is unset and an omitted `repeat_headers` means `true`; continuation pages are exempt from `DUPLICATE_TITLE` and `DECK_MONOTONY`; an authored raster that does not decode (BMP, WebP, truncated, zero-sized, over 100 megapixels) raises `IMAGE_ASSET_UNAVAILABLE`; a vertical tab in text is a line break (placeholders) or a space, other control characters are removed; ISO Strict templates generate.
  - **Exhibits (review 2026-12-13):** new finding `TIMELINE_SPACING_EVEN` (review; a dots timeline with uneven dates that cannot be placed by date is drawn at equal spacing); a negative bridge total or subtotal prints its minus sign; `progress-list` and `numeric-heatmap` print numbers with thousands separators; bar and line value labels use enough decimals to state each value exactly; repeated chart category labels each get a band; an area chart fills from zero and draws the zero line.
  - **Named layouts (list_slide_kinds):** with `template` and `kinds` or `fields:["compositions"]` each kind row carries `template_layouts` (the template's own layouts a slide of that kind binds to, by display name) and the response carries `title_only_layouts`; `semantic kinds <kind> --template` prints both; a `layout` naming a layout the kind binds waives the fill test, and an emptiness refusal says the slot is too large, not too small; the `layout` override message names each layout once.
  - **Tool arguments:** `render_deck_thumbnails` takes `copy_to_output` (also writes each PNG under the server's `--output` directory, named in `slides[].output_path`); `plan_deck` rejects a `slide_budget` outside 3-30 or fractional, and an empty `brief`, by name; `validate_deck_spec` warns that a `template_path` given beside `template` was ignored; a wrong-typed `meta` field no longer hides the others; a slide title over 1000 characters is refused at parse.
  - **recommend_visual (W2):** a DeckSpec kind whose catalogue summary the intent repeats (or whose multi-word name it uses) is returned as a candidate (category `deckspec_kind`, `deckspec.kind` the kind, score 0.95) when no candidate already reaches it; the category is no longer limited to `regions`.
  - **examine_template layout families (W2):** the report carries `layout_families[]` (`name`, `master`, `layouts[]`, `kinds[]`, `title_only`) when the template has two or more slide masters or page backgrounds, naming the DeckSpec kinds a `layout` can take on each family; validate no longer warns that a `layout` naming a template layout the binder took is not one of the kind compositions.
  - **`plain_list` kind (W2):** 3–8 `items` (a string or `{lead, support?}`) set at body size on the template body placeholder, a bold lead over its support; no numbers, status markers or tags. Distinct from `agenda` (numbered contents), `checklist` (status) and `sources` (10pt appendix). Outside 3–8 items it still renders and reports `SEMANTIC_DENSITY`.
  - **Validate without a template (W2):** `validate_deck_spec`, `semantic validate` and `POST /api/v1/semantic/validate` answer `ok:false` with `TPL.TEMPLATE_NOT_FOUND` at `/meta/template` for a spec that names no template when none is given as an argument either (render refuses it too); no fit finding is measured without a template. Every text field is refused by length before measurement (title 1000 characters, notes 20000, other text 5000), reported at its field path.
  - **Named layouts across masters (W3):** a slide whose `layout` names a template layout on another master or colour family binds to it when its placeholders hold the kind (a warning names it when they cannot); every `examine_template` `layout_families[]` entry lists the `kinds` its layouts take, and `list_slide_kinds` `template_layouts` names those layouts (display names trimmed); a text page whose body sits under side artwork no longer hides a sibling page without it.
  - **Layout reach (W5, go-slide-creator-5ncpx):** every `examine_template` layout carries `kinds[]` (the DeckSpec kinds a slide takes on it) and the report lists `unreached_layouts[]` (content-bearing layouts no kind and no plain text slide reaches); layouts read by box signature now bind (`image_case` on a lead line + text + picture, `team` / `photo_grid` on pictures with a name, role and bio placeholder each, `big_statement` on a title-less picture + statement), and a layout named in `layout` takes every kind its boxes hold. Vertical-text layouts (`vertTx`, `vertTitleAndTx`, vertical `bodyPr`) are never chosen automatically, bound implicitly or used as a fallback, and naming one raises the info finding `LAYOUT_VERTICAL_TEXT` (go-slide-creator-km48k, go-slide-creator-c0d3w).
  - **New finding (layout breadth):** `SEMANTIC_LAYOUT_BREADTH_NARROW` (info, render-time, deck level): a deck of six or more body slides on at most two layouts on a template the caller brought (never a shipped one) that has three or more unused content layouts names up to three slides, the layout each would take and the field to set (`layout`). Quality gate: a slide on a template layout is keyed by that layout in `DECK_MONOTONY`, `pattern_run`, `motif_run` and `motif_dominance`, so slides on different layouts are not one repeated slide (`go-slide-creator-2rlkw`, `-nkp17`).

- **2026-12-12 — Schema 5.6.0 · Agent-parity wave: vocabulary, fill, binding.** Input fingerprint: `9ad7b1b5362eb729`.
  - **New findings:** `SEMANTIC_EXHIBIT_AVAILABLE` (info: content a kind could draw is written as text; `fix.kind` `provide_value`, `fix.params {path, value, hint}`, `details {from, kind}`), `SEMANTIC_TITLE_COUNT` (info: a title states a count the slide does not carry), `chart_native_fallback` (info: a chart asked for as a native part stayed a picture; `fix.params.reason`).
  - **New fix kinds:** `set_vertical_align` (`params.align`), `set_image_width_pct` (`params.pct`), and `swap_pattern` on `SLIDE_UNDERUSED` (compact pattern → its full form, `kpi-inline` → `kpi-Nup`). `fix.params.to` gains `native-table` on `SEMANTIC_PATTERN_DEGRADED`.
  - **Findings that changed:** `SEMANTIC_LAYOUT_ROUTE` can be a warning with `details.drop_fields` / `folded_fields` (a slide that does not fit a layout bound without hints keeps its pattern with no finding); a subtitle with no slot of its own is folded into the title with `PLACEHOLDER_REMAPPED`; `TEXT_OVER_IMAGE_UNVERIFIED` may be a `shrink_or_split` warning; `SEMANTIC_FIELD_TYPE` now reports roadmap and timeline values that were dropped silently; `SEMANTIC_REFERENCE_UNRESOLVED` fires at `totals_row` and at an unresolved `highlight_rows` entry; `SEMANTIC_DUPLICATE_CALLOUT` at a region's `chart.title` that restates its heading; `SEMANTIC_PATTERN_DEGRADED` for an option matrix is per cell (`slides[i].options[j].scores[k]`); `TEXT_SIZE_OFF_TARGET` (info) when a body cannot reach the `presentation` type scale.
  - **DeckSpec kinds:** `next_steps` takes `lead` (`actions` | `decisions`), 0–5 `decisions` (≤200 chars; a string or `{title, description}`), `decision_details`, and `actions` may be empty; a `decision` no longer needs a recommended option; `big_statement` `context` ≤140 and it no longer renders as a quote. `stakeholder` status adds `sceptical`; `raci` scores add `R/A`, `A/R` and empty, with at most one `A` per row; `process` `steps[].lane` (alias `actor`) draws a swimlane, and 3–4 steps with short descriptions draw a chevron strip; `org` depth up to 5; 6–12 `pillars` draw a card grid. `heatmap` takes `direction`, `column_directions`, `scale`, `highlight_rows`. `status_board` takes `value_header`, `status_labels`, `rows[].value`, `rows[].emphasis`. `table` takes `highlight_rows`, `**bold**` cells and cell objects with `bold`, `emphasis` (`good` | `bad` | `neutral`), `text_color`, `fill`, `conditional`; `totals_row` styles only a row labelled as a total. `chart.data` types `highlight`, `sort` (`desc` | `asc` | `none`) and `annotations`; a pie, donut or funnel accepts one series, a waterfall accepts `categories`. An option-matrix text score wraps (≤48 chars) and a matrix that cannot be read becomes a native table. A slide's `source: ""` or `null` opts out of `meta.source`. `meta.type_scale` reaches patterns and plain bullet bodies.
  - **Regions:** region kinds `option_matrix`, `risk_heatmap`, `bridge`; table regions up to 4×6 (6 columns full width, 9 lines full height); `main_left` / `main_right` / `main_top` / `main_bottom` accept two regions; chart, image and pattern regions absorb the slack text regions do not need when no `size_pct` is authored.
  - **Layout binding:** kinds `chart_insight`, `table`, `comparison`, `executive_summary` bind to layouts (`layout_hints` kinds `chart`, `table`, `image-text`, `columns`), and `chart_insight`, `table`, `image_case`, `executive_summary` bind to a template's own layouts without hints. **Behaviour change:** a two-point `executive_summary` renders on the template's two-content layout. `examine_template` adds `layouts[].content_example` and portable placeholder ids. Render results add `quality.native {slides, placeholder_slides, text_in_placeholders_pct}`.
  - **Raw input:** top-level `chart_output` (`picture` default | `native`) and CLI `--chart-output` write bar, grouped-bar, line and pie charts as editable chart parts; `TableCell` gains `bold` and `emphasis`, `table.style` gains `highlight_rows`; slide field `no_source`; `shape_grid` rows take `grow` / `grow_max` and the grid `grow_fill`. Pattern limits: `table-highlight` text score 24 → 48, `next-steps` decision 120 → 200.
  - **CLI:** new `json2pptx review <deck.pptx> --pptx-revision <hash> --slides <file|->`; `skill install` prints a `status_command`; `--out-dir` is the canonical flag for output directories. `plan_deck` reads a memo by section and keeps fractions whole.
  - **Rendering:** tables, exec-summary, next-steps, phase-roadmap, option matrix, bridge, arch-stack and raci grow their type to the frame under `comfortable` (the DeckSpec default); a `beside` takeaway is a tinted panel as tall as its exhibit; bar-chart category labels wrap to three lines before turning vertical.

- **2026-12-12 — Schema 5.5.0 · Optional, placed takeaways (go-slide-creator-7m8fu).** Input fingerprint: `63535346e4dc7440`.
  - **Removed:** `SEMANTIC_TAKEAWAY_REQUIRED`. No DeckSpec kind requires a `takeaway`; a slide without one draws no finding at any strictness. The over-full-slide remedy search offers the takeaway's removal on every kind, and the `option_matrix` capacity message reads `… shorten the option details, drop them or the slide's takeaway, or use fewer options or criteria`. The raw `takeaway_missing` finding stays, narrowed: it no longer fires on a data slide whose title `TITLE_NOT_ACTION` accepts as an action title, so it is left for topic-titled data slides with no takeaway.
  - **New DeckSpec fields:** `takeaway_placement` (`band` | `beside`; plus `annotation` on `chart_insight`) on every kind that takes a `takeaway` except `image_hero`, and `takeaway_anchor` (a category label or `{category, series?}`) on `chart_insight`. Defaults: `chart_insight` → `beside`, every other kind → `band`. **Behaviour change:** a `chart_insight` with insights and a `takeaway` now draws the takeaway as the lead line of the insights panel (`chart-insights-split` `so_what` + `overrides.so_what_lead`) instead of the bottom band; set `takeaway_placement: band` for the old slide. `beside` on other kinds is taken by `table` (≤5 columns), `bridge` (≤7), `kpi_snapshot` (≤4), `comparison` (≤3), `option_matrix` (≤4 criteria), `process` / `timeline` (≤5), `pillars` (≤4), `matrix_2x2`, `risk_heatmap`, `architecture`, `org`, with a takeaway of at most 120 characters (90 as an annotation).
  - **New findings:** `SEMANTIC_TAKEAWAY_PLACEMENT` (error: unknown placement, or `annotation` without an upright bar / line chart; `fix.params {path, allowed, did_you_mean}`), `SEMANTIC_TAKEAWAY_PLACEMENT_FALLBACK` (info: the placement did not fit and the next one was used; `details {requested, used, reason}`), `SEMANTIC_TAKEAWAY_REPETITIVE` (info, one per deck: over half of ≥4 content slides end in the band, or a takeaway shares ≥75% of its words with its title; `details {content_slides, band_slides, restating?}`), and the fit finding `takeaway_beside_no_fit` (info, at `/slides/N/takeaway_placement`). An unknown `takeaway_anchor` is `SEMANTIC_REFERENCE_UNRESOLVED`.
  - **Raw input:** slide field `takeaway_placement` (`band` | `beside`). `beside` narrows the content area to 72% of its width and draws the takeaway (same accent bar, 14pt bold) in a side panel, vertically centred on the slide's content; the chrome frame carries `takeaway_beside: true`. A panel under 130pt or text over 7 lines falls back to the band. `chart-insights-split` adds `overrides.so_what_lead`.
  - **Charts:** annotation callouts take `emphasis: true` (bold, subtitle size; kept off bars, category-axis series lines and the anchored value label; a bar chart's value axis gains 25% headroom). Every callout wider than 45% of the plot is now wrapped, so some callouts that were refused with `diagram.region_overflow` are drawn. `takeaway_missing` reads an emphasised callout as the slide's takeaway.
  - Bundled kind examples and the four playbook decks carry a takeaway only where it adds to the title.
  - **`shape_grid`**: a cell takes `bleed_right` (points) beside `bleed_left`, and shapes accept geometry `notchedRect` (a rectangle with a chevron's notch on the left, flat on the right; written as a custom geometry). `phase-roadmap` uses both: each phase shape's shoulder is the right edge of its panel and the last shape ends flat (go-slide-creator-v0u5u).

- **2026-12-11 — Schema 5.4.0 · Layout-native kinds.** Input fingerprint: `29dd28f9116dea46` (unchanged).
  - A template's `layout_hints.<layout>.kind` with `slots` now binds the layout to a DeckSpec kind (`team`, `stat`, `quote`, `kpi_snapshot`, `image_case`, `big_statement`, `photo_grid`): a slide of that kind renders into the layout's placeholders when a bound layout fits, and keeps its pattern otherwise. Info finding `SEMANTIC_LAYOUT_ROUTE` (`details.route` `layout` | `pattern`, `layout_id` / `reason`) says which; templates that bind no kind never emit it. See `docs/TEMPLATE_SPEC.md` ("Binding a kind to a layout").
  - DeckSpec `title` and `closing` take an optional `image` (path / url or `{path|url, alt}`) that fills the layout's picture slot, and both kinds bind to layouts (`layout_hints` `kind` `title` / `closing`, slots `title`, `subtitle`, `eyebrow` / `bullets`, `image`; aliases `cover`, `conclusion`). A closing slide no longer carries a `PLACEHOLDER_UNFILLED` note for a picture slot it did not ask for (go-slide-creator-8lrlz).
  - DeckSpec adds kinds `big_statement` (`statement`, `context?`, `image?`) and `photo_grid` (`items[{image, heading, body?}]`, 2-4). Without a bound layout they render as a pull-quote / shape grid.

- **2026-12-11 — Schema 5.3.0 · Stencils in DeckSpec and MCP.** Input fingerprint: `29dd28f9116dea46`.
  - DeckSpec adds kind `stencil` (`stencil` id, `values` by slot path, optional `title` / `takeaway`), compiled onto a raw slide's `stencil` block. MCP adds `show_stencil` (`show_stencil(template, id?)`): without `id` it lists the template's pack, with `id` it returns slots, item counts, example values and copy-ready DeckSpec / raw slides. `plan_deck` with a `template` adds `stencils[]` hints for stencils whose `kind` matches the brief or planned patterns.
  - Fit report: slot text is measured against its stencil frame (`fit_overflow`, `TEXT_BELOW_READABLE_MIN` at `/slides/N/stencil/values/<slot path>`), slot colours against their fill (`STENCIL_LOW_CONTRAST`), and values the pack cannot take are `INVALID_SLIDE` at their value path. See `docs/FIT_FINDINGS.md` and `docs/STENCILS.md`.

- **2026-12-11 — Schema 5.2.0 · Stencils.** Input fingerprint: `2dfaba4539f4a47b`.
  - Raw slides accept `stencil: {id, values}` to clone a native-shape slide from the template's companion pack (`<template>.stencils.pptx`) and fill its named text slots; the CLI adds `validate-stencils`. See `docs/STENCILS.md`.
- **2026-12-11 — Schema 5.2.0 · Image pack listing.** Same version as the stencils entry above; the fingerprint there covers both (the tool-name set gained `list_assets`).
  - New MCP tool `list_assets` and CLI `json2pptx list-assets [<pack>] [--tag t]...`. Without a pack: `{packs[], hint?}` (`hint` only when none are installed). With a pack: `{pack, count, images[{ref, name, tags?, aspect?, description?, focal_point?}]}`, filtered to images carrying every tag (case-insensitive). `ref` is `pack:name`, usable wherever an image path goes; manifest file paths stay server-side. An unknown or invalid pack returns `INVALID_PARAMETER` at `pack` naming the installed packs. The tool is in the full profile only.
  - `patterns show --json` now carries `data_visual` like MCP `show_pattern` (additive, only on data-visual patterns).
  - `score_candidates`, `render_slide_image_from_json` and `table_density_guide` accept `template_path` (+ `base_dir` where new) beside `template`, like `plan_deck`; both together are refused. `render_slide_image_from_json.template` is no longer required on its own (one of the two is).

- **2026-10-25 — Schema 5.1.0 · Content-aware composition and creative controls.** Input fingerprint: `51c83e54be34d817`.
  - Raw images, grid images and photo-taking patterns accept optional `focal_point: {x, y}` in source-image fractions [0,1]. Cover cropping moves toward the subject; omitted retains centered cropping. Semantic `image_case`, image regions and people photos retain it. Image callouts share the same transform.
  - Semantic chart objects add closed `value_format: {style?, decimals?, prefix?, suffix?, thousands_sep?, input_scale?}`. `style` is plain/compact/percent/currency; percent `input_scale` is auto/fraction/percentage_points. The shared chart and chart-region compiler forwards it to the renderer's value-axis and data-label format.
  - `quote` renders two named voices as two editable columns via `quote-cluster` (now 2–8). Missing attributions and over-budget text still produce a source-mapped fallback.
  - `inspect_slide_images.deck_metadata.viewing_mode` and CLI `inspect --viewing-mode` select present/read typography from generation tokens; automatic visual QA inherits the deck viewing mode. Canonical 12pt body is accepted; source chrome keeps its 9pt role. Pixel balance sampling uses bounded stratified coordinates across render resolutions.
  - Rhythm adds `density_source` (measured/estimated/unknown), `density_occupancy`, and `density_class: unknown`. Grid occupancy uses resolved geometry; text-only projections explicitly estimate load in one reference frame. Missing evidence is excluded from density-variation penalties. Accent dominance is reported without a palette-underuse penalty.
  - Layout capacity ranks mapped prose, bullet text and individual slots. Planning alternatives preserve comparison roles and avoid neighboring families; incidental rollout teams do not generate biography pages. Requested variety considers motifs. Automatic card arrangements consider fit, frame aspect and last-row balance; explicit dimensions remain authoritative. Open-card character budgets remain pre-authoring hints rather than overflow proof.
  - Explicit paragraph alignments survive automatic finishing. Explicit grid links detour through available gutters; impossible routes fail with a remedy. Logarithmic bar/grouped-bar charts retain reference lines and callouts; nonpositive coordinates and unsupported log trendlines return typed annotation diagnostics instead of disappearing.

- **2026-10-18 — Schema 5.0.0 · Shared generation and deployed MCP/wiki contracts.** Input fingerprint: `bb7ad471bb831a5c` (authoring structs/enums unchanged).
  - **Response migration:** raw `validate_input`, CLI `validate` and `generate --dry-run` now expose `schema_version`, `ok`, `summary` and `findings[]` at the top level. The former nested envelope is available as `legacy_findings` for the migration cycle. Update clients that read `findings.findings` to read `findings`.
  - Raw `generate_presentation` adds canonical `ok`, `pptx_path`, `quality_summary` and `diagnostics` aliases, retaining `success`, `output_path`, `quality` and `fit_findings`. It accepts the same top-level `template` override as validation. Template typo retries preserve the complete original call.
  - CLI generation adds `--fit-report`, `--verbose-fit`, `--placeholder-policy` and `--base-dir`, including dry-run forwarding. Generation, score, preview, repair and HTTP share normalized template analysis, boundary policies and finding assembly. Default artifact names distinguish template variants.
  - Dense semantic tables offer a scratch-validated lossless split patch, retaining headers, row order and the final totals marker. Planner drafts retain fiscal labels, signed bridges, regional quarter series, rated risks and owner/date actions. Explanation rhythm paths are JSON Pointers with rendered slide numbers.
  - `chart.flat_range` is a line-only advisory with a numeric `explicit_scale` suggestion; authored axes stay unchanged. Semantic status colours, table fills, heading font measurement, native media fallbacks and actual file MIME types agree across render paths. The private render cache uses the user cache directory or `JSON2PPTX_RENDER_CACHE_DIR`.
  - HTTP adds authenticated optional bearer access, opt-in CORS, readiness, source-addressed semantic trials, kind discovery and bounded thumbnails. Actual success responses for every registered MCP tool are checked against live output schemas, including deterministic image findings.
  - The bundled llm-wiki is indexed by the actual pinned 0.5.0 companion engine and ships with the Go MCP documentation bundle. Discovery/catalogues, worked examples and runtime snapshot upgrade guidance describe this same release.

- **2026-10-17 — Schema 4.178.0 · Consulting layouts and review.** Input fingerprint: `bb7ad471bb831a5c`.
  - Native two-column ratios, stacked layouts, image-side fallback and content headings; four additional region arrangements, per-seam gap/divider controls, sticker chrome and chapter agendas.
  - Compose supports native grid/table/text/image leaves, heading/caption slots, measured content height and smart allocation, depth 3 with 12 leaves; compact peer typography and span-aware column rules.
  - New consulting-native kinds/patterns, seven framework hosts, stakeholder placement, and Mekko/combo/butterfly charts. Live schemas and examples are the source of truth; the wiki catalog documents bounds and Sankey alternatives.
  - Advisory baseline, hierarchy, pane fill, exhibit share, gutter, number format, orphan, caption proximity, continuation and used-status-colour checks. Rhythm exposes layout geometry and checks side/share runs, excessive variety and takeaway redundancy/overuse.
  - Balanced table splits preserve merged groups and source offsets. Measured RACI/status matrix headers/body retain 12pt; ordinary raw table limits remain. Cell `text_color` validates colour syntax and constrained design rules consistently.
  - Image-plus-layer compositions retain z-order and full-cell geometry for raster/SVG sources. Grid images share photo-footer protection; image-hero supporting text stays inside its measured scrim.
  - Compact discovery projections retain existing response budgets. Shared-autofit regression fixtures assert the causal source; sparse readiness controls use substantive content.
  - Consulting patterns integrate with shared exemplar, motif, schema and selection contracts. Open and shortlisted recommendations share contextual scores; region guidance and image-hero layout discovery match compilation. Built-in hero previews use an illustrative image while authored missing assets still fail.

- **2026-10-17 — Schema 4.177.0 · Field-review follow-ups.** Input fingerprint: `865d239d81b07196` (additive table column widths).
  - Tables accept `column_widths`, one positive relative weight per column, on raw tables, the `table` kind and table regions. Rendering, preflight, strict fit and logical-row density use the same widths. `[1, 3]` gives a glossary's definition column three quarters of the width.
  - Regions add `process`: 3–6 `{label, description?}` steps, rendered as native numbered steps in a row or a two-column reading order matched to the arrangement. All six arrangements preserve the linear sequence.
  - Ring and figure-eight phases accept `status: done|planned` independently of their single `highlight`. Planned segments are unfilled with a dashed outline; omitted status preserves existing appearance.
  - KPI2/3 values accept up to 16 characters when measured one-line fit at the 18pt KPI reading floor succeeds. KPI4/5/6 retain their limits; arbitrary long values are still refused rather than clipped.
  - Funnel charts accept stage `data.highlight` labels or indices, with highlighted stages in the accent and the rest neutral. Grouped-bar values avoid collisions and use bold labels for highlights; category-name fallback applies when no series matches. Annotation callouts clear existing labels, independent of input order, and refuse impossible placements.
  - `hero-detail.values.detail_title_color` accepts a colour reference such as `dk1`; omitted keeps accent headings. RAG legends include only used colours, in red / amber / green order. Executive summaries start below measured title text. Shared-autofit findings attribute shrink to the overflowing peers and identify affected text.

- **2026-10-17 — Schema 4.176.0 · MCP planning and placement discovery (`go-slide-creator-su66d`).** Input fields and the input fingerprint are unchanged; response metadata is additive.
  - Default and core tool profiles now advertise `list_deck_archetypes` and `explain_deck_spec` within the existing payload budgets. Onboarding derives hidden-tool guidance from the active profile.
  - `show_pattern`, full `list_patterns`, CLI JSON and full skill-info expose builder-sourced minimum dimensions, narrow-layout fallbacks, segment-only placement guidance and conditional fit notes. Recommendations carry the same information in `segment_fit`, including named-pattern composition leaves. Missing minima never guarantee fit; `expand_pattern` checks the actual content and geometry.
  - Explicit narrow figure-eight requests receive placement guidance before rendering. Preserve two coupled loops with a full-width figure-eight and companion text above or below; a single-ring alternative changes the meaning. Compact-band recipes are identified as isolated illustrations, with segment placement required for their intended role.

- **2026-10-12 — Full-slide SVG and PNG images (`go-slide-creator-pczey`).** SchemaVersion unchanged (existing fields). SVG grid images without cell-level `fit` now fill their rectangular cell like PNG images. `image.fit` applies cover/contain placement to both formats, including image-anchored callouts. Native SVG embeds a visible PNG fallback. Full-slide bounds are `{x: 0, y: 0, width: 100, height: 100}`; explicit cell-level `fit` retains square framing.

- **2026-10-07 — MCP audit fixes: planner facts, slide data versus outline, region slots, comparison sources, restore (label `mcp-audit-20261007`).** SchemaVersion unchanged (no new fields, codes or fix kinds).
  - `plan_deck` outline routing (`go-slide-creator-l3e28`): a brief that lists its slides and states facts in other sentences returned slots without those facts and an empty `unplaced_facts`. The routed facts are in `slots[].facts` again, on body and appendix items, and what no item has room for is in `unplaced_facts`.
  - `plan_deck` outline detection (`go-slide-creator-hxcum`): a list after a label about one slide ("A regions slide shows a bar chart of the market: 2021 …, 2025 …, 2028 forecast …") was read as the deck's outline and drafted one slide per data point. A label names the outline when it names the deck's slides ("Slides", "Outline", "Agenda", "Sections", "Slide order"); a label about one slide does not, and any other header word ("covering", "must include") does only when the list is not mostly figures. "… on the left and … on the right" is one `regions` slide in two columns, each side drafted as the visual it carries (a series or a chart word is a chart with its data, one figure a `stat`); a year's value may say what it is ("2028 forecast EUR 10.6bn"). A chart drafted into a region carries its title as the region's `heading` only, not also as the chart's own `title`.
  - `plan_deck` `slots[].regions` (`go-slide-creator-zjyee`): every regions slot repeated the first regions slide's kinds. Each slot now describes its own slide, including a regions slide in the appendix.
  - Sources (`go-slide-creator-0d9xy`): a comparison that sets figures against each other is data. A `comparison-2col` row with a figure on both sides, or a `stylish-panels` / `card-grid` with a figure in every column, takes the deck default (`meta.source`, raw top-level `source`) once and draws `DATA_WITHOUT_SOURCE` at `slides[N].source` when there is none; an explicit slide `source` still wins and comparisons in words stay exempt. New `fix.params.data` value `"a comparison of figures"`. `comparison-2col`: a header that sits on one line within a renderer's face slack of its column width takes a second line as before; when the rows have no room for it (a source line or a takeaway took it), both headers now step from 18pt to 14pt together instead of staying at 18pt and reporting `SIBLING_SIZE_MISMATCH`. An authored `header_size` is kept.
  - `restore` (`go-slide-creator-dmiz6`): `render_deck_spec` / `validate_deck_spec` `restore: N` brings back the template the deck was bound to on revision N (a `template` argument, a `template_path` with its `base_dir`, or `meta.template`); it used to keep the later binding and report no change. `changed_slides` lists the restyled slides and the history note reads `restored revision N on its template <name>`. A `template` argument on the restoring call is a one-off on that binding; a patch to `/meta/template` in the same call wins; `fork: true` gives the new deck the restored template and leaves the source as it is.

- **2026-10-07 — Schema 4.175.0 · `kpi_dashboard` good direction, and the defects a 174-slide showcase exposed (label `showcase-20261007`).**
  - New field (`go-slide-creator-atocl`): `kpi_dashboard` `metrics[].good_direction` (`up` default, `down`) says which way a metric improves; the change's colour follows it while the arrow follows `trend`, so a falling cost reads as good.
  - Images (`go-slide-creator-6tgq9`): a relative image path in a pattern inside a `compose` segment or a `shape_grid` cell resolves against the deck directory / `base_dir`; a missing file is refused with `IMAGE_PATH` at the authored field instead of being dropped silently.
  - `phase-roadmap` (`go-slide-creator-v6f8j`): with no phase descriptions the date panels are content-sized instead of tall and empty (such a roadmap alone on a slide can now report `SLIDE_UNDERUSED`).
  - Charts (`go-slide-creator-47rss`, `-fchaq`, `-phenw`, `-u3nl6`, `-dd817`): the `radar` series key under the web wraps so every series is listed in a narrow zone. `scatter` / `bubble` point labels no longer run off the right edge or across another marker; they move to another side of the point, and one with no place is counted in `chart.scatter_label_skipped`. `pie` / `donut`: long names in a narrow zone move to a legend instead of being drawn over the slices. `gauge`: every threshold bound is ticked and numbered and narrow zones keep their full label; a dial with thresholds puts its major ticks at the bounds. `line` / `area` / `stacked_area`: long series names in a narrow zone go to a legend, and crowded x labels wrap or rotate before they touch (the shared rule also makes dense bar and waterfall axes wrap slightly sooner).
  - Diagrams (`go-slide-creator-aqc39`, `-7ee4f`, `-995rf`): `timeline` in a box too short for its label lanes tightens its spacing and then gives up lanes instead of letting a label leave the box; back-to-back durations share one bar lane; a label that cannot be drawn is left out with its leader and reported as `diagram.label_truncated`. `business_model_canvas`: the nine sections share one body size, and section heights are measured with the bullet indent. `matrix_2x2`: point labels avoid other points' markers, stay inside the plot and off the quadrant headings; one with no clear place is reported as `diagram.text_overlap` (warning).
  - Bulleted text (`go-slide-creator-vn35f`): the autofit measure wrapped bulleted paragraphs at the full text width, ignoring the hanging indent, so bullet lists near their column width were written without the shrink (or the room) every renderer needs. Bullet cells in native diagrams, panels and shape grids are sized by the indented line; `panel_layout` column bodies and `nine_box_talent` cells no longer store a shrink for lists that fit. A `stylish-panels` column of four on the narrowest template holds about 80 characters per bullet unshrunk, down from 95. `examples/business-model-canvas.json` is shortened to fit under the honest measure.

- **2026-10-07 — Schema 4.174.0 · design polish, wave 3: the remaining patterns, charts and diagrams join the tonal vocabulary (label `design-polish-20261006`).**
  - Patterns. `framework-grid` (`go-slide-creator-7k694`): `overrides.style` gains `tabs`, the new default (each label on a pentagon tab pointing into one pale band of cards; a highlighted row is a solid accent tab over an accent-tint band); `open` (the previous default) and `tiles` remain; sizes are 18 / 14pt when the rows have room. `arch-stack` (`-tfxns`): the component layout is lanes (a pentagon label tab and one accent-tint block per component, no tier band) and side rails are dark neutral bars. `matrix-2x2` (`-ckpye`): `overrides.style` gains `tonal`, the new default (accent-tint quadrant fields split by a gutter, the `highlight` quadrant solid accent, dark axis bars carrying low end / title / high end); `open` and `tiles` remain. `strategy-house` and `house_diagram` (`-pyeba`): pillars are a tinted title cap over a pale bullet shaft and the lowest foundation level is a neutral-dark base. `capability-heatmap` (`-rvxvy`): headers are neutral dark by default (new `overrides.header_fill`: `neutral` | `accent`) and the tier ladder is one solid accent tier over accent tints. `numbered-step-strip` (`-f064j`): new default `overrides.style: "badge"` (toc: 28pt accent numerals over hairline rules; stacked-box: pale row bands led by dark numeral blocks; chevron: accent-tint chevrons); `tinted` keeps the earlier default. `value-chain` (`-2vjjp`): no label word breaks; the step with a long word borrows width from shorter steps, and `TEXT_EXCEEDS_SHAPE` is reported only when even that cannot fit. `quote-cluster`, `agenda-with-images`, `driver-tree` (`-rxdkf`, `-ja6oy`): a 36pt quote mark over 14pt quotes with the attribution on its own row; heading-face numerals, one thin rule and dashed image slots; neutral connectors and bracketed annotations. `card-grid` and `quote-cluster` alone on a slide take the zoom's type step (`-cyyiy`). `cycle-ring` / `cycle-figure-eight` / `radial-hub` (`-y21pc`): no word of a label breaks; the type steps down and then the ring gives way.
  - Takeaways (`go-slide-creator-fmmec`): every takeaway is the accent rule again — a flush 3pt accent bar beside bold `dk1` text, no fill, no outline. The dark neutral band 4.173.0 made the default for `exec-summary` `bottom_line`, `metric-list` `callout`, `chart-insights-split` `so_what` and the `next-steps` decisions is now the opt-in `overrides.takeaway_emphasis: "band"` (the enum gains `band`; `next-steps` gains `overrides.takeaway_emphasis` with `bar` | `band`), and `bar` names the default. The envelope `callout` (pattern and compose) and the slide-level `takeaway` keep the accent-rule look they had in 4.173.0; `callout.emphasis` gains `bar` (the default look) and `band`, and a callout now spans every column of its host (it stopped at the first compose segment). The slide takeaway's chrome reserve is unchanged from 4.173.0 (23.5pt / 40.5pt).
  - Titles (`go-slide-creator-vxnfu`): a mixed-case title that wraps is written at no less than 90% line spacing; display titles on layouts with tighter leading may shrink to their comfort size instead of 60%.
  - `type_scale` comfortable / presentation (`go-slide-creator-7ophx`): text peers in sibling nested grids share one growth; `horizontal-bar-with-callouts` labels and values grow again.
  - Charts (`go-slide-creator-9nk6a`, `-cn8mn`, `-n978t`): a chart title is a left-aligned exhibit heading (bold title, lighter subtitle, one rule), and the subtitle still shows when the slide title carries the chart title. Vertical stacked bars and stacked areas of two to four series label their series directly; `style.show_legend: true` keeps the legend. `funnel`: new `data.style` `steps` (default: centred bars, names left, values inside, conversions right) | `tapered`. `gauge`: new `data.style` `bullet` (default: a large value over a horizontal bar) | `dial`. `treemap`: square tiles with gutters, the largest tile accent. `scatter` / `bubble`: 8pt markers, horizontal gridlines only. `radar`: a series named as a yardstick (Target, Benchmark, …) is an outline. `area`: categories that are not a sequence are drawn as bars; new `data.as_area: true` keeps the area. `waterfall` and `waterfall-bridge`: increases take the accent, decreases its tint, totals a neutral grey. `gantt`: flat square bars and 12pt row labels.
  - Diagrams (`go-slide-creator-av25u`, `-o8cqh`, `-w107j`, `-mhc3k`, `-3fct0`): `process_flow` draws a plain sequence as a band of interlocking numbered arrows with decisions as diamonds; flows with authored branching, terminators, subprocesses or `direction: vertical` keep boxes. `porters_five_forces`: rivalry is the solid accent block and the four forces are pentagons pointing at it. `swot`: quadrant tone encodes helpful vs harmful and internal vs external. `pestel` and `kpi_dashboard`: open, without tiles (`style.colors` restores tinted cards). `nine_box_talent`: one neutral-to-accent ladder along the diagonal (template `semantic_accents` are no longer used there). `pyramid`: tier text colour by measured contrast. `timeline`: a milestone track (discs on one axis, durations as bars to scale, one label block per item); `label_position`, `show_progress`, `row`, `icon`, `progress` and `type: "phase"` keep the former row layout. `fishbone`: bones sized to the canvas, every cause that fits is drawn and "+N more" never stands for a single cause. `org_chart`: tonal levels, square boxes, neutral connectors. `venn`: opaque tonal regions with a solid accent centre; item lists that only fitted below 12pt are refused. The `matrix_2x2` diagram matches the pattern.
  - Validation and discovery (`go-slide-creator-no0bx`, `-akleu`, `-s49nz`, `-jequz`): the chart dry render behind `validate` is built with generate's converter (viewing mode, title handling, theme colours, series palette). `recommend_visual` ranks `exec-summary`, `labeled-rows` and `card-grid` above the bullets layout for three to six short points and leads with `next-steps` for a list of agreed actions; `plan_deck` plans `card-grid` / `exec-summary` for outline items that ask for points or findings instead of a stat slide.
  - Fixes found on the way (`go-slide-creator-rtfyz`, `-40xtt`, `-xlkwt`): svggen dash patterns are drawn at the lengths asked for, in points, at any stroke width (dashed reference lines, trendlines, the radar target outline, the org-chart overflow box and the timeline today marker rendered as thin solid lines before). In a horizontal `process_flow` flowchart, connections that do not join a step to its right-hand neighbour are routed in lanes outside the rows and never cross a step; flows that cannot be routed that way use the vertical layout. The chart dry render applies the template's declared `data_palette` and semantic accents as generate does, and asks svggen for the drawing only: it had been encoding a PNG per chart that nothing read. Rotated text (`vert` / `vert270`) is written with at most 3pt of inset at the ends of its line, in patterns and authored grids alike, because LibreOffice 24.2 shrinks multi-word rotated labels that fit when those insets are larger.
  - Owner review, 2026-10-07: on a template whose `dk2` is black the anchor tone (numbered badges, the house base, `arch-stack` rails, `matrix-2x2` axis bars, `capability-heatmap` headers, `numbered-step-strip` numeral blocks) is a dark grey, `dk1` at 65% (PowerPoint's "Lighter 35%", #595959), instead of 80% (#333333), which read as black. Templates whose `dk2` carries the brand are unchanged. `quote-cluster` leaves 6pt between the short rule and the attribution under it (the name sat directly under the stroke); the space comes from the gap between two rows of quotes, so every count keeps its type size.
  - No input struct gained a field and the schema fingerprint is unchanged (`3cafae1e65102baa`).

- **2026-10-07 — Schema 4.173.0 · design polish, wave 2: one tonal system, sparse slides that grow, one size per peer group, the takeaway band (label `design-polish-20261006`).**
  - Tonal system (`go-slide-creator-x5m8f`): every default fill plays one of four roles. A panel that groups content takes the lightest neutral (`dk1` at 4%, or the template's declared `subtle` surface when it is clearly lighter than the accent tint); a shape that is the content takes the accent's "Lighter 80%" swatch (a ladder 90 / 80 / 68 / 56 / 44 where steps matter); the one emphasised item is the solid accent; a numbered badge is a dark neutral with a page-colour numeral. The 16% mid neutral remains only as a collision fallback, as a data value (heatmap low tier, grey chart bars) and in explicit legacy styles. `value-chain` steps, ring segments, `cycle-nodes` nodes, `radial-hub` satellites, `concentric-rings`, `arch-stack` components and tiers, and the `strategy-house` beam and foundation follow; the native `value_chain` diagram too.
  - `card-grid` (`go-slide-creator-mot7a`): `overrides.style` gains `open`, the new default (a bold heading on one rule over the body, no tile). `filled` restores the pale tile under an accent rule; a `card_fill` / border override or a `secondary` chart keeps `filled`. `analyze_deck_rhythm` counts `card-grid` as open columns unless an explicit tile style is set.
  - `labeled-rows`: `overrides.label_style` gains `tab`, the new default (a pale accent pentagon pointing into its row); `tinted` restores the neutral block under an accent rule. `scqa-summary`: labels are pentagon tabs and the Answer row is emphasised. `strategy-house`: pillars carry no accent top rule by default.
  - Circular family (`go-slide-creator-y21pc`, `-g8kdz`): `cycle-ring` / `cycle-intake` / `cycle-figure-eight` badges are neutral dark with white numerals and the accent stays on the highlighted step; figure-eight arrowheads are larger and band-coloured. `cycle-nodes` numbers a step once, in its node; the number leads the label only for icon nodes and in the legend layout.
  - `LOW_CONTRAST_HIGHLIGHT` (`value-chain`) is measured against the accent's Lighter 80% step fill, bar 1.6:1; its message names that swatch.
  - Sparse slides grow (`go-slide-creator-cyyiy`): a pattern that is alone on a slide and needs under 70% of the content area is scaled as a whole. Rows grow up to 1.6× and text follows up to two steps (12 → 14 → 18pt, headings to 24pt) while it fits, with one size per role. Compose segments, cells, dense blocks, explicit `vertical_align` / `bounds` and `type_scale: "compact"` are unchanged. A bare `timeline-horizontal` alone on a slide reports `SPARSE_SINGLE_ROW_FLOW` and no longer also `SLIDE_UNDERUSED`.
  - Peers share one type size (`go-slide-creator-riyh7`): grow-to-fill (`type_scale` comfortable / presentation) and the shared autofit shrink are resolved per peer group, not per cell or row, so cards, rows, columns and labels of one set are written at one size and a group grows together or not at all. `horizontal-bar-with-callouts` bar labels and values and `arch-stack` component blocks no longer grow under `type_scale`.
  - Takeaway band (`go-slide-creator-3a1rm`): `exec-summary` `bottom_line`, `metric-list` `callout`, `chart-insights-split` `so_what` and the `next-steps` decisions render as a full-width band in the template's dark neutral (`dk2`, or `dk1` at 85% where `dk2` is black) with bold text in measured ink. `overrides.takeaway_emphasis` accepts `bar` (the previous accent-bar look) on `exec-summary`, `metric-list` and `chart-insights-split`. The envelope `callout` and the slide-level `takeaway` are unchanged.
  - No input field was added and the schema fingerprint is unchanged (`3cafae1e65102baa`).

- **2026-10-06 — Schema 4.172.0 · design polish, wave 1: flows, lanes and charts drawn with shapes and tonal ladders instead of grey boxes and thin lines (label `design-polish-20261006`).**
  - Owner feedback on the p-style pattern gallery: layouts read as generated "with all the boxes and the thin lines". The default look of seven patterns and of charts changes; values schemas are unchanged and every previous look that decks plausibly rely on stays reachable through an explicit `overrides.style`.
  - `phase-roadmap` (`go-slide-creator-dlfm6`): one band of interlocking phase shapes (a pentagon, then chevrons; the current phase solid accent, the others a light accent tint) over equal panels in the lightest neutral holding the bold date range and the description; milestone diamonds sit on the band; `parallel_tracks` are pointed bars in the band's tint. No timeline rule. `cell_overrides` indices are unchanged (the former timeline index is reserved). Every roadmap is pinned in points, so one without tracks that overflows now reports the per-description `BODY_TOO_LONG` height budget too.
  - `process-flow` / `process-flow-compact` (`-cuq95`): new default `overrides.style: "chevrons"` — plain steps are interlocking arrows in a light accent tint with no connectors; `process-flow` numbers its steps (`01`…, decisions not counted). `"tinted"` keeps the former boxes-and-connector-arrows flowchart; `"solid"` is unchanged. shapegrid: a chevron's `bleed_left` follows its notch when a band is grown.
  - `process-grid-2row` (`-06bnr`): new default `overrides.style: "lanes"` — each track is a pentagon row label pointing into a chain of chevron phases, in a ladder of the accent's lighter tints; `column_headers` and `outcomes` are bold text, no pills. `"tinted"` (the previous default) and `"solid"` are unchanged. `row2_color`, when set under `lanes`, colours the whole second lane. The label column may reach 28%. Default motif is `flow`.
  - `swimlane` (`-vx7wk`): new default `overrides.style: "bands"` — pale lane bands with pentagon actor tabs and accent-tint pentagon steps; arrows only where the flow changes lane, skips a column or loops back. New optional `values.highlight: [lane, step]` makes one step the solid accent. `"tiles"` keeps the previous look. Budgets re-measured.
  - `journey-maturity-model` (`-an4ao`): the default `staircase` is a staircase of solid steps in an accent tonal ladder (solid accent on the current stage, or the last when none is marked; the palest tint for stages ahead), a 28pt numeral and bold 14pt name on each step, one-size descriptions beneath, "We are here" over a solid pointer. New `overrides.style: "columns"` restores the previous default; `flat` is unchanged.
  - `dual-org-ladder` (`-kyvk5`): the default look is organisation headings on a rule, one pale band per pair with a centre pairing arrow and left-aligned names; the highlighted pair is the single accent. New `overrides.style: "lines"` restores the previous default (header tiles over centred entries joined by a pairing line); `tiles` is unchanged. Default sizes are org 18 / name 14 / title 12pt.
  - shape_grid: a row takes `band`, a fill drawn as one full-width rectangle behind the row's cells and connectors; it has no height and no cell and is not counted by `SLIDE_UNDERUSED` (`go-slide-creator-vx7wk`).
  - Charts (`go-slide-creator-9nk6a`, `-7bsbd`): a chart in a slide placeholder no longer repeats a title the slide title already carries, and the plot takes the freed height; with `viewing_mode: "present"` every chart label is at least 12pt; several filled areas in one area or stacked-area chart are opaque and painted tallest first. Templates without a declared `data_palette` draw series in a tonal ladder of accent1 (accent, light grey, dark grey, tint, shade, mid grey) instead of the raw accent slots; a declared `data_palette` is unchanged.
  - Diagrams (`go-slide-creator-7if28`): native heatmap, pyramid, nine-box, Porter and taxonomy accent tints use the same lumMod / lumOff tint as the patterns (an orange accent tints to peach, not pink).

- **2026-10-06 — Schema 4.171.0 · the circular layout family: six ring patterns, the DeckSpec kind `cycle`, layer icons (label `circular-layouts-20261006`, epic `go-slide-creator-jk8j7`).**
  - Six new named patterns, all native OOXML shapes drawn as `layers` of one cell, in the template's colours, with one solid accent by default:
    - `cycle-ring` (`go-slide-creator-x5eil`): a segmented ring of 4–8 `phases` (`label` ≤ 28, `description` ≤ 90, one `highlight: true`), numbered badges, an optional `center` label; `overrides.style` `segments` | `arrows`, `direction`, `thickness`, `labels` `outside` | `legend`.
    - `cycle-nodes` (`-3umbx`): 3–8 `steps` as numbered circles joined by curved arrows (`label` ≤ 28, `description` ≤ 70, optional `icon`, `highlight` 1-based); `overrides.labels` `outside` | `inside` | `legend`.
    - `cycle-intake` (`-fkmqf`): 1–3 `intake` steps (`label` ≤ 24, `description` ≤ 60) feeding a loop of 3–8 `loop` phases (`label` ≤ 26, `description` ≤ 70, one `highlight: true`); `overrides.loop_style` `segments` | `nodes`. In a narrow area the intake lane stacks above the ring.
    - `cycle-figure-eight` (`-7io2h`, `-j8sj6`): 4–8 `phases` on two coupled lobes drawn as one ribbon (`left_count`, `left_label`, `right_label`). It needs a wide area: under 580pt it is refused with `fit_overflow` and `fix.kind: swap_pattern` → `cycle-ring`, identically from validate and generate.
    - `radial-hub` (`-s7jt2`, `-8hwcw`): a hub (`center.label` ≤ 24, `sublabel` ≤ 32) with 4–8 `spokes` (`label` ≤ 26, `description` ≤ 60, optional `icon`); a spoke without an icon ends in a node dot.
    - `concentric-rings` (`-99rsy`): 3–5 nested `layers` (`label` ≤ 24, `description` ≤ 70), innermost first, labelled on a side ladder.
  - Labels of `cycle-ring`, `cycle-nodes`, `cycle-figure-eight` and `radial-hub` keep one constant gap from their own circle and follow the ring (`go-slide-creator-70q6f`). In a narrow area each pattern switches layout by itself (legend, stacked lane, labels only); `docs/PATTERNS.md` "Circular layouts in split placements" lists the behaviour per pattern.
  - New DeckSpec kind `cycle` (`go-slide-creator-53v5u`, `-9d1mp`): `phases` (aliases `steps`, `items`; strings or `{label, description?, highlight?}`), `style` (`ring` default | `nodes` | `intake` | `figure_eight` | `radial` | `concentric`), `center` (a string or `{label, sublabel?}`), `highlight` (a phase's label or 1-based position), `intake` (1–3 steps, style `intake`), `left_label` / `right_label` / `left_count` (style `figure_eight`). It compiles to the six patterns; unset, `style` is `ring`, `nodes` for three phases, `intake` when intake steps are given. Outside a style's count or text budgets the slide degrades to a numbered list with `SEMANTIC_PATTERN_DEGRADED` at the list or field; an unknown `style` is `SEMANTIC_FIELD_TYPE`; a field the style does not draw is `SEMANTIC_UNKNOWN_FIELD`. No finding code was added for the kind.
  - New `regions` region kind `cycle` (eight region kinds). `figure_eight` is refused with `SEMANTIC_DENSITY` unless the region spans the slide's width. In a column beside a cycle region, `text`, `kpis`, `stat`, `timeline` and `table` regions are centred on the ring's centre line with their heading directly above (`go-slide-creator-7q1yc`, `-n3q0o`); in `main_left` / `main_right` led by a cycle region the two stacked regions meet at the stack's seam and that stack is not re-split (`-tgfdn`).
  - `cycle-intake`: the numbered list keeps one row pitch; the ring gives up to 15% of its side to the list when one row would otherwise be a line taller (`go-slide-creator-by2e3`). The family's centre label keeps each word within 85% of the hole width, so a substituted, wider face does not break it (`-t5ndl`).
  - Discovery: `plan_deck` (deckspec) drafts a `cycle` slide for a brief that names a loop, lifecycle, flywheel, PDCA, operating rhythm, DevOps loop, hub and spoke, onion or an intake feeding a loop, with the style, the brief's phases, its intake steps and the phase it singles out. `recommend_visual` candidates for the six patterns carry `deckspec.kind: "cycle"` and a `render_deck_spec` recipe (42 patterns reachable from DeckSpec, was 36). `list_slide_kinds(kinds:["cycle"], preview:true)` returns one preview per style (six images; other calls keep the limit of four).
  - Layer shapes take `shape.icon` (`go-slide-creator-yjsvq`): an icon overlay laid out inside the layer's frame, embedded as native SVG in the template's colour and validated at `…/layers/<i>/shape/icon`. It was refused before. Icon names and paths in nested cell grids are now resolved and validated too.
  - New finding `NODE_LABEL_TOO_LONG` (`go-slide-creator-ptf78`; action `review`, gate weight of the `BODY_TOO_LONG` it replaces): a `cycle-nodes` / `radial-hub` label set inside its circle that does not fit, reported at the value's pointer with the executable fix `{kind: "remove_key", params: {key: "labels", path: "overrides.labels"}}`.
  - Compose: a horizontal segment is exactly its `size_pct` share of the envelope (`go-slide-creator-uhe09`); a many-column pattern no longer takes more than its share. Horizontal compose slides with a multi-column segment move by a few points. A row-spanning cell is no longer capped at its first row's height (`-rdpfh`). `preview_presentation_plan` `expanded_compose.segments[].col_range` and `cells_after_expansion` describe the sized grid that is rendered (`-eyqvl`).
  - Fit findings (`go-slide-creator-2ym44`): a pattern nested in a grid cell is counted, expanded, by `sparse_layout`, `SLIDE_UNDERUSED` and `grid_violation`; the circular family counts its figure by the bounding rectangle of its layers. `sparse_layout` is emitted for author-sized raw grids only; compose envelopes and grids made only of nested patterns are judged by `SLIDE_UNDERUSED`.
  - Contrast (`go-slide-creator-6s2w4`, `-50xzk`, `-pr5bx`, `-c22bn`): the render-time pass rewrites and reports `lstStyle` colours only on the list levels a placeholder's text uses, each judged at its own size, so unused levels no longer produce `contrast_autofixed` swaps that `contrast_predicted` did not announce; `contrast_predicted` covers every list level the content uses. Text on an accent fill no theme ink reads on (soft-dark templates) is set in `lt1` on the fill deepened by the smallest `a:shade`, in every pattern; templates where an ink already reads are unchanged. The `timeline-horizontal` chevron / gantt gradient runs monotonically from the first stop (darkest) to the last.
  - Validation reach (`go-slide-creator-q1m8c`, `-hi3qe`): the unknown-key check reaches a cell's nested `grid`, `composite`, cell-level `pattern` block, shape `icon` / `link`, the object forms of shape `fill` / `line` / `text`, table cell `conditional`, slide `overlays[]`, `source_link`, grid `links` and compose `banner` / `callout`. Severity is unchanged (warning; error under `strict_unknown_keys`).
  - The schema fingerprint is unchanged (`3cafae1e65102baa`): no raw-input struct gained a field after 4.170.0.

- **2026-10-06 — Schema 4.170.0 · shape_grid cell `layers`: several native shapes in one cell (`go-slide-creator-x1fjb`, `go-slide-creator-q4m55`; label `circular-layouts-20261006`).**
  - New `shape_grid` cell field `layers: [{frame: {x, y, w, h}, shape, name?}]` (`LayerInput`, `LayerFrameInput` in the input schema). Each layer is a native shape drawn inside the cell: `frame` is in fractions (0–1) of the cell's fitted bounds — the rectangle the cell's own shape gets, so the centred square under `fit: "contain"` — and layers draw after the cell's own content in array order (later on top). A cell may hold only layers; layers combine with `shape`, `icon` or `image` and are refused beside `table`, `diagram`, `composite`, `pattern` and `grid`. `group: true` puts the cell's shape and its layers into one group.
  - A layer's `shape` is a `ShapeSpecInput` and takes the cell-shape path end to end: conversion, writer (`prstGeom`, `avLst` from `adjustments`, `rot`, `flipH`, fill, line, text, autofit measured in the pattern's stamped faces), type scale, capacity budgets, readability, geometry and contrast checks, design mode, enum and unknown-key checks. `shape.icon` on a layer is an error.
  - Findings on a layer are reported at `<cell path>/layers/<index>` (text at `…/layers/<index>/shape/text`); `fix.params.cell_path` of `reduce_cell_text` carries that path and `repair_slide` edits the layer's text. No finding code was added. One validation error was added: `LAYER_FRAME_OUT_OF_CELL`, in the message of the `shape_grid validation` refusal (finding code `INVALID_SLIDE` at `/slides/N/shape_grid`, as for every grid validation error), for a frame with no area or one that leaves its cell (`x + w > 1`, `y + h > 1`, negative origin; 0.0001 of slack), naming the layer by index and `name`.
  - Not layer behaviour: a layer does not size its row, is not a connector or `links` endpoint, does not share its row's autofit shrink, and does not receive `defaults.cell_style` / `named_style`. The wireframe (`shape_grid_resolution.cells`) lists a layered cell once.
  - No existing deck changes: the field is new and nothing emits it yet. The schema fingerprint advances to `3cafae1e65102baa` (`GridCellInput` gained a field; `LayerInput` and `LayerFrameInput` joined the hashed set).

- **2026-10-05 — Schema 4.169.0 · examples that scored below the gate: native diagrams at 12pt, one size per row, each finding once (label `examples-below-gate-20261005`).**
  - One version for the three dated entries below this one down to the 4.168.0 entry: native diagram body text and measured budgets (`go-slide-creator-6ne1m`, `-35rsq`), `SIBLING_SIZE_MISMATCH` `written_pt` and the layouts behind it (`-bhoo3`), and the one dedupe rule with the `matrix_2x2` list-order default (`-t3k06`).
  - The schema fingerprint is unchanged (`a0e913951243f827`).

- **2026-10-05 — Native diagrams write body text at 12pt and report a measured budget when they cannot (`go-slide-creator-6ne1m`, `go-slide-creator-35rsq`).**
  - `porters_five_forces` (factors 10pt, intensity 9pt), `nine_box_talent` (names 10pt, labels 11pt), `business_model_canvas` (10pt), `pestel` (11pt), `value_chain` (10pt) and `pyramid` (11pt labels, 9pt descriptions; 9pt / 7pt from eight levels) now write every run at 12pt or above. The sub-12pt sizes were authored, not shrunk, so no check reported them; on the three short templates Porter's and nine-box were additionally stored at 88–96% (`TEXT_BELOW_READABLE_MIN`, 7.9–9.6pt).
  - Each diagram is laid out from measured text and gives up width, then top / bottom padding (0.5 cm → 10 → 7 → 5pt), then type. Porter's boxes above and below rivalry are bands (header left, factors right) on a region at least 690pt wide; nine-box cells set names in up to three columns; PESTEL segments and the two wide BMC cells set bullets in two; a value chain's support bars are one-line strips and its chevrons take the rest of the height (the chain used to leave 8% of its region empty and reserve half a chevron's tip twice); a BMC shares spare height between its rows in proportion to need instead of a fixed 60 / 40.
  - `TEXT_BELOW_READABLE_MIN` on a shape of one of these diagrams gains `fix.params.diagram_type`, `budget_item`, `max_items_per_<force|cell|section|segment|activity|pyramid>`, `max_chars_per_item` and `budget_pt`, and its message ends with the same budget in words. In a `shape_grid` cell / `compose` segment the budget is a generate warning at the cell path. No finding code, action or severity changed; the 12pt floor is unchanged.
  - `porters_five_forces`: factors are a bulleted list with a hanging indent (the bullet sat against its text), and every factor is drawn — the list was silently cut at four, three for rivalry.
  - `nine_box_talent`: the grid is drawn on its axes (an arrowed line and a bold title each). `x_label` / `y_label` are read as the axis titles (they were accepted and not drawn, so the shipped example had no axes); with no title the axes take the documented `Performance` / `Potential`. `Low / Medium / High` tick labels are drawn only when `x_axis_labels` / `y_axis_labels` give them.
  - `pyramid`: the apex widens up to 40% of the width (was 30%) to keep its 12pt description whole in a narrow column.
  - `examples/diagrams/*.json` (all but `matrix_2x2.json`) carry `alt` on their chart / diagram. Rendered bytes of every deck with one of the six diagrams change; no JSON field, enum value or finding code was added or removed.

- **2026-10-05 — A row reads at one size: `SIBLING_SIZE_MISMATCH` names the written size, and the layouts leave room for a renderer's wrap (`go-slide-creator-bhoo3`).**
  - `SIBLING_SIZE_MISMATCH` `fix.params.cells[]` gains `written_pt`: the size the slide XML carries for the cell (run size times the stored autofit scale). `rendered_pt`, `min_pt` and `max_pt` stay the sizes a renderer is expected to draw. A cell written at full size that the check expects a wider renderer face to wrap and shrink is now described as that — "is written at 18.0pt on one line of a box that holds one line, within 12% of its width — a renderer whose font runs wider wraps it and shrinks it to about 16.2pt" — and its `hint` adds "make the row tall enough for two lines". A shrink the file holds keeps the "is shrunk to about Npt" wording. Code, action, `fix.kind`, threshold and scoring are unchanged.
  - Layout, sparse blocks (every pattern): the type step counts a stepped one-paragraph label that sits on one line within 12% of its box as the two lines a wider face wraps it to. The block takes the row growth (1.15× / 1.25× / 1.35×) that holds them, or keeps its type. `examples/comparison-2col-connectors.json` slide 2 on midnight-blue: three rows of 78pt at 18pt (were 67pt), score 100 (was 75).
  - Layout, `comparison-2col`: a row whose cell fills its box on one line is sized for two lines while the rows still fit. A comparison that fits at no step takes the first step (default sizes, 4pt row gap, 14pt header / 12pt body) at which every cell is written without a shrink, instead of keeping the default sizes and letting the writer shrink single rows; `BODY_TOO_LONG` is then not raised, as nothing is shrunk.
  - Layout, `next-steps`: the owner column (22%) widens up to 30% and the date column (15%) up to 20% of the table until the longest label sits on one line with 12% to spare; the action column gives the width. A row with a label too long for that is sized for its wrap.
  - No field other than `written_pt`, no enum value and no finding code was added. Versioned by the 4.169.0 entry above.

- **2026-10-05 — Each finding is listed and charged once; a `matrix_2x2` in list order is not a finding (`go-slide-creator-t3k06`).**
  - `score_deck` / `json2pptx score` joined preflight and render findings with no rule for slide findings: every note both passes report was in `per_slide[].findings` twice, counted twice in `summary.top_codes` and charged twice when it has a weight (`diagram.quadrant_position_defaulted` on `examples/diagrams/matrix_2x2.json`: eight entries for four quadrants, slide score 55; the info-level `TEXT_SIZE_OFF_TARGET` template-size note twice per body placeholder on `modern-template`). The other surfaces dropped repeats at one exact path only, and the preflight reports a diagram note at its field (`/slides/1/content/1/diagram_value/data/quadrants/0`) while the render reports it at the content item (`/slides/1/content/1`), so `generate` / `generate_presentation` with the fit report listed diagram notes twice as well.
  - One rule, one function (`patterns.DedupeFindings`), on every surface — `validate`, `generate`, `validate_deck_spec`, `render_deck_spec`, `auto_repair`, `score_deck` and the scorer itself: findings with the same code, action and message at one path, or at a path and one of its ancestors, are one finding, kept at the more specific path. Same code and message at unrelated paths stay separate.
  - `diagram.quadrant_position_defaulted` is no longer raised for a `matrix_2x2` whose `quadrants` name no `position` at all: list order (top-left, top-right, bottom-left, bottom-right — the order of `quadrant_labels`) is a way to author the matrix and costs nothing. It is still raised, review with a `replace_value` fix, once per quadrant whose `position` is given and is not one of the four, or is missing beside quadrants that name one; the message now says which. Rendering is unchanged.
  - `json2pptx score` resolves relative image and icon paths against the JSON file's directory, as `generate` and `validate` do (it used the working directory: `score --json examples/exhibit-callouts.json` from the repo root answered `INPUT.IMAGE_PATH`).
  - `examples/diagrams/matrix_2x2.json` names its quadrant positions, carries `alt` and an action title; it scores 100 on `midnight-blue`, `modern-template` and `p-style` (was 55 on its diagram slide). No field, enum value, finding code or `fix.params` key was added.

- **2026-10-05 — Schema 4.168.0 · agent journey wave 3, third pass: a slide uses its area or says so (epic `go-slide-creator-ls0i5`).**
  - One version for the dated entries below this one down to the 4.167.0 entry: the lower-third rule on every pattern (`go-slide-creator-kgfs1`), the takeaway band reserved by line count (`-me53q`), the `score_deck` schema field name (`-ano9i`), the five-row option board (`-dwha2`), `score_deck` `deck_findings[]` (`-qhgm8`) and the lone KPI row and short table (`-i7yju`).
  - Also in this version, with no schema surface: a DeckSpec finding message names the same field as its `path` (pattern lists are paired with spec lists by the compiler's source link, `go-slide-creator-nuq30`), and the left footer line is anchored on the footer slot when a template parks its date placeholder off-slide (`go-slide-creator-tvy9q`, `docs/TEMPLATE_SPEC.md`).
  - The schema fingerprint is unchanged (`a0e913951243f827`).

- **2026-10-05 — The lower-third rule applies to every pattern (`go-slide-creator-kgfs1`).**
  - `SLIDE_UNDERUSED` (review, 5 points) is now also raised for any pattern, `compose` block or raw `shape_grid` slide whose block leaves a third or more of the content area (and at least 1.25in) empty beneath it, not only for `kpi-*` rows. Same `fix.kind` (`add_detail_or_resize`) and `fix.params` as the KPI finding of `go-slide-creator-i7yju`: `empty_band_in`, `empty_band_pct`, `empty_band_side` (`below`), `threshold_pct` (33), `band_capped_by` — which can now be `author` or `none` as well as `pattern` — and a `hint`. The message reads "the content leaves the lower N% of the content area empty…" ("the KPI row leaves…" for `kpi-*`). Not added to a slide that already reports `SLIDE_UNDERUSED` by coverage, `VERTICAL_IMBALANCE` or `SPARSE_SINGLE_ROW_FLOW`; `stat-hero` and `pull-quote` are exempt.
  - Layout: a `value-chain`, and a `process-flow` whose step labels average 40 characters or more, alone on a slide have their rows grown until 28% of the content area is left under the block — at most 1.6× for a value-chain, at most to 4:5 portrait step boxes for a process-flow (three to five steps reach it on the shipped templates), with labels stepped to 14pt when they fit. Slides where the block already leaves less than a third, compose segments, regions cells, and patterns under `bounds` / `max_height_pct` / an explicit `vertical_align` are unchanged.
  - `before-after-compact` joins `kpi-inline` and `process-flow-compact` as a supporting band: alone on a slide with brief lists it reports `SLIDE_UNDERUSED`; the hint names `before-after`.
  - Exemplars (`show_pattern` `example_values`): `process-flow` is four sentence-length steps with one `highlight` (it was four one-word steps with a decision diamond, which reported `SPARSE_SINGLE_ROW_FLOW` and `FLOW_DIAMOND_NO_CONTENT` on its own slide); `icon-row` items carry a `description`. No field, enum value or finding code was added. Versioned by the 4.168.0 entry above.

- **2026-10-05 — The takeaway band is reserved by the takeaway's line count (`go-slide-creator-me53q`).**
  - The chrome frame reserved a 40.5pt band (7.5% of the slide height, two lines of 14pt bold) under every slide `takeaway`, while the band is drawn at the height its text needs: a one-line takeaway left 17pt of empty band above the source line or footer on every slide. The frame now measures the takeaway in the template's body font at the layout's band width and reserves one line (23.5pt on a 7.5in slide) unless the text wraps; preflight and generation resolve the same frame (`template.ResolveChromeFrameForTakeaway`). The 16pt above the band and the 12pt below it are unchanged.
  - Every slide with a one-line takeaway has 17pt more content height: 259pt on `modern`, 284pt on `modern-template`, 295pt on `blue-corporate`, 298pt on the other five 13.33in templates, 352pt on `business-template` (28pt less with a source line). Content-sized patterns under a takeaway move down or grow by up to that much; a six-option `table-highlight` / `option_matrix` with details, a Harvey legend, a takeaway and a source line now fits the five templates with the 298pt area. A slide whose takeaway wraps to two lines is unchanged.
  - `examine_template` `layouts[].profile_geometry` reports the frame of a one-line takeaway (its `takeaway_band.h_emu` is 298450 on a 7.5in slide, was 514350; `content.h_emu` is 215900 larger). No field, enum value, finding code or `fix.params` key was added. Versioned by the 4.168.0 entry above.

- **2026-10-05 — `score_deck` output schema names `per_slide[].index` (`go-slide-creator-ano9i`).**
  - The schema declared `per_slide[].slide_index`; the response has always carried `index` (0-based). The schema now says `index`; the response is unchanged.

- **2026-10-05 — `table-highlight` / `option_matrix`: a five-row board with details fits every shipped template (`go-slide-creator-dwha2`).**
  - A table still taller than its content area at the 5pt row padding step gives up, in order and only as far as it needs: the padding above the header labels, option-column width (up to 12 points of the table wider when that keeps names and details on fewer lines), legend height (25pt a row, was 34pt), the `highlight_label`'s own line (it joins the option name: "Operational · Breached"), a point of row padding (4pt), and a RAG legend row left at its default "Green / Amber / Red" wording with `show_legend` unset. Text stays at 12pt; `legend_labels_rag`, `show_legend: true` and Harvey legends keep their row.
  - A status board of five options × three criteria with a one-line `detail` each, a takeaway and a source line was refused (`BODY_TOO_LONG`, 11.8pt / 9.8pt) on every shipped template but `business-template`; it now validates and renders at 12pt on all nine. Six options with details need about 271pt of content area (246pt with the default RAG legend).
  - Tables that fit at an existing padding step render byte-identically. No field, enum value, finding code or `fix.params` key was added; the `BODY_TOO_LONG` message's `needs about Npt` is now the height after these steps. Versioned by the 4.168.0 entry above.

- **2026-10-05 — `score_deck` lists and charges deck-level findings (`go-slide-creator-qhgm8`).**
  - New optional response field `deck_findings[]` on `score_deck` / `json2pptx score`: `{code, severity, message, fix?, class, path?, slides?, points}`. It holds the findings whose path is not under `/slides/N` — `CHROME_TRUNCATED` at `/chrome`, template synthesis notes, `RENDER_EVIDENCE_INCOMPLETE` — which the scorer used to drop. `slides` are the 0-based `per_slide` indices the finding names (from the 1-based `fix.params.slides`), `points` what it costs. Omitted when empty.
  - Each deck-level finding costs its weight once on `overall_score` (review 5, refuse 25) and is counted in `summary.top_codes`; per-slide scores and `problem_slides_count` do not move. A finding with a deck-level path that names exactly one slide is charged to that slide instead. Preflight and render duplicates are listed once. `render_deck_spec` / `semantic render` `quality.score` and `structural_score` take the same deduction. A deck whose only finding is a cut footer line goes from 100 to 95.
  - `slide_indices`: a deck-level finding that names slides is kept only when it names a scored one, and the subset render's own copy (numbered from 1) is dropped in favour of the preflight finding.
  - The `score_deck` output schema declares the field; its tool description states the rule.

- **2026-10-05 — A lone KPI row uses the slide, and a strip or a short table over an empty lower third is reported (`go-slide-creator-i7yju`).**
  - kpi-Nup (`kpi_snapshot`): an open row that is the slide's own block grows into the free height after its type step — the row to half the content area, at most 1.8× the height its content needs — with the figures centred between taller hairline dividers. Type sizes are unchanged (the 48pt figure and 18pt word caps hold). Tiles, `kpi-inline`, compose segments, regions cells and rows with `bounds`, `max_height_pct` or an explicit `vertical_align` are as before. No schema field changes.
  - `SLIDE_UNDERUSED` scope: a pattern-sized KPI slide (`kpi-2up` … `kpi-6up`, `kpi-inline`) whose row clears its 20% coverage threshold is also reported when a third or more of the content area is empty beneath the row — kpi-Nup tiles and `kpi-inline` alone on a slide. The grown open row leaves about 28% and does not report. New `fix.params` on that form: `empty_band_in`, `empty_band_pct`, `empty_band_side` (`below`), with `threshold_pct` 33 and `band_capped_by` `pattern`; the fix kind stays `add_detail_or_resize`. Review severity, 5 points. The `kpi-inline` description says it reports alone on a slide.
  - `VERTICAL_IMBALANCE` scope: a table cell counts as its planned rows instead of its whole cell, and a slide holding a table is reported when a third or more of the content area is empty beneath its last ink (40% for other blocks hung from the body line). A DeckSpec `table` of four rows alone on a slide, which scored 100, now scores 75 (25-point composition fault) with a `hint` naming the table's remedies. Same code, fix kind and params.
  - `recommend_visual` / `list_slide_kinds`: the `table` kind example has seven rows (six segments and a total) so the recipe is a slide that passes the gate.

- **2026-10-05 — Schema 4.167.0 · agent journey wave 3, second pass: risk heat map, honest fit and findings an agent can act on (epic `go-slide-creator-ls0i5`).**
  - One version for the three dated entries below this one (footer chrome, rhythm advice, revisions) and for the bullets here.
  - New named pattern `risk-heatmap` and DeckSpec kind `risk_heatmap` (`go-slide-creator-ec74l`): `items[{name ≤40, likelihood, impact}]` (1–20) on a 3 × 3 grid, or 5 × 5 with `size: 5`; a level is a 1-based number, `low` / `medium` / `high` (`very low` … `very high` at size 5) or one of the grid's own `likelihood_levels` / `impact_levels` labels. Every cell is filled by its likelihood × impact band (one hue of the template's negative accent, ink measured per fill), risks sharing a cell stack, and a cell that cannot hold its risks at 12pt reports `BODY_TOO_LONG`. `recommend_visual` ranks it first for risk heat map / likelihood × impact intents and `plan_deck` drafts it with each risk's own ratings. The raw pattern also takes `tier_labels` and `overrides.show_legend`.
  - `TEXT_BELOW_READABLE_MIN` on a `raw_json2pptx` slide inside a DeckSpec (`go-slide-creator-llxzd`): the path is the authored value (`/slides/N/slide/pattern/values/...`), `evidence.text` carries the text (a list in `paths` order on a collapsed entry) beside `measured`, every hit of a slide is reported in one pass, and a blocking entry no longer folds across slides. `render_deck_spec` static predictions carry `measured` / `allowed` / `text` as the generator refusal does.
  - `option_matrix` / `table-highlight` (`go-slide-creator-u8orh`): an over-full table keeps its writer-measured rows and tightest padding, so the size its refusal reports is the real shortfall (a board 5pt too tall was reported at 6.5pt); the "from four options a row holds no readable detail" error is given only where the area is unmeasured or the table does not fit. Remediations are ordered by content kept — shorten the details, drop them (a verified patch removing every `detail`), fewer options or criteria, then `layout: "content"` — and a required takeaway is never offered as a cut.
  - `phase-roadmap` / `roadmap` (`go-slide-creator-x1124`): `parallel_tracks` bars are one text line tall and every row is pinned in points; padding gives way before type and a phase name never goes below 12pt. What still cannot fit is `BODY_TOO_LONG` per field, with a measured `max_chars` on each over-long `phases[i].description` or the number of tracks that fit.
  - `regions`, `kpi_snapshot`, kpi-Nup (`go-slide-creator-18dqh`): a `text` region stacked with a stat / kpis / timeline in `main_left` / `main_right` takes its measured height and the pattern region the rest (the stack is stamped `source: "compiler:regions-stack"`, a new value of the existing field); a KPI row placed at its cap that the writer stores unshrunk is no longer a `fit_overflow`; a delta or comparator sits under its own caption. Not changed: a lone KPI row or short table over an empty band still reports no `SLIDE_UNDERUSED`.
  - The schema fingerprint is unchanged (`a0e913951243f827`).

- **2026-10-05 — `CHROME_TRUNCATED`: the footer line drops by priority instead of ellipsizing (`go-slide-creator-m2tlt`).**
  - A left footer line (chrome fields, `footer.left_text`, section crumb) wider than the template's footer slot used to be ellipsized from the right with no finding: "Confidential — Project Falcon | Meridian Capital…" on every slide of a proposal. It now drops `chrome.project_code`, then `chrome.footer_date`, for every slide sharing that footer slot, and is ellipsized only when nothing is left to drop.
  - New review finding `CHROME_TRUNCATED` at `/chrome` (DeckSpec `/meta/chrome`; `/footer/left_text` for a legacy-only footer), fix kind `rewrite_field` with `params` `dropped`, `truncated`, `max_chars`, `line_chars`, `slides`. Emitted by preflight (validate, validate_input, validate_deck_spec, score_deck) and by render with the same message, so the two are one finding. `describe_finding CHROME_TRUNCATED` documents it.
  - No JSON field was added or renamed; the schema fingerprint is unchanged.

- **2026-10-05 — Rhythm advice: families, sectioning threshold, located recommendations (`go-slide-creator-th6o9`).**
  - `visual_family` gains `table` (the `table` kind; a `regions` slide led by a table), `cards` (`team`) and `list` (`next_steps`); all three were `text`. `SEMANTIC_RHYTHM_MONOTONY` no longer reads two tables, a team grid and the closer as four text slides; three tables in a row are a `table` run.
  - `SEMANTIC_RHYTHM_SECTIONING` fires above 12 body slides (was 10) and never when `meta.chrome.tracker` is explicitly `false`.
  - `SEMANTIC_RHYTHM_DENSITY`: the message names the run and the place to break it; `evidence.run` lists the run and `evidence.insert_before` is the JSON Pointer of the slide to insert a divider or a lighter slide in front of.
  - `analyze_deck_rhythm`: every recommendation names a slide (`slide_index` is never -1). `missing_sections` starts at 13 content slides, points at the first slide of the argument ("the first divider before slide N") and is not given for a deck that declines the tracker (`chrome.tracker: false` on a raw presentation, `meta.chrome.tracker: false` on a DeckSpec `deck_id`); `bullets_heavy` and `motif_dominant` point at the first slide they list; `underfilled_cells` points at the slide with the most underfilled cells, lists the others, and does not recommend the pattern that slide already uses.
  - `aggregates.density_distribution` counts text cells only: a cell holding a table, chart, image or diagram is no longer an underfilled cell (a chart beside a table was "100% of cells (2/2) are underfilled").
  - Versioned by the 4.167.0 entry above.

- **2026-10-05 — Revisions follow the rendered slides; a spec sent again keeps its `deck_id` (`go-slide-creator-o477e`, `go-slide-creator-235j3`).**
  - `render_deck_spec` `changed_slides` / `slide_changes`: a slide whose rendered parts (slide, layout, master, theme, media) are identical to the last rendered revision is no longer listed as `edited` or `restyled`. A `meta.chrome` footer edit lists the slides that print the footer, not the cover. Validate-only calls and decks with continued pages classify from the spec as before.
  - `render_deck_thumbnails` with `known_hashes`: an `unchanged: true` entry carries `path` beside `index`, `id` and `content_hash` (image-content mode; the legacy envelope keeps `path` when the image had one).
  - A `spec` sent to `validate_deck_spec` / `render_deck_spec` / `explain_deck_spec` continues the stored deck with the same bound template and `meta.title` whose slide ids it carries (every slide has an `id`; at least half of the larger id set is shared): same `deck_id`, next `revision`, history note `spec sent again`. `fork: true` with a spec starts a new `deck_id`.
  - Thumbnail identity: a slide on a layout other than the first slide's was keyed without the master and theme, so one deck rendered on two templates could be handed the first template's cached image. Master-to-layout relationships are no longer followed; every slide's key changes once, so the on-disk thumbnail store misses once.
  - Versioned by the 4.167.0 entry above.

- **2026-10-05 — Schema 4.166.0 · agent journey wave 3: split and complex layouts (epic `go-slide-creator-ls0i5`).**
  - Tables: rows that overflow the frame at the 0.4in floor are set at the compact pitch (line height + insets, ~0.3in at 12pt) before any row is hidden; `table_rows_truncated` keeps the rows the compact pitch affords. `TDRMaxRows` is 10 logical rows (header included) on the raw path (`density_exceeded`), the DeckSpec `table` (`SEMANTIC_DENSITY`) and `table_density_guide.limits.max_rows`; a comma list of 3+ items counts as extra rows only in a cell of 48+ characters (`go-slide-creator-plg7r`).
  - Charts: non-negative bar, line, area and waterfall charts start their axis at zero; `data.y_min` / `data.y_max` zoom deliberately (validated: `y_min < y_max`, never above the lowest bar / running total); a `y_min` that hides more than half of the smallest bar is `chart.axis_not_zero` (info). A zoomed chart keeps its axis instead of the labelled no-axis layout (`go-slide-creator-929jm`).
  - DeckSpec kinds: `roadmap` takes `parallel_tracks` (0–4, ≤90 chars; alias `workstreams`) and `parallel_label`, with a fixed budget table (phases 3–6, name ≤40, date_label ≤30, description ≤160 with its items, milestone ≤60) reported as `SEMANTIC_PATTERN_DEGRADED` per field; `comparison` takes `connectors`, `highlight_column` (`left` / `right` / a header) and `highlight_row` (two-column only; unresolved → `SEMANTIC_REFERENCE_UNRESOLVED`, both → `SEMANTIC_FIELD_TYPE`, on 3+ columns → `SEMANTIC_PATTERN_NOT_AVAILABLE`); `image_case` takes `image_width_pct` (30–60, default 45). An unknown region kind lists the region kinds in `details.available` and names the waterfall chart region for a bridge (`go-slide-creator-ptazs`).
  - `recommend_visual`: beside / next to / remaining-third intents return the `regions` kind first with a `compose` form below it (bridge beside text = waterfall chart region + text region); status boards (status / RAG / limit / breached) rank `table-highlight` (`option_matrix`, `rag` scale); one-finding slides rank `labeled-rows`; a share split summing to ~100% gates to pie / donut / stacked bar; gauge is gated out of tiered stacks; a `candidates` shortlist is scored like the open ranking; card-grid's `data_contract` is correct (`go-slide-creator-ux1fl`).
  - `plan_deck` `format:"deckspec"` routes the slides a brief names on the kind vocabulary before the narrative-role defaults (bridge, image_case, table, team, matrix_2x2, decision / option_matrix, roadmap, architecture, kpi_snapshot, regions, comparison, process; one closer), fills each kind's structured fields from the brief's sentences, derives the deck name for the cover and never ellipsises a title; the four journey briefs fell from 13–28 unplaced facts to 0–4. Response shape unchanged (`go-slide-creator-xbwlt`).
  - MCP profiles: `show_pattern` joins the default `deckspec` profile (13 tools); `render_deck_spec`'s `deck_id` argument points at `validate_deck_spec {deck_id, read:"spec"}` for the stored spec; `get_started` names `fields:[compositions]` (`go-slide-creator-cb339`). The `--tools all` list budget is 145 KiB for the new schema properties.
  - Docs: `docs/wiki/` (hub, MCP journey, storyline, split and complex layouts, visual vocabulary, quality and review, troubleshooting, four domain playbooks) with validated YAML blocks, and four playbook decks under `examples/semantic/playbooks/` covered by `TestBundledSemanticExamplesValidateClean`. Journey personas `f`–`i` and the wave's evidence under `tests/quality/results/agent-journey-20261005/`.
  - The schema fingerprint is unchanged (`a0e913951243f827`).

- **2026-10-05 — Schema 4.165.0 · example schemas and missing image readiness (`go-slide-creator-k2ol9`, `go-slide-creator-5qwd5`).**
  - Table `totals_row` is boolean; agenda selection fields accept integer or title. Real JSON Schema validation covers every bundled example in full and compact forms. Invalid totals strings receive field diagnostics; fractional agenda positions no longer truncate.
  - Labelled image placeholders remain drafts: `SEMANTIC_IMAGE_MISSING` blocks readiness and publication even with strictness off. The image_case catalogue explains its missing asset; the contract accepts the compiler’s `placeholder`, `photo`, and `screenshot` aliases and string/object image forms. Warn/off rendering still produces a draft artifact; supply the picture or choose a text-only kind for delivery.
  - Embedded MCP schemas share identical alias constraints to stay within the existing tools/list size budget. Preview manifests refresh source provenance for diagnostic help text changes in the renderer import set; image bytes, image hashes and recipes are unchanged.
  - The schema fingerprint is unchanged (`a0e913951243f827`); these DeckSpec contracts lie outside its hashed field set.

- **2026-10-04 — Schema 4.164.0 · degrade `from` names one pattern; CI runs every test in full somewhere (label `followup5-20261004`).**
  - One version for the dated bullets below this one down to the 4.163.0
    entry. Agent-visible: `fix.params.from` on a degraded `pillars`,
    `kpi_snapshot` or `quote` slide is one registered pattern name. The rest
    is test and CI work (duration-balanced race shards, the coverage
    threshold step, full matrices in the corpus job). The schema fingerprint
    is unchanged (`a0e913951243f827`).

- **2026-10-04 — `SEMANTIC_PATTERN_DEGRADED`: `from` is always one pattern name (`go-slide-creator-vag44`, `-wfvyo`; test scope `-c9w86`).**
  - `fix.params.from` (DeckSpec: `remediation.primary.params.from` /
    `recommended_edit.params.from`) named a family or a pair on three kinds:
    `strategy-house/stylish-panels` on `pillars`, `pull-quote/quote-cluster`
    on `quote`, `kpi-Nup` on `kpi_snapshot`. It is now the one pattern whose
    budget the slide missed: `strategy-house` when a pillars payload carries
    any part of the house frame (`objective`, `foundation`, `beam`,
    `roof_badges`) and `stylish-panels` otherwise; `pull-quote` for one quote
    and `quote-cluster` for several; `kpi-<n>up` for the KPI count, clamped
    to the 2–6 the family draws (seven KPIs name `kpi-6up`). Messages are
    unchanged.
  - No finding changed on `roadmap`: `phase-roadmap` is the kind's own
    composition (a value of its `pattern` field), as `arch-stack` is the
    architecture's. The advice scan now holds every registered pattern name
    to that rule — a pattern may be named on a slide only when the slide's
    kind takes it — instead of refusing two names on every kind.

- **2026-10-04 — Schema 4.163.0 · one verdict, authored finding paths, flow and sizing fixes (labels `followup3-20261004`, `followup4-20261004`).**
  - One version for the dated bullets below this one down to the 4.162.0
    entry (74 beads). Headlines: `validate`, `generate --dry-run`, `generate`
    and `generate_presentation` give one verdict with the same code and path,
    and generation refuses before a file is written; every raw finding
    `path` is a JSON Pointer into the authored deck (tables, defaults,
    `split_slide`, `structure`, compose, pattern values) with `slide_number`
    and `debug.locator`; constrained design mode refuses raw hex wherever a
    colour is written; shape `flip_h` and two-row mixed flows; KPI values at
    their fitted size; `OVERTALL_FLOW_LANE` retired. The schema fingerprint
    advances (`e62605a0f9ee3236` → `a0e913951243f827`).

- **2026-10-04 — Constrained design mode: one rule for a raw hex colour wherever it sits (`go-slide-creator-gpbjx`; found on the way: `-iygkm`, `-a30xd`, `-d6bhh`, `-gt7z1`, `-9e19z`).**
  - **Now refused** with `design_mode_violation` (error, fix
    `use_semantic_color`) in the default `design_mode: "constrained"`, on
    `validate`, `validate_input`, `generate`, `generate -dry-run`,
    `generate_presentation` and DeckSpec `raw_json2pptx` slides — each was
    accepted before while the same value one position over was refused:
    - a placeholder table's `style.header_background` and
      `rows[r][c].conditional.fill`
      (`/slides/N/content/M/table_value/style/header_background`,
      `…/table_value/rows/r/c/conditional/fill`), as a grid-cell table's
      already were; a hex `defaults.table_style.header_background` adopted by a
      placeholder table (`/defaults/table_style/header_background`, once);
    - the legacy `value` key of a table, chart or diagram
      (`/slides/N/content/M/value/style/…`, `…/value/rows/r/c/conditional/fill`);
    - cells of a nested sub-grid (`…/cells/C/grid/rows/R/cells/C/…`: shape
      fill / line / text colour and size, table, diagram, icon, accent bar);
    - a `composite` cell (`…/composite/text/fill`,
      `…/composite/sub_diagram/style/colors/i`);
    - a pattern nested in a grid cell (`…/cells/C/pattern/overrides/<key>`);
    - a `compose` diagram segment and a nested `compose` envelope
      (`/slides/N/compose/segments/S/diagram/style/colors/i`,
      `…/segments/S/compose/segments/T/pattern/overrides/<key>`).
  - Use a scheme colour, or set `design_mode: "free"` when the raw values are
    deliberate. A nested grid inside a `source: "pattern:<name>"` expansion
    keeps the expander's font sizes. The rule is stated in
    `docs/STYLE_DEFAULTS.md` ("Colours in constrained design mode").

- **2026-10-04 — A raw-deck finding names the deck the author sent, also where the engine expands it (`go-slide-creator-9564b`, `-2v8me`, `-o45pn`; found on the way: `-oddtr`, `-owdgn`, `-i8nwl`, `-3znh9`, `-8nah2`, `-tfnk7`).**
  - **Paths changed** on `validate` / `validate_input`, `generate`,
    `generate -dry-run`, `generate_presentation`, `preflight`,
    `preview_presentation_plan`, `apply_deck_patch`, `repair_slide` and
    `repair_slides_batch` (the envelope's `evidence.path` and
    `fit_findings[].path`; codes, severities and verdicts are unchanged):
    - a deck with a `split_slide` entry: a finding on one of its pages is at
      the envelope's base (`/slides/1/base/content/0`, was `/slides/2/content/0`),
      a table row at its row in the authored table
      (`/slides/1/base/content/1/table_value/rows/6/1` for row 0 of page 3 of
      pages of three), and a slide after the envelope at the entry the author
      wrote (`/slides/2`, was `/slides/4`). A finding every page repeats is
      reported once;
    - a deck authored with `structure`: `/structure/cover/…`,
      `/structure/closing/…`, `/structure/sections/0/slides/0/content/1`
      (was `/slides/3/content/1`, in a deck with no `slides`); a divider's
      title is `/structure/sections/0/title`, the generated agenda
      `/structure/auto_agenda`;
    - a cell of the grid a pattern expands to
      (`/slides/N/pattern/rows/R/cells/C/…`) is the pattern value the cell
      shows (`/slides/N/pattern/values/2/small`, `/slides/N/pattern/values/2`),
      or `/slides/N/pattern` when no one value is behind it;
    - the grid a `compose` slide expands to (`/slides/N/shape_grid/…`) is the
      envelope: `/slides/N/compose`, `/slides/N/compose/segments/1`,
      `…/segments/1/pattern/values/steps/0/label`, `…/segments/1/diagram`,
      `…/segments/1/compose/segments/0/…`, `/slides/N/compose/banner`,
      `/slides/N/compose/callout`;
    - `/slides/N/chrome` is `/slides/N`;
    - `/slides/N/rendered_shapes/ID/paragraphs/P` is the grid cell or pattern
      value that wrote the shape, else `/slides/N`;
    - a pattern fault inside a `compose` segment was at
      `/slides/N/compose/values/…`, which no deck has; it is at
      `/slides/N/compose/segments/K/pattern/values/…` (`-oddtr`).
  - **New on every raw finding**: `slide_number` (1-based number of the
    rendered slide; `where.slide` is the same slide, 0-based) and, when the
    engine's own path differs from `path`, `debug.locator`. Both are on the
    envelope's findings and on `fit_findings[]`.
  - **Tool arguments**: `repair_slide.slide_index`,
    `render_slide_image.slide_index`, `slide_indices` and
    `next_tool_call.args_template.slide_index` count rendered slides
    (`slide_number - 1`), as before. `repair_slide` / `repair_slides_batch`
    `params.path` / `params.cell_path` and the findings given to
    `propose_repairs` accept the authored pointer and the engine's locator;
    `reduce_cell_text` takes a pattern value's pointer as `cell_path`.
  - **Fixed on the way**: `DATA_WITHOUT_SOURCE` no longer fires on pages 2+ of
    a `split_slide` whose base cites a source (`-owdgn`); `generate --partial`
    reported the slides after a dropped one at the wrong index (`-i8nwl`);
    unknown keys inside `structure` (the block, cover / closing, a section, a
    section's slides) were not reported (`-3znh9`); `validate --fit-report` in
    its human format reported no issues for a `structure` deck and now lists
    the findings the JSON format does, each under its rendered slide number
    at its authored path (`-8nah2`); `repair_slide`, `repair_slides_batch` and
    `propose_repairs` refused a `structure` deck (`REQUIRED` at `/slides`) and
    now edit the slides it renders, returning the expanded deck without the
    block (`-tfnk7`).
- **2026-10-04 — Every raw-deck finding path is a JSON Pointer into the authored deck (`go-slide-creator-7fshg`; found on the way: `-yhi2e`, `-pcjob`, `-cwuey`, `-45t9x`, `-gk5q7`, `-wj70r`, `-dln5i`, `-3sm9n`, `-wpg2p`).**
  - **Paths changed** on `validate` / `validate_input`, `generate`,
    `generate -dry-run`, `generate_presentation` and `preflight` (codes,
    severities and verdicts are unchanged unless listed below):
    - tables: `/slides/N/content/M.rows`, `.style.style_id`,
      `.rows[r][c].conditional.rule|threshold|fill` and `…/cells/C/table.rows`
      are now `/slides/N/content/M/table_value/rows`,
      `…/table_value/style/style_id`,
      `…/table_value/rows/r/c/conditional/rule` and `…/cells/C/table/rows`;
      table cell `fit_overflow` is at `…/table_value/headers/h` and
      `…/table_value/rows/r/c` (was `…/content/M/headers/h`, `…/content/M/rows/r/c`);
    - deck-level fields: `template`, `template_path`, `slides`, `structure`,
      `grid`, `viewing_mode` / `design_mode` / `accent_strategy` / `type_scale`,
      `theme_override/…` and an unknown top-level key are now `/template`,
      `/slides`, … (`chrome.page_numbers/key` is `/chrome/page_numbers/key`).
      A tool's own argument keeps its name (`base_dir`, `deck_id`, the
      `template` override of `validate_input`);
    - `design_mode_violation`: `shape_grid.rows[0].cells[0].shape.fill`,
      `…/content/M.chart_value.style.background` and `pattern.overrides.key`
      are now `/slides/N/shape_grid/rows/0/cells/0/shape/fill`,
      `/slides/N/content/M/chart_value/style/background` and
      `/slides/N/pattern/overrides/key`
      (`/slides/N/compose/segments/K/pattern/overrides/key` in a segment);
    - `no_emoji_violation`, `UNSUPPORTED_INLINE_MARKUP`,
      `unresolved_placeholder`, `ICON_BUNDLED_NAME_UNKNOWN` and
      `CUSTOM_COLOR_DROPPED`: `slides[N].content[M].text_value` is now
      `/slides/N/content/M/text_value` (the same in `fix.params.path`);
    - `max_length` is at the block's `text_value` (was `…/text`); a value
      parse error is at the field the author wrote (`…/value` for the legacy
      form) and, for an unknown content type, at the block;
    - a fault in a value a table or cell took from `defaults` is reported
      once at `/defaults/table_style/style_id`,
      `/defaults/table_style/header_background` or `/defaults/cell_style/fill`
      instead of at every table or cell that adopted it.
  - **Now rejected**: a `shape_grid` cell table with an unknown conditional
    `rule`, an unusable `threshold` or an invalid conditional `fill`
    (`INVALID_PARAMETER`, as for a placeholder table; it rendered without the
    fill); a DeckSpec whose compiled text carries emoji
    (`no_emoji_violation`, as on every raw surface — a `raw_json2pptx` slide
    reports it at `/slides/N/slide/content/M/text_value`).
  - **Now reported**: an unknown key inside `defaults.table_style` /
    `defaults.cell_style` (`unknown_key`); `design_mode_violation` on a
    DeckSpec raw slide carries its path (`/slides/N/slide/shape_grid/…`, was
    empty). `UNSUPPORTED_INLINE_MARKUP` on a pattern slide is reported once,
    at the pattern value.
  - `docs/PATH_GRAMMAR.md` states the rule and lists the three forms that
    name something the deck does not contain (a field to add, a cell of an
    expanded pattern / compose grid, a render-time object).

- **2026-10-04 — Generation's own refusals are part of the one verdict; one pattern decoder (`go-slide-creator-ni65k`, `-iqknz`; found on the way: `-bg2fc`, `-mnbmz`, `-dkr5x`, `-gh929`, `-pebyi`, `-upmqu`, `-brojn`).**
  - **Now rejected by `validate` / `validate_input`, `generate -dry-run` and
    `preflight`** (with or without the fit report; generation always refused
    or dropped them): a content block the slide would drop — a second text
    block, or a second chart / table / image, for one placeholder; a block
    that reaches an occupied placeholder through a fallback
    (`CONTENT_DROPPED` at `/slides/N/content/M`); bullets, text or table rows
    the placeholder cannot hold (`text_trimmed`, `table_rows_truncated`,
    `TEXT_BELOW_READABLE_MIN` at the block); grid text below its readable
    floor. Validation runs generation with nothing written and reports what
    it refuses, so a deck that validates is one `generate` writes.
  - **`generate` / `generate_presentation` refuse a hard `CONTENT_DROPPED`
    before writing a file** under `output_validation: "strict"` (the
    default): exit 1 / an error result whose findings are the dropped blocks,
    and no `.pptx`. They used to write the deck without the block and answer
    `success: false`. `warn` / `off` and `--partial` still write it.
  - **`generate` failure findings.** A generation refusal for lost or
    unreadable text is the located finding alone (`text_trimmed` at
    `/slides/N/content/M`); the CLI report used to add a second
    `GENERATION_FAILED` finding with the same message.
  - **`wrong_pattern` path.** Reported at `/slides/N/pattern/name` (was
    `/slides/N/pattern/values/pattern`, which the deck does not have).
  - **DeckSpec `raw_json2pptx` slides.** The static check reads a pattern
    block with the renderer's decoder, so its findings have the raw surfaces'
    codes and fields: `pattern: {name: "kpi-3up", values: "nope"}` is
    `invalid_shape` at `/slides/N/slide/pattern/values` (was `PATTERN_ERROR`
    at `/slides/N/slide/pattern`), an unknown name `UNKNOWN_PATTERN` at
    `…/pattern/name`, and a pattern in a grid cell is reported at the cell
    (was at the slide). An enum value outside its set (`transition`,
    `build`, `transition_speed`, `slide_type`, `background.fit`,
    `image_value.fit`) is `UNKNOWN_ENUM` at the field from validate and
    render (the deck used to render with the value ignored). An asset that
    does not resolve is reported at the field naming it and blocks
    (`IMAGE_PATH` at `/slides/N/slide/content/M/image_value/path`; `semantic
    validate` / `semantic render` answered `GENERATION_FAILED` with no path,
    the MCP tools an error finding at the slide marked non-blocking).

- **2026-10-04 — One structural verdict for a raw deck (`go-slide-creator-9k5fh`; found on the way: `-1ygwt`, `-xjff4`, `-duypl`, `-6ihc1`, `-084hb`, `-yie0c`, `-c8335`, `-p97m1`).**
  `validate` / `validate_input`, `generate -dry-run`, `preflight`, `generate`
  / `generate_presentation`, `render-slide-from-json` and the DeckSpec
  validate and render paths now give one verdict for a deck, with the same
  finding codes at the same paths (see docs/AGENT_DIAGNOSTICS.md §3).
  - **Now rejected by `validate` and `generate -dry-run`** (generation always
    refused them): a slide with more than one of `pattern` / `compose` /
    `shape_grid` (`INVALID_SLIDE` at `/slides/N`); an overlay with an unknown
    or missing `kind`, a missing end, or an `anchor_cell` that is not in the
    grid (`INVALID_SLIDE` at `/slides/N/overlays/K`); a chart or diagram with
    no `type` (`INVALID_SLIDE` at `/slides/N/content/M`); a link with no
    target or two, a URL that is not http(s), a slide number outside the
    deck, or a link on a chart / table / image (`INVALID_SLIDE` at
    `/slides/N/content/M/link`, `/slides/N/source_link`,
    `/slides/N/shape_grid`, `/slides/N/overlays`); a deck-level `grid` out of
    range (`INVALID_GRID` at `grid`); a layout that cannot host the slide's
    pattern (`INVALID_SLIDE` at `/slides/N/layout_id`); a conversion refusal
    that is a fit verdict (dropped table rows, a region too small for its
    native diagram or pattern), as that fit finding with error severity.
  - **Now refused by `generate` / `generate_presentation`** (validation
    always rejected them): a content item with no `placeholder_id`
    (`required`); a `placeholder_id` its explicit layout does not have
    (`placeholder_not_found`); a chart or diagram that cannot render
    (`diagram_render_failed`, refused before a file is written —
    `generate_presentation` used to return a deck with a "Data unavailable"
    box). `--partial` still renders what it can.
  - **`generate` failure findings.** The envelope lists the findings
    `validate` reports, each with `evidence.path`: no template `REQUIRED` at
    `template` (was `MISSING_PARAMETER`), no slides `REQUIRED` at `slides`
    (was `VALIDATION_FAILED`), `structure` with `slides`
    `STRUCTURE_AND_SLIDES` at `structure` (was `AMBIGUOUS_INPUT`), per-field
    `UNKNOWN_ENUM` / `design_mode_violation` / `no_emoji_violation` /
    `IMAGE_PATH` / `ICON_BUNDLED_NAME_UNKNOWN` findings (were one
    `UNKNOWN_ENUM` / `VALIDATION_FAILED` / `GENERATION_FAILED` with the joined
    message), `TEMPLATE_NOT_FOUND` with path `template`, a bad
    `template_path` as `FILE_NOT_FOUND` / `INVALID_PARAMETER` / `INVALID_PATH`
    at `template_path`. `error` and the exit code are unchanged.
    `generate_presentation` reports a bad deck-level `grid` with path `grid`.
  - **`generate -dry-run`** checks design mode, the no-emoji policy,
    `template` + `template_path`, and relative icon / image paths; expands a
    `structure` block; and accepts `template_path` (it answered `REQUIRED:
    template is required`).
  - **CLI `validate`** resolves a deck's `template_path` against the deck
    file's directory with no `base_dir` containment, as `generate` does (it
    answered `INVALID_PATH` for a path outside the deck directory).
  - **DeckSpec.** A `raw_json2pptx` slide's structural fault is reported with
    the raw code at the field inside the raw slide
    (`INVALID_SLIDE` at `/slides/N/slide/overlays/0`, `required` at
    `/slides/N/slide/content/M`) instead of `GENERATION_FAILED` at the slide;
    a raw slide's pattern fault with no field detail is `PATTERN_ERROR`
    (was `INVALID_SLIDE`).

- **2026-10-04 — Plan, explain, get_started and CLI error surfaces (`go-slide-creator-lxs0v`, `-7kh6y`, `-u1c9c`, `-px402`; found on the way: `-fc0y0`, `-fadci`, `-aua78`, `-n9aij`, `-xx9mz`, `-yosf5`).**
  - **Raw `plan_deck` charts a labelled series.** A metric written out as
    three or more values (`Headcount by site: 120, 85 and 40`, or
    `120, 85, 40`) routes to `chart-insights-split` in the raw plan however
    few other numbers the brief has, as `format: "deckspec"` already routed
    it to `chart_insight`; it used to land on `kpi-5up`. With no pattern
    matching a statement, the evidence fallback is `card-grid`, then
    `labeled-rows`, not the first shape-bearing name in registry order
    (`arch-stack`).
  - **`explain_deck_spec` / `semantic explain` with no template to name**
    add `warnings[]` (stderr on the CLI): `no template: the spec pins none,
    this call names none and meta.archetype is unset, so there is no default
    to name; …`. With an archetype, `template` is its default, as before. A
    render in that state fails with `TEMPLATE_NOT_FOUND` reading `no
    template: the spec pins none (meta.template), the call names none and
    meta.archetype is unset, so there is no default; set meta.template or
    pass template` (it read `template "" is unavailable: invalid template
    name: template name is required: template name not found`).
  - **Template-override warning.** One sentence, one source
    (`semantic.TemplateOverrideWarning`): `template argument "X" overrides
    meta.template "Y" for this call only: the spec still pins "Y"; to keep
    "X", set meta.template to it`. Only the MCP tools append ` (patch
    [{"op":"replace","path":"/meta/template","value":"X"}])`; the HTTP
    compile and render endpoints and the CLI no longer carry the patch hint.
  - **`get_started` thumbnails steps, both profiles.** The brief step names
    `larger_render` and the re-render's `known_hashes`; the `revise` step
    says to send `render_deck_spec`'s `next_tool_call` as given and its
    `args_template` is `{pptx_path, known_hashes}` (it showed
    `slide_indices`). The raw profile drops two notes that repeated a step.
  - **`validate-output --format json`** answers with the shared finding
    envelope `{schema_version, tool, subcommand: "validate-output", ok,
    summary, findings[]}` and the per-file results beside it as `files[]`
    (`{file_path, is_valid, findings, error}`). Each output finding is an
    envelope finding (blocking = error) with `evidence.file_path`, `part`,
    `phase`, `validator`, `scope`; an unreadable file is a `FILE_NOT_FOUND`
    (or `VALIDATION_FAILED`) finding naming it. The deprecated `--json`
    alone still prints the bare array.
  - **Deck-content errors carry their code from where they are built**
    (`json_mode.go`, `overlays.go`, `pattern_resolve.go`), so no CLI command
    reports them as `INTERNAL`: `INVALID_SLIDE` (slide content, overlays,
    layout), `PATTERN_ERROR` (a pattern block that cannot be expanded),
    `INVALID_GRID`, `AMBIGUOUS_INPUT` (`template` with `template_path`,
    `structure` with `slides`), `INVALID_KEY` (`--strict-unknown-keys`),
    `UNKNOWN_ENUM`, `VALIDATION_FAILED` (no slides, design-mode and no-emoji
    violations), `URL_RESOLVER_INIT`, `OUTPUT_VALIDATION_ERROR`. `generate`'s
    `findings[0]` is that code; `GENERATION_FAILED` remains for what only
    generation knows. A pattern's located input findings reach the CLI
    envelope one per field (`patterns expand` reported them joined as one
    `INTERNAL`).
  - **CLI JSON mode survives an early failure.** A `--format json` (or a
    command's boolean `--json`) the flag parser never reached — `patterns
    list --bogus --format json` — and a group's unknown subcommand —
    `tables density --format json` — now put the `INVALID_PARAMETER`
    envelope on stdout. `audit-palette` failures print the envelope too.
  - **CLI refuses what the MCP schema refuses:** `shape-catalog --category
    <unknown>` is `INVALID_PARAMETER` (it printed an empty catalogue, exit
    0); `semantic kinds --template <unknown>` without a kind and `skill-info
    --template <unknown>` are `TEMPLATE_NOT_FOUND` (exit 0 before).
  - **`render_slide_image_from_json` / `render-slide-from-json` served from
    the cache** answer in the shape of a fresh render (image block, `path`);
    the cached answer was the bare image with `png_base64` inline, and the
    CLI failed on it with `INTERNAL` until `--force`.

- **2026-10-04 — Validate expands patterns with the template metadata generation uses; DeckSpec render reports an unpredicted contrast swap; generation no longer rewrites its input (`go-slide-creator-sw78d`, `go-slide-creator-8jp05`).**
  - Validate-time pattern expansion (slide `pattern`, `compose`, nested cell
    patterns) and generation build their expansion context in one place and
    carry the same template metadata (`semantic_accents`, `surface_tints`,
    `grid`) and both theme fonts. The metadata is attached to the parsed
    theme, so `repair_slide`, `apply_patch`, `score_deck` and preview — which
    parse only the theme — expand a `semantic_accent` pattern in the colour
    generation paints it.
  - Generation sizes a pattern's heading-font text (the `agenda` and
    `next-steps` numerals) in the template's title font, as validate already
    did. On a template whose title and body fonts differ (forest-green) those
    two patterns lay out as validate predicted them; other output is
    unchanged.
  - `validate`, `validate_input` and the repair tools apply the deck's
    `theme_override` before predicting: `contrast_predicted` is judged
    against the colours the deck renders in.
  - `render_deck_spec` / `semantic render` / the HTTP semantic render report
    `contrast_autofixed` for a colour swap generation made that no
    `contrast_predicted` finding forecast, at the same `semantic_path` form. A
    forecast swap is still reported once, as `contrast_predicted`.
  - Generation expands nested cell patterns on a copy: a parsed deck
    generated twice yields the same slides and is left unchanged.
  - `preview_presentation_plan` / `preview_slide_wireframe` report a pattern
    or compose slide's fit findings at `/slides/N/pattern/…` (as validate
    does), not at a `/slides/N/shape_grid/…` path the deck does not have.

- **2026-10-04 — process-flow arrows, mirrored steps and the flow findings (`go-slide-creator-fx48s`, `-yniru`, `-0l7dr`, `-d6wvb`, `-1dfv6`, `-r684y`, `-d0g2j`).**
  - **New shape field `flip_h`** (boolean, `shape_grid` cell `shape` and
    `defaults.cell_style`): mirrors the outline left to right through
    `a:xfrm flipH`; the text stays upright. The schema fingerprint changes.
  - **`process-flow` / `process-flow-compact` `type: "arrow"` steps render
    their label at the flow's type size.** The step is a block arrow (shaft
    70% of the height) whose row is sized so the shaft holds the label; it
    used to be shrunk to about 3pt on every template. A `rightArrow` /
    `leftArrow` with text in any grid is now measured in its shaft.
  - **A `process-flow` that mixes chevrons / arrows with plain steps bends
    onto two rows like a plain one** — by default from 7 steps (it stayed on
    one row), and with `overrides.rows: 2` wherever the pointed steps sit.
    The returning row's chevrons / arrows are mirrored to point left. The
    `out_of_range` refusal at `steps[i].type` for a pointed step at the turn
    or on the returning row is gone. `overrides.rows: 1` keeps one row.
  - **Grid connectors meet chevrons and arrows on their outline**: the tip,
    the bottom of a chevron's notch, the middle of the top / bottom edge. A
    connector leaving a chevron or arrow was written 15% of the shape's
    width past the tip (a stub, or a backwards arrow at three steps, in
    PowerPoint), and a drop from one bent to the preset's off-centre site.
  - **`OVERTALL_FLOW_LANE` is retired.** No timeline renders the stretched
    lane it described; see docs/FIT_FINDINGS.md. `timeline-horizontal` dots
    keep their size under `max_height_pct` / `bounds` (they grew with the
    stretched row).
  - **`SPARSE_SINGLE_ROW_FLOW` on a DeckSpec `process` or `timeline` slide
    names the kind's fields** (`pattern`, `description`, `body`, `regions`)
    instead of `numbered-step-strip` / `process-grid-2row` / `compose`, and
    its remediation is `add_detail_or_merge`.

- **2026-10-04 — Sizing truth: fitted sizes are written, the renderer's re-fits are read back (`go-slide-creator-a5ogo`, `-217cd`, `-am8kr`, `-bhbtk`, `-ip7ll`, `-3hxu6`, `-alcw7`, `-69ums`, `-5uqfo`).**
  - **A kpi-Nup value is written at the size it was fitted to, 16pt at the
    least.** The value paragraph of the expanded grid carries `"figure": true`
    (new, optional, on a `shape_grid` text paragraph): from 16pt up it is
    written as measured instead of settling onto the type scale, which set a
    16–17pt value in 14pt over its 12pt caption. A row with a value that does
    not fit one line even at 16pt is written at 14pt, and its `BODY_TOO_LONG`
    message now reads "cannot fit on one line at the 16pt minimum in a
    106pt-wide card, which holds about 9 characters like these, so the row's
    values are written at 14pt — …" (was "at the 16pt effective size").
    The mark also holds for a value with no digit:
    `Unlimited` beside `EUR 48.2M` was written at 18pt against 26pt. An
    authored grid may set `figure` on a paragraph of its own; unmarked text is
    unchanged.
  - **A cell with no same-size sibling no longer stores an autofit scale.**
    Its shrink is written into its text sizes, as a row's shared shrink is
    (a lone 24pt label in a 27pt box is written at 22.08pt, not at 24pt with
    `fontScale="92000"`). Text the shrink would take under 12pt keeps the
    stored scale, and **`fit_overflow` now also comes at action `info`** on a
    `shape_grid` cell to say so: one per slide, `fix.kind` `reduce_cell_text`
    with `cell_path`, `max_chars`, `cells`, `font_scale`, `written_pt`,
    `fitted_pt`. It blocks nothing.
  - **`SLIDE_UNDERUSED` counts four more patterns' open text by column
    slot**, like the other open-column patterns: `value-chain` descriptions,
    `timeline-horizontal` dates and descriptions, `driver-tree` annotations
    and the `image-text-split` text column. Their exemplars sat 0.3–2 points
    over the threshold (value-chain 0.1 under on a local Arial template);
    thresholds are unchanged, and the bare forms still report.
  - Rendering only: a clamped one-line box is written with a margin that
    leaves 1.3 em for its line (was 1.2 em), so LibreOffice no longer tightens
    the line spacing of waterfall value labels, metric-list values, legend
    and axis-end labels and chart captions; caps tracking and heading
    balancing measure the shape's text rectangle in the template face, peer
    caps labels of one size are tracked together, and the paragraphs after a
    balanced heading state `marL` / `marR` so LibreOffice does not carry the
    heading's margin into them.
  - CI: the `render-integration` job round-trips the exemplar decks through
    LibreOffice and fails when a shape comes back font-shrunk
    (`TestRenderTruthExemplars`, see docs/TESTING.md).

- **2026-10-04 — Schema 4.162.0 · second round of follow-ups (label `followup2-20261004`).**
  - One version for the dated bullets below this one down to the 4.161.0
    entry (21 beads): template-face text measuring and shared sibling
    sizes, canvas-scaled `regions`, swimlane sizing, per-count KPI value
    budgets, raw pattern warnings at the value, `contrast_autofixed` at the
    authored element, `known_hashes` prefilled in `next_tool_call`,
    `larger_render`, typed CLI errors, CLI slide ids, 1-based "slide N"
    everywhere. The schema fingerprint is unchanged (`e62605a0f9ee3236`).

- **2026-10-04 — DeckSpec messages, revisions and the HTTP semantic endpoints (`go-slide-creator-kc3h1`, `-rep2b`, `-075py`, `-jrrp4`, `-oqu4a`, `-njok5`).**
  - **`SEMANTIC_PATTERN_NOT_AVAILABLE` for a listed composition the payload
    cannot take is one sentence**: `pattern "process-flow" does not fit this
    "process" payload: step 1 reads 87 characters with its description; a flow
    box holds 80 (…), so the override is ignored and the slide compiles to
    pattern numbered-step-strip; this payload takes: pattern
    numbered-step-strip`. Without a measured reason it reads `…: its content
    compiles to pattern pull-quote even with the override, so the override is
    ignored; this payload takes: …`. Code, path, severity and the `use_one_of`
    fix are unchanged; the message for an override the kind does not list is
    unchanged.
  - **`plan_deck` charts a list written `120, 85 and 40`.** A list whose last
    value is joined by "and" without a comma is a series and reaches the
    `evidence` slot (it was one fact, routed as a plain metric). Two values
    (`85 and 40`) are still a pair. "and" / "or" are never read as a number's
    unit, so `85 and` is not a bare number.
  - **One wording for a template override.** `POST /api/v1/semantic/compile`
    with `?template=` on a spec that pins another `meta.template` returns the
    warning MCP, the CLI and `POST /api/v1/semantic/render` return (`template
    argument "X" overrides meta.template "Y" for this call only: …`); it used
    to word its own (`… for this request only …`).
  - **`POST /api/v1/semantic/render` admits the `recommend_visual` sample
    screenshot**, as MCP and the CLI do: that one file, and only while its
    bytes are the ones the binary draws. A file beside it is still refused,
    with or without `ALLOWED_IMAGE_PATHS`.
  - **`explain_deck_spec` is read-only and says so.** Called with `template`
    on a `deck_id` that has no template (and a spec that pins none), it plans
    on that template, leaves the `deck_id` unbound and adds a `warnings[]`
    entry naming the calls that bind it (`validate_deck_spec` /
    `render_deck_spec` with `template`, or a `/meta/template` patch). The
    `template` argument's description says the same.
  - **A revision diff shows a template change made by a call's `template`
    argument.** Each stored revision records the template it was last
    validated or rendered on, and `read: "diff:A..B"` reads each side on its
    own (both sides used to be read on the handle's current template). The
    slides come back `restyled`, `changed_slides` lists them and `summary`
    ends `(template A → B)`. A revision's `history` row is classified the same
    way.
  - **One slide base in messages, completed.** "slide N" is the 1-based slide
    number; a 0-based value is "slide index N". `analyze_deck_rhythm`
    recommendation messages (and the `score_deck` composition diagnostics
    built from them) printed the 0-based `slide_index` as "slide N" (`slide 0
    argues from data …`, `at slide 3`, `slides 1, 2, 3`); they now print slide
    numbers, one more than the `slide_index` beside them. The 0-based values
    in `submit_visual_review` refusals, the unverifiable-image reason, a
    DeckSpec compile error and `json2pptx read` errors now say "slide index
    N". `generate -dry-run` and `validate` already followed the rule;
    `TestAgentVisibleMessagesFollowTheSlideIndexRule` scans their messages and
    the rhythm recommendations on a fixture.

- **2026-10-04 — Flow findings say what is rendered; mixed two-row flows draw their turn (`go-slide-creator-tm46l`, `go-slide-creator-r0csi`).**
  - `SPARSE_SINGLE_ROW_FLOW` no longer says the boxes "stretch to fill the
    slide" or offers `max_height_pct`: `process-flow` and the `dots` timeline
    size their row to its text, so the finding now reports what is drawn — one
    row of short cells as the slide's only content, most of the slide empty —
    and its remedies are a detail line per step (`numbered-step-strip`),
    `process-grid-2row` / `phase-roadmap`, or a second zone (`compose`). It is
    not raised for a `process-flow` on two rows (`overrides.rows: 2`). The
    code, action, `fix.kind` and `fix.params` are unchanged.
  - `FLOW_DIAMOND_NO_CONTENT` says "process-flow draws one path through its
    steps and no yes/no branches" where it said "a lone single-row flow".
  - `process-flow` with `overrides.rows: 2` and a mix of chevron / arrow and
    plain steps now bends like a plain flow (connector down from the first
    row's last step, second row right to left). A chevron or arrow at the
    turn or on the returning row is refused: `out_of_range` at
    `steps[i].type` with `use_one_of` `["step", "decision"]`. Such a flow used
    to wrap left to right with no connector between the rows.

- **2026-10-04 — KPI value budgets are stated per count and template (`go-slide-creator-6xgxm`).**
  - `list_slide_kinds` budgets: `kpi_snapshot` `kpis[].value` is now a
    `measured` budget (`max_lines: 1`): `max_chars` is the digits one card
    holds with the fewest KPIs and `note` lists the counts that hold fewer on
    that template ("11 with 5 KPIs, 9 with 6 KPIs"); without a template it is
    the tightest of the shipped ones. The 12-character `max_length` is
    unchanged and is a hard maximum.
  - The `kpi-5up` / `kpi-6up` `values` description and the `kpi_snapshot`
    `kpis` field description state those counts (11 and 9 on the narrowest
    shipped template).
  - Rendering: when a long value is fitted below 18pt, the caption and its
    delta / comparator lines are written at 12pt so the value (written at
    14pt bold) stays the larger line. They used to share 14pt.

- **2026-10-04 — Raw-deck pattern text warnings point at the value (`go-slide-creator-qu29q`).**
  - A pattern's `BODY_TOO_LONG` / `HEADLINE_TOO_LONG` / `TEXT_EXCEEDS_SHAPE`
    warning that names one value has that value's JSON Pointer as `path`
    (`/slides/N/pattern/values/2/big`, `/slides/N/pattern/values/steps/3/label`)
    instead of `/slides/N/pattern`, and when its sentence states a character
    budget it carries `fix: {kind: "rewrite_field", params: {path, max_chars,
    pattern}}`. DeckSpec findings are unchanged; `validate`, `generate` and
    the MCP preview agree.

- **2026-10-04 — A lone `so_what` beside a chart is set as a statement (`go-slide-creator-e0xvy`).**
  - `chart-insights-split` with a chart, a `so_what` and no insights or
    headline (what a `chart_insight` with only a `takeaway` or a scalar
    `insight` compiles to): the default split is 75/25 and the callout is
    written at 18pt (14pt past five lines), centred on the chart's height. No
    input changes; `overrides.chart_width_pct` still pins the ratio.

- **2026-10-04 — Step and scale decisions measure the template face; a shared shrink is written as sizes (`go-slide-creator-5x4w4`).**
  - The grid's type step, canvas scale and `type_scale` growth measure each
    paragraph in the face it renders in where that face measures the same on
    every host (Calibri, Arial, Lora, Poppins Light), and in the Liberation
    Sans stand-in with its 80% token margin otherwise. On the Calibri and
    Arial templates a five-KPI row and a seven-stop chevron timeline now take
    the type step; on modern-template (Poppins Light) the quote-cluster and
    timeline-horizontal exemplars keep their design sizes; on
    business-template arch-stack, driver-tree, journey-maturity-model,
    kpi-5up / kpi-6up, process-grid-2row, state-shift-hub and swimlane text
    follows the canvas.
  - A shrink that same-size siblings of a row share is written into their
    text sizes instead of a stored `fontScale` (which LibreOffice ignores), so
    the row renders at one size in every renderer. Rows with text the shrink
    would take under 12pt keep the stored scale.
  - `arch-stack` / `driver-tree` label columns keep the 80% margin on
    templates whose body face is measured with a stand-in (abstract,
    blue-corporate, modern-yellow), so one long label is not shrunk alone.
  - No JSON shape change.

- **2026-10-04 — Compiler-built grids follow the canvas (`go-slide-creator-o9n8u`).**
  - A `regions` slide's shape_grid and the grids nested in it are stamped
    `source: "compiler:regions"` and scale with a larger slide like a pattern
    grid. Authored raw grids keep their points; standard-size templates
    render byte-identically. `shape_grid.source` accepts the new value; it
    waives no design-mode rule.

- **2026-10-04 — Swimlane tiles follow the lane; `SLIDE_UNDERUSED` drops the swimlane threshold (`go-slide-creator-0e0en`).**
  - A swimlane step tile takes 75% of its lane's height (at least its longest
    step's need, at most 1.3 times it), and the lane is set in 14pt when every
    step and actor fits at that size. `SLIDE_UNDERUSED` judges swimlane at the
    shared 29% (was 24%); the exemplar covers 32–34% on every shipped
    template.
  - `SLIDE_UNDERUSED` counts `hero-detail`'s accent-ruled detail cards by
    their slot; the exemplar covers 39% on business-template (was 29.1%).

- **2026-10-04 — CLI error codes come from the error, not its wording; `generate` failures carry the shared envelope (`go-slide-creator-fbft2`).**
  - The catch-all envelope a JSON command prints when it fails with a plain
    error picked `MISSING_PARAMETER` / `INVALID_PARAMETER` / `FILE_NOT_FOUND`
    from words in the message ("is required", "unknown ", "not found") and
    called everything else `INTERNAL`. The commands now state the code where
    they return the error (`cliMissingArg` / `cliInvalidArg` / `cliNotFound`
    / `cliInvalidJSON`, about 100 sites), a missing file and malformed JSON
    are recognised by error type, and nothing is read from the message.
    Codes for the argument errors that already had one are unchanged.
  - Argument errors the wording missed were `INTERNAL` (remediation "retry")
    and are now typed: two flags set to conflicting values, `--tool` with a
    task, an extra positional argument, a slide index out of range, "all
    required" flag groups, an empty `@` path, an images directory with no
    slide images.
  - A template name that resolves to nothing reports `TEMPLATE_NOT_FOUND`
    (it was `FILE_NOT_FOUND` by wording).
  - **`generate` failure result** keeps `{success: false, error,
    fit_findings}` and adds the shared envelope fields beside them in the
    same document: `{schema_version, tool, subcommand: "generate", ok: false,
    summary, findings: [...]}`, on stdout and in `--json-output-report`.
    `findings[0]` is the failure itself — `STRICT_FIT`, `FILE_NOT_FOUND`,
    `INVALID_JSON`, `MISSING_PARAMETER`, `TEMPLATE_NOT_FOUND`, or
    `GENERATION_FAILED` for anything else (not `INTERNAL`) — and a refusal's
    fit findings follow it. A successful result is unchanged.
  - `validate-output` keeps its array shape (not changed here).

- **2026-10-04 — CLI `semantic render` assigns slide ids (`go-slide-creator-cmwmg`).**
  - `json2pptx semantic render` gives every authored slide without an `id`
    the `s<N>` MCP `render_deck_spec` gives it (authored ids kept; a generated
    agenda or divider has none), lists them in its result as
    `slides: [{id, index, slide_number, kind}]` and records them in the
    sidecar as **`slide_ids`** (one per rendered slide, `""` for a generated
    one). `render-slide --slide-id s3` and `render-thumbnails --slides s4,0`
    now work for any deck the CLI rendered, not only for authored ids. The
    spec file is not rewritten; `--no-manifest` writes neither. A sidecar
    without `slide_ids` resolves authored ids as before.

- **2026-10-04 — CLI `get-started --tool <name>`; `skill cli-map` lists two commands for `list_slide_kinds` (`go-slide-creator-kkixz`).**
  - **`json2pptx get-started --tool <mcp_tool_name>`** prints what MCP
    `get_started tool:"<name>"` returns — `tool_detail` (full description and
    input schema) and `hidden_tools` — plus `cli` (the command that does the
    tool's job, or the MCP-only note) and `cli_then` when it takes two.
    An unknown tool is refused with the tool names; `--tool` with a task is
    refused.
  - `skill cli-map` rows and `get-started` steps carry **`cli_then`** for a
    follow-up command. `list_slide_kinds` is `cli: "json2pptx semantic kinds"`,
    `cli_then: "json2pptx semantic kinds <kind>"`; `--format md` prints
    `` `json2pptx semantic kinds`, then `json2pptx semantic kinds <kind>` ``
    (it was one code span with `# then: …` inside).

- **2026-10-04 — The repeat thumbnail pass carries `known_hashes`; a default-size pass names the larger render (`go-slide-creator-wfhvv`, `go-slide-creator-jn6vj`).**
  - `render_deck_thumbnails` remembers, per `pptx_path`, the `content_hash`
    of every slide it returned. The `next_tool_call` of the next
    `render_deck_spec` / `generate_presentation` for that file (or a new
    artifact of the same deck) becomes
    `render_deck_thumbnails {pptx_path, known_hashes: [...]}` in place of
    `{pptx_path, slide_indices: changed_slides}`: the whole deck, with an
    image only where the pixels changed. `density` is added when the held
    hashes were not rendered at 50. Without delivered thumbnails, or with more
    than 50 held hashes, the call is unchanged.
  - **New response field `larger_render`** on `render_deck_thumbnails`
    (`{when, tool, args_template: {pptx_path, slide_indices, density: 100}}`),
    present when the image blocks are narrower than 1280 px: the call that
    renders one slide at about twice the size, for reading 12 pt text. No new
    argument: `slide_indices` and `density` already do it.
  - `get_started` names them in its `render_deck_thumbnails` step (the larger
    render under task `brief`, `known_hashes` under `revise`): +83 bytes on
    the measured first contact (`onboarding_get_started_bytes`
    4756 → 4839, `onboarding_first_contact_bytes` 34858 → 34941).

- **2026-10-04 — `contrast_autofixed` names the authored element; contrast prediction expands nested cell patterns (`go-slide-creator-i1x53`, `go-slide-creator-x54jd`).**
  - A `contrast_autofixed` finding on one `shape_grid` shape was reported at
    the flat rendered index `/slides/N/shape_grid/shapes/{n}`. It is now
    reported at the authored element behind that shape
    (`…/rows/R/cells/C/shape/text`, `composite/text/text`, `image/text`,
    `table`, …) — the path `contrast_predicted` gives the same shape at
    validate time. Pattern slides report under `/slides/N/pattern`, and a
    DeckSpec finding's `semantic_path` follows from the source map. A shape
    with no authored element (a row rule) keeps the flat index.
  - The `replace_color` fix on `contrast_autofixed` follows the rule validate
    uses: offered when the element is a raw grid cell whose authored text
    names the replaced color. Grids with connectors, spans or groups, which
    never got a fix at generate time, now get the one validate offered.
  - The validate-time prediction expands a pattern nested in a grid cell
    before resolving the grid, as generation does, so both run the contrast
    pass over one shape list. A decision inside the nested pattern is
    reported under `…/cells/C/pattern` on both sides, without a single-cell fix.

- **2026-10-04 — Schema 4.161.0 · follow-ups to the layout and agent-journey wave (label `followup-20261004`).**
  - One version for the dated bullets below this one down to the 4.160.0
    entry (15 beads): two-row `process-flow` and `overrides.rows`, one-line
    KPI values, canvas-scaled patterns, `known_hashes` on
    `render_deck_thumbnails`, `template` on `compile_deck_spec` /
    `explain_deck_spec`, takeaway-only `chart_insight`. The schema
    fingerprint is unchanged (`e62605a0f9ee3236`).

- **2026-10-04 — `plan_deck` keeps a series and its label in one slot (`go-slide-creator-5iy8n`).**
  - A colon label longer than four words was split from the numbers after it:
    `Quarterly revenue from Q3 FY25 to Q3 FY26: 43.0, 44.1, 45.6, 46.9, 48.2`
    became the fact `43.0, 44.1, …` in the `evidence` slot and the fact
    `Quarterly revenue from Q3 FY25 to Q3 FY26` — which reads as a dated
    milestone — in the `closing` slot. A label of any length now stays with
    the numbers it names, so `slots[].facts` carries the labelled series as
    one fact on the chart slot. A label followed by words splits as before,
    and a filler label (`Facts:`, `Key figures:`) is still dropped.
  - A number list that ends `…, 85 and 40` stays one fact (the last item was
    split off as `85 and 40`).

- **2026-10-04 — The stale-skill check on entry commands reads the install manifest only (`go-slide-creator-v25ae`).**
  - Measured (`BenchmarkInstalledSkillCheck`, Apple M3, warm file cache): the
    file-by-file check that `get-started`, `capabilities`, `semantic` and
    `generate` ran reads all 63 installed files (about 1 MB) in 1.31 ms with
    3.3 MB of allocations, and `get-started` ran it twice. They now compare
    the `schema_version` in `generate-deck/.json2pptx-skill.json` with the
    binary's: one file, 0.03 ms, 12 KB.
  - The stderr line is therefore about the version only (`is at X, older than
    this binary (Y)`), or — for a copy with no manifest — its `SKILL.md`
    frontmatter version, `carries no schema_version`, or `has no install
    manifest (it was copied by hand, so its files are unchecked)`. A file
    deleted or edited after a current install no longer draws the line;
    `json2pptx skill status` still compares every file and its output is
    unchanged. The line now ends ``(said once; `json2pptx skill status`
    repeats it and checks every file)``.

- **2026-10-04 — The `submit_visual_review` call that `render_deck_thumbnails` hands back names the verdict values (`go-slide-creator-p8i1g`).**
  - `next_tool_call.args_template.slides` reads `<one {index, verdict,
    image_sha256} per slide: verdict = approved | changes_requested |
    inconclusive; image_sha256 = slides[].content_hash from
    render_deck_thumbnails>` (+55 bytes). The tool is outside the default
    `tools/list`, so the enum used to cost a separate schema lookup.

- **2026-10-04 — One template precedence on every DeckSpec tool: the call's `template` replaces `meta.template` on compile and explain too (`go-slide-creator-fjuhm`).**
  - **`compile_deck_spec`** (`semantic compile --template`, HTTP
    `POST /api/v1/semantic/compile?template=`): `template` used to apply only
    when the spec pinned none. It now replaces `meta.template` for the call,
    as on `validate_deck_spec` and `render_deck_spec`; the response's
    `template` is the argument and a new `warnings[]` carries
    `template argument "X" overrides meta.template "Y" for this call only`.
    `semantic compile` prints the notice on stderr (and in `warnings` with
    `--envelope`), so the raw deck on stdout stays the deck alone.
  - **`explain_deck_spec`** gains the `template` argument (and
    `semantic explain` a `--template` flag) with the same rule, and `warnings[]`.
    Without the argument the order is unchanged: `meta.template`, then the
    template the `deck_id` is bound to, then the archetype default. Explaining
    does not change a deck's binding.

- **2026-10-04 — A `chart_insight` that states its `takeaway` and lists no insights is no longer refused with `takeaway_missing` (`go-slide-creator-5ba5m`).**
  - The compiler filed a lone `takeaway` as a one-item `insights` list of
    `chart-insights-split` and cleared the slide's takeaway, so the slide had
    no stated implication and `validate_deck_spec` / `render_deck_spec`
    reported a blocking `takeaway_missing`. The takeaway now compiles to the
    pattern's `so_what` callout, as a scalar `insight` does; findings on it
    map back to `/slides/N/takeaway`.
  - `layout: "two-column"` on such a slide has nothing for the second column:
    the override is reported `SEMANTIC_PATTERN_NOT_AVAILABLE` (warning) and
    the slide keeps `chart-insights-split`.

- **2026-10-04 — `list_slide_kinds` catalogue lines end on a whole word (`go-slide-creator-0ae6a`).**
  - A kind summary longer than the 110-character catalogue line was cut
    wherever the limit fell (`…and a sou…`). It is now cut after the last
    whole word that fits, never inside a parenthesis it would leave open and
    never on a dangling article or conjunction; `…` still marks the cut and
    `kinds: [<kind>]` returns the full summary. `json2pptx semantic kinds`
    prints the same lines.

- **2026-10-04 — The validate-time contrast prediction reads generation's own shape list (`go-slide-creator-2ciwz`).**
  - No response changes: `validate --fit-report --json` is byte-identical
    before and after on every `examples/*.json` × five templates (220 runs).
    Contributor-facing: the prediction compiled only a grid's text-bearing
    cells, while generation runs the contrast pass over the whole list
    (connectors, tables, grouped cells, native diagrams, accent bars, nested
    grids), and the pass is not per shape — sibling cells are decided together
    and a replaced colour is carried across a fill. `predictedGridShapes` now
    calls `resolveShapeGrid`, as generation does, with
    `GridDiagramContext.ShapesOnly`: diagram cells are not rendered to images
    and icons are not resolved, which leaves the shape list unchanged.
    `ShapeGridResult.ShapeSources` maps each flat shape index to the authored
    path. `validate --fit-report` on `examples/patterns-smoke.json`: 0.855 s →
    0.857 s (median of 15).

- **2026-10-04 — The screenshot-with-callouts recipe renders under `ALLOWED_IMAGE_PATHS` (`go-slide-creator-bcefj`).**
  - `recommend_visual` answers a callout intent with an `image_case` recipe
    whose `image.path` is a sample screenshot the server writes to
    `<tmp>/json2pptx-samples/sample-screenshot.png`. With
    `ALLOWED_IMAGE_PATHS` set, that path is outside every allowed root and the
    recipe rendered with `IMAGE_ASSET_UNAVAILABLE` and an empty frame. The
    MCP tools, `generate` and `semantic render` now admit that one file (not
    its directory), and only while it is a regular file holding exactly the
    bytes the binary draws; a different file, or a link, at that path stays
    refused, and `recommend_visual` rewrites it. No response shape changes;
    the HTTP endpoints' allow-list is unchanged.

- **2026-10-04 — `render_deck_thumbnails` does not resend images the client holds (`go-slide-creator-yosa8`).**
  - **New argument `known_hashes: [<content_hash>, …]`** — the
    `slides[].content_hash` values of an earlier render. A slide whose pixels
    still hash to one of them is returned as
    `{index, id, content_hash, unchanged: true}`: no image block, no `path`.
    Other slides are unchanged in shape; `image_content_index` counts only the
    blocks sent. A hash that matches nothing is ignored; hashes compare without
    case or a `sha256:` prefix. `include_base64_json` drops the pixels of a
    held slide too. Measured over stdio on the seven-slide cold-start deck
    after a one-slide patch: 231,786 → 32,038 bytes for the repeat full pass.
  - **`slides[].unchanged`** is new in the output schema.
  - **CLI**: `render-thumbnails --known-hashes <hash>,<hash>`. The manifest
    gains `content_hash` per slide; an unchanged slide is listed with
    `unchanged: true` and no `path` / `sha256` / `bytes`, nothing is written
    for it, and its `slide-<index>.png` from an earlier run survives the
    `--out-dir` sweep.
  - The default `tools/list` did not grow (22,172 bytes; 22,175 before): the
    tool's abridged description and argument lines were tightened to pay for
    the new argument.

- **2026-10-04 — Patterns follow the canvas; next-steps tightens rows before type and aligns its decisions band; sparse-slide advice is the same in validate and render (`go-slide-creator-ttpae`, `-yqlxf`, `-le9d0`).**
  - **Larger slides (business-template, 14.7 x 8.3in).** A named pattern's
    point sizes are designed on the 13.33 x 7.5in slide; on a larger slide the
    resolver now scales the pattern's row heights, gaps and text by the slide's
    size relative to that one (1.10 on business-template: 12 → 13pt, 14 → 15pt,
    18 → 20pt), level by level and only where the text still holds its lines
    and cells. Standard-size templates render exactly as before (scale 1);
    authored `shape_grid`s keep their points. Nested grids of an expansion now
    carry the pattern's `source` stamp (`expand_pattern` output). On
    business-template the exemplar of every full-slide pattern is free of
    `SLIDE_UNDERUSED` / `HORIZONTAL_IMBALANCE` / `VERTICAL_IMBALANCE` (eleven
    and one before).
  - **`SLIDE_UNDERUSED` thresholds.** `next-steps` and `numbered-step-strip`
    count their rows by slot, like `agenda` (a three-action next-steps slide
    reported at 27% on p-style). `stat-hero` and `pull-quote` report under 15%
    (was 29%: every use reported), `swimlane` under 24%.
  - **`validate_deck_spec` / `semantic validate`**: a `SLIDE_UNDERUSED` or
    `SPARSE_FILL` finding carries `remediation.primary`
    `{action: "add_detail_or_merge", params: {hint}}` — the advice
    `render_deck` gives as `recommended_edit`. It carried none.
  - **`next-steps`**: the padding inside the rows gives way before the type
    steps down (each type step is tried at the uniform margin, then at 10pt
    and 7pt, the 5pt margin last), so four- and five-action lists that fell to
    12pt keep 14pt actions in tighter rows; lists that fit at the uniform
    margin are unchanged. The "Decisions requested" rule stands flush on the
    table's left edge with the band text 12pt to its right (it sat 5pt left of
    the table with the text against it); the grid gains a leading rule column
    when decisions are given. `overrides.action_size` description now states
    the real sizes (default 14, stepping to 12; owner and date 2pt smaller,
    never under 12, when it is set). The schema fingerprint does not move:
    pattern schema descriptions are not part of it.

- **2026-10-04 — An eight-step process fits one slide; a KPI value keeps its line; option-matrix headers keep one size (`go-slide-creator-pfyeg`, `-kjrxx`, `-4fz04`).**
  - **`process-flow` bends 7–8 steps onto two rows.** The first half runs
    left to right, a connector drops from its last step and the second half
    runs back right to left under it (chevron / arrow flows wrap left to right
    instead; a flow mixing pointed and plain steps keeps one row). New
    `overrides.rows` (`1` | `2`; default `2` from 7 steps, else `1`; `2`
    needs at least 4 steps; `process-flow-compact` refuses it). A box is as
    wide as in a four-step flow, so the label budget is 80 characters at
    every count: the 72 / 71 (chevron 12 / 10) budgets of 7 / 8 steps now
    apply only with `rows: 1`. The `process` slide kind states one flow-box
    budget of 80. Rows keep one spare line where the area has the room.
  - **`OVERTALL_FLOW_LANE` is no longer emitted for `process-flow`**, whose
    steps are content-sized; it remains for `timeline-horizontal` (dots).
  - **`TEXT_WRAPS_NARROW` `fix.params`** gain `max_boxes` (how many boxes
    the row holds once the text reads as a label), `paths` (the authored
    location of each box, in the order of `cells`) and `texts`. On a
    DeckSpec slide the finding's `path` / `paths` are the items behind the
    boxes (`/slides/8/steps/0` …) and `remediation.primary.params` carries
    `max_boxes` beside `max_words`.
  - **`kpi-Nup`**: a value is fitted to 96% of its card's text width, and a
    row whose value has no room for the grid's type step keeps the sizes it
    was measured at (its cells are written with `type_scale: "compact"`).
    The `BODY_TOO_LONG` for a value that cannot fit one line now reads
    "… in a 106pt-wide card, which holds about 8 characters like these — …";
    on a DeckSpec slide that is `max_chars` at the KPI's `value`.
  - **`table-highlight`**: the header row is as tall as its labels need at
    the width a renderer may leave them, so a wrapped label is not shrunk
    beside its siblings (`SIBLING_SIZE_MISMATCH` no longer fires on the
    option matrix of modern-yellow, abstract and blue-corporate).

- **2026-10-04 — Schema 4.160.0 · layout nativeness and the agent journey (labels `layout-nativeness-20261003`, `agent-journey-20261003`).**
  - One version for every dated bullet below this one down to the 4.159.0
    entry: those bullets were written by parallel branches without a version
    and all ship in 4.160.0. The schema fingerprint advances
    (`2ffaa76c5867d6cc` → `e62605a0f9ee3236`).

- **2026-10-04 — The agent journey is a tracked check; `plan_deck` names a cut it also keeps as "a further …" (`go-slide-creator-3pxl6`).**
  - **`plan_deck` `budget.cut[].what` and `budget_note`**: when the budget
    drops one of two slots of the same name (the storyline drafts two
    `evidence` slides and keeps one), the cut reads `a further evidence
    (chart_insight)`. It read `evidence (chart_insight)` beside a planned
    `chart_insight`, which looked like the plan cutting a slide it shows. A
    cut slot the plan carries none of is worded as before.
  - No other response changes. Contributor-facing: `TestAgentJourneyMetrics`
    compares first-contact bytes, round-trips to a clean render,
    validate/render parity and patch clearance with the last row of
    `tests/quality/journey/results.jsonl`; `TestAgentJourneyDelights` keeps
    the behaviours the 2026-10-03 journey agents named as delights. The
    harness (stdio-MCP bridge, five persona briefs) moved to
    `tests/quality/journey/`; see its README and CONTRIBUTING.md.

- **2026-10-04 — First contact under 40 KiB; one skill installer, stamped and checked per file (`go-slide-creator-mvdt5`, `-4eu2o`).**
  - **Default (`deckspec`) `tools/list` is abridged: 22.2 KB (was 33.3).** Each
    tool's description says what it does and returns; argument descriptions
    are one line; `validate_deck_spec.spec` no longer inlines the `meta` /
    `structure` outline or the kind enum. Every argument, type, enum,
    `required` list and `oneOf` is unchanged, and the `core` / `all` profiles
    list the tools in full. **`get_started` takes `tool: "<name>"`** and then
    returns only `tool_detail {tool, description, input_schema, listed, note?}`
    — the full description and input schema of that tool (`hidden_tools` marks
    unlisted tools it names). An unknown name is `INVALID_PARAMETER` listing
    the tools this server lists. The `get_started` output schema is now
    `anyOf` the workflow fields or `tool_detail`.
  - **`list_slide_kinds` with no arguments is one line per kind: 5.3 KB (was
    10.8).** Each row is `{kind, summary, required_fields, required_aliases?}`
    with `summary` cut to its first sentence (at most 110 characters — the
    `json2pptx semantic kinds` line) and no `typical_fields`. `kinds:[…]`
    returns the full summary, `typical_fields` and `example` as before; a
    `fields` list is unchanged.
  - **Budgets** (`TestOnboardingPayloadBudgets`, measured on the shipped
    templates only, so a local `templates/p-style.pptx` does not move them):
    instructions 1,254 (ceiling 1,536) + `tools/list` 22,175 (24,576) +
    `get_started` 4,938 (5,632) + kind catalogue 5,299 (6,144) + template
    names 1,470 (2,048) = 35.1 KB against a 40,960-byte first-contact budget.
  - **`json2pptx skill install`** now also writes
    `generate-deck/references/repository/` — the docs, semantic examples,
    token sources and evidence examples the skills link to, embedded in the
    binary (+0.68 MB) — and reroutes the guides' links to it instead of to
    GitHub. `make install-skill`, `install.sh`, `install.ps1` and the dist
    staging all run this command (`scripts/stage-skills.sh` is a wrapper), so
    there is one installer. Its result adds `reference_file_count`.
  - **Every installed Markdown file ends in
    `<!-- json2pptx-skill schema_version: X.Y.Z -->`.** `json2pptx skill status`
    checks every shipped file and adds `files_checked`, `unstamped_files`,
    `stale_files` (stamped by an older binary) and `changed_files`
    (non-Markdown files whose bytes differ) beside `missing_files`.
  - **The stale-skill line on stderr is said once per mismatch**, not once per
    command: the mismatch is recorded in
    `generate-deck/.json2pptx-skill-warned` (the user cache directory when the
    skill directory is read-only); a different binary version or a changed
    copy is a new mismatch, and `skill install` clears it. `skill status` and
    `get-started`'s `skill_warning` always report it.
  - **`json2pptx skill cli-map [--tools deckspec|core|all] [--format json|md]`**
    (new): the MCP-tool → CLI-command table, generated from the tool
    classifications `get_capabilities` serves — `{tool, cli, cli_counterpart,
    mcp_only, mcp_only_reason?}` per tool. `TestSkillCLIMapNamesRealCommands`
    fails when a mapped command or flag does not exist.

- **2026-10-03 — Every kind renders at its documented maximum on every shipped template (`go-slide-creator-vg73u`).**
  No schema or response-shape change. `next_steps` (6 actions), `option_matrix`
  (6 options), `executive_summary` (5 points with `bottom_line`) and the
  `pillars` house were refused with one-line copy on some or all templates;
  `next-steps`, `table-highlight`, `exec-summary` and the house builder now
  tighten the top / bottom text margin of their rows and bands (10 → 7 → 5pt)
  before any text goes below 12pt or the gable is flattened. Slides that fit
  before are unchanged. The `next-steps` `FIT.BODY_TOO_LONG` message now reads
  "needs Npt at the smallest type scale and its tightest rows".

- **2026-10-03 — Onboarding: profile-aware first contact, half the reading, compact kind lookup, skills installed by the binary (`go-slide-creator-7bdn6`, `-mvdt5`, `-l6mcj`, `-4eu2o`).**
  - **`get_started` is written for the profile it is served in.** In the
    default `deckspec` profile every step names a listed tool: `brief` is
    `plan_deck` → `list_templates {fields:"names"}` → `list_slide_kinds` →
    `validate_deck_spec` → `render_deck_spec {deck_id}` →
    `render_deck_thumbnails` → `submit_visual_review`; `revise` is
    `validate_deck_spec {deck_id, patch}` → `render_deck_spec {deck_id}` →
    `render_deck_thumbnails {slide_indices}` → `submit_visual_review` (its
    templates showed `spec`); `validate-only` and `onboard-template` use
    `validate_deck_spec` / `render_deck_spec {template_path}`. There is no
    `raw_sequence` and `fast_path.falls_back_to` is empty there; `fast_path`
    carries no `steps` (they duplicated `sequence`). **New field
    `hidden_tools {names[], note}`** (`get_started`, `describe_finding`):
    the tools a response mentions that the active profile's `tools/list`
    does not carry, callable by name. No response points at `SKILL.md`,
    `QUALITY.md`, `WORKFLOW.md` or `docs/`: the per-slide rubric and the
    action-title rule are stated in the step that needs them. `--tools core`
    / `all` keep `raw_sequence`. The server `instructions` name `make_deck` /
    `repair_slide` / `inspect_slide_images` only in profiles that list them;
    the `get_input_schema` / `list_patterns` / `inspect_slide_images`
    next-call helpers are dropped where the tool is unlisted.
  - **`list_slide_kinds` projections changed.** Without `kinds` the response
    is the catalogue: `kind`, `summary`, `required_fields`,
    `required_aliases`, `typical_fields` — **no `example`** (it was half of a
    22 KB response) — plus `detail`, saying how to fetch more. `kinds:[…]`
    without `fields` returns each named kind's `example` too. `fields`
    selects detail instead and the row carries only what it names: new
    `brief` (each canonical field → a one-line signature: type, entry keys,
    `required`; `budgets` come with it; under 3 KB for every kind;
    `brief_note` names the fields every kind takes), `item_schema`,
    `budgets`, `compositions`, new `example`, new `item_schema_full`.
    **`item_schema` now lists canonical fields only**: an alternative
    spelling the compiler accepts is named in the field's `aliases`
    annotation instead of being a property of its own, at the top level and
    on list-entry keys (`kpis[].value` `aliases: ["big"]`); an alternative of
    another shape (`quote`, a string, beside `quotes`) stays a field. A spec
    written with an alias is still accepted but is not valid against
    `item_schema`; `item_schema_full` is the closed schema with every alias
    (what `item_schema` was). With budgets, `takeaway_budget` carries no
    `note`. CLI `semantic kinds <kind>` prints aliases as "(also written:
    …)"; `--format json` carries both schemas.
  - **`list_templates` `fields: "names"`** (new): one row per template —
    `name`, `aspect_ratio`, `layout_count`, `title_font`, `body_font`,
    `primary_fill` — about 1.5 KB for the shipped set. Compact stays the
    default.
  - **`--tools all` lists no `outputSchema` by default** (it was 200 KB of a
    335 KB listing; now about 145 KB). `json2pptx mcp --output-schemas` or
    `JSON2PPTX_MCP_OUTPUT_SCHEMAS=1` restores them; **new `get_capabilities`
    argument `output_schema: "<tool>"`** returns one tool's result schema.
  - **Tool descriptions shortened** (`describe_finding`, `examine_template`,
    `get_started`, `list_templates`, `plan_deck` `template`,
    `render_deck_thumbnails`, `score_deck`; same behaviour) and, in the
    default profile, `render_deck_spec` `spec` points at
    `validate_deck_spec`'s outline instead of repeating it. Default
    `tools/list`: 33 KB (was 40.6); budget 34,816 bytes. First contact
    (instructions + `tools/list` + `get_started` + template names + kind
    catalogue) is about 52 KB (was about 90) and pinned by
    `TestOnboardingPayloadBudgets`.
  - **`json2pptx skill install [--dest DIR]` / `skill status`** (new CLI
    group). The binary embeds the four skills and writes the copy that
    matches it (default `~/.claude/skills`, env `JSON2PPTX_SKILL_DIR`), with
    a manifest `generate-deck/.json2pptx-skill.json` `{schema_version,
    binary_version, files}`; links into the repository become
    `https://github.com/sebahrens/json2pptx/blob/main/…` (`make
    install-skill` still installs an offline reference snapshot). `skill
    status` prints `{dir, installed, current, installed_schema_version,
    binary_schema_version, missing_files, message, refresh}`. `get-started`,
    `capabilities`, `semantic …` and `generate` print one line on stderr when
    the installed `generate-deck` skill has no `schema_version`, an older
    one, or lacks files the binary ships (`JSON2PPTX_SKILL_CHECK=off`
    silences it); `get-started` also carries it as `skill_warning`, which
    now names `json2pptx skill install`.
  - **`validate_deck_spec` `warnings[]` reworded** (shorter):
    `misspelled keys read as their did_you_mean (…)` and `checks_not_run:
    <paths> did not compile: their fit and the deck-wide checks (rhythm,
    executive summary, quality gate) wait for those errors`.
  - **Pattern descriptions corrected** (`list_patterns`, `show_pattern`):
    `before-after-compact`, `process-flow-compact` and `kpi-inline` are no
    longer described as height-capped (they have emitted no `bounds` since
    the placement-policy change).

- **2026-10-03 — Previews are the generated slide, returned as images (`go-slide-creator-ueopl`, `-r1uy7`).**
  - **New argument `preview` (boolean) on `list_slide_kinds` and
    `recommend_visual`**, both in the default profile.
    `list_slide_kinds(kinds:[1–4 names], template, preview:true)` returns one
    MCP image per named kind: the kind's `example` as a one-slide DeckSpec on
    `template` (default `midnight-blue`), through `render_deck_spec`'s
    compiler and runner. `recommend_visual(intent, template, preview:true)`
    returns one image per leading candidate (at most 4; name them with
    `candidates` to choose): that candidate's `next_tool_call` rendered, so
    patterns, charts, diagrams, layouts, compose candidates and the regions
    kind are all covered. `preview` without `kinds`, or with more than 4
    kinds, is `INVALID_PARAMETER`.
  - **New response field `previews[]`** `{name, template,
    image_content_index, content_hash, error}` on both tools, present with
    `preview:true`. `image_content_index` is the image's position in the
    result's content array (`content[0]` is the JSON). `content_hash` equals
    the slide's `content_hash` from `render_deck_thumbnails(density: 72)` on
    the deck `render_deck_spec` writes for the same spec. A preview that
    cannot be rendered (no LibreOffice / ImageMagick, or a refused recipe)
    sets `error` on its entry and leaves the rest of the response intact.
  - **New `recommend_visual` field `preview_call`** `{tool, args_template}`,
    present when `preview` was not asked for: the same call with the leading
    candidates named and `preview:true`.
  - **Removed:** the pattern-gallery path in `recommend_visual`
    `candidates[].example.preview_png_path` (renderer `pre-rendered`) and
    `recommend_pattern` `candidates[].preview_png_paths`. They pointed at
    `assets/pattern-previews/`, a committed set of 20 patterns on 3 templates
    drawn by a separate path (solid tiles, no title, no chrome) that a remote
    client could not open. The set is deleted. `example.preview_png_path`
    remains for placeholder-layout candidates (the shipped layout thumbnail,
    renderer `template-preview`), next to `layout_preview_png_path`.
  - **`json2pptx preview-patterns` renders through generation.** Each tile is
    the one-slide deck (`raw_json2pptx` slide: title + `pattern` with the
    exemplar values) rendered by the same function the two tools use; it
    covers every registered pattern, gains `-template <name>`, and writes to
    a gitignored `assets/pattern-previews/`. Images are cached under the
    slide's visible identity, so a preview and the deck rendered from the
    same recipe share one image and an engine change cannot serve a stale
    one. `render_slide_image_from_json` results now share that identity too.
  - `recommend_visual` argument descriptions for `candidates` and `template`
    were shortened (same behaviour).

- **2026-10-03 — CLI error envelope, slide ids on the image tools, diff of any two revisions, screenshot-with-callouts recipe (`go-slide-creator-pikfw`, `-1w3uo`, `-rq1z9`, `-n3j96`).**
  - **Every JSON command fails with one JSON document on stdout.** A command
    that answers in JSON (a JSON-only command, or `--format json` / `--json`)
    and ends with a plain error — a missing file, an undefined flag, a value
    out of range — now prints the finding envelope `{subcommand, ok: false,
    summary, findings: [{code, message}]}` on stdout, named after the command
    that ran; stdout used to be empty. The code is `FILE_NOT_FOUND`,
    `INVALID_JSON`, `MISSING_PARAMETER`, `INVALID_PARAMETER` or `INTERNAL`.
    A command that reports its own failure (`validate`, `generate`,
    `preflight`, the tool-backed commands) still prints exactly one document,
    and text-mode commands keep the stderr line only. The "Error: ..." line on
    stderr and the exit status are unchanged.
  - **`generate --strict-fit strict` reports its findings once**, as
    `fit_findings` in the stdout result (with or without
    `--json-output-report`). They are no longer repeated as NDJSON on stderr.
  - **One slide base in messages.** "slide N" in a message is the 1-based
    slide number; a 0-based value is written "index N" / "slide index N" or as
    a `slides[N]` path. The messages that printed a 0-based index as "slide N"
    (render manifests, duplicate / copy ops, `submit_visual_review`
    mismatches, the stored-slide read) now say "slide index N".
  - **Slide ids on the image tools.** `render_deck_thumbnails` `slide_indices`
    accepts slide ids beside indices (`[4, "costs"]`; items are `integer |
    string`); `render_slide_image` gains `slide_id` (exclusive with
    `slide_index`, `AMBIGUOUS_INPUT` when both are sent). `slides[].id` is
    returned beside `index` when the file's ids are known. CLI:
    `render-thumbnails --slides costs,3`, `render-slide --slide-id costs`; the
    manifest's `slides[]` gain `id`. Ids resolve against the exact file: what
    `render_deck_spec` recorded when it wrote it, or the authoring sidecar
    `semantic render` wrote. An unknown id is refused before rendering with
    the deck's ids.
  - **`validate_deck_spec` `read: "diff:A..B"`** returns `diff {from, to,
    changes[]}` for any two kept revisions (`diff:A` = A against the current
    revision). `changes[]` are `slide_changes` rows; an `edited` row carries
    `fields`, the top-level slide fields that differ. `changed_slides` lists
    the indices that look different. Nothing is validated or stored.
  - **`recommend_visual` returns `image_case` with callouts** for "screenshot
    with callouts" / "annotated screenshot" intents: `image-text-split` ranks
    first, and every `image_case` recipe for such an intent carries `image`
    (a sample screenshot written to `<tmp>/json2pptx-samples/`, `fit:
    "contain"`) and `callouts: [{label, x, y}]`; the recipe validates and
    renders as it stands. The `regions` image region's schema says it draws no
    callouts, and `callouts` on one is refused (`SEMANTIC_UNKNOWN_FIELD`) with
    a pointer to `image_case` instead of "did you mean caption?".

- **2026-10-03 — findings and recipes agree after the wave merge (integration of `go-slide-creator-iubjb`, `-ipahe`, `-327g6`, `-x97m6`).**
  - **`QUALITY_GATE` carries `evidence.criterion`** (`min_score`,
    `max_topic_title_pct`, `min_composition_score`, `max_problem_slides_pct`)
    **and `evidence.counted[]`** (`{code, path}` for every advisory counted,
    not only the six the message names), on `validate_deck_spec` and
    `render_deck_spec`.
  - **Every recommend_visual recipe is blocked as exemplar content until it
    is rewritten.** A DeckSpec-kind recipe's title is now the registered
    placeholder (`Replace with the action title this <visual> supports`)
    instead of the kind example's title, and recipe body copy (`Replace with
    the one-line takeaway.`, `… the first point, one line`, `… the first
    block`, …) is a registered placeholder too: `SEMANTIC_WEAK_CONTENT` with
    `evidence.placeholder: "recipe_copy"`, a blocking error. Two recipe titles
    are reworded: `… this slide supports` (content / two-column / blank /
    shape-grid recipes) and `… this set of views supports` (regions).
  - **`process` steps with descriptions are measured against the numbered
    row** when their count is 3–6: `SEMANTIC_PATTERN_DEGRADED` at the label
    (`max_chars: 60`) or the description (`max_chars: 180`) with `params.from:
    "numbered-step-strip"`. They used to be measured against the flow box
    (80 for label and description together), which had a 61-character label
    answered by "shorten the description to 16".
  - **`list_slide_kinds` budgets state count-dependent lengths in `note`:**
    `executive_summary` `points[].lead` (90; 57 / 52 with four points and a
    bottom line / five points), `points[].support` (200; 193, 182, 128, 65,
    60) and `bottom_line` (160; 102 with four or five points), and the
    `process` flow box (80; 72 with seven steps, 71 with eight). `max_chars`
    stays the most the field ever holds; findings quote the length for the
    slide's own count.

- **2026-10-03 — placement policy reaches the remaining sparse patterns; whitespace imbalance counts toward the problem-slide share (`go-slide-creator-yhzxt`, `-wwmod`).**
  - **No field, enum or finding code is added.** Default looks that change:
    `before-after-compact` and `process-flow-compact` no longer emit a
    `bounds` box (their rows are pinned; alone on a slide they are composed —
    stepped type, optical centre — instead of hanging under the title;
    `pattern.vertical_align: "top"` restores the band). `numbered-step-strip`
    `stacked-box` / `toc` rows whose labels and bodies are each one line put
    the body in a detail column beside the label (one more grid column in
    `expand_pattern` output). `agenda` no longer sets `vertical_align:
    "center"` and promotes two to four one-line items to 18pt. A sparse dots
    `timeline-horizontal` starts from 14 / 14 / 14pt and a small `driver-tree`
    from 18 / 14 / 14pt. Authored sizes are kept in every case.
  - **Placement policy:** the type step is skipped when it would wrap a label
    of at most three words that fit on one line.
  - **Capacity advice:** `expand_pattern` `cell_budgets`, pattern budget
    guides and nested cell-pattern areas are resolved under the placement
    policy, so they describe the stepped block generation renders.
  - **Scoring:** `VERTICAL_IMBALANCE` and `HORIZONTAL_IMBALANCE` now count
    toward `max_problem_slides_pct` and the breadth penalty (they already cost
    25 points on their slide). `SLIDE_UNDERUSED` counts `agenda` and
    `swimlane` text by its row slot, like the other open patterns.

- **2026-10-03 — DeckSpec findings: one remedy each, patches tried before they are offered, advice in the fields of the spec, several templates per validate (`go-slide-creator-vihnl`, `-micna`, `-4mmvb`, `-vg73u`, `-ifkxs`, `-c2j5b`).**
  - **New finding field `patch_verified`** (`validate_deck_spec` findings,
    `render_deck_spec` / `semantic render` diagnostics): `true` when
    `next_tool_call`'s patch is complete as written and the server applied it
    to the spec and validated the result — the finding is gone, nothing
    blocks that did not block before, and no slide lost its visual in
    exchange. Only ever `true`: a complete patch that does not do that is not
    offered. A patch with a value written as `<instruction>` is a rewrite for
    the author to complete and has no flag.
  - **`remediation.primary` is the action and its facts only** (validate
    findings; `recommended_edit.params` on a render diagnostic). `params`
    carries `max_chars`, `max_words`, `max_items`, `min_items`, `max_rows`,
    `row`, `did_you_mean`, `hosted_type`, `hosted_as`, `expected_shape`,
    `example`, `available`, `allowed`, `original`, `samples`, and — on
    `SEMANTIC_PATTERN_DEGRADED` only — `from`, the pattern whose budget the
    slide missed (not on a rename, where it repeated the key at `path`, and
    not when it is empty), and nothing else. `TEXT_WRAPS_NARROW` on a DeckSpec
    slide states its advice in the message ("cut each box to a label, or use
    fewer boxes so each is wider"), no longer in `params.hint`. An entry that
    stands for findings on several slides carries no `evidence.pattern` (it
    was the first slide's).
    **Removed from `params`:** the copy of the patch (`op`, `path`, `value`,
    `ops` — read `next_tool_call.args_template.patch`), `hint`, `fix_kind`,
    `to` / `reason`, `threshold_pct` and every other measurement, and
    all compiled-deck names (`pattern`, `role`, `paragraph_text`,
    `placeholder_id`, `strategy`, `repair`, `cell_max_chars`). A collapsed
    finding's budget is one value when its items share it and a list in the
    order of `paths` when they differ (it was the first item's alone).
    `action` is `apply_patch` exactly when `next_tool_call` carries a complete
    patch; otherwise `shorten_text`, `reduce_items`, `split_slide` or
    `replace_value`. A finding with neither a fact nor a patch has no
    `remediation`.
  - **New action `reduce_items`** in the remediation vocabulary (drop or merge
    list items to `max_items`); `docs/api/finding-envelope.schema.json` lists
    it and `patch_verified`.
  - **Patches changed.** An unknown key: `move` to its `did_you_mean`, else
    `remove` (it was a `replace` of the unknown key's value, which changed
    nothing). `CONTENT_DROPPED` and an optional second line with no room:
    `remove`. `TEMPLATE_NOT_FOUND` with a near name: the `replace`. An
    over-full slide: the smallest single removal that clears it, found by
    validating candidates, with the message ending `— verified fix: …`; the
    switch to the kind's text layout (`add /slides/i/layout`) only after
    that, and only when it clears the finding. A rewrite is offered for a
    capacity finding only with a budget; the "composition-level repair"
    instruction value is gone.
  - **`describe_finding` as `next_tool_call`** only on a blocking finding with
    no remedy of its own (it was on the first finding of every code).
    **`validate_deck_spec` findings no longer carry `category`** (the code
    starts with it) **or `evidence.action`**; an unknown archetype's message
    ends `evidence.available lists the choices` instead of repeating them.
    The twelve-flaw draft's first response is 8.1 KB (11.4 KB).
  - **Messages reworded on a kind's slide** (not on `raw_json2pptx`): no
    `<pattern>: <pattern>` lead; a pattern value (`steps[3].body`) is written
    as its pointer in the spec (`/slides/1/options/3/detail`), which becomes
    the finding's `path`, with `max_chars` when the sentence states a budget;
    the pattern's item words become the kind's; no `show_legend`,
    `max_height_pct`, "dots or chevron style", `explain_deck_spec` or
    `max_height`. `TEXT_BELOW_READABLE_MIN` reads `text renders at 10.8pt,
    below the 12pt minimum: the slide holds more than fits at a readable
    size`; when the text is the layout's own it adds `— the text is
    "RECOMMENDED", a label the layout writes, not copy from the spec (it marks
    the option with recommended: true)`. `OVERLAY_TARGET_CROPPED` on an
    `image_case` callout starts `this callout points at x …, y … of the
    picture`.
  - **Symptoms.** A fallback's symptoms (`evidence.symptoms` under
    `SEMANTIC_PATTERN_DEGRADED` / `SEMANTIC_DENSITY`) carry `code` only; a
    finding at a slide's `takeaway`, `title` or `source` is no longer folded
    as one. A capacity finding that adopted a refusal's measurement no longer
    carries that paragraph's `text` / `role`. Suffixes: `— N like this on
    this slide` (no `(see paths)`), `— and the fallback does not fit (see
    symptoms)`.
  - **`template` overrides `meta.template` for the call** (`validate_deck_spec`,
    `render_deck_spec`, `semantic validate|render --template`, HTTP
    `?template=`). It was ignored with a warning. The response's `template` is
    the argument, `template_source` is `template argument`, and `warnings[]`
    carries `template argument "X" overrides meta.template "Y" for this call
    only: …`; the spec and the `deck_id` binding keep the pin. `template_path`
    still yields to `meta.template`.
  - **New `validate_deck_spec` argument `templates`** (list of names, or
    `["all"]`; at most 16) and response field
    `template_results[{template, ok, summary, findings[{code, severity, path,
    slide_number?, occurrences?, message}]}]`: the spec's errors and warnings
    on each template.
  - **`compile_deck_spec` answers `ok: false`** with `error: "the spec
    compiles but is not ready: …"` when a diagnostic blocks (placeholder copy
    the product emitted); it returned `ok: true` beside the blocking
    diagnostic.
  - **HTTP `POST /api/v1/semantic/validate` and `/compile`** report findings
    as the DeckSpec tools do: `path` (JSON Pointer), `missing_path`,
    `slide_number`, `blocking`, the remediation's facts; no `evidence.path`.
  - `semantic.PayloadVocabulary(kind)` lists every key a kind's payload can
    carry. Tests: `TestEveryEmittedPatchClearsItsFinding`,
    `TestDeckSpecAdviceNamesOnlyFieldsOfTheKind`,
    `TestEveryKindRendersAtItsDocumentedCounts` (the counts a layout does not
    hold yet are in `knownCountRefusals`), `TestValidateDeckSpecAcrossTemplates`,
    `TestTwelveFlawDraftFirstResponse` (ceiling 8,192 bytes).

- **2026-10-03 — recommend_visual: every candidate is authorable, DeckSpec kinds come first, one chart-type vocabulary (`go-slide-creator-x97m6`, `-bdvhj`, `-3ujfq`, `-7sqof`).**
  - **Every candidate carries `data_contract` and a runnable
    `next_tool_call`** (`render_deck_spec` with a complete one-slide DeckSpec
    whose example values validate) — named patterns, placeholder layouts and
    `raw_shape_grid` now too, not only charts, diagrams and compose.
    `data_contract` gains `form` (`deckspec_kind` | `raw_json2pptx`) and
    `limits[]` (`{path, min_items, max_items, max_chars}`, at most 14, paths
    below `field_path`). The patterns no DeckSpec kind compiles to are
    authored as a `raw_json2pptx` slide; their contract description starts
    "Raw-only" and carries keys, item counts and character budgets inline
    (`field_path: slides[0].slide.pattern.values`).
  - **New candidate field `deckspec`** `{kind, fields {required, optional},
    aliases, example_path, differs_from_raw}` whenever a DeckSpec kind
    compiles to the candidate (`table-highlight` → `option_matrix`,
    `org_chart` → `org`, `swot` / `porters_five_forces` → `framework`, a
    chart → `chart_insight`, `title` / `section` / `table` / `image` layouts →
    their kinds). `next_tool_call` then renders that kind, not a raw slide.
    `aliases` maps each accepted alternative key to its canonical field
    (`metrics` → `kpis`, `people` → `members`, `x_axis_label` → `x_axis`).
    `waterfall`, `gauge` and `treemap` keep the raw chart slide
    (`chart_insight` reads `{categories, series}` only).
  - **New candidate category `deckspec_kind`**, name `regions`: an explicit
    same-slide brief of 2–3 views the regions kind can hold (chart, stat,
    kpis, timeline) returns it first, the raw `compose:` candidate 0.01
    below it. `regions` is also accepted in `candidates`.
  - **New candidate fields `also_as[]`** `{form: kind|pattern|diagram|chart,
    name, differs}` — the other forms of the same visual and their field
    differences — **and `differs_by`**, one line on every candidate whose
    score is within 0.02 of another's.
  - **Ranking.** A visual the intent names outright outranks incidental
    keyword matches (a swimlane across three teams → `swimlane`, not
    `team-bios`; a Gantt plan → `gantt`); options against criteria →
    `table-highlight`; two things contrasted → `comparison-2col`, not a line
    chart or `bmc-canvas`; a named chart type is the one returned (line stays
    line, also inside a compose / regions candidate); an ability only one
    form has breaks a pattern / diagram tie ("highlighted step" →
    `value-chain` pattern, "plotted items" → `matrix_2x2` diagram, whose
    recipe now plots `points`). `funnel` no longer matches the bare word
    "stages". Tracked by
    `internal/patterns/testdata/recommend_visual_eval.json` (50 intents,
    top-1 floor 1.0).
  - **Chart type names.** The canonical spelling is the short one (`bar`,
    `line`, `stacked_bar`); every type is also accepted as `<type>_chart`
    (new alias `waterfall_chart`) in `chart_value.type`, compose
    `diagram.type`, DeckSpec `chart.type`, `recommend_visual` `candidates`
    (inside `compose:chart:…` names too) and card-grid / icon-row
    `secondary.type` (now `sparkline` | `bar` | `line`, the `_chart`
    spellings remain valid). Responses write the short name: kind examples
    (`chart_insight`, `regions`), compose examples, the `chart-insights-split`
    exemplar, and `CHART_OVERLOADED` `fix.params.use_type` (`"bar"`, was
    `"bar_chart"`).
  - The `blank` layout recipe carries a 2×2 `shape_grid` (a title alone is
    `SLIDE_NEARLY_EMPTY`). No input field was removed; no preview fields
    changed.

- **2026-10-03 — Text, units and highlights render as written (`go-slide-creator-zdzk2`, `go-slide-creator-3rg5f`, `go-slide-creator-290o9`, `go-slide-creator-fr538`, `go-slide-creator-y81vn`).**
  - **A typed number is the number that renders.** `shape_grid` text
    `"2. Enabler bar: funded first"` was written as an auto-numbered
    paragraph with the `2.` stripped and rendered "1. Enabler bar: funded
    first". Shape text is auto-numbered only for two or more consecutive
    lines numbered 1, 2, 3 …; a lone numbered line, a run that starts above
    1 and a number after an unnumbered line keep the number as typed.
    `bullets_value` that counts up from a later number (`4. …`, `5. …`,
    `6. …`) keeps its typed numbers and drops the layout's glyph
    (`<a:buNone/>`) instead of printing `• 4. …`, and no longer draws
    `NUMBERED_LIST_NOT_APPLIED`; that finding's message now reads "the list
    does not count up by one on every bullet". Lists from 1 are unchanged.
    `startAt` is deliberately not used: LibreOffice restarts at `startAt` on
    every paragraph that carries it. Titles, body text and table cells never
    converted a leading number and still do not.
  - **All-caps titles keep the case of number-unit tokens.** On templates
    that capitalise titles (`modern-template`, `modern`, `abstract`,
    `blue-corporate`) "€2.2m" rendered "€2.2M" and "6 mo" "6 MO". Title and
    subtitle text now writes each number-unit token in a run of its own with
    `cap="none"`: a number with one to four letters against it (`€2.2m`,
    `12bn`, `40k`, `3pp`, `10x`, `200ms`; not ordinals) or a number, a space
    and a unit abbreviation (`6 mo`, `2.5 pp`, `40 kWh`). A unit typed in
    capitals is untouched. No input change.
  - **Table `highlight_column` uses the template's primary fill.** It was an
    `accent3` 20% tint on every template (blue on forest-green). It is now a
    20% tint of `color_roles.primary_fill` — `accent1` on most templates,
    `accent2` on warm-coral, `accent3` on business-template, `dk2` on
    blue-corporate — in placeholder tables and `shape_grid` table cells.
  - **`table-highlight` / `option_matrix` headers share one size.** With a
    deck `type_scale` (`comfortable` / `presentation`, which the DeckSpec
    compiler sets) a short criterion label grew to 14pt while a label whose
    longest word would not fit wider stayed at 12pt. Header cells no longer
    grow; the header row is written at `header_size` (12pt effective by
    default) for 2–6 criteria.
  - **An `agenda` without a `title` renders "Agenda"** and raises no
    `MISSING_TITLE` (the field was documented as optional and still drew the
    finding). `render_deck_spec` / `semantic render` diagnostics always carry
    `semantic_path`: slide-level findings without a source link name the
    slide (`slides[2]`), `MISSING_TITLE` the field to write
    (`slides[2].title`).

- **2026-10-03 — Structure patterns draw their structure: driver-tree nodes, arch-stack components, roadmap-phased bars (`go-slide-creator-xj2sl`, `go-slide-creator-6h1fy`, `go-slide-creator-4a0sm`).**
  - **`driver-tree` default look changed.** Root, branches and leaves are
    boxes sized to their labels; a parent is centred on its children and
    joined to them by elbow connectors; only the root is a solid accent box
    (branches a light accent tint, leaves a neutral tint); columns shrink to
    their widest label and the width given back becomes the space between
    the levels. A branch's annotation sits beside its leaves behind a thin
    rule. New `overrides.style`: `nodes` (default) | `slabs` (the previous
    look: root and branch boxes as tall as the rows they decompose into).
    Values and `cell_overrides` indices are unchanged.
  - **`arch-stack` gains `tiers[].components`** (array of 1–12 strings, each
    ≤40 characters). A tier with components is a band with its name on the
    left and one block per component; 7–12 wrap to two rows of blocks. Once
    any tier has components the whole stack takes the band layout, a
    `description`-only tier shows its text where the blocks would be, and
    the side rails take a tint of the accent. `components` and `description`
    on one tier is `invalid_shape`; more than 12 is `max_items`. A block
    whose name is written shrunk reports `BODY_TOO_LONG` at
    `tiers[i].components[j]`. A stack with no components renders as before.
  - **DeckSpec `architecture`** passes a tier's `items` through as
    `components` (1–12 items, each ≤40 characters); a longer list or an
    over-long name is joined into the tier's one-line `description` as
    before, and an explicit `description` wins over `items`.
  - **`roadmap-phased` gains `workstreams[].bars`** (1–12 per workstream):
    `{label, start, end?, span?, milestone?}`. `start` / `end` name entries
    of `phases` (case-insensitive); `span` (1–8) is the length in periods
    instead of `end`; `milestone: true` draws a marker and the label in the
    start period. Bars that share a period stack in lanes. New
    `values.current_phase` (one of `phases`) fills that period's header.
    `workstreams[].items` is no longer required and still renders: each
    non-empty item is a one-period bar. A workstream sets `bars` or `items`,
    not both (`invalid_shape`); an unknown period is `UNKNOWN_ENUM`; an end
    before the start or a span past the last period is `out_of_range`.
  - **`roadmap-phased` default look changed**: period headers are a time
    axis, rows are as tall as their text and the block no longer stretches
    over the slide. New `overrides.layout`: `bars` (default) | `grid` (the
    previous table of equal tiles; `items` input only — `bars` with `grid`
    is `invalid_shape`). `BODY_TOO_LONG` names a bar whose label is written
    shrunk, or reports once when the lanes do not fit the slide.

- **2026-10-03 — Deck rhythm counts visual motifs and continued exhibits; the score reports composition faults (`go-slide-creator-rd7oj`, `go-slide-creator-wwmod`, `go-slide-creator-xy51l`).**
  - **Motifs (`analyze_deck_rhythm`, `score_deck`).** Every registered
    pattern declares a visual motif (`tiles`, `open-columns`, `open-list`,
    `table`, `chart`, `diagram`, `flow`, `hero-number`, `quote`, `split`;
    content slides: `chart`, `diagram`, `table`, `image`, `text`), derived
    from what it renders today; an explicit `overrides.style` /
    `values.style` that changes the look changes the motif (`stylish-panels`
    `ribbon` and `kpi-Nup` `tiles` are `tiles`, not `open-columns`).
    `analyze_deck_rhythm` adds `per_slide[].motif` (`none` for structural
    slides, hand-built grids and compose), `aggregates.motif_runs[]`
    (`{motif, start, end, len}`: 3+ consecutive content slides in one motif,
    whatever patterns drew them), `aggregates.motif_share` (share of the
    content slides per motif) and `aggregates.dominant_motif` (present when
    one motif covers more than half of 4+ content slides), and the
    recommendation codes `break_motif_run` and `motif_dominant`
    (`slide_index` -1). Their `recommended_break_patterns` — and `break_run`'s
    — now leave out the patterns that draw the motif being left. `chart` and
    `diagram` form a run only for the same pattern or chart type. A deck
    alternating `kpi-4up` / `stylish-panels` / `card-grid` is reported; one
    alternating chart / table / `card-grid` is not.
  - **`score_deck` composition.** New diagnostics `motif_run`,
    `motif_dominance` and `continuation_interrupted` (each a `warning` whose
    message ends in the suggested patterns). A motif run costs what a pattern
    run costs (10, plus 5 per slide beyond three) unless a pattern run already
    covers it; a dominant motif spread over more than one pattern costs 10; an
    interrupted continuation costs 10.
  - **Continued exhibits are one unit.** Slides whose titles carry a part
    marker — `Title (1/2)` / `(2/2)`, `[2 of 3]`, `– 2/3`, `(cont.)`,
    `(continued)` — count once in `pattern_runs` / `motif_runs` (`len` is now
    exhibits; the new `pattern_runs[].end` is the last slide index),
    `DECK_MONOTONY` and the DeckSpec `SEMANTIC_RHYTHM_MONOTONY`, whose message
    now names the run. A slide between two parts is reported:
    `analyze_deck_rhythm` recommendation `continuation_interrupted`, and the
    new DeckSpec warning `SEMANTIC_RHYTHM_CONTINUATION_SPLIT` at that slide.
  - **Composition faults lower the score.** New fit findings
    `HORIZONTAL_IMBALANCE` (content fills one side; the other 40%+ of the
    width is empty), `TEXT_WRAPS_NARROW` (a paragraph wraps to 5+ lines of at
    most 3 words; `fix.params.max_words`) and `SIBLING_SIZE_MISMATCH` (peer
    cells of one row render more than 8% apart; `fix.params.cells[].rendered_pt`).
    `VERTICAL_IMBALANCE` now reads the measured ink position: the content area
    ends above the takeaway band, a block hung from the body line is reported
    once it leaves 40% or more of the area empty beneath it, and so is a
    40%+ empty band between a block and a conclusion band
    (`empty_band_side: "between"`, new `empty_band_pct`). It is no longer
    suppressed by `SLIDE_UNDERUSED`. These four cost **25 points** on their
    slide (below `min_score` 80); `TEXT_WRAPS_NARROW` and
    `SIBLING_SIZE_MISMATCH` also count toward `max_problem_slides_pct`. None
    blocks by itself (DeckSpec severity `info`); a deck of them fails the
    score floor and reports one `QUALITY_GATE` error naming them. New advisory
    `fix.kind` `shorten_or_restructure`.
  - **Topic labels over a takeaway are findings.** `TITLE_NOT_ACTION` gains
    reason `topic_label`: a verbless, numberless title of at most four words
    on a slide that sets a `takeaway` ("Savings funnel"). It costs the review
    weight and counts toward `max_topic_title_pct`. A continuation marker is
    not a number in the claim.

- **2026-10-03 — `list_slide_kinds` reports per-field text budgets, measured on the template (`go-slide-creator-iubjb`).**
  - **New `template` argument and `fields: ["budgets"]`.** Either adds
    `slide_kinds[].budgets[]` — `{field, max_chars?, max_chars_per_line?,
    max_lines?, min_items?, max_items?, basis, note?}` — plus `budget_basis`
    and `takeaway_budget.max_chars`. `basis: "measured"` budgets (`title`,
    `subtitle`, `takeaway`) come from the template's own placeholders and
    takeaway band: the named template's, or with no `template` the tightest
    across the shipped templates (`budget_basis.templates`), so copy inside
    them fits every one. `basis: "fixed"` budgets are the compiler's own
    limits and hold on every template. The compact default response is
    unchanged. `json2pptx semantic kinds <kind> [--template <name>]` prints
    the same table.
  - **Budget statements agree.** Schema descriptions now state the budgets
    that were missing (`executive_summary` lead ≤90 / support ≤200 /
    `bottom_line` ≤160, `kpi_snapshot` value and delta ≤12, `bridge` label
    ≤40, `option_matrix` `highlight_label` / `corner_label` ≤24, `stat`
    combined label + context + source ≈120). The `closing` summary no longer
    quotes a character count (the title budget is per template), an `agenda`
    title or subtitle over its budget is reported as that budget rather than
    as a section count, and a `process` step past the flow box also names
    the numbered row's budgets (label 60, description 180).

- **2026-10-03 — `decision` and `option_matrix` take a combined recommendation (`go-slide-creator-3hcw6`).**
  - `option_matrix.recommended` (and `recommended_option`) accepts a list of
    option names or 0-based indices; each named row is highlighted. A single
    value compiles exactly as before.
  - `decision` accepts two or more `options[].recommended: true`, and a new
    slide-level `recommended` (a label, a 0-based index, or a list of them).
    It used to be refused with "requires exactly one option"; no recommended
    option is still an error.
  - With two or more recommended options and no authored `recommendation` /
    `takeaway`, the band reads `Recommended: A and B`. An authored one is kept.
    A list entry that matches no option reports
    `SEMANTIC_REFERENCE_UNRESOLVED` at `recommended[i]`.
  - `table-highlight` gains `values.highlight_rows` (0-based rows highlighted
    like `highlight_row`, each carrying `highlight_label`).

- **2026-10-03 — `image_case` takes `callouts` on its picture (`go-slide-creator-n3j96`).**
  - `callouts: [{label, x, y, units?}]` (up to 6; label ≤40 chars): `x` / `y`
    are the point the label points at, in fractions of the image (0–1 from
    its top-left corner) or, with `units: "px"`, the file's own pixels. They
    compile to `callout` overlays anchored on the pattern's picture
    (`anchor_image`); a point the cover crop hides reports
    `OVERLAY_TARGET_CROPPED` at `slides[i].callouts[j]`. Callouts without an
    `image`, without a label or numeric point, or outside the image are
    errors; the content fallbacks keep the labels as bullets.
  - Raw `overlays[]`: a `callout` whose `to` is an `anchor_image` point may
    omit `from` — the label is placed beside its target inside the picture's
    frame, clear of the other callouts. `anchor_image` addressing a cell that
    hosts a nested grid resolves to the one picture inside it.

- **2026-10-03 — `submit_visual_review` enumerates finding severities and categories (`go-slide-creator-lk37o`).**
  - `slides[].findings[]` is typed: `severity` (`P0`–`P3`) and `category`
    (17 values) are required enums whose descriptions give each value's
    meaning. A value outside them is rejected (`INVALID_PARAMETER` at
    `slides[i].findings[j].severity|category`, `details.allowed` listing the
    values) and nothing is recorded; it used to be recorded without comment.

- **2026-10-03 — Sparse content-sized pattern blocks are composed: one type step up, then the optical centre (`go-slide-creator-yhzxt`).**
  - **Default placement changed** for a slide's own pattern (or raw
    `shape_grid` with `vertical_align: "auto"` and no `bounds`) whose
    content-sized block needs **under 75% of the content area**: it no longer
    hangs from the body line over a blank lower half. Its text takes one step
    up the type scale (12→14pt, 14→18pt; 18pt and larger stays; display
    figures ×1.2 up to 48pt), its capped rows and row gap grow by the first of
    1.15× / 1.25× / 1.35× at which the stepped text fits, and the block sits
    at the optical centre (45% of the spare height above it, never above the
    body line). The step is all-or-nothing and is skipped when it would close
    two type levels onto one size, break a word or a KPI value that fit its
    line, need more than 1.35× the row, or take the block past 85% of the
    area; the block is then centred at its own sizes. One policy in the grid
    resolver, no per-pattern rule; visible on sparse `kpi-Nup`, `kpi-inline`,
    `icon-row`, `before-after`, `comparison-2col`, `stylish-panels`,
    `process-flow`, `quote-cluster`, `timeline-horizontal`, `value-chain`,
    `hero-detail`, `card-grid` and short `numbered-step-strip` /
    `framework-grid` / `strategy-house` slides.
  - **Unchanged:** a block needing 75% or more (dense slides), `bounds` /
    `max_height_pct`, an explicit `pattern.vertical_align`, nested cell
    patterns, compose segments and DeckSpec `regions` cells. The takeaway /
    source band keeps its place under the content.
    **`pattern.vertical_align: "top"` restores the previous look** (block on
    the body line at the pattern's sizes); `type_scale: "compact"` keeps the
    sizes and only places the block.
  - `kpi-inline` no longer expands with a 25% `bounds` band and
    `vertical_align: "top"`: its bar is one `max_height`-capped row with
    `vertical_align: "auto"`, so `expand_pattern` output for it has no
    `bounds`. Rendering inside a compose segment or a cell is unchanged.
  - `strategy-house` / `house_diagram`: height still spare after the text,
    padding, the 1:12 roof and the 1.2× pillars steepens the gable up to 1:8
    (at most 30% of the height available).
  - Findings: `grid_violation` no longer reports `content_top` for a
    composed block. `SLIDE_UNDERUSED` / `VERTICAL_IMBALANCE` rules and
    thresholds are unchanged; the composed geometry is what they measure.
    No field, enum or finding code was added.

- **2026-10-03 — DeckSpec findings: one address, one entry per cause, everything in the first response (`go-slide-creator-pilpn`, `go-slide-creator-c2j5b`, `go-slide-creator-ipahe`, `go-slide-creator-t0c1m`, `go-slide-creator-327g6`).**
  Applies to `validate_deck_spec`, `render_deck_spec`, `semantic validate`
  and `semantic render`; the raw-deck surfaces are unchanged.
  - **Breaking: a finding's address.** Every finding carries `path`, a JSON
    Pointer (0-based) into the spec that was sent, which always resolves
    there; `missing_path` when the field it is about does not exist yet
    (`path` is then its nearest parent); and `slide_number`, the 1-based deck
    position (absent on a deck-level finding and on an entry that spans
    slides). **Removed:** `evidence.path` and `where` on validate findings;
    `semantic_path`, `raw_path` and `slide_index` on render diagnostics.
    Pointers into the compiled deck (`raw_path`, `cell_path`, a raw fix's
    `path` as `fix_path`) are under `debug` only. Messages,
    `deterministic_blocking_reasons` and `error` use the same pointers
    (`BODY_TOO_LONG at /slides/1`), and "slide N" in a message is the
    finding's `slide_number` (it was `slides[N-1]`). `symptoms[].path` is a
    pointer too, and `symptoms[].message` is optional.
  - **New: `occurrences` and `paths`.** Findings with the same code and cause
    are one entry: `path` and the message are the first finding's,
    `occurrences` counts them, `paths` lists each, and `evidence.measured` /
    `evidence.allowed` are lists in that order when they differ per item. The
    suggested patch covers every item. A blocking finding folds only with the
    same statement about another item; an advisory also folds across slides
    and across the text it quotes.
  - **Fallback symptoms.** `BODY_TOO_LONG`, `SLIDE_TEXT_DENSE`,
    `TEXT_SIZE_OFF_TARGET`, `TEXT_BELOW_READABLE_MIN` and `density_exceeded`
    on a slide that has a `SEMANTIC_PATTERN_DEGRADED` or `SEMANTIC_DENSITY`
    finding are listed under that finding's `symptoms` instead of beside it;
    it becomes an `error` (`blocking: true`) when one of them blocks.
  - **A spec with spec-level errors is still evaluated.** Slides the errors do
    not touch are compiled, rendered into the scratch directory and reported:
    fit findings, titles, sources and the closing appear in the first
    response. A misspelled key with a `did_you_mean` is read under the
    intended name (what followed from its being dropped is no longer
    reported); another unknown key is left out and a finding that follows from
    it carries `evidence.caused_by`. `warnings[]` gains `measured with each
    misspelled key read as its did_you_mean (…)` and `checks_not_run: <paths>
    did not compile, …`; the deck-wide checks (rhythm, executive summary,
    quality gate) are skipped only when a slide was left out. A refused
    render reports the same findings.
  - **Every over-budget item at once.** `SEMANTIC_PATTERN_DEGRADED` is
    reported per item — decision option labels / details, process steps,
    executive-summary leads / supports — at the item's path with
    `evidence.measured`, `evidence.allowed` and `params.max_chars`, where one
    finding at the list named the first offender. Process steps are budgeted
    at the flow box's readable length for the step count (71 at eight steps),
    executive-summary points at the readable budget for the point count, and
    an over-count summary reports its count and its over-long points together.
    Count findings on `executive_summary` and `kpi_snapshot` carry
    `params.min_items` / `max_items`. `SEMANTIC_RHYTHM_MONOTONY` names its run
    in the message and in `evidence.run`.
  - **Unknown kinds and keys.** `SEMANTIC_UNKNOWN_KIND` carries
    `params.did_you_mean` (nearest kind, or the kind that hosts the chart /
    diagram type named: `funnel` → `chart_insight`, with `hosted_type` and
    `hosted_as`), its message leads with it, `evidence.available` is listed
    only when nothing is close, and `next_tool_call` is `list_slide_kinds
    {kinds: [<that kind>]}`. `SEMANTIC_UNKNOWN_FIELD` suggests by word family
    as well as spelling (`bulets` → `items`, `stages` → `steps`) and carries
    `did_you_mean` for top-level, `meta` and `structure` keys too.
    `SEMANTIC_UNKNOWN_ARCHETYPE` carries `evidence.available`.
  - **Placeholder copy blocks.** Any text field (`meta` included) holding a
    registered product placeholder — `__FILL__`, a recommend_visual recipe's
    title / alt text / sample source, an `<instruction>` hint — is a
    `SEMANTIC_WEAK_CONTENT` **error** (`blocking: true`,
    `evidence.placeholder: <marker>`) whatever `strict` is. The deck is still
    written; `deterministic_ready` is false and
    `deterministic_blocking_reasons` leads with `exemplar_content`. A
    recommend_visual recipe rendered verbatim and an unmodified `plan_deck`
    draft therefore no longer pass. Authored filler (`TBD`) stays a warning.
  - **MCP only:** `describe_command` is left out, and `next_tool_call:
    describe_finding` is given on the first finding of each code.

- **2026-10-03 — Native framework diagrams share the patterns' surface style (`go-slide-creator-amtkg`).**
  - **Default look changed** for `swot`, `business_model_canvas`, `pestel`,
    `nine_box_talent`, `porters_five_forces`, `value_chain`, `kpi_dashboard`
    and the panel family (`panel_layout` columns / rows, `icon_columns`,
    `icon_rows`, `stat_cards`): square corners (no `roundRect`), cards on the
    neutral `dk1` tints (4%; 8% for a panel header band and the value-chain
    margin; 16% for value-chain primary activities), no outline, bold
    left-aligned titles in the template's primary accent where it reads on
    the card (else a theme ink). No input field changed; labels, values and
    geometry are as before.
  - **One accent plus neutrals.** `swot` drops the second-accent tint of its
    negative half; `business_model_canvas` drops the deeper Value Proposition
    tint and now matches the `bmc-canvas` pattern; `value_chain` drops the
    accent1–6 rotation; panel bodies are no longer white boxes outlined in
    black; panel bullets take the text ink. Kept as data: nine-box score
    bands, Porter intensity tints (an unscored force is the neutral card, no
    `lt2` box with a `dk2` outline; connectors are `accent1`), heatmap
    scales, KPI / stat-card trend ink. `house_diagram`, `process_flow`,
    `pyramid`, `heatmap` and `stylish_panels` are not restyled (stylish
    panel bullets follow the shared bullet ink).
  - **`style.colors` is the opt-in to accent-tinted cards**, and now also
    applies to the panel family (header bands, stat cards), `kpi_dashboard`
    (cards) and `value_chain` (support bars and primary activities, each
    counted from the first entry), as it already did to `swot`, `pestel` and
    `business_model_canvas`. `["accent1","accent2"]` restores the two-tone
    SWOT. Rounded corners are not restorable.

- **2026-10-03 — `plan_deck` places or lists every clause of the brief, follows an enumerated outline, and accounts for the budget (`go-slide-creator-hf8tf`, `go-slide-creator-58qda`).**
  - **Every clause after the topic is a fact.** It is in a slide's
    `facts` or in `unplaced_facts`; a clause used to qualify only with a
    quantity, a name, a quote, an option or a recommendation, so `main risk
    is permitting delay` and `ask is introductions to two strategic
    partners` reached neither. Lists stay whole: a bare number rejoins the
    clause before it (`revenue last 5 quarters 41.0, 42.3, 44.1, 45.9, 48.2`
    is one series on one chart slot), a comma or colon inside brackets does
    not split (`(Q2: 63.0%)`), a short label keeps its clause
    (`recommendation: renegotiate now`, `source: …`), `Facts:` is dropped,
    and the items under a list header (`three options to fix margin: a, b,
    c`) are routed together to one slot whatever its capacity. deckspec: new
    slot `risks` (kind `table`) for a risk the brief names; the `cover` slot
    carries the topic and the source, which is also set as `meta.source`;
    `next steps …` routes to `closing`; an ask that names an amount routes
    to the ask, not a KPI card.
  - **New response field `constraints[]`** (`{kind, text, value}`; kinds
    `slide_count`, `template`, `audience`, `duration`, `structure`; omitted
    when the brief states none): instructions about the deck itself are
    lifted out of the brief before facts are read, so `9-10 slides` is no
    longer a fact on a KPI slot. Without `slide_budget` the stated count is
    the budget (`slide_budget` in the response is the effective budget;
    `slide_budget` default is now "the count the brief states, else 10");
    a stated audience fills `meta.audience` when `audience` is not passed;
    `template` and `duration` are reported only.
  - **Enumerated outlines.** A brief that lists its slides (`7-slide pitch:
    problem, solution, market size chart, traction KPIs, business model,
    team of 4, the ask`; `Slides: …`; numbered lines) gets one slide per
    listed item in the brief's order, in both formats, each with the kind /
    pattern the item names; deckspec slots `topic` and `agenda` are new for
    it. The outline is kept whole when it is longer than the budget.
  - **Budget.** No agenda or section dividers under 12 slides unless the
    brief asks (`with an agenda`, `include section dividers`); `no agenda`
    rules them out at any budget. Chapters were drafted from 8 slides and
    could displace content. **New always-present `budget`**
    `{requested, planned, content, structural, structural_slides[], cut[{what,
    reason}]}`, and **`budget_note` is now always present** (it was omitted
    when the plan used the whole budget) and opens `Planned N of M slides: X
    content, Y structural (…)`. The appendix is drafted at 12+ slides or
    when the brief asks for backup material.
  - **`validate_deck_spec`**: `SEMANTIC_WEAK_CONTENT` now also scans
    `meta.date`, `meta.source`, `meta.author`, `meta.audience` and the
    `meta.chrome` strings (`confidentiality`, `client_name`, `project_code`,
    `footer_date`); a draft's `meta.date: "__FILL__"` used to pass.
  - CLI: `plan-deck --audience`; `--slides 0` (the default) takes the count
    the brief states.

- **2026-10-03 — KPI rows: open strip, one baseline, short-region refusal; metric-list values stay on their ladder (`go-slide-creator-8zles`, `go-slide-creator-0cy3p`, `go-slide-creator-uj9zq`, `go-slide-creator-1vmsk`).**
  - New `overrides.style` on `kpi-2up`…`kpi-6up`: `open` (value and
    caption on the canvas between 0.75pt neutral hairline dividers) or
    `tiles` (tinted card under an accent rule, the previous look). Unset,
    plain value + caption cells render `open`; a row with an icon,
    `semantic_accent` or a non-uniform `cell_accent_mode` keeps `tiles`.
    `kpi-inline` `overrides.style` gains `open` and defaults to it for plain
    cells (`tinted` with icons / semantic or per-cell accents; `solid`
    unchanged). DeckSpec `kpi_snapshot` slides and `regions` `kpis` cells
    render the same way.
  - KPI cell text is top-anchored: values, captions, deltas and comparators
    share baselines across a row whatever the caption line counts. Top icons
    sit directly above the value at 1.1× its size.
  - A `kpi-Nup` row in an area too short for 40/14pt steps to 28/12pt, then
    24/12pt, then drops its vertical text margin. A row that still does not
    fit is refused: `fit_overflow` at `refuse` (error) on the pattern's
    `values` — `slides[i].regions[k]` on a DeckSpec `kpis` region — from
    `validate -fit-report`, `validate_input`, `validate_deck_spec`,
    `generate_presentation` and `render_deck_spec` alike. It used to render
    with the value over its caption and an info-level `fit_overflow` row
    finding. Authored `big_size` / `small_size` are measured as given.
    `kpi-inline` grows its 25% band to the row on short content areas instead
    of refusing a bar with a delta line.
  - `metric-list` default values stay on 40/36/32/28/24pt and never go under
    24pt: the value column widens from 28% up to 40% for a long value, the
    rows drop their vertical text margin at 24pt, and a list that still does
    not fit reports `BODY_TOO_LONG` naming the row count instead of
    shrinking the values. `overrides.value_size` is honoured as before.

- **2026-10-03 — Gantt timelines are drawn to scale on a labelled time axis (`go-slide-creator-o34er`).**
  - `timeline-horizontal` with `overrides.style: "gantt"` (and the DeckSpec
    `timeline` kind, which compiles to it when a milestone has an
    `end_date`) reads `date` / `end_date` as dates and positions each stop
    on a shared axis: a range is a bar from the start of `date` to the end
    of `end_date`, a stop without `end_date` is a diamond marker at its
    date, and a row of unit labels (days, weeks, months, quarters,
    half-years or years; at most 8) over a rule heads the track. It used
    to draw one identical full-width bar per stop and score 100.
  - Accepted date forms: `2026-03-15`, `2026-03`, `2026`, `Mar 2026`,
    `5 Mar 2026`, `Mar 5, 2026`, `Q1 2026`, `H1 2026`, and the yearless
    `Mar`, `Apr 30`, `Q2`, `H1` when no stop names a year.
  - New fit-finding code `TIMELINE_DATE_UNPARSEABLE` (action `review`,
    path `/slides/N/pattern`): a value that is not a date, an `end_date`
    before its `date`, or a yearless date beside dated stops gets no bar
    (the row keeps its label and date text) and is named as
    `values[i].date` / `values[i].end_date`. Such input stays valid.
  - The date text sits inside a bar that holds it, else beside the bar.
    `PATTERN_OVERCROWDED` counts a gantt as two cells per stop. An empty
    shape_grid cell keeps its `col_span` / `row_span` footprint on the JSON
    path (it was reset to 1×1).

- **2026-10-03 — Timeline diagram labels wrap and stagger before any truncation (`go-slide-creator-ze6qs`).**
  - The svggen `timeline` places event labels whole: one line above the
    marker, then staggered above / below, then wrapped onto two lines, then
    at a smaller shared size (down to the small label size). A date-only
    item is centred on its own marker when its neighbours are measured, so
    `examples/diagrams/timeline.json` no longer renders "Frontend D…".
  - A label that still cannot be shown is cut with an ellipsis and reported
    as `chart.label_truncated` / `diagram.label_truncated` with severity
    `shrink_or_split` (was `info`), at the item's path
    (`…/diagram_value/data/items/N`), with
    `fix.params: {original, truncated, font_size, diagram_type}`. Validate
    and render report the same labels. `label_position` `left` / `right` /
    `below` report a truncation at the same severity.
  - Descriptions under bars wrap in the slot between neighbouring described
    bars, and start below a row's staggered labels instead of beside them.

- **2026-10-03 — CLI: one flag convention, kind catalogue, PNG files, quiet logs, failed charts fail (`go-slide-creator-e6gsz`, `-e7jxr`, `-l7tg3`, `-92gox`, `-pikfw`, `-12dkn`, `-gr64x`).** SchemaVersion unchanged in this commit (the wave commit carries the bump). MCP tool shapes are unchanged except where noted.
  - **Flag convention on every subcommand.** The primary input is the first
    positional argument (`validate deck.json`, `generate deck.json`,
    `semantic render deck.yaml`, `render-thumbnails deck.pptx`,
    `score deck.json`, `get-started revise`); `--out <path>` names the output;
    `--format json|text` selects the output shape; `--verbose` enables INFO
    logs. The old spellings stay as deprecated aliases: `--json` / `--spec` /
    `--pptx` / `--slide` / `--images <file>` for the input, `--output` /
    `--output-dir` / `--out-dir` for the output, the boolean `--json` for
    `--format json`. Flags are accepted before or after positionals
    (`validate deck.json --json` works), `-h` / `--help` print to stdout and
    exit 0 on every command, and a stray extra argument is an error instead
    of being ignored.
  - **`json2pptx semantic kinds`** lists every DeckSpec slide kind with a
    one-line summary (~3 KB); **`semantic kinds <kind>`** prints required and
    typical fields, each field's type and budget, the `pattern` / `layout`
    compositions and a copy-ready YAML example (`--format json`: the
    `list_slide_kinds` entry with `item_schema` and `compositions`). It
    renders the `list_slide_kinds` handler's output; that tool's
    `cli_counterpart` is now `semantic kinds` (was `semantic schema`).
  - **`json2pptx get-started`** adds `"cli"` beside every `"tool"`: the
    command line for that step (`json2pptx semantic validate <deck.yaml>`),
    or an MCP-only note. The task is accepted positionally and an unknown
    task is refused (exit 1) instead of answered as `brief`. The MCP
    `get_started` response is unchanged.
  - **`json2pptx templates`** prints template names, one line each (name,
    aspect ratio, layout count, title / body font; under 2 KB;
    `--format json` → `{"templates": [{name, aspect_ratio, layout_count,
    title_font, body_font}]}`). **`icons search <term> [--limit N]
    [--set S]`** returns matching qualified names (name substring plus the
    business-concept index; `--format json` → `{query, names, total_count,
    matched_via?, concepts?}`). **`icons list --names`** prints only
    qualified names, one per line. Top-level help and each discovery
    command's `-h` state the output size class.
  - **`render-thumbnails --out-dir <dir>`** (alias `--out`) writes
    `slide-<index>.png` (0-based — the names `inspect` reads) and prints a
    manifest `{out_dir, slide_count, slides: [{index, path, sha256, bytes,
    width, height}], truncated?, source_hash}`; `sha256` is the hash of the
    file written. Without `--out-dir` the manifest points at the render-cache
    PNGs. `--base64` restores the old `png_base64` envelope. `render-slide`
    and `render-slide-from-json` take `--out <file.png>` and print the same
    manifest shape. A full-deck render removes `slide-N.png` files a previous
    run left in the directory.
  - **Output and logging.** INFO logs are off by default (`--verbose` or
    `JSON2PPTX_LOG_LEVEL=info` enables them) and an identical log line is
    written once per run. `generate` prints a one-line JSON result on stdout
    — `{"success", "output_path", "slide_count", "content_hash",
    "duration_ms", "warnings"}`, or `{"success": false, "error"}` — where the
    output path used to appear only in a stderr INFO line. Error envelopes of
    tool-backed commands (`render-*`, `describe-finding`, `score`, …) and
    the `semantic compile|render|explain` failure results go to stdout, and
    the envelope's `subcommand` is the command that ran (was `"mcp"`).
    `validate --format json` has one shape: a refused deck answers
    `{"valid": false, "findings": {ok, summary, findings: [...]}}` (was the
    bare envelope, whose `findings` is an array), and unreadable or malformed
    input is reported in that shape as `FILE_NOT_FOUND` / `FILE_READ_ERROR` /
    `INVALID_JSON` (with line and column) instead of a plain stderr line.
    `chart_count` / `diagram_count` (CLI and `validate_input`) now include
    charts and diagrams drawn by a slide-level pattern.
  - **Unrenderable charts.** Plain `validate` (and `validate_input` with
    `fit_report: false`) reports `diagram_render_failed` (`refuse`) at the
    chart's path with the renderer's suggestion; `generate` exits non-zero
    and leaves no deck when a chart or diagram fails to render, at every
    `--strict-fit` level and with `--partial`.
  - **Files left behind.** `semantic render` documents its
    `<deck>.pptx.authoring.json` sidecar in `-h`, takes `--no-manifest` to
    skip it, and removes a stale sidecar when the render ends without a deck
    at that path. LibreOffice profile directories (`json2pptx-lo-<pid>-*`)
    left in the temp directory by processes that are gone are removed by the
    next process that renders and by `purge-render-cache`. The layout-preview
    cache (`~/.cache/json2pptx/layout-previews`) is bounded: sets unused for
    30 days are removed and the rest is kept under 256 MiB, least recently
    used first.

- **2026-10-03 — Revising a stored DeckSpec: slide ids, move/copy, change classes, history, transactional patches (`go-slide-creator-1w3uo`, `-83kru`, `-v5e9h`, `-yxf1k`, `-rq1z9`, `-j77xe`, `-veqn2`, `-6ffgv`).** No new tools; new arguments and response fields on `validate_deck_spec` / `render_deck_spec` (and `explain_deck_spec`).
  - **Slide ids.** Every DeckSpec slide kind accepts an optional `id`
    (letter first, then letters, digits, `_`, `-`; unique). Stored decks
    assign `s1`, `s2`, … to slides without one. A patch path may name a slide
    by id (`/slides/s4/title`); index paths keep working. Render responses
    list `slides[{id, index, slide_number, kind}]`; render diagnostics carry
    `slide_id` and validate findings `evidence.slide_id`. A malformed or
    duplicate id is `SEMANTIC_FIELD_TYPE`.
  - **Patch ops** gain `move` and `copy` (`from` + `path`, RFC 6902).
  - **`changed_slides` changed meaning**: it is always present (`[]` when
    nothing changed) and lists only slides that LOOK different — `edited`,
    `inserted`, `restyled`. Slides that only shifted, moved or had notes
    edited are no longer in it. On `render_deck_spec` the baseline is the last
    rendered revision, so a first render lists every slide. New
    `slide_changes[{id, index, slide_number, change, was_index}]` classifies
    every affected slide (`edited | inserted | restyled | moved | renumbered |
    notes_only | removed`). `next_tool_call` asks for thumbnails of
    `changed_slides` only and is absent when a re-render changed nothing
    visible.
  - **`stored` and `revision`** on both responses. A patched render that is
    refused no longer stores the patch (`stored:false`); `dry_run: true`
    stores nothing; `fork: true` stores under a new `deck_id`; `restore: N`
    starts from a kept revision. `validate_deck_spec` still stores any spec
    that parses.
  - **Compact patch renders.** `deck_id` + `patch` on an already-rendered
    deck returns summaries for the changed slides only, with
    `diagnostics_omitted`; `verbose: true` restores the full response.
  - **`validate_deck_spec` reads the store**: `read: "spec" | "history" |
    <slide id or index>`, `find`, and `find` + `replace` (response fields
    `spec`, `slide`, `slide_ref`, `revisions`, `slides`, `hits`,
    `hit_count`).
  - **Thumbnail identity.** `render_deck_thumbnails` returns the image first
    rendered for a slide's visible content (slide part, layout, master,
    theme, media) at a density, in whichever deck revision it appears, so
    `content_hash` no longer changes when LibreOffice converts an unchanged
    slide differently; `force: true` re-renders and replaces it.
  - See [SEMANTIC_COMPILER.md](SEMANTIC_COMPILER.md#revising-a-stored-deck-deck_id).

- **2026-10-03 — Process layouts read as processes (`go-slide-creator-gm4q9`, `-j8t7o`, `-66ojb`, `-6shxx`, `-jz5r9`, `-v786r`).**
  - **`value-chain`** draws its steps as interlocking arrows — a pentagon,
    then chevrons — instead of rectangles with a 4pt arrowhead in the gap.
    Labels wrap at spaces inside the arrow's own text rectangle; the point
    gets blunter before a label shrinks, a label never goes below 12pt, and
    a word no arrow can hold is `TEXT_EXCEEDS_SHAPE`. New
    `overrides.style`: `"arrows"` (default) or `"boxes"` (the earlier
    look). `overrides.accent` now colours only the `boxes` connectors and a
    `cell_overrides` accent bar.
  - **`journey-maturity-model`** is an ascending staircase: each stage's
    header starts one rise above the last, its description hangs beneath
    it, and all columns end on one baseline. New `overrides.style`:
    `"staircase"` (default) or `"flat"` (the earlier look, with its
    connector arrows).
  - **`process-flow` / `process-flow-compact`** connectors are 32pt / 26pt /
    20pt long at up to 5 / 6 / 7–8 steps (the step gap is the connector's
    length, no longer the 12pt grid gap, and is not scaled with the template
    gutter) on a 2pt accent line with the large arrowhead. A decision whose
    longest word needs a wider diamond takes a wider column; one that still
    cannot fit is `TEXT_EXCEEDS_SHAPE`. Rows of only chevron / arrow steps
    are unchanged.
  - **`swimlane`** bounds every lane with full-width hairline rules; the
    actor label is unfilled bold text at the left, step tiles share one
    neutral tint and are content-sized inside their lane. New
    `values.flow`: the arrow order as `[lane, step]` pairs (0-based). New
    finding **`SWIMLANE_FLOW_AMBIGUOUS`** (`review`) when two lanes hold a
    step in one column and `flow` is not set.
  - **Native `process_flow` diagram** wraps into balanced rows (seven steps
    as 4 + 3, right-to-left on the second row with a straight drop between
    them) when one row would leave the steps too narrow for their labels
    at 18pt or for a description (1.75"); more than three rows go
    vertical. Fills, outlines and connectors are the `process-flow`
    pattern's: neutral steps with no outline, accent-outlined decisions,
    2pt accent connectors with the large arrowhead. The per-type accent
    tints (accent3 decisions, accent6 terminators, accent2 subprocesses)
    are gone.
  - **`shape_grid`**: a cell takes `bleed_left` / `bleed_top` (points) — its
    shape extends that far past the cell's left / top edge without moving
    any cell — and `inset_top` / `inset_bottom`, which pull the shape's edge
    in from the cell's. A row takes `rule` (`"above"` / `"below"` /
    `"both"`): a full-width hairline in the row gap that takes no height
    and no row index. A `connector` takes `head` (`"sm"` / `"med"` /
    `"lg"`, default `"med"`).
  - Row and cell addresses are unchanged in every pattern above: swimlane
    lane `i` is still grid row `i`, and journey-maturity keeps its header /
    description / marker rows (the marker row is omitted when no stage is
    `current`), so `links` and overlay `anchor_cell` references keep
    resolving.

- **2026-10-03 — The strategy house has a roof, and its levels follow the content (`go-slide-creator-vlef3`, `-bjxb9`, `-qad87`, `-x25dq`, `-8hmdq`).**
  - **One house builder.** The `strategy-house` pattern, the DeckSpec
    `pillars` kind and the native `house_diagram` are drawn by one builder:
    a gable-pentagon roof in the slide's accent carrying the objective (and
    the `roof_badges`, which used to be a separate grey strip above the
    banner), neutral pillar and band surfaces, levels sized from their
    text. `house_diagram` no longer gives each pillar its own pastel hue or
    stops at the top third of its placeholder. Existing inputs render with
    the new roof; no field was removed.
  - **`strategy-house` values.** `foundation` accepts a string (unchanged)
    or a list of 1–3 levels, each a string (band) or a list of 2–5 short
    strings (a row of cells, ≤40 chars each):
    `"foundation": ["Shared platform", ["People", "Data", "Controls"]]`.
    New optional `beam` (≤140 chars): a band between roof and pillars.
    Validation refuses more than 3 levels (`max_items`), more than 5 cells
    in a level (`max_items`) and cell counts that cannot share a column
    grid with the pillars (`count_mismatch`). `cell_overrides` indices:
    0 roof, 1..N pillars, foundation cells in reading order, beam, roof
    badge line — unchanged for a one-band house.
  - **DeckSpec `pillars`.** `foundation` takes the same string-or-list
    shape and `beam` is a new field; `foundation[i]` / `foundation[i][j]`
    map to the same paths in the compiled pattern values. The kind example
    is four uneven pillars over a two-level foundation.
  - **New advisory `HOUSE_SHAPE_FORCED`** (action `info`): a foundation
    band that joins 3–5 short items with separators, or a pillar with no
    body beside pillars with 3+ bullets. A house whose levels do not fit
    its region reports `BODY_TOO_LONG` (roof flattened, then pillars
    squeezed) instead of clipping.
  - **`plan_deck`.** A drafted strategy-house skeleton has as many pillars
    as the brief names (an enumerated list after "pillars" / "themes", or a
    stated count of three to five); a DeckSpec `pillars` slot's guidance
    names the count.
  - **`house_diagram` data contract.** `floors` is documented and drawn:
    levels under the pillar row, each a string or `{label, items?}` (band)
    or `{sections: [...]}` (row of cells); with no `sections`, `floors`
    lists every level in order. String floors used to vanish and object
    floors beside `sections` used to hide every pillar. Any other shape — a
    non-list `floors`, a number or nested-list floor, an object with
    neither or both of `label` / `sections`, non-string `items`, the pillar
    row given twice, more than 12 cells in a level, cell counts with no
    common column grid — is refused by validate and generate at its field
    with the expected shape.
- **2026-10-03 — One finding set and one severity model for a DeckSpec (`go-slide-creator-x9rhq`, `-oh3qr`, `-2dit4`, `-3rn3s`, `-uon4b`).**
  - **With the deck store.** `validate_deck_spec`'s scratch render stores no
    artifact, marks no revision as rendered and does not move the
    `changed_slides` baseline; `dry_run`, `stored`, `revision`, `slide_changes`
    and `slide_id` behave as before, and the envelope carries them beside
    `template` / `template_source` / `warnings` / `waivers`. A one-off
    `template` on a bound `deck_id` reports every slide `restyled`, and so does
    the next render on the bound template. A compact patch render keeps
    `waivers[]` and every `blocking: true` diagnostic. The `pillars` example in
    `list_slide_kinds` / `semantic kinds pillars` has at most two bullets per
    pillar (a third flattened the roof on the default templates, which
    validate now reports).
  - **Same findings from validate and render.** `validate_deck_spec` and
    `json2pptx semantic validate` run the render into a scratch directory and
    report its diagnostics, so for one spec revision and template they return
    the findings `render_deck_spec` / `semantic render` return (code, path,
    severity). Geometry advisories (`SLIDE_UNDERUSED`, `SPARSE_FILL`,
    `sparse_layout`, …) and generation-only findings (`title_wraps`,
    `contrast_predicted`, `chart.*`) therefore appear at validate too. A
    refused render now also reports the fit findings on the other slides, a
    spec that does not parse gets every spec-level finding from render (it
    listed only the parse errors), and a spec that does not compile gets the
    compile diagnostics, post-compile preflight included, from validate.
    Validation takes about as long as a render.
  - **Severity says whether a finding blocks.** New `blocking` boolean on
    every DeckSpec finding (`diagnostics[].blocking`, envelope
    `findings[].blocking`), true exactly when `severity` is `error`. A fit
    finding the quality gate blocks on is an `error` (a blocking
    `BODY_TOO_LONG`, `NO_EXECUTIVE_SUMMARY`, `CLOSING_WITHOUT_NEXT_STEPS`,
    `takeaway_missing`, `accent_overload`, any `shrink_or_split`); all other
    fit findings are `info`. `deterministic_blocking_reasons` are now
    `CODE at path` per blocking finding and no longer the gate's sentences.
    New code `QUALITY_GATE` (error, at `slides`) carries a gate criterion no
    single finding accounts for. `validate_deck_spec` `ok` is false exactly
    when the render would not be `deterministic_ready`.
  - **CLI.** `semantic render` exits 0 exactly when the deck was written and
    no blocking finding remains — also under `--output-validation warn|off` —
    and prints `ok: false` plus `error` otherwise. `semantic validate` gains
    `--template` and `--templates-dir`, and its envelope gains `template`,
    `template_source`, `warnings[]` and `waivers[]`.
  - **Template.** `validate_deck_spec` echoes `template` and `template_source`
    and warns in `warnings[]` when the spec pins none; it accepts `base_dir`.
    `get_started`'s `validate_deck_spec` example passes `template`. A
    `deck_id` is bound by the first `template` argument (or `meta.template`);
    a later different `template` argument renders that call only and warns,
    and the deck changes template by a patch to `/meta/template`. It used to
    adopt the last render's template.
  - **Waivers.** New `meta.waivers: [{code, reason}]` for
    `NO_EXECUTIVE_SUMMARY`, `CLOSING_WITHOUT_NEXT_STEPS`, `TITLE_NOT_ACTION`,
    `takeaway_missing`; a non-executive `meta.archetype` (`sales_pitch`,
    `project_roadmap`, `market_analysis`) waives `NO_EXECUTIVE_SUMMARY`. A
    waived finding is an `info` with `waived`; results record `waivers[]`
    `{code, reason, source, findings}`.
  - **Root cause.** A slide whose pattern lacks height reports one blocking
    `BODY_TOO_LONG` at the slide with the per-field
    `TEXT_BELOW_READABLE_MIN` refusals under `symptoms[]`
    (`evidence.symptoms`), in place of one info and one error per field.
  - **Raw slides.** Pattern-value and chart / diagram data-contract errors on
    a `raw_json2pptx` slide are reported by validate and render at a path
    inside the slide (`slides[i].slide.pattern.values.<key>`,
    `slides[i].slide.content[j].diagram_value.data…`) instead of surfacing
    only as a render error string.
  - **describe_finding** adds `blocks` (`always` / `sometimes` / `never`) and
    `blocks_when`.
  - Findings whose raw path maps to no DeckSpec field carry the slide's path
    as `semantic_path` instead of none.

- **2026-10-03 — framework-grid and dual-org-ladder no longer fill every cell (`go-slide-creator-rpz53`).**
  - `framework-grid` renders unfilled labels and cards with hairline rules
    between the dimension rows. New `overrides.style`: `open` (default) /
    `tiles`; new `rows[].highlight` (boolean, at most one) tints one row.
  - `dual-org-ladder` keeps tiles for the two org headers only; roles are
    open entries joined by a pairing line. New `overrides.style`: `open`
    (default) / `tiles`; new `rows[].highlight` (boolean, at most one) tints
    one pair. `show_connectors: false` drops the pairing line.
  - `dual-org-ladder` four-row budget re-measured: about 62 title characters
    per role (was 65), 47 each when name and title are both long (was 49);
    `BODY_TOO_LONG` reports past them.

- **2026-10-03 — matrix-2x2 draws crossing axes (`go-slide-creator-jnkiq`).**
  - `matrix-2x2` renders two axis lines crossing through the matrix with
    open quadrants; the y-axis title with its high / low ends runs along the
    left edge and the x-axis title with its low / high ends along the bottom.
    New `overrides.style`: `open` (default) / `tiles` (the previous four
    filled tiles with arrow axes).
  - New quadrant field `highlight` (boolean, at most one across the four —
    a second is `invalid_shape`): an accent tint, the only filled area.
  - Quadrant copy budgets are unchanged; the open quadrants are larger.

- **2026-10-03 — stylish-panels and before-after are open columns (`go-slide-creator-xvpu2`).**
  - `stylish-panels` renders each column as a heading over an accent rule
    and an open bullet list. New `overrides.style`: `open` (default) /
    `ribbon` (the previous ribbon header over a body tile); setting
    `overrides.ribbon` alone still selects ribbons. New
    `values[].highlight` (boolean, at most one): that heading takes the
    solid accent.
  - `before-after` and `before-after-compact` render each state as a heading
    over a rule (neutral for before, accent for after) and an open bullet
    list; the chevron is kept. New `overrides.style`: `open` (default) /
    `panels`; new `overrides.emphasis`: `before` / `after` fills that heading
    with the solid accent.
  - Bullet budgets are unchanged (the open blocks are exactly as tall as the
    tiled ones).
  - Fit findings: `SLIDE_UNDERUSED` / `sparse_layout` count the unfilled text
    cells of the open-by-default patterns by their content-sized slot;
    `pattern_overcrowded` counts text cells for `comparison-2col`,
    `icon-row` and `card-grid`, whose recommended maximum is now 12.

- **2026-10-03 — comparison-2col rows are open (`go-slide-creator-zawui`).**
  - `comparison-2col` renders headers as bold headings over an accent rule
    and body rows as unfilled text separated by hairline rules, aligned
    across the two columns. New `overrides.style`: `open` (default) /
    `tiles` (the previous filled tiles and zebra striping).
  - New `rows[].highlight` (boolean, at most one) tints a row; new
    `overrides.highlight_column` (`left` / `right`) gives a column a solid
    accent header and an accent tint band. Setting both is `invalid_shape`.
  - `overrides.connectors` keeps the centre gutter and badge in the open
    style, without the left stripe, right tint and joining rule (those stay
    in `tiles`). `row_fill` is unchanged. Per-cell copy budgets are unchanged
    (the open block is as tall as the tile block). `pattern_overcrowded`
    counts only text cells for this pattern.

- **2026-10-03 — quote-cluster reads as quotes (`go-slide-creator-5cie9`).**
  - `quote-cluster` renders open quotes by default: an accent opening quote
    mark, the italic quote, and one attribution line (bold name, title), with
    no tile. New `overrides.style`: `open` (default) / `bubble`
    (speech-bubble shapes with the attribution under the tail; 7–8 quotes
    take four columns) / `tile` (the previous tinted tiles with accent
    names).
  - New `quotes[].highlight` (boolean, at most one — a second is
    `invalid_shape`): the highlighted quote is the only accent-coloured
    element (tint band and accent mark in `open`, solid accent fill in
    `bubble` / `tile`).
  - Copy budgets are unchanged (re-measured): 4–6 quotes about 161 text
    characters beside maximal attributions; 7–8 about 81 beside a name of
    about 20 and a title of about 27 characters.

- **2026-10-03 — icon-row is open by default (`go-slide-creator-hjqn2`).**
  - `icon-row` renders accent icons and captions on the slide with no
    container. New `overrides.style`: `open` (default) / `tile` (the previous
    neutral tile under an accent rule). New optional `values[].description`
    (≤80 characters, one line under the caption). `overrides.icon_size` is
    the icon height in points in the open style (default: 26% of the content
    area height, 40–88pt); captions default to 14pt bold there.
  - Items carrying a `secondary` chart render as tiles in either style.
    Open rows that do not fit the content area report `BODY_TOO_LONG`.

- **2026-10-03 — card-grid takes any card count (`go-slide-creator-0w4va`).**
  - `card-grid` `values.columns` and `values.rows` are optional. Omitted,
    the cards are arranged from their count (5 as 3 + 2, 7 as 4 + 3, 11 as
    4 + 4 + 3); with one given the other is derived; with both, the grid only
    has to hold the cards and a last row that is not full is left short at
    the same card width. New `overrides.last_row`: `center` (default) /
    `left`. Inputs whose count equals `columns × rows` render as before.
  - Fewer cards than `columns × rows` is no longer an error. More cards
    than the grid holds is still `count_mismatch` (message "cells holds N
    cards but the grid has room for M"), without the `wrong_pattern` swap
    hint it used to carry. An explicit `"columns": 0` / `"rows": 0` now
    means "not given".
  - DeckSpec: `comparison` with 6–12 columns (each column's items joining to
    at most 160 characters) and `decision` with 7–12 options (each with a
    detail of at most 160 characters, label at most 80) compile to
    `card-grid` instead of falling back to bullets.

- **2026-10-03 — Composition overrides compile to what explain reports (`go-slide-creator-vj549`).** SchemaVersion unchanged (no new tools, codes or fix kinds).
  - A `pattern` / `layout` override listed in `compositions[]` is honoured
    only when the slide actually compiles to it, and the compiler is held to
    it: `layout: "content"` emits the kind's source-complete native bullet
    slide with no pattern on every visual kind, and a process `pattern`
    (`numbered-step-strip`, `process-flow`, `process-flow-compact`) or
    comparison `pattern` (`stylish-panels`, `card-grid`) selects that
    compiler instead of the one the body implied. `explain_deck_spec`
    `pattern` / `layout` and `explanation_summary` now equal the compiled
    slide; a process slide used to report `layout: content` or
    `process-flow` and render the numbered strip.
  - A listed override this payload cannot take (described steps longer
    than the 80-character flow box asked for `process-flow`; a 3-option
    `decision` asked for `card-grid`) is reported as
    `SEMANTIC_PATTERN_NOT_AVAILABLE` at `slides[i].pattern` / `.layout`
    with the measured reason, the
    composition the slide compiles to instead, and `fix.params.allowed`
    limited to the values this payload does take.
  - `executive_summary` and `next_steps` accept the `pattern` / `layout`
    override their `compositions[]` already listed (it was refused as
    `SEMANTIC_UNKNOWN_FIELD`). The process `numbered-step-strip` reason reads
    3-6 steps (the compiler's bound), not 3-7.

- **2026-10-03 — Generate-time grid findings carry validate's path at any nesting depth (`go-slide-creator-epch2`).** SchemaVersion unchanged (no new fields, codes or fix kinds).
  - A finding or refusal raised while generating a nested sub-grid (a
    nested compose segment, an authored `grid` cell) — `TEXT_EXCEEDS_SHAPE`
    on a native diagram, `DIAGRAM_REGION_TOO_SMALL`, `table_rows_truncated`,
    svggen `chart.*` / `diagram.*` — is reported at the full nested path
    (`.../cells/{c}/grid/rows/{r}/cells/{c}/...`) instead of a second,
    top-level cell path, so it de-duplicates against validate's.
  - Those paths, and validate's grid-table preflight path, index the
    authored cell (`rows[r].cells[i]`) rather than its resolved column,
    which differ after a column-spanning cell — every horizontal compose
    segment after a multi-column one. Validate now also dry-renders the
    diagrams in such segments (it looked their bounds up by the wrong
    column and skipped them).

- **2026-10-03 — Divider titles keep words whole on stand-in faces; KPI captions keep their role in the rendered-shape scan (`go-slide-creator-akues`, `go-slide-creator-ntvhh`).** SchemaVersion unchanged (no new fields, codes or fix kinds).
  - The divider longest-word guard measures the word as it renders
    (inherited all-caps, weight, letter spacing) against the box's written
    insets, with the shape writer's word slack (20% for a host-dependent face
    such as Abstract's Tenorite). "BOTTLENECK" / "COMMITTING" on Abstract
    render at 37–38pt instead of breaking at 43.5pt. A word too wide even at
    28pt is refused as `TITLE_TRUNCATED` by validate and generate alike, the
    message naming the word and `max_chars` stopping before it.
  - The generated-shape `TEXT_BELOW_READABLE_MIN` scan no longer holds a
    shape_grid paragraph with a known source role to the body floor (the
    role-aware written-run check owns it): a 10.08pt KPI caption under its
    figure is not "body text below 12pt".

- **2026-10-03 — Whole-exhibit image fit for image cases; shared-cell readability repairs budget the field they edit (`go-slide-creator-zifd3`, `go-slide-creator-ifcng`).** SchemaVersion unchanged (pattern values and DeckSpec payload only; raw input-schema fingerprint unchanged).
  - `image-text-split` `values.image` gains `fit`: `"cover"` (default,
    unchanged — fills the frame and crops the long axis) or `"contain"`
    (keeps the whole picture, centred). Any other value is `UNKNOWN_ENUM` at
    `image.fit`. DeckSpec `image_case` `image: {path|url, alt, fit}` carries
    it to the pattern (and to the two-column fallback's `image_value.fit`);
    a `regions` image region takes it too. A screenshot's header and
    action row no longer disappear under the default crop.
  - `TEXT_BELOW_READABLE_MIN` on a shared grid cell (predicted autofit
    shrink): `fix.params` keep the cell's `max_chars` and add `edit_text` +
    `field_max_chars` (the paragraph whose cut, re-measured on the
    re-expanded slide, clears the cell) or `repair: "composition"` when no
    single field can within half its length. `validate_deck_spec` patches
    `edit_text`'s field with `max_chars` = `field_max_chars` and reports the
    cell's as `cell_max_chars`; a composition repair carries no `max_chars`
    and prefers the native-layout switch.

- **2026-10-03 — Short charts keep their value labels and report a collapsed plot; region chart shares count decoration (`go-slide-creator-qpd9c`, `go-slide-creator-9re9p`).** SchemaVersion unchanged (no new fields, codes or fix kinds).
  - svggen vertical bar / line / area charts lower the plot's top edge so the
    topmost value label (a stack's total, a line point's label) stays on the
    canvas; in a 61pt region it was clipped by the viewBox with no finding.
  - The same charts report `chart.plot_area_collapsed` (`shrink_or_split`,
    `fix.kind: increase_canvas`, `params.height_ratio`, `plot_height_px`,
    `min_plot_height_px`, `alternative: side_by_side_or_split_slide`) when
    the plot left under the title, legend, axis labels and label headroom is
    under 2 tick-label lines (labelled) or 4.8 (value axis, three ticks).
    validate_deck_spec / validate_input report it from the dry render, so
    validate and render agree; the message names the side-by-side
    alternative.
  - `regions`: an unset chart share in a vertical group is raised to what
    its decoration needs, measured on modern — labelled bar 45%, labelled
    line 50%, +15% for a value axis, +20% for a legend (stacked, or more
    than four series), +10% for a chart title, a region heading 15% —
    instead of a flat 30%. The chart yields: shares are first raised to
    every region's floor (chart 30%), and the chart then takes the rest only
    from what the others hold above their minimums, so a timeline or stat is
    never squeezed under its own minimum to feed it. A chart above a
    stat-and-timeline band (main_top) that cannot fit reports the finding.

- **2026-10-03 — One data rule for the deck source and `DATA_WITHOUT_SOURCE` (`go-slide-creator-q2emv`, `go-slide-creator-1jtn7`).** SchemaVersion unchanged (no new fields, codes or fix kinds).
  - The rule that decides whether a slide shows data now reads `shape_grid`
    cells (tables with figures, chart diagrams, cell-hosted data patterns,
    nested grids) and treats a `table-highlight` whose text-scale cells hold
    a figure as data. DeckSpec `table`, `regions` and quantitative
    `option_matrix` (`scale: "text"`) slides therefore take `meta.source`
    once (an explicit slide `source` still wins) and draw
    `DATA_WITHOUT_SOURCE` at `slides[N].source` when neither is set.
    Harvey / RAG matrices and word-only tables stay exempt. New
    `fix.params.data` value `"a matrix of figures"`. The regions-only
    meta.source copy in the semantic compiler is gone; the shared rule
    covers it.

- **2026-10-03 — `timeline-horizontal` dots fit is monotonic in height; regions timeline minimum 55% → 45% (`go-slide-creator-wj8uz`).** SchemaVersion unchanged (no new fields, findings or fix kinds).
  - In a short area (regions cell, compose segment) the dots layout trims
    before it overflows: after the 14 → 12pt label step the date and stop
    cells drop their top / bottom text inset (outer side first), so the date
    row is its 12pt line instead of a fixed 47pt. A timeline that still does
    not fit scales whole and reports `BODY_TOO_LONG`; its labels were laid
    out in zero height at 25% of a stack and passed validation unread. More
    height never turns a fitting timeline into a refused one. Whole-slide
    timelines are byte-identical.
  - `regions`: an unset timeline share is raised to 45% (was 55%), +10% for
    a heading — measured on every shipped template and p-style.

- **2026-10-03 — svggen diagram and chart data keys are validated at every level (`go-slide-creator-x9s5i`).**
  - Every registered svggen type now has a closed `DataSchema` beside its
    parser (timeline, venn, org_chart, gantt, matrix_2x2, fishbone,
    waterfall, funnel, gauge and treemap gained one; charts already had a
    top-level one), and the unknown-key check now descends into nested
    objects and lists (`series[]`, timeline `items[]`, venn `circles[]` /
    `intersections`, org `root.children[]`, ...). A key the renderer does not
    read — timeline `items[].when`, venn `circles[].title`, bubble
    `series[].sizes` — is refused by `validate`, `validate_input` and
    `generate` in a body placeholder (where it used to degrade to a "Data
    unavailable" image), a `shape_grid` cell and a `compose` segment:
    `unknown_key` at the key's JSON Pointer with `rename_field {from, to,
    accepted}` when a did-you-mean exists, else `use_one_of {available}`.
    The same key repeated across one list is reported once. A timeline,
    venn, org chart, gantt or fishbone payload whose labels all parse empty
    is refused too (`INVALID_SLIDE`, `provide_value`).
  - svggen `ValidationError` gains optional `expected`, `did_you_mean` and
    `occurrences` fields on `UNKNOWN_FIELD` errors.
  - `get_diagram_capabilities`: matrix_2x2 `optional_fields` listed
    `top_left` / `top_right` / `bottom_left` / `bottom_right`, which the
    svggen renderer never read (they belong to the `matrix-2x2` pattern); it
    now lists `points`, `quadrants`, `x_axis_label`, `y_axis_label`,
    `quadrant_labels`, `highlight_quadrant`.
  - Docs: pie / donut examples used `series: [{name, value}]`, which svggen
    always refused; they now use `categories` + `values`. The gauge README
    example dropped the undrawn `target`.
  - No schema version change: no field, enum or response shape of the deck
    engine changed.

- **2026-10-03 — Narrow regions keep words whole; native diagrams report the ones they cannot (`go-slide-creator-v74wv`).**
  - The writer's margin clamp now leaves 5% of room over a word's measured
    width (20% for a host-dependent theme face measured in the Liberation
    Sans stand-in), counts a paragraph's `marL` / `marR` against the line,
    measures a `trapezoid`'s real text rectangle, and writes explicit zero
    insets when it takes every margin to zero (they used to fall back to the
    0.1" renderer default). A timeline in a 33% column ("Desig / n"), a
    pyramid apex in a 33–50% compose column ("Stra / teg / y") and a native
    value chain at 70% ("Sourcin / g") render their words whole.
  - `TEXT_EXCEEDS_SHAPE` gains a native-diagram source: validate lays the
    diagram out in its placeholder / region with the generator's builders
    and scans the written shapes; generation scans the group it writes. One
    finding per diagram at the authored diagram path, `pattern` = diagram
    type, `fix.kind` `widen_shape_text_area` with `params.diagram_type`,
    `params.words`, `word`, `required_pt`, `available_pt`, `hint`.
  - The geometry detector no longer reports a word the writer's autofit
    shrink keeps on one line (above 12pt, down to 12pt / 60%). No input
    field changed (fingerprint unchanged).

- **2026-10-03 — stat-hero sizes to its cell; unset region shares keep each kind readable (`go-slide-creator-hidji`, `go-slide-creator-umev3`).** SchemaVersion unchanged (no new fields, tools or fix kinds).
  - `stat-hero` sizes its figure to the rectangle it is expanded into: 120pt
    on a whole slide (unchanged), and in a compose segment, regions cell or
    grid cell the largest size whose stack writes unshrunk with no word of
    the number wrapped — 120 → 40pt at the 18/14pt label/context, 40 → 28pt
    at 14/12pt, then without the top/bottom text inset. Authored sizes are
    kept. A stack that does not fit even then reports `BODY_TOO_LONG`. The
    shrunk 120pt figure used to be drawn over its own label.
  - `recommend_visual` compose recipes no longer add `overrides.value_size`
    to a `stat-hero` segment, and a `regions` stat no longer carries a fixed
    36/16/14pt `overrides` set (both drafts from `plan_deck` included).
  - `regions`: an unset share in a vertical group (rows; a main_left /
    main_right stack; main_top / main_bottom's main row versus its band) is
    raised to its kind's readable minimum — stat 30% (35% with context),
    timeline 55%, table 15% per line with the header, chart / kpis 30%,
    +10% for a heading — taken from the other unset shares. Authored shares
    are kept. Drafted regions slides validate on every shipped template.

- **2026-10-03 — Native diagram data keys are validated; region diagrams with unknown types are refused at validate (`go-slide-creator-hdx2l`).**
  - Every native diagram type except `business_model_canvas` has a closed
    data contract (`internal/generator/native_diagram_schema.go`): the keys
    its builder reads at each level, plus documented styling keys it ignores.
    Any other key — e.g. pyramid `levels[].title`, house
    `sections[].title` / `bullets` — is refused by `validate`,
    `validate_input` and `generate` in a body placeholder, a `shape_grid` cell
    and a `compose` segment alike, instead of rendering blank labels. The
    diagnostic is `unknown_key` at the key's JSON Pointer with fix
    `rename_field {from, to, accepted}` when a did-you-mean exists, else
    `use_one_of {available}`. A payload whose labels all parse empty is
    `INVALID_SLIDE` (`provide_value`).
  - `validate` / `validate_input` now check `compose` diagram segments (they
    were skipped) and refuse a region diagram whose type no renderer owns
    (`UNKNOWN_ENUM` at `.../diagram/type`, with `did_you_mean`); `generate`
    already aborted on both.
  - No schema version change: no field, enum or response shape changed.

- **2026-10-02 — Schema 4.159.0 · plan_deck plans same-slide regions (`go-slide-creator-vae7f`).**
  - A bounded cue grammar reads region clauses: a segment that starts with a
    position (left, right, top, bottom, upper/lower left/right, centre),
    optionally a share ("two-thirds", "half", "a third", "60%,"), and names a
    visual (chart, KPI / metric, KPIs, timeline, table, image, text). Two or
    three such clauses in a supported arrangement draft one mixed slide; the
    clauses (and a lead-in such as "divide the canvas into three regions")
    are taken out of normal fact routing, so they no longer land on the
    closing slide or in `unplaced_facts`.
  - `format:"deckspec"`: a `regions` slot (new slot enum value) drafts a
    `kind: regions` slide — arrangement, one fillable region per clause,
    authored shares — and carries `regions[]` {path, position, role
    (main / supporting), kind, visual, size_pct?, facts}. It ranks with the
    close, so a short budget keeps it.
  - `format:"raw"`: a `composition` slide (new `narrative_role`) after the
    opening, with an empty `recommended_pattern`, a skeleton that is the
    shape_grid the regions kind compiles to, and `regions[]` with each
    region's cell path.
  - New top-level `unsupported_regions[]` {text, reason}: a visual no region
    kind draws (drafted as a text region) or positions outside the supported
    arrangements (no regions slide; the clauses are planned as ordinary
    facts).
  - Unset region shares now split by kind (a stat takes less than the
    timeline or table stacked with it, a chart more) instead of equally.

- **2026-10-02 — Schema 4.158.0 · DeckSpec `regions` kind: several typed visuals on one slide (`go-slide-creator-fn2ka`).**
  - New slide kind **`regions`**: one title, takeaway and source band over
    2–3 typed regions. `arrangement` is `columns` / `rows` (2–3 regions,
    `size_pct` = width / height) or `main_left` / `main_right` / `main_top` /
    `main_bottom` (exactly 3: `regions[0]` is the main region, its
    `size_pct` its share, default 60; `regions[1..2]` stack beside it). Each
    region is `{kind, size_pct?, heading?, source?, …}` with kind `chart`,
    `stat`, `kpis`, `table`, `timeline`, `image` or `text` and the fields of
    the like-named slide kind. `list_slide_kinds` publishes the kind, its
    example and an `item_schema` whose `regions` items are a `oneOf` of seven
    closed region variants; `arrangement` carries an `enum`.
  - Compiles to one `blank-title` shape grid at the authored shares (svggen
    chart cells, nested `stat-hero` / `kpi-Nup` / `timeline-horizontal`
    patterns, native tables, pictures, text boxes); region sources join the
    slide source line and a data region without one takes `meta.source`.
  - Every region rule is an error at `slides[i].regions[k].<field>`
    (`SEMANTIC_UNKNOWN_FIELD`, `SEMANTIC_REQUIRED`, `SEMANTIC_DENSITY`,
    `SEMANTIC_UNKNOWN_KIND`, chart series checks): a region has no fallback.
    The post-compile preflight now also validates patterns nested in grid
    cells, and grid findings (JSON Pointer paths) map back to the region.
  - A shape-grid table cell too short for its rows reports
    `table_rows_truncated` (refuse) instead of rendering "…and N more rows"
    silently: generation refuses the slide, and validate predicts it in the
    cell generation lays out. Validate also measures the text of patterns
    nested in grid cells for `TEXT_BELOW_READABLE_MIN`, so it refuses what
    render refuses. Raw PresentationInput fields are unchanged (fingerprint
    unchanged).

- **2026-10-02 — Default chart precision keeps small rates true; negative bar labels clear the category names (`go-slide-creator-6te2e`, `-5na8e`).**
  - With no `data.data_labels.format` / `style.value_format`, labels take the
    fewest decimals — one precision per chart, now up to 4 instead of capped
    at 2 — that keep every label distinct and print no nonzero value as zero.
    A failure-rate line `[0.035, 0.030, 0.025, 0.022]` read
    `0.04 0.03 0.03 0.02` (the threshold week and the week below it
    identical, a 37% fall shown as 50%); it now reads
    `0.035 0.030 0.025 0.022`. An explicit format still wins.
  - Value-labelled vertical bar charts reserve measured room below the
    lowest negative bar for its label, so `[9, 4, 0, -2]` no longer prints
    "−2" over "East" when the domain floor lands on a tick. The zero baseline
    and the positive top headroom are unchanged. No response-shape or
    `SchemaVersion` change.

- **2026-10-02 — Composed slides are fingerprinted by structure (`go-slide-creator-dzv7d`).**
  - `analyze_deck_rhythm` `per_slide[].pattern` (and so `pattern_runs[].name`,
    the `break_run` message, `score_deck`'s composition `pattern_run`
    diagnostic and `score_candidates`' rhythm notes) for a `compose` slide is
    no longer the bare `compose` but its structure:
    `compose:<v|h>[<region>+<region>…]`, each region the visual family of its
    pattern (`kpi`, `card-grid`, `pull-quote`, …), `chart` / `diagram` for a
    diagram segment, or a nested `compose:…` fingerprint, sorted, with `*` on
    a region whose share sits ≥ 12.5 points above an equal split — e.g.
    `compose:v[kpi*+pull-quote]`.
  - Differently composed slides no longer form a phantom run: the review's
    three valid envelopes (vertical panels+quote, horizontal KPI+flow,
    vertical quote+KPI) scored `longest_run 3`, `composition_score 80` and a
    `break_run`; they now score 100 with no run. Equivalent compositions —
    regions reordered, a 55/45 re-split, `kpi-3up` → `kpi-4up` — still form a
    run and still draw `break_run`, whose alternatives now follow the
    regions' text and skip the run's region families.
    `dominant_visual` stays `compose`. No `SchemaVersion` bump.

- **2026-10-02 — `small_multiples` chart: coordinated line facets on a shared scale (`go-slide-creator-sxpvy`).**
  - New chart type `small_multiples` (svggen `small_multiples_chart`; alias
    `small_multiples`) for `chart_value` / `diagram_value` and svggen
    `render_diagram`: `{categories, series: [{name, values}]}` with 2–6 panels,
    one per named series. The y domain is computed once from every panel and
    applied to each (negative and constant data included), so equal values
    land at identical positions on equal plots and a 10x panel draws visibly
    larger. Plots are equal-sized with a common left gutter and one tick
    precision, so panel-title length cannot misalign them.
  - `data.y_scale`: `"shared"` (default) or `"independent"` (each panel its
    own axis; the chart prints "Independent y-axes: each panel has its own
    scale; compare shapes, not levels"). `data.highlight` greys the panels it
    does not name; `data.colors` overrides per panel.
  - Validation rejects <2 or >6 panels (with split advice), unnamed panels,
    time-series panels, unknown `y_scale` and unknown data keys. The panel
    grid is chosen to meet the readability floors (3-tick plot height,
    category labels within their band, titles within the plot); when none
    does, the existing `chart.plot_area_collapsed` code is emitted with
    severity `shrink_or_split`, `fix.kind: truncate_or_split` and
    `fix.params.max_panels_per_slide`.
  - Surfaces: `get_chart_capabilities` / skill-info `chart_capabilities`
    and `chart_types`, `get_data_format_hints`, `recommend_visual` (keyword
    rule and recipe), svggen-mcp `get_diagram_schema` examples. Template
    preview manifests carry the new rendering-source hash. Additive enum value
    only; the raw input-schema fingerprint is unchanged, so no `SchemaVersion`
    bump.

- **2026-10-02 — Copy-ready compose examples and a spatial-planning branch (`go-slide-creator-8wv63`, `-tknmi`).**
  - `json2pptx skill-info` `compose.examples[].json` are now complete raw
    slides (`slide_type` + `layout_id`, an action title, `source:
    "Illustrative"` on numeric examples) with current pattern value shapes
    (`stylish-panels` / `kpi-3up` take the array itself). The obsolete
    `type: "blank"` envelopes and `{panels:[…]}` / `{kpis:[…]}` wrappers,
    rejected by `validate_input`, are gone, and the svggen segment uses a
    real diagram type (`bar_chart`; `process_flow` is not an svggen type).
    A fourth example nests a dominant chart + KPI column above a timeline
    footer. Every example is validated (`fit_report`) and generated on
    tracked templates and p-style by `TestComposeExamplesRoundTrip`.
  - `list_slide_kinds` gains an optional `composed_example` on the
    `raw_json2pptx` row, present when `kinds` names `raw_json2pptx`: that
    composed slide as a DeckSpec `raw_json2pptx` slide (same source as the
    skill-info example).
  - `get_started(task:"brief")` notes, SKILL.md, WORKFLOW.md (Phase 1 →
    spatial planning), QUALITY.md §3 and DECKSPEC.md teach when several
    views proving one title share a slide and point at that example. Additive,
    opt-in response field; no `SchemaVersion` bump.

- **2026-10-02 — Schema 4.157.0 · Exhibit callouts anchored to source-image points (`go-slide-creator-kkc5t`).**
  - Overlay endpoints (`from` / `to`) gain **`anchor_image: {row, col, x, y,
    units?}`**: a point on a `shape_grid` image cell's source picture, in
    0–1 fractions (default) or intrinsic pixels (`units: "px"`). It resolves
    through the same cover / contain placement as the picture
    (`generator.GridImagePlacement` → `utils.PlaceImage`, now also used by
    native placeholder images), so leaders stay on their pixels across frame
    aspect, fit and template changes. Both `anchor_cell` and `anchor_image`,
    coordinates outside the image, or `px` on an image whose size cannot be
    read are errors.
  - New overlay **`kind: "callout"`**: a native 12pt bold label (`text`
    required; top-left at `from`; sized to its text unless `width` / `height`
    slide-percent are set; ink chosen for contrast with `color`) plus a leader
    from the label edge to `to`, ending in a dot.
  - `shape_grid` image cells gain **`image.fit`**: `"cover"` (default,
    unchanged output) or `"contain"` (whole raster picture centred in its
    frame).
  - New review finding **`OVERLAY_TARGET_CROPPED`**: an `anchor_image` target
    the cover crop hides; the arrow / line is omitted, a callout keeps its
    label without a leader, a badge sits at the nearest visible edge.
  - The PresentationInput fingerprint is unchanged (overlay and image-cell
    structs sit outside the hashed set). Existing decks render byte-identical.

- **2026-10-02 — recommend_visual compose candidates are runnable; shortlist round-trips; same-slide region briefs compose (`go-slide-creator-okg00`, `-cny8c`, `-lp0o8`).**
  - Every `compose` candidate now carries `composition` — `direction`,
    `regions[]` (`category` named_pattern / chart / diagram / compose,
    `name`, `size_pct`, `position`, `segment_path`, nested `compose`,
    per-region `data_contract` with `field_path`) and `instructions` — and a
    runnable `next_tool_call`: `render_deck_spec` with a complete DeckSpec
    whose one `raw_json2pptx` slide uses `layout_id: "blank-title"`, a title
    and `compose.segments` with sample content in every region (pattern
    exemplar values, chart / diagram sample data). It validates and renders
    with default-profile tools only. Pattern regions' `data_contract` lists
    the pattern's values keys.
  - Compose names are canonical: `compose:` + sorted constituents joined
    with `+`; a named pattern is its bare name, a chart / diagram region
    `chart:<type>` / `diagram:<type>`. Shortlist mode (`candidates`) now
    resolves them to the same compose candidate (category, placement,
    composition, recipe) instead of an unknown `raw_shape_grid` at score 0;
    a malformed name or unknown constituent returns category `compose`,
    score 0 and the precise reason.
  - An explicit same-slide brief naming two or more different views with
    positions or same-slide wording ("line chart left 65%, KPI upper-right,
    timeline lower-right") yields a heterogeneous composition (e.g.
    `compose:chart:line+diagram:timeline+stat-hero`: 65/35 outer split, the
    right column stacked 40/60), ranked above every partial single view.
    Explicit shares are kept. Briefs without regions are unchanged.
  - Pattern-pair layouts: side-by-side intents place the body pattern left
    (65/35); stacked pairs split 50/50 with a banner (KPI row) on top. No
    `SchemaVersion` bump (recommend_visual response shape only).

- **2026-10-02 — Native diagrams render in shape_grid cells and compose segments; placement capabilities derived from dispatch (`go-slide-creator-3grgs`, `-6x9bt`).**
  - Every native diagram type (pestel, business_model_canvas, value_chain,
    nine_box_talent, kpi_dashboard, process_flow, heatmap, pyramid,
    house_diagram, panel_layout and the icon_columns / icon_rows / stat_cards
    aliases, alongside swot and porters_five_forces) now renders as native
    shapes in a `shape_grid` cell or `compose` segment through one bounded
    adapter shared with the body-placeholder path, instead of failing with
    "svggen: unknown diagram type". Panel icons ride along as SVG overlays.
  - New finding **`DIAGRAM_REGION_TOO_SMALL`** (`refuse`, advisory
    `simplify_or_enlarge_diagram`): validate and generate lay a region
    placement out at its actual size and refuse it when its text would fall
    below the 7pt floor, naming `min_width_emu` / `min_height_emu`.
  - `get_diagram_capabilities` placements, `recommend_visual` placement
    guidance and validate's grid checks share one contract derived from the
    renderer dispatch (`generator.DiagramGridPipeline`): native types report a
    `shape_grid` placement with `pipeline: "native_ooxml"` (was `"svg"`); a
    type no renderer owns reports no placements and `grid_cell_support:
    false`. Response shapes are unchanged; no `SchemaVersion` bump.
  - Native groups now reserve the shape IDs they actually draw (the heatmap
    colour scale and the stat-card / row panel builders drew past their
    estimate, so a following native group on the slide could reuse IDs).

- **2026-10-02 — plan_deck keeps whole comparisons and drafts an option matrix for "compare A with B" (`go-slide-creator-ze5u7`, `-fu6uy`).**
  - Brief facts are no longer truncated at 120 characters: a long clause is
    split (at a joining word, then at a word boundary outside brackets, never
    inside an amount, unit or date) into several facts, and a clause that
    weighs alternatives stays whole up to 240 characters. A clause cut inside
    a bracket keeps the bracketed tail as its own fact. Bracket tracking is
    per rune, so `(€0.5m` no longer leaves a half-open parenthesis.
  - `plan_deck format:"deckspec"` treats "Compare A with B" / "compare A to
    B" / "A compared to B" as an option evaluation: an `option_matrix` slot
    before `decision` (ranked above the situation slide when the budget is
    short), the comparison routed to it whole, and its figures no longer
    counted as KPIs. A comparison against a benchmark ("revenue compared with
    plan", "compared to 2024") stays a metric.
  - A recommendation clause ("Recommend the internal team to retain customer
    relationships") is a brief fact and routes to the `decision` slot. No
    response-shape or `SchemaVersion` change.

- **2026-10-02 — Render image identity is a pixel hash (`go-slide-creator-sr3xk`).**
  - `content_hash` on `render_slide_image` / `render_deck_thumbnails` slides,
    the content-addressed artifact filename, the render-cache hashes
    `submit_visual_review` verifies against, and the `image_sha256` it derives
    from `image_path` are now SHA-256 over the decoded image dimensions + 8-bit
    RGBA pixels (domain-separated), not over the PNG file bytes. PNG metadata
    (ImageMagick's tIME / `date:*` chunks and the PDF's XMP timestamps) no
    longer changes an image's identity, so a forced thumbnail refresh of an
    unchanged revision no longer rejects an earlier review's images.
    Rasterisation also strips that metadata (`-strip`,
    `png:exclude-chunks=date,time`), keeping re-rendered files byte-stable.
    Non-PNG bytes keep their plain sha256. Wrong-slide, foreign-deck and
    stale-revision images are still rejected. No `SchemaVersion` bump.

- **2026-10-02 — Schema 4.156.0 · Appendix page numbering (`go-slide-creator-khzni`).**
  - Back-matter slides (after an `appendix: true` / Appendix-titled divider,
    in a `structure.sections[]` entry with `appendix: true`, or after a
    single-letter `section_number` divider that follows numbered chapters)
    show `A1`, `A2`, … in the footer page-number position; the appendix
    divider shows none; the main deck's numbers stay contiguous and
    `{total}` counts only the main deck.
  - New raw slide field **`appendix`** (boolean, section dividers only):
    opens back matter without an Appendix title. The structure expander and
    the DeckSpec `section` kind with `appendix: true` set it; the
    PresentationInput schema fingerprint advances.

- **2026-10-01 — Pattern and chart sizes on the type scale; modern-template title baseline (`go-slide-creator-vmdfm`, `-kyk01`).**
  - kpi-Nup big numbers default to the 40pt KPI step (`big_size` default
    was 36pt, off the published 40–48pt step); values still shrink to fit.
  - Chart text roles are slide steps (`svggen/type_roles.go`): subtitle 14pt
    (was 15), legend / heading 12pt (was 13) on the reference canvas, and a
    scaled chart title never drops below the 14pt subhead step (was 13pt).
  - Every pattern default size names a constant in
    `internal/patterns/type_scale.go`; off-scale defaults are allow-listed
    with a reason and test-enforced. Rendered pattern output is otherwise
    unchanged. One `tokens.LineHeight` (1.2) replaces the repeated literal.
  - modern-template's One Content, Two Content and Blank + Title titles share
    one bottom-anchored frame, so the headline no longer jumps between
    bullet, two-column and pattern slides. No `SchemaVersion` bump.

- **2026-10-01 — plan_deck appendix; back matter outside rhythm checks; straight sequences rank numbered-step-strip (`go-slide-creator-khzni`, `-tu35a`).**
  - `plan_deck format:"deckspec"` drafts an appendix from spare budget (8+
    slide budgets) when the brief has backup material: backup / detail
    language, a methodology or assumptions, facts the body could not hold, or
    3+ figures. Chaptered drafts get a last `structure.sections[]` entry with
    `appendix: true` (the `next_steps` close moves from `structure.closing` to
    the end of the last body chapter); flat drafts get a
    `{kind:"section", title:"Appendix", appendix:true}` slide after the close.
    New slot names `appendix`, `backup`, `methodology`; new optional
    `slots[].appendix` and `deck_spec.structure.sections[].appendix` in the
    output schema.
  - Appendix back matter (after a divider titled Appendix / Backup / Annex, or
    in an `appendix: true` structure section) is exempt from `DECK_MONOTONY`,
    `analyze_deck_rhythm` `break_run` / `bullets_heavy`, and
    `SEMANTIC_RHYTHM_MONOTONY` / `SEMANTIC_RHYTHM_DENSITY`. `explain_deck_spec`
    IR slides carry `appendix: true` for back matter.
  - `recommend_visual` / pattern recommendations rank `numbered-step-strip`
    above `process-flow` (and the `process_flow` diagram) for a process /
    procedure / N-step intent without decision, approval, branch or
    conditional language.

- **2026-10-01 — Restrained accent defaults for the last four patterns; default accent = `color_roles.primary_fill` (`go-slide-creator-fl11f`, `go-slide-creator-2mia4`).**
  - `agenda-with-images`: number column is an unfilled bold accent numeral;
    new `overrides.style` (`numeral` default | `solid` accent squares).
  - `labeled-rows`: new `label_style` value `tinted` (default; neutral-tint
    block under a thin accent rule, bold accent keyword); `filled` keeps the
    solid accent block, `text` is unchanged.
  - `numbered-step-strip`: new `overrides.style` (`tinted` default | `solid`)
    for the stacked-box number lane (neutral lane, accent numeral) and the
    toc badge (unfilled accent numeral); the render style stays `values.style`.
  - `process-grid-2row`: new `overrides.style` (`tinted` default | `solid`);
    phase boxes are neutral tints (second track a lighter step) under a thin
    rule in the track colour, the first track's rule dropped under
    `column_headers`.
  - A pattern's default accent (primary / unset `accent_strategy`, and the
    defaults that hardcoded `accent1`: process-grid-2row `row1_color`,
    dual-org-ladder `accent_a`, bar highlights, takeaway bands, compose
    banners, value-chain highlight) is now the template's
    `color_roles.primary_fill`; unchanged where accent1 carries white text,
    `accent2` on warm-coral, `accent3` on business-template, `dk2` on
    blue-corporate.

- **2026-10-01 — `shape_grid.links`; swimlane hand-off arrows; one people primitive (4.155.0; `go-slide-creator-0b3f6`, `q4fut`, `ux1le`, `swt4x`, `wd6p6`).**
  - New optional `shape_grid.links`: `[{"from":[row,col],"to":[row,col],"connector":{style,color,width,dash}}]`
    draws an explicit connector between two cells addressed by the row and
    grid column each starts in. Same-column links run bottom edge to top edge;
    other links run side to side and turn in the column gutter as an elbow. A
    link to a spacer (no fill, no outline) or a missing cell is dropped. Row
    `connector` is unchanged (it still chains cells within one row).
  - `swimlane` joins consecutive steps in reading order (column by column, top
    lane first) with accent arrows, including lane changes, and draws empty
    positions as unpainted spacers instead of blank lane-tinted tiles; the
    gutters widen to carry the arrows (narrower on dense grids). The exemplar
    is now a one-step-per-column incident flow.
  - `team-bios` draws its initials placeholder with the `contact-directory`
    primitive — a circular accent-tint disc with bold initials scaled to the
    disc (an explicit `photo_label_size` wins) — crops photos into a circle,
    and centres name / role / bio under the headshot.
  - kpi-Nup icons default to `top` on every card count (kpi-2up / kpi-3up
    used to pin a `left` icon on landscape cards); an authored
    `icon.position` still wins.
  - `pull-quote` aligns the quote and attribution flush to its accent rule
    (left rule → left-aligned, right rule → right-aligned) and centres them
    only with `accent_side: "none"`.
  - Realistic exemplar copy (`show_pattern` `example_values`, `plan_deck`
    fit prediction) for `card-grid`, `comparison-2col`, `timeline-horizontal`
    and `agenda-with-images` (every row now carries an `image_label`).

- **2026-10-01 — Consulting chrome by default; brief-driven plan_deck (`go-slide-creator-1iy0x`, `-khzni`, `-gvbw8`, `-tu35a`, `-kod2i`).**
  A DeckSpec without `meta.chrome` now compiles to page numbers on every
  slide but the title and closing, the `meta.date` footer, and the section
  tracker when the deck has sections (rendered bytes change for such decks).
  `chrome.page_numbers.enabled: false` now actually suppresses the slide
  number on both paths (it used to fall back to a plain number).
  `plan_deck format:"deckspec"` drafts kinds from the brief's signals (new
  slots `context`, `highlights`, `options`), sets `meta.chrome` and
  `meta.date: "__FILL__"`, returns `deck_spec.structure` (auto agenda, 2–4
  sections) for 8+ slide budgets, and adds `slots[].path` / `slots[].section`;
  `deck_spec.slides` is now optional. Brief facts are classified (metric,
  to-do / ask, dated milestone, option, quote) and routed by class; commas
  inside brackets no longer split clauses. The raw plan drops evidence /
  comparison / emphasis slots with no routed fact (`budget_note`), plans a
  framework slot only for a framework the brief names, has no emphasis quota
  (stat-hero / pull-quote only for the brief's number or quote), and prefers
  `numbered-step-strip` over `process-flow` without decision points.
  `make_deck` titles are sentence-cased brief clauses, never cut mid-clause.
  `score_deck` no longer emits `missing_emphasis`.

- **2026-10-01 — Typography fixes from the slide-quality review (`go-slide-creator-87eu0`, `q4zjj`, `b1vkj`, `yjl8d`, `tl7vf`, `zieyk`, `vmdfm`).**
  A table `header_background` is additive on the consulting default: it only
  fills the header (text lt1/dk1 by contrast) and keeps 12pt rows / 11pt
  header, hairline rules and unbanded rows; `borders` / `striped` still opt
  in individually (previously the whole table fell back to 18pt, a 1pt black
  grid and zebra stripes). `body_and_lead` bullets follow the body density
  policy and the bold lead sits one 2pt step above them (was a fixed 16pt /
  12pt). `bullet_groups` group by proximity with explicit spacing and a 24pt
  sub-bullet indent cap. Nested bullets under a layout's unmarked first level
  are unmarked too. Calibri measures with the embedded, metric-identical
  Carlito on every host (no `FONT_SUBSTITUTED`). New shape-grid `paragraphs[].bullet`
  (`true` or a marker string) emits real hanging-indent bullets; nine
  patterns use it instead of a typed "• ". The RULES.md typography table is
  the type scale (28/18/14/12/10pt, 40-48pt KPI, 9pt engine source line);
  the unused role tokens (grid header, 9-11pt card body, step number, 7-8pt
  footnote, cell insets, grid gaps) were removed. No `SchemaVersion` bump.

- **2026-10-01 — Schema 4.155.0 · Agent guidance: appendix dividers, flat-deck crumbs, consulting routing, narrative rhythm (`go-slide-creator-biw2e`, `-hl17m`, `-deb2h`, `-7ldh9`, `-gl5bh`).**
  - **`slides[].section_number`** (raw): `false` suppresses a divider's
    automatic chapter number (and the divider is not counted); a label of at
    most 4 characters (`"A"`, `"02"`) renders verbatim, a numeric label
    restarting the count. Without it, dividers titled Appendix / Backup /
    Annex / Q&A / Questions / Thank you are now unnumbered and uncounted
    (previously "Appendix" rendered "04"). `SECTION_NUMBER_SEQUENCE_MISMATCH`
    follows the same count.
  - **`structure.sections[].appendix`** (raw and DeckSpec) and DeckSpec
    `section` kind **`appendix: true`**: unnumbered divider, left out of
    `auto_agenda`, running section "Appendix: <title>".
  - **`chrome.section_crumb` on flat decks** uses the preceding section
    slide's title, like `chrome.tracker` (it was silently inert).
  - **`recommend_visual`**: new `placeholder_layout` candidate `table`
    (native table, `totals_row`) for financials / P&L / price lists / risk
    registers; consulting-intent routing (comparison / trend over
    `stat-hero`, `org_chart` over `team-bios`, `exec-summary` over the
    bullets layout, appendix → section / content / table, risk matrix →
    `matrix-2x2` / `table-highlight` without `comparison-2col`).
  - **`analyze_deck_rhythm`**: `recommendations[].code` (`break_run`,
    `underfilled_cells`, `missing_executive_summary`, `missing_next_steps`,
    `missing_sections`, `evidence_missing_takeaway_or_source`,
    `bullets_heavy`, `accent_heavy_slide`, `strong_accent_run`). The
    "only 1 accent — add `cell_accent_mode: progressive`" recommendation is
    removed. Break suggestions for plain-slide runs follow the slide's
    content and never propose a timeline without dates. `accent_balance`
    and `per_slide[].accent_role` now count pattern slides by their
    resolved accent (`accent_strategy` / `overrides.accent`).

- **2026-10-01 — One left edge for title, pattern text and takeaway (`go-slide-creator-svrpx`).**
  Unfilled, left-aligned first-column grid text now starts on the title's
  text edge (its 0.5 cm left margin is reduced to reach it). On title-only
  layouts the takeaway / source bands take the title column, the span the
  pattern uses; the chrome frame reports that as the new `basis` value
  `layout_title` (alongside `layout`, `reference_layout`, `slide_fallback`).
  No `SchemaVersion` bump.

- **2026-10-01 — Pattern `vertical_align`; content-sized blocks hang from the body line (`go-slide-creator-e17xy`, SchemaVersion 4.155.0).**
  A slide `pattern` accepts `vertical_align`: `auto` (the new default),
  `top`, `center`, `bottom` or `stretch`; raw `shape_grid.vertical_align`
  accepts `auto` too. `auto` hangs a content-sized block that fills at most
  60% of the content area from its top — moving it down to the template's
  body placeholder top (the line native bullets start on) as far as its
  slack allows — and centres a fuller one. Pattern grids previously defaulted
  to `center`, so short card rows floated mid-slide. `agenda` stays centred.
  Expanded pattern grids now report `"vertical_align": "auto"`.

- **2026-10-01 — Schema 4.155.0 · Storyline gates, deck source default, chart footnotes (`go-slide-creator-kuurd`, `-cti7s`, `-mp2p4`, `-fle6s`, `-5ld72`, `-p0zs7`).**
  - **Input:** top-level `source` (raw) / `meta.source` (DeckSpec) is a
    deck-level default source line applied to every data slide that sets
    none. `chart_value` accepts `subtitle` and `footnote` (previously
    rejected as unknown fields and dropped); the footnote renders at the
    chart's bottom and counts as the slide's source. `validate` /
    `validate_input` accept `type: "body_and_lead"` (generate always did) and
    check `body_and_lead_value` for unknown keys.
  - **Findings:** `TITLE_NOT_ACTION` is now `review` (5 points) and also
    flags titles over 15 words and stock labels, with `fix.params.reason`;
    `next-steps` / agenda slides and a short label on the last slide are
    exempt. `DATA_WITHOUT_SOURCE` is now `review`. `takeaway_missing` is
    collected into the shared fit report, so `score_deck`, `auto_repair`,
    `validate_deck_spec` and `render_deck_spec` see it. New review findings
    `NO_EXECUTIVE_SUMMARY`, `CLOSING_WITHOUT_NEXT_STEPS` and
    `SLIDE_TEXT_DENSE`.
  - **Quality gate:** `require_takeaway_on_charts` now fires (reason suffixed
    `(require_takeaway_on_charts)`); new criteria `max_topic_title_pct`
    (default 25, at least two topic titles) and `require_storyline` (default
    true). `quality_gate.criteria` echoes them, plus the existing
    `max_problem_slides_pct` and `min_composition_score`, in the output
    schema.

- **2026-10-01 — Chart defaults: labelled, ranked, emphasised, restrained (`go-slide-creator-oocqj`, `-kbzu2`, `-ihlsr`, `-uz89d`, `-orqni`, `-rmm0x`, `-0fc8y`).**
  - `chart_value.style.show_values` / `diagram_value.style.show_values` are
    now tri-state: omitted means the renderer default, which labels
    bar-family charts with at most 16 bars, single-series line / area charts
    with at most 12 points and treemaps on every path (raw, pattern, grid,
    standalone svggen); `false` opts out. Labelled bars drop the value axis
    and gridlines.
  - New chart data directives (flat maps too): `data.sort`
    (`desc`|`asc`|`none`; default `desc` for single-series non-time,
    non-ordinal bar charts and for pies), `data.orientation`
    (`vertical`|`horizontal`) on bar / grouped / stacked bar,
    `data.highlight` naming SERIES on multi-series line / area / grouped bar
    (default: the one series the slide title or takeaway names) and SLICES on
    pie / donut, `data.group_small_below_pct` on pie / donut (default 3).
  - Pies / donuts: largest-first, "Name NN%" labels and no legend up to 6
    slices, collision-free outside labels. `CHART_OVERLOADED` now fires for
    `pie_chart` / `donut_chart` above 7 slices with `fix.params.use_type:
    "bar_chart"`.
  - Stacked bars: segment labels in the chart's value format at >= 10pt
    plus a bold total per stack. Treemaps print value (+ share) by default.
  - Series colours: semantic positive / negative and near-black accents are
    deferred, text inks never used, pale accents darkened rather than
    replaced. Waterfall increases are a legible accent1 tint / shade.
  - `get_data_format_hints` and `get_chart_capabilities` describe the new
    keys and defaults; `recommend_visual` ranks pies only up to 5
    categories, hands a ranking intent a horizontal sorted bar recipe, and
    its line / grouped-bar recipes carry `highlight`.

- **2026-09-30 — Grid diagrams obey the SVG strategy (`go-slide-creator-4c9m7`).**
  Diagram / chart cells embedded by patterns and `shape_grid` (e.g. the
  `chart-insights-split` / semantic `chart_insight` chart panel) now follow
  the resolved SVG strategy on `generate_presentation`, `render_deck_spec`
  and the CLI, as placeholder charts already did: `native` (default,
  unchanged) embeds the SVG with a PNG fallback; `png` / `emf` embed a PNG
  only, rasterized at the configured scale and capped at `max_png_width`
  (previously always native SVG). Grid icons remain native SVG. No schema or
  response-shape change.

- **2026-09-30 — Required media is a blocker; URL images survive deck handles (`go-slide-creator-b7qqg.2`, `.9`, `.10`, `.12`).**
  New refuse-class finding `IMAGE_ASSET_UNAVAILABLE`: an authored picture
  (pattern image, `shape_grid` image cell at any nesting depth, content
  `image_value`, slide background) that generation cannot embed — missing,
  outside `ALLOWED_IMAGE_PATHS`, unreadable, or not a recognised image — is
  reported at the authored field (e.g. `/slides/0/pattern/values/image`)
  and blocks `deterministic_ready` and the quality gate (previously only a
  free-text warning). The asset preflight and URL resolution now also walk
  nested cell grids (`cells[].grid`). `score_deck` and `auto_repair`
  materialize image `url`s through the same SSRF-safe resolver as
  `generate_presentation`; an unreachable URL refuses with
  `URL_FETCH_FAILED` at its `…/url` path instead of scoring 100.
  `generate_presentation` stores the authored `url` (not the deleted
  download path) in the raw `deck_id` handle, and `auto_repair` returns it in
  `final_presentation`. The resource resolver's `AllowedDomains` allow-list
  is enforced on every redirect hop. No `SchemaVersion` bump.

- **2026-09-30 — Chart correctness: percent `input_scale`, bubble area, stacked-area identity (`go-slide-creator-b7qqg.18`–`.23`).**
  - **`style.value_format.input_scale`** (`auto` | `fraction` |
    `percentage_points`) declares the units of percent data. `fraction`
    formats 1.2 as `120%`; `percentage_points` formats 0.25 as `0.25%`; ticks
    and data labels share the declared scale, and percent labels print every
    value exactly when two decimals suffice. An unknown value, or any value
    other than `auto` with a non-percent style, fails validation. `auto` (the
    default, unchanged rendering) now also reports the low-range case: values
    all within [-1, 1] raise `chart.percent_scale_ambiguous` at severity
    `info`; values above 1 keep the `warning`. Both carry `fix.kind:
    explicit_scale` with `params.field: "style.value_format.input_scale"`,
    `params.assumed` and `params.options`.
  - **Bubble charts** size bubbles by area on one chart-wide scale:
    diameter = max × √(size / largest size in the chart). Equal sizes in
    different series draw equal bubbles (the old per-series linear radius
    mapping drew sizes 5 and 10 with a ~17.6× area ratio). Zero draws a
    minimum 3pt dot; a negative size fails validation.
  - **Stacked area** value labels show each band's authored value, not its
    cumulative boundary, and series keep the palette colour they have in
    bar / line / area charts (the stack's paint order no longer reassigns
    them).
  - **Chart capabilities** for `bar` / `grouped_bar` no longer promise an
    automatic log scale: wide ranges stay linear with value labels and
    `chart.wide_range_linear`; log is only an explicit `style.scale: "log"`,
    whose axis is titled "log scale".

- **2026-09-30 — render_deck_spec resolves assets and keeps BYO templates on deck_id (`go-slide-creator-b7qqg.1`, `.8`, `.11`).**
  `render_deck_spec` now resolves URL and relative asset references (image_case
  `image`, team photos, raw_json2pptx images / icons / backgrounds) with the
  guards `generate_presentation` uses: `base_dir` (deck_id's last root, else
  server CWD) frames relative paths, URLs go through the SSRF-safe resolver,
  and a missing / refused asset fails the render with a diagnostic (code
  `IMAGE_PATH` etc., mapped to the authored slide) instead of a silent
  "file not found" warning. `base_dir` is no longer ignored without
  `template_path`; a malformed one is refused. A `template_path` render stores
  the vetted file and its `base_dir` on the `deck_id`: deck_id-only
  `render_deck_spec`, `validate_deck_spec` (template layouts are now checked),
  `score_deck` and `generate_presentation` reuse them; a `template` argument or
  `meta.template` replaces the file. `score_deck` accepts
  `presentation.template_path` (+ `base_dir`). The semantic render uses the
  server's SVG config (strategy, scale, native compatibility, max PNG width)
  like the raw path. No response-shape change.

- **2026-09-30 — DeckSpec readability parity, refusal diagnostics and spec string schema (`go-slide-creator-b7qqg.3`, `.4`, `.5`).**
  The fit report's shape_grid `TEXT_BELOW_READABLE_MIN` prediction is now
  `action: "refuse"` (severity `error`, was `review`), matching the refusal
  generation makes on the same written run, and uses generation's truncating
  size arithmetic; its `reduce_cell_text` fix gains `paragraph_text`.
  `validate_deck_spec` names the authored field (`evidence.path`, e.g.
  `slides[0].tiers[0].items`) and adds `evidence.measured` / `allowed`.
  `render_deck_spec` (and `json2pptx semantic render`) keep a generation
  refusal as a diagnostic with `code`, `severity`, `action`, `semantic_path`,
  `raw_path`, a new `evidence` object and a `validate_deck_spec` patch
  `next_tool_call`, also set top level on the failed render. The
  `architecture` kind now honours `layout: "content"`. The four DeckSpec tools'
  `spec` input schema admits the documented YAML/JSON document string: each
  root `oneOf` branch is guarded to objects and a string branch is added.
  Additive; no `SchemaVersion` bump.

- **2026-09-28 — Schema 4.154.0: consultant × designer finishing round (`go-slide-creator-1x3yi`).** Contract changes listed in the 4.154.0 entries below: chart `highlight`, `chrome.tracker`, `next-steps` pattern and `next_steps` kind, KPI `comparator`, `callout.emphasis` subtle/strong and `takeaway_emphasis` overrides, `DATA_WITHOUT_SOURCE` and `FILLED_SHAPE_OUTLINED` findings, engine-default table style, source zone, type scale.

- **2026-09-28 — Skill bundle budget rebalance (`go-slide-creator-dnboq`).**
  No contract change. `skills/generate-deck/RULES.md` → Pattern monotony and
  Accent monotony moved verbatim to `WORKFLOW.md` → Phase 2 (the deck-level
  review step that reads them); `PATTERNS.md` prose tightened (the
  `cell_budgets[]` field table became one sentence; no rule dropped); the
  patch envelope and local asset-path rules moved from `docs/INPUT_FORMAT.md`
  to the new `docs/INPUT_FORMAT_ADVANCED.md` (line-budgeted by
  `TestSchemaDocsDoctor`). Every skill file now keeps at least 1 KiB of
  headroom under its `skill_size_test.go` cap.

- **2026-09-28 — describe_finding covers the MCP call-error codes (`go-slide-creator-wizql`).**
  `describe_finding` now resolves `STALE_REVISION`, `RESUME_TOKEN_NOT_FOUND`,
  `UNSUPPORTED_MODE` and `INVALID_DECK_SPEC`, which MCP tools already
  returned but the catalogue could not explain. The emitted-code coverage
  test now also scans positional codes passed to `argInvalidValue` and
  `mcpErrorWithNext`. A new mirror test requires every catalogue code to be
  named in some doc under `docs/` or `skills/`; codes without prose are
  listed in the generated appendix of `docs/AGENT_DIAGNOSTICS.md` (§8). No
  response-shape change.

- **2026-09-28 — Schema 4.154.0 · Embedded diagram text meets the native floor (`go-slide-creator-h3x1i`).**
  Charts and diagrams placed in a placeholder or grid cell are held to the
  same `viewing_mode` body floor as native text (12pt `present`) at their
  placed size: svggen scales the whole type model until its smallest role
  reaches the floor and uses that placed floor as the fitters' shrink limit, so
  embedded labels no longer render at 7.9–11.4pt (crowded diagrams report
  `diagram.text_overlap` instead). `TEXT_BELOW_READABLE_MIN` for embedded
  diagram text that still falls below the floor is now `action: "refuse"`
  (was `review`), matching measured native runs. Standalone `render_diagram`
  output is unchanged. No `SchemaVersion` bump.
- **2026-09-28 — Schema 4.154.0 · Content drops refuse (`go-slide-creator-k3lyz`).**
  `CONTENT_DROPPED` gains the hard cause `fix.params.cause:
  "placeholder_occupied"` (a text block or visual resolving to a placeholder
  another block already fills; params `placeholder_id`, `layout_id`,
  `kept_block`). Hard drops (`placeholder_not_found`, `placeholder_occupied`)
  now carry `action: "refuse"` (severity `error`) and `fix.params.options`
  (`split_slide`, `choose_layout`, `retarget_placeholder`, `merge_blocks`);
  they fail strict `output_validation` and the human CLI `generate` path now
  exits non-zero on them. Auto layout selection prefers layouts with a slot
  for the title and for the body/subtitle. Additive; no `SchemaVersion` bump.
- **2026-09-28 — Schema 4.154.0 · Template-aware stacked columns and nested-cell readability
  prediction (`go-slide-creator-bzh34`).** A `chart-insights-split` with a
  headline or so-what pins those rows at their writer-measured height and,
  when the insights would not fit the slide's content area, steps the
  headline / so-what to their compact sizes and narrows the chart (to 55%,
  unless `chart_width_pct` pins it); `table-highlight` re-measures an
  over-tall table with the writer and compacts its legend reserve;
  `image-text-split` sizes its text column with the writer and narrows the
  image (to 30%, unless `image_width_pct` pins it). Content that still cannot
  fit gets a template-aware `BODY_TOO_LONG` from `chart-insights-split` and
  `table-highlight`. The fit report's `TEXT_BELOW_READABLE_MIN` prediction for
  grid text now measures nested sub-grid cells and drops its 0.85 reporting
  threshold, so validate predicts the refusals generation makes. The State of
  AI deck that p-style accepted but midnight-blue refused at 10.6pt now
  generates on every shipped template except `modern`, where the
  table-highlight slide under a takeaway is flagged before generation. No
  schema-version change.
- **2026-09-28 — Schema 4.154.0 · consulting table default (`go-slide-creator-1iiej`).**
  A table with no style (no `header_background`, no `use_table_style`,
  `style_id` unset or the engine default GUID) — and a `use_table_style` /
  `@template-default` table whose template ships no style formatting — now
  renders with no header fill (11pt bold `dk1` over a 1pt `dk1` rule), 12pt
  rows separated by 0.5pt `dk1`-15% hairlines, no zebra stripes, no vertical
  rules, a bold first column and right-aligned numbers; rows stay
  content-height and top-anchored. Explicit `header_background`, `borders`,
  `striped` and defined template styles are honoured unchanged. A table with no
  `style` object now carries `borders: ""` (was `"all"`) in its resolved spec.
  The 12pt start is capped at the 18pt × 4 / columns wide-table budget, so
  `table_font_scaled` fires from seven columns (was five) for default tables;
  the validate-time preflight and fit report predict the same sizes.
  `table-highlight` follows the same look: unfilled header (a highlighted
  criterion's header is no longer an accent fill), 1pt header rule and
  hairlines between options, no banding or cell gutters, highlighted row at an
  accent 10% tint with a 3pt bar, rows no longer padded to fill and the block
  top-anchored; its `header_size` default is 11 (range now 11–28) and
  `body_size` default 12. No `SchemaVersion` bump.

- **2026-09-28 — Schema 4.154.0 · Thin connective geometry and content-sized boxes (`go-slide-creator-7z5we`, `go-slide-creator-wntyw`).**
  No schema field changes. Rendering: matrix-2x2 axes are 1.5pt arrows with
  an 8pt head (were block arrows; the y-axis label now sits beside its arrow
  in dk1); the before-after / before-after-compact transition chevron is a
  24pt marker in the gutter (was full-height); the phase-roadmap timeline is
  a 3pt rule and the timeline-horizontal dots axis 3pt (was a 12–20pt band /
  2.5pt); a top `accent_bar` lies flush inside the card's top edge (it floated
  2pt above the card, and on strategy-house filled the gap under the banner
  so the gutters notched the roof). Boxes are no longer stretched to fill the
  zone: kpi-Nup cards, card-grid rows, before-after panels and strategy-house
  bands / pillars are content-sized (at most 1.6x their content) and
  middle-anchored; exec-summary / metric-list / labeled-rows rows grow at most
  1.6x. The body zone starts 18pt below a measured top-anchored title.
  `SLIDE_UNDERUSED` dropped its KPI "empty band >= 0.75in" clause and the
  `largest_empty_band_in` param; the content-sized box patterns (`kpi-*`,
  `card-grid`, `before-after`, `before-after-compact`, `strategy-house`) use a
  20% ink threshold (other patterns 29%).
- **2026-09-28 — Unreleased — source zone, `DATA_WITHOUT_SOURCE`, and
  edge-art clearance (`go-slide-creator-cuszt`, `go-slide-creator-oa0ru`).**
  No schema shape change (no `SchemaVersion` bump). Every source on a
  generated slide now renders once, in the chrome frame's source zone just
  above the footer: 9pt italic, `tx1` muted to ~60%, on the content column's
  left edge, with at least 12pt between it and the takeaway band or content
  above. `chart-insights-split` and `stat-hero` `values.source` are lifted
  into `slide.source` during input normalisation (merged, duplicates
  dropped), so they reserve the zone before the pattern is laid out instead
  of drawing a row inside it; `expand_pattern` on its own still draws the
  source in the grid. New advisory fit finding `DATA_WITHOUT_SOURCE` (`info`,
  `fix.kind: provide_value`, `params.field: "source"`, path
  `/slides/N/source`, DeckSpec `semantic_path` `slides[N].source`) on slides
  with a chart, a chart-shaped diagram, a table of figures, or a chart / KPI /
  stat pattern and no source. `waterfall-bridge`'s `caption` (the unit /
  scale note) moves from top-right to top-left above the bars. Full-height
  decorative art wholly inside one side margin (midnight-blue's left accent
  bar and stripe) now pushes the content column in so it clears the art by
  the opposite side's margin; the title and the left footer text follow, so
  title, content, source and footer share one left edge. Injected
  slide-number fields use a fixed field id instead of a random one per slide,
  so decks with page numbers render byte-identically. Shipped examples gain
  `chrome` (confidentiality + page numbers); `board-deck` also sources its
  data slides.

- **2026-09-28 — Schema 4.154.0 · type scale and typographic polish (`go-slide-creator-30471`, `-58dhw`).**
  No schema shape change. `shape_grid` text settles onto the type scale
  28 / 18 / 14 / 12 / 10pt (off-scale sizes render at the step at or below
  them; display figures, 28pt+ text and a `design_mode: "free"` deck's own
  grids are exempt); `type_scale: "comfortable"` caps are now 14 / 12 / 40pt.
  Short ALL-CAPS labels get +7% tracking, bold headings / names and
  content-layout titles are balanced so no line ends on a lone word, centred
  headings above left-aligned text in one shape are set left, before-after
  headers are left-aligned, and contact-directory prefers layouts that keep
  every name on one line (type steps 18/14, 14/12, 12/12). Two-column slides
  whose `body` / `body_2` bullets both open with a short label line render it
  as a bold, unbulleted column header. `scripts/repair_reviewed_templates.go
  --pstyle-body-minor-font` moves p-style's body levels off the serif major
  font.
- **2026-09-28 — Schema 4.154.0 · no outlines on filled shapes, neutral surfaces, one accent (`go-slide-creator-pgdkp`, `go-slide-creator-8xsj3`).**
  Pattern expansions no longer outline a filled shape: the 0.5pt hairline on
  white cards (card-grid `tinted`, comparison-2col, quote-cluster, swimlane,
  capability-heatmap), the matrix-2x2 quadrant and bmc-canvas cell borders,
  the dual-org-ladder role-card outlines and the state-shift-hub halo are gone.
  Filled shapes are separated by the grid's white gutters over neutral tints of
  `dk1` (`{"color":"dk1","lumMod":4000,"lumOff":96000}` = 4%, 8%, 16%); a white
  card on white paper takes the 4% tint, alternating rows take a declared
  template surface plus the 4% step (or 4% / 8%). Surfaces default to those
  neutrals with dark text: peer cards (`kpi-Nup`, `card-grid`, `icon-row`,
  `scqa-summary`, `before-after[-compact]`, and now `comparison-2col` headers)
  become the 4% surface plus a 3pt accent rule on every template, not only
  light-accent ones; before-after panels, framework-grid bands / cards,
  soft-card, inactive phase-roadmap phases and arch-stack tiers (plus a 3pt
  accent bar) drop their accent washes and 40–100% alpha ramps; value-chain
  steps are the neutral 16% tint with the one highlighted step in the first
  accent that clears 2:1 against it (default `accent1`; `LOW_CONTRAST_HIGHLIGHT`
  now measures against the neutral step at 2:1); journey-maturity-model keeps
  the solid accent only on the current stage; strategy-house's foundation and
  swimlane actor labels are neutral; process-grid-2row's row labels use `dk1`
  60% where `dk2` is black. Where a saturated fill remains, labeled-rows and
  value-chain pick the ink by measured contrast at the text's own size.
  `accent_strategy: "rotate"` skips grey theme slots (HSL saturation < 0.15)
  and pastel slots under 2:1 against `lt1` (was 1.3:1), and every `kpi-*`
  pattern shares one rotation key so sibling KPI patterns never change colour.
  New advisory finding `FILLED_SHAPE_OUTLINED` (action `info`, advisory fix
  kind `remove_outline`) flags an authored raw `shape_grid` shape with an
  opaque fill and a visible `line`, and a card-grid `border` / `line_color` /
  `line_width` override. No `SchemaVersion` bump.
- **2026-09-28 — Schema 4.154.0 · one takeaway component (go-slide-creator-7b5o6).**
  The slide `takeaway`, chart-insights-split `so_what`, exec-summary
  `bottom_line`, metric-list `callout` and the pattern / compose `callout`
  render one band: a flush 3pt accent bar the band's height beside 14pt bold
  `dk1` text (theme ink, not `#1F1F1F`) 12pt from the bar, top-anchored,
  sized to its (budgeted two) lines, content width, no fill and no outline,
  with 16pt of air above and 12pt to the source line / footer. Removed: the
  chevron "BOTTOM LINE" flag and closing rule (exec-summary now expands to one
  row fewer), the peach accent-tint slide band with its 1pt accent outline,
  the solid accent metric-list banner and callout strip, and the "So what:"
  label. New values: `callout.emphasis` adds `subtle` (5% neutral tint) and
  `strong` (solid accent, measured-contrast ink); exec-summary, metric-list
  and chart-insights-split take `overrides.takeaway_emphasis`
  (`subtle` | `strong`). The chrome frame reserves the larger gaps around a
  takeaway, so content on takeaway slides ends ~20pt higher.

- **2026-09-28 — Schema 4.153.0: uniform 0.5 cm shape text inset.**
  Every text-bearing shape the engine draws (shape_grid cells — so every
  pattern, compose block and raw grid — and the native diagram shapes) keeps
  its text 0.5 cm (~14.17pt) from the edge on all four sides, on every
  template. `text.inset_*` now defaults per side to that margin (an authored
  side, including 0, replaces only that side; previously one authored side
  zeroed the other three); patterns no longer emit `inset_*`. A shape too
  small for one line plus the margin has that axis's margin clamped to what
  still holds one line. Because stacked text rows lose ~28pt each, every
  probed copy budget was re-measured: schema descriptions and `BODY_TOO_LONG`
  thresholds changed for agenda (unbroken titles from five items),
  agenda-with-images (no subtitle at 5–6 rows; title and image-label
  budgets), arch-stack (description 40 at five tiers, none at six; rail
  runs), bmc-canvas (at most four bullets in narrow and cost/revenue cells),
  chart-insights-split (insights, source, headline label), comparison-2col,
  driver-tree, exec-summary (plus a bottom-line budget), framework-grid,
  hero-detail (plus hero context), horizontal-bar-with-callouts,
  journey-maturity-model (plus worded copy and six-stage labels), kpi-inline,
  labeled-rows, matrix-2x2, metric-list, numbered-step-strip (no body at six or
  seven stacked rows), phase-roadmap (plus description and name budgets),
  process-flow / process-flow-compact, pyramid (plus five-tier copy),
  quote-cluster, roadmap-phased (plus workstream-name and phase-label
  budgets), scqa-summary (at most three readable bullets per row),
  stylish-panels, strategy-house (plus objective / foundation), swimlane,
  table-highlight (no detail from four options), team-bios (plus name / role
  at 5–8), timeline-horizontal (dots bands, gantt label and date range),
  value-chain and waterfall-bridge (per-column labels, units). `dual-org-ladder`
  now takes 2–4 rows and `state-shift-hub` 3–4 pairs (`maxItems` 6 → 4).
- **2026-09-28 — Schema 4.152.0: slimmer MCP surface (`go-slide-creator-355t7`, `-fa3k8`, `-ppned`).**
  - New default tool profile `deckspec`: `tools/list` advertises 12 DeckSpec
    tools (get_started, list_templates, examine_template, list_slide_kinds,
    validate_deck_spec, render_deck_spec, render_deck_thumbnails,
    submit_visual_review, describe_finding, score_deck, recommend_visual,
    plan_deck) in ~37.8KB (was 24 tools / ~97.5KB). Its `validate_deck_spec`
    carries the DeckSpec outline instead of the closed per-kind schema;
    `list_slide_kinds` `fields:["item_schema"]` serves a kind's contract.
    `--tools core` (new alias `raw`) keeps the raw-JSON path (23 tools,
    ~85KB); `--tools all` lists the rest (~294KB, was ~332KB).
  - Folded aliases, registered and callable but advertised by no profile:
    `recommend_pattern` → `recommend_visual`, `render_slide_image` →
    `render_deck_thumbnails` `slide_indices`, `repair_slides_batch` →
    `repair_slide`, `get_chart_capabilities` / `get_diagram_capabilities` →
    `list_templates` `fields:"full"`. A `next_tool_call` naming one is
    retargeted to its successor.
  - Tool descriptions are capped at 1.5KB. `repair_slide`'s per-kind params
    moved to `get_capabilities().vocabularies.repair_fix_kind_params`.
  - `render_deck_thumbnails` states `image_mime_type` once at the top level
    (per-slide only when it differs); `slides[].path` is documented as the
    full-resolution PNG beside the downscaled JPEG block. Use density 50–75
    for full-deck passes.
  - `list_slide_kinds` `item_schema` publishes an alias whose schema repeats
    its canonical field's as `{"$ref": "#/properties/<canonical>"}`, and types
    option_matrix `options[].scores` / `values` as arrays of numbers or strings
    (they were typed string, so the kind's own example failed its schema;
    `validate_deck_spec`'s closed schema changes the same way).
  The tool name set is unchanged, so the schema fingerprint is unchanged.

- **2026-09-28 — Schema 4.151.0: MCP completion state and error ergonomics (`go-slide-creator-mn33v`, `-z3pbp`, `-6p9mm`, `-pi6ea`).**
  - `generate_presentation` gains render_deck_spec's completion block —
    `deterministic_ready`, `publishable` (false on a fresh render),
    `blocking_reasons`, `deterministic_blocking_reasons` — plus
    `next_tool_call`, and records its gate so `submit_visual_review` cannot
    approve a raw deck the gate blocks.
  - `render_deck_spec` and `generate_presentation` chain `next_tool_call`:
    the first blocking fix, else `render_deck_thumbnails` (with
    `slide_indices` = `changed_slides`); `render_deck_thumbnails` returns
    `next_tool_call` = `submit_visual_review` bound to the file's sha256.
  - The MCP text synopsis keeps `content_hash`, `blocking_reasons`,
    `changed_slides` and `failed_fixes`.
  - `repair_slide`: an unknown kind with `did_you_mean` returns
    `next_tool_call` = `repair_slide` retrying the corrected kind.
  - `submit_visual_review` rejections name the argument
    (`pptx_revision`, `revision`, `reviewer`, `slides[i].index` …) with
    `details.expected_revision` / `details.missing_slide_indices`.
  - DeckSpec: typed decode errors name the field path and expected shape
    (`meta.*` → `invalid_meta`) and suggest `{"enabled": …}` for a boolean on
    an on/off object; an undecodable spec makes `validate_deck_spec` return
    `isError`; `render_deck_spec` warns when `meta.template` overrides the
    `template` / `template_path` argument; a `/meta` patch reports every
    slide in `changed_slides`; fit messages use `slides[N]` (0-based);
    `where.slide` is recovered from JSON-pointer paths.
  - DeckSpec findings keep raw fix budgets (`max_chars`, `max_items`,
    `threshold_pct`, … plus `fix_kind`) in `remediation.primary.params` and
    `recommended_edit.params`; a list over its `max_items` gets `remove`
    patch ops.
- **2026-09-28 — Honest-deck fit findings and layout-balance advisories (`go-slide-creator-fabz4`, `-u9xfy`, `-d830i`).**
  - `title_wraps` measures at the size generation writes (template size ×
    baked autofit scale) and rounds its one-line threshold; it no longer
    reports titles that render on one line.
  - Table `fit_overflow` measures cells at the renderer's column widths
    against the table's resolved frame; rows grow with content, so only a
    cell that cannot fit even with every other row at minimum height refuses.
  - `DECK_MONOTONY` stays `review` for a run of chart / diagram slides whose
    visual types differ; only same-type runs of 6+ refuse.
  - Generate / score responses drop a `contrast_predicted` once the render
    recorded the same swap as `contrast_autofixed`, and fold a slide's
    fix-less `contrast_autofixed` records into one finding.
  - The problem-slide share (`max_problem_slides_pct`, and the score's breadth
    penalty) no longer counts info-severity advisories: `MISSING_ALT_TEXT`,
    `accent_overload`, `DUPLICATE_TITLE`, `DECK_MONOTONY`,
    `table_font_scaled`, `chart_shape_inferred` and the new codes below.
  - New advisory codes: `TITLE_NOT_ACTION` (info), `TITLE_TOO_LONG`,
    `VERTICAL_IMBALANCE`, `SPARSE_PLACEHOLDER` (review); all describable via
    `describe_finding`.
  - `team-bios` sizes its text rows to the tallest bio and centres the block
    instead of stretching short bios down a 60% band.

- **2026-09-27 — Schema 4.150.0: written-size budgets for every probed pattern (`go-slide-creator-n1muf`).**
  Every pattern budget calibrated by `probeReadableBudget` is now the written
  size on all nine shipped templates plus local p-style, so published copy
  targets never exceed what writes at or above the role floor. Schema
  descriptions, `BODY_TOO_LONG` messages and budget pins changed for
  horizontal-bar-with-callouts (now also labels), agenda-with-images,
  before-after-compact, phase-roadmap, timeline-horizontal (dots),
  stylish-panels (plus a single-bullet cap), hero-detail, table-highlight
  (six option rows warn), quote-cluster (from four quotes), dual-org-ladder,
  exec-summary (leads and supports), waterfall-bridge (unit), stat-hero
  (combined label/context/source ≤120), scqa-summary, value-chain,
  state-shift-hub, strategy-house, journey-maturity-model, process-flow and
  process-flow-compact, arch-stack (new warnings), pyramid,
  chart-insights-split (new insight budgets; source 92/80), matrix-2x2,
  driver-tree (at most 12 leaf rows), comparison-2col (ten rows plus headers
  warn), roadmap-phased, team-bios, swimlane (plus six-lane actors) and
  numbered-step-strip. kpi-inline is unchanged. The input fingerprint is
  unchanged.

- **2026-09-27 — Schema 4.149.0: written-size copy budgets (`go-slide-creator-n1muf`).**
  Generation refuses `shape_grid` text written below its role floor, so
  pattern copy budgets are now calibrated against the written size on every
  shipped template (and the local p-style) instead of the advisory preflight
  predictor, which tolerated shrinks down to 85%. `bmc-canvas` budgets
  tighten: narrow middle cells 125 / 50 / 25 / 22 characters for 1 / 2 / 3 /
  4–5 bullets, at most five bullets there and in the cost/revenue cells; the
  `BODY_TOO_LONG` bullet-count warning names each cell's own limit.

- **2026-09-27 — Schema 4.148.0: pre-release review round 2 (`go-slide-creator-csclk`).**
  Contract surface changed by the batch fixes listed below: raw slides gain the
  engine-set `section_title`, DeckSpec team members accept `photo`,
  `data.data_labels` accepts a bool, output schemas are rooted at
  `type: object`, `get_shape_catalog` returns `{categories}`, and pattern
  text-size overrides are range-checked (12–40pt).
- **2026-09-27 — Server robustness caps (`go-slide-creator-csclk.78`, `.81`–`.84`, `.123`, `.131`, `.132`).**
  - MCP: one tool call's arguments may carry at most 2 MiB of text; larger
    calls return `INVALID_PARAMETER` before any handler runs.
  - MCP: `deck_id` handles, loop resume tokens and idempotency entries sweep
    expired entries on insert and cap each store at 256 live entries.
  - MCP: `validate_deck_spec` / `render_deck_spec` / `explain_deck_spec` store
    a patched spec by compare-and-swap; a call that lost a race with another
    patch on the same `deck_id` returns `STALE_REVISION` instead of silently
    dropping the other edit.
  - MCP: `generate_presentation` without `output_filename` now defaults to
    `presentation-<8 hex of the input digest>.pptx` (was `output.pptx`) and
    serializes writes per output path, so `content_hash` matches the file.
  - HTTP `/api/v1/convert`: at most `server.max_slides_per_request` (500)
    slides per request (400 `INVALID_REQUEST`), at most
    `server.max_concurrent_converts` (4) concurrent conversions (503
    `RATE_LIMITED`), conversion stops between slides once the request is
    cancelled, and the default `write_timeout` is 150s (a shorter value is
    raised to 2m30s) so timeouts return 504 rather than a dropped connection.
  - svggen HTTP server: `output.width` / `output.height` are capped at 10000,
    `output.scale` must be 0.5–10, PNG output is capped at 64M pixels, and the
    render cache is capped at 256 MiB (`CacheConfig.MaxBytes`).

- **2026-09-27 — MCP protocol-conformance fixes (`go-slide-creator-csclk.116`–`.129`).**
  The server advertises `experimental.compact_responses: {}` (an object, as the
  MCP schema requires) instead of `true`, and accepts either form from clients.
  Every tool `outputSchema` root is `type: object` around its
  `anyOf: [success, error_envelope]`. `get_shape_catalog` structuredContent is
  `{categories: [...]}` (was a bare array). `generate_presentation`
  `fit_findings[].slide_index` and `list_templates.supported_types` are no longer
  required (deck-level findings and the compact projection omit them).
  `audit_palette` `slides[].pairs` / `theme_matches` and `inspect_slide_images`
  `results[].findings` are `[]` rather than `null`. `swap_pattern` /
  `adopt_pattern` findings suggest `recommend_visual {intent, content_hints:
  {item_count}}` in every profile (was `recommend_pattern {item_count}`, which
  failed with `UNKNOWN_PARAMETER`). `mixed_fill_scheme` `use_semantic_color`
  fixes carry `value`. `pattern_overcrowded` omits cell-unit `first`/`second`
  on named-pattern slides. `submit_visual_review` gains status
  `reviewed_deterministic_blockers` plus `publishable` / `blocking_reasons` for
  artifacts whose `render_deck_spec` gate failed. The text synopsis keeps
  `output_path` and `fit_findings`. `table_density_guide` declares
  `dependentRequired: {style_id: [template]}`. A panicking tool handler now
  returns an `INTERNAL` isError result instead of killing the server.

- **2026-09-27 — DeckSpec fidelity fixes (`go-slide-creator-csclk.42`–`.49`).**
  - Raw slides accept the engine-set **`section_title`** (the
    `chrome.section_crumb` text). `semantic compile` now writes it, so
    `generate` on compiled output keeps the crumbs `semantic render` shows.
  - New semantic advisory **`SEMANTIC_BRIDGE_TOTAL_MISMATCH`** at
    `columns[i].value` when a bridge `total` after deltas differs from their
    running sum by more than 0.5% (strict promotes it to an error).
  - `meta.accent_strategy`, `meta.viewing_mode` and `meta.design_mode` are
    validated against their enums (`SEMANTIC_REQUIRED`, like `type_scale`).
  - Numbers inside list items at text positions (`kpis[].value`,
    `milestones[].date`, …) render as text instead of being dropped; YAML
    dates and zero-padded / hex integers keep their source text.
  - Structure-mode findings and rhythm warnings point at `structure.…`
    paths instead of nonexistent `slides[N]`.
  - Arabic/Hebrew text no longer panics fit measurement; the MCP server
    recovers a panicking tool handler as a tool error.
  - `plan_deck` splits long clauses at "and"/"while" and treats CJK
    punctuation as clause boundaries, so those facts are kept.

- **2026-09-27 — DeckSpec semantic fixes (`go-slide-creator-csclk.50`–`.56`, `.86`, `.92`).**
  - New advisory **`SEMANTIC_REFERENCE_UNRESOLVED`**: an option_matrix
    `recommended` / `decisive_criterion` (and aliases) or agenda `current`
    that names nothing on the slide.
  - A non-string slide `pattern` / `layout` reports `SEMANTIC_FIELD_TYPE`;
    per-slide `pattern.overrides.type_scale` was never supported (doc fixed).
  - `raw_json2pptx` pattern values are schema-checked by validate
    (`INVALID_SLIDE`), not only at render.
  - `team` members accept `photo` (path/url string or `{path|url, alt}`),
    mapped to `team-bios` `members[].photo`.
  - An over-budget `image_case` with a picture degrades to a two-column slide
    that keeps the image.
  - Sparse bare-label `process` flows compile with `max_height_pct: 50`.
  - Semantic render: substantive-review fit findings are `warning`, a rendered
    shape's text maps to its unique body field's `semantic_path`,
    `slide_scores` take the structural deductions, and render
    `explanation_summary` reports post-degrade `layout` / `visual_family`.
  - `waterfall-bridge` caption uses 1pt top/bottom insets so it no longer
    autofits below the readable minimum.

- **2026-09-27 — Template validators agree with generation (`go-slide-creator-csclk.32`–`.40`).**
  `template-check` now FAILs when layout_id `title` / `content` cannot resolve
  (Two Content or Closing merely sharing the tag no longer counts), when the
  theme part is missing / dangling / unparsable, when a font scheme typeface is
  missing or empty, when a scheme color is not 6-digit hex, when `p:sldSz` is
  missing or outside 914,400–51,206,400 EMU, when metadata `surface_tints` /
  `data_palette` values are invalid, and when a section divider has no
  `Section Number` (previously WARN). It WARNs on placeholders past the slide
  edge. `validate-template` folds every template-check FAIL into `findings` as
  `TPL.TEMPLATE_ERROR`, so `valid` is false for templates that cannot generate.
  The `examine-template --gate` adds `GATE.TEMPLATE_CHECK_FAIL` and
  `GATE.PROFILE_ERROR`. No response fields added or removed.

- **2026-09-26 — CLI source-loss error diagnostics retained (`go-slide-creator-3qzo4.55`).**
  CLI JSON error reports now retain actual source-loss code, authored path,
  `refuse` action, and repair parameters in the existing `fit_findings` array.
  Strict preflight refusals retain their findings too. Failure returns,
  `success:false`, error text, and destination preservation remain unchanged;
  unrelated failures do not acquire source-loss findings. No new schema fields
  or finding codes.

- **2026-09-26 — Actual source-loss publication guard in all fit modes (`go-slide-creator-3qzo4.41`, `go-slide-creator-3qzo4.45`).**
  Direct generation now refuses actual paragraph or table-row loss before
  publishing in default, `warn`, `off`, and `strict` modes. Previously the
  compatibility modes could publish incomplete drafts. This intentional
  behavior change preserves existing destinations and removes temporary
  archives. MCP retains the original source-loss code, authored content path,
  and remediation parameters in the existing finding envelope. There are no
  new input fields or finding codes, and no implicit change to slide count.

- **2026-09-25 — Pattern `cell_overrides` text keys honoured everywhere (`go-slide-creator-s1uvj.36`).**
  `font_size`, `emphasis`, `align`, `vertical_align` and `color` were accepted
  by every pattern that takes `cell_overrides` but applied only by the KPI
  family. They now restyle the cell's primary text in all such patterns (the
  index-to-text-target table is in docs/PATTERNS.md D15); `hero-detail` index 0
  now honours them, and a `vertical_align: "b"` override survives content
  re-centring. No schema shape changes.

- **2026-09-25 — Schema 4.147.0: pie/donut negative slices excluded (`go-slide-creator-s1uvj.30`).**
  A negative pie or donut value shrank the total, so the remaining arcs
  overlapped and their labels summed past 100% (`[-1, 2, 3]` read 50% + 75%),
  and an all-negative pie drew a full circle. Negative values are now excluded
  before totalling and reported as the new **`chart.negative_pie_slice`**
  (warning, promoted to refuse under strict fit; fix kind `replace_value`,
  params `{negative_count, labels, indices}`). A pie with no positive total
  draws nothing and reports `chart.zero_sum_pie`.

- **2026-09-25 — Schema 4.146.0: `contact-directory` and `text-sidebar` patterns; image `geometry` (`go-slide-creator-s1uvj.5`, `go-slide-creator-s1uvj.11`).**
  - **`contact-directory`** — key-contacts / "who to call" page:
    `values.groups[1-4]{name, people[{name, title?, photo?}]}`, at most 24
    people in total; overrides `accent` / `semantic_accent`, `columns` (3–5,
    default 4), `name_size`, `title_size`. Each person is a circular headshot
    (`photo`, the shared `{path | url, alt}` reference, cover-cropped) or an
    initials disc, beside a bold name and a muted title; one or two rows of
    people stack a large headshot above a centred name. Reports
    `BODY_TOO_LONG` when a name wraps past two lines or the directory cannot
    fit at 12pt with a 30pt headshot. `team-bios` `not_when` now points here
    for bio-less, grouped or larger directories.
  - **`text-sidebar`** — narrative introduction / foreword:
    `values{heading?, paragraphs[1-4], bullets?[0-6], sidebar}`; overrides
    `accent` / `semantic_accent`, `sidebar_side` (`right` | `left`),
    `sidebar_width_pct` (25–40, default 32), `body_size`, `sidebar_size`,
    `sidebar_style` (`tinted` | `filled`). Bullets follow the first paragraph
    that ends in a colon, else the last one. Reports `BODY_TOO_LONG` when the
    main column or the key message cannot fit.
  - **Shape-grid `image.geometry`** — `"rect"` (default) or `"ellipse"`: the
    picture frame's preset shape, so a contained square headshot renders as
    a circle. Other values fail validation.
  - `recommend_pattern` / `recommend_visual` route "contacts", "key
    contacts", "directory", "who to call" to `contact-directory` and
    "introduction", "intro page", "foreword", "key message sidebar" to
    `text-sidebar`. Both patterns are raw-path only (`raw_json2pptx` in a
    DeckSpec). Existing inputs are unchanged.

- **2026-09-25 — Schema 4.145.0: `state-shift-hub` pattern (`go-slide-creator-s1uvj.6`).**
  New named pattern for "today vs. future state" slides: a filled accent hub
  circle holding a short `hub_label`, flanked by 3–6 numbered stage `pairs`
  (`{title?, before, after, before_title?, after_title?}`). Today items sit
  right-aligned on the left beside outlined `01`..`06` nodes; future items sit
  left-aligned on the right beside filled nodes; the nodes lie on an arc
  concentric with the hub. Optional `left_header` / `right_header` add ruled
  column headers. Overrides: `accent`, `semantic_accent`, `title_size`,
  `body_size`, `hub_size` (a ceiling — the hub label shrinks to fit the
  circle, never below 12pt). No `cell_overrides`. `BODY_TOO_LONG` reports a
  description that outgrows its measured stage row, and a hub label that does
  not fit the circle. `recommend_pattern` / `recommend_visual` route "today vs
  future", "current vs target state", "state shift" and "from-to shifts"
  intents to it; a plain "current state assessment" still ranks
  `before-after` first. Raw path only (`raw_json2pptx` in DeckSpec).

- **2026-09-25 — Schema 4.144.0: new patterns `capability-heatmap` and `framework-grid` (`go-slide-creator-s1uvj.3`, `go-slide-creator-s1uvj.4`).**
  `capability-heatmap` takes `values: {tiers: [{label, description?}] (2-4),
  columns: [{header, sublabel?, cells: [{text, tier}] (1-6)}] (3-8)}`; each
  cell's `tier` must index `tiers` (0 = highest, filled with the accent). Its
  overrides are `accent`, `semantic_accent`, `header_size`, `cell_size`,
  `show_legend` (default true) and `header_shape` (`homePlate` default, or
  `rect`). `framework-grid` takes `values: {rows: [{label, cards: [{title,
  body?}] (1-4)}] (2-6)}` with overrides `accent`, `semantic_accent`,
  `label_width_pct` (10-35), `title_size`, `body_size` and
  `cell_accent_mode`. Both emit `BODY_TOO_LONG` when their measured rows
  cannot fit the content area; the heatmap also emits `TEXT_EXCEEDS_SHAPE`
  for a header word too wide for its column. `recommend_pattern` /
  `recommend_visual` route capability-map, automation-potential, heatmap and
  value-chain-matrix intents to the heatmap, and framework /
  change-management / levers-by-dimension intents to the framework grid.
  Neither is reachable from a DeckSpec kind; author them with
  `raw_json2pptx`. Existing inputs are unchanged.

- **2026-09-25 — Schema 4.143.0: `metric-list` and `labeled-rows` patterns (`go-slide-creator-s1uvj.1`, `go-slide-creator-s1uvj.2`).**
  Two new named patterns, both content-sized row stacks with hairline rules.
  `metric-list` takes `values.items[]` (3–7 × `{value ≤12, label ≤60,
  detail? ≤120, highlight?}`, at most one highlighted) and an optional
  `values.callout` (≤140) rendered as a full-width accent banner; overrides
  `accent`, `semantic_accent`, `value_size`, `label_size`, `value_width_pct`
  (15–50, default 28) and `cell_accent_mode`. `labeled-rows` takes
  `values.rows[]` (2–6 × `{label ≤24, sublabel? ≤60, body ≤300}`); overrides
  `accent`, `semantic_accent`, `label_style` (`filled` default | `text`),
  `label_width_pct` (12–40, default 22), `label_size`, `body_size` and
  `cell_accent_mode`. Both report measured `TEXT_EXCEEDS_SHAPE` and
  `BODY_TOO_LONG` warnings, and `recommend_pattern` / `recommend_visual` route
  "metric list", "stat stack", "by the numbers", "why what how", "labeled
  rows" and "row labels" intents to them. Neither is reachable from a DeckSpec
  kind yet; author them through raw `PresentationInput`.

- **2026-09-25 — Schema 4.142.0: `process-grid-2row` column headers and outcomes (`go-slide-creator-s1uvj.10`).**
  `process-grid-2row` values accept `column_headers` (3–6 strings, ≤24
  characters) and `outcomes` (3–6 strings, ≤32 characters). When given, each
  must have one entry per phase column, which requires `row1_phases` and
  `row2_phases` to have equal length; a mismatch is a `count_mismatch` error
  with a resize fix. Headers render as a content-sized row of bold 12pt
  labels with a 3pt accent underline above both tracks; outcomes render as a
  content-sized row of rounded pills on the accent's light tint beneath them.
  The cell under / over the row-label column stays empty. `cell_overrides`
  indices for the tracks are unchanged; headers, then outcomes, are appended
  after `row2_phases`. Omitting both leaves the output unchanged. The
  schema-maxima readability pin for the pattern moves to 10.4pt: at the
  all-"W" maximum the 40-character row labels autofit once both extra rows
  take their height.

- **2026-09-25 — Schema 4.141.0: seven-step and iconed `numbered-step-strip` (`go-slide-creator-s1uvj.9`).**
  `numbered-step-strip` `steps` now allows 3–7 items. `stacked-box` and `toc`
  accept the seventh step; `chevron` stays at six and a seventh step fails
  with a `max_items` error naming `stacked-box` / `toc`. Steps accept an
  optional `icon` (the shared IconRef: bundled name shorthand or
  `{name|path|url|svg_data, fill?, alt?}`), rendered for `stacked-box` / `toc`
  in an icon column between the number badge and the label, in the step's tip
  colour (or a readable ink), capped at 26pt. The column is all-or-nothing:
  steps without an icon get an empty cell. `chevron` rejects icons. With seven
  rows, `BODY_TOO_LONG` flags bodies over about 140 (`stacked-box`) or 135
  (`toc`) characters. Output without icons and with ≤6 steps is unchanged.

- **2026-09-25 — Schema 4.140.0: `phase-roadmap` parallel tracks (`go-slide-creator-s1uvj.8`).**
  `phase-roadmap` values accept `parallel_tracks` (0–4 strings, each ≤90
  characters) and `parallel_label` (≤24 characters, default `"In parallel"`).
  Tracks render below the descriptions as full-width, content-sized bars on
  the accent's light tint, with the bold label at the left spanning all of
  them behind an accent stripe. The block's height is taken from the phase-box
  row (20% of the content height, floored at 11%), so the rest of the roadmap
  and any callout keep their space. `cell_overrides` indices continue after
  the descriptions: the label, then one bar per track. Omitted or empty
  `parallel_tracks` leaves the output unchanged; `parallel_label` is ignored
  without tracks.

- **2026-09-25 — Schema 4.139.0: `comparison-2col` row connectors (`go-slide-creator-s1uvj.7`).**
  `comparison-2col` accepts `overrides.connectors` (boolean, default
  `false`). When true, the grid becomes `[45, 10, 45]`: the centre gutter
  holds a 24pt accent circle with a chevron, vertically centred on each body
  row and joined to both cells by an accent rule. Left cells take one neutral
  surface (or `row_fill`) with a left accent stripe; right cells take the
  accent's light tint with measured text colour. The header row keeps its
  two accent header cells over an empty gutter. `cell_overrides` indices
  still count only the left/right cells. Per-cell `BODY_TOO_LONG` budgets drop
  to 88% of the plain values. Output with the flag off is byte-identical.

- **2026-09-25 — Schema 4.138.0: semantic publication verdict requires visual approval (`go-slide-creator-uxfx8.1`).**
  `render_deck_spec` and `semantic render` now report
  `deterministic_ready`, `deterministic_blocking_reasons[]`, and
  `manual_review_required`. A fresh render can be deterministically ready
  but reports `publishable: false` until the current artifact has a complete
  approved all-slide visual verdict. `blocking_reasons[]` includes missing
  visual review. A clean unreviewed CLI render still exits 0; strict mode
  exits nonzero only for deterministic blockers.

- **2026-09-25 — Schema 4.137.0: measured type scale (`go-slide-creator-yfygk`).**
  DeckSpec `meta.type_scale` and raw top-level `type_scale` accept `compact`,
  `comfortable`, or `presentation`; semantic decks default to `comfortable`
  while raw decks remain compact unless opted in. Named patterns accept the
  same key in `overrides`, and raw shape grids/cells can override it locally.
  Sparse cell text grows only after resolved-bounds measurement, with role caps
  and a 70%/80% height budget; render and preflight use the same grown sizes.

- **2026-09-25 — Schema 4.136.0: chart callout-only content and semantic design defaults (`go-slide-creator-v22hn`, `go-slide-creator-an2az`).**
  `chart-insights-split` now accepts an empty `insights` array when a nonempty
  `so_what` carries the sole narrative point. A scalar DeckSpec
  `chart_insight.insight` compiles into that full-height callout; a distinct
  scalar beside an `insights` list becomes its implication. The compiler also
  emits larger KPI, agenda, and chart type defaults, while the takeaway band
  grows to 7.5% of slide height at 16pt. `takeaway_missing` recognizes the
  chart callout as the slide's visible implication. Existing raw inputs remain
  valid.

- **2026-09-25 — Independent title eyebrow textbox (`go-slide-creator-mb31w`).**
  A title-slide eyebrow now occupies its own textbox above the title text,
  reserving space within the layout's title region. It keeps the inherited
  title alignment but uses a 12–18pt minor font and a separate accent-color
  role, so title tracking and color no longer make the two lines look alike.
  A template-authored eyebrow placeholder is used when present. Eyebrow-only
  raw slides now emit the textbox; a layout with no title reports a warning
  instead of silently dropping the text (`go-slide-creator-gn157`). No
  input-schema version change.

- **2026-09-25 — Schema 4.135.0: template-independent body typography (`go-slide-creator-hw4vg`).**
  Generated body text now uses a density-based size range, preserving an
  in-range template size and normalising outliers before measured autofit.
  `TEXT_SIZE_OFF_TARGET` documents automatic corrections or reports a final
  size below the density target in generation and fit-report preflight. `list_templates` exposes nominal
  `body_font_size_pt` and original `template_body_font_size_pt` for its
  canonical content layout (five-paragraph basis).

- **2026-09-25 — Schema 4.134.0: measurable KPI metric budgets (`go-slide-creator-vqnct`).**
  Full-size `kpi-2up` through `kpi-6up` accept up to 12-character `big`
  metrics, including `EUR 48.25m`; `kpi-inline` retains its tighter
  eight-character ceiling. Full-size cards emit `BODY_TOO_LONG` when an
  in-budget value still cannot fit on one line at the chosen density,
  template width, font size, and icon position. The same ceiling is used by
  pattern validation, public schemas, and DeckSpec compilation.

- **2026-09-25 — Schema 4.133.0: template placeholder parity and compact layout IDs (`go-slide-creator-6ofcx`).**
  `list_templates` and `skill-info` now use examine-template's physical
  placeholder projection. Full and legacy compact layout details include
  footer/date/page-number placeholders and no duplicate Section Number alias.
  The default compact MCP listing now includes concrete
  `canonical_layout_ids` without adding the heavy layout details. The deck
  skill now distinguishes that slim default from legacy `mode="compact"`,
  which carries layout summaries (`go-slide-creator-zz4v4`).

- **2026-09-25 — Schema 4.132.0: complete pattern discovery placement fields (`go-slide-creator-izxpe`).**
  `show_pattern` and other pattern-discovery schemas now declare
  `bounds` and `max_height_pct`. Structured `values` objects with declared
  fields reject unknown properties in the published schema. A dropped
  `card-grid.values.cards` field now suggests renaming it to `cells`. The
  height cap declares the runtime's open `(0,100)` interval, including
  fractional percentages (`go-slide-creator-v0tg8`).

- **2026-09-25 — Schema 4.131.0: installed-skill drift detection and projected output schemas (`go-slide-creator-o6i9d`, `go-slide-creator-pzlsj`, `go-slide-creator-9vohe`).**
  The generate-deck skill frontmatter now carries a test-enforced
  `schema_version`. `get_capabilities` and `get_started` expose
  `skill_schema_version`; callers may pass their installed `skill_version` to
  `get_started` and receive a concise `skill_warning` with the install command
  when it is older. The published `get_started` output schema now includes its
  always-present runtime and no longer requires default-omitted
  `quality_workflow`. The `get_capabilities` output schema now requires only
  fields present in every section projection.

- **2026-09-25 — Schema 4.130.0: complete MCP authoring argument schemas (`go-slide-creator-scdp9`).**
  Semantic `strict` and `output_validation` inputs now declare their accepted
  enums. `patch`, repair `fixes`, and thumbnail `slide_indices` declare item
  shapes; both visual recommenders declare `content_hints` fields. The three
  handle-aware DeckSpec tools publish a top-level `oneOf` requiring exactly one
  of `spec` or `deck_id`, plus `patch` → `deck_id`. These declarations match
  existing handler behavior and let schema-aware clients catch invalid calls
  before sending them.

- **2026-09-25 — Schema 4.129.0: strict MCP argument values and semantic spec strings (`go-slide-creator-paxnw`, `go-slide-creator-jg51i`).**
  MCP tool calls now reject a supplied argument whose top-level value has the
  wrong declared type or is outside its declared enum, returning a structured
  `INVALID_PARAMETER` error with the offending path and expected type before
  the handler runs. This prevents values such as `slide_index:"3"`,
  `fit_report:"true"`, and `strict_fit:"strictly"` from silently falling back to
  defaults. The four semantic DeckSpec tools now declare `spec` as
  `object|string`, matching their existing support for YAML/JSON document
  strings as well as objects. Nested deck validation remains with the
  dedicated handlers.

- **2026-09-25 — Schema 4.128.0: shared DeckSpec list-entry schemas (`go-slide-creator-cfo3g`).**
  The compact closed schema embedded in `validate_deck_spec` now hoists
  repeated item-object definitions into `$defs` references. Its schema payload
  fell from 30,211 to 21,132 bytes, and the core MCP `tools/list` fell from
  102,032 to 93,582 bytes. All refs resolve after nesting under `spec`; the
  accepted DeckSpec fields and the public `semantic schema` output are
  unchanged. The schema fingerprint is unchanged because this is an existing
  tool's input-schema serialization, not a new tool or raw input field.

- **2026-09-25 — Schema 4.127.0: compact slide-kind discovery (`go-slide-creator-s9g1f`).**
  `list_slide_kinds{}` now returns kind summaries, required/typical fields,
  aliases, and one copy-ready example without every kind's large JSON Schema
  and composition list. Use `kinds:["kind_name"]` to filter and
  `fields:["item_schema","compositions"]` to opt into the omitted details.
  Unknown kinds/fields are rejected. Modern MCP clients already receive a
  bounded text synopsis beside `structuredContent`; older clients retain the
  complete text fallback. The schema fingerprint is unchanged (existing tool
  name, optional arguments and response projection only).

- **2026-09-25 — Schema 4.126.0: duplicate-title rewrite advisory (`go-slide-creator-kl1p5`).**
  Duplicate content-slide titles now suggest `differentiate_title`, an editorial
  advisory that identifies the repeated title and its peers. It does not offer
  a budgetless `shorten_title` call: truncation may leave the duplicate intact
  or erase the slide's point. `propose_repairs` surfaces guidance instead of an
  executable repair directive.

- **2026-09-25 — Schema 4.125.0: measured title-wrap repairs (`go-slide-creator-oxagt`).**
  Near-boundary wrapping caused only by substitute font metrics no longer
  produces an actionable `title_wraps` warning. Actionable wrap findings carry
  a measured `fix.params.max_chars` budget; informational wraps no longer offer
  destructive shortening. A parameterless `shorten_title` now returns
  `missing_title_budget` instead of applying a fixed 50-character default that
  could leave the title unchanged.

- **2026-09-25 — Schema 4.124.0: modern MCP text summaries and producer failure flags (`go-slide-creator-vn2bl`, `go-slide-creator-tkls4`).**
  Every tool result now includes a text content block alongside complete
  `structuredContent`. Modern-protocol sessions get a bounded JSON synopsis
  (at most 1 KB) with status, paths and initial findings/next action where
  available; older sessions retain the complete compact JSON fallback. Image
  results keep one native block per image. Producer tools now derive `isError`
  from the original payload even when the text block is summarized.

- **2026-09-25 — Schema 4.123.0: readable matrix horizontal-axis titles (`go-slide-creator-eg96u`).**
  `matrix-2x2` horizontal axis titles now accept at most 16 characters (down
  from 60); vertical axis titles retain their 60-character budget. A valid
  60-character unbroken wide title rendered at 10.1pt on the `modern`
  template. On `abstract`, 20 wide glyphs visibly crossed into the arrow
  despite a nominal 12pt OOXML size; 16 leave a clear gap. The title stays
  readable across shipped templates and the local p-style fixture.
  Over-budget DeckSpec matrix copy continues to degrade to the positioned
  bullet fallback.

- **2026-09-25 — Schema 4.122.0: readable matrix axis ends and shape-level findings (`go-slide-creator-x5pbi`).**
  `matrix-2x2` axis-end labels now accept at most 11 characters (down from
  20); the horizontal end-label boxes are wider and vertical end rows taller,
  without narrowing quadrants, so ordinary labels at the new budget fit at
  the 12pt present-mode floor. A longer
  semantic label degrades to the positioned bullet fallback. Render-time
  `TEXT_BELOW_READABLE_MIN` now identifies the generated OOXML shape by ID,
  and DeckSpec matrix axis-end findings map back to the authored field when
  its rendered text is unique.

- **2026-09-24 — Schema 4.121.0: template-aware DeckSpec validation (`go-slide-creator-wttox`).**
  `validate_deck_spec` accepts the same optional `template` default as
  `render_deck_spec` (spec pin > caller selection > archetype default), retains
  the resolved choice on its `deck_id`, and predicts pattern contrast using
  the rendered slide/section accent rotation. A follow-up render using only
  the handle keeps the validated template and reports it in
  `explanation_summary.template`.

- **2026-09-24 — Schema 4.120.0: explicit bar value-axis scale (`go-slide-creator-gpjwj`).**
  Bar and grouped-bar `style.scale` now accepts `linear` (default) or `log`.
  A wide positive range no longer auto-switches to log: bar lengths remain
  linear, value labels are enabled, and `chart.wide_range_linear` warns with
  split-chart or explicit-log options. An explicit log axis prints “log scale”
  beside its title; stacked bars reject log scale.

- **2026-09-24 — Schema 4.119.0: decision option recommendation (`go-slide-creator-m9crb`).**
  `kind: decision` accepts `recommended: true` on an option object. Exactly one
  usable option must be marked when options are supplied; missing or multiple
  selections are validation errors. The selected option gets an accent-filled
  Recommended treatment in the numbered strip or two-card layout, and a text
  label in the content fallback. String shorthand remains valid for unselected
  options.

- **2026-09-21 — Three-agent, two-run blind rating comparison
  (`go-slide-creator-0ek6.2`, `go-slide-creator-0ek6.3`).** `qualitybench
  --prepare-agent-ratings` now creates a manifest and six blank
  `reviewer_type=llm` ballots without launching reviewers.
  `--compare-agent-ratings` validates the complete 3x2 matrix and writes raw,
  repeatability, and consensus results. Numeric scores use the median of three
  per-agent two-run means; boolean defects require four of six votes, with 3–3
  ties left unresolved. These ratings remain supplemental and cannot satisfy
  the two-human release gate.

- **2026-09-21 — Canonical benchmark agent identity (`go-slide-creator-pixq8`).**
  `qualitybench --agent-model` and `--agent-version` now apply an authoritative
  identity to every run, preventing model-generated labels from weakening a
  frozen benchmark's provenance or comparability.

- **2026-09-21 — Bounded quality benchmark concurrency (`go-slide-creator-64kgu`).**
  `qualitybench --parallel N` now runs up to `N` independent agent requests at
  once while retaining deterministic evidence ordering. The default remains one
  worker, and provider execution still requires an explicit `--agent` command.

Tracks backward-incompatible and notable additions to the JSON input schema,
MCP tool surface, and Fix.Kind vocabulary. Agents compare `schema_version`
(from `get_capabilities`) across sessions to detect contract drift.

## Unreleased

### Added

- **2026-12-11 — Unreleased — `template_path` on every DeckSpec template tool (`go-slide-creator-vobk1`).**
  MCP: `validate_deck_spec`, `explain_deck_spec`, `plan_deck`,
  `recommend_visual` and `list_slide_kinds` take `template_path`, and
  `plan_deck`, `recommend_visual` and `list_slide_kinds` now declare `base_dir`
  (it resolves a relative `template_path`; the server CWD without it). CLI:
  `json2pptx semantic validate|render|explain --template-path FILE` (relative
  to the spec's directory; used when the spec pins no `meta.template`; not with
  `--template`). A `template_path` sent to a tool that does not take one
  (`compile_deck_spec`, `make_deck`, `score_candidates`, ...) is rejected with
  `UNKNOWN_PARAMETER` and a pointer to the registered-name argument or
  `presentation.template_path`, no longer a `rename_field` to `template`.

- **2026-09-28 — Unreleased — Charts show the title's point (`go-slide-creator-sdxii`).**
  New `chart_value.highlight` (also svggen `bar_chart` `data.highlight`,
  `chart-insights-split` `values.chart.data.highlight` and
  `horizontal-bar-with-callouts` `values.highlight`): 0-based indices and/or
  category names painted accent1 while every other bar is neutral dk1 at 38%.
  Omitted, a single-series time series accents its last bar and any other
  chart its largest; `[]` accents none; an unknown entry fails validation.
  Multi-series charts keep the series palette. Labelled bar and waterfall
  charts drop the value axis and gridlines for a 0.75pt dk1 baseline, 60%-of-
  slot bars and 10pt labels (bold on highlighted bars) with a true minus sign.
  Waterfalls (svggen and `waterfall-bridge`) paint decreases accent1,
  increases dk1 at 35% and totals / subtotals dk1 at 60%; the bridge's
  `accent` override now colours the decreases, and template semantic accents
  no longer drive its fills.
- **2026-09-28 — Unreleased — Section tracker, rule-based agenda, next-steps closer, KPI comparators
  (`go-slide-creator-r3gsw`, `go-slide-creator-7lzdh`, `go-slide-creator-lsfbi`).**
  `chrome.tracker` (raw) / `meta.chrome.tracker` (DeckSpec) sets the current
  section name above each content slide's title in 9pt accent1 caps with +8%
  letter-spacing, 6pt above the title, from `structure.sections` or, on a flat
  deck, the preceding section slide; title, section, closing and agenda slides
  and slides with an `eyebrow` carry none. The `agenda` pattern is restyled:
  28pt serif (`+mj-lt`) accent numerals, 16pt items, 0.5pt rules between
  content-height rows, no filled tiles; `overrides.highlight` now sets the
  current row bold and the others at 50% opacity. New pattern `next-steps`
  (2–6 `actions` {action, owner?, date?} and 0–3 `decisions` in a "Decisions
  requested" band with a left accent rule, no outline, no fill) and DeckSpec
  kind `next_steps`; `plan_deck format:"deckspec"` now closes on `next_steps`
  instead of `closing`, which stays available. `kpi-2up`…`kpi-6up` cells and
  `kpi_snapshot` KPIs take an optional `comparator` (alias `vs`, ≤24 chars)
  rendered as its own line in the delta's style; `kpi-inline` rejects it.
  Shape-grid paragraphs accept `alpha` (text opacity, percent). Shipped
  examples `board-deck`, `consulting-layouts` and `patterns-smoke` now use
  action titles. No schema version bump.

- **2026-09-24 — Resolved sparse-layout coverage (`go-slide-creator-atrbp`,
  `go-slide-creator-vk3ma`).** Raw-grid `sparse_layout` now measures painted
  cell area, non-text visuals, and wrapped text against the actual resolved
  bounds. It no longer calls full-bleed cards mostly empty because their
  labels are short. The unused newline-based detector and its tests were
  removed; regression tests exercise production preflight instead.

- **2026-09-24 — Honest section subtitle contract (`go-slide-creator-v8udd`,
  `go-slide-creator-8dmo0`).** Section dividers expose only `title` as authored
  placeholder text; their body slots may be decorative section numbers.
  `section.subtitle` is no longer advertised by the semantic schema or
  `list_slide_kinds` and now produces `SEMANTIC_UNKNOWN_FIELD` instead of being
  silently dropped. Raw slides targeting a missing `subtitle` get an actionable
  `placeholder_not_found` explanation without a misleading `title` suggestion.

- **2026-09-24 — Measured pattern ink occupancy (`go-slide-creator-b23g7`).**
  `expand_pattern` and `expand_patterns` now report `occupancy.ink_height_pct`
  alongside slot-based `filled_pct`. Text uses wrapped paragraph height and
  non-text visuals use their drawn height. Sparse multi-cell patterns emit an
  `underfilled_ink` capacity warning; `validate_pattern` exposes it as a
  `GRID.pattern_underfilled` advisory with a suggested height cap.

- **2026-09-24 — Span-safe cell budgets (`go-slide-creator-sjv0q`).**
  Expansion budgets and capacity warnings now map composite children and
  spanning cells back to their authored cell indices.

- **2026-09-24 — Consistent card-grid body budgets (`go-slide-creator-g25k8`).**
  `expand_pattern` now reports a pre-authoring body capacity at the authored
  body font size within the selected template's content area. Its body-only
  character count, density status, capacity warning, and `BODY_TOO_LONG`
  warning use the same per-cell limit.

- **2026-09-24 — Image placeholder cover crop (`go-slide-creator-x44hh`).**
  Raster images and native SVG images placed in a slide placeholder now fill
  its entire frame with a centered OOXML source crop instead of being
  contained with white bars.

- **2026-09-24 — Team-bios headshot frames (`go-slide-creator-ba6x8`).**
  Real headshots and initials tiles now use centered square frames instead of
  filling a wide photo row and cropping faces into a letterbox.

- **2026-09-24 — Semantic pointer ancestry (`go-slide-creator-1sz3c`).**
  Semantic source maps now resolve nested JSON Pointer findings through their
  nearest indexed-content ancestor and recover slide indices on unmapped paths.

- **2026-09-24 — Validation finding pointers (`go-slide-creator-zrhtv`).**
  Placeholder-based validation findings now address authored content indices;
  findings about unpopulated template placeholders target the slide. Semantic
  source maps retain the indexed finding-to-authoring mapping, while
  `repair_slide` still accepts legacy placeholder-name selectors.

- **2026-09-24 — Text autofit finding pointers (`go-slide-creator-iulg0`).**
  Render-time text autofit findings now target authored content array entries.

- **2026-09-24 — Render-time content finding pointers (`go-slide-creator-jmb4j`).**
  Diagram, chart, table, KPI, and heatmap render findings now target authored
  `/slides/{i}/content/{j}` array entries instead of placeholder-name selectors.

- **2026-09-24 — Chart finding path grammar (`go-slide-creator-v24b9`).**
  Chart and diagram dry-render findings now use JSON Pointer paths that
  resolve against the authored deck; renderer-derived fields and expanded
  pattern cells fall back to the nearest authored ancestor. Shared svggen
  labeling codes use `diagram.*` for non-chart diagram types.

- **2026-09-24 — `audit-palette` argument order (`go-slide-creator-zrskf`).**
  CLI options now work before or after the PPTX path, as the usage text
  advertises. Extra positional paths are rejected instead of silently ignored.

- **2026-09-24 — Theme-reference palette audit (`go-slide-creator-kdlod`).**
  `audit-palette` and MCP `audit_palette` now compare each picture's material
  chromatic colors with `theme1.xml` accents and standard 20/40/60/80% tints
  by default. Reports include `theme_matches`, `nearest_scheme_color`, tint,
  ΔE, and separate theme/pair violation counts. The former picture-to-shape
  check remains available with `mode=pair`; `mode=both` runs both in one render.
  The theme threshold defaults to ΔE 15. No input-schema version change.

- **2026-09-24 — Title eyebrow typography (`go-slide-creator-5w8ft`).**
  A title-slide eyebrow now follows its title placeholder's alignment instead
  of forcing left alignment. Its size tracks the subtitle at 70%, bounded to
  12–18pt; templates without a dedicated subtitle use 12pt. No input-schema
  version change.

- **2026-09-24 — Blank-canvas content-zone parity (`go-slide-creator-j9k68`).**
  True Blank layouts now use the same title-free, 5%-margin content rectangle in
  template discovery and shape-grid/pattern rendering. A deck rhythm grid no
  longer reinstates a title band on an explicitly blank canvas; a `headline`
  still reserves its own band. No input-schema version change.

- **2026-09-24 — Concrete full-image addresses and requirement guidance
  (`go-slide-creator-1tgzw`, `go-slide-creator-xc5bh`, schema 4.118.0).** A
  native `full-image` capability now reports its concrete `slideLayoutN` ID in
  `addressable_as`, preserving the semantic compiler's narrower canonical-name
  vocabulary. Recommendation `required_layout` is explicitly a feasibility
  label, not a value to copy into `slide.layout_id` or
  `meta.required_layouts`.

- **2026-09-24 — Derivable capability request paths (`go-slide-creator-syqke`,
  schema 4.117.0).** Template discovery now includes `addressable_as` (an exact
  `layout_id`, or `null`) and `request_via` for each `derivable_layouts[]`
  capability. A ready grid or image capability is no longer presented as if its
  name were necessarily a layout ID; a native `full-image` layout is exposed by
  its concrete `slideLayoutN` ID without expanding the semantic canonical names.

- **2026-09-22 — Uncapped grid attribution (`go-slide-creator-nf8ad`,
  `go-slide-creator-gt3ao`).** `SLIDE_UNDERUSED` now treats full-area explicit
  bounds as non-restrictive and uses `band_capped_by:"none"` for uncapped raw
  grids or patterns whose author selected the full area. The 22% threshold
  remains for these cases, with content-focused advice; only genuinely
  restrictive bounds use the 45% author-cap branch.

- **2026-09-22 — Pattern band-cap attribution (`go-slide-creator-hqar0`).**
  Geometry preflight now attributes `SLIDE_UNDERUSED` from authored pattern
  bounds, ignoring any `ShapeGrid.Bounds` attached by expansion. Content-sized
  patterns use the 22% threshold and content-focused remediation; explicit author
  bounds and `max_height_pct` retain the 45% threshold and cap advice.

- **2026-09-22 — CLI pattern content-fit validation (`go-slide-creator-or54d`).**
  `patterns validate` now runs the same expansion, post-expansion warnings,
  density, and cell-budget checks as MCP `validate_pattern`. `--template` and
  `--templates-dir` select template-aware bounds. `--json` now returns the
  standard findings envelope instead of `{ok,pattern,errors}`; blocking fit
  findings produce a non-zero exit and include actionable paths.

- **2026-09-22 — CLI pattern name authority (`go-slide-creator-jbav8`).**
  For `patterns validate` and `patterns expand`, the positional pattern name
  now wins when a full input file also contains `name`; both commands operate
  on the same explicitly selected pattern.

- **2026-09-22 — `validate_pattern` content-fit diagnostics (`go-slide-creator-dclyc`).**
  The MCP tool now accepts `theme_template`, `bounds`, and `max_height_pct`
  like `expand_pattern`, expands against the same context, and returns the
  standard findings envelope instead of the legacy `{ok,errors}` shape.
  Pattern value errors have field paths and `show_pattern` recovery; content
  budget and density failures set `ok:false` while the assessing tool call
  itself remains successful (`isError:false`).

- **2026-09-22 — Percent/currency value-format semantics (`go-slide-creator-3y4i0`).**
  `style.value_format:{style:"percent"}` now treats values in `[0,1]` as
  fractions and multiplies them by 100 (`0.412` renders `41.2%`). Values above
  `1` remain already-scaled percentages and emit
  `chart.percent_scale_ambiguous`. Currency formatting without `prefix` now
  defaults visibly to the generic `¤` marker and emits
  `chart.currency_prefix_defaulted`; set the intended symbol/code explicitly to
  avoid that advisory.

- **Narrative-first layout coverage and structured semantic sections
  (`go-slide-creator-5udoz`, `go-slide-creator-ieshl`).** DeckSpec accepts
  mutually exclusive flat `slides[]` or chapter-oriented `structure` with an
  optional cover, automatic agenda, ordered non-empty sections, and closing.
  Expansion produces sequential dividers, section crumbs, and semantic source
  paths. `meta.required_layouts` requests canonical native layouts as a planning
  constraint; explain reports requested, assigned, and missing coverage, and
  missing compatible coverage blocks publication.

- **Semantic evidence and visual-family diagnostics
  (`go-slide-creator-se9bw`).** Market-analysis decks of substantive length now
  warn when they contain no data-bearing evidence family, and longer decks warn
  when their non-structural visual vocabulary is materially narrow. Explain
  reports distinct and evidence-family counts.

### Fixed

- **2026-12-28 — Exhibit polish (behaviour, `go-slide-creator-c5bqa`, `-jvnku`, `-fsc6i`).**
  `next_steps` sizes its index column to hold "03" on one line in the template's
  heading face; `risk_heatmap` leaves a cell with no risk blank in every band (it
  replaces the en dash of `go-slide-creator-jy4s9`); a `roadmap` band grown to
  fill the slide keeps the same separator between every pair of phases.

- **2026-12-13 — MCP input errors and result shapes (`go-slide-creator-a6r0q`, `-2r8du`, `-r2g5g`, `-1oq7q`, `-7gwi7`).**
  A spec sent as a string that starts with `{` or `[` and is neither valid JSON
  nor valid YAML is reported as `invalid JSON at line L, column C: ... (near "...")`
  instead of the YAML decoder's message. A strict output-validation refusal names
  the blocking finding's code, part and slide, and `OUTPUT_VALIDATION_ERROR` is
  reported at that slide's DeckSpec path. `render_deck_thumbnails` returns at most
  8 images (about 5 MiB) per result: `remaining` lists the slides left out and
  `next_tool_call` is the render of the next page (`slide_indices`); an explicit
  `max_slides` is not capped. `validate_deck_spec` stores `base_dir` with a deck
  bound to a named template, so a render by `deck_id` resolves relative images.
  `meta` / `slides` / `structure` sent as tool arguments say to wrap the DeckSpec
  in `spec`.

- **2026-09-25 — Visuals in paired body columns share a top baseline
  (`go-slide-creator-18p0i`).** Charts retain aspect ratio and horizontal
  centring but start at the content-zone top. A content-sized table in a
  populated two-column body layout starts beside its sibling text; a lone
  short table remains vertically centred to balance whitespace.

- **2026-09-22 — Gantt milestone dates clear the time axis (`go-slide-creator-ff4hq`).**
  Milestone dates use day-first labels (for example `30 Jun`). When a label
  would enter the time-axis band, it sits beside its diamond within the row;
  an unfittable date is omitted with an overflow warning.

- **2026-09-22 — Right-axis titles clear wide tick labels (`go-slide-creator-316e7`).**
  Right-axis titles now use the same measured label-width clearance as left
  axes, preventing collisions when callers render a right-side value axis.

- **2026-09-22 — Y-axis titles clear wide tick labels (`go-slide-creator-9s6bu`).**
  Left-axis titles now clear the measured width of visible tick labels instead
  of using the labels' line height as their horizontal offset.

- **2026-09-22 — Line marker palette and dense-series clarity (`go-slide-creator-ofzjq`).**
  Line-chart point markers now use their series color, including colors chosen
  from a template palette. When adjacent plotted points are closer than twice
  the marker diameter, the series omits marker halos while retaining its line.

- **2026-09-22 — Readable pointed process-flow labels (`go-slide-creator-0e7lj`).**
  `process-flow-compact` now caps bands containing chevrons or right arrows to
  half a step's width. Both process-flow variants add only text padding inside
  the preset's already narrowed text rectangle, avoiding double subtraction
  of the point/notch width that wrapped short labels one character per line.

- **2026-09-22 — Semantic nine-box talent colors (`go-slide-creator-7itun`).**
  Native `nine_box_talent` cells now resolve negative, neutral, and positive
  score bands through the template's `semantic_accents`. Adjacent score bands
  use lightness steps of the same hue, replacing the positional accent mapping
  that made strong performers blue or weak performers green on some templates.

- **2026-09-22 — Usable vertical native process flows (`go-slide-creator-o7s5i`).**
  `process_flow.data.direction:"vertical"` no longer stretches every step and
  decision to 80% of the slide width. Boxes are content-sized with a 40% cap,
  step heights plus connector gaps stay inside the resolved frame, decision
  targets route onto left/right lanes, and branch labels sit beside connectors
  in the true edge-to-edge gap. Dimension-aware native preflight now emits
  `diagram.text_overlap` when a short frame still cannot preserve readable text
  or label clearance.

- **Semantic authoring contract hardening (`go-slide-creator-0vhs8`,
  `go-slide-creator-mim6r`, `go-slide-creator-oechj`,
  `go-slide-creator-sftti`, `go-slide-creator-kkgo7`,
  `go-slide-creator-baavc`, `go-slide-creator-vp36k`,
  `go-slide-creator-ld7lx`, `go-slide-creator-qstjs`).** Required-layout
  planning now finds a complete one-to-one assignment instead of relying on
  request-order first-fit. Structured parsing preserves the `slides` field's
  presence, rejects malformed nested containers, and diagnoses unknown section
  keys at their exact paths. Structured render manifests and MCP telemetry use
  the expanded slide count. Headline validation follows the layout that will
  actually render it, section-number comparison cannot overflow, and semantic
  validate/explain refuse unresolved templates. The full validate_deck_spec
  schema keeps closed structured payloads within the tools/list budget and
  publishes the canonical `required_layouts` enum. All DeckSpec schema variants
  now require at least one flat slide (`go-slide-creator-296v5`), matching the
  runtime gate.

- **Divider layout preservation and safe section-title fitting
  (`go-slide-creator-68by5`, `go-slide-creator-91yf7`).** Semantic title,
  section, and simple closing compilers preserve compatible planned native
  layouts. Section-title sizing now applies prominence before its final fit
  cap, keeping moderate one-line titles from shifting or clipping the adjacent
  section-number placeholder in rendered PowerPoint files.

- **Visible blank-canvas headlines and sequential section labels
  (`go-slide-creator-1hyr5`, `go-slide-creator-b1nye`).** Raw slides accept an
  optional `headline`, rendered in a reserved theme-aware band on
  `blank-canvas`; content-bearing canvases without one emit `MISSING_TITLE`.
  Numeric authored section labels that contradict automatic divider order emit
  blocking `SECTION_NUMBER_SEQUENCE_MISMATCH`, while matching padded values and
  non-numeric custom labels remain supported. Schema version advances to
  4.116.0.

- **PowerPoint-visible Porter connectors (go-slide-creator-7ec2s).** Native
  Five Forces arrows now store their resolved bounds and flip flags alongside
  the shape attachment metadata. PowerPoint previously treated their 1x1 EMU
  placeholder transforms as invisible while LibreOffice auto-routed them.
  Schema version advances to 4.115.0.

- **2026-12-13 — DeckSpec review fixes (`go-slide-creator-vfb0c`, `w2the`, `2yo9k`, `bnum7`, `czhzi`, `qjk6z`, `taek1`, `n3c8z`).**
  A `stat` with no `label` puts its `context` beneath the number (the slide
  title is no longer copied there); with a context over 80 characters and no
  label it asks for a label. A `quote` with a `role` and no name keeps the role
  in its bullet fallback. A string made only of whitespace in a payload is read
  as empty, so a blank label is refused like `""`. A `title` / `closing`
  `source` is also filed in the speaker notes ("Source: ..."), so a cover band
  skipped at render (`chrome_band_no_fit`) does not lose it. `image` takes a
  path or URL string on `image_hero` and on a `regions` image region. The
  `list_slide_kinds` examples carry action titles, `bullet_chart` and `heatmap`
  a source, and `photo_grid` says its example omits the pictures. The title
  budget is measured on figure-led headlines too, and `max_chars_per_line` is
  `max_chars` over `max_lines`. `pie_chart`, `donut_chart`, `funnel_chart`,
  `gauge_chart` and `treemap_chart` read flat label/value data like the short
  names.

### Added

- **Held-out quality benchmark fixture and two-human rating contract
  (go-slide-creator-0ek6).** `qualitybench --templates` now accepts
  `name=path:family[:heldout]`, and the default held-out family is the
  purpose-built side-logo portability fixture outside `templates/`. Rating
  CSVs carry `reviewer_type`; multiple reviewer files can be applied together,
  and only two distinct human reviewers satisfy a rated pair. Invalid scores,
  booleans, columns, and blind IDs fail fast. Schema version advances to
  4.114.0.

- **Measurable vision checklist and deterministic layout-balance prepass
  (go-slide-creator-brhc).** `inspect_slide_images` now requires explicit
  judgments for content coverage, peer baselines, type size, source lines, and
  completeness instead of accepting general praise. A conservative raster
  check reports P2 `layout_balance` when content/table slides concentrate ink
  above a largely unused lower content region; it runs in fallback mode and is
  merged into successful vision reports with `source: "deterministic"`.
  Schema version advances to 4.113.0.

- **Native OOXML diagram geometry preflight (go-slide-creator-72qai.3).**
  Fit reports now inspect the text geometry of diagrams rendered as editable
  PowerPoint shapes. Dense BMC, value-chain, panel, taxonomy, process, pyramid,
  house and icon layouts report `diagram.text_overlap`; dense heatmaps report
  shortened labels; stat cards report `diagram.text_below_readable_min` before
  autofit makes captions illegible. The round-2 native stress catalogue now
  produces findings while its real fixtures remain quiet. Schema version
  advances to 4.112.0.

- **Drawn svggen text-overlap finding (go-slide-creator-72qai.1).**
  `svggen.DryRender` now reports `diagram.text_overlap` with both colliding
  strings when measured text boxes intersect substantially. The CLI and MCP
  fit reports expose it as `RENDER.diagram.text_overlap`; diagonal tick labels
  are excluded until oriented text bounds can be measured reliably. Schema
  version advances to 4.111.0.

- **Full process-flow step targets (go-slide-creator-tp23k.33).**
  `process-flow` now reports `BODY_TOO_LONG` for step labels beyond the
  measured shape and count budget. Chevron and arrow labels hold about
  76/42/30/17 word-like characters at five through eight steps, with tighter
  limits for wide unbroken text. Rectangles and diamonds retain their
  80-character maximum except for wide unbroken text at seven or eight steps.
  Measurements used all four bundled templates. Schema version advances to
  4.110.0.

- **Matrix quadrant paired-copy target (go-slide-creator-tp23k.32).**
  `matrix-2x2` now reports `BODY_TOO_LONG` when an 80-character unbroken
  quadrant header is paired with more than about 176 wide unbroken body
  characters. Each field fits its schema maximum alone, and word-like copy
  retains the existing limits. The fit report names the quadrant and suggests
  word breaks. Measurements used all four bundled templates. Schema version
  advances to 4.109.0.

- **Chart-insights source line targets (go-slide-creator-tp23k.31).**
  `chart-insights-split` now reports `BODY_TOO_LONG` when a chart source
  exceeds about 108 characters with one insight and no headline/callout,
  or 95 characters with more right-column content. Insight bullets, chart
  caption, headline, and callout copy fit their individual schema maxima in
  the measured layouts. The no-chart layout retains the 120-character source
  maximum and its missing-chart warning. Measurements used all four bundled
  templates. Schema version advances to 4.108.0.

- **Pyramid narrow top-tier text targets (go-slide-creator-tp23k.30).**
  `pyramid` now reports `BODY_TOO_LONG` when wide unbroken top-tier text
  exceeds about 116/70 characters in four/five-tier layouts. Word-like
  labels and the wider middle/base tiers retain the 120-character maximum.
  The fit report names the top tier and recommends word breaks. Measurements
  used all four bundled templates. Schema version advances to 4.107.0.

- **Compact process-flow shape-aware label targets
  (go-slide-creator-tp23k.29).** `process-flow-compact` now reports
  `BODY_TOO_LONG` when a step label exceeds the measured space for its shape
  and step count. Chevrons and arrows allow about 41/40/35 word-like
  characters at six/seven/eight steps and less for wide unbroken text.
  Rectangles and diamonds retain more room. The fit report names the step
  and provides its two targets. Measurements used all four bundled templates.
  Schema version advances to 4.106.0.

- **Journey-maturity dense unbroken-description targets
  (go-slide-creator-tp23k.28).** `journey-maturity-model` now reports
  `BODY_TOO_LONG` when wide unbroken stage descriptions exceed about 177/143
  characters at five/six stages. Word-like descriptions retain their
  180-character maximum. Stage labels fit their 40-character maximum, and
  the current marker does not change the budget. The existing multiple-current
  diagnostic remains. Measurements used all four bundled templates. Schema
  version advances to 4.105.0.

- **Strategy-house shared pillar bullet budgets
  (go-slide-creator-tp23k.27).** `strategy-house` now reports
  `BODY_TOO_LONG` when average pillar bullet copy exceeds measured targets
  for pillar count, bullet count, and roof presence. Five pillars with five
  bullets and a roof hold about 52 characters per bullet; sparse pillars
  retain the 120-character item maximum. The fit report names the shared
  field and suggests reducing copy or bullets. Measurements used all four
  bundled templates. Schema version advances to 4.104.0.

- **Value-chain dense unbroken-description targets
  (go-slide-creator-tp23k.26).** `value-chain` now reports `BODY_TOO_LONG`
  when wide unbroken description text exceeds about 159/136/118 characters
  at eight/nine/ten steps. Word-like descriptions retain their 180-character
  maximum. The warning complements the existing one-line label diagnostic
  and names the step. Measurements used all four bundled templates. Schema
  version advances to 4.103.0.

- **Agenda dense unbroken-title target (go-slide-creator-tp23k.25).**
  `agenda` now reports `BODY_TOO_LONG` when a title in an eight to ten item
  agenda has an unbroken run over about 58 wide characters. Word-like titles
  and agendas of up to seven items retain the 100-character field maximum.
  The fit report names the item and recommends a word break. Measurements
  used all four bundled templates. Schema version advances to 4.102.0.

- **SCQA shared row copy budget (go-slide-creator-tp23k.24).**
  `scqa-summary` now reports `BODY_TOO_LONG` when a situation,
  complication, question or answer row exceeds about eight wrapped lines.
  Three to four similarly sized bullets fit about 125 characters each; one
  longer bullet can fit beside shorter ones. One or two bullets retain the
  240-character item maximum. The fit report names the row, and schema
  guidance describes the dense target. Measurements used all four bundled
  templates. Schema version advances to 4.101.0.

- **Stat-hero combined wide-copy diagnostic (go-slide-creator-tp23k.23).**
  `stat-hero` now reports `BODY_TOO_LONG` when long unbroken text across the
  value, unit, label, context and source overfills the single text stack.
  Word-like copy and isolated wide fields retain their schema maxima. The
  fit report suggests adding word breaks or moving context/source copy.
  Measurements used all four bundled templates. Schema version advances to
  4.100.0.

- **Waterfall-bridge ten-column label target (go-slide-creator-tp23k.22).**
  `waterfall-bridge` now reports `BODY_TOO_LONG` for column labels over
  about 32 characters at ten columns. Three to nine columns retain the
  40-character label maximum; unit and caption copy fit their schema maxima
  in the measured layouts. The fit report names the affected column.
  Measurements used all four bundled templates. Schema version advances to
  4.99.0.

- **Exec-summary shared support budget (go-slide-creator-tp23k.21).**
  `exec-summary` now reports `BODY_TOO_LONG` when five points and a bottom
  line together contain more than about 178 support characters per point.
  One longer support can fit beside shorter ones; three or four points and
  summaries without a bottom line retain the 200-character field maximum.
  The fit report and schema describe the dense target. Measurements used all
  four bundled templates. Schema version advances to 4.98.0.

- **Dual-org-ladder six-row title target (go-slide-creator-tp23k.20).**
  `dual-org-ladder` now reports `BODY_TOO_LONG` for member titles over about
  75 characters when six role rows share a slide. Organisation headers and
  member names remain readable at their schema maxima; two to five rows
  retain the 80-character title maximum. The fit report names the affected
  row and side. Measurements used all four bundled templates. Schema version
  advances to 4.97.0.

- **Quote-cluster combined copy target (go-slide-creator-tp23k.19).**
  `quote-cluster` now reports `BODY_TOO_LONG` when seven or eight quotes
  together exceed the measured three-row budget. Quote text fits about 148
  characters with maximum-length names and titles, or about 195 with shorter
  attributions. Isolated long quotes and layouts of up to six quotes keep
  their 240-character quote maximum. The fit report and schema describe the
  dense targets. Measurements used all four bundled templates. Schema version
  advances to 4.96.0.

- **Dense table-highlight paired copy targets (go-slide-creator-tp23k.18).**
  `table-highlight` now reports `BODY_TOO_LONG` for rows whose combined
  option name and detail exceed the measured dense-table budget. Six rows
  allow about 35/33/30 characters each at two to three/four/five to six
  criteria; five rows with five to six criteria allow about 37 each.
  Sparse layouts keep the 40/60-character field maxima. The fit report names
  the row and the schema describes these targets. Measurements used all four
  bundled templates. Schema version advances to 4.95.0.

- **Hero-detail icon card body targets (go-slide-creator-tp23k.17).**
  `hero-detail` now reports `BODY_TOO_LONG` when an icon card's body exceeds
  the room left by its title. Three icon cards allow about 200 characters
  with a title up to 38 characters, or 181 with a longer title. Four icon
  cards allow about 90/60/30 body characters for titles up to 27/48/60.
  No-icon cards and two-card layouts retain the 200-character body maximum.
  The warning names the card and measured target. Measurements used all four
  bundled templates. Schema version advances to 4.94.0.

- **Stylish panel shared bullet budgets (go-slide-creator-tp23k.16).**
  `stylish-panels` now reports `BODY_TOO_LONG` when a panel's average bullet
  copy exceeds the measured budget for its panel count, bullet count, and
  longest ribbon title. Short titles with eight bullets allow about 81/60/42
  characters per bullet at three/four/five panels; five panels with a long
  title can fall to 26. A single longer bullet still fits when its neighbors
  are short. The schema describes sparse and dense targets, retaining the
  200-character item maximum. Measurements used all four bundled templates.
  Schema version advances to 4.93.0.

- **Gantt body-loss diagnostic (go-slide-creator-d2pz1).** A
  `timeline-horizontal` stop with `body` copy in `gantt` style now receives
  `CONTENT_DROPPED` with the stop path and options to move or render that
  detail. The Gantt layout uses only the label and date range, so this makes
  previously silent copy loss visible before generation. Schema version
  advances to 4.92.0; the input fingerprint is unchanged.

- **Timeline copy targets by style and stop count
  (go-slide-creator-tp23k.15).** `timeline-horizontal` now reports
  `BODY_TOO_LONG` for dots and chevron bodies based on stop count and label
  length, since label and body share one shape. Seven dots allow about
  136 body characters with a short label or 76 with a long label; seven
  chevrons allow about 77 or 32. Chevron date labels also tighten to about
  27/22/18 characters at five/six/seven stops. Gantt date ranges remain
  readable at their schema maxima. Measurements used all four bundled
  templates and the corrected timeline geometry. Schema version advances to
  4.91.0.

- **Dense phase-roadmap date and milestone targets
  (go-slide-creator-tp23k.14).** `phase-roadmap` now reports
  `BODY_TOO_LONG` when date labels or milestones exceed measured per-phase
  targets: 30/60 characters at three or four phases, 27/52 at five, and
  22/42 at six. Schema descriptions include the row-count guidance; phase
  names and descriptions retain their existing maxima. Measurements used all
  four bundled templates. Schema version advances to 4.90.0.

- **Compact before/after shared bullet budget (go-slide-creator-tp23k.13).**
  `before-after-compact` now reports `BODY_TOO_LONG` when a side's bullets
  together exceed its measured vertical budget. Bullets of about 67, 133,
  and 200 characters use one, two, and three wrapped lines; each side holds
  about 12 lines with short headers or 10 when either header exceeds about
  46 characters. The warning names the side and suggests ways to recover
  room. Sparse bullets retain the 200-character schema maximum. Measurements
  used all four bundled templates. Schema version advances to 4.89.0.

- **Agenda-with-images paired copy targets (go-slide-creator-tp23k.12).**
  `agenda-with-images` now warns when a subtitle exceeds the readable room
  left by its title on a five- or six-row agenda with image labels. Titles up
  to about 65 characters allow about 150 subtitle characters; longer titles
  allow about 75 at five rows and no subtitle at six. Three or four rows, and
  agendas without image labels, retain the 160-character subtitle maximum.
  The title and subtitle descriptions include the paired limits. Measurements
  used all four bundled templates. Schema version advances to 4.88.0.

- **Horizontal-bar callout copy targets (go-slide-creator-tp23k.11).**
  `horizontal-bar-with-callouts` now emits `BODY_TOO_LONG` with the bar index
  and a measured readable target when a callout exceeds about 181 characters
  at six bars or 121 at seven or eight. Three to five bars retain the
  200-character schema maximum; labels and units remain readable at their
  existing maxima. The callout field describes these row-count budgets.
  Measurements used all four bundled templates. Schema version advances to
  4.87.0; the sparse input maximum remains 200.

- **KPI delta validation parity (go-slide-creator-rbkl9).** `kpi-inline`
  and `kpi-2up` through `kpi-6up` now enforce the existing 12-character
  `sub` schema maximum. The `delta`, `trend` and `change` input aliases
  normalize to `sub` and receive the same `max_length` diagnostic with a
  `values[i].sub` path. Schema version advances to 4.86.0; the schema
  fingerprint is unchanged.

- **Inline KPI combined-copy budgets (go-slide-creator-tp23k.10).**
  `kpi-inline` now emits `BODY_TOO_LONG` for dense icon cells when the
  caption exceeds the readable target implied by KPI count, number length
  and delta length. Five or six cells without icons, and up to four cells
  with icons, retain the 40-character caption limit. At five cells, an icon
  with an eight-character number holds about 16 caption characters without
  a delta and none with one; at six cells the limit can fall to 11 or zero.
  Schema guidance keeps the 40-character sparse maximum. Measurements used
  all four templates. Schema version advances to 4.85.0; the input
  fingerprint is unchanged.

- **Six-step chevron copy target (go-slide-creator-tp23k.9).** A
  `numbered-step-strip` with six chevrons now emits `BODY_TOO_LONG` naming
  any label above the measured 47-character readable target. Three to five
  chevrons and all `stacked-box` / `toc` labels remain readable at the
  60-character schema maximum; optional detail bodies stay readable at 180.
  The existing `TEXT_EXCEEDS_SHAPE` finding for labels that certainly break
  mid-word remains. Measurements used all four templates. Schema version
  advances to 4.84.0; the input fingerprint is unchanged.

- **Swimlane step budgets (go-slide-creator-tp23k.8).** `swimlane` now emits
  `BODY_TOO_LONG` with the lane, step and measured text target for each
  supported step-column/lane-count shape. The schema carries the 7×5 table
  while retaining the 80-character limit for sparse grids. Actor labels
  remain readable at the 40-character schema maximum. Measurements used all
  four templates. Schema version advances to 4.83.0; the input fingerprint
  is unchanged.

- **Team-bio card-count budget (go-slide-creator-tp23k.7).**
  `team-bios` replaces its fixed 24-word bio warning with measured
  member-count guidance: about 220 bio characters with 1–4 members and 141
  with 5–8. The second card row reduces text height; headshots do not change
  the text zone. The schema retains 220 as the sparse-card maximum and fit
  reports name the member and target. Measurements used all four templates.
  Schema version advances to 4.82.0; the input fingerprint is unchanged.

- **Phased-roadmap activity budgets (go-slide-creator-tp23k.6).**
  `roadmap-phased` now emits `BODY_TOO_LONG` with the workstream, phase and
  measured activity-pill target for each supported phase/workstream count.
  The schema carries the 7×5 table while retaining the 80-character limit
  for sparse grids. Phase labels and workstream names remain readable at
  their existing schema maxima in the four bundled templates. Schema version
  advances to 4.81.0; the input fingerprint is unchanged.

- **Comparison row budgets (go-slide-creator-tp23k.5).** `comparison-2col`
  now emits `BODY_TOO_LONG` with the row, side and measured copy target.
  The budget counts body rows plus one when headers are present: up to four
  effective rows hold about 200 characters per cell, five hold 196, six or
  seven hold 131, and eight or more hold 66. The schema description carries
  the table; the 200-character cap remains for sparse comparisons. Headers
  retain their 60-character limit. Measurements used all four templates.
  Schema version advances to 4.80.0; the input fingerprint is unchanged.

- **Driver-tree copy budgets (go-slide-creator-tp23k.4).** `driver-tree`
  now warns with measured leaf, branch-label and annotation targets based on
  total leaf rows, annotation-column presence and per-branch row span. Trees
  with 15–16 leaf rows warn to aggregate or split: even short copy is below
  the readable floor at default sizes. The schema describes the budgets while
  preserving the existing maximum lengths for sparse trees. Measurements used
  all four bundled templates. Schema version advances to 4.79.0; the input
  fingerprint is unchanged.

- **BMC cell copy budgets (go-slide-creator-tp23k.3).** `bmc-canvas`
  describes approximate per-bullet readable limits for each of its four cell
  geometries and emits `BODY_TOO_LONG` with the cell, bullet, and target when
  copy exceeds that limit. The narrow middle and bottom cells advise at most
  seven bullets. The schema keeps the 200-character bullet maximum for cells
  with enough space. Budgets were measured across all four bundled templates.
  Schema version advances to 4.78.0; the input fingerprint is unchanged.

- **Pull-quote readability role (go-slide-creator-tp23k.2).** The shape-grid
  readability collector now recognizes the quote row of a `pull-quote` pattern
  or its source-stamped expanded grid. That row is assessed as prose at the
  12pt presentation floor, rather than as a numeric KPI at 18pt solely because
  its authored size is at least 24pt. The schema-maximum 500-character quote
  with headshot is readable at the measured 15.1pt; a quote below 12pt still
  gets `TEXT_BELOW_READABLE_MIN`, and other display values keep the 18pt floor.
  Schema version advances to 4.77.0; the fingerprint is unchanged.

- **MCP enum completions (go-slide-creator-zhaw.3).** `initialize` advertises
  completions. `completion/complete` now filters current template, pattern,
  slide kind, archetype, chart type, fix kind and fit finding code vocabularies
  by prefix. Standard MCP completion references are prompts or resources, so
  the existing `json2pptx://templates`, `json2pptx://patterns`,
  `json2pptx://schema/deckspec` and `json2pptx://skill` resources carry the
  tool-argument vocabularies; `deck-from-brief.template` completes through
  its prompt reference. Unknown reference/argument pairs return an empty list.
  Schema version advances to 4.76.0; the raw input and tool-name fingerprint
  is unchanged.

- **MCP logging (go-slide-creator-zhaw.2).** `initialize` advertises logging,
  and `logging/setLevel` lets each client opt into contextual render start,
  finish and warning messages through `notifications/message`. INFO/WARN render
  events still reach stderr. The SDK filters each notification at that
  session's chosen level; its default error level suppresses these events
  until opt-in. Schema version advances to 4.75.0; the raw input and tool-name
  fingerprint is unchanged.

- **MCP workflow prompts (go-slide-creator-zhaw.1).** `prompts/list` now
  advertises `deck-from-brief` and `revise-deck`; `prompts/get` returns a
  ready-to-use user message with the task-specific `get_started` fast path and
  the shared final-revision visual review rule. The first prompt accepts a
  required brief plus optional template and slide budget. The second accepts
  a revision goal plus exactly one of a PPTX path or deck JSON. Schema
  version advances to 4.74.0; the raw input and tool-name fingerprint is
  unchanged.

- **External and slide-jump hyperlinks (go-slide-creator-repp.1,
  go-slide-creator-repp.2).** Text and bullets accept `link: {url}`;
  slide source attribution accepts `source_link: {url}`. A `shape_grid`
  shape or overlay badge accepts `link: {slide: N}` to navigate to a
  numbered slide in the final deck. External URLs use hyperlink relationships
  with `TargetMode=External`; slide jumps use slide relationships. Invalid URLs,
  ambiguous targets and out-of-range slide numbers are rejected. Schema
  version advances to 4.73.0.

- **`export_deck` PDF and notes handouts (go-slide-creator-c7gm.1,
  go-slide-creator-c7gm.2).** Given an existing PPTX, `format: "pdf"` retains
  LibreOffice's PDF conversion without rasterizing it; `format: "notes"`
  writes a Markdown handout with one titled section and speaker notes per
  slide, without LibreOffice. The response includes an absolute `output_path`
  and file size. Content-hashed filenames keep deck revisions separate.
  `json2pptx export` exposes the same formats on the CLI. Schema version
  advances to 4.72.0 and the MCP tool-name fingerprint changes.

- **Cancellable image renders and thumbnail progress (go-slide-creator-o7ii.1,
  go-slide-creator-o7ii.2).** The render image
  handlers pass the MCP call context through LibreOffice, ImageMagick, cache
  lookup, and thumbnail assembly. A queued call can leave the LibreOffice
  serialization slot when cancelled; an interrupted call returns `CANCELLED`
  and no image payload. `render_deck_thumbnails` emits
  `notifications/progress` only when `_meta.progressToken` is supplied: an
  initial conversion/loading update followed by one update per returned slide,
  with `total` equal to the number selected for delivery. Existing Go render entry points retain background
  context wrappers; new `*Context` variants accept cancellation. Schema version
  advances to 4.71.0; the raw input fingerprint is unchanged.

- **Recommendation routing for pricing and Sankey requests (go-slide-creator-0hb2j).**
  Pricing plan/tier intents favor `card-grid`; a bare `tier` no longer implies
  architecture. `recommend_pattern` and `recommend_visual` now return
  `candidates: []` with `unsupported_visual: "sankey"` when asked for a Sankey
  diagram, including in explicit shortlist mode, because no Sankey renderer is
  registered. Schema version advances to 4.70.0; the raw input fingerprint is
  unchanged.

- **DeckSpec kind `org` (go-slide-creator-zgvs).** A flat `nodes[]` reporting
  tree compiles to the `org_chart` diagram for up to seven nodes, three levels,
  and four direct reports per node. The compiler rejects duplicate IDs,
  missing parents and cycles at semantic paths; larger trees degrade to a
  complete attributed list with `SEMANTIC_PATTERN_DEGRADED` so svggen cannot
  silently prune named people. The node-label overprint fix is already present.
  Schema version advances to 4.69.0; the raw input fingerprint is unchanged.

- **DeckSpec kind `pillars` (go-slide-creator-r1k1).** Three to five named
  pillars compile to `strategy-house` when `objective` and `foundation` are
  supplied together, or `stylish-panels` without house framing. Pattern limits
  and malformed item fields are checked at semantic paths; a fallback preserves
  all text and reports `SEMANTIC_PATTERN_DEGRADED`. The closed schema and
  `list_slide_kinds` include a copy-ready example. Schema version is 4.68.0;
  the raw PresentationInput fingerprint is unchanged.

- **DeckSpec kind `bridge` (go-slide-creator-exo2).** Ordered additive
  `columns: [{label, type, value?}, …]` compile to `waterfall-bridge` for 3–10
  columns. `type` is `total`, `delta`, or `subtotal`; totals and deltas require
  numeric values, and a subtotal may use the running total (an explicit value
  must agree with it). Optional `unit`
  and `caption` pass through. Outside the visual's count or text budgets, the
  compiler preserves each component as a bullet and emits
  `SEMANTIC_PATTERN_DEGRADED`; malformed columns receive a field-path error.
  The closed schema and `list_slide_kinds` expose a copy-ready example. Schema
  version advances to 4.67.0; the raw PresentationInput fingerprint is unchanged.

- **Cell `max_height` for `shape_grid` (go-slide-creator-1j7jo).** A cell can
  set a maximum rendered height in points; the renderer centers shorter cells
  in their row. Horizontal compose retains each segment's row cap on its own
  cells, so a compact KPI row no longer stretches beside a full-height hero.

- **DeckSpec kind `quote` (go-slide-creator-ze1p).** A single attributed quote
  compiles to `pull-quote`; 3–8 attributed quotes compile to `quote-cluster`.
  Use `{kind:"quote", quote:"…", attribution:"…", role:"…"}` for one voice or
  `{kind:"quote", quotes:[{text:"…", name:"…"}, …]}` for a cluster. Two quotes,
  missing attributions and over-budget copy use a content slide with quote
  bullets and a `SEMANTIC_PATTERN_DEGRADED` finding. The closed per-kind schema,
  `list_slide_kinds` example and pattern reachability table include the kind.

- **`CHART_SERIES_LENGTH_MISMATCH` and `CHART_VALUE_NOT_NUMERIC`
  (go-slide-creator-pcrp).** `{categories: [Q1,Q2,Q3,Q4], series: [{name: Rev,
  values: [10]}]}` validated clean and rendered one bar over four ticks;
  `values: ["1", "two"]` rendered an empty plot with a format-error label. Both
  came back `ok: true` with a quality score of 100, so the deterministic gate an
  agent is told to run before rendering could not see the two most common chart
  mistakes.
  - `validate_deck_spec` / `semantic validate` now emit both as **errors**, at
    `slides[i].chart.data.series[j].values` and `…values[k]` respectively.
  - svggen refuses the same two shapes in its per-chart `Validate`, so
    `validate_input`, `validate --fit-report` and `generate_presentation` report
    them as `refuse` fit findings and validate agrees with generate.
  - Covers the categorical charts (bar, line, area, stacked bar/area, grouped
    bar, radar). `scatter_chart` / `bubble_chart` are exempt — they carry point
    objects in the same `values` field — and a time series is exempt from the
    length check only, not the numeric one.

- **Pattern `PostExpandWarnings` reach every surface (go-slide-creator-wn4v).**
  `BODY_TOO_LONG`, `CHART_PLACEHOLDER_EMPTY` and the other warnings a pattern
  emits about the content it was just given were read only by
  `preview_presentation_plan`. A `chart-insights-split` slide with no chart
  rendered 75% empty while `validate_input`, `generate_presentation` and
  `score_deck` all reported no issues, and `docs/PATTERNS.md` claimed otherwise.
  - They are now collected into the shared fit-finding set, so they appear in
    `validate_input`, `validate --fit-report`,
    `generate_presentation(fit_report=true)`, `generate --json-output-report`,
    `score_deck`, `render_deck_spec` and `preview_presentation_plan` alike, as
    review-severity findings scoped to `/slides/N/pattern`.
  - `expand_pattern`, `expand_patterns` and the `patterns expand` CLI gain a
    `warnings[]` array carrying the raw `"<CODE>: message"` lines — the tool for
    inspecting what a pattern does with your values now reports the pattern's
    own objection to them.
  - The collector re-expands the pattern even when the slide already carries a
    `shape_grid`, so the generate path (where the grid *is* the expansion) is
    covered rather than skipped.

- **`PATTERN_CONTENT_MISMATCH` (go-slide-creator-h339i).** Every check asked
  whether content *fits*; none asked whether it *belongs*. The calibration
  corpus's `B07_wrong_pattern` draws three KPIs as a timeline and a four-month
  plan as a 2×2 — every slide structurally sound, every detector silent, and a
  human grade of 30/100.
  - New `review`-severity finding with a `swap_pattern` fix (`params: {from,
    to}`), emitted from the authored `slides[].pattern.values` at preflight.
  - Three rules, each requiring **every** item to match: a timeline whose stops
    are all measurements against non-period labels; a 2×2 whose four quadrant
    headers are all points in time; a flow or pyramid whose every item is a
    short label carrying a figure.
  - Deliberately narrow: a bare number is a period, not a measure; a timeline
    of metrics against real periods is a trend; one named stop clears the rule;
    a step that mentions a figure in prose is still a step. Verified silent on
    all 19 bundled example decks and 15 of the 16 calibration decks.
  - `B07_wrong_pattern` now fails the quality gate for this reason and has been
    removed from `staticPathMisses`.

- **`plan_deck` → `budget_note` (go-slide-creator-whp97).** Role allocation
  scaled every slot count with the slide budget alone, so a brief with one
  comparison ("compare build vs buy") produced three comparison slots at a
  20-slide budget — and the comparison role may only use `comparison-2col` /
  `before-after`, so two of those three had to repeat whatever the variety cap
  said. The repeats were reported in `rhythm_check.repeated_families`, which
  described the problem rather than avoiding it.
  - Each role is now bounded by the pattern families it can draw on AND by what
    the brief carries for it. Surplus slots move to roles with headroom.
  - When nothing can absorb the surplus the plan returns **fewer slides than
    `slide_budget`** and explains it in the new top-level `budget_note` string
    (omitted when the plan used the whole budget).
  - The variety cap also searches the whole registry instead of a 12-candidate
    shortlist, and never moves a `comparison` slot outside its family.
  - Net effect on the planner's own metric briefs at budget 20:
    `repeated_families` goes from up to three over-used families to empty.

- **Real pictures in `team-bios` and `pull-quote` (go-slide-creator-hdpq).** An
  "Our team" page and a customer quote with a headshot — two of the most common
  slides in a pitch or credentials deck — could only be built as a raw
  `shape_grid`, abandoning the pattern's own sizing, because neither pattern had
  anywhere to put an image.
  - `team-bios` gains `values.members[].photo` and `pull-quote` gains
    `values.image`, both the `{path | url, alt}` reference `image-text-split`
    already uses: relative paths resolve against the deck JSON directory, URLs
    are fetched and cached, and the picture is cover-cropped to its frame.
  - A `team-bios` member without a photo keeps the initials tile, so
    photographed and un-photographed people mix on one slide; `photo_label` now
    applies only to that fallback. `pull-quote` without an image is unchanged.
  - `pull-quote` also gains `overrides.image_side` (`left` default / `right`)
    and `overrides.image_width_pct` (15–40, default 25). The headshot is a
    sibling column of the quote, not a wrapper around it, so the readability
    preflight still measures the quote text.
  - Alt text defaults to the person: the member's name and role, or the
    quote's attribution and role.
  - Both patterns' `version` goes to 2.
  - A photographed quote has a quarter less width, so a 500-character quote
    beside a headshot renders smaller than one without; the schema description
    says so and `TEXT_BELOW_READABLE_MIN` reports it.

### Added

- **`waterfall-bridge` gains `values.caption` (go-slide-creator-2fq1).** A
  bridge draws no value axis, so the scale was only ever implied by the bar
  labels. `caption` (optional, <=60 chars) renders once above the bars, right-
  aligned in `dk2` — "EUR millions", "$m, constant FX". It takes its band off
  the bar row, so a deck without one expands and renders byte-identically.

### Added

- **`get_started` steps carry `args_template` (go-slide-creator-bxve).** Every
  step was `{tool, when_to_call}` with no arguments, so agents called the tools
  exactly as the prose named them — `list_templates{}` at 153KB instead of 44KB
  with `fields:"compact"`, `get_capabilities{}` at 183KB instead of the ~6KB
  default projection, `list_patterns{}` at 70KB instead of 31KB. The error-path
  `next_tool_call` blocks already carried `args_template`, so the shape existed;
  it was missing from the one response every agent reads first.
  - Each step now carries the arguments worth sending: the cheap projections,
    the flags a gate is weak without (`fit_report`), and `"<…>"` placeholders
    naming where a path or content hash comes from.
  - The hints live in one table keyed by tool, so a tool named in several
    sequences reads the same way everywhere, and a test checks every key
    against that tool's real input schema — a hint naming a parameter that does
    not exist is worse than no hint.
  - `get_started` gains `verbose` (default false). `quality_workflow` repeated
    the MCP `initialize` instructions verbatim, which every client already
    received, so it is now opt-in; `completion_protocol` still carries the same
    rule in structured form. The CLI passes `verbose` because a CLI caller
    never saw the instructions.
  - An unrecognised `task` still answers with the `brief` workflow — blocking
    an agent's first call helps nobody — but it now says so in `task_warning`
    instead of echoing `task: "brief"` silently.

- **`purge_render_cache`, and the render cache is now bounded
  (go-slide-creator-dpys).** Every `render_*` call wrote content-addressed PNGs
  under the temp dir, and the documented cleanup was "removed by
  InvalidateCache or OS temp cleanup" — but `InvalidateCache` had no callers
  anywhere in the repo, nothing capped size or age, and no tool exposed it. One
  review session left 418 files / 13MB behind; on a long-lived MCP server the
  cache only grew.
  - Renders now sweep the cache: artifacts are evicted after **24h** unused,
    then oldest-first once the total exceeds **500 MiB**. The sweep is
    stat-based and throttled to once per 5 minutes, so a burst of renders pays
    for one walk.
  - `get_capabilities().runtime` gains `render_cache_bytes` (current usage) and
    `render_cache_policy` (the rule). Both are required fields.
  - New `purge_render_cache` tool / `json2pptx purge-render-cache` command for
    the deliberate reclaim, with `all: true` to ignore the bounds. Returns
    `{bytes_before, bytes_reclaimed, bytes_after, scope, policy}`.
  - `ArtifactCleanupPolicy` — echoed as `cleanup` on every path-returning
    render response — now states the bound that exists instead of naming a
    function nothing called.
  - `SchemaVersion` 4.63.0 -> 4.64.0 (new tool, new required runtime fields).

- **Sibling argument names are accepted on the three tools that spelled them
  differently (go-slide-creator-r1m3).** `validate_presentation_output` takes
  `path` while five other PPTX tools take `pptx_path`; `resolve_theme` takes
  `template_name` while eleven tools take `template`; `plan_deck` takes
  `slide_budget` while every slide-counting response field is `slide_count`.
  Each mismatch cost an agent a round-trip.
  - The majority spelling is now accepted on each and rewritten to the declared
    name before the strict-argument check and the handler run, so handlers read
    one name and the schema advertises one name. `template` is also accepted on
    `examine_template`, `list_template_settings`, `register_template_setting`
    and `delete_template_setting`.
  - The declared name still works and WINS when both are sent: a caller
    honouring the schema must not have its value discarded.
  - A genuinely unknown argument is still rejected with `UNKNOWN_PARAMETER`,
    `did_you_mean` and a `rename_field` patch.
  - A registration-time test asserts that any tool taking a pptx path accepts
    `pptx_path`, any tool taking a template accepts `template`, and any tool
    taking a slide count accepts `slide_count`, so the next tool cannot
    reintroduce the cost.

### Changed

- **Pattern bounds now affect expansion sizing (go-slide-creator-a2ldx).**
  `bounds` and `max_height_pct` are resolved before a named pattern chooses
  card height, font size, and flow geometry. Explicit `bounds` remain relative
  to the slide and are clamped to the template's content zone; `max_height_pct`
  remains relative to that content area. Compose segment bounds are still
  ignored with a warning, including during sizing.

- **Pattern expansion uses the template body font in generation and preview
  (go-slide-creator-ex74s, go-slide-creator-o1yei).** Generation previously
  passed theme colors but lost `BodyFont`; preview passed neither. Both now
  pass the same template colors and body font to font-sensitive pattern sizing
  and readable fill selection.

- **Horizontal compose segments keep independent rows (go-slide-creator-rbjas).**
  The expanded shape grid now hosts each segment in a nested grid spanning its
  allocated columns. A multirow segment can retain its own row heights, gaps,
  and vertical alignment beside a single-row segment. Preview cells and text
  and geometry preflight traverse those grids; segment `col_range` still
  describes the same parent columns.

- **`contrast_predicted` covers placeholders whose colour is inherited
  (go-slide-creator-j4364).** A layout that leaves its placeholder colour to
  the slide master's `txStyles` reported an empty `FontColor`, and the contrast
  preflight — which pairs `FontColor` with the slide's own background — skipped
  it entirely. So a deck with `background.color` on a layout like
  midnight-blue's Section Divider got a `contrast_autofixed` swap at generate
  time and silence at validate time.
  - `PlaceholderInfo` gains `InheritedFontColor`: what the placeholder actually
    renders at, resolved through the layout's `clrMapOvr` the way the
    render-time pass resolves it. `FontColor` keeps its narrower meaning — "the
    layout declared this" — because `examine_template` reports it to agents as
    the template's own declaration.
  - The colour map is not optional: modern-template's Section Divider maps
    `tx1` -> `lt1`, so resolving against the theme alone would predict the
    opposite of what renders.
  - No new findings on the bundled examples (all 19 checked, before and after).

- **Peer structural fills are one accent at two luminances
  (go-slide-creator-at7ij).** `dual-org-ladder` coloured its two org headers
  `accent1` / `accent2` and `process-grid-2row` its two rows
  `accent1` / `accent3`. Templates pick accent2 and accent3 for contrast with
  accent1, not kinship, so forest-green rendered green beside bright orange and
  green beside bright blue; midnight-blue, navy beside red. Neither is a
  contrast failure — the halves are just peers (two orgs in one engagement, two
  tracks of one process) and two brand hues say otherwise.
  - Both now default the second fill to the first accent at `lumMod 65000`.
    The schema defaults for `accent_b` and `row2_color` are empty rather than
    a scheme name, and describe the derivation.
  - An authored `accent_b` / `row2_color` is used verbatim: this changes
    defaults, not decks that made a choice.
  - Text colour still comes from the measured contrast of the actual tinted
    fill, so the light labels on both rows stay readable.

- **`recommend_pattern` admits it is pattern-only (go-slide-creator-m2u2).**
  `recommend_pattern("org chart of the leadership team")` returned `team-bios`
  at 0.97 **high** — the `org_chart` diagram is not in its universe, and
  nothing in the response or the tool description said so. A high band on an
  answer the tool cannot see is worse than no answer.
  - The recommender now asks the multi-category scorer the same intent. When a
    chart or diagram lands within 0.08 of the top pattern, the response gains
    `beyond_patterns: {category, name, score}`, every `high` band is capped to
    `medium`, and `next_tool_call` points at `recommend_visual` with the same
    intent.
  - Frameworks that exist as both a pattern and a native diagram
    (`bmc-canvas` / `business_model_canvas`, `process-flow` / `process_flow`)
    are exempt: redirecting there is the same picture under another name.
  - The tool description now leads with "patterns only" and names
    `recommend_visual`.
  - An intent a pattern genuinely answers is untouched: `agenda for the
    session` and `three big number KPIs` keep their `high` band and emit
    neither field.

- **Dense heatmap labels are shortened instead of overlapping
  (go-slide-creator-3rkpt).** The builder divided the available height by the
  row count with no floor and drew each label at full length into a box one
  cell tall, so a 14x14 grid of long labels rendered every row label on top of
  its neighbours and broke the column headers mid-word — and nothing reported
  it.
  - Labels are now measured against the box they will be drawn into and
    shortened with an ellipsis. The budget is a line count with a floor of one
    line, so a row shorter than a single line still gets one readable line
    rather than three overlapping ones.
  - `GRID_DIAGRAM_NARROW` carries the report, naming the grid size and how
    many labels were shortened, with `fix.kind: reduce_text` and
    `fix.params: {diagram_type, rows, columns, cells, labels_shortened}`.
  - A heatmap whose labels already fit is untouched and silent: a 5x4 renders
    byte-identically.

- **Taxonomy frameworks use the deck's accent instead of a rainbow
  (go-slide-creator-w0kj).** `business_model_canvas` coloured its nine cells
  accent1–6 plus repeats, `pestel` its six accent1–6, and `swot` its four
  accent1–4. Templates define accent3–6 as unrelated hues, so a forest-green
  deck rendered a nine-colour canvas with a cyan "Customer Relationships" box,
  and warm-coral got a cyan "Threats" quadrant. Colour carried no information
  and overrode the deck's `accent_strategy`.
  - BMC and PESTEL now use one hue — the deck's accent1 — with the BMC Value
    Proposition a step deeper, since the canvas privileges it.
  - SWOT keeps two accents for the one contrast it actually encodes:
    Strengths/Opportunities against Weaknesses/Threats.
  - `porters_five_forces` is unchanged; its colour tracks each force's
    `intensity`, which is information.
  - **`style.colors` now applies to these three diagram types**, which
    previously ignored it. Entries apply in cell order and a short list
    repeats, so the old rotation is one `style.colors` away and a single
    colour recolours the whole framework. A `#RRGGBB` entry is used at full
    strength; a scheme name keeps the standard cell tint.

- **kpi-Nup's 45% is documented as a base, not a cap
  (go-slide-creator-4uxi).** `kpiMaxCardHeightFrac` was passed to `clampPt` as
  the *lower* bound, so the "cap" was a floor and the row rose to whatever the
  tallest card needed. Renamed `kpiBaseCardHeightFrac`, and SKILL.md /
  docs/PATTERNS.md now state the invariant that is actually true. No behaviour
  change: a tighter ceiling was considered and rejected because a row cannot
  exceed the content area anyway, so capping below it would only clip cards
  whose text genuinely needs the height.

- **A thin delta's value label now sits against its bar
  (go-slide-creator-2fq1).** A bar too small to hold one line of value text
  already moved its label into the adjacent spacer, anchored to the bar's
  edge — but the text box's own ~3.6pt inset then held it further clear. On a
  6pt bar that read as a number floating level with nothing while every other
  label sat inside its bar. The near-side inset is now collapsed, so the label
  reads as belonging to the bar it labels. In-bar labels are unchanged.

- **`SEMANTIC_PATTERN_DEGRADED` splits the fallback advisories off
  `SEMANTIC_DENSITY` (go-slide-creator-kjc8l).** Eight slide kinds reported the
  same thing — "you asked for a visual, you are getting bullets" — as
  `SEMANTIC_DENSITY`, sharing the code with plain count-range advice. The code
  was a misnomer for the budget cases (a KPI value twenty characters too long
  is not a density problem) and an agent could not tell a fallback from a
  suggestion without parsing the message.
  - Every advisory that announces a fallback now carries
    `SEMANTIC_PATTERN_DEGRADED`: `agenda`, `team`, `stat`, `architecture`,
    `timeline`, `matrix_2x2`, `framework`, `image_case`, `decision`, `process`,
    `roadmap`, `executive_summary`, `kpi_snapshot`, `option_matrix`,
    `chart_insight` and the `comparison` cases that no comparison pattern can
    hold.
  - Each carries `fix.kind: "restore_visual"` with
    `fix.params.{from, to, reason}` — `from` is the pattern refused (`""` when
    the kind has not committed to one), `to` is `content-bullets` /
    `content-slide` / `native-two-column` / `insights-only`, and `reason` is
    `count_out_of_range` / `budget_exceeded` / `columns_unbalanced` /
    `scores_incomplete` / `score_unreadable` / `chart_data_missing`. The two
    `chart_insight` data findings keep their `provide_value` fix and gain the
    same three params, so the contract is uniform however the finding was
    raised.
  - `SEMANTIC_DENSITY` keeps only the advisories that do NOT cost the slide its
    visual: an over-wide or over-tall table, a row with fewer cells than its
    header, an unbalanced comparison a card-grid still draws, a dropped
    `table-highlight` badge.
  - `restore_visual` joins `get_capabilities().vocabularies.advisory_fix_kinds`.
    `describe_finding("SEMANTIC_PATTERN_DEGRADED")` returns remediation steps
    that branch on `reason`.
  - Severity and strictness are unchanged (warning under `warn`, error under
    `strict`), as are the messages and paths. No finding appears or disappears —
    only the code and the fix change.

- **`agenda-with-images` keeps the placeholder column rectangular
  (go-slide-creator-jodu).** `image_label` was read as a per-row switch: a row
  without one dropped its placeholder and spanned its title across the gap, so
  a five-item agenda whose last row had no preview rendered four tinted boxes
  and a hole, and the grid read as ragged.
  - The column is now all-or-nothing. One `image_label` anywhere earns every
    row a placeholder; rows without a label get the same tinted box with no
    caption.
  - No `image_label` on any item still collapses the column for every row and
    renders byte-identically to before.
  - `image_label` is documented as what it is — the caption inside the
    placeholder, not the switch that creates it. The `show_pattern` schema
    description says so.

- **`horizontal-bar-with-callouts` drops the callout column when no bar has a
  callout (go-slide-creator-i0x0).** `callout` has always been optional, but the
  layout was not: bars with nothing to say still reserved 40% of the width for
  an empty column and drew the per-bar accent tick beside it, so the slide came
  out as a row of floating coloured dashes next to bars squeezed into the left
  60%.
  - No bar carries a callout -> the outer grid is a single 100% column and the
    bars span the full content width. The label gutter keeps its absolute width
    (22% of the old 60% column = 13.2% of the full width), so every reclaimed
    point goes to the bars and the longest bar reaches the axis.
  - Some bars carry a callout -> the two-column split is unchanged, but the
    accent tick renders only on rows that actually have an insight to anchor.
  - No input change: a deck where every bar has a callout expands and renders
    byte-identically. `max_value` already defaulted to the largest bar value;
    what made the top bar look short was the empty column beside it.

- **An unknown icon name in a diagram panel is reported
  (go-slide-creator-puki).** `panels: [{title: "Simplify", icon: "layers"}]`
  rendered a panel with no icon while its siblings kept theirs, and the only
  trace was a server log line: `WARN panel native shapes: icon not embedded`.
  A shape_grid icon *cell* already reported the same typo, so one mistake had
  two fates depending on which surface the author used.
  - `ICON_BUNDLED_NAME_UNKNOWN` is now emitted for `panels[].icon` too, at
    `…diagram_value.data.panels[N].icon` (and at the cell's own path inside a
    shape_grid or pattern-expanded grid), carrying the same Levenshtein
    suggestions and a `replace_value` fix.
  - `action: review`, not the cell path's error: the panel still renders,
    minus its icon — which is exactly why it went unnoticed.
  - Reaches `validate_input`, `validate --fit-report`, `score_deck` and the
    `generate --json-output-report` fit findings.

- **Pattern ink follows the contrast fixer's order (go-slide-creator-1sel).**
  `readableTextOn` picked whichever of `lt1`/`dk1` had MORE contrast, so a light
  accent got `dk1` — pure black — while the generator's own contrast fixer
  swapped the card's text on the same fill to `dk2`. A black icon sat beside
  brand-dark text on one card, and the off-brand black
  go-slide-creator-sis2 removed from text was still reachable through every
  pattern that asked.
  - Both now try `lt1` → `dk2` → `dk1` and take the first that clears the bar,
    which is exactly `pickThemeTextColor`'s order. Text uses the 4.5:1 text bar,
    icons the 3:1 graphical one.
  - When nothing clears, the highest-contrast candidate still wins, so no case
    gets worse.
  - Verified on the reported deck: the accent3 card's icon and caption are both
    `#1B2A4A` (midnight-blue's dk2), and no icon in the deck is `#000000`.

- **Every fit finding carries `severity` (go-slide-creator-dwkkf).**
  `generate_presentation`'s `fit_findings` had no severity at all while
  `validate_input` reported the same finding as `info`, so a client filtering by
  severity got different answers from two tools about one fact.
  - `FitFinding` now marshals a derived `severity` (`refuse` → `error`,
    `shrink_or_split` → `warning`, everything else → `info`) on every surface
    that serialises one.
  - The mapping moved next to the actions themselves and
    `diagnostics.SeverityForAction` delegates to it, so the envelope and a raw
    `fit_findings` array cannot drift apart again.
- **`UNKNOWN_PARAMETER` suggests a synonym (go-slide-creator-dwkkf).** The
  server's instructions promise a `did_you_mean`, but
  `show_pattern{pattern: "agenda"}` got only "Accepted arguments: name":
  "pattern" and "name" share neither spelling nor tokens, so neither existing
  rule fired. A small same-meaning table (`pattern` → `name`, `prompt` →
  `brief`, `deck` → `presentation`, …) is consulted last, and only when the
  tool actually accepts the target.

- **Embedded templates keep their name (go-slide-creator-qbks).** A server
  started without `--templates-dir` materialised its template as
  `json2pptx-template-356087472.pptx`, and everything downstream that reads a
  template's identity off its base name saw a template called
  `json2pptx-template-356087472`. `recommend_visual` therefore returned no
  `layout_preview_png_path` at all and every candidate stayed
  `metadata_only: true` — on the documented default invocation.
  - The random part now goes in the temp DIRECTORY name
    (`<tmp>/json2pptx-template-XXXX/midnight-blue.pptx`), so the file keeps the
    template's own name and the embedded layout previews resolve.
  - Fixes every name-derived lookup at once rather than only the preview path.

- **`value-chain` fits its step labels (go-slide-creator-vo0j1).** The label
  size was fixed at 12pt regardless of the step count, so a ten-step chain
  rendered "Manufactur / ing" and "Decommissi / oning end- / of-life" — the
  bundled `examples/value-chain.json` shipped it.
  - The pattern now measures each label against its own column width, shrinks
    one shared size to fit, and reports what still cannot fit as a blocking
    `TEXT_EXCEEDS_SHAPE` from `PostExpandWarnings`.
  - The shrink floor is the RENDERER's floor (`shapegrid.MinTextSizePt`, 12pt).
    A first cut used 9pt and changed nothing: the shape_grid renderer raises any
    authored size below its floor back to 12, so the fit promised a size the
    render never used.
  - `examples/value-chain.json`'s ten-step slide is shortened accordingly and
    now renders with no mid-word break.

- **A measured mid-word break fails the quality gate (go-slide-creator-rxkt).**
  `TEXT_EXCEEDS_SHAPE` was advisory from every source, so `score_deck` returned
  `quality_gate.passed = true` on a deck whose chevrons rendered as
  "Internationalisatio / n programme".
  - A pattern raising the code from its own `PostExpandWarnings` — it has
    MEASURED that the text cannot fit at its readable floor — now carries
    `action: "shrink_or_split"`, which the default gate counts as P1 and
    refuses. `numbered-step-strip` is the first: it emits the code once it has
    surrendered every notch depth and shrunk the label to 12pt.
  - The deterministic geometry detector's own `TEXT_EXCEEDS_SHAPE` stays
    `review`. It estimates the box from authored sizes, and the estimate runs
    tight: a word measured 15% wider than its box renders on one line in
    `examples/process-grid-2row.json`. Blocking on the estimate would fail decks
    that are correct.
  - Verified: the reported deck now fails the gate naming the P1 finding, and
    passes again once the labels are shortened. No bundled example or
    calibration deck raises the blocking form.

- **`score_candidates` can tell candidates apart (go-slide-creator-sbqm).** The
  tool for choosing between alternative slides scored a real slide 100, a
  near-empty one 95 and an unreadable one 90 — a spread an agent reads as "all
  three are fine, take the first".
  - Each candidate now carries `axes: {fit, content, rhythm}`, the same
    severity weights split by what they judge, so two candidates with the same
    total can still be told apart and an agent can see WHICH dimension a
    candidate lost on.
  - `blocking_findings` counts refuse-action findings, and a candidate with any
    is ranked from **50** rather than 100: a slide the engine would refuse to
    render is not a choice. Measured on the reported trio: 95 / 20 / 5.
  - `slide_score` is unchanged and stays the number `score_deck` reports for the
    same slide; `score` is the ranking number.
  - New top-level `tie`: when the leading candidates score identically it says
    so, names what the tool cannot judge (which visual reads better) and points
    at `render_slide_image` / `inspect_slide_images`. Rank 1 on a tie is input
    order, not a verdict.

- **A misshapen chart list names the key, not the block
  (go-slide-creator-xp1x).** `data: {categories: [a,b], series: {Rev: [1,2]}}`
  reported "chart.data declares no data series (found keys \"categories\",
  \"series\")" — a message that contradicted itself and told the agent to
  replace the whole data block rather than retype one field.
  - A `series` (or, for pie/donut, `values`) that is present but is not a JSON
    array now reports `SEMANTIC_FIELD_TYPE` at
    `slides[i].chart.data.series`, naming what it is ("an object (keys
    \"Rev\")") and the shape it must take.
  - The original message is kept for the case it was written for: no such key
    at all.

- **The fact-loss guard proposes only a split the pattern accepts
  (go-slide-creator-qtjl).** `reduce_items` / `resize_list` refuse to drop an
  item carrying a figure and propose `split_pattern` instead. The proposal was
  unconditional, so on a 4-point `exec-summary` — which needs at least 3 points
  — following the refusal's own `next_tool_call` produced `points must contain
  at least 3 items, got 1`. The remediation the refusal advertised led into a
  hard error.
  - The guard now validates both halves before proposing: it keeps the point it
    was going to suggest when that is legal, falls back to the most balanced
    legal point otherwise, and when the pattern has no legal split at all
    returns no `next_tool_call` and a message naming the constraint and the
    alternatives.
  - `split_pattern` itself already refused an illegal point; it now shares one
    half-builder with the legality probe, so what the guard promises and what
    the fix does cannot drift.

- **Embedded chart and diagram fonts are subsetted (go-slide-creator-i0ep).**
  Every SVG the engine embeds carried the *whole* font family as base64 — 547 KB
  of Calibri regular plus 552 KB of its bold — re-embedded per chart. A
  six-chart deck shipped 6.6 MB of media for about 5 KB of actual drawing, and
  a 40-slide deck of charts would have been ~45 MB.
  - The canvas SVG renderer now subsets each embedded face to the glyphs that
    chart draws. `examples/charts.json` goes from 3.4 MB to 380 KB (each chart
    SVG 1.10 MB → ~20 KB), and the bundled example decks together from 14 MB to
    2.5 MB.
  - Renders are unchanged: every chart and diagram SVG was rasterised before and
    after and compared, with differences confined to glyph-edge antialiasing.
  - No JSON or response change.

- **Native `panel_layout` and `stat_cards` are sized to their content
  (go-slide-creator-5smrk).** A columns panel group gave every body rectangle
  the whole remaining placeholder height and a stat-card grid gave every card
  an equal share of it, so one sentence rendered as a bordered box around
  roughly 80% empty space and a two-line stat card as a tile three times
  taller than its own text.
  - Each body is now measured at the panel's own width; the band is sized to
    the tallest body in the row (so the panels keep a shared baseline) and the
    whole group is centred vertically in the placeholder. Stat cards are sized
    the same way, from the hero, caption and delta lines measured at their own
    font sizes.
  - Content that needs the full height keeps it: the sizing only ever shrinks,
    and a dense panel renders exactly as before. The measured height carries
    half a line of slack so a substituted font face cannot clip the last line.
  - No JSON, response or finding-code change — `panels[]` is authored exactly
    as before.

- **One title-length rule, measured (go-slide-creator-jcph).** Three
  contradictory numbers used to answer "is this headline too long?" on one
  deck: `title too long (106 chars, max 60)` from the quality score,
  `headline is 13 words; trim to 12 or fewer` from the content lint, and
  `max_chars: 29` in `validate_input`'s placeholder metadata for a layout that
  renders ~100 characters comfortably. An agent asked to shorten all titles had
  no single target, and a visibly two-line 54-character title still scored 100.
  - The measured verdict (`title_wraps` escalated to `shrink_or_split`, or
    `TITLE_OVERFLOW`) is now the only title-length finding. `validate` emits the
    identical record — same code, path and message — so the findings envelope
    carries it once; `max_length` no longer appears for titles.
  - The 60-character score fallback is deleted. A title that cannot be measured
    scores clean and is covered by `HEADLINE_TOO_LONG`, which in turn stands
    down for any title the measurement covered.
  - `max_chars` reported for a **title** placeholder is now the measured
    capacity of the box at the comfort size for the resolved font, not the
    geometric area estimate — in `validate_input` / `generate -dry-run`
    (`slides[].placeholders[]`), discovery (`layout_summaries[]`, full-mode
    `layouts[]`) and `examine_template` (`report.json` `layouts[]`). It is a
    property of the box, not of the current text, so `len(title) <= max_chars`
    means "no title finding". Body and other placeholders keep the estimate.
  - The `compact-title` layout tag is unchanged and remains the signal for a
    short section title; it is not derivable from the reported `max_chars`.

- **Porter's five forces no longer invents an intensity
  (go-slide-creator-ceodq).** A force with no `intensity` defaulted to `0.5`,
  so the renderer printed "Medium (50%)" under it and gave it the accent3
  tint. A chart nobody scored looked exactly like one scored medium across the
  board, and the colour coding — the whole point of the intensity — said
  nothing.
  - An unstated intensity is now distinct from `0.5`: the force is drawn on the
    template's neutral surface with **no intensity line at all**. A partially
    scored chart therefore shows which forces were assessed and which were not,
    on the slide itself.
  - A second contrast defect on the same slide: the intensity line was painted
    in the box's own scheme colour on the box's own tint of it, measuring
    1.55:1 on the accent3 tile. It is now picked against the fill a reader sees
    (5.63 / 7.08 / 10.11 after the fix).
  - The DeckSpec `framework` kind passes a stated intensity through, including
    the words `"high"` / `"medium"` / `"low"`, and does not invent one either.

### Added

- **`alt` on charts, diagrams and tables (go-slide-creator-6e8h).** Every chart
  was embedded with `descr="Revenue ($M) (bar_chart)"` — the title and the type
  name — and native diagram groups and table frames carried no `descr` at all,
  so a screen reader announced the shape of the picture and nothing in it, or
  nothing whatsoever.
  - New optional `alt` field on `chart_value`, `diagram_value`, `table_value`,
    and the `diagram` / `table` keys of a `shape_grid` cell. One sentence
    saying what the visual shows; it is written verbatim into the shape's
    `cNvPr/@descr`.
  - Without an `alt`, the engine now derives one from the payload instead of
    naming the type: `"Bar chart, Quarterly revenue ($M). 4 categories,
    1 series (Revenue), values from 34 to 48."` for a chart,
    `"Process flow. 5 steps."` for a structural diagram, `"Table, 4 columns by
    5 rows. Columns: Segment, FY25 revenue, FY26 revenue, Change."` for a table.
  - `MISSING_ALT_TEXT` covers two more surfaces (six in total): a content-level
    chart/diagram and a content-level table with no `alt`, plus the `diagram`
    and `table` cells of an author-written `shape_grid`. Still advisory
    (`review`) — the visual always renders. Pattern-expanded grid cells are
    exempt; the author has no field to annotate there.
  - DeckSpec visuals get an `alt` for free: `chart_insight`, `framework` and
    `table` compile the slide's `takeaway` (else its `title`) into the visual's
    `alt`, which an `alt` on the author's own `chart` payload overrides.

- **`get_started` says what the server can actually do
  (go-slide-creator-a7fh).** Started without LibreOffice or ImageMagick, the
  whole surface looked identical: `initialize`'s instructions were
  byte-for-byte the same, `tools/list` still advertised
  `render_deck_thumbnails`, and `get_started` still handed back a workflow
  ending in "render every slide and look at it". Only
  `get_capabilities.runtime` knew — 183KB into the session — and the agent
  found out when the MANDATORY completion step failed.
  - Every `get_started` response now carries a **`runtime`** block
    (~200 bytes): `{render_available, missing_commands[], templates_dir,
    output_dir, settings_write_enabled}`. It also hands an agent the output
    directory on its first call.
  - When rendering is unavailable, the server's `initialize` **instructions**
    gain a `RENDER TOOLING MISSING` line, `get_started` drops the render /
    inspect steps from `fast_path` and `sequence`, the step that now ends the
    path says to deliver `pptx_path` and declare the deck UNREVIEWED, and
    `completion_protocol.complete_status` becomes `draft_needs_visual_review`.
    A path that never rendered (`validate-only`) is left exactly as it was.
  - On a server with the toolchain installed, nothing changes.

- **DeckSpec kind `architecture` (go-slide-creator-162os).** A 10-slide
  product-launch deck needed `raw_json2pptx` for its platform stack, which drops
  the author back into the raw pattern dialect (values-object vs values-array,
  `name` vs `label`) with none of the DeckSpec `semantic_path` diagnostics.
  - `{tiers: [{label, description?|items?}], rails?}` compiles onto the
    **arch-stack** pattern: 3–6 tiers top-first, up to 3 cross-cutting rails
    beside them. `layers` aliases `tiers`, `side_rails` aliases `rails`, and a
    tier's `items` are joined into its detail line.
  - Outside the pattern's budgets (tier count, a 60-char label, a 120-char
    detail, a 30-char rail) the slide degrades to a bullet list carrying every
    word, rather than being truncated into a `maxLength` or blocking the render.
    `validate_deck_spec` says which budget it broke.
  - `explain_deck_spec` advertises `arch-stack` only when the payload will
    actually compile to it, so explain and compile agree.
  - The core `tools/list` budget rises from 96KB to 104KB (99,172 bytes today):
    every kind is embedded in both spec tools. Shrinking that schema is filed
    separately (go-slide-creator-gvi6z).

- **`chart_value.style.value_format`: one number format per chart
  (go-slide-creator-e2ck9).** Within one chart the axis and the data labels were
  formatted by different code with different rules: on `[1240, 865, 413]` the
  axis printed `1000 / 1200 / 1400` while the bars printed `1,240 / 865 / 413`,
  and past 9,999 the axis switched to compact notation while the labels kept
  grouping digits. Nothing reached both — `data.data_labels.format` formatted
  the labels only — so a EUR deck could not get `€1.2M` on the axis at all.
  - **`style.value_format`** `{style: plain|compact|percent|currency, decimals,
    prefix, suffix, thousands_sep}` is applied to the value-axis ticks, the data
    labels and any in-mark label alike. Accepted on `chart_value.style` and on a
    diagram's `style`. The keys are closed and walked by the unknown-key check,
    so a typo inside the block is reported rather than dropped.
  - **The default now agrees with itself.** One formatter is derived per chart
    from its own values and used by every side: grouped digits with enough
    decimals to keep the labels distinct, switching to compact notation on a
    chart WITH a value axis once the numbers pass 9,999 (the axis's own
    long-standing rule, now shared). Charts with no axis to agree with (funnel,
    gauge, treemap) keep grouped digits. The axis still takes its decimal places
    from its tick step, not from the data, so a whole-numbered axis prints `1`
    and not `1.0`.
  - Renders that change: axis ticks over 999 now group (`1,000` where it said
    `1000`), and a bar/line chart's labels compact when its axis does
    (`1.2M` where it said `1,240,000`). A caller-supplied
    `data_labels.format` is still honoured verbatim and never rewritten.

- **`render_deck_thumbnails` can render just the slides that changed
  (go-slide-creator-2018).** Its only narrowing knob was `max_slides`, a prefix
  cap, so a repair loop that fixed one slide of fifteen re-pulled all fifteen
  thumbnails — measured at 346KB of base64 per pass, nearly all of it images the
  agent had already seen.
  - **`slide_indices: [int]`** renders only those 0-based slides, one image block
    each, ascending, de-duplicated. Pass `render_deck_spec` /
    `validate_deck_spec`'s `changed_slides` verbatim. Mutually exclusive with
    `max_slides` (`AMBIGUOUS_INPUT`). An index the deck does not have is an
    `INVALID_PARAMETER` naming the real slide count, never a silent omission; an
    empty array is refused rather than read as "the whole deck".
  - The response gains **`slide_count`** (the deck's size, whatever came back)
    and **`selected`** (the indices that did), so a narrowed pass cannot be
    mistaken for a full one.
  - Measured on the 15-slide deck: full pass 346,278 response bytes / 15 images;
    `slide_indices: [4, 9]` 39,643 bytes / 2 images.
  - CLI parity: `json2pptx render-thumbnails --slides 1,3`.

- **Deck handles: a revision is a patch, not a re-upload
  (go-slide-creator-voxp).** Every spec tool was stateless, so the agent was the
  only place the deck lived and paid for that on every call: a measured 15-slide
  DeckSpec loop resent the whole 3,695-byte spec on 5 of 8 calls, and a one-line
  title fix cost a full spec re-upload plus a full-deck re-render plus 15
  re-inspected thumbnails.
  - `validate_deck_spec`, `render_deck_spec` and `explain_deck_spec` now return
    **`deck_id`** — a handle on the spec the server holds. `spec` is no longer
    required on any of them: send `deck_id` instead. Setting both is
    `AMBIGUOUS_INPUT`; an unknown or expired handle is `INVALID_PARAMETER`
    naming `spec` as the way back. Handles are per server process, live 1 hour,
    and refresh on each use.
  - **`patch`**: `[{op, path, value}]` applied to the stored spec before the
    call acts on it. `op` is `replace` | `add` | `remove`; `path` is a JSON
    Pointer into the DeckSpec (`/slides/3/title`, `/meta/template`, `add` at
    `/slides/6` to insert and at `/slides/-` to append, `remove` at `/slides/2`
    to drop). Ops apply in order; a malformed one is refused naming its index
    and leaves the stored deck untouched. Requires `deck_id` — a `patch`
    alongside a literal `spec` is refused rather than silently ignored.
  - **`changed_slides: [int]`** on all three responses: the 0-based slides the
    patch changed, compared by per-slide content digest, which is the `slides`
    list to pass to `render_deck_thumbnails`. Inserting or removing a slide
    reports the shifted tail, because it moved.
  - A handle remembers the template its last render resolved to, so a
    `render_deck_spec` driven by `deck_id` with no `template` cannot silently
    restyle the deck. A YAML spec is stored as canonical JSON (and its
    remembered filename follows), so YAML decks patch like JSON ones.
  - The stateless form is unchanged: every one of these arguments is optional,
    and a server without a handle store simply omits `deck_id`.

- **`get_started(task="revise")` leads with the DeckSpec
  (go-slide-creator-voxp).** Its `fast_path` was the raw-deck repair chain
  (`auto_repair`, or `repair_slide` where the core profile hid it) and named no
  DeckSpec at all, so a deck authored the recommended way had no documented
  revise path. `fast_path.tool` is now `render_deck_spec` in both profiles, with
  `deck_id` + `patch` → re-render → thumbnails of `changed_slides` as its
  `steps`; the raw-deck chain remains the second branch in `sequence`, and the
  notes now say which path belongs to which kind of deck (`repair_slide`'s fixes
  edit compiled slide JSON and do not travel back into a spec).

- **MCP resources: the deck is deliverable without a filesystem path
  (go-slide-creator-fx52).** `resources/list`, `resources/read` and
  `resource_link` all returned `-32601`, and `initialize` advertised
  `tools` only. The whole workflow's one deliverable came back as
  `pptx_path: /abs/path/on/the/server`, so on a containerised server, a remote
  deployment, or any sandbox whose file tools cannot see the server's output
  directory, the agent could not hand the user the deck it had just made.
  - The server now advertises the **resources capability** (no subscriptions —
    a generated deck is immutable once written; no list-changed — the static
    set is fixed at startup).
  - **`json2pptx://deck/{filename}`** serves a generated `.pptx` as a base64
    blob with the OOXML presentation media type. The blob's sha256 equals the
    response's `content_hash`. The URI names a file inside the output directory
    and nothing else: the name is reduced to a base name, so a traversal, an
    absolute path or a non-`.pptx` is refused.
  - **`generate_presentation` and `render_deck_spec` append a `resource_link`
    content block** pointing at that URI, so a host can offer a download
    without reading the blob. It is additive — the JSON payload is unchanged —
    and a failed call carries none.
  - **Four read-only resources** serve what agents otherwise pay a tool call
    for every session, cacheable by the host: `json2pptx://templates`,
    `json2pptx://patterns`, `json2pptx://schema/deckspec` and
    `json2pptx://skill` (SKILL.md, now embedded in the binary).

- **Slide backgrounds: `background.color` and `background.overlay`
  (go-slide-creator-uy5s).** `background` was `{image, url, fit}` only, so the
  standard "one dark slide in a light deck" — a statement, a section break, a
  pull quote — could only be faked with a full-bleed `shape_grid` cell, which
  then fought the layout's own title placeholder for the same space. And an
  image background had no scrim, so a hero photo rendered the template's dark
  title over whatever the picture happened to be.
  - **`background.color`** takes a scheme name (`dk2`, `accent1`, …) or a hex
    value and fills the slide via `<p:bg><p:bgPr><a:solidFill>`. A scheme name
    stays a scheme reference, so it follows the template's theme.
  - **`background.overlay`** `{color, alpha}` is a full-bleed scrim over the
    background image — the same shape a `shape_grid` image cell already
    accepted, one level up where a hero slide needs it. Defaults: `dk1` at
    `0.45`. It is inserted first in the shape tree, so it paints above the
    background and below every placeholder, grid cell and picture.
  - **Text contrast is enforced against what the audience sees**: the slide's
    own `color`, or the scrim when its alpha is at least 0.35, falling back to
    the layout's fill as before. A deck's dark statement slide now gets its
    title checked against the dark fill rather than against a layout background
    nobody can see.
  - **New finding `TEXT_OVER_IMAGE_UNVERIFIED`** (`review`, fix
    `provide_value`): a slide puts text on a background image with no overlay.
    A photo has no single colour, so no contrast verdict is possible — the
    engine says so instead of guessing one. Silent on picture-only slides and
    on slides that set `contrast_check: false`.

- **New slide kind `table` (go-slide-creator-e4h1).** A plain data table — the
  financials, the segment split, the pricing tiers — had no kind, so the most
  ordinary business slide there is needed `raw_json2pptx`; `kind: table` came
  back "unknown slide kind".
  - `headers` (alias `columns`) and `rows`. A row is a list of cell values or an
    object keyed by header label; short rows render blank cells rather than
    dropping a column, and cells keep the author's own numeric literal.
  - `column_alignments` (`left` / `center` / `right`), `highlight_column` (a
    header NAME or a 0-based index), `totals_row`, `column_types`. With none of
    them set, no style block is emitted and the template's own table style
    renders verbatim.
  - Compiles to a native table content block, so it inherits the engine's table
    machinery (banding, totals emphasis, font scaling, the fit report's density
    findings). `validate_deck_spec` reports the renderer's 6-column / 7-row
    budget and any row whose cell count does not match the headers, at
    authoring time rather than after a render.
  - Without a header row there is no table to build, so the rows degrade to
    bullets labelled by whatever headers exist.

- **New slide kind `option_matrix` (go-slide-creator-6o1r).** The DeckSpec path
  compiled to 5 of 43 patterns, and the options × criteria evaluation matrix —
  the slide a recommendation is actually argued on — was not one of them. Three
  reviewers independently reached for it and had to drop to `raw_json2pptx` with
  a hand-written pattern block.
  - `criteria` (2–6, alias `columns`): a string label or `{label, scale?}` for a
    per-column scale. `options` (2–6, alias `rows`): `{name, detail?, scores[]}`
    with exactly one score per criterion.
  - `scale` is `harvey` (default), `rag` or `text`; `recommended` and
    `decisive_criterion` take a NAME (matched against `options[].name` /
    `criteria[].label`) or an index, and highlight that row / column.
    `highlight_label` badges the recommended row.
  - Compiles to `table-highlight`. Outside the pattern's bounds — or with a
    score the scale cannot read — it degrades to a bullet list that still
    carries every score, labelled by criterion, and `validate_deck_spec` says
    which rule was missed at the field the author wrote (`criteria` vs
    `columns`).
  - A `highlight_label` past the pattern's 24-char budget is dropped rather than
    costing the whole matrix — the row it marks stays highlighted — and
    validation names the budget.

- **A comparison of more than two columns is a visual (go-slide-creator-3bgf).**
  `kind: comparison` only had a pattern for exactly two balanced columns.
  Everything else — the standard consulting three-option slide, a four-way
  competitor comparison, an unbalanced pair — collapsed to one run-on bullet per
  column (`"Parcel automation: EUR 60M capex; Payback 3.5 yrs; Low risk"`) on a
  60%-empty page, while `validate_deck_spec` only warned, so an agent following
  `ok: true` shipped it. The engine had the right patterns; only a hand-written
  `raw_json2pptx` block could reach them.
  - **3–5 columns → `stylish-panels`**: each column becomes a titled panel with
    its own bullet list, one bullet per item, rather than a joined line.
  - **2–5 columns `stylish-panels` cannot hold** (an unbalanced pair, a column
    with more than 8 items or an over-long one) **→ `card-grid`**: one titled
    card per column, items joined into the card body.
  - 2 balanced columns within the 10-row cap still compile to `comparison-2col`;
    6+ columns, or any column without a header, still degrade to bullets.
  - `SEMANTIC_DENSITY` no longer warns about a degradation that no longer
    happens: for 3–5 columns it is silent, and where it does fire it names the
    counts that have a visual and points at `raw_json2pptx` +
    `table-highlight` for a wider matrix. `explain_deck_spec` and
    `render_deck_spec`'s `explanation_summary` report the pattern actually
    emitted, and `compositionCandidates` lists all three.

- **`executive_summary` renders the exec-summary pattern (go-slide-creator-ku6t).**
  The kind ALWAYS compiled to a bullet list, so the exec-summary pattern shipped
  in round 1 (go-slide-creator-ycbn) was unreachable from the recommended
  authoring path — the deck's most important slide was the flattest one on it.
  - `points` now accepts `{lead, support}` objects as well as strings (aliases
    `point`/`statement`/`title`/`headline`/`text` for the lead,
    `detail`/`description`/`evidence`/`body` for the support). 3–5 points
    compile to the `exec-summary` pattern: numbered bold conclusions, each with
    its supporting sentence, separated by rules.
  - **`bottom_line`** is a new payload field — the recommendation / ask. In the
    bullet fallback it rides as the last bullet rather than being dropped.
  - The `exec-summary` pattern's bottom line was **redesigned**: it was a
    full-width tinted rectangle with a left stripe, which read as a near-twin of
    the generator's takeaway band sitting right below it — two similar pale
    rectangles stacked, neither reading as the conclusion. It is now a rule that
    closes the point list, a saturated accent flag (a `homePlate` labelled
    BOTTOM LINE, its point aimed into the text) and the statement in its own
    tinted box.
  - Any other point count, or a point past the pattern's budgets (`lead` ≤90
    chars, `support` ≤200), degrades to the bullet list as before —
    never silently: `validate_deck_spec` reports `SEMANTIC_DENSITY` at
    `slides[i].points` naming the degradation, and the explain projection
    advertises `pattern: "exec-summary"` only when the visual is what the
    render will actually produce.

- **Bring-your-own template: `template_path` on every tool that takes a
  template (go-slide-creator-ydbk).** A template reached the engine only by
  NAME, looked up in the server's templates dir and the embedded set, so an
  agent holding a client's `.pptx` had no supported way in: an absolute path in
  `template` failed `TPL.TEMPLATE_NOT_FOUND` listing the names it is not,
  `template_path` was an unknown key, and `examine_template` — the one tool that
  did take a path — was not in the core profile. BYO onboarding needed an
  operator.
  - **`presentation.template_path`** is a new deck-level field on
    `generate_presentation`, `validate_input` and `preview_presentation_plan`;
    **`template_path`** is a new tool argument on `render_deck_spec` and
    `list_templates`. Mutually exclusive with `template` (`AMBIGUOUS_INPUT`);
    either one satisfies the template requirement.
  - Containment matches `examine_template`: the path resolves against the call's
    `base_dir` (the server CWD when absent) and must stay inside it after
    `~`/`$VAR` expansion and symlink evaluation. An escape is `INVALID_PATH`
    naming the `base_dir`, a missing file `FILE_NOT_FOUND`, a non-`.pptx`
    `INVALID_PARAMETER`. `base_dir` is now declared on `list_templates` and
    `render_deck_spec` for this.
  - **CLI:** a deck's `template_path` resolves against the deck JSON's own
    directory, the same frame relative asset paths use, so a deck and its
    template travel together. No `base_dir` guard there — the caller is the user
    running the binary.
  - **`examine_template` joined the core profile.** It is the only tool that can
    vet an unregistered `.pptx`, and a core agent never saw it.
    `coreToolListByteBudget` moved from 80KB to 88KB to fit it (2.9KB).
  - **`get_started(task: "onboard-template")`** is a new task:
    `examine_template` → `describe_finding` → `list_templates` →
    `generate_presentation` → `render_deck_thumbnails`, with notes covering the
    containment rule and the live install-by-copy path. It has no `fast_path`
    facade — nothing can decide for the agent that a template is fit.
  - **`TEMPLATE_NOT_FOUND` redirects** when the value looks like a path: it now
    says `template` takes a name, names `template_path`, and reports the server's
    `templates_dir`, with a `rename_field` fix carrying the value to move.

- **DeckSpec carries deck chrome, speaker notes and per-slide sources
  (go-slide-creator-zmjs).** `get_started("brief")` and SKILL.md send agents to
  `render_deck_spec` as the path for a new deck, but the spec could not express
  a confidentiality line, page numbers, speaker notes, or a source on any kind
  but `chart_insight`: `meta.chrome` failed with *unknown meta field* and the
  deck did not compile, while a slide-level `source` was accepted and reported
  as DROPPED. Every board deck has all three, so the recommended path produced
  unshippable decks and agents had to abandon it for raw
  `generate_presentation`.
  - **`meta.chrome`** `{confidentiality, client_name, project_code, footer_date,
    section_crumb, page_numbers:{enabled, format, skip[]}}` mirrors
  `PresentationInput.chrome` and compiles straight through; `footer_date`
    defaults to `meta.date`.
  - **`meta.viewing_mode`** and **`meta.accent_strategy`** pass through, with the
    spec's own value winning over the tool/CLI argument.
  - **`notes`** and **`source`** are now payload fields on EVERY slide kind,
    mapping to `speaker_notes` / `source` on the compiled slide. `chart_insight`
    keeps its own `source` handling.
  - The DeckSpec JSON Schema (and therefore the MCP `spec` input schema) declares
    all of it. The core profile's tools/list grew from ~70.6KB to ~74.8KB, so
    `coreToolListByteBudget` moved from 72KB to 80KB.

  Verified end-to-end through `render_deck_spec`: the PPTX carries
  `notesSlide1/2.xml`, "Source: Finance close pack, 30 Sep 2026" under the body,
  and the footer "Strictly confidential — Acme Corp | September 2026" with
  `{current} / {total}` page numbers.

### Added

- **Ordered lists render as ordered lists (go-slide-creator-6or2).**
  `bullets_value: ["1. First do this", "2. Then do that"]` rendered as
  `• 1. First do this` — the layout's bullet glyph AND the author's typed
  number. OOXML auto-numbering was already implemented but only the
  `shape_grid` text path ever asked for it, so the routine ordered list
  (steps, rankings, priorities) had no clean form in a placeholder at all.
  - A `bullets` / `body_and_bullets` list whose entries are numbered **from 1
    with no gaps** is now rendered with `<a:buAutoNum type="arabicPeriod"/>`
    and the typed prefixes removed from the text. One marker, drawn by
    PowerPoint.
  - Anything else keeps the author's text verbatim and reports
    **`NUMBERED_LIST_NOT_APPLIED`** (`review`) naming how many bullets carry a
    prefix, with a **`renumber_bullets`** fix. A single line that merely opens
    with a number ("2024. A big year") is prose and is exempt.
  - New executable repair kind **`renumber_bullets`**
    (`params: {path, strip?}`): renumbers the list from 1, or removes the
    prefixes when the list was never ordered.

### Changed

### Fixed

- **Timeline labels staggered below bars now clear their descriptions
  (go-slide-creator-72qai.2).** The renderer reserves the actual fitted label
  line height before placing detail text. The shipped timeline example no
  longer draws its title and description in the same space.

### Added

- **`plan_deck` caps how often one pattern family repeats, and reports what it
  cannot fix (go-slide-creator-8fq4).** A 20-slide plan came back with
  `comparison-2col` four times and `arch-stack` three times — spread out, so
  the run-breaker (which only looks at neighbours) never saw them — and a
  10-slide plan for a metrics brief used four different `kpi-*` patterns, which
  the same blindness allowed because the names differ.
  - The rhythm pass now caps a pattern FAMILY at two slides per deck. Families
    group what an audience reads as the same slide: `kpi-2up`…`kpi-6up` and
    `kpi-inline` are one, and a pattern's `-compact` variant is one with its
    full-size self.
  - The cap is best-effort by design: a role with few candidate patterns (four
    comparison slots in a 20-slide deck) can run out of alternatives, and
    swapping in a pattern that does not suit the role would be worse. What it
    cannot fix it reports, as **`rhythm_check.repeated_families`** —
    `["comparison-2col x3"]` — so the repetition is visible in the plan instead
    of in the render.
  - Replacements never spend the deck's emphasis budget: the emphasis cap has
    already run by then.

- **One source convention across slides and patterns (go-slide-creator-7eib).**
  `slide.source` rendered as `Source: <text>` at 8pt in a raw `#888888`,
  right-aligned in the chrome band, while `chart-insights-split` drew its own
  `values.source` verbatim at 9pt `dk1` on the left and `stat-hero` at 10pt
  centred. One deck showed its sources in three sizes, two alignments and two
  colours depending on which pattern owned the slide — and an author who wrote
  `"Source: …"` into the slide field got `Source: Source: …` on a pattern
  slide.
  - `internal/patterns.SourceNoteText` is now the single rule for the prefix,
    and `SourceNoteSizePt` / `SourceNoteScheme` / `SourceNoteAlign` the single
    look: italic, left, `dk2`, 12pt.
  - 12pt is decided by the tighter surface: shape_grid text is floored at 12pt
    by the renderer, so a pattern asking for 9 drew 12 anyway. The old 8pt band
    was also reported as barely legible at 100%.
  - The raw `#888888` is gone: the band now uses the template's own `dk2`, so
    the source line stays in the palette like everything else.

- **Funnel stages stay readable, and stop implying a valence
  (go-slide-creator-6i6j).** A real SaaS funnel (12,400 / 3,100 / 890 / 212)
  drew each stage proportionally, so the bottom two were 2-4px slivers with
  external leader lines, and the stage colours came from the categorical accent
  rotation — "MQL" in the template's alert red, "Won" in its positive green,
  a reading the data does not carry.
  - **`width_mode`** (`clamped` default, `proportional`, `equal`). Clamped
    interpolates between a 25%-of-plot floor and the full width, so ordering is
    preserved and every stage is still a shape with room for its label. In
    clamped mode an unset `neck_width` becomes 0.55 rather than a point, which
    is what pushed the smallest stage's label out onto a leader line.
  - **`show_conversion`** (default **true**) writes the stage-to-stage
    conversion under each stage's label — "25% of Visitors" — which is the
    number a funnel exists to show. `show_percentage` is unchanged and remains
    percentage-of-first-stage.
  - Stages now take a **single-hue ramp of accent1** (darkest at the top)
    instead of the categorical rotation. Caller-supplied `colors` are still
    honoured exactly.

- **Scatter and bubble stop labelling every point (go-slide-creator-daqp).**
  Six series of nine points drew all 54 labels, and the collision pass could not
  see across series because it ran INSIDE the per-series loop — the placed-label
  set was reset for each one, so labels from different series were laid straight
  over each other.
  - The label pass now runs once for the whole chart, with one shared collision
    set, after every series is drawn.
  - Above **15 labelled points** no labels are drawn at all: past that they
    cover the plot they describe. `chart.scatter_label_skipped` says how many
    were dropped (severity `warning`, fix `reduce_items`), and
    `style.show_values` forces them for a caller who wants them anyway.
  - A collision that remains under the threshold is still reported, but now as
    ONE finding for the chart with a count, rather than one per label — the
    per-label flood was being truncated by the finding cap, which told an agent
    nothing.
  - bubble_chart is a scatter with variable point sizes, so it reports the same
    way; it used to emit nothing at all.

- **`process-flow` chevron and arrow steps keep their label out of the point
  (go-slide-creator-czk4).** A step of `type: "chevron"` laid its text out to
  the bounding box, so the first and last characters were drawn into the notch
  and the tip, and the row's connector arrow ran straight through the shape.
  - Pointed steps (`chevron`, `arrow`) now draw at a 30% point rather than the
    OOXML default 50%, inset their text past the notch on both sides, and — when
    EVERY step is pointed — drop the connector, which was saying the same thing
    the shapes already said, through the shape.
  - A row of pointed steps is also capped at half its step width: the notch is a
    fraction of the shorter side, so a tall chevron eats its own label. At four
    steps that took the label from 110pt of a 198pt shape to 132pt, which is
    the difference between "Board sign-off" on two lines and "Boar / d / sign- /
    off" on four.
  - A flow of plain steps is untouched: same heights, same connectors, no
    insets.

- **`shape_grid.source` — an expanded pattern can be fed back into generate
  (go-slide-creator-c3po).** The documented workflow is
  `expand_pattern -> inspect -> tweak -> generate`, and the last step was
  impossible: the expanders emit explicit font sizes, constrained design mode
  refuses those from an author, and one `scqa-summary` expansion produced
  twenty `design_mode_violation` errors the agent had no way to remove without
  switching the whole deck to `design_mode: free` (which also unlocks raw hex
  and disables the other guards).
  - `shape_grid` gains **`source`**, which the engine stamps as
    `"pattern:<name>"` on every expansion. A grid carrying it is exempt from the
    absolute-font-size rule, because those sizes are the engine's own.
  - The waiver is narrow on purpose: raw hex colours are still refused on a
    stamped grid (the expanders emit none), and a `source` naming a pattern that
    is not registered waives nothing.
  - Verified end to end: the reported `scqa-summary` expansion embedded in a
    constrained deck validates clean, generates, and renders; the same grid with
    `source` removed reports the original twenty violations.

- **`auto_repair` / `make_deck` report `deterministic_ready` beside
  `publishable` (go-slide-creator-z0cx).** `publishable` was documented as "the
  single authoritative ship-as-is flag" and was false for every deck ever run:
  the default mode renders no pixels, so "lacks complete all-slide vision
  inspection" was always in `blocking_reasons` — including for decks that pass
  every deterministic check. A flag that is constant false decides nothing.
  - **`deterministic_ready`** (new) is everything the engine decides on its own:
    the gate passed on complete evidence, the artifact is structurally valid,
    and the content is author-supplied. It is the flag the default path can
    reach.
  - **`deterministic_blocking_reasons`** (new) is `blocking_reasons` minus the
    visual-review entry: what is still fixable by editing the deck.
  - `publishable` is unchanged in meaning (`deterministic_ready` AND a visual
    verdict) but now says so, and its blocking reason names the two calls that
    supply the verdict — `render_deck_thumbnails` then `submit_visual_review`.
  - Gate "does this deck still need editing?" on `deterministic_ready`, and
    "can it ship unseen?" on `publishable`.

- **A chart whose x-axis labels were ellipsized drew every bar in the same slot
  (go-slide-creator-4xsi).** `AdaptXLabels` ellipsized long category labels **in
  place**, and the caller built its categorical scale from the result — while
  the series still looked each position up by the ORIGINAL label. Every lookup
  missed, `CategoricalScale.Scale` returned its range minimum, and all 14 bars
  of a P&L bridge stacked in the first 45 points of a 900-point canvas, with
  their value labels piled on the y-axis and the footnote pushed off the
  canvas.
  - `XLabelLayout.Categories` is now the identity a scale is keyed by and stays
    untouched; the ellipsized text goes to `DisplayLabels`, which the axis was
    already using to print. The label band is measured from the display text,
    so an ellipsized chart still gets the smaller bottom margin it earned.
  - A non-zero waterfall step now draws at least 2pt tall: a -0.8 on a
    3,000-unit axis was a fraction of a pixel, so a real step was invisible.
  - Both are pinned by tests that fail against the old code.

- **Pattern schema maxima are measured and pinned; card-grid says what its
  shape actually holds (go-slide-creator-0g6p).** A per-field `maxLength` can
  state only one number, so for a pattern whose cell count varies it is
  necessarily the budget of the smallest grid.
  - `cmd/json2pptx.TestSchemaMaximaStayReadable` builds, for every registered
    pattern, the largest payload its own schema permits, and measures the
    smallest size any cell would render at — the same prediction the fit report
    gives an agent — on all four bundled templates. The result is pinned per
    pattern and the gate fails both when a number gets worse and when it
    improves without the pin following.
  - The measurement: 33 of 43 patterns permit schema-legal content that renders
    below the 12pt floor, down to 2.6pt (card-grid) and 3.8pt (bmc-canvas). Ten
    are clean at their maxima.
  - **card-grid** now emits `BODY_TOO_LONG` from `PostExpandWarnings` naming the
    budget for the grid's own shape — "a 4x3 grid holds about 60 per card" —
    where `TEXT_BELOW_READABLE_MIN` says only that the text will shrink. The
    measured table (1x1–2x2 → 300, 3x2 → 220, 4x2 → 160, 3x3 → 100, 4x3 → 60,
    5x3 → 40, denser → 20) is in the `body` field's own schema description.
  - No `maxLength` was lowered: a 300-character body is exactly right in a 2x1,
    so shrinking the cap to fit a 5x5 would break readable decks to warn about
    unreadable ones.

- **`process` stops flattening a step's description into its label
  (go-slide-creator-61up).** `{label, description}` was concatenated into
  `"Approve — Board approves tranche 1"` and fed to `process-flow`, whose boxes
  centre that one string at ~9pt reversed out of solid accent: four identical
  blocks in a thin band, no step numbers, and the label and the detail
  indistinguishable.
  - Steps that carry a **description** now compile to **numbered-step-strip** —
    numbered rows, a bold label over its own detail line — in `stacked-box`
    style for 3–4 steps and `chevron` for 5–6.
  - **Bare labels and branching steps** (`type: "decision"`) keep
    `process-flow`: the diamonds are the reason that pattern exists. A
    description on a branching step is still appended to the label, because a
    flow box has nowhere else to put one, and losing it would be worse.
  - Outside both (fewer than 3 steps, more than 8, or a label past its budget)
    it degrades to bullets and `SEMANTIC_DENSITY` names the bound.

- **`decision` compiles to a visual (go-slide-creator-4ndv).** The ask is the
  slide a board deck exists for, and `kind: decision` compiled to a bold
  paragraph over a column of dashes — the plainest page in the deck.
  - 3–6 options now render as **numbered-step-strip** (stacked-box): numbered
    boxes, each a label with an optional detail. Exactly 2 options, each WITH a
    detail, render as two **card-grid** cards side by side.
  - The `recommendation` moves into the pattern's **callout band** beneath the
    options, which is where the ask belongs; the slide's own `takeaway` is
    untouched and still sits below it.
  - An option is `"Label"`, `"Label | detail"` (or an em/en dash) or
    `{label, detail?}`; `choices` and `alternatives` alias `options`.
  - One option, seven options, a pair missing a detail, or text past the
    budgets (label ≤60 chars, detail ≤180 in the strip; ≤80 / ≤300 in the
    cards) keeps the content slide, and `SEMANTIC_DENSITY` says which bound
    broke — "has one option; a decision slide needs at least two to be a
    choice".
  - `examples/semantic/qbr.yaml`'s decision slide is rewritten as
    label + detail, which is what the visual wants and better authoring anyway.

- **Which patterns DeckSpec can reach is now published and pinned
  (go-slide-creator-4fr1).** DeckSpec is the recommended path but compiles to a
  subset of the pattern registry, and nothing said which subset — three
  reviewers independently mis-modelled slides because "unknown slide kind" was
  the only signal and it arrived after the spec was written.
  - `internal/semantic/reach.go` maps every registered pattern to the kind that
    compiles to it, or to nothing. SKILL.md gains a **"Patterns DeckSpec cannot
    reach"** table listing the 21 that need `raw_json2pptx`, and a test diffs
    the table, its counts, and `get_started`'s against the registry — so a new
    pattern cannot ship without someone saying whether a spec author can reach
    it.
  - `list_slide_kinds` now returns `compositions` for every kind, not just some:
    `executive_summary`, `decision`, `title`, `section` and `closing` returned
    an empty list because they had no entry.
  - Four kinds advertised a **cross-kind** composition (`table-highlight` on a
    `table`, `kpi-3up` on a `stat`, `phase-roadmap` on a `timeline`,
    `pull-quote` on an `image_case`). `validateCompositionOverride` reads that
    list, so asking for one validated clean and then silently did nothing —
    exactly the failure the override reporting exists to prevent. They are
    removed; the advice moved into each kind's summary.
  - The `raw_json2pptx` example now shows a **pattern slide** (a `pull-quote`,
    one of the unreachable 21) rather than the bullets every other kind already
    produces: the escape hatch's reason to exist is a pattern no kind compiles
    to.

- **DeckSpec kind `image_case` (go-slide-creator-q31s).** A customer story or a
  product screenshot beside the words about it — the case study slide every
  proposal ends with — had no kind, so an agent that wanted one dropped to
  `raw_json2pptx`.
  - `{body|bullets}` plus an optional `image` compiles onto
    **image-text-split**, with `eyebrow`, `heading`, up to 5 `bullets` and up to
    3 result `metrics`. `image` is a path or url string or `{path|url, alt}`
    (aliases `photo`, `screenshot`); omitted, the pattern draws its dashed
    placeholder. `image_side` (`left` / `right`) is passed as a pattern
    override.
  - A metric needs both its figure and its words: a `{value}` with no `label`,
    or the reverse, is half a claim and is dropped rather than rendered blank.
  - A picture with nothing said about it is a plain image slide, not a case
    study; the kind refuses it, as the pattern does.
  - Past the column's budgets (body ≤300 chars, eyebrow ≤30, heading ≤80,
    bullets ≤5 × ≤140, metrics ≤3) it degrades to a content slide carrying the
    eyebrow, heading and story as text and the bullets, metrics and an
    `Image: <caption>` line as bullets — the picture cannot come with it, so the
    caption stands in for it rather than the slide pretending there was never
    an image.

- **DeckSpec kind `framework` (go-slide-creator-anzx).** SWOT, Porter's five
  forces and the Business Model Canvas are named things with fixed parts. What
  goes in them is not a design choice, and an author writing one should not have
  to know whether the engine draws it as a diagram or as a shape grid.
  - `{framework, sections}` takes all three. `framework` names which (`swot`,
    `porters_five_forces`, `bmc`, with the spellings an author reaches for —
    `five_forces`, `business model canvas`, `SWOT` — resolving to them);
    `sections` keys the framework's own parts, each a list of short items.
  - `bmc` compiles to the **bmc-canvas** pattern, supplying each cell's
    canonical heading so the canvas reads as the canvas. `swot` and
    `porters_five_forces` compile to the **native OOXML diagram** of that name —
    the first DeckSpec kind to reach a diagram rather than a pattern — on a
    `diagram` slide, because `blank-title` has no body placeholder for one and
    the content would be dropped.
  - A five-forces payload may state a force's `intensity` (0.0–1.0, or
    `"high"` / `"medium"` / `"low"`). One the author did NOT state is left to
    the renderer rather than invented here.
  - **Every part is required.** A SWOT missing its threats is not a SWOT, so an
    incomplete framework degrades to bullets grouped under each part's heading
    rather than rendering an empty quadrant, and `SEMANTIC_DENSITY` names the
    parts that are missing. A framework this kind does not draw (a PESTEL, say)
    keeps every section the payload carries, under headings made from its own
    keys.

- **DeckSpec kind `matrix_2x2` (go-slide-creator-ykjh).** Two axes and four
  quadrants — impact against effort, reach against cost — is one of the handful
  of shapes a strategy deck always reaches for, and the spec had no kind for it.
  - `{x_axis, y_axis, quadrants: [...]}` compiles onto **matrix-2x2**. The
    quadrants list is read **clockwise from the top left**, which is how a 2x2
    is read; `cells` / `boxes` alias it, and the named positions
    (`top_left`, `top_right`, `bottom_left`, `bottom_right`) work instead of a
    list. A quadrant is `"Header"`, `"Header: body"`, or `{header, body?}`.
  - Axis labels accept the pattern's own `x_axis_label` / `y_axis_label` as
    aliases; `x_low` / `x_high` / `y_low` / `y_high` label the axis ends.
  - Short of four headed quadrants and two named axes, or past a budget
    (header ≤80 chars, body ≤200, axis ≤60, axis end ≤20), it degrades to a
    bullet list that names each quadrant's position and both axes with their
    ends — a quadrant stripped of where it sits on the axes has lost the point
    of the slide — and `SEMANTIC_DENSITY` names what broke.

- **DeckSpec kind `timeline` (go-slide-creator-wrsb).** Dated milestones on a
  line are not a phased roadmap, and the spec only had the latter: an author
  with five dates and no workstreams had to bend them into phases or drop to
  `raw_json2pptx`.
  - `{milestones: [...]}` compiles onto **timeline-horizontal**: 3–7 stops,
    each a label with an optional date and a line of detail. `stops` /
    `events` / `timeline` alias `milestones`, and a milestone is a string (a
    bare label) or `{label, date?, end_date?, body?}` with the usual spellings
    accepted (`when` / `start` for the date, `until` / `end` for its end).
  - A milestone carrying an `end_date` spans a period rather than marking a
    point, so the slide compiles with `style: gantt` — the pattern rejects an
    end date in any other style, and range bars are what the author asked for.
  - Outside 3–7 stops, or past a stop's text budgets (label ≤60 chars, date
    ≤30, body ≤200), it degrades to a dated bullet list (`Mar 2024 — Label:
    body`, a range rendered `Jan 2025–Mar 2025`) and `SEMANTIC_DENSITY` names
    what broke.
  - `roadmap` is unchanged and still compiles to `phase-roadmap`.

- **DeckSpec kind `stat` (go-slide-creator-2hkc).** One number made the whole
  slide — the oldest move in a pitch deck — and the spec had no kind for it, so
  an agent dropped to `raw_json2pptx` or wrote the number into a title.
  - `{value, label}` compiles onto **stat-hero**, with `unit`, `context` and
    `source` around it. `stat` / `number` / `metric` alias `value`,
    `caption` / `subtitle` alias `label`, `suffix` aliases `unit`, and
    `detail` / `description` alias `context`.
  - `label` defaults to the slide `title`: an author who wrote only a title
    meant it as the words beneath the number, and a bare number with no words
    is not a slide.
  - `source` is left to the slide's attribution band rather than repeated as a
    bullet on the degrade path — the double-print go-slide-creator-xg48 fixed
    for `chart_insight`.
  - Past the hero's text budgets (value ≤20 chars, unit ≤10, label ≤80,
    context ≤120, source ≤80) it degrades to a content slide carrying every
    word, and `SEMANTIC_DENSITY` names which budget broke and by how much.
  - A `stat` slide plans as the big-number family, so three of them in a row —
    or one beside a `kpi_snapshot` — reads as monotony to
    `analyze_deck_rhythm`, which is what it is.
  - `metric_hero` and `big_number` are not accepted spellings, but
    `SEMANTIC_UNKNOWN_KIND` now names `stat` for them instead of handing back
    the full kind list.

- **DeckSpec kind `team` (go-slide-creator-13lj).** "Our people" is a fixture
  of every proposal and engagement deck, and the spec had no kind for it.
  - `{members: [...]}` compiles onto **team-bios**: 1–8 cards with a name, a
    role, an optional bio and an initials badge. `people` / `team` alias
    `members`, and a member is a string (a bare name) or
    `{name, role, bio?, photo_label?}` with the usual spellings accepted.
  - Every card needs a role — a card with a blank line where the title belongs
    reads as missing data — so a roster without one degrades rather than
    rendering half-empty cards.
  - Past 8 people, or past a card's text budgets, it degrades to a bullet list
    and `SEMANTIC_DENSITY` names which budget broke and by how much.
  - A `photo_label` the badge cannot hold is dropped rather than truncated:
    half a set of initials means nothing.

- **DeckSpec kind `agenda` (go-slide-creator-3rvk).** Every deck opens with a
  contents page and the spec had no kind for it, so an agent on the recommended
  path dropped to `raw_json2pptx` or shipped a bullet list.
  - `{sections: [...], current?}` compiles onto the existing agenda patterns.
    Sections carrying a `subtitle` become **agenda-with-images** rows (3–6);
    plain sections become the numbered **agenda** list (2–10). The choice
    follows the content, because whether subtitles were written is the only
    thing that distinguishes the two visuals.
  - `current` marks the section the deck is at — a 1-based position or the
    section's own title. It highlights the row in the numbered list, and is
    marked in the row's subtitle in agenda-with-images (which has no highlight
    override), so the signal is never silently dropped.
  - `items` / `agenda` alias `sections`; `current_section` / `highlight` /
    `active` alias `current`. A section is a string or `{title, subtitle?}`,
    with the usual spellings of the title accepted.
  - Outside those counts it degrades to a numbered bullet list — with the
    current section still marked — and says so as `SEMANTIC_DENSITY`.

### Changed

- **A chart_insight's takeaway is dropped when it repeats the slide's only
  insight, and a sparse insights column gives the chart room
  (go-slide-creator-pyxn).** A lone insight promoted into the takeaway printed
  the same sentence twice on one slide — once as the only Key Insight bullet
  and once verbatim in the band. Meanwhile the insights column took 35% of the
  width for one short bullet while the chart was squeezed into 55%.
  - The bullet is the slide's own content, so the band is what gives way. A
    takeaway that summarises SEVERAL insights is kept: it says something the
    bullets do not.
  - `chart-insights-split`'s default split widens from 65/35 to **75/25** when
    the insights column is sparse — at most two bullets, ≤140 characters in
    total, and no headline or so-what. `overrides.chart_width_pct` still pins
    the ratio and beats both defaults.

### Added

- **`SEMANTIC_PATTERN_NOT_AVAILABLE` (go-slide-creator-u5az).** A slide's
  `pattern` / `layout` override was a silent no-op for anything outside its
  kind's (undisclosed, 1–4 entry) alternatives list:
  `{kind: "comparison", pattern: "table-highlight"}` compiled to
  `comparison-2col` with `ok: true` and no finding, so an agent acting on
  `analyze_deck_rhythm`'s "break this run" advice could not tell its variation
  had been dropped.
  - The override is still ignored — the compiler keeps its own choice — but it
    is now reported at `slides[i].pattern` / `.layout` with
    `fix.params.allowed` carrying the list, as a warning under `warn` and an
    error under `strict`.
  - **`list_slide_kinds` publishes `compositions[]`** per kind
    (`{pattern, layout, reason}`), so the allowed set is discoverable before
    authoring rather than only from a rejection.

### Fixed

- **Constrained design mode is enforced on the DeckSpec path too
  (go-slide-creator-rs4h).** The same raw slide — a `shape_grid` with
  `shape.text.size` and hex fills — was refused by `generate_presentation`
  with blocking `design_mode_violation` findings and accepted in silence by
  `render_deck_spec` when wrapped in `kind: raw_json2pptx`. A compiled deck is
  stamped `design_mode: "constrained"`, but the check that enforces it ran only
  on the raw path, so the guarantee was not a guarantee on the recommended one
  — and an agent learned opposite rules depending on which door it came
  through.
  - `validate_deck_spec`, `compile_deck_spec`, `render_deck_spec` and the three
    `semantic` CLI subcommands now run the same validation over the compiled
    deck. Measured on the reported slide: 4 violations from the raw path, 0
    from the spec path; now 4 from both.
  - **`meta.design_mode`** accepts `"constrained"` (default) or `"free"`.
    There was no opt-out on this path at all, so a spec using the escape hatch
    deliberately had no way to say so. Only the escape hatch needs it: the
    compiler's own output never hand-sets what the template owns, and a test
    pins that.

- **Capability metadata and data-format hints agree, and say true things
  (go-slide-creator-umji).** Two agent-facing surfaces describe the same
  payload — `get_capabilities`' diagram entries and `get_data_format_hints` —
  and they were written independently, so they disagreed. An agent building a
  payload from the wrong one got a diagram with no data in it.
  - **`timeline`** said `required_fields: ["values"]`; the renderer reads
    `events` (alias `activities`) and has never read `values`.
  - **`heatmap`** required `values`, `row_labels` and `col_labels`; only the
    grid is required — an unlabelled heatmap renders.
  - **`nine_box_talent`** required `employees`; either `employees` or `cells`
    renders, so neither is required alone.
  - **`stat_cards`, `icon_columns`, `icon_rows`** are advertised as diagram
    types but had no hints entry at all, so their payload had to be guessed
    from `optional_fields`. They have one now, naming the panel_layout mode
    each resolves to.
  - **`timeline`'s overflow text** promised "error if <3 or >7 stops"; it lays
    out every stop it is given. **`kpi_dashboard`'s** now says its `max_nodes`
    IS enforced (metrics past it are dropped with `CONTENT_DROPPED`), which is
    what the engine does.
  - **porters_five_forces** accepted an intensity of 1.5 or -0.2 and printed
    "High (150%)" / "Low (-20%)" from a field its own hint documents as
    0.0-1.0. It is clamped to that range.
  - A test walks every ready chart and diagram type and fails when a hints
    entry is missing or its required keys disagree with the capability's — the
    two tables cannot drift apart again without CI saying so.

- **The CLI accepts a structure-only deck (go-slide-creator-m1kg).** A deck
  using the documented top-level `structure` block (mutually exclusive with
  `slides`) validated clean and rendered over MCP, but
  `json2pptx generate -json deck.json` failed with "at least one slide is
  required": the slide-count guard ran at parse time while the structure
  expansion ran later. Any agent or CI script driving the CLI — the documented
  counterpart of `generate_presentation` — could not use sections at all.
  - The guard now accepts a deck that carries either `slides` or `structure`,
    and the expansion checks its own result: a structure that produces no
    slides is its own error rather than passing silently.

- **The autofit prediction runs on the layout the engine will actually pick,
  and reports readability alongside trimming (go-slide-creator-nlrg, partial).**
  `collectTextAutofitPreflightFindings` keyed on an explicit `layout_id`, so a
  deck that lets the engine choose its layout — most decks, and every deck the
  semantic compiler emits — got no `text_trimmed`, no `readability_trimmed` and
  no readability verdict at all from `validate`. It now uses the same predicted
  layout the measured-title check uses.
  - `TEXT_BELOW_READABLE_MIN` can now come from `validate`: the prediction
    carries the deck's `viewing_mode` and the text's role, and is judged by the
    same `NewReadabilityFinding` the renderer calls.
  - A trim prediction no longer masks the readability verdict. The renderer
    trims and THEN judges the size it ended up with, so both can be true of one
    placeholder, and `generate` reported both where `validate` reported at most
    one.
  - **Still not at parity**, and the bead stays open for it: the preflight
    measures plain paragraphs, while the renderer also applies the layout's
    inherited line spacing, space-before and bullet left margins. On the
    reported fixture that is one autofit step (60% predicted against 50%
    rendered), which is the difference between "at the floor" and "under it".

- **exec-summary rows share a first baseline (go-slide-creator-kol0).** The
  lead and its support were both centre-anchored, so whenever a lead wrapped to
  two lines the support floated between them; across five rows the right column
  visibly stair-stepped, where a consulting exec summary aligns the first
  baseline of every pair.
  - All three cells of a row are top-anchored now, and the smaller text carries
    a top inset equal to the difference in ascent, so "top-anchored" means
    "same baseline" rather than "same box edge".
  - Measured on a wrapping lead at 110dpi: the support's first ink was 17px
    below the lead's and is now 2px (the cap-height difference between 17pt
    bold and 14pt regular); the number went from 14px below to level.

- **The no-emoji policy permits the monochrome symbols a deck needs
  (go-slide-creator-l38d).** `IsEmoji` treated U+2600–27BF wholesale as emoji,
  so a feature-comparison table written with `✓` and `✗` — the most common
  encoding for a competitor matrix — was refused with one blocking error per
  cell. The remediation the message offered (a bundled SVG icon) cannot go in
  a table cell, which takes only strings, so the only way through was `√` /
  `×`, which reads as a typo. `Acme®` and `Windows™` were refused too.
  - Permitted now: `✓ ✔ ✗ ✘ ★ ☆ ☐ ☑ ☒ © ® ™`
    (`emoji.TypographicSymbols` / `emoji.AllowedSymbols()`). They are
    monochrome glyphs in ordinary text fonts, drawn in the run's own colour.
  - Everything pictographic stays blocked, including the emoji-presentation
    lookalikes `✅ ❌ ⭐`, and a variation selector after a permitted symbol
    (`✓` + U+FE0F) is still a violation because it asks for the colour glyph.
  - The policy message now names the permitted set, so an agent inside a table
    cell is told what it CAN write.

- **heatmap cell values are readable on the dark tiles
  (go-slide-creator-vdvs).** Every value was printed in `dk1`, so "92" on the
  saturated end of a sequential scale was near-black on dark blue or dark
  green. Measured worst case per template, dk1 on the cell it sits on:
  warm-coral 2.25, midnight-blue 2.67, modern-template 4.04, forest-green
  4.10 — all under the 4.5:1 bar the engine enforces everywhere else. Diagram
  text never passed through the contrast pass, which only sees placeholder and
  shape-grid text.
  - Each cell's value is now `lt1` or `dk1`, whichever reads better against
    the colour that cell's tint actually produces (scheme colour + lumMod /
    lumOff, resolved through the template theme). Every cell of the reported
    fixture clears 4.5:1 on all four bundled templates.
  - It is per cell, not a blanket flip: warm-coral's saturated orange keeps
    dark text, because black reads better on it than white does.
  - Without a theme to measure against, the historical `dk1` stands.

- **`audit_palette` works on a machine that installs LibreOffice as `soffice`
  (go-slide-creator-rdql).** The tool demanded a binary literally named
  `libreoffice` plus `pdftoppm`, so on macOS/Homebrew — where the CLI is
  `soffice` and the render stack uses ImageMagick — it returned
  `required binary "libreoffice" not found on PATH` while every other render
  tool worked. The whole palette-drift capability was dead on the most common
  dev platform.
  - It now renders through `internal/render` (`DeckPNGs` / `DependencyStatus`),
    which resolves `libreoffice` **or** `soffice`, rasterises with ImageMagick,
    and brings the timeouts, private LibreOffice profile and render cache with
    it. `--keep` / `--tmp` still hand back PNGs that outlive the render.
  - `preview_patterns` and `internal/layoutpreview` kept their own copies of
    the same resolution; they now call `render.OfficeCommand()` /
    `render.ImageMagickCommand()`, so there is one place that knows
    libreoffice/soffice and magick/convert are the same tool under two names.
  - A test walks the repo and fails on any non-render package that shells out
    to one of those binaries by name.
  - **Note the swapped dependency:** the audit rasterises with ImageMagick now,
    not poppler's `pdftoppm`, because that is what the rest of the engine uses.
    ImageMagick is resolved as `magick` (v7) **or** `convert` (v6) — by the
    rasteriser and by `DependencyStatus` alike, so a box cannot be told
    rendering is available and then fail on the binary name.

- **A content-sized table is centred in its placeholder
  (go-slide-creator-6jv7).** Table rows are sized for their text rather than
  stretched to fill the placeholder, so a 5-row table on a One Content layout
  rendered in the top half and left the bottom ~45% of the slide blank. Nothing
  reported it: the placeholder itself counts as full, so `SLIDE_UNDERUSED`
  never fired, and the deck scored 87 with the quality gate passing.
  - The graphic frame now sits at the vertical centre of its bounds when the
    table is shorter than them; the whitespace is shared above and below
    instead of pooling at the bottom. A table that fills (or overflows) its
    bounds does not move, and neither does one rendered without bounds.
  - The same applies to a table in a `shape_grid` cell, which is its own box.

- **Unknown keys inside a pattern cell are reported (go-slide-creator-4cqh).**
  `PATTERN_UNKNOWN_FIELD` caught a bad key at the top of `values` /
  `overrides`, but not one inside a cell: `{"big": "$4.2M", "small": "ARR",
  "bogus": "z"}` on kpi-3up validated clean. Every pattern whose values are a
  list of cells declares the element as `oneOf{shorthand string, object}`, and
  the inspector asked the `oneOf` — which names no properties — instead of its
  object branch, so it concluded nothing there could be unknown.
  - The inspector now resolves a `oneOf` to the branch matching the node's JSON
    kind, so `values[0].bogus` and `values.cells[2].bodySize` are reported with
    the same `did_you_mean` / `allowed` remediation as any other dropped key.
  - **`json2pptx patterns validate` (MCP `validate_pattern`) runs the inspector
    too** and exits non-zero on a dropped key. It previously printed "valid"
    for a payload whose field was being discarded — the exact case an agent
    hits when it misspells an override and silently gets template defaults.
  - Tolerated aliases and shorthands are unaffected; no example deck gains a
    finding.

- **value-chain picks its highlight by measured contrast
  (go-slide-creator-ah5s).** The pattern painted its steps `dk2` and the
  highlighted step `accent2`. Those two slots are 3.21:1 apart on
  midnight-blue and **1.48:1** on warm-coral, where the highlighted step was
  indistinguishable from its neighbours — the slide's one semantic signal,
  gone, on a template the pattern was never tuned on.
  - The default highlight is now the first of `accent1` … `accent6`, `lt2`
    whose effective colour clears **3:1** against the step fill for this
    template. Measured: warm-coral `accent1` 3.53 (was `accent2` 1.48),
    modern-template `accent5` 3.12 (was `accent2` 2.73), midnight-blue
    `accent2` 3.21 and forest-green `accent2` 5.28 (both unchanged).
  - An authored `highlight_color` is still honoured, and reported as
    **`LOW_CONTRAST_HIGHLIGHT`** (`review`) when it measures below the bar.
  - Without a theme to measure against, the historical `accent2` default
    stands, so an expansion with no template is unchanged.

- **pull-quote separates the quote from its attribution
  (go-slide-creator-36ny).** The two were consecutive paragraphs in ONE cell
  with no spacing, which cost three things at once: the attribution's baseline
  sat directly under the quote's descenders (on a long quote the two lines' ink
  crossed), the cell's autofit shrank the attribution along with the quote —
  to ~7pt on a 500-character quote — and the accent rule ran the full height of
  a box whose bottom third was empty.
  - The quote and the attribution are now two rows of the pattern's grid:
    separate text bodies, so the quote's autofit no longer touches the
    attribution, with a ~0.6em gap under the quote (the quote cell's bottom
    inset).
  - The attribution never renders below **11pt**, whatever `attr_size` says and
    however long the quote is.
  - Both rows are content-sized, so the accent rule stops where the text does
    instead of stretching past it.
  - The rule is a column spanning both rows rather than a per-cell accent bar,
    so the row gap cannot break it in half. `accent_side: "none"` still draws
    no rule, and `"right"` puts the column on the right.

- **`panel_layout` `layout: "stat_cards"` no longer inverts the card
  (go-slide-creator-3j88).** With `panels: [{title: "ARR", body: "EUR 184m"}]`
  — the shape `get_data_format_hints` documents — the card drew "ARR" at 32pt
  and the money as the small caption, the exact inverse of the sibling
  `stat_cards` diagram type fed `{title, value}`.
  - The hero is now the statistic: an explicit `value` wins, otherwise a short
    `body` carrying a digit (`"EUR 184m"`, ≤24 characters) is the 32pt number
    with `title` as its caption. A prose body keeps its place under the title,
    and a short body with no digit (`{title: "Phase 1", body: "Discovery"}`) is
    a label pair, not a statistic, so it is unchanged.
  - The two paths now render identical cards for the same content.
  - `get_data_format_hints`' `panel_layout` description states the rule and
    that `layout` belongs inside `data`.

- **Table conditional formatting accepts a text threshold, and the rule is
  actually evaluated (go-slide-creator-6hlu).** `conditional.threshold` was a
  `float64`, so the natural RAG rule
  `{"rule":"equals","threshold":"On track","fill":"accent3"}` aborted the WHOLE
  deck at parse time — with a Go type error that named the wrong struct
  (`TableCellInput`), pointed at no JSON path and offered no fix. The only
  working form was a per-cell `positive`/`negative` with a hand-picked fill.
  - `threshold` now takes a **number, a string, or a two-number array**
    (`between`). An unusable shape is a finding, never a parse abort.
  - The rule vocabulary is closed and documented:
    `always` (the default when `rule` is omitted — the plain highlight form),
    `positive`, `negative`, `threshold`/`gte`, `lte`, `between`, `equals`,
    `contains`.
  - **The rule is now evaluated against the cell's own content.** It used to
    only pick a default fill, so a cell tagged `negative` was tinted red
    whatever it said. A cell that does not satisfy its rule keeps the table's
    normal fill. Numbers are read out of the cell text (`"+4%"`, `"(3.2)"`,
    `"EUR 1,186.4"`), and a percent sign is a unit, not a scale.
  - An unknown rule, or a threshold the rule cannot use, is an
    `INVALID_PARAMETER` error at `…rows[r][c].conditional.rule` / `.threshold`
    carrying the allowed list, a `did_you_mean` for a typo, and a `fix`.

- **Pattern length budgets count characters, not bytes
  (go-slide-creator-5ok4).** Every `maxLength` in `internal/patterns` is written
  in characters and its error says "chars", but the checks measured `len(s)`.
  `"€186.4M"` is 7 characters and 9 bytes, so it failed kpi-2up's 8-character
  big-number budget as "9 chars" — an arithmetic contradiction an author could
  only escape by trial and error. Every euro sign, umlaut or en-dash cost 2–3
  units of the budget, which fired constantly on European content.
  - All 125 budget checks (guard and reported count alike) now use a rune
    count, in `internal/patterns` and in the semantic layer's own fit
    predicates (`option_matrix`, `comparison` panels/cards, `architecture`).
  - **A KPI snapshot no longer degrades silently.** A value past the budget
    still compiles to a bullet list — but validate, compile and render all
    report it (`SEMANTIC_DENSITY` at `slides[i].kpis`, naming the lost pattern,
    the field and the budget: `kpi-3up: values[0].big exceeds maxLength 8 (20
    chars)`), and the explain plan stops advertising `kpi-Nup` for a payload
    the compiler will not render as cards. `explain_deck_spec` and
    `compile_deck_spec` now agree on this kind, as they already did for
    `architecture`, `chart_insight`, `comparison` and `option_matrix`.
  - A count outside 2–6 likewise plans no pattern instead of clamping to
    `kpi-2up` / `kpi-6up`.

- **Contrast on an author-set background snaps to the palette instead of
  lerping to the WCAG floor (go-slide-creator-s7wmh).** A slide that darkens
  its own background (`background.color: dk1`, or an opaque scrim over a
  photo) keeps the template's title colour, which was chosen against the
  template's background, not this one. The contrast pass treated that colour's
  hue as intentional and lerped it toward white just far enough to clear the
  floor: midnight-blue's navy title on black came out `#4E5A72` at exactly
  3.0, and warm-coral's `#3E2723` came out `#685552` — legible by the
  measurement, barely visible on the slide.
  - Replacement now depends on the background's **provenance**. An
    author-introduced background has no hue intent to preserve, so the fix
    flips to the first template text colour that clears the bar (`lt1`, `dk2`,
    `dk1`, then a tonal shade of the background). Measured: midnight-blue
    `#1B2A4A → #FFFFFF` (1.5 → 21.0), warm-coral `#3E2723 → #FFFFFF`
    (1.5 → 21.0).
  - **Unchanged on a template background** — that pairing is the template's
    own and still lerps — and unchanged for `shape_grid` cells, where the
    author chose the fill and the text colour together.
  - `validate` now predicts this case as well: a `contrast_predicted` finding
    with `fix.params.source: "slide_background"` naming the same replacement
    generate emits. Previously no prediction existed for placeholder text on
    an author background — the deck validated clean and reported a swap only
    after rendering.

- **The full DeckSpec schema is embedded once, not four times
  (go-slide-creator-uhaq).** The ~17KB closed per-kind `oneOf` was the input
  schema of `spec` on all four spec tools: twice in the core `tools/list` and
  four times in the full one, saying the same thing each time. Every new slide
  kind was paid for twice on connect.
  - It now lives on **`validate_deck_spec`** alone — the tool the workflow
    already says to call before rendering, and the one where a
    schema-validating client can check a deck before anything is produced.
  - `render_deck_spec`, `compile_deck_spec` and `explain_deck_spec` declare the
    **outline**: `meta`, and `slides[]` objects whose `kind` is the registered
    enum. Their `spec` description points at `list_slide_kinds` (per-kind
    `item_schema` + copy-ready example) and at `validate_deck_spec`.
  - **What they accept is unchanged.** The per-kind contract is enforced by the
    compiler, not the input schema, so an unknown payload field is still
    reported as `SEMANTIC_UNKNOWN_FIELD` by every tool that validates.
  - Core `tools/list`: 99,172 → 85,131 bytes (-14%), budget lowered from 104KB
    to 92KB. `render_deck_spec`'s definition drops from 21,592 to 6,085 bytes;
    the full profile drops ~45KB.

- **One definition of done: `auto_repair`'s default gate IS the ship gate
  (go-slide-creator-ie9v).** `score_deck`'s gate is 80 / 0 P0 / 0 P1;
  `auto_repair`'s default was 75 / 0 / 2, and both tools return a field called
  `gate_passed`. A deck could converge in the repair loop at 79 and be refused
  by the ship check at 80 — and the `brief` and `revise` fast paths lead to the
  two different gates, so an agent that stopped at `auto_repair` shipped decks
  the project's own gate rejects.
  - `auto_repair` (and `make_deck`, which shares its gate) now default to
    `min_score: 80, max_p0_findings: 0, max_p1_findings: 0`. The looser numbers
    remain available as an explicit `gate` argument — and the tool description
    says that relaxing them makes `gate_passed` a loop stop signal rather than a
    shipping verdict.
  - The response now echoes the criteria it judged against as **`gate`**, the
    way `score_deck` has always echoed `quality_gate.criteria`, so a default
    verdict is distinguishable from a relaxed one.

- **The completion rule now says what to re-inspect after a repair
  (go-slide-creator-2018).** It read "After any repair, re-render and
  re-inspect", which alongside "render ALL slides" implied a full-deck pass per
  repair. It now reads: re-render and re-inspect the slides that changed
  (`render_deck_thumbnails` with `slide_indices`, or `render_slide_image` for
  one), then make one full-deck pass over the final revision — the revision you
  ship is the one that has to have been seen. The machine contract is unchanged:
  `submit_visual_review` still requires a complete, current-revision review.

### Fixed

- **`examine_template`'s content zone reached into the footer band
  (go-slide-creator-p41d6).** For every layout with a footer the reported
  `content_zone.bottom_emu` was 6,515,100 while the same response's
  `profile_geometry.frame.footer_top_emu` said 6,356,350 — 0.17in of overlap,
  on 21 layouts across three templates. The zone was derived from the layout's
  own placeholders; the footer is resolved from the layout ELSE the master, so a
  layout that inherits it reported no footer at all. An agent computing bounds
  from the zone wrote content under the footer text.
  - `content_zone.bottom_emu` is now clamped to `footer_top_emu` minus 0.1in
    whenever the layout has a footer, and left exactly as it was when it does
    not.
  - The render side uses the same line: the shape-grid content zone takes its
    footer from the layout's resolved `footer_regions` (highest chrome rect)
    rather than whichever utility placeholder came first in document order or a
    fixed 0.4in bottom margin. On a 7-row agenda the lowest grid shape moves
    from 0.024in BELOW the footer line to 0.125in above it.

- **Sibling grid cells flipped between three text colours
  (go-slide-creator-tnx3e).** An arch-stack whose tiers are progressive tints of
  one accent came out with white on the darkest tier, pure `#000000` on the
  next and `#373545` on the last two: the contrast pass decided one cell at a
  time, and each decision was defensible alone.
  - Cells that start from the same text colour AND whose fills are one visual
    family (pairwise contrast ≤ 3:1) are now decided **once**, against the worst
    fill in the group, and the colour is applied to every member — including the
    ones that would have passed, since a tier keeping white while its
    neighbours go dark is the inconsistency itself.
  - The candidate order prefers a tonal shade of the fill's own hue over the
    palette's near-black, so the reported stack lands on `#35283D` rather than
    `#000000`.
  - One finding per group instead of one per cell: `source:
    "shape_grid_group"`, `fix.params.cells`, a message reading
    `across N sibling cells`, and a path of `/slides/{i}/shape_grid`.
  - Cells whose fills are NOT alike (a dark card beside a pale one) keep their
    per-cell decisions: no single colour suits both, and forcing one would make
    the dark card worse to help the pale one.

- **One finding code arrived at two severities (go-slide-creator-7xyy).**
  `density_exceeded` came back from a single `validate_input` response as four
  warnings AND four infos — the same four table facts, emitted once by the
  validator and once by the fit report, at different severities — and the
  visual-QA checker kept its own action→severity map that read `review` as a
  warning while every envelope read it as info.
  - Severity now comes from one place: `diagnostics.SeverityForAction`, used by
    the envelopes and by `score_deck`'s per-slide findings. An emitter that
    states no action takes the one the code DECLARES in the finding registry
    (`describe_finding`'s `severity`), so a code cannot be demoted by the
    detector that happened to raise it.
  - Findings with the same `(code, path, message)` are collapsed to one entry,
    keeping the record that carries a remediation. On the reported deck the
    envelope goes from 10 findings to 6, with every fact stated once.
  - Score and gate are unaffected: they weight the finding's `action`, not the
    severity label.

- **A wrong-typed argument was reported as missing (go-slide-creator-6072).**
  A sweep of every core tool with a wrong-typed first argument found
  `describe_finding{code: 12345}` answering "code is required",
  `plan_deck{brief: 12345}` answering "brief is required", and four more. The
  typed accessors cannot tell absent from present-but-wrong-typed, and every
  handler turned the failure into MISSING_PARAMETER — telling an agent to
  re-add a field that is sitting in the call it just sent.
  - The shared `argRequired` helper now looks the argument up (dotted paths
    included) and emits **`INVALID_PARAMETER`** with
    `"<path> must be a string, got a number"`, `evidence.expected_type` and a
    `next_tool_call` retry when the key is present; `MISSING_PARAMETER` is left
    to mean what it says. All 62 call sites route through it.
  - **`get_started{task: <non-string>}`** was the one silent ignore left in the
    surface — it answered with the brief workflow as though nothing had been
    asked. It is now `INVALID_PARAMETER` naming the accepted tasks. An unknown
    task STRING still falls back to `brief`: that is a documented default.
  - **`list_patterns{fields: <non-string>}`** now carries the same
    `expected_type` / `example_value` / `next_tool_call` its identical sibling
    `list_templates` always did.
  - Pinned by a sweep test over the whole catalogue: for all 50 required
    arguments across 52 registered tools, a wrong-typed value is never reported
    as missing.

- **`chrome.page_numbers` wrapped `2 / 10` onto two lines
  (go-slide-creator-pss1z).** The slide-number box was widened to a flat 0.5in —
  "enough for three digits" — and the page-number text never went near the
  fitter that sizes the left footer, so on modern-template every numbered slide
  showed `2 /` over `10` in the corner.
  - The box is now measured from the widest string the format can produce (both
    `{current}` and `{total}` at the deck's highest number, since `{current}` is
    a field PowerPoint fills in at display time) with the same font metrics the
    left footer is fitted with, and grows leftward from its fixed right edge.
  - The growth is capped at 2in and stops short of the left footer's last inch;
    when the format still does not fit, the number's type shrinks on the
    footer's own ladder (10.5pt → 8pt) rather than wrapping. Both slide-number
    shapes now carry `wrap="none"` as a backstop.
  - The left footer is laid out against the widened box, so the two cannot
    overlap. A template whose slide-number box is already wide enough is
    untouched.

- **`slide_type: "closing"` now says where the value belongs
  (go-slide-creator-ejh5u).** `closing` appears in `canonical_layout_ids`, in
  `chrome.page_numbers.skip`, as a DeckSpec kind and in `get_started`'s notes,
  so authors write it as a `slide_type` — and got back `UNKNOWN_ENUM` listing
  nine values that do not contain the word, with no hint that the working
  spelling is `layout_id: "closing"` one field over. (One reviewer hard-coded
  per-template layout ids instead.)
  - The finding for a slide_type that is a canonical LAYOUT name now reads
    `"closing" is a canonical LAYOUT name, not a slide_type: move it to
    layout_id` and carries a **`rename_field`** fix (`from: slide_type`,
    `to: layout_id`) that `repair_slide` applies mechanically. The rule is
    general, not a `closing` special case: every canonical layout name gets it
    (`quote`, `agenda`, `image-left`, `blank-canvas`, …), while a genuine typo
    keeps the plain `use_one_of` error.
  - `get_input_schema` now describes `slide_type` as the auto-selection hint it
    is and says layout names belong in `layout_id`.
  - `repair_slide`'s `rename_field` left the OLD field set when renaming a
    slide-level key, because the renamed JSON was decoded onto the existing
    slide. A renamed `slide_type` therefore sat next to the `layout_id` it had
    just created and the finding came straight back; the slide is now replaced
    wholesale.

- **`expand_pattern` / `validate_pattern` declared `values` as an object, but
  nine patterns need an array (go-slide-creator-ldu3d).** `kpi-2up`…`kpi-6up`,
  `icon-row`, `stylish-panels` and `timeline-horizontal` take an ARRAY of cells
  in `values`; the tools' `inputSchema` said `{"type":"object"}`. A client that
  validates tool arguments against `inputSchema` could not call those patterns
  at all, and the server accepted them only because it does not enforce its own
  advertised schema.
  - `values` is now `{"oneOf":[{"type":"object"},{"type":"array"}]}` on both
    tools, and the description names the array patterns — the list is generated
    from the registry, so it cannot drift from the schemas the validator
    enforces.

- **Text that stated no colour was never contrast-checked
  (go-slide-creator-ucmgr).** The contrast pass rewrote scheme colours it found
  in the slide's own XML, so text carrying no colour at all was invisible to it:
  `examples/basic-deck.json` on `modern-template` put five white bullets on a
  white section divider and the deck reported nothing. The colour came from the
  master's `bodyStyle` (`schemeClr tx1`) through the layout's `clrMapOvr`
  (`tx1` -> `lt1`), two files the pass never opened.
  - The inherited colour is now resolved the way the renderer resolves it —
    the layout's matching placeholder `lstStyle`, then the master's `txStyles`,
    each mapped through the layout's colour-map override — and checked against
    the background the slide actually shows (a slide's own background included).
  - When it fails WCAG for that text's size, an explicit colour is written onto
    the slide's runs and a `contrast_autofixed` finding is reported at
    `/slides/{i}` with **`fix.params.source: "layout-lstStyle"` or
    `"master-txStyles"`** — two new values in that field's vocabulary.
  - A shape that states a colour anywhere is left to the existing pass, so one
    change is never reported as two swaps. Measured: `basic-deck` on
    `midnight-blue`, `warm-coral` and `forest-green` renders byte-identical;
    only `modern-template`, the template with the inverted layout, changes.

- **A log-scale bar chart labelled its bars with the logarithm
  (go-slide-creator-e2ck9).** The label site read the plotted Y coordinate,
  which on a log scale is log10(value), so a bar worth 490,000 was labelled
  "6". It now reads the raw value the chart already recorded for the purpose.

- **`validate --fit-report` runs the same collector as every other surface, and
  stops refusing diagrams that render (go-slide-creator-r87g).** A reviewer
  running the CLI fit report over a sweep of deliberately broken decks got "no
  issues found" on defects `score_deck` reported, and refuse-class findings on
  four of the shipped example decks for charts that render correctly.
  - **The CLI assembled its own subset of the collectors.** Every detector added
    since arrived as a separate "must show up in validate too" change, so the
    two surfaces drifted: the CLI was missing the substance, geometry,
    alt-text, content-lint and background collectors entirely. It now calls
    `collectFitFindings`, the same function `score_deck` and `validate_input`
    use.
  - **Natively-rendered diagrams are no longer dry-rendered through svggen.**
    Half the diagram catalogue (`swot`, `business_model_canvas`, `value_chain`,
    `heatmap`, the panel family, `pyramid`, `process_flow`, …) is drawn as
    OOXML shapes by the generator. Asking svggen about one got "unknown diagram
    type", reported as a REFUSE claiming the deck would show a grey "Data
    unavailable" placeholder. A type neither renderer owns still refuses.
  - **The chart dry run now normalizes the authored data first**, through the
    same `ToDiagramSpec` conversion the render path uses. It used to validate
    the shorthand the author wrote rather than the payload the renderer builds
    from it, so a waterfall authored as `{"Revenue": 100, "Costs": -40}` came
    back "requires 'points' array".
  - **`CHART_OVERLOADED` reads the structured data form.** It counted the data
    map's KEYS, so a 15-slice pie authored as `{categories: [...], values:
    [...]}` — the shape SKILL.md documents — counted as two categories and
    sailed through the legibility ceiling.

- **The chart styling surface is documented, closed, and no longer half inert
  (go-slide-creator-z72f).** `chart_value.style` was published in the input
  schema as a bare `{"type":"object"}` and appeared in no agent-facing surface,
  so the only way to find the data-labels switch was to guess — and guesses
  that followed the repo's own `docs/diagrams/*.md` failed.
  - **`style` and `chart_style` are now typed and closed** (`$defs/ChartStyle`,
    `$defs/ChartStyleOverrides`, `additionalProperties: false`), and
    `validate` walks both. `style.palette`, `style.show_grid` and
    `chart_value.subtitle` are reported as unknown fields instead of being
    dropped in silence — even under `--strict-unknown-keys` they were invisible
    before.
  - **`style.font_size` is removed.** It was never copied onto the style the
    renderer reads, so it did nothing; chart text sizes come from the
    template's type scale. Setting it is now an unknown-field finding rather
    than silence.
  - **`style.show_legend` means what it says.** It used to disable direct
    labels and nothing else, so on a single-series chart — where the legend is
    suppressed by default — it did nothing at all, and the working knob was the
    differently-named `chart_style.show_single_series_legend`. An explicit
    `show_legend` now forces the legend on every chart; the narrower
    `chart_style` override still wins when both are set.
  - **`get_data_format_hints` / `json2pptx data-format-hints` gained
    `chart_style_hints`**: every key both blocks accept, one line of semantics
    each, plus the rules that belong to neither key alone. `docs/diagrams/*.md`
    now says up front that it documents the svggen request envelope, not a
    deck's `chart_value`.

- **`SLIDE_UNDERUSED` stops penalising content-sized patterns, and its fix is
  actionable (go-slide-creator-up04).** It compared a pattern's ink bounding box
  with the whole content zone and demanded 45%, so the deliberately-shorter
  bands go-slide-creator-7km8 produced were flagged for being the height that
  change gave them: on three hand-crafted decks every firing was a false
  positive. The fix told the agent to "remove bounds / max_height_pct caps" it
  had never set — the height came from inside the pattern, so the advice could
  not be acted on.
  - The threshold now depends on who chose the band's height. **45%** when the
    slide caps it (`bounds` / `max_height_pct`) — an authoring decision, so
    loosening it is advice the agent can take. **22%** when the pattern derived
    the height from its content — it is supposed to be shorter than the zone, so
    only a genuine sliver (a four-stop `timeline-horizontal` at 10%) is
    reported.
  - `fix.params` gains **`band_capped_by`** (`author` / `pattern`) and
    **`threshold_pct`**, and the hint differs per case: raise the cap, or —
    when there is no cap — add detail, pair the block with a supporting zone
    using `compose`, or choose a denser pattern.
  - The near-empty placeholder slide this finding never covered is already
    `SLIDE_NEARLY_EMPTY`'s business; the two no longer need to overlap.

- **Inline SVG icons are no longer reported as unsupported text markup
  (go-slide-creator-6o1r).** `UNSUPPORTED_INLINE_MARKUP` scanned every string in
  a deck, including `icon.svg_data` — the documented way to supply an inline
  icon — and told the author its `<svg>` / `<path>` / `<circle>` tags "print
  literally on the slide". They do not: `svg_data` never reaches the run
  builder. The finding fired on every deck using an inline icon or a
  Harvey-ball `table-highlight`, and there was nothing the author could do about
  it. The scan now skips fields that carry markup by contract, at any nesting
  depth; markup in authored text is still reported.

- **`examine_template.aspect_ratio` is measured, not assumed
  (go-slide-creator-ydbk).** It defaulted to the literal `"16:9"` whenever a
  template carried no json2pptx metadata block — which is every bring-your-own
  template, the exact case `examine_template` exists for. A 10×7.5in corporate
  `.pptx` reported itself as widescreen to the agent about to size columns and
  text for it. The ratio now comes from `template.AspectRatio(width, height)`
  over the slide the template declares (the same function discovery adopted in
  go-slide-creator-r9nn); a metadata `aspect_ratio` still overrides it.

- **Pattern input failures are path-addressed, one finding per field, with no Go
  type names (go-slide-creator-20jm).** Every pattern failure used to collapse
  into a single `INPUT.INVALID_SLIDE` (generate) or `GRID.PATTERN_ERROR`
  (validate) whose message was whatever `encoding/json` or `Pattern.Validate`
  happened to say, at the path `/slides/{i}/pattern`: *"invalid values: json:
  cannot unmarshal string into Go struct field ProcessFlowValues.steps of type
  patterns.ProcessFlowStep"*. Several wrong fields arrived newline-joined inside
  one message, so an agent could fix one per round trip.
  - Each failure is now its own finding at its own path
    (`/slides/0/pattern/values/members/0/title`; a nested cell pattern keeps its
    coordinates, `/slides/0/shape_grid/rows/0/cells/1/pattern/values/...`), with
    a fix whose `params.path` is the same deck-absolute pointer and
    `next_tool_call: show_pattern{name}`.
  - **New finding code `PATTERN_UNKNOWN_FIELD`** (`refuse`, fix `rename_field`
    with `did_you_mean`, else `remove_field` with `allowed[]`): a key the pattern
    never reads, so its content never reaches the slide. Detection is empirical —
    the payload is decoded with the pattern's own decoder and a key is reported
    only when its content is demonstrably absent from the decoded value — so the
    tolerated aliases (a KPI cell's `{value, label}`, the `"$4.2M | ARR"`
    shorthand) stay silent and free-form objects (a chart's map-form `data`) are
    never judged. `did_you_mean` prefers a property the caller has not already
    filled: `title` → `role`, `label` → `name`, `columns` → `rows`,
    `date` → `date_label`.
  - **`invalid_shape`** is now also emitted by pattern input inspection and names
    the expected shape in schema terms with a copy-ready `fix.params.example`
    built from the caller's own value (`{"label":"A"}` for a bare `"A"`), or
    `fix.params.unwrap_key` when the payload wraps the array `values` is
    (`{"stops": [...]}`, `{"items": [...]}`).
  - **`UNKNOWN_PATTERN`** carries `did_you_mean` for the names agents actually
    write: pattern-name matching folds number words to digits and drops
    separators, so `kpi-four-up` → `kpi-4up` and `matrix2x2` → `matrix-2x2`
    resolve where they previously returned no suggestion at all.
  - A shape error no longer drags a `wrong_pattern` swap suggestion along with
    it: `{"items": [...]}` on `kpi-3up` used to decode as one empty cell and
    advise *"content shape (1 items) matches a different pattern; consider
    kpi-2up or stat-hero or team-bios"*. It now reports the wrapper key, once.

- **`get_capabilities` gained a `sections` projection and shed 93% of its
  default payload (go-slide-creator-5pta).** `get_started`'s first step is
  `get_capabilities`, and SKILL.md repeats it — so the most expensive call in
  the server was the first one every agent made. It returned **183,242 wire
  bytes (~46K tokens)**, of which `tool_list` alone was 55,475 B: a verbatim
  duplicate of what `tools/list` had already sent. The field an MCP agent
  actually needs (`runtime.render_available` / `output_dir`, 326 B) sat behind
  all of it, and the inputSchema was `{"type":"object","properties":{}}` —
  there was no way to ask for less.
  New **`sections`** argument (string array or comma-separated string):
  `runtime`, `features`, `deprecations`, `vocabularies`, `registry`, `tools`,
  `error_codes`, `cli`, `all`. The **default is
  `[runtime, features, deprecations]`**. `tools` is out of the default because
  `tools/list` is the authoritative catalogue, and `cli` because CLI-only
  commands are not callable over MCP. `schema_version`, `tool_version`,
  `changelog_url` and `runtime.schema_fingerprint` are in **every** projection,
  so drift detection works in the smallest one, and **`sections_included`**
  echoes what you got so an omitted section is distinguishable from an empty
  one.
  Measured (structuredContent only): `get_capabilities{}` **88,697 B →
  6,588 B**; `sections:["runtime"]` **416 B**; `sections:["tools"]` returns the
  full 74 KB catalogue; `sections:["all"]` restores the previous payload. The
  CLI `capabilities` subcommand is unprojected and unchanged.
  `get_started`'s three step hints now name the cheap projection.

- **Discovery tools default to the compact projection
  (go-slide-creator-dykl).** `list_templates{}` measured **153,266 B** on the
  wire and then *warned* that the caller should have asked for compact;
  `list_patterns{}` measured 69,692 B and did the same. `get_started` tells the
  agent to call `list_templates` with no arguments, and the error-path
  `next_tool_call` suggestions use `args_template: {}` — so the expensive
  default was exactly the one agents hit. The server paid first and advised
  afterwards.
  `fields` now defaults to `"compact"` on **`list_templates`, `list_patterns`
  and `list_icons`**, and the "fields parameter omitted" deprecation hint is
  gone — there is nothing left to deprecate. `fields="full"` restores the
  previous payload unchanged.
  **`supported_types` is omitted from the compact projection.** It is static
  per-server data (`diagram_capabilities` 5,561 B + `chart_capabilities`
  5,340 B + `shape_geometries` 2,694 B = 14,388 B) that was attached to every
  `list_templates` response regardless of projection, dwarfing the 1,930 B of
  actual per-template payload. `fields="full"` still carries it, and
  `get_chart_capabilities` / `get_diagram_capabilities` / `get_shape_catalog`
  serve it on demand.
  Measured on the wire (structuredContent only, after
  go-slide-creator-vxre): `list_templates{}` **53,987 B → 2,713 B**,
  `list_patterns{}` **28,137 B → 13,169 B**, both with no warning;
  `list_templates{fields:"full"}` unchanged at 107,752 B.

- **MCP responses stopped shipping every payload twice
  (go-slide-creator-vxre).** `MCPSuccessResult` put the whole object in
  `content[0].text` AND in `structuredContent`. One pass over the 18 callable
  core tools weighed **221,206 B of text + 168,072 B of structuredContent =
  389 KB** for 168 KB of information, **53,134 B of it pure two-space
  indentation**. The bloat scaled with the input too: a 1 MB title produced a
  2,003,105 B response because both copies echo it.
  Two changes. **Compact JSON is now the default** — the text block is a
  machine-read fallback, not a human document; `JSON2PPTX_MCP_PRETTY=1` indents
  it for reading raw transcripts by hand. And for a client that negotiated
  protocol **2025-06-18 or later** the duplicate text copy is **omitted**,
  because structuredContent is part of that protocol's tool-result contract.
  Older clients (2024-11-05, 2025-03-26) and sessions with no recorded
  initialize keep it — the safe direction.
  Measured on the wire: `list_slide_kinds` 61,606 B → **19,620 B**,
  `get_started` 16,728 B → **7,919 B**. On protocol 2024-11-05 the text copy is
  still present and still 49% smaller (38,195 B → 19,550 B) from compaction
  alone.
  New server flag **`--text-fallback=auto|always|never`** (env
  `JSON2PPTX_MCP_TEXT_FALLBACK`), default `auto`. Use `always` if your client
  reads `content[0].text` despite negotiating a modern protocol — the MCP spec
  says a tool with an outputSchema SHOULD include the text copy, and `auto`
  deviates from that SHOULD deliberately, on the grounds that a client
  negotiating 2025-06-18 can read structuredContent.
  The `experimental.compact_responses` capability and `MCP_COMPACT_RESPONSES=1`
  are now no-ops, kept so existing clients do not break; the drift-guarded
  sentence describing the handshake was updated in all four locations.

- **Chart data labels stopped contradicting their own data
  (go-slide-creator-66qb).** Every value label went through a hardcoded
  `"%.0f"`. A seven-bar series `[4.6, 4.9, 5.2, 5.5, 5.8, 6.2, 6.5]` printed
  **three distinct labels for seven bars**, denying its own axis and its own
  "+6% a year" headline; an ARR line `[61.2 … 86.4]` printed 61 64 65 66 71 75
  81 86 on a slide whose bullet read "from EUR 66.0M to EUR 86.4M". Only the
  waterfall auto-detected fractions.
  When the caller leaves `data_labels.format` unset, the renderer now picks the
  precision that keeps the labels **distinct** (up to two decimals) — the same
  rule for bar, line, area, funnel and waterfall. The two reported series label
  as 4.6/4.9/5.2/5.5/5.8/6.2/6.5 and 61.2/64.0/…/86.4. An explicit format is
  never overridden.
- **Thousands are grouped.** `Leads: 12400` reads `Leads: 12,400`, a bar reads
  `1,240`. Grouping finds the first digit run, so a format carrying its own
  units survives: `"€%.0fM"` on 12400 gives `€12,400M`.
- The `data_labels.format` description now says it carries the units too
  (`"€%.1fM"`, `"%.1f%%"`) and what the default does.
  **Not covered:** axis ticks still format independently of the labels, and
  there is no single `style.value_format` knob reaching both — split out as
  go-slide-creator-e2ck9.

- **`table-highlight`'s legend stopped labelling green dots "does not meet"
  (go-slide-creator-z0up).** `thLegendCell` emitted three swatches per scale but
  indexed the caller's `legend_labels` with the same `i` for both, so a deck
  mixing harvey and RAG columns showed six swatches carrying duplicated words —
  the green RAG dot wearing the Harvey "low" label. The RAG scale now has its
  own **`legend_labels_rag`** (same `[HIGH, MID, LOW]` order, i.e.
  `[green, amber, red]`, default `["Green", "Amber", "Red"]`).
- **Each scale gets its own legend row.** Six entries on one row gave each label
  a twelfth of the table and the text autofit down to ~2pt. One scale per row
  gives each label a third, and the reserved row height went from 32pt to 64pt
  — at 32pt the legend cell resolved to ~18pt after the table's proportional
  squeeze, leaving a 10pt nested row. The reported 6×6 deck now renders both
  legend rows at the authored 12pt.
- **The `[high, mid, low]` order is documented.** It lived only in a Go comment,
  so the gallery deck supplied `["Nicht erfüllt", "Teilweise erfüllt", "Voll
  erfüllt"]` — exactly backwards — and got a legend that said the opposite of
  its own chart. The schema descriptions for `legend_labels` and
  `legend_labels_rag`, `docs/PATTERNS.md` and `skills/generate-deck/PATTERNS.md`
  now spell it out.

- **Native diagrams store the autofit shrink, so the file renders the same in
  PowerPoint as in LibreOffice (go-slide-creator-wvr0).** Every native diagram
  (swot, business_model_canvas, value_chain, pestel, house, porters, nine_box,
  kpi, heatmap, panel_layout, process_flow, pyramid, stylish-panels, and every
  shape_grid cell) wrote `<a:normAutofit/>` with no `fontScale`. LibreOffice
  recomputes the shrink, so our own renders showed overflowing text merely
  small; PowerPoint applies the **stored** scale — 100% when the attribute is
  absent — and only recomputes when a human edits the shape, so the same box
  overflowed for the person who opened the deck. It also silently invalidated
  every visual-QA loop that renders through `soffice`: the pixels an agent
  inspected were not the pixels the client saw.
  `pptx.GenerateShape` now measures the body and writes the computed
  `fontScale` / `lnSpcReduction`. On the reported SWOT stress slide the two
  overflowing quadrants come out at 52% and 28%; the three that fit keep the
  bare element. Verified by pinning the text at the stored scale with
  `noAutofit` and re-rendering: everything sits inside its box, where the same
  test against the pre-fix prediction spilled four bullets out of two
  quadrants.
  The prediction lives in `internal/textfit.AutofitScale`, which
  `internal/textcapacity` now delegates to as well — one implementation, so the
  number the engine reports and the number it stores cannot drift. It counts
  paragraph `spcAft`, which the glyph measurement never saw: twelve bullets at
  6pt space-after carry 72pt of spacing, and ignoring it predicted 66% for a
  block that needed 28%.
- **An autofit shrink that leaves text unreadable is now reported.** When the
  stored scale takes a shape's smallest text under the `viewing_mode`
  readability floor, generation emits the existing `TEXT_BELOW_READABLE_MIN`
  (advisory, `action: review`) naming the effective size and the shrink —
  `body text renders at 3.4pt, below the 12pt minimum for viewing_mode
  "present" (autofit 28% to fit the shape)`. Across the 34 bundled examples
  this adds 9 advisory findings, each one true.

- **`reduce_text{max_items}` stopped silently deleting a fact-bearing bullet
  group (go-slide-creator-sx53).** The protected-fact guard covered pattern
  arrays and bullet lists, but the `bullet_groups` group truncation had none:
  `max_items: 3` on four groups returned `applied: true` and removed the only
  group carrying a number — the exact failure the guard exists to prevent, one
  content shape over. Dropping a group removes its `group_label`, `header`,
  `body` AND every bullet under it, so the guard now reads all of them, refuses
  with `code: "semantic_review_required"`, and still applies under
  `confirm_semantic_change: true`. Fact-free truncations are unaffected.

- **Titles are measured without an explicit `layout_id`
  (go-slide-creator-t64e).** The measured title check bailed out whenever a
  slide carried no `layout_id`, so the same 112-character title produced
  "title (112 chars) only fits its title placeholder at 60% of the template 45pt
  size; shorten to ≤ 71 chars" with `layout_id: "content"` and the legacy
  "title too long (112 chars, max 60)" with `slide_type: "content"` — scoring
  85 and 70 for the same deck. Worse, the semantic compilers emit `slide_type`
  and no `layout_id`, so on the DeckSpec path — the one `get_started`
  recommends — a 166-character title passed `validate_deck_spec` with no title
  finding at all, and `render_deck_spec` reported only the character heuristic
  inside `quality_summary`.
  `validate_input`, the fit report, the generate `quality` score,
  `validate_deck_spec` and `render_deck_spec` now measure against the layout the
  heuristic selector will actually choose, resolved in deck order with the same
  running context generation uses. The two spellings of the same slide produce
  identical findings and identical scores.
  Placeholder-existence validation deliberately still uses the author's own
  `layout_id`: the generator auto-maps placeholder IDs, so validating against a
  predicted layout would invent `placeholder_not_found` errors.

- **Deck monotony now has a consequence (go-slide-creator-xx9i).**
  `score_deck` computed the `composition` (rhythm) axis and then evaluated the
  quality gate purely on fit findings. Eight consecutive identical `kpi-3up`
  slides scored **100 and PASSED** with composition 55 and diagnostics
  `[pattern_run, missing_emphasis]`; seven identical bullet slides, composition
  50, same verdict. The information needed to catch the single most common LLM
  deck failure — everything looks the same — was already in the response and
  changed nothing.
  `QualityGateCriteria` gains **`min_composition_score`** (default **65**,
  between the graded monotony decks at 50-60 and every well-built deck at 100).
  The reason names the diagnostics that dropped it —
  `composition 55 < min_composition_score 65 (missing_emphasis, pattern_run)` —
  and sits after `accent_overload` in the documented reason order. `0` disables
  it, and it is skipped when composition was not measured (the `slide_indices`
  subset path).
- **Rhythm analysis stopped calling every hand-built grid the same layout.**
  A slide with a raw `shape_grid` and no named pattern was fingerprinted as the
  literal string `"shape_grid"`, so six structurally different grids in a row
  read as a six-slide `pattern_run`. Harmless while composition was advisory;
  with the gate above it would have blocked genuinely varied decks —
  `examples/sovereign-ai-strategy.json`, 25 slides of hand-built grids, scored
  composition 15 on three such phantom runs. Raw grids are now fingerprinted by
  their shape (`shape_grid:2-2` vs `shape_grid:3`), so identical layouts still
  count as a run and different ones do not. That deck now scores 100.
- **`score_deck` refuses a semantic DeckSpec instead of grading an empty deck.**
  A DeckSpec (slides carrying `kind`) unmarshals into a `PresentationInput`
  whose slides are all empty, and the tool graded that: `overall_score 99`,
  `quality_gate: passed` — for a deck it had never read, with a composition
  score describing its own misreading. It now returns `INVALID_PARAMETER`
  naming `validate_deck_spec` / `compile_deck_spec`.

- **`matrix_2x2`'s coordinate-free `quadrants` form renders as four lists, not a
  scatter plot (go-slide-creator-s27x).** data-format-hints promotes
  `quadrants: [{position, title, items}]` as what an agent without numbers
  should use. It invented an (x, y) for every item so the scatter renderer could
  draw it, and with two items per quadrant the labels already overprinted each
  other and the quadrant caption — "Data platform ●" over "Major projects" over
  "ERP upgrade ●". Each quadrant is now a heading followed by a bulleted list
  filling its own rectangle: no markers, the title is always the topmost line,
  and nothing in one quadrant can collide with anything in another.
- **Quadrant captions moved out of the point cluster.** In `points` mode the
  captions were centred in each quadrant — exactly where points land — so
  "ERP upgrade" printed straight through "Major projects". They now sit in each
  quadrant's outer top corner.
- **Points outside the axis range are clamped and reported.** `x: -10` / `x: 120`
  were plotted wherever the scale put them — outside the plot frame, over the
  axis titles, off the canvas — with nothing reported. They are clamped to the
  axis and reported as the new **`chart.point_out_of_range`** (warning, fix kind
  `replace_value`, params `{label, axis, value, clamped, axis_min, axis_max}`).
- **Rotated labels no longer steal the next element's text-anchor.**
  `fixSVGTextAlignment` pairs each emitted `<text>` with the alignment `DrawText`
  recorded, BY INDEX, and its regex matched only the positioned form
  (`<text x="…">`). Every rotated label — `<text transform="… rotate(-90)">`,
  which carries no `x` — was skipped while its recorded alignment stayed in the
  slice, so from the first rotated label onward every element took the PREVIOUS
  one's anchor and baseline. On a 2x2 matrix (which always draws a rotated
  y-axis title) that hung the first quadrant caption half outside its own
  quadrant, and on a scatter chart it gave the title the wrong baseline. Four
  golden SVGs move, each to its own correct attribute.

- **`org_chart` node labels no longer overprint each other
  (go-slide-creator-s5ur).** Every node drew its name and its job title at
  almost the same baseline: in the reported chart the name sat at y=103.23 in
  12.08px and the title at y=113.53 in 10.44px — 10.31px of separation for glyph
  boxes whose half-heights sum to 11.26 — so "Anna Becker" and "CEO" touched, on
  all four templates. The cause was `titleY = nameY + nameFontSize*0.9`: a
  fraction of ONE font size, which says nothing about how tall the other line
  is. The two- (or three-) line block is now laid out from its own centre with a
  real baseline-to-baseline leading of `max(upper, lower) * 1.15`, which always
  clears the touching threshold of `(upper + lower) / 2`.
- **Depth pruning stopped destroying job titles.** When an org chart is too deep
  for legible boxes the deepest level is removed and the surviving parent is
  marked `+N reports` — and that marker was written OVER the parent's real
  title, so a 25-node tree rendered as "Director 1 / +3 reports" and "VP Area 1"
  was gone from the deck. The count is now its own line under the title, which
  is preserved.
- **The `org_chart` capability described only half its overflow behaviour.** It
  said "siblings >9 collapsed to +N more indicator" beside `max_nodes: 50` /
  `max_depth: 20`, with nothing about depth pruning — so an agent budgeting
  against `max_nodes` had no idea that a 25-node, three-level tree renders as 7
  boxes (3 siblings per parent, nowhere near the 9 limit). `OverflowBehavior`
  and `docs/diagrams/org_chart.md` now describe both mechanisms and say plainly
  that `max_nodes` is a ceiling, not a guarantee.

- **Slide overlays paint on top of images and charts
  (go-slide-creator-yomm).** Numbered callouts on a screenshot — one of the most
  requested product/demo slides — could not be built. Overlay shapes were folded
  into `SlideSpec.RawShapeXML`, which is inserted at the **start** of the
  spTree, while media pics and native-SVG icons are inserted later. In the
  generated XML the order was badge, badge, arrow, …, `<p:pic>`, so the
  screenshot painted over everything annotating it: badge 2 (dead centre on the
  image) was invisible, badge 1 showed only the sliver hanging past the image's
  left edge, and the arrow's head — which lands on the image by design —
  disappeared with them.
  Overlays now travel in their own `SlideSpec.OverlayShapeXML` and are inserted
  at the END, after media pics and icons. Grid cell shapes still go in first, so
  overlays stay above those too.
  The overlay arrowhead needed no change: `<a:tailEnd type="triangle"/>` was
  already emitted and renders correctly — it was simply hidden under the
  picture, like everything else.

- **A slide's `source` renders exactly once, and without stuttering
  (go-slide-creator-xg48).** The original report — a `chart_insight` slide with
  8 insights losing its `source` when it fell back to two-column — was fixed by
  the universal-field work in go-slide-creator-zmjs, which sets a slide-level
  source for every kind. That fix exposed two adjacent defects on the same
  slides, both visible in the render:
  `chart_insight`'s pattern path puts the source in the
  `chart-insights-split` values and draws it under the chart, so also setting
  the slide-level source printed the attribution **twice** — once under the
  chart and once in the chrome source band. `applyUniversalSlideFields` now
  stands down when the compiled slide's pattern already carries a non-empty
  `source`.
  And the source band labelled its line unconditionally, so an author who wrote
  `"Source: Company filings FY2022-FY2026"` — the natural way to write it —
  shipped `Source: Source: Company filings FY2022-FY2026`. The label is now
  added only when the citation does not already start with one
  (case-insensitively).

- **Failed DeckSpec renders set `isError`, and a written deck now says whether
  it is shippable (go-slide-creator-swak).** Two halves of one problem: the
  agent could not tell, from any field it was told to branch on, that something
  had gone wrong.
  `isError` is the only protocol-level failure signal, and it was absent on
  every DOMAIN failure of the semantic tools — template not found, an
  unparseable spec, an unknown diagram type — while argument-level failures on
  the *same* tools set it, and `generate_presentation` / `validate_input` /
  `score_deck` / `render_*` set it for the equivalent `TEMPLATE_NOT_FOUND`. A
  harness branching on `isError` treated a deck that was never written as done
  and went on to render thumbnails of a path that did not exist.
  `render_deck_spec` and `compile_deck_spec` now set `isError` whenever their
  payload reports `ok: false` / `success: false`. The structured payload is
  untouched — diagnostics and `explanation_summary` are exactly as valuable on a
  failure. Tools that ASSESS rather than produce (`validate_deck_spec`,
  `validate_input`, `validate_pattern`) deliberately keep reporting an invalid
  deck as a successful call with `ok: false`: their verdict is the product, and
  the repo's contract tests pin it.
  Separately, a render could return `ok: true` with an `action: refuse`
  diagnostic buried in `diagnostics[]` and a quality gate that had already
  failed — `quality_summary.score: 85`, `pptx_path` set, exit 0. `success` means
  "the file was written" and other tools' parity depends on that, so the answer
  is a second verdict rather than an overloaded first one: the response gained
  **`publishable`** and **`blocking_reasons[]`**. A deck is publishable when
  nothing in its diagnostics is error-severity or `action: refuse` AND the
  deterministic quality gate passed. `json2pptx semantic render` exits non-zero
  on an unpublishable deck under the default `--output-validation strict`.

- **`render_deck_spec` renders no longer destroy each other
  (go-slide-creator-tngh).** `generate_presentation` takes `output_filename`;
  the recommended new-deck tool did not, so every DeckSpec render wrote
  `<output_dir>/output.pptx`. Two renders in one session returned success with
  different `content_hash` values and the *same* `pptx_path`, and the file held
  only one of the decks — so one caller's `content_hash` matched nothing on
  disk. That is worse than a lost file: `submit_visual_review` requires
  `pptx_revision` to equal the artifact's sha256 and `render_deck_thumbnails`
  keys its cache on file content, so an MCP-only agent could not complete, could
  not see why, and had no shell to copy files between calls.
  `render_deck_spec` now accepts `output_filename` with the same sanitisation as
  `generate_presentation` (path components stripped, `.pptx` appended), and
  defaults to `slug(meta.title)-<8 hex of the spec digest>.pptx` — two different
  specs never collide, and re-rendering an unedited spec is idempotent. The
  response gained `overwrote`, true when a file already existed at `pptx_path`.
  Writes to one output path are now serialized across the whole server (the
  content hash is read back off the file, so an interleaved write produced a
  hash that was never on disk), which covers every render tool, not just this
  one.

- **`chrome.section_crumb` does something now (go-slide-creator-ynfv).**
  `get_capabilities().features.section_crumb` reported
  `{supported: true, version: "2.8.0"}` and SKILL.md repeated the claim, but
  `ChromeInput.SectionCrumb` was parsed and then referenced nowhere outside the
  capabilities descriptor: `composeChromeLine` ignored it and `FooterConfig`
  held one deck-wide string with nowhere to vary. A deck with
  `structure.sections[].title` and `chrome.section_crumb: true` rendered
  "Confidential — Acme | Sept 2026" on all ten slides. An agent
  capability-gating on `get_capabilities` would have believed it shipped a
  section tracker.
  `expandStructure` now stamps each content slide with the section it came
  from, and `FooterConfig.LeftTextBySlide` carries a per-slide footer line, so
  slides 4-5 read "… | Market context" and slide 7 "… | Where we win".
  Dividers keep the plain line — they announce the section in 60pt type — and
  cover / agenda / closing slides sit outside any section. Decks that do not
  set the flag, and decks that set it without a `structure` block, produce
  exactly the bytes they did before.

- **Deck chrome is no longer drawn in the slide's own background color
  (go-slide-creator-hln7).** On modern-template's section divider, the footer
  "Confidential — Project ATLAS | Northwind Corp" rendered white on white — the
  first half invisible — and the page number "3 / 10" did not appear at all. The
  layout fills its background with `schemeClr tx1` under
  `<a:overrideClrMapping tx1="lt1">`, and chrome is injected as literal
  `schemeClr tx1`, so text and background resolved to the same color. No finding
  was emitted anywhere, because contrast enforcement only ever looked at
  placeholders and shape grids.
  Two things are fixed. The layout's color map override is now applied wherever
  the engine resolves a scheme color — the background, the slide's own text, and
  chrome — so it reasons about the colors the slide will actually show; read
  literally, that background was dk1 (near-black). And chrome goes through
  contrast enforcement: when the inherited color falls below WCAG AA against
  that background, it is pinned to an explicit color from the template's text
  palette and reported as `contrast_autofixed` at `/slides/{i}/chrome` with
  `fix.params.source: "chrome"` (here `#FFFFFF → #2C3932`, ratio 1.0 → 12.1).
  When nothing in the palette reads better, no swap is claimed — the response
  carries a warning naming the layout and the ratio.
  Blast radius is the layouts that actually invert their map: across all 34
  `examples/` decks on all four bundled templates, every deterministic deck
  generates byte-identically except where chrome was previously unreadable.

- **Concurrent renders no longer fail at random
  (go-slide-creator-0ixs).** `internal/render` was the one LibreOffice call site
  in the repo that did not pass `-env:UserInstallation`
  (`cmd/pptx2jpg`, `internal/layoutpreview` and `internal/qualitybench` all
  did), so every json2pptx process shared one LibreOffice profile. A second
  process converting at the same moment exits 0 and writes no PDF — silently,
  with nothing in its log. Measured: four MCP servers each calling
  `render_slide_image` on the same deck, **2 of 4 returned
  `RENDER.RENDER_FAILED`**, every run; rendering all 34 `examples/` decks four
  at a time produced images for **17 of 34**. The in-process mutex could not
  help, because the collision is between processes. Each process now converts in
  its own profile (created once, reused — a cold profile costs LibreOffice
  ~0.55s), and a conversion that still produces no PDF is retried once against a
  throwaway profile. After: **4/4** servers, **34/34** decks, and the same holds
  with a foreground `soffice` holding the default profile open. Renders are
  byte-identical to before (RMSE 0 across 20 slides on midnight-blue and
  warm-coral). The two developer commands that shared the same defect,
  `preview-patterns` and `audit-palette`, were fixed with it.
- **`RENDER_FAILED` now names the cause an agent cannot see.** The old message
  was `PDF not created at /var/folders/.../render-deck-NNN.pdf`, which reads
  like a broken deck and sent agents off editing content that was fine. It now
  reads `LibreOffice produced no PDF at <path> after 2 attempts (profile
  <dir>). This usually means another LibreOffice instance was running, not that
  the deck is invalid: close any open LibreOffice and retry this call`, with
  LibreOffice's own stderr appended when it said anything. `describe_finding
  RENDER_FAILED` carries the matching remediation step.

- **The heuristic visual pass stopped inverting the signal
  (go-slide-creator-3pyf).** With no `ANTHROPIC_API_KEY`,
  `inspect_slide_images` falls back to pure-Go checks — and its edge-band check
  reported 14 `text_overflow` findings on the BEST deck of the calibration set
  and 10 on the worst. Every one was the template's own decoration ("100.0% of
  pixels in the left edge" is midnight-blue's accent rail; "16.7% in the right
  edge" is its takeaway band), and it fired on blank "Thank you" slides. Since
  `get_started`'s NO VISION PROVIDER path routes agents here, an agent without a
  key learned to ignore the visual channel. The check now requires ink that
  alternates with the background like glyphs do (≥4 transitions per scan line);
  a solid fill crossing the band is decoration and is not reported. On the
  evidence renders: G1 14 findings → **0**, B08 10 → **0**, B05 8 → **0**, and
  B03's blank-slide finding is unchanged. `inspect_slide_images`' description
  now states plainly that heuristic mode cannot approve a deck.

- **Tools carry real MCP annotations (go-slide-creator-ccqn).** Every tool
  shipped mcp-go's `NewTool()` defaults — `readOnlyHint:false`,
  `destructiveHint:true`, `idempotentHint:false`, `openWorldHint:true`, no
  title — so `get_started`, `get_capabilities`, `list_templates`,
  `describe_finding` and every `validate_*` were advertised as destructive,
  non-idempotent and open-world. Hosts that gate destructive tools prompted on
  every discovery call. Annotations are now derived from the existing
  classification metadata: `readOnlyHint = !mutates_state && (!writes_files ||
  cache_writes_only)`, `destructiveHint = mutates_state` (only the two
  template-settings writers), `idempotentHint = !mutates_state`,
  `openWorldHint = api_key_dependency` (only `inspect_slide_images`), plus a
  human `title`. 42 of 52 tools are now read-only. New classification field
  `cache_writes_only` marks `list_templates`, whose only writes are a
  regenerable layout-preview cache.

- **design_mode_violation's next_tool_call is executable (go-slide-creator-g0er).**
  The refusal suggested `{tool: "generate_presentation", args_template:
  {design_mode: "free"}}`; following it verbatim failed with
  `UNKNOWN_PARAMETER` because `design_mode` is a field of the PRESENTATION, not
  a tool argument — and the word appeared nowhere in `tools/list` or
  `get_capabilities`, so the only escape was guessing where it belonged. The
  suggestion now nests it (`{presentation: {design_mode: "free", slides: …}}`),
  `generate_presentation`'s `presentation` schema declares `design_mode` with
  its enum, and `get_capabilities().features.design_mode` advertises the field
  with a usage hint that says it is not a tool argument.

- **The recommended new-deck path can see (go-slide-creator-05wn).**
  `render_deck_spec` reported only what generation happened to emit: one
  `executive_summary` slide with a 100-word body came back with
  `diagnostics: null` and `quality_summary.score: 100`, while `validate_input`
  on the SAME compiled deck reported `FIT.BODY_TOO_LONG`. On an 11-slide deck it
  reported 3 diagnostics against validate_input's 8 (five wrapped titles among
  them). There was also no gate on the semantic surface — `quality_summary`
  returned 100 for 15 of 16 calibration decks, including a lorem deck — so the
  gate SKILL.md calls "the machine-readable definition of done" sat off the
  recommended path behind `compile_deck_spec` + `score_deck`.
  - `render_deck_spec` now runs `collectFitFindings` over the compiled deck and
    reports the findings (deduped, canonically sorted) as diagnostics.
  - `quality_summary` gains **`structural_score`** and **`quality_gate`**, and
    its headline `score` is capped at the structural score.
  - `validate_deck_spec` compiles the spec and runs the same collectors,
    excluding the geometry-airiness advisories (`sparse_layout`, `SPARSE_FILL`,
    `SLIDE_UNDERUSED`, `cell_underfilled`, `SLIDE_NEARLY_EMPTY`, …) that a
    one-slide spec cannot control.
  - The compiler's source map now registers the placeholder-addressed spelling
    of each content link (`/slides/0/content/body`) alongside the indexed one,
    so a collected finding carries the `semantic_path` an agent edits —
    `BODY_TOO_LONG` on the repro now reports `slides[0].points`.

- **repair_slide resolves a pattern slide's cell path (go-slide-creator-qnrb).**
  The visual-QA bbox hit test produces cell paths for pattern slides, and
  `propose_repairs` handed back a ready-made `repair_slide` call — which
  returned `{applied: false, "slide has no shape_grid"}`, dead-ending the
  visual-QA → repair loop on exactly the slides the paths were built for.
  `reduce_cell_text` now expands the pattern, reads the addressed cell, finds
  the `pattern.values` string that produced it, and shortens that value
  (dropping the stale expanded grid). Both spellings of the path are accepted
  (`/slides/N/shape_grid/rows/R/cells/C` and `/slides/N/pattern/...`). Text
  composed at expansion, which matches no single value, refuses with
  `code: "wrong_kind_for_target"` and `did_you_mean: "replace_value"` rather
  than a blank failure — and a string that appears in several values refuses as
  ambiguous instead of editing the wrong one.

- **Layout selection no longer puts content on a divider (go-slide-creator-ujya).**
  On `modern-template`, a two-column slide (a chart beside eight insights — the
  shape the `chart_insight` density fallback compiles to) scored "Section
  Divider" 0.83 and "Title Slide" 0.82 over "Two Content" 0.15. The insights
  landed in the divider's "Section Number" placeholder, rendered at ~54pt in
  four overlapping lines, and ran off the slide. Three scoring defects:
  - `scoreCapacity` gave layouts credit without checking they had enough content
    placeholders. The rule the slot path already applied (heavy penalty per
    missing placeholder) is now general: a side-by-side slide needs two content
    placeholders, any content slide needs one.
  - Bullet overflow could drive a structurally correct layout to 0. It is now
    floored at 0.35 once the layout has the placeholders the slide needs — too
    much text in the right structure beats the right amount in the wrong one,
    and the text-fit findings report the overflow separately.
  - The narrow-diagram penalty no longer fires on an explicit `two-column` /
    `comparison` slide, whose author asked for the split. Diagram types that
    need full width (business model canvas, org chart) keep it.
  - A new direct penalty keeps divider / title / blank layouts out of
    content-bearing slides, and the chart-insights fallback now pins the
    canonical `two-column` layout instead of relying on the heuristic.

  All four bundled templates now select "Two Content" for that slide; verified
  in the render (chart left, all eight insights right, takeaway inside the body
  column).

- **score_deck measures the deck, not just the codes (go-slide-creator-q7ar).**
  Across 16 calibration decks graded blind from their renders, `overall_score`
  correlated with the human grade at +0.39 and 10 of 13 defective decks passed
  the quality gate — including one whose every slide reads "Lorem ipsum" /
  "Click to add title" / "XX%" (score 99), eight identical KPI slides (100),
  four slides with no title (100) and five slides carrying a single one-word
  bullet (100). The score was `100 - sum(severity weights)`, so it only ever
  measured the codes that happened to exist.
  - New finding codes: **`WEAK_CONTENT`** (`refuse`; the raw-path twin of the
    compiler's `SEMANTIC_WEAK_CONTENT`, which only ever saw DeckSpec input —
    go-slide-creator-7ucp),
    **`MISSING_TITLE`**, **`SLIDE_NEARLY_EMPTY`**, **`DECK_MONOTONY`**
    (`refuse` at 6+ consecutive same-shape slides) and **`CHART_OVERLOADED`**.
    All five are describable via `describe_finding`.
  - `overall_score` is now pulled down by the SHARE of slides carrying a
    finding. Slides whose only findings are about airiness (`sparse_layout`,
    `SPARSE_FILL`, `SLIDE_UNDERUSED`, `cell_underfilled`,
    `pattern_underfilled`) or a wrapping title (`title_wraps`) are exempt from
    that count — a KPI slide is supposed to look sparse — and the penalty needs
    at least 3 affected slides.
  - `quality_gate.criteria` gains **`max_problem_slides_pct`** (default 40).
  - `sparse_layout` is no longer emitted for grids expanded from a named
    pattern: it compares authored bounds with estimated TEXT height, and a
    pattern's bounds are the pattern's choice — it called a clean three-card KPI
    slide "6% filled".
  - New regression fixture `cmd/json2pptx/testdata/calibration/`: the 16 graded
    decks plus their blind grades, with `TestCalibrationRanking` asserting the
    rank correlation and the gate verdicts, and
    `TestCalibrationDefectClassesAreDetected` pinning each deck's defect code.

  Result on the corpus: correlation **+0.77**, all 3 good decks pass the gate,
  11 of 13 defect decks fail it. The two that still pass are documented in the
  test: `B05_low_contrast_grid` (its defect survives only in the render, where
  vision sees it) and `B06_table_9_columns` (the static pass sees `review`; the
  full `score_deck` render pass raises a P0 and fails it).

- **auto_repair now repairs, and says what it tried (go-slide-creator-wmfo).**
  The tool `get_started(task="revise")` advertises as the fast path returned
  `repairs_applied: []` on all 16 calibration decks and all 34 examples — an
  unchanged deck, a red gate and no next step — and nothing in the response
  distinguished "nothing was wrong" from "every directive was rejected". Three
  causes, all fixed:
  - `split_pattern`, the directive the fit report proposes for an overfull
    pattern slide, refused with *"slide has no shape_grid to split"* because
    findings describe the problem, not the field to split. It now infers the
    repeated values array (the longest one; a tie is left alone), resizes a
    declared `columns`/`rows` to match the halves, and **refuses** when a half
    would violate the pattern's contract instead of producing a deck that fails
    to generate.
  - A pass applied at most one repair per SLIDE, so a slide with twenty overfull
    cells needed twenty passes against a budget of three. It now applies one
    repair per TARGET (`cell_path` / `path`); a structural repair that changes
    the slide count ends the pass so the next one re-derives findings against
    the new deck.
  - `trace[]` entries gain **`directives_proposed`**, **`directives_advisory`**,
    **`directives_applied`** and **`directives_failed[{kind, slide_index, code,
    reason}]`**, and `repairs_applied` is always an array (it serialized as
    `null` on a zero-repair pass).

  On the `B02_tiny_text_overstuffed` calibration deck: before, 1 pass, 0 repairs,
  `gate_passed: false`; after, 3 passes, 2 splits applied, score 48 → 64 → 76,
  converged. On a 20-cell overstuffed grid: one pass, 20 repairs, score 0 → 100.

- **Pattern slides are measured by the text detectors (go-slide-creator-adur).**
  `generateFitReport`, `collectReadabilityFindings` and the structural pass all
  walked `slide.ShapeGrid`, which a slide-level named pattern only gets at
  generation time — so the entire text-density / autofit / readability family
  silently skipped the surface SKILL.md tells agents to author through. The same
  content authored as a pattern reported one finding; authored as the pattern's
  own expanded `shape_grid` it reported ten. Across the 45-pattern MAX decks:
  125 findings → **399**.
  - `collectFitFindings` now expands `slides[].pattern` once (alongside the
    existing `compose` expansion) and every detector runs over that grid.
  - Findings on an expanded pattern are rooted at
    `/slides/N/pattern/rows/R/cells/C/...`, matching what the geometry detectors
    already emitted.
  - A `reduce_cell_text` fix on a pattern slide is replaced by the advisory
    `rewrite_field`, keeping the measured `max_chars` and naming the `pattern`:
    there is no cell in the deck JSON to edit, so the remedy is shortening the
    pattern's values.
  - The row-level `fit_overflow` ("row content ~27pt exceeds max_height 25pt")
    is now `review` rather than `refuse`. Every occurrence across the bundled and
    gallery decks is a 4–8% overshoot, and the per-cell checks already refuse
    text that is clipped after autofit.
  - `TEXT_BELOW_READABLE_MIN` is only reported when the predicted autofit shrink
    is 0.85 or harsher. The shrink is a prediction from an estimated cell box:
    on `examples/phase-roadmap.json` it predicts 12pt → ~10.6pt on cells that
    render at about 12pt, and reporting inside that error bar turned clean
    pattern decks into gate failures. Text *authored* below the floor is exact
    and always reported.

- **Shape-grid text density is measured, not counted
  (go-slide-creator-lmpu, go-slide-creator-yj77).** `fit_overflow` is the
  dominant reason a deck fails the quality gate, and it fired on cells that
  render correctly: the model compared a cell's character count against a
  single-font-size capacity — the size of its **largest** paragraph. So
  `examples/business-model-canvas.json` scored 62 and failed the gate with 4
  `refuse` findings while every bullet of those cells is fully visible, and a
  `stat-hero` cell (a 120pt number above three small support lines) reported
  911% "overflow". The inverse was just as bad: most cells of most patterns
  reported `underfilled`.
  - `Density.DensityPct` for a shape_grid cell is now a **height ratio**: every
    paragraph is wrapped at its own font size, the line heights are summed, and
    the block is compared with the height the cell offers. New fields
    `required_height_pt`, `available_height_pt`, `lines`, `autofit_scale` and
    `fits` on `textcapacity.Density`.
  - `Budget.FontPt` / the reported `@ Npt` is the **dominant** size (the one
    carrying the most characters), not the largest. `max_chars` survives as a
    derived sizing hint at that size.
  - An unsized cell is measured at the size it renders at
    (`shapegrid.DefaultTextSizePt`, 14pt) instead of a legacy 11pt budget
    default.
  - `fit_overflow` on a shape_grid cell is emitted only when the text does not
    fit **even at the smallest autofit shrink** the renderer applies (20%) —
    text that is actually clipped. A cell the renderer merely shrinks into is
    reported by `TEXT_BELOW_READABLE_MIN` (`review`) if the shrink pushes it
    below the readable floor, and not at all if it stays readable. The message
    now reads `"text needs Npt of height in a cell that offers Mpt (D% at Ppt);
    even the renderer's smallest autofit shrink leaves it clipped"`.
  - `TEXT_BELOW_READABLE_MIN` on a grid cell carries
    `reduce_cell_text{cell_path, max_chars}` instead of the unreachable
    `reduce_text`.
  - The autofit prediction has a single implementation
    (`textcapacity.AutofitScaleFor`), shared by the fit report and the
    readability check.

  - The **underfill band moved from 60% to 35%** (`textcapacity.UnderfilledPct`).
    A 60% floor is far too high for a height ratio: across the 42-pattern
    realistic corpus the median cell fills 48% of its box, so the median
    well-authored slide was reported `underfilled`.

  Effect on the bundled examples: `business-model-canvas` 62 → **90** and the
  gate passes; `varied-pitch-deck` stays 95 / passing; `sovereign-ai-strategy`
  90 → 91 (its remaining P0s are real table-cell overflows). No example gains a
  failure. Across the realistic pattern corpus (42 patterns / 298 cells):
  optimal 52 → **182** cells, underfilled 211 → **94**, overflow 35 → **22**
  (worst 911% → 171%), and patterns with a majority of cells reported
  underfilled 27 → **11**.

- **The two defect classes that block the gate now have working repairs
  (go-slide-creator-9zof).** `BODY_TOO_LONG`'s own `next_tool_call` is
  `repair_slide{reduce_text, {current_words, max_words}}`; applied verbatim it
  returned `applied: false, "no text content found to reduce on this slide"` on
  every slide, because `reduce_text` honored only `max_items` and `max_length`.
  On a `shape_grid` deck, `propose_repairs` mapped 60 of 60 `fit_overflow`
  findings to `reduce_text` and `repair_slides_batch` applied 0 of them, because
  grid-cell text is only reachable by `reduce_cell_text`. Either way the loop
  stalled with a permanent residual.
  - `reduce_text` now accepts **`max_words`** and **`max_chars`** (alias
    `max_length`) and applies them to `text_value`, `bullets_value`,
    `body_and_bullets_value` and `bullet_groups_value`. A word/char budget is
    distributed across bullets in proportion to their length — every bullet
    survives, shortened at a word boundary with a single `…` — rather than
    truncating the list. The protected-fact guard still refuses
    (`semantic_review_required`) when a trim would drop a number, unit,
    negation, or qualifier. A budget-less directive now says so instead of
    blaming the deck.
  - `fit_overflow` on a shape_grid cell emits
    `reduce_cell_text{cell_path, max_chars}` instead of an unreachable
    `reduce_text`; the row-level overflow finding emits the advisory
    `increase_row_height` (a row is not a text target — its cells carry the
    executable fixes).
  - `propose_repairs` retargets any `reduce_text` fix whose finding path points
    inside a shape_grid cell to `reduce_cell_text` with the cell path.
  - `repair_slide` answers a directive it cannot route with the new
    `code: "wrong_kind_for_target"`, a **`did_you_mean`** field, and a
    `next_tool_call` carrying the corrected directive.
  - `next_tool_call` is now emitted for every executable fix kind: the
    suggestion builder had its own hand-maintained kind list, which omitted
    `reduce_cell_text`, so grid-cell findings shipped `next_tool_call: null`.
  - `describe_finding` covers the new repair-result codes
    `advisory_fix_kind` and `wrong_kind_for_target`.

- **Fix kinds are explicitly executable or advisory
  (go-slide-creator-ui4c).** 506 of 814 fix-carrying findings across a 50-deck
  corpus named a `fix.kind` that `repair_slide` cannot apply — and they were the
  findings that fire on the *good* decks (`cell_underfilled` →
  `add_detail_or_resize`, `sparse_layout` → `grow_pattern`, `SPARSE_FILL` /
  `SLIDE_UNDERUSED` → `add_detail_or_resize`, `table_font_scaled` → `review`,
  `density_exceeded` → `reduce_columns`). `repair_slide` answered
  `kind_not_supported` and `propose_repairs` filed them under `unmapped[]` as
  `fix_kind_not_repairable:<kind>`, so the documented loop terminated with zero
  directives and the only remaining signal was prose in `fix.params.hint`.
  - New registry `internal/patterns/fix_kinds.go` is the single vocabulary:
    every kind is `executable` (repair_slide applies it) or `advisory` (the
    remedy is an authoring decision), and each advisory kind carries guidance
    plus the executable `alternatives` that address the same defect.
  - `get_capabilities().vocabularies` gains **`advisory_fix_kinds`**;
    `repair_fix_kinds` is now derived from the registry (same values).
  - `repair_slide` returns `code: "advisory_fix_kind"` with the guidance as
    `message` and a new `alternatives[]` field for a registered advisory kind.
    An unregistered kind still returns `kind_not_supported`.
  - `propose_repairs` gains **`advisory[]`**
    `{reason, kind, guidance, alternatives[], code, slide_index, path, message,
    params}` and `summary.advisory_findings`; only unknown kinds and
    fix-less findings remain in `unmapped[]`.
  - New executable fix kind **`set_max_height_pct`**
    (`params: {max_height_pct}`) caps `slides[i].pattern.max_height_pct` so an
    underfilled pattern stops stretching — the mechanical remedy that the
    underfill / overtall-lane findings already recommended in prose but that no
    directive could express.

- **submit_visual_review binds the review to the artifact's own pixels
  (go-slide-creator-jltp).** `submit_visual_review` is the documented completion
  path when no vision provider is configured, and only the PPTX sha256 was
  checked — so a review whose six slides all pointed at `slide-01.png`, and one
  built from a different deck's images, both returned
  `status: "visually_reviewed_current_revision"`. The completion contract was an
  honour system. Each slide's pixel hash is now compared against this server's
  own render of that slide of that exact artifact (the render cache keys by file
  hash + density, so every density the deck was rendered at counts):
  - A recycled or foreign image is rejected with `INVALID_PARAMETER`, naming
    which slide the image actually is. Slides that genuinely render to identical
    pixels still verify — the rule is per-index identity, not hash uniqueness.
  - New response field `image_verification`
    `{status: verified|unverifiable, method, verified_slides, total_slides,
    reasons[], how_to_verify}` (required).
  - New `status` value **`reviewed_unverified_images`**: the review approves the
    deck but this server has no render of the artifact to compare against.
    `evidence.pixels_rendered` stays `false`, the completion status is withheld,
    and no `visual_evidence` is written to the authoring manifest.
  - `evidence.pixels_rendered` is now a claim about the reviewed artifact rather
    than an unconditional `true`.

- **Recommendations stay inside the active tool profile
  (go-slide-creator-mvny).** In the default `core` profile
  `get_started{task:"revise"}` returned `fast_path.tool: "auto_repair"` with
  `read_presentation` in `falls_back_to` and as sequence step 2 — three tools
  `tools/list` does not advertise in that profile. A client model cannot emit a
  call to a tool it was never shown, so the RECOMMENDED path for the entire
  revise task was uncallable; the note suggesting the operator restart with
  `--tools all` did not make it callable. Fixed on three surfaces:
  - `get_started` is profile-aware. In core, `revise` returns
    `fast_path.tool: "repair_slide"` with the loop spelled out in `steps`
    (`validate_input` → `preview_presentation_plan` → `repair_slide` →
    `generate_presentation` → `render_deck_thumbnails`), and
    `read_presentation` is dropped from `sequence`. Under `--tools all` the
    `auto_repair` facade and the inspection hop are unchanged.
  - `next_tool_call` suggestions pass through a profile filter: one naming a
    hidden tool is rewritten to the in-profile equivalent
    (`recommend_pattern` → `recommend_visual` with `hints.item_count`;
    `read_presentation` / `validate_presentation_output` →
    `render_deck_thumbnails` on the same file) or omitted when the profile has
    no equivalent. `get_input_schema` (1.2KB) is now a core tool instead, since
    it is the suggestion on the most common failures (`INVALID_JSON`,
    `UNSUPPORTED_MODE`) — core is 23 tools.
  - Core tool descriptions no longer name hidden tools: `repair_slide`'s
    `expected_revision` cited `propose_repairs`, `list_templates` sent agents to
    `get_data_format_hints` for full hints, and `get_started`'s own description
    described the `auto_repair` / `make_deck` / `read_presentation` workflow. Each
    now renders for the active profile.

### Added

- **Icon search by business concept (go-slide-creator-3ojy).** `list_icons`
  offered only a case-insensitive substring filter on glyph names, so business
  vocabulary missed entirely: `strategy`, `revenue`, `customer`, `efficiency`,
  `governance`, `compliance`, `innovation`, `cost`, `profit`, `roadmap`,
  `milestone`, `process`, `security` and `quality` all returned zero hits, while
  `risk` returned eight icons whose only connection was containing `asterisk`
  and `team` returned `brand-teams` / `ironing-steam`. A curated index of 142
  business concepts now maps each to the 1–3 bundled icons that express it.
  Concept hits LEAD the results even when the substring filter also matched, so
  `risk` opens with `alert-triangle`. New response fields: `matched_via`
  (`name` / `synonym` / `synonym+name`), `concept_matches[]` naming which concept
  produced each icon, and `concepts[]` — the full vocabulary — when a query
  matches nothing at all. Multi-word queries reach the concepts inside them
  (`cost reduction` → the cost icons). `ICON_BUNDLED_NAME_UNKNOWN`'s suggestions
  consult the same index first, so `strategy` now suggests `target` / `chess` /
  `map-2` rather than `karate`, and `revenue` suggests `coin` / `cash` rather
  than `venus`; genuine typos still fall through to edit distance
  (`chart-bra` → `chart-bar`, `rockt` → `rocket`).

- **Every tool `outputSchema` now admits the error envelope
  (go-slide-creator-vtqo).** MCP 2025-06-18 requires a tool declaring an
  `outputSchema` to return conforming `structuredContent`, and clients may
  validate — but every error result carries the diagnostics `FindingEnvelope`,
  which matched no success schema, so all 11 tested error responses were
  schema-invalid and a validating client rejected them instead of showing the
  diagnostics. All 52 declared schemas are now wrapped as
  `{$defs?, anyOf: [<success>, <error envelope>]}` (any `$defs` is hoisted to
  the wrapper root so `#/$defs/…` references keep resolving), so structured
  errors — which agents depend on — stay exactly as they were and now conform.
  Three success responses were also invalid and are fixed:
  `get_capabilities.runtime.render_missing_commands` and
  `analyze_deck_rhythm.aggregates.pattern_runs` / `.recommendations` serialised
  as `null` from nil slices where the schema said array, and
  `show_pattern.example_values` was declared object-only although a
  list-valued pattern's example is an array.

- **`LAYOUT_UNRESOLVABLE` finding (go-slide-creator-9svyz).** New review-severity
  code (fix kind `swap_layout`, params `slide_type` / `candidates[]` /
  `fallback_layout_id`) emitted by `validate_input`, `validate --fit-report` and
  preview for every slide whose `slide_type` no layout in the template can host.
  Neither surface ran layout resolution before, so a template missing a role
  returned `valid: true` with no findings and `generate` then failed the whole
  deck at the first affected slide.

### Fixed

- **A template missing a layout role no longer fails the whole deck
  (go-slide-creator-9svyz).** Auto-selection failure aborted generation at the
  first affected slide of seven, and the error named the INTERNAL coerced slide
  type ("diagram") rather than the `slide_type` the author wrote. A `pattern` /
  `shape_grid` / `compose` slide needs only a canvas, so it now falls back to the
  template's Blank+Title (else Blank) layout with a per-slide warning, which
  means every affected slide is reported rather than just the first; other slides
  still refuse, now naming the authored `slide_type`.

- **`shorten_title` no longer truncates titles into fragments
  (go-slide-creator-28zf).** It byte-sliced at `max_length`, producing
  "Workstream 1: Our comprehensive enterprise-wide di" — cut mid-word — while
  the deck's score went UP for having meaningless titles. It now cuts at a word
  boundary (never mid-word, never mid-rune), drops a dangling colon or trailing
  function word, and **refuses** with `semantic_review_required` when the cut
  would leave a fragment: fewer than 3 words, or half the headline or more
  removed. It also accepts `max_words` as well as `max_length`, so the directive
  `HEADLINE_TOO_LONG` carries and a call constructed from `repair_slide`'s own
  description behave identically — that finding now supplies both params, and
  switches its `fix.kind` to `review` when the headline is more than twice the
  budget, because that is a rewrite rather than a trim.

- **Title autofit no longer crushes line spacing into a collision
  (go-slide-creator-g5h7).** `bakeTitleFit` applied its line-spacing reduction to
  the TEMPLATE's own spacing rather than to single spacing, so a template that
  already ships tight leading compounded it: modern-template's ~80% times a 20%
  reduction wrote `<a:spcPct val="64000"/>` while keeping `sz=2700` — a 17.3pt
  line pitch for 27pt all-caps glyphs, which LibreOffice renders with the lines
  physically overlapping. The baked pitch is now floored at 85% of single
  spacing (the reported collisions were at 76% and 64%), and a title that no
  longer fits at that floor falls through to the existing measured-overflow path
  and surfaces `TITLE_OVERFLOW` instead of being silently crushed.

- **Contrast autofix targets the ratio the text size requires
  (go-slide-creator-9ux4).** Every swap targeted the WCAG AA *large text* ratio
  of 3.0:1, on the stated assumption that presentation text is almost always
  ≥18pt or ≥14pt bold — false for the 11pt supporting line a card carries. Swaps
  landed at exactly 3.0 and the text rendered as barely-visible grey-on-grey. The
  threshold is now derived from the run's own size and weight: 4.5:1 for normal
  text, 3:1 only at ≥18pt (or ≥14pt bold). A shape grid's text body takes its
  threshold from its SMALLEST run, so an 11pt label beside a 28pt KPI value is
  fixed for the label. `ContrastPreflightPair` gains `TextPt` / `Bold` so
  `contrast_predicted` stays identical to the render-time swap. Measured on the
  reported cases: `#CCCCCC` on `#DDDDDD` now lands at 4.56 (was 3.0), `#444444`
  on `#333333` at 4.55, `#9ACD9A` on `#8FBC8F` at 4.51.

- **`cell_underfilled` is one finding per slide, and exempts metrics and labels
  (go-slide-creator-xpz8).** It was emitted once per cell with no aggregation —
  by far the most common finding in the system (395 occurrences over 50 decks) —
  so a slide of KPI cards accumulated 20+ review-weight findings and bottomed
  its score out at 0, while the one genuinely broken layout on the same deck cost
  5 points. Three changes: cells whose role is a metric value or a short
  label/caption are exempt (a KPI card holding `$12.4M` is correct, not
  underfilled); the rest fold into one finding per slide listing each in
  `fix.params.cells[]`; and the finding is advisory (`action: info`) unless the
  grid carries under 30% of its text capacity across 3+ cells, measured as total
  characters over total capacity rather than by counting sparse cells — a card
  grid whose bodies are one deliberate sentence each is a design, not a defect.
  Measured on the bundled examples: `kpi-big-numbers` 26 findings → 0,
  `consulting-layouts` 53 → 7 (1 escalated), `visual-maturity-stress-test`
  81 → 7, `sovereign-ai-strategy` 71 → 10.

- **Unknown chart/diagram types get a vocabulary, and a grey placeholder blocks
  (go-slide-creator-rrjj).** Asking for an unregistered type (combo, sankey,
  choropleth, or a typo like `barchart`) produced a slide-sized grey
  "Data unavailable" box while `generate_presentation` answered `success: true`
  with a score in the 90s, burying the reason in `warnings[]`. Three changes:
  svggen's unknown-type error is now structured — `did you mean "bar_chart"?`
  plus the full allowed list, with the suggestion suppressed for genuinely
  unregistered types so it never guesses misleadingly; `diagram_render_failed`
  is now `action: refuse` at the render-time placeholder path (it was `review`,
  so the deck shipped) and is predicted at validate time for content surfaces as
  well as grid ones; and the grid-cell error names the author-meaningful row and
  column instead of the internal shape-allocator id ("grid cell 204").

- **Silent table row truncation now blocks (go-slide-creator-oaif).** A 12-row
  table shipped 9 rows plus a literal "…and 3 more rows" cell — three regions'
  financials absent from the deck — reported at `action: review` with the
  quality score still 100 and the gate still passing. `table_rows_truncated` is
  now `action: refuse` at both the pre-generation predictor and the render-time
  site (and `severity: refuse` in the describe catalogue), and its
  `fix.params` gains `split_at_row` so the repair is fully specified. Two
  plumbing gaps are closed with it: the strict-fit gate and the CLI
  `validate --fit-report` read only `generateFitReport`, which omitted the table
  predictor, so the refusal never reached either — both now include it. And
  refuse-class findings carry a hard, uncapped penalty in the input quality
  score (a truncating deck scores 75, not 100) instead of only the generic
  warning penalty, which caps at 0.2.

- **Venn items render, and a Venn beyond 3 circles is refused
  (go-slide-creator-onop).** The exclusive item list got 30% of a circle's
  radius — room for barely one short line — so a circle with 7 items rendered
  none of them and the slide showed three labelled circles and nothing else,
  with no finding. The budget is now 55% of the radius (7 items per circle render
  on a full canvas), and anything that still does not fit raises the new
  `diagram.items_dropped` (fix kind `reduce_items`, carrying
  `dropped_count` / `total_count` / `rendered` / `circle`). Separately, more than
  3 circles used to be silently truncated to the first 3 — passing 5 rendered 3
  with no notice; `VennDiagram.Validate` now refuses it with a message naming
  `matrix_2x2` and a card grid as alternatives.
  The finding was later promoted from a warning to a refusal when preflight
  began measuring the actual template frame (`go-slide-creator-h1wsz`).

- **Org charts report the levels they drop (go-slide-creator-pwcg).** A
  21-person `org_chart` rendered as 5 boxes reading "+4 reports" — every named
  person below level 1 gone — with no warning and no finding.
  `collapseSiblings` reported the nodes it hid, but `pruneDeepestLevel`, which
  is what fires on a deep chart, reported nothing. It now emits the new
  warning-severity `diagram.org_chart_depth_pruned` (fix kind `reduce_items`,
  carrying `removed_count` and `kept_depth`) so the misrepresentation is
  visible and the author is told to split the chart across slides.

- **`theme_override` reaches the artifact (go-slide-creator-p327).** The override
  was applied only to the in-memory palette used for chart styling;
  `ppt/theme/themeN.xml` was copied from the template unmodified, so every
  `<a:schemeClr val="accent1">` in a layout, pattern or native shape still
  resolved to the template's colour. A deck asking for `accent1: "#6A1B9A"`
  rendered in the template's navy with zero warnings, while `resolve_theme`
  reported the override as applied. The generator now patches the theme part's
  `<a:clrScheme>` slots and `majorFont` / `minorFont` typefaces before the
  package is written, and the chart data palette resolves against the
  post-override theme. `ApplyOverride`'s advisories (a font the template does not
  embed) now surface as deck warnings on both the CLI and MCP paths, and an
  override naming a slot the theme does not declare warns instead of silently
  doing nothing. The ten `slog.Warn("… will not reflect overrides")` sites are
  removed — they no longer hold.

### Added

- **`<sup>` / `<sub>` inline markup + `UNSUPPORTED_INLINE_MARKUP`
  (go-slide-creator-510u).** `supports_inline_markup` advertised `[b, i, u]` and
  every other tag was passed through to the text run verbatim, so `<sup>`,
  `<a>`, `<color>` and `<code>` printed as literal XML-ish text on the slide with
  nothing reported. Superscript and subscript are now rendered (OOXML
  `a:rPr baseline="30000"` / `"-25000"`) and the capability list grows to
  `[b, i, u, sup, sub]`. Any tag outside it now raises the new advisory finding
  `UNSUPPORTED_INLINE_MARKUP` (`action: review`, fix kind `remove_key`, carrying
  both the `unsupported` and `supported` vocabularies) from `validate_input` and
  `validate --fit-report`. The scan reuses the no-emoji policy's traversal, now
  shared as `internal/policy/textwalk`, so it reaches every authored string.

- **`describe_finding` covers the codes it claimed to (go-slide-creator-7zrt).**
  `design_mode_violation` — the code most likely to block a generation — returned
  `INPUT.UNKNOWN_FINDING_CODE`, and the error inlined all 150+ known codes
  (~3.8KB) instead of a suggestion. It and `CUSTOM_COLOR_DROPPED` are now in the
  catalogue with remediation naming the deck-level `design_mode` field, along
  with 16 further codes that a new coverage test found equally undescribable
  (`REQUIRED`, `FILE_READ_ERROR`, `PATCH_ERROR`, `INVALID_STRUCTURE`,
  `STRUCTURE_AND_SLIDES`, `COMPOSE_SEGMENT_EXPAND_FAILED`, `no_emoji_violation`,
  `grid_violation`, `style_collision`, `redundant_field`,
  `legacy_authoring_form`, `kind_not_supported`, `semantic_review_required`,
  `duplicate_title`, `pattern_run`, `density_monotony`, `missing_emphasis`,
  `accent_dominance`). Unknown codes now answer with
  `fix.params.did_you_mean` and fall back to the full `allowed` list only when
  nothing is close — the typo response drops from ~3.8KB to ~0.5KB.

- **`list_templates` reports the real slide size and a real aspect ratio
  (go-slide-creator-r9nn, go-slide-creator-ccpv).** Two discovery defects:
  `aspect_ratio` was hardcoded to `"16:9"` and only overridden by template
  metadata, so a 10x7.5in (4:3) or 17.5x7.5in (21:9) template was reported as
  widescreen — and `fields=compact` exposes nothing but the ratio. It is now
  computed from the slide size via the newly exported
  `template.AspectRatio(width, height)`, which also recognises `4:3`, `16:10`
  and `21:9` and falls back to a decimal `W.WWW:1` form; explicit metadata still
  wins. Each entry additionally carries `slide_width_in` / `slide_height_in`.
  Separately, with a custom `--templates-dir` every embedded template was listed
  under its `os.CreateTemp` filename (`json2pptx-template-2729383514`, different
  on every call and rejected by `generate` as `TEMPLATE_NOT_FOUND`); entries now
  carry the logical name.

- **`waterfall-bridge` fills follow the template's `semantic_accents`
  (go-slide-creator-noa7).** `negative_accent` defaulted to the literal
  `accent2` and never consulted template metadata, so on modern-template
  (`negative: accent1`, a red) negative delta bars rendered `accent2` — its cool
  blue — while the declared negative colour sat unused. Negative bars now default
  to `semantic_accents.negative`, subtotals to `neutral`, and positive deltas to
  `positive`; the old literals remain the fallback for templates declaring no
  semantic accents, and explicit `negative_accent` / `subtotal_accent` overrides
  (or an author-chosen `cell_accent_mode`) still win. The two override
  descriptions no longer advertise a fixed literal default.

- **`kpi_dashboard` honours `unit` and `change` (go-slide-creator-hu58).** The
  documented metric shape is `{label, value, unit?, change?, trend?}`, but the
  native card builder read only `label` / `value` / `delta` / `trend`, so the
  unit and the delta — the two things an executive KPI card exists for — never
  reached the slide and no warning said so. `unit` is now attached to the hero
  value on the correct side (`184.2 EUR m`, `118%`, `$210m`), and `change` is
  read as the documented key with `delta` kept as a synonym. The declared
  capacity (`max_nodes` 12) is now enforced: extra metrics are dropped with a
  `CONTENT_DROPPED` finding naming the count instead of being crushed into
  unreadable slivers.

- **Merged table cells render their text (go-slide-creator-chvf).** A `col_span`
  / `row_span` cell produced one `<a:tc gridSpan="N">` and nothing for the grid
  columns it covered, so a row carried fewer `<a:tc>` than the table had
  `<a:gridCol>`. ECMA-376 requires an explicit `<a:tc hMerge="1"/>` /
  `<a:tc vMerge="1"/>` per covered column; without them LibreOffice dropped the
  second merged cell's text and painted an empty block — so two-tier financial
  headers came out blank. `TableInput.ToTableSpec` now materialises those
  continuation cells (consuming an author-supplied empty filler where one
  exists, so hand-padded rowspans are not doubled), which activates the
  generator's existing `IsMerged` branches. `OOXML_INVALID_TABLE` — the
  row-cell-count check, which already existed but was advisory — is now promoted
  to blocking, so strict `output_validation` can no longer ship this.

- **`chart.plot_area_collapsed` svggen finding (go-slide-creator-k478).** New
  warning-severity finding with fix kind `shorten_labels`, emitted when rotated
  x-axis labels would claim so much of a chart that the plot is squeezed into a
  sliver. The label band is now capped so the plot keeps at least 55% of its
  height, and the finding carries `needed_px`, `capped_px`, `total_categories`
  and `longest_label_len` so an agent can shorten the categories or split the
  slide. It reaches the fit-finding stream through the existing chart
  dry-render merge.

- **Chart `annotations` and `data_labels` (go-slide-creator-pizh).** svggen has
  always implemented reference lines, fitted trendlines, positioned callouts,
  and per-point value labels, but `commonChartFields()` did not declare the two
  data keys, so strict schema validation rejected them with `UNKNOWN_FIELD` and
  the deck rendered a grey "Data unavailable" placeholder while still reporting
  `success: true`. Both keys are now declared on every Cartesian chart schema
  (`bar_chart`, `line_chart`, `area_chart`, `stacked_bar_chart`,
  `grouped_bar_chart`, `stacked_area_chart`) and surfaced in `skill-info`
  `data_format_hints[].optional_keys`. `annotations[]` is
  `{kind: reference_line|trendline|callout, axis, value, label, style, color,
  series, method, x, y, text}` (`kind` required); `data_labels` is
  `{format, show_on: all|last|peaks|first_last}`.

- **`slides[].placeholders_dropped` (go-slide-creator-lhq6).** New optional
  array on each `generate_presentation` / `json2pptx generate` slide-resolution
  entry: the placeholder IDs the slide targeted that the resolved layout does
  not declare. Their content was NOT rendered. `placeholders_used` now reports
  only placeholders that actually received content (and `occupancy_pct` is
  computed from that reduced set) instead of echoing the requested IDs.

### Changed

- **Dropped content fails strict output validation (go-slide-creator-lhq6).**
  Content targeting a non-existent `placeholder_id` now emits a
  `CONTENT_DROPPED` fit finding carrying `fix.params.cause =
  "placeholder_not_found"` (plus `placeholder_id`, `layout_id`, `available`),
  and `success` is `false` under `output_validation: "strict"` (the default).
  Under `warn` / `off` the finding is emitted but `success` stays `true`. Other
  `CONTENT_DROPPED` causes (partial-mode slide skips, visual collisions) remain
  advisory.

### Fixed

- **`horizontal-bar-with-callouts` value labels (go-slide-creator-d6zo).** Bar
  values concatenated the raw number and the unit, so a currency/magnitude unit
  rendered as `1240.5EUR M`; and a bar short relative to `max_value` neither fit
  its label nor moved it, clipping `96.4` into stacked lines and dropping `3.8`
  entirely. Both patterns that carry numeric labels now share one formatter
  (`patterns.FormatMagnitudeLabel`): thousands separators, at most one decimal,
  currency symbols before the number (`$210m`), word units after it separated by
  a thin space (`1,240.5 EUR M`), short magnitude suffixes kept tight (`12bn`).
  A label needing more than 80% of its bar's width is now rendered in dark text
  just right of the bar end instead of inside it. `waterfall-bridge` adopts the
  same formatter, so its word units gain the thin-space separator.
- **`generate_presentation`'s inline pattern example is schema-true
  (go-slide-creator-e5tm).** The `presentation` parameter description carried a
  hand-written `{"pattern":{"name":"kpi-3up","values":{"items":[{"label","value"}]}}}`
  example — a shape no pattern accepts. Copying it passed `validate_input` and
  then failed `generate_presentation` with `INPUT.INVALID_SLIDE`. The snippet is
  now generated from the registry's own `ExemplarValues()` at tool-definition
  time, so it cannot drift from the schema, and a test runs every complete JSON
  example in the tool descriptions through the real pattern validator.
- **Icon cells keep the default text padding (go-slide-creator-jzb1).**
  `resolveIconOverlay` returned text insets of `{iconWidth+gap, 0, 0, 0}` (icon
  left) or `{0, iconZoneH, 0, 0}` (icon top). `buildTextBody` writes all four
  `lIns/tIns/rIns/bIns` as soon as one is non-zero, so those zeros were emitted
  verbatim and overrode PowerPoint's default 0.1in/0.05in padding: card text sat
  flush against the fill edge on every icon-bearing pattern (`card-grid`,
  `hero-detail`, `icon-row`, `kpi-2up`…`kpi-6up`, `kpi-inline`, `matrix-2x2`
  with icons). `iconOverlayLayout.TextInsets` is now the complete inset set —
  defaults on every side, plus the icon reservation on the icon's own axis.
  Expanded `shape_grid` output for these patterns changes accordingly.
- **`validate` / `validate_input` now run pattern value-schema validation
  (go-slide-creator-xvek).** Named-pattern values were never checked against the
  pattern's own schema during validation, so a deck reported VALID (`ok: true`,
  "no issues") was then refused by `generate` with `INPUT.INVALID_SLIDE` —
  `kpi-3up: values[0].small exceeds maxLength 40`, `exec-summary` `minItems`,
  `icon-row` unknown bundled icon names, missing required fields. The validate
  path now runs the same expansion `generate` runs over every slide-level
  `pattern`, `compose` envelope, and cell-level nested pattern, reporting
  failures as `PATTERN_ERROR` errors at `/slides/{i}/pattern`,
  `/slides/{i}/compose`, or `/slides/{i}/shape_grid` carrying generate's own
  message. `preflight` shares the same helper and now covers nested cell
  patterns too.
- **Last slide with visual content no longer lands on the Closing layout
  (go-slide-creator-lhq6).** Layout scoring withheld the last-slide "closing"
  bonus only by `slide_type`, so a `content` slide carrying an image, chart,
  diagram, table, or slot content was assigned a title+subtitle closing layout
  and the visual was silently dropped. Visual and slot-addressed content now
  always require a full content area.
- **Cover slide no longer resolves to the Closing layout
  (go-slide-creator-g5sb).** `isTitleSlideLayout` excluded only `blank-title`,
  so on a template whose Closing layout precedes Title Slide in master order
  (ties are broken by layout order) the deck opened on its closing slide. It
  now mirrors the canonical `"title"` rule and excludes `closing` too.

- **Unreleased — `STICKER_DROPPED` (go-slide-creator-8vuc3).** A slide `sticker` the layout has no room for (title at the top edge) no longer fails the deck with `GENERATION_FAILED`: the sticker is omitted and a `STICKER_DROPPED` review finding (fix.params.path names the field) says so. Table frames are named after their placeholder id (`table`, `table_2`, else `Table <n>`) instead of all `Table 1`.

- **Unreleased — a drawn slide takes a requested layout with a title and a wide content zone (go-slide-creator-jrfnd).** A pattern-drawn kind (`executive_summary`, `comparison`, `pillars`, `table`, `prose_2col`, `checklist`, ...) whose `layout` names a template layout with a title and body placeholders now sits on it: the pattern fills the layout's content zone (the larger body when a narrow sub-header precedes it) and the unfilled body placeholders are not emitted. A layout holding a picture, chart or table placeholder, or a zone under 55% of the slide width, is refused with a warning naming layouts that fit (`details.fits`). A name repeated across masters resolves to the layout with a solid background, then the primary master's. The declined `SEMANTIC_LAYOUT_ROUTE` warning of a slide the drawn route then took is dropped. `SEMANTIC_LAYOUT_BREADTH_NARROW` also offers drawn slides such content layouts, and names `meta.layout_map` for a deck-wide binding. No new code.
- **Unreleased — layout steering and one layout family per deck (go-slide-creator-5fap4).** An explicit `layout` naming a template layout is honoured for a plain page of text too (`plain_list`, bullet fallbacks), not only drawn kinds; a name repeated across masters resolves to the deck's own family. A refused layout's `SEMANTIC_PATTERN_NOT_AVAILABLE` says why and lists the template layouts that can host the slide (`fix.params.allowed`). The deck's layout family is the first master unless it has no plain page of text, then the master that has one (lightest ground first): title, section, content, closing and the synthesized Blank + Title all come from it. `get_started(task: brief, template)` returns `template.layout_map` (paste as `meta.layout_map`, kept to that family) and `template.brand_risks` (static text and logo pictures the template draws on every slide); `SEMANTIC_LAYOUT_BREADTH_NARROW` carries the same map as `fix.params.value` / `details.layout_map` and `details.slides[].current_layout`. New finding `FONT_SUBSTITUTED_IN_PREVIEW` (info, once per deck, `template.fonts`): a template font is not installed for the preview renderer. Shipped templates with one master are unchanged; multi-master templates whose first master has no plain text page change layouts.
- **Unreleased — layouts by role, plainer breadth hints, a cover that matches the pages, a table in the deck's accent (go-slide-creator-qslw4).** A two-column `comparison` that fills the template's own Two Content layout (tagged two-column, or typed Two Content; exactly two text placeholders; a plain light page) sits on it by default; a comparison that asks for what only the drawn pattern shows (`highlight_column`, `highlight_row`, connectors) keeps the pattern, and a column set that leaves the frame under half full keeps it too. One info `SEMANTIC_LAYOUT_ROUTE` (`details.route` `roles`, `details.slides[]` `{slide_number, kind, layout_id, role}`) names every slide that sits on a layout built for its role (two-column comparison, statement, quote; section and closing are not listed, the kind says so) so an agent can veto it with `layout` or `meta.layout_map`; the two infos that explained the native-canvas and ground-unification defaults are gone. `SEMANTIC_LAYOUT_BREADTH_NARROW` proposes only plain light layouts whose placeholders differ from the slide's own layout and from the other proposals (no identical twins, no dark or tinted grounds). A cover whose primary title layout holds a picture frame the cover has nothing for, or has no subtitle slot for the slide's subtitle, moves to the same family's title layout (same theme colours and fonts) that does; the artwork rule moves a bare cover only onto a title layout of the body's palette. The engine-default table header is filled with the template's primary fill (the slot patterns paint with, `color_roles.primary_fill`) instead of a literal accent1: warm-coral, business-template and blue-corporate tables change header colour. No new code.

## 4.60.0 (2026-09-18)

### Added

- **`shape_grid.vertical_align` (go-slide-creator-7km8).** New optional grid
  field: `"stretch"` (default for raw grids — rows are re-scaled to fill the
  bounds, the previous behaviour), `"top"`, `"center"`, `"bottom"`. It takes
  effect when at least one row sets `max_height`: the capped, content-sized
  row block keeps its height and is placed inside the bounds instead of being
  stretched. For content-relative, top-anchored bounds (pattern height caps
  such as `before-after-compact`, `process-flow-compact`, `kpi-inline`,
  `numbered-step-strip` chevrons) `center`/`bottom` also position the capped
  box inside the content area (which already excludes the takeaway/source
  band). Invalid values are a validate error. Named patterns now expand with
  `vertical_align: "center"`; a `bounds` / `max_height_pct` override resets it
  to `stretch` so user-positioned blocks stay where they were put.

### Changed

- **Content-sized pattern heights (go-slide-creator-7km8).** `kpi-2up`…`kpi-6up`
  cards are capped at 45% of the content height (`max_height` on the row),
  `process-flow` steps at 35%, and the block is centred. `timeline-horizontal`
  default `dots` style now draws a real timeline: optional date row, an axis of
  accent dots joined by line connectors, and label/body text under each dot
  (previously full-height filled boxes); `chevron` / `gantt` rows are capped.
  `phase-roadmap` description and milestone rows hug their text.
  `before-after` / `before-after-compact` / `stylish-panels` header bands are
  sized to the header text (~1.2× line height + padding) instead of 25–30% /
  20% of the grid; their bodies, `hero-detail` rows and `card-grid` rows
  (except rows holding a secondary chart) hug their text, and sparse card
  text is vertically centred (go-slide-creator-3i7c). `before-after` body
  default size 12 → 14pt. Expanded
  `shape_grid` output for these patterns changes shape accordingly.

### Added — named patterns (go-slide-creator-xyph / e53n / ycbn)

- **`table-highlight`** — options × criteria evaluation matrix (2–6 × 2–6)
  with Harvey-ball (0–4), RAG or short-text cells, `highlight_row` /
  `highlight_col`, legend row, `overrides.rag_colors`.
- **`image-text-split`** — one image (`path` / `url` / placeholder) beside
  eyebrow + heading + body / bullets and 0–3 result metrics
  (`overrides.image_side`, `image_width_pct`). Its `values.image.path` is
  resolved against the deck directory and `values.image.url` fetched like a
  shape_grid image cell (`patterns.ImageAssetPattern`).
- **`exec-summary`** — 3–5 bold lead-in statements with supporting sentences
  and an optional `bottom_line` bar.

All three size their rows in points (`min_height` = `max_height`) and are
centred by the pattern `vertical_align` default.

### Changed — chart-insights-split so-what (go-slide-creator-pzrs)

- New optional values `headline {value, label}`, `so_what`, `chart_label`,
  `unit` and overrides `data_labels`, `headline_size`. The chart now carries
  a series / unit caption (derived from a single series name + unit) and
  value labels by default on bar charts (≤16 points) and single-series
  line / area charts (≤12 points). With a headline or so-what the insights
  cell expands to a nested column grid; the source row is pinned at 30pt.
  Expanded `shape_grid` output changes accordingly.

### Changed — shape_grid images and contrast preflight

- **Grid image cells cover-fill (go-slide-creator-e53n).** A raster `image`
  cell without `fit` now fills its whole cell and is centre-cropped
  (`a:srcRect`) instead of being squashed into a centred square; explicit
  `fit` values keep the square frame and are cover-cropped into it.
- **`contrast_predicted` judges tints (go-slide-creator-xyph).** Object-form
  fills with `lumMod` / `lumOff` / `alpha` are composed into their effective
  colour before the check, removing false predictions for dark text on light
  accent tints.

### plan_deck deck-quality fixes (go-slide-creator-xmpb)

#### Changed

- **`plan_deck` title/closing slides carry a layout, not a pattern.** Every
  `slides[]` entry gains a required `layout` field (canonical `layout_id`, always
  equal to `skeleton.layout_id`): `"title"` for slide 0, `"closing"` for the last
  slide, `"blank-title"` for every pattern slide. Title and closing slides now
  have `recommended_pattern: ""` / `suggested_pattern: ""`, no `alternatives` or
  predictions, and a layout-only skeleton (`title` + `subtitle` entries, no
  `pattern`). With `template`, their `template_support` vets the Title Slide /
  Closing layout family. Pattern skeletons' `layout_id` is now `"blank-title"`
  (was `"section"` / `"blank"` by role). make_deck's `plan.slides[]` likewise
  reports `recommended_pattern: ""` for those two slides.
- **Comparison slots map only to the comparison family** (`comparison-2col`,
  `before-after`).
- **Emphasis cap.** Emphasis patterns (`stat-hero`, `pull-quote`, and now
  `kpi-inline`) are capped at ceil(n/5) per n-slide plan; excess ones are demoted
  (must_include placements are kept). `rhythm_check.emphasis_count` /
  `has_emphasis` count all three; `pattern_variety` ignores title/closing slides.

#### Added (go-slide-creator-kndv)

- **`plan_deck` carries brief facts into the plan.** Quantity and named-entity
  clauses from the brief (e.g. `+23% revenue`, `churn 4%`, `EU expansion is on
  track`) are routed verbatim to pattern slides: each slide gains an optional
  `facts[]` array and its `content_seed` is prefixed with those facts. The result
  gains a required top-level `unplaced_facts[]` array (always present, `[]` when
  empty) listing facts no slide had capacity for. make_deck's derived slide
  titles pick up the facts through `content_seed`.

### DeckSpec fast path + server instructions (go-slide-creator-o8kl, go-slide-creator-f6kq, go-slide-creator-09e0)

#### Changed

- **`get_started{task:"brief"}` fast path is now the DeckSpec path.**
  `fast_path.tool` is `render_deck_spec` (was `make_deck`) and the new
  `fast_path.steps[]` lists `list_slide_kinds` → `validate_deck_spec` →
  `render_deck_spec` → `render_deck_thumbnails`. `make_deck` is repositioned as a
  skeleton/wireframe tool. `falls_back_to` still mirrors the raw `sequence`.
  `render_deck_spec` is now classified `kind: "workflow_facade"`
  (`primitive_alternatives`: `validate_deck_spec`, `compile_deck_spec`,
  `validate_input`, `generate_presentation`).
- **One completion rule everywhere.** `completion_protocol.rule`, the get_started
  notes, SKILL.md and the server instructions now share one text: render ALL
  slides (`render_deck_thumbnails`) and inspect every image; a passing gate /
  score is a precondition, never completion. SKILL.md's old "stop … do not
  render thumbnails" rule is removed.

#### Added

- **MCP server `instructions`.** The `initialize` response carries the 5-step
  quality workflow (get_started → DeckSpec → render + inspect all slides → fix
  at `semantic_path` → never ship exemplar content).
- **`get_started.quality_workflow`** (always present) echoes the same text
  (single Go const, so the two cannot drift).

### Strict MCP arguments (go-slide-creator-s9uq)

#### Changed

- **Unknown MCP tool arguments are rejected.** Every tool call is checked against
  the tool's declared input schema by a server-level middleware; an undeclared
  argument name now fails the call with the new code **`UNKNOWN_PARAMETER`**
  (`INPUT` namespace, `path` = the argument) instead of being silently ignored.
  The message lists the accepted arguments; when a close name exists the
  diagnostic carries `fix: {kind: "rename_field", params: {from, to,
  did_you_mean}}` and a `next_tool_call` retry (e.g. `plan_deck` `slide_count` →
  `slide_budget`). `make_deck` keeps accepting the legacy `max_passes` alias.

### Closed DeckSpec schema (go-slide-creator-h8o7, go-slide-creator-dg8f)

#### Changed

- **`spec` on `validate_deck_spec` / `render_deck_spec` / `compile_deck_spec` /
  `explain_deck_spec` now carries the real DeckSpec JSON Schema** (inlined — no
  `$ref`s) instead of `{"type":"object","properties":{}}`: `slides.items.oneOf`
  has one `Slide_<kind>` variant per kind, each `additionalProperties: false`
  with closed list-entry and chart object schemas. `json2pptx semantic schema`
  and `GET /api/v1/semantic/schema` emit the same closed variants (previously
  `additionalProperties: true`).
- **Unknown payload keys are diagnosed.** A slide payload key, list-entry key, or
  chart key the compiler never reads now yields `SEMANTIC_UNKNOWN_FIELD` at the
  exact path (warning; error under `strict`; not suppressed by `off`) with a
  `rename_field` fix (`params.{from, to, did_you_mean}`) when a close key exists.
- **Chart data hints point at `slides[i].chart.data`.** The chart advisory
  (`SEMANTIC_DENSITY`) moved from the non-existent `slides[i].chart.series` path
  to `slides[i].chart.data`; its message shows the expected shape and its `fix`
  (`provide_value`) carries `params.{path, expected_shape, example}`. Pie/donut
  `{categories, values}` data is accepted. A flat `chart.series` (never read by
  the compiler) no longer counts as data.

#### Added

- **`list_slide_kinds` entries gain `item_schema`** (the closed per-kind slide
  schema) **and `example`** (a copy-ready slide, including `kind`, that
  validates with zero findings under strict).

### make_deck exemplar gate (go-slide-creator-htwq)

#### Changed

- **`make_deck` never reports a passing gate on exemplar content.** Its slides
  are pattern exemplar placeholders, so the response now forces
  `gate_passed: false`, prepends the machine token `"exemplar_content"` to both
  `gate_reasons[]` and `blocking_reasons[]`, and reports `final_score: 0` plus
  a new `content_score: 0`. The deterministic layout/fit score the loop computed
  moves to the new always-present **`structural_score`** field. Previously a QBR
  brief could return `final_score: 98, gate_passed: true` for off-topic
  placeholder copy. `auto_repair` (author-supplied content) is unchanged.

#### Added

- **`submit_visual_review` MCP tool** — records a host/manual all-slide visual
  review (`pptx_path`, `pptx_revision`, `slides[{index, verdict, image_path|image_sha256,
  role?, findings?}]`, `reviewer?`, `revision?`). Validated by
  `ReviewRecord.ValidateCompletion` (all slides, pixel hashes, current revision);
  partial/stale reviews are rejected. Returns quality `evidence` with
  `inspection_backend: host|manual` and `status`
  (`visually_reviewed_current_revision` | `draft_needs_visual_review`); updates the
  `.authoring.json` manifest's `visual_evidence` (new `reviewer` field) when present.
  `QualityEvidence.approved` now accepts `provider`/`host`/`manual` backends in
  addition to `vision` (heuristic still never approves).

#### Changed

- **`repair_slide` `reduce_items` / `resize_list` fact-loss guard.** Dropping
  pattern-values items that contain a number, unit, negation, or qualifier is
  refused with `code: "semantic_review_required"` and a `next_tool_call`
  proposing `repair_slide` → `split_pattern{path, first}`; pass
  `confirm_semantic_change: true` to override. `split_pattern` accepts an
  optional `path` that splits a `pattern.values` array across two slides.
- **Visual findings carry an optional `bbox`** (`{x,y,w,h}`, fractions of the
  slide) on `inspect_slide_images` findings and `propose_repairs` visual input.
  `propose_repairs` hit-tests it against the generated shape_grid cell bounds
  (patterns are expanded first) and targets the element path
  (`/slides/N/shape_grid/rows/R/cells/C`, also set as `reduce_cell_text`
  `cell_path`) instead of the whole slide; no bbox or no hit keeps the slide path.

### Deck-quality fixes (lanes L4, L6)

#### Added

- **`matrix-2x2` axis direction.** Optional `values.x_low`, `x_high`, `y_low`,
  `y_high` (strings, ≤20 chars; default `"Low"` / `"High"`) label the ends of
  each axis. Both value forms (named quadrants and positional `quadrants`)
  accept them. The axes now render as arrows pointing to the high end (x →
  right, y → up) instead of flat header bars. Additive; existing inputs are
  unchanged apart from the new rendering.

- **`examine_template` exposes the template profile** (go-slide-creator-fw42).
  The report gains a top-level `profile` object (`{template_hash,
  parser_version, role_bindings, diagnostics[]}`) and a per-layout
  `layouts[].profile_geometry` object (`{layout_id, footer_regions[], frame}`).
  `footer_regions[]` are the resolved `dt`/`ftr`/`sldNum` rectangles
  (`{type, x_emu, y_emu, w_emu, h_emu}`, layout first, else master); `frame` is
  the chrome frame the generator renders into — `{canvas, content,
  takeaway_band, source_band, footer_top_emu, has_footer, basis, fits}` with
  `basis ∈ {layout, reference_layout, slide_fallback}`. The profile is built
  once per template content hash (+ parser version) and is the same object the
  generator uses for takeaway/source placement. Additive; no field removed.
- **Fit finding `chrome_band_no_fit`** (go-slide-creator-7m9v). `review`
  action, `fix.kind: swap_layout` (`params.layout_id` = One Content layout).
  Emitted when a slide's takeaway/source band cannot be placed on its layout;
  the band is skipped at render instead of overlapping title/footer chrome.

- **`recommend_visual` template preview refs** (go-slide-creator-aruv). With a
  `template`, `candidates[].example` gains `layout_id` and
  `layout_preview_png_path` — the shipped 320px thumbnail
  (`templates/previews/<template>/<layout_id>.png`, embedded in the binary and
  materialised into the user cache for embedded templates) of the layout the
  candidate renders on. Placeholder candidates now resolve slide types
  (`title`, `section`, `content`, `two-column`, `image`, `blank`) to their
  canonical layout and use the thumbnail as `preview_png_path`
  (`renderer: "template-preview"`, `metadata_only: false`). Additive.

#### Changed

- **Takeaway / source band geometry is layout-derived** (go-slide-creator-7m9v).
  The band spans the layout's body column and sits above its footer
  placeholders (was: a fixed 0.5in slide-percentage margin overlapping the
  master footers). Content placeholders shrink to end above the band. The
  takeaway text is 14pt bold (was 12pt).

### Typography, contrast and readability (deck-quality lane L7)

#### Added

- **Top-level `viewing_mode`** (`"present"` default | `"read"`) selecting the
  readability policy, and the **`TEXT_BELOW_READABLE_MIN`** fit finding
  (`action: review`, `fix.kind: reduce_text`, `fix.params: {strategy, role,
  actual_pt, min_pt, viewing_mode}`) emitted for placeholder autofit (generate)
  and shape_grid cells (fit report / preflight). Schema fingerprint updated;
  SchemaVersion bump left to the merge (coordinator instruction).

- **`TITLE_OVERFLOW` fit finding** (`action: shrink_or_split`, `fix.kind: shorten_title`,
  `fix.params: {current_chars, max_chars, font_pt, min_font_pt}`). Emitted by
  `generate` when a title cannot fit its resolved title placeholder at the
  minimum autofit size, measured with the master's inherited title style.

#### Changed

- **Title checks unified on measured fit.** `validate` title diagnostics,
  the fit report and the generate `quality` score now measure titles against the
  resolved title placeholder and inherited title style. `title_wraps` escalates
  to `action: shrink_or_split` with `fix.kind: shorten_title`,
  `fix.params: {current_chars, max_chars, fit_scale_pct}` when the title only
  fits below the comfort size; `TITLE_OVERFLOW` is also emitted by preflight.
  Validate title warnings now carry `fix.kind: shorten_title` (was
  `shrink_text`) with a measured `max_chars`. Quality-score title issues read
  "title (N chars) only fits its title placeholder at P% …" instead of
  "title too long (N chars, max 60)" when the template is known.
- **Default table styling.** Tables without explicit style fields now render an
  `accent1` bold/`lt1` header, right-aligned detected numeric columns, an
  emphasised `Total`/`Sum` row (bold + top rule) and content-driven row heights.
  No schema change; explicit style fields opt out (see `docs/STYLE_DEFAULTS.md`).
- **textfit glyph widths fixed.** textfit built canvas font faces at
  `fontPt*ptToMM` (canvas takes points), under-measuring every string ~2.83x.
  All measured fit (placeholder autofit, title fit, table cell measurement,
  shape_grid capacity budgets) now uses real widths, so `max_chars` budgets,
  `fit_overflow` / `cell_underfilled` density bands and autofit scales are
  roughly 2.8x stricter than before. The viewing-mode policy no longer acts as
  a shrink floor in `textfit.Calculate`.
- Title placeholders that fit by shrinking now carry the reduced size as an
  explicit run `sz` (plus `lnSpc` when line spacing is reduced) with a bare
  `<a:normAutofit/>`, instead of `<a:normAutofit fontScale=…>`.

## 4.59.0 (2026-09-18)

### Changed

- **Render tools return MCP ImageContent (go-slide-creator-cn3h).**
  `render_slide_image`, `render_slide_image_from_json`, and
  `render_deck_thumbnails` now deliver pixels as native MCP `image` content
  blocks (`image/jpeg`, downscaled to max 1280px wide, quality 80) so the client
  model can actually see the slides. `content[0]` is a compact JSON metadata
  block (also `structuredContent`) with **no base64**: `delivery:
  "image_content"`, per-slide `index`, `path` (content-addressed full-resolution
  PNG, always materialized), `width`/`height`, `content_hash`,
  `image_content_index`, `image_mime_type`, `image_width`, `image_height`.
  `render_deck_thumbnails` hoists the deck-wide `source_hash` / `cleanup` to the
  top level. New input `include_base64_json` (bool, default false) restores the
  legacy base64-PNG-in-JSON envelope unchanged; the CLI render subcommands always
  use it.

- **MCP tool profiles (go-slide-creator-vdxa).** `json2pptx mcp` now takes
  `--tools core|all` (env `JSON2PPTX_MCP_TOOLS`), default `core`. The core
  profile's `tools/list` advertises ~21 tools (cap 23, incl. preview_presentation_plan
  and inspect_slide_images) without `outputSchema` (~69KB incl. the compact closed DeckSpec
  schema, vs ~215KB); `all` advertises the full, unchanged catalogue. Every tool
  is still registered, so non-core tools remain callable by name. New
  `get_capabilities().mcp_tools_available[].in_core_profile` boolean. The tool
  NAME set is unchanged, so the schema fingerprint is unchanged.

### Fixed

- **Stale tool counts and CLI flag in docs (go-slide-creator-og5i).** The
  `get_started` / `make_deck` descriptions, SKILL.md, TOOLS.md, and README no
  longer hard-code tool counts ("45-tool", "37-tool", "40+", "51 tools"), and
  SKILL.md's `json2pptx mcp` line uses the real `--output` flag (not the
  non-existent `-output-dir`). `TestSkillDocCLIFlagsExist` now verifies every
  `json2pptx <cmd> --flag` shown in SKILL.md / TOOLS.md / WORKFLOW.md against the
  command's real flag set, and `TestNoHardcodedToolCounts` rejects new counts.

### Changed (value scale)

- **One 0-100 score scale with an explicit basis (go-slide-creator-n1t7).**
  `generate_presentation.quality.score` / `slide_scores[].score` (CLI
  `--json-output` too) and `render_deck_spec.quality_summary.score` move from
  0.0-1.0 to the shared **0-100** integer-valued scale (a former `0.87` is now
  `87`) and gain `basis: "input"`. `score_deck` gains `basis: "structural"`;
  `auto_repair` / `make_deck` gain `score_basis: "structural"`. Basis enum:
  `input` (static input-JSON heuristics) | `structural` (deterministic rules over
  the generated deck, no pixels) | `rendered` (reserved for pixel-derived
  scores). The `generate_presentation` output schema's stale `quality_score`
  definition (overall/variety/coverage/structure) is replaced by the real shape,
  and `render_deck_spec.quality_summary` now references it. `score_deck` and
  `render_deck_spec` descriptions state exactly what each score measured.
  Agents comparing `quality.score` against 0-1 thresholds must rescale.

## 4.58.0 (2026-05-30)

### Added

- **Semantic compiler MCP tools — the compact `DeckSpec` authoring surface.** Six
  new MCP tools expose `internal/semantic` so an agent can author a NEW deck from
  a compact semantic spec instead of the raw `PresentationInput` model. They are
  thin adapters over the same entry points the `json2pptx semantic` CLI uses, so
  the two surfaces cannot drift.
  - `validate_deck_spec` — validate a `DeckSpec` and return the shared
    `FindingEnvelope` (`{schema_version, tool, subcommand, ok, summary, findings[]}`).
  - `compile_deck_spec` — lower a `DeckSpec` to raw `PresentationInput`. Returns a
    **compact** result (`{ok, slide_count, template, diagnostics[]}`) by default;
    pass `include_compiled_json: true` to also receive the full compiled JSON
    under `compiled_json`.
  - `render_deck_spec` — compile and render straight to a `.pptx`. Returns
    `{ok, success, pptx_path, template, slide_count, content_hash, duration_ms,
    quality_summary, warnings[], diagnostics[], explanation_summary}` — render
    findings are mapped back to the semantic source paths the author wrote.
  - `explain_deck_spec` — project the compiler's planned decisions (archetype,
    template, per-slide kind/role/visual_family/density/pattern/layout) and
    deck-rhythm warnings without compiling or rendering.
  - `list_deck_archetypes` — enumerate deck archetypes
    (`{archetype, summary, default_template, executive}`).
  - `list_slide_kinds` — enumerate slide kinds
    (`{kind, summary, required_fields, typical_fields}`).
  - `spec` accepts a JSON object (the `DeckSpec`) or a raw YAML/JSON string. The
    raw tools (`generate_presentation`, `validate_input`, …) remain available; the
    semantic tools are the recommended default for new decks.
  - The `json2pptx semantic` CLI command group now has MCP parity (the
    `validate|compile|render|explain|schema` subcommands map to these tools), so it
    is no longer classified as CLI-only.

## 4.57.0 (2026-05-22)

### Added

- **Requested-vs-actual quality reporting on `auto_repair` and `make_deck`.** Both
  facades now return an always-present **`quality`** object so an agent can tell
  the inspection regime it *asked for* apart from the one that *actually ran* —
  previously `quality_mode` was request-derived and could claim
  `"deterministic+visual_qa"` even when visual QA was skipped (render tools
  unavailable).
  - `quality` = `{requested, actual, inspection_mode?, fallback_reasons[]?}`.
    `requested` is request-derived (`visual_qa.enabled`); `actual` reflects what
    truly ran and degrades to `"deterministic"` when a requested visual-QA phase
    inspected no slide; `inspection_mode` ∈ {`vision`, `heuristic`, `skipped`};
    `fallback_reasons[]` explains any divergence (render tools unavailable, render
    failure, missing-API-key heuristic fallback).
  - **`quality_mode` is now an alias of `quality.actual`** — it reports the regime
    that ACTUALLY ran rather than the one requested. A requested-but-skipped
    visual-QA phase now reports `quality_mode: "deterministic"` (was
    `"deterministic+visual_qa"`). The value stays within the existing enum, so it
    is schema-shape-compatible, but it is now truthful.
  - `quality` is added to both facade output schemas (always required).

### Changed

- **Malformed `visual_qa` now fails fast.** A *present* but malformed `visual_qa`
  argument (a scalar/array instead of an object, or a wrong-typed field) returns
  an `INVALID_PARAMETER` error instead of silently disabling visual QA, so an
  agent that requested pixel/vision inspection is never told it ran deterministic
  checks without warning (REL-007). An **absent** or `null` `visual_qa` block
  still defaults to deterministic with no error.

Backward-compatible for well-formed callers: existing fresh-run calls gain a
populated `quality` block and a now-truthful `quality_mode`. No new tools;
`PresentationInput`/`Fix.Kind` surfaces and the schema fingerprint are
unaffected.

## 4.56.0 (2026-05-22)

### Added

- **Resumable per-pass state on `auto_repair` and `make_deck`.** Both convergence
  facades now return an always-present **`next_state`** block and accept an
  optional **`resume_token`** argument, so an agent can inspect a partial result
  and continue the loop from where it stopped instead of restarting from scratch.
  - `next_state` =
    `{completion, resumable, resume_token, next_action, passes_run, next_pass?, max_passes, artifact_path, remaining_findings[]}`.
    `completion` ∈ {`converged`, `converged_degraded`, `max_passes_exhausted`,
    `no_progress`, `render_incomplete`} classifies how the loop terminated so a
    partial/degraded result is never mistaken for a clean convergence;
    `remaining_findings[]` (capped at 25) echoes the still-open findings.
  - Passing `resume_token` reloads the saved post-repair deck, accumulated
    `trace`, and content provenance from a per-process session (1-hour TTL) and
    continues at `next_pass` with **continuous global pass numbering — completed
    passes are never re-run**. On resume, `presentation` (auto_repair) / `outline`
    (make_deck) are ignored; `gate` and `max_passes`/`max_repair_passes` may be
    overridden; `base_dir`, `visual_qa`, `allow_degraded_scoring`, and
    `output_filename` are inherited. make_deck preserves its `plan` across the
    resume without re-planning. Unknown/expired tokens return
    `RESUME_TOKEN_NOT_FOUND`; cross-tool tokens return `RESUME_TOKEN_MISMATCH`.
  - `next_state` is added to both facade output schemas (always required);
    `resume_token` is added as an input parameter. `presentation` (auto_repair)
    and `outline` (make_deck) are no longer schema-`required` because a resume
    call does not supply them — they remain required for a fresh run and are
    enforced at the handler.

  Backward-compatible: existing fresh-run calls are unchanged (they simply gain a
  populated `next_state`). No new tools; `PresentationInput`/`Fix.Kind` surfaces
  and the schema fingerprint are unaffected.

## 4.55.0 (2026-05-22)

### Added

- **Guarded path-based template inspection on `examine_template`.** The MCP tool
  previously accepted only `template_name` (resolved through the registered/embedded
  template lookup), so an MCP-only agent could not inspect a newly supplied template
  file until it had been installed in the server's template directory — even though
  the CLI `examine-template` accepts any local path. `examine_template` now accepts
  **one of** two mutually-exclusive forms:
  - `template_name` (string) — registered/embedded template, unchanged default form.
  - `template_path` (string) — a local `.pptx` path, resolved against the new
    optional `base_dir` (string; falls back to the server CWD when absent). The
    resolved file must, after `~`/`$ENV` expansion and symlink evaluation, be a
    regular `.pptx` contained within `base_dir`. A path escaping that allowed root
    (a `..` traversal, or an absolute/symlinked path pointing outside) returns a
    clear `INVALID_PATH` forbidden-path diagnostic; a missing file returns
    `FILE_NOT_FOUND`; a non-`.pptx` extension or a directory returns
    `INVALID_PARAMETER`. Supplying both forms returns `AMBIGUOUS_INPUT`; supplying
    neither returns `MISSING_PARAMETER`.
  - `examine_template` is added to the `get_capabilities` `features.base_dir` list.
  - The report shape is unchanged; its findings envelope already folds the
    validate-template metadata diagnostics. The standalone validate-template verdict
    (the boolean `valid` + capabilities roll-up) and the template-check
    `ConformanceReport` (which the CLI merges into `conformance.json`) remain
    CLI-only — the `cli_only_commands` entries for `validate-template` and
    `template-check` in `get_capabilities` now document the path workflow and this
    limitation.

  Backward-compatible: existing `template_name` calls are unchanged. The schema
  fingerprint and tool-name set are unaffected (input params + a capability list
  entry, not new tools or `PresentationInput`/`Fix.Kind` surfaces).

## 4.54.0 (2026-05-22)

### Added

- **`icon.scale` plumbed through the public JSON surface.** Shape-grid icons
  (`cells[].icon` and nested `shape.icon`, plus the polymorphic pattern icon
  slot) now accept an optional `scale` (`0 < scale <= 1`) that shrinks an icon
  overlaid on a shape; `convertGridCell` and `IconRef.Resolve` copy it into
  `shapegrid.IconSpec`, where `iconOverlayBounds` already honored it (out-of-range
  or unset values fall back to the `0.6` overlay default). Backward-compatible:
  decks without `scale` are unchanged. Schema fingerprint and `schema_version`
  are unaffected (the field lives on `IconInput`, which is outside the fingerprint
  surface).

- **Visual-QA inspection failures surface as diagnostics.** A slide whose visual
  inspection *failed* (an API/transport/decode error or malformed model output
  in `mode: "vision"`, a vision deadline, or an undecodable image in
  `mode: "heuristic"`) was stored only in `SlideResult.error` and dropped by the
  finding projection, so a run where every vision call failed looked like a clean
  inspection with zero findings. `inspect_slide_images` now:
  - Projects each failed slide to an **error-severity** finding —
    `RENDER.VISION_INSPECTION_FAILED`, `RENDER.VISION_TIMEOUT`, or
    `RENDER.HEURISTIC_INSPECTION_FAILED` — carrying the failure mode in
    `evidence.source` and the image in `evidence.image_path`. Because it is
    error-severity, `findings.ok` is now `false` whenever inspection failed, even
    if no visual *defects* were returned.
  - Adds top-level **`failed_slide_count`** (integer) and **`inspection_status`**
    (`complete` | `partial` | `failed`) so an agent can distinguish a clean
    inspection from a backend failure without scanning findings. Both are
    required fields.
- **`auto_repair` / `make_deck` `visual_qa` phase records failed inspections.**
  Each `passes[]` entry adds `failed_slide_count` + `inspection_status`, and the
  `visual_qa` block adds `inspection_complete` (false when any pass had inspection
  failures) and a roll-up `failed_slide_count`. A pass whose inspection failed no
  longer counts its zero actionable findings as a clean convergence: it records a
  `notes[]` entry flagging the result as inconclusive.
- New finding codes `VISION_INSPECTION_FAILED` and `HEURISTIC_INSPECTION_FAILED`
  (both resolvable via `describe_finding`). The existing `VISION_TIMEOUT` and the
  `LIBREOFFICE_TIMEOUT` / `IMAGEMAGICK_TIMEOUT` render codes are now classified
  into the `RENDER` namespace in the finding envelope.

## 4.53.0 (2026-05-22)

### Added

- **Unambiguous publishability status on the `make_deck` / `auto_repair`
  facades.** Both facades returned a successful MCP transport response with a
  `path` even when the deck was an exemplar skeleton or had failed the quality
  gate, conflating transport success, artifact existence, gate status,
  validation status, content provenance, and publishability into fields an agent
  had to infer. Agents could therefore ship an exemplar-filled or gate-failed
  deck because the call succeeded and returned a path. Both responses now carry
  explicit machine-readable status fields (all backwards-compatible additions —
  the prior fields are unchanged):
  - **`publishable`** (boolean) — the single authoritative ship-as-is flag.
    `true` only when the gate passed on complete evidence, the artifact is
    structurally valid, **and** content is author-supplied. Equivalent to
    `blocking_reasons` being empty.
  - **`manual_review_required`** (boolean) — affirmative inverse of
    `publishable`.
  - **`blocking_reasons[]`** — every reason the deck is not publishable; a
    superset of `gate_reasons[]` that also folds in incomplete-evidence and
    exemplar-content causes. Present only when `publishable: false`.
  - **`content_status`** (`author_supplied` | `exemplar_skeleton`) +
    **`uses_exemplar_content`** (boolean) — content provenance. `make_deck`
    always reports `exemplar_skeleton` / `true` and is therefore **never**
    `publishable: true`, no matter how cleanly it scores; `auto_repair` always
    reports `author_supplied` / `false`.
  - **`artifact_status`** (`generated` | `generated_invalid`) and
    **`validation_status`** (`passed` | `passed_degraded` | `failed`).
- `get_started` now surfaces the rendered visual-QA / manual-review branch in
  its `brief` and `revise` notes, and the `make_deck` fast path is advertised as
  a draft skeleton (not a publishable deck).
- Docs (`README.md`, `skills/generate-deck/TOOLS.md`,
  `skills/generate-deck/SKILL.md`) no longer describe exemplar-backed
  `make_deck` output as publishable without qualification.

  Response-shape additions only; the `PresentationInput` schema, MCP tool-name
  set, and `Fix.Kind` vocabulary are unchanged, so the schema fingerprint does
  not move. `schema_version` advances to 4.53.0. (bd `go-slide-creator-33oo`.)

## 4.52.0 (2026-05-22)

### Changed

- **Strict output-validation error envelope now emits an *executable* recovery
  hint.** When `generate_presentation` refuses with `output_validation: "strict"`,
  the structured error envelope previously set `next_tool_call.tool =
  "repair_slide"` with an empty `fixes: []` array. `repair_slide` rejects an empty
  `fixes` array, so an agent that followed the hint verbatim got a second
  `INVALID_PARAMETER`-style error instead of a repair. The envelope now:
  - points `next_tool_call` at **`describe_finding`** with
    `args_template.code` set to the first blocking finding's own code when it is
    in the describe vocabulary, otherwise the umbrella `OUTPUT_VALIDATION_ERROR`
    code (the specific `OPC_*`/`OOXML_*` codes are not individually registered) —
    a call that always satisfies the target tool's schema and resolves to real
    remediation steps;
  - adds `repairable` (always `false` here) and `repair_unavailable_reason`,
    explicitly marking that no executable `repair_slide` call is offered because
    output-validation findings carry no auto-derivable fix params;
  - preserves the full `findings[]` context (`code`, `scope`, `source_path`,
    `slide_index`) so the agent constructs the `repair_slide` directive itself.

  This is a response-shape change to an error envelope only; the
  `PresentationInput` schema, MCP tool-name set, and `Fix.Kind` vocabulary are
  unchanged. `schema_version` advances to 4.52.0. (bd `go-slide-creator-gy8j`.)

## 4.51.0 (2026-05-22)

### Added

- **`placeholder_policy` parameter + `unresolved_placeholder` finding.**
  `plan_deck` skeletons carry `__FILL__` tokens for agent-supplied content. They
  remain structurally valid (`__FILL__` is a non-empty string), so previously an
  agent could generate a publishable deck with leftover tokens and get no
  corrective finding. Both `validate_input` and `generate_presentation` now scan
  every user-visible string (placeholder text, bullets, speaker notes, shape_grid
  cell text, table cells, chart/diagram labels, pattern values) for the token via
  the shared `internal/policy/placeholder` scanner:
  - New `placeholder_policy` parameter (`off` | `warn` | `strict`, default
    `warn`) on `generate_presentation` and `validate_input`; CLI `validate` gains
    `--placeholder-policy`. `warn` reports each token with its JSON path while
    keeping `valid: true`; `strict` promotes them to errors that fail validation /
    refuse generation (the publishable/gated mode); `off` skips the scan.
  - New finding code `unresolved_placeholder` (category `POLICY`, `fix.kind:
    replace_placeholder`), documented in `docs/FIT_FINDINGS.md` and the
    describe-finding registry. Preflight (`generate -preflight`) emits it at
    warning severity in its `POLICY` stage.
  - `get_capabilities.features.placeholder_policy` advertises the ladder.

  These are additive input params and a new finding code; they do not change the
  MCP tool-name set, PresentationInput shape, or `Fix.Kind` repair vocabulary, so
  the schema fingerprint is unchanged. `schema_version` advances to 4.51.0 to mark
  the new surface. (bd `go-slide-creator-737h`.)

## 4.50.0 (2026-05-21)

### Added

- **Read-only discovery on `list_templates` / `skill-info` + `side_effects`
  block.** Template discovery generates layout-preview PNG **cache files** as a
  side effect (when LibreOffice + ImageMagick are present), which an agent in
  read-only planning mode may want to avoid. Two additions make this explicit and
  opt-out-able:
  - `read_only` (MCP `list_templates`) / `--no-preview` (CLI `skill-info`) — when
    set, layout-preview generation is skipped entirely so the call writes no cache
    files. `preview_png_path` is then omitted from `layout_summaries[]` / `layouts[]`.
  - `side_effects` response block (both surfaces) —
    `{preview_cache_writes, read_only, preview_cache_dir, disable_with}`. It
    reports whether this call writes (or could write) preview cache files, the
    cache directory the default mode touches, whether read-only mode was active,
    and the surface-specific opt-out (`read_only=true` / `--no-preview`).

  The `list_templates` tool classification now honestly carries `writes_files:
  true` (its default mode produces PNG cache artifacts); `read_only=true`
  suppresses them. These are additive input params / response fields and a
  classification flag — they do not change the MCP tool-name set, PresentationInput
  shape, or Fix.Kind vocabulary, so the schema fingerprint is unchanged;
  `schema_version` advances to 4.50.0 to mark the new surface.
  (bd `go-slide-creator-had3`.)

## 4.49.0 (2026-05-21)

### Added

- **`cli_only_commands` on `get_capabilities`.** The `get_capabilities` response
  (MCP and `json2pptx capabilities`) now carries a `cli_only_commands[]` array —
  `{name, cli_only_reason}` for every dispatchable CLI command that intentionally
  has no MCP tool. This is the reverse of the per-tool `mcp_only_reason` in
  `mcp_tools_available[]`: an agent that wants a capability absent from the MCP
  catalog can discover whether a CLI command covers it and why it was not exposed
  as a tool. Today the list is `preflight`, `validate-template`, `template-check`,
  and `preview-patterns`.

  A reverse parity gate (`TestEveryCLICommandHasMCPParityOrException`) now fails
  when an agent-facing CLI command (parsed from `main.dispatch()`) lacks both an
  MCP counterpart in the `mcpToCLI` table and a documented `CLIOnlyReason`.
  Server-lifecycle (`serve`, `mcp`) and meta (`version`, `help`) commands are
  exempt. Classifications live in `cliCommandClassifications()` and are kept in
  lockstep with the dispatch switch by `TestCLICommandClassificationCoversDispatch`.

  This is an additive response field and does not change the MCP tool-name set,
  PresentationInput shape, or Fix.Kind vocabulary, so the schema fingerprint is
  unchanged; `schema_version` advances to 4.49.0 to mark the new response surface.
  (bd `go-slide-creator-kq3m`.)

## 4.48.0 (2026-05-21)

### Added

- **`fast_path` on `get_started`.** The `get_started` response (MCP and
  `json2pptx get-started`) now leads with a recommended single-call workflow
  facade alongside the existing manual `sequence`:
  - `fast_path: {tool, when_to_call, falls_back_to[]}` — `make_deck` for
    `task=brief`, `auto_repair` for `task=revise`. `falls_back_to[]` echoes the
    manual primitive tool names in the same response's `sequence`, so the facade
    and the controllable path it collapses stay in lockstep.
  - Omitted for `task=validate-only` (pure diagnostics, no facade).
  - The `brief`/`revise` `notes[]` now explain when to use the facade versus the
    manual primitives.

  This routes cold-start agents to the best-deck path (`make_deck`) first while
  keeping the controllable manual workflow one field away. Discovery surfaces —
  `json2pptx help` (MCP-only tools list), the README MCP tool tables (grouped by
  `phase`), and `skills/generate-deck/TOOLS.md` — were brought into agreement with
  the registered tool set and classification metadata in the same change. Drift
  tests now fail when a registered MCP tool is missing from the README or
  TOOLS.md, when an MCP-only tool is missing from `json2pptx help`, or when the
  `get_started` `fast_path` names an unclassified/non-facade tool.

  This is an additive response field and does not change the MCP tool-name set,
  PresentationInput shape, or Fix.Kind vocabulary, so the schema fingerprint is
  unchanged; `schema_version` advances to 4.48.0 to mark the new response surface.
  (bd `go-slide-creator-hec9`.)

## 4.47.0 (2026-05-21)

### Added

- **Tool classification metadata on `get_capabilities`.** Every entry in
  `mcp_tools_available[]` (and the `json2pptx capabilities` CLI) now carries
  structured classification so agents can distinguish composable primitives from
  opinionated workflow facades without parsing tool descriptions:
  - `kind` — `primitive` (composable building block), `workflow_facade`
    (multi-step orchestration — `make_deck`, `auto_repair`), or `diagnostic`
    (read-only discovery / validation / inspection / scoring / recommendation).
    Tools are classed by primary purpose, not side effects.
  - `phase` — the workflow stage: `discovery`, `plan`, `vary`, `render`,
    `repair`, or `settings`.
  - `mutates_state`, `writes_files`, `render_dependency`, `api_key_dependency` —
    side-effect and dependency flags (default-mode behaviour).
  - `cli_counterpart` — the closest CLI subcommand; `mcp_only_reason` — why a
    tool has no 1:1 CLI command.
  - `primitive_alternatives` — for a `workflow_facade` (and batch convenience
    tools), the lower-level primitives an agent can drive by hand instead.

  These are additive response fields and do not change the MCP tool-name set,
  PresentationInput shape, or Fix.Kind vocabulary, so the schema fingerprint is
  unchanged; `schema_version` advances to 4.47.0 to mark the new response
  surface. Advertised as `features.feature_versions.tool_classification`.

## 4.46.0 (2026-05-21)

### Added

- **`apply_deck_patch` MCP tool.** A pure deck-JSON transform primitive. Accepts
  the full deck plus an ordered `ops[]` list of bounded structural operations and
  returns the patched deck plus validation/preflight findings. It never writes
  files, renders, or mutates server state — it is a primitive, not a workflow
  facade.
  - Operations: `insert_slide` (`index?`, `slide`), `remove_slide` (`index`),
    `replace_slide` (`index`, `slide`), `move_slide` (`from`, `to`),
    `duplicate_slide` (`index`, `to?`), and `replace_field` (`path`, `value`) —
    where `path` is an RFC 6901 JSON Pointer that must already exist (replace
    semantics, never create).
  - The patch is **atomic**: any invalid operation (index out of range, unknown
    op, missing field, JSON Pointer path that does not exist) or a change that
    produces a deck which no longer parses is rejected with a structured error
    envelope and no `patched_deck` is returned.
  - Response shape: `{patched_deck, applied_ops[], findings}` where `findings` is
    the shared [FindingEnvelope](AGENT_DIAGNOSTICS.md) (branch on `findings.ok`).
  - The deck round-trips through a generic JSON tree (numbers preserved), so
    fields the tool does not model survive the patch unchanged.

  Adding a tool changes the MCP tool-name set, so `schema_version` advances to
  `4.46.0` and the schema fingerprint advances to `968385126256b966`. (bd
  `go-slide-creator-wnx3`.)

## 4.45.0 (2026-05-21)

### Added

- **Template-aware `plan_deck`.** The tool gains an optional `template` input
  (a template name; `--template` on the CLI), reusing the same shared support
  helper (`generator.NewTemplateSupportContext` / `Support`) that powers
  template-aware `recommend_visual`. When supplied:
  - Every planned slide carries an additive `template_support` object —
    `{status, reasons[], required_layout}` — for its recommended pattern, and
    every `alternatives[]` entry carries the same object for its candidate
    pattern. `status` is `"supported"` / `"risky"` / `"unsupported"` with the
    same meaning as in `recommend_visual`. Because both tools call the same
    helper, plan_deck and recommend_visual agree for identical template
    constraints (a pattern's status is the same in both).
  - A recommended pattern the template cannot host (`unsupported`) is **swapped**
    for the first feasible (`supported`/`risky`) alternative for that slot, so the
    plan never assigns an impossible pattern when a supported one exists. The
    swapped slide's `rationale` records the substitution.
  - The response echoes the vetted template name in a new top-level `template`
    field.

  Without `template`, slides carry no `template_support` and `template` is
  omitted (template-agnostic plan, unchanged behavior). `make_deck` continues to
  plan template-agnostically (it builds slides from pattern exemplars and never
  surfaces `template_support`). `get_capabilities().features.feature_versions`
  gains `template_aware_plan: "4.45.0"`. (bd `go-slide-creator-452l`.)

## 4.44.0 (2026-05-21)

### Added

- **Template-aware `recommend_visual`.** The tool gains an optional `template`
  input (a template name; `--template` on the CLI). When supplied, every
  returned candidate carries an additive `template_support` object —
  `{status, reasons[], required_layout}` — reporting how well that candidate fits
  the named template:
  - `status` — `"supported"` (the template natively covers the needed
    layout/capability), `"risky"` (producible only via a synthesised/derived
    layout, or close to a body-capacity / content-zone limit), or
    `"unsupported"` (requires an absent canonical/derivable layout).
  - `reasons[]` — why the status applies (which layouts cover it, what is
    synthesised, which capacity/content-zone constraint bites, or what is
    missing).
  - `required_layout` — the canonical layout or derivable capability the
    candidate needs (`"Title Slide"`, `"Two Content"`, `"full-image"`,
    `"grid base"`, …); omitted when there is no specific layout requirement.

  The support assessment is grounded in the template's canonical layouts,
  derivable-layout analysis, font-aware placeholder capacities, and palette
  metadata (`data_palette`). Candidates the template cannot host (or that are
  risky) are **demoted** in the ranking so the top candidate is feasible whenever
  any feasible option exists; the displayed `score` is left untouched. Without
  `template`, candidates carry no `template_support` (template-agnostic ranking,
  unchanged). `get_capabilities().features.feature_versions` gains
  `template_aware_recommend: "4.44.0"`. The shared support helper
  (`generator.NewTemplateSupportContext` / `AnnotateTemplateSupport`) is reused
  by `plan_deck`. Existing callers that omit `template` see no behavior change.
  (bd `go-slide-creator-q5dx`.)

## 4.43.0 (2026-05-21)

### Added

- **Opt-in `visual_qa` mode for `auto_repair` and `make_deck`.** The default
  convergence loop is now truth-labeled `quality_mode: "deterministic"` — it
  scores the deck from static + render-fit findings only and never inspects a
  rendered pixel (no rendering, no API key). Both tools gain an optional
  `visual_qa` object — `{enabled, model?, audit_palette?, max_passes?, density?}`
  — that, when `enabled: true`, runs the agent-grade visual refinement loop
  AFTER the deterministic loop: render thumbnails → `inspect_slide_images` → map
  visual findings to `propose_repairs` → apply → re-render, plus an optional
  deterministic palette ΔE audit (`audit_palette`). The response is labeled
  `quality_mode: "deterministic+visual_qa"`.

  Both responses gain two additive fields:
  - `quality_mode` — `"deterministic"` (default) or `"deterministic+visual_qa"`.
    Always present.
  - `visual_qa` — present only when the mode was requested. Carries
    `{requested, inspection_mode, model, requirements, passes[], palette_audit?,
    notes[]}`. `requirements` reports the API-key env var + presence, default
    model, render dependencies + availability, and a cost note. Each
    `passes[]` entry records `{pass, inspection_mode, thumbnail_paths[],
    visual_findings[], proposed_repairs[], repairs_applied[]}`. Any repairs the
    phase applies are also reflected in `final_presentation`.

  The mode degrades transparently: when libreoffice/magick are missing the phase
  is `inspection_mode: "skipped"` with an explanatory note; when
  `ANTHROPIC_API_KEY` is unset it falls back to the pure-Go heuristic inspector
  (`inspection_mode: "heuristic"`, advisory P3 findings) instead of erroring.
  Only P0/P1 visual findings drive automatic repairs. `get_capabilities` gains a
  `features.quality_modes` block advertising the default mode, the mode list, and
  the opt-in. Existing deterministic-only callers see no behavior change.
  (bd `go-slide-creator-g0ch`.)

## 4.42.0 (2026-05-21)

### Added

- **Collision-free, content-addressed render artifacts.** When a rendered image
  exceeds the inline cap (~200KB), `render_slide_image`, `render_deck_thumbnails`,
  and `render_slide_image_from_json` (incl. `overlay=true`) previously returned a
  mutable path keyed only by slide index (`/tmp/json2pptx-slide-N.png`,
  `/tmp/json2pptx-thumb-N.png`), so a later render of a *different* deck at the
  same index silently overwrote it. The `path` is now content-addressed: the
  filename embeds the PNG's SHA-256 (`<render-cache>/artifacts/slide-<hash>.png`),
  so two decks at the same slide index never collide, and a path is only reused
  when the bytes are byte-identical.

  Each `SlideImage` in these responses gains three additive fields:
  - `content_hash` — SHA-256 of the rendered PNG bytes (stable identity
    regardless of inline-vs-path delivery; populated for both).
  - `source_hash` — identity of the upstream artifact (PPTX file content hash, or
    the caller-supplied cache key for keyed/from-JSON renders).
  - `cleanup` — lifetime/cleanup semantics of the on-disk artifact; set only when
    `path` is returned, empty for inline `png_base64`.

  Artifacts live under the render cache directory and are cleared together by
  cache invalidation or OS temp cleanup. Existing fields are unchanged; agents
  that read only `png_base64`/`path` keep working. (bd `go-slide-creator-3cjg`.)

## 4.41.0 (2026-05-21)

### Added

- **`examine_template` MCP tool.** The reusable template-examination service
  behind the `json2pptx examine-template` CLI subcommand is now also an MCP
  tool. Given a `template_name` (required) and optional `strict` (bool), it
  returns the full `examine.Report` inline as structured content — the same
  report.json shape the CLI writes: `template`, `sha256`, `aspect_ratio`,
  `slide` (dimensions in EMU + inches), `theme` (name, fonts, scheme→hex
  colors), `masters[]`, `canonical_coverage` (the four content-bearing layout
  families, each `{family, present, layouts[]}`), `derivable_layouts[]`, and
  `layouts[]` (per-layout canonical type/family + confidence, asset_base,
  xml_path, derived content_zone, and placeholders[] with role, font-aware
  `font_pt` + `max_chars`, exact bounds in EMU + inches, and z-order), plus a
  findings envelope folding every diagnostic — including
  `TPL.LAYOUT.MISSING_ROLE` for an absent canonical family.

  Unlike the CLI, MCP mode is side-effect-free: it never writes an artifact
  directory and exposes no out param for asset materialisation. Agents that
  need the rendered SVG/PNG artifact tree shell out to the CLI subcommand;
  agents that only need the capability facts read them straight off this
  response. Both surfaces call the shared `examine.Examine` core, so the report
  is identical for the same template and options.

## 4.40.0 (2026-05-21)

### Added

- **`audit_palette` MCP tool.** The deterministic palette-diff audit that
  previously shipped only as the `json2pptx audit-palette` CLI subcommand is now
  also an MCP tool. It renders a PPTX to PNG (via libreoffice + pdftoppm) and
  reports the CIE76 ΔE between every embedded chart/picture region and every
  native solid-filled shape region per slide — catching silent palette drift the
  vision-QA agent cannot see.

  Both surfaces call the shared `auditPalettePPTX` core, so the report is
  identical for the same PPTX and options. Input: `pptx_path` (required;
  validated with the same traversal/extension rules as `read_presentation`),
  plus optional `max_delta_e` (default 5.0), `chroma_min` (default 25), and
  `density` (default 150). Unlike the CLI, the MCP tool exposes no
  output/keep/tmp parameters: render artifacts are written only to an
  auto-removed OS temp directory, so the tool never writes to an agent-controlled
  path.

  Response shape: the full audit report (`pptx`, `slide_count`, `violations`,
  per-slide pic/shape regions and `(pic, shape)` pairs with `delta_e` + `pass`)
  promoted to the top level, plus a `findings` `FindingEnvelope` where each pair
  that exceeds `max_delta_e` becomes one `RENDER.palette_drift` error finding.
  The tool appears in `get_capabilities` (`mcp_tools_available`, `tool_list`)
  with `added_in: "4.40.0"`. (bd `go-slide-creator-a5nv`.)

## 4.39.0 (2026-05-21)

### Added

- **`final_presentation` field on `auto_repair` and `make_deck` responses.**
  Both tools now return the full deck JSON produced after the convergence loop,
  alongside the existing PPTX `path` and `trace[]`. `auto_repair` returns it on
  every successful run (including zero-repair runs, where it equals the resolved
  input); `make_deck` returns the deck it planned, expanded, and repaired.

  The value is the same shape as `generate_presentation`'s `presentation`
  input, so an agent can feed it straight back into `validate_input`,
  `generate_presentation`, or `repair_slide` to keep editing, diffing,
  patching, and re-running quality checks without reconstructing state from the
  trace. The JSON reflects every repair applied during the loop plus the
  up-front asset-path and canonical-layout resolution.

  Output schemas (`outputSchemaAutoRepair`, `outputSchemaMakeDeck`) add
  `final_presentation` to their `properties` and `required` lists. Both PPTX
  outputs and all prior trace/plan/gate fields are preserved. (bd
  `go-slide-creator-5k9k`.)

## 4.38.0 (2026-05-21)

### Added

- **`base_dir` parameter on `score_deck`, `auto_repair`, and `make_deck`.**
  The best-deck MCP tools now resolve relative local-asset paths
  (`image_value.path`, `background.image`, shape-grid `image`/`icon` paths)
  through the same `resolveBaseDir` + `resolveLocalAssetPaths` helpers that
  back `generate_presentation` and `validate_input`. Previously these tools
  ignored `base_dir`, so a deck that referenced a relative asset scored or
  repaired differently (or failed) depending on the server's process CWD.

  Contract is identical to `generate_presentation`: `base_dir` must be an
  absolute path to an existing directory; a relative, missing, or
  non-directory value is rejected with `INVALID_PARAMETER` (`path:
  "base_dir"`) before any per-asset finding; when omitted the server falls
  back to its process CWD (legacy, non-portable). A missing relative asset
  short-circuits with one structured finding per surface
  (`BACKGROUND_IMAGE_PATH`, `IMAGE_PATH`, `ICON_NOT_FOUND`, …).

  `score_deck` resolves before its render+score pass; `auto_repair` and
  `make_deck` resolve once before the convergence loop (paths are rewritten
  to absolute form in place, so every repair pass embeds the same assets).
  `get_capabilities().features.base_dir` now lists all seven tools that
  honour the parameter. (bd `go-slide-creator-5p6e`.)

## 4.37.0 (2026-05-21)

### Changed

- **Direct-label rendering for small-multiseries bar / line / area charts.**
  When a `bar_chart`, `line_chart`, `grouped_bar_chart`, or `area_chart` has
  between `tokens.ChartLegendMinSeries` (2) and
  `tokens.ChartDirectLabelMaxSeries` (4) series, the renderer now suppresses
  the legend and draws inline series labels at the rightmost data point
  (line/area) or above each series's last bar (bar). Above the threshold
  the legend wins because direct labels would collide. Single-series
  charts are unaffected (the legend was already suppressed).

  Existing override:

  - Set `chart_value.style.show_legend = true` to force the legend back on
    even inside the direct-label window. The field was previously a no-op;
    explicit `true` now means "render the legend regardless of series
    count". Omitting the field, or setting `false`, keeps the new default.

  Stacked variants (`stacked_bar_chart`, `stacked_area_chart`) and other
  chart types (`pie`, `donut`, `scatter`, `bubble`, `radar`, `waterfall`,
  `funnel`, `gauge`, `treemap`) keep the previous legend gating. svggen
  mirrors the token thresholds as `svggen.MinLegendSeriesCount` and
  `svggen.MaxDirectLabelSeriesCount`; the parity test
  `TestChartStyleDefaults_Parity_DirectLabelThreshold` in
  `internal/tokens/chart_style_test.go` enforces alignment.
  (bd `go-slide-creator-8ho6`.)

## 4.36.0 (2026-05-21)

### Added

- **`chart_style` block on `ChartSpec` and `DiagramSpec`.** Per-slide
  overrides for the executive chart-style tokens centralised in
  `internal/tokens` (e.g. `ChartHideVerticalGridlines`,
  `ChartLegendMinSeries`). Each field is a `*bool` so an absent override is
  distinguishable from an explicit `false`. Shipping with:
  - `show_vertical_gridlines` — opt back into vertical gridlines on
    Cartesian charts (default off).
  - `show_single_series_legend` — opt back into the legend for a chart with
    one series (default suppressed).

  Example:

  ```json
  {
    "type": "chart",
    "chart_value": {
      "type": "bar",
      "data": {"Q1": 12, "Q2": 18},
      "chart_style": {
        "show_vertical_gridlines": true,
        "show_single_series_legend": true
      }
    }
  }
  ```

  The override is forwarded through `diagramSpecToSVGGen` into
  `svggen.StyleSpec.ChartStyle`; svggen's chart factories copy the values
  onto `ChartConfig.ShowVerticalGrid` / `ChartConfig.ForceLegendSingleSeries`
  and the Cartesian Draw methods honour them. Token defaults stay aligned
  with `internal/tokens.Chart*` so omitting `chart_style` produces
  byte-identical output to prior versions. (bd `go-slide-creator-8a9l`.)

## 4.35.0 (2026-05-20)

### Added

- **`make_deck` MCP tool.** Cold-start facade: one call from an outline to a
  validated PPTX. Internally chains `plan_deck → expand patterns with exemplar
  content → auto_repair` (generate → inspect → repair) until the quality gate
  passes or `max_repair_passes` (default 3, clamped to [1, 10]) is exhausted.
  Replaces the manual cold-start path through 37 individual tools with a
  single call. Inputs: `outline` (required brief), `template` (default
  `midnight-blue`), `style_hints` (optional `slide_budget`, `audience`,
  `accent_strategy`, `must_include`), `gate` (same vocabulary as
  `auto_repair.gate`), and `output_filename`. Response shape:
  `{path, final_score, gate_passed, passes, trace[], gate_reasons[], plan}`
  where `plan.slides[]` exposes the per-slide pattern + role + title so
  follow-up `repair_slide` calls can target specific positions without
  re-planning. Reuses the `auto_repair` convergence-loop core, which has been
  refactored to a shared `runAutoRepairLoop` helper; `auto_repair` callers
  see no behavior change. The shared loop now also calls
  `resolveCanonicalLayoutIDs` on input slides so callers can ship portable
  canonical names (`title`, `blank`, `section`, `closing`) instead of
  template-specific `slideLayoutN` IDs. (bd `go-slide-creator-oji3`.)

## 4.34.0 (2026-05-20)

### Added

- **`auto_repair` MCP tool.** Server-side convergence loop that replaces the
  hand-coded `generate_presentation → score_deck → propose_repairs →
  repair_slides_batch → generate_presentation` chain. Accepts the same
  `presentation` payload as `repair_slide` plus an optional `gate` block
  (`min_score`, `max_p0_findings`, `max_p1_findings`,
  `require_takeaway_on_charts`) and `max_passes` (default 3, clamped to
  [1, 10]). Each pass renders the deck, collects static + render-time fit
  findings, scores deterministically, and applies the top-ranked
  `propose_repairs` directive per affected slide. Stops as soon as the gate is
  satisfied or `max_passes` is exhausted; the final PPTX is written either
  way. Response shape:
  `{path, final_score, gate_passed, passes, trace[], gate_reasons[]}` where
  `trace[i] = {pass, score, findings_count, repairs_applied[]}` records score
  progression. `gate_reasons` is omitted on success and lists every unmet
  criterion on failure so the agent can decide whether to relax the gate or
  escalate. The tool reuses `repair_slide`'s `Fix.Kind` vocabulary verbatim;
  the loop adapter translates BODY_TOO_LONG-style `max_words` params into
  `max_items`/`max_length` based on the actual slide content so the canned
  fit-finding fixes drive real repairs. (bd `go-slide-creator-p7j4`.)

## 4.33.0 (2026-05-20)

### Added

- **`repair_slides_batch` MCP tool.** Atomic multi-slide repair in a single
  call. Accepts the same `presentation` payload as `repair_slide` plus an
  ordered `fixes[]` array where each directive carries its own `slide_index`
  alongside the existing `{kind, params}` shape. Fixes execute in order
  through the same `applyRepairFix` engine, so the per-kind vocabulary is
  identical to `repair_slide`; a failed fix is reported with
  `applied: false` and does not abort the batch. Returns the patched deck,
  one outcome per directive (including the targeted `slide_index`), and a
  fresh deck-wide fit report after every fix has been applied. Halves
  round-trip latency on multi-slide repair plans typically produced by
  `propose_repairs`. (bd `go-slide-creator-5zmk`.)

## 4.32.0 (2026-05-20)

### Added

- **Strict XML safety check for remote SVGs.** `ResolveSVG` now parses
  downloaded bytes with `encoding/xml` (Strict, Entity=nil) before they reach
  the cache. The previous "starts with `<svg` or `<?xml`" prefix check is
  replaced with three structured codes: `SVG_INVALID_ROOT` (well-formed XML
  whose root is not `<svg>`), `SVG_UNSAFE_XML` (any `<!DOCTYPE …>` or
  `<!ENTITY …>` declaration — the carriers for XXE / billion-laughs /
  external-entity expansion), and `SVG_PARSE_ERROR` (malformed XML, empty
  payload, or content that does not start with `<`). Diagnostics emitted via
  `urlFetchDiagnostic` propagate the specific SVG code instead of the
  generic `URL_FETCH_FAILED` when the failure is a content-validation
  failure rather than a transport error. (bd `go-slide-creator-9vl8`.)
- **`preview_icon` MCP tool (CLI: `json2pptx preview-icon`).** Renders a single
  `IconInput` (bundled name, custom `.svg` path, HTTPS URL, or inline `svg_data`)
  to SVG bytes plus a base64 PNG without building a full deck. Lets agents
  verify an icon spec — including a custom-SVG path or a recolored bundled
  icon — before committing it to a slide, instead of round-tripping through
  `generate_presentation` + `render_slide_image`. Response carries `svg_data`,
  `png_base64`, `alt`, `source_kind` (`bundled` / `path` / `url` / `inline`),
  and `qualified_name` for bundled icons. The `fill` override is honored for
  bundled, path, and URL sources; for inline `svg_data` it is ignored with a
  warning (the agent supplies pre-styled markup). Path-based calls honor
  `base_dir` for relative path resolution. Failure codes:
  `ICON_BUNDLED_NAME_UNKNOWN` (with suggestions), `ICON_NOT_FOUND`,
  `ICON_PATH_EXT_INVALID`, `URL_FETCH_FAILED`, `INVALID_PARAMETER`. (bd
  `go-slide-creator-33el`.)

## 4.31.0 (2026-05-20)

### Changed

- **Numeric table column headers right-align by default.** When a column declares
  `column_types` of `number`, `currency`, `percent`, or `delta`, the header cell
  now paragraph-aligns right to match the data cells underneath. Previously the
  header inherited the default left alignment, producing the "Revenue" header
  drifting over a column of right-aligned dollar figures — a consulting-table
  anti-pattern. Headers follow the same `column_types`-wins-over-
  `column_alignments` precedence already used by data cells. Centralised in
  `internal/tokens.TableNumericHeaderAlignRight` per executive chart-style
  defaults (bd `go-slide-creator-bla5`).
- **Chart SVGs now render with tabular figures.** Every chart SVG emitted by
  `svggen` includes a top-level `text{font-variant-numeric:tabular-nums;}` rule
  so columns of numeric tick labels and value labels line up vertically.
  Non-numeric text is unaffected (the CSS property only swaps digit glyphs).
  Renderers without tabular figure support (or fonts that lack them) fall back
  to proportional digits silently. Centralised in
  `internal/tokens.ChartTickLabelTabularNums`; the parity test in
  `internal/tokens/chart_style_test.go` asserts the rule survives in rendered
  output.

## 4.30.0 (2026-05-20)

### Added

- **`describe_finding` MCP tool** — given a single finding code, returns
  `{code, summary, severity, when_emitted, remediation_steps[], example_before,
  example_after, related_codes[]}` so agents can resolve any unfamiliar finding
  code in one extra tool call without scanning `docs/FIT_FINDINGS.md` or the
  SKILL.md tables. Backed by a single `patterns.FindingMeta` registry whose
  coverage of `AllFitFindingCodes()` is enforced by
  `TestFindingMetaCoversAllSentinelCodes` — new sentinel codes added to
  `internal/patterns/errors.go` without a metadata entry fail the build.
  Unknown codes return a structured error whose `fix.params.allowed` enumerates
  the known vocabulary so the agent can self-correct without a second tool call.

## 4.29.0 (2026-05-20)

### Changed

- **`output_validation` defaults to `strict`** on both `generate_presentation`
  (MCP) and `json2pptx generate` (CLI; `--output-validation`). Every successful
  generate response now implies a clean OPC + OOXML pass. Override with
  `output_validation: "warn"` or `"off"` only when intentionally skipping the
  zero-needs-repair guarantee. Existing examples/*.json continue to generate
  cleanly under the new default.

### Added

- **`next_tool_call` on strict output-validation error envelopes** — when
  `generate_presentation` refuses with `output_validation: "strict"`, the
  structured error envelope now carries `next_tool_call.tool = "repair_slide"`
  and `args_template.slide_index` populated when all blocking findings pin to
  one source slide (otherwise `-1`). The `fixes` array is empty because
  output-validation codes don't share a canonical fix kind; agents inspect each
  finding's `code` and `scope` to choose the right `repair_slide` directive.

## 4.28.0 (2026-05-19)

### Fixed

- **MCP handlers now expand `structure` payloads** — `generate_presentation`,
  `validate_input`, `preview_presentation_plan`, and `score_deck` previously
  rejected structure-only payloads at the `len(slides) == 0` boundary check
  because they never ran the CLI's expansion step. They now apply
  `structure → flat slides` immediately after `applyDefaults` /
  `resolveInputNamedSettings`, exactly matching CLI behavior.
- **`score_deck` no longer silently downgrades `mode:"with_heuristics"`** —
  previously the handler accepted `with_heuristics`, ran the deterministic
  path anyway, and stamped `mode_used:"deterministic"` on the response, which
  let agents believe a stronger gate had run. The handler now returns
  `IsError=true` with diagnostic code `UNSUPPORTED_MODE` and a `next_tool_call`
  pointing at `inspect_slide_images` (the canonical vision-based QA tool).
  Unrecognized mode values also return `UNSUPPORTED_MODE`. Agents that want
  vision-based visual QA must call `inspect_slide_images` directly on
  rendered thumbnails.

### Added

- **`STRUCTURE_AND_SLIDES`** boundary diagnostic (severity error, path
  `structure`) — emitted when a payload sets both `structure` and top-level
  `slides`. Includes `fix.kind = "remove_field"` with `params.field = "slides"`.
- **`INVALID_STRUCTURE`** boundary diagnostic (severity error, path
  `structure`) — emitted when `expandStructure` fails (empty sections,
  missing section title, section with no slides, etc.). Includes
  `fix.kind = "fix_structure"` with the underlying error message in
  `params.error`.

## 4.27.0 (2026-05-19)

### Added

- **`plan_deck` per-slide skeleton + suggested-pattern triplet** — every
  `slides[]` entry in the `plan_deck` response now carries three new fields:
  `suggested_pattern` (first-choice pattern, currently identical to
  `recommended_pattern`), `suggested_pattern_fallback` (second choice drawn
  from `alternatives[0]`, omitted when no alternative exists), and
  `skeleton` (a partial `SlideInput` JSON object with the sentinel string
  `__FILL__` substituted for every agent-supplied text leaf).

  Numeric and boolean leaves inside `skeleton.pattern.values` are preserved
  so structural defaults (grid dimensions, flags) survive the round-trip.
  The skeleton always carries `layout_id`, a single `title` content entry,
  and a `pattern` envelope (`name` + `values`). `__FILL__` is a non-empty
  string, so the skeleton validates as-is with `validate_input` without
  requiring a special flag. Agents copy the skeleton and replace tokens
  rather than re-deriving slide structure from the prose `content_seed`,
  which was the primary source of pattern mis-selection errors observed in
  practice.

  `skeleton` is omitted when the recommended pattern does not implement
  `patterns.Exemplar` (those patterns fall back to the longer
  `show_pattern` → populate-values path documented in
  `docs/api/plan_deck.md`).

## 4.26.0 (2026-05-19)

### Added

- **`slide.takeaway`** — first-class slide field for the "so what" headline.
  Renders as bold dark-gray (12pt) text in the lower band of the slide,
  above the source-note row. Accepted by both `SlideInput` (typed JSON
  path) and the legacy `JSONSlide` shape. Propagates through
  `generator.SlideSpec.Takeaway`, the singlepass render context, and the
  output writer so it survives a `repair_slide` round-trip via
  `cloneSlideForRepair`.
- **`takeaway_missing` finding code** (`patterns.ErrCodeTakeawayMissing`,
  sentinel `patterns.ErrTakeawayMissing`) — emitted by `validate_input`
  and the CLI dry-run with severity `warning`, action `review`, when a
  slide carries chart or matrix content but leaves `takeaway` empty.
  "Chart or matrix content" means a `chart` content item, a `diagram`
  whose `diagram_value.type` is chart-shaped (bar/line/area/scatter/etc.),
  or a pattern whose `name` starts with `matrix-`. Documented in
  `docs/FIT_FINDINGS.md`.

## 4.25.0 (2026-05-19)

### Added

- **Canonical icon identifiers in `list_icons` / `icons list --json`** — each
  `sets[]` entry now also returns an `icons` array of
  `{name, qualified_name}` objects. `qualified_name` is always in
  `"<set>:<name>"` form (e.g. `"filled:chart-pie"`, `"outline:chart-pie"`)
  and is the canonical authoring token to drop directly into `icon.name`.
  This removes the inference burden agents previously carried for filled
  icons, where bare names resolved to the outline set. The legacy
  `sets[].names` bare-name array is unchanged and remains supported. CLI
  table output (`json2pptx icons list`) now prints qualified identifiers.

## 4.24.0 (2026-05-19)

### Added

- **`propose_repairs` MCP tool** — translates structured findings into a
  ranked list of `repair_slide` fix directives without mutating the deck.
  Accepts both fit-finding shapes (`{path, code, action, fix:{kind,params}}`)
  and visual QA finding shapes (`{slide_index, category, severity,
  suggested_fixes?}`); mixed input is supported. The tool resolves each
  finding to a target slide, selects candidate fix kinds (preferring
  `finding.fix` > `finding.suggested_fixes` > `visualqa` category mapping),
  and returns `{slides: [{slide_index, finding_count, directives, batch_tool_call}],
  unmapped, summary}`.

  Each directive carries `{kind, params, rank, source:{type, code|category,
  severity, action, path, message}, tool_call}` — the `tool_call` is a
  ready-to-invoke `repair_slide` payload, and each per-slide `batch_tool_call`
  bundles all directives for that slide into a single `repair_slide`
  invocation. Directives are sorted by action rank
  (`refuse > shrink_or_split > review > info`) and severity (`error|P0 >
  warning|P1 > info|P2 > P3`). Findings with no repair mapping
  (`image_quality`, `aspect_ratio`, `border_style`, or fit-finding kinds
  outside the `repair_slide` vocabulary like `adopt_pattern`) appear under
  `unmapped[]` with a stable `reason` code.

  MCP-only — CLI users translate findings to fixes manually and call
  `json2pptx repair`.

## 4.23.0 (2026-05-19)

### Changed

- **`svggen-mcp` diagnostic codes normalized to SCREAMING_SNAKE_CASE.**
  `render_diagram` and `validate_diagram` previously emitted lowercase_snake
  codes (`required`, `invalid_type`, `invalid_value`, `unknown_diagram_type`,
  `render_failed`, `parse_failed`, …). They now emit the SCREAMING_SNAKE
  equivalents (`REQUIRED`, `INVALID_TYPE`, `INVALID_VALUE`,
  `UNKNOWN_DIAGRAM_TYPE`, `RENDER_FAILED`, `PARSE_FAILED`, …) so an agent
  branching on `diagnostic.code` can share string-equality dispatch across
  `json2pptx-mcp` (which has always emitted SCREAMING_SNAKE — `MISSING_PARAMETER`,
  `INVALID_JSON`, `TEMPLATE_NOT_FOUND`, `UNKNOWN_PATTERN`, …) and `svggen-mcp`.

  `get_capabilities.deprecations` carries the legacy → canonical mapping as
  entries shaped `{path: "diagnostic.code:<legacy>", replacement: "<CANONICAL>"}`,
  so agents that branched on the old casing can look up the new code without a
  doc round-trip during the deprecation window.

## 4.22.0 (2026-05-19)

### Added

- **Pagination on `list_templates`, `list_patterns`, `list_icons`** — all
  three discovery tools now accept optional `cursor` (opaque continuation
  token) and `page_size` (default 50, clamped to [1, 200]). Responses
  always echo `total_count` and `page_size`; `next_cursor` is present
  only when more entries remain. Invalid cursors / page_size values
  surface as structured `INVALID_PARAMETER` errors.

  `list_templates` is backward compatible: the new fields are added
  alongside the existing top-level wrapper (`tool`, `templates`,
  `supported_types`, `input_formats`, `output_formats`).

  `list_patterns` and `list_icons` previously returned bare JSON arrays;
  responses are now wrapped envelopes:

  - `list_patterns`: `{groups: [...], total_count, page_size, next_cursor?}`.
    Categories are rebuilt per page in the canonical order
    (`data-display`, `narrative`, `structural`, `hero`); a category only
    appears on a page when it has at least one pattern in that slice.
  - `list_icons`: `{sets: [...], total_count, page_size, next_cursor?}`.
    Each per-set `count` reflects names on the current page; use
    `total_count` for the post-filter corpus total. The optional `set`
    and `search` arguments are honored before pagination.

  Agents that previously parsed the bare-array shape from `list_patterns`
  / `list_icons` must switch to the wrapped envelope.

## 4.21.0 (2026-05-19)

### Added

- **`overlay` parameter on `render_slide_image_from_json` / `--overlay`
  on `render-slide-from-json`** — when true, composites a diagnostic
  overlay on top of the rendered PNG: `shape_grid` cell rectangles
  (labelled `r,c`), density-band tints driven by the most severe attached
  fit finding (`info`=blue, `review`=amber, `shrink_or_split`=orange,
  `refuse`=red, semi-transparent), and per-cell severity badges
  (`INF`/`REV`/`SHR`/`REF`). Off-cell findings stack as small badges in
  the top-right corner.

  The base LibreOffice raster is still produced and cached as before;
  the overlay is composited on top per call (cheap given the cached
  base). Slides with no cells and no findings render without the overlay
  step. Large composites (>200 KB) get written to a stable on-disk path
  prefixed `json2pptx-slide-overlay-<key>.png`; smaller results return
  inline as `png_base64`. Errors during overlay generation surface as
  `OVERLAY_FAILED`.

  Use case: agents iterating on a single slide's design can *see*
  the diagnostic visually instead of cross-referencing finding JSON
  pointers against the raster.

## 4.20.0 (2026-05-19)

### Added

- **`preview_slide_wireframe` MCP tool / `preview-wireframe` CLI
  subcommand** — render an annotated wireframe of one slide's resolved
  plan as SVG and/or base64 PNG, without LibreOffice or ImageMagick.
  Reuses the same plan resolver as `preview_presentation_plan` and
  renders in-process via `svggen`.

  Wireframe shows: the slide frame, layout placeholders (dashed blue),
  `shape_grid` cells (labelled with row/col/kind/dimensions), occupancy
  %, per-cell fit-finding badges (severity-coded `REF`/`SHR`/`REV`/
  `INF`), and a footer strip for off-cell findings.

  Inputs mirror `preview_presentation_plan` (`presentation` JSON) plus
  required `slide_index` (0-based) and optional `format` ∈
  {`svg`, `png`, `both`} (default `both`) and `width_px` (default 960,
  clamped 320..2400).

  Response: `{index, svg, png_base64, width, height, cell_count,
  placeholder_count, finding_count, layout_id, layout_name, slide_type,
  warnings, errors}`.

  Use case: fast visual sanity-checks before paying for a full
  `generate_presentation` + `render_slide_image` round-trip. Pure-Go, no
  shell-outs.

## 4.19.0 (2026-05-19)

### Added

- **`render_slide_image_from_json` MCP tool / `render-slide-from-json` CLI
  subcommand** — render a single slide directly from its JSON definition + a
  template name, without first calling `generate_presentation` on the entire
  deck. Returns the same image envelope as `render_slide_image`
  (`{index, png_base64?, path?, width?, height?, size_error?}`).

  Designed for tight single-slide design-iteration loops: edit the slide
  JSON, see the rendered PNG, repeat. Avoids `O(N)` cost on deck size when
  iterating one slide.

  Behind the scenes the tool wraps the slide into a synthetic single-slide
  deck, generates a temp PPTX, and rasterizes via LibreOffice + ImageMagick.
  The intermediate PPTX is discarded after rendering. Results cache by
  `sha256(slide_json || template_content_hash)` + density, so the cache
  identity is the upstream design — not the (potentially non-deterministic)
  PPTX file content. Pass `force=true` to bypass the cache.

  Required params: `slide` (object), `template` (string). Optional:
  `density` (number, 50-300, default 100), `force` (boolean, default false).

  Error codes mirror `render_slide_image`: `MISSING_PARAMETER`,
  `TEMPLATE_NOT_FOUND`, `INVALID_JSON`, `GENERATION_FAILED`,
  `LIBREOFFICE_UNAVAILABLE`, `IMAGEMAGICK_UNAVAILABLE`, `RENDER_FAILED`.

## 4.18.0 (2026-05-19)

### Added

- **Standardized `get_capabilities` envelope across `json2pptx-mcp` and
  `svggen-mcp`** — both servers now expose the same shape so agents can
  detect cross-server drift with one parse path. The shared fields are:
  - `tool_list: [{name, description}]` — full tool catalog with the
    description string each tool advertises via `mcp.WithDescription`.
  - `registry: {charts: [], diagrams: [], patterns: []}` — canonical names
    grouped by category. `svggen-mcp` leaves `patterns` empty (it owns no
    pattern engine); `json2pptx-mcp` populates all three from the same
    sources `vocabularies` already exposes.
  - `vocabularies: {fix_kinds, finding_codes, ...}` — `svggen-mcp` newly
    exposes this block with the chart-finding remediation enum
    (`align_series`, `truncate_or_split`, `replace_value`, `explicit_scale`,
    `reduce_items`, `increase_canvas`) and the `chart.*` finding codes its
    renderer can surface. `json2pptx-mcp`'s richer vocabularies block is
    unchanged.
  - `deprecations: [{path, replacement, removed_in?}]` — `json2pptx-mcp`
    adds this alias for the existing `deprecated_fields` list; the two
    arrays carry identical content.
  `json2pptx-mcp`'s existing rich fields (`mcp_tools_available`, `runtime`,
  `changelog_url`, `tool_version`, `error_codes`, `deprecated_fields`) and
  `svggen-mcp`'s `chart_types` / `diagram_types` arrays remain in place for
  backwards compatibility; new agent code should prefer the standardized
  fields.

## 4.17.0 (2026-05-19)

### Added

- **`inspect_slide_images` heuristic fallback** — when `ANTHROPIC_API_KEY` is
  unset, the tool no longer fails with `INSPECT_DISABLED`. Instead it runs a
  deterministic pure-Go pass over the slide images that flags:
  - `missing_content` — slide is effectively blank
  - `text_overflow` — one of the 1%-wide edge bands contains a meaningful
    fraction of non-background pixels
  - `aspect_ratio` — image dimensions deviate from 16:9 or 4:3
  All heuristic findings are advisory (severity `P3`).
- **`Report.mode` field** — `"vision"` when results came from the Claude
  vision API, `"heuristic"` when they came from the offline fallback.
- **`Finding.source` field** — `"vision"` or `"heuristic"`, propagated from
  whichever backend produced the finding. Agents that want vision-only
  results should filter on this field.
- Output schema for `inspect_slide_images` documents both new fields.

### Behavior change

- The `INSPECT_DISABLED` error envelope is no longer emitted by
  `inspect_slide_images`. Callers that branched on it should now branch on
  `report.mode == "heuristic"` instead. The error code remains in
  `internal/diagnostics/codes.go` for potential future use but is unused on
  the inspect path.

## 4.16.0 (2026-05-18)

### Added

- **Nested pattern and sub-grid on `GridCellInput`** — `GridCellInput` gains
  two new fields that let a grid cell host a recursively-rendered nested
  layout:
  - `pattern` accepts a `PatternInput` payload (the same shape used at the
    slide level). At resolution time the pattern is expanded into a
    `ShapeGridInput` and rendered inside the cell rectangle (with a small
    4pt inset so the nested grid does not visually butt up against the
    parent cell edges). Accent inheritance follows the deck's
    `accent_strategy` — the same `ExpandContext` (slide index, section
    index) is reused for the nested pattern.
  - `grid` accepts a raw `ShapeGridInput` (recursive) for cases where the
    nested layout is hand-crafted rather than pattern-driven.
  Both fields are mutually exclusive with each other and with the cell's
  other payload keys (`shape`, `table`, `icon`, `image`, `diagram`,
  `composite`). At resolution time, cells hosting a nested grid become
  bounds-only `CellKindSubGrid` placeholders in the parent's `ResolvedCell`
  list; the renderer emits no XML for the placeholder, and the nested
  shapes/icons/images are appended to the parent result. The nested cells
  themselves are also exposed on `ShapeGridResult.Cells` so overlay
  anchor_cell lookups and fit-finding collectors can introspect them. This
  unblocks the agent workflow of dropping a `kpi-3up` into a `matrix-2x2`
  quadrant or an `icon-row` into a `strategy-house` foundation row without
  switching to the slide-level `compose` envelope. Closes
  `go-slide-creator-f1ic.9`.

## 4.15.0 (2026-05-18)

### Added

- **Slide-level `overlays` field on `SlideInput`** — `SlideInput` gains a new
  `overlays: []OverlayShape` field for free-floating shapes rendered on top
  of the slide's grid (or as standalone shapes on slides with no grid).
  Each `OverlayShape` has a `kind` of `"arrow"`, `"line"`, or `"badge"`, plus
  `from`/`to` endpoints expressed either as `{x, y}` percentages of slide
  width/height or as `{anchor_cell: {row, col, at}}` references that resolve
  to a named point on a grid cell (`center`, `top-left`, `top`, `top-right`,
  `right`, `bottom-right`, `bottom`, `bottom-left`, `left`). Arrows emit a
  `straightConnector1` with a triangle `tailEnd`; lines omit the arrowhead;
  badges emit a `roundRect` with optional centered text. Overlays render
  *after* the grid so they always appear on top. This unblocks the agent
  workflow of drawing cross-cell arrows on a 2x2 matrix, floating roof
  badges over strategy-house tiers, and standalone callout pointers without
  abusing `GridOverlayInput` (which is image-only) or `ShapeSpecInput.Icon`
  (which is single-cell). Closes `go-slide-creator-f1ic.10`.

## 4.14.0 (2026-05-18)

### Added

- **Composite stack cell on `GridCellInput`** — `GridCellInput` gains a new
  `composite` payload that bundles a native text shape (`text`) and an embedded
  sub-diagram (`sub_diagram`) inside a single grid cell. The cell is split
  vertically into two halves; `split: "top" | "bottom"` chooses which half
  hosts the text shape (default `"top"`) and `ratio` (a float in the open
  interval (0,1), default 0.5) controls the fraction of cell height allocated
  to the text portion. A composite cell expands at resolution time into two
  ResolvedCells sharing the same `(row,col)` index, so downstream consumers
  (renderer, accent-bar logic, connector targeting) treat the pair as one
  logical cell. Composite is mutually exclusive with the legacy payload keys
  (`shape`, `table`, `icon`, `image`, `diagram`); the validator emits a
  dedicated error listing the conflicting keys. This eliminates the
  agent-side hack of splitting every KPI into ≥2 adjacent cells with
  hand-tuned spans when stacking a number on top of a sparkline. Closes
  `go-slide-creator-zg8q.5`.

## 4.13.0 (2026-05-18)

### Added

- **Diagram segments on `ComposeInput`** — `SegmentInput` gains a third XOR
  alternative alongside `pattern` and `compose`: `diagram: types.DiagramSpec`
  carries a standalone svggen-rendered chart or diagram. Diagram segments
  synthesize a single-cell grid that participates in the parent merge
  identically to a pattern-expanded grid, so `compose.direction` +
  `size_pct` + `gap` drive placement and the gutter rhythm is unified across
  pattern and diagram segments. This is the canonical way to let a native
  pattern (e.g. `pyramid`, `kpi-3up`) coexist with an svggen visual
  (e.g. `process_flow`, `bar_chart`) on the same slide without flattening
  the pattern through a single cell. Diagram segments count toward
  `max_leaf_patterns` (they consume slide real-estate the same way pattern
  segments do). Capability descriptor advertises this via the new
  `get_capabilities().features.compose.supports_diagram_segments = true`
  flag. Closes `go-slide-creator-zg8q.6`.

## 4.12.0 (2026-05-18)

### Added

- **Envelope-level banner and callout on `ComposeInput`** — `ComposeInput`
  gains two new optional fields, `banner: BannerSpec` and `callout: PatternCallout`,
  which render full-width decoration bands respectively above and below the
  merged grid without consuming a segment slot. `BannerSpec` mirrors
  `PatternCallout` (`text`, optional `emphasis`, optional `accent`); the
  banner defaults to bold light text on the requested accent (`accent1` if
  unset). This lets agents add a Strategy-House-style header to arbitrary
  compose arrangements instead of spending a segment slot on a faux-banner
  pattern like `pull-quote`. Validation rejects `banner` when the first
  segment's pattern is itself banner-leading (currently `strategy-house` and
  `pull-quote`) to prevent duplicate banners. Preview metadata
  (`expanded_compose.segments[].row_range`) is offset to account for the
  banner/callout rows so segment-row mapping stays accurate. Closes
  `go-slide-creator-f1ic.11`.

## 4.11.0 (2026-05-18)

### Added

- **Compose envelope MCP discovery** — `recommend_visual` now emits candidates
  with `category == "compose"` when the intent contains a multi-pattern keyword
  ("side by side", "panels and quote", etc.) or when the top two pattern
  candidates declare mutual `PatternTaxonomy.composes_with` affinity. Each
  compose candidate carries `placement.composable_with` populated with the
  specific pair of sibling pattern names, so agents can drop them straight into
  a `ComposeInput.segments[]` without a second discovery call. Capability gate
  added at `get_capabilities().features.compose_envelope = true` (mirrors the
  pre-existing detailed `features.compose` struct). `skill-info` JSON now
  surfaces a top-level `compose` section with cap values and two worked example
  envelopes (vertical and horizontal). Closes `go-slide-creator-f1ic.5`.

- **`get_started` MCP tool / `json2pptx get-started` CLI subcommand** —
  first-call discovery returning an ordered MCP-call sequence keyed to the
  agent's stated task. Accepts an optional `task` parameter:
  - `"brief"` (default): `get_capabilities → list_templates → plan_deck →
    recommend_visual → preview_presentation_plan → generate_presentation →
    score_deck`
  - `"revise"`: `get_capabilities → read_presentation →
    preview_presentation_plan → repair_slide → generate_presentation →
    score_deck`
  - `"validate-only"`: `get_capabilities → list_templates → validate_input →
    preview_presentation_plan`
  Each step carries a one-line `when_to_call` hint. The response also echoes
  `available_tasks` so agents can discover the supported scopes. Unknown task
  values fall back to `"brief"`. Closes `go-slide-creator-lweh.11`.

## 4.10.0 (2026-05-18)

### Added

- **`get_capabilities().features.compose`** — surfaces the compose envelope
  capabilities so agents can discover the segment cap without reverse-engineering
  it from error messages. Returns `{max_segments: int, directions: [string],
  supports_smart_compose: bool}`. `max_segments` is bumped from 4 → **8** in
  this release; for larger arrangements nest a compose envelope inside a
  segment (see `go-slide-creator-f1ic.2`). The validator's error message also
  now points agents at this capability and the nested-compose escape hatch.
  Closes `go-slide-creator-f1ic.3`.

## 4.9.0 (2026-05-18)

### Added

- **`score_candidates` MCP tool** — predicts per-slot deterministic scores for
  alternative slide_json candidates without rendering. Accepts `presentation`,
  `slide_index`, and `candidates[]` (each a slide_json). For each candidate it
  substitutes at `slide_index`, runs `collectFitFindings` (no tempdir, no
  generation), and returns a combined score = `slide_score - rhythm_penalty`
  clamped to [0, 100]:
  - `slide_score`: 100 minus the sum of fit-finding severity weights for the
    target slide (occupancy findings such as `pattern_underfilled` and
    `pattern_overcrowded`, contrast preflight, text overflow, table preflight,
    etc.).
  - `rhythm_penalty`: 5 if the candidate would form a length-2 pattern run at
    that position, 15 if length-3+, 0 otherwise.
  Candidates are returned sorted best→worst with stable tiebreak by input
  index. Closes go-slide-creator-lweh.6.

## 4.8.0 (2026-05-18)

### Added

- **`expand_patterns` MCP tool** — batch, content-aware variant of
  `expand_pattern`. Accepts `names[]`, a single `theme_template`, and a
  per-pattern `content` map (`{patternName: {values, overrides?,
  cell_overrides?, bounds?, max_height_pct?}}`) and returns each candidate's
  full expansion + occupancy + `cell_budgets[]` + `capacity_warnings[]` +
  `layout_suggestions[]` under a SINGLE template load. Patterns omitted from
  `content` fall back to exemplar values and are flagged via
  `used_exemplar=true`. Per-pattern validation/expansion failures surface as
  per-entry `error` objects without aborting the batch, so agents can compare
  N candidates head-to-head against their real content in one round-trip
  instead of N. Closes go-slide-creator-lweh.7.

## 4.7.0 (2026-05-18)

### Added

- **`inspect_slide_images` MCP tool** — first-class entry point to the
  Claude-vision visual QA agent. Accepts an array of rendered slide images
  (filesystem path or base64-encoded PNG) plus optional per-slide metadata,
  and returns a structured `visualqa.Report` with per-slide findings.
  Each finding includes `suggested_fixes[]` pre-mapped to `repair_slide`
  fix kinds via `SuggestedFixesForCategory`, so agents can pipe findings
  directly into `repair_slide` `{kind: "autofix_visual", params: {category}}`.
  Requires `ANTHROPIC_API_KEY` on the server; returns `INSPECT_DISABLED` when
  unset.
- **`INSPECT_DISABLED` error code** — emitted by `inspect_slide_images` when
  the Anthropic API key is not configured.

## 4.6.0 (2026-05-08)

### Added

- **`validate_presentation_output` MCP tool** — validates a generated PPTX file
  using the unified output-validation suite (OPC package integrity + OOXML
  content checks). Returns structured findings with provenance metadata.
- **`output_validation` parameter** on `generate_presentation` — staged policy
  for post-generation PPTX validation: `off` (default, skip), `warn` (include
  findings in response), or `strict` (fail generation with diagnostics envelope
  if blocking findings exist).
- **`--output-validation` CLI flag** on `generate` subcommand — same semantics
  as the MCP parameter.
- **`output_validation_findings`** response field on `generate_presentation` —
  populated when `output_validation` is `warn` or `strict`.
- **`output_validation` feature flag** in `get_capabilities` features — lists
  supported policy values (`off`, `warn`, `strict`).
- **`OUTPUT_VALIDATION_ERROR` error code** — emitted when output validation
  infrastructure fails (distinct from blocking findings in strict mode).

## 4.5.0 (2026-05-07)

### Added

- **`PatternInput.bounds`** — explicit `GridBoundsInput` override (x, y, width,
  height as percentages) constraining the expanded grid to a sub-region of the
  layout area. Fixes density math for patterns that don't fill full content area.
- **`PatternInput.max_height_pct`** — convenience alias that constrains grid
  height to a percentage of the content area (equivalent to
  `bounds:{x:0,y:0,width:100,height:<value>}`).
- **`expand_pattern` MCP tool** gains `bounds` (object) and `max_height_pct`
  (number) parameters.
- **`bounds_assumption` response field** now reports `"explicit_override"` when
  bounds are applied (previously always `"full_content_area"`).
- **`capacity_warnings[].next_tool_call`** — underfilled cells now include a
  machine-readable `next_tool_call` suggesting re-expansion with a recommended
  `max_height_pct`, eliminating false underfill warnings for short-content grids.

## 4.4.0 (2026-05-06)

### Added

- **`rename_field` fix kind** now registered in `repair_slide` tool, enabling
  machine-driven field renames from unknown-key validation errors. Params:
  `{from, to}`.
- **`reshape_value` fix kind** added for structural value mismatches (e.g.,
  array where object expected). Params: `{path, value}`. Registered in
  `repair_slide` and `fixKindVocabulary`.
- **`validate_pattern` output schema** now inlines the `fix` object schema
  with `kind` (required) and `params` fields, replacing the untyped `object`.

## 4.3.0 (2026-05-06)

### Added

- **`design_mode_violation` diagnostics now include `next_tool_call`** with
  `{tool: "generate_presentation", args_template: {design_mode: "free"}}`,
  giving agents a machine-readable escape hatch when raw hex colors are
  intentional. Emitted from both `validate_input` and `generate_presentation`.

## 4.2.0 (2026-05-06)

### Added

- **`get_input_schema` MCP tool** returns the authoritative JSON Schema for
  `PresentationInput` and all nested types. Includes `x-field-scope`
  annotations (deck/slide/content/shape) and inline enum values. Supports
  digest-based caching to avoid redundant fetches.

## 4.1.0 (2026-05-06)

### Added

- **`plan_deck` and `recommend_visual` added to `mcp_tools_available`** in
  `get_capabilities`. These tools were registered and functional since 3.1.0
  but were omitted from the discovery catalog, making them invisible to agents
  that rely on `get_capabilities` for tool enumeration.
- **`get_capabilities` output schema** now includes `vocabularies` (enum
  registries) and `error_codes` fields, and the `features.fit_report` field
  is corrected from `boolean` to its actual `{supported, default_in}` shape.
- **`list_patterns` output schema** corrected from flat array to grouped
  `[{category, patterns}]` shape matching the runtime response.
- **CLI subcommands `plan-deck` and `recommend-visual`** added for parity
  with the MCP tools.

## 4.0.0 (2026-05-06)

### Breaking

- **Removed `fill_height`** from `shape_grid` input. Grid bounds are now
  authoritative and never shrink. The old "all-zero-heights shrinks bounds"
  behavior is retired. All grids distribute height using flex-like semantics.
  Existing decks that relied on `fill_height: true` are unaffected (the
  behavior is now the default). Decks that relied on implicit bounds-shrinking
  for raw grids will now fill their allocated layout area instead.

### Added

- `flex` — row-level field for proportional space distribution. Default is 1
  for rows with no explicit `height` and no `auto_height`. Rows with higher
  flex values receive proportionally more of the remaining space.
- `min_height` / `max_height` — row-level constraints in points. Applied
  after initial allocation with iterative clamping to redistribute overflow.

## 3.5.0 (2026-05-06)

### Added

- `compose` — slide-level field enabling pattern composition. Arranges 2–4
  patterns on a single slide via `direction` (`"vertical"` or `"horizontal"`)
  and `segments[]` with optional `size_pct` allocation. Child patterns validate
  independently; errors bubble up with `segment[N]` path prefix. The recommend
  endpoint now returns `compose_suggestions` for compound intents.
  (Bead: go-slide-creator-pbyh)

## 3.4.0 (2026-05-06)

### Added

- `surface_tints` — template metadata field mapping surface roles (`subtle`,
  `paper`, `elevated`, `inverse`) to scheme color names. Patterns resolve
  tinted background fills through this map, ensuring visual harmony with the
  template. All 5 bundled templates now define non-empty `surface_tints`.
  (Bead: go-slide-creator-avnm)
- `data_palette` — template metadata field providing an ordered list of scheme
  color names for chart series coloring. `svggen` uses this instead of fixed
  `accent1`–`accent6` ordering, letting templates control chart color priority.
  All 5 bundled templates now define non-empty `data_palette`.
  (Bead: go-slide-creator-avnm)

## 3.3.0 (2026-05-05)

### Added

- `accent_strategy` — top-level field controlling how default accent colors are
  chosen for patterns that don't specify an explicit `accent` override. Values:
  `"primary"` (default, always accent1), `"rotate"` (round-robin accent1–accent6
  by slide index), `"section-keyed"` (one accent per section, wrapping at 6).
  Existing decks with explicit accent overrides are unchanged.
  (Bead: go-slide-creator-jl9e)

## 3.1.0 (2026-05-05)

### Added

- `grid` — top-level field for deck-level layout rhythm configuration. Specifies
  `columns`, `gutter_emu`, `title_baseline_pct`, `content_top_pct`,
  `content_bottom_pct`, `left_margin_pct`, `right_margin_pct`. When set, the
  generator snaps all shape_grid bounds to the grid, ensuring consistent title
  and content positioning across the deck.
- `grid_violation` fit-finding code — emitted when a layout placeholder deviates
  from the grid configuration beyond the threshold (~0.05 inch). Carries
  `reposition_shape` fix suggestion with target EMU coordinates.
- `INVALID_GRID` MCP error code — returned when grid configuration is invalid
  (out-of-range percentages, contradictory ordering).

## 3.0.0 (2026-05-05)

**Breaking** — MCP tool parameter surface halved. All string-form JSON parameters
removed; only structured object parameters remain.

### Removed

- `json_input` (string) parameter from `generate_presentation`, `validate_input`,
  `repair_slide`, `preview_presentation_plan`, `score_deck`. Use `presentation`
  (object) instead.
- `values` (string), `overrides` (string), `cell_overrides` (string), `callout`
  (string) parameters from `validate_pattern` and `expand_pattern`. Use the
  corresponding object parameters instead.
- `values_object`, `overrides_object`, `cell_overrides_object`, `callout_object`
  parameter names. These are now simply `values`, `overrides`, `cell_overrides`,
  `callout` (the `_object` suffix was only needed to disambiguate from the
  now-removed string forms).

### Changed

- `presentation` parameter is now **required** on `generate_presentation`,
  `validate_input`, `repair_slide`, `preview_presentation_plan`, `score_deck`.
- `values` parameter is now **required** on `validate_pattern` and `expand_pattern`.
- All object parameters now advertise JSON Schema properties via the MCP tool
  schema (previously bare `type: object` with only a description).
- `resolveStringOrObject` helper removed; replaced by `objectParamAsJSON`.

### Migration guide

Before (2.x):
```json
{"name": "generate_presentation", "arguments": {"json_input": "{\"template\":\"midnight-blue\",\"slides\":[...]}"}}
```

After (3.0):
```json
{"name": "generate_presentation", "arguments": {"presentation": {"template":"midnight-blue","slides":[...]}}}
```

Agents should stop double-serializing JSON — pass the presentation as a
structured object directly.

## 2.9.0 (2026-05-05)

### Additions

- `get_capabilities` response now includes `changelog_url` pointing at `docs/SCHEMA_CHANGELOG.md`.
- `mcp_tools_available` changed from `string[]` to `{name, added_in}[]` — each tool entry now declares the schema version it was introduced in.
- `deprecated_fields[].removed_in` now populated on every deprecation entry (both deprecated fields target `3.0.0`).
- `features.feature_versions` — a map declaring when each feature flag was introduced.
- MCP tool `read_presentation` — best-effort PPTX content extraction (slides, placeholders, shapes, tables, speaker notes).
- `generate_presentation` now emits deprecation warnings when the deck uses the legacy `value` field instead of typed `*_value` fields.

## 2.8.0 (2026-05-05)

### Additions

- `chrome` — deck-level persistent chrome block with `confidentiality`, `client_name`, `project_code`, `footer_date`, `page_numbers` (with `enabled`, `format`, `skip`), and `section_crumb` fields. Composites into footer left text and supports formatted page numbers with `{current}` / `{total}` placeholders. Chrome is suppressed on title/closing slides by default (configurable via `page_numbers.skip`).

## 2.7.0 (2026-05-05)

### Additions

- `structure` — deck-level structural grammar block with `cover`, `closing`, `auto_agenda`, and `sections[]` (each with `title` and `slides[]`). When present, the generator expands sections into a flat slide sequence with auto-generated section dividers and optional agenda slide. Mutually exclusive with top-level `slides`.
- `agenda` pattern — numbered section list for agenda / table-of-contents slides, with optional `highlight` override to emphasize the current section.
- Structural validation: `missing_closing` warning emitted when a cover slide is present but no closing slide.

## 2.6.0 (2026-05-05)

### Additions

- `shape_grid.rows[].cells[].group` — boolean flag that wraps all child shapes of a cell in a `p:grpSp` group element. Grouped shapes move as a unit when edited in PowerPoint.

## 2.5.0 (2026-05-05)

### Additions

- `slides[].eyebrow` — small-caps label prepended to the title placeholder (e.g., "STRATEGY — Market Expansion").
- `body_and_lead` content type — lead-in paragraph (16pt bold) followed by supporting bullets (12pt). Use for thesis+evidence patterns.
- `bullet_groups[].groups[].group_label` — optional small-caps accent label rendered above each group header.
- Numbered lists now emit `<a:buAutoNum type="arabicPeriod"/>` for proper OOXML auto-numbering with hanging indent on multi-line wraps.

## 2.4.0 (2026-05-05)

### Additions

- MCP tool `get_shape_catalog` — returns all preset shape geometries grouped by use case (basic, arrow, flow, callout, star_banner, line_connector, symbol, math, action_button, chart_tab) with adjustment handle metadata. Enables agents to discover directional and decorative shapes beyond the default `rect`.

## 2.3.0 (2026-05-05)

### Additions

- `design_mode` — top-level field accepting `"constrained"` (default) or `"free"`. In constrained mode, raw hex colors and absolute font sizes in shape_grid, pattern overrides, and chart/diagram styles are rejected with `design_mode_violation` diagnostics suggesting the nearest scheme color.

## 2.1.0 (2026-05-05)

### Additions

- `table.style.highlight_column` — 1-indexed column to apply accent3 tint fill
- `table.style.totals_row` — last data row rendered bold with dk1 top border
- `table.style.column_types` — per-column type (`text`, `number`, `currency`, `percent`, `delta`); drives alignment and delta red/green text color
- `table.rows[][].conditional` — per-cell conditional formatting rule (`{rule, threshold, fill}`)

## 2.0.0 (2026-05-05)

**Breaking** — first versioned contract baseline. All prior changes that
accumulated under the frozen "1.0.0" are consolidated here.

### Additions since original 1.0.0

- `slides[].pattern` — named pattern expansion (replaces manual shape_grid authoring)
- `slides[].background` — slide background image support
- `slides[].transition`, `slides[].transition_speed`, `slides[].build` — animation fields
- `slides[].contrast_check` — per-slide contrast enforcement toggle
- `slides[].source` — source attribution field
- `defaults` — deck-level `table_style` and `cell_style` defaults block
- `theme_override` — deck-level theme color/font overrides
- `content[].font_size` — per-content-item font size override
- `content[].body_and_bullets_value`, `content[].bullet_groups_value` — new typed content fields
- `split_slide` type — automatic slide pagination
- `shape_grid` — callout support, connector specs, accent bars, overlays, image text
- MCP tools added: `expand_pattern`, `validate_pattern`, `show_pattern`, `list_patterns`,
  `recommend_pattern`, `render_slide_image`, `render_deck_thumbnails`, `score_deck`,
  `preview_presentation_plan`, `repair_slide`, `list_template_settings`,
  `register_template_setting`, `delete_template_setting`, `get_capabilities`,
  `table_density_guide`, `resolve_theme`, `list_icons`
- Fix.Kind vocabulary: `reduce_text`, `shorten_title`, `split_at_row`, `swap_layout`,
  `use_one_of`, `use_semantic_color`, `rewrite_field`, `truncation_summary`,
  `replace_color`, `rename_field`, `replace_value`, `reposition_shape`

### Removed / renamed

- `slides[].content[].placeholder` (raw OOXML name) — replaced by `placeholder_id`
- `slides[].content[].value` (untyped) — replaced by typed `*_value` fields

### Contract enforcement

A compile-time fingerprint test (`schema_fingerprint_test.go`) now fails CI if
struct fields, MCP tool names, or Fix.Kind vocabulary change without a
corresponding `SchemaVersion` bump and changelog entry.

## 1.0.0 (initial)

Original schema: `template`, `output_filename`, `footer`, `slides` with
`layout_id`, `slide_type`, `content` (placeholder + type + value).
MCP tools: `generate_presentation`, `list_templates`, `get_data_format_hints`,
`get_chart_capabilities`, `get_diagram_capabilities`, `validate_input`.
- **2026-12-14 - Image reach (no schema change).** `list_assets` `hint` now also carries manifest problems (wrong shape, skipped or unusable entries, skipped directories); pack directories match case-insensitively; SVG pictures embed natively when no rasteriser is installed (warning, blank fallback; refuse-class `IMAGE_ASSET_UNAVAILABLE` only when the SVG's size cannot be read), keep a picture placeholder's `p:ph` link, geometry and outline, and a cover crop of an SVG reports `IMAGE_HEAVY_CROP`; JPEGs with EXIF orientation 2-8 are embedded upright.
- **2026-12-14 - Deployment config discovery (no schema change).** `config.yaml` is discovered per OS (`--config` on every command, `$JSON2PPTX_CONFIG`, the config directory, legacy `~/.json2pptx`); new key `assets.roots`; `json2pptx paths --json` gains `config_file` / `config_source`; image-pack roots, the layout-preview cache and template directories use the per-OS locations (legacy paths and every env var keep working). See docs/CONFIG.md.
- **2026-12-14 - Image packs and icon sets (no schema change).** `list_assets` takes an optional `aspect` (`"W:H"` or a ratio) and then returns images least-cropped first with `discard_pct`; `IMAGE_HEAVY_CROP` `fix.params` gains `alternatives` (up to three `{ref, discard_pct}` pack images) and omits the `contain` suggestion on a full-bleed frame; `json2pptx assets build` writes a pack from a deck. `icon.name` `<set>:<name>` resolves installed extra icon sets (`svggen/icons` `RegisterSet` / `LoadSetsFromDir`).
- **2026-12-14 - `semantic kinds --template-path` (no schema change).** `json2pptx semantic kinds [<kind>] --template-path FILE` measures the budgets and lists the template layouts on a local `.pptx` / `.potx` that is not registered (relative to the current directory; not with `--template`), as `list_slide_kinds` `template_path` and `semantic validate|render --template-path` already did. A missing file fails instead of falling back to the shipped budgets.
- **2026-12-14 - Template metadata and layout-map sidecars (additive).** `<template>.metadata.json`, `$JSON2PPTX_TEMPLATE_METADATA_DIR` and `--metadata FILE` merge over the embedded metadata part; `validate-template` and `examine-template` report `metadata_sources` when a sidecar contributed. The layout-map sidecar gains `layout_fingerprint`, a directory lookup (`$JSON2PPTX_LAYOUTMAP_DIR`) and the review finding `TEMPLATE_LAYOUTMAP_STALE` when it is ignored. `onboard-template --apply` refuses unreviewed entries (`--accept-unreviewed`) and takes `--output FILE`; `get_started(onboard-template)` steps carry an optional `cli` (a step with `cli` and no `tool` is a shell command).
- **2026-12-14 - Status vocabulary (additive).** `status-board` rows accept `grey` (not assessed) beside red/amber/green, with `status_labels.grey` and `rag_colors.grey`; `checklist` accepts `state_labels` {done, open, blocked} and `show_state_words` (default true). `regions` text-region body and bullets render `**bold**` / `*italic*` as emphasis instead of literal asterisks.
- **2026-12-14 - Pattern host on `content` (no schema change).** A pattern, compose or shape_grid slide that addresses the canonical `content` and carries only a title is bound to the template's full-width title-above `blank-title` canvas when its One Content is a narrow column (the canvas is at least 1.25 times wider); templates whose content area is as wide as that canvas, explicit concrete layout ids and slides with body content are unchanged.
- **2026-12-14 - Layout text and chrome slots (no schema change).** New info finding `LAYOUT_TEXT_DUPLICATED` (authored text equals a static text the layout prints; a `footer.left_text` equal to one is no longer drawn twice, and the dead slide-level brand-mark remover is gone). `CONTENT_DROPPED` gains the advisory cause `placeholder_is_chrome` (text addressed to a footer / slide-number / date placeholder while the deck footer is on); a placeholder-not-found `available` list no longer offers those chrome slots. Layout previews (examine-template, onboard-template) address placeholders by the portable ids the generator resolves.
- **2026-12-14 - Budgets on the layout a kind binds (no schema change).** With a named template (`template` or `template_path` / `semantic kinds --template`, `--template-path`), a kind that template binds to layouts with a narrower title frame than its content layout reports that frame's `title` budget, and `note` names the layouts; without a template the tightest-across-shipped value is unchanged (go-slide-creator-e9p5o).
- **2026-12-14 - `font_map` (additive).** Template metadata and the deployment config (`font_map`, `JSON2PPTX_FONT_MAP`) map a family to the face fit measurement uses for it (`family`, `exact`, `class`, `margin_pct`); built-in aliases cover Calibri, Cambria, Times New Roman, Courier New, Georgia and Arial. `FONT_SUBSTITUTED` now lists every substituted typeface a layout resolves to, not only the theme fonts, and no longer fires for Arial (an exact metric twin).
- **2026-12-14 - Agent notes (additive).** Deployment config `agent_notes.{instructions, instructions_first, plan_deck, get_started, skill}` (or `JSON2PPTX_AGENT_NOTES_FILE`) feeds the MCP `initialize` instructions, the `plan_deck` description, `get_started` `notes` and `skill install` (`--overlay FILE`); template metadata gains `agent_notes` (<= 1200 bytes), returned as `agent_notes` by `examine_template` and `get_started`, which takes a new optional `template`. `get_started` brief notes carry one line about the companion wiki. Empty by default: stock payloads are unchanged.
- **2026-12-14 - Installed icon sets enumerated (additive).** `list_icons` (set enum and default scope), `json2pptx icons list|search --set` and concept search cover installed extra sets (outline, filled, then registered in name order); `list_assets` without a pack adds `icon_sets[{name,count,root}]` when any set is installed; a bare icon name that exists only in an installed set is suggested as `<set>:<name>`.
- **2026-12-14 - onboard-template draft typing (no schema change).** The draft names the slots of a typed layout in its kind's vocabulary, types `quote` / `statement` / `big-number` layouts from classifier tags, keeps display-title layouts off `table` / `chart`, drafts `preferred_for` for tied roles, and `--apply --sidecar` writes `<template>.metadata.json`; the summary lists `kinds_unbound`.
- **2026-12-14 - Template directories, default template and `config show` (additive).** `templates.dirs` / `JSON2PPTX_TEMPLATES_DIR` / repeatable `--templates-dir` take an OS path list searched in order, then the per-OS directories; `templates.include_bundled: false` (`JSON2PPTX_BUNDLED_TEMPLATES=0`) hides the embedded set; `templates.default` (`JSON2PPTX_DEFAULT_TEMPLATE`, `--default-template` on `generate`, `mcp`, `semantic`) outranks the archetype preference, which is skipped when this install cannot resolve it, and `list_deck_archetypes.default_template` reports the effective value; unprefixed env names (`TEMPLATES_DIR`, `OUTPUT_DIR`, `SVG_*`, ...) become deprecated aliases that never outrank `JSON2PPTX_*`; new `json2pptx config show [--json]`, `get_capabilities` section `deployment` and the one-line `get_started.runtime.deployment` (only when something is configured or missing). See docs/CONFIG.md.
- **2026-12-14 - Layout-name vocabulary and `layout_keywords` (additive).** Layout names are read in English, German, French, Italian and Spanish by one table shared by the classifier, canonical resolution, the semantic binder and `onboard-template`; a `Closing` layout is found from "Abschluss", "Cierre", ... . Template metadata (embedded or sidecar) accepts `layout_keywords` (`role: [words]`), the config file accepts `layout_vocab`, and `onboard-template` reports `name_tags` per layout.
- **2026-12-14 - Deck `language` (additive).** `language` (DeckSpec `meta.language`, config key `language`, `JSON2PPTX_LANG`) sets the BCP 47 `lang` of every generated run, footer, note and native chart; without it the template's own language, else `en-US` (unchanged for the shipped templates).
- **2026-12-14 - `plan_deck` reads German, French, Italian and Spanish briefs (additive).** The deck instructions of a brief (`constraints`: slide count incl. number words and ranges, audience, talk length, template, agenda / divider asks) and its comparison cues are recognised in `de`, `fr`, `it` and `es` next to English, so "8 Folien, Zielgruppe: Investoren" sets `slide_budget` 8 and `meta.audience` as "8 slides, audience: investors" does; English is unchanged. The config key `brief_vocab` extends the cue words.
- **2026-12-14 - `examine_template` `unbound_reasons` and wider drafts (additive).** Unreached layouts of pictures without text draft a `photo_grid` (image-only items), a title-less one-text-box page drafts a `big_statement`; an unreached layout still without a draft (two charts, two tables) is named in the new `unbound_reasons` map with the reason (go-slide-creator-wqb5j).
- **2026-12-14 - `next_steps` owner budget, decision-led `decisions_label`; `render_deck_thumbnails` `page_note` (additive, go-slide-creator-z6929).** `actions[].owner` takes up to 40 characters (was 30; the owner column wraps a long role). On a decision-led `next_steps`, `decisions_label` names the header of the decision rows (default "Decision"); the actions band stays "Next actions". `render_deck_thumbnails` adds `page_note` beside `remaining` when a result omits slides: it names the omitted 0-based `slide_indices` and points at `next_tool_call`. `checklist` tries one column at a larger type step before stepping a long list down, and sets its rows with the tight text inset, so nine short items read at 18pt.
- **2026-12-14 - `org` label budget and title budget note (additive).** The `org` budget note now says eight direct reports per node (it said four; the compiler already drew up to eight). `nodes[].name` / `title` hold 80 characters with up to 5 leaf nodes, 60 with 6, 50 with 7 and 40 with 8: past that the tree degrades to the indented list, and `SEMANTIC_PATTERN_DEGRADED` names the limit and the box count, instead of the pattern refusing the slide at render. A content `title` budget in `list_slide_kinds` is the figure that holds for any wording; its note now adds how long ordinary words run before `title_wraps`.
- **2026-12-14 - Drawn-content base layout is the plainest canvas (behaviour, no schema change).** Patterns, tables and diagrams land on a title-only layout that carries no sample charts, full-bleed photograph or large artwork across the content area (a plainer one on another master wins; the deck's content-layout title style breaks ties); with none, a clean `Blank + Title` is synthesized from the plainest content layout (`layout_synthesized`), and a synthesis base is never a photograph layout. `CONTENT_OVER_CHROME` judges a layout picture by its drawn pixels, not its transparent margin (go-slide-creator-1qvx4).
- **2026-12-14 - `executive_summary` variants, `next_steps` decision cards, takeaway patch (additive, go-slide-creator-8n3ai).** `executive_summary` sets three points as big numbered statements (lead 20-28pt) and four or five as two columns with a 22 or 20pt lead; the bottom line is a tinted 18pt band. `next_steps` draws `decisions` as large numbered cards (18pt or more) and `actions` as the owner / date table; new `actions_label` beside `decisions_label` (strings; an empty string hides the header). `SEMANTIC_TAKEAWAY_REPETITIVE` carries `details.patch` and a `remove_field` fix listing the takeaways to drop. A two-line takeaway fits the template band.
- **2026-12-14 - Budgets: kpi captions wrap before the slide degrades; `TITLE_NOT_ACTION` relaxed on small title boxes (go-slide-creator-qqaeu).** A `kpi_snapshot` `kpis[].label` takes up to 80 characters (was 40): a caption past 40 wraps in its card at the row's type step and the row grows to its tallest caption, instead of the slide degrading to bullets; past 80 the degrade reason says `exceeds maxLength 80 (N chars)` (`kpi-inline` keeps 40). `TITLE_NOT_ACTION` `no_verb_or_number` / `topic_label` are not reported where the slide's title box holds under about eight words. The `list_slide_kinds` title note is shortened to `any wording; ordinary words ~N`. A `raci` role header no step holds is refused with `max N characters for it, yours M`. A non-breaking space written in a spec or a patch value reaches the rendered slide (pinned by a test).
- **2026-12-14 - Argument shapes first-time agents send are understood (additive, go-slide-creator-57uj7).** `validate_deck_spec`, `render_deck_spec` and `explain_deck_spec` wrap a bare DeckSpec sent at the root (it has `slides` or `meta`, and neither `spec` nor `deck_id`) into `spec` and say so in `warnings`. `list_slide_kinds` maps legacy slide-type names in `kinds` (`content`, `section_divider`, `two-column`, `chart`, ...) to the kinds that cover them (note in `warnings`) instead of INVALID_PARAMETER. `list_templates` takes `name` as the `filter`; `score_deck` takes the `pptx_path` of a deck this server rendered; `submit_visual_review` takes the `deck_id` of a rendered deck, and drops `base_dir`. `render_deck_spec{allow_validation_errors}` and `explain_deck_spec{strict}` stay unknown arguments but answer with a precise `did_you_mean` / reason.
- **2026-12-14 - `submit_visual_review` infers the obvious (additive, go-slide-creator-57uj7).** `pptx_revision` and `slides` are no longer required and `slides[].index` / `verdict` / image are no longer required by the schema: `index` comes from a `slide-NN` image file name, else from the entry's position (`slide_index` is read too); `verdict` defaults to `approved` unless a P0/P1 finding makes it `changes_requested` (`approve`, `ok`, `reject`, ... are spelled out); a slide with no image is matched to this server's own render of it; an entry may be just an image path; `approve_all: true` approves every slide not listed in `slides` (list only the slides that carry findings); `pptx_revision` defaults to the file's sha256; a free-text `reviewer` is recorded as `host`; `slides` sent as a JSON string is decoded; `verdicts` is read as `slides`. Each inference is a line in `notes`. A rejection's `next_tool_call.args_template` is the call corrected from what was sent.
- **2026-12-14 - `examine_template` defaults to a summary; `render_deck_thumbnails` `sheet` and `changed_only` (additive, go-slide-creator-57uj7).** `examine_template` without `fields` (or `fields:"summary"`) returns at most 8 KB: `detail:"summary"`, `layout_count`, `canonical_coverage`, `layout_families` (counts, kinds), `kind_routing` (per kind: layout count and the first layouts), `unreached_layouts` and `draft_layout_map` (halved, with `*_more` counts, when the template is large), `findings` (first 8, `findings_more`), `layouts: []` and a `next` line. `fields:"full"` returns the full report as before, paged with `page_size`/`cursor`; a layout selector (`layouts`, `tags`, `name_contains`) or paging also returns layouts. `render_deck_thumbnails` `sheet:true` returns one labelled grid image of every selected slide (`sheet {image_content_index, columns, rows, labels, note}`; `slides[]` still carries each `path` and `content_hash`, so `submit_visual_review` takes them); `changed_only:true` skips slides pixel-identical to images this server already delivered (they return `unchanged:true`, no image).
- **2026-12-14 - Sparse exhibits fill the room (behaviour, no schema change, go-slide-creator-m273o).** `pillars` / `stylish-panels` take the 18pt lead step for bullets on a narrow area as on a wide one and grow their tiles toward 65% of the content area when type is at its ceiling; a short `roadmap` / `phase-roadmap` (4 phases or fewer, with descriptions) sets its descriptions at 18pt under the default and presentation type scales; two or three short `quote` / `quote-cluster` quotes are set at 18pt (two at 28pt when they fit); a `checklist` state (`done` / `open` / `blocked`, or its `state_labels` word) is a status column at the row's right edge beside the coloured marker, no longer a trailing " — done". A compact `type_scale` and dense content keep the previous ladder.
- **2026-12-14 - One-line roadmaps are a strip; panels hug their text (behaviour, go-slide-creator-m273o).** A `roadmap` whose phases are each one short sentence (no date, milestone, `items`, `active` or tracks; 3-5 phases) is drawn as a `timeline-horizontal` strip (markers, name and sentence beneath) instead of chevron-and-box panels, and validate adds an info `SEMANTIC_EXHIBIT_AVAILABLE` (`details.from` `roadmap`, `fix.params.value` = the phases with `items` added). Phases with deliverables keep the boxes, which grow at most 1.6x their text; `pillars` / `stylish-panels` tiles hug their text and no longer grow toward 65% of the area.
- **2026-12-14 - Split slides are offered, ranked and ruled (go-slide-creator-lfvmz).** New info finding `SEMANTIC_SPLIT_AVAILABLE` (a slide whose figures sit beside prose, or a chart/table/image slide followed by its explanation, as a `regions` slide; ready `provide_value` patch, at most 3 per deck). `recommend_visual` ranks `regions` for a number or chart with its explanation, an image with text, and a table with a callout, with table and image region recipes. `get_started(task=brief)` adds the split pointer to its `cut_detail` line. `regions` draws its column seam rules by default (`divider: false` drops them); a stat-hero figure of several words ("EUR 11.2M") stays on one line while a size at or above its floor allows it. The `regions` copy-ready example is a chart with a stat and a text region.
- **2026-12-14 - Plain covers get a rule under the title; an executive summary stays drawn (behaviour, no schema change, go-slide-creator-8n3ai, go-slide-creator-zbsi4).** The cover accent of a plain title layout is a short `accent1` rule (a quarter of the title width, in its alignment) between title and subtitle, the subtitle moving down up to 14pt for air; the edge band remains only where the layout leaves no gap for the rule. `executive_summary` no longer binds implicitly to a template's plain text layout (an explicit `layout` still does): it renders as the `exec-summary` pattern, whose two-column form (4-5 points) sets supports at 16pt and narrows the lead column when every lead stays on one line.
- **2026-12-14 - Drawn slides sit on the template's own plain light layout by default; `page_numbers.skip` takes slide numbers and layout names (behaviour, go-slide-creator-qoirm).** With no `layout` and no `meta.layout_map`, pattern-drawn slides use a native layout with a title, a fitting content zone and a plain light page (ground read from the rendered background, not the name) instead of the synthesized Blank + Title; body slides on other grounds move to the same-named layout on the deck's ground; `meta.layout_map: []` opts out; a corner logo narrows the content zone. `chrome.page_numbers.skip` also matches a layout name or id and a 1-based slide number. `FONT_SUBSTITUTED_IN_PREVIEW` says "measured as" (the renderer picks its own face).
- **2026-12-14 - Title budgets at the rendered size; the gate counts only actionable findings (behaviour, go-slide-creator-gpsyz).** content-title budgets (`list_slide_kinds` budgets, `get_started`) are measured at the smallest size the render keeps (28pt floor for large template titles, previously 32pt) and report `lines: 1` for a one-line title strip; the quality gate's problem-slide share counts only actionable findings; TYPE_HIERARCHY_FLAT messages quote the measured sizes.
- **2026-12-14 - Text-led and small kinds are designed (go-slide-creator-7aa56).** `closing` takes `contact` and `date` (joined into the byline; the cover accent band is drawn as on `title`); `plain_list` with 3-5 items and a support line draws as numbered ruled rows (`pattern: exec-summary`, `layout: content` keeps native bullets); `sources` draws ruled numbered rows (dense run-in lines only when the rows do not fit); `cycle` ring labels beside their segment no longer repeat the badge number; `quote` pairs start at 24pt before stepping down; `bridge.unit` prints on every value label; `decision` shows no RECOMMENDED tag when every option is recommended; `kpi_snapshot` `delta` and `comparator` take up to 40 characters (`kpi-inline` keeps 12); `pillars` with 5 columns and a heading over 24 characters draw as two rows of cards.
- **2026-12-14 - Exhibit suggestions reach the walked path (behaviour, go-slide-creator-rzdmr).** `SEMANTIC_EXHIBIT_AVAILABLE` also offers `chart_insight` for a table of figures over periods, `risk_heatmap` for long risk names (names shortened, mitigation/owner columns to `notes`) and `raci` for bullet RACI pillars; exhibit and split suggestions are capped at 3 per deck, ranked by gain; `SEMANTIC_SPLIT_AVAILABLE` fires from a 60-character KPI takeaway. `validate_deck_spec` returns `template_hints` (layout_map, brand_risks) on a deck's first validate; `list_slide_kinds` with `fields:[brief|item_schema|item_schema_full|compositions]` and no `kinds` returns a 10-kind page plus `kinds_remaining` and `next_tool_call`; `examine_template` summary keeps at least four draft_layout_map entries; `recommend_visual` routes RACI, spectrum, workstream RAG, tiles and governance forums to their exhibit.
- **2026-12-14 - Covers bind to the template's artwork; topic titles are advice; more exhibit and split suggestions (behaviour, go-slide-creator-qoirm, go-slide-creator-rzdmr).** A cover (`title`), divider (`section`) and `closing` bind to the title-type layout that carries the most template artwork (pictures, graphic blocks, gradient pages; not logo-sized marks), on any master; with none, the primary master as before. `max_topic_title_pct` defaults to 0: `TITLE_NOT_ACTION` is advice and never blocks a render (a caller may still set it above 0). `raci` and the `raci-matrix` pattern take 2-12 roles (was 2-9). `SEMANTIC_EXHIBIT_AVAILABLE` also offers `status_board` (red/amber/green table or `name: status - comment` lines) and `spectrum` (ordered levels), for `plain_list` as well as `executive_summary`; `SEMANTIC_SPLIT_AVAILABLE` fires for a chart under a 60-character takeaway and a figure in a `plain_list` title over explanation lines. The 3-suggestion cap holds. A layout an author names also lists `executive_summary` and `plain_list` among the kinds it takes.
- **2026-12-14 - Unlabelled layouts are described, not named by number (behaviour, go-slide-creator-dgxkb).** A layout whose name is a number or generic word, is shared by several layouts of the template, or is contradicted by the measured page (a name saying "white" on a dark ground) is labelled "description (id)" on every surface that names a layout: `examine_template` (`layouts[].name`, `layout_index[].name`, with `original_name` and `intended_use_source`), `template_hints.layout_map`, `list_slide_kinds`, layout suggestions, `SEMANTIC_PATTERN_NOT_AVAILABLE`, `SEMANTIC_LAYOUT_ROUTE` and `recommend_visual`; a slide's `layout` accepts the id, the original name, the alias or the label. The engine writes the description from measured facts (`intended_use_source: measured`). The first `validate_deck_spec` on such a template returns `template_hints.layout_labels` (ids, measured facts, a contact-sheet PNG path or `sheet_note`, and the call to make); `examine_template` takes `layout_descriptions: [{layout_id, description}]`, checks each against the measured facts (rejects "white" on a dark ground and "photo" with no picture; 60-character cap) and stores the accepted ones (`intended_use_source: vision`, plus an alias) in `<template>.metadata.json`, or for an embedded template in `<cache>/layout-labels/<name>-<hash>.json`. The .pptx is never written.
- **2026-12-14 - One component no longer carries every list (behaviour, go-slide-creator-amj2v).** `exec-summary` sets its bold lead at 18 / 16pt over a 14 / 12pt support (ladder 18/14, 18/12, 16/12; 14/12 only as the last resort) and the lead takes the darker of dk1 / dk2, so the lead is never no larger or paler than the detail. New override `exec-summary` `overrides.marker`: `number` (default) or `dot` (an open list: accent dots, no rules); `plain_list` draws with `marker: dot`. `decision` with 3-4 options that each have a detail (label up to 60, detail up to 180 characters) draws side-by-side `card-grid` cards instead of the grey numbered strip; five or six options, or options without a detail, keep `numbered-step-strip`. Takeaway and decision bands keep their last two words together, so a short word such as a year never wraps alone. New `analyze_deck_rhythm` recommendation code `component_repeated`: one pattern draws three or more of the content slides of a deck of six or more, adjacent or not (not already `motif_dominant`); `recommended_break_patterns` is the patch.
- **2026-12-14 - Layout labelling asks only on a real ambiguity, once, and writes where the agent writes (behaviour, go-slide-creator-420xj).** Every unlabelled layout is named by measurement with no action from the agent; layouts whose description collides are told apart by where their slots sit ("title left", "body right", "2 bodies side by side"). `template_hints.layout_labels` (and `get_started` `template.layout_labels`) now appears only when two layouts of the deck's own master family, without a picture slot, still read the same yet place their slots differently; it names at most 4 of them as `{id, name, measured}`, stays under 800 bytes and is returned once per template and server process (a deck that resends its whole spec every validate no longer meets it again). The contact sheet and its layout previews are written to `<output>/layout-labels/` (never a cache folder the agent cannot write to), and `examine_template layout_descriptions` stores accepted descriptions in `<template>.metadata.json` beside a user template, or for an embedded or read-only template in `<output>/layout-labels/<name>-<hash>.json`, read back by the next session on the same output folder. The user cache folder is used only when the server has no output folder. Layout previews fall back from ImageMagick to poppler's `pdftoppm` when ImageMagick cannot read the PDF or is not installed, and the preview cache sweep no longer removes a set another build is still writing (the cause of the `magick: unable to open image` sheet failure on a 126-layout template).
- **2026-12-14 - Type grows before spacing (behaviour, go-slide-creator-7fn58).** The engine source line is 10pt (was 9pt; the type scale's footnote step). `pyramid` tier labels set at 24 or 18pt when every tier holds them (the top tier is 40% of the width, was 34%); `cycle` outside labels take 24, 18, then 14pt while every row fits and no word breaks; a `bridge` label band may take a quarter of the chart (was 22%), so 14pt labels fit under six columns; the notch of a chevron or pentagon keeps its depth when the composition zoom grows its row, so a taller process band holds larger labels; a strategy house keeps the grown type step when it settles under the gable without spare breathing room. No new finding code or field.
- **2026-12-14 - Chart and timeline vocabulary (behaviour, go-slide-creator-pe5c2).** Dated `timeline-horizontal` stops are placed to scale with eased close dots and a `//` break on a compressed long jump. A bar chart with no `highlight` keeps the series colour on every bar (no last/largest default); a title or takeaway naming exactly one category highlights it. Pie legends sit beside the pie in short wide panes. A bar chart `series[]` entry may carry `type: "line"` (combo_chart: columns plus a line, secondary axis for rates). New info finding `SEMANTIC_REFERENCE_LINE_AVAILABLE` (a benchmark/target figure in a chart_insight's text with no reference_line; `provide_value` patch for `chart.data.annotations`, at most 2 per deck).
- **2026-12-14 - A chart_insight carries series types into the combo chart (verified, go-slide-creator-pe5c2).** `series[].type` `"line"` or `"bar"` on a `chart_insight` or `regions` bar chart passes semantic validation and compilation unchanged and renders as columns plus a line (a rate series on a secondary axis); pinned by `TestCompileChartInsightCarriesSeriesTypeIntoTheComboChart`. No schema change.
- **2026-12-14 - get_started takes template_path (additive, W22RED).** `get_started` accepts `template_path` (+ `base_dir`) like every template-reading tool, for the same `template.layout_map`, `brand_risks` and `agent_notes` on a bring-your-own .pptx; `template` and `template_path` together are refused. The fix kind `add_layout_map` (emitted with the draft `/meta/layout_map`) is registered as advisory: paste `fix.params.value` at `fix.params.path`, or omit it; `repair_slide` does not apply it.
- **2026-12-15 - Covers may take any palette the template ships; drawn slides rotate over the template's own pages; a lone statement may sit on a dark page (behaviour, W23LAYOUT, go-slide-creator-qd93p).** The cover rule (a bare primary title layout, a title-type layout with the same title and subtitle slots, the slide's own text measured to fit) no longer requires the alternative to share the primary's theme colours and fonts: a dark or branded opening on another master is the template's own cover. When a template paints more than one plain title-only page on the deck's ground (another accent band, a second master's rule), slides drawn by a pattern, shape grid or composition that name no layout sit on the default page for text, lists and cards and rotate over the other pages for exhibits (chart, table, KPI, process, timeline, comparison); a page whose thin lines run through the content zone, a text page, a page with a picture, chart or table, and a page on another ground are never rotation targets. A drawn `big_statement`, `quote` or `stat` takes the template's own plain dark page when it has one a drawn slide can sit on, never beside a cover, divider, closing or another dark page, and at most one dark page in four slides. `meta.layout_map: []` opts out of all of it. No schema change, no new code; shipped-template output unchanged.
- **2026-12-15 - KPI cards carry the zone (behaviour, go-slide-creator-n6k8h).** `kpi-Nup` `overrides.style` gains `cards`: tiles grown to 90% of the content area (at most a 4:5 portrait), the value starting in the upper third, the caption under it and a delta / comparator line anchored to the foot by space under the caption; peers share one value offset and one caption size; a row with an icon cell keeps its hugging tiles. The `kpi_snapshot` kind compiles to `cards` (it was the open strip). `open` and `tiles` are unchanged.
- **2026-12-15 - next-steps zones (behaviour, go-slide-creator-n6k8h).** `next-steps` `overrides.zones` (`stacked` | `side`, default stacked) sets decisions and actions in two zones side by side: the numbered decision cards left (titles at most 24pt) and the ruled action table right, each a nested grid with no action, decision or meta text under 14pt; it falls back to the stacked layout when a zone cannot hold its content at that size. The `next_steps` kind sets `zones: "side"` whenever it has both actions and decisions.
- **2026-12-15 - Style polish (behaviour, go-slide-creator-dvvzd, W23STYLE).** A `status-board` legend names only the ratings and trend arrows the board uses; a `comparison` / `comparison-2col` highlighted column is set in dk1, bold, never the weaker dk2; a plain `cycle-ring` (no `highlight`, no `cell_accent_mode`) draws solid theme-accent segments with page-colour badges (a pale tint of a dark accent read as an off-palette blue); text on a pale tonal tint takes dk1 when dk2 is a mid grey that misses AAA; runs of spaces, tabs and no-break spaces in authored text collapse to one space (newlines, a lone no-break space, indents of multi-line text and path / svg / code fields stay); `comparison` / `prose_2col` on a native column layout share one text size across the columns; a layout with no footer slot ends content above the generator's own footer chrome (5.5 mm margin, absolute) and a footer rule drawn above the footer placeholders is the footer's top edge.
- **2026-12-15 - List treatments (additive, go-slide-creator-hlzxw).** `exec-summary` takes `overrides.layout` (`rows` default, `cards`: four or five short points as a card grid); `values.points` stays 3 to 5. `plain_list` and `executive_summary` choose the drawn treatment from their items (cards for four or five short items, the `metric-list` stat list for figure-led items, rows otherwise) and never repeat the previous slide's treatment when another fits (`slides.Input.PrevList`). The exec-summary bottom line is at most the lead's size and regular weight at or below the 18pt lead step; the stacked support of a three-point summary is 18 or 16pt; the lead column follows the longest lead; point rows share one height. Characterisation golden `exec-summary` re-recorded; pinned by `TestExecSummaryCardsLayoutDrawsAGridOfCards`, `TestPlainListTreatmentFollowsCountAndLength`, `TestCompileKeepsConsecutiveListsOffTheSameTreatment`.
- **2026-12-15 - Thin adjacent slides get merge advice (additive, go-slide-creator-nbnb0, W24ONBOARD).** New DeckSpec warning `SEMANTIC_RHYTHM_THIN_SLIDES` (in `explain_deck_spec` `rhythm_warnings` and every validate/render): two or more adjacent text-led content slides with under 40 body words each that make one idea (same kind or a shared title topic word) are named in `evidence.run`, with the advice to merge them into one `regions` slide. Never blocking, the engine never rearranges. Two worked example decks ship as MCP resources `json2pptx://example/numbers` and `/concepts` (+ `.png` contact sheet), named by `get_started(task:"brief")` (go-slide-creator-hmjpp).
- **2026-12-15 - Titles wrap instead of blocking; the quality gate is advisory; no finding advises a plainer kind (behaviour, go-slide-creator-soiwq, go-slide-creator-kkjeo, W24TITLE).** `TITLE_OVERFLOW` is an info (autofixed, no fix) when a content title wraps to two lines, its box grows down where the content zone has room and the type shrinks, and a non-blocking warning (`shorten_title`) only when it overflows at the 20pt floor; all content titles of a deck share the smallest size any needed. `QUALITY_GATE` is a warning that keeps its score: `validate_deck_spec` returns `ok` and `deterministic_ready` stays true when nothing else blocks, and the raw `generate_presentation` completion no longer blocks on the gate's aggregate reasons. Findings no longer suggest the kind's plain text layout (the `composition_patch` fallback is removed) or `a plainer layout`; `restore_visual` and readability refusals point to shortening, splitting or another composition of the same kind. `describe_finding` for `TITLE_OVERFLOW` and `QUALITY_GATE` says the same.
- **2026-12-15 - Framework navigator (additive, go-slide-creator-4sud6, W25NAV).** A `pillars`, `cycle`, `process` or `framework` slide with 3 to 7 items is followed, until the next section divider or framework slide, by slides whose titles name its items (the label, or a distinctive word of five or more letters that is not in the framework slide's or the deck's title; a label of three or more words needs two). With at least two such slides, each draws a strip of the items in the band above its title, right-aligned, with its own item lit in the theme accent and the rest muted, and the item's name at 8pt. Nothing is drawn where the band has no room, artwork or another shape is in the way. `meta.navigator: false` turns it off (the only new field). No finding. Pinned by `TestNavigatorFiresOnTwoFollowOns`, `TestNavigatorDrawnOnFollowOnSlides`.
- **2026-12-15 - Kinds fill a designer layout as `layout_page` does (additive and behaviour, go-slide-creator-unhiz, -i2z5m, -woreu).** A `layout_page` slot takes `{lead, bullets}` (a lead paragraph over a bullet list; the lead keeps the layout's own weight, the bullets take the template's glyph where the layout's level draws none). A kind bound to a designer layout keeps the layout's type size (a planned size below it is left to the render), fills a column-listed grid down its columns, puts a section's question in the layout's lead placeholder, fills a title slide's subtitle by role (the body under the title, never the date line) and a cover byline into the placeholder the layout prompts a date in; a `team` slide binds a photo layout without photos or a title, and a named layout is never refused over its title.
- **2026-12-15 - Table highlight switch, pyramid descriptions, header words, sibling sizes (additive and behaviour, go-slide-creator-fasjy, -8hraj, -lbr7u, -unhnw, TABLEFIX).** A `table` slide takes `highlight_rows: []` as "no highlighted row": the row a title or takeaway names is then not derived (unset keeps the derived highlight; nothing is highlighted by default otherwise). A `pyramid` tier written `Label: description` whose whole text does not fit inside its tier at 12pt keeps the label in the tier and sets the description beside it, on the tier row, instead of refusing the slide with `TEXT_BELOW_READABLE_MIN`. A table header word is never split across lines: the header type steps down (to 8pt) when a column is too narrow for its widest word. A body box that keeps the template size joins a fitted sibling at the smaller size. A grid on a layout of a second master takes that master colour map: a light layout under a dark first master no longer draws table text in the dark map ink (blank cells beside a takeaway).
- **2026-12-15 - Designer templates keep titles and bodies clear of artwork; a master brand mark is not a decision (behaviour, additive, go-slide-creator-7gndv, TPLDEFS).** `studio-rail`, `atlas-multimaster` and `harbor-artwork` were regenerated so no title, subtitle or body placeholder overlaps artwork on its slide (new template bytes and sha256). `template.brand_risks[]` entries gain `role` (`template_mark` when the template's own master draws the text or logo; absent for layout-only text), and `brand_risks_use` no longer asks the agent to have the user decide about a template_mark. The engine also keeps a title frame clear of a small logo, badge or corner mark the master or layout draws at its right (the frame ends one pad before the mark; the section tracker and sticker follow it), and starts a source line after a corner piece that sits on its left end. No new finding or field.
- **2026-12-15 - Option-matrix paired-copy finding names the longer field with the length it can keep; the matrix-2x2 tiles y-axis column is measured; kpi_snapshot value budget states the studio-rail measure (behaviour, GREENB).** A `table-highlight` (`option_matrix`) `BODY_TOO_LONG` for a name plus detail now reads "options[i].detail has 60 characters beside a 17-character name; it holds about N characters beside that (… pairs about M each …)" and its `max_chars` patch clears it by shortening that one field (the old patch shortened the name to the per-field figure and left a long detail). The `matrix-2x2` tiles style widens its y-axis column (12 to 18 percent) for a wide-faced template so an end label such as "Underserved" is never wrapped and shrunk. `kpi_snapshot` states "8 digits with 6 KPIs" (was 9) on the narrowest template, studio-rail, since its drawn content starts right of the title rail (RAILFIT).
- **2026-12-15 - `cycle-intake` loop label budget with three intake steps is 20 characters, not 22 (behaviour, green2 regression).** Bold labels are measured in the bold face now, and the rail layout of `studio-rail` (604pt wide) cannot hold a 22-character bold label on one line beside a three-step lane; `schema` text, `BODY_TOO_LONG` threshold and `docs/PATTERNS.md` say 20. Other counts are unchanged.
- **2026-12-15 - Default list_slide_kinds rows name aliases only for `cycle` and `kpi_snapshot` (behaviour, green2 regression).** The catalogue is capped at 6144 bytes and the four exhibit kinds pushed it to 6539; `required_aliases` now appears in the default catalogue for those two kinds, and for every kind with `kinds:[name]`. The embedded DeckSpec schema states `id`, `notes` and `sticker` once on the slide union instead of once per kind (same accepted fields).
- **2026-12-15 - Heatmap key follows direction, `decimals`; hub labels stay in the circle; a takeaway is not split at an enumerator and survives table continuation; a section question is drawn under a short title (behaviour, additive, go-slide-creator-gjvom, -drhlk, -ro8wh, -az13r, WPATTERN).** `heatmap` takes `decimals` (0-4: every cell prints that many decimals, so a source figure 0.750 keeps its zeros; unset keeps the fewest that show each value exactly), and its corner key reads "Darker = lower" for `higher_is_better` (the low values are the worse end, which the strongest tint marks). Type growth in a shape-grid cell now measures against the preset geometry's text rectangle (a circle's inscribed square), so a `cycle` `radial` hub label no longer grows past the circle and breaks a word. The lead/support split of a beside takeaway no longer ends a sentence after a one-letter or short-number enumerator ("b.", "1."), an initial, "e.g." or a title abbreviation. The continuation slide of a table that does not fit repeats the slide's `takeaway` and `takeaway_placement`. A `section` `question` on a divider whose title box is too short to share is drawn in a text box under the title when the slide has room, instead of being dropped with a pipeline warning. Output bytes change for the shipped templates only where a circle or other non-rectangular cell grew text, and for `heatmap` with `higher_is_better`.
- **2026-12-15 - Layouts drawn for a smaller canvas are scaled to the slide; stray template parts are dropped (behaviour, additive finding, go-slide-creator-mo1hc, -9ptir, WTPL).** A template whose masters and layouts fill a standard design canvas at most 60% of its slide width and 80% of its height (10in layouts on a 20in slide) is read and written with their geometry scaled to the slide; analysis reports the new review finding `TEMPLATE_CANVAS_RESCALED`. Template parts no relationship reaches and the package cannot type (everything under `[trash]/`, parts with neither Default nor Override content type) are no longer copied into the deck, so strict output validation no longer refuses `OPC_MISSING_CONTENT_TYPE_OVERRIDE` for a design-tool export's leftovers. Shipped templates are unchanged.
- **2026-12-15 - Title and closing pictures land on a picture layout; image_hero draws its title; merged image_case metrics are reported (behaviour, additive, go-slide-creator-miywk, -vgwnb, -04z57).** A `title` or `closing` slide with an `image` and no `layout` moves to the template's cover (closing) layout that holds one picture placeholder (same master and tone as the layout it leaves); a named cover layout with a picture slot is bound and places the picture (it was refused with `SEMANTIC_PATTERN_NOT_AVAILABLE`). Where no layout can hold the picture, `CONTENT_DROPPED` (`fix.params.cause: "no_picture_slot"`) is now a non-blocking warning that names `image_hero`, `image_case` and `layout_page`. The `image-hero` pattern takes an optional `title` (≤160), drawn in the scrim above the headline unless it repeats it; `image_hero` passes its slide `title` there. An `image_case` slide on a bound template layout without a `metrics` slot raises a `SEMANTIC_LAYOUT_ROUTE` warning at `/slides/N/metrics` when its metrics became plain text lines.
- **2026-12-16 - Density caps warn; a named layout is never refused over its title or zone size (behaviour, go-slide-creator-evhyx, -i2z5m, -365xi).** `regions` text budgets (heading, unit, caption, text body and bullets, table rows and columns, cycle labels) and an image callout label raise `SEMANTIC_DENSITY` as a warning instead of an error and the slide renders. A drawn slide whose `layout` names a template layout with a small content zone is placed on it with a `SEMANTIC_LAYOUT_ROUTE` warning that gives the measured zone; a kind-bound named layout (or one from `meta.layout_map`) whose title frame cannot hold the title keeps the slide and raises a `SEMANTIC_LAYOUT_ROUTE` info at `/slides/N/title`. Percent units: appending a value above 1 to fractions makes `chart.percent_scale_ambiguous` a warning; pin `input_scale` to keep the meaning.
- **2026-12-16 - Item icons; engine-drawn footer date box (additive and behaviour, go-slide-creator-46x5y, -0zvip, ICONSDATE).** `pillars`, `kpi_snapshot` and `process` items take an optional `icon`: a bundled icon name (`<name>` or `<set>:<name>`, installed sets included; `list_icons` lists them). A slide whose items carry icons or pictures is drawn as a row of columns over captions, an icon as a white glyph on an accent disc, a pure icon row with centred captions; an item with both `image` and `icon` shows the image; a layout that cannot take an icon is not bound, so it is never dropped. An unknown name is the blocking `ICON_BUNDLED_NAME_UNKNOWN` at `.icon` with `fix.params.did_you_mean`. On a master with no footer placeholders anywhere, `chrome.footer_date` is drawn in its own box at the right end of the footer span, next to the page number, in the footer line's font, size and colour, clear of logo and artwork; the left line is measured without it, so `CHROME_TRUNCATED` no longer reports a dropped date there.
- **2026-12-16 - Brand risks cover unused masters and unnamed corner logos; pillar budgets report together; numeric revision (behaviour, additive, go-slide-creator-uczkh, go-slide-creator-3o5om).** `template.brand_risks[].where` gains `unused_master` (text or a logo on a master no layout of the deck uses; in the file, not drawn) and a small picture (under 5% of the slide) counts as a logo whatever its name. A pillars slide over several house or panel limits reports them in one issue ("N limits exceeded: path: problem; ..."), not one per validate. `submit_visual_review` reads a numeric `revision` / `pptx_revision` as text, so the rejection names the revision to send. `panel_layout`, `icon_columns` and `icon_rows` as a slide kind suggest `pillars`. `SEMANTIC_RHYTHM_DENSITY`: a regions slide of at most 70 words and an option_matrix of at most 12 cells and 80 words count as medium, and an evidence-run message names the heaviest exhibit with its word count.
- **2026-12-16 - chart_insight takes insights_title (additive, go-slide-creator-tx871).** `chart_insight.insights_title` (string, at most 40 characters) names the label above the insight bullets instead of the default "Key Insights". The risk_heatmap legend and the takeaway_placement band with no insights were fixed earlier; a layout_page title of 150+ characters renders (TITLE_OVERFLOW info) and validate and render agree on a regions deck, so the refusal half of part 2 does not reproduce.
- **2026-12-16 - Cover byline findings (additive and behaviour, go-slide-creator-4gpoz, -i2z5m).** New review finding `COVER_BYLINE_NOT_PLACED` (`fix.params.cause`: `no_room_below_subtitle`, `overprints_sibling`, `overprints_subtitle`) replaces the uncoded generation warnings for a dropped or overprinting title-slide byline. A byline that states a date the cover layout already prints leaves that date out and raises `LAYOUT_TEXT_DUPLICATED` at the slide's `/byline`. The warning for a named layout that cannot host an image_case-style slot-bound slide no longer blames a picture placeholder the slide fills.
- **2026-12-16 - Mid-word title break on a named layout warns (behaviour, go-slide-creator-i2z5m).** The `SEMANTIC_LAYOUT_ROUTE` finding at `/slides/N/title` for a title the author-named layout's frame cannot hold is a warning, not an info, when a title word is measured wider than the frame (the renderer breaks it mid-word); it names a wider layout that can host the slide in `details.suggested_layout_id`. The slide still renders on the named layout.
- **2026-12-16 - layout_page reports unfilled layout text boxes (behaviour, go-slide-creator-5va5s).** A `layout_page` on a layout with its own text boxes (static text slots) that leaves a box unfilled raises `SEMANTIC_LAYOUT_ROUTE` at `/slides/N/slots` with `details.unfilled_text_boxes`, naming each box and the sample words it still shows; a warning when other boxes were filled, an info when none were.
- **2026-12-16 - Revisions bind to the template bytes they ran on; validate then render generates once (behaviour, go-slide-creator-qhhgv, -ubbkl).** A deck handle records the digest of the template file each revision ran on and the server keeps those bytes (content-addressed, last 8 templates). `restore` after the template file changed renders on the kept copy and says so in `warnings`; if the original is no longer held the warning says the restore is not faithful. Any later `deck_id` call warns once that the template file changed since the deck last ran on it. An unchanged spec sent again on a `template_path` keeps its `deck_id`. `render_deck_spec` after an unchanged `validate_deck_spec` reuses the validated deck instead of generating again.
- **2026-12-16 - Read mode is named where a projected deck spills (additive wording, go-slide-creator-eclv2).** In a deck without `meta.viewing_mode: "read"`, the `SLIDE_TEXT_DENSE` word-budget hint, a readability refusal ("text renders at Npt, below the Mpt minimum") and the warning that pages continued all say that `read` lowers the floors (body 12pt to 10pt, captions 10pt to 7pt) and raises the word budget to 110 for a deck read on screen or printed. Nothing is applied: read mode stays the author's choice.
- **2026-12-16 - A package of approvals draws no winner (behaviour, go-slide-creator-uc919).** A `decision` slide whose title or ask requests several approvals together ("resolutions", "approve all three"), or whose options all open with an approval verb (Approve, Appoint, Authorise, Delegate ...) with none marked `recommended`, is a package: no option carries the Recommended badge (a mark an agent put on one resolution is ignored) and the band shows the author's ask only. A title or ask that asks for a choice ("which option", "choose", "either", "option A") or any decision with a marked winner and no package cue keeps the recommended option. `plan_deck` gives the ask slot of an approvals brief the no-winner guidance.
- **2026-12-16 - comparison `highlight_column` works on 3–5 columns (additive, go-slide-creator-z6929).** On a three-to-five column comparison (the stylish-panels visual) `highlight_column` names a column header and that panel takes the accent header; an unknown header is a `SEMANTIC_REFERENCE_UNRESOLVED` error that lists the headers. Two columns are unchanged (`left` / `right` / a header); `highlight_row` and `connectors` stay two-column only.
- **2026-12-16 - Ranking claims, summary claim sources, bridge and option evidence (behaviour, go-slide-creator-atrj6).** `SEMANTIC_CLAIM_MISMATCH` also reads executive_summary points and bullets as claims, uses bridge columns and option_matrix details as evidence, and flags a highest / lowest / best / worst claim that contradicts the single labelled series of the slide's chart (`details.unit` is `ranking`).
- **2026-12-16 - Repeated lists across adjacent slides (behaviour, go-slide-creator-uczkh).** `SEMANTIC_DUPLICATE_CALLOUT` is also a warning on a content slide whose items / points / bullets share two or more lines, or 60% of their words, with the slide before it; `details.patch` removes the later slide.
- **2026-12-16 - `plain: true` on a slot list (additive, go-slide-creator-woreu).** A `layout_page` slot may be `{bullets, plain: true}` or `{lead, bullets, plain: true}`: the lines are written with no template glyph and no hanging indent (`buNone`, `marL=0`, sub-lines stepping in), typed `1.` prefixes kept as text. Unset, a multi-line list keeps the template glyph and a single flat line stays plain. A bare list slot is unchanged.
- **2026-12-16 - Two columns before a spill (behaviour, go-slide-creator-eclv2).** On a projected deck (`meta.viewing_mode` not `read`) an `executive_summary` or `plain_list` drawn as the exec-summary pattern that generation refuses for text below the readable floor is first redrawn as two columns on one slide (points over `body` and `body_2` of the two-column layout, `bottom_line` as the takeaway). Generation measures it; if either column still falls below the floor the slide goes back as authored and is split or refused as before. The render warns `slide N: ... drawn as two columns`. No new field.
- **2026-12-16 - Small-kind friction from the paired benchmark (behaviour, go-slide-creator-7aa56, go-slide-creator-hlzxw).** `raci` scores accept an en or em dash as the empty no-role mark it draws; `share_bars` with no `unit` draws `%` (an explicit `unit`, even `""`, is kept); `bridge` labels keep the most decimals any authored value carries (12.34 stays 12.34, up to four); an `architecture` tier `description` takes up to 240 characters (two lines for 3-4 tiers, wrapped, with `BODY_TOO_LONG` past the readable budget) where it used to fall back to bullets past 120; `plain_list` with six to eight short lead-and-support items draws as a card grid instead of bullet groups; `submit_visual_review` reports a finding with an empty `description` in `notes`; the MCP text synopsis of validate_deck_spec and render_deck_spec carries `template_conflict` when the `template` argument overrides `meta.template` (the argument wins, as in both tools' `warnings`).
- **2026-12-18 - n-part framework, lane architecture, five-up rows (additive and behaviour, go-slide-creator-y6wo8, go-slide-creator-pctbc, go-slide-creator-jy4s9).** `framework: parts` with `parts` (2-6 of `{name, description}` or `"Name: description"`) draws a framework of your own as `labeled-rows`, reachable from the `framework` kind. An `architecture` tier written `"Name: description"` (or a label-only object) is split into name and description; a stack with any description is drawn as lanes (name tab, description on a block, rails at the side) instead of flat bars, and a stack taller than the slide warns `BODY_TOO_LONG` (the per-count description budgets are gone). A process of three or four described steps drawn as numbered rows (descriptions over 90 characters) raises the info `SEMANTIC_LAYOUT_ROUTE`. `card-grid` draws five cards in one row when the headings hold, and an open grid's short last row is left-aligned unless `last_row: center`. A `team` member named like a stand-in ("Consultant 1") raises `SEMANTIC_WEAK_CONTENT`; a `quote` attribution loses its leading dashes.
- **2026-12-18 - Review template, patch upsert, footer date off, layout steering (additive, go-slide-creator-4u59p, -39384, -zyqn6, -8lvt3).** `render_deck_thumbnails` returns `review_template` (a fillable `submit_visual_review` skeleton with the allowed verdicts, severities and categories) once every slide is delivered; `submit_visual_review` takes `review_ref` without `pptx_path` and rejects unknown finding keys with `did_you_mean` (`note` is `description`). A `replace` patch on a missing field adds it; a patch error echoes the add op and states the addressing convention; `slide_indices` errors say 0-based. A `spec` that is a file path is `INVALID_PARAMETER`. `meta.chrome.footer_date: false` shows no date. `list_slide_kinds` budgets state every enforced schema length (a test pins it). A dropped unknown field or box on `layout_page` is a `warning`, not an error; `SEMANTIC_LAYOUT_BREADTH_NARROW` names the layouts used and unused and counts the other masters'.
- **2026-12-18 - Roadmap milestone placement, bridge axis (additive and behaviour, go-slide-creator-s8uxt, go-slide-creator-zluod).** `roadmap` phases take `milestone_at` (`start` default, `end`: the milestone stands on the boundary with the next phase); the milestone budget is quoted as one number per phase count (about 40 / 30 / 21 / 16) in the catalogue and the validate warning; phase cards are sized to their content. `bridge` and the `waterfall` chart cut the value axis when the steps are small against the totals and mark each total with a break band; value labels share one weight; a bridge unit over 3 characters or with a space is stated once, in the scale note.
- **2026-12-18 - Small render defects (behaviour, go-slide-creator-jy4s9).** `share_bars` with callouts on fewer than half the bars draws one note beside the chart naming each bar; `risk_heatmap` deepens its solid band until light ink reads at 4.5:1 and marks empty medium and high cells with an en dash; a `line` chart's category axis line runs the plot width instead of a dark stub from the first point to the last.
- **2026-12-18 - Findings an author can act on (behaviour, go-slide-creator-smnyh, -jbu6e, -memk3, -i2djn, -vdjlx).** `next_tool_call` carries a patch only when every value in it is concrete: an `<instruction>` or empty value is never offered, and the finding keeps its field, budget and accepted values (option_matrix unreadable scores: one `scale: "text"` op, named in the message). `meta.waivers` also takes advice codes (`SEMANTIC_RHYTHM_*`, `SEMANTIC_CLAIM_MISMATCH`, `SEMANTIC_REFERENCE_LINE_AVAILABLE`, `SEMANTIC_LAYOUT_ROUTE`, `contrast_autofixed`, `pattern_overcrowded`, ...), never a fit defect. `contrast_autofixed` on the template's own chrome is one finding with `occurrences`/`paths`. Rhythm: pillars, matrix kinds (risk_heatmap, matrix2x2) and option_matrix are their own visual families, not "comparison". `pattern_overcrowded` for comparison-2col and before-after fires above 22 cells (was 8). A claim equal to the difference or sum of two same-unit exhibit values is not a `SEMANTIC_CLAIM_MISMATCH`; a figure followed by a counted noun ("28 FTE") gets no `SEMANTIC_REFERENCE_LINE_AVAILABLE`. `layouts[]` hints name each layout in quotes, comma-separated, and only when a better host exists. A tree pattern slide (issue-tree, decision-tree) is never split by index and its parent error names the cause.
- **2026-12-18 - Matrix legends are captions (additive, go-slide-creator-hb7z4).** `raci` and `status_board` take `legend` (boolean, default true; `false` drops the caption). The legend is set at caption size under the table (it no longer grows with the table), lists only the R/A/C/I letters, ratings and trend arrows the matrix uses, and a `status_board` with worded ratings and no trend draws none; status-board columns hold a header word or rating cell whole.
- **2026-12-18 - RACI refusals surface and partial scores are accepted (behaviour, go-slide-creator-zmqzb).** The refusal ladder splits a `raci` by `activities`, never by `roles`, and leaves a role-header refusal (`BODY_TOO_LONG` at `values.roles[i]`, now measured at the 11pt readable floor and tried there before refusing) standing instead of replacing it with "requires one responsibility per role". A `raci` `scores` list may be shorter than `roles` (trailing roles draw the no-role mark; at least one score per activity); more scores than roles and a second `A` are reported together.
- **2026-12-18 - Sparse-slide remedy comes from the deck (behaviour, go-slide-creator-2wl9u).** The `add_detail_or_merge` remediation of `SLIDE_UNDERUSED` / `SPARSE_FILL` on a DeckSpec slide no longer says "add useful detail": its `hint` names the adjacent thin slide the slide can share a `regions` (or same-kind) slide with, else the optional fields its kind leaves empty, to be filled only from material the brief already holds. `next_steps` side-by-side zones set the decision cards from the table scale (at most 1.35x the action text) and its owner and date columns keep every word whole.
- Fit findings (`go-slide-creator-2wl9u`, `go-slide-creator-jbu6e`): the DeckSpec-surface `SLIDE_UNDERUSED` states one measure (`content_area_pct` of the safe content area, `threshold_pct`) whichever producer raised it, and its remedy names a fuller slide kind; `meta.waivers` on an advice code removes the finding (the waiver entry counts it); `validate_deck_spec` with `templates` reports `NO_EXECUTIVE_SUMMARY` / `CLOSING_WITHOUT_NEXT_STEPS` once in the envelope, not again in each template entry.
- **2026-12-29 - One page for a deck's drawn slides; titles clear of artwork (behaviour, no schema change, go-slide-creator-32fzf).** With no `layout` and no `meta.layout_map`, pattern- and grid-drawn slides no longer rotate over the template's pages (this replaces the 2026-12-15 rotation): they all take the one page that holds the most of them, so title position and chrome stay put. Cover, section, closing, image, layout-native and author-named slides bind as before. A deck on a large template can now raise `SEMANTIC_LAYOUT_BREADTH_NARROW` (info). Content title boxes are clipped off bands and marks, the running label clears artwork by 4pt, and pinned short-box titles join the shared title size (see `docs/FIT_FINDINGS.md`).
