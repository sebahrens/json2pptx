package onboard

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/utils"
)

// Brand harvested from the slides (go-slide-creator-2lzcn).
//
// A deck exported from an online design tool puts every slide on a blank layout
// and keeps the stock Office theme: its typefaces, colours and full-bleed
// grounds live on the slides, as run-level typefaces, shape fills and p:bg
// colours. Used as a template, such a deck yields white Arial pages. DeriveBrand
// reads what the slides do (never what the theme says) and Apply writes it back
// into the theme (fonts, palette, colour map) and into the stock layouts the
// engine already knows how to fill (title slide and section header take the
// slides' own grounds), so a deck rendered against the file keeps its look.

// BrandColor is a harvested colour with the evidence behind it.
type BrandColor struct {
	Hex    string  `json:"hex"`
	Weight float64 `json:"weight"`
}

// BrandGround is one page colour the slides use and the layout it lands on.
type BrandGround struct {
	Hex    string `json:"hex"`
	Slides int    `json:"slides"`
	Layout string `json:"layout,omitempty"`
}

// BrandTheme is the theme the harvest derives.
type BrandTheme struct {
	HeadingFont string `json:"heading_font"`
	BodyFont    string `json:"body_font"`
	// Dark is true when the dominant page is dark: the colour map then swaps
	// the theme's dark and light colours so text stays the light one.
	Dark   bool              `json:"dark"`
	Colors map[string]string `json:"colors"`
}

// Brand is the result of DeriveBrand: what the slides carry, what the theme
// says, and the theme and grounds derived from the former.
type Brand struct {
	Template string `json:"template"`
	Slides   int    `json:"slides"`
	// Eligible is true when the brand lives on the slides: a stock theme and
	// slide-level typefaces, colours or grounds that differ from it.
	Eligible bool   `json:"eligible"`
	Reason   string `json:"reason"`
	// StockTheme is true when the theme's fonts and palette are the stock Office
	// ones.
	StockTheme bool          `json:"stock_theme"`
	Theme      BrandTheme    `json:"theme"`
	Grounds    []BrandGround `json:"grounds,omitempty"`
	Fonts      []string      `json:"fonts_seen,omitempty"`
	Accents    []BrandColor  `json:"accents,omitempty"`
	// NotHarvested names what the slides carry that the derived theme cannot
	// (a picture ground, a gradient).
	NotHarvested []string `json:"not_harvested,omitempty"`

	coverGround string
	sectGround  string
}

type brandRun struct {
	chars int
	latin int // characters of a Latin script: a typeface for another script is no brand typeface
	sz    int
	font  string
	color string
}

type brandFill struct {
	hex  string
	area float64
}

// brandFullBleed is the share of the page a single filled shape must cover to
// count as the slide's ground when the slide sets no background of its own.
const brandFullBleed = 0.6

// ground is the colour the slide shows as its page: its p:bg, else the fill of a
// shape that covers the page, else the stock white.
func (s brandSlide) ground() string {
	if s.bg != "" {
		return s.bg
	}
	best := brandFill{}
	for _, f := range s.fills {
		if f.area > best.area {
			best = f
		}
	}
	if best.area >= brandFullBleed {
		return best.hex
	}
	if s.pictFull {
		return "" // a photograph: no page colour to harvest
	}
	return defaultBrandGround
}

type brandSlide struct {
	bg       string
	pictBg   bool
	pictFull bool // a picture covers the page: its ground is the photo
	otherBg  bool
	runs     []brandRun
	fills    []brandFill
}

// stockFonts are the typefaces of the Office themes; a theme using only them
// carries no brand of its own.
var stockFonts = map[string]bool{
	"arial": true, "calibri": true, "calibri light": true, "cambria": true, "times new roman": true,
	"helvetica": true, "helvetica neue": true, "verdana": true, "tahoma": true,
}

// stockAccent1 are the first accent colours of the Office themes since 2007.
var stockAccent1 = map[string]bool{"4F81BD": true, "4472C4": true, "5B9BD5": true, "156082": true, "0F6FC6": true}

