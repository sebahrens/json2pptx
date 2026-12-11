package fitfindings

// Local names for helpers that live in sibling internal packages (or are
// declared by deps_hooks.go), so the collectors moved out of cmd/json2pptx
// keep their bodies unchanged.

import (
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
)

type PresentationInput = deckinput.PresentationInput
type ShapeGridInput = jsonschema.ShapeGridInput
type SlideInput = deckinput.SlideInput

var clipDerivedColumnToChrome = gridgeom.ClipDerivedColumnToChrome
var extractTitleText = slideinfer.ExtractTitleText
var findLayoutForSlide = FindLayoutForSlide
var findPlaceholderByID = slideinfer.FindPlaceholderByID
var imageOnlyGrid = gridgeom.ImageOnlyGrid
var predictSlideLayouts = PredictSlideLayouts
var slideChromeFrame = gridgeom.SlideChromeFrame

const sparseFlowMaxAvgChars = gridgeom.SparseFlowMaxAvgChars
