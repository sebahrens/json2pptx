# Agent journey: harness, metrics and results

A first-time agent's path through json2pptx (first contact, plan, author, validate, repair, render, look) is evaluated in two ways:

| | What | Where | When it runs |
|---|---|---|---|
| Deterministic metrics | Bytes read before the first slide, round-trips to a clean render, validate/render parity, patches that clear their finding | `TestAgentJourneyMetrics` in `cmd/json2pptx/agent_journey_metrics_test.go` | Every `go test ./...`, CI included |
| Delights | What agents said worked well, one check each | `TestAgentJourneyDelights` in `cmd/json2pptx/agent_journey_delights_test.go` | Every `go test ./...` |
| Agent runs | Personas play the journey against the built binary and write a friction log | This directory | By hand, after a change to what agents read first |

`results.jsonl` holds one row per recorded run of either kind. The first review (2026-10-03, enjoyment 6-7 of 10, 58 findings) is in `tests/quality/results/agent-journey-20261003/`.

## Files

| File | |
|---|---|
| `mcpd.py` | Stdio-MCP bridge: keeps one `json2pptx mcp` session open on a unix socket and logs every call |
| `BRIEF.md` | Rules common to all personas: learn only from the product, what to log, what to hand back |
| `personas/a-coldstart.md` | A board deck from a cold start, on two templates |
| `personas/b-discovery.md` | Finding the right layout for fourteen slide intents, default and `--tools all` |
| `personas/c-repair.md` | Repairing a twelve-flaw draft from diagnostics alone |
| `personas/d-cli.md` | CLI only, with the installed skill |
| `personas/e-revise.md` | Eight revision turns on one deck |
| `personas/f-deals-pitch.md` | A commercial due diligence proposal with three mandated split layouts and an eight-row fee table |
| `personas/g-risk-consulting.md` | An ERM uplift proposal: risk-appetite status board, loss chart beside the number, named-risk heat map, three-lines today/target |
| `personas/h-tech-data.md` | A data-platform business case on `--tools all`: TCO regions slide, architecture rails, screenshot callouts, KPI before/after |
| `personas/i-risk-assurance.md` | An ITGC audit-committee readout: results board, seven-finding register, trend beside the opinion, maturity ladder, appendix |
| `personas/j-ops-operating-rhythm.md` | An operations review built around a loop: plan_deck drafts the `cycle` slide, recommend_visual and the style previews pick `intake`, three deliberate breaks test the findings; `TestOpsLeadOperatingRhythmJourney` holds the plan-to-render half on every `go test` |
| `personas/k-operating-model.md` | A target operating model from a memo with no figures: layers, governance tree, decision rights, roadmap without dates; measures whether the agent draws the model or writes it down |
| `personas/l-risk-framework.md` | A risk management framework from a memo with no figures: framework elements, three lines of defence, forums, appetite scale, risk cycle, escalation, who does what |
| `personas/m-strategy-on-a-page.md` | A five-year strategy with no figures: the SWOT, the three pillars on their enablers, the option decision, the segment matrix on two axes, the three horizons, the value chain |
| `personas/n-change-and-stakeholders.md` | A change and stakeholder plan with no figures: the stakeholder map on influence and support, the five-step adoption path, the ward readiness checklist, the voices as quotes, the rollout sequence, the risks placed by likelihood and impact |
| `personas/o-root-cause.md` | A root-cause review with no figures: the complaint path with its two loops, the issue tree with confirmed and rejected branches, the cause categories as a fishbone, the three options with the recommendation, the routing decision tree, the quick wins on effort against impact |
| `personas/p-target-architecture.md` | A target architecture and its principles with no figures: the layered target with its cross-cutting concerns, today against target, the change-of-address flow as input, process and output, the build-buy-reuse choices, the decision rights, the transition roadmap with its two running tracks |
| `personas/q-process-handbook.md` | An end-to-end process description with no figures: the six stages as one flow, the swimlanes by role, the responsibility matrix, the decision points as a tree, the first-day checklist, today against the standard |
| `personas/r-purpose-and-values.md` | A purpose, values and behaviours deck with no figures: the purpose as one large statement, the voices as quotes, purpose, values and behaviours as tiers on their foundation, the four values as one figure, looks-like against does-not-look-like, the from-to shifts, the say-do-recognise-learn loop, the sequence of next steps |
| `fixtures/numberless-*.md` | The memos personas k to r work from, one each; none holds a figure |
| `fixtures/coldstart-board-update.json` | The deck the cold-start run of 2026-10-04 finished with; the tests send it as a first draft |
| `paired.py`, `paired_briefs.json` | Paired old-vs-new engine runs and the delta report (see Paired runs) |
| `results.jsonl` | The trend: one JSON row per recorded run |

