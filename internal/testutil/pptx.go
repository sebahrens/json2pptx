package testutil

import (
	"fmt"
	"strings"
	"testing"
)

// MinimalPPTXOptions shapes the package MinimalPPTX builds.
type MinimalPPTXOptions struct {
	// Slides is the number of empty slides (ppt/slides/slideN.xml, listed in
	// the presentation and its relationships). Zero builds a presentation
	// with an empty slide list.
	Slides int
	// Application and AppVersion fill docProps/app.xml; when both are empty
	// the package carries no app.xml and no extended-properties relationship.
	Application string
	AppVersion  string
}

const (
	pptxXMLDecl  = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	relsNS       = "http://schemas.openxmlformats.org/package/2006/relationships"
	officeRelNS  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	contentTypes = "application/vnd.openxmlformats-officedocument.presentationml"
)

// MinimalPPTX builds the smallest well-formed PPTX the package validators and
// readers accept: content types, the package and presentation relationships,
// a presentation and opts.Slides empty slides. It returns the zip bytes. Tests
// that need a different package shape (extra or missing parts) build their own
// with ZipBytes.
func MinimalPPTX(t testing.TB, opts MinimalPPTXOptions) []byte {
	t.Helper()
	var overrides, sldIDs, presRels strings.Builder
	overrides.WriteString(`  <Override PartName="/ppt/presentation.xml" ContentType="` + contentTypes + `.presentation.main+xml"/>` + "\n")
	files := map[string]string{}
	for n := 1; n <= opts.Slides; n++ {
		fmt.Fprintf(&overrides, `  <Override PartName="/%s" ContentType="%s.slide+xml"/>`+"\n", SlidePath(n), contentTypes)
		fmt.Fprintf(&sldIDs, `    <p:sldId id="%d" r:id="rId%d"/>`+"\n", 255+n, n+1)
		fmt.Fprintf(&presRels, `  <Relationship Id="rId%d" Type="%s/slide" Target="slides/slide%d.xml"/>`+"\n", n+1, officeRelNS, n)
		files[SlidePath(n)] = pptxXMLDecl + `
<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
       xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main">
  <p:cSld>
    <p:spTree>
      <p:nvGrpSpPr>
        <p:cNvPr id="1" name=""/>
        <p:cNvGrpSpPr/>
        <p:nvPr/>
      </p:nvGrpSpPr>
      <p:grpSpPr/>
    </p:spTree>
  </p:cSld>
</p:sld>`
	}
	files["[Content_Types].xml"] = pptxXMLDecl + `
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
  <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
  <Default Extension="xml" ContentType="application/xml"/>
  <Default Extension="png" ContentType="image/png"/>
` + overrides.String() + `</Types>`

	pkgRels := `  <Relationship Id="rId1" Type="` + officeRelNS + `/officeDocument" Target="ppt/presentation.xml"/>` + "\n"
	if opts.Application != "" || opts.AppVersion != "" {
		pkgRels += `  <Relationship Id="rId2" Type="` + officeRelNS + `/extended-properties" Target="docProps/app.xml"/>` + "\n"
		files["docProps/app.xml"] = pptxXMLDecl + `
<Properties xmlns="http://schemas.openxmlformats.org/officeDocument/2006/extended-properties">
  <Application>` + opts.Application + `</Application>
  <AppVersion>` + opts.AppVersion + `</AppVersion>
</Properties>`
	}
	files["_rels/.rels"] = pptxXMLDecl + `
<Relationships xmlns="` + relsNS + `">
` + pkgRels + `</Relationships>`

	sldList := "  <p:sldIdLst/>\n"
	if opts.Slides > 0 {
		sldList = "  <p:sldIdLst>\n" + sldIDs.String() + "  </p:sldIdLst>\n"
		files["ppt/_rels/presentation.xml.rels"] = pptxXMLDecl + `
<Relationships xmlns="` + relsNS + `">
` + presRels.String() + `</Relationships>`
	}
	files["ppt/presentation.xml"] = pptxXMLDecl + `
<p:presentation xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"
                xmlns:r="` + officeRelNS + `">
` + sldList + `</p:presentation>`
	return ZipBytes(t, files)
}
