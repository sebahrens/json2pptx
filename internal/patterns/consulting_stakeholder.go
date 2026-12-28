package patterns

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

func init() {
	point := visualObject(map[string]*Schema{"label": visualString(70), "x": NumberSchema(0, 100), "y": NumberSchema(0, 100), "size": NumberSchema(1, 40), "status": EnumSchema("supporter", "neutral", "sceptical", "blocker")}, "label", "x", "y", "status")
	point.raw.Properties["x"].raw.Minimum = float64Ptr(0)
	point.raw.Properties["y"].raw.Minimum = float64Ptr(0)
	Default().Register(&consultingPattern{name: "stakeholder-map", useWhen: "Prefer this for influence/interest positions with explicit stakeholder stance and size; use matrix-2x2 instead for a generic strategic portfolio.", category: "structural", keywords: []string{"stakeholder map", "influence interest", "stakeholder stance"}, rationale: "Position, size and explicit supporter/neutral/sceptical/blocker stance", description: "Stakeholders positioned by influence and interest, sized by explicit diameter and colored by supporter/neutral/sceptical/blocker stance", valuesSchema: visualObject(map[string]*Schema{"points": visualArray(point, 2, 12), "x_axis_label": visualString(60), "y_axis_label": visualString(60), "quadrant_labels": ArraySchema(StringSchema(stakeholderQuadrantMax), 4, 4).WithDescription("Quadrant names clockwise from the top left; \"\" omits one. Default, for x = interest and y = influence: Keep satisfied, Manage closely, Keep informed, Monitor")}, "points", "x_axis_label", "y_axis_label"), example: map[string]any{"x_axis_label": "Interest", "y_axis_label": "Influence", "points": []any{map[string]any{"label": "Sponsor", "x": 80.0, "y": 85.0, "size": 20.0, "status": "supporter"}, map[string]any{"label": "Operations", "x": 35.0, "y": 60.0, "size": 12.0, "status": "neutral"}, map[string]any{"label": "Controls", "x": 70.0, "y": 25.0, "size": 16.0, "status": "blocker"}}}, draw: drawConsultingStakeholder})
}

type stakeholderBox struct{ x, y, w, h float64 }

func (a stakeholderBox) intersects(b stakeholderBox) bool {
	return a.x < b.x+b.w && a.x+a.w > b.x && a.y < b.y+b.h && a.y+a.h > b.y
}

const (
	stakeholderQuadrantMax = 30
	stakeholderYStripPt    = 30.0 // rotated influence title
	stakeholderXRowPt      = 34.0 // interest title
	stakeholderLegendRowPt = 30.0
	stakeholderNamePt      = 30.0 // quadrant name box
	stakeholderLabelPt     = 14.0 // preferred point label and axis title size
	stakeholderFloorPt     = 12.0
)

// stakeholderQuadrantNames returns the names of the four quadrants clockwise
// from the top left, and whether the author wrote them. The defaults are the
// standard engagement names for interest across and influence up; the two
// mixed quadrants swap when the author runs the axes the other way round.
func stakeholderQuadrantNames(v map[string]any) ([]string, bool) {
	if names := visualStrings(v, "quadrant_labels"); len(names) == 4 {
		return names, true
	}
	names := []string{"Keep satisfied", "Manage closely", "Keep informed", "Monitor"}
	x, y := strings.ToLower(visualStr(v, "x_axis_label")), strings.ToLower(visualStr(v, "y_axis_label"))
	if (strings.Contains(x, "influence") || strings.Contains(x, "power")) && strings.Contains(y, "interest") {
		names[0], names[2] = names[2], names[0]
	}
	return names, false
}

