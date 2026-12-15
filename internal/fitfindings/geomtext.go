package fitfindings

import (
	"encoding/json"
	"image/color"
	"math"
	"regexp"
	"strings"

	"github.com/tdewolff/canvas"

	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
)

const shapeDefaultTextPt = 14.0 // shapegrid defaultTextSizeHPt

const GeometryLineHeight = tokens.LineHeight

const mmToPt = 72.0 / 25.4

const fallbackMeasureFnt = "Arial"

// widthPt returns the rendered width of s in points (0 when no font).
func (m *GeomMeasurer) WidthPt(s string, sizePt float64, bold bool) float64 {
	if m.Family == nil || s == "" {
		return 0
	}
	style := canvas.FontRegular
	if bold {
		style = canvas.FontBold
	}
	face := m.Family.Face(sizePt, color.Black, style, canvas.FontNormal) // Face takes points; TextWidth returns mm
	return safeTextWidthMM(face, s, sizePt) * mmToPt
}

// widestWord returns the widest whitespace-delimited word across paragraphs.
func (m *GeomMeasurer) WidestWord(t GeomText) (string, float64, float64) {
	var best string
	var bestW, minGlyph float64
	for _, p := range t.Paragraphs {
		for _, w := range strings.Fields(p.Text) {
			if len([]rune(w)) < 2 {
				continue // a lone glyph (arrow, bullet) cannot break mid-word
			}
			if ww := m.WidthPt(w, p.SizePt, p.Bold); ww > bestW {
				best, bestW = w, ww
				minGlyph = math.Inf(1)
				for _, r := range w {
					minGlyph = math.Min(minGlyph, m.WidthPt(string(r), p.SizePt, p.Bold))
				}
			}
		}
	}
	return best, bestW, minGlyph
}

// textBlockPt greedily word-wraps every paragraph at availPt and returns the
// text block's width (widest line) and height in points.
func (m *GeomMeasurer) TextBlockPt(t GeomText, availPt float64) (float64, float64) {
	var blockW, blockH float64
	for i, p := range t.Paragraphs {
		space := m.WidthPt(" ", p.SizePt, p.Bold)
		lines, lineW := 1, 0.0
		for _, w := range strings.Fields(p.Text) {
			ww := m.WidthPt(w, p.SizePt, p.Bold)
			switch {
			case lineW == 0:
				lineW = ww
			case lineW+space+ww <= availPt:
				lineW += space + ww
			default:
				blockW = math.Max(blockW, math.Min(lineW, availPt))
				lines++
				lineW = ww
			}
		}
		blockW = math.Max(blockW, math.Min(lineW, availPt))
		blockH += float64(lines) * p.SizePt * GeometryLineHeight
		if i < len(t.Paragraphs)-1 {
			blockH += p.SpaceAfterPt
		}
	}
	return blockW, blockH
}

// rotated reports whether the text runs along the shape's height rather than
// its width.
func (t GeomText) Rotated() bool {
	return strings.HasPrefix(t.Vert, "vert")
}

// writtenInsets returns the insets the writer emits for this text inside the
// preset's text rectangle textRect, with any icon-overlay reservation added:
// the body's insets clamped on a degenerate axis exactly as
// pptx.GenerateShape clamps them.
func (t GeomText) WrittenInsets(textRect pptx.RectEmu, overlay [4]int64) [4]int64 {
	var body pptx.TextBody
	if t.Body != nil {
		body = *t.Body
	}
	body.Insets = t.Insets
	for i := range body.Insets {
		body.Insets[i] += overlay[i]
	}
	return pptx.EffectiveTextInsets(&body, textRect)
}

// insetLR returns the horizontal text insets in EMU.
func (t GeomText) InsetLR() int64 {
	return t.Insets[0] + t.Insets[2]
}

// insetTB returns the vertical text insets in EMU.
func (t GeomText) InsetTB() int64 {
	return t.Insets[1] + t.Insets[3]
}

