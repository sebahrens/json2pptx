package semantic

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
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

// nativeCanvasCandidates are the template's own layouts a drawn slide can sit
// on by default: not synthesized, a title and a content zone that fits, a plain
// light page with no artwork over the zone, and not a cover, divider or
// closing. A page with a picture, a gradient or a designer's sample chart or
// table is never one: the exhibit would be drawn over that artwork.
func nativeCanvasCandidates(analysis *types.TemplateAnalysis, ground func(*types.LayoutMetadata) bool) []*types.LayoutMetadata {
	return canvasCandidates(analysis, ground, false)
}

// canvasCandidates is nativeCanvasCandidates; sideArtOK also admits a page whose
// artwork (a rail, a corner block) is laid beside the content zone and never
// over it (artworkClearsZone), which CanvasUnfitness counts as artwork all the
// same.
func canvasCandidates(analysis *types.TemplateAnalysis, ground func(*types.LayoutMetadata) bool, sideArtOK bool) []*types.LayoutMetadata {
	var cands []*types.LayoutMetadata
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		tier := lm.CanvasUnfitness()
		if tier != types.CanvasClean && !(sideArtOK && tier == types.CanvasArtwork && artworkClearsZone(lm, analysis)) {
			continue
		}
		if lm.Synthesized || !lm.AutoSelectable() || layoutNeverChosen(lm) || framingLayout(lm) || purposeLayout(lm) ||
			bodyUnderSideArtwork(lm, analysis.SlideWidth) || !ground(lm) {
			continue
		}
		if ok, _ := drawableLayout(lm, analysis); !ok || !hasVisibleTitleBox(lm) {
			continue
		}
		cands = append(cands, lm)
	}
	return cands
}

// rankedCanvases orders candidates best first: the layout the synthesized
// canvas would have been cloned from (the template's own page the deck is
// closest to: its logo, its rules), then the title-only layouts, the primary
// master's layouts, the least artwork and the lowest layout number.
func rankedCanvases(analysis *types.TemplateAnalysis, cands []*types.LayoutMetadata) []*types.LayoutMetadata {
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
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
	out := slices.Clone(cands)
	slices.SortStableFunc(out, func(a, b *types.LayoutMetadata) int {
		ra, rb := rank(a), rank(b)
		for i := range ra {
			if c := cmp.Compare(ra[i], rb[i]); c != 0 {
				return c
			}
		}
		return strings.Compare(a.ID, b.ID)
	})
	return out
}

// defaultNativeCanvas is the template's own layout a drawn slide sits on by
// default, or nil when none qualifies (nativeCanvasCandidates, best first).
func defaultNativeCanvas(analysis *types.TemplateAnalysis) *types.LayoutMetadata {
	ranked := rankedCanvases(analysis, nativeCanvasCandidates(analysis, groundIsPlainLight))
	if len(ranked) == 0 {
		return nil
	}
	return ranked[0]
}

// canvasLook names what a reader sees of a layout's page apart from its
// placeholders: the page colour and the artwork the layout and its master paint
// (rules, bands, panels), each at a tenth of an inch. Two layouts with one look
// are one page to the eye, whatever they are called.
func canvasLook(lm *types.LayoutMetadata) string {
	const tenthInch = 91440
	parts := []string{strings.ToLower(lm.BackgroundHex)}
	for _, regions := range [][]types.DecorRegion{lm.DecorRegions, lm.RuleRegions} {
		for _, r := range regions {
			parts = append(parts, fmt.Sprintf("%d:%d:%d:%d", r.X/tenthInch, r.Y/tenthInch, r.Width/tenthInch, r.Height/tenthInch))
		}
	}
	slices.Sort(parts[1:])
	return strings.Join(parts, "|")
}

// DrawnCanvasLooks are the pages the template's own layouts offer a drawn slide
// (nativeCanvasCandidates), one layout per distinct look, on the ground of the
// best one (the default canvas leads, pages with other accent bands follow in
// rank order). A template whose title-only layouts all paint one page offers one.
func DrawnCanvasLooks(analysis *types.TemplateAnalysis) []*types.LayoutMetadata {
	if analysis == nil {
		return nil
	}
	return canvasLooks(analysis, rankedCanvases(analysis, nativeCanvasCandidates(analysis, groundIsPlainLight)))
}

