package template

import "testing"

func TestParseDecorRegionsKeepsOnlyVisibleNonPlaceholders(t *testing.T) {
	data := []byte(`<p:sldMaster xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>
<p:sp><p:nvSpPr><p:cNvPr name="opaque"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="10" y="20"/><a:ext cx="30" cy="40"/></a:xfrm><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></p:spPr></p:sp>
<p:sp><p:nvSpPr><p:cNvPr name="transparent"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="10" y="20"/><a:ext cx="30" cy="40"/></a:xfrm><a:solidFill><a:srgbClr val="FF0000"><a:alpha val="50000"/></a:srgbClr></a:solidFill></p:spPr></p:sp>
<p:sp><p:nvSpPr><p:cNvPr name="placeholder"/><p:nvPr><p:ph type="body"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="10" y="20"/><a:ext cx="30" cy="40"/></a:xfrm><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></p:spPr></p:sp>
<p:pic><p:nvPicPr><p:cNvPr name="photo"/><p:nvPr/></p:nvPicPr><p:spPr><a:xfrm><a:off x="50" y="60"/><a:ext cx="70" cy="80"/></a:xfrm></p:spPr></p:pic>
</p:spTree></p:cSld></p:sldMaster>`)
	regions, err := parseDecorRegions(data, "master")
	if err != nil {
		t.Fatal(err)
	}
	if len(regions) != 2 || regions[0].Name != "opaque" || regions[1].Name != "photo" || regions[1].X != 50 || regions[1].Width != 70 {
		t.Fatalf("decor regions = %+v", regions)
	}
}

// Lines are read as rules, not as decor: a connector or line shape that is
// thin becomes a thin region, a fat or diagonal stroke does not, and decor
// regions are unchanged (go-slide-creator-zslnv).
func TestParseRuleRegionsReadsThinLinesOnly(t *testing.T) {
	data := []byte(`<p:sldLayout xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree>
<p:cxnSp><p:nvCxnSpPr><p:cNvPr name="vrule"/></p:nvCxnSpPr><p:spPr><a:xfrm><a:off x="3524250" y="1686757"/><a:ext cx="0" cy="4256844"/></a:xfrm><a:prstGeom prst="line"/></p:spPr></p:cxnSp>
<p:cxnSp><p:nvCxnSpPr><p:cNvPr name="diagonal"/></p:nvCxnSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="900000" cy="900000"/></a:xfrm><a:prstGeom prst="line"/></p:spPr></p:cxnSp>
<p:sp><p:nvSpPr><p:cNvPr name="hrule"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="100" y="200"/><a:ext cx="500000" cy="0"/></a:xfrm><a:prstGeom prst="line"/></p:spPr></p:sp>
<p:sp><p:nvSpPr><p:cNvPr name="panel"/><p:nvPr/></p:nvSpPr><p:spPr><a:xfrm><a:off x="10" y="20"/><a:ext cx="30" cy="40"/></a:xfrm><a:solidFill><a:srgbClr val="FF0000"/></a:solidFill></p:spPr></p:sp>
</p:spTree></p:cSld></p:sldLayout>`)
	rules, err := parseRuleRegions(data, "layout")
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 2 || rules[0].X != 3524250 || rules[0].Height != 4256844 || rules[0].Width != ruleMinThickness || rules[1].Name != "hrule" {
		t.Fatalf("rules = %+v", rules)
	}
	decor, err := parseDecorRegions(data, "layout")
	if err != nil || len(decor) != 1 || decor[0].Name != "panel" {
		t.Fatalf("decor = %+v (%v): lines must not become decor regions", decor, err)
	}
}
