package template

import (
	"encoding/xml"
	"testing"
)

// A designer's sample chart on a layout is a static graphicFrame; a chart
// placeholder is not (go-slide-creator-w0irx).
func TestCountStaticGraphicFrames(t *testing.T) {
	src := `<sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"><cSld name="Charts"><spTree>` +
		`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="2" name="Chart 1"/><p:cNvGraphicFramePr/><p:nvPr userDrawn="1"/></p:nvGraphicFramePr></p:graphicFrame>` +
		`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="3" name="Table 2"/><p:cNvGraphicFramePr/><p:nvPr userDrawn="1"/></p:nvGraphicFramePr></p:graphicFrame>` +
		`<p:graphicFrame><p:nvGraphicFramePr><p:cNvPr id="4" name="Chart Placeholder 3"/><p:cNvGraphicFramePr/><p:nvPr><p:ph type="chart" idx="13"/></p:nvPr></p:nvGraphicFramePr></p:graphicFrame>` +
		`</spTree></cSld></sldLayout>`
	var l slideLayoutXML
	if err := xml.Unmarshal([]byte(src), &l); err != nil {
		t.Fatal(err)
	}
	if got := countStaticGraphicFrames(l.CommonSlideData.ShapeTree.GraphicFrames); got != 2 {
		t.Errorf("static frames = %d, want 2", got)
	}
}
