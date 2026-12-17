# Studio Rail preview regressions

The Studio Rail pilot deck recreates the action title that wrapped into seven
lines when layout selection chose Content Tall Rail. The wide-title slide keeps
the same wording, three figures and source. The short rail demonstrates an
intentional three-line stack.

| Input | Variant | Render |
| --- | --- | --- |
| [pilot.yaml](pilot.yaml) | Set slide `layout: Content Tall Rail` | [Pinned rail](rail.png) |
| [pilot.yaml](pilot.yaml) | Automatic selection | [Automatic top title](auto.png) |
| [pilot.yaml](pilot.yaml) | Set slide title to `Pilot cuts delays` | [Short rail](short.png) |
| [approval.yaml](approval.yaml) | Baseline at `5442fabda` | [Approval before](approval-before.png) |
| [approval.yaml](approval.yaml) | Current compact decision and action | [Approval after](approval-after.png) |

Render either input with `json2pptx semantic render <input.yaml> --out slide.pptx`.
Convert with `soffice --headless --convert-to pdf slide.pptx`, then rasterize
with `pdftoppm -r 84 -png -singlefile slide.pdf slide`. Run the live preview
checks with LibreOffice and Poppler installed.

```sh
JSON2PPTX_RAIL_PREVIEW=1 go test ./cmd/json2pptx -run '^TestRailHeadlinePreviewGeometry$'
```
