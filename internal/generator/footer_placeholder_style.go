package generator

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// Footer chrome is drawn as plain text boxes at the template's dt / ftr /
// sldNum slots. Two things of the template's own footer placeholders are
// honoured on top of their geometry (go-slide-creator-sx8m7):
//
//   - the text size of the placeholder (layout first, then master), so a
//     template that sets its footers in 9pt or 12pt is not drawn in a fixed
//     10.5pt;
//   - the layout's <p:hf> flags, OOXML's own way for a layout to say it shows
//     no slide number (sldNum="0") or no footer line (dt="0" and ftr="0").
//
// A layout that merely has no dt / ftr / sldNum placeholder is NOT a layout
// that opted out: most layouts of the shipped templates (title slides, section
// dividers, blank layouts) omit them and still carry the deck's footer, drawn
// at the master's slots. Only an explicit <p:hf> flag on the layout hides one.
// A master's <p:hf> is ignored: it describes defaults for new slides, and
// every shipped master sets some flags to 0 while expecting chrome.

const (
	// footerPlaceholderMaxSize keeps a template's footer size within a
	// footer's job; a placeholder set in display type is not followed.
	footerPlaceholderMaxSize = 1400 // 14pt
)

var (
	regexFooterPH   = regexp.MustCompile(`<p:ph\b[^>]*\btype="(dt|ftr|sldNum)"`)
	regexLstStyleSz = regexp.MustCompile(`(?s)<a:lvl1pPr\b[^>]*>.*?<a:defRPr\b[^>]*\bsz="(\d+)"`)
	regexAnyRunSz   = regexp.MustCompile(`<a:(?:rPr|defRPr)\b[^>]*\bsz="(\d+)"`)
	// regexLvl1Algn / regexPAlgn read a placeholder's declared alignment: its
	// list style first, then the first paragraph.
	regexLvl1Algn = regexp.MustCompile(`<a:lvl1pPr\b[^>]*\balgn="(l|r|ctr)"`)
	regexPAlgn    = regexp.MustCompile(`<a:pPr\b[^>]*\balgn="(l|r|ctr)"`)
	// regexInk reads a plain scheme or sRGB text colour (no lumMod / tint /
	// alpha child, which a chrome run cannot reproduce) of a placeholder's
	// default run properties, falling through to its first run.
	regexInk         = regexp.MustCompile(`<a:(?:defRPr|rPr|endParaRPr)\b[^>]*>\s*<a:solidFill>\s*<a:(schemeClr|srgbClr)\s+val="([^"]+)"\s*/>`)
	regexHF          = regexp.MustCompile(`<p:hf\b([^>]*?)/?>`)
	regexHFSldNumOff = regexp.MustCompile(`\bsldNum="(0|false)"`)
	regexHFDtOff     = regexp.MustCompile(`\bdt="(0|false)"`)
	regexHFFtrOff    = regexp.MustCompile(`\bftr="(0|false)"`)
	// regexShowMasterSpOff matches the root attribute of a layout that hides
	// the master's artwork.
	regexShowMasterSpOff = regexp.MustCompile(`<p:sldLayout\b[^>]*\bshowMasterSp="(0|false)"`)
)

// footerPlaceholderSizes returns the text size, in hundredths of a point, that
// each dt / ftr / sldNum placeholder of a layout or master declares, keyed
// "type:dt" etc. A placeholder that declares none is absent from the map.
func footerPlaceholderSizes(partXML []byte) map[string]int {
	sizes := map[string]int{}
	for _, sp := range pptx.ShapeElementRE.FindAll(partXML, -1) {
		ph := regexFooterPH.FindSubmatch(sp)
		if ph == nil {
			continue
		}
		m := regexLstStyleSz.FindSubmatch(sp)
		if m == nil {
			m = regexAnyRunSz.FindSubmatch(sp)
		}
		if m == nil {
			continue
		}
		size, err := strconv.Atoi(string(m[1]))
		if err != nil || size <= 0 {
			continue
		}
		sizes["type:"+string(ph[1])] = min(max(size, footerMinFontSize), footerPlaceholderMaxSize)
	}
	return sizes
}

