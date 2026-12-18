package main

// Designer-grade synthetic templates (go-slide-creator-ot18w).
//
// The three templates built here (see designer_defs.go) are original work. They
// reproduce the structural mechanisms that make real designer templates hard
// for the engine and that the bundled single-master, seven-layout templates
// lack: dozens of near-duplicate content layouts, picture placeholders,
// artwork and logo blocks that intrude into the content zone, several masters
// that disagree on background and text colour (one of them dark), wide
// non-Calibri theme fonts, a left-rail or low title, a narrow body, and
// date/footer/slide-number placeholders in unusual places (including a rotated
// one). Nothing here is derived from any third-party file.
//
// Generation is deterministic: fixed zip timestamps, fixed part order, no maps
// iterated into output.

import (
	"archive/zip"
	"fmt"
	"os"
	"strings"
)

// rect is a frame in EMU. The zero value means "inherit from the master".
type rect struct{ X, Y, W, H int }

// R builds a rect from inches.
func R(x, y, w, h float64) rect {
	e := func(v float64) int { return int(v*914400 + 0.5) }
	return rect{e(x), e(y), e(w), e(h)}
}

func (r rect) inherit() bool { return r.W == 0 || r.H == 0 }

func (r rect) spPr() string {
	if r.inherit() {
		return `<p:spPr/>`
	}
	return fmt.Sprintf(`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr>`, r.X, r.Y, r.W, r.H)
}

func (r rect) spPrGeom() string {
	return fmt.Sprintf(`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>`, r.X, r.Y, r.W, r.H)
}

// art is one piece of vector artwork (a bar, arc, circle, triangle or a
// wordmark-like block with text).
type art struct {
	Name  string
	Prst  string // rect, ellipse, blockArc, rtTriangle, triangle, roundRect, parallelogram
	R     rect
	Fill  string // scheme name, "#RRGGBB", optionally suffixed "@alpha%"
	Adj   string // <a:gd .../> children for avLst
	Rot   int    // 60000ths of a degree
	FlipH bool
	FlipV bool
	Text  string
	TxtC  string // scheme colour of the text
	Sz    int
}

func fillXML(spec string) string {
	alpha := ""
	if i := strings.Index(spec, "@"); i >= 0 {
		alpha = fmt.Sprintf(`<a:alpha val="%d"/>`, atoiSafe(spec[i+1:])*1000)
		spec = spec[:i]
	}
	if strings.HasPrefix(spec, "#") {
		return `<a:solidFill><a:srgbClr val="` + spec[1:] + `">` + alpha + `</a:srgbClr></a:solidFill>`
	}
	return `<a:solidFill><a:schemeClr val="` + spec + `">` + alpha + `</a:schemeClr></a:solidFill>`
}

func atoiSafe(s string) int {
	n := 0
	for _, c := range s {
		if c < '0' || c > '9' {
			break
		}
		n = n*10 + int(c-'0')
	}
	return n
}