## Running an agent journey

Persona briefs name no machine-local template: `{{TEMPLATE}}` is the template of the run and `{{OTHER_TEMPLATE}}` the second one a persona renders on. `paired.py` fills both (`metrics.fill_persona`); on a hand-run journey fill them yourself with a shipped template, e.g. `midnight-blue` and `warm-coral`.

Needs Python 3, LibreOffice (`soffice`) and `pdftoppm` for thumbnails. No model API is called by the harness; the agent is whoever drives it.

```bash
# from the repository root
REPO=$PWD; BIN=/tmp/jj/j2p; J=/tmp/jj/run; P=a-coldstart
go build -o $BIN ./cmd/json2pptx
mkdir -p $J/$P/out
M=$REPO/tests/quality/journey/mcpd.py

# 1. Start the bridge (one per persona; add `--tools all` after `mcp` where the persona says so).
#    Keep the socket path short: unix sockets stop at about 100 characters.
(cd $J/$P && nohup python3 $M serve /tmp/jj-$P.sock $J/$P/log \
   -- $BIN mcp --templates-dir $REPO/templates --out $J/$P/out > bridge.log 2>&1 &)

# 2. Drive it.
python3 $M list  /tmp/jj-$P.sock
python3 $M call  /tmp/jj-$P.sock get_started '{"task":"brief"}'
python3 $M call  /tmp/jj-$P.sock validate_deck_spec @$J/$P/v1.json

# 3. Numbers for the results row, then stop.
python3 $M summary $J/$P/log
python3 $M stop    /tmp/jj-$P.sock
```

`call` prints the tool's `structuredContent` as JSON on stdout; the call number, saved images (`log/images/nNNN-II.jpeg`) and `[isError=true]` go to stderr. Every call is logged to `log/calls.jsonl` and `log/resp-NNN.json`.

To hand a persona to an agent, give it `BRIEF.md`, its `personas/<persona>.md`, and the values of `$J`, `$BIN` and `$REPO`. The agent must not read the repository: it learns from the product alone. One agent per persona; the five are independent and can run in parallel.

### What to record

From each persona, its `findings.json` (format in `BRIEF.md`): the `mcpd.py summary` numbers (`tool_calls`, `total_response_bytes`, `response_bytes_excluding_images`, `validates_before_first_ready_render`, `renders_to_first_ready`, `wall_minutes`), its self-reported `enjoyment_1_to_10` with reasons, the findings and the delights. Keep the run's evidence (reports, `calls.jsonl`) under `tests/quality/results/agent-journey-<yyyymmdd>/` when the run is a review that files findings.

A new delight belongs in the `journeyDelights` table of `agent_journey_delights_test.go`, with a check or the reason it has none; the test reads the delights of the 2026-10-03 report and fails for one the table does not know.

### The baseline agent is the smallest model

Run every persona on the smallest current model (Haiku) first, and record that run as the persona's baseline row. A larger model's run is a comparison, never the bar: a capability only a top model finds is a capability the product does not offer yet. Two numbers carry this, and both belong in the row:

