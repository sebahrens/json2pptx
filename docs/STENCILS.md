# Stencils

A **stencil** is a hand-built, native-shape slide kept in a companion `.pptx`
next to a template: a gradient process strip, a hexagon cycle, a stepped
timeline. A generated slide references a stencil by id and supplies text for
its named **slots**; the generator clones the stencil's shapes into the slide
and fills the slots. Patterns approximate such graphics in code; a stencil
reproduces the designer's exact geometry.

Code: `internal/stencil/` (format, loading, validation, `Render`) and
`internal/generator/stencil_render.go` (placing the clone). Scope today:
format, loader, `validate-stencils`, rendering, fit and contrast checks over
slots, the DeckSpec `stencil` kind and the MCP `show_stencil` tool (the DeckSpec profile does not list it: `list_slide_kinds(kinds:["stencil"], template)` returns the pack's ids and example values).
`internal/stencil/frames.go` (`SlotFrames`, `ExampleValues`) feeds them and
`cmd/json2pptx/stencil_findings.go` / `mcp_stencils.go` are the adapters.

## The pack file

`<template>.stencils.pptx`, beside `<template>.pptx` (`templates/acme.pptx`
-> `templates/acme.stencils.pptx`). It is an ordinary deck; **each slide is
one stencil**. Embedded (in-binary) templates have no pack. A `*.stencils.pptx`
file is never listed as a template.

### Stencil id and metadata

Put `key: value` lines in the slide's speaker notes:

```
stencil: process-4-gradient
description: Four-step gradient process strip
kind: process
droppable: steps
```

| key | meaning |
|-----|---------|
| `stencil` | id (lowercase letters, digits, hyphens). Falls back to the slide's name (`cSld/@name`). Required, unique in the pack |
| `description`, `kind` | free text for listings (`kind` is a hint such as `process`, `cycle`, `timeline`) |
| `droppable` | comma list of item collections that may be supplied with fewer items than the stencil draws |

### Slots

A slot is a **text shape (`p:sp`) named `slot:<path>`**, anywhere in the shape
tree (also inside groups). Paths use dots and zero-based indexes, like the
JSON `values` that fill them:

| shape name | filled from |
|------------|-------------|
| `slot:center.label` | `values.center.label` |
| `slot:steps[2].heading` | `values.steps[2].heading` |

Paths must be unique. The slot keeps its geometry, body properties, the first
paragraph's `pPr` and the first run's `rPr`; the supplied text replaces the
rest (a `\n` starts a new paragraph with the same formatting). Style the
sample text in the stencil the way the result should look.

### Item groups

`slot:steps[i].…` slots form the collection `steps`. To let a stencil drop
unused items, wrap everything belonging to item *i* (shapes, connectors,
decoration) in one shape named `item:steps[i]` (normally a group) and list
`steps` under `droppable`. Rules checked by `validate-stencils`:

- indexes are contiguous from 0, with a group (or none) for every index;
- each slot lies inside its own `item:` group;
- items of one collection offer the same slot fields (warning otherwise).

With `droppable`, supplying `k < N` items removes groups `k..N-1` (and any
connector glued to a removed shape). Without it, anything but exactly `N`
items is an error. More than `N` is always an error.

### Placeholders, colours, media

- Layout placeholders on the stencil slide (title, footer, ...) are **not
  cloned**; the target slide's own layout and normal placeholder filling
  provide them.
- Use theme colours (`schemeClr`). Hard-coded `srgbClr` colours are cloned
  unchanged but reported as a warning, since they do not follow the template.
- Pictures (`p:pic`, png/jpg/gif/bmp/tiff/webp/svg/emf) are carried into the
  deck as new media parts, de-duplicated by content hash across slides.
- Not supported yet (validation error): charts, diagrams, OLE objects and
  other relationship types. External hyperlinks are dropped (warning).

## Using a stencil

On a slide in the deck JSON (see [INPUT_FORMAT.md](INPUT_FORMAT.md)):

```json
{
  "layout_id": "slideLayout2",
  "content": [{"placeholder_id": "title", "type": "text", "text_value": "How we deliver"}],
  "stencil": {
    "id": "process-4-gradient",
    "values": {"steps": [
      {"heading": "Plan", "body": "Scope and staff"},
      {"heading": "Build", "body": "Iterate in sprints"}
    ]}
  }
}
```

Every slot of every kept item needs a value; a `values` path that matches no
slot is an error (nothing is silently ignored). Numbers and booleans are
formatted as text; an array of strings becomes one paragraph each. Errors name
the slide and the `values.<path>` at fault. Cloned shapes get fresh shape ids
and keep their `slot:`/`item:` names so later checks can find the slots.

## Fit and contrast findings

`validate -fit-report`, `validate_input(fit_report)` and the DeckSpec tools
check every filled slot at its value path (`/slides/3/stencil/values/steps/2/body`):

| finding | when |
|---------|------|
| `fit_overflow` | the text needs more height than the slot's frame (shape minus insets, at the authored size and weight) and the slot has no `normAutofit`, or not even a 25% shrink fits; `fix.params.max_chars` is an estimate |
| `TEXT_BELOW_READABLE_MIN` | the authored size, or the size `normAutofit` is predicted to shrink to, is under the viewing-mode floor for the slot's role |
| `STENCIL_LOW_CONTRAST` | the first run's colour fails WCAG AA against the fill behind the slot (own fill, else the topmost earlier shape under it, else the slide background); nothing recolours stencil shapes. `contrast_check: false` skips it |
| `INVALID_SLIDE` (refuse) | no pack beside the template, an unknown id, a missing or unknown slot, a wrong item count |

`spAutoFit` slots grow and are not measured; gradient / picture backdrops and
translucent colours are not measured. DeckSpec findings land on the authored
`stencil` / `values` fields (the source map resolves to the nearest of those).

## DeckSpec and MCP

```yaml
- kind: stencil
  title: How we deliver
  stencil: process-4-gradient
  values:
    steps:
      - {heading: Plan, body: Scope and staff}
```

compiles to the raw slide above on `blank-title`. `show_stencil(template)`
lists the template's pack (id, kind hint, description, item counts);
`show_stencil(template, id)` returns the slots with their sample text,
`example_values` and copy-ready `deckspec_slide` / `raw_slide`. It is in the
core and all tool profiles; the default deckspec profile is at its tool limit,
so DeckSpec agents call it by name. `plan_deck` with a `template` adds
`stencils[]` (id, kind, description, matching slide indexes) for stencils whose
`kind` hint is a word of the brief or part of a planned pattern / kind name.
There are no stencil thumbnails yet.

## Validating a pack

```
json2pptx validate-stencils templates/acme.stencils.pptx   # or the template path
json2pptx validate-stencils --json --strict pack.stencils.pptx
```

Errors (non-zero exit): duplicate or malformed slot paths, a slot on a
non-text shape, item gaps/duplicates/slots outside their group, unknown
`droppable` names, duplicate or missing ids, missing relationships or targets,
unsupported relationship types and media. Warnings: hard-coded `srgbClr`,
duplicate shape ids, hyperlinks, items with differing fields, no slots at all
(`--strict` fails on them). Codes are the `STENCIL_*` constants in
`internal/stencil/stencil.go`.

## API for callers

```go
pack, _ := stencil.LoadTemplatePack(templatePath) // nil when none
pack.List()                                       // []stencil.Info: id, kind, slots, collections
s, _ := pack.Get("process-4-gradient")
s.Describe()                                      // slots (path, shape, item, sample text), collections (count, droppable, fields)
r, err := s.Render(values)                        // *stencil.RenderError lists every problem
```

The generator accepts `SlideSpec.Stencil = &generator.StencilInsert{ID, Values}`.