// drawConsultingStakeholder draws the map at the preferred label size, then at
// the floor; default quadrant names give way only when the points leave no
// room for them.
func drawConsultingStakeholder(c *consultingCanvas, v map[string]any) error {
	names, authored := stakeholderQuadrantNames(v)
	tries := []struct {
		pt    float64
		names []string
	}{{stakeholderLabelPt, names}, {stakeholderFloorPt, names}}
	if !authored {
		tries = append(tries, struct {
			pt    float64
			names []string
		}{stakeholderFloorPt, nil})
	}
	base := len(c.layers)
	var err error
	for _, try := range tries {
		c.layers = c.layers[:base]
		if err = drawStakeholderAt(c, v, try.pt, try.names); err == nil {
			return nil
		}
	}
	return err
}

func drawStakeholderAt(c *consultingCanvas, v map[string]any, labelPt float64, names []string) error {
	left, top := stakeholderYStripPt, 0.0
	plotW, plotH := c.w-left, c.h-stakeholderXRowPt-stakeholderLegendRowPt
	if plotW <= 0 || plotH <= 0 {
		return c.refuse("stakeholder plot has no usable area")
	}
	if err := c.shape(left, top, plotW, plotH, "rect", "lt2", nil); err != nil {
		return err
	}
	if err := c.rule(left+plotW/2, top, 1, plotH, "dk1"); err != nil {
		return err
	}
	if err := c.rule(left, top+plotH/2, plotW, 1, "dk1"); err != nil {
		return err
	}
	if err := drawStakeholderAxisTitles(c, v, left, top, plotW, plotH); err != nil {
		return err
	}
	nameBoxes, nameBand, err := drawStakeholderNames(c, names, left, top, plotW, plotH)
	if err != nil {
		return err
	}
	points := visualItems(v, "points")
	// Marker centres use an inset domain inside the plot. Its midpoint and
	// ordering stay fixed, while 0 and 100 remain valid without letting the
	// largest authored marker leave the plot or cover a quadrant name.
	maxRadius := 0.0
	for _, raw := range points {
		diameter := visualNum(visualObj(raw), "size")
		if diameter == 0 {
			diameter = 14
		}
		maxRadius = max(maxRadius, diameter/2)
	}
	inset := maxRadius + 4
	pointW, pointH := plotW-2*inset, plotH-2*(inset+nameBand)
	if pointW <= 0 || pointH <= 0 {
		return c.refuse("stakeholder plot is too short for the authored marker diameters and axis clearances")
	}
	circles := make([]stakeholderBox, len(points))
	used := map[string]bool{}
	for i, raw := range points {
		p := visualObj(raw)
		diam := visualNum(p, "size")
		if diam == 0 {
			diam = 14
		}
		x := left + inset + visualNum(p, "x")/100*pointW
		y := top + inset + nameBand + (1-visualNum(p, "y")/100)*pointH
		circles[i] = stakeholderBox{x - diam/2, y - diam/2, diam, diam}
		used[visualStr(p, "status")] = true
	}
	for i, circle := range circles {
		for _, other := range circles[i+1:] {
			if circle.intersects(other) {
				return c.refuse("stakeholder markers overlap; move the points or reduce their explicit diameters")
			}
		}
	}
	colors := map[string]string{"supporter": statusPalette.Green, "neutral": statusPalette.Neutral, "sceptical": statusPalette.Amber, "blocker": statusPalette.Red}
	plot := stakeholderBox{left, top, plotW, plotH}
	axes := []stakeholderBox{{left + plotW/2, top, 1, plotH}, {left, top + plotH/2, plotW, 1}}
	placed := append([]stakeholderBox{}, nameBoxes...)
	for i, raw := range points {
		p := visualObj(raw)
		circle := circles[i]
		if err := c.shape(circle.x, circle.y, circle.w, circle.h, stakeholderMark(visualStr(p, "status")), colors[visualStr(p, "status")], nil); err != nil {
			return err
		}
		label, err := placeStakeholderLabel(c, visualStr(p, "label"), labelPt, plot, circle, circles, placed, axes)
		if err != nil {
			return err
		}
		placed = append(placed, label)
		if err := c.text(label.x, label.y, label.w, label.h, []textPara{visualP(visualStr(p, "label"), labelPt, false)}); err != nil {
			return err
		}
	}
	return drawStakeholderLegend(c, used, colors, left+plotW/2)
}

