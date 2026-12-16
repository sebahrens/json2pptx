package shapegrid

import (
	"encoding/json"
	"math"
	"sort"
	"strings"
)

// fitPara is one non-empty paragraph as the fit pass sees it.
type fitPara struct {
	pt     float64 // rendered size (renderedSizePt)
	figure bool    // display figure: scaled continuously, capped at FigureCapPt
	pin    bool    // authored size: never scaled
	bullet bool    // a bulleted paragraph: body text
}

// fitLadderBase are the sizes word text may take besides the sizes already in
// the tree: the caption and body steps of the type scale and the ladders of
// FitParams.
var fitLadderBase = []float64{10, 11, 12, 14, 18, 24, 28}

// Marked figures that are text, not KPIs: a bullet at a sparse step (20 or
// 24pt) grows no further than the 24pt body cap, and a display heading set
// above the 28pt step (32pt) holds its size.
const (
	fitFigureBodyCapPt = 24.0
	fitFigureHoldMinPt = 28.0
	fitFigureHoldMaxPt = 32.0
)

// fitHeadingMaxPt is the largest size word text is scaled to.
const fitHeadingMaxPt = 28.0

// fitHierarchy is the least ratio between a heading and the body text under it.
const fitHierarchy = 1.25

// rewriteFitText walks the non-empty paragraphs of a shape text (string,
// object or paragraphs form) and lets f choose each one's size. It returns the
// text rewritten and whether any size changed; raw itself when none did.
func rewriteFitText(raw json.RawMessage, keepSizes bool, f func(i int, p fitPara) float64) (json.RawMessage, bool) {
	if len(raw) == 0 {
		return raw, false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if strings.TrimSpace(s) == "" {
			return raw, false
		}
		r := renderedSizePt(0, s, keepSizes, false)
		next := f(0, fitPara{pt: r.pt, figure: r.figure})
		if next == r.pt {
			return raw, false
		}
		out, _ := json.Marshal(map[string]any{"content": s, "size": next})
		return out, true
	}
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return raw, false
	}
	if rawParas, ok := obj["paragraphs"]; ok {
		return rewriteFitParagraphs(obj, rawParas, keepSizes, f)
	}
	var size float64
	var content string
	var pin bool
	_ = json.Unmarshal(obj["size"], &size)
	_ = json.Unmarshal(obj["content"], &content)
	_ = json.Unmarshal(obj["pin"], &pin)
	if strings.TrimSpace(content) == "" {
		return raw, false
	}
	r := renderedSizePt(size, content, keepSizes, false)
	next := f(0, fitPara{pt: r.pt, figure: r.figure, pin: pin})
	if next == r.pt {
		return raw, false
	}
	obj["size"], _ = json.Marshal(next)
	out, _ := json.Marshal(obj)
	return out, true
}

func rewriteFitParagraphs(obj map[string]json.RawMessage, rawParas json.RawMessage, keepSizes bool, f func(i int, p fitPara) float64) (json.RawMessage, bool) {
	var defs []map[string]json.RawMessage
	if json.Unmarshal(rawParas, &defs) != nil {
		return nil, false
	}
	changed, idx := false, 0
	for _, d := range defs {
		var size, suffixSize float64
		var content string
		var marked, pin, bullet bool
		_ = json.Unmarshal(d["bullet"], &bullet)
		_ = json.Unmarshal(d["size"], &size)
		_ = json.Unmarshal(d["content"], &content)
		_ = json.Unmarshal(d["figure"], &marked)
		_ = json.Unmarshal(d["pin"], &pin)
		if strings.TrimSpace(content) == "" {
			continue
		}
		r := renderedSizePt(size, content, keepSizes, marked)
		next := f(idx, fitPara{pt: r.pt, figure: r.figure, pin: pin, bullet: bullet})
		idx++
		if next == r.pt {
			continue
		}
		changed = true
		d["size"], _ = json.Marshal(next)
		// A suffix run (a unit beside its figure) keeps its proportion.
		if json.Unmarshal(d["suffix_size"], &suffixSize) == nil && suffixSize > 0 && r.pt > 0 {
			d["suffix_size"], _ = json.Marshal(math.Floor(suffixSize * next / r.pt))
		}
	}
	if !changed {
		return nil, false
	}
	obj["paragraphs"], _ = json.Marshal(defs)
	out, err := json.Marshal(obj)
	return out, err == nil
}

