package main

import (
	"fmt"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Slide-type and layout inference lives in internal/slideinfer so the
// fit-finding collectors can use it without importing package main; these
// names keep the existing package-main call sites unchanged.
var (
	inferSlideType                    = slideinfer.InferSlideType
	isSectionSlideInput               = slideinfer.IsSectionSlideInput
	isTitlePlaceholderID              = slideinfer.IsTitlePlaceholderID
	jsonSlideToDefinition             = slideinfer.JSONSlideToDefinition
	findLayoutMetadataByID            = slideinfer.FindLayoutMetadataByID
	isCompositionLayoutCompatible     = slideinfer.IsCompositionLayoutCompatible
	hasPatternContent                 = slideinfer.HasPatternContent
	autoMapPlaceholders               = slideinfer.AutoMapPlaceholders
	injectSectionNumber               = slideinfer.InjectSectionNumber
	isSectionNumberContentTarget      = slideinfer.IsSectionNumberContentTarget
	layoutHasSectionNumberPlaceholder = slideinfer.LayoutHasSectionNumberPlaceholder
	hasVirtualPlaceholders            = slideinfer.HasVirtualPlaceholders
	usesLayoutSlotNames               = slideinfer.UsesLayoutSlotNames
	isBodyNMarker                     = slideinfer.IsBodyNMarker
	isSlotMarker                      = slideinfer.IsSlotMarker
	compositionFallbackLayoutID       = slideinfer.CompositionFallbackLayoutID
	authoredSlideType                 = slideinfer.AuthoredSlideType
	compositionKind                   = slideinfer.CompositionKind
	imageHasText                      = slideinfer.ImageHasText
	portableImageContent              = slideinfer.PortableImageContent
)

// resolveAutoLayout picks a layout for a slide that declared none.
//
// A template that lacks the role a slide needs used to fail the WHOLE deck at
// the first such slide, reporting the INTERNAL coerced slide type ("diagram")
// rather than what the author wrote, and offering no remediation. A pattern /
// shape_grid / compose slide needs only a canvas, and any template's Blank or
// Blank+Title layout provides one, so such a slide falls back to that canvas
// with a warning instead of refusing the deck (go-slide-creator-9svyz).
//
// It returns the resolved layout ID, the selection confidence, a warning when
// the fallback was taken, and an error only when nothing can host the slide.
func resolveAutoLayout(req layout.SelectionRequest, slide SlideInput, hasComposition bool, layouts []types.LayoutMetadata, slideIdx int) (string, float64, string, error) {
	result, err := layout.SelectLayout(req)
	if err == nil {
		return result.LayoutID, result.Confidence, "", nil
	}

	if hasComposition {
		if fallbackID, ok := compositionFallbackLayoutID(layouts); ok {
			warning := fmt.Sprintf(
				"slide %d: no layout matches slide_type %q, so its %s content was placed on the %q canvas layout instead — this template declares no better-suited layout",
				slideIdx+1, authoredSlideType(slide), compositionKind(slide), fallbackID)
			return fallbackID, 0, warning, nil
		}
	}

	return "", 0, "", cliSlideErrorAt(slidepath.SlideField(slideIdx, "slide_type"),
		"slide %d: no layout in this template can host slide_type %q: %w",
		slideIdx+1, authoredSlideType(slide), err)
}
