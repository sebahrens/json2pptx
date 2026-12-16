package gridgeom

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"sync"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
)

// fittedBlocks keeps the resolved result of a slide-block grid read by the
// preflight walkers, keyed by what the result depends on (the grid's content,
// its bounds and zone, the slide size). The fit pass makes one resolution cost
// a whole-tree search, and a deck's collectors read each slide block many
// times. A result is read-only to its callers, so a hit returns a copy of the
// result header over the same cells.
var fittedBlocks = struct {
	mu sync.Mutex
	m  map[string]*shapegrid.ResolveResult
}{m: map[string]*shapegrid.ResolveResult{}}

// fittedBlocksMax bounds the memo; it is cleared when full.
const fittedBlocksMax = 512

func fittedBlockKey(grid *jsonschema.ShapeGridInput, bounds *pptx.RectEmu, zone *shapegrid.ContentZone, sw, sh int64) string {
	raw, err := json.Marshal(grid)
	if err != nil {
		return ""
	}
	h := sha256.New()
	h.Write(raw)
	fmt.Fprintf(h, "|%d|%d|%p|%v|%q|%v|%v|%d", sw, sh, grid, grid.BoundsRelativeToContentArea, grid.FitPolicy, grid.KeepTextSizes, grid.BodyPt, grid.FrameStep)
	if bounds != nil {
		fmt.Fprintf(h, "|%+v", *bounds)
	}
	if zone != nil {
		fmt.Fprintf(h, "|%+v", *zone)
	}
	return string(h.Sum(nil))
}

func fittedBlockGet(key string) (*shapegrid.ResolveResult, bool) {
	fittedBlocks.mu.Lock()
	defer fittedBlocks.mu.Unlock()
	res, ok := fittedBlocks.m[key]
	if !ok {
		return nil, false
	}
	c := *res
	return &c, true
}

func fittedBlockPut(key string, res *shapegrid.ResolveResult) {
	fittedBlocks.mu.Lock()
	defer fittedBlocks.mu.Unlock()
	if len(fittedBlocks.m) >= fittedBlocksMax {
		fittedBlocks.m = map[string]*shapegrid.ResolveResult{}
	}
	c := *res
	fittedBlocks.m[key] = &c
}
