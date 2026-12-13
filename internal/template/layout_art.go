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
	// Picture fills: the part holding the relationship, its id, the duotone and
	// the source crop as fractions (l, t, r, b).
	part  string
	embed string
	duo   []rgbF
	crop  [4]float64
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
		if len(stops) == 0 || translucent(block[1]) {
			return nil
		}
		p.kind, p.colors = artGradient, stops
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
		PattFill  *struct{}   `xml:"pattFill"`
		GrpFill   *struct{}   `xml:"grpFill"`
	} `xml:"spPr"`
	Style *struct {
		FillRef struct {
			Idx string `xml:"idx,attr"`
		} `xml:"fillRef"`
	} `xml:"style"`
}

type artWalker struct {
	part         string
	slideW       float64
	slideH       float64
	clrMap       map[string]string
	colors       []types.ThemeColor
	paints       []artPaint
	inSlideGroup bool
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
	case sp.SpPr.Xfrm.Rot != 0:
		p.kind = artUnknown
	case sp.SpPr.Cust != nil:
		poly, ok := customOutline(sp.SpPr.Cust.Inner, x, y, cx, cy)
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

// add records a paint; a small shape the model cannot measure (a glyph, a
// pill, a rotated ornament) is left out: it is not what text is judged against.
func (w *artWalker) add(p artPaint) {
	if p.kind == artUnknown && p.cx*p.cy < artSmallShape*w.slideW*w.slideH {
		return
	}
	w.paints = append(w.paints, p)
}

// artSmallShape is the share of the slide below which a shape the model cannot
// measure (a glyph, a pill) is left out of the answer.
const artSmallShape = 0.03

var (
	artAlphaRE   = regexp.MustCompile(`<a:alpha val="(\d+)"`)
	artSrcRectRE = regexp.MustCompile(`<a:srcRect\b([^>]*)/?>`)
	artPathRE    = regexp.MustCompile(`(?s)<a:path\b([^>]*)>(.*?)</a:path>`)
	artPtRE      = regexp.MustCompile(`<a:pt x="(-?\d+)" y="(-?\d+)"`)
	artCmdRE     = regexp.MustCompile(`<a:(moveTo|lnTo|close|cubicBezTo|quadBezTo|arcTo)\b`)
)

// translucent reports a fill that lets what is under it show through.
func translucent(inner []byte) bool {
	for _, m := range artAlphaRE.FindAllSubmatch(inner, -1) {
		if v, err := strconv.Atoi(string(m[1])); err == nil && v < 100000 {
			return true
		}
	}
	return false
}

// fillPaint reads the shape's fill into p; false when the shape paints
// nothing that hides what is under it.
func (w *artWalker) fillPaint(sp artShapeXML, p *artPaint) bool {
	f := sp.SpPr
	switch {
	case f.NoFill != nil:
		return false
	case f.SolidFill != nil:
		if translucent(f.SolidFill.Inner) {
			return false
		}
		c, ok := w.colourOf(f.SolidFill.Inner)
		if !ok {
			p.kind = artUnknown
			return true
		}
		p.kind, p.colors = artSolid, []rgbF{c}
	case f.GradFill != nil:
		if translucent(f.GradFill.Inner) {
			return false
		}
		stops := w.gradientColours(f.GradFill.Inner)
		if len(stops) == 0 {
			p.kind = artUnknown
			return true
		}
		p.kind, p.colors = artGradient, stops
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
	case artSolid, artGradient:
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
