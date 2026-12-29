package semantic

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/layoutvocab"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Implicit layout bindings (go-slide-creator-x6csu).
//
// A template that carries no layout_hints entry for a kind still has layouts
// whose placeholders say what they hold: a title with a chart placeholder is a
// chart layout, a title with two bodies is a two-column layout. The catalog
// below derives the bindings onboard-template would write, from the
// placeholders alone, for the kinds listed in implicitKinds. A kind is listed
// only where its content then lands in a real placeholder with the template's
// own type sizes and the render reads at least as well as the drawn pattern.
// An explicit hint for a kind always wins: implicit layouts are added only for
// a kind the hints leave without a layout.

// implicitKinds is the set of kinds that bind without hints.
var implicitKinds = map[string]bool{
	// comparison stays drawn: its header rules and highlight read as an
	// exhibit, the plain two-column body does not (x6csu renders).
	"comparison":        false,
	"executive_summary": true,
	"chart_insight":     true,
	"table":             true,
	"image_case":        true,
	"prose_2col":        true,
	// Layouts the template's own names and placeholders mark (a team layout
	// with a photo and a text box per person, a quote, a statement, a
	// big-number layout): implicitTaggedBindings.
	//
	// team and photo_grid stay drawn: one text box per person holds name,
	// role and bio in one style, so the layout's render has no hierarchy (cern:
	// text over a card, kent: three equal lines), where the drawn card has a
	// bold name and a role line (go-slide-creator-fdjlj renders). A template
	// that wants them on its layout binds them with a layout_hints entry.
	"team":          false,
	"photo_grid":    false,
	"quote":         true,
	"big_statement": true,
	"stat":          true,
	"kpi_snapshot":  true,
}

// implicitShape counts the content placeholders of one layout.
type implicitShape struct {
	title, image, chart, table int
	// images are the picture placeholders, as the layout lists them.
	images []types.PlaceholderInfo
	bodies []types.PlaceholderInfo
	// bodiesInLayoutOrder is bodies as the layout lists them (the designer's
	// own slot order), before bodies is sorted by placeholder index.
	bodiesInLayoutOrder []types.PlaceholderInfo
	other               int
	// badges counts the placeholders that hold a character or two (a numbered
	// badge, an icon glyph): decoration beside the text, not a text column.
	// Unfilled, the generator drops them (go-slide-creator-5ncpx).
	badges int
}

// badgeMaxChars is the largest text capacity of a badge placeholder.
const badgeMaxChars = 3

// badgeMaxAspect is the widest a badge frame is against its height: a badge is
// a disc or a square holding a glyph, a figure box is a field a value runs
// along (a public round-trip deck's stat columns hold a 60pt value in a frame 4.7 times as wide
// as it is high, and the file reckons it a capacity of 3 characters).
const badgeMaxAspect = 2

// isBadge reports a placeholder that holds a character or two as decoration.
// A frame much wider than it is high is a figure box, whatever its capacity
// (go-slide-creator-z7as4).
func isBadge(ph types.PlaceholderInfo) bool {
	if ph.MaxChars <= 0 || ph.MaxChars > badgeMaxChars {
		return false
	}
	return ph.Bounds.Height <= 0 || ph.Bounds.Width <= badgeMaxAspect*ph.Bounds.Height
}

func shapeOf(lm *types.LayoutMetadata) implicitShape {
	var s implicitShape
	for _, ph := range lm.Placeholders {
		switch {
		case ph.Type == types.PlaceholderOther, ph.Role == types.PlaceholderRoleFooter,
			ph.Role == types.PlaceholderRolePageNumber, ph.Role == types.PlaceholderRoleDate:
			continue
		case ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle:
			s.title++
		case ph.Type == types.PlaceholderImage || ph.Role == types.PlaceholderRoleImage:
			s.image++
			s.images = append(s.images, ph)
		case ph.Type == types.PlaceholderChart || ph.Role == types.PlaceholderRoleChart:
			s.chart++
		case ph.Type == types.PlaceholderTable:
			s.table++
		case ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent:
			switch {
			case isBadge(ph) && (ph.Role == "" || ph.Role == types.PlaceholderRoleBody || ph.Role == types.PlaceholderRoleSectionNumber || ph.Role == types.PlaceholderRoleStat):
				s.badges++
			case ph.Role == "" || ph.Role == types.PlaceholderRoleBody:
				s.bodies = append(s.bodies, ph)
			default:
				s.other++
			}
		default:
			s.other++
		}
	}
	s.bodiesInLayoutOrder = slices.Clone(s.bodies)
	sort.SliceStable(s.bodies, func(a, b int) bool { return s.bodies[a].Index < s.bodies[b].Index })
	return s
}

// variantName reports a layout whose display name marks an alternate of
// another layout (dark, alt, inverse, ...; any language of the shared
// vocabulary); such layouts are tried after the base ones.
func variantName(lm *types.LayoutMetadata) bool {
	n := " " + layoutvocab.Fold(lm.Name) + " "
	for _, w := range layoutvocab.For(lm.TemplatePath).Words(layoutvocab.RoleVariant) {
		if strings.Contains(n, " "+w+" ") {
			return true
		}
	}
	return false
}

// ImplicitKindCatalog derives kind bindings from the layouts' placeholders. It
// returns nil when the analysis holds none.
func ImplicitKindCatalog(analysis *types.TemplateAnalysis) slides.KindLayouts {
	if analysis == nil {
		return nil
	}
	// One master family per deck (go-slide-creator-ff73t): a layout on another
	// master would alternate the deck between differently styled backgrounds.
	primary := layout.PrimaryMasterTest(analysis.Layouts)
	onPrimary := func(lm types.LayoutMetadata) bool { return !lm.OffDesign && primary(lm) }
	sameFamily := secondaryFamilyTest(analysis, onPrimary)
	return deriveImplicitCatalog(analysis, false, onPrimary, onPrimary, func(lm types.LayoutMetadata) (admit, secondary bool) {
		if onPrimary(lm) {
			return true, false
		}
		return !lm.OffDesign && sameFamily(lm), true
	})
}

