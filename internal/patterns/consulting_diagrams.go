package patterns

import (
	"fmt"
	"math"
)

// Two drawn exhibits no other pattern carries (go-slide-creator-kqxee):
//
//	iceberg     a tip above a waterline and a larger mass under it, each with
//	            its own callouts: what is seen against what drives it
//	layer-flow  stacked blocks (a label tab and rows each) with an arrow from
//	            one to the next, and an optional lead column feeding the stack
//
// Both are native shapes, theme colours only, with every text measured at its
// written size before a shape is emitted.

const (
	icebergMaxVisible = 4
	icebergMaxHidden  = 7
	icebergLabelPt    = 14.0
	icebergDetailPt   = 12.0
	icebergHeadPt     = 14.0
	icebergMinGraphic = 150.0
	icebergRowGap     = 6.0
)

func init() {
	item := visualObject(map[string]*Schema{"label": visualString(60), "detail": StringSchema(140)}, "label")
	Default().Register(&consultingPattern{
		name:        "iceberg",
		useWhen:     "Prefer this when the point is that the visible part of something (results, symptoms, costs) rests on a larger hidden part (people, process, culture, causes), each side with its own callouts; use pyramid for ranked tiers and driver-tree for a metric decomposed into drivers.",
		category:    "structural",
		keywords:    []string{"iceberg", "hidden vs visible", "visible and hidden", "above and below the surface", "tip of the iceberg", "waterline", "hidden factors", "hidden costs", "hidden part", "below the surface", "visible part", "what lies beneath"},
		rationale:   "A tip above a waterline and a larger mass below it, each with callouts",
		description: "Iceberg: 1-4 visible callouts beside the tip above the waterline and 2-7 hidden callouts beside the mass below it; an optional share (the hidden part, in percent) is written in the mass; 12-14pt text with measured refusal",
		valuesSchema: visualObject(map[string]*Schema{
			"visible":       visualArray(item, 1, icebergMaxVisible).WithDescription("Callouts for what is seen above the waterline (1-4): label, optional detail"),
			"hidden":        visualArray(item, 2, icebergMaxHidden).WithDescription("Callouts for what drives it below the waterline (2-7): label, optional detail"),
			"visible_label": StringSchema(40).WithDescription("Heading over the visible callouts (default Visible)"),
			"hidden_label":  StringSchema(40).WithDescription("Heading over the hidden callouts (default Hidden)"),
			"hidden_share":  IntegerSchema(1, 99).WithDescription("The hidden part's share in percent, written in the mass (70 shows 70%)"),
		}, "visible", "hidden"),
		example: map[string]any{
			"visible_label": "What the board sees", "hidden_label": "What decides the outcome", "hidden_share": 70.0,
			"visible": []any{
				map[string]any{"label": "Pilot results", "detail": "Four pilots hit their target"},
				map[string]any{"label": "Tool roll-out", "detail": "Licences live in every region"},
			},
			"hidden": []any{
				map[string]any{"label": "New roles and owners", "detail": "Who runs the service day to day"},
				map[string]any{"label": "Redesigned workflows", "detail": "How work changes around the tool"},
				map[string]any{"label": "Skills and training", "detail": "What teams need to learn first"},
			},
		},
		draw: drawIceberg,
	})
	layer := visualObject(map[string]*Schema{
		"label": visualString(32),
		"text":  StringSchema(170).WithDescription("One line across the block when it has no rows"),
		"rows": visualArray(visualObject(map[string]*Schema{
			"name": StringSchema(40),
			"text": visualString(150),
		}, "text"), 1, 4).WithDescription("Up to four rows in the block: an optional name and its text"),
	}, "label")
	Default().Register(&consultingPattern{
		name:        "layer-flow",
		useWhen:     "Prefer this when 2-5 stacked blocks run in one direction with an arrow from each to the next (support functions then core functions, setup then deploy then scale), each block a label with rows or one line, optionally fed by a lead column; use arch-stack for a technology stack without direction and process-flow for single-line steps.",
		category:    "structural",
		keywords:    []string{"layered architecture", "layers with arrows", "support to core", "support functions core functions", "block flow", "blocks with an arrow", "feeds the core", "layered model", "setup then deploy", "supporting capability", "supporting capabilities", "feeds core", "feeds the core", "support then core", "support functions then core", "layers with an arrow"},
		rationale:   "Stacked labelled blocks with an arrow from each to the next and an optional lead column",
		description: "Layer flow: 2-5 stacked blocks, each a label tab with 1-4 name+text rows or one line, a down arrow from each block to the next, and an optional lead column (label and 1-4 lines) pointing into the stack; 12-14pt text with measured refusal",
		valuesSchema: visualObject(map[string]*Schema{
			"layers": visualArray(layer, 2, 5).WithDescription("Blocks from first to last; the arrow runs down the stack and the last block takes the accent"),
			"lead": visualObject(map[string]*Schema{
				"label": visualString(30),
				"items": visualArray(visualString(90), 1, 4),
			}, "label", "items").WithDescription("Optional column at the left feeding the whole stack"),
		}, "layers"),
		example: map[string]any{
			"layers": []any{
				map[string]any{"label": "Support functions", "rows": []any{
					map[string]any{"name": "HR", "text": "Faster sourcing and better hit-rate"},
					map[string]any{"name": "IT", "text": "Leaner tech operations and delivery"},
				}},
				map[string]any{"label": "Core functions", "rows": []any{
					map[string]any{"name": "Underwriting", "text": "Quicker review and response"},
					map[string]any{"name": "Marketing", "text": "Personalised campaigns at scale"},
				}},
			},
		},
		draw: drawLayerFlow,
	})
}

