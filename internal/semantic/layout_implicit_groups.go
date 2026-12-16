package semantic

import (
	"slices"
	"sort"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Repeated slot groups on a layout an author names (go-slide-creator-86moj).
//
// A designer's grid layout ("2x2 Grid", "4x2 Grid", "3x1 Grid") is a set of
// heading-over-text groups, one per item; a column layout with an icon over a
// label is one group per step. The list, pillars and process kinds map their
// items onto those groups in the designer's own order. Only a layout the author
// names takes them: a deck's own catalogue keeps the drawn forms.

// maxHeadingShare is the tallest a group's heading frame is against its text
// frame (a heading line over a paragraph box).
const maxHeadingShare = 0.6

// headedGroups reads bodies as heading-over-text groups: in every column (the
// placeholders sharing a left edge) they come in pairs from the top, a heading
// frame over a taller text frame. Unlike headerPairs it takes any number of
// pairs per column, so a 3x1 row stack and a 2x2 or 4x2 grid read as groups.
// The groups are in reading order (row by row, left to right); nil when the bodies are not that regular
// or hold fewer than two groups.
func headedGroups(bodies []types.PlaceholderInfo) [][2]types.PlaceholderInfo {
	if len(bodies) < 4 || len(bodies)%2 != 0 {
		return nil
	}
	var groups [][2]types.PlaceholderInfo
	for _, col := range columnsOf(bodies) {
		if len(col)%2 != 0 {
			return nil
		}
		for i := 0; i < len(col); i += 2 {
			head, text := col[i], col[i+1]
			if head.Bounds.Y >= text.Bounds.Y || text.Bounds.Height <= 0 || !headingOver(head, text) {
				return nil
			}
			groups = append(groups, [2]types.PlaceholderInfo{head, text})
		}
	}
	// Reading order: row by row, left to right (headings within a few points
	// of one line share a row).
	sort.SliceStable(groups, func(a, b int) bool {
		ha, hb := groups[a][0], groups[b][0]
		if d := ha.Bounds.Y - hb.Bounds.Y; absEMU(d) > titleBoxToleranceEMU {
			return d < 0
		}
		return ha.Bounds.X < hb.Bounds.X
	})
	// A grid the designer laid out down its columns (the layout lists a column's
	// groups before the next column's) reads that way: item 2 is under item 1,
	// as the layout's own slot order puts it.
	if byLayout := slices.Clone(groups); len(columnsOf(bodies)) >= 2 {
		pos := func(p types.PlaceholderInfo) int {
			return slices.IndexFunc(bodies, func(b types.PlaceholderInfo) bool { return b.ID == p.ID })
		}
		sort.SliceStable(byLayout, func(a, b int) bool { return pos(byLayout[a][0]) < pos(byLayout[b][0]) })
		if columnMajor(byLayout) {
			return byLayout
		}
	}
	return groups
}

// columnMajor reports whether groups, in order, run down each column before
// moving to the next one to the right: the columns' left edges never step back
// and, within one column, the headings only descend. A grid with one row (or a
// single column) is not column-major: row-major reading is the same there.
func columnMajor(groups [][2]types.PlaceholderInfo) bool {
	if len(groups) < 4 {
		return false
	}
	moved := false
	for i := 1; i < len(groups); i++ {
		prev, cur := groups[i-1][0], groups[i][0]
		switch dx := cur.Bounds.X - prev.Bounds.X; {
		case absEMU(dx) <= titleBoxToleranceEMU:
			if cur.Bounds.Y <= prev.Bounds.Y {
				return false
			}
			moved = true
		case dx > 0:
			if cur.Bounds.Y >= prev.Bounds.Y {
				return false
			}
		default:
			return false
		}
	}
	return moved
}

// headingOver reports whether head is the heading of text: a frame much shorter
// than the text's, or (when both are a line or two tall) set in larger type.
func headingOver(head, text types.PlaceholderInfo) bool {
	if float64(head.Bounds.Height) <= maxHeadingShare*float64(text.Bounds.Height) {
		return true
	}
	return head.FontSize > 0 && text.FontSize > 0 && head.FontSize > text.FontSize
}

// maxProcessSteps and minProcessSteps bound a row of step boxes.
const (
	minProcessSteps = 3
	maxProcessSteps = 8
)

// stepRow reads bodies as a row of step boxes: three to eight side by side on
// one line, left to right. nil when they are not a row.
func stepRow(bodies []types.PlaceholderInfo) []types.PlaceholderInfo {
	if len(bodies) < minProcessSteps || len(bodies) > maxProcessSteps {
		return nil
	}
	row := sortedByXThenY(bodies)
	for i := 1; i < len(row); i++ {
		if absEMU(row[i].Bounds.Y-row[0].Bounds.Y) > titleBoxToleranceEMU || absEMU(row[i].Bounds.X-row[i-1].Bounds.X) <= titleBoxToleranceEMU {
			return nil
		}
	}
	return row
}

// groupBindings is the kind bindings a layout earns for the repeated groups its
// placeholders make: plain_list (and pillars) on heading-over-text groups,
// process on a row of step boxes. The pictures of an icon row stay unfilled:
// the slide does not emit them, so the layout's own art shows.
func groupBindings(s implicitShape, base slides.KindLayout) []kindBinding {
	var out []kindBinding
	groups := headedGroups(s.bodiesInLayoutOrder)
	// An icon grid holds one picture per group: the pillars take them
	// (go-slide-creator-gusih); a list leaves them to the layout's own art.
	pics := groupPictures(s.images, len(groups))
	if len(groups) >= 2 && s.chart+s.table == 0 && (s.image == 0 || pics != nil) {
		var list, pillars [][2]any
		for i, g := range groups {
			n := strconv.Itoa(i + 1)
			list = append(list, [2]any{"item_" + n + ".title", g[0]}, [2]any{"item_" + n + ".body", g[1]})
			pillars = append(pillars, [2]any{"pillar_" + n + ".title", g[0]}, [2]any{"pillar_" + n + ".body", g[1]})
			if pics != nil {
				pillars = append(pillars, [2]any{"pillar_" + n + ".image", pics[i]})
			}
		}
		if s.image == 0 {
			out = append(out, kindBinding{"plain_list", taggedKindLayout(base, list)})
		}
		if headerPairs(s.bodies) == nil && len(groups) >= minPillars {
			out = append(out, kindBinding{"pillars", taggedKindLayout(base, pillars)})
		}
	}
	if row := stepRow(s.bodies); row != nil && s.chart+s.table == 0 {
		var steps [][2]any
		for i, ph := range row {
			steps = append(steps, [2]any{"step_" + strconv.Itoa(i+1) + ".label", ph})
		}
		// One picture per step (an icon over each label) takes the step's image.
		for i, pic := range stepPictures(s.images, len(row)) {
			steps = append(steps, [2]any{"step_" + strconv.Itoa(i+1) + ".image", pic})
		}
		out = append(out, kindBinding{"process", taggedKindLayout(base, steps)})
	}
	return out
}

// groupPictures is the picture placeholders in the groups' reading order (row
// by row, left to right), or nil unless there is exactly one per group.
func groupPictures(images []types.PlaceholderInfo, groups int) []types.PlaceholderInfo {
	if groups < 2 || len(images) != groups {
		return nil
	}
	out := slices.Clone(images)
	sort.SliceStable(out, func(a, b int) bool {
		if d := out[a].Bounds.Y - out[b].Bounds.Y; absEMU(d) > titleBoxToleranceEMU {
			return d < 0
		}
		return out[a].Bounds.X < out[b].Bounds.X
	})
	return out
}

// stepPictures is the picture placeholders left to right, or nil unless there
// is exactly one per step.
func stepPictures(images []types.PlaceholderInfo, steps int) []types.PlaceholderInfo {
	if len(images) != steps {
		return nil
	}
	return sortedByXThenY(images)
}
