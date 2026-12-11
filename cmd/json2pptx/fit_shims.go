package main

import (
	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/gridcells"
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
	findPlaceholderByID                    = fitfindings.FindPlaceholderByID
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
	placeholderByID                        = fitfindings.PlaceholderByID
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
