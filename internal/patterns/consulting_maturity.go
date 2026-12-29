package patterns

import (
	"encoding/json"
	"fmt"

	"github.com/sebahrens/json2pptx/internal/jsonschema"
)

// maturity-ladder: 3-8 capabilities down the left, five maturity levels
// across, each capability's reached levels filled up to its current level
// (a tint ramp of the primary fill, the current level solid) and its target
// level outlined, with a key under the grid (go-slide-creator-ijhzk,
// go-slide-creator-l1okv).
//
//	Capability            1 Initial   2 Repeatable   3 Defined   4 Managed   5 Optimised
//	Access management     [reached ] [reached     ] [Current  ] [ target  ] [         ]
//	Incident response     [Current ] [            ] [ Target  ] [         ] [         ]
//	■ Current level   ■ Reached   ▭ Target

const (
	maturityLevels     = 5
	maturityMinRows    = 3
	maturityMaxRows    = 8
	maturityLabelMax   = 60
	maturityLevelMax   = 16
	maturityHeaderH    = 56.0
	maturityLegendH    = 26.0
	maturityGapPt      = 4.0
	maturityMinRowH    = 30.0
	maturityMaxRowH    = 62.0
	maturityBlockGapPt = 8.0
)

func init() {
	row := visualObject(map[string]*Schema{
		"label":   visualString(maturityLabelMax),
		"current": IntegerSchema(1, maturityLevels),
		"target":  IntegerSchema(1, maturityLevels),
	}, "label", "current")
	Default().Register(&consultingPattern{
		name:        "maturity-ladder",
		useWhen:     "Prefer this when 3-8 capabilities are each rated on a five-level maturity scale with a current and a target level; use spectrum instead for stances on one scale, status-board for RAG status.",
		category:    "data-display",
		keywords:    []string{"maturity ladder", "capability maturity", "current and target level", "maturity level per capability"},
		rationale:   "Rows of capabilities on a five-level scale, current level filled and target level outlined",
		description: "3-8 capabilities on a five-level maturity scale; reached levels filled to the current level, the target level outlined, optional level names; 12-14pt text with measured refusal",
		valuesSchema: visualObject(map[string]*Schema{
			"rows":   visualArray(row, maturityMinRows, maturityMaxRows),
			"levels": visualArray(visualString(maturityLevelMax), maturityLevels, maturityLevels).WithDescription("Names of levels 1-5 (five names, at most 16 characters each); omit for plain numbers"),
		}, "rows"),
		example: map[string]any{"levels": []any{"Initial", "Repeatable", "Defined", "Managed", "Optimised"}, "rows": []any{
			map[string]any{"label": "Access management", "current": 3.0, "target": 4.0},
			map[string]any{"label": "Incident response", "current": 2.0, "target": 4.0},
			map[string]any{"label": "Change management", "current": 4.0, "target": 4.0},
		}},
		draw: drawMaturityLadder,
	})
}

// maturityCell is one square of the ladder: its fill, an optional target
// outline and an optional word inside.
type maturityCell struct {
	x, y, w, h float64
	fill       json.RawMessage
	outlined   bool
	word, ink  string
}

// cell places a ladder square as a layer, measuring its word at the written
// size first.
func (c *consultingCanvas) maturityCell(m maturityCell) error {
	if m.w <= 0 || m.h <= 0 || m.x < -0.01 || m.y < -0.01 || m.x+m.w > c.w+.01 || m.y+m.h > c.h+.01 {
		return c.refuse("maturity ladder geometry does not fit the content frame")
	}
	shape := &jsonschema.ShapeSpecInput{Geometry: "rect", Fill: m.fill}
	if m.outlined {
		shape.Line = json.RawMessage(fmt.Sprintf(`{"color":%q,"width":2}`, c.ctx.DefaultAccent()))
	}
	if m.word != "" {
		p := visualP(m.word, 12, true)
		if m.ink != "" {
			p.Color = m.ink
		}
		p.Align = "ctr"
		raw := withTextInsetSides(textOf("ctr", "ctr", p), heatmapTextInsetPt, "inset_top", "inset_bottom")
		if need := shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, m.w-2*defaultShapeInsetLRPt) + 2*heatmapTextInsetPt; need > m.h+.1 {
			return c.refuse(fmt.Sprintf("text needs %.0fpt at its written readable size but only %.0fpt is allocated", need, m.h))
		}
		shape.Text = raw
	}
	c.layers = append(c.layers, jsonschema.LayerInput{
		Name:  fmt.Sprintf("%s-%d", c.name, len(c.layers)),
		Frame: jsonschema.LayerFrameInput{X: m.x / c.w, Y: m.y / c.h, W: m.w / c.w, H: m.h / c.h},
		Shape: shape,
	})
	return nil
}