// measureTight is the height a text needs in a box w wide, with the heatmap
// text insets, at its written sizes.
func (c *consultingCanvas) measureTight(w float64, lines []textPara) float64 {
	raw := withTextInsetSides(textOf("l", "ctr", lines...), heatmapTextInsetPt, "inset_top", "inset_bottom")
	return math.Ceil(shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*defaultShapeInsetLRPt) + 2*heatmapTextInsetPt)
}

// boxText places a shape holding text, measured first. align is l, ctr or r
// and anchor t, ctr or b.
func (c *consultingCanvas) boxText(x, y, w, h float64, geometry string, fill fillTone, align, anchor string, lines []textPara) error {
	raw := withTextInsetSides(textOf(align, anchor, lines...), heatmapTextInsetPt, "inset_top", "inset_bottom")
	if need := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*defaultShapeInsetLRPt) + 2*heatmapTextInsetPt; need > h+.1 {
		return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", need, h))
	}
	return c.shapeFill(x, y, w, h, geometry, fill.fillJSON(), raw)
}

type icebergRow struct {
	label, detail string
	need          float64
}

func icebergRows(c *consultingCanvas, v map[string]any, key string, w float64) ([]icebergRow, float64) {
	var rows []icebergRow
	total := 0.0
	for _, raw := range visualItems(v, key) {
		it := visualObj(raw)
		r := icebergRow{label: visualStr(it, "label"), detail: visualStr(it, "detail")}
		r.need = c.measureTight(w, icebergParas(r))
		rows = append(rows, r)
		total += r.need
	}
	return rows, total
}

func icebergParas(r icebergRow) []textPara {
	lines := []textPara{visualP(r.label, icebergLabelPt, true)}
	if r.detail != "" {
		lines = append(lines, visualP(r.detail, icebergDetailPt, false))
	}
	return lines
}

// icebergGeometry is the drawn berg: the tip's apex, the waterline, and the
// half-widths that the callout leaders attach to.
type icebergGeometry struct {
	cx, top, waterline, bottom float64
	tipHalf, bodyTop, bodyBot  float64
}

// edgeX is the x of the berg's outline at height y, so a leader starts on the
// ice rather than in the water.
func (g icebergGeometry) edgeX(y float64) float64 {
	if y <= g.waterline {
		f := math.Max(0, math.Min(1, (y-g.top)/(g.waterline-g.top)))
		return g.cx + g.tipHalf*f
	}
	f := math.Max(0, math.Min(1, (y-g.waterline)/(g.bottom-g.waterline)))
	return g.cx + g.bodyTop - (g.bodyTop-g.bodyBot)*f
}

