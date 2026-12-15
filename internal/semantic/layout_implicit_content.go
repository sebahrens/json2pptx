package semantic

import (
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/gridgeom"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/layoutvocab"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/types"
)

// bulletIndentEMU is the hanging indent a list paragraph loses from the width
// of its placeholder (0.3in).
const bulletIndentEMU = 274320

// minorBodyShare is how small a body placeholder must be, against the main
// one, to count as a sub-heading line the layout carries beside it.
const minorBodyShare = 0.25

// listMinFill is the share of its frame a list must reach to render in the
// body placeholder: below it the page reads emptier than the drawn rows.
const listMinFill = 0.5

// listMinInk is the share of its frame the text's own box (widest line by
// stacked height) must cover: a few short lines in a wide frame read as an
// empty page, which the drawn rows avoid (go-slide-creator-rb3e5).
const listMinInk = 0.3

// columnMinFill is the share of its frame a column of a two- or three-column
// layout must reach, as a list must (listMinFill).
const columnMinFill = 0.5

// purposeLayout reports a layout for another purpose than a body slide
// (appendix, annex, contact, disclaimer, thank-you), in any language of the
// shared layout vocabulary.
func purposeLayout(lm *types.LayoutMetadata) bool {
	return layoutvocab.For(lm.TemplatePath).Match(layoutvocab.RolePurpose, lm.Name)
}

func phArea(ph types.PlaceholderInfo) float64 {
	return float64(ph.Bounds.Width) * float64(ph.Bounds.Height)
}

// mainBodies returns the n largest body placeholders of a layout in reading
// order when they are comparable in size and every other body is minor (a
// sub-heading line): the layout is a Title + Content (n=1) or Two Content
// (n=2) layout whose frames text, a table or a chart can fill.
func mainBodies(s implicitShape, n int) ([]types.PlaceholderInfo, bool) {
	if len(s.bodies) < n {
		return nil, false
	}
	bodies := slices.Clone(s.bodies)
	sort.SliceStable(bodies, func(a, b int) bool { return phArea(bodies[a]) > phArea(bodies[b]) })
	main, rest := slices.Clone(bodies[:n]), bodies[n:]
	if phArea(main[0]) <= 0 || phArea(main[n-1])*2 < phArea(main[0]) {
		return nil, false
	}
	for _, ph := range rest {
		if phArea(ph) > phArea(main[n-1])*minorBodyShare {
			return nil, false
		}
	}
	sort.SliceStable(main, func(a, b int) bool { return main[a].Bounds.X < main[b].Bounds.X })
	return main, true
}

