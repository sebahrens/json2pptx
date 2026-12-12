package pptx

import (
	"bytes"
	"fmt"
)

// ShapeOptions configures the generation of a p:sp (shape) element.
type ShapeOptions struct {
	// ID is the unique shape ID (cNvPr/@id). Required.
	ID uint32

	// Name is the shape name (cNvPr/@name). Defaults to "Shape N".
	Name string

	// Description is the alt text (cNvPr/@descr). Optional.
	Description     string
	HyperlinkRelID  string // Relationship ID for a clickable shape
	HyperlinkAction string // Optional OOXML action, e.g. ppaction://hlinksldjump

	// Bounds defines position and size in EMU.
	Bounds RectEmu

	// Geometry is the preset geometry type. Required.
	Geometry PresetGeometry

	// Adjustments are optional custom adjustment handle values.
	// If empty, the shape uses its default geometry.
	Adjustments []AdjustValue

	// Fill is the shape fill. If zero value, no fill element is emitted.
	Fill Fill

	// Line is the shape outline. If zero value (Width==0 and Fill.IsZero()),
	// no line element is emitted.
	Line Line

	// Text is the optional text body. If nil, a minimal empty txBody is emitted
	// (required by the OOXML spec for p:sp elements).
	Text *TextBody

	// TxBox marks the shape as a text box (cNvSpPr txBox="1").
	TxBox bool

	// Rotation in 60,000ths of a degree (e.g. 5400000 = 90°).
	Rotation int64

	// FlipH mirrors the shape horizontally.
	FlipH bool

	// FlipV mirrors the shape vertically.
	FlipV bool
}

// GenerateShape generates a complete p:sp XML element for a preset geometry shape.
//
// The generated element includes:
//   - p:nvSpPr: Non-visual properties (cNvPr, cNvSpPr, nvPr)
//   - p:spPr: Shape properties (xfrm, prstGeom, fill, line)
//   - p:txBody: Text body (from Text option, or minimal default)
func GenerateShape(opts ShapeOptions) ([]byte, error) {
	if opts.ID == 0 {
		return nil, fmt.Errorf("ShapeOptions.ID is required")
	}
	if opts.Geometry == "" {
		return nil, fmt.Errorf("ShapeOptions.Geometry is required")
	}

	name := opts.Name
	if name == "" {
		name = fmt.Sprintf("Shape %d", opts.ID)
	}

	// Record the shrink PowerPoint should apply, so the stored file renders the
	// same everywhere (go-slide-creator-wvr0).
	// Degenerate shapes keep one line of text: an axis too small for the
	// margin plus one line has its insets clamped (EffectiveTextInsets).
	if opts.Text != nil {
		if opts.Text.Insets != [4]int64{} {
			opts.Text.ExplicitInsets = true
		}
		opts.Text.Insets = writtenTextInsets(opts.Text, presetTextBounds(opts))
	}
	applyAutofitScale(opts.Text, autofitBounds(opts))

	var buf bytes.Buffer

	// p:sp
	buf.WriteString(`<p:sp>`)
	buf.WriteByte('\n')

	// --- nvSpPr ---
	buf.WriteString(`  <p:nvSpPr>`)
	buf.WriteByte('\n')

	// cNvPr
	fmt.Fprintf(&buf, `    <p:cNvPr id="%d" name="%s"`, opts.ID, escapeXMLAttr(name))
	if opts.Description != "" {
		fmt.Fprintf(&buf, ` descr="%s"`, escapeXMLAttr(opts.Description))
	}
	if opts.HyperlinkRelID != "" {
		buf.WriteString(`>`)
		fmt.Fprintf(&buf, `<a:hlinkClick r:id="%s"`, escapeXMLAttr(opts.HyperlinkRelID))
		if opts.HyperlinkAction != "" {
			fmt.Fprintf(&buf, ` action="%s"`, escapeXMLAttr(opts.HyperlinkAction))
		}
		buf.WriteString(`/></p:cNvPr>`)
	} else {
		buf.WriteString(`/>`)
	}
	buf.WriteByte('\n')

	// cNvSpPr
	if opts.TxBox {
		buf.WriteString(`    <p:cNvSpPr txBox="1"/>`)
	} else {
		buf.WriteString(`    <p:cNvSpPr/>`)
	}
	buf.WriteByte('\n')

	// nvPr
	buf.WriteString(`    <p:nvPr/>`)
	buf.WriteByte('\n')

	buf.WriteString(`  </p:nvSpPr>`)
	buf.WriteByte('\n')

	// --- spPr ---
	buf.WriteString(`  <p:spPr>`)
	buf.WriteByte('\n')

	// xfrm
	buf.WriteString(`    `)
	WriteTransform(&buf, opts.Bounds, opts.Rotation, opts.FlipH, opts.FlipV)
	buf.WriteByte('\n')

	// prstGeom + avLst
	if opts.Geometry == GeomNotchedRect {
		buf.WriteString(notchedRectGeomXML(opts.Bounds, opts.Adjustments))
		buf.WriteByte('\n')
	} else {
		fmt.Fprintf(&buf, `    <a:prstGeom prst="%s">`, string(opts.Geometry))
		buf.WriteByte('\n')
		if len(opts.Adjustments) > 0 {
			buf.WriteString(`      <a:avLst>`)
			buf.WriteByte('\n')
			for _, adj := range opts.Adjustments {
				fmt.Fprintf(&buf, `        <a:gd name="%s" fmla="val %d"/>`,
					escapeXMLAttr(adj.Name), adj.Value)
				buf.WriteByte('\n')
			}
			buf.WriteString(`      </a:avLst>`)
			buf.WriteByte('\n')
		} else {
			buf.WriteString(`      <a:avLst/>`)
			buf.WriteByte('\n')
		}
		buf.WriteString(`    </a:prstGeom>`)
		buf.WriteByte('\n')
	}

	// Fill
	if !opts.Fill.IsZero() {
		buf.WriteString(`    `)
		opts.Fill.WriteTo(&buf)
		buf.WriteByte('\n')
	}

	// Line
	if opts.Line.Width > 0 || !opts.Line.Fill.IsZero() {
		buf.WriteString(`    `)
		opts.Line.WriteTo(&buf)
		buf.WriteByte('\n')
	}

	buf.WriteString(`  </p:spPr>`)
	buf.WriteByte('\n')

	// --- txBody ---
	if opts.Text != nil {
		buf.WriteString(`  `)
		opts.Text.WriteTo(&buf)
		buf.WriteByte('\n')
	} else {
		// Minimal text body required by spec
		buf.WriteString(`  <p:txBody>`)
		buf.WriteByte('\n')
		buf.WriteString(`    <a:bodyPr/>`)
		buf.WriteByte('\n')
		buf.WriteString(`    <a:lstStyle/>`)
		buf.WriteByte('\n')
		buf.WriteString(`    <a:p/>`)
		buf.WriteByte('\n')
		buf.WriteString(`  </p:txBody>`)
		buf.WriteByte('\n')
	}

	buf.WriteString(`</p:sp>`)

	return buf.Bytes(), nil
}

