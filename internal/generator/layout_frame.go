package generator

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// layoutFrame is the layout-authored look of a placeholder's frame that the
// slide shape model does not parse: its geometry (preset or custom) and its
// outline, kept as raw DrawingML so a picture that fills the placeholder can
// keep the mask and border the designer drew (go-slide-creator-c6vy8).
type layoutFrame struct {
	GeometryXML string // a:prstGeom or a:custGeom, verbatim
	LineXML     string // a:ln, verbatim
}

// extractLayoutFrames maps a layout's shape id to the geometry and outline
// declared in its spPr. Shapes without either are absent.
func extractLayoutFrames(layoutData []byte) map[uint32]*layoutFrame {
	var doc struct {
		Shapes []struct {
			NvPr struct {
				CNvPr struct {
					ID uint32 `xml:"id,attr"`
				} `xml:"cNvPr"`
			} `xml:"nvSpPr"`
			SpPr struct {
				Inner string `xml:",innerxml"`
			} `xml:"spPr"`
		} `xml:"cSld>spTree>sp"`
	}
	if err := xml.Unmarshal(layoutData, &doc); err != nil {
		return nil
	}
	frames := map[uint32]*layoutFrame{}
	for _, sp := range doc.Shapes {
		if f := parseLayoutFrame(sp.SpPr.Inner); f != nil {
			frames[sp.NvPr.CNvPr.ID] = f
		}
	}
	return frames
}

// parseLayoutFrame lifts the top-level a:prstGeom / a:custGeom / a:ln
// children out of an spPr fragment, verbatim.
func parseLayoutFrame(inner string) *layoutFrame {
	d := xml.NewDecoder(bytes.NewReader([]byte(inner)))
	d.Strict = false
	frame := &layoutFrame{}
	depth := 0
	for {
		start := d.InputOffset()
		tok, err := d.Token()
		if err == io.EOF || err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			if depth == 0 && (t.Name.Local == "prstGeom" || t.Name.Local == "custGeom" || t.Name.Local == "ln") {
				if err := d.Skip(); err != nil {
					return nil
				}
				raw := inner[start:d.InputOffset()]
				if t.Name.Local == "ln" {
					frame.LineXML = raw
				} else {
					frame.GeometryXML = raw
				}
				continue
			}
			depth++
		case xml.EndElement:
			depth--
		}
	}
	if frame.GeometryXML == "" && frame.LineXML == "" {
		return nil
	}
	return frame
}

// attachLayoutFrames records each placeholder's layout frame on its slide
// shape (matched by shape id).
func attachLayoutFrames(shapes []shapeXML, layoutData []byte) {
	markDatePrompts(shapes, layoutData)
	frames := extractLayoutFrames(layoutData)
	if len(frames) == 0 {
		return
	}
	for i := range shapes {
		if shapes[i].NonVisualProperties.NvPr.Placeholder == nil {
			continue
		}
		shapes[i].layoutFrame = frames[shapes[i].NonVisualProperties.ConnectionNonVisual.ID]
	}
}

// pictureOrigin describes how a picture that fills a placeholder keeps that
// placeholder's identity and frame.
type pictureOrigin struct {
	PlaceholderXML string // <p:ph .../> for nvPr, "" when the picture is free
	Rot            int64
	FlipH, FlipV   bool
	GeometryXML    string
	LineXML        string
}

// pictureOriginFor returns the placeholder identity and frame a picture should
// inherit when it fills shape. Only true picture placeholders (type="pic")
// are carried: a picture dropped into a body placeholder stays free.
func pictureOriginFor(shape *shapeXML) pictureOrigin {
	if shape == nil {
		return pictureOrigin{}
	}
	ph := shape.NonVisualProperties.NvPr.Placeholder
	if ph == nil || ph.Type != "pic" {
		return pictureOrigin{}
	}
	o := pictureOrigin{PlaceholderXML: `<p:ph type="pic"`}
	if ph.Index != nil {
		o.PlaceholderXML += fmt.Sprintf(` idx="%d"`, *ph.Index)
	}
	o.PlaceholderXML += `/>`
	if t := shape.ShapeProperties.Transform; t != nil {
		o.Rot, o.FlipH, o.FlipV = t.Rot, t.FlipH, t.FlipV
	}
	if f := shape.layoutFrame; f != nil {
		o.GeometryXML, o.LineXML = f.GeometryXML, f.LineXML
	}
	return o
}

// markDatePrompts flags the slide shapes whose layout placeholder is prompted
// with a date field (a:fld type="datetime..."): the layout says a date goes
// there, whatever its placeholder type is.
func markDatePrompts(shapes []shapeXML, layoutData []byte) {
	var doc struct {
		Shapes []struct {
			NvPr struct {
				CNvPr struct {
					ID uint32 `xml:"id,attr"`
				} `xml:"cNvPr"`
			} `xml:"nvSpPr"`
			Body struct {
				Inner string `xml:",innerxml"`
			} `xml:"txBody"`
		} `xml:"cSld>spTree>sp"`
	}
	if !bytes.Contains(layoutData, []byte(`type="datetime`)) || xml.Unmarshal(layoutData, &doc) != nil {
		return
	}
	dates := map[uint32]bool{}
	for _, sp := range doc.Shapes {
		if strings.Contains(sp.Body.Inner, `type="datetime`) {
			dates[sp.NvPr.CNvPr.ID] = true
		}
	}
	for i := range shapes {
		if shapes[i].NonVisualProperties.NvPr.Placeholder != nil && dates[shapes[i].NonVisualProperties.ConnectionNonVisual.ID] {
			shapes[i].promptsDate = true
		}
	}
}
