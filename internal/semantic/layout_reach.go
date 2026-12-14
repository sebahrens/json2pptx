package semantic

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/layoutvocab"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Layout reach (go-slide-creator-5ncpx).
//
// A template layout is reached when some kind lands on it: by a layout_hints
// binding, by a binding the layout's boxes earn (implicit catalogue), or by
// naming it in a slide's `layout`. A layout nothing reaches is one an agent
// can never use through a kind, so examine_template lists it by name.

// ContentBearingLayout reports whether a layout is a page for content: it has
// a title and text, picture, chart or table placeholders to fill. Cover,
// divider and closing pages, blank and title-only pages, layouts that draw a
// designer's sample frame, and vertical-text layouts are not.
func ContentBearingLayout(lm *types.LayoutMetadata) bool {
	if lm == nil || lm.IsVerticalText() || lm.StaticGraphicFrames > 0 {
		return false
	}
	if lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever) {
		return false
	}
	switch lm.CanonicalType {
	case types.CanonicalLayoutTitleSlide, types.CanonicalLayoutSectionDivider, types.CanonicalLayoutClosing, types.CanonicalLayoutBlank:
		return false
	}
	if coverLayoutName(lm) {
		return false
	}
	for _, tag := range []string{"title-slide", "section-header", "closing", "blank-title", "title-only", "full-image"} {
		if hasTag(lm, tag) {
			return false
		}
	}
	// A subtitle placeholder marks a cover or a hero page, not a content one.
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderSubtitle {
			return false
		}
	}
	s := shapeOf(lm)
	return len(s.bodies)+s.image+s.chart+s.table > 0
}

// plainTextLayout reports a layout that is a page of text: a title over one text
// frame. A plain slide (bullets, prose) lands on it through the engine's own
// layout choice, with no kind in between, and an appendix, annex or contact page
// is for its purpose, so neither needs a kind.
func plainTextLayout(lm *types.LayoutMetadata) bool {
	s := shapeOf(lm)
	return (s.title == 1 && len(s.bodies) == 1 && s.image+s.chart+s.table == 0) || purposeLayout(lm)
}

// UnreachedLayouts names the content-bearing layouts of a template no kind
// takes and no plain slide lands on, in layout order.
func UnreachedLayouts(analysis *types.TemplateAnalysis) []string {
	if analysis == nil {
		return nil
	}
	kinds := LayoutKinds(analysis)
	var out []string
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if !ContentBearingLayout(lm) || len(kinds[lm.ID]) > 0 || plainTextLayout(lm) {
			continue
		}
		name := strings.TrimSpace(lm.Name)
		if name == "" {
			name = lm.ID
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out
}

// coverLayoutName reports a layout named as a cover ("Title Slide-H-Blk-Photos",
// "Titelfolie", "Title 2"): it opens a deck, and a content kind has no business
// on it even where its photo cells or two text lines read as a body. The cover
// words come from the shared layout vocabulary.
func coverLayoutName(lm *types.LayoutMetadata) bool {
	n := strings.ToLower(strings.TrimSpace(lm.Name))
	if layoutvocab.For(lm.TemplatePath).Prefix(layoutvocab.RoleCover, n) {
		return true
	}
	rest, ok := strings.CutPrefix(n, "title ")
	if !ok {
		return false
	}
	_, err := strconv.Atoi(strings.TrimSpace(rest))
	return err == nil
}

// UnboundLayoutReasons says, for each unreached layout the draft layout map
// leaves out, why no kind binds it (go-slide-creator-wqb5j): the layout stays
// in unreached_layouts, and a reason keeps it from reading as an oversight.
// Keyed by the layout's name; nil when every one is drafted.
func UnboundLayoutReasons(analysis *types.TemplateAnalysis, unreached []string, draft []LayoutMapEntry) map[string]string {
	if analysis == nil {
		return nil
	}
	drafted := map[string]bool{}
	for _, e := range draft {
		drafted[strings.ToLower(e.Layout)] = true
	}
	var out map[string]string
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		name := LayoutDisplayName(lm)
		if !slices.Contains(unreached, name) || drafted[strings.ToLower(name)] || drafted[strings.ToLower(lm.ID)] {
			continue
		}
		if out == nil {
			out = map[string]string{}
		}
		if _, seen := out[name]; !seen {
			out[name] = unboundReason(draftBoxesOf(lm))
		}
	}
	return out
}

func unboundReason(b mapBoxes) string {
	switch {
	case len(b.charts) > 1:
		return "holds " + strconv.Itoa(len(b.charts)) + " charts and chart_insight fills one: draw the charts, or use a one-chart layout"
	case len(b.tabs) > 1:
		return "holds " + strconv.Itoa(len(b.tabs)) + " tables and the table kind fills one: draw the tables, or use a one-table layout"
	case len(b.charts) > 0 && len(b.tabs) > 0:
		return "holds a chart and a table: no kind takes both"
	}
	return "its boxes match no kind: map them with a meta.layout_map entry, or draw the slide"
}

// FamilyLayoutMapDraft is a ready-to-paste meta.layout_map for the layouts no
// kind reaches on its own, kept to the deck's own layout family: a layout on
// another master would put its ground and title face beside the rest of the
// deck's (go-slide-creator-5fap4). Nil when every layout is reached.
func FamilyLayoutMapDraft(analysis *types.TemplateAnalysis) []LayoutMapEntry {
	unreached := UnreachedLayouts(analysis)
	if len(unreached) == 0 {
		return nil
	}
	onFamily := layout.PrimaryMasterTest(analysis.Layouts)
	return DraftLayoutMap(analysis, func(lm *types.LayoutMetadata) bool {
		return onFamily(*lm) && slices.Contains(unreached, LayoutDisplayName(lm))
	})
}
