package template

import (
	"bytes"
	"strings"
	"testing"
)

// The synthesized Blank + Title layout keeps the base layout's artwork and
// drops its content placeholders (go-slide-creator-l8gyj).
func TestCloneBlankTitleLayout_KeepsArtworkDropsContent(t *testing.T) {
	const ns = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	base := []byte(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldLayout ` + ns + `><p:cSld name="Brand - Text"><p:bg><p:bgPr><a:solidFill><a:srgbClr val="EEEEEE"/></a:solidFill></p:bgPr></p:bg><p:spTree>` +
		`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr/>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Accent bar"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr/></p:sp>` +
		`<p:pic><p:nvPicPr><p:cNvPr id="3" name="Logo"/><p:cNvPicPr/><p:nvPr userDrawn="1"/></p:nvPicPr><p:blipFill><a:blip r:embed="rId2"/></p:blipFill><p:spPr/></p:pic>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="4" name="Title 1"/><p:cNvSpPr/><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="5" name="Text Placeholder 2"/><p:cNvSpPr/><p:nvPr><p:ph idx="1"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>` +
		`<p:pic><p:nvPicPr><p:cNvPr id="6" name="Picture Placeholder 3"/><p:cNvPicPr/><p:nvPr><p:ph type="pic" idx="2"/></p:nvPr></p:nvPicPr><p:blipFill/><p:spPr/></p:pic>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="7" name="Slide Number 4"/><p:cNvSpPr/><p:nvPr><p:ph type="sldNum" idx="12"/></p:nvPr></p:nvSpPr><p:spPr/></p:sp>` +
		`</p:spTree></p:cSld></p:sldLayout>`)

	got, ok := cloneBlankTitleLayout(base)
	if !ok {
		t.Fatal("clone failed")
	}
	s := string(got)
	for _, want := range []string{`name="Blank + Title"`, "Accent bar", "Logo", "<p:bg>", `type="title"`, `type="sldNum"`} {
		if !strings.Contains(s, want) {
			t.Errorf("clone lost %q:\n%s", want, s)
		}
	}
	for _, gone := range []string{"Text Placeholder 2", "Picture Placeholder 3"} {
		if strings.Contains(s, gone) {
			t.Errorf("clone kept content placeholder %q", gone)
		}
	}
	if n := bytes.Count(got, []byte("<p:ph")); n != 2 {
		t.Errorf("placeholders kept = %d, want 2 (title + slide number)", n)
	}
}
