package template

import (
	"bytes"
	"encoding/xml"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Full-bleed canvas shapes (go-slide-creator-6td35).
//
// A layout or master can paint its "background" as an ordinary shape instead of
// <p:bg>: an opaque rectangle the size of the slide, under every
// placeholder. Text on it is judged against that shape, not against <p:bg>.

// fullBleedTolerance is how much of the slide a shape may miss and still be
// the canvas: 98% coverage, anchored within 2% of the origin.
const fullBleedTolerance = 0.02

// Canvas is the resolved visible canvas a layout's placeholders sit on.
type Canvas struct {
	// Kind is BackgroundSolid (Ref/Mods hold the colour), BackgroundUnknown
	// (gradient, picture, translucent), or BackgroundNone.
	Kind BackgroundDeclaration
	Ref  string
	Mods types.BackgroundColorModifiers
}

var layoutShowMasterSp = regexp.MustCompile(`<p:sldLayout\b[^>]*\sshowMasterSp="(0|false)"`)

type canvasXfrmXML struct {
	Off struct {
		X int64 `xml:"x,attr"`
		Y int64 `xml:"y,attr"`
	} `xml:"off"`
	Ext struct {
		CX int64 `xml:"cx,attr"`
		CY int64 `xml:"cy,attr"`
	} `xml:"ext"`
}

type canvasShapeXML struct {
	NvPr struct {
		Placeholder *struct{} `xml:"ph"`
	} `xml:"nvSpPr>nvPr"`
	SpPr struct {
		Xfrm canvasXfrmXML `xml:"xfrm"`
		Geom *struct {
			Prst string `xml:"prst,attr"`
		} `xml:"prstGeom"`
		Cust      *struct{} `xml:"custGeom"`
		NoFill    *struct{} `xml:"noFill"`
		SolidFill *struct {
			Inner []byte `xml:",innerxml"`
		} `xml:"solidFill"`
		GradFill *struct{} `xml:"gradFill"`
		BlipFill *struct{} `xml:"blipFill"`
		PattFill *struct{} `xml:"pattFill"`
		GrpFill  *struct{} `xml:"grpFill"`
	} `xml:"spPr"`
	Style *struct {
		FillRef struct {
			Idx string `xml:"idx,attr"`
		} `xml:"fillRef"`
	} `xml:"style"`
}

func coversSlide(x canvasXfrmXML, slideW, slideH int64) bool {
	if x.Ext.CX <= 0 || x.Ext.CY <= 0 {
		return false
	}
	tolW, tolH := int64(float64(slideW)*fullBleedTolerance), int64(float64(slideH)*fullBleedTolerance)
	return x.Off.X <= tolW && x.Off.Y <= tolH &&
		x.Off.X+x.Ext.CX >= slideW-tolW && x.Off.Y+x.Ext.CY >= slideH-tolH
}

// fullBleedCanvas returns the topmost full-bleed non-placeholder shape directly under the XML's shape tree. Full-bleed <p:pic> elements are
// ignored: a slide-size graphic is usually transparent artwork over <p:bg>. Zero slide dimensions disable
// the search (BackgroundNone).
func fullBleedCanvas(xmlData []byte, slideW, slideH int64, clrMap map[string]string) Canvas {
	if slideW <= 0 || slideH <= 0 || !bytes.Contains(xmlData, []byte("<p:spTree")) {
		return Canvas{}
	}
	dec := xml.NewDecoder(bytes.NewReader(xmlData))
	depth, inTree := 0, false
	result := Canvas{}
	for {
		tok, err := dec.Token()
		if err != nil {
			return result
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if !inTree {
				if t.Name.Local == "spTree" {
					inTree, depth = true, 0
				}
				continue
			}
			switch t.Name.Local {
			case "sp":
				if depth != 0 {
					depth++
					continue
				}
				var sp canvasShapeXML
				if dec.DecodeElement(&sp, &t) != nil {
					return result
				}
				if c, ok := canvasFromShape(sp, slideW, slideH, clrMap); ok {
					result = c
				}
			default:
				depth++
			}
		case xml.EndElement:
			if !inTree {
				continue
			}
			if depth == 0 {
				return result // end of spTree
			}
			depth--
		}
	}
}

func canvasFromShape(sp canvasShapeXML, slideW, slideH int64, clrMap map[string]string) (Canvas, bool) {
	if sp.NvPr.Placeholder != nil || !coversSlide(sp.SpPr.Xfrm, slideW, slideH) {
		return Canvas{}, false
	}
	if sp.SpPr.Cust != nil || (sp.SpPr.Geom != nil && sp.SpPr.Geom.Prst != "rect") {
		return Canvas{}, false
	}
	f := sp.SpPr
	switch {
	case f.NoFill != nil:
		return Canvas{}, false
	case f.GradFill != nil, f.BlipFill != nil, f.PattFill != nil, f.GrpFill != nil:
		return Canvas{Kind: BackgroundUnknown}, true
	case f.SolidFill != nil:
		mods := parseColorModifiers(f.SolidFill.Inner)
		ref := refFromFillXML(f.SolidFill.Inner, clrMap)
		if ref == "" || (mods.HasAlpha && mods.Alpha < 100000) {
			return Canvas{Kind: BackgroundUnknown}, true
		}
		return Canvas{Kind: BackgroundSolid, Ref: ref, Mods: mods}, true
	case sp.Style != nil:
		if idx, err := strconv.Atoi(strings.TrimSpace(sp.Style.FillRef.Idx)); err == nil && idx > 0 {
			return Canvas{Kind: BackgroundUnknown}, true
		}
	}
	return Canvas{}, false
}

// ResolveCanvas resolves what a layout's placeholders sit on, topmost first:
// a full-bleed layout shape, a full-bleed master shape (unless the layout hides
// master shapes), the layout's own <p:bg>, then the master's <p:bg>. A
// gradient, picture or translucent canvas is BackgroundUnknown and never falls
// through to a colour underneath. Zero slide dimensions skip the shape search.
func ResolveCanvas(layoutXML, masterXML []byte, slideW, slideH int64) Canvas {
	clrMap := EffectiveColorMap(layoutXML, masterXML)
	if c := fullBleedCanvas(layoutXML, slideW, slideH, clrMap); c.Kind != BackgroundNone {
		return c
	}
	if !layoutShowMasterSp.Match(layoutXML) {
		if c := fullBleedCanvas(masterXML, slideW, slideH, clrMap); c.Kind != BackgroundNone {
			return c
		}
	}
	for _, data := range [][]byte{layoutXML, masterXML} {
		switch LayoutBackgroundDeclaration(data) {
		case BackgroundUnknown:
			return Canvas{Kind: BackgroundUnknown}
		case BackgroundSolid:
			return Canvas{Kind: BackgroundSolid, Ref: ResolveBackgroundRefMapped(data, clrMap), Mods: ResolveLayoutBackgroundModifiers(data)}
		}
	}
	return Canvas{}
}
