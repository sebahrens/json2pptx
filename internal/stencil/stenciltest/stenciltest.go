// Package stenciltest builds small stencil packs in memory for tests, so no
// binary fixtures are committed.
package stenciltest

import (
	"archive/zip"
	"bytes"
	"fmt"
	"strings"
)

// Rel is a relationship of a stencil slide.
type Rel struct {
	ID, Type, Target string
}

// Image relationship type, for convenience.
const (
	ImageRel     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/image"
	ChartRel     = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/chart"
	HyperlinkRel = "http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink"
)

// Slide is one stencil slide.
type Slide struct {
	Name   string // cSld name
	Notes  string // speaker notes text, one paragraph per line ("" for none)
	Shapes string // XML of the spTree children after the group header
	Rels   []Rel
	Media  map[string][]byte // part name ("ppt/media/a.png") -> bytes
	// ExtraNS adds namespace declarations to the slide root (prefix -> URI).
	ExtraNS map[string]string
}

// Text returns a p:sp text box shape.
func Text(id int, name, text, fill string) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr/><p:nvPr/></p:nvSpPr>`+
		`<p:spPr><a:xfrm><a:off x="%d" y="1500000"/><a:ext cx="1800000" cy="900000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom>%s</p:spPr>`+
		`<p:txBody><a:bodyPr wrap="square"/><a:lstStyle/><a:p><a:pPr algn="ctr"/><a:r><a:rPr lang="en-US" sz="1400" b="1"><a:solidFill><a:schemeClr val="bg1"/></a:solidFill></a:rPr><a:t>%s</a:t></a:r></a:p></p:txBody></p:sp>`,
		id, name, 500000+id*100000, fill, text)
}

// SchemeFill is a theme-coloured solid fill.
const SchemeFill = `<a:solidFill><a:schemeClr val="accent1"/></a:solidFill>`

// Group wraps inner shapes in a p:grpSp.
func Group(id int, name, inner string) string {
	return fmt.Sprintf(`<p:grpSp><p:nvGrpSpPr><p:cNvPr id="%d" name="%s"/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>`+
		`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>%s</p:grpSp>`, id, name, inner)
}

// TitlePlaceholder is a layout placeholder the renderer must skip.
func TitlePlaceholder(id int) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Title"/><p:cNvSpPr/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/>`+
		`<p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:r><a:rPr lang="en-US"/><a:t>Stencil title</a:t></a:r></a:p></p:txBody></p:sp>`, id)
}

// Connector is a p:cxnSp glued to two shapes by id.
func Connector(id, from, to int) string {
	return fmt.Sprintf(`<p:cxnSp><p:nvCxnSpPr><p:cNvPr id="%d" name="Connector %d"/><p:cNvCxnSpPr><a:stCxn id="%d" idx="3"/><a:endCxn id="%d" idx="1"/></p:cNvCxnSpPr><p:nvPr/></p:nvCxnSpPr>`+
		`<p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="100" cy="0"/></a:xfrm><a:prstGeom prst="line"><a:avLst/></a:prstGeom></p:spPr></p:cxnSp>`, id, id, from, to)
}

// Picture is a p:pic using the given relationship id.
func Picture(id int, name, relID string) string {
	return fmt.Sprintf(`<p:pic><p:nvPicPr><p:cNvPr id="%d" name="%s"/><p:cNvPicPr/><p:nvPr/></p:nvPicPr>`+
		`<p:blipFill><a:blip r:embed="%s"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>`+
		`<p:spPr><a:xfrm><a:off x="100000" y="100000"/><a:ext cx="400000" cy="400000"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`, id, name, relID)
}

