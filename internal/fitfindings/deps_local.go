package fitfindings

import (
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Local names for the helpers declared in moved_helpers.go and for the few
// types and one-line wrappers the moved collectors name unqualified.

type (
	PatternInput        = deckinput.PatternInput
	ComposeInput        = deckinput.ComposeInput
	BodyAndBulletsInput = deckinput.BodyAndBulletsInput
	BodyAndLeadInput    = deckinput.BodyAndLeadInput
	BulletGroupsInput   = deckinput.BulletGroupsInput
	gridShapeSource     = generator.RawShapeSource
)

var (
	hasNestedCellPattern       = HasNestedCellPattern
	resolvePatternBounds       = ResolvePatternBounds
	normalizeColor             = NormalizeColor
	resolveColorRefToHexMapped = ResolveColorRefToHexMapped
	cloneDiagramSpecForCell    = CloneDiagramSpecForCell
	findValueStrings           = FindValueStrings
	slideSectionIndices        = SlideSectionIndices
)

// resolveDataPalette resolves TemplateMetadata.DataPalette scheme colour names
// to hex strings using the template's theme colours.
func resolveDataPalette(metadata *types.TemplateMetadata, themeColors []types.ThemeColor) []string {
	return template.ResolveDataPalette(metadata, themeColors)
}

var (
	declaredFindingAction = DeclaredFindingAction
	resolvedCellPath      = ResolvedCellPath
)
