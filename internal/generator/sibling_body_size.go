package generator

import (
	"strconv"
	"strings"
)

// siblingBodyKey identifies body boxes that are peers: the same frame, drawn
// for the same size, holding text at the same list level.
type siblingBodyKey struct {
	cx, cy int64
	source int
	level  int
}

// equalizeSiblingBodySizes settles populated body boxes of one slide that share
// a frame and a template size on the smallest size any of them holds the text
// at (go-slide-creator-0iw1z). Each box is raised on its own text, so five
// columns of one layout came out at 18, 18, 20, 20 and 20pt: peers read at the
// size of the box that is fullest. Only boxes written at one plain size are
// touched; a box the fit shrank, one with its own size, or one with a lead
// paragraph keeps what it has.
func equalizeSiblingBodySizes(slide *slideXML, content []ContentItem, layoutID string) {
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	resolver := newPlaceholderResolver(shapes, layoutID)
	groups := map[siblingBodyKey][]int{}
	sizes := map[int]int{}
	inherited := map[int]bool{}
	for _, item := range content {
		idx, _, found := resolver.ResolveWithFallback(item.PlaceholderID)
		if !found || sizes[idx] != 0 || !shouldNormalizeBodyTypography(&shapes[idx], item) {
			continue
		}
		key, size, ok := siblingBodyKeyOf(&shapes[idx])
		if !ok {
			if key, size, ok = inheritedBodyKeyOf(&shapes[idx]); !ok {
				continue
			}
			inherited[idx] = true
		}
		sizes[idx] = size
		groups[key] = append(groups[key], idx)
	}
	for _, members := range groups {
		smallest := sizes[members[0]]
		for _, idx := range members {
			smallest = min(smallest, sizes[idx])
		}
		for _, idx := range members {
			switch {
			case sizes[idx] == smallest:
			case inherited[idx]:
				applyFontSizeOverride(&shapes[idx], smallest)
			default:
				setPlainRunSizes(&shapes[idx], smallest)
			}
		}
	}
}

// siblingBodyKeyOf is the peer key and the one plain run size of a populated
// body box; ok is false for a box that has none.
func siblingBodyKeyOf(shape *shapeXML) (key siblingBodyKey, size int, ok bool) {
	tb := shape.TextBody
	if tb == nil || tb.BodyProperties == nil || len(tb.Paragraphs) == 0 || strings.Contains(tb.BodyProperties.Inner, "fontScale") {
		return key, 0, false
	}
	cx, cy := getShapeDimensions(shape)
	if cx <= 0 || cy <= 0 {
		return key, 0, false
	}
	level := 0
	for i, p := range tb.Paragraphs {
		l := 0
		if p.Properties != nil && p.Properties.Level != nil {
			l = *p.Properties.Level
		}
		if i == 0 {
			level = l
		}
		for _, r := range p.Runs {
			if r.RunProperties == nil || r.RunProperties.FontSize == "" {
				return key, 0, false
			}
			v, err := strconv.Atoi(r.RunProperties.FontSize)
			if err != nil || v <= 0 || (size != 0 && v != size) {
				return key, 0, false
			}
			size = v
		}
	}
	if size == 0 {
		return key, 0, false
	}
	return siblingBodyKey{cx: cx, cy: cy, source: shape.bodySourceHPt, level: level}, size, true
}

// setPlainRunSizes writes one size on every run of a box whose runs share one.
func setPlainRunSizes(shape *shapeXML, hpt int) {
	size := strconv.Itoa(hpt)
	for i := range shape.TextBody.Paragraphs {
		runs := shape.TextBody.Paragraphs[i].Runs
		for j := range runs {
			runs[j].RunProperties.FontSize = size
		}
	}
}