func drawIceberg(c *consultingCanvas, v map[string]any) error {
	const gapX = 22.0
	graphicW := math.Max(icebergMinGraphic, math.Min(c.w*.34, 300))
	listX := graphicW + gapX
	listW := c.w - listX
	if listW < 220 {
		return c.refuse("iceberg needs 220pt for its callouts beside the graphic")
	}
	vis, visNeed := icebergRows(c, v, "visible", listW-18)
	hid, hidNeed := icebergRows(c, v, "hidden", listW-18)
	headNeed := c.measureTight(listW, []textPara{visualP("Hidden", icebergHeadPt, true)})
	visBlock := visNeed + headNeed + icebergRowGap*float64(len(vis)-1)
	hidBlock := hidNeed + headNeed + icebergRowGap*float64(len(hid)-1)
	if visBlock+hidBlock > c.h {
		return c.refuse(fmt.Sprintf("iceberg callouts need %.0fpt at their written size but the frame holds %.0fpt", visBlock+hidBlock, c.h))
	}
	// The waterline splits the frame in proportion to what each side holds, so
	// the tip is small when little is seen and the mass large when much hides.
	spare := c.h - visBlock - hidBlock
	waterline := visBlock + spare*visBlock/(visBlock+hidBlock)
	g := icebergGeometry{cx: graphicW / 2, top: 2, waterline: waterline, bottom: c.h, tipHalf: graphicW * .2, bodyTop: graphicW * .46, bodyBot: graphicW * .32}

	accent := c.ctx.DefaultAccent()
	water := fillTone{Color: accent, LumMod: 20000, LumOff: 80000}
	mass := fillTone{Color: accent, LumMod: 60000, LumOff: 40000}
	tip := fillTone{Color: "dk1", LumMod: 15000, LumOff: 85000}
	if err := c.shapeFill(0, waterline, graphicW, c.h-waterline, "rect", water.fillJSON(), nil); err != nil {
		return err
	}
	if err := c.shapeFill(g.cx-g.bodyTop, waterline, 2*g.bodyTop, c.h-waterline-2, "flowChartManualOperation", mass.fillJSON(), nil); err != nil {
		return err
	}
	if err := c.shapeFill(g.cx-g.tipHalf, g.top, 2*g.tipHalf, waterline-g.top, "triangle", tip.fillJSON(), nil); err != nil {
		return err
	}
	if err := c.rule(0, waterline-.75, c.w, 1.5, accent); err != nil {
		return err
	}
	if share := int(visualNum(v, "hidden_share")); share > 0 {
		p := visualP(fmt.Sprintf("%d%%", share), 28, true)
		p.Color, p.Align = heatmapInk(c.ctx, mass, 0), "ctr"
		if err := c.boxText(g.cx-g.bodyBot, waterline+(c.h-waterline)/2-22, 2*g.bodyBot, 44, "rect", fillTone{Color: "none"}, "ctr", "ctr", []textPara{p}); err != nil {
			return err
		}
	}
	vLabel, hLabel := visualStr(v, "visible_label"), visualStr(v, "hidden_label")
	if vLabel == "" {
		vLabel = "Visible"
	}
	if hLabel == "" {
		hLabel = "Hidden"
	}
	if err := icebergList(c, g, vis, vLabel, listX, listW, 0, waterline, headNeed); err != nil {
		return err
	}
	return icebergList(c, g, hid, hLabel, listX, listW, waterline, c.h, headNeed)
}

// icebergList stacks a heading and its callouts in y0..y1, each callout led
// to the berg's edge by a hairline ending in a dot.
func icebergList(c *consultingCanvas, g icebergGeometry, rows []icebergRow, heading string, x, w, y0, y1, headH float64) error {
	accent := c.ctx.DefaultAccent()
	used := headH + icebergRowGap*float64(len(rows)-1)
	for _, r := range rows {
		used += r.need
	}
	pad := math.Min((y1-y0-used)/float64(len(rows)+1), 14)
	y := y0 + math.Max(0, (y1-y0-used-pad*float64(len(rows)-1))/2)
	hp := visualP(heading, icebergHeadPt, true)
	hp.Color = accent
	if err := c.textTight(x, y, w, headH, []textPara{hp}); err != nil {
		return err
	}
	y += headH
	for _, r := range rows {
		cy := y + math.Min(r.need/2, 16)
		ex := g.edgeX(math.Max(g.top+6, math.Min(cy, y1-6)))
		if err := c.rule(ex, cy-.5, x+6-ex, 1, "dk1"); err != nil {
			return err
		}
		if err := c.shapeFill(x+2, cy-3.5, 7, 7, "ellipse", visualRaw(accent), nil); err != nil {
			return err
		}
		if err := c.textTight(x+16, y, w-16, r.need, icebergParas(r)); err != nil {
			return err
		}
		y += r.need + icebergRowGap + pad
	}
	return nil
}

// ---- layer-flow ----

type layerRow struct {
	name, text string
	h          float64
}

type layerBlock struct {
	label string
	rows  []layerRow
	h     float64
}

// layerFlowMeasure sizes every block: its rows at the written 14pt, each at
// least 34pt tall, and the tab label.
func layerFlowMeasure(c *consultingCanvas, layers []any, tabW, rowsW, nameW, rowGap float64) []layerBlock {
	blocks := make([]layerBlock, len(layers))
	for i, raw := range layers {
		l := visualObj(raw)
		b := layerBlock{label: visualStr(l, "label")}
		rows := visualItems(l, "rows")
		if len(rows) == 0 {
			rows = []any{map[string]any{"text": visualStr(l, "text")}}
		}
		for _, rr := range rows {
			r := visualObj(rr)
			lr := layerRow{name: visualStr(r, "name"), text: visualStr(r, "text")}
			lr.h = c.measureTight(rowsW-nameW-8, []textPara{visualP(lr.text, 14, false)})
			if lr.name != "" {
				lr.h = math.Max(lr.h, c.measureTight(nameW-4, []textPara{visualP(lr.name, 14, true)}))
			}
			lr.h = math.Max(lr.h, 34)
			b.rows = append(b.rows, lr)
			b.h += lr.h
		}
		b.h += rowGap * float64(len(b.rows)-1)
		b.h = math.Max(b.h, c.measureTight(tabW, []textPara{visualP(b.label, 14, true)}))
		blocks[i] = b
	}
	return blocks
}