// footerHiddenByLayout reports what a layout's <p:hf> turns off: the slide
// number (sldNum="0") and the footer line (dt="0" and ftr="0" both explicit).
func footerHiddenByLayout(layoutXML []byte) (pageNumber, leftFooter bool) {
	m := regexHF.FindSubmatch(layoutXML)
	if m == nil {
		return false, false
	}
	return regexHFSldNumOff.Match(m[1]), regexHFDtOff.Match(m[1]) && regexHFFtrOff.Match(m[1])
}

// artworkDrawsPageNumber reports whether a layout or master draws a slide
// number as artwork: a shape that is not a placeholder and holds a slidenum
// field (a designer's own number beside the logo). A placeholder never counts:
// it is only drawn on a slide that carries it, which is what the footer does
// (go-slide-creator-7hg4o).
func artworkDrawsPageNumber(xmlData []byte) bool {
	dec := xml.NewDecoder(bytes.NewReader(xmlData))
	type spState struct{ placeholder, field bool }
	var stack []*spState
	for {
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "sp":
				stack = append(stack, &spState{})
			case "ph":
				if n := len(stack); n > 0 {
					stack[n-1].placeholder = true
				}
			case "fld":
				if n := len(stack); n > 0 && isSlidenumField(t) {
					stack[n-1].field = true
				}
			}
		case xml.EndElement:
			if t.Name.Local == "sp" && len(stack) > 0 {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if top.field && !top.placeholder {
					return true
				}
			}
		}
	}
}

// isSlidenumField reports whether a fld element is a slide number field.
func isSlidenumField(t xml.StartElement) bool {
	for _, a := range t.Attr {
		if a.Name.Local == "type" && a.Value == "slidenum" {
			return true
		}
	}
	return false
}

// footerSize is the size footer text starts at in this slot: the template's
// own, else the generator default.
func (t *transformXML) footerSize() int {
	if t != nil && t.fontSize > 0 {
		return t.fontSize
	}
	return footerFontSize
}

// footerInk is a footer text colour a template's placeholder declares: a scheme
// colour name or a six-digit sRGB hex, never both.
type footerInk struct {
	scheme, hex string
}

// footerStyle is what a template's dt / ftr / sldNum placeholder says about its
// own text beyond size.
type footerStyle struct {
	ink   footerInk
	align string
}

// footerPlaceholderStyles returns the text colour and alignment each dt / ftr /
// sldNum placeholder of a layout or master declares, keyed "type:dt" etc.
// A placeholder that declares neither is absent from the map.
func footerPlaceholderStyles(partXML []byte) map[string]footerStyle {
	styles := map[string]footerStyle{}
	for _, sp := range pptx.ShapeElementRE.FindAll(partXML, -1) {
		ph := regexFooterPH.FindSubmatch(sp)
		if ph == nil {
			continue
		}
		var st footerStyle
		if m := regexInk.FindSubmatch(sp); m != nil {
			if string(m[1]) == "schemeClr" {
				st.ink.scheme = string(m[2])
			} else {
				st.ink.hex = strings.ToUpper(strings.TrimPrefix(string(m[2]), "#"))
			}
		}
		if m := regexLvl1Algn.FindSubmatch(sp); m != nil {
			st.align = string(m[1])
		} else if m := regexPAlgn.FindSubmatch(sp); m != nil {
			st.align = string(m[1])
		}
		if st != (footerStyle{}) {
			styles["type:"+string(ph[1])] = st
		}
	}
	return styles
}

// fill is the run fill for this ink; ok is false when the template declared none.
func (i footerInk) fill() (pptx.Fill, bool) {
	switch {
	case i.scheme != "":
		return pptx.SchemeFill(i.scheme), true
	case i.hex != "":
		return pptx.SolidFill(i.hex), true
	}
	return pptx.Fill{}, false
}

// footerAlign is the paragraph alignment of a footer slot: the template's own,
// else def.
func (t *transformXML) footerAlign(def string) string {
	if t != nil && t.align != "" {
		return t.align
	}
	return def
}
