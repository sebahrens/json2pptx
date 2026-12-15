# Deployment config file

One YAML file configures a json2pptx deployment. Every entry point reads it:
`generate`, `mcp`, `serve`, `semantic`, `templates`, `list-assets`, `skill-info`
and the rest. A missing file means built-in defaults, never an error (the
container image relies on this: it passes `--config /app/config.yaml` whether or
not one is mounted).

## Discovery

First hit wins:

1. `--config FILE` (accepted by every command; `generate`, `mcp` and `serve`
   declare it themselves, all other commands have it hoisted into
   `JSON2PPTX_CONFIG` before they run)
2. `$JSON2PPTX_CONFIG`
3. `config.yaml` in each config directory, in the order `json2pptx paths --kind config`
   prints: `$JSON2PPTX_CONFIG_DIR`, `$JSON2PPTX_HOME/config`, the per-OS directory
   (Windows `%APPDATA%\json2pptx`, macOS `~/Library/Application Support/json2pptx`,
   Linux `$XDG_CONFIG_HOME/json2pptx` or `~/.config/json2pptx`), then the legacy
   `~/.json2pptx` and `~/.md2pptx`
4. none: defaults

`json2pptx paths` reports the file in effect as `config_file` / `config_source`.

## Precedence

flag > `JSON2PPTX_*` environment variable > config file > per-OS default >
built-in. Relative paths in the file are relative to the file's own directory.
Path values may use `~`, `$VAR` / `${VAR}` and, on Windows, `%VAR%`, for
`HOME`, `BRAND_ASSETS`, `JSON2PPTX_*` and (Windows) `USERPROFILE`,
`LOCALAPPDATA`, `APPDATA`. An entry that references an unset or other variable is
skipped with a warning.

## Keys

The schema is `internal/config.Config`; the file is parsed strictly, so an
unknown key is an error. Existing keys: `server`, `templates` (`dir`,
`cache_dir`, `validation_mode`), `storage`, `images`, `svg`. Newer keys:

