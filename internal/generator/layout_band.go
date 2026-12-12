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
		return ""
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
