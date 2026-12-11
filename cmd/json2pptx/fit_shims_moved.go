package main

import "github.com/sebahrens/json2pptx/internal/fitfindings"

// Names that moved to internal/fitfindings with the fit-finding engine.

var collapseRotatedAccentFindings = fitfindings.CollapseRotatedAccentFindings
var collectChromeCollisionFindings = fitfindings.CollectChromeCollisionFindings
var collectPatternChoiceFindings = fitfindings.CollectPatternChoiceFindings
var collectSparseSingleRowFlowFindings = fitfindings.CollectSparseSingleRowFlowFindings
var deriveLayoutMetadata = fitfindings.DeriveLayoutMetadata
var derivedColumnLayoutFinding = fitfindings.DerivedColumnLayoutFinding
var derivedColumnLeftPercent = fitfindings.DerivedColumnLeftPercent
var detectSparseSingleRowFlow = fitfindings.DetectSparseSingleRowFlow
var fullSlideImageGrid = fitfindings.FullSlideImageGrid
var hasNativeHeadings = fitfindings.HasNativeHeadings
var hasNestedCellPattern = fitfindings.HasNestedCellPattern
var nativeHeadingFont = fitfindings.NativeHeadingFont
var nestedPatternExpansionCopy = fitfindings.NestedPatternExpansionCopy

const rotatedAccentDeckPath = fitfindings.RotatedAccentDeckPath

var sideArtworkOverlaps = fitfindings.SideArtworkOverlaps
var slideExpandContext = fitfindings.SlideExpandContext
var slideLayoutThemes = fitfindings.SlideLayoutThemes
var sourcePreservingPreflightParagraphRepairs = fitfindings.SourcePreservingPreflightParagraphRepairs
var themeForSlideLayout = fitfindings.ThemeForSlideLayout
var themeHexMapped = fitfindings.ThemeHexMapped
var timelineHorizontalStyle = fitfindings.TimelineHorizontalStyle
var withDerivedFitLayouts = fitfindings.WithDerivedFitLayouts
