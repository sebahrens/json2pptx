package pptx

import (
	"encoding/xml"
	"strings"
	"unicode"
)

// WrappedFigure is a short figure ("9.5 h", "under 3") a written shape sets on
// one paragraph that is wider than the line it has, so it wraps at its space.
type WrappedFigure struct {
	ShapeID, Text     string
	NeedEMU, AvailEMU int64
}

// WrappedFigures returns the short figure paragraphs (at most 16 characters,
// a digit and a space) of the non-placeholder preset shapes in shapesXML that
// wrap, measured as UnfitWords measures. A figure that wraps reads as two
// fragments ("9.5 / h"), which UnfitWords does not see because each word fits.
func WrappedFigures(shapesXML, fontName string) []WrappedFigure {
	face := measureFaceFor(fontName).name
	var out []WrappedFigure
	for _, raw := range ShapeElementRE.FindAllString(shapesXML, -1) {
		if strings.Contains(raw, "<p:ph") {
			continue
		}
		var sp wordFitShape
		if err := xml.Unmarshal([]byte(raw), &sp); err != nil || sp.TxBody == nil || sp.SpPr.PrstGeom == nil ||
			sp.TxBody.BodyPr.Wrap == "none" || (sp.TxBody.BodyPr.Vert != "" && sp.TxBody.BodyPr.Vert != "horz") {
			continue
		}
		out = append(out, sp.wrappedFigures(face)...)
	}
	return out
}

func (sp *wordFitShape) wrappedFigures(face string) []WrappedFigure {
	textW := sp.textWidthEMU()
	scale := 1.0
	if na := sp.TxBody.BodyPr.NormAutofit; na != nil && na.FontScale > 0 {
		scale = float64(na.FontScale) / autofitScaleDenominator
	}
	var out []WrappedFigure
	for _, p := range sp.TxBody.P {
		var text strings.Builder
		size, bold := 0, false
		for _, r := range p.R {
			text.WriteString(r.T)
			if size == 0 {
				size, bold = r.RPr.Sz, r.RPr.B == "1" || r.RPr.B == "true"
			}
		}
		t := strings.TrimSpace(text.String())
		if size <= 0 || len([]rune(t)) > 16 || !strings.ContainsFunc(t, unicode.IsDigit) || !strings.ContainsFunc(t, unicode.IsSpace) {
			continue
		}
		avail := textW - max(p.PPr.MarL, 0) - max(p.PPr.MarR, 0)
		if w, ok := wordOverflowEMU(t, face, float64(size)/100*scale, bold, avail); ok {
			out = append(out, WrappedFigure{ShapeID: sp.NvSpPr.CNvPr.ID, Text: t, NeedEMU: w, AvailEMU: max(avail, 0)})
		}
	}
	return out
}