// GeomMeasurer measures text with the template body font (falling back to
// the metric-stable embedded Liberation Sans via fontcache).
type GeomMeasurer struct {
	Family *canvas.FontFamily
}

func NewGeomMeasurer(theme *types.ThemeInfo) *GeomMeasurer {
	name := fallbackMeasureFnt
	if theme != nil && theme.BodyFont != "" {
		name = theme.BodyFont
	}
	return &GeomMeasurer{Family: fontcache.Get(name, fallbackMeasureFnt)}
}

// ParseGeomText parses a shape_grid text payload (string, object with
// content, or object with paragraphs[]) into measurable paragraphs.
func ParseGeomText(raw json.RawMessage) GeomText {
	t := GeomText{Insets: pptx.ShapeTextInsets(), Frame: 1}
	if len(raw) == 0 {
		return t
	}
	t.Frame = shapegrid.TextFrameScale(raw)
	if tb, err := shapegrid.ResolveTextInput(raw); err == nil && tb != nil {
		// The writer's own resolution: uniform margin unless authored.
		t.Body, t.Insets = tb, tb.Insets
	}
	add := func(content string, size float64, bold bool, spaceAfter float64) {
		size = shapegrid.EffectiveTextSizePtAt(size, t.Frame)
		if size <= 0 {
			size = shapeDefaultTextPt * t.Frame
		}
		for _, line := range strings.Split(content, "\n") {
			line = strings.TrimSpace(inlineTagRe.ReplaceAllString(strings.NewReplacer("**", "", "__", "").Replace(line), ""))
			if line != "" {
				t.Paragraphs = append(t.Paragraphs, GeomParagraph{Text: line, SizePt: size, Bold: bold, SpaceAfterPt: spaceAfter})
			}
		}
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		add(s, 0, false, 0)
		return t
	}
	var obj struct {
		Content       string  `json:"content"`
		Size          float64 `json:"size"`
		Bold          bool    `json:"bold"`
		Align         string  `json:"align"`
		VerticalAlign string  `json:"vertical_align"`
		Vert          string  `json:"vert"`
		Paragraphs    []struct {
			Content    string  `json:"content"`
			Size       float64 `json:"size"`
			Bold       bool    `json:"bold"`
			SpaceAfter float64 `json:"space_after"`
		} `json:"paragraphs"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return t
	}
	t.Align, t.VAlign, t.Vert = obj.Align, obj.VerticalAlign, obj.Vert
	if len(obj.Paragraphs) > 0 {
		for _, p := range obj.Paragraphs {
			add(p.Content, p.Size, p.Bold, p.SpaceAfter)
		}
		return t
	}
	add(obj.Content, obj.Size, obj.Bold, 0)
	return t
}

// PlaceTextBlock positions an estimated text block inside a cell according
// to the text's alignment (shape_grid defaults: centered both ways).
func PlaceTextBlock(b pptx.RectEmu, t GeomText, wPt, hPt float64) pptx.RectEmu {
	w := int64(wPt * types.EMUPerPoint)
	h := int64(hPt*types.EMUPerPoint) + t.InsetTB()
	w = min(w+t.InsetLR(), b.CX)
	h = min(h, b.CY)
	x := b.X + (b.CX-w)/2
	switch strings.ToLower(t.Align) {
	case "l", "left":
		x = b.X
	case "r", "right":
		x = b.X + b.CX - w
	}
	y := b.Y + (b.CY-h)/2
	switch strings.ToLower(t.VAlign) {
	case "t", "top":
		y = b.Y
	case "b", "bottom":
		y = b.Y + b.CY - h
	}
	return pptx.RectEmu{X: x, Y: y, CX: w, CY: h}
}

// GeometryTextWidthEMU returns the width of the preset geometry's text
// rectangle (per ECMA-376 presetShapeDefinitions) for the given bounds.
func GeometryTextWidthEMU(spec *shapegrid.ShapeSpec, b pptx.RectEmu) int64 {
	switch pptx.PresetGeometry(spec.Geometry) {
	case pptx.GeomRightArrow, pptx.GeomLeftArrow:
		// Two handles: the shaft height decides how far the text rectangle
		// reaches into the head.
		w, _ := pptx.PresetTextRect(spec.Geometry, spec.Adjustments, b)
		return w
	}
	w, _ := pptx.PresetTextRectSize(spec.Geometry, geometryAdj(spec), b)
	return w
}

// GeomParagraph is one measured paragraph of shape text.
type GeomParagraph struct {
	Text   string
	SizePt float64
	Bold   bool
	// TrackingPt is the letter spacing (spc) added after every character.
	TrackingPt float64
	// SpaceAfterPt is the space below the paragraph (space_after).
	SpaceAfterPt float64
}

// GeomText is the parsed text of a shape cell.
type GeomText struct {
	// Frame is the frame scale the text was written at (the "frame" key of a
	// framed grid's text); 1 for the standard frame.
	Frame      float64
	Paragraphs []GeomParagraph
	Insets     [4]int64 // written L,T,R,B in EMU before the degenerate-shape clamp
	// body is the resolved text body the writer emits; its insets and the
	// clamp (pptx.EffectiveTextInsets) are what the text really gets.
	Body   *pptx.TextBody
	Align  string
	VAlign string
	// vert is the OOXML text-direction ("vert270" for bottom-to-top). Rotated
	// text runs along the shape's HEIGHT, so the axes swap for every
	// measurement below. Without this a thin band with a rotated label — the
	// conventional way to draw a cross-cutting concern — measured its label
	// against the band's 20pt width and reported TEXT_EXCEEDS_SHAPE
	// (go-slide-creator-pr3g).
	Vert string
}

// geometryAdj is the spec's "adj" adjustment, or -1 for the preset default.
func geometryAdj(spec *shapegrid.ShapeSpec) int64 {
	if v, ok := spec.Adjustments["adj"]; ok {
		return v
	}
	return -1
}

// inlineTagRe strips the inline markup ConvertMarkdownEmphasis leaves in
// pattern-generated text (e.g. <b>…</b>) before measuring.
var inlineTagRe = regexp.MustCompile(`<[^>]+>`)

// safeTextWidthMM measures s with face.TextWidth, which shapes without
// itemising by script: harfbuzz guesses RTL for Arabic/Hebrew while canvas
// slices clusters as LTR and panics (go-slide-creator-csclk.42). On a panic it
// falls back to canvas.NewTextLine, which itemises and shapes RTL runs with an
// explicit direction, and finally to a coarse per-rune estimate.
func safeTextWidthMM(face *canvas.FontFace, s string, sizePt float64) (w float64) {
	defer func() {
		if recover() != nil {
			w = textLineWidthMM(face, s, sizePt)
		}
	}()
	return face.TextWidth(s)
}

func textLineWidthMM(face *canvas.FontFace, s string, sizePt float64) (w float64) {
	defer func() {
		if recover() != nil {
			w = 0.55 * sizePt * float64(len([]rune(s))) / mmToPt
		}
	}()
	return canvas.NewTextLine(face, s, canvas.Left).Bounds().W()
}

// ShapeIsFilled reports whether a shape's fill renders a visible colour
// block: not none/transparent, not (near-)fully transparent via alpha, and
// not the slide background colour (lt1/bg1/white), which reads as empty.
func ShapeIsFilled(raw json.RawMessage) bool {
	if len(raw) == 0 {
		return false
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return !isNoFill(s)
	}
	var obj struct {
		Color string  `json:"color"`
		Alpha float64 `json:"alpha"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return false
	}
	alphaPct := obj.Alpha
	if alphaPct > 0 && alphaPct <= 1 {
		alphaPct *= 100 // fractional convention (see shapegrid.ResolveFillInput)
	}
	return !isNoFill(obj.Color) && (obj.Alpha == 0 || alphaPct >= 20)
}

func isNoFill(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "", "none", "transparent", "nofill", "lt1", "bg1", "#fff", "#ffffff", "white":
		return true
	}
	return false
}