// implicitContentBindings binds the list kinds (plain next steps, an agenda
// with no marked section, a checklist with no states) onto the layout the
// engine itself picks for a plain content slide (go-slide-creator-fdjlj,
// -x6csu): the template's own title, body paragraph style, branding and
// footer, instead of rows drawn on a title-only layout. The list must fill
// listMinFill of the body frame, or the drawn rows read better. A table in a
// body frame, a chart on a two-body layout and a plain comparison on Two
// Content render worse than their drawn patterns (docs/TEMPLATE_SPEC.md), so
// they are not bound.
func implicitContentBindings(analysis *types.TemplateAnalysis, subset, onPrimary func(types.LayoutMetadata) bool, named bool, cat slides.KindLayouts) slides.KindLayouts {
	maxRight, maxBottom := layoutsExtent(analysis)
	pick := func(canonical string, n int, titleBeside bool) (*types.LayoutMetadata, []types.PlaceholderInfo) {
		return pickPageOfText(analysis, subset, maxRight, maxBottom, canonical, n, titleBeside)
	}
	entry := func(lm *types.LayoutMetadata) slides.KindLayout {
		return slides.KindLayout{
			LayoutID: lm.ID, Slots: map[string]int{"title": 0}, Names: layoutNames(lm),
			Variant: variantName(lm), Implicit: true, Actual: map[string]string{}, Boxes: map[string]slides.SlotBox{},
			Title: titleBoxOf(lm),
		}
	}
	add := func(kind string, l slides.KindLayout) {
		if cat == nil {
			cat = slides.KindLayouts{}
		}
		cat[kind] = append(cat[kind], l)
	}
	// text declares slot as the placeholder, measured as a list at the size
	// the generator sets body text in for that many paragraphs, and required
	// to fill a share of the frame.
	text := func(l slides.KindLayout, slot string, ph types.PlaceholderInfo) slides.KindLayout {
		l.Slots[slot] = 0
		if ph.ID != slot {
			l.Actual[slot] = ph.ID
		}
		if ph.FontSize <= 0 {
			// No type size of its own: measured at the body default, not
			// left unbounded (go-slide-creator-qnql8).
			ph.FontSize = unknownBodyFontSize
		}
		if box, ok := slides.NewSlotBox(ph, false); ok {
			box.ParaGap, box.BulletIndentEMU, box.MinFill, box.DensityPt, box.SpaceToFill = 0.4, bulletIndentEMU, listMinFill, true, true
			box.MinInk = listMinInk
			l.Boxes[slot] = box
		} else {
			l.Slots[slot] = ph.MaxChars / 2
		}
		return l
	}
	// A chart in a body placeholder (go-slide-creator-lbbhn): with
	// chart_output native it is an editable chart on the template's own
	// Title + Content (alone) or Two Content (beside its insights) layout.
	chart := func(l slides.KindLayout, ph types.PlaceholderInfo) slides.KindLayout {
		l.NativeChart, l.Slots["chart"], l.Actual["chart"] = true, 0, ph.ID
		return l
	}
	if lm, bodies := pick("content", 1, false); lm != nil {
		add("chart_insight", chart(entry(lm), bodies[0]))
		// A table in the body frame (go-slide-creator-k9xyl): the generator
		// grows it to the type and height the drawn grid takes in the same
		// zone, so it binds where the frame is that zone. A smaller frame
		// would draw the table smaller than the drawn exhibit.
		if bodyFillsDrawnZone(analysis, lm, bodies[0], onPrimary) {
			l := entry(lm)
			l.Slots["table"], l.Actual["table"] = 0, bodies[0].ID
			add("table", withTableFrame(l, bodies[0]))
		}
	}
	if lm, bodies := pick("two-column", 2, false); lm != nil {
		l := chart(entry(lm), bodies[0])
		l = text(l, "body", bodies[1])
		if box, ok := l.Boxes["body"]; ok {
			box.MinFill, box.MinInk = 0, 0
			l.Boxes["body"] = box
		}
		add("chart_insight", l)
	}
	if lm, bodies := pick("content", 1, false); lm != nil {
		l := text(entry(lm), "body", bodies[0])
		add("next_steps", l)
		add("checklist", l)
		add("closing_asks", l)
		// executive_summary stays drawn: the exec-summary pattern sets the
		// conclusions as numbered statements and a bottom-line band, where this
		// layout would set them as one bullet list in the body placeholder.
		// A layout an author names still takes them, and plain_list: the
		// family listing reads this named catalog (go-slide-creator-0asdh).
		if named {
			add("executive_summary", l)
			add("plain_list", l)
		}
		if al, abodies := pick("agenda", 1, true); al != nil {
			add("agenda", text(entry(al), "body", abodies[0]))
		} else {
			// A plain page of text reads worse than the drawn numbered rows
			// (an unnumbered list on a third of the page,
			// go-slide-creator-qnql8): only an agenda the rows cannot hold
			// without dropping the subtitles takes it, with the fill test
			// waived (go-slide-creator-1m4sv).
			sub := l
			sub.Boxes = map[string]slides.SlotBox{}
			for slot, box := range l.Boxes {
				box.MinFill, box.MinInk = 0, 0
				sub.Boxes[slot] = box
			}
			add(slides.AgendaSubtitledKind, sub)
		}
	}
	return cat
}

// layoutsExtent is the far right and bottom edge any placeholder of any
// layout reaches.
func layoutsExtent(analysis *types.TemplateAnalysis) (maxRight, maxBottom int64) {
	for i := range analysis.Layouts {
		for _, ph := range analysis.Layouts[i].Placeholders {
			maxRight, maxBottom = max(maxRight, ph.Bounds.X+ph.Bounds.Width), max(maxBottom, ph.Bounds.Y+ph.Bounds.Height)
		}
	}
	return maxRight, maxBottom
}

