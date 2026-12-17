---
name: generate-deck
schema_version: 5.7.0
description: >-
  Create or revise PowerPoint decks with json2pptx. Apply template-aware
  authoring, validation, rendering and visual review.
---

# Deck Generation Skill

**Visual standard:** Apply [native slide composition](RULES.md#native-slide-composition).

Call `get_started(skill_version:"5.7.0")` first. On `skill_warning`,
run `json2pptx skill install`.
No render tooling: deliver **UNREVIEWED**. `get_started(tool:"<name>")` returns a full schema (`tools/list` is abridged).
Own template: `get_started(task:"onboard-template")`; 20+ layouts: `onboard-template` CLI.
For authoring, pass the chosen `template` or `template_path` and `base_dir` to `get_started(task:"brief")`. Follow its template-bound calls, then render with the validated `deck_id`.

**Completion:** Render and inspect every slide of the CURRENT revision with `render_deck_thumbnails`. After repairs, re-render and inspect changed slides with `slide_indices` (`copy_to_output` saves PNGs), then pass the whole shipped revision once.

**Read before authoring:** [QUALITY.md](QUALITY.md) — ghost deck of
titles first, action titles with the key number (aim for two lines on wide layouts),
one message per slide, a `source` on every evidence or
figure-comparison slide (deck default: DeckSpec `meta.source` / raw top-level `source`), and the
message → visual table. `score_deck` flags storyline faults
(`takeaway_missing`, `TITLE_NOT_ACTION`, `NO_EXECUTIVE_SUMMARY`,
`CLOSING_WITHOUT_NEXT_STEPS`, `DATA_WITHOUT_SOURCE`, `SLIDE_TEXT_DENSE`: [FINDINGS.md](FINDINGS.md)). A deck with topic titles is not finished. Back matter: `appendix: true`. Keep `accent_weight: "strong"` patterns
(`list_patterns` full) to two in a row.

**Takeaways are optional:** add `takeaway` for a "so what" the title lacks. An exhibit slide (table ≤4 columns, bridge ≤5, comparison, option_matrix, pillars, matrix, heat map, architecture) draws it beside the exhibit as a lead plus ≤3 support points; `takeaway_placement: band` keeps it under the content. KPI slides keep the band unless `beside`; a table or KPI takeaway over 280 characters becomes a regions slide (info `SEMANTIC_SPLIT_AVAILABLE`; `band` opts out).

**Lead and accent:** `subtitle` on a content kind is a lead line (≤140) in the layout's subtitle box, else under the title. `==phrase==` in a title, bullet or body sets it in the template accent; `**bold**` stays.

**Derived marks (no fields):** a phase-roadmap description naming a dated freeze/deadline/decision/go-live/gate becomes the milestone marker; a KPI caption ending "up from X"/"vs Y" becomes the comparator line with an arrow; a table row or bar category named by exactly one of title/takeaway/insights is highlighted unless you set a highlight. Slides after a pillars/cycle/process/framework slide whose titles name its items get an item strip. `icon` (`list_icons` name) on a pillars/kpi/process item draws a glyph disc.

## Choose the authoring path

<!-- workflow-contract:start -->
Default for content-bearing decks: author real content as a DeckSpec; call `list_slide_kinds` → `validate_deck_spec` → `render_deck_spec`. Revise a DeckSpec with `deck_id` + `patch` on `validate_deck_spec` / `render_deck_spec`. Use the raw PresentationInput path only when the spec cannot express a needed feature or the source deck is already raw; on that path, inspect chosen patterns with `show_pattern` / `expand_pattern`, then call `validate_input` (with `fit_report: true`) before `generate_presentation`. `make_deck` creates an exemplar skeleton, never a publishable deck. On either path, render every slide of the final revision and inspect its image before approval.
<!-- workflow-contract:end -->

A **DeckSpec** uses `meta` and `slides[].kind`, or chaptered `structure`.
`get_started(task:"brief")` returns the `sequence` and callable `hidden_tools`. `plan_deck` with
`format:"deckspec"` drafts the storyline. `list_deck_archetypes` and
`explain_deck_spec` plan its structure and check its rhythm.
`list_slide_kinds` lists kinds; `kinds:[chosen]` returns copy-ready
examples, `fields` signatures and text budgets (DECKSPEC.md), `preview: true`
each example as an image. Then call `validate_deck_spec`,
`render_deck_spec`, `render_deck_thumbnails`, and `submit_visual_review`.
Edit the spec at a finding's `path` (or send a `patch_verified` `next_tool_call` as given); repeat ([FINDINGS.md](FINDINGS.md)). `layouts[]` (validate, render): each slide's layout, or why it is drawn and `try layout:` names for `layout`. Template page: kind `layout_page`; steer kinds: `meta.layout_map` (`[]` keeps synthesized pages; WORKFLOW.md). For a visual no kind
covers (gantt, swimlane, ...), a `recommend_visual` candidate carries
`data_contract` and a runnable `next_tool_call` (`render_deck_spec` with a
`raw_json2pptx` slide); rewrite its sample content first (TOOLS.md).
One measure across 2–6 groups, same periods: `small_multiples`
(RULES.md 10i). Share a slide only for views proving one title.
Prefer `kind: regions`; only when its region kinds cannot express the
slide, make that one slide `raw_json2pptx` ([WORKFLOW.md](WORKFLOW.md) →
spatial planning). Read [DECKSPEC.md](DECKSPEC.md) for budgets,
degradation, required-layout coverage, handles, and revision rules.

Use raw `PresentationInput` only for a feature the semantic schema cannot
express, a targeted low-level repair, or an existing raw deck. Read
[RAW_PATH.md](RAW_PATH.md) first; its preconditions are **not** universal
DeckSpec requirements. The raw path is `recommend_visual` (visual
unclear) → `list_patterns` / `show_pattern` → `expand_pattern` →
`validate_input` → `generate_presentation` → render and inspect;
`get_input_schema` has the raw fields. How patterns fit text and
report `BODY_TOO_LONG` / `TEXT_EXCEEDS_SHAPE` is in [PATTERNS.md](PATTERNS.md);
Read `segment_fit` constraints on recommendations (TOOLS.md).
Patterns spend at most one solid accent block, in `color_roles.primary_fill`.

Both render tools return `deterministic_ready` (a precondition, not proof),
`publishable` (false on a fresh render), `blocking_reasons`
and `next_tool_call` (blocking fix, else `render_deck_thumbnails` →
`submit_visual_review` as `review_contract` shows; CLI: `review`). Submit a
verdict only after inspecting each current image; it never clears
blockers. A changed slide invalidates its verdict; image identity
(`content_hash`, `image_sha256`) is a pixel hash, so re-rendering an unchanged revision keeps images valid. Layout-review and rhythm findings are advisory: inspect their evidence. `describe_finding` explains a code;
`get_capabilities(sections:["vocabularies"])` `repair_fix_kinds` separates executable
repairs from advice.
For `preview_only`, save with `dry_run:false` and review. Check `publishable`
and `chart_exhibits[].edit_data` before handoff. Show one-period targets in an insight. Never fill gaps with zeros.
Keep required divider text when it fits.

## References, load when relevant

- [QUALITY.md](QUALITY.md): storyline and visual choice.
- [DECKSPEC.md](DECKSPEC.md): kinds, budgets, chapters, chrome, revisions.
- [WORKFLOW.md](WORKFLOW.md): Plan, Vary, Render, Repair; visual rubric.
- [RAW_PATH.md](RAW_PATH.md): raw validation, rhythm, assets and repair.
- [TOOLS.md](TOOLS.md): MCP discovery and composition recipes.
- [RULES.md](RULES.md): grid, chart, table and contrast rules.
- [PATTERNS.md](PATTERNS.md): pattern placement and capacity; live schemas:
  `list_patterns` / `show_pattern`.
- [FINDINGS.md](FINDINGS.md): finding paths, actions and repairs.
- [../template-deck/TEMPLATE_GUIDE.md](../template-deck/TEMPLATE_GUIDE.md):
  native layouts and full-slide images.

Worked decks:
[numbers](../../examples/semantic/worked_numbers_market_case.yaml) and
[concepts](../../examples/semantic/worked_concepts_operating_model.yaml)
(resources `json2pptx://example/{numbers,concepts}`, `.png`); `SEMANTIC_RHYTHM_THIN_SLIDES` names thin ones to merge. Examples: [semantic specs](../../examples/semantic/) and
[raw skeletons](examples/skeletons/README.md). Companion `llm-wiki` (`json2pptx-wiki`) reads `docs/wiki/`.

## Operational boundaries

Run `json2pptx mcp`; profiles: TOOLS.md. `--tools all` lists all tools;
`get_capabilities(sections:["tools"])` `mcp_tools_available` lists callable ones. `list_templates` `read_only:true` skips cache writes. Templates: midnight-blue (default), warm-coral, studio-rail, atlas-multimaster, harbor-artwork; precedence: DECKSPEC.md.

Schema 5 validation and CLI validate/dry-run expose `ok`, `summary`, `findings[]`
at top level; `legacy_findings` keeps the prior envelope. Raw generation adds
`ok`, `pptx_path`, `quality_summary`, `diagnostics`; old keys remain. Both accept
`template` overrides. CLI generate/dry-run shares `--fit-report`, `--verbose-fit`,
`--placeholder-policy`, `--base-dir`.

JSON commands print one stdout document, including failures; stderr is logs.
Generate refusals carry validate's findings, else `STRICT_FIT` / `GENERATION_FAILED`.
Text args over 2 MiB fail. Raced `deck_id` patches return `STALE_REVISION`: reload.
Render assets resolve against `base_dir`; URLs are fetched, missing assets fail.

Scale advice: edit authored chart data, then revalidate.
Responses are always compact JSON; the server still advertises `experimental.compact_responses: {}` and still honours the client capability and the deprecated `MCP_COMPACT_RESPONSES=1` environment variable, but neither changes anything.
