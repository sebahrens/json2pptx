# Findings and repair decisions

`describe_finding` explains a code. Rationale: [docs/FIT_FINDINGS.md](../../docs/FIT_FINDINGS.md).

## DeckSpec findings (`validate_deck_spec`, `render_deck_spec`)

Each finding has `code`, `severity`, `blocking` (true exactly when severity
is `error`), `path` — a 0-based JSON Pointer into your spec, the
string a patch takes — `missing_path` when the field is absent
(`path` is then the parent) and `slide_number` (1-based; "slide N" in a message is that number, "slide index N" 0-based).

- **One entry per cause.** `occurrences` + `paths` stand for several
  findings: fix every pointer; `evidence.measured` / `allowed` / `text` and a
  budget in `params` are lists in that order if they differ.
  `TEXT_BELOW_READABLE_MIN` is per slide, `evidence.text` the text measured;
  on a `raw_json2pptx` slide `path` is the pattern value
  (`…/slide/pattern/values/…`). `symptoms[]` follow from the entry.
- **One remedy.** `message` says what to do in the fields of your spec,
  `remediation.primary` is the action: `apply_patch`, `shorten_text`
  (`max_chars` / `max_words`), `reduce_items` (`max_items`, `min_items`),
  `split_slide` (`max_rows`, `row`), `replace_value` (`did_you_mean`,
  `available`, `expected_shape`, `example`), `add_detail_or_merge` (`hint`: the thin neighbour to merge with, else empty optional fields;
  `SLIDE_UNDERUSED` / `SPARSE_FILL` / `SPARSE_SINGLE_ROW_FLOW`, render's
  `recommended_edit`); `next_tool_call` is the patch.
  `patch_verified: true`: the server applied that patch and re-validated: the finding is gone; send it unchanged. Without the flag a patch holds an `<instruction>`: write your own words. An over-full slide's message may end `— editorial cut, not a repair: …`; a layout-written label ("RECOMMENDED") is never yours.
- `SEMANTIC_PATTERN_DEGRADED`: per over-budget item (`params.max_chars`;
  `from` = the pattern whose budget was missed); an `error` when the
  fallback does not fit either; fixes shorten or split. `SEMANTIC_UNKNOWN_KIND` /
  `SEMANTIC_UNKNOWN_FIELD` carry `did_you_mean` (with `hosted_type`, the name
  was a chart or diagram type and `did_you_mean` is its host kind:
  `funnel` → `chart_insight`); the patch moves an unknown key to it, or removes it. `evidence.caused_by` names the dropped key.
- `SEMANTIC_EXHIBIT_AVAILABLE` (info): table/list/roadmap shaped like raci, status_board, risk_heatmap, org, spectrum, issue_tree (`fix.params.value` is the slide); `SEMANTIC_SPLIT_AVAILABLE`: figures + explanation as `regions` (`remove`: absorbed slide); `SEMANTIC_REFERENCE_LINE_AVAILABLE`: target unplotted; `SEMANTIC_CLAIM_MISMATCH`: text differs from exhibit (`details.evidence_path`).
- `QUALITY_GATE` (warning at `slides`, advisory: scores, never blocks) has no fix:
  `evidence.criterion` (`min_score` | `max_topic_title_pct` | `min_composition_score` | `max_problem_slides_pct`) and
  `evidence.counted[] {code, path}` are advisories to clear.
- `TITLE_OVERFLOW` never blocks: long titles wrap and share one size
  (floor 20pt): info (autofixed), a `shorten_title` warning only below it.
  Pinned-rail `TITLE_FRAGMENTED`: a warning, `suggested_layout_id`.
- `SLIDE_CONTINUED` (warning): split onto `(cont.)` pages; apply its remedy.
- Composition faults cost 25 points on their slide and count toward
  `max_problem_slides_pct` (decks under 12 slides need 5 problem slides to fail it); an approved `submit_visual_review` clears judgement blockers (TYPE_HIERARCHY_FLAT, TITLE_*, SPARSE_*, DECK_MONOTONY).
  `VERTICAL_IMBALANCE` / `HORIZONTAL_IMBALANCE`: PATTERNS.md → Placement.
  `LAYOUT_GEOMETRY_UNSUITABLE` (explicit `layout_id`, tiny area): `swap_layout` `blank-title`.
  `CONTENT_OVER_CHROME`: content crosses footer/logo/art: `set_max_height_pct`.
  `TEXT_WRAPS_NARROW`: 5+ lines of ≤3 words: cut to `max_words` or ≤`max_boxes` per row.
  `SIBLING_SIZE_MISMATCH`: peer labels at two sizes (`cells[].written_pt`, `rendered_pt`): shorten or use fewer.
  `EXHIBIT_FLOATING` / `EXHIBIT_TEXT_SMALL`: exhibit between empty bands / text far under its room: fill or merge.

## Raw-deck findings

