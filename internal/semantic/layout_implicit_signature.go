package semantic

import (
	"math"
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
	var out []kindBinding
	switch {
	case s.chart+s.table == 0 && len(images) == 1 && len(s.bodies) == 2:
		if lead, main, ok := leadAndMain(s.bodies); ok {
			l := taggedKindLayout(base, [][2]any{{"heading", lead}, {"body", main}, {"image", images[0]}})
			l.Required = []string{"heading"}
			out = append(out, kindBinding{"image_case", l})
		}
	case s.chart+s.table == 0 && len(images) >= 2 && len(images) <= 8 && len(s.bodies) > len(images) && !hasTag(lm, "icon-grid"):
		out = append(out, cardBindings(base, images, s.bodies)...)
	}
	return out
}

// untitledSignatureBindings are the bindings of a layout with no title
// placeholder: one picture and one statement.
func untitledSignatureBindings(lm *types.LayoutMetadata, s implicitShape) []kindBinding {
	images := imagePlaceholders(lm)
	if s.chart+s.table != 0 || len(images) != 1 || len(s.bodies) != 1 || s.bodies[0].MaxChars < minLeadChars {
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
	if groups == nil {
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