func (a art) xml(id int) string {
	attrs := ""
	if a.Rot != 0 {
		attrs += fmt.Sprintf(` rot="%d"`, a.Rot)
	}
	if a.FlipH {
		attrs += ` flipH="1"`
	}
	if a.FlipV {
		attrs += ` flipV="1"`
	}
	body := `<a:p><a:endParaRPr lang="en-US"/></a:p>`
	bodyPr := `<a:bodyPr/>`
	if a.Text != "" {
		clr := a.TxtC
		if clr == "" {
			clr = "bg1"
		}
		body = fmt.Sprintf(`<a:p><a:pPr algn="ctr"/><a:r><a:rPr lang="en-US" sz="%d" b="1" spc="200">%s</a:rPr><a:t>%s</a:t></a:r></a:p>`, a.Sz, fillXML(clr), xmlEsc(a.Text))
		bodyPr = `<a:bodyPr lIns="0" tIns="0" rIns="0" bIns="0" anchor="ctr"/>`
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr>`+
		`<p:spPr><a:xfrm%s><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="%s"><a:avLst>%s</a:avLst></a:prstGeom>%s<a:ln><a:noFill/></a:ln></p:spPr>`+
		`<p:txBody>%s<a:lstStyle/>%s</p:txBody></p:sp>`,
		id, xmlEsc(a.Name), attrs, a.R.X, a.R.Y, a.R.W, a.R.H, a.Prst, a.Adj, fillXML(a.Fill), bodyPr, body)
}

// lay describes one slide layout.
type lay struct {
	NoTitleFit bool // title bodyPr says noAutofit: the engine fits the title
	Name       string
	Type       string // p:sldLayout type attribute ("" = userDrawn custom layout)
	Hide       bool   // showMasterSp="0"
	Bg         string // full <p:bg>…</p:bg> override
	ClrOvr     string // full <p:clrMapOvr>…</p:clrMapOvr> override

	Cover    bool // ctrTitle + subTitle instead of title + body
	Title    *rect
	TitleLst string // lstStyle inner XML for the title
	TitleAnc string // anchor override
	Sub      *rect
	SubLst   string
	Bodies   []rect
	BodySz   int
	Pics     []rect
	Num      *rect // large decorative section-number body (idx 1)
	NumClr   string
	Art      []art
	NoFoot   bool
	Foot     [3]*rect // date, footer, slide number overrides
}

func p(r rect) *rect { return &r }

// nameN names the i-th (0-based) shape of a kind: "body", "body_2", "body_3".
func nameN(kind string, i int) string {
	if i == 0 {
		return kind
	}
	return fmt.Sprintf("%s_%d", kind, i+1)
}

const promptTitle = `<a:p><a:r><a:rPr lang="en-US"/><a:t>Click to edit Master title style</a:t></a:r></a:p>`

func bodyParas(levels int) string {
	names := []string{"Click to edit Master text styles", "Second level", "Third level", "Fourth level", "Fifth level"}
	var b strings.Builder
	for i := 0; i < levels && i < len(names); i++ {
		fmt.Fprintf(&b, `<a:p><a:pPr lvl="%d"/><a:r><a:rPr lang="en-US"/><a:t>%s</a:t></a:r></a:p>`, i, names[i])
	}
	return b.String()
}

func (l lay) xml() string {
	id := 1
	nid := func() int { id++; return id }
	var sb strings.Builder
	for _, a := range l.Art {
		sb.WriteString(a.xml(nid()))
	}
	for i, pc := range l.Pics {
		fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="pic" sz="quarter" idx="%d"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr/><a:lstStyle><a:lvl1pPr marL="0" indent="0"><a:buNone/><a:defRPr sz="1400"/></a:lvl1pPr></a:lstStyle><a:p><a:r><a:rPr lang="en-US"/><a:t>Click icon to add picture</a:t></a:r></a:p></p:txBody></p:sp>`,
			nid(), nameN("picture", i), 13+i, pc.spPr())
	}
	if l.Title != nil {
		typ := "title"
		if l.Cover {
			typ = "ctrTitle"
		}
		lst := `<a:lstStyle/>`
		if l.TitleLst != "" {
			lst = `<a:lstStyle>` + l.TitleLst + `</a:lstStyle>`
		}
		bodyPr := `<a:bodyPr/>`
		if l.TitleAnc != "" {
			bodyPr = `<a:bodyPr anchor="` + l.TitleAnc + `">` + titleFit(l.NoTitleFit) + `</a:bodyPr>`
		}
		fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="title"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="%s"/></p:nvPr></p:nvSpPr>%s<p:txBody>%s%s%s</p:txBody></p:sp>`,
			nid(), typ, l.Title.spPr(), bodyPr, lst, promptTitle)
	}
	if l.Sub != nil {
		lst := `<a:lstStyle><a:lvl1pPr marL="0" indent="0"><a:buNone/></a:lvl1pPr></a:lstStyle>`
		if l.SubLst != "" {
			lst = `<a:lstStyle>` + l.SubLst + `</a:lstStyle>`
		}
		fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="subtitle"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="subTitle" idx="1"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr><a:normAutofit/></a:bodyPr>%s<a:p><a:r><a:rPr lang="en-US"/><a:t>Click to edit Master subtitle style</a:t></a:r></a:p></p:txBody></p:sp>`,
			nid(), l.Sub.spPr(), lst)
	}
	if l.Num != nil {
		clr := l.NumClr
		if clr == "" {
			clr = "accent1"
		}
		fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Section Number"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" sz="quarter" idx="1" hasCustomPrompt="1"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr anchor="ctr"/><a:lstStyle><a:lvl1pPr marL="0" indent="0" algn="r"><a:buNone/><a:defRPr sz="16000" b="1"><a:solidFill><a:schemeClr val="%s"/></a:solidFill></a:defRPr></a:lvl1pPr></a:lstStyle><a:p><a:pPr lvl="0"/><a:r><a:rPr lang="en-US"/><a:t>#</a:t></a:r></a:p></p:txBody></p:sp>`,
			nid(), l.Num.spPr(), clr)
	}
	for i, b := range l.Bodies {
		szXML := ""
		if l.BodySz > 0 {
			szXML = fmt.Sprintf(`<a:lstStyle><a:lvl1pPr><a:defRPr sz="%d"/></a:lvl1pPr><a:lvl2pPr><a:defRPr sz="%d"/></a:lvl2pPr></a:lstStyle>`, l.BodySz, l.BodySz-200)
		} else {
			szXML = `<a:lstStyle/>`
		}
		sz := ""
		if len(l.Bodies) > 1 {
			sz = ` sz="half"`
			if len(l.Bodies) > 2 {
				sz = ` sz="quarter"`
			}
		}
		fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph%s idx="%d"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr/>%s%s</p:txBody></p:sp>`,
			nid(), nameN("body", i), sz, i+1, b.spPr(), szXML, bodyParas(2))
	}
	if !l.NoFoot {
		foot := func(typ, name string, idx int, r *rect, fld string) {
			sp := `<p:spPr/>`
			if r != nil {
				sp = r.spPr()
			}
			fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s %d"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="%s" sz="quarter" idx="%d"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr/><a:lstStyle/><a:p>%s</a:p></p:txBody></p:sp>`,
				nid(), name, id, typ, idx, sp, fld)
		}
		foot("dt", "Date Placeholder", 10, l.Foot[0], `<a:fld id="{C1D2E3F4-0001-4000-8000-000000000001}" type="datetimeFigureOut"><a:rPr lang="en-US"/><a:t>1/1/2000</a:t></a:fld>`)
		foot("ftr", "Footer Placeholder", 11, l.Foot[1], `<a:endParaRPr lang="en-US"/>`)
		foot("sldNum", "Slide Number Placeholder", 12, l.Foot[2], `<a:fld id="{C1D2E3F4-0002-4000-8000-000000000002}" type="slidenum"><a:rPr lang="en-US"/><a:t>‹#›</a:t></a:fld>`)
	}
	attrs := ""
	if l.Hide {
		attrs += ` showMasterSp="0"`
	}
	if l.Type != "" {
		attrs += ` type="` + l.Type + `" preserve="1"`
	} else {
		attrs += ` preserve="1" userDrawn="1"`
	}
	bg := l.Bg
	clr := l.ClrOvr
	if clr == "" {
		clr = `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldLayout xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"` + attrs + `>` +
		`<p:cSld name="` + xmlEsc(l.Name) + `">` + bg + `<p:spTree>` +
		`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
		`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
		sb.String() + `</p:spTree></p:cSld>` + clr + `</p:sldLayout>`
}

