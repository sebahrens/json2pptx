package patterns

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/textfit"
)

// Time-proportional dots timeline (go-slide-creator-ijhzk).
//
// Even spacing says every interval is the same length. A timeline whose stops
// are 2015, 2017, 2018 and 2024 must not say that, so when every stop's date
// can be read (a year, quarter, half, month or day, the formats the gantt
// style reads) and the gaps between them are uneven, the dots are placed in
// proportion to elapsed time: overrides.spacing "" decides this itself,
// "time" always places by date, "even" keeps the equal columns.
//
// The layout is a grid like the gantt's: its columns are the segments between
// every dot edge and text-box edge, and each box spans the segments it covers.
// A box is as wide as its text needs (capped) and stands under its dot, or
// above it when the box beside it on the lower side would touch: the stops of
// a crowded stretch alternate below and above the axis, and past that take a
// second level behind a stem. Dates that cannot be placed, stops out of
// chronological order, or a layout that does not fit at the readable floor
// keep the even spacing.

const (
	timelineSpacingEven = "even"
	timelineSpacingTime = "time"

	// timelineUnevenRatio is the longest gap over the shortest from which the
	// dots are placed by date on their own.
	timelineUnevenRatio = 1.6
	// timelineScaledBoxGapPt separates two boxes of one lane.
	timelineScaledBoxGapPt = 12.0
	// timelineScaledMinBoxPt and timelineScaledMaxBoxPt bound a stop box's
	// width; timelineScaledBodyBoxPt is the width a stop with a body is
	// given, so the body wraps to a readable measure.
	timelineScaledMinBoxPt  = 84.0
	timelineScaledMaxBoxPt  = 230.0
	timelineScaledBodyBoxPt = 170.0
	// timelineScaledDotPt is the dot diameter; timelineScaledStemPt the width
	// of the stem a second-level box hangs from.
	timelineScaledDotPt  = 26.0
	timelineScaledStemPt = 1.5
	// timelineScaledFillFrac is the share of the content height the block is
	// opened to by its row gaps, and timelineScaledMaxGapPt the most one gap
	// takes: further from its dot a date stops reading as the dot's.
	timelineScaledFillFrac = 0.72
	timelineScaledMaxGapPt = 56.0
	// timelineScaledStemClearPt keeps a stem clear of the boxes it passes.
	timelineScaledStemClearPt = 4.0
	// timelineScaledMaxCols is the most columns a shape grid holds.
	timelineScaledMaxCols = 24
)

var errTimelineScaledNoFit = errors.New("timeline-horizontal: stops placed by date do not fit at a readable size")

// timelineScaledPositions places every stop on the time axis as a fraction of
// its length. ok is false when a date cannot be read, the stops are not in
// chronological order, or they all name one instant.
func timelineScaledPositions(stops []TimelineStop) (pos []float64, ok bool) {
	dates := resolveTimelineGanttDates(stops)
	if len(dates.problems) > 0 || len(stops) < 2 {
		return nil, false
	}
	ts := make([]float64, len(stops))
	for i, s := range dates.spans {
		if !s.ok {
			return nil, false
		}
		ts[i] = float64(s.start.Unix())
		if i > 0 && ts[i] < ts[i-1] {
			return nil, false
		}
	}
	span := ts[len(ts)-1] - ts[0]
	if span <= 0 {
		return nil, false
	}
	pos = make([]float64, len(ts))
	for i, t := range ts {
		pos[i] = (t - ts[0]) / span
	}
	return pos, true
}

// timelineSpacingUneven reports whether the gaps between the positions differ
// enough (timelineUnevenRatio) for even columns to misstate elapsed time. Two
// stops on one date count as uneven.
func timelineSpacingUneven(pos []float64) bool {
	lo, hi := math.Inf(1), 0.0
	for i := 1; i < len(pos); i++ {
		g := pos[i] - pos[i-1]
		lo, hi = math.Min(lo, g), math.Max(hi, g)
	}
	return lo <= 1e-9 || hi/lo >= timelineUnevenRatio
}

// timelineDrawsToScale reports whether a dots timeline is placed by date:
// overrides.spacing "time", or no spacing and dates that are uneven.
func timelineDrawsToScale(stops []TimelineStop, ovr *TimelineHorizontalOverrides) ([]float64, bool) {
	if ovr != nil && ovr.Spacing == timelineSpacingEven {
		return nil, false
	}
	pos, ok := timelineScaledPositions(stops)
	if !ok {
		return nil, false
	}
	if ovr == nil || ovr.Spacing == "" {
		return pos, timelineSpacingUneven(pos)
	}
	return pos, true
}

