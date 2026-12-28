package main

import (
	"slices"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/fitfindings"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/semantic"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// nativePageFit is the fit check bindSemanticKindLayouts hands the default
// native binder: a slide that a pattern or compose envelope draws moves onto a
// content page of the template only when that page's content zone expands the
// pattern at its readable frame and the slide's title sits as cleanly in the
// page's title box as on the canvas. Slides with no pattern (a shape grid already sized to its zone) pass.
func nativePageFit(input *PresentationInput, analysis *types.TemplateAnalysis) semantic.NativePageFit {
	return func(i int, lm *types.LayoutMetadata) bool {
		if i < 0 || i >= len(input.Slides) {
			return false
		}
		sl := input.Slides[i]
		if !titleKeepsFit(sl, analysis, lm) || !takeawayKeepsFit(sl, analysis, lm) {
			return false
		}
		if sl.Pattern == nil && sl.Compose == nil {
			return true
		}
		refused := func(layoutID string) bool {
			probe := sl
			probe.LayoutID = layoutID
			theme := themeForSlideLayout(&analysis.Theme, nil, analysis.Layouts, layoutID)
			geom, b := patternExpansionGeometry(probe, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, nil)
			ctx := slideExpandContext(theme, analysis.Metadata, geom.Zone, patterns.LayoutBounds{X: b.X, Y: b.Y, Width: b.CX, Height: b.CY},
				analysis.SlideWidth, analysis.SlideHeight, "", i, 0)
			var warnings []string
			var err error
			if sl.Pattern != nil {
				_, warnings, err = expandPatternAt(sl.Pattern, ctx, patterns.Default())
			} else {
				_, warnings, err = expandComposeAt(sl.Compose, ctx, patterns.Default())
			}
			return patternExpansionRefused(err, warnings)
		}
		if refused(lm.ID) {
			return false
		}
		var tolerated []string
		if leavesSideRail(sl, analysis, lm) {
			tolerated = railMoveTolerated
		}
		return !rendersWorse(input, analysis, i, lm.ID, tolerated...)
	}
}

// moveWorseCodes are the per-slide findings of text squeezed into narrow
// columns and of a block that leaves the zone empty: a page that narrows or
// shrinks the zone raises them, and a move must never render worse.
var moveWorseCodes = map[string]bool{
	patterns.ErrCodeTextWrapsNarrow:  true,
	patterns.ErrCodeSlideUnderused:   true,
	patterns.ErrCodeSlideNearlyEmpty: true,
	patterns.ErrCodeSparseFill:       true,
	// Text that needs more height than the page's zone allocates at the readable
	// size is what the renderer continues on a slide of its own: a move that
	// raises it turns one slide into two.
	patterns.ErrCodeBodyTooLong:      true,
	patterns.ErrCodeTextExceedsShape: true,
	// Findings that say the page holds the slide's text less well than the canvas
	// did: type that overflows or must shrink, a title the narrower box wraps or
	// shrinks below its floor, and sibling boxes that no longer set alike
	// (go-slide-creator-qd93p).
	patterns.ErrCodeFitOverflow:          true,
	patterns.ErrCodeSiblingSizeMismatch:  true,
	patterns.ErrCodeTextBelowReadableMin: true,
	patterns.ErrCodeTitleOverflow:        true,
	patterns.ErrCodeContentDropped:       true,
	patterns.ErrCodeFooterCollision:      true,
	patterns.ErrCodeChromeCollision:      true,
	patterns.ErrCodeContentOverChrome:    true,
}

// railMoveTolerated are the layout advisories a move off a side-rail canvas may
// raise: a title that runs down a narrow rail on this slide and across the page
// on its neighbours is the worse defect (go-slide-creator-h68ts). Findings that
// drop, overflow or shrink text past readability still refuse the move.
var railMoveTolerated = []string{
	patterns.ErrCodeTextWrapsNarrow,
	patterns.ErrCodeSlideUnderused,
	patterns.ErrCodeSiblingSizeMismatch,
}

// leavesSideRail reports a move off a canvas that sets its title in a narrow
// side rail onto a page whose title is at least twice as wide.
func leavesSideRail(sl SlideInput, analysis *types.TemplateAnalysis, lm *types.LayoutMetadata) bool {
	here := canvasLayoutOf(sl, analysis)
	if here == nil {
		return false
	}
	width := func(l *types.LayoutMetadata) int64 {
		for _, ph := range l.Placeholders {
			if ph.Type == types.PlaceholderTitle {
				return ph.Bounds.Width
			}
		}
		return 0
	}
	from := width(here)
	return from > 0 && width(lm) >= 2*from
}

// rendersWorse reports that slide i on layoutID raises a narrow-text or
// underused finding the slide does not raise where it is now (its own layout, or
// the plain canvas when it names none).
func rendersWorse(input *PresentationInput, analysis *types.TemplateAnalysis, i int, layoutID string, tolerated ...string) bool {
	here := input.Slides[i].LayoutID
	if here == "" {
		for j := range analysis.Layouts {
			if analysis.Layouts[j].Synthesized {
				here = analysis.Layouts[j].ID
				break
			}
		}
	}
	codes := func(id string) map[string]bool {
		probe := *input
		sl := input.Slides[i]
		sl.LayoutID = id
		probe.Slides = []SlideInput{sl}
		out := map[string]bool{}
		for _, f := range collectFitFindings(&probe, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight, &analysis.Theme) {
			if moveWorseCodes[f.Code] && !slices.Contains(tolerated, f.Code) {
				out[f.Code] = true
			}
			// A finding that refuses the slide at its readable size is what the
			// renderer answers by continuing the slide on one of its own: a move
			// that raises one turns a whole slide into two.
			if f.Action == "refuse" {
				out["refuse:"+f.Code] = true
			}
		}
		return out
	}
	base := codes(here)
	for code := range codes(layoutID) {
		if !base[code] {
			return true
		}
	}
	return false
}

// canvasLayoutOf is the layout a slide is drawn on before any move: the one it
// names, else the template's synthesized plain canvas, else its Blank + Title
// page (the canvas a pattern slide without a layout is drawn on). nil when the
// template has none.
func canvasLayoutOf(sl SlideInput, analysis *types.TemplateAnalysis) *types.LayoutMetadata {
	here := sl.LayoutID
	if here == "" {
		for j := range analysis.Layouts {
			if analysis.Layouts[j].Synthesized {
				here = analysis.Layouts[j].ID
				break
			}
		}
	}
	if id, ok := layout.ResolveCanonicalLayoutID(here, analysis.Layouts); ok {
		here = id
	}
	for j := range analysis.Layouts {
		if here != "" && analysis.Layouts[j].ID == here {
			return &analysis.Layouts[j]
		}
	}
	if sl.LayoutID != "" {
		return nil
	}
	for j := range analysis.Layouts {
		if template.EffectiveCanonicalType(&analysis.Layouts[j]) == types.CanonicalLayoutBlankTitle {
			return &analysis.Layouts[j]
		}
	}
	return nil
}

// titleKeepsFit reports that the slide's title sits in the title box of lm as
// well as in the canvas's. The title budget shown for a content slide is the
// canvas's, so a page whose title box is narrower or shorter (a corner block, a
// short title strip) takes the slide only where it holds the title as the canvas
// does: no wrap the regime had to rescue, no third line
// (fitfindings.TitleCleanInPlaceholder, the check the budget is measured by), no
// overflow the canvas lacks, and no smaller type than the canvas sets it in or
// than the 20pt title floor, whichever is lower (a title shrunk to 19pt reads as
// TEXT_BELOW_READABLE_MIN). A title the canvas does not hold cleanly either is no
// reason to stay: the page just must not draw it worse than the canvas
// (go-slide-creator-qd93p).
func titleKeepsFit(sl SlideInput, analysis *types.TemplateAnalysis, lm *types.LayoutMetadata) bool {
	text := slideTitleText(sl)
	if text == "" {
		return true
	}
	canvas := canvasLayoutOf(sl, analysis)
	profile := chromeProfileOf(analysis)
	landed, base := drawnTitlePlaceholder(profile, lm), drawnTitlePlaceholder(profile, canvas)
	// A page with no title box of its own renders a titled slide without its
	// title (an intro page); the canvas has one, so the page is no host
	// (go-slide-creator-kq5rs).
	if landed == nil && base != nil {
		return false
	}
	if landed == nil || base == nil {
		return true
	}
	there := fitfindings.MeasureTitleInLayout(text, landed, lm)
	here := fitfindings.MeasureTitleInLayout(text, base, canvas)
	if !there.OK {
		return true
	}
	// A headline a title rail sets in a column of single words is no page to
	// move onto when the canvas holds it in fewer lines: the title ranks the
	// template's pages (go-slide-creator-f6sxh).
	if there.SideTitle && there.Lines >= railTitleMaxLines && here.OK && !here.SideTitle && here.Lines < there.Lines {
		return false
	}
	if here.OK {
		if there.Flagged() && !here.Flagged() {
			return false
		}
		floor := min(here.RenderedSizeHPt(base.FontSize), generator.TitleWrapFloorHPt)
		if there.RenderedSizeHPt(landed.FontSize) < floor {
			return false
		}
	}
	if !here.OK || !fitfindings.TitleCleanInLayout(text, base, canvas) {
		return true
	}
	return fitfindings.TitleCleanInLayout(text, landed, lm)
}

// railTitleMaxLines is the fewest lines a headline sets on in a title rail
// before a page that holds it in fewer lines outranks the rail.
const railTitleMaxLines = 5

// takeawayMoveSlack is how many characters narrower than the canvas's a page's
// takeaway band may hold: the rounding of two bands of nearly one width.
const takeawayMoveSlack = 4

// takeawayKeepsFit reports that a slide with a takeaway lands on a page whose
// takeaway band holds what the canvas's holds (within takeawayMoveSlack), so the
// takeaway budget shown for a content slide stays true on the page it moves to.
func takeawayKeepsFit(sl SlideInput, analysis *types.TemplateAnalysis, lm *types.LayoutMetadata) bool {
	if sl.Takeaway == "" {
		return true
	}
	here := sl.LayoutID
	if id, ok := layout.ResolveCanonicalLayoutID(here, analysis.Layouts); ok {
		here = id
	}
	canvas := SlideInput{LayoutID: here, Takeaway: sl.Takeaway, Source: sl.Source}
	page := SlideInput{LayoutID: lm.ID, Takeaway: sl.Takeaway, Source: sl.Source}
	_, _, cb := takeawayBandBudget(canvas, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
	_, _, pb := takeawayBandBudget(page, analysis.Layouts, analysis.SlideWidth, analysis.SlideHeight)
	// A takeaway the page's band holds as written keeps the slide's findings
	// true on the page, whatever the narrower budget the canvas shows
	// (go-slide-creator-f6sxh: a rail canvas's wider band kept every slide on
	// the rail).
	return pb.MaxChars >= cb.MaxChars-takeawayMoveSlack || utf8.RuneCountInString(sl.Takeaway) <= pb.MaxChars
}

// chromeProfileOf is the part of the template profile a title's drawn box reads:
// the layouts and the One Content binding that stands in for a layout with no
// body of its own.
func chromeProfileOf(analysis *types.TemplateAnalysis) *template.TemplateProfile {
	p := &template.TemplateProfile{
		SlideWidth: analysis.SlideWidth, SlideHeight: analysis.SlideHeight,
		Layouts: analysis.Layouts, RoleBindings: map[types.CanonicalLayoutType]string{},
	}
	for j := range analysis.Layouts {
		if template.EffectiveCanonicalType(&analysis.Layouts[j]) == types.CanonicalLayoutOneContent {
			p.RoleBindings[types.CanonicalLayoutOneContent] = analysis.Layouts[j].ID
			break
		}
	}
	return p
}

// drawnTitlePlaceholder is lm's title placeholder with the box generation draws
// it in (generator.ContentTitleBoundsOnFrame): a layout with side artwork slides
// its title to the inset content column and clips it before art, so the title
// holds less (or more) than the layout's own box.
func drawnTitlePlaceholder(profile *template.TemplateProfile, lm *types.LayoutMetadata) *types.PlaceholderInfo {
	ph := titlePlaceholderOf(lm)
	if ph == nil {
		return nil
	}
	drawn := *ph
	drawn.Bounds = generator.ContentTitleBoundsOnFrame(ph.Bounds, profile.ChromeFrame(lm.ID, false, false))
	return &drawn
}

func titlePlaceholderOf(lm *types.LayoutMetadata) *types.PlaceholderInfo {
	if lm == nil {
		return nil
	}
	for j := range lm.Placeholders {
		if lm.Placeholders[j].Type == types.PlaceholderTitle {
			return &lm.Placeholders[j]
		}
	}
	return nil
}

// slideTitleText is the text of the slide's title content, or "".
func slideTitleText(sl SlideInput) string {
	for _, item := range sl.Content {
		if item.PlaceholderID != "title" || item.Type != "text" {
			continue
		}
		if v, err := item.ResolveValue(); err == nil {
			if text, ok := v.(string); ok {
				return text
			}
		}
	}
	return ""
}

// fitRailHeadlines retains the initial route for a deliberate rail stack. A
// fragmented headline gets the best measured native host that also fits its
// body. For a pinned page the same probe supplies a possible author edit.
func fitRailHeadlines(input *PresentationInput, cr *semantic.CompileResult, analysis *types.TemplateAnalysis, moved map[int]string) {
	if len(input.Slides) != len(cr.IR.Slides) {
		return
	}
	fits := nativePageFit(input, analysis)
	for i := range input.Slides {
		sl := &input.Slides[i]
		current := canvasLayoutOf(*sl, analysis)
		if !generator.IsSideTitle(current) {
			continue
		}
		profile := chromeProfileOf(analysis)
		ph := drawnTitlePlaceholder(profile, current)
		title := slideTitleText(*sl)
		if !fitfindings.MeasureTitleInLayout(title, ph, current).FragmentedRail() {
			continue
		}
		candidates := semantic.HeadlineLayoutCandidates(analysis, current, cr.IR.Slides[i].Kind, sl)
		var best *types.LayoutMetadata
		bestRank := [3]int{3, 2, 0}
		for _, lm := range candidates {
			ph := drawnTitlePlaceholder(profile, lm)
			m := fitfindings.MeasureTitleInLayout(title, ph, lm)
			if !m.OK || m.Flagged() || m.Lines < 1 || m.Lines > 2 {
				continue
			}
			// Prefer a sibling with the same native placeholder family at
			// equal line count, then retain the larger type size.
			rank := [3]int{m.Lines, 0, -m.RenderedSizeHPt(ph.FontSize)}
			if template.EffectiveCanonicalType(lm) != template.EffectiveCanonicalType(current) {
				rank[1] = 1
			}
			if slices.Compare(rank[:], bestRank[:]) >= 0 || !fits(i, lm) ||
				(sl.Pattern == nil && sl.Compose == nil && rendersWorse(input, analysis, i, lm.ID)) {
				continue
			}
			best, bestRank = lm, rank
		}
		if best == nil {
			continue
		}
		if semantic.HeadlineLayoutLocked(cr.IR, i) {
			if cr.HeadlineLayoutSuggestions == nil {
				cr.HeadlineLayoutSuggestions = map[int]string{}
			}
			cr.HeadlineLayoutSuggestions[i] = best.ID
			continue
		}
		if _, ok := moved[i]; !ok {
			moved[i] = sl.LayoutID
		}
		sl.LayoutID = best.ID
	}
}
