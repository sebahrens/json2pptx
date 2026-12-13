package template

import (
	"bytes"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A template that ships only blank layouts (or none with a title and a body)
// has no content layout to clone, so the capability synthesis in synthesis.go
// had nothing to start from and every title, section, closing and content
// slide was refused (go-slide-creator-sa1q0). synthesizeFromBase builds the
// missing roles from the best available base instead: a blank layout's
// background and chrome, the slide size, and the master's title/body positions
// and text styles when it declares them (margins derived from the slide size
// when it does not).

// defaultSlideW / defaultSlideH are the 16:9 fallback when presentation.xml
// declares no slide size.
const (
	defaultSlideW int64 = 12192000
	defaultSlideH int64 = 6858000
)

// masterSynthRole is one layout synthesizeFromBase draws.
type masterSynthRole struct {
	name     string // layout display name; drives ClassifyLayout's name tags
	typeAttr string // <p:sldLayout type=...>
	title    types.BoundingBox
	titlePh  string // "title" or "ctrTitle"
	titleAnc string // bodyPr anchor of the title
	titleSz  int    // title size, hundredths of a point
	bodySz   int    // size of the subtitle / first-level body text, hundredths of a point
	sub      *types.BoundingBox
	body     *types.BoundingBox
}

// contentArtCount counts the artwork regions that lie (at least half of each)
// inside the area drawn text takes: a speck or a full-page backdrop is not
// counted. A base layout with such art makes every synthesized title, list,
// table and chart print over it (go-slide-creator-5mt22).
func contentArtCount(l types.LayoutMetadata, w, h int64) int {
	if w <= 0 || h <= 0 {
		return 0
	}
	x0, x1, y0, y1 := w*6/100, w*94/100, h*20/100, h*90/100
	n := 0
	for _, d := range l.DecorRegions {
		if d.Width <= 0 || d.Height <= 0 || d.Width*d.Height*1000 < w*h || (d.Width*100 >= w*85 && d.Height*100 >= h*85) {
			continue
		}
		ox := min(x1, d.X+d.Width) - max(x0, d.X)
		oy := min(y1, d.Y+d.Height) - max(y0, d.Y)
		if ox > 0 && oy > 0 && ox*oy*2 >= d.Width*d.Height {
			n++
		}
	}
	return n
}

// layoutBase picks the layout whose background and chrome the synthesized
// layouts wear: the layout with the least artwork across the content area
// (none, a logo or an accent, a crowd of shapes), then one with no content
// placeholders on the primary master, the plainest first.
// A template whose primary master is covered in artwork thus takes a plain
// blank layout of another master: the theme caveat of a non-primary master is
// the smaller harm than every slide drawn over colour swatches. It returns -1
// for an empty template.
func layoutBase(layouts []types.LayoutMetadata, w, h int64) int {
	best, bestKey := -1, [6]int{}
	for i, l := range layouts {
		contentSlots := 0
		for _, ph := range l.Placeholders {
			if ph.Type != types.PlaceholderOther {
				contentSlots++
			}
		}
		num := layoutNumberOf(l.ID)
		master := 0
		if l.MasterPath != "" {
			master = 1
		}
		busy := 0
		if l.BusyBackground {
			busy = 1 // a layout with artwork over the whole page is the last base to wear
		}
		// 0: none; 1: a logo or an accent; 2: artwork across the area.
		art := 0
		if n := contentArtCount(l, w, h); n >= 3 {
			art = 2
		} else if n > 0 {
			art = 1
		}
		key := [6]int{art, master, busy, min(contentSlots, 1) * 1000000, len(l.DecorRegions)*1000 + contentSlots, num}
		if best < 0 || lessKey(key, bestKey) {
			best, bestKey = i, key
		}
	}
	return best
}

func lessKey(a, b [6]int) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return false
}

func layoutNumberOf(id string) int {
	var n int
	if _, err := fmt.Sscanf(id, "slideLayout%d", &n); err != nil {
		return 1 << 30
	}
	return n
}

