# Stencils

A **stencil** is a hand-built, native-shape slide kept in a companion `.pptx`
next to a template: a gradient process strip, a hexagon cycle, a stepped
timeline. A generated slide references a stencil by id and supplies text for
its named **slots**; the generator clones the stencil's shapes into the slide
and fills the slots. Patterns approximate such graphics in code; a stencil
reproduces the designer's exact geometry.

Code: `internal/stencil/` (format, loading, validation, `Render`) and
`internal/generator/stencil_render.go` (placing the clone). Scope today:
format, loader, `validate-stencils`, and rendering. Fit and contrast checks
over slots, the DeckSpec `stencil` kind and MCP `list_stencils` /
`show_stencil` are separate follow-ups.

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
