package fitfindings

import (
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The collectors need a few services that still live in cmd/json2pptx (colour
// resolution and pattern expansion share code with the renderer there). The
// caller passes them in as these function types instead of this package
// importing cmd back.

// ColorResolver resolves a scheme-colour reference ("accent1") or hex colour to
// a hex string using the template theme.
type ColorResolver func(ref string, themeColors []types.ThemeColor, clrMap map[string]string) string

// PatternGridExpander expands a slide's named pattern into the shape grid it
// renders as, or returns nil when the slide carries no pattern.
type PatternGridExpander func(slide *deckinput.SlideInput, slideIdx int) *jsonschema.ShapeGridInput

// Hooks are the services of the collectors that still live in cmd/json2pptx
// because the renderer and the authoring-diagnostics layer share their code:
// pattern and compose expansion, the shape-grid resolver, and the collectors
// that read the template files or the advertised tool set. The cmd package
// installs them once, before any collector runs, with SetHooks.
type Hooks struct {
	// ExpandSlidePatternGrid and its variants expand a slide's named pattern
	// into the shape grid it renders as (nil when the slide carries none).
	ExpandSlidePatternGrid                     func(slide *deckinput.SlideInput, slideIdx int, slideWidth, slideHeight int64, theme *types.ThemeInfo) *jsonschema.ShapeGridInput
	ExpandSlidePatternGridDefault              func(slide *deckinput.SlideInput, slideIdx int) *jsonschema.ShapeGridInput
	ExpandSlidePatternGridWithWarningsAtBounds func(slide *deckinput.SlideInput, slideIdx int, slideWidth, slideHeight int64, theme *types.ThemeInfo, bounds patterns.LayoutBounds, zone *shapegrid.ContentZone) (*jsonschema.ShapeGridInput, []string)
	ExpandSlidePatternGridWithWarningsForDeck  func(slide *deckinput.SlideInput, slideIdx int, slideWidth, slideHeight int64, theme *types.ThemeInfo, bounds patterns.LayoutBounds, zone *shapegrid.ContentZone, strategy patterns.AccentStrategy, sectionIndex int) (*jsonschema.ShapeGridInput, []string)
	// ExpandCompose expands a slide's compose envelope into one shape grid.
	ExpandCompose func(c *deckinput.ComposeInput, ctx patterns.ExpandContext, reg *patterns.Registry) (*jsonschema.ShapeGridInput, []string, error)
	// ExpandNestedCellPatternsInBounds expands the patterns nested in a grid's cells.
	ExpandNestedCellPatternsInBounds func(grid *jsonschema.ShapeGridInput, ctx patterns.ExpandContext, parentBounds pptx.RectEmu, reg *patterns.Registry, slideBlock bool) error
	// ConvertPresentationContent converts authored content to generator items.
	ConvertPresentationContent func(content []deckinput.ContentInput, slideNum int, slideType types.SlideType) ([]generator.ContentItem, error)
	// PredictGridShapes resolves a grid the way generation does, without media,
	// and returns the shape list (nil when generation refuses the grid).
	PredictGridShapes func(grid *jsonschema.ShapeGridInput, slideIdx int, overrideBounds *pptx.RectEmu, zone *shapegrid.ContentZone, slideWidth, slideHeight int64, themeColors []types.ThemeColor, bodyFont string) *ShapeGridResult
	// PatternAreaRefusals, PatternWarningFinding and ComposeWarningAsFinding
	// turn pattern and compose expansion errors and warnings into findings.
	PatternAreaRefusals     func(err error, basePointer string) []patterns.FitFinding
	PatternWarningFinding   func(slideIdx int, p *deckinput.PatternInput, warning string) *patterns.FitFinding
	ComposeWarningAsFinding func(slideIdx int, warning string) *patterns.FitFinding
	// SpecPointer renders a dotted DeckSpec path as a JSON Pointer.
	SpecPointer func(path string) string
	// RetargetUnadvertisedSuggestions rewrites next_tool_call suggestions the
	// server does not advertise.
	RetargetUnadvertisedSuggestions func(findings []patterns.FitFinding)
	// CollectStencilFindings reads the template's stencil pack.
	CollectStencilFindings func(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, theme *types.ThemeInfo) []patterns.FitFinding
	// ContentFrameFindings checks authored frames against the layout's grid.
	ContentFrameFindings func(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) []patterns.FitFinding
}

// ShapeGridResult is what a collector needs of a resolved grid: the authored
// element behind each shape generation would write, and the resolved cells.
type ShapeGridResult struct {
	Shapes       [][]byte // raw <p:sp>/<p:graphicFrame> XML fragments
	ShapeSources []generator.RawShapeSource
	Cells        []shapegrid.ResolvedCell
}

var hooks Hooks

// SetHooks installs the services the collectors call back into.
func SetHooks(h Hooks) { hooks = h }