// synthesizeFromBase appends the title, section, closing, content and
// blank-title layouts to the analysis and the manifest, built on the base
// layout's background and chrome. It returns the index of the Title and
// Content layout (the base the remaining capability synthesis continues from)
// or -1 when the template has no layout to start from.
func synthesizeFromBase(reader *Reader, analysis *types.TemplateAnalysis, manifest *types.SynthesisManifest) int {
	w, h := analysis.SlideWidth, analysis.SlideHeight
	baseIdx := layoutBase(analysis.Layouts, w, h)
	if baseIdx < 0 || reader == nil {
		return -1
	}
	base := analysis.Layouts[baseIdx]
	baseXML, err := reader.ReadFile("ppt/slideLayouts/" + base.ID + ".xml")
	if err != nil {
		slog.Warn("cannot read the base layout for synthesis", slog.String("layout", base.ID), slog.String("error", err.Error()))
		return -1
	}
	rels, relsErr := reader.ReadFile("ppt/slideLayouts/_rels/" + base.ID + ".xml.rels")
	if relsErr != nil {
		rels = GenerateLayoutRelsXMLBytes(resolveMasterTarget(reader, base.ID))
	}

	if w <= 0 || h <= 0 {
		w, h = defaultSlideW, defaultSlideH
	}
	masterPos := NewMasterPositionResolver(reader).GetMasterPositionsForLayout(base.ID)
	var styles *MasterFontStyles
	theme := analysis.Theme
	if fr := NewMasterFontResolver(reader, &theme); fr != nil {
		styles = fr.GetMasterFontsForLayout(base.ID)
	}
	roles := masterSynthRoles(w, h, masterPos, styles)
	decor := withSideSpeckClusters(base.DecorRegions, w, h)
	for i := range roles {
		roles[i].title = clearTitleOfArt(roles[i].title, decor, w, h)
		// The subtitle and body take the same clear span, so title and
		// subtitle share one edge and neither sits on the artwork
		// (go-slide-creator-p9tp5).
		if roles[i].sub != nil {
			sub := clearTitleOfArt(*roles[i].sub, decor, w, h)
			roles[i].sub = &sub
		}
		if roles[i].body != nil {
			body := clearTitleOfArt(*roles[i].body, decor, w, h)
			roles[i].body = &body
		}
	}

	var footers []types.PlaceholderInfo
	for _, ph := range base.Placeholders {
		if ph.Type == types.PlaceholderOther {
			footers = append(footers, ph)
		}
	}

	next := findNextLayoutNum(analysis.Layouts)
	contentIdx := -1
	for _, role := range roles {
		num := next
		next++
		layoutID := fmt.Sprintf("slideLayout%d", num)
		xmlBytes := buildMasterSynthLayout(baseXML, role)
		manifest.SyntheticFiles[fmt.Sprintf("ppt/slideLayouts/%s.xml", layoutID)] = xmlBytes
		manifest.SyntheticFiles[fmt.Sprintf("ppt/slideLayouts/_rels/%s.xml.rels", layoutID)] = rels

		meta := base // inherit background, decor, colour map, theme, master
		meta.ID, meta.Name = layoutID, role.name
		meta.Index = len(analysis.Layouts)
		meta.SlideLayoutType = role.typeAttr
		meta.Placeholders = masterSynthPlaceholders(role, footers)
		meta.Capacity = estimateCapacity(meta.Placeholders)
		meta.Tags = []string{}
		meta.Hint = nil
		ClassifyLayout(&meta)
		for i := range meta.Placeholders {
			r, conf := ClassifyPlaceholderRole(meta.Placeholders[i], &meta)
			meta.Placeholders[i].Role, meta.Placeholders[i].RoleConfidence = r, conf
		}
		meta.CanonicalType, meta.CanonicalConfidence = ClassifyLayoutCanonical(&meta)
		analysis.Layouts = append(analysis.Layouts, meta)
		if role.body != nil && role.sub == nil && role.typeAttr == "obj" {
			contentIdx = len(analysis.Layouts) - 1
		}
		slog.Info("synthesized layout", slog.String("id", layoutID), slog.String("name", role.name), slog.Int("placeholders", len(meta.Placeholders)))
	}
	manifest.BaseLayoutID = base.ID
	manifest.FromBase = true
	return contentIdx
}

