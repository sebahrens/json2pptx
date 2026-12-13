package shapegrid

import (
	"encoding/json"
	"math"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Frame scale (go-slide-creator-8gvch).
//
// Patterns, kinds and their type ladder (28/18/14/12/10pt) are designed on the
// standard 13.33 x 7.5in slide. A poster (23.4 x 33.1in), a 26.7in slide or a
// 6.3in handout has the same content in the same proportions, but a point is
// then a tiny or a huge fraction of the page: the old canvas scale (canvas.go)
// stopped at 1.5x, left small slides alone and gave back every size level that
// did not fit a grid sized for design points.
//
// A framed grid is instead resolved in the REFERENCE frame: the slide mapped
// back to the standard size by one factor k (FrameScaleFor), the grid's bounds,
// anchors, gutter and body size divided by k, every point quantity left as
// designed. Resolve then runs unchanged (placement, type steps, fit, snap), and
// the finished geometry and every point quantity are multiplied by k into the
// real frame (scaleResult): cell rectangles, text sizes, insets, spacing, line
// and connector widths, and the readability floor with them (the "frame" key
// of a scaled text object). Because nothing but the final multiplication
// differs, the arrangement and the type ladder read the same relative to the
// slide on every canvas, and k = 1 never takes this path.
const (
	// frameBandLow and frameBandHigh bound the slide sizes (relative to the
	// reference) that keep the reference frame: a template within them is
	// laid out as designed (and a slightly larger one by the canvas scale).
	// A 10 x 5.63in page (base 0.75) is a smaller canvas like any other and
	// is scaled (go-slide-creator-0o55f): its type floors are absolute points.
	frameBandLow  = 0.8
	frameBandHigh = 1.3
	// frameTallWeight is the weight of a portrait slide's height ratio in its
	// base (the rest is its width ratio).
	frameTallWeight = 0.8
	// frameRefBodyPt is the body size a template of the reference size is
	// taken to set its own text at (the shipped templates' 20pt placeholder).
	frameRefBodyPt = 20.0
	// frameBodyMin and frameBodyMax bound how far the template's own body
	// size moves the factor away from the slide's size alone. It only ever
	// raises it: a template that sets tiny body text on a big slide is not
	// followed down.
	frameBodyMin = 1.0
	frameBodyMax = 1.25
	// frameMin and frameMax bound the factor itself.
	frameMin = 0.25
	frameMax = 8.0
)

// FrameBaseFor is the slide's size relative to the reference slide: its height
// over 540pt for a landscape or square slide, the weighted geometric mean of its
// height and width ratios (frameTallWeight on the height) for a portrait one,
// whose text runs across its short side, so height alone would overshoot (an
// A4 page stays within the reference tolerance). 1 for an unknown size.
func FrameBaseFor(slideWidthEMU, slideHeightEMU int64) float64 {
	if slideWidthEMU <= 0 || slideHeightEMU <= 0 {
		return 1
	}
	wr := float64(slideWidthEMU) / float64(DefaultSlideWidthEMU)
	hr := float64(slideHeightEMU) / float64(DefaultSlideHeightEMU)
	if slideHeightEMU > slideWidthEMU {
		return math.Pow(hr, frameTallWeight) * math.Pow(wr, 1-frameTallWeight)
	}
	return hr
}

// FrameScaleFor is the factor k that maps the reference frame to a slide of the
// given size (EMU) whose template sets its body text at bodyPt points (0 when
// unknown): the slide's size relative to the reference, moved by the square
// root of how much larger the template's own body type is than the reference
// template's once the slide's size is taken out, within frameBodyMin..Max. A
// 20in export (1.5x) whose body placeholder is already 28pt (18.7pt per 540)
// stays near 1.5; a poster with a 60pt body asks for more than its size alone.
// A slide smaller than the reference takes its size alone. It is exactly 1 for
// a slide within frameBandLow..frameBandHigh of the reference, so the shipped
// templates are laid out as before.
func FrameScaleFor(slideWidthEMU, slideHeightEMU int64, bodyPt float64) float64 {
	base := FrameBaseFor(slideWidthEMU, slideHeightEMU)
	if base >= frameBandLow && base < frameBandHigh {
		return 1
	}
	k := base
	// A smaller canvas keeps its size alone: the template's own body type
	// is not followed up there, so a 10in page holds what a 13.33in page
	// holds (go-slide-creator-0o55f).
	if bodyPt > 0 && base > 1 {
		rel := bodyPt / base / frameRefBodyPt
		k = base * math.Min(math.Max(math.Sqrt(rel), frameBodyMin), frameBodyMax)
	}
	k = math.Min(math.Max(k, frameMin), frameMax)
	return math.Round(k*1000) / 1000
}

// resolveFramed resolves a grid whose FrameScale is not 1: in the reference
// frame, then multiplied back by the frame scale.
func resolveFramed(grid *Grid, alloc *pptx.ShapeIDAllocator) (*ResolveResult, error) {
	k := grid.FrameScale
	ref := *grid
	ref.FrameScale, ref.CanvasScale = 0, 0
	ref.Bounds = frameRect(grid.Bounds, 1/k)
	ref.AnchorY = frameLen(grid.AnchorY, 1/k)
	ref.TextLeft = frameLen(grid.TextLeft, 1/k)
	ref.DefaultGapPt = grid.DefaultGapPt / k
	ref.BodyPt = grid.BodyPt / k
	res, err := Resolve(&ref, alloc)
	if err != nil || res == nil {
		return res, err
	}
	scaleResult(res, k)
	return res, nil
}

// frameLen scales an absolute EMU coordinate or length.
func frameLen(v int64, k float64) int64 {
	return int64(math.Round(float64(v) * k))
}

// frameRect scales a rectangle about the slide's origin. The far edge is
// scaled, not the size, so rectangles that touch still touch.
func frameRect(r pptx.RectEmu, k float64) pptx.RectEmu {
	if r == (pptx.RectEmu{}) {
		return r
	}
	x0, y0 := frameLen(r.X, k), frameLen(r.Y, k)
	return pptx.RectEmu{X: x0, Y: y0, CX: frameLen(r.X+r.CX, k) - x0, CY: frameLen(r.Y+r.CY, k) - y0}
}

// scaleResult multiplies a reference-frame result into the real frame.
func scaleResult(res *ResolveResult, k float64) {
	for i := range res.Cells {
		c := &res.Cells[i]
		c.Bounds = frameRect(c.Bounds, k)
		c.CellBounds = frameRect(c.CellBounds, k)
		c.IconBounds = frameRect(c.IconBounds, k)
		for j := range c.TextInsets {
			c.TextInsets[j] = frameLen(c.TextInsets[j], k)
		}
		c.ShapeSpec = frameShapeSpec(c.ShapeSpec, k)
		if len(c.autofitOriginalText) > 0 {
			c.autofitOriginalText = frameText(c.autofitOriginalText, k)
		}
		if c.ImageSpec != nil && c.ImageSpec.Text != nil {
			img := *c.ImageSpec
			txt := *img.Text
			txt.Size = frameOrDefault(txt.Size, 14) * k
			txt.Frame = k
			img.Text = &txt
			c.ImageSpec = &img
		}
		c.FrameScale = k
	}
	for i := range res.Connectors {
		cn := &res.Connectors[i]
		cn.Bounds = frameRect(cn.Bounds, k)
		if cn.Spec != nil {
			spec := *cn.Spec
			spec.Width = frameOrDefault(spec.Width, 1) * k
			cn.Spec = &spec
		}
	}
	for _, bars := range [][]ResolvedAccentBar{res.AccentBars, res.Bands} {
		for i := range bars {
			bars[i].Bounds = frameRect(bars[i].Bounds, k)
			if bars[i].Spec != nil {
				spec := *bars[i].Spec
				spec.Width = frameOrDefault(spec.Width, 4) * k
				bars[i].Spec = &spec
			}
		}
	}
}

func frameOrDefault(v, def float64) float64 {
	if v > 0 {
		return v
	}
	return def
}

// frameShapeSpec returns spec with its text and line in slide points: a copy,
// or spec itself when it is nil.
func frameShapeSpec(spec *ShapeSpec, k float64) *ShapeSpec {
	if spec == nil {
		return nil
	}
	out := *spec
	if len(spec.Text) > 0 {
		out.Text = frameText(spec.Text, k)
	}
	if len(spec.Line) > 0 {
		out.Line = frameLine(spec.Line, k)
	}
	return &out
}

// framePt scales a point quantity, rounded to a hundredth of a point (the
// resolution a size is written at).
func framePt(v, k float64) float64 {
	return math.Round(v*k*100) / 100
}

// frameText returns raw, the text of a reference-frame shape, in slide points:
// sizes, suffix sizes, paragraph spacing and explicit insets times k, and the
// frame key set so the floor, default size, default margins and bullet hang
// follow. A string becomes its object form.
func frameText(raw json.RawMessage, k float64) json.RawMessage {
	var s string
	obj := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &s) == nil {
		obj["content"], _ = json.Marshal(s)
	} else if json.Unmarshal(raw, &obj) != nil {
		return raw
	}
	scale := func(m map[string]json.RawMessage, key string) {
		var v float64
		if json.Unmarshal(m[key], &v) == nil && v > 0 {
			m[key], _ = json.Marshal(framePt(v, k))
		}
	}
	if rawParas, ok := obj["paragraphs"]; ok {
		var defs []map[string]json.RawMessage
		if json.Unmarshal(rawParas, &defs) != nil {
			return raw
		}
		for _, d := range defs {
			for _, key := range []string{"size", "suffix_size", "space_after"} {
				scale(d, key)
			}
		}
		obj["paragraphs"], _ = json.Marshal(defs)
	}
	scale(obj, "size")
	for _, key := range []string{"inset_left", "inset_right", "inset_top", "inset_bottom"} {
		var v float64
		if json.Unmarshal(obj[key], &v) == nil && v > 0 {
			obj[key], _ = json.Marshal(framePt(v, k))
		}
	}
	obj["frame"], _ = json.Marshal(k)
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}