// pickPageOfText is the layout the engine would choose for a plain slide of
// the canonical name, among the layouts that read as a page of text: the
// title above the body and as wide as it, a body that fills the page, and the
// lightest background (a colour-block variant of the same layout is not the
// deck's plain page). It returns the n text placeholders it binds.
func pickPageOfText(analysis *types.TemplateAnalysis, onPrimary func(types.LayoutMetadata) bool, maxRight, maxBottom int64, canonical string, n int, titleBeside bool) (*types.LayoutMetadata, []types.PlaceholderInfo) {
	cands, bodiesOf := pageOfTextCandidates(analysis, onPrimary, maxRight, maxBottom, n, titleBeside)
	if len(cands) > 0 && !slices.ContainsFunc(cands, plainCanvas) {
		// Every page of text on the deck's master has a picture or busy
		// background: a plain page on another master serves content better
		// than the photo-backed one, a tie-break the deck's own master loses
		// only when it has nothing plain (go-slide-creator-1mvzr).
		wide, wideBodies := pageOfTextCandidates(analysis, func(types.LayoutMetadata) bool { return true }, maxRight, maxBottom, n, titleBeside)
		if plain := slices.DeleteFunc(slices.Clone(wide), func(lm types.LayoutMetadata) bool { return !plainCanvas(lm) }); len(plain) > 0 {
			cands, bodiesOf = plain, wideBodies
		}
	}
	cands = lightestBackground(cands)
	id, ok := layout.ResolveCanonicalLayoutIDStrict(canonical, cands)
	if !ok {
		return nil, nil
	}
	for i := range cands {
		if cands[i].ID == id {
			return &cands[i], bodiesOf[id]
		}
	}
	return nil, nil
}

// plainCanvas reports a layout whose background is a single resolvable colour
// and that carries no sample graphics or photograph a table or chart would
// sit on.
func plainCanvas(lm types.LayoutMetadata) bool {
	return !lm.BackgroundUnknown && lm.CanvasUnfitness() < types.CanvasUnfit
}

// pageOfTextCandidates are the layouts of `within` that read as a page of text
// holding n main bodies, with those bodies by layout ID.
func pageOfTextCandidates(analysis *types.TemplateAnalysis, within func(types.LayoutMetadata) bool, maxRight, maxBottom int64, n int, titleBeside bool) ([]types.LayoutMetadata, map[string][]types.PlaceholderInfo) {
	var cands []types.LayoutMetadata
	bodiesOf := map[string][]types.PlaceholderInfo{}
	for _, lm := range analysis.Layouts {
		// A body placeholder under the layout's side artwork is a
		// CHROME_COLLISION the author cannot clear, since the kind picked the
		// layout: such a layout is not a candidate, and a sibling page of the
		// same family without artwork takes the kinds (go-slide-creator-0asdh).
		if !within(lm) || purposeLayout(&lm) || bodyUnderSideArtwork(&lm, analysis.SlideWidth) {
			continue
		}
		s := shapeOf(&lm)
		if s.title != 1 || s.other > 0 || s.image+s.chart+s.table > 0 {
			continue
		}
		bodies, ok := mainBodies(s, n)
		if !ok || !pageOfText(&lm, bodies, maxRight, maxBottom, titleBeside) {
			continue
		}
		cands = append(cands, lm)
		bodiesOf[lm.ID] = bodies
	}
	return cands, bodiesOf
}

// tableZoneShare is the share of the drawn grid's zone a body frame must span
// (each way) for a table in it to stay close to the drawn table's type and
// height. A midnight-blue One Content body is 98% of the zone; designer
// templates' content frames are 87-92% (the native table is a tenth shorter,
// still editable and in the template's own frame, which a render check showed
// reads the same). A body 86% or less of it leaves the table 14-17% short and
// stays drawn.
const tableZoneShare = 0.85