const (
	brandFlowGrade      = 2400.0 // size (1/100 pt at 10 in wide) from which a run counts as heading text
	defaultBrandGround  = "FFFFFF"
	brandNearDistance   = 48.0 // RGB distance under which two colours are one
	brandMinContrast    = 3.0
	brandNeutralSat     = 0.14
	brandAccentSlots    = 6
	brandMinCharShare   = 0.01
	brandRunScoreFactor = 0.15
)

// DeriveBrand reads the template's slides and theme and reports the brand that
// lives on the slides.
func DeriveBrand(templatePath string) (*Brand, error) {
	zr, err := zip.OpenReader(templatePath)
	if err != nil {
		return nil, fmt.Errorf("open template: %w", err)
	}
	defer func() { _ = zr.Close() }()
	b := &Brand{Template: filepath.Base(templatePath)}

	parts := map[string]*zip.File{}
	for _, f := range zr.File {
		parts[f.Name] = f
	}
	slideW, slideH := slideSizeOf(parts)
	scale := float64(slideW) / 9144000

	var names []string
	for n := range parts {
		if m := slidePartRE.FindStringSubmatch(n); m != nil {
			names = append(names, n)
		}
	}
	sort.Slice(names, func(i, j int) bool { return slideNumber(names[i]) < slideNumber(names[j]) })
	var slides []brandSlide
	for _, n := range names {
		raw, err := readZipFile(parts[n])
		if err != nil {
			return nil, err
		}
		slides = append(slides, readBrandSlide(raw, float64(slideW)*float64(slideH)))
	}
	b.Slides = len(slides)

	stockTheme, themeNote := themeIsStock(parts)
	b.StockTheme = stockTheme
	if len(slides) == 0 {
		b.Reason = "the template has no slides to harvest from"
		return b, nil
	}
	b.derive(slides, scale)

	// Eligible: a stock theme, and slides that say something else.
	fontsDiffer := !stockFonts[strings.ToLower(b.Theme.HeadingFont)] || !stockFonts[strings.ToLower(b.Theme.BodyFont)]
	groundDiffers := len(b.Grounds) > 0 && b.Grounds[0].Hex != defaultBrandGround
	switch {
	case !stockTheme:
		b.Reason = "the theme already carries its own fonts or palette (" + themeNote + "); nothing to harvest"
	case !fontsDiffer && !groundDiffers && len(b.Accents) == 0:
		b.Reason = "the slides use the theme's own look: no slide-level typeface, ground or accent colour differs from it"
	default:
		b.Eligible = true
		b.Reason = "the theme is stock (" + themeNote + ") while the slides set their own typefaces, colours and grounds"
	}
	return b, nil
}

var slidePartRE = regexp.MustCompile(`^ppt/slides/slide(\d+)\.xml$`)

func slideNumber(name string) int {
	m := slidePartRE.FindStringSubmatch(name)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

var sldSzRE = regexp.MustCompile(`<p:sldSz\b[^>]*>`)
var cxRE = regexp.MustCompile(`\bcx="(\d+)"`)
var cyRE = regexp.MustCompile(`\bcy="(\d+)"`)

// slideSizeOf is the slide size in EMU (16:9 at 10 in when unreadable).
func slideSizeOf(parts map[string]*zip.File) (cx, cy int64) {
	cx, cy = 9144000, 5143500
	f := parts["ppt/presentation.xml"]
	if f == nil {
		return cx, cy
	}
	raw, err := readZipFile(f)
	if err != nil {
		return cx, cy
	}
	tag := sldSzRE.Find(raw)
	if m := cxRE.FindSubmatch(tag); m != nil {
		if n, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && n > 0 {
			cx = n
		}
	}
	if m := cyRE.FindSubmatch(tag); m != nil {
		if n, err := strconv.ParseInt(string(m[1]), 10, 64); err == nil && n > 0 {
			cy = n
		}
	}
	return cx, cy
}

// brandSlideReader is the walk state of readBrandSlide.
type brandSlideReader struct {
	s      brandSlide
	area   float64
	stack  []string
	run    *brandRun
	spExt  [2]int64
	spFill string
	inSp   int
}

// parent is the n-th ancestor element name of the current element.
func (r *brandSlideReader) parent(n int) string {
	if len(r.stack) > n {
		return r.stack[len(r.stack)-1-n]
	}
	return ""
}

// readBrandSlide collects a slide's ground, runs and shape fills.
func readBrandSlide(raw []byte, area float64) brandSlide {
	r := &brandSlideReader{area: area}
	dec := xml.NewDecoder(bytes.NewReader(raw))
	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			r.start(t)
			r.stack = append(r.stack, t.Name.Local)
		case xml.CharData:
			r.chars(t)
		case xml.EndElement:
			if len(r.stack) > 0 {
				r.stack = r.stack[:len(r.stack)-1]
			}
			r.end(t.Name.Local)
		}
	}
	return r.s
}

