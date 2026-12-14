# JSON Input Format — Advanced Topics

Companion to [INPUT_FORMAT.md](INPUT_FORMAT.md), split out so the tutorial stays
within its line budget (`cmd/json2pptx/schema_docs_doctor_test.go`). The
canonical field list is still the live schema: `get_input_schema` (MCP) or
`json2pptx input-schema` (CLI).

## Patch input

Editing tools accept a *patch* envelope rather than a full `PresentationInput`:

```json
{
  "base": {
    "template": "midnight-blue",
    "slides": [
      {"layout_id": "title",   "content": [{"placeholder_id": "title", "type": "text", "text_value": "Original"}]},
      {"layout_id": "content", "content": [{"placeholder_id": "title", "type": "text", "text_value": "Slide 2"}]}
    ]
  },
  "operations": [
    {"op": "replace", "slide_index": 0, "slide": {"layout_id": "title",   "content": [{"placeholder_id": "title", "type": "text", "text_value": "Updated"}]}},
    {"op": "add",     "slide_index": 2, "slide": {"layout_id": "content", "content": [{"placeholder_id": "title", "type": "text", "text_value": "New"}]}},
    {"op": "remove",  "slide_index": 1}
  ]
}
```

Operations are applied in order; indices are 0-based. The patch envelope is detected automatically when an input contains an `operations` array.

## Local asset paths

`icon.path`, `image_value.path`, shape-grid `image.path`, and `background.image` accept two convenience expansions before resolution against the input base directory:

- A leading `~/` (or bare `~`) expands to the invoking user's home directory; on Windows `~\` does too.
- `$VAR` and `${VAR}` (on Windows also `%VAR%`) expand via the process environment, for allow-listed names only: `HOME` (the home directory when unset), `BRAND_ASSETS`, and any `JSON2PPTX_*` variable; on Windows also `USERPROFILE`, `LOCALAPPDATA` and `APPDATA`. An unset `$JSON2PPTX_ASSETS` or `$JSON2PPTX_ICONS` resolves to the per-OS directory printed by `json2pptx paths`.

So `~/assets/logo.svg` and `$BRAND_ASSETS/logo.svg` resolve as expected instead of being passed literally to the filesystem. An unset **or non-allow-listed** environment variable yields an `ASSET_PATH_ENV_UNSET` finding (with `details.env_variable` naming the var) rather than silently collapsing to an empty path; other variables are never expanded, so their values cannot surface in a diagnostic. Path diagnostics quote only the raw input path, never the expanded or absolute one. Traversal and symlink protections still apply against the expanded path, and when `ALLOWED_IMAGE_PATHS` is configured, `icon.path` (shape-grid and panel icons, and `preview_icon`) must resolve under one of its roots, exactly like image paths. Diagram data icons rendered by svggen (e.g. timeline `items[].icon`) accept only a bundled name, inline SVG, or a `data:` URI (at most 512 KB decoded; raster at most 4096×4096 px). Remote URLs and local file paths there are ignored — use a shape-grid or panel icon, whose `path`/`url` go through the guarded resolvers.

### Placeholder pictures (`placeholder:<name>`)

Where the real picture is not available yet, any picture `path` (DeckSpec `image` as a string or `{path}`, `layout_page` picture slots, pattern images such as `image_case`, `image_value.path`, `shape_grid` image cells) takes `placeholder:photo` (or `placeholder:portrait`, `placeholder:logo`, ...: lower-case letters, digits and hyphens, up to 24; the name only feeds the default alt text). The engine draws a neutral wireframe picture in the template's `lt2` / `dk2` colours at the exact size of the box: no file, no network, no crop, so no `IMAGE_HEAVY_CROP`. It is not a slide background (refused as `BACKGROUND_IMAGE_PATH`). The deck is flagged with refuse-class `PLACEHOLDER_IMAGE` (also at `validate -fit-report`, `validate_input` and `validate_deck_spec`; CLI `generate` writes the deck but reports `deterministic_ready: false`) until each one is replaced by a real image, so it is never approved as final. Size the real picture to the aspect `examine_template` gives a picture placeholder (`aspect_ratio`, `image_px` at 150 dpi) or the `layout_page` slot listing shows (`picture 1.78:1, 2000x1125 px`).

```json
{"kind": "layout_page", "layout": "Title + subtitle + picture", "title": "Field team on site", "slots": {"image": {"path": "placeholder:photo", "alt": "Field team"}}}
```

### Image packs (`<pack>:<name>`)

Wherever an image takes a local `path` (`image_value`, grid / compose / pattern images, slide `background.image`), `"path": "demo:office-meeting"` resolves a named image from an installed pack instead of a file path. A pack is a directory `<root>/<pack>/` holding `manifest.json` and its image files; roots come from `JSON2PPTX_ASSETS` (an OS path list) or default to `~/.json2pptx/assets`.

```json
{"images": [{"name": "office-meeting", "file": "photos/meeting.jpg", "tags": ["office", "people"],
             "focal_point": {"x": 0.3, "y": 0.4}, "aspect": "3:2", "description": "Team around a table"}]}
```