// ImplicitKindCatalogWithin derives the bindings the layouts `within` admits
// earn from their placeholders, whatever master they sit on. It is what an
// author asking for one of them by name may have (go-slide-creator-0asdh): the
// deck keeps to one master family on its own, a named layout is a request.
func ImplicitKindCatalogWithin(analysis *types.TemplateAnalysis, within func(types.LayoutMetadata) bool) slides.KindLayouts {
	if analysis == nil {
		return nil
	}
	onPrimary := layout.PrimaryMasterTest(analysis.Layouts)
	return deriveImplicitCatalog(analysis, true, within, onPrimary, func(lm types.LayoutMetadata) (admit, secondary bool) {
		return within(lm), !onPrimary(lm)
	})
}

// deriveImplicitCatalog is the derivation both catalogs share: subset picks the
// layouts the page-of-text and closing picks choose among, primary is the
// master a drawn slide is placed on, and admit says which layouts the
// placeholder-shape bindings read and whether each is a variant.
func deriveImplicitCatalog(analysis *types.TemplateAnalysis, named bool, subset, primary func(types.LayoutMetadata) bool, admit func(types.LayoutMetadata) (bool, bool)) slides.KindLayouts {
	// A vertical-text layout rotates the text it is given: no kind binds to one
	// implicitly (go-slide-creator-km48k).
	horizontal := func(f func(types.LayoutMetadata) bool) func(types.LayoutMetadata) bool {
		return func(lm types.LayoutMetadata) bool { return !lm.IsVerticalText() && f(lm) }
	}
	subset, primary = horizontal(subset), horizontal(primary)
	admitAll := admit
	admit = func(lm types.LayoutMetadata) (bool, bool) {
		ok, secondary := admitAll(lm)
		return ok && !lm.IsVerticalText(), secondary
	}
	var cat slides.KindLayouts
	add := func(kind string, l slides.KindLayout) {
		// A comparison binds only to a layout built for one: a heading over
		// each text placeholder.
		// An author who names a layout asks for it: every kind its boxes
		// hold binds there, drawn-by-default kinds included.
		if _, headed := l.Slots["head"]; !named && !implicitKinds[kind] && !(kind == "comparison" && (headed || l.TwoUp)) && !fieldwiseCards(kind, l) {
			return
		}
		if cat == nil {
			cat = slides.KindLayouts{}
		}
		cat[kind] = append(cat[kind], l)
	}
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		ok, secondary := admit(*lm)
		if !ok {
			continue
		}
		implicitLayoutBindings(lm, secondary, named, add)
	}
	if !named {
		dropBodiesUnderArtwork(analysis, cat)
	}
	cat = implicitContentBindings(analysis, subset, primary, named, cat)
	cat = implicitClosingBindings(analysis, subset, cat)
	withBandBottom(analysis, cat)
	if cat != nil {
		slides.SortedKindLayouts(cat)
	}
	return cat
}

// dropBodiesUnderArtwork removes, from each kind's bindings, the layouts whose
// body or content box is crossed by side artwork when another layout of the
// kind holds it clear: the slide would carry a CHROME_COLLISION the author
// cannot clear, and a recommendation band or a column is lost to the artwork
// (go-slide-creator-kq5rs). A kind with no clear layout keeps them all.
func dropBodiesUnderArtwork(analysis *types.TemplateAnalysis, cat slides.KindLayouts) {
	crossed := map[string]bool{}
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if bodyUnderSideArtwork(lm, analysis.SlideWidth) {
			crossed[lm.ID] = true
		}
	}
	if len(crossed) == 0 {
		return
	}
	for kind, layouts := range cat {
		if !slices.ContainsFunc(layouts, func(l slides.KindLayout) bool { return !crossed[l.LayoutID] }) {
			continue
		}
		cat[kind] = slices.DeleteFunc(slices.Clone(layouts), func(l slides.KindLayout) bool { return crossed[l.LayoutID] })
	}
}

// addStatementBindings adds the quote and big_statement bindings among tbs,
// dropping the title slot when the layout has no title placeholder to fill.
func addStatementBindings(tbs []kindBinding, secondary, dropTitle bool, add func(kind string, l slides.KindLayout)) {
	for _, tb := range tbs {
		if tb.kind != "quote" && tb.kind != "big_statement" {
			continue
		}
		if dropTitle {
			delete(tb.layout.Slots, "title")
		}
		tb.layout.Variant = tb.layout.Variant || secondary
		add(tb.kind, tb.layout)
	}
}

// implicitLayoutBindings adds the kind bindings one layout of the deck's
// master family earns from its placeholders (secondary: it is on another
// master of the family).
func implicitLayoutBindings(lm *types.LayoutMetadata, secondary, named bool, add func(kind string, l slides.KindLayout)) {
	if lm.Hint != nil && (lm.Hint.Deprecated || lm.Hint.Selection == types.LayoutSelectionNever) {
		return
	}
	switch lm.CanonicalType {
	case types.CanonicalLayoutTitleSlide, types.CanonicalLayoutSectionDivider, types.CanonicalLayoutClosing, types.CanonicalLayoutBlank:
		return
	}
	// A layout the classifier tags as a cover, divider or closing page is one
	// even where its canonical type is unset: its text strips are not columns
	// (go-slide-creator-d2u9l).
	if hasTag(lm, "title-slide") || hasTag(lm, "section-header") || hasTag(lm, "closing") {
		return
	}
	s := shapeOf(lm)
	if s.title == 0 && s.other == 0 {
		// A quote or statement layout often has no title placeholder: it
		// takes a slide with no title (a title would be dropped).
		addStatementBindings(append(implicitTaggedBindings(lm, s), untitledSignatureBindings(lm, s)...), secondary, true, add)
		return
	}
	if s.title != 1 || s.other > 0 {
		return
	}
	add = withTitleBox(lm, add)
	if named && !titleOutOfPlace(lm) {
		// The repeated groups of a grid or icon-row layout: only a layout the
		// author names takes a list or a process item by item.
		base := slides.KindLayout{
			LayoutID: lm.ID, Slots: map[string]int{"title": 0}, Names: layoutNames(lm),
			Variant: variantName(lm) || secondary, Implicit: true,
		}
		for _, gb := range groupBindings(s, base) {
			add(gb.kind, gb.layout)
		}
	}
	if titleOutOfPlace(lm) && !named {
		// A layout that hides its title or sets it at the foot of the slide is
		// built for a quote or a statement, not for a headline over content
		// (go-slide-creator-141fa); an author who names it may have it.
		addStatementBindings(implicitTaggedBindings(lm, s), secondary, false, add)
		return
	}
	kinds, l := implicitBinding(lm, s)
	l.Variant = l.Variant || secondary
	for _, kind := range kinds {
		add(kind, l)
	}
	for _, tb := range append(implicitTaggedBindings(lm, s), implicitSignatureBindings(lm, s)...) {
		tb.layout.Variant = tb.layout.Variant || secondary
		add(tb.kind, tb.layout)
	}
}