// masterSynthRoles lays the five roles out for a w x h slide. A master that
// declares a title (and body) position keeps it for the content roles;
// otherwise the margins follow the slide size. Type sizes are the master's,
// held to a share of the slide height: a blank master carries PowerPoint's
// 44 pt title and 32 pt body, which no content slide fits.
func masterSynthRoles(w, h int64, masterPos map[string]*MasterTransform, styles *MasterFontStyles) []masterSynthRole {
	masterTitle, _, masterBody, _ := masterTextSizes(styles)
	heightPt := int(h / types.EMUPerPoint)
	capSize := func(master, permille int) int {
		return min(master, heightPt*permille/10) // hundredths of a point
	}
	contentTitle, sectionTitleSz, coverTitleSz := capSize(masterTitle, 55), capSize(masterTitle*110/100, 65), capSize(masterTitle*120/100, 80)
	bodySz := capSize(masterBody, 36)
	mx := w * 6 / 100
	titleBox := types.BoundingBox{X: mx, Y: h * 7 / 100, Width: w - 2*mx, Height: h * 15 / 100}
	bodyTop := titleBox.Y + titleBox.Height + h*3/100
	bodyBox := types.BoundingBox{X: mx, Y: bodyTop, Width: w - 2*mx, Height: h*90/100 - bodyTop}
	if t := masterPos["type:title"]; usableMasterBox(t, w, h) {
		titleBox = t.ToBoundingBox()
	}
	if b := masterPos["type:body"]; usableMasterBox(b, w, h) && b.OffsetY >= titleBox.Y+titleBox.Height-h/50 {
		bodyBox = b.ToBoundingBox()
	}
	coverTitle := types.BoundingBox{X: mx, Y: h * 26 / 100, Width: w - 2*mx, Height: h * 24 / 100}
	coverSub := types.BoundingBox{X: mx, Y: coverTitle.Y + coverTitle.Height + h*3/100, Width: w - 2*mx, Height: h * 14 / 100}
	sectionTitle := types.BoundingBox{X: mx, Y: h * 34 / 100, Width: w - 2*mx, Height: h * 22 / 100}
	return []masterSynthRole{
		{name: "Title Slide", typeAttr: "title", title: coverTitle, titlePh: "ctrTitle", titleAnc: "b", titleSz: coverTitleSz, bodySz: bodySz, sub: &coverSub},
		{name: "Title and Content", typeAttr: "obj", title: titleBox, titlePh: "title", titleAnc: "ctr", titleSz: contentTitle, bodySz: bodySz, body: &bodyBox},
		{name: "Section Header", typeAttr: "secHead", title: sectionTitle, titlePh: "title", titleAnc: "ctr", titleSz: sectionTitleSz},
		{name: "Closing", typeAttr: "title", title: coverTitle, titlePh: "ctrTitle", titleAnc: "b", titleSz: coverTitleSz, bodySz: bodySz, sub: &coverSub},
		{name: "Blank + Title", typeAttr: "titleOnly", title: titleBox, titlePh: "title", titleAnc: "ctr", titleSz: contentTitle},
	}
}

// usableMasterBox reports a master placeholder position that sits on the slide
// and is large enough to hold text.
func usableMasterBox(t *MasterTransform, w, h int64) bool {
	return t != nil && t.ExtentCX > w/5 && t.ExtentCY > h/20 &&
		t.OffsetX >= 0 && t.OffsetY >= 0 && t.OffsetX+t.ExtentCX <= w && t.OffsetY+t.ExtentCY <= h
}

// masterSynthPlaceholders is the placeholder metadata of one synthesized role.
func masterSynthPlaceholders(role masterSynthRole, footers []types.PlaceholderInfo) []types.PlaceholderInfo {
	titleSize, bodySize := role.titleSz, role.bodySz
	title := types.PlaceholderInfo{ID: "title", Type: types.PlaceholderTitle, Index: 0, Bounds: role.title, FontSize: titleSize}
	title.MaxChars = estimateMaxChars(title.Bounds, titleSize)
	phs := []types.PlaceholderInfo{title}
	if role.sub != nil {
		sub := types.PlaceholderInfo{ID: "subtitle", Type: types.PlaceholderSubtitle, Index: 1, Bounds: *role.sub, FontSize: bodySize}
		sub.MaxChars = estimateMaxChars(sub.Bounds, bodySize)
		phs = append(phs, sub)
	}
	if role.body != nil {
		body := types.PlaceholderInfo{ID: "body", Type: types.PlaceholderBody, Index: 1, Bounds: *role.body, FontSize: bodySize}
		body.MaxChars = estimateMaxChars(body.Bounds, bodySize)
		phs = append(phs, body)
	}
	return append(phs, footers...)
}