func canvasLooks(analysis *types.TemplateAnalysis, ranked []*types.LayoutMetadata) []*types.LayoutMetadata {
	if len(ranked) == 0 {
		return nil
	}
	ground, seen := groundKey(ranked[0]), map[string]bool{}
	var looks []*types.LayoutMetadata
	for _, lm := range ranked {
		if groundKey(lm) != ground || seen[canvasLook(lm)] || (len(looks) > 0 && !rotationPage(lm, analysis)) {
			continue
		}
		seen[canvasLook(lm)] = true
		looks = append(looks, lm)
	}
	return looks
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

// BindDefaultNativeLayouts puts the slides a pattern, shape grid or composition
// draws, and that name no layout, on one of the template's own pages instead of
// the synthesized Blank + Title. A deck's exhibit slides share one page, so
// their title stays in one place and the chrome around them does not flip from
// slide to slide (go-slide-creator-32fzf); the variety of a template stays with
// the cover, section, quote, image and closing slides and with the layouts an
// author names. It returns how many slides moved.
func BindDefaultNativeLayouts(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	return BindDefaultNativeLayoutsFit(result, input, analysis, nil)
}

// NativePageFit reports whether slide i (0-based) draws as well on the template
// layout lm as on the plain canvas: the caller expands the slide's pattern in lm's
// content zone and finds no refusal the canvas does not also have.
type NativePageFit func(i int, lm *types.LayoutMetadata) bool

// BindDefaultNativeLayoutsFit is BindDefaultNativeLayouts with a fit check: the
// deck's page is the one that holds the most of the drawn slides (nil accepts
// every page), a template's own content page before the canvas on a tie; a
// slide that does not fit it stays on the canvas.
func BindDefaultNativeLayoutsFit(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis, fits NativePageFit) int {
	synthID, looks, pages, ok := defaultNativeSetup(result, input, analysis)
	if !ok {
		return 0
	}
	rail := agendaRailPage(analysis, defaultNativeHome(looks))
	moved := 0
	var drawn []int
	for i := range result.IR.Slides {
		si, sl := &result.IR.Slides[i], &input.Slides[i]
		if !defaultNativeCandidate(si, sl, analysis, synthID) {
			continue
		}
		if si.Kind == KindAgenda && rail != nil && (fits == nil || fits(i, rail)) {
			sl.LayoutID = rail.ID
			moved++
			continue
		}
		drawn = append(drawn, i)
	}
	// Rows of quotes alone do not choose the deck's drawn page: unmoved, they
	// take the content page, whose title sits with the deck's other content
	// titles (go-slide-creator-kfmgb).
	if !slices.ContainsFunc(drawn, func(i int) bool { return !isQuoteRowSlide(&input.Slides[i]) }) {
		return moved
	}
	// The template's own content pages go before the canvas that leads the
	// looks; with none, the canvas look is the best ranked page.
	cands := slices.Clone(looks)
	if pages > 0 && len(cands) > 1 {
		cands = append(cands[1:], cands[0])
	}
	page, holds := deckPage(analysis, synthID, cands, drawn, fits)
	if page == nil || page.ID == synthID {
		return moved
	}
	// No finding: the move is a default the agent did not choose and cannot act
	// on, so naming it only adds noise (go-slide-creator-qslw4).
	for _, i := range drawn {
		if !holds[i] {
			continue
		}
		input.Slides[i].LayoutID = page.ID
		moved++
	}
	return moved
}

// isQuoteRowSlide reports a slide drawing one row of quotes.
func isQuoteRowSlide(sl *deckinput.SlideInput) bool {
	return sl.Pattern != nil && patterns.IsQuoteRow(sl.Pattern.Name, sl.Pattern.Values)
}

// deckPage is the page the deck's drawn slides share and the slides it holds.
// The candidates are the template's own pages in order of preference and last
// the canvas itself. A page scores the slides it holds,
// plus those it cannot when the canvas is the same page (same artwork, same
// title box), so leaving them there changes nothing a reader sees.
func deckPage(analysis *types.TemplateAnalysis, synthID string, cands []*types.LayoutMetadata, drawn []int, fits NativePageFit) (*types.LayoutMetadata, map[int]bool) {
	canvas := templateLayoutByID(analysis, synthID)
	if canvas != nil && !slices.ContainsFunc(cands, func(lm *types.LayoutMetadata) bool { return lm.ID == synthID }) {
		cands = append(cands, canvas)
	}
	var page *types.LayoutMetadata
	var holds map[int]bool
	best := -1
	for _, lm := range cands {
		held := map[int]bool{}
		for _, i := range drawn {
			if lm.ID == synthID || fits == nil || fits(i, lm) {
				held[i] = true
			}
		}
		score := len(held)
		if canvas != nil && len(held) > 0 && pageSignature(lm) == pageSignature(canvas) {
			score = len(drawn)
		}
		if score > best {
			page, holds, best = lm, held, score
		}
	}
	return page, holds
}

// agendaRailPage is the template's own side-title content page (the title in a
// column left of the text box) that a drawn agenda sits on: the designer's
// contents page, the numbered sections beside the heading
// (go-slide-creator-4z16h). It is a navigation page, so it does not keep the
// content slides' title frame. nil when the template has none, or when the
// deck's own frame (home) already sets its title in a column that narrow.
func agendaRailPage(analysis *types.TemplateAnalysis, home *types.LayoutMetadata) *types.LayoutMetadata {
	narrow := func(lm *types.LayoutMetadata) bool {
		w := pageTitleBox(lm).Width
		return w > 0 && w*3 <= analysis.SlideWidth
	}
	if narrow(home) {
		return nil
	}
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	for _, lm := range rankedCanvases(analysis, nativeCanvasCandidates(analysis, groundIsPlainLight)) {
		s := shapeOf(lm)
		if !onPrimary(*lm) || !narrow(lm) || len(s.bodies) != 1 || s.badges+s.image+s.chart+s.table+s.other > 0 {
			continue
		}
		if title, body := pageTitleBox(lm), s.bodies[0].Bounds; title.X+title.Width <= body.X && body.Width*2 >= analysis.SlideWidth {
			return lm
		}
	}
	return nil
}

// defaultNativeSetup gathers what BindDefaultNativeLayoutsFit rotates over;
// ok is false when the deck keeps the canvas (no template, an empty
// meta.layout_map, or no page but the synthesized canvas).
func defaultNativeSetup(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) (synthID string, looks []*types.LayoutMetadata, pages int, ok bool) {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return "", nil, 0, false
	}
	if result.IR.LayoutMap != nil && len(result.IR.LayoutMap) == 0 {
		return "", nil, 0, false // meta.layout_map: [] keeps the synthesized canvas
	}
	synthID, looks, pages, ok = defaultNativeLooks(analysis)
	if !ok || len(looks) == 0 || (len(looks) == 1 && looks[0].ID == synthID) {
		return "", nil, 0, false
	}
	return synthID, looks, pages, true
}

