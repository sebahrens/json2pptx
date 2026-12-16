package main

import (
	"encoding/json"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// chartTooSmallMarker is how a chart that has no plot at its frame's size says
// so (svggen: "combo plot is too small", "mekko plot is too small").
const chartTooSmallMarker = "plot is too small"

var errSlideNumberRE = regexp.MustCompile(`\bslide (\d+):`)

// topCellPathRE matches the first grid step of a refusal path, the region the
// failing chart sits in.
var topCellPathRE = regexp.MustCompile(`^/slides/\d+/shape_grid/rows/(\d+)/cells/(\d+)`)

// chartTooSmallRefusal reads the slide (and, when the refusal names one, the
// grid path) of a chart that cannot draw in its frame, from the structural
// refusal or the conversion error.
func chartTooSmallRefusal(refusal, convErr error) (slideIdx int, path string, ok bool) {
	var dr *deckRefusal
	if errors.As(refusal, &dr) {
		for _, d := range dr.Diagnostics {
			if strings.Contains(d.Message, chartTooSmallMarker) {
				if idx := slidepath.SlideIndex(d.Path); idx >= 0 {
					return idx, d.Path, true
				}
			}
		}
	}
	for _, err := range []error{convErr, refusal} {
		if err == nil || !strings.Contains(err.Error(), chartTooSmallMarker) {
			continue
		}
		if m := errSlideNumberRE.FindStringSubmatch(err.Error()); m != nil {
			if n, _ := strconv.Atoi(m[1]); n >= 1 {
				return n - 1, "", true
			}
		}
	}
	return -1, "", false
}

// chartRegionAt finds the top-level cell the chart that failed sits in: the
// one the path names, else the first cell that draws a chart.
func chartRegionAt(grid *jsonschema.ShapeGridInput, path string) (row, col int, ok bool) {
	if m := topCellPathRE.FindStringSubmatch(path); m != nil {
		r, _ := strconv.Atoi(m[1])
		c, _ := strconv.Atoi(m[2])
		if r < len(grid.Rows) && c < len(grid.Rows[r].Cells) && grid.Rows[r].Cells[c] != nil {
			return r, c, true
		}
	}
	for r := range grid.Rows {
		for c, cell := range grid.Rows[r].Cells {
			if cell != nil && regionChartSpecOf(cell) != nil {
				return r, c, true
			}
		}
	}
	return 0, 0, false
}

// canSplitChartAlone reports whether the chart region of slide idx can move to
// a slide of its own: the slide is a grid of regions with other content
// beside the chart, and no cell spans rows or columns that a removal would
// tear. It does not change the deck.
func canSplitChartAlone(input *PresentationInput, idx int, path string) (row, col int, ok bool) {
	if input == nil || idx < 0 || idx >= len(input.Slides) {
		return 0, 0, false
	}
	grid := input.Slides[idx].ShapeGrid
	if grid == nil || len(grid.Rows) == 0 || gridCellCount(grid) < 2 {
		return 0, 0, false
	}
	for _, r := range grid.Rows {
		for _, c := range r.Cells {
			if c != nil && (c.ColSpan > 1 || c.RowSpan > 1) {
				return 0, 0, false
			}
		}
	}
	row, col, ok = chartRegionAt(grid, path)
	if !ok || regionChartSpecOf(grid.Rows[row].Cells[col]) == nil {
		return 0, 0, false
	}
	return row, col, true
}

// continueChartAlone answers a chart that has no room for its plot on a short
// frame by giving it a slide of its own, where the whole body is its frame; the
// other regions stay on the authored slide (go-slide-creator-vbs4p).
func continueChartAlone(input *PresentationInput, idx int, path string, ladder *frameStepLadder, res *RenderResult) bool {
	if len(res.TableContinuations) >= maxTableContinuations {
		return false
	}
	row, col, ok := canSplitChartAlone(input, idx, path)
	if !ok {
		return false
	}
	slide := &input.Slides[idx]
	grid := slide.ShapeGrid
	cell := grid.Rows[row].Cells[col]

	deckinput.KeepSlideAddresses(input.Slides)
	address := "/slides/" + strconv.Itoa(idx)
	if o := slide.Origin; o != nil && o.Pointer != "" {
		address = o.Pointer
	}
	next := continuationSlideOf(slide, cell)
	next.Origin = &deckinput.SlideOrigin{Pointer: address, Generated: true, Continuation: true}

	trimmed := *grid
	trimmed.Rows = append([]jsonschema.GridRowInput(nil), grid.Rows...)
	cells := append([]*jsonschema.GridCellInput(nil), grid.Rows[row].Cells[:col]...)
	trimmed.Rows[row].Cells = append(cells, grid.Rows[row].Cells[col+1:]...)
	if len(trimmed.Rows[row].Cells) == 0 {
		trimmed.Rows = append(trimmed.Rows[:row], trimmed.Rows[row+1:]...)
	} else {
		trimmed.Columns = dropGridColumn(grid.Columns, col)
	}
	rescaleRowHeights(trimmed.Rows)
	slide.ShapeGrid = &trimmed

	slides := make([]SlideInput, 0, len(input.Slides)+1)
	slides = append(slides, input.Slides[:idx+1]...)
	slides = append(slides, next)
	slides = append(slides, input.Slides[idx+1:]...)
	input.Slides = slides
	ladder.insertedAfter(idx)
	res.TableContinuations = append(res.TableContinuations, tableContinuation{Slide: address})
	return true
}

// dropGridColumn removes column col from a grid's column spec: a count loses
// one, a list of widths loses its entry.
func dropGridColumn(columns json.RawMessage, col int) json.RawMessage {
	var n int
	if json.Unmarshal(columns, &n) == nil {
		out, _ := json.Marshal(max(n-1, 1))
		return out
	}
	var widths []float64
	if json.Unmarshal(columns, &widths) == nil && col < len(widths) && len(widths) > 1 {
		out, _ := json.Marshal(append(append([]float64(nil), widths[:col]...), widths[col+1:]...))
		return out
	}
	return columns
}

// rescaleRowHeights makes the percentage heights of the rows left behind add up
// to the whole frame again, so the regions that stay take the room the chart
// left. Rows without a height (flex rows) already take what remains.
func rescaleRowHeights(rows []jsonschema.GridRowInput) {
	sum := 0.0
	for _, r := range rows {
		if r.Height <= 0 {
			return
		}
		sum += r.Height
	}
	if sum <= 0 || sum >= 100 {
		return
	}
	for i := range rows {
		rows[i].Height = rows[i].Height * 100 / sum
	}
}
