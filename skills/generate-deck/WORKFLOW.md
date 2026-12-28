# Workflow: Plan → Vary → Render → Repair

The default path authors a semantic **DeckSpec**. Raw `PresentationInput`
steps (skeletons, pre-emit checklist, `validate_input` / `strict_fit`,
`repair_slide`) are in [RAW_PATH.md](RAW_PATH.md); the review protocol below
applies to both paths.

---

## Phase 1: PLAN — storyline first

1. **Ghost deck.** Write the action titles alone, in order, and read them as
   the whole argument (QUALITY.md). Show them unless the user wants the finished deck.
2. **Draft the spec.** For more than four slides call `plan_deck` with
   `format: "deckspec"` (response fields: DECKSPEC.md → Plan the narrative;
   `structure` chapters for 8+ slides). Place every `unplaced_facts[]`
   entry, sharpen the drafted titles and fill the
   fields from `list_slide_kinds`. Region clauses ("left a line
   chart; upper right a KPI") draft a `regions` slide whose slot lists each
   region's `path`, `role`, `kind` and clause; `unsupported_regions[]` names
   what it could not.
3. **Template.** `list_templates` gives names (`fields:"names"` suffices), `canonical_layout_ids`, and `color_roles`. Set
   `meta.template`; leave `meta.accent_strategy` at `primary` unless Phase 2
   → Accent monotony says otherwise. Fill with `color_roles.primary_fill`;
   text on an accent fill uses `color_roles.ink_on_accent[accentN].ink`. With `fields="full"`,
   `accent_usage_guide` gives each accent's role (with
   `accent_usage_guide_derived: true` keep to `primary_fill` and `semantic_accents`, never a `near_background_accents` entry for text).
4. **Chapters.** Use `structure.sections` (with `auto_agenda` for two or more
   sections) instead of hand-made dividers; the engine numbers them.
5. **Chrome.** Page numbers and the date are on by default; set `meta.date`;
   add confidentiality / client in `meta.chrome`.
   Chrome fills the layout's own `ftr`/`dt`/`sldNum` placeholders; a layout with none draws none if its master's others do.

Outline to show the user:

```
Deck: [title] · Template: [name]
  1. [kind] — [action title] — [facts it carries]
  2. …
```

### Layout coverage requests

When the brief asks to showcase layouts, plan the argument first, then
set `meta.required_layouts` and resolve `layout_coverage.missing`
(DECKSPEC.md). A `blank-canvas` slide's title goes in the raw `headline`.

Without hints, `image_case` (no callouts), `prose_2col` and similar kinds bind to a
template's picture and two-content pages when the text fills and fits them (≤80 words a column)
(`image_case` metrics become text lines; the eyebrow leads the heading).
Drawn slides keep one title position (an agenda may take the side-title page).

### A template you bring: steer the layouts once

