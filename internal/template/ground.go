package template

import (
	"bytes"
	"encoding/xml"
	"math"
	"regexp"
	"slices"
	"strconv"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// The effective ground (go-slide-creator-v577l).
//
// ResolveCanvas names one colour for a slide or says "unknown"; a template can
// paint its ground with a full-bleed gradient shape, a patterned title band, a
// side rail or translucent circles. Ground composites the background and every
// master and layout shape, back to front, and answers what is really painted
// under a rectangle.

// Ground is what one layout paints behind its text.
type Ground struct {
	paints []artPaint
	read   func(string) ([]byte, error)
	w, h   float64
	// page is the colour under every shape; bands replace it for a theme
	// background fill. Neither set means the bottom is unknown.
	page  *rgbF
	bands []types.BackgroundBand
}

// GroundTone is the ground under one rectangle.
type GroundTone struct {
	// Color is the sample of median luminance: what most of the text sits on,
	// unmoved by a small mark.
	Color svggen.Color
	// Dark and Light are the 10th and 90th percentile luminance.
	Dark, Light float64
}

var (
	artCurveRE      = regexp.MustCompile(`(<a:|</a:)(?:cubicBezTo|quadBezTo)>`)
	groundAlphaRE   = regexp.MustCompile(`<a:alphaModFix\b[^>]*\bamt="(\d+)"`)
	groundColorsRE  = regexp.MustCompile(`(?s)<a:(?:fgClr|bgClr)>(.*?)</a:(?:fgClr|bgClr)>`)
	groundTileMarks = []byte("<a:tile")
)

// NewGround builds the ground of a layout. layoutPath, masterPath and read are
// needed only to sample pictures; nil read leaves them unknown.
func NewGround(layoutXML, masterXML []byte, layoutPath, masterPath string, read func(string) ([]byte, error), colors []types.ThemeColor, slideW, slideH int64) *Ground {
	if slideW <= 0 || slideH <= 0 {
		return nil
	}
	clrMap := EffectiveColorMap(layoutXML, masterXML)
	g := &Ground{read: read, w: float64(slideW), h: float64(slideH)}
	walk := func(data []byte, part string) {
		i := bytes.Index(data, []byte("<p:spTree"))
		if i < 0 {
			return
		}
		w := &artWalker{part: part, slideW: g.w, slideH: g.h, clrMap: clrMap, colors: colors, composite: true}
		g.paints = append(g.paints, w.treePaints(data[i:])...)
	}
	switch c := pageBackground(layoutXML, masterXML, clrMap); c.Kind {
	case BackgroundUnknown:
		if p := backgroundPaint(layoutXML, masterXML, layoutPath, masterPath, slideW, slideH, clrMap, colors); len(p) > 0 {
			g.paints = append(g.paints, p...)
		} else if read != nil {
			g.bands = SampleBackgroundBands(layoutXML, masterXML, masterPath, read, colors)
		}
	default:
		ref, mods := c.Ref, c.Mods
		if c.Kind == BackgroundNone {
			ref = "lt1"
			if m := clrMap["bg1"]; m != "" {
				ref = m
			}
		}
		if col, err := svggen.ParseColor(ResolveBackgroundRefHexWithMods(ref, mods, colors)); err == nil {
			v := toRGBF(col)
			g.page = &v
		}
	}
	if !layoutShowMasterSp.Match(layoutXML) {
		walk(masterXML, masterPath)
	}
	walk(layoutXML, layoutPath)
	return g
}

// shapePainted reports a gradient, picture or translucent paint over at least
// half the slide: the page a viewer sees is not the page colour.
func (g *Ground) shapePainted() bool {
	if g == nil {
		return false
	}
	for _, p := range g.paints {
		if p.kind == artSolid && p.see == 0 {
			continue
		}
		w := math.Min(p.x+p.cx, g.w) - math.Max(p.x, 0)
		h := math.Min(p.y+p.cy, g.h) - math.Max(p.y, 0)
		if w > 0 && h > 0 && w*h >= g.w*g.h/2 {
			return true
		}
	}
	return false
}

// Under reports the ground under the rectangle (slide EMU). ok is false when
// a third or more of it is painted by something that cannot be measured.
func (g *Ground) Under(x, y, cx, cy int64) (GroundTone, bool) {
	if g == nil || cx <= 0 || cy <= 0 {
		return GroundTone{}, false
	}
	const cols, rows = 9, 5
	var samples []svggen.Color
	images := map[int]func(px, py float64) (rgbF, float64, bool){}
	for r := range rows {
		py := float64(y) + (float64(r)+0.5)/rows*float64(cy)
		for c := range cols {
			px := float64(x) + (float64(c)+0.5)/cols*float64(cx)
			if col, ok := g.at(px, py, images); ok {
				samples = append(samples, col.color())
			}
		}
	}
	if len(samples)*3 <= cols*rows*2 {
		return GroundTone{}, false
	}
	slices.SortStableFunc(samples, func(a, b svggen.Color) int {
		switch la, lb := a.Luminance(), b.Luminance(); {
		case la < lb:
			return -1
		case la > lb:
			return 1
		}
		return 0
	})
	n := len(samples)
	return GroundTone{Color: samples[n/2], Dark: samples[n/10].Luminance(), Light: samples[n-1-n/10].Luminance()}, true
}

func (g *Ground) at(px, py float64, images map[int]func(px, py float64) (rgbF, float64, bool)) (rgbF, bool) {
	var col rgbF
	ok := false
	switch {
	case g.page != nil:
		col, ok = *g.page, true
	case len(g.bands) > 0:
		i := min(max(int(py/g.h*float64(len(g.bands))), 0), len(g.bands)-1)
		light, errL := svggen.ParseColor(g.bands[i].Light)
		dark, errD := svggen.ParseColor(g.bands[i].Dark)
		if errL == nil && errD == nil {
			col, ok = lerpRGB(toRGBF(light), toRGBF(dark), 0.5), true
		}
	}
	for i := range g.paints {
		p := g.paints[i]
		if !p.covers(px, py) {
			continue
		}
		if p.ellipse {
			dx, dy := (px-p.x-p.cx/2)/(p.cx/2), (py-p.y-p.cy/2)/(p.cy/2)
			if dx*dx+dy*dy > 1 {
				continue
			}
		}
		var src rgbF
		opacity, known := 1-p.see, true
		switch p.kind {
		case artSolid:
			src = p.colors[0]
		case artGradient:
			src, opacity = p.gradientAt(px, py)
		case artPicture:
			sample, seen := images[i]
			if !seen {
				sample = p.pictureSampler(g.read)
				images[i] = sample
			}
			var a float64
			if sample == nil {
				known = false
			} else if src, a, known = sample(px, py); known {
				opacity *= a
			}
		default:
			known = false
		}
		switch {
		case !known:
			ok = false
		case opacity >= 0.99:
			col, ok = src, true
		default:
			col = lerpRGB(col, src, opacity)
		}
	}
	return col, ok
}

// gradientAt is the gradient's colour and opacity at a point: along its angle,
// or, for a path gradient, by distance from the middle of the frame.
func (p artPaint) gradientAt(px, py float64) (rgbF, float64) {
	t := p.gradientParam(px, py)
	if !p.lin {
		t = math.Hypot((px-p.x-p.cx/2)/(p.cx/2), (py-p.y-p.cy/2)/(p.cy/2)) / math.Sqrt2
	}
	see := p.see
	if n := len(p.stopSee); n == len(p.pos) && n > 0 {
		see = p.stopSee[n-1]
		if t <= p.pos[0] {
			see = p.stopSee[0]
		} else {
			for i := 1; i < n; i++ {
				if span := p.pos[i] - p.pos[i-1]; t <= p.pos[i] && span > 0 {
					see = p.stopSee[i-1] + (p.stopSee[i]-p.stopSee[i-1])*(t-p.pos[i-1])/span
					break
				}
			}
		}
	}
	return p.colourAt(t), 1 - see
}

// pictureSampler decodes the picture once and returns a point reader, nil when
// it cannot be read.
func (p artPaint) pictureSampler(read func(string) ([]byte, error)) func(px, py float64) (rgbF, float64, bool) {
	if read == nil || p.cx <= 0 || p.cy <= 0 {
		return nil
	}
	target := relationships(read, p.part)[p.embed]
	if target == "" {
		return nil
	}
	raw, err := read(resolveRel(p.part, target))
	if err != nil {
		return nil
	}
	img, ok := decodeBoundedImage(raw)
	if !ok {
		return nil
	}
	b := img.Bounds()
	return func(px, py float64) (rgbF, float64, bool) {
		u := (px-p.x)/p.cx*(1-p.crop[0]-p.crop[2]) + p.crop[0]
		v := (py-p.y)/p.cy*(1-p.crop[1]-p.crop[3]) + p.crop[1]
		sx := b.Min.X + min(max(int(u*float64(b.Dx())), 0), b.Dx()-1)
		sy := b.Min.Y + min(max(int(v*float64(b.Dy())), 0), b.Dy()-1)
		r, gr, bl, a := img.At(sx, sy).RGBA()
		if a == 0 {
			return rgbF{}, 0, true
		}
		c := rgbF{float64(r) / float64(a), float64(gr) / float64(a), float64(bl) / float64(a)}
		if len(p.duo) == 2 {
			c = lerpRGB(p.duo[0], p.duo[1], 0.2126*c[0]+0.7152*c[1]+0.0722*c[2])
		}
		return c, float64(a) / 0xffff, true
	}
}

// treePaints reads the shape tree starting at data in compositing mode.
func (w *artWalker) treePaints(data []byte) []artPaint {
	dec := xml.NewDecoder(bytes.NewReader(data))
	if tok, err := dec.Token(); err != nil || !isStart(tok, "spTree") {
		return nil
	}
	w.walk(dec, artAffine{1, 1, 0, 0})
	return w.paints
}

func (w *artWalker) compositePicture(pic artPicXML, p *artPaint) {
	x := pic.SpPr.Xfrm
	if m := groundAlphaRE.FindSubmatch(pic.BlipFill.Inner); m != nil {
		v, _ := strconv.Atoi(string(m[1]))
		p.see = 1 - float64(v)/100000
	}
	p.ellipse = pic.SpPr.Geom != nil && pic.SpPr.Geom.Prst == "ellipse"
	if x.Rot%10800000 != 0 || bytes.Contains(pic.BlipFill.Inner, groundTileMarks) {
		p.kind = artUnknown
	}
	w.add(*p)
}

// alphaOf is the opacity a colour element declares.
func alphaOf(el []byte) float64 {
	if m := artAlphaRE.FindSubmatch(el); m != nil {
		v, _ := strconv.Atoi(string(m[1]))
		return float64(v) / 100000
	}
	return 1
}

// compositeFill reads the fills only compositing can use: a translucent solid
// or gradient, a pattern (its two colours averaged) and a theme-style fill.
// handled is false for every other fill; p.kind 0 means nothing is painted.
func (w *artWalker) compositeFill(sp artShapeXML, p *artPaint) bool {
	f := sp.SpPr
	solid := func(c rgbF, opacity float64) {
		if opacity <= 0 {
			return
		}
		p.kind, p.colors, p.see = artSolid, []rgbF{c}, 1-opacity
	}
	switch {
	case f.NoFill != nil, f.BlipFill != nil:
		return false
	case f.SolidFill != nil:
		if c, ok := w.colourOf(f.SolidFill.Inner); ok {
			solid(c, alphaOf(f.SolidFill.Inner))
		} else {
			p.kind = artUnknown
		}
	case f.GradFill != nil:
		stops := w.gradientColours(f.GradFill.Inner)
		if len(stops) == 0 {
			p.kind = artUnknown
			return true
		}
		w.gradientPaint(f.GradFill.Inner, stops, p)
		type see struct{ pos, v float64 }
		var ss []see
		for _, m := range bandGsRE.FindAllSubmatch(f.GradFill.Inner, -1) {
			v, _ := strconv.Atoi(string(m[1]))
			ss = append(ss, see{float64(v) / 100000, 1 - alphaOf(m[2])})
		}
		slices.SortStableFunc(ss, func(a, b see) int { return int(math.Copysign(1, a.pos-b.pos)) })
		for _, s := range ss {
			p.stopSee = append(p.stopSee, s.v)
		}
	case f.PattFill != nil:
		var sum rgbF
		n := 0.0
		for _, m := range groundColorsRE.FindAllSubmatch(f.PattFill.Inner, -1) {
			if c, ok := w.colourOf(m[1]); ok {
				sum, n = rgbF{sum[0] + c[0], sum[1] + c[1], sum[2] + c[2]}, n+1
			}
		}
		if n != 2 {
			p.kind = artUnknown
			return true
		}
		solid(rgbF{sum[0] / 2, sum[1] / 2, sum[2] / 2}, 1)
	case f.GrpFill != nil:
		return false
	case sp.Style != nil:
		if idx, err := strconv.Atoi(sp.Style.FillRef.Idx); err != nil || idx <= 0 {
			return true
		}
		if c, ok := w.colourOf(sp.Style.FillRef.Inner); ok {
			solid(c, alphaOf(sp.Style.FillRef.Inner))
		} else {
			p.kind = artUnknown
		}
	default:
		return false
	}
	return true
}

// SampleCanvasBands is SampleBackgroundBands, falling back to the composited
// ground when the canvas is unknown and <p:bg> does not say why: a gradient or
// translucent shape paints the page.
func SampleCanvasBands(layoutXML, masterXML []byte, layoutPath, masterPath string, read func(string) ([]byte, error), colors []types.ThemeColor, slideW, slideH int64) []types.BackgroundBand {
	bands := SampleBackgroundBands(layoutXML, masterXML, masterPath, read, colors)
	if bands != nil || ResolveCanvas(layoutXML, masterXML, slideW, slideH).Kind == BackgroundSolid {
		return bands
	}
	g := NewGround(layoutXML, masterXML, layoutPath, masterPath, read, colors, slideW, slideH)
	if !g.shapePainted() {
		return nil
	}
	for b := range BackgroundBandCount {
		y0, y1 := slideH*int64(b)/BackgroundBandCount, slideH*int64(b+1)/BackgroundBandCount
		var cs []rgbF
		for i := range 16 {
			if col, ok := g.at((float64(i)+0.5)/16*g.w, float64(y0+y1)/2, map[int]func(px, py float64) (rgbF, float64, bool){}); ok {
				cs = append(cs, col)
			}
		}
		if len(cs) == 0 {
			return nil
		}
		bands = append(bands, bandOf(float64(b)/BackgroundBandCount, float64(b+1)/BackgroundBandCount, cs))
	}
	return bands
}

// darkPageLuminance is the mean luminance under which a measured background is
// a dark page: white reads at WCAG AA on anything darker.
const darkPageLuminance = 0.18

// DarkBandsHex is the mean colour of a measured background when it is dark.
func DarkBandsHex(bands []types.BackgroundBand) (string, bool) {
	var sum rgbF
	n := 0.0
	for _, b := range bands {
		// The rows text is set in; a strip under them does not decide.
		if mid := (b.Y0 + b.Y1) / 2; mid < 0.1 || mid > 0.7 {
			continue
		}
		for _, hex := range []string{b.Light, b.Dark} {
			if c, err := svggen.ParseColor(hex); err == nil {
				v := toRGBF(c)
				sum, n = rgbF{sum[0] + v[0], sum[1] + v[1], sum[2] + v[2]}, n+1
			}
		}
	}
	if n == 0 {
		return "", false
	}
	mean := rgbF{sum[0] / n, sum[1] / n, sum[2] / n}.color()
	return mean.Hex(), mean.Luminance() < darkPageLuminance
}

// Painted reports a page a single colour does not describe: a gradient, picture
// or translucent paint over at least half the slide.
func (g *Ground) Painted() bool { return g.shapePainted() }
