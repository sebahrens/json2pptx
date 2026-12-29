package generator

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

// Layout footer placeholders (go-slide-creator-2ot9x).
//
// PowerPoint shows a footer, a date or a slide number on a slide only when the
// slide carries the placeholder, and a slide can carry it only when its layout
// declares it. A designer who leaves them off a cover, a section divider or an
// art layout has decided that slide has no footer chrome. The engine therefore
// follows the layout:
//
//   - a layout that declares ftr / dt / sldNum placeholders gets exactly those
//     filled, each with its own content (footer text, date, slide-number
//     field), and inherits their position and type from the layout;
//   - a layout that declares none while other layouts on its master do draws
//     no footer chrome at all;
//   - a template none of whose layouts on a master declares the placeholders
//     (the authoring tool simply left them off) falls back to the
//     engine-drawn footer at the master's footer slots, as before.

// footerMode says how a layout's footer chrome is produced.
type footerMode int

const (
	// footerModeEngine draws the engine's own footer boxes at the master's
	// slots: the template never declared the placeholders on any layout.
	footerModeEngine footerMode = iota
	// footerModeFill fills the footer placeholders the layout declares.
	footerModeFill
	// footerModeNone draws nothing: the layout deliberately has no footer.
	footerModeNone
)

// footerPlaceholderRef is a footer placeholder a slide carries from its layout.
type footerPlaceholderRef struct {
	typ  string // dt, ftr or sldNum
	idx  *int
	name string
}

// footerPlacement is the resolved footer mode of a layout and, in fill mode,
// the placeholder types that are filled (a type the layout declares but its
// <p:hf> switches off is not listed).
type footerPlacement struct {
	mode   footerMode
	filled map[string]bool
}

// layoutFooterPlaceholderTypes lists the footer placeholder types a layout
// part declares.
func layoutFooterPlaceholderTypes(layoutData []byte) map[string]bool {
	out := map[string]bool{}
	for _, sp := range pptx.ShapeElementRE.FindAll(layoutData, -1) {
		if m := regexFooterPH.FindSubmatch(sp); m != nil {
			out[string(m[1])] = true
		}
	}
	return out
}

// footerPlacementForLayout resolves a layout's footer mode, cached per layout.
func (ctx *singlePassContext) footerPlacementForLayout(layoutID string) footerPlacement {
	if p, ok := ctx.footerPlacementCache[layoutID]; ok {
		return p
	}
	p := ctx.resolveFooterPlacement(layoutID)
	if ctx.footerPlacementCache == nil {
		ctx.footerPlacementCache = map[string]footerPlacement{}
	}
	ctx.footerPlacementCache[layoutID] = p
	return p
}

func (ctx *singlePassContext) resolveFooterPlacement(layoutID string) footerPlacement {
	layoutData, err := ctx.readFileWithSyntheticFallback(fmt.Sprintf(PatternSlideLayoutXML, layoutID))
	if err != nil {
		return footerPlacement{mode: footerModeEngine}
	}
	declared := layoutFooterPlaceholderTypes(layoutData)
	if len(declared) == 0 {
		if ctx.masterLayoutsDeclareFooters(ctx.masterPathForLayout(layoutID)) {
			return footerPlacement{mode: footerModeNone}
		}
		return footerPlacement{mode: footerModeEngine}
	}
	hidePageNumber, hideLeftFooter := footerHiddenByLayout(layoutData)
	if hidePageNumber || artworkDrawsPageNumber(layoutData) {
		delete(declared, "sldNum")
	}
	if hideLeftFooter {
		delete(declared, "dt")
		delete(declared, "ftr")
	}
	return footerPlacement{mode: footerModeFill, filled: declared}
}

// masterLayoutsDeclareFooters reports whether any layout on the master
// declares a footer placeholder: a template that does so for some layouts and
// not others chose which slides carry chrome.
func (ctx *singlePassContext) masterLayoutsDeclareFooters(masterPath string) bool {
	if masterPath == "" {
		return false
	}
	if v, ok := ctx.masterDeclaresFooters[masterPath]; ok {
		return v
	}
	found := false
	for name := range ctx.templateIndex {
		if !strings.HasPrefix(name, "ppt/slideLayouts/slideLayout") || !strings.HasSuffix(name, ".xml") {
			continue
		}
		id := strings.TrimSuffix(strings.TrimPrefix(name, "ppt/slideLayouts/"), ".xml")
		if ctx.masterPathForLayout(id) != masterPath {
			continue
		}
		data, err := ctx.readFileWithSyntheticFallback(name)
		if err == nil && len(layoutFooterPlaceholderTypes(data)) > 0 {
			found = true
			break
		}
	}
	if ctx.masterDeclaresFooters == nil {
		ctx.masterDeclaresFooters = map[string]bool{}
	}
	ctx.masterDeclaresFooters[masterPath] = found
	return found
}