// masterTextSizes reads the master's title and first-level body size and
// family (hundredths of a point), with 28 pt / 18 pt when it declares none.
func masterTextSizes(styles *MasterFontStyles) (titleSize int, titleFont string, bodySize int, bodyFont string) {
	titleSize, bodySize = 2800, 1800
	if styles == nil {
		return
	}
	if styles.TitleStyle != nil {
		if styles.TitleStyle.FontSize > 0 {
			titleSize = styles.TitleStyle.FontSize
		}
		titleFont = styles.TitleStyle.FontFamily
	}
	if b := styles.BodyStyle[0]; b != nil {
		if b.FontSize > 0 {
			bodySize = b.FontSize
		}
		bodyFont = b.FontFamily
	}
	return
}

var (
	layoutTypeAttrRe = regexp.MustCompile(`(<p:sldLayout\b[^>]*?)\s+type="[^"]*"`)
	shapeIDRe        = regexp.MustCompile(`<p:cNvPr\s+id="(\d+)"`)
)

// buildMasterSynthLayout clones the base layout's XML (background, logo,
// accent shapes, footer placeholders), drops its title and content
// placeholders, and appends the role's own.
func buildMasterSynthLayout(baseXML []byte, role masterSynthRole) []byte {
	out := stripPlaceholders(baseXML, func(t string) bool { return t == "ftr" || t == "sldNum" || t == "dt" })
	if out == nil {
		out = baseXML
	}
	out = renameLayoutCSld(out, role.name)
	if layoutTypeAttrRe.Match(out) {
		out = layoutTypeAttrRe.ReplaceAll(out, []byte(`$1`))
	}
	if i := bytes.Index(out, []byte("<p:sldLayout")); i >= 0 {
		out = append(out[:i+len("<p:sldLayout")], append([]byte(` type="`+role.typeAttr+`"`), out[i+len("<p:sldLayout"):]...)...)
	}

	maxID := 1
	for _, m := range shapeIDRe.FindAllSubmatch(out, -1) {
		var n int
		if _, err := fmt.Sscanf(string(m[1]), "%d", &n); err == nil && n > maxID {
			maxID = n
		}
	}
	var shapes strings.Builder
	maxID++
	shapes.WriteString(masterSynthShape(maxID, "title", role.titlePh, "", role.title, role.titleAnc, fmt.Sprintf(`<a:lstStyle><a:lvl1pPr><a:defRPr sz="%d"/></a:lvl1pPr></a:lstStyle>`, role.titleSz)))
	if role.sub != nil {
		maxID++
		shapes.WriteString(masterSynthShape(maxID, "subtitle", "subTitle", ` idx="1"`, *role.sub, "t",
			fmt.Sprintf(`<a:lstStyle><a:lvl1pPr marL="0" indent="0"><a:buNone/><a:defRPr sz="%d"/></a:lvl1pPr></a:lstStyle>`, role.bodySz)))
	}
	if role.body != nil {
		maxID++
		shapes.WriteString(masterSynthShape(maxID, "body", "body", ` idx="1"`, *role.body, "t", `<a:lstStyle/>`))
	}
	end := bytes.LastIndex(out, []byte("</p:spTree>"))
	if end < 0 {
		return GenerateLayoutXMLBytes(GeneratedLayout{Name: role.name}, 0, "title")
	}
	res := append([]byte{}, out[:end]...)
	res = append(res, shapes.String()...)
	return append(res, out[end:]...)
}

