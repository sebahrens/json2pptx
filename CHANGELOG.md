# Changelog

All notable changes to json2pptx are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

This file tracks releases of the binaries, container image and install
archives. The input contract (JSON / DeckSpec schema, fit-finding codes, MCP
response shapes) is versioned separately, entry by entry, in
[docs/SCHEMA_CHANGELOG.md](docs/SCHEMA_CHANGELOG.md); each release section
below names the schema version it ships.

How to cut a release (tag, archives, container image) is described in
[CONTRIBUTING.md](CONTRIBUTING.md#releasing).

## [Unreleased]

- One deployment config file, discovered per OS and read by every command: `--config FILE` on all commands, `$JSON2PPTX_CONFIG`, then `config.yaml` in the config directory (legacy `~/.json2pptx` too); new key `assets.roots`. Image-pack roots, the layout-preview cache and template directories now resolve through the per-OS directories (macOS gains `~/Library/Application Support/json2pptx/templates`; the cache moves to `~/Library/Caches/json2pptx/layout-previews` on macOS, `%LOCALAPPDATA%\json2pptx` on Windows, `$XDG_CACHE_HOME` on Linux, an existing old cache is still read). See [docs/CONFIG.md](docs/CONFIG.md).
- Installers (`make install`, `install.sh`, `install.ps1`, the release archives' `install.sh` / `install.ps1`) agree on where things go and no longer fail on a running binary. Each binary is copied beside the old one and renamed over it (Windows: the running file is moved aside to `.old`), so a running MCP client no longer causes "Text file busy". Templates go to `json2pptx paths --kind templates --install-dir` (new flag; the directory already in use, else the per-OS one) on every installer, and the MCP registration points there. `json2pptx skill install` and `skill status` take `--host claude|codex|agents|all` (repeatable; `$CLAUDE_CONFIG_DIR`, `$CODEX_HOME`); `$JSON2PPTX_SKILL_DIR` is a path list; the stale-skill line and get-started check every host's copy; all installers run `skill install --host all`. Custom templates: `make install EXTRA_TEMPLATES="a.pptx"`, `install.sh --template FILE`, `install.ps1 -Template FILE` (validated first). `install.sh` and `install.ps1` install the llm-wiki companion (`--skip-wiki` / `-SkipWiki`); new `scripts/wiki.ps1` is the PowerShell launcher, and `scripts/wiki.sh` keeps its state in the per-OS state directory (`json2pptx paths --kind state`), keeping a directory an earlier launcher used. `.gitattributes` now sets `* text=auto` with `eol=lf` for scripts, Go, JSON, Markdown, SVG and golden files, and marks `.pptx`, images and fonts binary.

- `json2pptx paths [--json] [--kind ...]` prints the per-OS config, data, cache and state directories (new `internal/userdirs` resolver: feature variable, `JSON2PPTX_*_DIR`, `JSON2PPTX_HOME`, per-OS default, legacy `~/.json2pptx` fallback). Asset paths accept `~\` and, on Windows, `%VAR%`, `USERPROFILE`, `LOCALAPPDATA` and `APPDATA`; `HOME` falls back to the home directory when unset. Tests isolate user directories with `testutil.IsolateUserDirs`.

- Wiki companion: the engine is found through `JSON2PPTX_WIKI_ENGINE` (path or command name, default `llm-wiki`) and may be any supported llm-wiki engine (0.5.x or 1.x); the version printed by `--version` is checked, not the binary name. **Breaking:** the previous branded binary name and environment variable are no longer read; set `JSON2PPTX_WIKI_ENGINE` or link the binary as `llm-wiki`. `ingest --full` is passed only where the engine supports it, and `serve --http` is refused on an engine that cannot enforce the bearer token. The container build installs the one built binary as `llm-wiki`, and the Compose build context must now be supplied through `LLM_WIKI_SOURCE`. `schemas/` now carries the public llm-wiki 1.2.0 schemas.

- Require Go 1.26.12 and update `golang.org/x/net` (v0.64.0) and `github.com/andybalholm/brotli` (v1.2.7) for the net/http, mime/multipart and brotli fixes reported by govulncheck (GO-2026-7052, GO-2026-7051, GO-2026-7049, GO-2026-7039, GO-2026-7037, GO-2026-6888, GO-2026-6859).
- Require Go 1.26.10 for builds and container images to include the crypto/x509 certificate-trust fix ([GO-2026-6809](https://pkg.go.dev/vuln/GO-2026-6809)).

- Schema 5.2.0: `list_assets` MCP tool and `list-assets` CLI list installed image packs and a pack's images (`pack:name` refs, tag filter). `patterns show --json` now carries `data_visual` like `show_pattern`.

- Schema 5.1.0: content-aware layout capacity and card arrangements, motif-aware recommendations, compatible planning alternatives, paired quotes, focal image crops and semantic chart number formatting. Explicit paragraph alignment survives finishing; grid links avoid occupied cells; log bar annotations retain their context. Rhythm density and visual QA use measured evidence and the canonical typography policy. The authoring docs and wiki describe these controls.

- Font discovery is configurable and cached. The font search path is `$JSON2PPTX_FONT_DIRS`, new config key `fonts.dirs`, the per-OS data `fonts` directory, per-user and system font directories (Linux `XDG_DATA_DIRS` is now split per entry instead of joined as one path; WSL also searches `/mnt/c/Windows/Fonts`); `json2pptx paths` lists it as `font_search_dirs`. The scanned index is cached under the per-OS cache directory and rebuilt when a font directory changes. New `json2pptx fonts [--check] [--install [--dest DIR]] [--install-dir]` installs the embedded Carlito (Calibri-metric clone) into the per-user font directory; every installer runs it (skip with `--skip-fonts` / `-SkipFonts` / `SKIP_FONTS=1`, `make install-fonts`), and README prerequisites list Carlito. See [docs/CONFIG.md](docs/CONFIG.md#fonts).
- Installed icon sets are enumerated: `list_icons` (set enum, default scope), `json2pptx icons list|search --set <set>` and concept search cover sets installed under `JSON2PPTX_ICONS`; `list_assets` lists them as `icon_sets`; a bare icon name found only in an installed set is suggested as `<set>:<name>`.
- Wiki companion overlay: Markdown pages in `JSON2PPTX_WIKI_EXTRA_DIR` (default `wiki-extra` in the per-OS data directory, or packaged with `make install-wiki WIKI_EXTRA=<dir>`) are copied into the runtime workspace after the bundled pages by `scripts/wiki.sh` and `scripts/wiki.ps1`, searchable beside them; a colliding path fails the launch.

- `onboard-template` drafts kind-typed layouts properly: slots use the kind's vocabulary (`statement`/`context`, `quote`/`attribution`, `value`/`label`), `quote`, `statement` and `big-number` layouts are typed from classifier tags, a display-title layout is never typed `table` or `chart`, tied roles get `preferred_for`, `--apply --sidecar` writes `<template>.metadata.json` instead of embedding, and the summary lists the kinds no layout is bound to.

## [1.2.0] - 2026-10-18

Ships input/MCP schema **5.0.0** (authoring fingerprint `bb7ad471bb831a5c`).
Validation responses now expose a top-level `findings[]`; the former nested
object remains under `legacy_findings` for migration. Raw render responses add
the same canonical field names as DeckSpec rendering. See
[the schema migration](docs/SCHEMA_CHANGELOG.md) before updating clients.

- Consulting layout/review additions (schema 4.178.0): native splits and
  headings, richer regions/compose, consulting visual kinds, three chart
  types, stakeholder placement, chapter/sticker chrome and measured layout
  advisories. See the wiki consulting catalog for contracts and bounds.


### Added

- Deployable llm-wiki companion for capability exploration: typed documentation,
  real search and MCP tools, portable installation, and an authenticated HTTP
  companion configuration. See `docs/wiki/wiki-engine-and-deployment.md`.

- Consulting heatmaps retain full 12pt axis labels and readable numeric captions;
  stakeholder maps retain 12pt labels and refuse collisions. Measured framework
  placements refuse content loss, and spectrum recommendations include supporting
  argument text. Discovery, preview assets and authored finding paths stay aligned.

- Field-review improvements (schema 4.177.0): weighted table columns, process
  regions, planned cycle phases, longer measured KPI2/3 values, funnel stage
  highlighting and neutral hero-detail headings. Grouped-bar labels avoid
  collisions, RAG legends omit unused colours, executive summaries start below
  measured title text, and shared-autofit diagnostics name the overflowing peers.

- MCP pattern placement metadata exposes hard dimensions, narrow-layout
  fallbacks and supporting-band guidance before rendering. The default tool
  profile now includes deck archetypes and storyline explanation (schema 4.176.0).

- **Agent wiki** (`docs/wiki/`): four new pages — the layout catalog (every
  kind with its forms, patterns by family with their DeckSpec reach,
  charts, diagrams, and how to preview each), the slide-estate and
  segments guide (`regions` arrangements and kinds, raw
  `compose`, content-sized versus filling blocks, and the width at which each
  visual still draws), nine deck archetypes mapped slide by slide onto kinds
  with ghost decks, and the slide design rules a partner-level reviewer
  applies (Pyramid Principle tests, dot-dash storyboard, title – exhibit –
  takeaway, chart choice by comparison, the twelve failure modes and where the
  product catches them). Each playbook gains a domain-conventions section
  (five-Cs findings and rating ladders; heat-map scales and remediation
  storylines; red-flag reports and IC papers; the Five Case Model, TCO and
  benefits registers).

### Changed

- **Security baseline:** require Go 1.26.9 for builds and container images,
  update `golang.org/x/net` to v0.60.0 and its required dependencies, and pin
  golangci-lint v2.12.2 for Go 1.26 compatibility. These updates address the
  October 2026 Go HTTP/2, HTTP, TLS, and textproto vulnerabilities.

- **Agent wiki** now covers all 50 kinds and 77 patterns, with `cycle` as a
  region kind, one-line `detail`s fit at five options, whole-slide scaling
  under 70%, `exec-summary` reachable from `executive_summary`, the complete
  raw-only pattern list, multi-template `validate_deck_spec`, and the hidden
  tools worth calling by name (`explain_deck_spec`, `list_deck_archetypes`,
  `analyze_deck_rhythm`, `export_deck`). `SKILL.md` points at the wiki from a
  repository checkout.

### Fixed

- Shared CLI/MCP/HTTP generation policies, template analysis and verified table
  repair; template-aware output identities preserve second-template artifacts.
- Planner fact retention, authored diagnostic paths, actual schema coverage,
  media integrity, semantic colours and private render-cache boundaries.
- CI now executes the required render corpus, isolates probes from normal tests,
  calibrates race shards from measured Linux runs and checks deterministic output.

- **Full-slide images**: SVG image cells now use the whole rectangular cell,
  matching PNG images, and honor `image.fit` cover/contain without distortion.
  Native SVG pictures include a visible PNG fallback. Use grid bounds
  `{x: 0, y: 0, width: 100, height: 100}` for edge-to-edge images; explicit
  cell-level `fit` still selects a square frame.

- **`plan_deck`** (`format: "deckspec"`): facts routed to the items of an
  enumerated outline are returned in `slots[].facts` instead of being dropped
  with an empty `unplaced_facts`; a data list after a label about one slide
  ("A chart slide shows the market: 2021 …, 2025 …") stays on that slide
  instead of becoming the deck's outline; "… on the left and … on the right"
  drafts one `regions` slide with the chart data and the number filled in; and
  each `slots[].regions` describes its own slide.
- **Sources**: a `comparison` of figures (fee against fee, weeks against
  weeks) inherits `meta.source` and reports `DATA_WITHOUT_SOURCE` when the
  deck has none, in the two-column and the multi-column rendering.
- **`restore`**: restoring a deck revision restores the template it was bound
  to, including one named by a `template` argument or a `template_path`.

## [1.0.0] - 2026-09-29

First tagged release. Everything below was developed since the initial
commit on 2026-04-02. Ships input schema
4.154.0 (see [docs/SCHEMA_CHANGELOG.md](docs/SCHEMA_CHANGELOG.md)).

### Added

- **Generation engine**: `json2pptx generate` renders a PowerPoint deck from
  structured JSON against a `.pptx` template. All visual identity (theme
  colours, fonts, layouts) comes from the template; the input uses semantic
  colour names (`accent1`, `dk1`, …) resolved through the template theme.
- **Templates**: nine embedded templates (`abstract`, `blue-corporate`,
  `business-template`, `forest-green`, `midnight-blue`, `modern`,
  `modern-template`, `modern-yellow`, `warm-coral`) with per-layout preview
  thumbnails; bring-your-own `.pptx` templates, checked by
  `validate-template` / `template-check` against
  [docs/TEMPLATE_SPEC.md](docs/TEMPLATE_SPEC.md).
- **Content types**: text, bullets (including ordered lists), tables with a
  consulting default style, native SVG charts and diagrams from the `svggen`
  module with a PNG fallback, images with cover / contain fitting, speaker
  notes, slide chrome (trackers, section crumbs, source zones).
- **Shape grids and named patterns**: `shape_grid` layouts and 50+ named
  patterns (KPI cards, roadmaps, process flows, matrices, exec summaries,
  waterfall bridges, team bios, …) that expand at generation time, plus a
  `compose` envelope for several patterns on one slide. See
  [docs/PATTERNS.md](docs/PATTERNS.md).
- **Semantic authoring (DeckSpec)**: compact YAML / JSON describing slide
  intent and content, compiled to patterns and layouts with per-kind closed
  schemas and unknown-field diagnostics.
- **Fit and quality diagnostics**: `validate -fit-report` findings for
  overflow, density, contrast, readability (12pt floor) and composition, with
  machine-actionable fixes; see [docs/FIT_FINDINGS.md](docs/FIT_FINDINGS.md).
  Contrast on layout backgrounds is enforced to WCAG AA.
- **MCP server** (`json2pptx mcp`): generate, validate, plan_deck,
  recommend_visual, analyze_deck_rhythm, repair_slide, pattern and template
  discovery, rendered-slide images and a visual-review loop for agents.
- **HTTP API** (`json2pptx serve`) and a Docker image published to GHCR.
- **Exports**: PDF and speaker-notes handouts; `pptx2jpg` for slide images.
- **Agent skills** (`skills/`) installed alongside the binary by
  `make install`, `install.sh`, `install.ps1` and the dist archives.
- **Deck-level style defaults** for tables and cells; see
  [docs/STYLE_DEFAULTS.md](docs/STYLE_DEFAULTS.md).

[Unreleased]: https://github.com/sebahrens/json2pptx/compare/v1.2.0...HEAD
[1.2.0]: https://github.com/sebahrens/json2pptx/compare/v1.0.0...v1.2.0
[1.0.0]: https://github.com/sebahrens/json2pptx/releases/tag/v1.0.0