func drawLayerFlow(c *consultingCanvas, v map[string]any) error {
	const (
		arrowGap = 22.0
		rowGap   = 4.0
		leadTip  = 26.0
		colGap   = 12.0
	)
	lead := visualObj(v["lead"])
	stackX, leadW := 0.0, 0.0
	if lead != nil {
		leadW = math.Min(math.Max(c.w*.24, 170), 240)
		stackX = leadW + colGap
	}
	stackW := c.w - stackX
	tabW := math.Min(math.Max(stackW*.22, 120), 200)
	rowsX := tabW + colGap
	rowsW := stackW - rowsX
	layers := visualItems(v, "layers")
	nameW := 0.0
	for _, raw := range layers {
		for _, rr := range visualItems(visualObj(raw), "rows") {
			if visualStr(visualObj(rr), "name") != "" {
				nameW = math.Min(rowsW*.3, 150)
			}
		}
	}
	blocks := layerFlowMeasure(c, layers, tabW, rowsW, nameW, rowGap)
	total := arrowGap * float64(len(blocks)-1)
	for _, b := range blocks {
		total += b.h
	}
	if total > c.h {
		return c.refuse(fmt.Sprintf("layers need %.0fpt at their written size but the frame holds %.0fpt", total, c.h))
	}
	extra := math.Min((c.h-total)/float64(len(blocks)), 40)
	accent := c.ctx.DefaultAccent()
	tones, inks := journeyMaturityLadder(c.ctx, accent, len(blocks), len(blocks)-1, "")
	rowFill := fillTone{Color: "dk1", LumMod: 10000, LumOff: 90000}
	y := math.Max(0, (c.h-total-extra*float64(len(blocks)))/3)
	top := y
	for i, b := range blocks {
		bh := b.h + extra
		tab := visualP(b.label, 14, true)
		tab.Color = inks[i]
		if err := c.boxText(stackX, y, tabW, bh, "rect", tones[i], "l", "ctr", []textPara{tab}); err != nil {
			return err
		}
		per := (bh - rowGap*float64(len(b.rows)-1)) / float64(len(b.rows))
		ry := y
		for _, r := range b.rows {
			if err := c.shapeFill(stackX+rowsX, ry, rowsW, per, "rect", rowFill.fillJSON(), nil); err != nil {
				return err
			}
			if r.name != "" {
				if err := c.textTight(stackX+rowsX+4, ry, nameW-4, per, []textPara{visualP(r.name, 14, true)}); err != nil {
					return err
				}
			}
			if err := c.textTight(stackX+rowsX+nameW+4, ry, rowsW-nameW-8, per, []textPara{visualP(r.text, 14, false)}); err != nil {
				return err
			}
			ry += per + rowGap
		}
		y += bh
		if i < len(blocks)-1 {
			if err := c.shapeFill(stackX+tabW/2-14, y+2, 28, arrowGap-4, "downArrow", tones[len(blocks)-1].fillJSON(), nil); err != nil {
				return err
			}
			y += arrowGap
		}
	}
	if lead == nil {
		return nil
	}
	return layerLead(c, lead, leadW, leadTip, top, y)
}

// layerLead is the column that feeds the stack: a pentagon pointing right
// into it, its label and lines in the flat part.
func layerLead(c *consultingCanvas, lead map[string]any, w, tip, top, bottom float64) error {
	fill := fillTone{Color: "dk1", LumMod: 25000, LumOff: 75000}
	if err := c.shapeFill(0, top, w, bottom-top, "homePlate", fill.fillJSON(), nil); err != nil {
		return err
	}
	ink := heatmapInk(c.ctx, fill, 0)
	head := visualP(visualStr(lead, "label"), 14, true)
	head.Color, head.SpaceAfter = ink, 6
	lines := []textPara{head}
	for _, it := range visualStrings(lead, "items") {
		p := visualP(it, 12, false)
		p.Color, p.SpaceAfter = ink, 6
		lines = append(lines, p)
	}
	return c.boxText(6, top+6, w-tip-8, bottom-top-12, "rect", fillTone{Color: "none"}, "l", "ctr", lines)
}
