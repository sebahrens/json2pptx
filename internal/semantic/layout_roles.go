package semantic

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Role-based layouts (go-slide-creator-qslw4). A slide whose role the template
// has a layout for sits on it by default: a section break on the Section
// Divider, a closing page on the Closing layout, two side by side views that
// fill a Two Content layout on it, a statement or quote on a layout tagged for
// one. The binders do the placing (KindLayoutCatalogFor, BindKindLayoutsOn, the
// canonical section / closing names); NoteRoleLayouts only reads where each
// slide landed and says so once, in one info, so an agent can veto a choice by
// setting `layout` or meta.layout_map.

// NoteRoleLayouts appends one info SEMANTIC_LAYOUT_ROUTE (details.route
// "roles") naming every slide that sits on a template layout built for its
// role. A slide that names its own layout is the agent's choice, not ours, and
// is left out. Nothing is reported when no slide landed on a role layout.
func NoteRoleLayouts(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return
	}
	if result.IR.LayoutMap != nil && len(result.IR.LayoutMap) == 0 {
		return // meta.layout_map: [] opts out of the defaults
	}
	var parts []string
	var slides []any
	for i := range result.IR.Slides {
		si := &result.IR.Slides[i]
		if name, _ := si.Body["layout"].(string); strings.TrimSpace(name) != "" {
			continue
		}
		lm := currentSlideLayout(input.Slides[i].LayoutID, analysis)
		if lm == nil && (si.Kind == KindSection || si.Kind == KindClosing) {
			if id, ok := layout.ResolveCanonicalLayoutID(string(si.Kind), analysis.Layouts); ok {
				lm = templateLayoutByID(analysis, id)
			}
		}
		role := slideLayoutRole(si.Kind, &input.Slides[i], lm)
		if role == "" {
			continue
		}
		parts = append(parts, fmt.Sprintf("slide %d (%s) on %q, the %s layout", i+1, si.Kind, layoutRef(lm), role))
		slides = append(slides, map[string]any{"slide_number": i + 1, "kind": string(si.Kind), "layout_id": lm.ID, "role": role})
	}
	if len(parts) == 0 {
		return
	}
	result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
		Code:     string(diagnostics.CodeSemanticLayoutRoute),
		Path:     result.IR.slideListPath(),
		Severity: diagnostics.SeverityInfo,
		Message: "slides placed on the template's own layout for their role: " + strings.Join(parts, "; ") +
			"; `layout` on a slide or meta.layout_map picks another",
		Details: map[string]any{"route": "roles", "slides": slides},
	})
}

// slideLayoutRole names the role the layout lm plays for a slide of the kind,
// "" when the slide is not on a layout built for its role.
func slideLayoutRole(kind SlideKind, sl *deckinput.SlideInput, lm *types.LayoutMetadata) string {
	if lm == nil || lm.Synthesized {
		return ""
	}
	switch kind {
	case KindSection:
		if lm.CanonicalType == types.CanonicalLayoutSectionDivider || hasTag(lm, "section-header") {
			return "section divider"
		}
	case KindClosing:
		if lm.CanonicalType == types.CanonicalLayoutClosing || hasTag(lm, "closing") {
			return "closing"
		}
	case KindComparison:
		if !drawnSlide(sl) && isTwoUpLayout(lm, shapeOf(lm)) {
			return "two-column"
		}
	case KindBigStatement:
		if hasTag(lm, "statement") {
			return "statement"
		}
	case KindQuote:
		if hasTag(lm, "quote") {
			return "quote"
		}
	}
	return ""
}
