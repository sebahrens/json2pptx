package fitfindings

import "github.com/sebahrens/json2pptx/internal/jsonschema"

// Small helpers the collectors share with cmd/json2pptx; they moved here with
// the collectors so cmd calls them through its fit_shims.go names.

// HasNestedCellPattern reports whether any cell of grid (or of a grid nested in
// one) carries a pattern block.
func HasNestedCellPattern(grid *jsonschema.ShapeGridInput) bool {
	if grid == nil {
		return false
	}
	for _, row := range grid.Rows {
		for _, cell := range row.Cells {
			if cell != nil && (len(cell.Pattern) > 0 || HasNestedCellPattern(cell.Grid)) {
				return true
			}
		}
	}
	return false
}