// defaultNativeHome is the page of the deck's title frame: the canvas itself,
// unless the canvas sets its title in a side rail and the drawn slides rest on
// the template's wide-title pages (go-slide-creator-h68ts).
func defaultNativeHome(looks []*types.LayoutMetadata) *types.LayoutMetadata {
	home := looks[0]
	if len(looks) > 1 && !sameTitleGeometry(looks[1], home) && !sameTitleGeometry(home, looks[1]) {
		home = looks[1]
	}
	return home
}

// defaultNativeLooks returns the synthesized canvas id, the pages a drawn slide
// may rest on (the canvas look first) and how many of them are the template's own
// content pages. ok is false when there is no canvas to move slides from.
func defaultNativeLooks(analysis *types.TemplateAnalysis) (synthID string, looks []*types.LayoutMetadata, pages int, ok bool) {
	synthID, ok = layout.ResolveCanonicalLayoutID("blank-title", analysis.Layouts)
	if !ok {
		return "", nil, 0, false
	}
	synth := templateLayoutByID(analysis, synthID)
	if synth == nil {
		return "", nil, 0, false
	}
	looks = DrawnCanvasLooks(analysis)
	if !synth.Synthesized && groundIsPlainLight(synth) {
		// The template's own canvas is a plain light page already: it stays the
		// default, and only the other plain pages of its ground rotate in.
		looks = looksLedBy(analysis, synth, looks)
	}
	pages = 0
	if !synth.Synthesized && groundIsPlainLight(synth) {
		// The template's own content pages (a title and one text box, clean
		// ground) take the drawn slides too, when their zone is as big as the
		// canvas's: the deck then rests on the designer's pages, not on one.
		extra := contentRotationPages(analysis, synth, looks)
		// One title frame for the whole deck (go-slide-creator-h68ts): the
		// other plain pages rotate in only where they set the title as the
		// content pages (or, with none, the canvas) do.
		frame := synth
		if len(extra) > 0 {
			frame = extra[0]
		}
		looks = append(looks[:1:1], slices.DeleteFunc(slices.Clone(looks[1:]), func(lm *types.LayoutMetadata) bool { return !sameTitleGeometry(frame, lm) })...)
		looks = append(looks, extra...)
		pages = len(extra)
	} else if len(looks) > 1 {
		looks = append(looks[:1:1], slices.DeleteFunc(slices.Clone(looks[1:]), func(lm *types.LayoutMetadata) bool { return !sameTitleGeometry(looks[0], lm) })...)
	}
	return synthID, looks, pages, true
}