Each finding has `{path, code, severity, action, fix}`; `fix` has
`kind` and `params`. `path` is a JSON Pointer that resolves in the
deck you sent (`/template`, `/slides/1/content/1/table_value/rows/0/2/conditional/rule`,
`/defaults/table_style/style_id` for an adopted default,
`/slides/1/base/…` in a `split_slide`, `/structure/sections/0/slides/2/…`); a
field to add has its future pointer. `slide_number` is the
rendered slide, 1-based; a tool's `slide_index` = `slide_number - 1`.
A pattern text-budget warning (`BODY_TOO_LONG`, `HEADLINE_TOO_LONG`, `TEXT_EXCEEDS_SHAPE`) naming one value has its pointer as `path` (`/slides/N/pattern/values/2/big`, `…/values/steps/3/label`) and,
when it states a budget, `fix: {kind: "rewrite_field", params: {path,
max_chars, pattern}}`: rewrite that field yourself within `max_chars`.
`NODE_LABEL_TOO_LONG` (label inside a `cycle-nodes` / `radial-hub` circle):
apply `fix` (`remove_key` `labels`: labels move outside).

### What to do with a finding

- `refuse`: the engine cannot safely produce the result.
  Repair the source and validate again; a written artifact is not success.
- `shrink_or_split`: the content needs more room or less text. Preserve facts;
  split the slide or rewrite copy, never truncate blindly.
- `review` / `info`: a judgment for the author; inspect the render.
  `fit_overflow` at `info` (one per slide): a `shape_grid` cell fits only
  through a stored autofit scale (its size differs by renderer).
  Apply `fix` (`reduce_cell_text`: `cell_path`, `max_chars`; `cells` lists
  every affected cell) or give the cells height.

`score_deck` classifies a finding as `pattern_choice` (a different visual
family), `rendering` (fit, geometry or contrast repair) or `content` (e.g.
`TITLE_NOT_ACTION`, `TITLE_TOO_LONG`: better title, evidence, labels, copy). `DATA_WITHOUT_SOURCE` (review: unsourced
chart, KPI / stat or figures table / matrix / comparison) is one:
set `slides[N].source` (`fix.params.field: "source"`), a chart `footnote` or
a deck default (QUALITY.md §5); never invent one.

Storyline gate (`score_deck`):
`takeaway_missing` → require_takeaway_on_charts; `TITLE_NOT_ACTION` (over 15
words, stock label, no verb/number, or `topic_label`: a ≤4-word label over a
`takeaway`; `fix.params.reason`) is advice
(`max_topic_title_pct`, default 0, scores it); `NO_EXECUTIVE_SUMMARY` (6+ slides) and
`CLOSING_WITHOUT_NEXT_STEPS` ("Thank you" closer, no ask) → require_storyline.
`SLIDE_TEXT_DENSE` (>6 bullets, >80 words) and 80-word `BODY_TOO_LONG` cost score, never block.

On raw decks, `propose_repairs` turns findings into executable `directives`
and `advisory[]`. The vocabularies are `get_capabilities(sections:["vocabularies"])` `repair_fix_kinds` (params in
`repair_fix_kind_params`) and `advisory_fix_kinds`. `repair_slide` applies
one slide's executable directives. A
`fix.kind` needing human judgment makes
`repair_slide` return `advisory_fix_kind` with alternatives.

Text-reduction fixes refuse (`semantic_review_required`) if they would
erase a number, unit, negation or qualifier. A fix aimed at the wrong
structure returns `wrong_kind_for_target` and a `next_tool_call` with the right kind/path. A finding on a pattern or `compose` cell is at the value
behind it (`…/pattern/values/2/small`); `repair_slide` takes it as
`cell_path`. A split must leave **both** halves valid.

`validate_input`, `generate -dry-run`, `generate_presentation` and CLI
`generate` give one verdict: what one refuses all refuse, same code and
path, before writing. `INVALID_SLIDE` names the field
(`/slides/N/overlays/K`, `…/content/M/link`, `…/source_link`); a chart or
diagram that cannot render is `diagram_render_failed` (not a missing rasteriser).

A generation refusal for unreadable or lost text (`TEXT_BELOW_READABLE_MIN`
et al.) names the slide (1-based), its pattern or diagram and the authored
path; `validate_input` with the target template reports it as an error first. CLI `--partial` skips the refused slide and reports
`CONTENT_DROPPED` with `fix.params.cause` and `refused_path`.

`CONTENT_DROPPED` is `action:"refuse"` (an error at `/slides/N/content/M`
that `validate_input` reports and generation refuses on) only for
`cause:"placeholder_not_found"` or `"placeholder_occupied"` (two blocks on
one placeholder); `fix.params.options` lists the remedies (`split_slide`,
`choose_layout`, `retarget_placeholder`, `merge_blocks`). `box_too_narrow`
(a chip narrower than a word): the block moves to a box that holds it
(`placeholder_remapped`), else a blocking warning. `no_picture_slot`: no picture layout (non-blocking; try `image_hero`). Words break only after
`-` or `/`; one too wide at the floor is `placeholder_overflow`. Charts and
diagrams share the native 12pt (`present`) floor at their placed size: a
crowded diagram shows `diagram.text_overlap` instead of shrinking, and text
still below the floor is a `TEXT_BELOW_READABLE_MIN` refusal
(`simplify_or_enlarge_diagram`): enlarge the cell or cut categories.
`strict_fit` promotes fit and chart findings; trust the returned
severity/action.
