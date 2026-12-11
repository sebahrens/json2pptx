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

type ContentInput = deckinput.ContentInput
type GridBoundsInput = jsonschema.GridBoundsInput
type GridCellInput = jsonschema.GridCellInput
type GridGeometry = gridgeom.GridGeometry
type ImageInput = deckinput.ImageInput
type PresentationInput = deckinput.PresentationInput
type ShapeGridInput = jsonschema.ShapeGridInput
type SlideInput = deckinput.SlideInput

var applyChromeSkip = slideinfer.ApplyChromeSkip
var authoredGridCellPath = gridgeom.AuthoredGridCellPath
var authoredOrTemplateFontSizeHPt = AuthoredOrTemplateFontSizeHPt
var chartFindingsAtAuthoredPaths = ChartFindingsAtAuthoredPaths
var checkHorizontalImbalance = CheckHorizontalImbalance
var checkVerticalImbalance = CheckVerticalImbalance
var clipDerivedColumnToChrome = gridgeom.ClipDerivedColumnToChrome
var collectAltTextFindings = CollectAltTextFindings
var collectBackgroundFindings = CollectBackgroundFindings
var collectContentLintFindings = CollectContentLintFindings
var collectContinuationUnderfilledFindings = CollectContinuationUnderfilledFindings
var collectDataWithoutSourceFindings = CollectDataWithoutSourceFindings
var collectDuplicateTitleFindings = CollectDuplicateTitleFindings
var collectGutterFindings = CollectGutterFindings
var collectLayoutCatalogFindings = CollectLayoutCatalogFindings
var collectLayoutResolutionFindings = CollectLayoutResolutionFindings
var collectNativeLayoutReviewFindings = CollectNativeLayoutReviewFindings
var collectSectionNumberSequenceFindings = CollectSectionNumberSequenceFindings
var collectSparsePlaceholderFindings = CollectSparsePlaceholderFindings
var collectStorylineFindings = CollectStorylineFindings
var collectSubstanceFindings = CollectSubstanceFindings
var collectTakeawayFitFindings = CollectTakeawayFitFindings
var collectTakeawayMissingFindings = CollectTakeawayMissingFindings
var collectTextDensityFindings = CollectTextDensityFindings
var collectTitleFitFindings = CollectTitleFitFindings
var collectTitleNotActionFindings = CollectTitleNotActionFindings
var collectUnknownLayoutBackgroundFindings = CollectUnknownLayoutBackgroundFindings
var contentRelativeBoundsBase = gridgeom.ContentRelativeBoundsBase
var contentTablePath = gridgeom.ContentTablePath
var contentUsesBodyTypography = ContentUsesBodyTypography
var deckSectionNumbers = slideinfer.DeckSectionNumbers
var deepestAuthoredPointer = DeepestAuthoredPointer
var effectivePlaceholderFontSizeHPt = EffectivePlaceholderFontSizeHPt
var extractContentParagraphs = ExtractContentParagraphs
var extractTitleText = slideinfer.ExtractTitleText
var findLayoutByID = slideinfer.FindLayoutByID
var findLayoutForSlide = FindLayoutForSlide
var findPlaceholderByID = slideinfer.FindPlaceholderByID

type fitFinding = LocalFinding

var footerConfigForInput = slideinfer.FooterConfigForInput

type geomMeasurer = GeomMeasurer
type geomParagraph = GeomParagraph
type geomText = GeomText

const geometryLineHeight = GeometryLineHeight

var geometryTextWidthEMU = GeometryTextWidthEMU
var gridCellAtResolved = gridgeom.GridCellAtResolved
var gridCellResolvedColumn = gridgeom.GridCellResolvedColumn
var hasBodyPlaceholderContent = HasBodyPlaceholderContent
var headingOrphanReason = HeadingOrphanReason
var heroStatementPatterns = gridgeom.HeroStatementPatterns
var imageOnlyGrid = gridgeom.ImageOnlyGrid
var inferSlideType = slideinfer.InferSlideType
var injectSectionNumber = slideinfer.InjectSectionNumber
var intersectRect = IntersectRect
var isKPINupPattern = gridgeom.IsKPINupPattern

const maxGeomNestingDepth = gridgeom.MaxGeomNestingDepth
const narrowWrapFitLines = NarrowWrapFitLines

var newGeomMeasurer = NewGeomMeasurer
var parseGeomText = ParseGeomText
var patternExpansionGeometry = gridgeom.PatternExpansionGeometry
var patternName = PatternName

const patternSourcePrefix = gridgeom.PatternSourcePrefix

var placeTextBlock = PlaceTextBlock
var predictSlideLayouts = PredictSlideLayouts
var resolveGridBounds = gridgeom.ResolveGridBounds
var resolveGridForStructural = gridgeom.ResolveGridForStructural
var resolveGridGeometry = gridgeom.ResolveGridGeometry
var resolveTableFromContent = gridgeom.ResolveTableFromContent

type resolvedGrid = gridgeom.ResolvedGrid

var resolvedValidRhythmGrid = gridgeom.ResolvedValidRhythmGrid
var round1 = Round1
var rowBoxesOf = RowBoxesOf
var shapeIsFilled = ShapeIsFilled
var slideChromeFrame = gridgeom.SlideChromeFrame

const sparseFlowMaxAvgChars = gridgeom.SparseFlowMaxAvgChars
const subGridInsetEMU = gridgeom.SubGridInsetEMU

var supportingBandPatterns = gridgeom.SupportingBandPatterns
var tablePlaceholderBounds = gridgeom.TablePlaceholderBounds
var truncateForMessage = TruncateForMessage
var verticalImbalanceFinding = VerticalImbalanceFinding

const verticalImbalanceMinGapEMU = VerticalImbalanceMinGapEMU