// implicitBinding is the kind bindings one layout earns from its placeholder
// shape: the kinds it serves and the layout entry they share. It returns no
// kinds when the shape matches none.
func implicitBinding(lm *types.LayoutMetadata, s implicitShape) ([]string, slides.KindLayout) {
	base := slides.KindLayout{
		LayoutID: lm.ID, Slots: map[string]int{"title": 0}, Names: layoutNames(lm),
		Variant: variantName(lm), Implicit: true,
	}
	with := func(slots ...string) slides.KindLayout {
		l := base
		l.Slots = map[string]int{"title": 0}
		for _, n := range slots {
			l.Slots[n] = 0
		}
		return l
	}
	switch {
	case isChartInsightShape(s):
		// A small heading strip beside the insights is left unfilled: the
		// generator drops it (go-slide-creator-5ncpx).
		bodies := withoutMinorLine(s.bodies)
		l := with("chart")
		if len(bodies) == 1 {
			l.Slots["body"] = bodies[0].MaxChars
			l.Actual = map[string]string{"body": bodies[0].ID}
			l = withMeasuredBody(l, "body", bodies[0])
		}
		l = actualSlot(l, "chart", firstID(lm, types.PlaceholderChart))
		return []string{"chart_insight"}, l
	case isTableShape(s):
		l := with("table")
		if len(s.bodies) == 1 {
			// A table has no text for the body placeholder: the layout that
			// holds the table alone is the better fit, so this one counts the
			// slot as empty (BindOnLayout prefers the fewest empty slots).
			l.Slots["body"] = s.bodies[0].MaxChars
			l.Actual = map[string]string{"body": s.bodies[0].ID}
		}
		for _, ph := range lm.Placeholders {
			if ph.Type == types.PlaceholderTable {
				l = withTableFrame(l, ph)
				break
			}
		}
		return []string{"table"}, actualSlot(l, "table", firstID(lm, types.PlaceholderTable))
	case isImageOnlyShape(s):
		// A headline over one picture and nothing else is a photo page: a
		// cover or divider with a picture, which an author names.
		return []string{"title"}, actualSlot(with("image"), "image", firstID(lm, types.PlaceholderImage))
	case isImageBodyShape(s):
		l := with("image", "body")
		l.Slots["body"] = s.bodies[0].MaxChars
		l.Actual = map[string]string{"body": s.bodies[0].ID}
		l = withMeasuredBody(l, "body", s.bodies[0])
		l = actualSlot(l, "image", firstID(lm, types.PlaceholderImage))
		return []string{"image_case"}, l
	case isHeadedColumnsShape(lm, s):
		// A heading placeholder over a text placeholder per column (a comparison
		// layout): the column's lead goes in the heading, the rest in the text.
		return []string{"comparison", "executive_summary", "prose_2col"}, implicitHeadedColumns(with(), s.bodies)
	case isBodyColumnsShape(lm, s):
		l := implicitBodyColumns(with(), s.bodies)
		l.TwoUp = isTwoUpLayout(lm, s)
		return []string{"comparison", "executive_summary", "prose_2col"}, l
	}
	return nil, base
}

// isChartInsightShape: one chart, at most one body beside it (a minor heading
// line aside), no table or image.
func isChartInsightShape(s implicitShape) bool {
	return s.chart == 1 && s.table == 0 && s.image == 0 && len(withoutMinorLine(s.bodies)) <= 1
}

// isTableShape: one table, at most one body, no chart or image.
func isTableShape(s implicitShape) bool {
	return s.table == 1 && s.chart == 0 && s.image == 0 && len(s.bodies) <= 1
}

// isImageOnlyShape: one picture and no text, chart or table.
func isImageOnlyShape(s implicitShape) bool {
	return s.image == 1 && s.chart == 0 && s.table == 0 && len(s.bodies) == 0
}

// isImageBodyShape: one picture and one body, no chart or table.
func isImageBodyShape(s implicitShape) bool {
	return s.image == 1 && s.chart == 0 && s.table == 0 && len(s.bodies) == 1
}

// isHeadedColumnsShape: text only, four or more bodies pairing into a heading
// over a text per column, and not a big-number layout.
func isHeadedColumnsShape(lm *types.LayoutMetadata, s implicitShape) bool {
	return s.image+s.chart+s.table == 0 && len(s.bodies) >= 4 && headerPairs(s.bodies) != nil && !hasTag(lm, "big-number")
}

// isBodyColumnsShape: text only, two or more bodies, not a big-number layout.
func isBodyColumnsShape(lm *types.LayoutMetadata, s implicitShape) bool {
	return s.image+s.chart+s.table == 0 && len(s.bodies) >= 2 && !hasTag(lm, "big-number")
}

// isTwoUpLayout: the template's own two-view layout (tagged two-column, or
// typed Two Content) with exactly two text placeholders and nothing else to
// fill, which a two-column comparison takes by default.
func isTwoUpLayout(lm *types.LayoutMetadata, s implicitShape) bool {
	return len(s.bodies) == 2 && s.badges == 0 && groundIsPlainLight(lm) && !lm.BusyBackground && (hasTag(lm, "two-column") || lm.CanonicalType == types.CanonicalLayoutTwoContent)
}

// implicitHeadedColumns binds a heading placeholder over a text placeholder per
// column: the column's lead goes in the heading, the rest in the text.
func implicitHeadedColumns(l slides.KindLayout, bodies []types.PlaceholderInfo) slides.KindLayout {
	for c, pair := range headerPairs(bodies) {
		head, text := "head", "body"
		if c > 0 {
			head, text = "head_"+strconv.Itoa(c+1), "body_"+strconv.Itoa(c+1)
		}
		l = actualSlot(l, head, pair[0].ID)
		l.Slots[head] = 0
		l = actualSlot(l, text, pair[1].ID)
		l.Slots[text] = pair[1].MaxChars
		l = withColumnBox(l, text, pair[1])
	}
	return l
}

