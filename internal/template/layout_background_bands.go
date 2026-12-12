package template

import (
	"bytes"
	"image"
	_ "image/jpeg" // theme background pictures
	_ "image/png"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// A gradient or picture background has no single colour, but it has a darkest
// and a lightest tone in every horizontal band of the slide. SampleBackground-
// Bands measures them so text that sits on it can be judged against the worst
// tone under it rather than assumed (go-slide-creator-0q0io). It reads the
// background the slide really draws: the layout's (or master's) <p:bg>, a
// gradient fill stop by stop, a theme picture fill pixel by pixel (through its
// duotone, when it has one).

// BackgroundBandCount is how many equal horizontal bands a slide is cut into.
const BackgroundBandCount = 8

var (
	bandBgRefRE   = regexp.MustCompile(`(?s)<p:bgRef\b([^>]*)>(.*?)</p:bgRef>`)
	bandIdxRE     = regexp.MustCompile(`idx="(\d+)"`)
	bandStyleRE   = regexp.MustCompile(`(?s)<a:(?:solidFill|gradFill|blipFill|pattFill)\b.*?</a:(?:solidFill|gradFill|blipFill|pattFill)>|<a:noFill/>`)
	bandGsRE      = regexp.MustCompile(`(?s)<a:gs pos="(\d+)">(.*?)</a:gs>`)
	bandLinRE     = regexp.MustCompile(`<a:lin ang="(-?\d+)"`)
	bandDuoRE     = regexp.MustCompile(`(?s)<a:duotone>(.*?)</a:duotone>`)
	bandColorElRE = regexp.MustCompile(`(?s)<a:(?:schemeClr|srgbClr)\b.*?(?:/>|</a:(?:schemeClr|srgbClr)>)`)
	bandEmbedRE   = regexp.MustCompile(`r:embed="([^"]+)"`)
	bandRelRE     = regexp.MustCompile(`<Relationship\b[^>]*>`)
	bandAttrRE    = regexp.MustCompile(`(\w+)="([^"]*)"`)
)

type rgbF [3]float64

func (c rgbF) color() svggen.Color {
	q := func(v float64) uint8 { return uint8(math.Round(math.Max(0, math.Min(1, v)) * 255)) }
	return svggen.Color{R: q(c[0]), G: q(c[1]), B: q(c[2]), A: 1}
}

func toRGBF(c svggen.Color) rgbF {
	return rgbF{float64(c.R) / 255, float64(c.G) / 255, float64(c.B) / 255}
}

func lerpRGB(a, b rgbF, t float64) rgbF {
	return rgbF{a[0] + (b[0]-a[0])*t, a[1] + (b[1]-a[1])*t, a[2] + (b[2]-a[2])*t}
}

// SampleBackgroundBands returns the tones of a layout's non-solid background,
// top to bottom, nil when the background is solid, absent or cannot be read.
// read fetches a package part by path; masterPath is the layout's master part.
func SampleBackgroundBands(layoutXML, masterXML []byte, masterPath string, read func(string) ([]byte, error), colors []types.ThemeColor) []types.BackgroundBand {
	bgXML := layoutXML
	if !bytes.Contains(layoutXML, []byte("<p:bg")) {
		bgXML = masterXML
	}
	block := layoutBackgroundBlock.FindSubmatch(bgXML)
	if block == nil {
		return nil
	}
	clrMap := EffectiveColorMap(layoutXML, masterXML)
	body := string(block[1])
	var fill, ph, themePath string
	var rels map[string]string
	if m := bandBgRefRE.FindStringSubmatch(body); m != nil {
		idx, _ := strconv.Atoi(firstSub(bandIdxRE, m[1]))
		if idx < 1002 {
			return nil
		}
		ref := refFromFillXML([]byte(m[2]), clrMap)
		ph = ResolveBackgroundRefHexWithMods(ref, parseColorModifiers([]byte(m[2])), colors)
		var themeXML []byte
		themePath, themeXML = themePartFor(masterPath, read)
		if themeXML == nil || ph == "" {
			return nil
		}
		list := between(string(themeXML), "<a:bgFillStyleLst>", "</a:bgFillStyleLst>")
		styles := bandStyleRE.FindAllString(list, -1)
		if idx-1001 >= len(styles) {
			return nil
		}
		fill = styles[idx-1001]
		rels = relationships(read, themePath)
	} else if strings.Contains(body, "<a:gradFill") {
		fill = "<a:gradFill" + between(body, "<a:gradFill", "</a:gradFill>") + "</a:gradFill>"
	} else {
		return nil
	}
	colourOf := func(el string) (rgbF, bool) {
		var hex string
		if strings.Contains(el, `val="phClr"`) {
			hex = ResolveBackgroundRefHexWithMods(ph, parseColorModifiers([]byte(el)), colors)
		} else {
			hex = ResolveBackgroundRefHexWithMods(refFromFillXML([]byte(el), clrMap), parseColorModifiers([]byte(el)), colors)
		}
		c, err := svggen.ParseColor(hex)
		return toRGBF(c), hex != "" && err == nil
	}
	switch {
	case strings.HasPrefix(fill, "<a:gradFill"):
		return gradientBands(fill, colourOf)
	case strings.HasPrefix(fill, "<a:blipFill"):
		return pictureBands(fill, themePath, rels, read, colourOf)
	}
	return nil
}

func firstSub(re *regexp.Regexp, s string) string {
	if m := re.FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return ""
}

func between(s, open, closing string) string {
	i := strings.Index(s, open)
	if i < 0 {
		return ""
	}
	s = s[i+len(open):]
	if j := strings.Index(s, closing); j >= 0 {
		return s[:j]
	}
	return s
}

func themePartFor(masterPath string, read func(string) ([]byte, error)) (string, []byte) {
	for _, target := range relationships(read, masterPath) {
		if strings.Contains(target, "theme") {
			p := resolveRel(masterPath, target)
			if data, err := read(p); err == nil {
				return p, data
			}
		}
	}
	if data, err := read("ppt/theme/theme1.xml"); err == nil {
		return "ppt/theme/theme1.xml", data
	}
	return "", nil
}

// relationships maps relationship id to target for a part.
func relationships(read func(string) ([]byte, error), part string) map[string]string {
	if part == "" {
		return nil
	}
	i := strings.LastIndex(part, "/")
	rels, err := read(part[:i+1] + "_rels/" + part[i+1:] + ".rels")
	if err != nil {
		return nil
	}
	out := map[string]string{}
	for _, el := range bandRelRE.FindAllString(string(rels), -1) {
		attrs := map[string]string{}
		for _, m := range bandAttrRE.FindAllStringSubmatch(el, -1) {
			attrs[m[1]] = m[2]
		}
		out[attrs["Id"]] = attrs["Target"]
	}
	return out
}

func resolveRel(part, target string) string {
	if strings.HasPrefix(target, "/") {
		return strings.TrimPrefix(target, "/")
	}
	segs := strings.Split(strings.TrimSuffix(part[:strings.LastIndex(part, "/")+1], "/"), "/")
	for _, s := range strings.Split(target, "/") {
		switch s {
		case "..":
			if len(segs) > 0 {
				segs = segs[:len(segs)-1]
			}
		case ".":
		default:
			segs = append(segs, s)
		}
	}
	return strings.Join(segs, "/")
}

type bandStop struct {
	pos float64
	c   rgbF
}

func gradientBands(fill string, colourOf func(string) (rgbF, bool)) []types.BackgroundBand {
	var stops []bandStop
	for _, m := range bandGsRE.FindAllStringSubmatch(fill, -1) {
		pos, _ := strconv.Atoi(m[1])
		c, ok := colourOf(m[2])
		if !ok {
			return nil
		}
		stops = append(stops, bandStop{float64(pos) / 100000, c})
	}
	if len(stops) < 2 {
		return nil
	}
	sort.Slice(stops, func(i, j int) bool { return stops[i].pos < stops[j].pos })
	at := func(t float64) rgbF {
		t = math.Max(0, math.Min(1, t))
		for i := 1; i < len(stops); i++ {
			if t <= stops[i].pos {
				span := stops[i].pos - stops[i-1].pos
				if span <= 0 {
					return stops[i].c
				}
				return lerpRGB(stops[i-1].c, stops[i].c, (t-stops[i-1].pos)/span)
			}
		}
		return stops[len(stops)-1].c
	}
	ang := 0.0
	if a := firstSub(bandLinRE, fill); a != "" {
		v, _ := strconv.Atoi(a)
		ang = float64(v) / 60000 * math.Pi / 180
	}
	dx, dy := math.Cos(ang), math.Sin(ang)
	proj := func(x, y float64) float64 { return x*dx + y*dy }
	lo := math.Min(math.Min(proj(0, 0), proj(1, 0)), math.Min(proj(0, 1), proj(1, 1)))
	hi := math.Max(math.Max(proj(0, 0), proj(1, 0)), math.Max(proj(0, 1), proj(1, 1)))
	if hi-lo < 1e-9 {
		return nil
	}
	var bands []types.BackgroundBand
	for b := 0; b < BackgroundBandCount; b++ {
		y0, y1 := float64(b)/BackgroundBandCount, float64(b+1)/BackgroundBandCount
		tMin, tMax := 2.0, -1.0
		for _, x := range []float64{0, 1} {
			for _, y := range []float64{y0, y1} {
				t := (proj(x, y) - lo) / (hi - lo)
				tMin, tMax = math.Min(tMin, t), math.Max(tMax, t)
			}
		}
		cands := []rgbF{at(tMin), at(tMax)}
		for _, s := range stops {
			if s.pos > tMin && s.pos < tMax {
				cands = append(cands, s.c)
			}
		}
		bands = append(bands, bandOf(y0, y1, cands))
	}
	return bands
}

func bandOf(y0, y1 float64, cs []rgbF) types.BackgroundBand {
	light, dark := cs[0], cs[0]
	for _, c := range cs[1:] {
		if c.color().Luminance() > light.color().Luminance() {
			light = c
		}
		if c.color().Luminance() < dark.color().Luminance() {
			dark = c
		}
	}
	return types.BackgroundBand{Y0: y0, Y1: y1, Light: light.color().Hex(), Dark: dark.color().Hex()}
}

func pictureBands(fill, themePath string, rels map[string]string, read func(string) ([]byte, error), colourOf func(string) (rgbF, bool)) []types.BackgroundBand {
	target := rels[firstSub(bandEmbedRE, fill)]
	if target == "" {
		return nil
	}
	raw, err := read(resolveRel(themePath, target))
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	var duo []rgbF
	if m := bandDuoRE.FindStringSubmatch(fill); m != nil {
		for _, el := range bandColorElRE.FindAllString(m[1], -1) {
			c, ok := colourOf(el)
			if !ok {
				return nil
			}
			duo = append(duo, c)
		}
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w == 0 || h == 0 {
		return nil
	}
	step := max(1, w/96)
	var bands []types.BackgroundBand
	for b := 0; b < BackgroundBandCount; b++ {
		y0, y1 := float64(b)/BackgroundBandCount, float64(b+1)/BackgroundBandCount
		var px []rgbF
		for y := int(y0 * float64(h)); y < int(y1*float64(h)); y += step {
			for x := 0; x < w; x += step {
				r, g, bl, _ := img.At(bounds.Min.X+x, bounds.Min.Y+y).RGBA()
				c := rgbF{float64(r) / 65535, float64(g) / 65535, float64(bl) / 65535}
				if len(duo) == 2 {
					c = lerpRGB(duo[0], duo[1], 0.2126*c[0]+0.7152*c[1]+0.0722*c[2])
				}
				px = append(px, c)
			}
		}
		if len(px) == 0 {
			return nil
		}
		sort.Slice(px, func(i, j int) bool { return px[i].color().Luminance() < px[j].color().Luminance() })
		n := max(1, len(px)/20)
		bands = append(bands, bandOf(y0, y1, []rgbF{meanRGB(px[:n]), meanRGB(px[len(px)-n:])}))
	}
	return bands
}

func meanRGB(cs []rgbF) rgbF {
	var s rgbF
	for _, c := range cs {
		s[0], s[1], s[2] = s[0]+c[0], s[1]+c[1], s[2]+c[2]
	}
	n := float64(len(cs))
	return rgbF{s[0] / n, s[1] / n, s[2] / n}
}