// defaultNativeCandidate reports a slide BindDefaultNativeLayouts may move: a
// drawn slide that names no layout and sits on the synthesized canvas.
func defaultNativeCandidate(si *SlideIR, sl *deckinput.SlideInput, analysis *types.TemplateAnalysis, synthID string) bool {
	if name, _ := si.Body["layout"].(string); strings.TrimSpace(name) != "" {
		return false
	}
	if !drawnSlide(sl) || sl.Stencil != nil || sl.SlideType == "title" || sl.SlideType == "section" ||
		(sl.LayoutID != "" && !layout.IsCanonicalName(strings.ToLower(sl.LayoutID))) {
		return false
	}
	id, ok := layout.ResolveCanonicalLayoutID(sl.LayoutID, analysis.Layouts)
	return ok && id == synthID
}

// looksLedBy is looks with the layout lead first, standing for its own look: the
// other looks follow when lead is a clean page on their ground. Without any
// candidate the template's own page is the only one.
func looksLedBy(analysis *types.TemplateAnalysis, lead *types.LayoutMetadata, looks []*types.LayoutMetadata) []*types.LayoutMetadata {
	out := []*types.LayoutMetadata{lead}
	if len(looks) == 0 || groundKey(lead) != groundKey(looks[0]) || lead.CanvasUnfitness() != types.CanvasClean {
		return out
	}
	for _, lm := range looks {
		if canvasLook(lm) != canvasLook(lead) && rotationPage(lm, analysis) {
			out = append(out, lm)
		}
	}
	return out
}

// contentRotationMinPct is the least a content page's zone may span of the
// canvas's (width and height each, in percent) for a drawn slide to move onto
// it: below it the exhibit would be fitted smaller than on the canvas.
// contentRotationAltMinPct is the least a further page, one that looks and
// places its title differently from the pages before it, may span of the first
// content page's zone: the exhibit stays near the size it has there.
const (
	contentRotationMinPct    = 92
	contentRotationAltMinPct = 85
)