| Key | Meaning |
| --- | --- |
| `assets.roots` | image-pack root directories, searched in order; replaced by `JSON2PPTX_ASSETS` when that is set. Default when unset: the `assets` directory of each data location (`json2pptx paths --kind assets`) |
| `fonts.dirs` | extra font directories, scanned after `$JSON2PPTX_FONT_DIRS` and before the data, per-user and system font directories; see [Fonts](#fonts). A face found in them (or in the data fonts directory) is measured exactly and counts as host independent, so autofit and diagram measuring use it rather than the Liberation Sans stand-in |

| `font_map` | which open face stands in for a family the host may not have: family -> `{family, exact, class, margin_pct}`; overlays the built-in alias table (Calibri -> Carlito, Cambria -> Caladea, Times New Roman -> Liberation Serif, ...). `JSON2PPTX_FONT_MAP` (a JSON object of the same shape) replaces it; a template's metadata `font_map` wins over both. See `docs/FIT_FINDINGS.md`, "Font stand-ins" |
| `agent_notes.instructions` | text appended to the MCP `initialize` instructions; with `agent_notes.instructions_first: true` it is numbered step 0 of the quality workflow instead |
| `agent_notes.plan_deck` | text appended to the `plan_deck` tool description |
| `agent_notes.get_started` | text put first among `get_started`'s `notes` |
| `agent_notes.skill` | overlay `json2pptx skill install` appends to the installed generate-deck `SKILL.md` |
| `templates.dirs` | template directories searched in order, first hit wins (`~`, `$VAR` expand; a relative entry is relative to the config file). A company share and a personal directory can both be listed. Replaced by `JSON2PPTX_TEMPLATES_DIR` (an OS path list: `:` on Unix, `;` on Windows) and by `--templates-dir` (repeatable, or one path list) |
| `templates.dir` | the older single-directory key; searched after `dirs` |
| `templates.default` | the template a deck gets when it pins none and the call names none. Any name the template directories resolve. Overridden by `JSON2PPTX_DEFAULT_TEMPLATE` and `--default-template` (`generate`, `mcp`, `semantic`) |
| `templates.include_bundled` | `false` hides the five templates embedded in the binary from `templates`, `list_templates`, `get_started`, error suggestions and archetype defaults. Overridden by `JSON2PPTX_BUNDLED_TEMPLATES=0\|1`. Default `true` |

Later features add their keys as new fields on `Config` (font directories,
tool paths, agent notes, ...); the loader and discovery do not change for them.

## Template directories and the default template

A template name resolves from, first hit wins: the configured directories in
order (`--templates-dir` values, else `JSON2PPTX_TEMPLATES_DIR`, else
`templates.dirs` then `templates.dir`, else the legacy `MD2PPTX_TEMPLATES_DIR`),
then the per-OS user directories (`json2pptx paths --kind templates`), then, when
nothing was configured, `./templates`, then the embedded set unless
`templates.include_bundled` is `false`. A personal directory therefore adds to
a company share instead of being replaced by it. A template's
`<name>.settings.yaml` sidecar is read from the directory the template file
came from. `templates`, `skill-info`, `semantic`, `generate`, `mcp` and `serve`
all resolve through this one rule.

The default template for a deck that pins none: the call's `template` argument >
`meta.template` > `templates.default` > the archetype's preference
(`list_deck_archetypes.default_template` reports the effective value). An
archetype preference naming a template this install cannot resolve is skipped
silently. `recommend_visual` recipes and `make_deck` use the configured default,
else `midnight-blue` while it exists, else the first available template. A raw
deck given to `generate` with no `template` gets the configured default too.

## Environment variables

Every setting has a `JSON2PPTX_`-prefixed variable. The unprefixed names
(`TEMPLATES_DIR`, `OUTPUT_DIR`, `ALLOWED_IMAGE_PATHS`, `SVG_*`, `MAX_PNG_WIDTH`,
`PPROF_*`, `TEMP_*`, `TEMPLATE_VALIDATION_MODE`) stay accepted as deprecated
aliases: the prefixed name wins when both are set, and the first use of an alias
prints one deprecation note on stderr. `PORT` is the exception: hosting
platforms inject it, so it is accepted without a note (`JSON2PPTX_PORT` wins).
A generic name such as `TEMPLATES_DIR` therefore cannot silently outrank
`JSON2PPTX_TEMPLATES_DIR`, and every command honours both.

## `json2pptx config show`

`json2pptx config show [--json] [--templates-dir DIR]` prints what the process
picked up, each value with its `source` (`flag`, `env:NAME`, `file:PATH`,
`os-default`, `legacy`, `cwd`, `path`, `well-known`, `builtin`) and whether it
`exists`: the config file, the template directories in search order, whether the
bundled set is offered, the default template, asset roots, icon sets, font
directories, the external tools (resolved binary, or every location tried),
the MCP tool profile, skill directories and agent notes. A configured
directory that does not exist is reported as a `TEMPLATES_DIR_MISSING`
warning (and an unresolvable default as `DEFAULT_TEMPLATE_NOT_FOUND`). Text
output keeps native path separators; JSON uses forward slashes.

MCP: `get_capabilities(sections:["deployment"])` returns the same object with
the home directory masked as `~`; `get_started.runtime.deployment` is one line
that appears only when something is configured or missing.
| `layout_vocab` | extra layout-name words, `role: [words]` (e.g. `closing: [abschlussfolie]`; `=word` matches a whole word only); merged with `layout-vocab.json` in a config directory and the file named by `JSON2PPTX_LAYOUT_VOCAB`. See `docs/TEMPLATE_SPEC.md`, "Layout-name vocabulary" |

| `brief_vocab` | extra `plan_deck` brief cue words, each a list: `slide_nouns` (what a count counts: `Charts`), `audience_labels` (`Adressaten`), `comparison_cues` (`Gegenüberstellung`). Built in: English, German, French, Italian and Spanish cues, read together, so a brief in any of them (or a mix) states its slide count, audience, talk length, template and agenda / divider asks and its comparisons |
| `language` | default BCP 47 text language of generated runs, footers, notes and charts (`de-CH`); `JSON2PPTX_LANG` overrides it, a deck's own `language` overrides both; unset: the template's own language when it is not English, else `en-US` |

Later features add their keys as new fields on `Config` (default template,
font directories, tool paths, agent notes, ...); the loader and discovery do not
change for them.

## Where other things live

- Image packs: `assets.roots`, `JSON2PPTX_ASSETS` (an OS path list), else
  `<data>/assets` (Windows `%LOCALAPPDATA%\json2pptx\assets`, macOS
  `~/Library/Application Support/json2pptx/assets`, Linux
  `$XDG_DATA_HOME|~/.local/share/json2pptx/assets`), then legacy `~/.json2pptx/assets`.
- Templates: `--templates-dir`, `JSON2PPTX_TEMPLATES_DIR` or `templates.dirs`
  (path lists, see above), then `<data>/templates` (macOS gains
  `~/Library/Application Support/json2pptx/templates`), then the legacy dotfile
  directories, then `./templates` (only when nothing was configured), then the
  embedded set.
- Layout-preview cache: `<cache>/layout-previews` with `<cache>` from
  `JSON2PPTX_CACHE_DIR`, `JSON2PPTX_HOME/cache` or `~/Library/Caches/json2pptx`,
  `%LOCALAPPDATA%\json2pptx`, `$XDG_CACHE_HOME|~/.cache` + `json2pptx`. A
  pre-existing `~/.cache/json2pptx/layout-previews` is still used until the new
  directory exists.
- One cache root: the render cache (`<cache>/render`) and the extracted
  template previews (`<cache>/template-previews`) sit beside the layout previews,
  so `JSON2PPTX_CACHE_DIR` (or `JSON2PPTX_HOME/cache`) moves all three;
  `JSON2PPTX_RENDER_CACHE_DIR` still overrides the render cache alone. The old
  `<os user cache dir>/json2pptx-render` folder is deleted on first use (that
  exact folder only; errors ignored). `json2pptx paths --kind cache` and
  `json2pptx config show` (`cache_root`, also in `get_capabilities.deployment`)
  report the root. Cache keys and contents are unchanged.

## Fonts

Text is measured and rendered with fonts found on a per-OS search path. Scanned
in this order (existing directories only; `json2pptx paths --kind fonts` prints
the whole list and which entries exist):

1. `$JSON2PPTX_FONT_DIRS`, an OS path list (`;` on Windows, `:` elsewhere)
2. `fonts.dirs` in the config file (a YAML list; `~`, `$VAR`, `%VAR%` allowed,
   relative entries are relative to the file)
3. the per-OS data fonts directory: Windows `%LOCALAPPDATA%\json2pptx\fonts`, macOS
   `~/Library/Application Support/json2pptx/fonts`, Linux
   `$XDG_DATA_HOME|~/.local/share/json2pptx/fonts`; then the legacy `~/.json2pptx/fonts`
4. per-user OS font directories: Windows `%LOCALAPPDATA%\Microsoft\Windows\Fonts`,
   macOS `~/Library/Fonts`, Linux `$XDG_DATA_HOME/fonts`, `~/.local/share/fonts`, `~/.fonts`
5. system font directories (`/usr/share/fonts`, `/Library/Fonts`, `C:\Windows\Fonts`, ...);
   on Linux every `XDG_DATA_DIRS` entry gets its own `fonts` directory
6. under WSL, `/mnt/c/Windows/Fonts`

```yaml
fonts:
  dirs:
    - /opt/brand/fonts
    - ~/Documents/template-fonts
```

The scanned index is cached in `<cache>/fonts/fontindex-<digest>.bin` (Windows
`%LOCALAPPDATA%\json2pptx`, macOS `~/Library/Caches/json2pptx`, Linux
`$XDG_CACHE_HOME|~/.cache` + `json2pptx`). The digest covers the directory list and
every directory's modification time, so adding or removing a font file rebuilds
it on the next run and stale index files are deleted. Fonts are not scanned
until the first text measurement needs one. A family found in none of these
directories still falls back to the embedded Liberation Sans, as before.

`json2pptx fonts --check` reports whether Carlito (the metric-compatible Calibri
clone LibreOffice renders Calibri templates with) is on the path;
`json2pptx fonts --install` writes the embedded Regular and Bold faces and their
license to the per-user OS font directory (`--install-dir` prints it, `--dest DIR`
overrides it, Windows also registers the faces under HKCU). The installers run
it unless `--skip-fonts` / `-SkipFonts` / `SKIP_FONTS=1` is given. Italic and
bold-italic faces are not shipped; LibreOffice synthesizes them from Regular
and Bold.
## Agent notes

`agent_notes` is the deployment's text channel to agents: an operator who wants
agents to consult an internal wiki, or to use an in-house template first, says so
here instead of patching the engine. Every key is empty by default, so a stock
install sends nothing extra and the payload byte budgets measure the engine only.

```yaml
agent_notes:
  instructions: "Search the internal wiki for the brief's archetype before plan_deck."
  instructions_first: true        # numbered step 0 instead of a closing line
  plan_deck: file:notes/plan.txt  # inline text, or file:<path> (relative to this file)
  get_started: "Use the in-house template unless the user names another."
  skill: file:notes/skill-overlay.md
```

- A value is inline text or `file:<path>`; the path is expanded like any config
  path and a relative one is relative to the file holding the key. A missing
  file is skipped with a warning on stderr, never a startup error.
- `JSON2PPTX_AGENT_NOTES_FILE` points at a YAML file holding the same keys; it
  replaces the config file's `agent_notes` block.
- The three MCP notes are cut at 600 bytes, `skill` at 2048, with a warning when
  they are exceeded. They are opaque text: the engine adds nothing around them.
- The notes are read when `json2pptx mcp` starts (the `plan_deck` description is
  fixed then), so changing them needs a restart. `get_started` also prints the one
  built-in line about the companion wiki (`wiki_search`, server `json2pptx-wiki`),
  which hosts without the skill otherwise never learn; deployment text adds to it.
- `skill`: see `json2pptx skill install --overlay FILE`. The overlay is, in order,
  `--overlay`, `agent_notes.skill`, then `skill-overlay.md` in the config
  directory (legacy `~/.json2pptx` included). Its body is appended to the
  installed `generate-deck/SKILL.md` under the heading "Deployment notes"; a
  `description:` in the overlay's own frontmatter replaces the skill's. The copy
  under `references/` and every other file stay as shipped, and `skill status`
  compares Markdown by version stamp, so an overlay never reads as drift.