// drawStakeholderAxisTitles sets the influence title turned beside the plot
// and the interest title under it.
func drawStakeholderAxisTitles(c *consultingCanvas, v map[string]any, left, top, plotW, plotH float64) error {
	// The influence title reads bottom to top beside the plot; only the text
	// is turned, so its arrow points up.
	yTitle := textBox{Paragraphs: []textPara{visualP(visualStr(v, "y_axis_label")+" →", stakeholderLabelPt, true)}, Align: "ctr", VerticalAlign: "ctr", Vert: "vert270"}
	yTitle.Paragraphs[0].Align = "ctr"
	if textW, err := textfit.MeasureStyledLineWidth(yTitle.Paragraphs[0].Content, c.ctx.Theme.BodyFont, stakeholderLabelPt, true); err != nil {
		return err
	} else if float64(textW)/types.EMUPerPoint+2*heatmapTextInsetPt > plotH {
		return c.refuse("stakeholder y_axis_label is longer than the plot is tall")
	}
	var zero, side = 0.0, defaultShapeInsetTBPt / 2
	yTitle.InsetLeft, yTitle.InsetRight, yTitle.InsetTop, yTitle.InsetBottom = &side, &side, &zero, &zero
	if err := c.shape(0, top, stakeholderYStripPt, plotH, "rect", "none", yTitle.json()); err != nil {
		return err
	}
	xTitle := visualP(visualStr(v, "x_axis_label")+" →", stakeholderLabelPt, true)
	xTitle.Align = "ctr"
	// Its box hugs the words: a box as wide as the plot reads as a heading to
	// the writer's type growth, which would set it larger than the y title.
	xWidth, err := textfit.MeasureStyledLineWidth(xTitle.Content, c.ctx.Theme.BodyFont, stakeholderLabelPt, true)
	if err != nil {
		return err
	}
	xw := min(float64(xWidth)/types.EMUPerPoint*1.15+2*defaultShapeInsetLRPt+1, plotW)
	if err := c.textBand(left+(plotW-xw)/2, top+plotH, xw, stakeholderXRowPt, "ctr", xTitle); err != nil {
		return err
	}
	return nil
}

// drawStakeholderNames sets the quadrant names and returns their boxes and the
// band they take from the marker domain.
func drawStakeholderNames(c *consultingCanvas, names []string, left, top, plotW, plotH float64) ([]stakeholderBox, float64, error) {
	// Quadrant names sit in the outer corners and are kept clear of markers
	// and point labels.
	var nameBoxes []stakeholderBox
	nameBand := 0.0
	for i, name := range names {
		if strings.TrimSpace(name) == "" {
			continue
		}
		measured, err := textfit.MeasureStyledLineWidth(name, c.ctx.Theme.BodyFont, stakeholderFloorPt, true)
		if err != nil {
			return nil, 0, err
		}
		width := min(float64(measured)/types.EMUPerPoint*1.1+2*defaultShapeInsetLRPt+1, plotW/2-1)
		box := stakeholderBox{left, top, width, stakeholderNamePt}
		align := "l"
		if i == 1 || i == 2 { // right-hand quadrants
			box.x, align = left+plotW-width, "r"
		}
		if i >= 2 { // bottom quadrants
			box.y = top + plotH - stakeholderNamePt
		}
		para := visualP(name, stakeholderFloorPt, true)
		para.Align = align
		if err := c.textBand(box.x, box.y, box.w, box.h, align, para); err != nil {
			return nil, 0, err
		}
		nameBoxes = append(nameBoxes, box)
		nameBand = stakeholderNamePt
	}
	return nameBoxes, nameBand, nil
}