// timelineScaledWarnings reports what keeps overrides.spacing "time" from
// drawing: dates that cannot be placed (one TIMELINE_DATE_UNPARSEABLE line) or
// a layout that does not fit. Other spacings report nothing.
func timelineScaledWarnings(ctx ExpandContext, stops []TimelineStop, ovr *TimelineHorizontalOverrides) []string {
	if ovr == nil || ovr.Spacing != timelineSpacingTime {
		return nil
	}
	if _, ok := timelineScaledPositions(stops); !ok {
		problems := resolveTimelineGanttDates(stops).problems
		if len(problems) == 0 {
			problems = []string{"the stops are not in chronological order, or all name one date"}
		}
		return []string{fmt.Sprintf("%s: timeline-horizontal spacing \"time\" places stops by their dates and draws them evenly when it cannot (%s) — write dates as 2026-03-15, 2026-03, Mar 2026, Q1 2026, H1 2026 or 2026 (every stop with a year, or every stop without), in date order, or set spacing \"even\"",
			ErrCodeTimelineDateUnparseable, strings.Join(problems, "; "))}
	}
	if _, err := (&timelineHorizontal{}).expandScaled(ctx, stops, ovr, nil); err != nil {
		return []string{fmt.Sprintf("%s: timeline-horizontal spacing \"time\" cannot place these stops at a readable size and draws them evenly — shorten the labels or bodies, use fewer stops, or set spacing \"even\"", ErrCodeBodyTooLong)}
	}
	return nil
}

// timelineScaledBox is one stop's text box and the lane it stands in.
type timelineScaledBox struct {
	x, w, need  float64 // centre, width and written height (points)
	left, right float64
	above       bool
	level       int
	text        json.RawMessage
}

// expandScaled draws the dots timeline with its stops placed by date. It
// returns errTimelineScaledNoFit when no type step holds the stops.
func (th *timelineHorizontal) expandScaled(ctx ExpandContext, stops []TimelineStop, ovr *TimelineHorizontalOverrides, cellOverrides map[int]any) (*jsonschema.ShapeGridInput, error) {
	pos, ok := timelineDrawsToScale(stops, ovr)
	if !ok {
		pos, ok = timelineScaledPositions(stops)
	}
	if !ok {
		return nil, errTimelineScaledNoFit
	}
	type rung struct{ date, label, body float64 }
	ladder := []rung{{scaleDisplayPt, scaleLeadPt, scaleSubheadPt}, {scaleLeadPt, scaleSubheadPt, scaleBodyPt}, {scaleSubheadPt, scaleBodyPt, scaleBodyPt}}
	if !ctx.growsType() {
		ladder = ladder[2:]
	}
	if ovr != nil && (ovr.DateSize != 0 || ovr.LabelSize != 0 || ovr.BodySize != 0) {
		ladder = []rung{{ResolveSize(ovr.DateSize, scaleBodyPt), ResolveSize(ovr.LabelSize, scaleSubheadPt), ResolveSize(ovr.BodySize, scaleBodyPt)}}
	}
	accent := ctx.ResolveAccent(ovrAccent(ovr))
	for _, r := range ladder {
		// A grid holds 24 columns: past that the edges snap together over
		// a wider reach, moving a dot or a box a few points.
		for _, snapK := range []float64{1, 3, 6} {
			grid, err := th.scaledAt(ctx, stops, pos, cellOverrides, accent, r.date, r.label, r.body, snapK)
			if err == nil {
				return grid, nil
			}
		}
	}
	return nil, errTimelineScaledNoFit
}

func ovrAccent(ovr *TimelineHorizontalOverrides) (accent, semantic string) {
	if ovr == nil {
		return "", ""
	}
	return ovr.Accent, ovr.SemanticAccent
}

