package testutil

import (
	"fmt"
	"strings"
	"testing"
)

// BlankTemplateOptions shapes the generated blank-layout template.
type BlankTemplateOptions struct {
	// Width, Height are the slide size in EMU; 0 means 16:9 (12192000 x 6858000).
	Width, Height int
	// MasterPlaceholders gives the master its own title and body placeholders
	// (with positions); without them the master declares only text styles.
	MasterPlaceholders bool
	// Background paints the layout and master a solid dark-blue background so a
	// test can see it survive synthesis.
	Background bool
	// HeaderBand draws a full-width navy band across the top sixth of the
	// slide on the "layout" or the "master" ("" draws none); HeaderLogo adds a
	// picture standing in a logo at the band's left end. White titles belong on
	// such a band, and a synthesized title must keep clear of the logo.
	HeaderBand string
	HeaderLogo bool
}

// BlankTemplate writes a one-layout PPTX whose only layout is a blank layout
// (no placeholders): the shape of a template that offers nothing to clone a
// title, section, closing or content layout from. It returns the file path.
func BlankTemplate(t testing.TB, opts BlankTemplateOptions) string {
	t.Helper()
	w, h := opts.Width, opts.Height
	if w == 0 || h == 0 {
		w, h = 12192000, 6858000
	}
	const nsDecl = `xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	const grp = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`
	bg := ""
	if opts.Background {
		bg = `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="14284B"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`
	}
	masterShapes := ""
	if opts.MasterPlaceholders {
		masterShapes = fmt.Sprintf(
			`<p:sp><p:nvSpPr><p:cNvPr id="2" name="Title Placeholder 1"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`+
				`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Text Placeholder 2"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`,
			w/10, h/12, w*8/10, h/6, w/10, h*3/10, w*8/10, h*6/10)
	}
	// artShapes is the band and logo drawn on the layout or the master.
	artShapes := func(where string) string {
		if opts.HeaderBand != where {
			return ""
		}
		out := fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="40" name="Header band"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom><a:solidFill><a:srgbClr val="00083F"/></a:solidFill></p:spPr></p:sp>`, w, h/6)
		if opts.HeaderLogo {
			out += fmt.Sprintf(`<p:pic><p:nvPicPr><p:cNvPr id="41" name="Logo"/><p:cNvPicPr/><p:nvPr userDrawn="1"/></p:nvPicPr><p:blipFill><a:blip r:embed="rId9"/><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`, w/30, h/60, w/12, h/6-h/30)
		}
		return out
	}
	logoRel := ""
	if opts.HeaderLogo && opts.HeaderBand != "" {
		logoRel = `<Relationship Id="rId9" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="../media/logo.png"/>`
	}
	masterLogoRel, layoutLogoRel := "", ""
	if opts.HeaderBand == "master" {
		masterLogoRel = logoRel
	} else {
		layoutLogoRel = logoRel
	}
	lvl := func(n, sz int) string {
		return fmt.Sprintf(`<a:lvl%dpPr marL="%d" indent="-228600"><a:buFont typeface="Arial"/><a:buChar char="&#8226;"/><a:defRPr sz="%d"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mn-lt"/></a:defRPr></a:lvl%dpPr>`, n, 228600*n, sz, n)
	}
	files := map[string]string{
		"[Content_Types].xml":             `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Override PartName="/ppt/presentation.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.presentation.main+xml"/><Override PartName="/ppt/slideMasters/slideMaster1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideMaster+xml"/><Override PartName="/ppt/slideLayouts/slideLayout1.xml" ContentType="application/vnd.openxmlformats-officedocument.presentationml.slideLayout+xml"/><Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/></Types>`,
		"_rels/.rels":                     `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="ppt/presentation.xml"/></Relationships>`,
		"ppt/presentation.xml":            fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:presentation %s><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst><p:sldSz cx="%d" cy="%d"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`, nsDecl, w, h),
		"ppt/_rels/presentation.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="slideMasters/slideMaster1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="theme/theme1.xml"/></Relationships>`,
		"ppt/slideMasters/slideMaster1.xml": fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:sldMaster %s><p:cSld>%s<p:spTree>%s%s%s</p:spTree></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/><p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst><p:txStyles><p:titleStyle><a:lvl1pPr algn="l"><a:defRPr sz="4400"><a:solidFill><a:schemeClr val="tx1"/></a:solidFill><a:latin typeface="+mj-lt"/></a:defRPr></a:lvl1pPr></p:titleStyle><p:bodyStyle>%s%s%s</p:bodyStyle><p:otherStyle><a:lvl1pPr><a:defRPr sz="1800"/></a:lvl1pPr></p:otherStyle></p:txStyles></p:sldMaster>`,
			nsDecl, bg, grp, artShapes("master"), masterShapes, lvl(1, 3200), lvl(2, 2800), lvl(3, 2400)),
		"ppt/slideMasters/_rels/slideMaster1.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideLayout" Target="../slideLayouts/slideLayout1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/theme" Target="../theme/theme1.xml"/>` + masterLogoRel + `</Relationships>`,
		"ppt/slideLayouts/slideLayout1.xml":            fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?><p:sldLayout %s type="blank" preserve="1"><p:cSld name="Blank">%s<p:spTree>%s%s</p:spTree></p:cSld><p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr></p:sldLayout>`, nsDecl, bg, grp, artShapes("layout")),
		"ppt/slideLayouts/_rels/slideLayout1.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/slideMaster" Target="../slideMasters/slideMaster1.xml"/>` + layoutLogoRel + `</Relationships>`,
		"ppt/theme/theme1.xml":                         blankThemeXML,
	}
	if opts.HeaderLogo && opts.HeaderBand != "" {
		files["ppt/media/logo.png"] = tinyPNG
		files["[Content_Types].xml"] = strings.Replace(files["[Content_Types].xml"], `<Default Extension="xml"`, `<Default Extension="png" ContentType="image/png"/><Default Extension="xml"`, 1)
	}
	return WriteZip(t, "blank.pptx", files)
}