// contentRotationPages are the template's own content pages (a title and one
// text box) a drawn slide may sit on in place of the plain canvas lead: the
// same plain ground, the primary master, a clean page with no thin line across
// the zone, and a content zone at least contentRotationMinPct of the canvas's
// in both directions. Pages that look and place their title as one already in
// looks are left out. Further pages that read as another page
// (visiblyDistinctPage) and keep at least contentRotationAltMinPct of the first
// content page's zone follow (a side rail, a corner block), so a deck can
// alternate between them. Every page returned sets the title in one frame
// (deckTitleFrame, sameTitleGeometry), so the title of the deck's content
// slides never jumps (go-slide-creator-h68ts); a slide that names a layout is
// not moved at all. The unused text box is dropped when the slide is built.
func contentRotationPages(analysis *types.TemplateAnalysis, lead *types.LayoutMetadata, looks []*types.LayoutMetadata) []*types.LayoutMetadata {
	lz := gridgeom.ContentZoneFromLayout(lead, analysis.SlideWidth, analysis.SlideHeight)
	if lz == nil || lz.RightEdge <= lz.LeftMargin || lz.FooterTop <= lz.TitleBottom {
		return nil
	}
	seen := map[string]bool{pageSignature(lead): true}
	for _, lm := range looks {
		seen[pageSignature(lm)] = true
	}
	same := func(lm *types.LayoutMetadata) bool { return groundKey(lm) == groundKey(lead) }
	// Pages that qualify on everything but the title: when two of them (the lead
	// counts) place the title apart, the template varies it by design.
	var firstTier, secondTier, sideCands []*types.LayoutMetadata
	for _, lm := range rankedCanvases(analysis, nativeCanvasCandidates(analysis, same)) {
		if rotationContentPage(lm, analysis, lz, contentRotationMinPct) && !seen[pageSignature(lm)] {
			firstTier = append(firstTier, lm)
		}
	}
	var first *shapegrid.ContentZone
	if len(firstTier) > 0 {
		first = gridgeom.ContentZoneFromLayout(firstTier[0], analysis.SlideWidth, analysis.SlideHeight)
		sideCands = rankedCanvases(analysis, canvasCandidates(analysis, same, true))
		for _, lm := range sideCands {
			if rotationContentPage(lm, analysis, first, contentRotationAltMinPct) {
				secondTier = append(secondTier, lm)
			}
		}
	}
	frame := deckTitleFrame(lead, slices.Concat(firstTier, secondTier))
	titleOK := func(lm *types.LayoutMetadata) bool { return sameTitleGeometry(frame, lm) }
	var out []*types.LayoutMetadata
	for _, lm := range firstTier {
		if seen[pageSignature(lm)] || !titleOK(lm) {
			continue
		}
		seen[pageSignature(lm)] = true
		out = append(out, lm)
	}
	if first == nil {
		return nil
	}
	if len(out) > 0 {
		first = gridgeom.ContentZoneFromLayout(out[0], analysis.SlideWidth, analysis.SlideHeight)
	}
	prior := slices.Concat([]*types.LayoutMetadata{lead}, looks, out)
	for _, lm := range sideCands {
		if !rotationContentPage(lm, analysis, first, contentRotationAltMinPct) || !titleOK(lm) || slices.ContainsFunc(prior, func(o *types.LayoutMetadata) bool { return !visiblyDistinctPage(lm, o) }) {
			continue
		}
		prior = append(prior, lm)
		out = append(out, lm)
	}
	return out
}

// sideRailTitleRatio is how much wider a content page's title must be than the
// canvas's for the canvas's title to count as a side rail.
const sideRailTitleRatio = 2

// deckTitleFrame is the page whose title placement the drawn slides of a deck
// keep: the canvas lead, unless the lead sets its title in a narrow side rail
// and the template has content pages with a title at least twice as wide. A
// rail holds a couple of dozen characters; a headline needs the wide frame.
func deckTitleFrame(lead *types.LayoutMetadata, cands []*types.LayoutMetadata) *types.LayoutMetadata {
	frame := lead
	for _, lm := range cands {
		if w := pageTitleBox(lm).Width; w >= pageTitleBox(lead).Width*sideRailTitleRatio && w > pageTitleBox(frame).Width {
			frame = lm
		}
	}
	return frame
}

// samePlacement reports two title boxes a reader sees as one placement.
func samePlacement(ta, tb types.BoundingBox) bool {
	const halfInch = 457200
	return absEMU(ta.X-tb.X) < halfInch && absEMU(ta.Y-tb.Y) < halfInch && absEMU(ta.Width-tb.Width)*4 < max(ta.Width, tb.Width)
}