// implicitBodyColumns binds a text placeholder per column.
func implicitBodyColumns(l slides.KindLayout, bodies []types.PlaceholderInfo) slides.KindLayout {
	for c, ph := range bodies {
		slot := "body"
		if c > 0 {
			slot = "body_" + strconv.Itoa(c+1)
		}
		l.Slots[slot] = ph.MaxChars
		if slot != ph.ID {
			if l.Actual == nil {
				l.Actual = map[string]string{}
			}
			l.Actual[slot] = ph.ID
		}
		l = withColumnBox(l, slot, ph)
	}
	return l
}

// withColumnBox measures a column slot against its frame: it must fill a
// share of it, since two short points in two tall columns leave the page
// empty, which the drawn rows avoid.
func withColumnBox(l slides.KindLayout, slot string, ph types.PlaceholderInfo) slides.KindLayout {
	// A placeholder with no type size of its own is measured at the body
	// default, not left unbounded: a half-inch strip must not accept a page
	// of text (go-slide-creator-d2u9l).
	if ph.FontSize <= 0 {
		ph.FontSize = unknownBodyFontSize
	}
	if box, ok := slides.NewSlotBox(ph, false); ok {
		box.ParaGap, box.BulletIndentEMU, box.MinFill, box.DensityPt = 0.4, bulletIndentEMU, columnMinFill, true
		if l.Boxes == nil {
			l.Boxes = map[string]slides.SlotBox{}
		}
		l.Boxes[slot] = box
		l.Slots[slot] = 0
	}
	return l
}

// withMeasuredBody measures a text slot against its placeholder's frame, in the
// type size and face the layout gives it, instead of by the character estimate
// (template.estimateMaxChars keeps 40% of the frame's glyph capacity as a
// safety margin: it said a 6.1in x 4.4in body at 24pt holds 161 characters
// where it holds about 300 and the designer's own copy runs to 250). Unlike a
// column box it asks for no minimum fill: a short story in a tall frame is the
// designer's own proportion. A frame or type size the file does not state
// keeps the estimate.
func withMeasuredBody(l slides.KindLayout, slot string, ph types.PlaceholderInfo) slides.KindLayout {
	box, ok := slides.NewSlotBox(ph, false)
	if !ok {
		return l
	}
	box.ParaGap, box.BulletIndentEMU, box.DensityPt = 0.4, bulletIndentEMU, true
	boxes := make(map[string]slides.SlotBox, len(l.Boxes)+1)
	for k, b := range l.Boxes {
		boxes[k] = b
	}
	boxes[slot] = box
	l.Boxes = boxes
	l.Slots[slot] = 0
	return l
}

// unknownBodyFontSize is the type size (1/100 pt) a column box is measured at
// when its placeholder carries none.
const unknownBodyFontSize = 1800

// kindBinding is one kind a layout serves and the layout entry that carries
// its slot names.
type kindBinding struct {
	kind   string
	layout slides.KindLayout
}

func hasTag(lm *types.LayoutMetadata, tag string) bool { return slices.Contains(lm.Tags, tag) }

// implicitTaggedBindings derives the bindings that need more than the
// placeholder shape (go-slide-creator-fdjlj). The classifier's name tags say
// what a layout is for (team, quote, statement, big-number, image-grid); the
// placeholders say where each field goes:
//
//   - n pictures and n bodies, 2 <= n <= 8: a team (member_i.photo, .text) and,
//     unless the name says team, a picture grid (item_i.image, .text);
//   - tag quote: the first body holds the quote, a second the attribution;
//   - tag statement: the first body holds the statement, a second its context;
//   - tag big-number: two or three bodies are one stat (value, label,
//     context); an even count of four or more is value and label per KPI.
//
// A layout whose slots a slide cannot fill stays a silent miss.
func implicitTaggedBindings(lm *types.LayoutMetadata, s implicitShape) []kindBinding {
	base := slides.KindLayout{
		LayoutID: lm.ID, Slots: map[string]int{"title": 0}, Names: layoutNames(lm),
		Variant: variantName(lm), Implicit: true,
	}
	layoutOf := func(pairs ...[2]any) slides.KindLayout { return taggedKindLayout(base, pairs) }
	images := imagePlaceholders(lm)
	cards, stripped := cardBodies(images, s.bodies)
	if stripped {
		// Position, not file order, says which text is under which picture.
		images, cards = alignCards(images, cards)
	}
	var out []kindBinding
	switch {
	case isTeamGridShape(lm, s, images, cards):
		team, grid := teamAndGridPairs(images, cards)
		out = append(out, kindBinding{"team", layoutOf(team...)})
		if !hasTag(lm, "team") {
			out = append(out, kindBinding{"photo_grid", layoutOf(grid...)})
		}
	case isTextOnlyTaggedShape(lm, s, "quote"):
		out = append(out, kindBinding{"quote", layoutOf(leadAndFollow("quote", "attribution", s.bodies)...)})
	case isTextOnlyTaggedShape(lm, s, "statement"):
		out = append(out, kindBinding{"big_statement", layoutOf(leadAndFollow("statement", "context", s.bodies)...)})
	case isBigNumberShape(lm, s, 2, 3):
		out = append(out, kindBinding{"stat", layoutOf(statPairs(s.bodies)...)})
	case isBigNumberShape(lm, s, 4, len(s.bodies)):
		if kb, ok := kpiSnapshotBinding(s.bodies, s.images, layoutOf); ok {
			out = append(out, kb)
		}
	}
	return out
}

// isTeamGridShape: n pictures with n text cards, 2 <= n <= 8, no chart or
// table, and not an icon grid.
func isTeamGridShape(lm *types.LayoutMetadata, s implicitShape, images, cards []types.PlaceholderInfo) bool {
	return s.chart+s.table == 0 && len(images) >= 2 && len(images) <= 8 && len(images) == len(cards) && !hasTag(lm, "icon-grid") && cards != nil
}

// isTextOnlyTaggedShape: a text-only layout with the tag and one or two bodies.
func isTextOnlyTaggedShape(lm *types.LayoutMetadata, s implicitShape, tag string) bool {
	return s.image+s.chart+s.table == 0 && hasTag(lm, tag) && len(s.bodies) >= 1 && len(s.bodies) <= 2
}