// footerOwnsPlaceholders reports whether the layout's footer chrome is the
// layout's own placeholders (filled) or nothing, so the engine draws no boxes.
func (ctx *singlePassContext) footerOwnsPlaceholders(layoutID string) bool {
	return ctx.footerPlacementForLayout(layoutID).mode != footerModeEngine
}

// filledFooterBox is the box the footer text of a filling layout is drawn
// into: its footer placeholder. dateless reports that the layout's date
// placeholder carries the date, so the line is measured without it. ok is
// false when the layout fills no footer placeholder. maxLines is how far the
// line may wrap in it.
func (ctx *singlePassContext) filledFooterBox(layoutID string) (widthEMU int64, dateless bool, maxLines int, ok bool) {
	placement := ctx.footerPlacementForLayout(layoutID)
	if placement.mode != footerModeFill || !placement.filled["ftr"] {
		return 0, false, 0, false
	}
	ftr := ctx.getFooterPositionsForLayout(layoutID)["type:ftr"]
	if ftr == nil || ftr.Extent.CX <= 0 {
		return 0, false, 0, false
	}
	return ftr.Extent.CX, placement.filled["dt"], footerBoxMaxLines(ftr.Extent.CY), true
}

// leftLineWithoutDate is the footer line with the date segment removed: the
// line "Client | Date" becomes "Client". A line that does not carry the date
// is returned unchanged.
func leftLineWithoutDate(line, date string) string {
	if date == "" || line == "" {
		return line
	}
	if line == date {
		return ""
	}
	for _, sep := range []string{" | ", " — "} {
		if strings.HasSuffix(line, sep+date) {
			return strings.TrimSuffix(line, sep+date)
		}
		if i := strings.Index(line, sep+date+" | "); i >= 0 {
			return line[:i] + " | " + line[i+len(sep+date+" | "):]
		}
	}
	if strings.HasPrefix(line, date+" | ") {
		return strings.TrimPrefix(line, date+" | ")
	}
	return line
}

// footerPlaceholderRefsOf lists the footer placeholders a slide carries.
func footerPlaceholderRefsOf(slide *slideXML) []footerPlaceholderRef {
	var refs []footerPlaceholderRef
	for _, shape := range slide.CommonSlideData.ShapeTree.Shapes {
		ph := shape.NonVisualProperties.NvPr.Placeholder
		if ph == nil || !footerPlaceholderTypes[ph.Type] {
			continue
		}
		refs = append(refs, footerPlaceholderRef{typ: ph.Type, idx: ph.Index, name: shape.NonVisualProperties.ConnectionNonVisual.Name})
	}
	return refs
}

// footerTextFit fits a footer line to its placeholder: the text to write and,
// when the placeholder's own size does not fit it, the smaller size in
// hundredths of a point (0 keeps the inherited size).
type footerTextFit func(line string) (text string, size int)