// rotationContentPage reports a content page a drawn slide may rest on: one text
// box and nothing else to cover, on the primary master, clear of thin lines and
// artwork over the zone, and with a zone of at least minPct of ref's in width and
// height.
func rotationContentPage(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis, ref *shapegrid.ContentZone, minPct int64) bool {
	s := shapeOf(lm)
	if len(s.bodies) != 1 || s.badges > 0 || s.image+s.chart+s.table+s.other > 0 || !layout.PrimaryMasterTest(analysis.Layouts)(*lm) ||
		rulesCrossContent(lm, analysis) || artworkSpoilsPage(lm, analysis) {
		return false
	}
	z := gridgeom.ContentZoneFromLayout(lm, analysis.SlideWidth, analysis.SlideHeight)
	return z != nil && (z.RightEdge-z.LeftMargin)*100 >= (ref.RightEdge-ref.LeftMargin)*minPct && (z.FooterTop-z.TitleBottom)*100 >= (ref.FooterTop-ref.TitleBottom)*minPct
}

// visiblyDistinctPage reports two pages a reader tells apart: another page
// colour or artwork (canvasLook), or a title moved by half an inch or boxed a
// quarter wider or narrower. A title box a tenth of an inch taller is not a
// page.
func visiblyDistinctPage(a, b *types.LayoutMetadata) bool {
	if canvasLook(a) != canvasLook(b) {
		return true
	}
	return !samePlacement(pageTitleBox(a), pageTitleBox(b))
}

// sameTitleGeometry reports a page b whose title sits where a's does and holds
// about what a's holds: a corner within a quarter inch, a box no more than half
// an inch narrower and no shorter than 65% of a's (a short-title page). The
// content slides of a deck keep one title position (a title that jumps from a
// rail to the top of the page reads as an error) and the title budget shown for
// the canvas stays true on the page the slide moves to.
func sameTitleGeometry(a, b *types.LayoutMetadata) bool {
	const quarterInch = 228600
	ta, tb := pageTitleBox(a), pageTitleBox(b)
	return absEMU(ta.X-tb.X) <= quarterInch && absEMU(ta.Y-tb.Y) <= quarterInch &&
		tb.Width >= ta.Width-2*quarterInch && tb.Height*100 >= ta.Height*65
}

func pageTitleBox(lm *types.LayoutMetadata) types.BoundingBox {
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderTitle {
			return ph.Bounds
		}
	}
	return types.BoundingBox{}
}

// artworkClearsZone reports a layout whose pictures, art and decor panels leave
// the content zone free: each covers at most artworkZoneMaxPct of it. The zone
// is where the engine places the exhibit, so a rail the zone steps around is no
// artwork under the slide.
func artworkClearsZone(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis) bool {
	z := gridgeom.ContentZoneFromLayout(lm, analysis.SlideWidth, analysis.SlideHeight)
	if z == nil || z.RightEdge <= z.LeftMargin || z.FooterTop <= z.TitleBottom {
		return false
	}
	zone := types.DecorRegion{X: z.LeftMargin, Y: z.TitleBottom, Width: z.RightEdge - z.LeftMargin, Height: z.FooterTop - z.TitleBottom}
	regions := slices.Concat(lm.PictureRegions, lm.ArtRegions, lm.DecorRegions)
	return !slices.ContainsFunc(regions, func(r types.DecorRegion) bool {
		w := min(r.X+r.Width, zone.X+zone.Width) - max(r.X, zone.X)
		h := min(r.Y+r.Height, zone.Y+zone.Height) - max(r.Y, zone.Y)
		return w > 0 && h > 0 && w*h*100 > zone.Width*zone.Height*artworkZoneMaxPct
	})
}

