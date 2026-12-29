package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A one-row quote cluster sets its own display type and stays a block in the
// middle of the page; zoomed, its top-anchored cells reached the foot of the
// area and left the lower half empty (go-slide-creator-kfmgb).
func TestOneRowQuoteClusterIsNotZoomed(t *testing.T) {
	grid := &jsonschema.ShapeGridInput{Source: PatternSourcePrefix + "quote-cluster", Rows: make([]jsonschema.GridRowInput, 1)}
	if ZoomsSlideBlock(grid) {
		t.Error("one row of quotes is zoomed")
	}
	grid.Rows = make([]jsonschema.GridRowInput, 3)
	if !ZoomsSlideBlock(grid) {
		t.Error("a two-row cluster is no longer zoomed")
	}
}
