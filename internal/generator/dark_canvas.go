package generator

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
	"github.com/sebahrens/json2pptx/svggen"
)

// Native diagrams, tables and charts on a dark page (go-slide-creator-0q0io).
//
// A pattern is re-resolved against the page by patterns.ApplyCanvasColours.
// The writers that draw their own OOXML go through this file: it finds the
// dark-page rules of a slide's layout once (its colour map and measured
// background) and applies them to the shapes a native diagram emitted. A page
// that is not dark yields no rules, so a light template is byte-identical.

// darkCanvasForLayout returns the dark-page rules of the layout, nil when its
// page is not dark.
func (ctx *singlePassContext) darkCanvasForLayout(layoutID string) *patterns.DarkCanvas {
	if ctx.darkCanvasCache == nil {
		ctx.darkCanvasCache = map[string]*patterns.DarkCanvas{}
	}
	if d, ok := ctx.darkCanvasCache[layoutID]; ok {
		return d
	}
	var dark *patterns.DarkCanvas
	if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
		colors := ctx.themeForLayout(layoutID).colors
		master := ctx.masterXMLForLayout(layoutID)
		hex, _ := inheritedTemplateBackground(layoutData, master, colors, ctx.slideWidth, ctx.slideHeight)
		bands := ctx.backgroundBandsForLayout(layoutID)
		if page, ok := template.DarkBandsHex(bands); hex == "" && ok {
			hex = page // a dark gradient under a light colour map
		}
		if d, ok := patterns.NewDarkCanvas(colors, template.EffectiveColorMap(layoutData, master), hex, bands...); ok {
			dark = d
		}
	}
	ctx.darkCanvasCache[layoutID] = dark
	return dark
}

// colorMapForLayout is the scheme-slot map the layout renders with.
func (ctx *singlePassContext) colorMapForLayout(layoutID string) map[string]string {
	layoutData, err := ctx.readLayoutFile(layoutID)
	if err != nil {
		return nil
	}
	return template.EffectiveColorMap(layoutData, ctx.masterXMLForLayout(layoutID))
}

// firstMasterColorMap is the colour map of the template's first slide master,
// nil when the template has none.
func (ctx *singlePassContext) firstMasterColorMap() map[string]string {
	data, err := utils.ReadFileFromZipIndex(ctx.templateIndex, "ppt/slideMasters/slideMaster1.xml")
	if err != nil {
		return nil
	}
	return template.ParseMasterColorMap(data)
}

// DarkDiagramTheme is the theme a chart or diagram is drawn with on a page
// whose colour map is dark: dk1 / dk2 (the ink the renderer draws text in)
// swap with lt1 / lt2, so labels are light and the canvas colour is dark. A
// light map returns colors itself.
func DarkDiagramTheme(colors []types.ThemeColor, colorMap map[string]string) []types.ThemeColor {
	slot := colorMap["bg1"]
	if (slot != "dk1" && slot != "dk2") || !patterns.DarkPageRulesEnabled() {
		return colors
	}
	return swapDarkInk(colors)
}

// diagramThemeForSlide is the theme a chart or diagram of slide slideNum is
// drawn with: DarkDiagramTheme's light-ink swap whenever the page under the
// body is dark, whether the layout's colour map says so or its measured
// background does (a dark background under the light map, go-slide-creator-sr2u7).
func (ctx *singlePassContext) diagramThemeForSlide(slideNum int, colors []types.ThemeColor) []types.ThemeColor {
	if ctx.darkCanvasForSlide(slideNum) == nil {
		return colors
	}
	return swapDarkInk(colors)
}

// swapDarkInk swaps dk1 / dk2 with lt1 / lt2.
func swapDarkInk(colors []types.ThemeColor) []types.ThemeColor {
	swap := map[string]string{"dk1": "lt1", "lt1": "dk1", "dk2": "lt2", "lt2": "dk2"}
	out := make([]types.ThemeColor, len(colors))
	rgb := map[string]string{}
	for _, c := range colors {
		rgb[c.Name] = c.RGB
	}
	for i, c := range colors {
		if to, ok := swap[c.Name]; ok {
			if v, ok := rgb[to]; ok {
				c.RGB = v
			}
		}
		out[i] = c
	}
	return out
}

