package patterns

import (
	"fmt"
	"math"
	"sort"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

func init() {
	for _, p := range consultingPositionedPatterns() {
		Default().Register(p)
	}
}
func consultingPositionedPatterns() []*consultingPattern {
	stop := visualObject(map[string]*Schema{"date": visualString(32), "title": visualString(80), "detail": StringSchema(180)}, "date", "title")
	marker := visualObject(map[string]*Schema{"label": visualString(70), "position": consultingUnitInterval().WithDescription("0-1 on all markers or none (none: even spacing in order)")}, "label")
	return []*consultingPattern{
		{name: "timeline-vertical", useWhen: "Prefer this for dated stops in a narrow column; use timeline-horizontal instead for a wide roadmap or date ranges.", category: "structural", exemplar: timelineVerticalExemplar, keywords: []string{"vertical timeline", "dated stops"}, rationale: "Dated stops on a native vertical spine", description: "3–8 dated stops on a vertical spine; measured 12pt text, single-sided or alternating", valuesSchema: visualObject(map[string]*Schema{"stops": visualArray(stop, 3, 8), "alternating": BooleanSchema(), "highlight": StringSchema(80)}, "stops"), example: map[string]any{"stops": []any{map[string]any{"date": "Q1", "title": "Align"}, map[string]any{"date": "Q2", "title": "Pilot"}, map[string]any{"date": "Q3", "title": "Scale"}}}, draw: drawConsultingTimeline},
		{name: "spectrum", useWhen: "Prefer this for positioned markers along one continuous axis; use matrix-2x2 instead when both dimensions carry meaning.", category: "structural", keywords: []string{"spectrum", "continuum", "positioning scale", "appetite scale", "averse", "sits on a scale", "position on a scale", "along a scale", "stance on a scale"}, rationale: "Explicitly positioned markers on a continuous axis", description: "A continuous axis with explicit endpoints and 2–6 positioned markers; colliding labels occupy separate measured lanes", valuesSchema: visualObject(map[string]*Schema{"left_label": visualString(60), "right_label": visualString(60), "markers": visualArray(marker, 2, 6), "highlight": StringSchema(70)}, "left_label", "right_label", "markers"), example: map[string]any{"left_label": "Centralised", "right_label": "Distributed", "markers": []any{map[string]any{"label": "Today", "position": .25}, map[string]any{"label": "Target", "position": .75}}, "highlight": "Target"}, draw: drawConsultingSpectrum},
	}
}
func drawConsultingTimeline(c *consultingCanvas, v map[string]any) error {
	stops := visualItems(v, "stops")
	row := c.h / float64(len(stops))
	alternate, _ := v["alternating"].(bool)
	spine := 12.0
	if alternate {
		spine = c.w / 2
	}
	if err := c.rule(spine, 10, 2, c.h-20, "dk1"); err != nil {
		return err
	}
	size := timelineVerticalSize(c, stops, spine, row, alternate)
	for i, raw := range stops {
		stop := visualObj(raw)
		y := float64(i) * row
		color := "dk1"
		if visualStr(v, "highlight") == visualStr(stop, "title") {
			color = c.ctx.DefaultAccent()
		}
		if err := c.shape(spine-4, y+row/2-4, 10, 10, "ellipse", color, nil); err != nil {
			return err
		}
		x, w := spine+12, c.w-spine-12
		if alternate && i%2 == 0 {
			x = 0
			w = spine - 12
		}
		lines := []textPara{visualP(visualStr(stop, "date")+" · "+visualStr(stop, "title"), size, true)}
		if detail := visualStr(stop, "detail"); detail != "" {
			lines = append(lines, visualP(detail, size, false))
		}
		if err := c.text(x, y, w, row, lines); err != nil {
			return err
		}
	}
	return nil
}

// timelineVerticalSize is the largest type step at which every stop's text
// fits its row: a short timeline grows to the frame instead of setting 12pt
// text in rows of air (go-slide-creator-yuw4b).
func timelineVerticalSize(c *consultingCanvas, stops []any, spine, row float64, alternate bool) float64 {
	for _, size := range spectrumSizes {
		fits := true
		for i, raw := range stops {
			stop := visualObj(raw)
			w := c.w - spine - 12
			if alternate && i%2 == 0 {
				w = spine - 12
			}
			lines := []textPara{visualP(visualStr(stop, "date")+" · "+visualStr(stop, "title"), size, true)}
			if detail := visualStr(stop, "detail"); detail != "" {
				lines = append(lines, visualP(detail, size, false))
			}
			need := shapeTextHeightPt(c.ctx.Theme.BodyFont, textOf("l", "ctr", lines...), w-2*defaultShapeInsetLRPt) + 2*defaultShapeInsetTBPt
			if need > row+.1 {
				fits = false
				break
			}
		}
		if fits {
			return size
		}
	}
	return scaleBodyPt
}

// spectrumSizes is the type ladder of the spectrum: the largest size at which
// every marker label and both end labels fit the frame wins, so a short axis
// grows its type and a crowded one steps down to the 12pt floor.
var spectrumSizes = []float64{scaleLeadPt, scaleSubheadPt, scaleBodyPt}

// spectrumLadder is spectrumSizes with the display step above it on a wide
// frame that lets type grow: two markers on an axis are the whole slide, so
// their labels are set as a statement, not as 12pt captions
// (go-slide-creator-yuw4b).
func (c *consultingCanvas) spectrumLadder() []float64 {
	if c.ctx.growsType() && c.ctx.wide() {
		return append([]float64{scaleDisplayPt}, spectrumSizes...)
	}
	return spectrumSizes
}

// spectrumTrackPt is the thickness of the axis bar and the diameter its
// markers overhang it by: a bar the eye reads as a scale, not a hairline.
func spectrumTrackPt(c *consultingCanvas, size float64) float64 {
	return math.Max(4, math.Min(size, 0.07*c.h))
}

// spectrumLayout is the measured geometry of one spectrum at one type size.
type spectrumLayout struct {
	size, laneNeed, endNeed float64
	lanes                   int
	lefts                   []float64 // label left edge per sorted marker
	widths                  []float64 // label box width per sorted marker
	laneOf                  []int
	stemClear               float64 // stem a lane-0 label keeps above its dot's edge
	clash                   int     // 1 + sorted index of a label no stem-free position exists for; 0 when none
}

func spectrumMeasure(c *consultingCanvas, v map[string]any, ms []map[string]any, size, margin, axisW float64) (spectrumLayout, int, bool) {
	l := spectrumLayout{size: size}
	font := c.ctx.Theme.BodyFont
	capW := min(size*14.5, c.w/2)
	need := func(text string, w float64, bold bool) float64 {
		return shapeTextHeightPt(font, textOf("l", "ctr", visualP(text, size, bold)), w-2*defaultShapeInsetLRPt) + 2*defaultShapeInsetTBPt
	}
	// A label's box is as wide as its text (up to capW, where it wraps), so
	// short labels share a lane instead of stacking.
	labelWidth := func(text string) float64 {
		if w, err := textfit.MeasureStyledLineWidth(text, font, size, true); err == nil {
			return min(capW, float64(w)/types.EMUPerPoint+2*defaultShapeInsetLRPt+6)
		}
		return capW
	}
	var ends []float64
	for i, m := range ms {
		label := visualStr(m, "label")
		w := labelWidth(label)
		if n := need(label, w, true); n > l.laneNeed {
			l.laneNeed = n
			if n > c.h/2 {
				return l, i, false
			}
		}
		left := max(0.0, min(c.w-w, margin+visualNum(m, "position")*axisW-w/2))
		lane := 0
		for lane < len(ends) && left < ends[lane]+8 {
			lane++
		}
		if lane == len(ends) {
			ends = append(ends, 0)
		}
		ends[lane] = left + w
		l.lefts = append(l.lefts, left)
		l.widths = append(l.widths, w)
		l.laneOf = append(l.laneOf, lane)
	}
	l.lanes = len(ends)
	if k := spectrumClearStems(&l, ms, margin, axisW, c.w); k >= 0 {
		l.clash = k + 1
		return l, -1, false
	}
	l.endNeed = max(need(visualStr(v, "left_label"), c.w/2, true), need(visualStr(v, "right_label"), c.w/2, true))
	track := spectrumTrackPt(c, size)
	// The stem clearance is a preference: a block too tight for it keeps the
	// 8pt it always had rather than being refused.
	l.stemClear = spectrumStemMinClearPt
	if l.laneNeed*float64(l.lanes)+l.endNeed+track+9+5+4 > c.h {
		return l, -1, false
	}
	// The drawn block is the lanes with their gaps and the stem clearance; the
	// roomier stem is taken only when that whole block still fits.
	wanted := (track+8)/2 + spectrumStemClearPt + float64(l.lanes-1)*(l.laneNeed+6) + l.laneNeed
	if wanted <= c.h-l.endNeed-(track+9)-5-4 {
		l.stemClear = spectrumStemClearPt
	}
	return l, -1, true
}

// spectrumClearStems keeps a marker's stem out of the labels in lower lanes.
// A stem runs from its lane straight down to the axis, so any label below it
// that spans its x is struck through (two markers at one position put the
// upper stem through the lower label). Such a label is moved to sit beside the
// stem, on whichever side is free. It returns the index of a marker whose
// label cannot be cleared, or -1 (go-slide-creator-s6jpb).
func spectrumClearStems(l *spectrumLayout, ms []map[string]any, margin, axisW, frameW float64) int {
	x := make([]float64, len(ms))
	for i, m := range ms {
		x[i] = margin + visualNum(m, "position")*axisW
	}
	sc := &spectrumStemClearer{l: l, n: len(ms), x: x}
	for pass := 0; pass < len(ms)+1; pass++ {
		moved := false
		for k := range ms {
			for i := range ms {
				if !sc.stemCrossesLabel(i, k) {
					continue
				}
				// The stem of i crosses label k: put k beside it.
				best, found := sc.besideStem(k, i, frameW)
				if !found {
					return k
				}
				l.lefts[k] = best
				moved = true
			}
		}
		if !moved {
			return -1
		}
	}
	return -1
}

// spectrumStemClearPt is the stem a label's lowest lane keeps above its dot's
// edge: 8pt was hidden by the label's own bottom inset, so labels in the lane
// nearest the axis read as sitting on their dots while the upper lanes hung
// from long stems (go-slide-creator-jy4s9).
const (
	spectrumStemClearPt    = 20.0
	spectrumStemMinClearPt = 8.0
)

// spectrumStemPad is the clearance kept between a stem and a label.
const spectrumStemPad = 4.0

// spectrumStemClearer holds what spectrumClearStems tests a label move against:
// the layout, the marker count and each marker's stem x.
type spectrumStemClearer struct {
	l *spectrumLayout
	n int
	x []float64
}

// stemCrossesLabel reports whether the stem of marker i runs through the label
// of marker k, which sits in a lower lane.
func (sc *spectrumStemClearer) stemCrossesLabel(i, k int) bool {
	l := sc.l
	return l.laneOf[i] > l.laneOf[k] && sc.x[i] > l.lefts[k]-spectrumStemPad && sc.x[i] < l.lefts[k]+l.widths[k]+spectrumStemPad
}

func (sc *spectrumStemClearer) overlapsLane(k int, left float64) bool {
	l := sc.l
	for j := 0; j < sc.n; j++ {
		if j != k && l.laneOf[j] == l.laneOf[k] && left < l.lefts[j]+l.widths[j]+8 && l.lefts[j] < left+l.widths[k]+8 {
			return true
		}
	}
	return false
}

// coversStem reports whether a moved label would cover the stem of any marker
// in a higher lane.
func (sc *spectrumStemClearer) coversStem(k int, left float64) bool {
	l := sc.l
	for j := 0; j < sc.n; j++ {
		if j != k && l.laneOf[j] > l.laneOf[k] && sc.x[j] > left-spectrumStemPad && sc.x[j] < left+l.widths[k]+spectrumStemPad {
			return true
		}
	}
	return false
}

// besideStem finds the free position for label k beside the stem of marker i,
// nearest its current one.
func (sc *spectrumStemClearer) besideStem(k, i int, frameW float64) (best float64, found bool) {
	l := sc.l
	for _, left := range []float64{sc.x[i] - spectrumStemPad - l.widths[k], sc.x[i] + spectrumStemPad} {
		if left < 0 || left+l.widths[k] > frameW || sc.overlapsLane(k, left) || sc.coversStem(k, left) {
			continue
		}
		if !found || math.Abs(left-l.lefts[k]) < math.Abs(best-l.lefts[k]) {
			best, found = left, true
		}
	}
	return best, found
}

func drawConsultingSpectrum(c *consultingCanvas, v map[string]any) error {
	type indexed struct {
		m map[string]any
		i int
	}
	var order []indexed
	markers := visualItems(v, "markers")
	positioned := 0
	for _, raw := range markers {
		if _, ok := visualObj(raw)["position"]; ok {
			positioned++
		}
	}
	if positioned != 0 && positioned != len(markers) {
		return c.refusePath("/markers", "spectrum markers: give position on every marker or on none (none spaces them evenly in the order written)")
	}
	for i, raw := range markers {
		m := visualObj(raw)
		if positioned == 0 {
			// An ordinal scale: even spacing, in the order written.
			m = map[string]any{"label": m["label"], "position": (float64(i) + .5) / float64(len(markers))}
		}
		order = append(order, indexed{m, i})
	}
	sort.SliceStable(order, func(i, j int) bool {
		return visualNum(order[i].m, "position") < visualNum(order[j].m, "position")
	})
	ms := make([]map[string]any, len(order))
	for i, o := range order {
		ms[i] = o.m
	}
	margin := 55.0
	axisW := c.w - 2*margin
	if axisW <= 0 {
		return c.refuse("spectrum axis has no usable width")
	}
	var lay spectrumLayout
	fit := false
	ladder := c.spectrumLadder()
	for _, size := range ladder {
		var bad int
		lay, bad, fit = spectrumMeasure(c, v, ms, size, margin, axisW)
		if fit {
			break
		}
		if bad >= 0 && size == ladder[len(ladder)-1] {
			return c.refusePath(fmt.Sprintf("/markers/%d/label", order[bad].i), fmt.Sprintf("spectrum marker %q needs %.0fpt at %.0fpt type but a lane holds %.0fpt; shorten the label", visualStr(ms[bad], "label"), lay.laneNeed, lay.size, c.h/2))
		}
	}
	if !fit && lay.clash > 0 {
		return c.refusePath(fmt.Sprintf("/markers/%d/position", order[lay.clash-1].i), fmt.Sprintf("spectrum marker %q sits where another marker's stem must cross its label; move one of the markers apart", visualStr(ms[lay.clash-1], "label")))
	}
	if !fit {
		return c.refuse(fmt.Sprintf("spectrum marker labels need %d readable lanes", lay.lanes))
	}
	// The block grows to the frame: every stem lengthens by the same growth
	// (capped), the slack left over sits 45/55 above and below the axis.
	track := spectrumTrackPt(c, lay.size)
	dot := track + 8
	lanes := float64(lay.lanes)
	topGap := dot/2 + lay.stemClear
	base := topGap + (lanes-1)*(lay.laneNeed+6) + lay.laneNeed
	avail := c.h - lay.endNeed - (track + 9) - 5 - 4
	growth := max(0, min((avail-base)/lanes, 3*lay.laneNeed))
	pitch := lay.laneNeed + 6 + growth
	axisY := 4 + (avail-base-growth*lanes)*.45 + base + growth*lanes
	mid := axisY + track/2
	if err := c.shapeFill(margin, axisY, axisW, track, "rect", neutralToneFor(c.ctx, 25).fillJSON(), nil); err != nil {
		return err
	}
	if err := c.textAligned(0, axisY+track+4, c.w/2, lay.endNeed, "l", []textPara{visualP(visualStr(v, "left_label"), lay.size, true)}); err != nil {
		return err
	}
	if err := c.textAligned(c.w/2, axisY+track+4, c.w/2, lay.endNeed, "r", []textPara{visualP(visualStr(v, "right_label"), lay.size, true)}); err != nil {
		return err
	}
	for i, m := range ms {
		x := margin + visualNum(m, "position")*axisW
		bottom := axisY - topGap + dot/2 - growth - float64(lay.laneOf[i])*pitch
		color := "dk1"
		bold := visualStr(v, "highlight") == visualStr(m, "label")
		if bold {
			color = c.ctx.DefaultAccent()
		}
		if err := c.rule(x-1, bottom, 2, mid-bottom, color); err != nil {
			return err
		}
		if err := c.shape(x-dot/2, mid-dot/2, dot, dot, "ellipse", color, nil); err != nil {
			return err
		}
		if err := c.textAnchored(lay.lefts[i], bottom-lay.laneNeed, lay.widths[i], lay.laneNeed, "b", "ctr", []textPara{visualP(visualStr(m, "label"), lay.size, true)}); err != nil {
			return err
		}
	}
	return nil
}

func consultingUnitInterval() *Schema {
	s := NumberSchema(0, 1)
	s.raw.Minimum = float64Ptr(0)
	s.raw.Maximum = float64Ptr(1)
	return s
}
