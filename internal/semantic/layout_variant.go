package semantic

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
		"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Dark cover variants (go-slide-creator-efyk9).
//
// A designer template draws its cover, dividers and closing page twice, on a
// light and on a dark page. Nothing offered the dark one: a deck's covers came
// out light whatever the brief said. `variant: dark` on a title, section or
// closing slide selects the template's dark layout of that role. Dark is
// measured (groundIsPlainDark: the page's own colour, luminance at most
// plainDarkMaxLuminance), never read from a name; twins share a role by
// structure and name (template.InheritTwinRoles), so a dark layout drawn as
// artwork alone counts as the cover it is.

// coverRole is the canonical layout role a cover-family kind sits on.
func coverRole(kind SlideKind) types.CanonicalLayoutType {
	switch kind {
	case KindTitle:
		return types.CanonicalLayoutTitleSlide
	case KindSection:
		return types.CanonicalLayoutSectionDivider
	case KindClosing:
		return types.CanonicalLayoutClosing
	}
	return types.CanonicalLayoutUnknown
}

// BindCoverVariants moves the title, section and closing slides that ask for
// `variant: dark` (and name no layout) onto the template's dark layout of their
// role: the exact colour twin of the layout the slide would sit on when there
// is one, else the first dark layout of the role on the same master. A slide
// the template has no such layout for stays where it is, with a warning. It
// returns the number of slides moved.
func BindCoverVariants(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	moved := 0
	for i := range result.IR.Slides {
		si, sl := &result.IR.Slides[i], &input.Slides[i]
		if v, _ := si.Body["variant"].(string); !coverFamily(si.Kind) || !strings.EqualFold(strings.TrimSpace(v), "dark") {
			continue
		}
		if name, _ := si.Body["layout"].(string); strings.TrimSpace(name) != "" {
			continue // the author's own layout wins
		}
		path := si.SourcePath
		if path == "" {
			path = fmt.Sprintf("slides[%d]", si.SourceIndex)
		}
		cur := currentSlideLayout(sl.LayoutID, analysis)
		if cur != nil && groundIsPlainDark(cur) {
			continue
		}
		dark := darkTwin(analysis, cur, si.Kind, sl)
		if dark == nil {
			result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
				Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path + ".variant", Severity: diagnostics.SeverityWarning,
				Message: fmt.Sprintf("variant dark: the template has no dark layout for a %s slide, so it keeps its own layout", si.Kind),
			})
			continue
		}
		sl.LayoutID = dark.ID
		if titlePlaceholder(dark) == nil {
			placeCoverInStatics(sl, dark)
		}
		moved++
	}
	return moved
}

// darkTwin is the dark layout a cover-family slide moves to, nil when the
// template has none: the exact colour twin of the layout the slide sits on
// (same name once family and tone are left out), else the first dark layout of
// the role. Another master's dark layout is another colour family, so a slide
// stays on its own family's page when that family has no dark one.
func darkTwin(analysis *types.TemplateAnalysis, cur *types.LayoutMetadata, kind SlideKind, sl *deckinput.SlideInput) *types.LayoutMetadata {
	role := coverRole(kind)
	var best *types.LayoutMetadata
	bestRank := -1
	for i := range analysis.Layouts {
		c := &analysis.Layouts[i]
		if c.Synthesized || c.CanonicalType != role || !groundIsPlainDark(c) || layoutNeverChosen(c) {
			continue
		}
		if ok, _ := coverHostable(c, sl); !ok || cur != nil && c.MasterPath != cur.MasterPath {
			continue
		}
		rank := 0
		if cur != nil && template.TwinKey(c.Name) == template.TwinKey(cur.Name) {
			rank = 1
		}
		if rank > bestRank {
			best, bestRank = c, rank
		}
	}
	return best
}