// isBigNumberShape: a big-number layout with no chart or table and between lo
// and hi bodies, both inclusive (the stat case is 2..3, the KPI case 4 and up).
func isBigNumberShape(lm *types.LayoutMetadata, s implicitShape, lo, hi int) bool {
	return s.chart+s.table == 0 && hasTag(lm, "big-number") && len(s.bodies) >= lo && len(s.bodies) <= hi
}

// kpiSnapshotBinding reads the KPI figures from geometry (a heading, value,
// label and description per column, plus a strip); a plain even count falls
// back to value and label pairs in placeholder order.
func kpiSnapshotBinding(bodies, images []types.PlaceholderInfo, layoutOf func(...[2]any) slides.KindLayout) (kindBinding, bool) {
	pairs := geometricKPIPairs(bodies)
	if pairs == nil && len(bodies)%2 == 0 {
		pairs = kpiPairs(bodies)
	}
	if pairs == nil {
		return kindBinding{}, false
	}
	// One picture per figure takes the KPI's own image (go-slide-creator-gusih).
	if n := len(slotsWithSuffix(pairs, ".value")); n >= 2 && len(images) == n {
		for i, pic := range sortedByXThenY(images) {
			pairs = append(pairs, [2]any{"kpi_" + strconv.Itoa(i+1) + ".image", pic})
		}
	}
	l := layoutOf(pairs...)
	// A column's description body left empty leaves it half empty.
	l.Required = slotsWithSuffix(pairs, ".delta")
	return kindBinding{"kpi_snapshot", l}, true
}

// imagePlaceholders are the layout's picture placeholders in index order.
func imagePlaceholders(lm *types.LayoutMetadata) []types.PlaceholderInfo {
	var images []types.PlaceholderInfo
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderImage || ph.Role == types.PlaceholderRoleImage {
			images = append(images, ph)
		}
	}
	sort.SliceStable(images, func(a, b int) bool { return images[a].Index < images[b].Index })
	return images
}

// teamAndGridPairs pairs each picture with its body as a team member and as a
// picture-grid item.
func teamAndGridPairs(images, bodies []types.PlaceholderInfo) (team, grid [][2]any) {
	for i := range images {
		n := strconv.Itoa(i + 1)
		team = append(team, [2]any{"member_" + n + ".photo", images[i]}, [2]any{"member_" + n + ".text", bodies[i]})
		grid = append(grid, [2]any{"item_" + n + ".image", images[i]}, [2]any{"item_" + n + ".text", bodies[i]})
	}
	return team, grid
}

// statPairs maps two or three bodies onto a stat's value, label and context.
func statPairs(bodies []types.PlaceholderInfo) [][2]any {
	pairs := [][2]any{{"value", bodies[0]}, {"label", bodies[1]}}
	if len(bodies) == 3 {
		pairs = append(pairs, [2]any{"context", bodies[2]})
	}
	return pairs
}

// kpiPairs maps an even count of bodies onto a value and label per KPI.
func kpiPairs(bodies []types.PlaceholderInfo) [][2]any {
	var pairs [][2]any
	for i := 0; i < len(bodies)/2; i++ {
		n := strconv.Itoa(i + 1)
		pairs = append(pairs, [2]any{"kpi_" + n + ".value", bodies[2*i]}, [2]any{"kpi_" + n + ".label", bodies[2*i+1]})
	}
	return pairs
}

// leadAndFollow pairs the largest body with lead and an optional second with
// follow: the statement or quote goes where the template sets the big type,
// the context or attribution in the small box, whichever comes first in the
// file (go-slide-creator-emmis).
func leadAndFollow(lead, follow string, bodies []types.PlaceholderInfo) [][2]any {
	bodies = largestFirst(bodies)
	pairs := [][2]any{{lead, bodies[0]}}
	if len(bodies) == 2 {
		pairs = append(pairs, [2]any{follow, bodies[1]})
	}
	return pairs
}

// largestFirst orders text placeholders by effective type size, then frame
// area, both descending; placeholders equal on both keep their file order. A
// placeholder with no type size of its own cannot be ranked by size: when any
// lacks one, the frame area alone orders them.
func largestFirst(bodies []types.PlaceholderInfo) []types.PlaceholderInfo {
	out := slices.Clone(bodies)
	sized := !slices.ContainsFunc(out, func(ph types.PlaceholderInfo) bool { return ph.FontSize <= 0 })
	sort.SliceStable(out, func(a, b int) bool {
		if sized && out[a].FontSize != out[b].FontSize {
			return out[a].FontSize > out[b].FontSize
		}
		return phArea(out[a]) > phArea(out[b])
	})
	return out
}

// taggedKindLayout builds the layout entry for slot/placeholder pairs. A text
// slot is measured against its placeholder's frame and type size
// (slides.SlotBox); a stat value must also stay on one line.
func taggedKindLayout(base slides.KindLayout, pairs [][2]any) slides.KindLayout {
	l := base
	l.Slots = map[string]int{"title": 0}
	l.Actual = map[string]string{}
	for _, p := range pairs {
		slot, _ := p[0].(string)
		ph, _ := p[1].(types.PlaceholderInfo)
		l.Slots[slot] = 0
		if ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent {
			single := strings.HasSuffix(slot, "value")
			if box, ok := slides.NewSlotBox(ph, single); ok {
				box.NoShrink = slot == "statement"
				if l.Boxes == nil {
					l.Boxes = map[string]slides.SlotBox{}
				}
				l.Boxes[slot] = box
			} else {
				// Frame or type size unknown: half the estimate.
				l.Slots[slot] = ph.MaxChars / 2
			}
		}
		if ph.ID != slot {
			l.Actual[slot] = ph.ID
		}
	}
	return l
}

func actualSlot(l slides.KindLayout, slot, id string) slides.KindLayout {
	if id == "" || id == slot {
		return l
	}
	if l.Actual == nil {
		l.Actual = map[string]string{}
	}
	l.Actual[slot] = id
	return l
}

func firstID(lm *types.LayoutMetadata, t types.PlaceholderType) string {
	for _, ph := range lm.Placeholders {
		if ph.Type == t {
			return ph.ID
		}
	}
	for _, ph := range lm.Placeholders {
		if string(ph.Role) == string(t) {
			return ph.ID
		}
	}
	return ""
}

