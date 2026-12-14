package layoutlabel

import (
	"fmt"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Measurement names a layout without anyone looking at it. Two unlabelled
// layouts can still collide: "light ground, title + body" says nothing about a
// page whose body sits left and one whose body runs full width. Cue adds the
// slot positions to a colliding description, so the engine separates what it
// can; only layouts that still collide with a structurally different sibling
// are worth asking an agent about (Ambiguous).

const (
	defaultSlideW = 12192000.0
	defaultSlideH = 6858000.0
	// cueGrid is the grid (cells per slide side) that slot positions are
	// compared on: two layouts closer than a cell apart are the same design.
	cueGrid = 12
)

func slideSize(lm *types.LayoutMetadata) (w, h float64) {
	w, h = defaultSlideW, defaultSlideH
	if lm.SlideWidth > 0 && lm.SlideHeight > 0 {
		w, h = float64(lm.SlideWidth), float64(lm.SlideHeight)
	}
	return w, h
}

// slots are the placeholders a slide fills, in reading order.
func slots(lm *types.LayoutMetadata) []types.PlaceholderInfo {
	var out []types.PlaceholderInfo
	for _, ph := range lm.Placeholders {
		if ph.Type == types.PlaceholderOther || types.IsAutoFilledPlaceholder(ph.ID) || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
			continue
		}
		out = append(out, ph)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Bounds.Y != out[j].Bounds.Y {
			return out[i].Bounds.Y < out[j].Bounds.Y
		}
		return out[i].Bounds.X < out[j].Bounds.X
	})
	return out
}

func isBodySlot(t types.PlaceholderType) bool {
	return t == types.PlaceholderBody || t == types.PlaceholderContent
}

// Cue says where the slots of a layout sit when that differs from the usual
// page (title across the top, one body below it): "title left", "body right",
// "2 bodies side by side". It is empty for the usual page.
func Cue(lm *types.LayoutMetadata) string {
	sw, sh := slideSize(lm)
	var parts []string
	var bodies []types.PlaceholderInfo
	for _, ph := range slots(lm) {
		switch {
		case ph.Type == types.PlaceholderTitle && len(parts) == 0:
			if w := titleCue(ph.Bounds, sw, sh); w != "" {
				parts = append(parts, w)
			}
		case isBodySlot(ph.Type):
			bodies = append(bodies, ph)
		}
	}
	if w := bodiesCue(bodies, sw, sh); w != "" {
		parts = append(parts, w)
	}
	return strings.Join(parts, ", ")
}

func titleCue(b types.BoundingBox, sw, sh float64) string {
	cx, cy := (float64(b.X)+float64(b.Width)/2)/sw, (float64(b.Y)+float64(b.Height)/2)/sh
	narrow := float64(b.Width)/sw < 0.6
	switch {
	case cy > 0.55:
		return "title low"
	case cy > 0.3:
		return "title middle"
	case narrow && cx < 0.4:
		return "title left"
	case narrow && cx > 0.6:
		return "title right"
	}
	return ""
}

func bodiesCue(bodies []types.PlaceholderInfo, sw, sh float64) string {
	switch len(bodies) {
	case 0:
		return ""
	case 1:
		b := bodies[0].Bounds
		cx := (float64(b.X) + float64(b.Width)/2) / sw
		switch {
		case float64(b.Width)/sw < 0.6 && cx < 0.5:
			return "body left"
		case float64(b.Width)/sw < 0.6:
			return "body right"
		case float64(b.Height)/sh < 0.3:
			return "body strip"
		}
		return ""
	}
	first, last := bodies[0].Bounds, bodies[len(bodies)-1].Bounds
	rowGap := float64(last.Y-first.Y) / sh
	switch {
	case len(bodies) > 2:
		return "bodies in a grid"
	case rowGap > 0.2:
		return "bodies stacked"
	}
	return "bodies side by side"
}

// geometryKey is the placement of every slot on a coarse grid: two layouts with
// the same key are twins, and either serves for the same role.
func geometryKey(lm *types.LayoutMetadata) string {
	sw, sh := slideSize(lm)
	cell := func(v int64, side float64) int { return int(float64(v) / side * cueGrid) }
	var parts []string
	for _, ph := range slots(lm) {
		b := ph.Bounds
		parts = append(parts, fmt.Sprintf("%s@%d,%d,%d,%d", ph.Type, cell(b.X, sw), cell(b.Y, sh), cell(b.Width, sw), cell(b.Height, sh)))
	}
	return strings.Join(parts, "|")
}

// measuredTexts is the measured description of every unlabelled layout without
// an agent's description, keyed by layout id. Layouts whose description is
// shared with another's are told apart by their Cue.
func measuredTexts(layouts []types.LayoutMetadata, repeated map[string]bool) map[string]string {
	texts := map[string]string{}
	count := map[string]int{}
	for i := range layouts {
		lm := &layouts[i]
		if lm.Synthesized || (lm.Hint != nil && lm.Hint.UseSource == SourceVision) {
			continue
		}
		if _, kind := ImproperKind(lm, repeated); kind != "" {
			t := measuredText(lm, kind)
			texts[lm.ID] = t
			count[t]++
		}
	}
	for i := range layouts {
		lm := &layouts[i]
		t, ok := texts[lm.ID]
		if !ok || count[t] < 2 {
			continue
		}
		if cue := Cue(lm); cue != "" {
			texts[lm.ID] = clip(t + ", " + cue)
		}
	}
	return texts
}

// Ambiguous picks, from the unlabelled layouts a deck could route onto, those
// the measured description cannot tell apart from a structurally different
// sibling: the same text after the slot cue, yet different slot geometry. A
// layout with a picture slot is left out (text kinds never route there), and so
// is a twin of one already picked. Everything else is named by measurement and
// asks nothing of the agent.
func Ambiguous(layouts []types.LayoutMetadata, un []Unlabelled) []Unlabelled {
	texts := measuredTexts(layouts, RepeatedNames(layouts))
	groups := map[string][]Unlabelled{}
	var order []string
	for _, u := range un {
		if !u.Primary || u.Facts.PicturePlaceholder {
			continue
		}
		t := texts[u.Layout.ID]
		if _, seen := groups[t]; !seen {
			order = append(order, t)
		}
		groups[t] = append(groups[t], u)
	}
	var out []Unlabelled
	for _, t := range order {
		keys := map[string]bool{}
		var distinct []Unlabelled
		for _, u := range groups[t] {
			if k := geometryKey(u.Layout); !keys[k] {
				keys[k] = true
				distinct = append(distinct, u)
			}
		}
		if len(distinct) > 1 {
			out = append(out, distinct...)
		}
	}
	return out
}