func (r *brandSlideReader) start(t xml.StartElement) {
	switch t.Name.Local {
	case "sp", "pic":
		r.inSp++
		r.spExt, r.spFill = [2]int64{}, ""
	case "r":
		r.run = &brandRun{}
	case "rPr":
		if r.run != nil {
			for _, a := range t.Attr {
				if a.Name.Local == "sz" {
					r.run.sz, _ = strconv.Atoi(a.Value)
				}
			}
		}
	case "latin":
		if r.run != nil && r.parent(0) == "rPr" {
			for _, a := range t.Attr {
				if a.Name.Local == "typeface" && !strings.HasPrefix(a.Value, "+") {
					r.run.font = a.Value
				}
			}
		}
	case "ext":
		r.startExt(t)
	case "srgbClr":
		r.startSrgb(t)
	case "blipFill":
		if r.parent(0) == "bgPr" {
			r.s.pictBg = true
		}
	case "gradFill", "pattFill":
		if r.parent(0) == "bgPr" {
			r.s.otherBg = true
		}
	}
}

// startExt records a shape's extent from its xfrm.
func (r *brandSlideReader) startExt(t xml.StartElement) {
	if r.inSp > 0 && r.parent(0) == "xfrm" && r.parent(1) == "spPr" {
		for _, a := range t.Attr {
			v, _ := strconv.ParseInt(a.Value, 10, 64)
			switch a.Name.Local {
			case "cx":
				r.spExt[0] = v
			case "cy":
				r.spExt[1] = v
			}
		}
	}
}

// startSrgb routes an sRGB colour to the ground, run or shape fill it sets.
func (r *brandSlideReader) startSrgb(t xml.StartElement) {
	hex := ""
	for _, a := range t.Attr {
		if a.Name.Local == "val" {
			hex = strings.ToUpper(a.Value)
		}
	}
	if len(hex) != 6 || r.parent(0) != "solidFill" {
		return
	}
	switch r.parent(1) {
	case "bgPr":
		if r.s.bg == "" {
			r.s.bg = hex
		}
	case "rPr":
		if r.run != nil {
			r.run.color = hex
		}
	case "spPr":
		if r.inSp > 0 && r.spFill == "" {
			r.spFill = hex
		}
	}
}

func (r *brandSlideReader) chars(t xml.CharData) {
	if r.run != nil && r.parent(0) == "t" {
		for _, c := range strings.TrimSpace(string(t)) {
			r.run.chars++
			if c < 0x250 {
				r.run.latin++
			}
		}
	}
}

func (r *brandSlideReader) end(name string) {
	switch name {
	case "r":
		if r.run != nil && r.run.chars > 0 {
			r.s.runs = append(r.s.runs, *r.run)
		}
		r.run = nil
	case "sp", "pic":
		if r.inSp > 0 {
			r.inSp--
		}
		if name == "pic" && r.area > 0 && float64(r.spExt[0])*float64(r.spExt[1])/r.area >= brandFullBleed {
			r.s.pictFull = true
		}
		if r.spFill != "" && r.spExt[0] > 0 && r.spExt[1] > 0 && r.area > 0 {
			r.s.fills = append(r.s.fills, brandFill{hex: r.spFill, area: float64(r.spExt[0]) * float64(r.spExt[1]) / r.area})
		}
		r.spFill = ""
	}
}

