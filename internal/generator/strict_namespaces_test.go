package generator

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// TestStrictLayoutPlaceholdersAreMatched covers go-slide-creator-mmwxx: a
// layout in the ISO 29500 Strict namespaces must expose its placeholders to
// the generator exactly like a Transitional one.
func TestStrictLayoutPlaceholdersAreMatched(t *testing.T) {
	const strict = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldLayout xmlns:a="http://purl.oclc.org/ooxml/drawingml/main" xmlns:r="http://purl.oclc.org/ooxml/officeDocument/relationships" xmlns:p="http://purl.oclc.org/ooxml/presentationml/main" type="obj"><p:cSld name="One"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/><p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="1" y="1"/><a:ext cx="100" cy="100"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp></p:spTree></p:cSld></p:sldLayout>`
	data := pptx.TransitionalXML([]byte(strict))
	slide, err := createSlideFromLayout(data, 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, sh := range slide.CommonSlideData.ShapeTree.Shapes {
		if ph := sh.NonVisualProperties.NvPr.Placeholder; ph != nil && ph.Type == "title" {
			found = true
		}
	}
	if !found {
		t.Fatal("Strict layout: the title placeholder was not matched")
	}
}
