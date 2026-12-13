package pptx

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"regexp"
	"strconv"
)

// OOXML bounds of p:sldSz (ECMA-376 ST_SlideSizeCoordinate), the range
// template conformance already enforces on a template.
const (
	minSlideSizeEMU int64 = 914400
	maxSlideSizeEMU int64 = 51206400
)

var sldSzRe = regexp.MustCompile(`<(?:\w+:)?sldSz\b[^>]*\bcx="(-?\d+)"[^>]*\bcy="(-?\d+)"`)

// slideSize reads p:sldSz from presentation.xml. ok is false when the part or
// the element is absent or its attributes are not integers.
func (ov *OutputValidator) slideSize() (cx, cy int64, ok bool) {
	data, err := ov.pkg.ReadEntry("ppt/presentation.xml")
	if err != nil {
		return 0, 0, false
	}
	m := sldSzRe.FindSubmatch(data)
	if m == nil {
		return 0, 0, false
	}
	cx, err1 := strconv.ParseInt(string(m[1]), 10, 64)
	cy, err2 := strconv.ParseInt(string(m[2]), 10, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, false
	}
	return cx, cy, true
}

// slideSizeFindings reports a p:sldSz outside the OOXML range: PowerPoint does
// not open a presentation whose slide size is zero, negative or beyond
// 914400..51206400 EMU (go-slide-creator-0fqtf).
func (ov *OutputValidator) slideSizeFindings() []Finding {
	cx, cy, ok := ov.slideSize()
	if !ok {
		return nil
	}
	in := func(v int64) bool { return v >= minSlideSizeEMU && v <= maxSlideSizeEMU }
	if in(cx) && in(cy) {
		return nil
	}
	return []Finding{ov.packageFinding("OPC_SLIDE_SIZE_INVALID", "ppt/presentation.xml",
		fmt.Sprintf("p:sldSz cx=%d cy=%d; each must be %d..%d EMU", cx, cy, minSlideSizeEMU, maxSlideSizeEMU))}
}

// chromeSp decodes the placeholder type and explicit transform of a shape.
type chromeSp struct {
	NvSpPr struct {
		NvPr struct {
			PH *struct {
				Type string `xml:"type,attr"`
			} `xml:"ph"`
		} `xml:"nvPr"`
	} `xml:"nvSpPr"`
	SpPr struct {
		Xfrm *struct {
			Off struct {
				X int64 `xml:"x,attr"`
				Y int64 `xml:"y,attr"`
			} `xml:"off"`
			Ext struct {
				CX int64 `xml:"cx,attr"`
				CY int64 `xml:"cy,attr"`
			} `xml:"ext"`
		} `xml:"xfrm"`
	} `xml:"spPr"`
}

// chromePlaceholderTypes are the footer-family placeholders the engine writes
// onto a slide.
var chromePlaceholderTypes = map[string]bool{"dt": true, "ftr": true, "sldNum": true}

// chromeOffSlideFindings reports a footer, date or slide-number box written
// with an explicit transform that reaches outside the slide: the page number is
// then clipped or absent and nothing else says so (go-slide-creator-h29nd).
func (ov *OutputValidator) chromeOffSlideFindings() []Finding {
	w, h, ok := ov.slideSize()
	if !ok || w <= 0 || h <= 0 {
		return nil
	}
	var findings []Finding
	for _, slidePath := range ov.pkg.Entries() {
		slideIdx := slideIndexFromPart(slidePath)
		if slideIdx < 0 {
			continue
		}
		data, err := ov.pkg.ReadEntry(slidePath)
		if err != nil {
			continue
		}
		dec := xml.NewDecoder(bytes.NewReader(data))
		for {
			tok, err := dec.Token()
			if err != nil {
				break // malformed XML is reported by the structural validator
			}
			start, isStart := tok.(xml.StartElement)
			if !isStart || start.Name.Local != "sp" {
				continue
			}
			var sp chromeSp
			if err := dec.DecodeElement(&sp, &start); err != nil {
				continue
			}
			ph, xf := sp.NvSpPr.NvPr.PH, sp.SpPr.Xfrm
			if ph == nil || xf == nil || !chromePlaceholderTypes[ph.Type] {
				continue
			}
			l, t, r, b := xf.Off.X, xf.Off.Y, xf.Off.X+xf.Ext.CX, xf.Off.Y+xf.Ext.CY
			if l >= 0 && t >= 0 && r <= w && b <= h {
				continue
			}
			findings = append(findings, Finding{
				Code: "OOXML_CHROME_OFF_SLIDE", Severity: SeverityWarning, Path: slidePath,
				Message: fmt.Sprintf("%s placeholder box x=%d..%d y=%d..%d lies outside the %d x %d slide; the footer or page number is clipped or missing",
					ph.Type, l, r, t, b, w, h),
				Phase: "ooxml", Validator: "geometry", SlideIndex: slideIdx,
				SourcePath: sourcePathFromSlideIndex(slideIdx), Scope: RepairScopeGenerator,
			})
		}
	}
	return findings
}
