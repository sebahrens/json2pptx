package patterns

import "errors"

// ErrCodeStencilLowContrast reports text in a stencil slot that does not meet
// WCAG AA against the fill it sits on. Stencil shapes are cloned verbatim, so
// unlike shape_grid text the renderer never auto-replaces the colour.
const ErrCodeStencilLowContrast = "STENCIL_LOW_CONTRAST"

// ErrStencilLowContrast is the sentinel for ErrCodeStencilLowContrast.
var ErrStencilLowContrast = errors.New("stencil slot text has low contrast against its fill")

func init() {
	codeSentinel[ErrCodeStencilLowContrast] = ErrStencilLowContrast

	findingMetaRegistry[ErrCodeStencilLowContrast] = FindingMeta{
		Code:        ErrCodeStencilLowContrast,
		Summary:     "Text in a stencil slot is below the WCAG AA contrast ratio for its size against the stencil's own fill or the slide background.",
		Severity:    "review",
		WhenEmitted: "Preflight resolves each filled slot's first-run colour and the fill behind it (the slot's own fill, else the topmost earlier stencil shape under it, else the slide background) through the theme, and finds a ratio under 4.5:1 (3:1 for 18pt+ or 14pt+ bold text). Stencil shapes are copied as drawn, so nothing recolours the text at render time. Slots with gradient/picture backdrops or translucent colours are not measured; slide contrast_check=false skips the check.",
		RemediationSteps: []string{
			"Choose another stencil of the pack whose slots read on their fills (see the stencil list).",
			"Set the slide's background so the slot text reads, if the slot sits on the slide background.",
			"The colour pair is fixed by the stencil pack: ask its owner to restyle the slot (validate-stencils lists the pack's own findings).",
		},
		RelatedCodes: []string{ErrCodeContrastPredicted, ErrCodeTextBelowReadableMin, ErrCodeFitOverflow},
	}
}
