package generator

import (
	"bytes"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The band under a placeholder (go-slide-creator-dkqrg).
//
// A layout can paint a filled shape (a title band, a banner) beneath a
// placeholder. The placeholder's own text colour is the template's choice for
// that band, so the contrast pass has to judge the text against the band, not
// against the slide background: judged against a white page, a white title on
// a maroon band looks like a failure and is "fixed" to a dark ink that vanishes
// on the band.

var (
	bandShapeOrGroupRE = regexp.MustCompile(`(?s)<p:grpSp>.*?</p:grpSp>|<p:sp>.*?</p:sp>`)
	bandSpRE           = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	bandXfrmRE         = regexp.MustCompile(`<a:off x="(-?\d+)" y="(-?\d+)"/>\s*<a:ext cx="(\d+)" cy="(\d+)"/>`)
	bandChXfrmRE       = regexp.MustCompile(`<a:chOff x="(-?\d+)" y="(-?\d+)"/>\s*<a:chExt cx="(\d+)" cy="(\d+)"/>`)
	bandPhTypeRE       = regexp.MustCompile(`<p:ph\b[^>]*\btype="([^"]*)"`)
	bandHidesMasterRE  = regexp.MustCompile(`<p:sldLayout\b[^>]*\sshowMasterSp="(0|false)"`)
)

type bandRect struct{ x, y, cx, cy int64 }

func (r bandRect) contains(px, py int64) bool {
	return px >= r.x && px <= r.x+r.cx && py >= r.y && py <= r.y+r.cy
}

func parseBandRect(re *regexp.Regexp, s string) (bandRect, bool) {
	m := re.FindStringSubmatch(s)
	if m == nil {
		return bandRect{}, false
	}
	v := [4]int64{}
	for i := range v {
		v[i], _ = strconv.ParseInt(m[i+1], 10, 64)
	}
	return bandRect{v[0], v[1], v[2], v[3]}, true
}

// bandPicture stands for a band that is a picture or gradient: not a colour, so
// the contrast pass leaves the placeholder's own text colour alone.
const bandPicture = "picture"

// BandPicture is bandPicture for PredictBandUnderPlaceholder's callers.
const BandPicture = bandPicture

// bandUnderPlaceholder is the fill of the topmost layout or master shape that
// is drawn behind the placeholder's centre, "" when there is none.
func bandUnderPlaceholder(styles *template.InheritedTextStyles, ph *placeholderXML, themeColors []types.ThemeColor, slideBackground string, override map[string]string) string {
	if styles == nil || ph == nil || !patterns.DarkPageRulesEnabled() {
		return ""
	}
	layoutXML, masterXML := styles.Parts()
	if len(layoutXML) == 0 {
		return ""
	}
	rect, ok := placeholderRect(styles, ph, masterXML)
	if !ok {
		return ""
	}
	cx, cy := rect.x+rect.cx/2, rect.y+rect.cy/2
	band := ""
	scan := func(xml []byte) {
		for _, el := range bandShapeOrGroupRE.FindAllString(string(xml), -1) {
			if strings.HasPrefix(el, "<p:grpSp>") {
				gr, gok := parseBandRect(bandXfrmRE, el)
				child, cok := parseBandRect(bandChXfrmRE, el)
				for _, sp := range bandSpRE.FindAllString(el, -1) {
					r, rok := parseBandRect(bandXfrmRE, sp)
					if !rok || !gok || !cok || child.cx == 0 || child.cy == 0 {
						continue
					}
					mapped := bandRect{
						x:  gr.x + (r.x-child.x)*gr.cx/child.cx,
						y:  gr.y + (r.y-child.y)*gr.cy/child.cy,
						cx: r.cx * gr.cx / child.cx,
						cy: r.cy * gr.cy / child.cy,
					}
					if fill := bandFill(sp, mapped, cx, cy, themeColors, slideBackground, override); fill != "" {
						band = fill
					}
				}
				continue
			}
			r, rok := parseBandRect(bandXfrmRE, el)
			if !rok {
				continue
			}
			if fill := bandFill(el, r, cx, cy, themeColors, slideBackground, override); fill != "" {
				band = fill
			}
		}
	}
	if !bandHidesMasterRE.Match(layoutXML) {
		scan(masterXML)
	}
	scan(layoutXML)
	return band
}

// bandFill is the solid fill of one non-placeholder shape when it covers the
// point.
func bandFill(sp string, r bandRect, px, py int64, themeColors []types.ThemeColor, slideBackground string, override map[string]string) string {
	if strings.Contains(sp, "<p:ph") || !r.contains(px, py) {
		return ""
	}
	head := sp
	if end := strings.Index(head, "<p:txBody>"); end >= 0 {
		head = head[:end]
	}
	// A picture or gradient under the text has no single colour: the text is
	// the template's own and is not judged against the slide background that
	// the picture hides (go-slide-creator-dkqrg).
	if strings.Contains(head, "<a:blipFill") || strings.Contains(head, "<a:gradFill") {
		return bandPicture
	}
	// A solid shape that fills the slide is the canvas (or a mask over a
	// picture), which the caller already judges; it is not a band.
	if r.cx >= 11000000 && r.cy >= 6000000 {
		return ""
	}
	fill := extractShapeFillHex([]byte(sp), themeColors, canvasOf(slideBackground))
	if fill == "" {
		return styleRefFill(sp, themeColors, slideBackground, override)
	}
	if len(override) > 0 {
		spPr := []byte(sp)
		if end := bytes.Index(spPr, []byte("</p:spPr>")); end >= 0 {
			spPr = spPr[:end]
		}
		if m := shapeFillSchemeRegexp.FindSubmatch(spPr); len(m) > 1 {
			return applyShapeFillModifiers(resolveSchemeColorMapped(string(m[1]), override, themeColors), spPr, themeColors, canvasOf(slideBackground))
		}
	}
	return fill
}

// placeholderRect is the frame of the layout placeholder, or the master's
// placeholder of the same type when the layout inherits its position.
func placeholderRect(styles *template.InheritedTextStyles, ph *placeholderXML, masterXML []byte) (bandRect, bool) {
	if sp := styles.PlaceholderShape(ph.Type, ph.Index); sp != "" {
		if r, ok := parseBandRect(bandXfrmRE, sp); ok {
			return r, true
		}
	}
	want := ph.Type
	if want == "ctrTitle" {
		want = "title"
	}
	for _, sp := range bandSpRE.FindAllString(string(masterXML), -1) {
		m := bandPhTypeRE.FindStringSubmatch(sp)
		if m == nil || m[1] != want {
			continue
		}
		if r, ok := parseBandRect(bandXfrmRE, sp); ok {
			return r, true
		}
	}
	return bandRect{}, false
}

var (
	styleFillRefRE = regexp.MustCompile(`(?s)<a:fillRef\s+idx="1"[^>]*>(.*?)</a:fillRef>`)
	// styleOwnFillRE is any fill the shape names itself in spPr; with one, the
	// style's fillRef is not what is drawn.
	styleOwnFillRE = regexp.MustCompile(`<a:(?:solidFill|noFill|gradFill|blipFill|pattFill|grpFill)\b`)
)

// styleRefFill is the colour a shape gets from its <p:style> fillRef when its
// spPr names no fill: a rectangle drawn with fillRef idx="1" and schemeClr dk1
// is a black panel although no solidFill is written on it
// (go-slide-creator-zpmwi). "" when the shape names its own fill or the style
// has no solid colour reference.
func styleRefFill(sp string, themeColors []types.ThemeColor, slideBackground string, override map[string]string) string {
	if start := strings.Index(sp, "<p:spPr>"); start >= 0 {
		end := strings.Index(sp, "</p:spPr>")
		if end < start {
			return ""
		}
		spPr := sp[start:end]
		if line := shapeLineStartRegexp.FindStringIndex(spPr); line != nil {
			spPr = spPr[:line[0]]
		}
		if styleOwnFillRE.MatchString(spPr) {
			return ""
		}
	}
	m := styleFillRefRE.FindStringSubmatch(sp)
	if m == nil {
		return ""
	}
	fake := []byte("<a:solidFill>" + m[1] + "</a:solidFill>")
	if sm := shapeFillSrgbRegexp.FindSubmatch(fake); sm != nil {
		return applyShapeFillModifiers("#"+strings.ToUpper(string(sm[1])), fake, themeColors, canvasOf(slideBackground))
	}
	if sm := shapeFillSchemeRegexp.FindSubmatch(fake); sm != nil {
		base := resolveSchemeColorToHex(string(sm[1]), themeColors)
		if len(override) > 0 {
			base = resolveSchemeColorMapped(string(sm[1]), override, themeColors)
		}
		return applyShapeFillModifiers(base, fake, themeColors, canvasOf(slideBackground))
	}
	return ""
}

// PredictBandUnderPlaceholder is the band generation judges a placeholder's
// text against (bandUnderPlaceholder), read from the template file the layout
// came from, so the validate-time prediction and the render-time contrast
// pass see the same surface: a title that sits on the rail a layout draws
// beneath it is judged against the rail, not against the slide background.
// canvas is the slide background the band's alpha modifiers composite over.
// ok is false when the template cannot be read or the layout is not in it;
// band is "" when nothing is drawn behind the placeholder and bandPicture
// ("picture") when the surface is a picture or gradient, which generation
// leaves alone.
func PredictBandUnderPlaceholder(layout *types.LayoutMetadata, ph *types.PlaceholderInfo, themeColors []types.ThemeColor, canvas string) (band string, ok bool) {
	if layout == nil || ph == nil || layout.TemplatePath == "" || layout.ID == "" {
		return "", false
	}
	probe, closeProbe := openFooterProbe(layout.TemplatePath, layout.SlideWidth, layout.SlideHeight)
	defer closeProbe()
	if !probe.holdsLayout(layout.ID) {
		return "", false
	}
	layoutData, err := probe.readLayoutFile(layout.ID)
	if err != nil {
		return "", false
	}
	masterData := probe.masterXMLForLayout(layout.ID)
	styles := probe.inheritedTextStylesForLayout(layout.ID, layoutData)
	override := template.EffectiveColorMap(layoutData, masterData)
	// The slide placeholder carries the layout placeholder's own type and idx:
	// a title is matched by type alone, any other by its idx.
	if ph.Type == types.PlaceholderTitle {
		return bandUnderPlaceholder(styles, &placeholderXML{Type: "title"}, themeColors, canvas, override), true
	}
	idx := ph.Index
	return bandUnderPlaceholder(styles, &placeholderXML{Index: &idx}, themeColors, canvas, override), true
}