// MergeKindCatalogs adds the implicit layouts of every kind the explicit
// catalog leaves without one.
func MergeKindCatalogs(explicit, implicit slides.KindLayouts) slides.KindLayouts {
	for kind, ls := range implicit {
		if len(explicit[kind]) > 0 {
			continue
		}
		if explicit == nil {
			explicit = slides.KindLayouts{}
		}
		explicit[kind] = slices.Clone(ls)
	}
	return explicit
}

// BindNamedLayouts moves the pattern-drawn slides whose `layout` names one of
// the template's own layouts onto it (go-slide-creator-l8gyj, -fdjlj, -jrfnd): a
// slide can name a designer layout by id or display name, and the pattern is
// drawn on that layout, so its artwork shows. A layout with a title and body
// placeholders takes it too (the pattern fills the content zone, the unfilled
// body placeholders are not emitted); one holding a picture, chart or table
// placeholder, or with a zone too small, is refused with a warning naming the
// layouts that fit. Slides a kind-bound layout took, or with no pattern, are
// left alone. It returns the number of slides moved.
func BindNamedLayouts(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) int {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return 0
	}
	moved := 0
	for i := range result.IR.Slides {
		si := &result.IR.Slides[i]
		field := "layout"
		name, _ := si.Body[field].(string)
		name = strings.TrimSpace(name)
		sl := &input.Slides[i]
		if name == "" || !(drawnSlide(sl) || textPageSlide(sl) || coverTextSlide(sl, si.Kind)) || layout.IsCanonicalName(strings.ToLower(name)) {
			continue
		}
		lm := namedLayoutPreferPrimary(analysis, name)
		if lm == nil || lm.ID == sl.LayoutID || sameNamedLayout(analysis, lm, sl.LayoutID) {
			continue
		}
		path := si.SourcePath
		if path == "" {
			path = "slides[" + strconv.Itoa(si.SourceIndex) + "]"
		}
		d := diagnostics.Diagnostic{Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path + "." + field, Severity: diagnostics.SeverityInfo}
		if ok, why := hostableLayout(lm, analysis, si.Kind, sl); !ok {
			if !strings.HasPrefix(why, zoneTooSmallPrefix) {
				result.Diagnostics = append(result.Diagnostics, refusedDrawnLayout(d, string(si.Kind), lm, why, analysis))
				continue
			}
			result.Diagnostics = append(result.Diagnostics, smallZoneWarning(si.Kind, lm, why, path+"."+field))
		}
		dropDeclinedLayoutRoutes(result, path)
		sl.LayoutID = lm.ID
		if !coverFamily(si.Kind) && (template.IsTrueBlankLayout(lm) || headlineOnBodyLayout(lm, sl)) {
			// A page of artwork with no placeholders: the title is the canvas
			// headline text box and the kind draws below it (go-slide-creator-5qkqm).
			sl.Headline = si.Title
			sl.Content = withoutTitleContent(sl.Content)
		}
		applyCoverBinding(result, si.Kind, sl, lm, path)
		moved++
		d.Message = string(si.Kind) + " slide drawn on template layout " + strconv.Quote(layoutRef(lm))
		d.Details = map[string]any{"route": "layout", "layout_id": lm.ID}
		result.Diagnostics = append(result.Diagnostics, d)
	}
	return moved
}

// applyCoverBinding finishes binding a cover-family slide to the named layout:
// text with no title placeholder goes into the layout's statics, and a layout
// with a picture slot makes the picture optional.
func applyCoverBinding(result *CompileResult, kind SlideKind, sl *deckinput.SlideInput, lm *types.LayoutMetadata, path string) {
	if !coverFamily(kind) {
		return
	}
	if titlePlaceholder(lm) == nil {
		if dropped := placeCoverInStatics(sl, lm); len(dropped) > 0 {
			result.Diagnostics = append(result.Diagnostics, diagnostics.Diagnostic{
				Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path, Severity: diagnostics.SeverityWarning,
				Message: fmt.Sprintf("layout %q has no text box for %s, so that text is DROPPED; its text boxes are %s", layoutRef(lm), strings.Join(dropped, ", "), staticSlotList(lm)),
			})
		}
	}
	if shapeOf(lm).image > 0 {
		sl.OptionalPictureSlots = true
	}
}

// smallZoneWarning is the warning for a named layout whose content zone is
// small: the author named the layout, so a small zone is a preference, not a
// refusal. The slide is drawn in the zone it has, and only text that cannot
// reach the readable floor there is refused, by measurement
// (go-slide-creator-i2z5m).
func smallZoneWarning(kind SlideKind, lm *types.LayoutMetadata, why, path string) diagnostics.Diagnostic {
	return diagnostics.Diagnostic{
		Code: string(diagnostics.CodeSemanticLayoutRoute), Path: path, Severity: diagnostics.SeverityWarning,
		Message: fmt.Sprintf("template layout %q has a small content zone for a drawn %s slide, which is drawn in it anyway: %s; a layout with a larger zone reads better", layoutRef(lm), kind, why),
		Details: map[string]any{"route": "layout", "layout_id": lm.ID},
	}
}