// tinyPNG is a 1x1 PNG standing in for a logo.
var tinyPNG = "\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89\x00\x00\x00\rIDATx\x9cc\xf8\xcf\xc0\xf0\x1f\x00\x05\x00\x01\xff\xa5\xf6E@\x00\x00\x00\x00IEND\xaeB`\x82"

var blankThemeXML = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?><a:theme xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" name="Blank"><a:themeElements><a:clrScheme name="Blank">` +
	strings.Join([]string{
		`<a:dk1><a:srgbClr val="1A1A1A"/></a:dk1>`, `<a:lt1><a:srgbClr val="FFFFFF"/></a:lt1>`,
		`<a:dk2><a:srgbClr val="14284B"/></a:dk2>`, `<a:lt2><a:srgbClr val="EEF1F6"/></a:lt2>`,
		`<a:accent1><a:srgbClr val="2F6DB5"/></a:accent1>`, `<a:accent2><a:srgbClr val="D9822B"/></a:accent2>`,
		`<a:accent3><a:srgbClr val="3E9B6B"/></a:accent3>`, `<a:accent4><a:srgbClr val="B5483A"/></a:accent4>`,
		`<a:accent5><a:srgbClr val="7A5BA6"/></a:accent5>`, `<a:accent6><a:srgbClr val="5F6B7A"/></a:accent6>`,
		`<a:hlink><a:srgbClr val="2F6DB5"/></a:hlink>`, `<a:folHlink><a:srgbClr val="7A5BA6"/></a:folHlink>`,
	}, "") +
	`</a:clrScheme><a:fontScheme name="Blank"><a:majorFont><a:latin typeface="Arial"/><a:ea typeface=""/><a:cs typeface=""/></a:majorFont><a:minorFont><a:latin typeface="Arial"/><a:ea typeface=""/><a:cs typeface=""/></a:minorFont></a:fontScheme>` +
	`<a:fmtScheme name="Blank"><a:fillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:fillStyleLst><a:lnStyleLst><a:ln w="9525"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln><a:ln w="19050"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln><a:ln w="28575"><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:ln></a:lnStyleLst><a:effectStyleLst><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle><a:effectStyle><a:effectLst/></a:effectStyle></a:effectStyleLst><a:bgFillStyleLst><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill><a:solidFill><a:schemeClr val="phClr"/></a:solidFill></a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