`get_started(task:"brief", template)` returns `template.layout_map` to paste and
`brand_risks` (`role: template_mark`: the template's own mark, mention once). `examine_template` adds `kinds[]` per layout
and `unreached_layouts[]`. `template.layout_labels` (look-alike layouts, sheet PNG, asked once): look, send `examine_template layout_descriptions`. Keep the entries that fit, fix the rest, set `meta.layout_map`, or store it:
`onboard-template T --layout-map f.json` keeps the entries whose probe slide is
clean (`stored_layout_map`); decks then need none. Example:
`[{kind: photo_grid, layout: "Team 4", slots: {item_1.image: image, item_1.text: body_2}}]`.
`slots` maps a slot of the kind (`list_slide_kinds(kinds:[k])` `layout_slots`) to a box id
(`list_slide_kinds(kinds:["layout_page"], template)`; `layout_pages_no_boxes`: static pages); whole, or
omitted to derive. An unknown layout, box or slot is refused. A slide the layout cannot hold keeps its pattern with a
`SEMANTIC_LAYOUT_ROUTE` warning: map another layout for that count.
Fills inherit the layout's bold, alignment, size and bullet glyph. Peer `regions` share body and heading size; text beside an exhibit is top-aligned. A named layout is kept whatever its title or zone size (noted; a long title wraps); it binds title/section/closing by its title frame; `plain_list`/`pillars`/process map item by item onto its text grids or icons; `team` folds role into bio.

### One slide or several: spatial planning

Views proving the *same* action title (trend, KPIs, dated plan) may share a
slide as regions; a conclusion the title does not
state gets its own slide (QUALITY.md §3). One visual stays the default.
Prefer `kind: regions` (DECKSPEC.md). When its region kinds cannot express
the slide (pattern panels, quotes, diagrams), make only that slide
`raw_json2pptx` and start from `list_slide_kinds` `kinds:["raw_json2pptx"]`
→ `composed_example` (line chart beside a `metric-list` KPI column above a
`timeline-horizontal` footer; swap title, data, source).

| Need | Use |
|------|-----|
| Regions, each a whole pattern or chart, proving one title | slide `compose`: each `segments[]` entry holds one `pattern`, one `diagram` (svggen; give it `alt`) or a nested `compose` |
| A small block inside a grid or pattern cell (`kpi-3up` in a `matrix-2x2` quadrant) | cell-level `pattern` / `grid` (RULES.md 6c) |
| More table rows than one slide holds | raw `split_slide` (`split.by: "table.rows"`) paginates; it never combines views; `compose` never paginates |

- `direction: "horizontal"` (side by side) or `"vertical"` (stacked); nest a
  `compose` for chart | KPIs above a footer (≤ 8 segments, depth 3, 12
  leaves).
- `size_pct` is a segment's share of width / height; omitted shares split
  equally (stacked: a chart/image takes the text's slack),
  `smart_compose: true` balances by content. Main evidence gets the largest share. `gap` is in points (default 8).
- One action title and one slide `source` cover every region; each chart
  region's title names measure and unit.

Each segment is fit-checked in its own rectangle (`BODY_TOO_LONG` names
`segment[i]`): cut copy or add share, do not shrink type.

Reject a plan with an isolated numeric divider, an untitled visual canvas,
one slide per required layout, or only bullets and coloured rectangles.

---

## Phase 2: VARY — check the sequence

The compiler picks patterns and layouts per kind; your job is the sequence.
`explain_deck_spec` (full profile) previews each slide's resolved visual
without rendering, and `analyze_deck_rhythm` accepts the `deck_id`.

- No visual family and no motif three times in a row (`longest_run`,
  `motif_runs`: `kpi-4up` → `stylish-panels` → `icon-row` are three rows of
  open columns, whatever the patterns), and no motif on more than half the
  content slides (`dominant_motif`); follow a dense slide (table, grid) with
  a light one (stat, quote, section; `SEMANTIC_RHYTHM_DENSITY` names the
  spot: `evidence.insert_before`).
- Clear `analyze_deck_rhythm`'s narrative, run codes
  (`break_run`, `break_motif_run`, `motif_dominant`, `component_repeated`,
  `continuation_interrupted`) and accent codes (`accent_heavy_slide`,
  `strong_accent_run`): see RAW_PATH.md.
- `composition_score < 70` or `longest_run ≥ 3`: change the middle slide's kind,
  not its content.

### Pattern monotony (deck-level)

Break runs with a family that fits the content (card-grid →
comparison-2col → stat-hero → matrix-2x2 → icon-row); a stat or quote only
for one number or one stakeholder voice, never filler. A split exhibit
titled `… (1/2)` / `… (2/2)` (or `(cont.)`) is one slide for every run check;
keep parts adjacent (`continuation_interrupted`, `SEMANTIC_RHYTHM_CONTINUATION_SPLIT`). Appendix back matter is exempt from
`break_run`, `DECK_MONOTONY`, `SEMANTIC_RHYTHM_MONOTONY` (remedy: change one slide's kind to another family).

### Accent monotony

- `primary` (default) is the safe choice for any length: one brand accent;
  keep grid cells `uniform` unless they show ordered or graded data.
- `section-keyed` gives each chapter its own accent: use it with
  `structure.sections` / section dividers.
- `rotate` cycles pattern slides through the template's **safe** accents only
  (readable under light text, not the negative accent, not a grey or pastel
  slot); validation reports the excluded ones once (`ROTATED_ACCENT_UNREADABLE`,
  info). Use it only with three or more such accents and many pattern slides.

Do not switch strategy to move `accent_balance`; judge the render.

---

## Phase 3: RENDER

`validate_deck_spec` → `render_deck_spec`; fix blockers at their `path`.
The first validation reports everything knowable even when a slide does not
compile: fix every finding in one pass, then re-validate. `deterministic_ready` is no approval. Retain `deck_id`; revise with `patch` and re-render
`changed_slides`.

---

## Phase 4: REPAIR — review every slide

Validation is not verification. Contrast auto-fix, wrapping, clipped text and
the wrong visual show only in pixels. **Images are truth.**

1. **Render.** `render_deck_thumbnails` for every slide of the current
   revision at the default density. When text of 12pt or less cannot be
   read, send the response's `larger_render` (that slide at
   `density: 100`). A
   response lists `remaining` slides: send its `next_tool_call` —
   every slide needs an image you looked at; `preview_slide_wireframe` never
   counts. No render tooling (`get_started.runtime.render_available: false`)
   → deliver as **UNREVIEWED** and say so.
2. **Score each slide against the rubric.** No deck size is exempt.

   | # | Check | Fails when | Severity |
   |---|---|---|---|
   | 1 | Action title | a topic label, > 2 lines, or no number where one exists | P1 |
   | 2 | Body proves the title | content argues something else or restates the title | P1 |
   | 3 | Readable | clipped, overflowing or overlapping text; text under ~10pt at viewing size | P0 |
   | 4 | Contrast | text hard to read on its fill; surprise grey from auto-fix (RULES.md 16) | P1 |
   | 5 | Aligned | edges, baselines or columns visibly off the grid | P2 |
   | 6 | No orphans | a lone word on a line, a one-item bullet list, an empty cell or placeholder | P2 |
   | 7 | Balanced whitespace | content crammed in one corner or a strip floating in white space | P2 |
   | 8 | Meaningful accents | colour that encodes nothing, or highlights the wrong item | P2 |
   | 9 | Evidence | chart without units/axis label, data without `source`, no `takeaway` | P1 |
   | 10 | Native slide composition | decorative web UI dominates the content (RULES.md → Native slide composition) | P1 |

3. **Record it.** Every failed check is a finding on that slide in
   `submit_visual_review` (`{severity, category, description, location}`:
   `severity` P0–P3 and `category` from the tool schema's enums — whitespace
   is `layout_balance`; any other value is rejected and nothing is
   recorded). `slides[].verdict` is `approved` (default), `changes_requested` or
   `inconclusive`. A P0/P1 finding makes the deck verdict
   `changes_requested`; approve only when all ten pass. For check 10, name
   the needless UI element and a repair that preserves its content.
4. **Repair.** Edit the spec at the finding's `path` (or the field the
   rubric names), send `deck_id` + `patch`, re-render and follow the
   render's `next_tool_call`: once thumbnails were delivered it is
   `render_deck_thumbnails {pptx_path, known_hashes}` over the whole deck
   (before that, `slide_indices: changed_slides`); an unchanged slide
   returns no image. Re-check the changed slides, then
   review the whole final revision once and submit. CLI: `json2pptx render-thumbnails
   deck.pptx --out-dir slides/ --known-hashes <hash>,<hash>`.
   Deterministic repairs: RAW_PATH.md; finding semantics:
   [FINDINGS.md](FINDINGS.md).
5. **Loop cap.** Stop after **three** repair rounds. If slides still fail,
   hand back the deck with the open findings listed per slide rather than
   looping or declaring it done.

Do not tell the user the deck is done until the final revision's review is
submitted and approved, or you have said exactly what could not be verified.

---

## Automated vision QA (`inspect_slide_images`)

`inspect_slide_images` (CLI `json2pptx inspect`) runs a vision QA pass on
rendered images: per-slide findings with `suggested_fixes[]` mapped to
`repair_slide` kinds (P0/P1 → `error`); without `ANTHROPIC_API_KEY` it is
`mode:"heuristic"` (all P3). About 60% of its layout flags on correct decks
are false positives: P2/P3 are advisory, and it never replaces your own look.