var (
	darkSpRE      = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	darkSpPrRE    = regexp.MustCompile(`(?s)<p:spPr>.*?</p:spPr>`)
	darkFillRE    = regexp.MustCompile(`<a:solidFill><a:(schemeClr|srgbClr) val="([^"]+)"(?:/>|>(.*?)</a:(?:schemeClr|srgbClr)>)</a:solidFill>`)
	darkModRE     = regexp.MustCompile(`<a:(lumMod|lumOff|tint|shade|alpha) val="(\d+)"/>`)
	darkRunRE     = regexp.MustCompile(`(<a:(?:rPr|defRPr|endParaRPr)\b([^>]*)>\s*)<a:solidFill><a:(schemeClr|srgbClr) val="([^"]+)"(?:/>|>.*?</a:(?:schemeClr|srgbClr)>)</a:solidFill>`)
	darkLineRE    = regexp.MustCompile(`(<a:ln\b[^>]*>\s*<a:solidFill><a:schemeClr val=")(?:dk1|dk2)("[^>]*>)`)
	darkAttrSzRE  = regexp.MustCompile(`\ssz="(\d+)"`)
	darkAttrBoldE = regexp.MustCompile(`\sb="1"`)
)

// darkenNativeXML rewrites the group XML of a native diagram for a dark page:
// each pale neutral or tonal-tint surface becomes a step of the page, text on
// the bare page or on a replaced surface that misses WCAG AA steps to a theme
// ink that reads, and dk1 / dk2 strokes turn lt1.
func darkenNativeXML(xml string, d *patterns.DarkCanvas) string {
	if d == nil || xml == "" {
		return xml
	}
	xml = darkSpRE.ReplaceAllStringFunc(xml, func(sp string) string { return darkenShape(sp, d) })
	// A bullet drawn in the page's ink follows its text instead: the dk1 the
	// writer names would stay black beside white runs (go-slide-creator-2dy9q).
	xml = strings.ReplaceAll(xml, `<a:buClr><a:schemeClr val="dk1"/></a:buClr>`, "")
	return darkLineRE.ReplaceAllString(xml, `${1}lt1${2}`)
}

func darkenShape(sp string, d *patterns.DarkCanvas) string {
	surface := d.Page()
	hasText := strings.Contains(sp, "<a:t>")
	keptFill := false
	if spPr := darkSpPrRE.FindString(sp); spPr != "" {
		sp, surface, keptFill = darkenShapeFill(sp, spPr, d, hasText)
	}
	if keptFill || !hasText {
		return sp
	}
	return darkRunRE.ReplaceAllStringFunc(sp, func(run string) string {
		m := darkRunRE.FindStringSubmatch(run)
		color := m[4]
		if m[3] == "srgbClr" {
			color = "#" + color
		}
		pt := 0.0
		if sz := darkAttrSzRE.FindStringSubmatch(m[2]); sz != nil {
			v, _ := strconv.Atoi(sz[1])
			pt = float64(v) / 100
		}
		repl := d.InkOn(color, surface, pt, darkAttrBoldE.MatchString(m[2]))
		if repl == "" {
			return run
		}
		return fmt.Sprintf(`%s<a:solidFill><a:schemeClr val="%s"/></a:solidFill>`, m[1], repl)
	})
}

