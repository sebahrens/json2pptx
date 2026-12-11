package main

import (
	"github.com/sebahrens/json2pptx/internal/gridcells"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// Helpers that moved out of package main with the fit-finding engine; the
// names stay so existing call sites compile unchanged.
var (
	findLayoutByID           = slideinfer.FindLayoutByID
	canonicalGridLayoutID    = slideinfer.CanonicalGridLayoutID
	isBlankCanvasLayout      = slideinfer.IsBlankCanvasLayout
	gridCellIcons            = gridcells.Icons
	pointerDescend           = slidepath.PointerDescend
	unescapeJSONPointerToken = slidepath.UnescapeJSONPointerToken
)
