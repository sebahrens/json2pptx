package semantic

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/layout"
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
// draws, and that name no layout, on the template's own pages instead of the
// synthesized Blank + Title: the default canvas (defaultNativeCanvas) for text
// and, when the template paints more than one plain page (DrawnCanvasLooks: the
// same title-only layout with another accent band), the other pages for
// exhibits, rotated across the deck. It returns how many slides moved. A
// template whose Blank + Title is its own plain page, and paints no second one,
// is untouched.
func BindDefaultNativeLayouts(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	return BindDefaultNativeLayoutsFit(result, input, analysis, nil)
}

// NativePageFit reports whether slide i (0-based) draws as well on the template
// layout lm as on the plain canvas: the caller expands the slide's pattern in lm's
// content zone and finds no refusal the canvas does not also have.
type NativePageFit func(i int, lm *types.LayoutMetadata) bool

// BindDefaultNativeLayoutsFit is BindDefaultNativeLayouts with a fit check: a
// slide moves onto one of the template's own content pages only when fits
// accepts it there (nil accepts every page); a slide no such page fits stays on
// the canvas.
func BindDefaultNativeLayoutsFit(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis, fits NativePageFit) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	if result.IR.LayoutMap != nil && len(result.IR.LayoutMap) == 0 {
		return 0 // meta.layout_map: [] keeps the synthesized canvas
	}
	synthID, looks, pages, ok := defaultNativeLooks(analysis)
	if !ok {
		return 0
	}
	if len(looks) == 0 || (len(looks) == 1 && looks[0].ID == synthID) {
		return 0
	}
	moved, exhibits, texts := 0, 0, 0
	plainLooks := len(looks) - pages
	for i := range result.IR.Slides {
		si, sl := &result.IR.Slides[i], &input.Slides[i]
		if !defaultNativeCandidate(si, sl, analysis, synthID) {
			continue
		}
		pick := looks[0]
		switch {
		case pages > 0 && !statementKind(si.Kind):
			// Every drawn slide rests on a page of the template's own, rotated
			// so no two neighbours share one when there is a choice; the first
			// page from the turn on that the slide fits is the one it takes.
			pick = looks[0]
			for k := 0; k < len(looks)-1; k++ {
				lm := looks[1+(exhibits+texts+k)%(len(looks)-1)]
				if fits == nil || fits(i, lm) {
					pick = lm
					texts += k + 1
					break
				}
			}
		case plainLooks > 1 && !textLikeFamily(si.Visual.Family):
			pick = looks[1+exhibits%(plainLooks-1)]
			exhibits++
		}
		if pick.ID == synthID {
			continue
		}
		sl.LayoutID = pick.ID
		moved++
	}
	// No finding: the move is a default the agent did not choose and cannot act
	// on, so naming it only adds noise (go-slide-creator-qslw4).
	return moved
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
		looks = append(looks, extra...)
		pages = len(extra)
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
// looks are left out. Once one page qualifies, further pages that read as
// another page (visiblyDistinctPage) and keep at least contentRotationAltMinPct
// of its zone follow, so a deck can alternate between them (a corner block and
// a plain page). Title placement follows the template: where its own clean
// content pages place the title differently (titlePlacementVaries), the designer
// meant it and every page may rotate in; where they all keep one placement, only
// pages that keep the lead's title geometry (sameTitleGeometry) do, so the title
// of the deck's content slides never jumps. The unused text box is dropped when
// the slide is built.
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
	varies := titlePlacementVaries(lead, slices.Concat(firstTier, secondTier))
	titleOK := func(lm *types.LayoutMetadata) bool { return varies || sameTitleGeometry(lead, lm) }
	var out []*types.LayoutMetadata
	for _, lm := range firstTier {
		if seen[pageSignature(lm)] || !titleOK(lm) {
			continue
		}
		seen[pageSignature(lm)] = true
		out = append(out, lm)
	}
	if len(out) == 0 {
		return nil
	}
	first = gridgeom.ContentZoneFromLayout(out[0], analysis.SlideWidth, analysis.SlideHeight)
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

// titlePlacementVaries reports a template whose own clean content pages place the
// title differently: the lead and the candidates include two pages whose title
// boxes sit apart by half an inch or differ a quarter in width or height. Such a template
// moves its title by design (a corner block, a short title, a side rail), and a
// slide may rest on any of its pages.
func titlePlacementVaries(lead *types.LayoutMetadata, cands []*types.LayoutMetadata) bool {
	pages := slices.Concat([]*types.LayoutMetadata{lead}, cands)
	for i, a := range pages {
		for _, b := range pages[i+1:] {
			ta, tb := pageTitleBox(a), pageTitleBox(b)
			if !samePlacement(ta, tb) || absEMU(ta.Height-tb.Height)*4 >= max(ta.Height, tb.Height) {
				return true
			}
		}
	}
	return false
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
// at least what a's holds: a corner within a quarter inch, and a box no narrower
// or shorter than a tenth under a's. The content slides of a deck keep one title
// position (a title that jumps from a rail to the top of the page reads as an
// error) and the title budget shown for the canvas stays true on the page the
// slide moves to (a narrower or shorter box wraps a title the canvas holds).
func sameTitleGeometry(a, b *types.LayoutMetadata) bool {
	const quarterInch = 228600
	ta, tb := pageTitleBox(a), pageTitleBox(b)
	return absEMU(ta.X-tb.X) <= quarterInch && absEMU(ta.Y-tb.Y) <= quarterInch &&
		tb.Width*100 >= ta.Width*98 && tb.Height*100 >= ta.Height*98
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

// textLikeFamily reports a slide family that reads as text on the plain page:
// prose, a list, a card grid. The other families are exhibits.
func textLikeFamily(f VisualFamily) bool {
	return f == FamilyText || f == FamilyList || f == FamilyCards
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