// themeIsStock reports a theme whose fonts are the Office ones and whose first
// accent is an Office accent, with a one-line account of what it holds.
func themeIsStock(parts map[string]*zip.File) (bool, string) {
	theme := primaryThemePart(parts)
	if theme == "" {
		return true, "no theme part"
	}
	raw, err := readZipFile(parts[theme])
	if err != nil {
		return false, err.Error()
	}
	major, minor := themeFont(raw, "majorFont"), themeFont(raw, "minorFont")
	acc := ""
	if m := themeAccent1RE.FindSubmatch(raw); m != nil {
		acc = strings.ToUpper(string(m[1]))
	}
	note := fmt.Sprintf("%s / %s, accent1 %s", major, minor, acc)
	return stockFonts[strings.ToLower(major)] && stockFonts[strings.ToLower(minor)] && (acc == "" || stockAccent1[acc]), note
}

var themeAccent1RE = regexp.MustCompile(`(?s)<a:accent1>.*?val="([0-9A-Fa-f]{6})"`)

func themeFont(raw []byte, which string) string {
	re := regexp.MustCompile(`(?s)<a:` + which + `>\s*<a:latin typeface="([^"]*)"`)
	if m := re.FindSubmatch(raw); m != nil {
		return string(m[1])
	}
	return ""
}

var masterThemeRE = regexp.MustCompile(`Target="([^"]*theme[^"]*\.xml)"`)

