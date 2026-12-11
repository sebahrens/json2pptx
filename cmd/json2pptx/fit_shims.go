package main

import (
	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/gridcells"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// Helpers that moved out of package main with the fit-finding engine; the
// names stay so existing call sites compile unchanged.
var (
	findLayoutByID                         = slideinfer.FindLayoutByID
	canonicalGridLayoutID                  = slideinfer.CanonicalGridLayoutID
	isBlankCanvasLayout                    = slideinfer.IsBlankCanvasLayout
	gridCellIcons                          = gridcells.Icons
	pointerDescend                         = slidepath.PointerDescend
	unescapeJSONPointerToken               = slidepath.UnescapeJSONPointerToken
	isHeadlinePlaceholderID                = slideinfer.IsHeadlinePlaceholderID
	isChartishDiagramType                  = fitfindings.IsChartishDiagramType
	collectAltTextFindings                 = fitfindings.CollectAltTextFindings
	collectLayoutResolutionFindings        = fitfindings.CollectLayoutResolutionFindings
	collectDuplicateTitleFindings          = fitfindings.CollectDuplicateTitleFindings
	collectDataWithoutSourceFindings       = fitfindings.CollectDataWithoutSourceFindings
	collectTakeawayFitFindings             = fitfindings.CollectTakeawayFitFindings
	chartFindingsAtAuthoredPaths           = fitfindings.ChartFindingsAtAuthoredPaths
	deepestAuthoredPointer                 = fitfindings.DeepestAuthoredPointer
	extractTitleText                       = slideinfer.ExtractTitleText
	extractTitleTextAt                     = slideinfer.ExtractTitleTextAt
	normalizeTitleText                     = slideinfer.NormalizeTitleText
	slideQualifiesForDuplicateTitleCheck   = fitfindings.SlideQualifiesForDuplicateTitleCheck
	duplicateTitleSummary                  = fitfindings.DuplicateTitleSummary
	takeawayBandBudget                     = fitfindings.TakeawayBandBudget
	applyDeckSourceDefault                 = fitfindings.ApplyDeckSourceDefault
	gridAltFindings                        = fitfindings.GridAltFindings
	slideDataKind                          = fitfindings.SlideDataKind
	comparisonHasFigures                   = fitfindings.ComparisonHasFigures
	cellAltFindingsAt                      = fitfindings.CellAltFindingsAt
	deckBackMatter                         = slideinfer.DeckBackMatter
	deckPageLabels                         = slideinfer.DeckPageLabels
	applyAppendixPageLabels                = slideinfer.ApplyAppendixPageLabels
	deckSectionNumbers                     = slideinfer.DeckSectionNumbers
	chromeToFooterConfig                   = slideinfer.ChromeToFooterConfig
	footerConfigForInput                   = slideinfer.FooterConfigForInput
	chromeProjectLabel                     = slideinfer.ChromeProjectLabel
	composeChromeLine                      = slideinfer.ComposeChromeLine
	applyChromeSkip                        = slideinfer.ApplyChromeSkip
	applyChromeTracker                     = slideinfer.ApplyChromeTracker
	applyChromeSectionCrumb                = slideinfer.ApplyChromeSectionCrumb
	findLayoutForSlide                     = fitfindings.FindLayoutForSlide
	findPlaceholderByID                    = slideinfer.FindPlaceholderByID
	extractContentParagraphs               = fitfindings.ExtractContentParagraphs
	authoredOrTemplateFontSizeHPt          = fitfindings.AuthoredOrTemplateFontSizeHPt
	contentUsesBodyTypography              = fitfindings.ContentUsesBodyTypography
	effectivePlaceholderFontSizeHPt        = fitfindings.EffectivePlaceholderFontSizeHPt
	slideRequiresTakeaway                  = fitfindings.SlideRequiresTakeaway
	slideTitleStatesTakeaway               = fitfindings.SlideTitleStatesTakeaway
	maxShortenedTitleWordLossFrac          = fitfindings.MaxShortenedTitleWordLossFrac
	hasBodyPlaceholderContent              = fitfindings.HasBodyPlaceholderContent
	intersectRect                          = fitfindings.IntersectRect
	round1                                 = fitfindings.Round1
	placeholderByID                        = slideinfer.PlaceholderByID
	patternName                            = fitfindings.PatternName
	collectChromeLineFindings              = fitfindings.CollectChromeLineFindings
	collectContentLintFindings             = fitfindings.CollectContentLintFindings
	lintContentItem                        = fitfindings.LintContentItem
	bulletIndentDepth                      = fitfindings.BulletIndentDepth
	collectBackgroundFindings              = fitfindings.CollectBackgroundFindings
	collectUnknownLayoutBackgroundFindings = fitfindings.CollectUnknownLayoutBackgroundFindings
	slideMissesTakeaway                    = fitfindings.SlideMissesTakeaway
	takeawayMissingError                   = fitfindings.TakeawayMissingError
	collectTakeawayMissingFindings         = fitfindings.CollectTakeawayMissingFindings
	titleNotActionReason                   = fitfindings.TitleNotActionReason
	collectStorylineFindings               = fitfindings.CollectStorylineFindings
	askTitleMarkers                        = fitfindings.AskTitleMarkers
	collectTextDensityFindings             = fitfindings.CollectTextDensityFindings
	collectSectionNumberSequenceFindings   = fitfindings.CollectSectionNumberSequenceFindings
	collectSubstanceFindings               = fitfindings.CollectSubstanceFindings
	minSlideWords                          = fitfindings.MinSlideWords
	collectSlideSubstanceFindings          = fitfindings.CollectSlideSubstanceFindings
	slideCarriesArgument                   = fitfindings.SlideCarriesArgument
	hasNonTextContent                      = fitfindings.HasNonTextContent
	slideBodyWordCount                     = fitfindings.SlideBodyWordCount
	collectMonotonyFindings                = fitfindings.CollectMonotonyFindings
	slideShapeKey                          = fitfindings.SlideShapeKey
	toAnySlice                             = fitfindings.ToAnySlice
	truncateForMessage                     = fitfindings.TruncateForMessage
	collectChartLegibilityFindings         = fitfindings.CollectChartLegibilityFindings
	chartCategoryCeiling                   = fitfindings.ChartCategoryCeiling
	chartCategoryLabels                    = fitfindings.ChartCategoryLabels
	checkVerticalImbalance                 = fitfindings.CheckVerticalImbalance
	verticalImbalanceFinding               = fitfindings.VerticalImbalanceFinding
	checkHorizontalImbalance               = fitfindings.CheckHorizontalImbalance
	collectSparsePlaceholderFindings       = fitfindings.CollectSparsePlaceholderFindings
	collectTitleNotActionFindings          = fitfindings.CollectTitleNotActionFindings
	titleTooLongFinding                    = fitfindings.TitleTooLongFinding
	authoredTitlePlaceholder               = fitfindings.AuthoredTitlePlaceholder
	measureTitleInPlaceholder              = fitfindings.MeasureTitleInPlaceholder
	layoutForSlideResolved                 = fitfindings.LayoutForSlideResolved
	titlePlaceholderIn                     = fitfindings.TitlePlaceholderIn
	collectTitleFitFindings                = fitfindings.CollectTitleFitFindings
	predictSlideLayouts                    = fitfindings.PredictSlideLayouts
)

// fitFinding is the local text-finding record the fit report writes as NDJSON.
type fitFinding = fitfindings.LocalFinding

type measuredTitleSet = fitfindings.MeasuredTitleSet

const verticalImbalanceMinGapEMU = fitfindings.VerticalImbalanceMinGapEMU

const (
	bodyLineToleranceEMU     = fitfindings.BodyLineToleranceEMU
	maxPlaceholderParagraphs = fitfindings.MaxPlaceholderParagraphs
	slideDenseMaxBullets     = fitfindings.SlideDenseMaxBullets
	chartMaxSliceCategories  = fitfindings.ChartMaxSliceCategories
)

type resolvedGrid = gridgeom.ResolvedGrid

const gridChromeGapPt = gridgeom.GridChromeGapPt

const subGridInsetEMU = gridgeom.SubGridInsetEMU

var (
	inferColumnCount          = gridgeom.InferColumnCount
	imageOnlyGrid             = gridgeom.ImageOnlyGrid
	extractLayoutDefaults     = gridgeom.ExtractLayoutDefaults
	gridToContentZone         = gridgeom.GridToContentZone
	isGridExcludedLayout      = gridgeom.IsGridExcludedLayout
	medianInt64               = gridgeom.MedianInt64
	resolveGrid               = gridgeom.ResolveGrid
	resolvedValidRhythmGrid   = gridgeom.ResolvedValidRhythmGrid
	validateGridConfig        = gridgeom.ValidateGridConfig
	alignRelativeBounds       = gridgeom.AlignRelativeBounds
	boundsFromRectPercentages = gridgeom.BoundsFromRectPercentages
	boxComposes               = gridgeom.BoxComposes
	canvasHeadlineBounds      = gridgeom.CanvasHeadlineBounds
	contentRelativeBoundsBase = gridgeom.ContentRelativeBoundsBase
	contentZoneFromLayout     = gridgeom.ContentZoneFromLayout
	firstBodyOrContentBounds  = gridgeom.FirstBodyOrContentBounds
	gridCellAtResolved        = gridgeom.GridCellAtResolved
	gridCellIndexAtResolved   = gridgeom.GridCellIndexAtResolved
	gridCellResolvedColumn    = gridgeom.GridCellResolvedColumn
	gridFooterTop             = gridgeom.GridFooterTop
	isKPINupPattern           = gridgeom.IsKPINupPattern
	needsVirtualLayout        = gridgeom.NeedsVirtualLayout
	patternExpansionGeometry  = gridgeom.PatternExpansionGeometry
	pickBlankLayout           = gridgeom.PickBlankLayout
	reserveTakeawayBand       = gridgeom.ReserveTakeawayBand
	resolveGridBounds         = gridgeom.ResolveGridBounds
	resolveGridGeometry       = gridgeom.ResolveGridGeometry
	resolveVirtualLayout      = gridgeom.ResolveVirtualLayout
	slideChromeFrame          = gridgeom.SlideChromeFrame
	titleOnlyContentZone      = gridgeom.TitleOnlyContentZone
	bodyAnchorTop             = gridgeom.BodyAnchorTop
	bodyStartTop              = gridgeom.BodyStartTop
	layoutTitlePlaceholder    = gridgeom.LayoutTitlePlaceholder
	measuredTitleBottom       = gridgeom.MeasuredTitleBottom
	reserveMeasuredTitle      = gridgeom.ReserveMeasuredTitle
)

type GridGeometry = gridgeom.GridGeometry

const patternSourcePrefix = gridgeom.PatternSourcePrefix

const maxGeomNestingDepth = gridgeom.MaxGeomNestingDepth

var (
	contentTablePath          = gridgeom.ContentTablePath
	nestedPeerScope           = gridgeom.NestedPeerScope
	resolveGridForStructural  = gridgeom.ResolveGridForStructural
	structuralGrid            = gridgeom.StructuralGrid
	subGridBounds             = gridgeom.SubGridBounds
	tablePlaceholderBounds    = gridgeom.TablePlaceholderBounds
	heroStatementPatterns     = gridgeom.HeroStatementPatterns
	supportingBandPatterns    = gridgeom.SupportingBandPatterns
	resolveTableFromContent   = gridgeom.ResolveTableFromContent
	authoredGridCellPath      = gridgeom.AuthoredGridCellPath
	defaultFitImageSpecs      = gridgeom.DefaultFitImageSpecs
	fillDefaultFitImages      = gridgeom.FillDefaultFitImages
	clipDerivedColumnToChrome = gridgeom.ClipDerivedColumnToChrome
	cellTextParts             = gridgeom.CellTextParts
	bandScalesToSquare        = gridgeom.BandScalesToSquare
	composesSlideBlock        = gridgeom.ComposesSlideBlock
	convertGridCell           = gridgeom.ConvertGridCell
	convertGridRows           = gridgeom.ConvertGridRows
	gridCanvasScale           = gridgeom.GridCanvasScale
	growsLoneRow              = gridgeom.GrowsLoneRow
	isLayerOf                 = gridgeom.IsLayerOf
	resolveColumnsDTO         = gridgeom.ResolveColumnsDTO
	scalesToBand              = gridgeom.ScalesToBand
	zoomsSlideBlock           = gridgeom.ZoomsSlideBlock
)

const sparseFlowMaxAvgChars = gridgeom.SparseFlowMaxAvgChars

var (
	collectLayoutCatalogFindings           = fitfindings.CollectLayoutCatalogFindings
	collectGutterFindings                  = fitfindings.CollectGutterFindings
	automaticSlideGutters                  = fitfindings.AutomaticSlideGutters
	collectContinuationUnderfilledFindings = fitfindings.CollectContinuationUnderfilledFindings
	continuationTableUnderfilled           = fitfindings.ContinuationTableUnderfilled
)

type geomParagraph = fitfindings.GeomParagraph

type geomText = fitfindings.GeomText

type geomMeasurer = fitfindings.GeomMeasurer

const geometryLineHeight = fitfindings.GeometryLineHeight

var (
	newGeomMeasurer                   = fitfindings.NewGeomMeasurer
	parseGeomText                     = fitfindings.ParseGeomText
	placeTextBlock                    = fitfindings.PlaceTextBlock
	geometryTextWidthEMU              = fitfindings.GeometryTextWidthEMU
	shapeIsFilled                     = fitfindings.ShapeIsFilled
	headingOrphanReason               = fitfindings.HeadingOrphanReason
	collectNativeLayoutReviewFindings = fitfindings.CollectNativeLayoutReviewFindings
)

const narrowWrapFitLines = fitfindings.NarrowWrapFitLines

var (
	rowBoxesOf = fitfindings.RowBoxesOf
)