// notchedRectDefaultAdj is the notch depth of a GeomNotchedRect with no
// authored "adj": the chevron preset's default.
const notchedRectDefaultAdj = 50000

// NotchedRectNotchEMU is the depth of a GeomNotchedRect's notch: its "adj"
// share (1/100000) of the shorter side, held to half the width.
func NotchedRectNotchEMU(adj int64, bounds RectEmu) int64 {
	if adj < 0 {
		adj = notchedRectDefaultAdj
	}
	notch := adj * min(bounds.CX, bounds.CY) / 100000
	return max(0, min(notch, bounds.CX/2))
}

// notchedRectGeomXML is the a:custGeom of a GeomNotchedRect in bounds: the
// path is in the shape's own EMU, and the text rectangle starts at the notch.
func notchedRectGeomXML(bounds RectEmu, adjustments []AdjustValue) string {
	adj := int64(-1)
	for _, a := range adjustments {
		if a.Name == "adj" {
			adj = a.Value
		}
	}
	w, h := max(bounds.CX, 1), max(bounds.CY, 1)
	n := NotchedRectNotchEMU(adj, bounds)
	return fmt.Sprintf(`    <a:custGeom><a:avLst/><a:gdLst><a:gd name="notch" fmla="val %d"/></a:gdLst><a:ahLst/><a:cxnLst/><a:rect l="notch" t="t" r="r" b="b"/><a:pathLst><a:path w="%d" h="%d"><a:moveTo><a:pt x="0" y="0"/></a:moveTo><a:lnTo><a:pt x="%d" y="0"/></a:lnTo><a:lnTo><a:pt x="%d" y="%d"/></a:lnTo><a:lnTo><a:pt x="0" y="%d"/></a:lnTo><a:lnTo><a:pt x="%d" y="%d"/></a:lnTo><a:close/></a:path></a:pathLst></a:custGeom>`,
		n, w, h, w, w, h, h, n, h/2)
}