// masterSynthShape is one explicit-bounds placeholder shape. canonical is
// the placeholder id the generator addresses ("title", "subtitle",
// "body"): the layout's metadata lists the same ids.
func masterSynthShape(id int, canonical, phType, phExtra string, b types.BoundingBox, anchor, lst string) string {
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="%s"%s/></p:nvPr></p:nvSpPr>`+
		`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr>`+
		`<p:txBody><a:bodyPr anchor="%s"><a:normAutofit/></a:bodyPr>%s<a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`,
		id, canonical, phType, phExtra, b.X, b.Y, b.Width, b.Height, anchor, lst)
}

// clearTitleOfArt keeps a synthesized title off the base layout's artwork
// (go-slide-creator-29xk2). A title that starts inside a header band is held
// inside the band (its box ran past the band's lower edge, so the contrast pass
// judged it against the wrong colour and a second line left the band), and a
// logo or picture inside the box pushes the box to the widest span clear of it:
// on a template with a circular logo at the left end of the header the title
// started under the logo. Boxes that touch no artwork are returned unchanged.
func clearTitleOfArt(box types.BoundingBox, decor []types.DecorRegion, w, h int64) types.BoundingBox {
	if len(decor) == 0 || w <= 0 || h <= 0 || box.Width <= 0 || box.Height <= 0 {
		return box
	}
	box = holdTitleInBand(box, decor, w, h)
	pad := w / 60
	type span struct{ from, to int64 }
	var blocked []span
	for _, d := range decor {
		if titleBlockedBy(box, d, w, h) {
			blocked = append(blocked, span{d.X - pad, d.X + d.Width + pad})
		}
	}
	if len(blocked) == 0 {
		return box
	}
	sort.Slice(blocked, func(i, j int) bool { return blocked[i].from < blocked[j].from })
	bestFrom, bestTo := int64(0), int64(0)
	from := box.X
	consider := func(a, b int64) {
		if b-a > bestTo-bestFrom {
			bestFrom, bestTo = a, b
		}
	}
	for _, b := range blocked {
		if b.from > from {
			consider(from, min(b.from, box.X+box.Width))
		}
		from = max(from, b.to)
	}
	if from < box.X+box.Width {
		consider(from, box.X+box.Width)
	}
	if bestTo-bestFrom < box.Width*4/10 {
		return box
	}
	box.X, box.Width = bestFrom, bestTo-bestFrom
	return box
}

// minSpeckCluster is the number of speck-sized shapes in one side column that
// read as one piece of artwork (a helix drawn as 54 small circles).
const minSpeckCluster = 8

// withSideSpeckClusters returns decor with one region added per side column
// made of many speck-sized shapes: each shape alone is below the speck
// threshold titleBlockedBy applies, together they are a column of artwork
// down the left or right edge (go-slide-creator-p9tp5).
func withSideSpeckClusters(decor []types.DecorRegion, w, h int64) []types.DecorRegion {
	if w <= 0 || h <= 0 {
		return decor
	}
	out := decor
	for _, left := range []bool{true, false} {
		var box types.DecorRegion
		n := 0
		for _, d := range decor {
			if d.Width <= 0 || d.Height <= 0 || d.Width*d.Height*1000 >= w*h {
				continue
			}
			cx := d.X + d.Width/2
			if (left && cx >= w/4) || (!left && cx <= w*3/4) {
				continue
			}
			if n == 0 {
				box = d
			} else {
				x0, y0 := min(box.X, d.X), min(box.Y, d.Y)
				x1, y1 := max(box.X+box.Width, d.X+d.Width), max(box.Y+box.Height, d.Y+d.Height)
				box.X, box.Y, box.Width, box.Height = x0, y0, x1-x0, y1-y0
			}
			n++
		}
		if n >= minSpeckCluster && box.Height*2 >= h && box.Width*100 <= w*25 {
			box.Source, box.Name = "cluster", "small shapes"
			out = append(out[:len(out):len(out)], box)
		}
	}
	return out
}

// holdTitleInBand moves a title that starts inside a full-width header band but
// runs past its lower edge to the band's own height.
func holdTitleInBand(box types.BoundingBox, decor []types.DecorRegion, w, h int64) types.BoundingBox {
	var band *types.DecorRegion
	for i := range decor {
		d := &decor[i]
		if d.Width*10 >= w*8 && d.Y <= h/20 && d.Height >= h/20 && d.Height*10 <= h*4 && (band == nil || d.Y+d.Height > band.Y+band.Height) {
			band = d
		}
	}
	if band != nil && box.Y >= band.Y && box.Y < band.Y+band.Height && box.Y+box.Height > band.Y+band.Height {
		box.Y = band.Y + band.Height*6/100
		box.Height = band.Height * 88 / 100
	}
	return box
}

// titleBlockedBy reports a region the title must keep clear of: one inside the
// box that is neither a band or backdrop, nor a speck, nor a panel the title
// sits on.
func titleBlockedBy(box types.BoundingBox, d types.DecorRegion, w, h int64) bool {
	if d.Width <= 0 || d.Height <= 0 || d.Width*10 >= w*6 || d.Width*d.Height*1000 < w*h {
		return false
	}
	if d.X >= box.X+box.Width || d.X+d.Width <= box.X || d.Y >= box.Y+box.Height || d.Y+d.Height <= box.Y {
		return false
	}
	return !(d.X <= box.X && d.Y <= box.Y && d.X+d.Width >= box.X+box.Width && d.Y+d.Height >= box.Y+box.Height)
}