// DropAcceptedLayoutAdvisories removes the validate-time advisory that a
// slide's `layout` is not one of its kind's compositions for every slide whose
// named template layout the binders took: validation runs without the
// template and cannot know the name is one of its layouts, but once the
// template is known and the slide sits on the layout it named, the advisory
// would say the opposite of what happened (go-slide-creator-0asdh).
func DropAcceptedLayoutAdvisories(result *CompileResult, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) {
	if result == nil || result.IR == nil || input == nil || analysis == nil || len(input.Slides) != len(result.IR.Slides) {
		return
	}
	accepted := map[string]bool{}
	refused := map[string]int{} // path of a layout the slide named but did not get -> slide index
	for i := range result.IR.Slides {
		si := &result.IR.Slides[i]
		name, _ := si.Body["layout"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		path := si.SourcePath
		if path == "" {
			path = "slides[" + strconv.Itoa(si.SourceIndex) + "]"
		}
		lm := namedLayoutPreferPrimary(analysis, name)
		if lm == nil || (lm.ID != input.Slides[i].LayoutID && !sameNamedLayout(analysis, lm, input.Slides[i].LayoutID)) {
			refused[path+".layout"] = i
			continue
		}
		accepted[path+".layout"] = true
	}
	if len(accepted) == 0 && len(refused) == 0 {
		return
	}
	kept := result.Diagnostics[:0]
	for _, d := range result.Diagnostics {
		if d.Code == string(diagnostics.CodeSemanticPatternNotAvailable) {
			if accepted[d.Path] {
				continue
			}
			if i, ok := refused[d.Path]; ok {
				d = layoutsThatCanHost(d, result.IR, i, input, analysis)
			}
		}
		kept = append(kept, d)
	}
	result.Diagnostics = kept
}

// layoutsThatCanHost rewrites the advisory of a slide whose named layout the
// binders did not take. Validation ran without the template and could only say
// which canonical names the kind compiles to; the template is known now, so the
// message names the template's own layouts the slide can sit on, which are
// what `layout` accepts (go-slide-creator-5fap4).
func layoutsThatCanHost(d diagnostics.Diagnostic, ir *DeckIR, i int, input *deckinput.PresentationInput, analysis *types.TemplateAnalysis) diagnostics.Diagnostic {
	si := &ir.Slides[i]
	kind := string(si.Kind)
	name, _ := si.Body["layout"].(string)
	var fits []string
	if sl := &input.Slides[i]; drawnSlide(sl) || textPageSlide(sl) || coverTextSlide(sl, si.Kind) {
		fits = drawnLayoutNames(analysis, "")
		if len(fits) > drawnFitNamed {
			fits = fits[:drawnFitNamed]
		}
	}
	for _, n := range TemplateLayoutsFor(analysis).ByKind[kind] {
		if len(fits) >= drawnFitNamed*2 {
			break
		}
		if !slices.Contains(fits, n) {
			fits = append(fits, n)
		}
	}
	why := "no template layout has that name"
	if lm := namedLayoutPreferPrimary(analysis, name); lm != nil {
		why = "that layout cannot host the slide"
		if ok, reason := hostableLayout(lm, analysis, SlideKind(kind), &input.Slides[i]); !ok {
			why = reason
			if kind == string(KindImageCase) && strings.Contains(reason, coverWouldCover) {
				// A slot-bound kind (image_case ...) fills the layout's own
				// placeholders: the drawn check would blame the very picture
				// frame it needs (go-slide-creator-i2z5m).
				why = boundKindMissReason(kind, lm, analysis)
			}
		}
	}
	if !strings.Contains(d.Message, "did you mean") {
		d.Message = fmt.Sprintf("layout %q is not used for this %q slide, which keeps its own layout: %s", strings.TrimSpace(name), kind, why)
	}
	if len(fits) > 0 {
		quoted := make([]string, len(fits))
		for j, f := range fits {
			quoted[j] = strconv.Quote(f)
		}
		d.Message += "; template layouts it can sit on: " + strings.Join(quoted, ", ")
		d.Fix = &diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": d.Path, "allowed": fits}}
	}
	return d
}

// templateLayoutNamed returns the one template layout whose id or display
// name is name (case and spacing aside), or nil when none or several are.
func templateLayoutNamed(analysis *types.TemplateAnalysis, name string) *types.LayoutMetadata {
	want := strings.ToLower(strings.Join(strings.Fields(name), " "))
	var found *types.LayoutMetadata
	for i := range analysis.Layouts {
		lm := &analysis.Layouts[i]
		if layoutAnswersTo(lm, want) {
			return lm
		}
		if strings.ToLower(strings.Join(strings.Fields(lm.Name), " ")) == want {
			if found != nil {
				return nil
			}
			found = lm
		}
	}
	return found
}

// secondaryFamilyTest admits the layouts of a secondary master that is the
// primary's twin (go-slide-creator-ff73t, -fdjlj): one theme part per master is
// common in designer files, and most chart, table and picture layouts sit on
// such masters. A deck may use one when it would look like the primary's own
// page: the same theme colours and fonts and colour map, and the same solid
// background as the primary's body pages. Another background, an unresolvable
// one or any difference in the theme makes it another family, which would
// alternate the deck between styles. An admitted layout is a variant: it is
// tried after the primary master's layouts.
func secondaryFamilyTest(analysis *types.TemplateAnalysis, onPrimary func(types.LayoutMetadata) bool) func(types.LayoutMetadata) bool {
	// The primary's body-page background: the commonest solid one among its
	// layouts that carry a title and a body.
	counts := map[string]int{}
	var titles []types.BoundingBox
	for _, lm := range analysis.Layouts {
		if onPrimary(lm) && !lm.BackgroundUnknown && lm.BackgroundHex != "" {
			if s := shapeOf(&lm); s.title == 1 && len(s.bodies) > 0 {
				counts[strings.ToUpper(lm.BackgroundHex)]++
				if b, ok := titleBounds(&lm); ok {
					titles = append(titles, b)
				}
			}
		}
	}
	primaryBG, best := "", 0
	for hex, n := range counts {
		if n > best || (n == best && hex < primaryBG) {
			primaryBG, best = hex, n
		}
	}
	return func(lm types.LayoutMetadata) bool {
		if primaryBG == "" || lm.MasterPath == "" || lm.BackgroundUnknown ||
			!strings.EqualFold(lm.BackgroundHex, primaryBG) || !sameTheme(lm.Theme, analysis.Theme) {
			return false
		}
		// The title box is the proxy for the master's artwork, which the
		// analysis does not carry: a twin master puts the title where the
		// primary's body pages do (a different master draws a header band or
		// a side panel the title is set on).
		b, ok := titleBounds(&lm)
		return ok && slices.ContainsFunc(titles, func(t types.BoundingBox) bool {
			return absEMU(b.X-t.X) <= titleBoxToleranceEMU && absEMU(b.Y-t.Y) <= titleBoxToleranceEMU &&
				absEMU(b.Width-t.Width) <= titleBoxToleranceEMU && absEMU(b.Height-t.Height) <= titleBoxToleranceEMU
		})
	}
}

// titleBoxToleranceEMU is how far a secondary master's title box may sit from
// the primary's (4pt).
const titleBoxToleranceEMU = 4 * 12700

func absEMU(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// titleBounds is the frame of a layout's title placeholder.
func titleBounds(lm *types.LayoutMetadata) (types.BoundingBox, bool) {
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderTitle || ph.Role == types.PlaceholderRoleTitle {
			return ph.Bounds, ph.Bounds.Width > 0 && ph.Bounds.Height > 0
		}
	}
	return types.BoundingBox{}, false
}

// sameTheme reports whether two themes carry the same colours, fonts and
// colour map.
func sameTheme(a, b types.ThemeInfo) bool {
	return a.TitleFont == b.TitleFont && a.BodyFont == b.BodyFont && slices.Equal(a.Colors, b.Colors) &&
		(len(a.ColorMap) == 0 && len(b.ColorMap) == 0 || maps.Equal(a.ColorMap, b.ColorMap))
}

// headerPairs reads a layout's bodies as columns of a heading placeholder over a
// text placeholder: every column (bodies sharing a left edge, within 4pt) has
// exactly two bodies, the upper one at most 40% as tall as the lower. It
// returns the (heading, text) pair of each column from the left, or nil.
func headerPairs(bodies []types.PlaceholderInfo) [][2]types.PlaceholderInfo {
	if len(bodies) < 4 || len(bodies)%2 != 0 {
		return nil
	}
	sorted := slices.Clone(bodies)
	sort.SliceStable(sorted, func(a, b int) bool {
		if d := sorted[a].Bounds.X - sorted[b].Bounds.X; absEMU(d) > titleBoxToleranceEMU {
			return d < 0
		}
		return sorted[a].Bounds.Y < sorted[b].Bounds.Y
	})
	var pairs [][2]types.PlaceholderInfo
	for i := 0; i < len(sorted); i += 2 {
		head, text := sorted[i], sorted[i+1]
		if absEMU(head.Bounds.X-text.Bounds.X) > titleBoxToleranceEMU || head.Bounds.Y >= text.Bounds.Y ||
			float64(head.Bounds.Height) > 0.4*float64(text.Bounds.Height) || text.Bounds.Height <= 0 {
			return nil
		}
		if i > 0 && absEMU(head.Bounds.X-pairs[len(pairs)-1][0].Bounds.X) <= titleBoxToleranceEMU {
			return nil // three bodies in one column: not a pair
		}
		pairs = append(pairs, [2]types.PlaceholderInfo{head, text})
	}
	return pairs
}

// bodyUnderSideArtwork reports a layout whose body or content placeholder is
// crossed by narrow side artwork (types.SideArtworkOverlaps).
func bodyUnderSideArtwork(lm *types.LayoutMetadata, slideWidth int64) bool {
	if slideWidth <= 0 {
		slideWidth = 12192000
	}
	for i := range lm.Placeholders {
		ph := &lm.Placeholders[i]
		if ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent {
			continue
		}
		for _, decor := range lm.DecorRegions {
			if types.SideArtworkOverlaps(ph.Bounds, decor, slideWidth) {
				return true
			}
		}
	}
	return false
}

// withBandBottom tells each derived layout where the generator cuts its
// content frames on a slide with a takeaway band or source line, so the text
// is measured against the frame it will have (go-slide-creator-4hh6d).
func withBandBottom(analysis *types.TemplateAnalysis, cat slides.KindLayouts) {
	byID := map[string]*types.LayoutMetadata{}
	for i := range analysis.Layouts {
		byID[analysis.Layouts[i].ID] = &analysis.Layouts[i]
	}
	for _, list := range cat {
		for i := range list {
			lm := byID[list[i].LayoutID]
			if lm == nil || !list[i].Implicit {
				continue
			}
			list[i].SlideW, list[i].SlideH = analysis.SlideWidth, analysis.SlideHeight
			list[i].BandBottom = func(takeaway string, hasSource bool) (int64, bool) {
				frame := template.ResolveChromeFrameForTakeaway(lm, nil, analysis.SlideWidth, analysis.SlideHeight, takeaway, hasSource)
				return frame.Content.Bottom(), frame.Fits
			}
			if len(lm.RuleRegions) > 0 {
				list[i].RuleCrossesBand = func(takeaway string, hasSource bool) bool {
					frame := template.ResolveChromeFrameForTakeaway(lm, nil, analysis.SlideWidth, analysis.SlideHeight, takeaway, hasSource)
					return frame.Fits && ruleCrosses(lm.RuleRegions, frame.Content.Bottom())
				}
			}
		}
	}
}

// ruleCrosses reports a rule that starts above y and ends below it: drawn
// through the horizontal line a takeaway band or source line starts at.
func ruleCrosses(rules []types.DecorRegion, y int64) bool {
	return slices.ContainsFunc(rules, func(r types.DecorRegion) bool {
		return r.Y < y && r.Y+r.Height > y
	})
}

// hostableLayout is the check a slide's kind needs of a layout it names: the
// cover family is judged by its title frame (coverHostable), every other drawn
// or text slide by the content zone it is drawn in (drawableLayout).
func hostableLayout(lm *types.LayoutMetadata, analysis *types.TemplateAnalysis, kind SlideKind, sl *deckinput.SlideInput) (bool, string) {
	if coverFamily(kind) {
		return coverHostable(lm, sl)
	}
	s := shapeOf(lm)
	if kind == KindTeam {
		// Photos are optional: a picture placeholder the slide has no photo for
		// is left empty (the generator drops it, the layout's art stays).
		s.image = 0
	}
	if s.title == 0 && s.image+s.chart+s.table+s.other+len(s.bodies)+s.badges == 0 && !coverFamily(kind) {
		// An author-named layout of artwork only: the kind draws everything on
		// the slide's safe area (go-slide-creator-5qkqm).
		return true, ""
	}
	if s.title == 0 && len(s.bodies)+s.badges > 0 && (!slideHasTitle(sl) || drawnSlide(sl)) {
		// A slide with no title does not need a title placeholder, and a
		// titled drawn slide carries its title as a headline text box
		// (go-slide-creator-i2z5m).
		s.title = 1
	}
	return drawableShape(lm, analysis, s)
}

// headlineOnBodyLayout reports a drawn slide bound to a layout that has body
// placeholders but no title placeholder: its title is drawn as a headline text
// box above the exhibit, which is placed below it (go-slide-creator-i2z5m).
func headlineOnBodyLayout(lm *types.LayoutMetadata, sl *deckinput.SlideInput) bool {
	return titlePlaceholder(lm) == nil && drawnSlide(sl) && len(shapeOf(lm).bodies) > 0
}

// slideHasTitle reports a compiled slide that carries a title.
func slideHasTitle(sl *deckinput.SlideInput) bool {
	if sl == nil {
		return true
	}
	for _, c := range sl.Content {
		if c.PlaceholderID == "title" && c.TextValue != nil && strings.TrimSpace(*c.TextValue) != "" {
			return true
		}
	}
	return false
}
