---
title: "Agent journey through the MCP"
type: documentation
summary: "json2pptx guide to agent mcp journey"
status: active
last_updated: "2026-10-18"
tags: [json2pptx, deck-authoring]
---

## Agent journey through the MCP

The path an agent takes from a brief to a reviewed PPTX over `json2pptx mcp`,
with what each response carries and where agents actually lost time. The
sequence below uses the default `deckspec` profile, including archetype and
pre-render explanation tools. `--tools all` advertises specialist tools too;
`tools/list` is the current inventory. Hidden tools stay callable by name
(see "Planning, review and specialist tools" below).

Back to the [wiki hub](README.md). The contract behind this page is
[`skills/generate-deck/SKILL.md`](https://github.com/sebahrens/json2pptx/blob/main/skills/generate-deck/SKILL.md) and
[`TOOLS.md`](https://github.com/sebahrens/json2pptx/blob/main/skills/generate-deck/TOOLS.md); this page is the walk-through.

## The sequence

```
get_started(task:"brief")                 what to call, render_available, hidden_tools
list_templates(fields:"names")            pick an installed template (midnight-blue, warm-coral, …)
list_slide_kinds()                        one line per kind
list_slide_kinds(kinds:[…])               copy-ready example per kind you will use
list_slide_kinds(fields:["brief"], template) title / takeaway budgets measured on your template
recommend_visual(intent, template, preview:true)   only when the visual is unclear
validate_deck_spec(spec, template)        findings at JSON Pointer paths; deck_id
render_deck_spec(deck_id, patch)          pptx_path, deterministic_ready, changed_slides
render_deck_thumbnails(pptx_path)         one image per slide — LOOK at each
validate_deck_spec / render_deck_spec(deck_id, patch)   repair at the finding's path
render_deck_thumbnails(pptx_path, known_hashes)         only changed slides come back
submit_visual_review(pptx_revision, slides[])           the completion step
render_deck_spec(deck_id, template:"<second>")            the second-template pass
```

Twenty to forty-five calls is normal for a 12-slide deck with one repair round
and a second template; the four journey runs took 23, 28, 27 and 44.

## Step by step

### 1. First contact

`initialize` returns the server instructions (the completion rule), and
`tools/list` is abridged on purpose. Call `get_started` with
`task: "brief"` and the skill's `schema_version` as `skill_version`. Read
`runtime.render_available`: without LibreOffice the deck cannot be reviewed and
must be delivered as **unreviewed**. `get_started(tool: "<name>")` returns any
tool's full description and schema — use it instead of guessing an argument.
The `core` and `all` listings use concise descriptions with that lookup link;
their tool input schemas retain the full constraints.

A near-miss template name returns `TEMPLATE_NOT_FOUND` with
`evidence.did_you_mean` and a `next_tool_call` that preserves the supplied
arguments while correcting the template selector. It uses the server's shipped
and custom template names. Review the proposed name, then send the retry; the
failed lookup does not change a stored deck. A distant unknown name still
points to `list_templates`.

**Authoring on a chosen template.** Pass its registered `template`, or its
`template_path` and `base_dir`, to `get_started(task: "brief")`. The returned
steps carry that selection into template discovery, planning and validation.
Render with the validated `deck_id` alone so the stored binding supplies the
template. For a direct render from a new spec, pass the same template
arguments as validation.

**Your own template.** `get_started(task: "onboard-template")` returns the
sequence: `examine_template` with `template_path` and `base_dir` (the template
is read-only input; nothing is registered), `describe_finding` for each
finding, a short smoke deck through `render_deck_spec` with the same
`template_path`, then `render_deck_thumbnails` and a look at the slides. A
template with many layouts is read as an index first (`examine_template`
`fields: "index"`), then in detail for the layouts you need (`layouts: [id]`);
address layouts by alias, display name or `slideLayoutN` and slots by canonical
id, `idx:N` or the catalog's slot names. Drafting a `layout_hints` catalog is a
CLI job (`json2pptx onboard-template`): see
[Large designer templates](https://github.com/sebahrens/json2pptx/blob/main/docs/LARGE_TEMPLATES.md).

### 2. Discover, then write the storyline

`list_slide_kinds()` is the catalogue: supported kinds, one line each. Call it again
with `kinds: [the kinds you will use]` to get a copy-ready example of each, and
with `fields: ["brief"]` plus your `template` to get the measured title and
takeaway budgets (titles ≤ ~67 characters on the tightest templates, two lines).
`fields` also takes `budgets` (every measured limit), `compositions` (the
`pattern:` / `layout:` forms a kind can be switched to), `item_schema` and
`item_schema_full`; `preview: true` with 1–4 kinds returns their renders as
images. The whole menu — forms per kind, the patterns, charts and
diagrams — is [layout-catalog.md](layout-catalog.md). Pick the skeleton for
the deliverable from [deck-archetypes.md](deck-archetypes.md), then write the
**ghost deck** — the action titles alone, in order — before any slide body
([storyline-and-structure.md](storyline-and-structure.md)).

`plan_deck(format: "deckspec")` drafts slots from a brief. It routes the
slides a brief names on the kind vocabulary (bridge / walk → `bridge`, photo /
screenshot / comparable → `image_case`, schedule / register → `table`, options
with a recommendation → `decision` or `option_matrix`, phases → `roadmap`,
likelihood × impact → `risk_heatmap`, a loop / lifecycle / flywheel / hub and
spoke → `cycle` with its `style`, "chart on the left, number on the right"
→ `regions`, one closer), fills the kinds' structured fields from the brief's
sentences, and never ellipsises a title — the four journey briefs went from
13–28 unplaced facts to 0–4 (`go-slide-creator-xbwlt`). A brief written as a memo (a `#` title and at least two `##` sections) is
read by section, in the memo's order: a table is a `table` seed, a series of
three or more periods a `chart_insight`, enumerated options an `option_matrix`
(the Recommendation section picks `recommended`), "label n; label n. Total n" a
`bridge`, dated bullets a `roadmap`, risks rated in brackets a `risk_heatmap`,
the decisions requested `next_steps`; a conceptual section of three or more
entries and no figures is routed by its shape: steps in order a `process`,
layers an `architecture`, who-decides-what a two-column `table`, named things
with a description `pillars`, plain statements an `executive_summary` (entries
cut to a kind's budget keep their full text in the slot's `facts[]`); no
`kpi_snapshot` or `image_case` is drafted where the memo holds no figures;
markdown markers are stripped from the title and facts (`go-slide-creator-h4kyd`). A brief that lists its
slides ("Slides: …", "Outline: …", "Slide 1: …") gets one slot per item, and the
facts of its other sentences are routed into those slots' `facts[]`; a list
after a label about one slide ("A chart slide shows the market: 2021 EUR 8.1bn,
2025 EUR 9.4bn, 2028 forecast EUR 10.6bn") is that slide's data and stays on
one chart. "… on the left and … on the right" is drafted as one `regions` slide
with the chart's series and the number already in its regions, and each
`slots[i].regions[]` describes the regions of that slot's own slide (kind,
position, path), so a deck with two `regions` slides gets two different lists.
The planner keeps fiscal labels such as FY25/FY26 separate from metric values,
reads signed fiscal bridge drivers, and can fill a regional quarter chart and
its companion stat from separate sentences. Rated risks such as `(high/high)`
and explicit likelihood/impact labels populate `risk_heatmap`; next-step
`action (owner, date)` entries retain all three fields. Still read
`unplaced_facts[]` and `constraints[]`, replace every `__FILL__`, and check each
slot's kind against [visual-vocabulary.md](visual-vocabulary.md) before
authoring; the draft is a scaffold, not the deck.

### 3. Choose visuals you have not seen

`recommend_visual(intent, template, preview: true)` renders up to four
candidates as images before you author anything — the arch-stack preview
settled an architecture slide on the first attempt, and the comparison preview
showed row alignment. The runs exposed ranking gaps that are now closed
(`go-slide-creator-ux1fl`): "beside / next to / the remaining third" returns
the `regions` kind first with a `compose` form below it, a status board with
limits and breaches ranks `table-highlight` (DeckSpec `option_matrix`, `rag`
scale), "one finding, what we found / why it matters / action / owner" ranks
`labeled-rows`, a share split that sums to 100% gates to pie / donut / stacked
bar, and a `candidates: [...]` shortlist is scored like the open ranking. Regional attrition or conversion comparisons do not imply a funnel: the intent
must describe stages, a pipeline or a funnel. A
vague intent still ranks noisily: say what the slide shows, with its numbers.
Every candidate carries a `data_contract` and a
runnable `next_tool_call`; copy that slide and replace every `Replace with …`
string — a recipe rendered verbatim is blocked as `SEMANTIC_WEAK_CONTENT`.

### 4. Validate, read the paths, patch

`validate_deck_spec(spec, template)` returns the same findings `render_deck_spec`
would, each at a JSON Pointer `path` into your spec (`/slides/3/kpis/4/value`)
with a 1-based `slide_number`. Fix everything in one pass: the first validate
reports all it can even when a slide does not compile. Three kinds of finding:

- `error` — blocks; `ok: false`. Unknown fields (`SEMANTIC_UNKNOWN_FIELD`:
  content DROPPED, with `did_you_mean`), budgets a visual cannot hold
  (`SEMANTIC_PATTERN_DEGRADED` with `max_chars` / `max_items`), data loss
  (`table_rows_truncated` with `split_at_row`).
- `warning` — renders, but something was assumed (`SEMANTIC_DUPLICATE_CALLOUT`,
  rhythm runs). Clear them; a deck with warnings is rarely finished.
- `info` — a note (`contrast_predicted`, `table_font_scaled`). Read it, act
  only if the render shows a problem.
  Exception: `SEMANTIC_EXHIBIT_AVAILABLE` says a `table` (or a list of
  questions) has the shape of `raci`, `risk_heatmap`, `org`, `spectrum` or
  `issue_tree`; `fix.params.value` is the replacement slide. Take it when the
  slide argues from that structure, ignore it when the grid is the evidence.
  `SEMANTIC_SPLIT_AVAILABLE` says an exhibit and the prose or numbers that
  explain it fit one `regions` slide; `fix.params.value` is that slide.
  `SEMANTIC_TITLE_COUNT` says a count word in the title ("Three decisions")
  differs from the length of the list it names (`decisions`, `risks`, `steps`);
  fix the title or the items. Only counted lists are checked, never claims.

A finding with `patch_verified: true` carries a `next_tool_call` whose patch the
server already tried: send it as given. Keep the `deck_id` the first validate
returns and send `deck_id` + `patch` (`[{op, path, value}]`) instead of the whole
spec; the response lists `changed_slides` and `slide_changes[]`. The stored spec
is one call away — `validate_deck_spec {deck_id, read: "spec"}` — so your local
copy never has to drift (one run re-rendered a stale copy for want of this).

### 5. Render, look, repair, look again

`render_deck_spec` writes the PPTX. `success: true` means a file exists;
`deterministic_ready: true` means no blocking finding remains; `publishable`
stays false until a visual review is recorded. Then `render_deck_thumbnails
{pptx_path}` returns one JPEG per slide (about 400 KB for 11 slides at the
default density); open every one. For 12pt text send the response's
`larger_render` (one slide at `density: 100`). Score each slide against the
ten-point rubric in [quality-and-review.md](quality-and-review.md).

Repair at the finding's path (or the field the rubric names), re-render with
`deck_id` + `patch`, and call `render_deck_thumbnails` again with the
`known_hashes` the render's `next_tool_call` pre-fills: unchanged slides come
back as `{unchanged: true}` with their `path` and `content_hash` but no image,
so you re-inspect only what moved. `changed_slides` names the slides that
render differently: a footer edit in `meta.chrome` leaves out a cover that
prints no footer. If you keep the deck in a file and send the whole revised
spec instead of a patch, give every slide an `id`: a spec with the title,
template and slide ids of a stored deck is that `deck_id`'s next revision, so
the diff and `known_hashes` work the same (`fork: true` starts a new deck).
`restore: N` starts from revision N and brings back the template the deck was
bound to on it — whether a `template` argument, `template_path` or
`meta.template` chose it — so undoing a template trial restores the design;
the history row reads "restored revision N on its template <name>". A
`template` argument on the restoring call is a one-off on top of that binding,
and a patch to `/meta/template` in the same call wins.
Stop after three repair rounds and hand back open findings per slide rather
than loop.

### 6. Submit, then the second template

`submit_visual_review {pptx_revision: <content_hash>, slides: [{index,
image_sha256 | path, verdict, findings[]}]}` must cover every slide of the
current revision with the image you were sent for it; `status:
"visually_reviewed_current_revision"` is the completion signal. Then render the
same `deck_id` with `template: "warm-coral"` (or the client's `template_path` via
`examine_template` first; `template_path` is also accepted by `validate_deck_spec` and `explain_deck_spec` (with `base_dir`) and by `plan_deck`, `recommend_visual` and `list_slide_kinds` (resolved against the server's working directory), so a file is measured before it is rendered): the response forks a new `deck_id`; look at every
slide again — titles that fit on one template wrap on another, and chrome that
fit may truncate. Do not restyle content for the second template; fix the
spec so it holds on both. `validate_deck_spec(deck_id, templates: ["midnight-blue",
"warm-coral"])` (or `["all"]`) measures the stored spec on several
templates in one call and returns `template_results[] {template, ok,
summary, findings}` — run it before the second render so the budget breaks
are known in advance.

## Raw authoring and CLI responses

For `generate_presentation`, read `ok`, `pptx_path`, `quality_summary` and
`diagnostics`. These align the common result fields with DeckSpec generation;
the previous raw generation keys remain available for one compatibility cycle.
Use the returned file path for image rendering, and check the completion gates
before calling a deck reviewed.

`validate_input` exposes the finding envelope at the top level:
`schema_version`, `ok`, `summary` and `findings[]`. Iterate `findings` as an
array. The former nested finding envelope is retained as `legacy_findings`
during migration; new clients should use the top-level envelope. Query
`get_started(tool: "generate_presentation")` or
`get_started(tool: "validate_input")` for the deployed version's full schema.

The raw CLI `json2pptx generate` accepts these matching controls:

| Flag | Effect |
|---|---|
| `--fit-report` | Include full preflight and render findings in JSON output |
| `--verbose-fit` | Return all fit findings without the per-slide budget |
| `--placeholder-policy off\|warn\|strict` | Set the unresolved skeleton-copy policy; default `warn` |
| `--base-dir /absolute/path` | Resolve assets and template paths against this root; defaults to the input file's directory, or the working directory for stdin |

CLI flags use hyphens; MCP argument names use underscores. Consult
[the deployment guide](wiki-engine-and-deployment.md) when the bundled wiki and
the live binary report different revisions.

## Planning, review and specialist tools

The default profile includes `list_deck_archetypes`, `explain_deck_spec`,
`describe_finding` and `score_deck`. The other tools below are hidden;
`get_started(tool:"<name>")` returns their schema and they remain callable
by name.

| Tool | Call it when | Returns |
|---|---|---|
| `explain_deck_spec` (deck_id or spec) | Before the first render, and after a repair round | `slides[] {index, kind, role, visual_family, density, title, takeaway, pattern, layout, alternatives[]}`, `rhythm`, `rhythm_warnings[]` with JSON Pointer `path` / `run` / `insert_before` and 1-based `slide_number`, `layout_coverage` — the ghost deck and the rhythm read back from the spec |
| `analyze_deck_rhythm` (deck_id) | A run of the same family, or a deck that reads flat | `recommendations[] {code, slide_index, message, recommended_break_patterns}` — `break_run`, `motif_dominant`, `missing_executive_summary`, `missing_next_steps`, `bullets_heavy`, `accent_heavy_slide` |
| `list_deck_archetypes` | Setting `meta.archetype` | the six archetypes with their default template and `executive` flag |
| `describe_finding` (code) — in the default profile | Any code you have not seen | `summary`, `blocks_when`, `remediation_steps[]`, `example_before` / `example_after`, `related_codes[]` |
| `score_deck` (deck_id) — in the default profile | Before `submit_visual_review` | `quality_gate`, `slide_scores`, `deck_findings[]`, `composition.diagnostics[]` |
| `list_patterns(fields:"full")`, `expand_pattern` | Choosing or testing a raw-only pattern | patterns with `composes_with` / `role_on_slide`; the expanded grid with `cell_budgets` and `capacity_warnings` |
| `export_deck(pptx_path, format: "pdf" \| "notes")` | The deliverable is a PDF review copy or a speaker handout | the exported file's path |
| `compile_deck_spec` | You need the raw deck a DeckSpec compiles to (to hand-edit one slide) | the raw `PresentationInput` |

## Where the runs lost time (and what to do instead)

| Friction | What happened | Do this |
|---|---|---|
| Table refused at 8 rows | The old 7-row cap refused tables that render cleanly and forced two half-empty slides | Fixed: up to 10 logical rows (header included) render, one-line rows past 7 at a compact pitch. Split only at `table_rows_truncated` or when the slide reads dense. |
| `regions` kind list | The unknown-region-kind error listed slide kinds, so `kpi_snapshot` looked available | Region kinds are `chart / stat / kpis / table / timeline / image / text / cycle / process / option_matrix / risk_heatmap / bridge`; the error names the region that draws a slide kind ([slide-estate-and-segments.md](slide-estate-and-segments.md)). |
| Parallel tracks on a roadmap | `roadmap` had no `parallel_tracks`; agents dropped to a raw `roadmap-phased` slide | Fixed: `roadmap.parallel_tracks` (0–4) and `parallel_label` (`go-slide-creator-ptazs`); [playbook-risk-consulting.md](playbook-risk-consulting.md) uses them. |
| Before / after with connectors | `comparison` could not pass `connectors` / `highlight_column` | Fixed: `comparison.connectors`, `highlight_column`, `highlight_row`; [playbook-technology-and-data.md](playbook-technology-and-data.md) uses them. The screenshot's `image_case.image_width_pct` landed in the same change. |
| Footer client name truncated | `meta.chrome.client` plus `project_code` plus date overflowed the footer silently on 11 slides | Fixed: the line drops `project_code`, then the date, before any ellipsis, and `CHROME_TRUNCATED` reports it with the characters that fit (`go-slide-creator-m2tlt`). Still look at the footer on the second template. |
| Waterfall axis started at 22 | The opening total drew as a stub | Fixed: non-negative bars, lines and waterfalls start at zero; `data.y_min` / `y_max` zoom deliberately (`go-slide-creator-929jm`). |
| `--tools all` first contact | 224 KB then; 49 tools and ~138 KB now, 11 used | Stay on the default profile; `get_started(tool:"<hidden tool>")` reaches any hidden tool by name. |
| Thumbnail bytes | ~2 MB of images across a run | Render all once, then `known_hashes`; `density: 100` only for the slide you cannot read. |
| Info notes in strict reviews | `table_font_scaled`, `contrast_predicted` are notes | Act on them only when the image shows a problem; a strict standard splits the table instead of accepting 11pt. |

## What worked, so keep doing it

- `patch_verified` fixes cleared their finding on the next call every time.
- `SEMANTIC_UNKNOWN_FIELD` named the accepted keys and said the content was
  dropped — the cheapest error in the product.
- `regions` with `arrangement: main_left` gave chart-left / number-and-bullets-
  right on the first attempt in all four runs.
- `option_matrix` with a `rag` criterion rendered a real status board with
  coloured dots and survived both templates.
- `section` with `appendix: true` produced an unnumbered divider and A1-style
  page numbers without further instruction.
- Per-slide `content_hash` proved exactly which slides a patch changed.