// fitSteppable is steppable for the fit pass: text a pattern marked
// TypeScalePeer takes part in it, at the grid's own mode (a deck pinned to
// "compact" keeps it).
func fitSteppable(spec *ShapeSpec, grid *Grid) bool {
	if spec != nil && spec.TypeScale == TypeScalePeer {
		return len(spec.Text) > 0 && grid.TypeScale != "compact"
	}
	return steppable(spec, grid)
}

// fitSpecs lists the shapes of a cell whose text the pass may scale: its own,
// its composite's and its layers'. Compact text is not read.
func fitSpecs(c Cell, grid *Grid) []*ShapeSpec {
	var out []*ShapeSpec
	for _, spec := range []*ShapeSpec{c.Shape, compositeText(c.Composite)} {
		if fitSteppable(spec, grid) {
			out = append(out, spec)
		}
	}
	for _, l := range c.Layers {
		if fitSteppable(l.Shape, grid) {
			out = append(out, l.Shape)
		}
	}
	return out
}

// fitLevels is what the pass learns about a tree's text before scaling it.
type fitLevels struct {
	words   []float64 // distinct word sizes, ascending
	body    map[float64]bool
	pairs   [][2]float64 // (lower, higher) word sizes sharing a shape
	maxFig  float64      // largest figure
	minBody float64      // smallest body size, 0 when none
	steps   []float64    // FitParams ladders, beside fitLadderBase
}

// collectLevels reads the word and figure sizes of every steppable paragraph of
// the work tree.
func collectLevels(w *fitWork, p FitParams) *fitLevels {
	seen := map[float64]bool{}
	body := map[float64]bool{}
	pairSeen := map[[2]float64]bool{}
	lv := &fitLevels{body: body}
	lv.steps = append(append(lv.steps, p.BodySteps...), p.HeadingSteps...)
	var visit func(w *fitWork)
	visit = func(w *fitWork) {
		gridSet := map[float64]bool{}
		for _, row := range w.grid.Rows {
			for _, c := range row.Cells {
				for _, spec := range fitSpecs(c, w.grid) {
					collectSpecLevels(spec, w.grid.KeepTextSizes, lv, gridSet, p.FigureCapPt)
				}
			}
		}
		noteGridLevels(lv, gridSet, seen, pairSeen)
		for _, i := range sortedKeys(w.kids) {
			visit(w.kids[i])
		}
	}
	visit(w)
	for pt := range seen {
		lv.words = append(lv.words, pt)
	}
	sort.Float64s(lv.words)
	for pair := range pairSeen {
		lv.pairs = append(lv.pairs, pair)
	}
	sort.Slice(lv.pairs, func(i, j int) bool {
		if lv.pairs[i][1] != lv.pairs[j][1] {
			return lv.pairs[i][1] < lv.pairs[j][1]
		}
		return lv.pairs[i][0] < lv.pairs[j][0]
	})
	for pt := range body {
		if lv.minBody == 0 || pt < lv.minBody {
			lv.minBody = pt
		}
	}
	return lv
}

func collectSpecLevels(spec *ShapeSpec, keep bool, lv *fitLevels, gridSet map[float64]bool, figCap float64) {
	rewriteFitText(spec.Text, keep, func(_ int, p fitPara) float64 {
		switch {
		case p.pin:
		case p.figure:
			// A figure already at the cap stays where it is: it does not hold
			// the rest of the tree back.
			if p.pt < figCap {
				lv.maxFig = math.Max(lv.maxFig, p.pt)
			}
		default:
			gridSet[p.pt] = true
		}
		return p.pt
	})
}