// mst describes one slide master with its own theme and layouts.
type mst struct {
	NoTitleFit bool // master title bodyPr says noAutofit
	Name       string
	Colors     templateDef // colours (theme) of this master; fonts are filled from the template
	Bg         string      // inner of <p:bg>: either <p:bgPr>… or <p:bgRef…>
	ClrMap     string      // attributes of <p:clrMap>
	Title      rect
	Body       rect
	Date       rect
	Foot       rect
	Num        rect
	NumVert    bool
	DateAlg    string
	FootAlg    string
	NumAlg     string
	TitleSz    int
	TitleB     bool
	TitleAn    string // title anchor
	TitleCl    string // scheme colour for title text
	BodySz     int
	BodyCl     string
	Bullet     string
	Art        []art
	Layouts    []lay
}

func (m *mst) xml(layoutIDs []int) string {
	id := 1
	nid := func() int { id++; return id }
	var sb strings.Builder
	fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Title Placeholder"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="title"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr vert="horz" lIns="91440" tIns="45720" rIns="91440" bIns="45720" rtlCol="0" anchor="%s">%s</a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
		nid(), m.Title.spPrGeom(), m.TitleAn, titleFit(m.NoTitleFit), promptTitle)
	fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Text Placeholder"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr vert="horz" lIns="91440" tIns="45720" rIns="91440" bIns="45720" rtlCol="0"><a:normAutofit/></a:bodyPr><a:lstStyle/>%s</p:txBody></p:sp>`,
		nid(), m.Body.spPrGeom(), bodyParas(5))
	foot := func(typ, name string, idx int, r rect, algn string, vert bool, fld string) {
		v := "horz"
		if vert {
			v = "vert270"
		}
		fmt.Fprintf(&sb, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="%s" sz="quarter" idx="%d"/></p:nvPr></p:nvSpPr>%s<p:txBody><a:bodyPr vert="%s" lIns="91440" tIns="45720" rIns="91440" bIns="45720" rtlCol="0" anchor="ctr"/><a:lstStyle><a:lvl1pPr algn="%s"><a:defRPr sz="1000"><a:solidFill><a:schemeClr val="tx2"/></a:solidFill></a:defRPr></a:lvl1pPr></a:lstStyle><a:p>%s</a:p></p:txBody></p:sp>`,
			nid(), name, typ, idx, r.spPrGeom(), v, algn, fld)
	}
	foot("dt", "Date Placeholder", 2, m.Date, m.DateAlg, false, `<a:fld id="{A1D2E3F4-0001-4000-8000-000000000001}" type="datetimeFigureOut"><a:rPr lang="en-US"/><a:t>1/1/2000</a:t></a:fld>`)
	foot("ftr", "Footer Placeholder", 3, m.Foot, m.FootAlg, false, `<a:endParaRPr lang="en-US"/>`)
	foot("sldNum", "Slide Number Placeholder", 4, m.Num, m.NumAlg, m.NumVert, `<a:fld id="{A1D2E3F4-0002-4000-8000-000000000002}" type="slidenum"><a:rPr lang="en-US"/><a:t>‹#›</a:t></a:fld>`)
	for _, a := range m.Art {
		sb.WriteString(a.xml(nid()))
	}
	var ids strings.Builder
	for i, lid := range layoutIDs {
		fmt.Fprintf(&ids, `<p:sldLayoutId id="%d" r:id="rId%d"/>`, lid, i+1)
	}
	return `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:sldMaster xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main">` +
		`<p:cSld><p:bg>` + m.Bg + `</p:bg><p:spTree>` +
		`<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr>` +
		`<p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>` +
		sb.String() + `</p:spTree></p:cSld>` +
		`<p:clrMap ` + m.ClrMap + ` accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>` +
		`<p:sldLayoutIdLst>` + ids.String() + `</p:sldLayoutIdLst>` +
		m.textStyles() + `</p:sldMaster>`
}

func (m *mst) textStyles() string {
	b := ""
	if m.TitleB {
		b = ` b="1"`
	}
	var body strings.Builder
	sizes := []int{m.BodySz, m.BodySz - 200, m.BodySz - 400, m.BodySz - 400, m.BodySz - 400, m.BodySz - 600, m.BodySz - 600, m.BodySz - 600, m.BodySz - 600}
	for i, sz := range sizes {
		fmt.Fprintf(&body, `<a:lvl%dpPr marL="%d" indent="-285750" algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:lnSpc><a:spcPct val="100000"/></a:lnSpc><a:spcBef><a:spcPts val="600"/></a:spcBef><a:buFont typeface="Arial"/><a:buChar char="%s"/><a:defRPr sz="%d" kern="1200"><a:solidFill><a:schemeClr val="%s"/></a:solidFill><a:latin typeface="+mn-lt"/><a:ea typeface="+mn-ea"/><a:cs typeface="+mn-cs"/></a:defRPr></a:lvl%dpPr>`,
			i+1, 285750+i*342900, xmlEsc(m.Bullet), sz, m.BodyCl, i+1)
	}
	return `<p:txStyles><p:titleStyle><a:lvl1pPr algn="l" defTabSz="914400" rtl="0" eaLnBrk="1" latinLnBrk="0" hangingPunct="1"><a:lnSpc><a:spcPct val="95000"/></a:lnSpc><a:spcBef><a:spcPct val="0"/></a:spcBef><a:buNone/>` +
		fmt.Sprintf(`<a:defRPr sz="%d"%s kern="1200"><a:solidFill><a:schemeClr val="%s"/></a:solidFill><a:latin typeface="+mj-lt"/><a:ea typeface="+mj-ea"/><a:cs typeface="+mj-cs"/></a:defRPr></a:lvl1pPr></p:titleStyle>`, m.TitleSz, b, m.TitleCl) +
		`<p:bodyStyle>` + body.String() + `</p:bodyStyle><p:otherStyle>` + otherStyleLevels() + `</p:otherStyle></p:txStyles>`
}

// dtDef is a complete designer template.
type dtDef struct {
	Base    templateDef // name, display name, description, fonts, palette metadata, colours of master 1
	Masters []*mst
}

const (
	relNS  = "http://schemas.openxmlformats.org/officeDocument/2006/relationships"
	ctBase = "application/vnd.openxmlformats-officedocument."
)

func generateDesigner(d dtDef, outPath string) error {
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	defer w.Close()
	add := func(name, content string) error {
		wr, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: deterministicTime})
		if err != nil {
			return err
		}
		_, err = wr.Write([]byte(content))
		return err
	}

	// Number layouts across masters; ids are unique across the package.
	type placed struct {
		master int
		n      int
		l      lay
		id     int
	}
	var all []placed
	nextID := 2147483648
	masterIDs := make([]int, len(d.Masters))
	for i := range d.Masters {
		masterIDs[i] = nextID
		nextID++
	}
	layoutIDs := make([][]int, len(d.Masters))
	n := 0
	for mi, m := range d.Masters {
		for _, l := range m.Layouts {
			n++
			all = append(all, placed{mi, n, l, nextID})
			layoutIDs[mi] = append(layoutIDs[mi], nextID)
			nextID++
		}
	}

	ct := designerContentTypes(len(d.Masters), len(all))
	if err := add("[Content_Types].xml", ct); err != nil {
		return err
	}
	if err := add("_rels/.rels", packageRels()); err != nil {
		return err
	}

	pres, prels := designerPresentation(masterIDs)
	if err := add("ppt/presentation.xml", pres); err != nil {
		return err
	}
	if err := add("ppt/_rels/presentation.xml.rels", prels); err != nil {
		return err
	}

	// Themes, masters, layouts.
	first := 0
	for mi, m := range d.Masters {
		th := m.Colors
		th.MajorFont, th.MinorFont = d.Base.MajorFont, d.Base.MinorFont
		th.DisplayName = m.Name
		if err := add(fmt.Sprintf("ppt/theme/theme%d.xml", mi+1), theme(th)); err != nil {
			return err
		}
		if err := add(fmt.Sprintf("ppt/slideMasters/slideMaster%d.xml", mi+1), m.xml(layoutIDs[mi])); err != nil {
			return err
		}
		var mr strings.Builder
		for i := range m.Layouts {
			fmt.Fprintf(&mr, `<Relationship Id="rId%d" Type="%s/slideLayout" Target="../slideLayouts/slideLayout%d.xml"/>`, i+1, relNS, first+i+1)
		}
		first += len(m.Layouts)
		fmt.Fprintf(&mr, `<Relationship Id="rId%d" Type="%s/theme" Target="../theme/theme%d.xml"/>`, len(m.Layouts)+1, relNS, mi+1)
		if err := add(fmt.Sprintf("ppt/slideMasters/_rels/slideMaster%d.xml.rels", mi+1), `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`+mr.String()+`</Relationships>`); err != nil {
			return err
		}
	}
	for _, pl := range all {
		if err := add(fmt.Sprintf("ppt/slideLayouts/slideLayout%d.xml", pl.n), pl.l.xml()); err != nil {
			return err
		}
		if err := add(fmt.Sprintf("ppt/slideLayouts/_rels/slideLayout%d.xml.rels", pl.n), fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="%s/slideMaster" Target="../slideMasters/slideMaster%d.xml"/></Relationships>`, relNS, pl.master+1)); err != nil {
			return err
		}
	}
	if err := add("ppt/slides/slide1.xml", slide(1, 1)); err != nil {
		return err
	}
	if err := add("ppt/slides/_rels/slide1.xml.rels", slideRels(1)); err != nil {
		return err
	}
	if err := add("ppt/presProps.xml", presProps()); err != nil {
		return err
	}
	if err := add("ppt/viewProps.xml", viewProps()); err != nil {
		return err
	}
	if err := add("ppt/tableStyles.xml", tableStyles()); err != nil {
		return err
	}
	if err := add("docProps/app.xml", strings.Replace(appProps(d.Base), "<Slides>4</Slides>", "<Slides>1</Slides>", 1)); err != nil {
		return err
	}
	if err := add("docProps/core.xml", coreProps()); err != nil {
		return err
	}
	return add("ppt/go-slide-creator-metadata.json", designerMetadataJSON(d.Base))
}

// designerContentTypes is [Content_Types].xml for a package of nMasters
// masters (each with its own theme) and nLayouts layouts and one slide.
func designerContentTypes(nMasters, nLayouts int) string {
	var ct strings.Builder
	ct.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="json" ContentType="application/json"/>`)
	ov := func(part, typ string) { fmt.Fprintf(&ct, `<Override PartName="%s" ContentType="%s"/>`, part, typ) }
	ov("/ppt/presentation.xml", ctBase+"presentationml.presentation.main+xml")
	for i := 1; i <= nMasters; i++ {
		ov(fmt.Sprintf("/ppt/slideMasters/slideMaster%d.xml", i), ctBase+"presentationml.slideMaster+xml")
		ov(fmt.Sprintf("/ppt/theme/theme%d.xml", i), ctBase+"theme+xml")
	}
	ov("/ppt/slides/slide1.xml", ctBase+"presentationml.slide+xml")
	ov("/ppt/presProps.xml", ctBase+"presentationml.presProps+xml")
	ov("/ppt/viewProps.xml", ctBase+"presentationml.viewProps+xml")
	ov("/ppt/tableStyles.xml", ctBase+"presentationml.tableStyles+xml")
	for i := 1; i <= nLayouts; i++ {
		ov(fmt.Sprintf("/ppt/slideLayouts/slideLayout%d.xml", i), ctBase+"presentationml.slideLayout+xml")
	}
	ov("/docProps/core.xml", "application/vnd.openxmlformats-package.core-properties+xml")
	ov("/docProps/app.xml", ctBase+"extended-properties+xml")
	ct.WriteString(`</Types>`)
	return ct.String()
}

