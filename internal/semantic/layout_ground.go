package semantic

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

// layoutSignature is the placeholder shape of a layout: the type and id of
// each box a slide can fill. Two layouts with one signature take the same
// slide content.
func layoutSignature(lm *types.LayoutMetadata) string {
	var parts []string
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderOther || types.IsAutoFilledPlaceholder(ph.ID) {
			continue
		}
		parts = append(parts, string(ph.Type)+":"+ph.ID)
	}
	slices.Sort(parts)
	return strings.Join(parts, ",")
}

// groundKey names the page colour of a plain light layout, "" for any other
// page (a photo, a gradient, a dark or unresolvable colour).
func groundKey(lm *types.LayoutMetadata) string {
	if !groundIsPlainLight(lm) {
		return ""
	}
	return strings.ToLower(lm.BackgroundHex)
}

func normalLayoutName(lm *types.LayoutMetadata) string {
	return strings.ToLower(strings.Join(strings.Fields(lm.Name), " "))
}

// UnifyDeckGround puts the body slides of a deck on one page colour
// (go-slide-creator-qoirm: a deck of grey vignette, white and beige pages).
// The target is the plain light ground most body slides already sit on. A body
// slide on another ground (a photo or gradient page, a dark one, another
// colour) moves to the layout of the same name and placeholder shape on the
// target ground, when the template has one. Covers, dividers, closings and
// every slide that names its own layout keep what they have. It returns the
// number of slides moved.
func UnifyDeckGround(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	if result.IR.LayoutMap != nil && len(result.IR.LayoutMap) == 0 {
		return 0 // meta.layout_map: [] opts out of the defaults
	}
	body, votes := collectGroundBody(result, input, analysis)
	target := winningGround(votes)
	if target == "" {
		return 0
	}
	moved := moveBodyToGround(body, target, input, analysis)
	if moved > 0 {
		result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
			Code:     string(diagnostics.CodeSemanticLayoutRoute),
			Path:     "/slides",
			Severity: diagnostics.SeverityInfo,
			Message: fmt.Sprintf("%d slide(s) moved to the same-named layout on the deck's page colour %s so the deck reads on one ground; a slide's `layout` keeps its own",
				moved, target),
			Details: map[string]any{"route": "ground-unified", "ground": target, "slides": moved},
		})
	}
	return moved
}

type groundSlide struct {
	i  int
	lm *types.LayoutMetadata
}

// collectGroundBody lists the body slides eligible for unification and counts
// their page colours.
func collectGroundBody(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) ([]groundSlide, map[string]int) {
	var body []groundSlide
	votes := map[string]int{}
	for i := range input.Slides {
		sl := &input.Slides[i]
		if name, _ := result.IR.Slides[i].Body["layout"].(string); strings.TrimSpace(name) != "" || sl.LayoutID == "" || sl.SlideType == "title" || sl.SlideType == "section" {
			continue
		}
		id := sl.LayoutID
		if resolved, ok := layout.ResolveCanonicalLayoutID(id, analysis.Layouts); ok {
			id = resolved
		}
		lm := templateLayoutByID(analysis, id)
		if lm == nil || framingLayout(lm) {
			continue
		}
		body = append(body, groundSlide{i, lm})
		if k := groundKey(lm); k != "" {
			votes[k]++
		}
	}
	return body, votes
}

// winningGround returns the most voted ground, ties broken by key order.
func winningGround(votes map[string]int) string {
	target, best := "", 0
	for k, n := range votes {
		if n > best || (n == best && k < target) {
			target, best = k, n
		}
	}
	return target
}

// moveBodyToGround re-points off-ground slides at their same-named sibling
// layout on the target ground and returns how many moved.
func moveBodyToGround(body []groundSlide, target string, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	moved := 0
	for _, b := range body {
		if groundKey(b.lm) == target {
			continue
		}
		sib := groundSibling(analysis, b.lm, target, onPrimary)
		if sib == nil {
			continue
		}
		input.Slides[b.i].LayoutID = sib.ID
		moved++
	}
	return moved
}

func groundSibling(analysis *types.TemplateAnalysis, lm *types.LayoutMetadata, target string, onPrimary func(types.LayoutMetadata) bool) *types.LayoutMetadata {
	sig, name := layoutSignature(lm), normalLayoutName(lm)
	var sib *types.LayoutMetadata
	for k := range analysis.Layouts {
		c := &analysis.Layouts[k]
		if c.Synthesized || groundKey(c) != target || layoutNeverChosen(c) || layoutSignature(c) != sig || normalLayoutName(c) != name {
			continue
		}
		if sib == nil || (!onPrimary(*sib) && onPrimary(*c)) {
			sib = c
		}
	}
	return sib
}
