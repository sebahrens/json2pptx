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
`cache_dir`, `validation_mode`), `storage`, `images`, `svg`. New in this change:

| Key | Meaning |
| --- | --- |
| `assets.roots` | image-pack root directories, searched in order; replaced by `JSON2PPTX_ASSETS` when that is set. Default when unset: the `assets` directory of each data location (`json2pptx paths --kind assets`) |
| `fonts.dirs` | extra font directories, scanned after `$JSON2PPTX_FONT_DIRS` and before the data, per-user and system font directories; see [Fonts](#fonts) |

| `font_map` | which open face stands in for a family the host may not have: family -> `{family, exact, class, margin_pct}`; overlays the built-in alias table (Calibri -> Carlito, Cambria -> Caladea, Times New Roman -> Liberation Serif, ...). `JSON2PPTX_FONT_MAP` (a JSON object of the same shape) replaces it; a template's metadata `font_map` wins over both. See `docs/FIT_FINDINGS.md`, "Font stand-ins" |
| `agent_notes.instructions` | text appended to the MCP `initialize` instructions; with `agent_notes.instructions_first: true` it is numbered step 0 of the quality workflow instead |
| `agent_notes.plan_deck` | text appended to the `plan_deck` tool description |
| `agent_notes.get_started` | text put first among `get_started`'s `notes` |
| `agent_notes.skill` | overlay `json2pptx skill install` appends to the installed generate-deck `SKILL.md` |

Later features add their keys as new fields on `Config` (default template,
font directories, tool paths, agent notes, ...); the loader and discovery do not
change for them.

## Where other things live

- Image packs: `assets.roots`, `JSON2PPTX_ASSETS` (an OS path list), else
  `<data>/assets` (Windows `%LOCALAPPDATA%\json2pptx\assets`, macOS
  `~/Library/Application Support/json2pptx/assets`, Linux
  `$XDG_DATA_HOME|~/.local/share/json2pptx/assets`), then legacy `~/.json2pptx/assets`.
- Templates: `--templates-dir`, `JSON2PPTX_TEMPLATES_DIR`, then `<data>/templates`
  (macOS gains `~/Library/Application Support/json2pptx/templates`), then the legacy
  dotfile directories, then `./templates`, then the embedded set.
- Layout-preview cache: `<cache>/layout-previews` with `<cache>` from
  `JSON2PPTX_CACHE_DIR`, `JSON2PPTX_HOME/cache` or `~/Library/Caches/json2pptx`,
  `%LOCALAPPDATA%\json2pptx`, `$XDG_CACHE_HOME|~/.cache` + `json2pptx`. A
  pre-existing `~/.cache/json2pptx/layout-previews` is still used until the new
  directory exists.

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