// designerPresentation is ppt/presentation.xml and its relationships for one
// slide and one master per id in masterIDs.
func designerPresentation(masterIDs []int) (pres, rels string) {
	var mlist, prels strings.Builder
	for i, id := range masterIDs {
		fmt.Fprintf(&mlist, `<p:sldMasterId id="%d" r:id="rId%d"/>`, id, i+1)
		fmt.Fprintf(&prels, `<Relationship Id="rId%d" Type="%s/slideMaster" Target="slideMasters/slideMaster%d.xml"/>`, i+1, relNS, i+1)
	}
	nm := len(masterIDs)
	fmt.Fprintf(&prels, `<Relationship Id="rId%d" Type="%s/slide" Target="slides/slide1.xml"/>`, nm+1, relNS)
	fmt.Fprintf(&prels, `<Relationship Id="rId%d" Type="%s/presProps" Target="presProps.xml"/>`, nm+2, relNS)
	fmt.Fprintf(&prels, `<Relationship Id="rId%d" Type="%s/viewProps" Target="viewProps.xml"/>`, nm+3, relNS)
	fmt.Fprintf(&prels, `<Relationship Id="rId%d" Type="%s/theme" Target="theme/theme1.xml"/>`, nm+4, relNS)
	fmt.Fprintf(&prels, `<Relationship Id="rId%d" Type="%s/tableStyles" Target="tableStyles.xml"/>`, nm+5, relNS)
	pres = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<p:presentation xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="` + relNS + `" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" autoCompressPictures="0"><p:sldMasterIdLst>` + mlist.String() + `</p:sldMasterIdLst><p:sldIdLst><p:sldId id="256" r:id="rId` + fmt.Sprint(nm+1) + `"/></p:sldIdLst><p:sldSz cx="12192000" cy="6858000"/><p:notesSz cx="6858000" cy="9144000"/>` + defaultTextStyle() + `</p:presentation>`
	rels = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` + prels.String() + `</Relationships>`
	return pres, rels
}

// titleFit is the autofit element of a title bodyPr: explicit noAutofit when the
// template leaves the size to the engine, else the template's usual normAutofit.
func titleFit(none bool) string {
	if none {
		return "<a:noAutofit/>"
	}
	return "<a:normAutofit/>"
}