// bodyFillsDrawnZone reports whether the body placeholder is as large as the
// zone a drawn grid takes (title bottom to footer top, less the chrome gap):
// the larger of this layout's own zone and that of a title-only layout on the
// primary master, where a drawn table slide is placed. The layout's title must
// also be set at the size that title-only layout sets it, or the table slide
// would carry a different title treatment from the drawn slides around it
// (a template's One Content title can be 28pt and letter-spaced where its
// title-only layout's is 44pt).
func bodyFillsDrawnZone(analysis *types.TemplateAnalysis, lm *types.LayoutMetadata, body types.PlaceholderInfo, onPrimary func(types.LayoutMetadata) bool) bool {
	var width, height int64
	measure := func(zone *shapegrid.ContentZone) bool {
		if zone == nil {
			return false
		}
		b := shapegrid.DefaultBoundsFromZone(*zone, gridgeom.GridChromeGapPt)
		width, height = max(width, b.CX), max(height, b.CY)
		return true
	}
	titleSize := func(l *types.LayoutMetadata) int {
		for _, ph := range l.Placeholders {
			if ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle {
				return ph.FontSize
			}
		}
		return 0
	}
	measure(gridgeom.ContentZoneFromLayout(lm, analysis.SlideWidth, analysis.SlideHeight))
	drawnTitle, drawnHeight := -1, int64(0)
	for i := range analysis.Layouts {
		l := &analysis.Layouts[i]
		if s := shapeOf(l); onPrimary(*l) && s.title == 1 && s.image+s.chart+s.table+len(s.bodies) == 0 {
			zone := gridgeom.TitleOnlyContentZone(l, analysis.SlideWidth, analysis.SlideHeight)
			if measure(zone) {
				if h := shapegrid.DefaultBoundsFromZone(*zone, gridgeom.GridChromeGapPt).CY; h > drawnHeight {
					drawnTitle, drawnHeight = titleSize(l), h
				}
			}
		}
	}
	return width > 0 && height > 0 && (drawnTitle < 0 || drawnTitle == titleSize(lm)) &&
		float64(body.Bounds.Width) >= tableZoneShare*float64(width) &&
		float64(body.Bounds.Height) >= tableZoneShare*float64(height)
}

// pageOfText reports whether a layout's main bodies fill a page under a wide
// title: a title set beside the body, a narrow strip of text or a body that
// leaves most of the page empty is a different layout (an overview, a
// sidebar) the plain list kinds do not belong on.
func pageOfText(lm *types.LayoutMetadata, bodies []types.PlaceholderInfo, maxRight, maxBottom int64, titleBeside bool) bool {
	var title *types.PlaceholderInfo
	for i := range lm.Placeholders {
		if lm.Placeholders[i].Type == types.PlaceholderTitle || lm.Placeholders[i].Role == types.PlaceholderRoleTitle {
			title = &lm.Placeholders[i]
			break
		}
	}
	if title == nil || maxRight <= 0 || maxBottom <= 0 {
		return false
	}
	left, right := bodies[0].Bounds.X, bodies[len(bodies)-1].Bounds.X+bodies[len(bodies)-1].Bounds.Width
	var area float64
	for _, b := range bodies {
		area += phArea(b)
	}
	if area < 0.2*float64(maxRight)*float64(maxBottom) {
		return false
	}
	if titleBeside {
		return true
	}
	return title.Bounds.Y+title.Bounds.Height <= bodies[0].Bounds.Y+maxBottom/20 &&
		float64(title.Bounds.Width) >= 0.6*float64(right-left)
}

// lightestBackground keeps the layouts whose solid background is the lightest
// of the set (within 0.1 luminance); layouts with no resolvable background
// are kept only when none resolves.
func lightestBackground(ls []types.LayoutMetadata) []types.LayoutMetadata {
	best := -1.0
	for _, lm := range ls {
		if l, ok := hexLuminance(lm.BackgroundHex); ok && !lm.BackgroundUnknown {
			best = max(best, l)
		}
	}
	if best < 0 {
		return ls
	}
	var out []types.LayoutMetadata
	for _, lm := range ls {
		if l, ok := hexLuminance(lm.BackgroundHex); ok && !lm.BackgroundUnknown && l >= best-0.1 {
			out = append(out, lm)
		}
	}
	return out
}

func hexLuminance(hex string) (float64, bool) {
	hex = strings.TrimPrefix(strings.TrimSpace(hex), "#")
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 6 {
		return 0, false
	}
	r, g, b := float64(v>>16&0xff)/255, float64(v>>8&0xff)/255, float64(v&0xff)/255
	return 0.2126*r + 0.7152*g + 0.0722*b, true
}
