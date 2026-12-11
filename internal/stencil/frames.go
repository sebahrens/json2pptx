package stencil

import (
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Paint kinds of a slot's backdrop.
const (
	PaintTransparent = ""      // no fill: the slide shows through
	PaintSolid       = "solid" // a solid colour
	PaintOther       = "other" // gradient, picture or pattern: not measurable
)

// Autofit modes of a slot's text body.
const (
	AutofitNone   = ""      // no autofit element, or noAutofit
	AutofitShrink = "norm"  // normAutofit: text shrinks to fit the shape
	AutofitGrow   = "shape" // spAutoFit: the shape grows to the text
)

// Color is a theme or literal colour with its OOXML transforms.
type Color struct {
	// Ref is a scheme name ("accent1", "bg1", "tx1") or "#RRGGBB".
	Ref  string
	Mods types.BackgroundColorModifiers
}

// Paint is the fill of a shape.
type Paint struct {
	Kind  string // PaintTransparent, PaintSolid or PaintOther
	Color Color  // when Kind is PaintSolid
}

// SlotFrame is what a fit or contrast check needs to know about one slot:
// the text area the stencil slide gives it, the size it is set at and the
// colours it sits on. Sizes are as authored in the stencil slide; geometry
// is the shape's bounding box minus insets (text rectangles of non-rect
// presets are not modelled).
type SlotFrame struct {
	Path  string // "steps[2].body"
	Shape string // "slot:steps[2].body"
	// Text is the supplied text (SlotFrames with values) or the stencil's
	// sample text (without).
	Text string
	// Sample is the text the stencil slide carries.
	Sample string
	// WidthPt and HeightPt are the text area after insets, along the text
	// direction (swapped for vertical text).
	WidthPt, HeightPt float64
	SizePt            float64
	Bold              bool
	Autofit           string
	// NoWrap is bodyPr wrap="none": lines are never wrapped.
	NoWrap bool
	// TextColor is the colour of the first run; TextColorKnown is false when
	// it could not be determined (translucent text).
	TextColor      Color
	TextColorKnown bool
	// Fill is the slot shape's own fill; Backdrop is what the text actually
	// sits on: Fill when it paints, else the topmost earlier shape that
	// contains the slot, else transparent (the slide background).
	Fill         Paint
	Backdrop     Paint
	BackdropName string // shape name the backdrop comes from ("" for the slot itself / none)
}

// SlotFrames returns the frame of every slot. With values (decoded JSON, as
// for Render) it returns only the slots of kept items and fills Text from
// them, skipping slots without a value; with nil values it returns every
// slot with its sample text.
func (s *Stencil) SlotFrames(values map[string]any) []SlotFrame {
	keep := map[string]int{}
	if values != nil {
		for _, c := range s.Collections {
			n := c.Count
			if arr, ok := values[c.Name].([]any); ok {
				n = len(arr)
				if n > c.Count || (n < c.Count && !c.Droppable) {
					n = c.Count
				}
			}
			keep[c.Name] = n
		}
	}
	placed := s.placedShapes()
	var out []SlotFrame
	for _, sl := range s.Slots {
		text := sl.Sample
		if values != nil {
			if coll, idx, ok := itemOf(sl.segs); ok && idx >= keep[coll] {
				continue
			}
			v, ok := lookup(values, sl.segs)
			if !ok {
				continue
			}
			t, err := slotText(v)
			if err != nil {
				continue
			}
			text = t
		}
		out = append(out, s.frameOf(sl, text, placed))
	}
	return out
}

// placedShape is a shape with its absolute bounding box on the slide (EMU).
type placedShape struct {
	n       *node
	x, y    float64
	cx, cy  float64
	name    string
	fill    Paint
	isGroup bool
	hasGeom bool
}

// affine maps child-space coordinates to slide coordinates.
type affine struct{ ax, kx, ay, ky float64 }

func identityAffine() affine { return affine{kx: 1, ky: 1} }

// inGroup returns the mapping for the children of group g under parent p.
func (p affine) inGroup(g *node) affine {
	pr := g.child("grpSpPr")
	var xf *node
	if pr != nil {
		xf = pr.child("xfrm")
	}
	if xf == nil {
		return p
	}
	off, ext, chOff, chExt := xf.child("off"), xf.child("ext"), xf.child("chOff"), xf.child("chExt")
	if off == nil || ext == nil || chOff == nil || chExt == nil {
		return p
	}
	gx, gy := num(off, "x"), num(off, "y")
	cox, coy := num(chOff, "x"), num(chOff, "y")
	kx, ky := 1.0, 1.0
	if cw := num(chExt, "cx"); cw != 0 {
		kx = num(ext, "cx") / cw
	}
	if ch := num(chExt, "cy"); ch != 0 {
		ky = num(ext, "cy") / ch
	}
	return affine{
		ax: p.ax + p.kx*(gx-cox*kx), kx: p.kx * kx,
		ay: p.ay + p.ky*(gy-coy*ky), ky: p.ky * ky,
	}
}

func num(n *node, attr string) float64 {
	v, _ := strconv.ParseFloat(n.attr(attr), 64)
	return v
}

// shapeXfrm returns the a:xfrm of a shape's spPr / grpSpPr.
func shapeXfrm(n *node) *node {
	for _, name := range []string{"spPr", "grpSpPr"} {
		for _, c := range n.Children {
			if c.Local == name && c.Prefix == "p" {
				return c.child("xfrm")
			}
		}
	}
	return nil
}

// placedShapes lists the cloneable shapes in z-order (document order) with
// absolute geometry and own fill.
func (s *Stencil) placedShapes() []placedShape {
	var out []placedShape
	var visit func(parent *node, m affine)
	visit = func(parent *node, m affine) {
		for _, c := range parent.Children {
			if !c.isShape() || c.isPlaceholder() {
				continue
			}
			name, _ := c.nvProps()
			ps := placedShape{n: c, name: strings.TrimSpace(name), isGroup: c.Local == "grpSp"}
			if xf := shapeXfrm(c); xf != nil {
				if off, ext := xf.child("off"), xf.child("ext"); off != nil && ext != nil {
					ps.x, ps.y = m.ax+m.kx*num(off, "x"), m.ay+m.ky*num(off, "y")
					ps.cx, ps.cy = m.kx*num(ext, "cx"), m.ky*num(ext, "cy")
					ps.hasGeom = true
				}
			}
			if c.Local == "sp" {
				ps.fill = shapeFill(c)
			}
			out = append(out, ps)
			if ps.isGroup {
				visit(c, m.inGroup(c))
			}
		}
	}
	visit(s.spTree, identityAffine())
	return out
}

// shapeFill reads the fill of an sp: spPr first, then the style's fillRef.
func shapeFill(sp *node) Paint {
	if pr := sp.child("spPr"); pr != nil {
		for _, c := range pr.Children {
			switch c.Local {
			case "noFill":
				return Paint{}
			case "solidFill":
				if col, ok := parseColor(c); ok {
					return Paint{Kind: PaintSolid, Color: col}
				}
				return Paint{Kind: PaintOther}
			case "gradFill", "blipFill", "pattFill", "grpFill":
				return Paint{Kind: PaintOther}
			}
		}
	}
	if st := sp.child("style"); st != nil {
		if ref := st.child("fillRef"); ref != nil && ref.attr("idx") != "0" && ref.attr("idx") != "" {
			if col, ok := parseColor(ref); ok {
				return Paint{Kind: PaintSolid, Color: col}
			}
			return Paint{Kind: PaintOther}
		}
	}
	return Paint{}
}

// parseColor reads the colour child of a solidFill / fillRef / fontRef.
// ok is false for translucent or unreadable colours.
func parseColor(holder *node) (Color, bool) {
	for _, c := range holder.Children {
		var col Color
		switch c.Local {
		case "schemeClr":
			col.Ref = c.attr("val")
		case "srgbClr":
			col.Ref = "#" + strings.ToUpper(c.attr("val"))
		case "sysClr":
			col.Ref = "#" + strings.ToUpper(c.attr("lastClr"))
		default:
			continue
		}
		if col.Ref == "" || col.Ref == "#" || col.Ref == "phClr" {
			return Color{}, false
		}
		for _, m := range c.Children {
			v, _ := strconv.Atoi(m.attr("val"))
			switch m.Local {
			case "lumMod":
				col.Mods.LumMod, col.Mods.HasLumMod = v, true
			case "lumOff":
				col.Mods.LumOff = v
			case "tint":
				col.Mods.Tint = v
			case "shade":
				col.Mods.Shade = v
			case "alpha":
				col.Mods.Alpha, col.Mods.HasAlpha = v, true
			}
		}
		if col.Mods.HasAlpha && col.Mods.Alpha < 100000 {
			return Color{}, false
		}
		return col, true
	}
	return Color{}, false
}

func (s *Stencil) frameOf(sl Slot, text string, placed []placedShape) SlotFrame {
	f := SlotFrame{Path: sl.Path, Shape: sl.Shape, Text: text, Sample: sl.Sample, SizePt: 18}
	n := sl.node
	var self placedShape
	selfIdx := -1
	for i, p := range placed {
		if p.n == n {
			self, selfIdx = p, i
			break
		}
	}
	f.Fill = self.fill

	lIns, tIns, rIns, bIns := 91440.0, 45720.0, 91440.0, 45720.0
	vert := false
	if tb := n.child("txBody"); tb != nil {
		if bp := tb.child("bodyPr"); bp != nil {
			vert = readBodyPr(&f, bp, &lIns, &tIns, &rIns, &bIns)
		}
		f.SizePt, f.Bold, f.TextColor, f.TextColorKnown = textStyle(n, tb)
	}
	w, h := (self.cx-lIns-rIns)/types.EMUPerPoint, (self.cy-tIns-bIns)/types.EMUPerPoint
	if vert {
		w, h = h, w
	}
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	f.WidthPt, f.HeightPt = w, h

	f.Backdrop = f.Fill
	if f.Fill.Kind == PaintTransparent && selfIdx > 0 && self.hasGeom {
		if p, ok := backdropBehind(self, selfIdx, placed); ok {
			f.Backdrop, f.BackdropName = p.fill, p.name
		}
	}
	return f
}

// readBodyPr reads the insets, wrap, autofit and text direction from bodyPr
// into the frame and the inset variables; it reports whether text is vertical.
func readBodyPr(f *SlotFrame, bp *node, lIns, tIns, rIns, bIns *float64) (vert bool) {
	read := func(attr string, dst *float64) {
		if v := bp.attr(attr); v != "" {
			if x, err := strconv.ParseFloat(v, 64); err == nil {
				*dst = x
			}
		}
	}
	read("lIns", lIns)
	read("tIns", tIns)
	read("rIns", rIns)
	read("bIns", bIns)
	f.NoWrap = bp.attr("wrap") == "none"
	vert = strings.HasPrefix(bp.attr("vert"), "vert") || strings.HasPrefix(bp.attr("vert"), "eaVert")
	for _, c := range bp.Children {
		switch c.Local {
		case "normAutofit":
			f.Autofit = AutofitShrink
		case "spAutoFit":
			f.Autofit = AutofitGrow
		}
	}
	return vert
}

// backdropBehind finds the nearest filled shape below self whose box holds
// self's centre.
func backdropBehind(self placedShape, selfIdx int, placed []placedShape) (placedShape, bool) {
	cx, cy := self.x+self.cx/2, self.y+self.cy/2
	for i := selfIdx - 1; i >= 0; i-- {
		p := placed[i]
		if p.isGroup || !p.hasGeom || p.fill.Kind == PaintTransparent {
			continue
		}
		if cx >= p.x && cx <= p.x+p.cx && cy >= p.y && cy <= p.y+p.cy {
			return p, true
		}
	}
	return placedShape{}, false
}

// textStyle reads the size, weight and colour the renderer keeps for a slot:
// those of the first run of the first paragraph.
func textStyle(sp, tb *node) (sizePt float64, bold bool, color Color, known bool) {
	sizePt = 18
	var rPr *node
	for _, p := range tb.Children {
		if p.Local != "p" || p.Prefix != "a" {
			continue
		}
		for _, r := range p.Children {
			if r.Local == "r" {
				rPr = r.child("rPr")
				break
			}
		}
		if rPr == nil {
			rPr = p.child("endParaRPr")
		}
		break
	}
	if rPr != nil {
		if v, err := strconv.Atoi(rPr.attr("sz")); err == nil && v > 0 {
			sizePt = float64(v) / 100
		}
		bold = rPr.attr("b") == "1" || rPr.attr("b") == "true"
		if sf := rPr.child("solidFill"); sf != nil {
			color, known = parseColor(sf)
			return sizePt, bold, color, known
		}
	}
	if st := sp.child("style"); st != nil {
		if fr := st.child("fontRef"); fr != nil {
			if col, ok := parseColor(fr); ok {
				return sizePt, bold, col, true
			}
		}
	}
	return sizePt, bold, Color{Ref: "tx1"}, true
}

// ExampleValues builds a values object that fills every slot with its sample
// text (collections as arrays of their full item count): a copy-ready start
// for an author, which Render accepts as is.
func (s *Stencil) ExampleValues() map[string]any {
	root := map[string]any{}
	for _, sl := range s.Slots {
		var cur any = root
		for i, seg := range sl.segs {
			m, ok := cur.(map[string]any)
			if !ok {
				break
			}
			last := i == len(sl.segs)-1
			if seg.Index < 0 {
				if last {
					m[seg.Key] = sl.Sample
					break
				}
				next, ok := m[seg.Key].(map[string]any)
				if !ok {
					next = map[string]any{}
					m[seg.Key] = next
				}
				cur = next
				continue
			}
			arr, _ := m[seg.Key].([]any)
			for len(arr) <= seg.Index {
				arr = append(arr, map[string]any{})
			}
			m[seg.Key] = arr
			if last {
				arr[seg.Index] = sl.Sample
				break
			}
			cur = arr[seg.Index]
		}
	}
	return root
}
