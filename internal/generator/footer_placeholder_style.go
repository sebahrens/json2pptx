package generator

import (
	"regexp"
	"strconv"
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
	regexSpShape     = regexp.MustCompile(`(?s)<p:sp>.*?</p:sp>`)
	regexFooterPH    = regexp.MustCompile(`<p:ph\b[^>]*\btype="(dt|ftr|sldNum)"`)
	regexLstStyleSz  = regexp.MustCompile(`(?s)<a:lvl1pPr\b[^>]*>.*?<a:defRPr\b[^>]*\bsz="(\d+)"`)
	regexAnyRunSz    = regexp.MustCompile(`<a:(?:rPr|defRPr)\b[^>]*\bsz="(\d+)"`)
	regexHF          = regexp.MustCompile(`<p:hf\b([^>]*?)/?>`)
	regexHFSldNumOff = regexp.MustCompile(`\bsldNum="(0|false)"`)
	regexHFDtOff     = regexp.MustCompile(`\bdt="(0|false)"`)
	regexHFFtrOff    = regexp.MustCompile(`\bftr="(0|false)"`)
)

// footerPlaceholderSizes returns the text size, in hundredths of a point, that
// each dt / ftr / sldNum placeholder of a layout or master declares, keyed
// "type:dt" etc. A placeholder that declares none is absent from the map.
func footerPlaceholderSizes(partXML []byte) map[string]int {
	sizes := map[string]int{}
	for _, sp := range regexSpShape.FindAll(partXML, -1) {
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

// footerSize is the size footer text starts at in this slot: the template's
// own, else the generator default.
func (t *transformXML) footerSize() int {
	if t != nil && t.fontSize > 0 {
		return t.fontSize
	}
	return footerFontSize
}