// noteGridLevels records the word sizes one grid holds: the lowest is body
// text, and each size sits above the next lower one it shares the grid with
// (the hierarchy rule's pairs; peers of one grid read as one block).
func noteGridLevels(lv *fitLevels, gridSet, seen map[float64]bool, pairSeen map[[2]float64]bool) {
	levels := make([]float64, 0, len(gridSet))
	for pt := range gridSet {
		levels = append(levels, pt)
		seen[pt] = true
	}
	if len(levels) == 0 {
		return
	}
	sort.Float64s(levels)
	lv.body[levels[0]] = true
	for i := 1; i < len(levels); i++ {
		pairSeen[[2]float64{levels[i-1], levels[i]}] = true
	}
}

// fitLadder is the sorted set of sizes word text may take: the base ladder and
// the sizes present in the tree.
func (lv *fitLevels) ladder() []float64 {
	set := map[float64]bool{}
	for _, pt := range fitLadderBase {
		set[pt] = true
	}
	for _, pt := range lv.steps {
		set[pt] = true
	}
	for _, pt := range lv.words {
		set[pt] = true
	}
	out := make([]float64, 0, len(set))
	for pt := range set {
		out = append(out, pt)
	}
	sort.Float64s(out)
	return out
}

func ladderFloor(ladder []float64, v float64) float64 {
	out := ladder[0]
	for _, pt := range ladder {
		if pt <= v+1e-9 {
			out = pt
		}
	}
	return out
}

func ladderCeil(ladder []float64, v float64) float64 {
	for _, pt := range ladder {
		if pt >= v-1e-9 {
			return pt
		}
	}
	return math.Inf(1) // above the ladder: no step clears it
}

// sizeMap is the word size each tree level takes at scale s: the level snapped
// down onto the ladder, never below what it was, body text capped at bodyMax,
// headings at fitHeadingMaxPt, and every heading at least fitHierarchy times
// the text under it in the same shape (as far as it was apart before). ok is
// false when a heading cannot clear its body within its cap.
func (lv *fitLevels) sizeMap(s, bodyMax float64) (map[float64]float64, bool) {
	ladder := lv.ladder()
	out := make(map[float64]float64, len(lv.words))
	for _, l := range lv.words {
		n := l
		if l < fitHeadingMaxPt {
			n = math.Max(l, ladderFloor(ladder, l*s))
		}
		capPt := fitHeadingMaxPt
		if lv.body[l] {
			capPt = math.Max(bodyMax, l)
		}
		for _, pair := range lv.pairs {
			if pair[1] != l {
				continue
			}
			if l/pair[0] < 1.1 {
				continue // one level, a point or so apart
			}
			// A heading keeps the ratio it had over the body that grew (at most
			// fitHierarchy): a body that stays put asks nothing of it.
			if out[pair[0]] <= pair[0] {
				continue
			}
			ratio := fitHierarchy
			if need := ladderCeil(ladder, ratio*out[pair[0]]); n < need && s > 1 {
				n = need
			}
		}
		if n > capPt+1e-9 && n > l {
			if s > 1 {
				return nil, false
			}
			n = l
		}
		out[l] = n
	}
	return out, true
}

// scaleText returns spec with every unpinned paragraph at its size under sizes
// (words) and scale s (figures, capped at figCap). spec itself when nothing
// moves.
func scaleFitText(spec *ShapeSpec, keep bool, sizes map[float64]float64, s, figCap float64) *ShapeSpec {
	text, changed := rewriteFitText(spec.Text, keep, func(_ int, p fitPara) float64 {
		switch {
		case p.pin:
			return p.pt
		case p.figure && p.bullet && p.pt <= fitFigureBodyCapPt:
			return math.Max(p.pt, math.Min(math.Floor(p.pt*s), math.Min(fitFigureBodyCapPt, figCap)))
		case p.figure && !p.bullet && p.pt > fitFigureHoldMinPt && p.pt <= fitFigureHoldMaxPt:
			return p.pt
		case p.figure:
			return math.Max(p.pt, math.Min(math.Floor(p.pt*s), figCap))
		}
		if next, ok := sizes[p.pt]; ok {
			return next
		}
		return p.pt
	})
	if !changed {
		return spec
	}
	out := *spec
	out.Text = text
	return &out
}