// darkenShapeFill replaces the pale fill of one shape with a step of the dark
// page. It returns the shape XML, the surface its text sits on, and whether
// the fill was kept (an opaque fill the page has no step for).
func darkenShapeFill(sp, spPr string, d *patterns.DarkCanvas, hasText bool) (string, svggen.Color, bool) {
	surface := d.Page()
	head := spPr
	if i := strings.Index(head, "<a:ln"); i >= 0 {
		head = head[:i]
	}
	m := darkFillRE.FindStringSubmatch(head)
	if m == nil {
		return sp, surface, false
	}
	tone, opaque := darkFillTone(m)
	if !opaque {
		return sp, surface, false
	}
	repl, ok := d.Surface(tone, hasText)
	if !ok {
		return sp, surface, true
	}
	newSpPr := strings.Replace(spPr, m[0], nativeToneFillXML(repl), 1)
	sp = strings.Replace(sp, spPr, newSpPr, 1)
	if c, ok := d.Resolve(repl); ok {
		surface = c
	}
	return sp, surface, false
}

// darkFillTone reads the tone of a solid fill match (darkFillRE) and whether
// it is opaque enough to be a surface (alpha of 50% or more).
func darkFillTone(m []string) (tone patterns.SurfaceTone, opaque bool) {
	tone = patterns.SurfaceTone{Color: m[2]}
	if m[1] == "srgbClr" {
		tone.Color = "#" + m[2]
	}
	opaque = true
	for _, mod := range darkModRE.FindAllStringSubmatch(m[3], -1) {
		v, _ := strconv.Atoi(mod[2])
		switch mod[1] {
		case "lumMod":
			tone.LumMod = v
		case "lumOff":
			tone.LumOff = v
		case "tint":
			tone.Tint = v
		case "shade":
			tone.Shade = v
		case "alpha":
			opaque = v >= 50000
			tone.Alpha = float64(v) / 1000
		}
	}
	return tone, opaque
}

func nativeToneFillXML(t patterns.SurfaceTone) string {
	var b strings.Builder
	if strings.HasPrefix(t.Color, "#") {
		b.WriteString(`<a:solidFill><a:srgbClr val="` + strings.ToUpper(strings.TrimPrefix(t.Color, "#")) + `"`)
	} else {
		b.WriteString(`<a:solidFill><a:schemeClr val="` + t.Color + `"`)
	}
	mods := ""
	for _, kv := range []struct {
		n string
		v int
	}{{"lumMod", t.LumMod}, {"lumOff", t.LumOff}, {"tint", t.Tint}, {"shade", t.Shade}} {
		if kv.v != 0 {
			mods += fmt.Sprintf(`<a:%s val="%d"/>`, kv.n, kv.v)
		}
	}
	if t.Alpha > 0 && t.Alpha < 100 {
		mods += fmt.Sprintf(`<a:alpha val="%d"/>`, int(t.Alpha*1000))
	}
	if mods == "" {
		b.WriteString(`/></a:solidFill>`)
	} else if strings.HasPrefix(t.Color, "#") {
		b.WriteString(`>` + mods + `</a:srgbClr></a:solidFill>`)
	} else {
		b.WriteString(`>` + mods + `</a:schemeClr></a:solidFill>`)
	}
	return b.String()
}

// backgroundBandsForLayout measures the tones of a gradient or picture
// background (go-slide-creator-0q0io): nil for a solid or unreadable one.
func (ctx *singlePassContext) backgroundBandsForLayout(layoutID string) []types.BackgroundBand {
	if bands, ok := ctx.bgBandsCache[layoutID]; ok {
		return bands
	}
	if ctx.bgBandsCache == nil {
		ctx.bgBandsCache = map[string][]types.BackgroundBand{}
	}
	var bands []types.BackgroundBand
	if layoutData, err := ctx.readLayoutFile(layoutID); err == nil {
		read := func(p string) ([]byte, error) { return utils.ReadFileFromZipIndex(ctx.templateIndex, p) }
		bands = template.SampleCanvasBands(layoutData, ctx.masterXMLForLayout(layoutID), LayoutPath(layoutID), ctx.masterPathForLayout(layoutID), read, ctx.themeForLayout(layoutID).colors, ctx.slideWidth, ctx.slideHeight)
	}
	ctx.bgBandsCache[layoutID] = bands
	return bands
}