// themeParts lists the theme part of every slide master.
func themeParts(parts map[string]*zip.File) []string {
	var out []string
	seen := map[string]bool{}
	var masters []string
	for n := range parts {
		if strings.HasPrefix(n, "ppt/slideMasters/_rels/") && strings.HasSuffix(n, ".rels") {
			masters = append(masters, n)
		}
	}
	sort.Strings(masters)
	for _, n := range masters {
		raw, err := readZipFile(parts[n])
		if err != nil {
			continue
		}
		if m := masterThemeRE.FindSubmatch(raw); m != nil {
			p := path.Clean(path.Join("ppt/slideMasters", string(m[1])))
			if parts[p] != nil && !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

func primaryThemePart(parts map[string]*zip.File) string {
	if t := themeParts(parts); len(t) > 0 {
		return t[0]
	}
	return ""
}

// ---- colour helpers -----------------------------------------------------------

func rgbOf(hex string) (r, g, b float64, ok bool) {
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil || len(hex) != 6 {
		return 0, 0, 0, false
	}
	return float64(v >> 16 & 0xff), float64(v >> 8 & 0xff), float64(v & 0xff), true
}

func hexOfRGB(r, g, b float64) string {
	c := func(x float64) int { return int(math.Round(math.Max(0, math.Min(255, x)))) }
	return fmt.Sprintf("%02X%02X%02X", c(r), c(g), c(b))
}

func relLum(hex string) float64 {
	r, g, b, ok := rgbOf(hex)
	if !ok {
		return 0
	}
	lin := func(c float64) float64 {
		c /= 255
		if c <= 0.03928 {
			return c / 12.92
		}
		return math.Pow((c+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrastOf(a, b string) float64 {
	la, lb := relLum(a), relLum(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

func colourDistance(a, b string) float64 {
	ar, ag, ab, _ := rgbOf(a)
	br, bg, bb, _ := rgbOf(b)
	return math.Sqrt((ar-br)*(ar-br) + (ag-bg)*(ag-bg) + (ab-bb)*(ab-bb))
}

func saturationOf(hex string) float64 {
	r, g, b, _ := rgbOf(hex)
	mx, mn := math.Max(r, math.Max(g, b)), math.Min(r, math.Min(g, b))
	if mx == 0 {
		return 0
	}
	return (mx - mn) / mx
}

// mixHex is a mixed with b at share t of b.
func mixHex(a, b string, t float64) string {
	ar, ag, ab, _ := rgbOf(a)
	br, bg, bb, _ := rgbOf(b)
	return hexOfRGB(ar+(br-ar)*t, ag+(bg-ag)*t, ab+(bb-ab)*t)
}

// ---- the derivation -----------------------------------------------------------

type weighted struct {
	hex string
	w   float64
}

// addWeight folds a colour into the list, merging near-identical ones into the
// heavier.
func addWeight(list []weighted, hex string, w float64) []weighted {
	for i := range list {
		if colourDistance(list[i].hex, hex) < 12 {
			if w > list[i].w {
				list[i].hex = hex
			}
			list[i].w += w
			return list
		}
	}
	return append(list, weighted{hex, w})
}

func sortWeighted(l []weighted) {
	sort.SliceStable(l, func(i, j int) bool {
		if l[i].w != l[j].w {
			return l[i].w > l[j].w
		}
		return l[i].hex < l[j].hex
	})
}

func (b *Brand) derive(slides []brandSlide, scale float64) {
	grounds := b.deriveGrounds(slides)
	g1 := grounds[0].hex
	b.coverGround = slides[0].ground()
	if b.coverGround == "" {
		b.coverGround = g1
	}

	b.deriveFonts(slides, scale)
	t1 := mainTextColour(slides, g1)
	accents := pickAccents(slides, grounds, g1, t1)
	for _, a := range accents {
		b.Accents = append(b.Accents, BrandColor{Hex: a.hex, Weight: math.Round(a.w*100) / 100})
	}
	hexes := accentHexes(accents, g1, t1)

	// The second ground (any other page colour) is the theme's second surface.
	bg2 := mixHex(g1, t1, 0.06)
	for _, g := range grounds[1:] {
		if colourDistance(g.hex, g1) >= brandNearDistance {
			bg2 = g.hex
			break
		}
	}
	tx2 := mixHex(t1, g1, 0.25)
	dark := relLum(g1) < 0.18
	b.Theme.Dark = dark
	colors := map[string]string{}
	if dark {
		colors["dk1"], colors["lt1"], colors["dk2"], colors["lt2"] = g1, t1, bg2, tx2
	} else {
		colors["lt1"], colors["dk1"], colors["lt2"], colors["dk2"] = g1, t1, bg2, tx2
	}
	for i, h := range hexes {
		colors["accent"+strconv.Itoa(i+1)] = h
	}
	colors["hlink"], colors["folHlink"] = hexes[0], hexes[min(1, len(hexes)-1)]
	b.Theme.Colors = colors

	b.assignLayoutGrounds(grounds, g1)
}

// deriveGrounds is the page colour of each slide, weighted by slide count and
// heaviest first; a slide with no p:bg shows the stock white.
func (b *Brand) deriveGrounds(slides []brandSlide) []weighted {
	var grounds []weighted
	for _, s := range slides {
		g := s.ground()
		if g == "" {
			b.addNote("a full-slide photograph ground on some slides is not harvested")
			continue
		}
		grounds = addWeight(grounds, g, 1)
		switch {
		case s.pictBg:
			b.addNote("a picture ground on some slides is not harvested")
		case s.otherBg:
			b.addNote("a gradient or pattern ground on some slides is not harvested")
		}
	}
	if len(grounds) == 0 {
		grounds = []weighted{{defaultBrandGround, 0}}
	}
	sortWeighted(grounds)
	return grounds
}

// deriveFonts sets the typefaces: heading from the large runs, body from the
// small ones.
func (b *Brand) deriveFonts(slides []brandSlide, scale float64) {
	headChars, bodyChars := map[string]int{}, map[string]int{}
	total := 0
	allFonts := map[string]int{}
	for _, s := range slides {
		for _, r := range s.runs {
			if r.font == "" {
				continue
			}
			if r.latin == 0 {
				continue
			}
			total += r.latin
			allFonts[r.font] += r.latin
			if float64(r.sz)/scale >= brandFlowGrade {
				headChars[r.font] += r.latin
			} else {
				bodyChars[r.font] += r.latin
			}
		}
	}
	body := topKey(bodyChars, total)
	head := topKey(headChars, total)
	if body == "" {
		body = head
	}
	if head == "" {
		head = body
	}
	b.Theme.HeadingFont, b.Theme.BodyFont = head, body
	b.Fonts = rankedKeys(allFonts)
}

// mainTextColour is the most used run colour that reads on the main ground g1.
func mainTextColour(slides []brandSlide, g1 string) string {
	var texts []weighted
	for _, s := range slides {
		for _, r := range s.runs {
			if r.color != "" {
				texts = addWeight(texts, r.color, float64(r.chars))
			}
		}
	}
	sortWeighted(texts)
	for _, c := range texts {
		if contrastOf(c.hex, g1) >= brandMinContrast {
			return c.hex
		}
	}
	if relLum(g1) < 0.4 {
		return "FFFFFF"
	}
	return "000000"
}

// pickAccents chooses the accents: chromatic shape fills and run colours (area
// and characters), the other grounds, then neutrals; never the main ground g1
// or text colour t1.
func pickAccents(slides []brandSlide, grounds []weighted, g1, t1 string) []weighted {
	var cand []weighted
	for _, s := range slides {
		for _, f := range s.fills {
			cand = addWeight(cand, f.hex, f.area*100)
		}
		for _, r := range s.runs {
			if r.color != "" {
				cand = addWeight(cand, r.color, float64(r.chars)*brandRunScoreFactor)
			}
		}
	}
	for _, g := range grounds {
		cand = addWeight(cand, g.hex, float64(g.w)*2)
	}
	sortWeighted(cand)
	var chromatic, neutral []weighted
	for _, c := range cand {
		if colourDistance(c.hex, g1) < brandNearDistance || colourDistance(c.hex, t1) < brandNearDistance {
			continue
		}
		if saturationOf(c.hex) < brandNeutralSat {
			neutral = append(neutral, c)
		} else {
			chromatic = append(chromatic, c)
		}
	}
	var accents []weighted
	for _, list := range [][]weighted{chromatic, neutral} {
		for _, c := range list {
			if len(accents) == brandAccentSlots {
				break
			}
			if !nearAnyAccent(accents, c.hex) {
				accents = append(accents, c)
			}
		}
	}
	return accents
}

// nearAnyAccent reports a colour too close to one already picked.
func nearAnyAccent(accents []weighted, hex string) bool {
	for _, a := range accents {
		if colourDistance(a.hex, hex) < brandNearDistance {
			return true
		}
	}
	return false
}

// accentHexes fills the theme's accent slots: the picked accents, then tints
// and shades of them (or mixes of text and ground when none were found).
func accentHexes(accents []weighted, g1, t1 string) []string {
	hexes := make([]string, 0, brandAccentSlots)
	for _, a := range accents {
		hexes = append(hexes, a.hex)
	}
	for i := 0; len(hexes) < brandAccentSlots; i++ {
		if len(accents) == 0 {
			hexes = append(hexes, mixHex(t1, g1, 0.25*float64(i+1)))
			continue
		}
		base := accents[i%len(accents)].hex
		if i/len(accents)%2 == 0 {
			hexes = append(hexes, mixHex(base, "FFFFFF", 0.4))
		} else {
			hexes = append(hexes, mixHex(base, "000000", 0.35))
		}
	}
	return hexes
}

// assignLayoutGrounds records which layout takes which ground: the title slide
// the first slide's, the section header the most common other ground.
func (b *Brand) assignLayoutGrounds(grounds []weighted, g1 string) {
	b.sectGround = ""
	for _, g := range grounds[1:] {
		b.sectGround = g.hex
		break
	}
	layoutOf := map[string]string{g1: "all layouts"}
	if b.coverGround != g1 {
		layoutOf[b.coverGround] = "Title Slide"
	}
	if b.sectGround != "" && b.sectGround != g1 {
		if cur, ok := layoutOf[b.sectGround]; ok {
			layoutOf[b.sectGround] = cur + ", Section Header"
		} else {
			layoutOf[b.sectGround] = "Section Header"
		}
	}
	for _, g := range grounds {
		b.Grounds = append(b.Grounds, BrandGround{Hex: g.hex, Slides: int(g.w), Layout: layoutOf[g.hex]})
	}
}

func (b *Brand) addNote(s string) {
	for _, n := range b.NotHarvested {
		if n == s {
			return
		}
	}
	b.NotHarvested = append(b.NotHarvested, s)
}

// topKey is the key with the most characters, provided it holds a share of the
// deck's text worth naming.
func topKey(m map[string]int, total int) string {
	best, n := "", 0
	for k, v := range m {
		if v > n || v == n && k < best {
			best, n = k, v
		}
	}
	if total > 0 && float64(n)/float64(total) < brandMinCharShare {
		return ""
	}
	return best
}

func rankedKeys(m map[string]int) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if m[keys[i]] != m[keys[j]] {
			return m[keys[i]] > m[keys[j]]
		}
		return keys[i] < keys[j]
	})
	if len(keys) > 8 {
		keys = keys[:8]
	}
	return keys
}

// ---- writing it back ----------------------------------------------------------

var (
	themeColorRE = func(name string) *regexp.Regexp {
		return regexp.MustCompile(`(?s)<a:` + name + `>.*?</a:` + name + `>`)
	}
	clrMapRE       = regexp.MustCompile(`<p:clrMap [^>]*/>`)
	clrMapOvrRE    = regexp.MustCompile(`(?s)<p:clrMapOvr>.*?</p:clrMapOvr>`)
	layoutTypeRE   = regexp.MustCompile(`<p:sldLayout\b[^>]*\stype="([^"]*)"`)
	layoutNameRE   = regexp.MustCompile(`<p:cSld\b[^>]*\sname="([^"]*)"`)
	layoutBgRE     = regexp.MustCompile(`(?s)<p:bg>.*?</p:bg>`)
	cSldOpenRE     = regexp.MustCompile(`<p:cSld\b[^>]*>`)
	darkClrMapAttr = `bg1="dk1" tx1="lt1" bg2="dk2" tx2="lt2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"`
	lightClrMap    = `bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"`
)

// ApplyBrand writes the derived theme and grounds into a copy of src at dst
// (dst may equal src). Fonts, palette and the colour map of every master change;
// the title-slide and section-header layouts take the grounds the slides use
// for covers and dividers. Nothing else in the file changes.
func ApplyBrand(src, dst string, b *Brand) error {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return fmt.Errorf("open template: %w", err)
	}
	defer func() { _ = zr.Close() }()
	parts := map[string]*zip.File{}
	for _, f := range zr.File {
		parts[f.Name] = f
	}
	themes := map[string]bool{}
	for _, t := range themeParts(parts) {
		themes[t] = true
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, f := range zr.File {
		var out []byte
		switch {
		case themes[f.Name]:
			raw, err := readZipFile(f)
			if err != nil {
				return err
			}
			out = brandTheme(raw, b)
		case strings.HasPrefix(f.Name, "ppt/slideMasters/slideMaster") && strings.HasSuffix(f.Name, ".xml"):
			raw, err := readZipFile(f)
			if err != nil {
				return err
			}
			out = brandMaster(raw, b)
		case strings.HasPrefix(f.Name, "ppt/slideLayouts/slideLayout") && strings.HasSuffix(f.Name, ".xml"):
			raw, err := readZipFile(f)
			if err != nil {
				return err
			}
			out = brandLayout(raw, b)
		}
		if out == nil {
			if err := zw.Copy(f); err != nil {
				return fmt.Errorf("copy %s: %w", f.Name, err)
			}
			continue
		}
		if err := writeZipFile(zw, f.Name, out); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	tmp, err := utils.CreateTempBeside(filepath.Dir(dst), "brand.pptx", dst)
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close()
		_ = os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := renameReplace(name, dst); err != nil {
		_ = os.Remove(name)
		return err
	}
	return nil
}

// brandTheme sets the typefaces and the twelve colours of a theme part.
func brandTheme(raw []byte, b *Brand) []byte {
	s := string(raw)
	for name, hex := range b.Theme.Colors {
		s = themeColorRE(name).ReplaceAllLiteralString(s, `<a:`+name+`><a:srgbClr val="`+hex+`"/></a:`+name+`>`)
	}
	for _, f := range []struct{ which, face string }{{"majorFont", b.Theme.HeadingFont}, {"minorFont", b.Theme.BodyFont}} {
		if f.face == "" {
			continue
		}
		re := regexp.MustCompile(`(?s)(<a:` + f.which + `>\s*<a:latin typeface=")[^"]*(")`)
		s = re.ReplaceAllString(s, `${1}`+xmlAttr(f.face)+`${2}`)
	}
	return []byte(s)
}

// brandMaster maps the colours for a dark page (light text) when the dominant
// ground is dark.
func brandMaster(raw []byte, b *Brand) []byte {
	m := lightClrMap
	if b.Theme.Dark {
		m = darkClrMapAttr
	}
	return []byte(clrMapRE.ReplaceAllLiteralString(string(raw), `<p:clrMap `+m+`/>`))
}

// brandLayout gives the title-slide and section-header layouts the slides' own
// grounds, flipping the colour map when the ground is on the other side of the
// master's.
func brandLayout(raw []byte, b *Brand) []byte {
	kind := ""
	if m := layoutTypeRE.FindSubmatch(raw); m != nil {
		kind = string(m[1])
	}
	if kind == "" {
		if m := layoutNameRE.FindSubmatch(raw); m != nil {
			switch strings.ToLower(strings.TrimSpace(string(m[1]))) {
			case "title slide":
				kind = "title"
			case "section header":
				kind = "secHead"
			}
		}
	}
	ground := ""
	switch kind {
	case "title":
		ground = b.coverGround
	case "secHead":
		ground = b.sectGround
	}
	if ground == "" || len(b.Grounds) == 0 || ground == b.Grounds[0].Hex {
		return nil
	}
	s := string(raw)
	bg := `<p:bg><p:bgPr><a:solidFill><a:srgbClr val="` + ground + `"/></a:solidFill><a:effectLst/></p:bgPr></p:bg>`
	if layoutBgRE.MatchString(s) {
		s = layoutBgRE.ReplaceAllLiteralString(s, bg)
	} else if loc := cSldOpenRE.FindStringIndex(s); loc != nil {
		s = s[:loc[1]] + bg + s[loc[1]:]
	} else {
		return nil
	}
	if (relLum(ground) < 0.18) != b.Theme.Dark {
		flip := `<p:clrMapOvr><a:overrideClrMapping ` + flippedMap(b.Theme.Dark) + `/></p:clrMapOvr>`
		if clrMapOvrRE.MatchString(s) {
			s = clrMapOvrRE.ReplaceAllLiteralString(s, flip)
		} else {
			s = strings.Replace(s, "</p:sldLayout>", flip+"</p:sldLayout>", 1)
		}
	}
	return []byte(s)
}

// flippedMap is the layout's colour map when its ground is on the other side of
// the master's: dark master gets a light page and the reverse.
func flippedMap(masterDark bool) string {
	if masterDark {
		return lightClrMap
	}
	return darkClrMapAttr
}

func xmlAttr(s string) string {
	var b strings.Builder
	if err := xml.EscapeText(&b, []byte(s)); err != nil {
		return s
	}
	return strings.ReplaceAll(b.String(), `"`, "&quot;")
}

// Summary is a short human-readable account of the harvest.
func (b *Brand) Summary(w io.Writer) {
	_, _ = fmt.Fprintf(w, "Brand on the slides of %s (%d slides): %s\n", b.Template, b.Slides, b.Reason)
	if !b.Eligible {
		return
	}
	_, _ = fmt.Fprintf(w, "  typefaces: headings %s, body %s", b.Theme.HeadingFont, b.Theme.BodyFont)
	if len(b.Fonts) > 0 {
		_, _ = fmt.Fprintf(w, " (seen: %s)", strings.Join(b.Fonts, ", "))
	}
	_, _ = fmt.Fprintln(w)
	page := "light"
	if b.Theme.Dark {
		page = "dark"
	}
	_, _ = fmt.Fprintf(w, "  main page: %s (%s); text %s\n", b.Grounds[0].Hex, page, b.Theme.Colors[map[bool]string{true: "lt1", false: "dk1"}[b.Theme.Dark]])
	for _, g := range b.Grounds {
		if g.Layout != "" {
			_, _ = fmt.Fprintf(w, "  ground %s: %d slides -> %s\n", g.Hex, g.Slides, g.Layout)
		}
	}
	var acc []string
	for i := 1; i <= brandAccentSlots; i++ {
		acc = append(acc, b.Theme.Colors["accent"+strconv.Itoa(i)])
	}
	_, _ = fmt.Fprintf(w, "  accents: %s (the first %d seen on the slides)\n", strings.Join(acc, " "), len(b.Accents))
	for _, n := range b.NotHarvested {
		_, _ = fmt.Fprintf(w, "  not harvested: %s\n", n)
	}
}
