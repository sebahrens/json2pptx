package patterns

import (
	"fmt"
	"sort"
)

func init() {
	for _, p := range consultingPositionedPatterns() {
		Default().Register(p)
	}
}
func consultingPositionedPatterns() []*consultingPattern {
	stop := visualObject(map[string]*Schema{"date": visualString(32), "title": visualString(80), "detail": StringSchema(180)}, "date", "title")
	marker := visualObject(map[string]*Schema{"label": visualString(70), "position": consultingUnitInterval()}, "label", "position")
	return []*consultingPattern{
		{name: "timeline-vertical", useWhen: "Prefer this for dated stops in a narrow column; use timeline-horizontal instead for a wide roadmap or date ranges.", category: "structural", exemplar: timelineVerticalExemplar, keywords: []string{"vertical timeline", "dated stops"}, rationale: "Dated stops on a native vertical spine", description: "3–8 dated stops on a vertical spine; measured 12pt text, single-sided or alternating", valuesSchema: visualObject(map[string]*Schema{"stops": visualArray(stop, 3, 8), "alternating": BooleanSchema(), "highlight": StringSchema(80)}, "stops"), example: map[string]any{"stops": []any{map[string]any{"date": "Q1", "title": "Align"}, map[string]any{"date": "Q2", "title": "Pilot"}, map[string]any{"date": "Q3", "title": "Scale"}}}, draw: drawConsultingTimeline},
		{name: "spectrum", useWhen: "Prefer this for positioned markers along one continuous axis; use matrix-2x2 instead when both dimensions carry meaning.", category: "structural", keywords: []string{"spectrum", "continuum", "positioning scale"}, rationale: "Explicitly positioned markers on a continuous axis", description: "A continuous axis with explicit endpoints and 2–6 positioned markers; colliding labels occupy separate measured lanes", valuesSchema: visualObject(map[string]*Schema{"left_label": visualString(60), "right_label": visualString(60), "markers": visualArray(marker, 2, 6), "highlight": StringSchema(70)}, "left_label", "right_label", "markers"), example: map[string]any{"left_label": "Centralised", "right_label": "Distributed", "markers": []any{map[string]any{"label": "Today", "position": .25}, map[string]any{"label": "Target", "position": .75}}, "highlight": "Target"}, draw: drawConsultingSpectrum},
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
		lines := []textPara{visualP(visualStr(stop, "date")+" · "+visualStr(stop, "title"), 12, true)}
		if detail := visualStr(stop, "detail"); detail != "" {
			lines = append(lines, visualP(detail, 12, false))
		}
		if err := c.text(x, y, w, row, lines); err != nil {
			return err
		}
	}
	return nil
}

// spectrumSizes is the type ladder of the spectrum: the largest size at which
// every marker label and both end labels fit the frame wins, so a short axis
// grows its type and a crowded one steps down to the 12pt floor.
var spectrumSizes = []float64{18, 14, 12}

// spectrumLayout is the measured geometry of one spectrum at one type size.
type spectrumLayout struct {
	size, labelW, laneNeed, endNeed float64
	lanes                           int
	lefts                           []float64 // label left edge per sorted marker
	laneOf                          []int
}

func spectrumMeasure(c *consultingCanvas, v map[string]any, ms []map[string]any, size, margin, axisW float64) (spectrumLayout, int, bool) {
	l := spectrumLayout{size: size, labelW: min(size*14.5, c.w/2)}
	font := c.ctx.Theme.BodyFont
	need := func(text string, w float64, bold bool) float64 {
		return shapeTextHeightPt(font, textOf("l", "ctr", visualP(text, size, bold)), w-2*defaultShapeInsetLRPt) + 2*defaultShapeInsetTBPt
	}
	var ends []float64
	for i, m := range ms {
		label := visualStr(m, "label")
		if n := need(label, l.labelW, true); n > l.laneNeed {
			l.laneNeed = n
			if n > c.h/2 {
				return l, i, false
			}
		}
		left := max(0.0, min(c.w-l.labelW, margin+visualNum(m, "position")*axisW-l.labelW/2))
		lane := 0
		for lane < len(ends) && left < ends[lane]+8 {
			lane++
		}
		if lane == len(ends) {
			ends = append(ends, 0)
		}
		ends[lane] = left + l.labelW
		l.lefts = append(l.lefts, left)
		l.laneOf = append(l.laneOf, lane)
	}
	l.lanes = len(ends)
	l.endNeed = max(need(visualStr(v, "left_label"), c.w/2, true), need(visualStr(v, "right_label"), c.w/2, true))
	return l, -1, l.laneNeed*float64(l.lanes)+l.endNeed+8+5+4 <= c.h
}

func drawConsultingSpectrum(c *consultingCanvas, v map[string]any) error {
	type indexed struct {
		m map[string]any
		i int
	}
	var order []indexed
	for i, raw := range visualItems(v, "markers") {
		order = append(order, indexed{visualObj(raw), i})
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
	for _, size := range spectrumSizes {
		var bad int
		lay, bad, fit = spectrumMeasure(c, v, ms, size, margin, axisW)
		if fit {
			break
		}
		if bad >= 0 && size == spectrumSizes[len(spectrumSizes)-1] {
			return c.refusePath(fmt.Sprintf("/markers/%d/label", order[bad].i), fmt.Sprintf("spectrum marker %q needs %.0fpt at %.0fpt type but a lane holds %.0fpt; shorten the label", visualStr(ms[bad], "label"), lay.laneNeed, lay.size, c.h/2))
		}
	}
	if !fit {
		return c.refuse(fmt.Sprintf("spectrum marker labels need %d readable lanes", lay.lanes))
	}
	// The block grows to the frame: lanes stretch up to 4x their need, the
	// slack left over sits 45/55 above and below the axis.
	avail := c.h - lay.endNeed - 5 - 4 - 8
	laneH := min(avail/float64(lay.lanes), lay.laneNeed*4)
	slack := avail - laneH*float64(lay.lanes)
	axisY := 8 + slack*.45 + laneH*float64(lay.lanes)
	if err := c.rule(margin, axisY, axisW, 4, "dk1"); err != nil {
		return err
	}
	if err := c.textAligned(0, axisY+9, c.w/2, lay.endNeed, "l", []textPara{visualP(visualStr(v, "left_label"), lay.size, true)}); err != nil {
		return err
	}
	if err := c.textAligned(c.w/2, axisY+9, c.w/2, lay.endNeed, "r", []textPara{visualP(visualStr(v, "right_label"), lay.size, true)}); err != nil {
		return err
	}
	for i, m := range ms {
		x := margin + visualNum(m, "position")*axisW
		y := axisY - float64(lay.laneOf[i]+1)*laneH
		color := "dk1"
		bold := visualStr(v, "highlight") == visualStr(m, "label")
		if bold {
			color = c.ctx.DefaultAccent()
		}
		if err := c.rule(x, y+laneH, 1, axisY-y-laneH, color); err != nil {
			return err
		}
		if err := c.shape(x-6, axisY-4, 13, 13, "ellipse", color, nil); err != nil {
			return err
		}
		if err := c.textAnchored(lay.lefts[i], y, lay.labelW, laneH, "b", "l", []textPara{visualP(visualStr(m, "label"), lay.size, true)}); err != nil {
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
