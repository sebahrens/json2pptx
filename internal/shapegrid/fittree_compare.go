package shapegrid

import (
	"math"
	"sort"
	"strings"
)

// fitTypeStats are the text a resolved tree sets: the character-weighted
// median and the least rendered size, in points, over every shape's runs.
type fitTypeStats struct {
	median, least float64
}

// treeTypeStats reads the sizes of the text of every cell of the tree (a cell
// that hosts a nested grid counts through that grid). Text it cannot read is
// skipped; a tree with no text has median 0.
func treeTypeStats(n *FitNode) fitTypeStats {
	type sized struct {
		pt    float64
		chars int
	}
	var all []sized
	var walk func(n *FitNode)
	walk = func(n *FitNode) {
		for i, c := range n.Res.Cells {
			if _, nested := n.Children[i]; nested || c.Layer || c.Kind != CellKindShape || c.ShapeSpec == nil || !hasNonEmptyText(c.ShapeSpec.Text) {
				continue
			}
			tb, err := ResolveTextInput(c.ShapeSpec.Text)
			if err != nil || tb == nil {
				continue
			}
			for _, p := range tb.Paragraphs {
				for _, r := range p.Runs {
					if k := len([]rune(strings.TrimSpace(r.Text))); k > 0 && r.FontSize > 0 {
						all = append(all, sized{float64(r.FontSize) / 100, k})
					}
				}
			}
		}
		for _, i := range sortedChildKeys(n.Children) {
			walk(n.Children[i])
		}
	}
	walk(n)
	if len(all) == 0 {
		return fitTypeStats{}
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].pt < all[j].pt })
	total := 0
	for _, s := range all {
		total += s.chars
	}
	st := fitTypeStats{least: all[0].pt}
	acc := 0
	for _, s := range all {
		acc += s.chars
		if 2*acc >= total {
			st.median = s.pt
			break
		}
	}
	return st
}

// FitBeatsLegacy reports whether the fitted tree is at least as good as legacy,
// the same grid resolved by the per-grid mechanisms (compose, zoom, per-cell
// growth) with the fit pass off, in a zone of the given height. The pass owns
// a slide only where it sets larger body type than the per-grid mechanisms did
// without leaving more of the zone empty, or fills the zone as well at the same
// type; where it would set smaller type, or leave the slide emptier, the
// legacy result stands.
func FitBeatsLegacy(fit, legacy *FitNode, zoneCY int64) bool {
	if fit == nil || fit.Res == nil {
		return false
	}
	if legacy == nil || legacy.Res == nil || zoneCY <= 0 {
		return true
	}
	// No cell may be left tighter than the per-grid result left it: text that
	// the writer would have to shrink below the readable floor is refused.
	if !sameShape(legacy, fit) {
		return false
	}
	if ok, _ := checkFit(legacy, fit, 1); !ok {
		return false
	}
	// And no text may be set smaller than the per-grid mechanisms set it.
	smaller, larger := compareCellSizes(legacy, fit)
	if smaller || !larger {
		// The pass earns a slide by setting some text larger; geometry alone
		// is padding, and boxes a point shorter only squeeze the text.
		return false
	}
	fs, ls := treeTypeStats(fit), treeTypeStats(legacy)
	if fs.median < ls.median-0.01 || fs.least < math.Min(ls.least, 12)-0.01 {
		return false
	}
	if panelBlocksShrink(legacy, fit) && fs.median < 1.15*ls.median {
		// Hugged panels that end up shorter than the per-grid result left
		// them are a smaller block, however much of the zone the whole tree
		// still spans (a tall track row can hold the extent up).
		return false
	}
	return fillHoldsOrTypeGrows(fit, legacy, zoneCY, fs, ls)
}

// fitPanelShrinkTolerance is the share of the painted text panels' total
// height the fit may take away relative to the per-grid result.
const fitPanelShrinkTolerance = 0.9

// panelBlocksHeight sums the heights of the painted text panels of the tree.
func panelBlocksHeight(n *FitNode) int64 {
	var sum int64
	for i, c := range n.Res.Cells {
		if _, nested := n.Children[i]; nested || c.Layer || c.Kind != CellKindShape || c.ShapeSpec == nil {
			continue
		}
		if isPaintedFill(c.ShapeSpec.Fill) && hasNonEmptyText(c.ShapeSpec.Text) {
			sum += c.CellBounds.CY
		}
	}
	for _, i := range sortedChildKeys(n.Children) {
		sum += panelBlocksHeight(n.Children[i])
	}
	return sum
}

// panelBlocksShrink reports whether the fit's painted text panels are
// together shorter than fitPanelShrinkTolerance of the per-grid result's.
func panelBlocksShrink(legacy, fit *FitNode) bool {
	l := panelBlocksHeight(legacy)
	return l > 0 && float64(panelBlocksHeight(fit)) < fitPanelShrinkTolerance*float64(l)
}

// compareCellSizes reports whether the fit sets any cell's text smaller than
// legacy did (including splitting peers legacy kept at one size, or an off-scale
// size) and whether it sets any cell's text larger.
func compareCellSizes(legacy, fit *FitNode) (smaller, larger bool) {
	// Peers the per-grid mechanisms set at one size stay at one size.
	seen := map[float64]float64{}
	walkFit(legacy, fit, func(l, f ResolvedCell) {
		if l.ShapeSpec == nil || f.ShapeSpec == nil {
			return // cellMaxPt is 0 for both: nothing to compare
		}
		lm, fm := cellMaxPt(l), cellMaxPt(f)
		if lm > 0 {
			if prev, ok := seen[lm]; ok && math.Abs(prev-fm) > 0.01 {
				smaller = true
			}
			seen[lm] = fm
		}
		if fm > lm+0.01 {
			larger = true
		}
		if fm < lm-0.01 {
			smaller = true
		}
		// A size off the whole points is a shrink, not a step of the type
		// scale: the writer would read it as a squeezed larger size.
		if fm != math.Round(fm) && lm == math.Round(lm) {
			smaller = true
		}
	})
	return smaller, larger
}

// fillHoldsOrTypeGrows reports whether the fitted tree fills the zone about as
// well as legacy, or sets the median type at least 15% larger.
func fillHoldsOrTypeGrows(fit, legacy *FitNode, zoneCY int64, fs, ls fitTypeStats) bool {
	fillOf := func(n *FitNode) float64 {
		top, bottom, ok := treeExtent(n)
		if !ok {
			return 0
		}
		return float64(bottom-top) / float64(zoneCY)
	}
	ff, lf := fillOf(fit), fillOf(legacy)
	return ff >= lf-0.03 || fs.median >= 1.15*ls.median
}

// cellMaxPt is the largest run size of the cell's shape text (0 when none).
func cellMaxPt(c ResolvedCell) float64 {
	if c.ShapeSpec == nil || !hasNonEmptyText(c.ShapeSpec.Text) {
		return 0
	}
	tb, err := ResolveTextInput(c.ShapeSpec.Text)
	if err != nil || tb == nil {
		return 0
	}
	best := 0.0
	for _, p := range tb.Paragraphs {
		for _, r := range p.Runs {
			best = math.Max(best, float64(r.FontSize)/100)
		}
	}
	return best
}
