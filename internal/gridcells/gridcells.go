// Package gridcells holds small read-only helpers over shape_grid cells that
// both the renderer front end and the fit-finding collectors use.
package gridcells

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// CellIcon is one icon a grid cell carries and the JSON field it sits in,
// relative to the cell ("icon", "shape/icon", "layers/<i>/shape/icon").
type CellIcon struct {
	Icon  *jsonschema.IconInput
	Field string
}

// Icons lists every icon of a cell: its own, its shape's overlay and
// the overlay of each layer shape. Every walker that reads or rewrites icon
// sources (paths, URLs, alt text) goes through it, so a layer's icon is
// treated exactly as a cell's.
func Icons(cell *jsonschema.GridCellInput) []CellIcon {
	if cell == nil {
		return nil
	}
	var out []CellIcon
	if cell.Icon != nil {
		out = append(out, CellIcon{cell.Icon, "icon"})
	}
	if cell.Shape != nil && cell.Shape.Icon != nil {
		out = append(out, CellIcon{cell.Shape.Icon, "shape/icon"})
	}
	for i := range cell.Layers {
		if s := cell.Layers[i].Shape; s != nil && s.Icon != nil {
			out = append(out, CellIcon{s.Icon, fmt.Sprintf("layers/%d/shape/icon", i)})
		}
	}
	return out
}