// drawStakeholderLegend sets the stances in use as one compact group centred
// under the plot.
func drawStakeholderLegend(c *consultingCanvas, used map[string]bool, colors map[string]string, centre float64) error {
	const mark, markGap, itemGap = 10.0, 1.0, 14.0
	var statuses []string
	var widths []float64
	total := 0.0
	for _, status := range []string{"supporter", "neutral", "sceptical", "blocker"} {
		if !used[status] {
			continue
		}
		measured, err := textfit.MeasureLineWidth(status, c.ctx.Theme.BodyFont, stakeholderFloorPt)
		if err != nil {
			return err
		}
		w := float64(measured)/types.EMUPerPoint*1.1 + 2*defaultShapeInsetLRPt + 1
		statuses, widths = append(statuses, status), append(widths, w)
		total += mark + markGap + w
	}
	total += itemGap * float64(max(len(statuses)-1, 0))
	x, y := max(min(centre-total/2, c.w-total), 0), c.h-stakeholderLegendRowPt
	for i, status := range statuses {
		if err := c.shape(x, y+(stakeholderLegendRowPt-mark)/2, mark, mark, stakeholderMark(status), colors[status], nil); err != nil {
			return err
		}
		if err := c.textBand(x+mark+markGap, y, widths[i], stakeholderLegendRowPt, "l", visualP(status, stakeholderFloorPt, false)); err != nil {
			return err
		}
		x += mark + markGap + widths[i] + itemGap
	}
	return nil
}

// stakeholderMark gives the sceptical stance its own shape as well as its own
// colour, so it reads in greyscale and for colour-blind readers.
func stakeholderMark(status string) string {
	if status == "sceptical" {
		return "diamond"
	}
	return "ellipse"
}
func placeStakeholderLabel(c *consultingCanvas, text string, labelPt float64, plot, circle stakeholderBox, circles, placed, axes []stakeholderBox) (stakeholderBox, error) {
	width := min(170.0, c.w/3)
	measured, err := textfit.MeasureLineWidth(text, c.ctx.Theme.BodyFont, labelPt)
	if err != nil {
		return stakeholderBox{}, err
	}
	width = min(width, float64(measured)/types.EMUPerPoint+2*defaultShapeInsetLRPt+1)
	raw := textBox{Paragraphs: []textPara{visualP(text, labelPt, false)}}.json()
	height := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, width-2*defaultShapeInsetLRPt) + 2*defaultShapeInsetTBPt
	x, y := circle.x+circle.w/2, circle.y+circle.h/2
	candidates := []stakeholderBox{{circle.x + circle.w + 3, y - height/2, width, height}, {circle.x - width - 3, y - height/2, width, height}, {x - width/2, circle.y - height - 3, width, height}, {x - width/2, circle.y + circle.h + 3, width, height}}
	// A label clear of the two axis lines is preferred; one across a line is
	// still better than none.
	for _, avoid := range [][]stakeholderBox{axes, nil} {
		for _, candidate := range candidates {
			if candidate.x < plot.x || candidate.y < plot.y || candidate.x+candidate.w > plot.x+plot.w || candidate.y+candidate.h > plot.y+plot.h {
				continue
			}
			clear := true
			for _, obstacle := range append(append(append([]stakeholderBox{}, circles...), placed...), avoid...) {
				if candidate.intersects(obstacle) {
					clear = false
					break
				}
			}
			if clear {
				return candidate, nil
			}
		}
	}
	return stakeholderBox{}, c.refuse(fmt.Sprintf("stakeholder label %q cannot fit clear of points and other labels at %gpt; move points or use fewer labels", text, labelPt))
}

// textBand is one line in a low band: heatmapTextInsetPt top and bottom
// margins in place of the uniform ones, measured and written with them.
func (c *consultingCanvas) textBand(x, y, w, h float64, align string, line textPara) error {
	line.Align = align
	raw := withTextInsetSides(textOf(align, "ctr", line), heatmapTextInsetPt, "inset_top", "inset_bottom")
	need := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*defaultShapeInsetLRPt) + 2*heatmapTextInsetPt
	if need > h+.1 {
		return c.refuse(fmt.Sprintf("text %q needs %.0fpt at its written readable size but only %.0fpt is allocated", line.Content, need, h))
	}
	return c.shape(x, y, w, h, "rect", "none", raw)
}
