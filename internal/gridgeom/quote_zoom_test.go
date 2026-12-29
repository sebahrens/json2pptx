package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// A one-row quote cluster takes the zoom's type step but stays a block in the
// middle of the page; grown for air, its top-anchored cells reached the foot of
// the area and left the lower half empty (go-slide-creator-kfmgb).
func TestOneRowQuoteClusterZoomsTight(t *testing.T) {
	grid := &jsonschema.ShapeGridInput{Source: PatternSourcePrefix + "quote-cluster", Rows: make([]jsonschema.GridRowInput, 1)}
	if !ZoomsSlideBlock(grid) || !ZoomsTight(grid) {
		t.Error("one row of quotes does not take the tight type step")
	}
	grid.Rows = make([]jsonschema.GridRowInput, 3)
	if !ZoomsSlideBlock(grid) || ZoomsTight(grid) {
		t.Error("a two-row cluster is not zoomed in full")
	}
}
