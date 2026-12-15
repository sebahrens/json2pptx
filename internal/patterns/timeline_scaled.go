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
	timelineSpreadSharedPeriods(stops, ts)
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

// timelineSpreadSharedPeriods moves stops that name the same period ("2027",
// "2027") apart inside it, in the order written, so a coarse date does not
// stack two stops on one dot: the year is the one thing the spec says, and
// the weeks within it are not. Only stops with no end_date move, and a run
// never leaves the period its date names. ts are unix seconds, edited in place.
func timelineSpreadSharedPeriods(stops []TimelineStop, ts []float64) {
	for i := 0; i < len(stops); {
		j := i + 1
		for j < len(stops) && stops[j].EndDate == "" && stops[i].EndDate == "" && strings.EqualFold(strings.TrimSpace(stops[j].Date), strings.TrimSpace(stops[i].Date)) {
			j++
		}
		if k := j - i; k > 1 {
			if per, ok := parseTimelinePeriod(stops[i].Date); ok {
				from, to := float64(per.start.Unix()), float64(per.end.Unix())
				for m := range k {
					ts[i+m] = from + (float64(m)+0.5)/float64(k)*(to-from)
					if i+m > 0 {
						ts[i+m] = math.Max(ts[i+m], ts[i+m-1])
					}
				}
			}
		}
		i = j
	}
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
	if ovr == nil || ovr.Spacing == "" {
		// Automatic spacing: uneven dates that cannot be placed by date fall
		// back to equal columns, and that has to be said.
		if pos, ok := timelineDrawsToScale(stops, ovr); ok && timelineSpacingUneven(pos) {
			if _, err := (&timelineHorizontal{}).expandScaled(ctx, stops, ovr, nil); err != nil {
				return []string{fmt.Sprintf("%s: timeline-horizontal draws these stops at equal spacing although their dates are not equally far apart, because they cannot be placed by date at a readable size — shorten the labels or bodies, use fewer stops or merge stops that fall close together, or set the title to say the spacing is not to scale", ErrCodeTimelineSpacingEven)}
			}
		}
		return nil
	}
	if ovr.Spacing != timelineSpacingTime {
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
	// Exactly to scale first, at every type step. Only when no step holds the
	// stops that way are the dots of a crowded stretch eased apart
	// (timelineScaledRelax) and a long jump drawn shorter, marked by a break.
	for relax := 0; relax <= timelineScaledRelaxLevels; relax++ {
		for _, r := range ladder {
			// A grid holds 24 columns: past that the edges snap together over
			// a wider reach, moving a dot or a box a few points.
			for _, snapK := range []float64{1, 3, 6} {
				grid, err := th.scaledAt(ctx, stops, pos, cellOverrides, accent, timelineScaledType{r.date, r.label, r.body, snapK, relax})
				if err == nil {
					return grid, nil
				}
			}
		}
	}
	return nil, errTimelineScaledNoFit
}

// timelineScaledType is one attempt at a layout: the type sizes, the snap
// reach of the column edges and how far the dots are eased apart.
type timelineScaledType struct {
	datePt, labelPt, bodyPt, snapK float64
	relax                          int
}

// timelineScaledRelaxLevels is the number of easing steps after the exact one.
const timelineScaledRelaxLevels = 3

// timelineScaledMinGap is the least distance between two dots at easing step
// level (1..timelineScaledRelaxLevels): first a gap that keeps the dots apart,
// then up to half a box, at which two neighbours stand on opposite sides of the
// axis and every third one clear of the first.
func timelineScaledMinGap(level int, widest float64) float64 {
	// A point over the half box: the track is renormalised after easing, and a
	// stop a unit short of the half stands in the lane of the box before it.
	half := (widest+timelineScaledBoxGapPt)/2 + 1
	near := timelineScaledDotPt + 14
	switch level {
	case 1:
		return near
	case 2:
		return math.Min((near+half)/2, half)
	default:
		return math.Max(half, near)
	}
}

// timelineScaledRelax eases the dot positions (fractions 0..1 of a track trackW
// points long) so that no two are closer than minPt. Gaps under it are widened
// to it; the longer ones give up the room in proportion, so the long jump is
// drawn shorter than it is and keeps its ratio to the other long ones. A gap
// that lost more than a tenth of its length is reported in compressed: the
// axis carries a break there. ok is false when the stops cannot stand minPt
// apart on the track at all.
func timelineScaledRelax(pos []float64, trackW, minPt float64) (out []float64, compressed []bool, ok bool) {
	n := len(pos)
	if n < 2 || trackW <= 0 {
		return nil, nil, false
	}
	m := minPt / trackW
	if m*float64(n-1) > 1 {
		return nil, nil, false
	}
	gaps := make([]float64, n-1)
	for i := range gaps {
		gaps[i] = pos[i+1] - pos[i]
	}
	total := func(s float64) float64 {
		sum := 0.0
		for _, g := range gaps {
			sum += math.Max(m, s*g)
		}
		return sum
	}
	lo, hi := 0.0, 1.0
	for range 48 {
		if mid := (lo + hi) / 2; total(mid) < 1 {
			lo = mid
		} else {
			hi = mid
		}
	}
	s := (lo + hi) / 2
	out = make([]float64, n)
	compressed = make([]bool, n-1)
	longest, lost := -1, 0.0
	for i, g := range gaps {
		eased := math.Max(m, s*g)
		out[i+1] = out[i] + eased
		if s < 0.9 && eased < 0.9*g && g-eased > lost {
			longest, lost = i, g-eased
		}
	}
	if longest >= 0 {
		compressed[longest] = true // one break, on the jump that gave up most
	}
	// Absorb the last rounding of the search so the track ends at 1.
	if last := out[n-1]; last > 0 {
		for i := range out {
			out[i] /= last
		}
	}
	return out, compressed, true
}

func ovrAccent(ovr *TimelineHorizontalOverrides) (accent, semantic string) {
	if ovr == nil {
		return "", ""
	}
	return ovr.Accent, ovr.SemanticAccent
}

// scaledAt lays the stops out at one type step.
func (th *timelineHorizontal) scaledAt(ctx ExpandContext, stops []TimelineStop, pos []float64, cellOverrides map[int]any, accent string, at timelineScaledType) (*jsonschema.ShapeGridInput, error) {
	contentW, contentH := contentAreaPt(ctx)
	snapK := at.snapK
	boxes, widest := timelineScaledStopBoxes(ctx, stops, accent, at.datePt, at.labelPt, at.bodyPt, contentW)
	margin := widest / 2
	trackW := contentW - 2*margin
	if trackW < 3*timelineScaledDotPt {
		return nil, errTimelineScaledNoFit
	}
	var breaks []bool
	if at.relax > 0 {
		var ok bool
		if pos, breaks, ok = timelineScaledRelax(pos, trackW, timelineScaledMinGap(at.relax, widest)); !ok {
			return nil, errTimelineScaledNoFit
		}
	}
	if !timelineScaledPlace(boxes, pos, margin, trackW) {
		return nil, errTimelineScaledNoFit
	}
	g := timelineScaledLayout{boxes: boxes, accent: accent, cellOverrides: cellOverrides, breaks: breaks}
	g.laneNeed, g.rowLanes, g.aboveRows = timelineScaledLaneRows(boxes)
	rowGap, ok := timelineScaledRowGap(ctx, g.laneNeed, g.rowLanes, contentH)
	if !ok {
		return nil, errTimelineScaledNoFit
	}
	cols, ok := newTimelineScaledCols(boxes, contentW, snapK, breaks)
	if !ok {
		return nil, errTimelineScaledNoFit
	}
	colsJSON, err := json.Marshal(cols.widths())
	if err != nil {
		return nil, fmt.Errorf("timeline-horizontal: marshal scaled columns: %w", err)
	}
	return &jsonschema.ShapeGridInput{
		Columns:       colsJSON,
		ColGap:        timelineGanttColGapPt,
		RowGap:        rowGap,
		Rows:          g.rows(cols),
		VerticalAlign: GridVerticalAlignDefault,
	}, nil
}

// timelineScaledStopBoxes is one text box per stop, as wide as its bold lines
// need (a stop with a body takes the body width), and the widest of them.
func timelineScaledStopBoxes(ctx ExpandContext, stops []TimelineStop, accent string, datePt, labelPt, bodyPt, contentW float64) ([]timelineScaledBox, float64) {
	font := ctx.Theme.BodyFont
	fonts := ctx.themeFonts()
	maxBox := math.Min(timelineScaledMaxBoxPt, contentW/3)
	boxes := make([]timelineScaledBox, len(stops))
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
	return boxes, widest
}

// timelineScaledLane is one row of boxes: below or above the axis, at the
// first or second level (the second behind a stem).
type timelineScaledLane struct {
	above bool
	level int
}

// timelineScaledPlace centres each box on its date and gives it a lane. It
// reports false when two dots would touch or a box finds no lane.
func timelineScaledPlace(boxes []timelineScaledBox, pos []float64, margin, trackW float64) bool {
	for i := range boxes {
		b := &boxes[i]
		// Rounded before the sum, as the fused multiply-add of a platform that
		// has one would place the dot a unit in the last place away.
		b.x = margin + float64(pos[i]*trackW)
		b.left, b.right = b.x-b.w/2, b.x+b.w/2
		if i > 0 && b.x-boxes[i-1].x < timelineScaledDotPt+2 {
			return false // two dots would touch
		}
	}
	// Lanes: below the axis first, then above it, then a second level of each
	// behind a stem. A stop takes the first lane its box and stem keep clear of.
	lanes := []timelineScaledLane{{false, 0}, {true, 0}, {false, 1}, {true, 1}}
	placed := make([]bool, len(boxes))
	for i := range boxes {
		found := false
		for _, l := range lanes {
			if timelineScaledLaneClear(boxes, placed, i, l) {
				boxes[i].above, boxes[i].level = l.above, l.level
				placed[i], found = true, true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// timelineScaledLaneClear reports whether box i and its stem keep clear of the
// boxes already placed in lane l.
func timelineScaledLaneClear(boxes []timelineScaledBox, placed []bool, i int, l timelineScaledLane) bool {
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

// timelineScaledLaneRows are the used lanes top to bottom (the axis row sits
// after the rows above it), the height each needs (the tallest box in it) and
// how many lie above the axis.
func timelineScaledLaneRows(boxes []timelineScaledBox) (laneNeed map[timelineScaledLane]float64, rowLanes []timelineScaledLane, aboveRows int) {
	laneNeed = map[timelineScaledLane]float64{}
	for _, b := range boxes {
		l := timelineScaledLane{b.above, b.level}
		laneNeed[l] = math.Max(laneNeed[l], b.need)
	}
	for _, l := range []timelineScaledLane{{true, 1}, {true, 0}, {false, 0}, {false, 1}} {
		if laneNeed[l] > 0 {
			rowLanes = append(rowLanes, l)
			if l.above {
				aboveRows++
			}
		}
	}
	return laneNeed, rowLanes, aboveRows
}

// timelineScaledRowGap is the gap between the rows, or false when the rows
// and the axis do not fit the content height.
func timelineScaledRowGap(ctx ExpandContext, laneNeed map[timelineScaledLane]float64, rowLanes []timelineScaledLane, contentH float64) (float64, bool) {
	rows := len(rowLanes) + 1
	sum := timelineScaledDotPt
	for _, l := range rowLanes {
		sum += laneNeed[l]
	}
	rowGap := ctx.Gap(timelineDotsRowGapPt)
	if sum+rowGap*float64(rows-1) > contentH {
		return 0, false
	}
	stemmed := laneNeed[timelineScaledLane{true, 1}] > 0 || laneNeed[timelineScaledLane{false, 1}] > 0
	if !stemmed {
		// Crowded stops keep their gaps small: a stem must not break at one.
		open := (timelineScaledFillFrac*contentH - sum) / float64(rows-1)
		rowGap = math.Max(rowGap, math.Floor(math.Min(open, timelineScaledMaxGapPt)*ctx.GapScale()))
	}
	return rowGap, true
}

// timelineScaledSpan is the range of the track (0..1) a cell covers.
type timelineScaledSpan struct{ from, to float64 }

// timelineScaledCols are the grid columns: the segments between every edge a
// cell has, and the segment range each box, dot and stem covers.
type timelineScaledCols struct {
	breaks               []float64
	box, dot, stem, gaps []timelineScaledSpan
	segs                 int
}

// timelineScaledBreakPt is the width of the break mark drawn on a long jump
// that was drawn shorter than it is.
const timelineScaledBreakPt = 24.0

func newTimelineScaledCols(boxes []timelineScaledBox, contentW, snapK float64, jumps []bool) (*timelineScaledCols, bool) {
	n := len(boxes)
	bs := &timelineGanttBreakSet{list: []float64{0, 1}, trackW: contentW / snapK}
	edge := func(pt float64) float64 { return bs.snap(math.Min(math.Max(pt, 0), contentW) / contentW) }
	dotR := timelineScaledDotPt / 2
	c := &timelineScaledCols{box: make([]timelineScaledSpan, n), dot: make([]timelineScaledSpan, n), stem: make([]timelineScaledSpan, n), gaps: make([]timelineScaledSpan, n)}
	for i, b := range boxes {
		c.box[i] = timelineScaledSpan{edge(b.left), edge(b.right)}
		c.dot[i] = timelineScaledSpan{edge(b.x - dotR), edge(b.x + dotR)}
		if b.level > 0 {
			c.stem[i] = timelineScaledSpan{edge(b.x - timelineScaledStemPt/2), edge(b.x + timelineScaledStemPt/2)}
		}
		if i < len(jumps) && jumps[i] && i+1 < n {
			mid := (b.x + boxes[i+1].x) / 2
			c.gaps[i] = timelineScaledSpan{edge(mid - timelineScaledBreakPt/2), edge(mid + timelineScaledBreakPt/2)}
		}
	}
	c.breaks = slices.Clone(bs.list)
	slices.Sort(c.breaks)
	c.breaks = slices.Compact(c.breaks)
	c.segs = len(c.breaks) - 1
	return c, c.segs <= timelineScaledMaxCols
}

// widths are the column widths in percent.
func (c *timelineScaledCols) widths() []float64 {
	cols := make([]float64, c.segs)
	for s := range cols {
		cols[s] = (c.breaks[s+1] - c.breaks[s]) * 100
	}
	return cols
}

// at is the segment index of a track position.
func (c *timelineScaledCols) at(f float64) int {
	i, _ := slices.BinarySearch(c.breaks, f)
	return min(i, c.segs)
}

// timelineScaledElement is a cell and the segments it spans.
type timelineScaledElement struct {
	from, to int
	cell     *jsonschema.GridCellInput
}

// build lays the elements left to right, an empty cell filling each gap.
func (c *timelineScaledCols) build(els []timelineScaledElement) []*jsonschema.GridCellInput {
	slices.SortFunc(els, func(a, b timelineScaledElement) int { return a.from - b.from })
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
	if cursor < c.segs {
		cells = append(cells, &jsonschema.GridCellInput{ColSpan: c.segs - cursor})
	}
	return cells
}

// timelineScaledLayout is the placed boxes and the lane rows they stand in.
type timelineScaledLayout struct {
	boxes         []timelineScaledBox
	laneNeed      map[timelineScaledLane]float64
	rowLanes      []timelineScaledLane
	aboveRows     int
	accent        string
	cellOverrides map[int]any
	// breaks[i] says the jump from stop i to i+1 is drawn shorter than its
	// dates make it, and the axis is broken there.
	breaks []bool
}

// rows are the grid rows: the lanes above the axis, the axis, the lanes below.
func (g timelineScaledLayout) rows(cols *timelineScaledCols) []jsonschema.GridRowInput {
	var gridRows []jsonschema.GridRowInput
	for ri, l := range g.rowLanes {
		if ri == g.aboveRows {
			gridRows = append(gridRows, g.axisRow(cols))
		}
		h := g.laneNeed[l]
		gridRows = append(gridRows, jsonschema.GridRowInput{Cells: cols.build(g.laneElements(cols, l)), MinHeight: h, MaxHeight: h})
	}
	if g.aboveRows == len(g.rowLanes) { // nothing below the axis
		gridRows = append(gridRows, g.axisRow(cols))
	}
	return gridRows
}

// laneElements are the boxes standing in lane l and the stems of the
// second-level boxes that pass through it.
func (g timelineScaledLayout) laneElements(cols *timelineScaledCols, l timelineScaledLane) []timelineScaledElement {
	var els []timelineScaledElement
	for i, b := range g.boxes {
		switch {
		case b.above == l.above && b.level == l.level:
			text := b.text
			if l.above {
				text = anchorText(text, "b")
			}
			cell := &jsonschema.GridCellInput{Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill, Text: text}}
			applyCellOverride(cell, g.cellOverrides, i, g.accent, "top", 4)
			els = append(els, timelineScaledElement{cols.at(cols.box[i].from), cols.at(cols.box[i].to), cell})
		case b.above == l.above && b.level > l.level:
			els = append(els, timelineScaledElement{cols.at(cols.stem[i].from), cols.at(cols.stem[i].to), &jsonschema.GridCellInput{
				Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: fillTone{Color: "dk1", Alpha: 40}.fillJSON()},
			}})
		}
	}
	return els
}

// axisRow is the axis: a dot at every stop's date, joined by a rule.
func (g timelineScaledLayout) axisRow(cols *timelineScaledCols) jsonschema.GridRowInput {
	var els []timelineScaledElement
	for i := range g.boxes {
		els = append(els, timelineScaledElement{cols.at(cols.dot[i].from), cols.at(cols.dot[i].to), &jsonschema.GridCellInput{
			Fit: "contain", MaxHeight: timelineScaledDotPt,
			Shape: &jsonschema.ShapeSpecInput{Geometry: "ellipse", Fill: json.RawMessage(fmt.Sprintf(`"%s"`, g.accent)), Line: noFill},
		}})
		if i+1 < len(g.boxes) {
			els = append(els, g.ruleElements(cols, i)...)
		}
	}
	return jsonschema.GridRowInput{Cells: cols.build(els), MinHeight: timelineScaledDotPt, MaxHeight: timelineScaledDotPt}
}

// ruleElements is the rule between dots i and i+1: one piece, or two with a
// "//" between them where the axis is broken.
func (g timelineScaledLayout) ruleElements(cols *timelineScaledCols, i int) []timelineScaledElement {
	rule := func(from, to int) timelineScaledElement {
		return timelineScaledElement{from, to, &jsonschema.GridCellInput{
			MaxHeight: timelineRulePt,
			Shape:     &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: json.RawMessage(fmt.Sprintf(`"%s"`, g.accent))},
		}}
	}
	from, to := cols.at(cols.dot[i].to), cols.at(cols.dot[i+1].from)
	gap := cols.gaps[i]
	mFrom, mTo := cols.at(gap.from), cols.at(gap.to)
	if gap.to <= gap.from || mFrom <= from || mTo >= to {
		return []timelineScaledElement{rule(from, to)}
	}
	mark := &jsonschema.GridCellInput{
		MaxHeight: timelineScaledDotPt,
		Shape: &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: noFill, Line: noFill,
			Text: textBox{Paragraphs: []textPara{{Content: "//", Size: scaleLeadPt, Bold: true, Color: g.accent, Align: "ctr"}}, Align: "ctr", VerticalAlign: "ctr"}.withInsets(0).json()},
	}
	return []timelineScaledElement{rule(from, mFrom), {mFrom, mTo, mark}, rule(mTo, to)}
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