// artworkSpoilsPage reports a layout whose own shapes (translucent waves and
// freeforms included: ShapeRegions) reach the title, the date, footer or slide
// number boxes, or a real part of the content zone, or that touch the master's
// own artwork (a block painted over the master's brand mark hides it).
func artworkSpoilsPage(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis) bool {
	overlap := func(a, b types.DecorRegion) int64 {
		w := min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
		h := min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)
		if w <= 0 || h <= 0 {
			return 0
		}
		return w * h
	}
	var zone *types.DecorRegion
	if z := gridgeom.ContentZoneFromLayout(lm, analysis.SlideWidth, analysis.SlideHeight); z != nil && z.RightEdge > z.LeftMargin && z.FooterTop > z.TitleBottom {
		zone = &types.DecorRegion{X: z.LeftMargin, Y: z.TitleBottom, Width: z.RightEdge - z.LeftMargin, Height: z.FooterTop - z.TitleBottom}
	}
	for _, art := range lm.ShapeRegions {
		for _, ph := range lm.Placeholders {
			text := ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle || ph.Role == types.PlaceholderRoleFooter ||
				ph.Role == types.PlaceholderRolePageNumber || ph.Role == types.PlaceholderRoleDate
			box := types.DecorRegion{X: ph.Bounds.X, Y: ph.Bounds.Y, Width: ph.Bounds.Width, Height: ph.Bounds.Height}
			if text && overlap(art, box) > 0 {
				return true
			}
		}
		if zone != nil && overlap(art, *zone)*100 > zone.Width*zone.Height*artworkZoneMaxPct {
			return true
		}
		for _, m := range lm.DecorRegions {
			if m.Source == "master" && m.Width > 0 && m.Height > 0 && !thinRule(m, analysis.SlideWidth) && overlap(art, m) > 0 {
				return true
			}
		}
	}
	return false
}

// thinRule reports a master line (a footer rule): at most a fifth of an inch
// thick and a quarter of the slide wide. A stripe crossing it leaves it showing;
// a block over a brand mark does not.
func thinRule(r types.DecorRegion, slideWidth int64) bool {
	const fifthInch = 182880
	return (r.Height <= fifthInch || r.Width <= fifthInch) && max(r.Width, r.Height)*4 >= slideWidth
}

const (
	// artworkZoneMaxPct is the most of the content zone a layout's own shapes
	// may cover (percent).
	artworkZoneMaxPct = 3
)

// pageSignature is canvasLook plus where the layout puts its title, each at a
// tenth of an inch: two pages with one signature read as one.
func pageSignature(lm *types.LayoutMetadata) string {
	const tenthInch = 91440
	sig := canvasLook(lm)
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderTitle {
			b := ph.Bounds
			sig += fmt.Sprintf("|t%d:%d:%d:%d", b.X/tenthInch, b.Y/tenthInch, b.Width/tenthInch, b.Height/tenthInch)
			break
		}
	}
	return sig
}

// plainDarkMaxLuminance is the highest relative luminance of a solid page the
// deck calls plain and dark: light text stays legible on it.
const plainDarkMaxLuminance = 0.2

// groundIsPlainDark reports a layout whose rendered page is one solid dark
// colour (the counterpart of groundIsPlainLight).
func groundIsPlainDark(lm *types.LayoutMetadata) bool {
	if lm.BackgroundUnknown || lm.BusyBackground || lm.BackgroundHex == "" {
		return false
	}
	l, ok := hexLuminance(lm.BackgroundHex)
	return ok && l <= plainDarkMaxLuminance
}

// DarkStatementCanvases are the template's own dark pages a lone statement can
// be drawn on (the candidates of nativeCanvasCandidates on a plain dark ground),
// best first.
func DarkStatementCanvases(analysis *types.TemplateAnalysis) []*types.LayoutMetadata {
	if analysis == nil {
		return nil
	}
	var clear []*types.LayoutMetadata
	for _, lm := range nativeCanvasCandidates(analysis, groundIsPlainDark) {
		if !rulesCrossContent(lm, analysis) {
			clear = append(clear, lm)
		}
	}
	return rankedCanvases(analysis, clear)
}

