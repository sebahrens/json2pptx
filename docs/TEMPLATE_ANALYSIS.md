# Template Programmability Matrix

This document records, per template in `templates/`, whether it is **programmable** (regenerable from `cmd/mktemplate`) or **designer-owned** (must be repaired in place, not regenerated). It exists to prevent future agents from auto-regenerating designer artefacts and overwriting their visual identity — embedded PNG/SVG/WDP decorative assets, custom per-layout decorative shapes, intentional theme polarities, and bespoke layout naming cannot be reproduced from the `mktemplate` theme definitions.

Programmability is independent of conformance. A template that fails `json2pptx template-check` may still be designer-owned and must be repaired in place; see `docs/TEMPLATE_SPEC.md` for the conformance spec and `CONTRIBUTING.md` for the repair workflow.

## Matrix

| Template | Owner | Programmable? | Conformance (`template-check`) | Notes |
|---|---|---|---|---|
| `midnight-blue.pptx` | mktemplate | Yes | PASS (1 WARN — Section Number placeholder name) | Programmatic template, defined in `cmd/mktemplate/main.go`. Regenerable via `go run ./cmd/mktemplate -name midnight-blue -out templates/midnight-blue.pptx`. First-class supported template. |
| `warm-coral.pptx` | mktemplate | Yes | PASS (1 WARN — Section Number placeholder name) | Programmatic template, defined in `cmd/mktemplate/main.go`. Regenerable via `go run ./cmd/mktemplate -name warm-coral -out templates/warm-coral.pptx`. First-class supported template. |
| `studio-rail.pptx` | mktemplate | Yes | PASS | Designer-grade synthetic, defined in `cmd/mktemplate/designer.go` / `designer_defs.go`. Regenerable via `go run ./cmd/mktemplate -designer -outdir templates`. First-class supported template. |
| `atlas-multimaster.pptx` | mktemplate | Yes | PASS | Designer-grade synthetic, defined in `cmd/mktemplate/designer.go` / `designer_defs.go`. Regenerable via `go run ./cmd/mktemplate -designer -outdir templates`. First-class supported template. |
| `harbor-artwork.pptx` | mktemplate | Yes | PASS | Designer-grade synthetic, defined in `cmd/mktemplate/designer.go` / `designer_defs.go`. Regenerable via `go run ./cmd/mktemplate -designer -outdir templates`. First-class supported template. |

Conformance counts come from `json2pptx template-check`. Allow-list entries (with `sha256` and tracking issue) live at `internal/template/testdata/conformance_allowlist.json`; the corpus test `internal/template/conformance_corpus_test.go` is the gate.

## Why designer templates must NOT be regenerated

Designer templates carry visual identity that `cmd/mktemplate` cannot reproduce:

- **Embedded decorative assets** under `ppt/media/` (PNG, SVG, WDP) — backgrounds, logos, illustrations, photo frames. `mktemplate` only emits theme XML; it has no path to recreate raster or vector art.
- **Custom per-layout decorative shapes** — gradient bars, accent ribbons, photo frames placed directly in `slideLayout*.xml`. These shapes are tuned to the template's brand and would be lost on regeneration.
- **Intentional theme polarities** — some designer templates deliberately invert dark/light slots for light-on-dark or dark-on-light identities. Regenerating from `mktemplate` would force the default polarity and destroy the look.
- **Custom layout naming** — designer layouts use names like `Section Break 1`, `Custom Layout`, `111_Custom Layout` that the classifier must rename in place to canonical roles; regeneration would not preserve the original layout XML.

## How to repair a designer template

Repair the existing `.pptx` **in place** — do not run `mktemplate` against it. The canonical repair workflow lives under `go-slide-creator-vqad` and is fully agent-executable (no PowerPoint required):

1. Unzip the `.pptx` (OOXML zip archive).
2. Read existing `slideLayout*.xml` + `theme1.xml` to understand background fills, decorative shapes, fonts, and colors.
3. Run the layout classifier (`internal/template/classifier`) over existing layouts and **rename in place** any layout that is structurally a canonical role under a non-canonical name — do not author a new duplicate.
4. For genuinely missing layouts, author new `slideLayout*.xml` files that copy decorative elements from existing layouts so they inherit the same look. Update `presentation.xml.rels` and `[Content_Types].xml` accordingly.
5. Apply theme polarity swaps directly in XML where required.
6. Re-zip and overwrite `templates/<name>.pptx`. Embedded assets under `ppt/media/*` MUST be preserved byte-for-byte (verify with sha256 manifest before/after).
7. Run `json2pptx template-check <template.pptx>` — must show `PASS` with zero `[WARN]` and zero `[FAIL]`.
8. Render every layout to JPG via `pptx2jpg` and run the `slide-visual-qa` skill (Haiku subagent) on the output. Iterate steps 4–7 until no critical visual findings remain.

PowerPoint may also be used to edit these templates if available, but it is not required and is not the preferred path for agent-driven repair.

## Adding a new template

- **Programmable theme variant**: add a new entry to the `templates` slice in `cmd/mktemplate/main.go`, regenerate, and verify with `template-check`. The template inherits the canonical layout XML produced by `mktemplate`.
- **Designer-owned template**: drop the `.pptx` under `templates/`, run `template-check`, and follow the repair workflow above until conformant. Add a temporary allow-list entry under `internal/template/testdata/conformance_allowlist.json` only if a tracking issue exists; the allow-list MUST shrink over time, never grow.

## Related docs

- `docs/TEMPLATE_SPEC.md` — what a conformant template must contain
- `CONTRIBUTING.md` (`Adding a Template`) — the conformance gate and allow-list mechanics
- `internal/template/testdata/conformance_allowlist.json` — current allow-list with tracking issues per template
