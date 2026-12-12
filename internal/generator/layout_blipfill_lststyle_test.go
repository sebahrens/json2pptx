package generator

import (
	"strings"
	"testing"
)

// A layout placeholder whose lstStyle carries a picture fill (r:embed) names a
// relationship of the layout part. Copying it onto the slide would leave a
// dangling rId (go-slide-creator-98j1d); the slide inherits the fill instead.
func TestCreateSlideFromLayout_DropsRelationshipBlipFillFromLstStyle(t *testing.T) {
	layout := `<?xml version="1.0" encoding="UTF-8"?>
<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><p:cSld name="Title"><p:spTree><p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>
<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title 1"/><p:cNvSpPr/><p:nvPr><p:ph type="ctrTitle"/></p:nvPr></p:nvSpPr><p:spPr/>
<p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr algn="l"><a:defRPr sz="9600"><a:blipFill dpi="0" rotWithShape="1"><a:blip r:embed="rId4"><a:extLst><a:ext uri="x"><a14:imgProps xmlns:a14="http://schemas.microsoft.com/office/drawing/2010/main"><a14:imgLayer r:embed="rId5"/></a14:imgProps></a:ext></a:extLst></a:blip><a:tile tx="0" ty="0" sx="65000" sy="64000" flip="none" algn="tl"/></a:blipFill></a:defRPr></a:lvl1pPr></a:lstStyle><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>
</p:spTree></p:cSld></p:sldLayout>`
	slide, err := createSlideFromLayout([]byte(layout), 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	shapes := slide.CommonSlideData.ShapeTree.Shapes
	if len(shapes) != 1 || shapes[0].TextBody == nil || shapes[0].TextBody.ListStyle == nil {
		t.Fatalf("expected one placeholder with an lstStyle, got %+v", shapes)
	}
	inner := shapes[0].TextBody.ListStyle.Inner
	if strings.Contains(inner, "r:embed") || strings.Contains(inner, "blipFill") {
		t.Errorf("slide lstStyle still carries the layout's picture fill: %s", inner)
	}
	if !strings.Contains(inner, `sz="9600"`) {
		t.Errorf("the rest of the lstStyle must survive: %s", inner)
	}
}
