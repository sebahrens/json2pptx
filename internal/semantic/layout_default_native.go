package semantic

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Native layouts by default (go-slide-creator-qoirm). A template whose own
// "Blank + Title" is a poor canvas (sample charts, a picture, large artwork)
// gets a clean one synthesized from its best content layout. That layout is a
// copy: its title can differ from the template's own and its art is a clone.
// When the template has a layout of its own that a drawn slide can sit on (a
// title, a content zone big enough, a plain light page), the drawn slides sit
// on it instead and the synthesized one is the fallback for a template with
// none. An explicit `layout` on a slide or a meta.layout_map wins, and an
// empty meta.layout_map (`[]`) keeps the synthesized canvas.

// plainLightMinLuminance is the lowest relative luminance of a solid page the
// default calls plain and light: text and exhibits drawn for a light ground
// stay legible on it.
const plainLightMinLuminance = 0.6

// groundIsPlainLight reports a layout whose rendered page is one solid light
// colour. The colour comes from the layout's resolved background (its own,
// else its master's), never from its name: a layout called "(White)" can sit
// on a navy page.
func groundIsPlainLight(lm *types.LayoutMetadata) bool {
	if lm.BackgroundUnknown || lm.BusyBackground || lm.BackgroundHex == "" {
		return false
	}
	l, ok := hexLuminance(lm.BackgroundHex)
	return ok && l >= plainLightMinLuminance
}

// defaultNativeCanvas is the template's own layout a drawn slide sits on by
// default, or nil when none qualifies: not synthesized, a title and a content
// zone that fits, a plain light page with no artwork over the zone, and not a
// cover, divider or closing. The title-only layouts go first, then the primary
// master's layouts, the least artwork and the lowest layout number.
func defaultNativeCanvas(analysis *types.TemplateAnalysis) *types.LayoutMetadata {
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	var cands []*types.LayoutMetadata
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if lm.Synthesized || !lm.AutoSelectable() || layoutNeverChosen(lm) || framingLayout(lm) || purposeLayout(lm) ||
			bodyUnderSideArtwork(lm, analysis.SlideWidth) || !groundIsPlainLight(lm) || lm.CanvasUnfitness() != types.CanvasClean {
			continue
		}
		if ok, _ := drawableLayout(lm, analysis); !ok || !hasVisibleTitleBox(lm) {
			continue
		}
		cands = append(cands, lm)
	}
	if len(cands) == 0 {
		return nil
	}
	// The layout the synthesized canvas would have been cloned from comes
	// first: the template's own page the deck is closest to (its logo, its
	// rules), so the native canvas keeps the brand the clone carried.
	baseID := ""
	if analysis.Synthesis != nil {
		baseID = analysis.Synthesis.BaseLayoutID
	}
	rank := func(lm *types.LayoutMetadata) [5]int {
		s := shapeOf(lm)
		r := [5]int{1, 0, 0, len(lm.DecorRegions), layoutNumberOf(lm.ID)}
		if lm.ID == baseID {
			r[0] = 0
		}
		if len(s.bodies)+s.badges > 0 {
			r[1] = 1
		}
		if !onPrimary(*lm) {
			r[2] = 1
		}
		return r
	}
	best := slices.MinFunc(cands, func(a, b *types.LayoutMetadata) int {
		ra, rb := rank(a), rank(b)
		for i := range ra {
			if c := cmp.Compare(ra[i], rb[i]); c != 0 {
				return c
			}
		}
		return strings.Compare(a.ID, b.ID)
	})
	return best
}

func hasVisibleTitleBox(lm *types.LayoutMetadata) bool {
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderTitle && ph.Bounds.Y >= 0 {
			return true
		}
	}
	return false
}

func layoutNumberOf(id string) int {
	var n int
	if _, err := fmt.Sscanf(id, "slideLayout%d", &n); err != nil {
		return 1 << 30
	}
	return n
}

// BindDefaultNativeLayouts moves the slides a pattern, shape grid or
// composition draws, and that name no layout, from the synthesized Blank +
// Title onto the template's own canvas (defaultNativeCanvas). It returns how
// many slides moved. A template whose Blank + Title is its own is untouched.
func BindDefaultNativeLayouts(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	if result.IR.LayoutMap != nil && len(result.IR.LayoutMap) == 0 {
		return 0 // meta.layout_map: [] keeps the synthesized canvas
	}
	synthID, ok := layout.ResolveCanonicalLayoutID("blank-title", analysis.Layouts)
	if !ok {
		return 0
	}
	synth := templateLayoutByID(analysis, synthID)
	if synth == nil || !(synth.Synthesized || !groundIsPlainLight(synth)) {
		return 0 // the template's own canvas is a plain light page already
	}
	native := defaultNativeCanvas(analysis)
	if native == nil {
		return 0
	}
	moved := 0
	for i := range result.IR.Slides {
		si, sl := &result.IR.Slides[i], &input.Slides[i]
		if name, _ := si.Body["layout"].(string); strings.TrimSpace(name) != "" {
			continue
		}
		if !drawnSlide(sl) || sl.Stencil != nil || sl.SlideType == "title" || sl.SlideType == "section" ||
			(sl.LayoutID != "" && !layout.IsCanonicalName(strings.ToLower(sl.LayoutID))) {
			continue
		}
		if id, ok := layout.ResolveCanonicalLayoutID(sl.LayoutID, analysis.Layouts); !ok || id != synthID {
			continue
		}
		sl.LayoutID = native.ID
		moved++
	}
	if moved > 0 {
		result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
			Code:     string(diagnostics.CodeSemanticLayoutRoute),
			Path:     "/slides",
			Severity: diagnostics.SeverityInfo,
			Message: fmt.Sprintf("%d drawn slide(s) sit on the template's own layout %q (a plain light page) instead of a synthesized Blank + Title; "+
				"`layout` on a slide or meta.layout_map picks another, an empty meta.layout_map keeps the synthesized one", moved, native.Name),
			Details: map[string]any{"route": "native-default", "layout_id": native.ID, "slides": moved},
		})
	}
	return moved
}