const nsDecl = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`

// Build assembles a minimal pptx package holding the slides.
func Build(slides []Slide) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name, data string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(data))
	}
	const xmlHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n"
	var ct strings.Builder
	ct.WriteString(xmlHeader + `<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/>`)
	ct.WriteString(`<Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/>`)
	var sldIDs, presRels strings.Builder
	for i, s := range slides {
		n := i + 1
		sldIDs.WriteString(fmt.Sprintf(`<p:sldId id="%d" r:id="rId%d"/>`, 255+n, n))
		presRels.WriteString(fmt.Sprintf(`<Relationship Id="rId%d" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slide" Target="slides/slide%d.xml"/>`, n, n))
		ct.WriteString(fmt.Sprintf(`<Override PartName="/ppt/slides/slide%d.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slide+xml"/>`, n))

		extra := ""
		for k, v := range s.ExtraNS {
			extra += fmt.Sprintf(` xmlns:%s="%s"`, k, v)
		}
		put(fmt.Sprintf("ppt/slides/slide%d.xml", n), xmlHeader+fmt.Sprintf(`<p:sld %s%s><p:cSld name="%s"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>%s</p:spTree></p:cSld></p:sld>`, nsDecl, extra, s.Name, s.Shapes))

		rels := s.Rels
		if s.Notes != "" {
			rels = append(append([]Rel(nil), rels...), Rel{ID: "rIdNotes", Type: "http://schemas.openxmlformats.org/officeDocument/2006/relationships/notesSlide", Target: fmt.Sprintf("../notesSlides/notesSlide%d.xml", n)})
			var paras strings.Builder
			for _, line := range strings.Split(s.Notes, "\n") {
				paras.WriteString(`<a:p><a:r><a:t>` + line + `</a:t></a:r></a:p>`)
			}
			put(fmt.Sprintf("ppt/notesSlides/notesSlide%d.xml", n), xmlHeader+fmt.Sprintf(`<p:notes %s><p:cSld><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>`+
				`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide Image"/><p:cNvSpPr/><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>`+
				`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes"/><p:cNvSpPr/><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/>%s</p:txBody></p:sp>`+
				`</p:spTree></p:cSld></p:notes>`, nsDecl, paras.String()))
			put(fmt.Sprintf("ppt/notesSlides/_rels/notesSlide%d.xml.rels", n), xmlHeader+`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"></Relationships>`)
		}
		var rb strings.Builder
		for _, r := range rels {
			mode := ""
			if r.Type == HyperlinkRel {
				mode = ` TargetMode="External"`
			}
			rb.WriteString(fmt.Sprintf(`<Relationship Id="%s" Type="%s" Target="%s"%s/>`, r.ID, r.Type, r.Target, mode))
		}
		put(fmt.Sprintf("ppt/slides/_rels/slide%d.xml.rels", n), xmlHeader+`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+rb.String()+`</Relationships>`)
		for name, data := range s.Media {
			put(name, string(data))
		}
	}
	ct.WriteString(`</Types>`)
	put("[Content_Types].xml", ct.String())
	put("_rels/.rels", xmlHeader+`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`)
	put("ppt/presentation.xml", xmlHeader+fmt.Sprintf(`<p:presentation %s><p:sldIdLst>%s</p:sldIdLst><p:sldSz cx="12192000" cy="6858000"/></p:presentation>`, nsDecl, sldIDs.String()))
	put("ppt/_rels/presentation.xml.rels", xmlHeader+`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+presRels.String()+`</Relationships>`)
	_ = zw.Close()
	return buf.Bytes()
}

// PNG is a valid 1x1 PNG.
var PNG = []byte{0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a, 0x00, 0x00, 0x00, 0x0d, 0x49, 0x48, 0x44, 0x52,
	0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1f, 0x15, 0xc4, 0x89,
	0x00, 0x00, 0x00, 0x0d, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9c, 0x63, 0xf8, 0xff, 0xff, 0x3f, 0x00, 0x05,
	0xfe, 0x02, 0xfe, 0xa7, 0x35, 0x81, 0x84, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4e, 0x44, 0xae, 0x42,
	0x60, 0x82}

// ProcessStencil returns a four-step process stencil (droppable steps) with a
// logo picture, connectors between the steps and a title placeholder.
func ProcessStencil() Slide {
	var inner strings.Builder
	inner.WriteString(TitlePlaceholder(2))
	for i := 0; i < 4; i++ {
		id := 10 + i*10
		grp := Text(id+1, fmt.Sprintf("slot:steps[%d].heading", i), fmt.Sprintf("Step %d heading", i+1), SchemeFill) +
			Text(id+2, fmt.Sprintf("slot:steps[%d].body", i), fmt.Sprintf("Step %d body text", i+1), SchemeFill)
		inner.WriteString(Group(id, fmt.Sprintf("item:steps[%d]", i), grp))
	}
	inner.WriteString(Connector(60, 11, 21))
	inner.WriteString(Connector(61, 21, 31))
	inner.WriteString(Connector(62, 31, 41))
	inner.WriteString(Picture(70, "Logo", "rId2"))
	return Slide{
		Name:   "process-4",
		Notes:  "stencil: process-4\ndescription: Four-step process strip\nkind: process\ndroppable: steps",
		Shapes: inner.String(),
		Rels:   []Rel{{ID: "rId2", Type: ImageRel, Target: "../media/logo.png"}},
		Media:  map[string][]byte{"ppt/media/logo.png": PNG},
	}
}

// NodesStencil returns a six-node stencil with a centre label, not droppable.
func NodesStencil() Slide {
	var inner strings.Builder
	inner.WriteString(Text(10, "slot:center.label", "Centre", SchemeFill))
	for i := 0; i < 6; i++ {
		inner.WriteString(Text(20+i, fmt.Sprintf("slot:nodes[%d].label", i), fmt.Sprintf("Node %d", i+1), SchemeFill))
	}
	return Slide{Name: "nodes-6", Notes: "stencil: nodes-6\ndescription: Six nodes around a hub\nkind: cycle", Shapes: inner.String()}
}