// BindDarkStatements puts a lone statement (a big statement, a quote or a single
// stat that a pattern draws, naming no layout) on the template's own dark page
// when it has one a drawn slide can sit on (DarkStatementCanvases): the deck then
// has one page that turns the ground over for the line that carries the story.
// The rhythm rule: never two dark pages in a row, never beside a cover, divider
// or closing (which may be dark), and at most one dark page in four slides. It
// returns how many slides moved.
func BindDarkStatements(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	if result.IR.LayoutMap != nil && len(result.IR.LayoutMap) == 0 {
		return 0 // meta.layout_map: [] opts out of the defaults
	}
	dark := DarkStatementCanvases(analysis)
	if len(dark) == 0 {
		return 0
	}
	synthID, ok := layout.ResolveCanonicalLayoutID("blank-title", analysis.Layouts)
	if !ok {
		return 0
	}
	n := len(input.Slides)
	isDark := make([]bool, n)
	moved := 0
	for i := range result.IR.Slides {
		si, sl := &result.IR.Slides[i], &input.Slides[i]
		if !statementKind(si.Kind) || !drawnSlide(sl) || sl.Stencil != nil || strings.TrimSpace(layoutNameOf(si)) != "" {
			continue
		}
		if id, ok := layout.ResolveCanonicalLayoutID(sl.LayoutID, analysis.Layouts); !ok || id != synthID && !onDefaultCanvas(sl.LayoutID, analysis) {
			continue
		}
		if !darkRhythmAllows(result.IR, isDark, i) {
			continue
		}
		sl.LayoutID = dark[0].ID
		isDark[i] = true
		moved++
	}
	return moved
}

// statementKind reports the kinds that carry one line or one figure.
func statementKind(k SlideKind) bool {
	return k == KindBigStatement || k == KindQuote || k == KindStat
}

func layoutNameOf(si *SlideIR) string {
	name, _ := si.Body["layout"].(string)
	return name
}

// onDefaultCanvas reports a slide id that is the layout the default binder
// chose (a layout, not a canonical name).
func onDefaultCanvas(id string, analysis *types.TemplateAnalysis) bool {
	return id != "" && templateLayoutByID(analysis, id) != nil && slices.ContainsFunc(DrawnCanvasLooks(analysis), func(lm *types.LayoutMetadata) bool { return lm.ID == id })
}

// darkRhythmAllows reports whether slide i may turn dark: no dark neighbour, no
// framing neighbour (a cover, divider or closing may be dark), and at most one
// dark page in any four slides.
func darkRhythmAllows(ir *DeckIR, isDark []bool, i int) bool {
	for j := max(0, i-3); j <= min(len(isDark)-1, i+3); j++ {
		if isDark[j] {
			return false
		}
	}
	for _, j := range []int{i - 1, i + 1} {
		if j < 0 || j >= len(ir.Slides) {
			return false // the first and last slide are covers and closings
		}
		switch ir.Slides[j].Kind {
		case KindTitle, KindSection, KindClosing:
			return false
		}
	}
	return true
}

// rulesCrossContent reports a layout whose thin lines (the rules and diagonals
// the layout and its master draw) run through the middle of the content zone: an
// exhibit drawn there would have them across its text. A rule along the title's
// foot or the footer's head does not count.
func rulesCrossContent(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis) bool {
	z := gridgeom.ContentZoneFromLayout(lm, analysis.SlideWidth, analysis.SlideHeight)
	if z == nil || z.FooterTop <= z.TitleBottom {
		return false
	}
	inset := (z.FooterTop - z.TitleBottom) / 10
	top, bottom := z.TitleBottom+inset, z.FooterTop-inset
	return slices.ContainsFunc(lm.RuleRegions, func(r types.DecorRegion) bool {
		return r.Y < bottom && r.Y+r.Height > top && r.X < z.RightEdge && r.X+r.Width > z.LeftMargin
	})
}

// rotationPage reports a layout a drawn exhibit may be moved onto from the
// default canvas: a title-only page (the designer left its whole body free for
// content; a text layout's artwork is set around its text box, and the analysis
// does not see every freeform) whose thin lines keep out of the content zone.
func rotationPage(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis) bool {
	s := shapeOf(lm)
	return len(s.bodies)+s.badges == 0 && !rulesCrossContent(lm, analysis)
}