func drawMaturityLadder(c *consultingCanvas, v map[string]any) error {
	rows := visualItems(v, "rows")
	levels := visualStrings(v, "levels")
	labelW := min(260.0, max(160.0, c.w*0.3))
	cellW := (c.w - labelW - maturityGapPt*(maturityLevels-1)) / maturityLevels
	rowH := min(maturityMaxRowH, (c.h-maturityHeaderH-maturityLegendH-maturityBlockGapPt)/float64(len(rows)))
	if cellW < 60 || rowH < maturityMinRowH {
		return c.refuse("maturity rows need at least 30pt each and five level columns of 60pt")
	}
	block := maturityHeaderH + float64(len(rows))*rowH + maturityBlockGapPt + maturityLegendH
	y0 := (c.h - block) / 3
	accent := c.ctx.DefaultAccent()
	// One ramp of the primary fill: where a capability stands is the solid
	// colour, the levels it has passed a mid tint and the way to the target a
	// pale one. The target is outlined.
	solid := fillTone{Color: accent}
	reached := fillTone{Color: accent, LumMod: 45000, LumOff: 55000}
	pale := fillTone{Color: accent, LumMod: 15000, LumOff: 85000}
	empty := fillTone{Color: "lt2"}
	ink := readableTextOn(c.ctx, solid, "lt1")
	reachedInk := strongestReadableInk(c.ctx, reached, "dk1")
	levelX := func(k int) float64 { return labelW + float64(k-1)*(cellW+maturityGapPt) }

	for k := 1; k <= maturityLevels; k++ {
		head := []textPara{visualP(fmt.Sprint(k), 14, true)}
		if len(levels) >= k {
			head = append(head, visualP(levels[k-1], 12, false))
		}
		head[0].Align = "ctr"
		if len(head) > 1 {
			head[1].Align = "ctr"
		}
		if err := c.textTight(levelX(k), y0, cellW, maturityHeaderH, head); err != nil {
			return err
		}
	}
	for i, raw := range rows {
		r := visualObj(raw)
		current, target := int(visualNum(r, "current")), int(visualNum(r, "target"))
		y := y0 + maturityHeaderH + float64(i)*rowH
		if err := c.maturityLabel(visualStr(r, "label"), 0, y, labelW, rowH-maturityGapPt); err != nil {
			return err
		}
		for k := 1; k <= maturityLevels; k++ {
			m := maturityCell{x: levelX(k), y: y, w: cellW, h: rowH - maturityGapPt, fill: empty.fillJSON()}
			switch {
			case k == current && target == current:
				m.fill, m.word, m.ink = solid.fillJSON(), "On target", ink
			case k == current:
				m.fill, m.word, m.ink = solid.fillJSON(), "Current", ink
			case k == target:
				// A target at or below the level already reached keeps the
				// reached tint under its outline.
				m.fill, m.outlined, m.word, m.ink = pale.fillJSON(), true, "Target", "dk1"
				if k < current {
					m.fill, m.ink = reached.fillJSON(), reachedInk
				}
			case k < current:
				m.fill = reached.fillJSON()
			case k < target:
				// The levels on the way to the target are pale; the outline
				// and the word mark the target level itself.
				m.fill = pale.fillJSON()
			}
			if err := c.maturityCell(m); err != nil {
				return err
			}
		}
	}
	return c.maturityLegend(labelW, y0+maturityHeaderH+float64(len(rows))*rowH+maturityBlockGapPt, solid, reached, pale)
}

// maturityLabel is a row's capability name: 14pt when it fits its row, else 12pt.
func (c *consultingCanvas) maturityLabel(label string, x, y, w, h float64) error {
	for _, pt := range []float64{14, 12} {
		raw := withTextInsetSides(textOf("l", "ctr", visualP(label, pt, true)), heatmapTextInsetPt, "inset_top", "inset_bottom")
		if shapeTextHeightPt(c.ctx.Theme.BodyFont, raw, w-2*defaultShapeInsetLRPt)+2*heatmapTextInsetPt <= h+.1 || pt == 12 {
			return c.textTight(x, y, w, h, []textPara{visualP(label, pt, true)})
		}
	}
	return nil
}

// maturityLegend is the key: the current level, the levels reached on the way,
// and the outlined target.
func (c *consultingCanvas) maturityLegend(x, y float64, solid, reached, pale fillTone) error {
	const swatch = 14.0
	items := []struct {
		word     string
		fill     fillTone
		outlined bool
	}{{"Current level", solid, false}, {"Reached", reached, false}, {"Target", pale, true}}
	// The three keys share the room right of the label column: 150pt apart on
	// a wide frame, closer on a narrow one (a rail layout's content column)
	// so the last key's text stays inside the frame.
	pitch := min(150, (c.w-x)/float64(len(items)))
	textW := min(120, pitch-swatch-4)
	for i, item := range items {
		ix := x + float64(i)*pitch
		if err := c.maturityCell(maturityCell{x: ix, y: y + (maturityLegendH-swatch)/2, w: swatch, h: swatch, fill: item.fill.fillJSON(), outlined: item.outlined, ink: "dk1"}); err != nil {
			return err
		}
		if err := c.textTight(ix+swatch+4, y, textW, maturityLegendH, []textPara{visualP(item.word, 12, false)}); err != nil {
			return err
		}
	}
	return nil
}