- `kinds_used`: the distinct slide kinds in the final spec.
- `exhibits_drawn` / `exhibits_expected`: of the exhibits the persona's Measure section lists as what a consultant would draw, how many the final deck draws as a diagram kind (a table, a list, `executive_summary` or `comparison` standing in for one does not count, nor does a diagram kind used for something it does not depict, such as `pillars` for a scale).

A change that claims to help agents reach a capability (a kind description, planner routing, a relaxed field) is accepted when the Haiku row moves, with `model` set in the row.

### Computing the numbers: `metrics.py`

One person judging one run is not a measurement, so the row's numbers come from the run's artefacts (standard library only):

```bash
python3 tests/quality/journey/metrics.py --persona k-operating-model --spec $J/k/final-spec.json \
  [--pptx final.pptx] [--memo fixtures/numberless-operating-model.md] [--log $J/k/log] [--json]
```

`--persona` is an id, a letter (`k`) or a path. The output is one JSON object:

| Field | What |
|---|---|
| `kinds_used`, `kinds_count` | The distinct DeckSpec kinds in the spec. |
| `exhibits_expected`, `exhibits_drawn` (+ `_ids`, `exhibits_missing_ids`) | The persona file's `## Exhibits (machine-readable)` block against the spec: an exhibit is drawn when one slide has a listed kind, one of its optional `fields` filled and one of its optional `keywords` in its text. A table, list, `executive_summary` or stand-in `comparison` does not match unless the exhibit is itself a comparison (today against target, from-to). Each slide draws at most one exhibit. |
| `empty_body_share` | Share of content slides (all but title, section, closing) whose body leaves more than 35% of its height empty. From the pptx: title-placeholder bottom to the 88% line against the lowest body shape; text boxes without a fill use an estimated text height. An approximation from shape extents, not a render; null without `--pptx`. |
| `min_body_pt` | The smallest explicit run size in body shapes (excluding the footer zone, generated labels, source notes, page numbers, native tables and charts. Inherited sizes are unresolved); null without `--pptx`. |
| `fidelity.owners_dates_not_in_memo` | `owner`/`date`/`due`/`when`/`deadline` values on the slides that do not occur in the memo (substring, or every word of the value); null without `--memo`. `owners_dates_missing` lists them. |
| `fidelity.asks_all_recommended` | `decision` / `next_steps` slides whose options are all tagged recommended. |
| `fidelity.tables_rewritten_after_gate_failure` | Slides whose kind went from `table` to another kind between two consecutive `validate_deck_spec` calls in `--log` (the bridge's `calls.jsonl`), the earlier one answered `ok: false`; `tables_rewritten_any` counts every such change. Null without a bridge log (CLI runs have none). |

Copy `kinds_used`, `exhibits_drawn` and `exhibits_expected` into the row; a self-score does not replace them. `python3 -m unittest tests/quality/journey/test_metrics.py` tests the script. On the eight 2026-12-12 Haiku runs it reproduces every recorded `exhibits_drawn` and `kinds_used`, so no row needed correcting.

### Adding a results row for an agent run

Append one line to `results.jsonl`:

```json
{"date":"2026-10-04","commit":"62581cb9","schema_version":"4.159.0","source":"agent run: a-coldstart on midnight-blue and p-style","personas":{"a-coldstart":{"tool_calls":17,"total_response_bytes":818574,"response_bytes_excluding_images":113946,"validates_before_first_ready_render":1,"renders_to_first_ready":1,"enjoyment_1_to_10":8}}}
```

`date`, `commit` and `source` are required; rows stay in date order. A row carries `personas` (an agent run), `metrics` (the test) or both (the baseline).

## Paired runs: the same briefs on two engine builds

`paired.py` separates engine effects from brief and judge effects (bead go-slide-creator-pd6u0). It runs every cell (brief, designer template, source pack, repeat) on a base build and a head build with one agent command and model (Haiku, the baseline), and reports head minus base per cell. `paired_briefs.json` pairs each numeric brief (f to i) with a number-less one (k, l, p, q) so a gain on charts cannot hide a loss on conceptual decks. Templates default to the three shipped designer templates. The harness itself calls no model: the agent is whatever `--agent-cmd` starts, and the optional judge is whatever `--judge-cmd` starts.

```bash
# 1. Dry run: prints the matrix, builds and runs nothing (free)
python3 tests/quality/journey/paired.py plan --base <old-sha> --head <new-sha> --repeats 2

# 2. The paid run (the coordinator's step). Resumable: rerun the same command and finished runs are skipped.
python3 tests/quality/journey/paired.py run --base <old-sha> --head <new-sha> --repeats 2 --model haiku \
  --out /tmp/jj-paired --templates-dir $PWD/templates \
  --agent-cmd 'cd {J} && env -u ANTHROPIC_API_KEY claude -p --strict-mcp-config --model {model} --allowedTools "Bash(python3:*),Bash(cd:*),Bash(ls:*),Bash(cat:*),Read,Write,Edit" -- "$(cat {prompt_file})"' \
  [--judge-cmd '<cmd printing {"score": n} for the deck {pptx}>' --judge-repeats 3]

# 3. Paired deltas
python3 tests/quality/journey/paired.py report --results /tmp/jj-paired/paired-results.jsonl [--json]
```

`run` builds both refs into throwaway git worktrees under `--out`, starts one `mcpd.py` bridge per run (the prompt names its socket), runs the agent, then writes one row per run to `<out>/paired-results.jsonl` (never to the trend file `results.jsonl`). Base and head alternate which goes first, cell by cell. The agent reaches the server through the bridge (`python3 mcpd.py call`), so the example limits shell access to Python and basic directory and file inspection. `--strict-mcp-config` hides globally configured servers so calls go through the logged bridge. `--allowedTools` takes one comma-separated value and `--` ends it before the prompt. `env -u ANTHROPIC_API_KEY` lets the child use the claude.ai login when the parent shell carries an API key the child should not use. The agent must save `final-spec.json` (or `spec-vN.json`) and its final pptx under the run directory. Narrow a run with `--pairs`, `--templates`, `--packs`; `--no-bridge` lets an agent write its own `log/`.

Each invocation starts in a fresh temporary directory with private parent directories. Only files in the cell are copied into the results tree. `outside_run_files` records misplaced files found in the staging area or changes at the benchmark root. Recollection also reports `unattributed_files` left outside recognized cells by older runs. Review flagged runs before comparing builds. This isolation prevents accidental reuse of relative helpers. Use an OS sandbox for untrusted commands that could access arbitrary absolute paths.

Row fields: `kinds_used`, `kinds_count`, `exhibits_drawn` / `exhibits_expected` (conceptual briefs only), `refusals` (render calls the server turned down), `repairs` (spec revisions sent after a failing validate, plus `repair_slide` calls), `fill` (1 minus `empty_body_share`), `min_body_pt`, `gate` (`ready` / `pass` / `blocked` / `none`) and `gate_pass`, and `judge_scores` / `judge_mean` when a judge ran.

The report gives per metric the mean and median delta, a seeded bootstrap 95% CI of the mean, up/down counts and an exact two-sided sign test, over all cells and split by brief type, template and source pack. It lists template regressions, then the noise floors, kept apart:

- **Authoring repeats** (`--repeats N`, the agent run again on the same cell): per metric, the sd of each build over its repeats, and the sd of the head-minus-base delta over repeats. An overall delta no larger than that delta sd is marked "inside authoring noise". With `--repeats 1` the section says it cannot be computed.
- **Judge repeats** (`--judge-repeats N`, one deck scored again): the mean sd of one deck's scores. Never read it as authoring variance.

**Source packs** cross the briefs with how much source material the agent gets: `--packs default,rich`. `default` is the brief alone. `rich` (defined under `pack_files` in `paired_briefs.json`) copies `fixtures/packs/rich/<persona>.md` to `<run>/sources/` and the prompt names it; the no-invention rule covers it. When a results file holds more than one pack the report adds the source-pack effect (the same build and cell, rich minus default, once per build, so the engine is held fixed), the engine-by-pack interaction (head-minus-base under rich minus under default) and the engine effect inside each pack (the `source pack = ...` tables). Define another pack by adding a name and its files to `pack_files`.

Deck selection: the pptx measured for a row is the newest one under `<run>/out/` rendered on the cell's own template (every theme name of the deck is a theme of `templates/<template>.pptx`, so a final step that re-renders the spec on midnight-blue is skipped); when none matches the newest is used and the row says `pptx_template_match: false`. `paired.py recollect --out <out> [--results <file>]` rebuilds every row from the existing run directories with that selection and runs no agent (default file `<out>/paired-results.recollected.jsonl`; commit, judge scores and transcript metrics are kept from `<out>/paired-results.jsonl`). Rows recorded before this fix measured the cross-template copy whenever a persona re-rendered on another template, so recollect them before comparing layout, fill or min-pt numbers.

Every run directory also gets `assets/` with small placeholder images (`fixtures/assets/`, regenerated by `fixtures/make_assets.py`) so briefs that name `$J/assets/<file>` (f-deals-pitch, h-tech-data) never hit a missing image. Each results row carries `layouts_per_deck`, `top_layout` and `top_layout_share` (the share of all slides on the most-used layout), read from the pptx slide-to-layout relationships (`metrics.layout_usage`).

Not built: nothing for the crossing itself is left; it only needs a paid run with `--packs default,rich`.

The frozen-spec render comparison needs no agent and costs nothing. One spec: `python3 tests/quality/journey/paired.py frozen --spec deck.yaml --base-bin <old-binary> --head-bin <new-binary> [--template T --templates-dir D] [--images] [--json]` renders it with both binaries (`semantic render`) and prints, per slide, the layout it was drawn on, findings added and removed, fill and smallest explicit type size deltas, and with `--images` whether the rendered image (soffice, pdftoppm) differs, plus deck-level findings added or removed and whether the content hash is identical. A whole finished run: `python3 tests/quality/journey/paired.py frozen-run --run-dir <out>/head --base-bin <old> --head-bin <new> --templates-dir D [--jobs 4] [--only substr,substr] [--stage-assets] [--images] [--json]` does that for the final spec of every run directory (template read from the directory name) and aggregates: slides changed, layout changes, fill and min-pt deltas, findings added and removed by code, layouts per deck and the busiest-layout share on each build, with a line per deck. `--stage-assets` copies the placeholder images into runs made before they shipped; it writes into those run directories. `python3 -m unittest tests/quality/journey/test_paired.py` runs the tests on a fake agent transcript.

## The deterministic metrics

`TestAgentJourneyMetrics` measures, with the templates the binary embeds copied into a temp directory (a local `templates/p-style.pptx` and machine paths do not move a number):

| Metric | What | Limit |
|---|---|---|
| `onboarding_*_bytes` | `initialize` instructions, default `tools/list`, `get_started(brief)`, the `list_slide_kinds` catalogue, `list_templates fields:"names"`, and their sum (first contact) | The budgets of `TestOnboardingPayloadBudgets`; first contact at most 40 KiB |
| `twelve_flaw_validate_round_trips`, `twelve_flaw_calls_to_ready_render` | The c-repair persona's draft, repaired from the findings alone on midnight-blue | 3 validates, 4 calls |
| `twelve_flaw_first_response_bytes`, `_findings` | The first validate response to that draft | 8 KiB, 16 findings |
| `clean_spec_validate_round_trips`, `clean_spec_calls_to_ready_render` | The cold-start fixture sent as a first draft | 1 validate, 2 calls |
| `parity_pairs_compared`, `parity_disagreements` | `validate_deck_spec` against `render_deck_spec` over the short corpus | At least 10 pairs, no disagreement |
| `patches_offered`, `patches_server_verified`, `patches_not_clearing` | Every patch a response offers, applied | At least 6 and 3; none that fails to clear its finding |

Each number is held to its limit and compared with the last row the test recorded. Against that row, bytes may grow 5%, counts that follow text measurement (findings, patches) have a slack of 2-3 because font metrics differ between macOS and the Linux CI, and structural counts (round-trips, disagreements) have none. The measuring code is shared with the acceptance test of each piece (`TestOnboardingPayloadBudgets`, `TestTwelveFlawDraftCleanInThreeRoundTrips`, `TestTwelveFlawDraftFirstResponse`, `TestDeckSpecFindingParityCorpus`, `TestEveryEmittedPatchClearsItsFinding`).

When a change moves a number on purpose, record a row and commit it with the change:

```bash
JOURNEY_RECORD=1 go test -short ./cmd/json2pptx -run TestAgentJourneyMetrics
# optional: JOURNEY_NOTE="why the numbers moved"  JOURNEY_COMMIT=<sha> (default: HEAD, +dirty when the tree has other changes)
```

A run that breaks a limit is not recorded.

## The noise floor

Three Haiku runs per persona on one unchanged binary (commit `f9ae7cb9`, rows dated 2026-12-12 in `results.jsonl`) show how much a number moves with nothing changed:

| Persona | `exhibits_drawn` | `empty_body_share` | `min_body_pt` | `kinds_used` |
|---|---|---|---|---|
| k-operating-model | 2, 2, 2 of 4 | 0.11, 0.00, 0.33 | 11, 12, 11 | 7, 7, 8 |
| l-risk-framework | 2, 2, 2 of 7 | 0.27, 0.20, 0.10 | 11, 11, 11 | 8, 7, 8 |
| q-process-handbook | 3, 3, 3 of 6 | 0.50, 0.25, 0.38 | 11, 11, 11 | 8, 8, 8 |

How to read a change against it:

- `exhibits_drawn` did not move in nine runs, and the same exhibits were missing each time. A rise of one on the median of three runs is a real change.
- `empty_body_share` moves by up to 0.33 between runs of the same persona, because the agent picks different kinds for the same content. Judge it on the median of three runs, and treat a change smaller than 0.2 as noise.
- `min_body_pt` is 11 or 12 everywhere: it only tells you when type drops below the template's body size.
- The fidelity counts undercount. `owners_dates_not_in_memo` looks for the string in the memo, so an owner the agent assigned to an open action is missed when that role is named elsewhere in the memo (run 2 of k did this). Read the run's notes as well.

The eight numeric personas each have one Haiku row from the same binary; they carry the friction metrics only, since their exhibits are prescribed by the brief.

## Delights that have no check

`TestAgentJourneyDelights` logs these with the reason: anything that needs a LibreOffice render (thumbnail hashes, the review hand-off, the single-slide image loop, the thumbnail cache), wall-clock claims (speed), judgements about how a slide looks (the maturity marker, the value-chain highlight), and template-specific findings after a template switch (they follow font metrics). An agent run is the check for those.

### Quarterly plan evidence check

For the single-year investment brief in [quarterly-plan.json](fixtures/quarterly-plan.json),
run `python3 tests/quality/journey/quarterly_plan.py final-spec.json` on the final
DeckSpec. An empty list means the numbers and period checks passed. An explicit
plan value outside Q4 is unsupported. A full-width rule is ambiguous and needs
visual review. For `verify_plan_in_text`, check that the slide names the $42m
target and limits it to Q4. Review year-over-year mentions in context. These
checks apply only to this brief and never block unrelated presentations.