- Pack names are letters, digits, `-` and `_` (at least two characters; a directory such as `Brand-Pack` is the pack `brand-pack`, and a reference matches it in any case); image names are letters, digits, `.`, `_`, `-`. A manifest `file` must be a relative image path that stays inside the pack after symlink resolution; `\` separators (Windows tooling) and a UTF-8 BOM are accepted. `aspect` is the string `"W:H"`. A manifest without an `images` array (another tool's `covers`, say) lists nothing: `list_assets` and the `IMAGE_PATH` message name the keys found and the expected shape, and `hint` also reports entries it skipped (a name `Resolve` would reject, a duplicate name, where the first entry is used), entries listed but unusable (file missing or escaping the pack), and directories holding a `manifest.json` whose names cannot be packs.
- The entry's `focal_point` is used when the deck's own image sets none; an explicit `focal_point` wins.
- Not pack references: URLs (`https:`, `http:`, `data:`, `file:`), Windows drive paths (`C:\x`, `C:/x`) and anything with a path separator after the colon.
- An unknown pack or name reports `IMAGE_PATH` (`BACKGROUND_IMAGE_PATH` for a background) at the authored field; `details.did_you_mean` lists close `<pack>:<name>` references. The same size caps as local images apply.
- Decks without pack references are unaffected. `json2pptx list-assets [<pack>] [--tag t]` / MCP `list_assets` list the installed packs, or one pack's images (`ref`, tags, aspect, description, focal point) filtered by tag. With `aspect` (`"W:H"` or a width/height number, the picture slot's ratio from `examine_template`; `--aspect` on the CLI) the images come back least-cropped first, each with `discard_pct`: the share a cover fit throws away (the file's own pixel size wins over the manifest `aspect`; `-1` and last when neither is known). `IMAGE_HEAVY_CROP` carries the same ranking as `fix.params.alternatives` (up to three `{ref, discard_pct}` from the installed packs that crop less).
- `json2pptx assets build <deck.pptx> --pack <name> [--meta meta.json] [--out ROOT] [--long-edge 1920] [--quality 88] [--skip-unlisted] [--json]` builds a pack from a deck: the first raster `p:pic` of every slide (SVG and other non-raster media are passed over), its `a:srcRect` crop applied, resized so the long edge is at most `--long-edge` (never enlarged), written as JPEG (`<name>.jpg`) with a deterministic `manifest.json` (`name`, `file`, `tags`, `focal_point`, `aspect` `"W:H"`). `--out` defaults to the first root of `JSON2PPTX_ASSETS`. Curated names, tags, focal points and descriptions come from an optional sidecar keyed by the sha256 of the source media (`{"<sha256>": {"name": "hero", "tags": ["cover"], "focal_point": {"x": 0.3, "y": 0.4}, "description": "..."}}`); an unlisted picture is named `img-<first 8 hex of its sha256>` (stable across runs) or dropped with `--skip-unlisted`, and an unusable sidecar name falls back to the generated one with a warning. The same media used on several slides is written once. The deck is untrusted: only members named by the slide relationships are read, each under a size cap (64 MiB media, 100 megapixels), a relationship leaving the package is ignored, and names written to disk come only from validated image names. Pure Go, no ImageMagick.

## Deck structure details

**Unnumbered and relabelled dividers.** Back matter is not a chapter: a divider titled Appendix / Appendices / Backup / Annex / Q&A / Questions / Thank you gets no number and does not advance the count, so an Appendix after three chapters no longer renders as "04". A slide-level `section_number` overrides the automatic number on any divider: `false` suppresses it (and the divider is not counted), a short label of at most 4 characters (`"A"`, `"02"`, `"IV"`) renders verbatim, and a numeric label restarts the count from its value. In a `structure` block, `sections[].appendix: true` does the same for the whole section: an unnumbered divider, no entry in `auto_agenda`, and a running section of "Appendix: <title>" for `chrome.tracker` / `chrome.section_crumb`. Appendix slides — those after a divider titled Appendix / Appendices / Backup / Annex (up to the next ordinary divider), or in a `structure.sections[]` entry with `appendix: true` — are back matter for the rhythm checks too: they neither form nor extend a run for `DECK_MONOTONY`, `analyze_deck_rhythm` (`break_run`, `bullets_heavy`) or the DeckSpec `SEMANTIC_RHYTHM_MONOTONY` / `SEMANTIC_RHYTHM_DENSITY` warnings. A raw divider with only `section_number: false` does not open back matter; title it Appendix, set the slide-level `appendix: true` on the divider, give it a single-letter `section_number` such as `"A"` after numbered chapters (a deck that letters every chapter A, B, C is not an appendix), or use `sections[].appendix`.

**Continued exhibits.** An exhibit split across slides — a table too long for one — is one unit of the argument. Mark the parts in the title: a trailing `(1/2)` / `(2/2)`, `[2 of 3]`, `– 2/3`, or `(cont.)` / `(continued)` on the later parts, with the same title text before the marker. The parts then count once for every run check (`DECK_MONOTONY`, `analyze_deck_rhythm` `pattern_runs` / `motif_runs` / `break_run`, `score_deck`'s composition axis and the DeckSpec `SEMANTIC_RHYTHM_MONOTONY`), so following a "split the table" finding does not earn a monotony finding. Keep the parts adjacent: up to three slides sitting between two parts — typically a section divider inserted to break a run — are reported (`analyze_deck_rhythm` recommendation `continuation_interrupted`, `score_deck` composition diagnostic `continuation_interrupted` at 10 points, DeckSpec `SEMANTIC_RHYTHM_CONTINUATION_SPLIT`), because the divider's section then labels the second part.

**Appendix page numbers.** When the footer shows page numbers, back-matter slides read `A1`, `A2`, … in the slide-number position instead of continuing the main deck's count (go-slide-creator-khzni). The letter is the divider's single-letter `section_number`, the letter of an "Appendix B: …" title, or `A`; the count restarts per letter. The appendix divider itself shows no page number. Main-deck slides keep contiguous numbers — a slide after the back matter (a closing slide) continues the main count rather than its physical position — and a `{current} / {total}` format counts only the main deck (appendix slides show the bare label). Appendix labels are written as literal text, not PowerPoint's auto-updating slide-number field; a deck without back matter keeps the auto field on every slide. The DeckSpec `section` kind with `appendix: true` compiles to a raw divider with `appendix: true`.
