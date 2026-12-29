package template

import (
	"bytes"
	"encoding/xml"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// Layout artwork occlusion (go-slide-creator-0mosv).
//
// A layout can draw its "background" as a GROUP of shapes: a blip-filled
// rectangle with white freeforms on top (a frame with a hole), glows, bands.
// Neither <p:bg> nor the direct-child scan of ResolveCanvas sees that, so text
// the engine adds to the slide (an eyebrow, a sticker) was judged against the
// page colour while it sat on the picture. LayoutArt flattens the layout's and
// the master's shapes back to front, descending into groups, and answers what
// is actually on top at a text frame: a later shape covers an earlier one, a
// freeform with a hole lets what is under it show through.
//
// It is deliberately conservative. A shape it cannot model (a curved path, a
// rotated shape, a preset other than a rectangle, a fill taken from the theme's
// style list) is not guessed at: when such a shape could be the topmost one
// the answer is "unknown" and the caller keeps its previous behaviour.

// ArtTone is what the layout artwork looks like under one frame: the mean
// colour text is judged against and the luminance of its darkest and lightest
// parts, which say whether one ink can read across the frame.
type ArtTone struct {
	Mean     svggen.Color
	DarkLum  float64
	LightLum float64
}

type artKind int

const (
	artSolid artKind = iota + 1
	artGradient
	artPicture
	// artUnknown is a shape that paints something this model cannot measure.
	artUnknown
)

type artPoint struct{ x, y float64 }

type artPaint struct {
	kind artKind
	// x, y, cx, cy is the absolute frame in slide EMU.
	x, y, cx, cy float64
	// poly holds the outline's closed sub-paths in slide EMU; nil for a
	// rectangle.
	poly [][]artPoint
	// covering marks a shape inside a group that spans the whole slide.
	covering bool
	colors   []rgbF // one colour for a solid, the stops of a gradient
	// Gradient fills: the stop positions (0..1, same order as colors) and, for a
	// linear gradient, its angle in degrees (0 runs left to right, 90 top to
	// bottom). lin is false for a path gradient, which is sampled whole.
	pos []float64
	lin bool
	ang float64
	// Picture fills: the part holding the relationship, its id, the duotone and
	// the source crop as fractions (l, t, r, b).
	part  string
	embed string
	duo   []rgbF
	crop  [4]float64
	// Compositing only (Ground): see is the transparency (0 opaque), stopSee
	// the per-stop transparency of a gradient, ellipse an elliptical outline.
	see     float64
	stopSee []float64
	ellipse bool
}

// LayoutArt is the flattened artwork of one layout and its master.
type LayoutArt struct {
	paints []artPaint
	read   func(string) ([]byte, error)
}

// HasArt reports whether the layout paints anything the page colour does not
// describe: artwork inside a group that spans the slide, or a picture or
// gradient <p:bg>. Without it the model has nothing to add.
func (a *LayoutArt) HasArt() bool {
	if a == nil {
		return false
	}
	for _, p := range a.paints {
		if p.covering {
			return true
		}
	}
	return false
}

// PaintedFraction is the share of the slide the layout's artwork covers: the
// summed areas of its shapes, each clipped to the slide, capped at 1. A layout
// that draws nothing, or only a hairline, answers close to 0; a cover picture
// or a full-height colour block answers a large share. A nil art is 0.
func (a *LayoutArt) PaintedFraction(slideW, slideH int64) float64 {
	if a == nil || slideW <= 0 || slideH <= 0 {
		return 0
	}
	total := float64(slideW) * float64(slideH)
	var sum float64
	for _, p := range a.paints {
		w := math.Min(p.x+p.cx, float64(slideW)) - math.Max(p.x, 0)
		h := math.Min(p.y+p.cy, float64(slideH)) - math.Max(p.y, 0)
		if w > 0 && h > 0 {
			sum += w * h
		}
	}
	return math.Min(sum/total, 1)
}

// minArtworkShare is the smallest single shape that counts as artwork rather
// than a logo or a badge; maxGroundShare is the share past which a solid shape
// is the page colour, not artwork.
const (
	minArtworkShare = 0.02
	maxGroundShare  = 0.9
)

// ArtworkShare is the share of the slide the layout's visible artwork covers:
// the summed areas of its pictures, gradients and solid blocks, each clipped to
// the slide, leaving out a mark smaller than minArtworkShare of the slide (a
// logo) and a solid shape that is the page colour. Capped at 1.
func (a *LayoutArt) ArtworkShare(slideW, slideH int64) float64 {
	if a == nil || slideW <= 0 || slideH <= 0 {
		return 0
	}
	total := float64(slideW) * float64(slideH)
	var sum float64
	for _, p := range a.paints {
		w := math.Min(p.x+p.cx, float64(slideW)) - math.Max(p.x, 0)
		h := math.Min(p.y+p.cy, float64(slideH)) - math.Max(p.y, 0)
		if w <= 0 || h <= 0 {
			continue
		}
		share := w * h / total
		if share < minArtworkShare || (p.kind == artSolid && share >= maxGroundShare) {
			continue
		}
		sum += share
	}
	return math.Min(sum, 1)
}

// Ink is the frame of every shape the layout paints other than the page colour
// and a picture or gradient spanning the page, each clipped to the slide: the
// area a cover's text has to stay clear of. Unlike ArtworkShare it keeps marks
// smaller than a logo threshold, since a byline can run into those too.
func (a *LayoutArt) Ink(slideW, slideH int64) []types.DecorRegion {
	if a == nil || slideW <= 0 || slideH <= 0 {
		return nil
	}
	total := float64(slideW) * float64(slideH)
	var out []types.DecorRegion
	for _, p := range a.paints {
		x0, y0 := math.Max(p.x, 0), math.Max(p.y, 0)
		x1, y1 := math.Min(p.x+p.cx, float64(slideW)), math.Min(p.y+p.cy, float64(slideH))
		if x1 <= x0 || y1 <= y0 || (x1-x0)*(y1-y0)/total >= maxGroundShare {
			continue
		}
		out = append(out, types.DecorRegion{Source: "layout", Name: "ink", X: int64(x0), Y: int64(y0), Width: int64(x1 - x0), Height: int64(y1 - y0)})
	}
	return out
}

// NewLayoutArt flattens a layout's artwork and, unless the layout hides master
// shapes, its master's beneath it. read fetches a package part by path.
func NewLayoutArt(layoutXML, masterXML []byte, layoutPath, masterPath string, read func(string) ([]byte, error), colors []types.ThemeColor, slideW, slideH int64) *LayoutArt {
	if slideW <= 0 || slideH <= 0 {
		return nil
	}
	clrMap := EffectiveColorMap(layoutXML, masterXML)
	art := &LayoutArt{read: read}
	art.paints = append(art.paints, backgroundPaint(layoutXML, masterXML, layoutPath, masterPath, slideW, slideH, clrMap, colors)...)
	if !layoutShowMasterSp.Match(layoutXML) {
		art.paints = append(art.paints, artPaintsOf(masterXML, masterPath, slideW, slideH, clrMap, colors)...)
	}
	art.paints = append(art.paints, artPaintsOf(layoutXML, layoutPath, slideW, slideH, clrMap, colors)...)
	return art
}

// backgroundPaint is the layout's (else the master's) <p:bg> when it is a
// picture or gradient written straight into the background; a solid, a theme
// style reference or no background leaves the page colour to the caller.
func backgroundPaint(layoutXML, masterXML []byte, layoutPath, masterPath string, slideW, slideH int64, clrMap map[string]string, colors []types.ThemeColor) []artPaint {
	data, part := layoutXML, layoutPath
	if !bytes.Contains(layoutXML, []byte("<p:bg")) {
		data, part = masterXML, masterPath
	}
	block := layoutBackgroundBlock.FindSubmatch(data)
	if block == nil || !bytes.Contains(block[1], []byte("<p:bgPr")) {
		return nil
	}
	w := &artWalker{part: part, slideW: float64(slideW), slideH: float64(slideH), clrMap: clrMap, colors: colors}
	p := artPaint{x: 0, y: 0, cx: w.slideW, cy: w.slideH, covering: true, part: part}
	switch {
	case bytes.Contains(block[1], []byte("<a:blipFill")):
		w.pictureFill(block[1], &p)
	case bytes.Contains(block[1], []byte("<a:gradFill")):
		stops := w.gradientColours(block[1])
		if _, see := fillOpacity(block[1]); len(stops) == 0 || see {
			return nil
		}
		w.gradientPaint(block[1], stops, &p)
	default:
		return nil
	}
	return []artPaint{p}
}

type artAffine struct{ sx, sy, tx, ty float64 }

func (a artAffine) rect(x canvasXfrmXML) (fx, fy, fcx, fcy float64) {
	return a.sx*float64(x.Off.X) + a.tx, a.sy*float64(x.Off.Y) + a.ty, a.sx * float64(x.Ext.CX), a.sy * float64(x.Ext.CY)
}

type artXY struct {
	X int64 `xml:"x,attr"`
	Y int64 `xml:"y,attr"`
}

type artWH struct {
	CX int64 `xml:"cx,attr"`
	CY int64 `xml:"cy,attr"`
}

type artGroupXML struct {
	Xfrm struct {
		Rot   int   `xml:"rot,attr"`
		Off   artXY `xml:"off"`
		Ext   artWH `xml:"ext"`
		ChOff artXY `xml:"chOff"`
		ChExt artWH `xml:"chExt"`
	} `xml:"grpSpPr>xfrm"`
	Inner []byte `xml:",innerxml"`
}

type artFillXML struct {
	Inner []byte `xml:",innerxml"`
}

type artShapeXML struct {
	NvPr struct {
		Placeholder *struct{} `xml:"ph"`
	} `xml:"nvSpPr>nvPr"`
	SpPr struct {
		Xfrm struct {
			Rot int `xml:"rot,attr"`
			canvasXfrmXML
		} `xml:"xfrm"`
		Geom *struct {
			Prst string `xml:"prst,attr"`
		} `xml:"prstGeom"`
		Cust      *artFillXML `xml:"custGeom"`
		NoFill    *struct{}   `xml:"noFill"`
		SolidFill *artFillXML `xml:"solidFill"`
		GradFill  *artFillXML `xml:"gradFill"`
		BlipFill  *artFillXML `xml:"blipFill"`
		PattFill  *artFillXML `xml:"pattFill"`
		GrpFill   *struct{}   `xml:"grpFill"`
	} `xml:"spPr"`
	Style *struct {
		FillRef struct {
			Idx   string `xml:"idx,attr"`
			Inner []byte `xml:",innerxml"`
		} `xml:"fillRef"`
	} `xml:"style"`
}

// artPicXML is a <p:pic>: a picture the layout draws, with the geometry and
// the blip it is painted from.
type artPicXML struct {
	NvPr struct {
		Placeholder *struct{} `xml:"ph"`
	} `xml:"nvPicPr>nvPr"`
	BlipFill artFillXML `xml:"blipFill"`
	SpPr     struct {
		Xfrm struct {
			Rot int `xml:"rot,attr"`
			canvasXfrmXML
		} `xml:"xfrm"`
		Geom *struct {
			Prst string `xml:"prst,attr"`
		} `xml:"prstGeom"`
		Cust *artFillXML `xml:"custGeom"`
	} `xml:"spPr"`
}

// artFrameXML is a <p:graphicFrame> (a table, a chart): drawn, never measured.
type artFrameXML struct {
	Xfrm canvasXfrmXML `xml:"xfrm"`
}

type artWalker struct {
	part         string
	slideW       float64
	slideH       float64
	clrMap       map[string]string
	colors       []types.ThemeColor
	paints       []artPaint
	inSlideGroup bool
	// composite records what Ground can blend (translucency, ellipses,
	// patterns, theme-style fills) instead of calling it unknown.
	composite bool
}

func artPaintsOf(data []byte, part string, slideW, slideH int64, clrMap map[string]string, colors []types.ThemeColor) []artPaint {
	i := bytes.Index(data, []byte("<p:spTree"))
	if i < 0 {
		return nil
	}
	w := &artWalker{part: part, slideW: float64(slideW), slideH: float64(slideH), clrMap: clrMap, colors: colors}
	dec := xml.NewDecoder(bytes.NewReader(data[i:]))
	if tok, err := dec.Token(); err != nil || !isStart(tok, "spTree") {
		return nil
	}
	w.walk(dec, artAffine{1, 1, 0, 0})
	return w.paints
}

func isStart(tok xml.Token, local string) bool {
	se, ok := tok.(xml.StartElement)
	return ok && se.Name.Local == local
}

// walk reads the children of one container (spTree or a group) in drawing
// order.
func (w *artWalker) walk(dec *xml.Decoder, tf artAffine) {
	depth := 0
	for {
		tok, err := dec.Token()
		if err != nil {
			return
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth > 0 {
				depth++
				continue
			}
			switch t.Name.Local {
			case "sp":
				var sp artShapeXML
				if dec.DecodeElement(&sp, &t) != nil {
					return
				}
				w.addShape(sp, tf)
			case "pic":
				var pic artPicXML
				if dec.DecodeElement(&pic, &t) != nil {
					return
				}
				w.addPicture(pic, tf)
			case "graphicFrame":
				var gf artFrameXML
				if dec.DecodeElement(&gf, &t) != nil {
					return
				}
				w.addFrame(gf, tf)
			case "grpSp":
				var g artGroupXML
				if dec.DecodeElement(&g, &t) != nil {
					return
				}
				w.addGroup(g, tf)
			default:
				depth++
			}
		case xml.EndElement:
			if depth == 0 {
				return
			}
			depth--
		}
	}
}

func (w *artWalker) addGroup(g artGroupXML, tf artAffine) {
	x := g.Xfrm
	gx, gy, gcx, gcy := tf.sx*float64(x.Off.X)+tf.tx, tf.sy*float64(x.Off.Y)+tf.ty, tf.sx*float64(x.Ext.CX), tf.sy*float64(x.Ext.CY)
	if x.Rot != 0 || x.ChExt.CX <= 0 || x.ChExt.CY <= 0 || x.Ext.CX <= 0 || x.Ext.CY <= 0 {
		// A rotated or degenerate group is not modelled: it stands for one
		// unknown shape over its frame so nothing is judged through it.
		w.add(artPaint{kind: artUnknown, x: gx, y: gy, cx: gcx, cy: gcy, part: w.part})
		return
	}
	sx, sy := float64(x.Ext.CX)/float64(x.ChExt.CX), float64(x.Ext.CY)/float64(x.ChExt.CY)
	child := artAffine{
		sx: tf.sx * sx, sy: tf.sy * sy,
		tx: tf.sx*(float64(x.Off.X)-sx*float64(x.ChOff.X)) + tf.tx,
		ty: tf.sy*(float64(x.Off.Y)-sy*float64(x.ChOff.Y)) + tf.ty,
	}
	tolW, tolH := w.slideW*fullBleedTolerance, w.slideH*fullBleedTolerance
	covers := gx <= tolW && gy <= tolH && gx+gcx >= w.slideW-tolW && gy+gcy >= w.slideH-tolH
	saved := w.inSlideGroup
	w.inSlideGroup = saved || covers
	dec := xml.NewDecoder(bytes.NewReader(append(append([]byte("<g>"), g.Inner...), "</g>"...)))
	if _, err := dec.Token(); err == nil {
		w.walk(dec, child)
	}
	w.inSlideGroup = saved
}

func (w *artWalker) addShape(sp artShapeXML, tf artAffine) {
	if sp.NvPr.Placeholder != nil || sp.SpPr.Xfrm.Ext.CX <= 0 || sp.SpPr.Xfrm.Ext.CY <= 0 {
		return
	}
	x, y, cx, cy := tf.rect(sp.SpPr.Xfrm.canvasXfrmXML)
	p := artPaint{x: x, y: y, cx: cx, cy: cy, covering: w.inSlideGroup, part: w.part}
	// A shape that paints nothing opaque (no fill, a translucent glow) does not
	// hide what is under it, whatever its outline.
	if !w.fillPaint(sp, &p) {
		return
	}
	switch {
	case sp.SpPr.Xfrm.Rot != 0 && (!w.composite || sp.SpPr.Xfrm.Rot%10800000 != 0):
		p.kind = artUnknown
	case w.composite && sp.SpPr.Geom != nil && sp.SpPr.Geom.Prst == "ellipse":
		p.ellipse = true
	case sp.SpPr.Cust != nil:
		inner := sp.SpPr.Cust.Inner
		if w.composite {
			inner = artCurveRE.ReplaceAll(inner, []byte("${1}lnTo>"))
		}
		poly, ok := customOutline(inner, x, y, cx, cy)
		if !ok {
			p.kind = artUnknown
		}
		p.poly = poly
	case sp.SpPr.Geom != nil && sp.SpPr.Geom.Prst != "rect" && sp.SpPr.Geom.Prst != "roundRect":
		// An ellipse, a triangle: the frame is not where it paints.
		p.kind = artUnknown
	}
	w.add(p)
}

// add records a paint. A shape the model cannot measure stays in the stack
// whatever its size: a text frame that lands on it is on something unknown,
// not on what is under it.
func (w *artWalker) add(p artPaint) {
	w.paints = append(w.paints, p)
}

// addPicture records a <p:pic>: a plain rectangular picture is read like a blip
// fill; a cropped outline, a rotation or a transparency is not modelled.
func (w *artWalker) addPicture(pic artPicXML, tf artAffine) {
	x := pic.SpPr.Xfrm
	if pic.NvPr.Placeholder != nil || x.Ext.CX <= 0 || x.Ext.CY <= 0 {
		return
	}
	fx, fy, fcx, fcy := tf.rect(x.canvasXfrmXML)
	// A picture drawn straight into the layout that spans the slide is the
	// slide's artwork like one inside a slide-sized group (go-slide-creator-xznqg).
	tolW, tolH := w.slideW*fullBleedTolerance, w.slideH*fullBleedTolerance
	spans := fx <= tolW && fy <= tolH && fx+fcx >= w.slideW-tolW && fy+fcy >= w.slideH-tolH
	p := artPaint{x: fx, y: fy, cx: fcx, cy: fcy, covering: w.inSlideGroup || spans, part: w.part}
	w.pictureFill(pic.BlipFill.Inner, &p)
	if w.composite {
		w.compositePicture(pic, &p)
		return
	}
	notRect := pic.SpPr.Cust != nil || (pic.SpPr.Geom != nil && pic.SpPr.Geom.Prst != "rect")
	if x.Rot != 0 || notRect || artPictureUnmodelledRE.Match(artOpaqueAlphaRE.ReplaceAll(pic.BlipFill.Inner, nil)) {
		p.kind = artUnknown
	}
	w.add(p)
}

// addFrame records a table or chart frame as an unmeasured shape.
func (w *artWalker) addFrame(gf artFrameXML, tf artAffine) {
	if gf.Xfrm.Ext.CX <= 0 || gf.Xfrm.Ext.CY <= 0 {
		return
	}
	x, y, cx, cy := tf.rect(gf.Xfrm)
	w.add(artPaint{kind: artUnknown, x: x, y: y, cx: cx, cy: cy, covering: w.inSlideGroup, part: w.part})
}

var (
	artAlphaRE   = regexp.MustCompile(`<a:alpha val="(\d+)"`)
	artSrcRectRE = regexp.MustCompile(`<a:srcRect\b([^>]*)/?>`)
	artPathRE    = regexp.MustCompile(`(?s)<a:path\b([^>]*)>(.*?)</a:path>`)
	artPtRE      = regexp.MustCompile(`<a:pt x="(-?\d+)" y="(-?\d+)"`)
	artCmdRE     = regexp.MustCompile(`<a:(moveTo|lnTo|close|cubicBezTo|quadBezTo|arcTo)\b`)
	artLinRE     = regexp.MustCompile(`<a:lin\b[^>]*\bang="(-?\d+)"`)
	// <a:alphaModFix/> with no amount (or the full amount) leaves the picture
	// fully opaque; Google Slides exports write it on every picture.
	artOpaqueAlphaRE = regexp.MustCompile(`<a:alphaModFix\b(?:\s+amt="100000")?\s*/>`)
	// A picture painted through a tile, or made see-through, is not read.
	artPictureUnmodelledRE = regexp.MustCompile(`<a:(tile|alphaModFix|alphaMod|alphaBiLevel|alphaCeiling|alphaFloor|alphaInv|alphaOutset|alphaRepl)\b`)
)

// artFaintOpacity is the opacity at or below which a fill is taken as not
// painting at all (a faint glow): it cannot change which ink reads.
const artFaintOpacity = 0.1

// fillOpacity classifies a fill's transparency: invisible when no part of it is
// more than faintly opaque, translucent when some part lets what is under it
// show through at a visible strength (not modelled: the caller answers
// unknown), else opaque.
func fillOpacity(inner []byte) (invisible, translucent bool) {
	lo, hi := 1.0, 1.0
	seen := false
	for _, m := range artAlphaRE.FindAllSubmatch(inner, -1) {
		v, err := strconv.Atoi(string(m[1]))
		if err != nil {
			continue
		}
		o := float64(v) / 100000
		if !seen {
			lo, hi, seen = o, o, true
		}
		lo, hi = math.Min(lo, o), math.Max(hi, o)
	}
	if !seen {
		return false, false
	}
	return hi <= artFaintOpacity, lo < 1
}

// fillPaint reads the shape's fill into p; false when the shape paints
// nothing that hides what is under it.
func (w *artWalker) fillPaint(sp artShapeXML, p *artPaint) bool {
	f := sp.SpPr
	switch {
	case f.NoFill != nil:
		return false
	case w.composite && w.compositeFill(sp, p):
		return p.kind != 0
	case f.SolidFill != nil:
		invisible, see := fillOpacity(f.SolidFill.Inner)
		if invisible {
			return false
		}
		c, ok := w.colourOf(f.SolidFill.Inner)
		if !ok || see {
			p.kind = artUnknown
			return true
		}
		p.kind, p.colors = artSolid, []rgbF{c}
	case f.GradFill != nil:
		invisible, see := fillOpacity(f.GradFill.Inner)
		if invisible {
			return false
		}
		stops := w.gradientColours(f.GradFill.Inner)
		if len(stops) == 0 || see {
			p.kind = artUnknown
			return true
		}
		w.gradientPaint(f.GradFill.Inner, stops, p)
	case f.BlipFill != nil:
		w.pictureFill(f.BlipFill.Inner, p)
	case f.PattFill != nil, f.GrpFill != nil:
		p.kind = artUnknown
	case sp.Style != nil:
		idx, err := strconv.Atoi(strings.TrimSpace(sp.Style.FillRef.Idx))
		if err != nil || idx <= 0 {
			return false
		}
		p.kind = artUnknown
	default:
		return false
	}
	return true
}

func (w *artWalker) colourOf(inner []byte) (rgbF, bool) {
	ref := refFromFillXML(inner, w.clrMap)
	if ref == "" {
		return rgbF{}, false
	}
	hex := ResolveBackgroundRefHexWithMods(ref, parseColorModifiers(inner), w.colors)
	c, err := svggen.ParseColor(hex)
	if hex == "" || err != nil {
		return rgbF{}, false
	}
	return toRGBF(c), true
}

func (w *artWalker) gradientColours(inner []byte) []rgbF {
	var out []rgbF
	for _, m := range bandGsRE.FindAllSubmatch(inner, -1) {
		c, ok := w.colourOf(m[2])
		if !ok {
			return nil
		}
		out = append(out, c)
	}
	return out
}

// gradientPaint records a gradient fill with its stop positions and direction
// so the colour at a frame can be read where the frame is. Stops are kept in
// position order.
func (w *artWalker) gradientPaint(inner []byte, stops []rgbF, p *artPaint) {
	p.kind = artGradient
	type stop struct {
		c   rgbF
		pos float64
	}
	var ss []stop
	for i, m := range bandGsRE.FindAllSubmatch(inner, -1) {
		v, _ := strconv.Atoi(string(m[1]))
		ss = append(ss, stop{stops[i], float64(v) / 100000})
	}
	sort.SliceStable(ss, func(i, j int) bool { return ss[i].pos < ss[j].pos })
	p.colors, p.pos = nil, nil
	for _, st := range ss {
		p.colors, p.pos = append(p.colors, st.c), append(p.pos, st.pos)
	}
	if m := artLinRE.FindSubmatch(inner); m != nil && !bytes.Contains(inner, []byte("<a:path")) {
		v, _ := strconv.Atoi(string(m[1]))
		p.lin, p.ang = true, float64(v)/60000
	}
}

func (w *artWalker) pictureFill(inner []byte, p *artPaint) {
	p.kind = artPicture
	p.embed = firstSub(bandEmbedRE, string(inner))
	if p.embed == "" {
		p.kind = artUnknown
		return
	}
	if m := bandDuoRE.FindSubmatch(inner); m != nil {
		for _, el := range bandColorElRE.FindAll(m[1], -1) {
			c, ok := w.colourOf(el)
			if !ok {
				p.kind = artUnknown
				return
			}
			p.duo = append(p.duo, c)
		}
		if len(p.duo) != 2 {
			p.kind = artUnknown
			return
		}
	}
	if m := artSrcRectRE.FindSubmatch(inner); m != nil {
		for _, a := range bandAttrRE.FindAllStringSubmatch(string(m[1]), -1) {
			v, _ := strconv.Atoi(a[2])
			switch a[1] {
			case "l":
				p.crop[0] = float64(v) / 100000
			case "t":
				p.crop[1] = float64(v) / 100000
			case "r":
				p.crop[2] = float64(v) / 100000
			case "b":
				p.crop[3] = float64(v) / 100000
			}
		}
	}
}

// customOutline reads a freeform made of straight segments into slide-EMU
// polygons. ok is false for curves, which are not flattened here.
func customOutline(inner []byte, x, y, cx, cy float64) ([][]artPoint, bool) {
	paths := artPathRE.FindAllSubmatch(inner, -1)
	if len(paths) == 0 {
		return nil, false
	}
	var polys [][]artPoint
	for _, pm := range paths {
		attrs := map[string]float64{}
		for _, a := range bandAttrRE.FindAllStringSubmatch(string(pm[1]), -1) {
			v, _ := strconv.ParseFloat(a[2], 64)
			attrs[a[1]] = v
		}
		pw, ph := attrs["w"], attrs["h"]
		if pw <= 0 || ph <= 0 {
			pw, ph = cx, cy
		}
		body := string(pm[2])
		var cur []artPoint
		for _, tok := range artCmdRE.FindAllStringSubmatchIndex(body, -1) {
			cmd := body[tok[2]:tok[3]]
			switch cmd {
			case "cubicBezTo", "quadBezTo", "arcTo":
				return nil, false
			case "close":
				if len(cur) > 2 {
					polys = append(polys, cur)
				}
				cur = nil
			case "moveTo":
				if len(cur) > 2 {
					polys = append(polys, cur)
				}
				cur = nil
				fallthrough
			default:
				rest := body[tok[1]:]
				if m := artPtRE.FindStringSubmatchIndex(rest); m != nil {
					px, _ := strconv.ParseFloat(rest[m[2]:m[3]], 64)
					py, _ := strconv.ParseFloat(rest[m[4]:m[5]], 64)
					cur = append(cur, artPoint{x + px/pw*cx, y + py/ph*cy})
				}
			}
		}
		if len(cur) > 2 {
			polys = append(polys, cur)
		}
	}
	return polys, len(polys) > 0
}

// covers reports whether the shape paints the point.
func (p artPaint) covers(px, py float64) bool {
	if px < p.x || px > p.x+p.cx || py < p.y || py > p.y+p.cy {
		return false
	}
	if p.poly == nil {
		return true
	}
	inside := false
	for _, poly := range p.poly {
		for i, j := 0, len(poly)-1; i < len(poly); j, i = i, i+1 {
			a, b := poly[i], poly[j]
			if (a.y > py) != (b.y > py) && px < (b.x-a.x)*(py-a.y)/(b.y-a.y)+a.x {
				inside = !inside
			}
		}
	}
	return inside
}

// artSampleCols and artSampleRows are the points of a text frame the topmost
// shape is resolved at.
const (
	artSampleCols = 5
	artSampleRows = 3
)

// ToneUnder reports what the artwork looks like under the frame (x, y, cx, cy
// in slide EMU). ok is false when it cannot be said: nothing from a
// slide-covering group or picture background is under the frame, a point of it is not covered by any
// shape (the page colour shows), or a shape this model cannot measure is on
// top there. The caller then keeps its page-colour judgement.
func (a *LayoutArt) ToneUnder(x, y, cx, cy int64) (ArtTone, bool) {
	if !a.HasArt() || cx <= 0 || cy <= 0 {
		return ArtTone{}, false
	}
	hits := map[int]int{}
	for r := range artSampleRows {
		py := float64(y) + (float64(r)+0.5)/artSampleRows*float64(cy)
		for c := range artSampleCols {
			px := float64(x) + (float64(c)+0.5)/artSampleCols*float64(cx)
			i := a.topmostAt(px, py)
			if i < 0 || a.paints[i].kind == artUnknown {
				return ArtTone{}, false
			}
			hits[i]++
		}
	}
	covering := false
	for i := range hits {
		covering = covering || a.paints[i].covering
	}
	if !covering {
		return ArtTone{}, false
	}
	return a.mergeTones(hits, float64(x), float64(y), float64(cx), float64(cy))
}

func (a *LayoutArt) topmostAt(px, py float64) int {
	for i := len(a.paints) - 1; i >= 0; i-- {
		if a.paints[i].covers(px, py) {
			return i
		}
	}
	return -1
}

func (a *LayoutArt) mergeTones(hits map[int]int, x, y, cx, cy float64) (ArtTone, bool) {
	order := make([]int, 0, len(hits))
	for i := range hits {
		order = append(order, i)
	}
	sort.Ints(order)
	var sum rgbF
	total := 0.0
	dark, light := 1.0, 0.0
	for _, i := range order {
		mean, d, l, ok := a.paints[i].tone(a.read, x, y, cx, cy)
		if !ok {
			return ArtTone{}, false
		}
		n := float64(hits[i])
		sum[0], sum[1], sum[2] = sum[0]+mean[0]*n, sum[1]+mean[1]*n, sum[2]+mean[2]*n
		total += n
		dark, light = math.Min(dark, d), math.Max(light, l)
	}
	if total == 0 {
		return ArtTone{}, false
	}
	m := rgbF{sum[0] / total, sum[1] / total, sum[2] / total}
	return ArtTone{Mean: m.color(), DarkLum: dark, LightLum: light}, true
}

// tone is the mean colour and the dark and light luminance of one shape's
// paint under the frame.
func (p artPaint) tone(read func(string) ([]byte, error), x, y, cx, cy float64) (mean rgbF, dark, light float64, ok bool) {
	switch p.kind {
	case artGradient:
		return p.gradientTone(x, y, cx, cy)
	case artSolid:
		lo, hi := 1.0, 0.0
		var s rgbF
		for _, c := range p.colors {
			l := c.color().Luminance()
			lo, hi = math.Min(lo, l), math.Max(hi, l)
			s[0], s[1], s[2] = s[0]+c[0], s[1]+c[1], s[2]+c[2]
		}
		n := float64(len(p.colors))
		return rgbF{s[0] / n, s[1] / n, s[2] / n}, lo, hi, true
	case artPicture:
		return p.pictureTone(read, x, y, cx, cy)
	}
	return rgbF{}, 0, 0, false
}

// artGradientSamples is how many points of a gradient's span under a frame are
// read.
const artGradientSamples = 24

// gradientParam is where a point falls along the gradient, 0 at its first stop
// and 1 at its last, for a linear gradient over the paint's own frame.
func (p artPaint) gradientParam(px, py float64) float64 {
	th := p.ang * math.Pi / 180
	dx, dy := math.Cos(th), math.Sin(th)
	span := math.Abs(p.cx*dx) + math.Abs(p.cy*dy)
	if span <= 0 {
		return 0
	}
	return ((px-(p.x+p.cx/2))*dx+(py-(p.y+p.cy/2))*dy)/span + 0.5
}

// colourAt is the gradient's colour at t, held at the end stops beyond them.
func (p artPaint) colourAt(t float64) rgbF {
	n := len(p.colors)
	if t <= p.pos[0] {
		return p.colors[0]
	}
	for i := 1; i < n; i++ {
		if t <= p.pos[i] {
			span := p.pos[i] - p.pos[i-1]
			if span <= 0 {
				return p.colors[i]
			}
			return lerpRGB(p.colors[i-1], p.colors[i], (t-p.pos[i-1])/span)
		}
	}
	return p.colors[n-1]
}

// gradientTone is the gradient as seen under the frame: a linear gradient is
// read over the stretch of its direction the frame spans, so a frame at the
// dark end is dark and not the mean of both ends; a path gradient is read whole.
func (p artPaint) gradientTone(x, y, cx, cy float64) (mean rgbF, dark, light float64, ok bool) {
	if len(p.colors) == 0 || len(p.pos) != len(p.colors) {
		return rgbF{}, 0, 0, false
	}
	t0, t1 := p.pos[0], p.pos[len(p.pos)-1]
	if p.lin {
		t0, t1 = math.Inf(1), math.Inf(-1)
		for _, px := range []float64{x, x + cx} {
			for _, py := range []float64{y, y + cy} {
				t := p.gradientParam(px, py)
				t0, t1 = math.Min(t0, t), math.Max(t1, t)
			}
		}
	}
	var s rgbF
	dark, light = 1.0, 0.0
	for i := range artGradientSamples {
		c := p.colourAt(t0 + (float64(i)+0.5)/artGradientSamples*(t1-t0))
		l := c.color().Luminance()
		dark, light = math.Min(dark, l), math.Max(light, l)
		s[0], s[1], s[2] = s[0]+c[0], s[1]+c[1], s[2]+c[2]
	}
	n := float64(artGradientSamples)
	return rgbF{s[0] / n, s[1] / n, s[2] / n}, dark, light, true
}

const artPictureSamples = 48

func (p artPaint) pictureTone(read func(string) ([]byte, error), x, y, cx, cy float64) (mean rgbF, dark, light float64, ok bool) {
	if read == nil || p.cx <= 0 || p.cy <= 0 {
		return rgbF{}, 0, 0, false
	}
	target := relationships(read, p.part)[p.embed]
	if target == "" {
		return rgbF{}, 0, 0, false
	}
	raw, err := read(resolveRel(p.part, target))
	if err != nil {
		return rgbF{}, 0, 0, false
	}
	img, okImg := decodeBoundedImage(raw)
	if !okImg {
		return rgbF{}, 0, 0, false
	}
	x0, y0 := math.Max(x, p.x), math.Max(y, p.y)
	x1, y1 := math.Min(x+cx, p.x+p.cx), math.Min(y+cy, p.y+p.cy)
	if x1 <= x0 || y1 <= y0 {
		return rgbF{}, 0, 0, false
	}
	b := img.Bounds()
	var px []rgbF
	for iy := range artPictureSamples {
		v := ((y0+(float64(iy)+0.5)/artPictureSamples*(y1-y0))-p.y)/p.cy*(1-p.crop[1]-p.crop[3]) + p.crop[1]
		sy := b.Min.Y + min(max(int(v*float64(b.Dy())), 0), b.Dy()-1)
		for ix := range artPictureSamples {
			u := ((x0+(float64(ix)+0.5)/artPictureSamples*(x1-x0))-p.x)/p.cx*(1-p.crop[0]-p.crop[2]) + p.crop[0]
			sx := b.Min.X + min(max(int(u*float64(b.Dx())), 0), b.Dx()-1)
			r, g, bl, a := img.At(sx, sy).RGBA()
			if a < 0x8000 {
				continue
			}
			c := rgbF{float64(r) / float64(a), float64(g) / float64(a), float64(bl) / float64(a)}
			if len(p.duo) == 2 {
				c = lerpRGB(p.duo[0], p.duo[1], 0.2126*c[0]+0.7152*c[1]+0.0722*c[2])
			}
			px = append(px, c)
		}
	}
	if len(px) < artPictureSamples*artPictureSamples/2 {
		return rgbF{}, 0, 0, false
	}
	sort.Slice(px, func(i, j int) bool { return px[i].color().Luminance() < px[j].color().Luminance() })
	n := float64(len(px))
	return meanRGB(px), px[int(n*0.10)].color().Luminance(), px[int(n*0.90)].color().Luminance(), true
}

// TitleOnPicture reports whether a title placeholder's centre sits on a picture
// or gradient drawn by the layout's artwork (a slide-covering group), which the
// page colour does not describe.
func (a *LayoutArt) TitleOnPicture(phs []types.PlaceholderInfo) bool {
	if !a.HasArt() {
		return false
	}
	for _, ph := range phs {
		if ph.Type != types.PlaceholderTitle || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
			continue
		}
		i := a.topmostAt(float64(ph.Bounds.X+ph.Bounds.Width/2), float64(ph.Bounds.Y+ph.Bounds.Height/2))
		if i >= 0 && a.paints[i].covering && (a.paints[i].kind == artPicture || a.paints[i].kind == artGradient) {
			return true
		}
	}
	return false
}