// footerPlaceholderContent is the paragraph body of one footer placeholder, ""
// when the slide has nothing to put there. The runs carry only the language:
// size, colour, alignment and font are the layout's (the placeholder
// inherits them). The footer line also carries noProof: LibreOffice drops the
// whole inherited style of a ftr run with no run property of its own and draws
// it in Times, larger than the date and page number beside it
// (go-slide-creator-xf18a); noProof changes nothing visible and keeps the
// inheritance. Over a photo inkHex, the colour chosen against the
// pixels under the footer (chromeOverPictureInk), is then written on every
// run, as the engine-drawn footer carries it. "" keeps the inherited colour.
func footerPlaceholderContent(typ string, cfg *FooterConfig, hasDate bool, slideIndex int, fit footerTextFit, inkHex string) string {
	fill := ""
	if inkHex != "" {
		fill = `<a:solidFill><a:srgbClr val="` + strings.TrimPrefix(inkHex, "#") + `"/></a:solidFill>`
	}
	rPrWith := func(attrs string) string {
		if fill == "" {
			return `<a:rPr lang="en-US"` + attrs + ` dirty="0"/>`
		}
		return `<a:rPr lang="en-US"` + attrs + ` dirty="0">` + fill + `</a:rPr>`
	}
	rPr := rPrWith("")
	run := func(text string) string {
		return `<a:r>` + rPr + `<a:t>` + escapeXMLText(text) + `</a:t></a:r>`
	}
	field := `<a:fld id="` + slideNumFieldID + `" type="slidenum">` + rPr + `<a:t>` + "‹#›" + `</a:t></a:fld>`
	switch typ {
	case "ftr":
		line := cfg.LeftTextFor(slideIndex)
		if hasDate {
			line = leftLineWithoutDate(line, cfg.DateText)
		}
		if line == "" {
			return ""
		}
		if fit != nil {
			// A line the placeholder cannot hold on one line at its own size
			// shrinks to the footer floor, then wraps, then is cut.
			text, size := fit(line)
			if size > 0 {
				return `<a:r>` + rPrWith(` sz="`+strconv.Itoa(size)+`" noProof="1"`) + `<a:t>` + escapeXMLText(text) + `</a:t></a:r>`
			}
			line = text
		}
		return `<a:r>` + rPrWith(` noProof="1"`) + `<a:t>` + escapeXMLText(line) + `</a:t></a:r>`
	case "dt":
		if cfg.DateText == "" {
			return ""
		}
		return run(cfg.DateText)
	case "sldNum":
		if cfg.pageNumberHiddenFor(slideIndex) {
			return ""
		}
		if label := cfg.PageLabelFor(slideIndex); label != "" {
			return run(literalPageNumberText(cfg.PageNumberFormat, label))
		}
		if cfg.PageNumberFormat == "" {
			return field
		}
		var b strings.Builder
		for _, r := range buildPageNumberRuns(cfg.PageNumberFormat, cfg.TotalSlides, 0, "", footerInk{}) {
			if r.FieldType != "" {
				b.WriteString(field)
			} else {
				b.WriteString(run(r.Text))
			}
		}
		return b.String()
	}
	return ""
}

// footerTextFitFor fits a line to the layout's footer placeholder, or nil when
// there is no box to measure.
func (ctx *singlePassContext) footerTextFitFor(layoutID string) footerTextFit {
	ftr := ctx.getFooterPositionsForLayout(layoutID)["type:ftr"]
	if ftr == nil || ftr.Extent.CX <= 0 {
		return nil
	}
	font := ctx.themeForLayout(layoutID).bodyFont
	start := ftr.footerSize()
	return func(line string) (string, int) {
		text, size := fitFooterTextFrom(line, ftr.Extent.CX, font, start)
		if text != line && ctx.footerLineWraps(layoutID, line) > 0 {
			return line, footerMinFontSize
		}
		if size == start {
			return text, 0
		}
		return text, size
	}
}

// footerLineWraps is how many lines a footer line takes in the layout's footer
// placeholder at the footer floor when it does not fit one and does fit within
// footerBoxMaxLines; 0 otherwise.
func (ctx *singlePassContext) footerLineWraps(layoutID, line string) int {
	ftr := ctx.getFooterPositionsForLayout(layoutID)["type:ftr"]
	if ftr == nil || ftr.Extent.CX <= 0 {
		return 0
	}
	fits, ok := footerLineMeasure(ctx.themeForLayout(layoutID).bodyFont)
	if !ok {
		return 0
	}
	if n := wrappedFooterLines(line, ftr.Extent.CX, fits); n > 1 && n <= footerBoxMaxLines(ftr.Extent.CY) {
		return n
	}
	return 0
}

// footerLineHeightEMU is one line of footer text at the floor size (1.2 line
// spacing).
const footerLineHeightEMU = int64(footerMinFontSize) * 127 * 12 / 10

// footerMaxLines caps how far a footer line wraps.
const footerMaxLines = 3

// footerBoxMaxLines is how many lines a footer box takes at the floor size with
// its vertical insets removed. A box that holds two may grow by one more: a
// narrow rail slot then keeps the whole line (go-slide-creator-xf18a).
func footerBoxMaxLines(heightEMU int64) int {
	n := int(heightEMU / footerLineHeightEMU)
	if n >= 2 {
		n++
	}
	return max(1, min(n, footerMaxLines))
}

// wrappedFooterLines counts the lines line takes wrapped at word breaks in the
// box at the floor size; 0 when a single word is wider than the box.
func wrappedFooterLines(line string, widthEMU int64, fits func(string, int64, int) bool) int {
	n, cur := 0, ""
	for _, w := range strings.Fields(line) {
		if !fits(w, widthEMU, footerMinFontSize) {
			return 0
		}
		if cur != "" && fits(cur+" "+w, widthEMU, footerMinFontSize) {
			cur += " " + w
			continue
		}
		n, cur = n+1, w
	}
	return n
}