// scaledAt lays the stops out at one type step.
func (th *timelineHorizontal) scaledAt(ctx ExpandContext, stops []TimelineStop, pos []float64, cellOverrides map[int]any, accent string, datePt, labelPt, bodyPt, snapK float64) (*jsonschema.ShapeGridInput, error) {
	contentW, contentH := contentAreaPt(ctx)
	font := ctx.Theme.BodyFont
	fonts := ctx.themeFonts()
	n := len(stops)
	maxBox := math.Min(timelineScaledMaxBoxPt, contentW/3)

	boxes := make([]timelineScaledBox, n)
	widest := 0.0
	for i, stop := range stops {
		var paras []textPara
		natural := 0.0
		for _, p := range []struct {
			text  string
			size  float64
			bold  bool
			color string
		}{{stop.Date, datePt, true, accent}, {stop.Label, labelPt, true, "dk1"}, {stop.Body, bodyPt, false, "dk1"}} {
			if p.text == "" {
				continue
			}
			paras = append(paras, textPara{Content: p.text, Size: p.size, Bold: p.bold, Color: p.color, Align: "ctr"})
			if p.bold {
				if w, err := textfit.MeasureStyledLineWidth(p.text, font, p.size, true); err == nil {
					natural = math.Max(natural, float64(w)/12700*1.08)
				}
			}
		}
		w := natural + 2*defaultShapeInsetLRPt
		if stop.Body != "" {
			w = math.Max(w, timelineScaledBodyBoxPt)
		}
		w = math.Min(math.Max(w, timelineScaledMinBoxPt), maxBox)
		boxes[i] = timelineScaledBox{w: w}
		boxes[i].text = textBox{Paragraphs: paras, Align: "ctr", VerticalAlign: "t"}.json()
		boxes[i].need = math.Ceil(writtenFitHeightPt(fonts, boxes[i].text, w, 0))
		widest = math.Max(widest, w)
	}
	margin := widest / 2
	trackW := contentW - 2*margin
	if trackW < 3*timelineScaledDotPt {
		return nil, errTimelineScaledNoFit
	}
	for i := range boxes {
		b := &boxes[i]
		b.x = margin + pos[i]*trackW
		b.left, b.right = b.x-b.w/2, b.x+b.w/2
		if i > 0 && b.x-boxes[i-1].x < timelineScaledDotPt+2 {
			return nil, errTimelineScaledNoFit // two dots would touch
		}
	}

	// Lanes: below the axis first, then above it, then a second level of each
	// behind a stem. A stop takes the first lane its box and stem keep clear of.
	type lane struct {
		above bool
		level int
	}
	lanes := []lane{{false, 0}, {true, 0}, {false, 1}, {true, 1}}
	placed := make([]bool, n)
	clear := func(i int, l lane) bool {
		b := boxes[i]
		for j := range boxes {
			if !placed[j] || j == i || boxes[j].above != l.above {
				continue
			}
			o := boxes[j]
			switch {
			case o.level == l.level:
				if b.left < o.right+timelineScaledBoxGapPt && o.left < b.right+timelineScaledBoxGapPt {
					return false
				}
			case l.level == 0: // o is a second-level box: its stem passes this row
				if o.x > b.left-timelineScaledStemClearPt && o.x < b.right+timelineScaledStemClearPt {
					return false
				}
			default: // b is a second-level box: its stem passes o's row
				if b.x > o.left-timelineScaledStemClearPt && b.x < o.right+timelineScaledStemClearPt {
					return false
				}
			}
		}
		return true
	}
	for i := range boxes {
		found := false
		for _, l := range lanes {
			if clear(i, l) {
				boxes[i].above, boxes[i].level = l.above, l.level
				placed[i], found = true, true
				break
			}
		}
		if !found {
			return nil, errTimelineScaledNoFit
		}
	}

	// Row heights: each used lane is as tall as its tallest box.
	laneNeed := map[lane]float64{}
	for _, b := range boxes {
		l := lane{b.above, b.level}
		laneNeed[l] = math.Max(laneNeed[l], b.need)
	}
	var rowLanes []lane // top to bottom; the axis row sits after the rows above it
	for _, l := range []lane{{true, 1}, {true, 0}, {false, 0}, {false, 1}} {
		if laneNeed[l] > 0 {
			rowLanes = append(rowLanes, l)
		}
	}
	aboveRows := 0
	for _, l := range rowLanes {
		if l.above {
			aboveRows++
		}
	}
	rows := len(rowLanes) + 1
	sum := timelineScaledDotPt
	for _, l := range rowLanes {
		sum += laneNeed[l]
	}
	rowGap := ctx.Gap(timelineDotsRowGapPt)
	if sum+rowGap*float64(rows-1) > contentH {
		return nil, errTimelineScaledNoFit
	}
	stemmed := laneNeed[lane{true, 1}] > 0 || laneNeed[lane{false, 1}] > 0
	if !stemmed {
		// Crowded stops keep their gaps small: a stem must not break at one.
		open := (timelineScaledFillFrac*contentH - sum) / float64(rows-1)
		rowGap = math.Max(rowGap, math.Floor(math.Min(open, timelineScaledMaxGapPt)*ctx.GapScale()))
	}

	// Columns: the segments between every edge a cell has.
	bs := &timelineGanttBreakSet{list: []float64{0, 1}, trackW: contentW / snapK}
	edge := func(pt float64) float64 { return bs.snap(math.Min(math.Max(pt, 0), contentW) / contentW) }
	dotR := timelineScaledDotPt / 2
	type span struct{ from, to float64 }
	boxSpan := make([]span, n)
	dotSpan := make([]span, n)
	stemSpan := make([]span, n)
	for i, b := range boxes {
		boxSpan[i] = span{edge(b.left), edge(b.right)}
		dotSpan[i] = span{edge(b.x - dotR), edge(b.x + dotR)}
		if b.level > 0 {
			stemSpan[i] = span{edge(b.x - timelineScaledStemPt/2), edge(b.x + timelineScaledStemPt/2)}
		}
	}
	breaks := slices.Clone(bs.list)
	slices.Sort(breaks)
	breaks = slices.Compact(breaks)
	segs := len(breaks) - 1
	if segs > timelineScaledMaxCols {
		return nil, errTimelineScaledNoFit
	}
	cols := make([]float64, segs)
	for s := range cols {
		cols[s] = (breaks[s+1] - breaks[s]) * 100
	}
	at := func(f float64) int {
		i, _ := slices.BinarySearch(breaks, f)
		return min(i, segs)
	}
	type element struct {
		from, to int
		cell     *jsonschema.GridCellInput
	}
	build := func(els []element) []*jsonschema.GridCellInput {
		slices.SortFunc(els, func(a, b element) int { return a.from - b.from })
		var cells []*jsonschema.GridCellInput
		cursor := 0
		for _, e := range els {
			if e.to <= e.from || e.from < cursor {
				continue
			}
			if e.from > cursor {
				cells = append(cells, &jsonschema.GridCellInput{ColSpan: e.from - cursor})
			}
			e.cell.ColSpan = e.to - e.from
			cells = append(cells, e.cell)
			cursor = e.to
		}
		if cursor < segs {
			cells = append(cells, &jsonschema.GridCellInput{ColSpan: segs - cursor})
		}
		return cells
	}

	// The axis: a dot at every stop's date, joined by a rule.
	axisRow := func() jsonschema.GridRowInput {
		var els []element
		for i := range boxes {
			els = append(els, element{at(dotSpan[i].from), at(dotSpan[i].to), &jsonschema.GridCellInput{
				Fit: "contain", MaxHeight: timelineScaledDotPt,
				Shape: &jsonschema.ShapeSpecInput{Geometry: "ellipse", Fill: json.RawMessage(fmt.Sprintf(`"%s"`, accent)), Line: noFill},
			}})
			if i+1 < n {
				els = append(els, element{at(dotSpan[i].to), at(dotSpan[i+1].from), &jsonschema.GridCellInput{
					MaxHeight: timelineRulePt,
					Shape:     &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(fmt.Sprintf(`"%s"`, accent))},
				}})
			}
		}
		return jsonschema.GridRowInput{Cells: build(els), MinHeight: timelineScaledDotPt, MaxHeight: timelineScaledDotPt}
	}

	var gridRows []jsonschema.GridRowInput
	for ri, l := range rowLanes {
		if ri == aboveRows {
			gridRows = append(gridRows, axisRow())
		}
		var els []element
		for i, b := range boxes {
			switch {
			case b.above == l.above && b.level == l.level:
				text := b.text
				if l.above {
					text = anchorText(text, "b")
				}
				cell := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill, Text: text}}
				applyCellOverride(cell, cellOverrides, i, accent, "top", 4)
				els = append(els, element{at(boxSpan[i].from), at(boxSpan[i].to), cell})
			case b.above == l.above && b.level > l.level:
				els = append(els, element{at(stemSpan[i].from), at(stemSpan[i].to), &jsonschema.GridCellInput{
					Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fillTone{Color: "dk1", Alpha: 40}.fillJSON()},
				}})
			}
		}
		h := laneNeed[l]
		gridRows = append(gridRows, jsonschema.GridRowInput{Cells: build(els), MinHeight: h, MaxHeight: h})
	}
	if aboveRows == len(rowLanes) { // nothing below the axis
		gridRows = append(gridRows, axisRow())
	}

	colsJSON, err := json.Marshal(cols)
	if err != nil {
		return nil, fmt.Errorf("timeline-horizontal: marshal scaled columns: %w", err)
	}
	return &jsonschema.ShapeGridInput{
		Columns:       colsJSON,
		ColGap:        timelineGanttColGapPt,
		RowGap:        rowGap,
		Rows:          gridRows,
		VerticalAlign: GridVerticalAlignDefault,
	}, nil
}

// anchorText returns a text object with its vertical anchor set.
func anchorText(text json.RawMessage, anchor string) json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(text, &obj) != nil {
		return text
	}
	obj["vertical_align"], _ = json.Marshal(anchor)
	out, err := json.Marshal(obj)
	if err != nil {
		return text
	}
	return out
}
