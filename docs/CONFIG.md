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
| `templates.dirs` | template directories searched in order, first hit wins (`~`, `$VAR` expand; a relative entry is relative to the config file). A company share and a personal directory can both be listed. Replaced by `JSON2PPTX_TEMPLATES_DIR` (an OS path list: `:` on Unix, `;` on Windows) and by `--templates-dir` (repeatable, or one path list) |
| `templates.dir` | the older single-directory key; searched after `dirs` |
| `templates.default` | the template a deck gets when it pins none and the call names none. Any name the template directories resolve. Overridden by `JSON2PPTX_DEFAULT_TEMPLATE` and `--default-template` (`generate`, `mcp`, `semantic`) |
| `templates.include_bundled` | `false` hides the nine templates embedded in the binary from `templates`, `list_templates`, `get_started`, error suggestions and archetype defaults. Overridden by `JSON2PPTX_BUNDLED_TEMPLATES=0\|1`. Default `true` |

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