// wrapFooterShape lets a footer placeholder shape carry a wrapped line: no
// vertical insets and, where the lines are taller than the layout's box, the
// box grown about its centre but kept on the slide.
func wrapFooterShape(shape string, box *transformXML, lines int, slideHeight int64) string {
	shape = strings.Replace(shape, `<a:bodyPr/>`, `<a:bodyPr wrap="square" tIns="0" bIns="0"/>`, 1)
	need := int64(lines) * footerLineHeightEMU
	if need <= box.Extent.CY {
		return shape
	}
	y := box.Offset.Y - (need-box.Extent.CY)/2
	if slideHeight > 0 && y+need > slideHeight {
		y = slideHeight - need
	}
	xfrm := fmt.Sprintf(`<p:spPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm></p:spPr>`, box.Offset.X, y, box.Extent.CX, need)
	return strings.Replace(shape, `<p:spPr/>`, xfrm, 1)
}

// footerPlaceholderShape is the slide's own <p:sp> for a footer placeholder:
// it names the layout's placeholder (type and idx) and nothing else, so its
// position, size and text style are inherited from the layout.
func footerPlaceholderShape(id uint32, ref footerPlaceholderRef, content string) string {
	idx := ""
	if ref.idx != nil {
		idx = fmt.Sprintf(` idx="%d"`, *ref.idx)
	}
	name := ref.name
	if name == "" {
		name = "Footer Placeholder"
	}
	return fmt.Sprintf(`<p:sp><p:nvSpPr><p:cNvPr id="%d" name="%s"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph type="%s"%s/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p>%s</a:p></p:txBody></p:sp>`,
		id, escapeXMLAttrValue(name), ref.typ, idx, content)
}

// insertFooterPlaceholders writes the filled footer placeholders of a slide
// whose layout declares them. Types the layout does not declare, or whose
// content is empty, are left out: PowerPoint shows nothing for them either.
func (ctx *singlePassContext) insertFooterPlaceholders(slideNum int, slideData []byte) []byte {
	refs := ctx.footerPlaceholderRefs[slideNum]
	if len(refs) == 0 || ctx.footerConfig == nil {
		return slideData
	}
	layoutID := ""
	if spec, ok := ctx.slideContentMap[slideNum]; ok {
		layoutID = spec.LayoutID
	}
	placement := ctx.footerPlacementForLayout(layoutID)
	slideIndex := slideNum - ctx.calculateStartingSlideNum()
	hasDate := false
	for _, r := range refs {
		hasDate = hasDate || (r.typ == "dt" && placement.filled["dt"])
	}
	cfg := ctx.footerWithoutLayoutDuplicate(layoutID, slideIndex)
	if line := cfg.LeftTextFor(slideIndex); !placement.filled["ftr"] && line != "" {
		if placement.filled["dt"] {
			line = leftLineWithoutDate(line, cfg.DateText)
		}
		if line != "" {
			ctx.warnings = append(ctx.warnings, fmt.Sprintf("slide %d: layout %s declares no footer placeholder: the footer text is not drawn on it", slideNum, layoutID))
		}
	}
	nextID := findMaxShapeID(slideData) + 1
	var shapes []string
	for _, ref := range refs {
		if !placement.filled[ref.typ] {
			continue
		}
		content := footerPlaceholderContent(ref.typ, cfg, hasDate, slideIndex, ctx.footerTextFitFor(layoutID), ctx.chromeOverPictureInk[slideNum])
		if content == "" {
			continue
		}
		shape := footerPlaceholderShape(nextID, ref, content)
		if ref.typ == "ftr" {
			text := cfg.LeftTextFor(slideIndex)
			if hasDate {
				text = leftLineWithoutDate(text, cfg.DateText)
			}
			if n := ctx.footerLineWraps(layoutID, text); n > 0 {
				shape = wrapFooterShape(shape, ctx.getFooterPositionsForLayout(layoutID)["type:ftr"], n, ctx.slideHeight)
			}
		}
		shapes = append(shapes, shape)
		nextID++
	}
	if len(shapes) == 0 {
		return slideData
	}
	out, err := pptx.InsertIntoSpTree(slideData, []byte(strings.Join(shapes, "\n")), pptx.InsertAtEnd)
	if err != nil {
		ctx.warnings = append(ctx.warnings, fmt.Sprintf("failed to insert footer placeholders for slide %d: %v", slideNum, err))
		return slideData
	}
	return out
}
