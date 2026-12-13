package semantic

import (
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Box-signature bindings (go-slide-creator-5ncpx).
//
// Most content-bearing layouts of a designer template are neither a plain
// Title + Content nor tagged by name: a title with a lead line over a text
// column beside a picture, a picture with a heading and a caption under it,
// a photo cards row with a name, a role and a bio per card, a photo with one
// statement. Their placeholders still say what they hold, by count, kind and
// position. The bindings below read that signature, so a kind lands on a
// native layout whose boxes fit it, with the template's own type sizes for
// each field, instead of a drawn picture on Title Only.

// minLeadChars is the smallest text capacity a placeholder has to be read as a
// line of words: a badge or a page number placeholder holds a character or two.
const minLeadChars = 15

// leadShare is how small a lead placeholder must be, against the main text
// placeholder, to be read as the line that introduces it.
const leadShare = 0.35

// implicitSignatureBindings derives the kind bindings a layout earns from its
// box signature alone, beyond the tagged ones.
func implicitSignatureBindings(lm *types.LayoutMetadata, s implicitShape) []kindBinding {
	base := slides.KindLayout{
		LayoutID: lm.ID, Slots: map[string]int{"title": 0}, Names: []string{lm.ID, lm.Name},
		Variant: variantName(lm.Name), Implicit: true,
	}
	images := imagePlaceholders(lm)
	cards, _ := cardBodies(images, s.bodies)
	var out []kindBinding
	switch {
	case s.chart+s.table == 0 && len(images) == 1 && len(s.bodies) == 2:
		if lead, main, ok := leadAndMain(s.bodies); ok {
			l := taggedKindLayout(base, [][2]any{{"heading", lead}, {"body", main}, {"image", images[0]}})
			l.Required = []string{"heading"}
			out = append(out, kindBinding{"image_case", l})
		}
	case s.chart+s.table == 0 && len(images) >= 2 && len(images) <= 8 && len(cards) > len(images) && !hasTag(lm, "icon-grid"):
		out = append(out, cardBindings(base, images, cards)...)
	}
	return append(out, textSignatureBindings(lm, base, s)...)
}

// untitledSignatureBindings are the bindings of a layout with no title
// placeholder: one picture and one statement. One picture and one text with no
// title is no evidence of a statement page (a text column beside a picture, a
// divider with a thumbnail, a phone mockup all have that shape), so the layout
// binds only on positive evidence (go-slide-creator-uvtfi): its name says
// statement, or the text is set in large type over the picture.
func untitledSignatureBindings(lm *types.LayoutMetadata, s implicitShape) []kindBinding {
	images := imagePlaceholders(lm)
	if s.chart+s.table != 0 || len(images) != 1 || len(s.bodies) != 1 || s.bodies[0].MaxChars < minLeadChars {
		return nil
	}
	if !statementEvidence(lm, images[0], s.bodies[0]) {
		return nil
	}
	base := slides.KindLayout{
		LayoutID: lm.ID, Slots: map[string]int{"title": 0}, Names: []string{lm.ID, lm.Name},
		Variant: variantName(lm.Name), Implicit: true,
	}
	l := taggedKindLayout(base, [][2]any{{"statement", s.bodies[0]}, {"image", images[0]}})
	delete(l.Slots, "title")
	l.Required = []string{"image"}
	return []kindBinding{{"big_statement", l}}
}

// statementTypeSize is the smallest type (1/100 pt) a text set over a picture
// has to read as the one statement of the page and not as a caption.
const statementTypeSize = 3600

// statementEvidence reports whether a picture and one text with no title make a
// statement page. The layout's type, tags and roles decide, never its name's
// language: a divider, a closing page or a device mockup is not one whatever it
// is called; a statement tag is, and so is a text in large type laid over the
// picture around its middle, which a column beside the picture is not.
func statementEvidence(lm *types.LayoutMetadata, pic, text types.PlaceholderInfo) bool {
	if lm.SlideLayoutType == "secHead" || hasTag(lm, "section-header") || hasTag(lm, "mockup") || hasTag(lm, "closing") || hasTag(lm, "title-slide") {
		return false
	}
	if hasTag(lm, "statement") {
		return true
	}
	return text.FontSize >= statementTypeSize && textOverPicture(pic, text)
}

// textOverPicture reports a text frame laid within the picture's frame with its
// centre in the picture's middle half, across and down.
func textOverPicture(pic, text types.PlaceholderInfo) bool {
	p, t := pic.Bounds, text.Bounds
	if p.Width <= 0 || p.Height <= 0 || t.Width <= 0 || t.Height <= 0 {
		return false
	}
	tol := int64(titleBoxToleranceEMU)
	if t.X < p.X-tol || t.Y < p.Y-tol || t.X+t.Width > p.X+p.Width+tol || t.Y+t.Height > p.Y+p.Height+tol {
		return false
	}
	cx, cy := t.X+t.Width/2-p.X, t.Y+t.Height/2-p.Y
	return cx >= p.Width/4 && cx <= p.Width*3/4 && cy >= p.Height/4 && cy <= p.Height*3/4
}

// introShare is how much of the cards' width a text strip above them must span
// to be read as the line that introduces them.
const introShare = 0.6

// cardBodies are the texts that belong to the cards of a picture layout: the
// bodies less one strip that sits above every picture and spans most of their
// width (a subtitle line under the title). The strip has no field in a team or
// a picture grid; unfilled, the generator drops it (go-slide-creator-5ncpx).
func cardBodies(images, bodies []types.PlaceholderInfo) ([]types.PlaceholderInfo, bool) {
	if len(images) == 0 {
		return bodies, false
	}
	top, left, right := images[0].Bounds.Y, images[0].Bounds.X, images[0].Bounds.X+images[0].Bounds.Width
	for _, im := range images[1:] {
		top, left, right = min(top, im.Bounds.Y), min(left, im.Bounds.X), max(right, im.Bounds.X+im.Bounds.Width)
	}
	for i, b := range bodies {
		if b.Bounds.Y+b.Bounds.Height <= top+titleBoxToleranceEMU && float64(b.Bounds.Width) >= introShare*float64(right-left) {
			return slices.Concat(bodies[:i:i], bodies[i+1:]), true
		}
	}
	return bodies, false
}

// alignCards puts the pictures in reading order and gives each the one text
// nearest to it; nil cards when a picture does not get exactly one, which is a
// layout whose texts do not belong to its pictures one for one.
func alignCards(images, bodies []types.PlaceholderInfo) ([]types.PlaceholderInfo, []types.PlaceholderInfo) {
	if len(images) < 2 || len(images) != len(bodies) {
		return images, nil
	}
	sorted, groups := groupByImage(images, bodies)
	if groups == nil {
		return images, nil
	}
	cards := make([]types.PlaceholderInfo, len(groups))
	for i, g := range groups {
		cards[i] = g[0]
	}
	return sorted, cards
}

// withoutMinorLine is the bodies less one small strip beside a main text: a
// heading line the slide has no field for.
func withoutMinorLine(bodies []types.PlaceholderInfo) []types.PlaceholderInfo {
	if len(bodies) != 2 {
		return bodies
	}
	a, b := bodies[0], bodies[1]
	if phArea(a) < phArea(b) {
		a, b = b, a
	}
	if phArea(b) > minorBodyShare*phArea(a) {
		return bodies
	}
	return []types.PlaceholderInfo{a}
}

// leadAndMain reads two bodies as a short lead line and the text it introduces:
// the smaller is at most leadShare of the larger and holds a line of words.
func leadAndMain(bodies []types.PlaceholderInfo) (lead, main types.PlaceholderInfo, ok bool) {
	a, b := bodies[0], bodies[1]
	if phArea(a) > phArea(b) {
		a, b = b, a
	}
	if phArea(b) <= 0 || phArea(a) > leadShare*phArea(b) || a.MaxChars < minLeadChars || b.MaxChars < minLeadChars {
		return lead, main, false
	}
	return a, b, true
}

// cardBindings reads a layout of n pictures and k texts per picture (a name
// and a bio, or a name, a role and a bio under each photo) as a team or a
// picture grid, each field in its own placeholder with the template's own
// type size. Texts that group unevenly around the pictures, or that are not
// two or three per picture, bind nothing.
func cardBindings(base slides.KindLayout, images, bodies []types.PlaceholderInfo) []kindBinding {
	k := len(bodies) / len(images)
	if len(bodies)%len(images) != 0 || k < 2 || k > 3 {
		return nil
	}
	images, groups := groupByImage(images, bodies)
	if groups == nil || !headingLeadsCards(groups) {
		return nil
	}
	var team, grid [][2]any
	for i, g := range groups {
		n := strconv.Itoa(i + 1)
		team = append(team, [2]any{"member_" + n + ".photo", images[i]})
		grid = append(grid, [2]any{"item_" + n + ".image", images[i]})
		switch k {
		case 2:
			team = append(team, [2]any{"member_" + n + ".name", g[0]}, [2]any{"member_" + n + ".bio", g[1]})
			grid = append(grid, [2]any{"item_" + n + ".heading", g[0]}, [2]any{"item_" + n + ".body", g[1]})
		case 3:
			team = append(team, [2]any{"member_" + n + ".name", g[0]}, [2]any{"member_" + n + ".role", g[1]}, [2]any{"member_" + n + ".bio", g[2]})
		}
	}
	out := []kindBinding{{"team", taggedKindLayout(base, team)}}
	if grid != nil {
		out = append(out, kindBinding{"photo_grid", taggedKindLayout(base, grid)})
	}
	return out
}

// headingLeadsCards reports whether the first text of every card, which takes
// the heading or the name, is set at least as large as the others: a 12pt
// caption strip over a 14pt text would show the name smaller than its body, an
// inverted hierarchy the drawn card does not have (go-slide-creator-25ib7). A
// size the file does not give is not held against the layout.
func headingLeadsCards(groups [][]types.PlaceholderInfo) bool {
	for _, g := range groups {
		for _, rest := range g[1:] {
			if g[0].FontSize > 0 && rest.FontSize > g[0].FontSize {
				return false
			}
		}
	}
	return true
}

// groupByImage assigns each text placeholder to the picture whose centre is
// nearest and returns the pictures in reading order with each one's texts from
// the top, or nil groups when a picture does not get the same number as the
// others.
func groupByImage(images, bodies []types.PlaceholderInfo) ([]types.PlaceholderInfo, [][]types.PlaceholderInfo) {
	order := make([]int, len(images))
	for i := range order {
		order[i] = i
	}
	// Pictures in reading order: rows from the top, left to right in a row.
	sort.SliceStable(order, func(a, b int) bool {
		ia, ib := images[order[a]], images[order[b]]
		if absEMU(ia.Bounds.Y-ib.Bounds.Y) > titleBoxToleranceEMU {
			return ia.Bounds.Y < ib.Bounds.Y
		}
		return ia.Bounds.X < ib.Bounds.X
	})
	groups := make([][]types.PlaceholderInfo, len(images))
	for _, body := range bodies {
		best, bestDist := -1, math.MaxFloat64
		for pos, idx := range order {
			if d := centreDistance(images[idx], body); d < bestDist {
				best, bestDist = pos, d
			}
		}
		groups[best] = append(groups[best], body)
	}
	for _, g := range groups {
		if len(g) != len(bodies)/len(images) {
			return nil, nil
		}
		sort.SliceStable(g, func(a, b int) bool {
			if absEMU(g[a].Bounds.Y-g[b].Bounds.Y) > titleBoxToleranceEMU {
				return g[a].Bounds.Y < g[b].Bounds.Y
			}
			return g[a].Bounds.X < g[b].Bounds.X
		})
	}
	sorted := make([]types.PlaceholderInfo, len(images))
	for pos, idx := range order {
		sorted[pos] = images[idx]
	}
	return sorted, groups
}

func centreDistance(a, b types.PlaceholderInfo) float64 {
	dx := float64(a.Bounds.X+a.Bounds.Width/2) - float64(b.Bounds.X+b.Bounds.Width/2)
	dy := float64(a.Bounds.Y+a.Bounds.Height/2) - float64(b.Bounds.Y+b.Bounds.Height/2)
	return math.Hypot(dx, dy)
}

// fieldwiseCards reports a team or picture-grid binding whose every field has
// its own placeholder: the template's type sizes give it the hierarchy a
// single text box per person lacks (go-slide-creator-fdjlj), so it binds
// without a hint.
func fieldwiseCards(kind string, l slides.KindLayout) bool {
	if kind != "team" && kind != "photo_grid" {
		return false
	}
	for slot := range l.Slots {
		if strings.HasSuffix(slot, ".name") || strings.HasSuffix(slot, ".heading") {
			return true
		}
	}
	return false
}
