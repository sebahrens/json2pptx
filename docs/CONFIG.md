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
- Templates: `--templates-dir`, `JSON2PPTX_TEMPLATES_DIR`, then `<data>/templates`
  (macOS gains `~/Library/Application Support/json2pptx/templates`), then the legacy
  dotfile directories, then `./templates`, then the embedded set.
- Layout-preview cache: `<cache>/layout-previews` with `<cache>` from
  `JSON2PPTX_CACHE_DIR`, `JSON2PPTX_HOME/cache` or `~/Library/Caches/json2pptx`,
  `%LOCALAPPDATA%\json2pptx`, `$XDG_CACHE_HOME|~/.cache` + `json2pptx`. A
  pre-existing `~/.cache/json2pptx/layout-previews` is still used until the new
  directory exists.
