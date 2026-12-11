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
	findLayoutByID                       = slideinfer.FindLayoutByID
	canonicalGridLayoutID                = slideinfer.CanonicalGridLayoutID
	isBlankCanvasLayout                  = slideinfer.IsBlankCanvasLayout
	gridCellIcons                        = gridcells.Icons
	pointerDescend                       = slidepath.PointerDescend
	unescapeJSONPointerToken             = slidepath.UnescapeJSONPointerToken
	isHeadlinePlaceholderID              = slideinfer.IsHeadlinePlaceholderID
	isChartishDiagramType                = fitfindings.IsChartishDiagramType
	collectAltTextFindings               = fitfindings.CollectAltTextFindings
	collectLayoutResolutionFindings      = fitfindings.CollectLayoutResolutionFindings
	collectDuplicateTitleFindings        = fitfindings.CollectDuplicateTitleFindings
	collectDataWithoutSourceFindings     = fitfindings.CollectDataWithoutSourceFindings
	collectTakeawayFitFindings           = fitfindings.CollectTakeawayFitFindings
	chartFindingsAtAuthoredPaths         = fitfindings.ChartFindingsAtAuthoredPaths
	deepestAuthoredPointer               = fitfindings.DeepestAuthoredPointer
	extractTitleText                     = fitfindings.ExtractTitleText
	extractTitleTextAt                   = fitfindings.ExtractTitleTextAt
	normalizeTitleText                   = fitfindings.NormalizeTitleText
	slideQualifiesForDuplicateTitleCheck = fitfindings.SlideQualifiesForDuplicateTitleCheck
	duplicateTitleSummary                = fitfindings.DuplicateTitleSummary
	takeawayBandBudget                   = fitfindings.TakeawayBandBudget
	applyDeckSourceDefault               = fitfindings.ApplyDeckSourceDefault
	gridAltFindings                      = fitfindings.GridAltFindings
	slideDataKind                        = fitfindings.SlideDataKind
	comparisonHasFigures                 = fitfindings.ComparisonHasFigures
	cellAltFindingsAt                    = fitfindings.CellAltFindingsAt
)