// frameLine returns a reference-frame line in slide points: the width (1pt
// when unset) times k.
func frameLine(raw json.RawMessage, k float64) json.RawMessage {
	var s string
	obj := map[string]json.RawMessage{}
	if json.Unmarshal(raw, &s) == nil {
		obj["color"], _ = json.Marshal(s)
	} else if json.Unmarshal(raw, &obj) != nil {
		return raw
	}
	width := 1.0
	_ = json.Unmarshal(obj["width"], &width)
	if width <= 0 {
		width = 1
	}
	obj["width"], _ = json.Marshal(framePt(width, k))
	out, err := json.Marshal(obj)
	if err != nil {
		return raw
	}
	return out
}

// FrameLengthEMU scales a reference-frame length in EMU to the real frame.
func FrameLengthEMU(v int64, k float64) int64 { return frameLen(v, k) }

// FrameRectEMU scales a reference-frame rectangle to the real frame.
func FrameRectEMU(r pptx.RectEmu, k float64) pptx.RectEmu { return frameRect(r, k) }

// FramePointsEMU is one reference point in the real frame, in EMU.
func FramePointsEMU(pt, k float64) int64 { return int64(math.Round(pt * k * types.EMUPerPoint)) }

// FrameSteps is the number of lower frame scales the fallback ladder tries
// after the full one; step FrameSteps is the pre-frame behaviour (k = 1).
const FrameSteps = 4

// frameStepShare is the share of the full scale's distance from 1 each ladder
// step keeps: step 0 is the full frame scale, the last is the unscaled slide.
var frameStepShare = [FrameSteps + 1]float64{1, 0.75, 0.5, 0.25, 0}

// FrameStepScale is the frame scale at ladder step step for a slide whose full
// frame scale is full: a pattern the reference frame refuses is retried at a
// lower step, down to 1, the behaviour before frame scaling, and never fails
// because of the framing alone (go-slide-creator-8gvch).
func FrameStepScale(full float64, step int) float64 {
	if full == 1 || step <= 0 {
		return full
	}
	if step > FrameSteps {
		step = FrameSteps
	}
	return math.Round((1+(full-1)*frameStepShare[step])*1000) / 1000
}
