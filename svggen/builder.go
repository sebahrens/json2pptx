package svggen

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/sebahrens/json2pptx/svggen/core"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
	"github.com/sebahrens/json2pptx/svggen/raster"
	"github.com/tdewolff/canvas"
	"github.com/tdewolff/canvas/renderers/pdf"
	"github.com/tdewolff/canvas/renderers/rasterizer"
	"github.com/tdewolff/canvas/renderers/svg"
)

// Point represents a 2D point.
type Point struct {
	X, Y float64
}

// Rect represents a rectangle with position and size.
type Rect struct {
	X, Y, W, H float64
}

// Min returns the minimum point of the rectangle.
func (r Rect) Min() Point {
	return Point{X: r.X, Y: r.Y}
}

// Max returns the maximum point of the rectangle.
func (r Rect) Max() Point {
	return Point{X: r.X + r.W, Y: r.Y + r.H}
}

// Center returns the center point of the rectangle.
func (r Rect) Center() Point {
	return Point{X: r.X + r.W/2, Y: r.Y + r.H/2}
}

// Inset returns a rectangle inset by the given margins.
func (r Rect) Inset(top, right, bottom, left float64) Rect {
	return Rect{
		X: r.X + left,
		Y: r.Y + top,
		W: r.W - left - right,
		H: r.H - top - bottom,
	}
}

// TextAlign specifies horizontal text alignment.
type TextAlign int

const (
	TextAlignLeft TextAlign = iota
	TextAlignCenter
	TextAlignRight
)

// TextBaseline specifies vertical text alignment.
type TextBaseline int

const (
	TextBaselineTop TextBaseline = iota
	TextBaselineMiddle
	TextBaselineBottom
	TextBaselineAlphabetic
)

// LineCap specifies the line cap style.
type LineCap int

const (
	LineCapButt LineCap = iota
	LineCapRound
	LineCapSquare
)

// LineJoin specifies the line join style.
type LineJoin int

const (
	LineJoinMiter LineJoin = iota
	LineJoinRound
	LineJoinBevel
)

// SVGBuilder provides a composable builder API for creating SVG documents.
// It wraps the tdewolff/canvas library to provide deterministic SVG output.
type SVGBuilder struct {
	// Dimensions
	width  float64
	height float64

	// Canvas and context
	canvas *canvas.Canvas
	ctx    *canvas.Context

	// Font settings
	fontFamily *canvas.FontFamily
	fontSize   float64
	fontStyle  canvas.FontStyle
	// Smallest non-empty text size actually drawn, in SVG user points. The
	// embedded-PPTX path converts it to physical points after layout fitting.
	minDrawnFontSize float64

	// Text color tracking — when non-nil, DrawText uses this instead of TextPrimary.
	// Set via SetFillColor (for backward compatibility) or SetTextColor.
	// Saved/restored by Push/Pop.
	textColor      *Color
	textColorStack []*Color

	// Style guide
	style *StyleGuide

	// minFontSizeFloor is the absolute minimum font size (in points) below which
	// text will be truncated with ellipsis rather than further shrunk.
	// Zero means use DefaultMinFontSize. Set via SetMinFontSize.
	minFontSizeFloor float64

	// fontErr records the first font-related error (nil face from safeFace).
	// Surfaced by FontErr() and Render(). Once set, all text operations no-op
	// to avoid cascading failures, but the error is never silently swallowed.
	fontErr error

	// findings collects structured render-time diagnostics emitted by chart
	// and diagram renderers during drawing. Retrieved via Findings() after
	// the build is complete.
	findings []core.Finding

	// textAligns records the alignment of each successfully-drawn text element
	// in draw order. fixSVGTextAlignment iterates emitted <text> elements in
	// the same order and applies the appropriate text-anchor. This avoids
	// trying to infer alignment from the canvas library's emitted geometry
	// (where center and right both produce text.x > tspan.x).
	textAligns []TextAlign

	// textBaselines records the vertical baseline of each successfully-drawn
	// text element in draw order. The post-render passes use it to bake stable
	// alphabetic y coordinates for non-alphabetic alignments.
	textBaselines []TextBaseline
	// textFontSizes pairs each emitted <text> with its font size at draw time.
	// The baseline compatibility pass needs it after canvas has serialized SVG.
	textFontSizes []float64
	// textStrings pairs each emitted <text> with the logical string drawn, so
	// mergeSplitTspans can rebuild a line the canvas split into runs.
	textStrings []string

	// missingGlyphs collects characters drawn that the face has no glyph for;
	// missingGlyphTexts counts the draws that used any (FindingGlyphMissing).
	missingGlyphs     map[rune]bool
	missingGlyphTexts int

	// calloutObstacles are the data marks (a bar chart's bars) a callout
	// annotation's text is kept clear of when a clear position exists.
	calloutObstacles []Rect
	// calloutSegments are the drawn line segments (a line chart's series)
	// a callout's text is kept off in the same way.
	calloutSegments [][2]Point
	// calloutRules are the authored reference lines of the chart being
	// annotated; a callout's text is kept off them, and reported when it
	// cannot be (go-slide-creator-m97j8).
	calloutRules [][2]Point

	// Drawn text geometry is inspected after rendering for visible collisions.
	textBoxes     []drawnTextBox
	textRotation  textRotation
	rotationStack []textRotation

	// dashPattern is the current dash pattern in points, as SetDashes was
	// given it (nil = solid), and dashStack its saved values across Push /
	// Pop. The canvas library reads a dash pattern as multiples of the
	// stroke width, so the pattern is re-applied whenever either changes
	// (applyDashes).
	dashPattern []float64
	dashStack   [][]float64
}

// FontErr returns the first font-related error recorded during text operations,
// or nil if all text rendered successfully. Callers that need to distinguish
// "no text was drawn" from "font unavailable" should check this after building.
func (b *SVGBuilder) FontErr() error {
	return b.fontErr
}

// AddFinding appends a structured finding to the builder. Chart and diagram
// renderers call this to report render-time diagnostics (e.g. zero-sum pie,
// invalid time format) that are collected by the caller after rendering.
func (b *SVGBuilder) AddFinding(f core.Finding) {
	b.findings = append(b.findings, f)
}

// Findings returns all structured findings accumulated during rendering.
func (b *SVGBuilder) Findings() []core.Finding {
	return b.findings
}

// CheckChartCapacity validates that the chart data dimensions (series,
// categories, total points) are within safe rendering limits and emits
// FindingCapacityExceeded findings for any that exceed the threshold.
func (b *SVGBuilder) CheckChartCapacity(seriesCount, categoryCount int) {
	pointCount := seriesCount * categoryCount
	for _, f := range core.CheckCapacity(seriesCount, categoryCount, pointCount) {
		b.AddFinding(f)
	}
}

// NewSVGBuilder creates a new SVGBuilder with the specified dimensions in points.
func NewSVGBuilder(width, height float64) *SVGBuilder {
	// Create canvas (canvas uses mm, so convert from points: 1pt = 0.3528mm)
	c := canvas.New(width*ptToMM, height*ptToMM)
	ctx := canvas.NewContext(c)

	b := &SVGBuilder{
		width:     width,
		height:    height,
		canvas:    c,
		ctx:       ctx,
		fontSize:  12,
		fontStyle: canvas.FontRegular,
		style:     DefaultStyleGuide(),
	}

	// Load default font
	b.loadDefaultFont()

	return b
}

// DefaultMinFontSize is the absolute minimum font size floor (in points).
// Text will never be rendered smaller than this; instead it will be truncated
// with an ellipsis. This prevents unreadable text in dense diagrams.
// The value of 7pt allows dense diagrams (SWOT, fishbone, nine-box, org chart)
// to show more text before resorting to truncation, while remaining legible.
const DefaultMinFontSize = 7.0

// Points to mm conversion factor
const ptToMM = 0.3528

// mmToPt converts millimeters to points
const mmToPt = 2.8346

// svgViewportMMRe matches mm-based viewport dimensions in the SVG root element.
// Used by scaleSVGToPixelCoordsSafe to convert to pixel-based viewport.
var svgViewportMMRe = regexp.MustCompile(`width="[0-9.]+mm" height="[0-9.]+mm"`)

// matrixRotateRe matches matrix transforms that represent -90° or +90° rotations.
// matrix(0,-1,1,0,tx,ty) is -90° rotation around (tx,ty).
// matrix(0,1,-1,0,tx,ty) is +90° rotation around (tx,ty).
// LibreOffice misrenders matrix-form rotations on text elements when SVG is
// embedded inside PPTX; converting to translate+rotate form fixes this.
var matrixRotateRe = regexp.MustCompile(
	`transform="matrix\((0),(-1),(1),(0),([^,]+),([^)]+)\)"`)

// fixSVGMatrixRotations replaces matrix-form rotation transforms with
// equivalent translate+rotate form for better LibreOffice compatibility.
func fixSVGMatrixRotations(svgContent []byte) []byte {
	return matrixRotateRe.ReplaceAllFunc(svgContent, func(match []byte) []byte {
		parts := matrixRotateRe.FindSubmatch(match)
		if len(parts) < 7 {
			return match
		}
		tx := string(parts[5])
		ty := string(parts[6])
		// matrix(0,-1,1,0,tx,ty) = translate(tx,ty) rotate(-90)
		return []byte(fmt.Sprintf(`transform="translate(%s,%s) rotate(-90)"`, tx, ty))
	})
}

// fontFamilyInStyleRe matches font family names at the end of CSS font shorthand
// declarations within style attributes. It captures the font-size value and the
// single font family name, so we can append generic fallbacks.
//
// Matches patterns like:
//   - font: 13.33px Arial      -> font: 13.33px Arial, Helvetica, sans-serif
//   - font: 700 24px Arial     -> font: 700 24px Arial, Helvetica, sans-serif
//   - font: italic 12px MyFont -> font: italic 12px MyFont, Helvetica, sans-serif
//
// The regex captures the optional style/weight, pixel size, and family list,
// stopping at ";" or end of style attribute ("). Families that already have
// fallbacks still need discrete size and weight declarations for LibreOffice.
//
// Family names may contain spaces ("Poppins Light", "Segoe UI Semibold"); the
// canvas library emits them unquoted, so the family group captures everything
// up to the terminator and the replacement quotes multi-word names.
var fontFamilyInStyleRe = regexp.MustCompile(`(font:\s*((?:[\w-]+\s+)*)([\d.]+px)\s+)([^;"<>]+?)\s*([;"])`)

// cssFontFamilyName returns family formatted for a CSS font-family list:
// names containing whitespace are single-quoted (the style attribute itself is
// double-quoted), already-quoted names are left untouched.
func cssFontFamilyName(family string) string {
	family = strings.TrimSpace(family)
	if family == "" {
		return family
	}
	if strings.HasPrefix(family, "'") && strings.HasSuffix(family, "'") {
		return family
	}
	if strings.ContainsAny(family, " \t") {
		return "'" + strings.ReplaceAll(family, "'", "") + "'"
	}
	return family
}

// fixSVGFontFamilyFallbacks rewrites CSS font shorthand declarations in SVG
// text elements so they include generic font-family fallbacks and discrete
// font-size, font-weight, and font-family declarations alongside the shorthand.
//
// The explicit declarations are required because LibreOffice's SVG renderer and
// some PowerPoint SVG handlers do not reliably parse the CSS `font` shorthand
// inside a `style` attribute: family, size, and weight can all fall back to
// renderer defaults. Discrete declarations are parsed reliably and win via
// CSS cascade for renderers that also parse the shorthand.
//
// Before: font: 13.33px Arial;fill:#212529
// After:  font: 13.33px Arial, Helvetica, sans-serif;font-size:13.33px;font-weight:normal;font-family:Arial, Helvetica, sans-serif;fill:#212529
func fixSVGFontFamilyFallbacks(svgContent []byte) []byte {
	return fontFamilyInStyleRe.ReplaceAllFunc(svgContent, func(match []byte) []byte {
		parts := fontFamilyInStyleRe.FindSubmatch(match)
		if len(parts) < 6 {
			return match
		}
		prefix := parts[1] // "font: [weight] Npx "
		size := parts[3]   // "Npx"
		family := strings.TrimSpace(string(parts[4]))
		terminator := parts[5] // ";" or "\""
		weight := "normal"
		for _, token := range strings.Fields(string(parts[2])) {
			if isCSSFontWeight(token) {
				weight = token
			}
		}
		if !strings.Contains(family, ",") {
			family = cssFontFamilyName(family) + ", Helvetica, sans-serif"
		}

		// Keep the shorthand for renderers that understand it, and emit
		// standalone declarations for renderers that ignore it.
		var buf bytes.Buffer
		buf.Write(prefix)
		buf.WriteString(family)
		buf.WriteString(";font-size:")
		buf.Write(size)
		buf.WriteString(";font-weight:")
		buf.WriteString(weight)
		buf.WriteString(";font-family:")
		buf.WriteString(family)
		buf.Write(terminator)
		return buf.Bytes()
	})
}

func isCSSFontWeight(token string) bool {
	switch token {
	case "normal", "bold", "bolder", "lighter", "100", "200", "300", "400", "500", "600", "700", "800", "900":
		return true
	default:
		return false
	}
}

// textElementRe matches EVERY <text ...><tspan x="..."> the canvas library
// emits, in document order — both the positioned form (`<text x="…">`) and the
// rotated form (`<text transform="translate(…) rotate(-90)">`, which carries no
// x attribute).
//
// Matching both matters: fixSVGTextAlignment pairs elements with the alignments
// DrawText recorded, BY INDEX. A regex that only matched the positioned form
// silently skipped every rotated label while its recorded alignment stayed in
// the slice, so every element after the first rotated text took the previous
// element's alignment. On a 2x2 matrix — which always draws a rotated y-axis
// title — that gave the first quadrant heading text-anchor="middle" and hung it
// half outside its own quadrant (go-slide-creator-s27x).
var textElementRe = regexp.MustCompile(`<text\b([^>]*)><tspan x="(-?[\d.]+)"`)

var svgTextBlockRe = regexp.MustCompile(`(?s)<text\b[^>]*>.*?</text>`)
var svgTspanOpenRe = regexp.MustCompile(`<tspan\b[^>]*>`)
var svgYAttrRe = regexp.MustCompile(` y="(-?[\d.]+)"`)
var svgDominantBaselineAttrRe = regexp.MustCompile(` dominant-baseline="[^"]+"`)

// textXAttrRe matches the leading x attribute of a positioned <text> element.
var textXAttrRe = regexp.MustCompile(`\A x="([\d.]+)"`)

// svgOpenTagRe matches the SVG root opening tag.
var svgOpenTagRe = regexp.MustCompile(`<svg [^>]*>`)

// tabularNumsStyleBlock is the CSS rule applied to every <text> element in a
// chart SVG so columns of numbers align vertically. The font-variant-numeric
// property only affects digit glyphs (tabular figures vs. proportional), so
// non-numeric text — titles, legends, category labels — is unaffected. Fonts
// without tabular figures fall back to proportional digits silently.
//
// This is the rendered counterpart of tokens.ChartTickLabelTabularNums; drift
// is caught by the parity test in internal/tokens.
const tabularNumsStyleBlock = `<style>text{font-variant-numeric:tabular-nums;}</style>`

// injectTabularNumsStyle inserts the tabular-nums CSS rule immediately after
// the SVG root tag. Per the executive chart-style defaults (bd issue
// go-slide-creator-bla5), consulting decks should render monospaced-digit
// figures so axis tick labels and value labels line up across rows.
func injectTabularNumsStyle(svgContent []byte) []byte {
	return svgOpenTagRe.ReplaceAllFunc(svgContent, func(match []byte) []byte {
		out := make([]byte, 0, len(match)+len(tabularNumsStyleBlock))
		out = append(out, match...)
		out = append(out, tabularNumsStyleBlock...)
		return out
	})
}

// fixSVGTextAlignment injects text-anchor and a temporary dominant-baseline
// on positioned <text> elements using the alignment and baseline recorded at
// draw time. bakeSVGTextBaselines converts the temporary baseline into a
// numeric y and removes the attribute before the SVG is returned.
//
// The canvas library pre-computes tspan x positions and shifts y by font
// ascent/descent using its own font metrics (Arial), but downstream SVG
// renderers (rsvg-convert, LibreOffice, browsers, PowerPoint) re-measure text
// with their own metrics. Without corrected text anchoring this causes:
//   - center-aligned text to overflow rightward when the fallback font is wider
//   - right-aligned text (Y-axis tick labels, rotated bottom-axis labels) to
//     drift right and overlap tick marks (adversarial finding A1).
//   - axis labels to drift vertically by several px when a renderer ignores
//     the requested baseline (adversarial finding A5).
//
// We emit text-anchor="middle"/"end" so each renderer aligns text using its
// own metrics. The transient dominant-baseline marks the three non-alphabetic
// modes for the compatibility pass; it must not survive in the final SVG.
//
// Left-aligned and alphabetic-baseline text is left untouched: tspan.x already
// equals text.x, and the SVG defaults (text-anchor="start", alphabetic
// baseline) are correct.
//
// Alignment cannot be reliably inferred from the emitted geometry alone (both
// center and right produce text.x > tspan.x), so DrawText records the
// alignment and baseline of each draw in b.textAligns / b.textBaselines; this
// method walks emitted <text> elements in the same order to pair each match
// with its alignment and baseline.
func (b *SVGBuilder) fixSVGTextAlignment(svgContent []byte) []byte {
	idx := 0
	return textElementRe.ReplaceAllFunc(svgContent, func(match []byte) []byte {
		// Every <text> element consumes one recorded alignment, including the
		// rotated ones this function cannot rewrite — otherwise the pairing
		// slips and later elements get someone else's anchor.
		i := idx
		idx++
		parts := textElementRe.FindSubmatch(match)
		if len(parts) < 3 {
			return match
		}
		xAttr := textXAttrRe.FindSubmatch(parts[1])
		if xAttr == nil {
			// Rotated form: the transform already carries the anchor, and there
			// is no text.x to rewrite against.
			return match
		}
		if i >= len(b.textAligns) || i >= len(b.textBaselines) {
			return match
		}
		align := b.textAligns[i]
		baseline := b.textBaselines[i]
		// Re-shape the submatches into the (textX, remaining attrs, tspanX)
		// triple the rewrite below expects.
		parts = [][]byte{parts[0], xAttr[1], parts[1][len(xAttr[0]):], parts[2]}

		var anchorAttr string
		// For center / right, collapse tspan.x to text.x so the renderer
		// anchors at the recorded text x. (For center, tspan.x was
		// text.x - width/2; for right, text.x - width. With an explicit
		// text-anchor the renderer recomputes the effective tspan offset.)
		tspanX := string(parts[3])
		switch align {
		case TextAlignCenter:
			anchorAttr = ` text-anchor="middle"`
			tspanX = string(parts[1])
		case TextAlignRight:
			anchorAttr = ` text-anchor="end"`
			tspanX = string(parts[1])
		}

		var baselineAttr string
		switch baseline {
		case TextBaselineTop:
			baselineAttr = ` dominant-baseline="text-before-edge"`
		case TextBaselineMiddle:
			baselineAttr = ` dominant-baseline="central"`
		case TextBaselineBottom:
			baselineAttr = ` dominant-baseline="text-after-edge"`
		}

		if anchorAttr == "" && baselineAttr == "" {
			return match
		}

		attrs := string(parts[2])
		return []byte(fmt.Sprintf(`<text x="%s"%s%s%s><tspan x="%s"`,
			string(parts[1]), anchorAttr, baselineAttr, attrs, tspanX))
	})
}

// bakeSVGTextBaselines converts the non-alphabetic anchors from
// fixSVGTextAlignment to explicit alphabetic y coordinates. Some SVG consumers
// ignore dominant-baseline; removing the attribute after this conversion makes
// those consumers and standards-compliant renderers use the same position.
// Offsets are in em units of the font size, converted from pt to the canvas
// SVG's millimetre coordinate space. Render converts mm to CSS px later.
func (b *SVGBuilder) bakeSVGTextBaselines(svgContent []byte) []byte {
	idx := 0
	return svgTextBlockRe.ReplaceAllFunc(svgContent, func(block []byte) []byte {
		i := idx
		idx++
		if i >= len(b.textBaselines) || i >= len(b.textFontSizes) {
			return block
		}
		var emOffset float64
		switch b.textBaselines[i] {
		case TextBaselineTop:
			emOffset = 0.65
		case TextBaselineMiddle:
			emOffset = 0.35
		case TextBaselineBottom:
			emOffset = -0.20
		default:
			return block
		}
		openEnd := bytes.IndexByte(block, '>')
		if openEnd < 0 || !svgDominantBaselineAttrRe.Match(block[:openEnd]) || !svgYAttrRe.Match(block[:openEnd]) {
			return block
		}
		delta := b.textFontSizes[i] * ptToMM * emOffset
		shiftY := func(tag []byte) []byte {
			return svgYAttrRe.ReplaceAllFunc(tag, func(attr []byte) []byte {
				parts := svgYAttrRe.FindSubmatch(attr)
				if len(parts) != 2 {
					return attr
				}
				y, err := strconv.ParseFloat(string(parts[1]), 64)
				if err != nil {
					return attr
				}
				return []byte(fmt.Sprintf(` y="%.2f"`, y+delta))
			})
		}
		open := shiftY(svgDominantBaselineAttrRe.ReplaceAll(block[:openEnd+1], nil))
		body := svgTspanOpenRe.ReplaceAllFunc(block[openEnd+1:], shiftY)
		return append(open, body...)
	})
}

// loadDefaultFont loads the default Arial font family from cache.
// Uses the shared fontcache package to avoid repeated expensive font loading.
// Sets fontErr if no font could be loaded (including embedded fallbacks).
func (b *SVGBuilder) loadDefaultFont() {
	b.fontFamily = fontcache.Get("Arial", "Helvetica")
	if b.fontFamily == nil {
		b.fontErr = fmt.Errorf("svggen: failed to load any font (requested Arial, fallback Helvetica, embedded Liberation Sans all unavailable)")
	}
}

// SetStyleGuide sets the style guide for the builder.
// Also updates the font family if the style guide's typography specifies one.
func (b *SVGBuilder) SetStyleGuide(style *StyleGuide) *SVGBuilder {
	b.style = style
	// Update font family from style guide's typography settings
	if style != nil && style.Typography != nil && style.Typography.FontFamily != "" {
		// Always use Arial as fallback since it's available on most systems.
		// The user's requested font will be tried first, falling back to Arial if unavailable.
		b.fontFamily = fontcache.Get(style.Typography.FontFamily, "Arial")
	}
	return b
}

// StyleGuide returns the current style guide.
func (b *SVGBuilder) StyleGuide() *StyleGuide {
	return b.style
}

// SetFontFamily sets the font family by name.
// Uses the shared fontcache package to avoid repeated expensive font loading.
// Sets fontErr if the requested font (and all fallbacks) could not be loaded.
func (b *SVGBuilder) SetFontFamily(name string) *SVGBuilder {
	b.fontFamily = fontcache.Get(name, "")
	if b.fontFamily == nil {
		b.fontErr = fmt.Errorf("svggen: font %q unavailable (no system or embedded fallback found)", name)
	}
	return b
}

// wholeFontSize rounds a text size down to a whole point: embedded text uses
// whole-point sizes only, like the native text beside it
// (go-slide-creator-s1w7q).
func wholeFontSize(size float64) float64 {
	if size <= 0 {
		return size
	}
	return math.Max(math.Floor(size+1e-6), 1)
}

// SetFontSize sets the font size in points, rounded down to a whole point.
func (b *SVGBuilder) SetFontSize(size float64) *SVGBuilder {
	b.fontSize = wholeFontSize(size)
	return b
}

// FontSize returns the current font size in points.
func (b *SVGBuilder) FontSize() float64 {
	return b.fontSize
}

// MinDrawnFontSize returns zero when no non-empty text was drawn.
func (b *SVGBuilder) MinDrawnFontSize() float64 { return b.minDrawnFontSize }

// SetMinFontSize sets the absolute minimum font size floor (in points).
// ClampFontSize and ClampFontSizeForRect will never return a value below this.
// Set to 0 to use DefaultMinFontSize. A fractional floor is raised to the next
// whole point, so rounding sizes down never crosses it.
func (b *SVGBuilder) SetMinFontSize(size float64) *SVGBuilder {
	b.minFontSizeFloor = math.Ceil(size - 1e-6)
	return b
}

// MinFontSize returns the effective minimum font size floor.
// If no custom value has been set, returns DefaultMinFontSize.
func (b *SVGBuilder) MinFontSize() float64 {
	if b.minFontSizeFloor > 0 {
		return b.minFontSizeFloor
	}
	return DefaultMinFontSize
}

// SetFontWeight sets the font weight.
func (b *SVGBuilder) SetFontWeight(weight int) *SVGBuilder {
	switch {
	case weight <= 300:
		b.fontStyle = canvas.FontLight
	case weight <= 400:
		b.fontStyle = canvas.FontRegular
	case weight <= 500:
		b.fontStyle = canvas.FontMedium
	case weight <= 600:
		b.fontStyle = canvas.FontSemiBold
	default:
		b.fontStyle = canvas.FontBold
	}
	return b
}

// colorToRGBA converts our Color type to a standard library color.
// We use color.NRGBA (non-premultiplied alpha) because our Color stores
// straight alpha: R, G, B are full-intensity values independent of A.
// Using color.RGBA (premultiplied) would misinterpret the values, causing
// semi-transparent colors to render as white.
func colorToRGBA(c Color) color.NRGBA {
	return color.NRGBA{R: c.R, G: c.G, B: c.B, A: uint8(c.A * 255)}
}

// SetFillColor sets the fill color for shapes (rectangles, circles, polygons).
// For text color, use SetTextColor instead.
func (b *SVGBuilder) SetFillColor(c Color) *SVGBuilder {
	b.ctx.SetFillColor(colorToRGBA(c))
	return b
}

// SetTextColor sets the text color for subsequent DrawText calls.
// Resets on Pop() to the value saved by the corresponding Push().
func (b *SVGBuilder) SetTextColor(c Color) *SVGBuilder {
	cc := c
	b.textColor = &cc
	return b
}

// SetStrokeColor sets the stroke color.
func (b *SVGBuilder) SetStrokeColor(c Color) *SVGBuilder {
	b.ctx.SetStrokeColor(colorToRGBA(c))
	return b
}

// SetStrokeWidth sets the stroke width in points.
func (b *SVGBuilder) SetStrokeWidth(width float64) *SVGBuilder {
	b.ctx.SetStrokeWidth(width * ptToMM)
	b.applyDashes()
	return b
}

// SetLineCap sets the line cap style.
func (b *SVGBuilder) SetLineCap(cap LineCap) *SVGBuilder {
	switch cap {
	case LineCapButt:
		b.ctx.SetStrokeCapper(canvas.ButtCap)
	case LineCapRound:
		b.ctx.SetStrokeCapper(canvas.RoundCap)
	case LineCapSquare:
		b.ctx.SetStrokeCapper(canvas.SquareCap)
	}
	return b
}

// SetLineJoin sets the line join style.
func (b *SVGBuilder) SetLineJoin(join LineJoin) *SVGBuilder {
	switch join {
	case LineJoinMiter:
		b.ctx.SetStrokeJoiner(canvas.MiterJoiner{Limit: 4.0})
	case LineJoinRound:
		b.ctx.SetStrokeJoiner(canvas.RoundJoiner{})
	case LineJoinBevel:
		b.ctx.SetStrokeJoiner(canvas.BevelJoiner{})
	}
	return b
}

// SetDashes sets the dash pattern in points: SetDashes(6, 3) draws 6pt
// dashes 3pt apart at any stroke width. Empty pattern means solid line.
func (b *SVGBuilder) SetDashes(pattern ...float64) *SVGBuilder {
	b.dashPattern = append([]float64(nil), pattern...)
	b.applyDashes()
	return b
}

// applyDashes hands the current dash pattern to the canvas in the unit the
// canvas reads it in. Every canvas renderer (SVG, raster, PDF) multiplies a
// dash pattern by the stroke width in millimetres (canvas.ScaleDash), so a
// pattern passed in millimetres came out width-times too short: 6 / 3pt on a
// 1.5pt stroke was drawn 1.1 / 0.6px, shorter than the line is wide, and
// every dashed stroke read as a thin solid one (go-slide-creator-rtfyz). The
// pattern is therefore divided by the stroke width, and re-applied when the
// width changes, so the lengths drawn are the points asked for.
func (b *SVGBuilder) applyDashes() {
	if len(b.dashPattern) == 0 {
		b.ctx.SetDashes(0)
		return
	}
	width := b.ctx.StrokeWidth
	if width <= 0 {
		// Nothing is stroked at zero width; keep the pattern for the next
		// SetStrokeWidth.
		width = 1
	}
	scaled := make([]float64, len(b.dashPattern))
	for i, v := range b.dashPattern {
		scaled[i] = v * ptToMM / width
	}
	b.ctx.SetDashes(0, scaled...)
}

// Push saves the current state onto the stack.
func (b *SVGBuilder) Push() *SVGBuilder {
	b.ctx.Push()
	b.textColorStack = append(b.textColorStack, b.textColor)
	b.rotationStack = append(b.rotationStack, b.textRotation)
	b.dashStack = append(b.dashStack, b.dashPattern)
	return b
}

// Pop restores the previous state from the stack.
func (b *SVGBuilder) Pop() *SVGBuilder {
	b.ctx.Pop()
	if n := len(b.textColorStack); n > 0 {
		b.textColor = b.textColorStack[n-1]
		b.textColorStack = b.textColorStack[:n-1]
	}
	if n := len(b.rotationStack); n > 0 {
		b.textRotation = b.rotationStack[n-1]
		b.rotationStack = b.rotationStack[:n-1]
	}
	if n := len(b.dashStack); n > 0 {
		b.dashPattern = b.dashStack[n-1]
		b.dashStack = b.dashStack[:n-1]
	}
	return b
}

// DrawRect draws a rectangle.
func (b *SVGBuilder) DrawRect(r Rect) *SVGBuilder {
	// Create rectangle path
	p := &canvas.Path{}
	// Convert to mm and flip Y coordinate (canvas uses bottom-left origin)
	x := r.X * ptToMM
	y := (b.height - r.Y - r.H) * ptToMM
	w := r.W * ptToMM
	h := r.H * ptToMM

	p.MoveTo(x, y)
	p.LineTo(x+w, y)
	p.LineTo(x+w, y+h)
	p.LineTo(x, y+h)
	p.Close()

	b.ctx.DrawPath(0, 0, p)
	return b
}

// DrawRoundedRect draws a rectangle with rounded corners.
func (b *SVGBuilder) DrawRoundedRect(r Rect, radius float64) *SVGBuilder {
	// Convert to mm
	x := r.X * ptToMM
	y := (b.height - r.Y - r.H) * ptToMM
	w := r.W * ptToMM
	h := r.H * ptToMM
	rx := radius * ptToMM

	// Clamp radius to half the smallest dimension
	maxR := min(w, h) / 2
	if rx > maxR {
		rx = maxR
	}

	p := &canvas.Path{}
	// Start at top-left corner after the radius
	p.MoveTo(x+rx, y)
	// Top edge
	p.LineTo(x+w-rx, y)
	// Top-right corner
	p.QuadTo(x+w, y, x+w, y+rx)
	// Right edge
	p.LineTo(x+w, y+h-rx)
	// Bottom-right corner
	p.QuadTo(x+w, y+h, x+w-rx, y+h)
	// Bottom edge
	p.LineTo(x+rx, y+h)
	// Bottom-left corner
	p.QuadTo(x, y+h, x, y+h-rx)
	// Left edge
	p.LineTo(x, y+rx)
	// Top-left corner
	p.QuadTo(x, y, x+rx, y)
	p.Close()

	b.ctx.DrawPath(0, 0, p)
	return b
}

// FillRect draws and fills a rectangle.
func (b *SVGBuilder) FillRect(r Rect) *SVGBuilder {
	b.ctx.Push()
	b.ctx.SetStrokeColor(color.Transparent)
	b.DrawRect(r)
	b.ctx.Pop()
	return b
}

// StrokeRect draws a rectangle with stroke only (no fill).
func (b *SVGBuilder) StrokeRect(r Rect) *SVGBuilder {
	b.ctx.Push()
	b.ctx.SetFillColor(color.Transparent)
	b.DrawRect(r)
	b.ctx.Pop()
	return b
}

// DrawCircle draws a circle centered at (cx, cy) with the given radius.
func (b *SVGBuilder) DrawCircle(cx, cy, radius float64) *SVGBuilder {
	return b.DrawEllipse(cx, cy, radius, radius)
}

// DrawEllipse draws an ellipse centered at (cx, cy) with the given radii.
func (b *SVGBuilder) DrawEllipse(cx, cy, rx, ry float64) *SVGBuilder {
	// Convert to mm and flip Y coordinate
	cxMM := cx * ptToMM
	cyMM := (b.height - cy) * ptToMM
	rxMM := rx * ptToMM
	ryMM := ry * ptToMM

	// Create ellipse path using arcs
	p := &canvas.Path{}
	// Start at rightmost point
	p.MoveTo(cxMM+rxMM, cyMM)
	// Top half (counter-clockwise in canvas coordinates)
	p.ArcTo(rxMM, ryMM, 0, false, true, cxMM-rxMM, cyMM)
	// Bottom half
	p.ArcTo(rxMM, ryMM, 0, false, true, cxMM+rxMM, cyMM)
	p.Close()

	b.ctx.DrawPath(0, 0, p)
	return b
}

// DrawLine draws a line from (x1, y1) to (x2, y2).
func (b *SVGBuilder) DrawLine(x1, y1, x2, y2 float64) *SVGBuilder {
	// Convert to mm and flip Y coordinates
	x1MM := x1 * ptToMM
	y1MM := (b.height - y1) * ptToMM
	x2MM := x2 * ptToMM
	y2MM := (b.height - y2) * ptToMM

	p := &canvas.Path{}
	p.MoveTo(x1MM, y1MM)
	p.LineTo(x2MM, y2MM)

	b.ctx.Push()
	b.ctx.SetFillColor(color.Transparent)
	b.ctx.DrawPath(0, 0, p)
	b.ctx.Pop()
	return b
}

// DrawPolyline draws a series of connected lines.
func (b *SVGBuilder) DrawPolyline(points []Point) *SVGBuilder {
	if len(points) < 2 {
		return b
	}

	p := &canvas.Path{}
	first := points[0]
	p.MoveTo(first.X*ptToMM, (b.height-first.Y)*ptToMM)

	for i := 1; i < len(points); i++ {
		pt := points[i]
		p.LineTo(pt.X*ptToMM, (b.height-pt.Y)*ptToMM)
	}

	b.ctx.Push()
	b.ctx.SetFillColor(color.Transparent)
	b.ctx.DrawPath(0, 0, p)
	b.ctx.Pop()
	return b
}

// DrawPolygon draws a closed polygon.
func (b *SVGBuilder) DrawPolygon(points []Point) *SVGBuilder {
	if len(points) < 3 {
		return b
	}

	p := &canvas.Path{}
	first := points[0]
	p.MoveTo(first.X*ptToMM, (b.height-first.Y)*ptToMM)

	for i := 1; i < len(points); i++ {
		pt := points[i]
		p.LineTo(pt.X*ptToMM, (b.height-pt.Y)*ptToMM)
	}
	p.Close()

	b.ctx.DrawPath(0, 0, p)
	return b
}

// DrawImage draws a raster image scaled to fit within the given rectangle.
// The image is drawn at the rectangle's position and scaled to its dimensions.
// Coordinates are in points (top-left origin); the method handles conversion
// to the canvas library's mm-based bottom-left coordinate system.
func (b *SVGBuilder) DrawImage(img image.Image, r Rect) *SVGBuilder {
	if img == nil {
		return b
	}

	// Target dimensions in mm
	drawW := r.W * ptToMM
	drawH := r.H * ptToMM

	// Image pixel dimensions
	imgW := float64(img.Bounds().Dx())
	imgH := float64(img.Bounds().Dy())
	if imgW == 0 || imgH == 0 {
		return b
	}

	// Position in mm with Y-flip (canvas origin is bottom-left)
	xMM := r.X * ptToMM
	yMM := (b.height - r.Y - r.H) * ptToMM // bottom edge of rect in canvas coords

	// Calculate dots-per-mm so the image fills the target rect.
	// Use the larger DPMM (smaller scale) to fit within bounds, then
	// let the canvas library handle the scaling.
	dpmmX := imgW / drawW
	dpmmY := imgH / drawH
	dpmm := math.Max(dpmmX, dpmmY)

	b.ctx.DrawImage(xMM, yMM, img, canvas.DPMM(dpmm))
	return b
}

// PathBuilder provides a fluent API for constructing paths.
type PathBuilder struct {
	builder *SVGBuilder
	path    *canvas.Path
	height  float64
}

// BeginPath starts a new path.
func (b *SVGBuilder) BeginPath() *PathBuilder {
	return &PathBuilder{
		builder: b,
		path:    &canvas.Path{},
		height:  b.height,
	}
}

// MoveTo moves to the specified point.
func (p *PathBuilder) MoveTo(x, y float64) *PathBuilder {
	p.path.MoveTo(x*ptToMM, (p.height-y)*ptToMM)
	return p
}

// LineTo draws a line to the specified point.
func (p *PathBuilder) LineTo(x, y float64) *PathBuilder {
	p.path.LineTo(x*ptToMM, (p.height-y)*ptToMM)
	return p
}

// QuadTo draws a quadratic bezier curve.
func (p *PathBuilder) QuadTo(cpx, cpy, x, y float64) *PathBuilder {
	p.path.QuadTo(
		cpx*ptToMM, (p.height-cpy)*ptToMM,
		x*ptToMM, (p.height-y)*ptToMM,
	)
	return p
}

// CubicTo draws a cubic bezier curve.
func (p *PathBuilder) CubicTo(cp1x, cp1y, cp2x, cp2y, x, y float64) *PathBuilder {
	p.path.CubeTo(
		cp1x*ptToMM, (p.height-cp1y)*ptToMM,
		cp2x*ptToMM, (p.height-cp2y)*ptToMM,
		x*ptToMM, (p.height-y)*ptToMM,
	)
	return p
}

// ArcTo draws an arc.
// Note: The sweep flag is inverted because we flip the Y-axis in our coordinate
// transformation. When Y is mirrored, clockwise becomes counter-clockwise and vice versa.
func (p *PathBuilder) ArcTo(rx, ry, rotation float64, largeArc, sweep bool, x, y float64) *PathBuilder {
	p.path.ArcTo(
		rx*ptToMM, ry*ptToMM,
		rotation,
		largeArc, !sweep, // Invert sweep due to Y-axis flip
		x*ptToMM, (p.height-y)*ptToMM,
	)
	return p
}

// Close closes the current path.
func (p *PathBuilder) Close() *PathBuilder {
	p.path.Close()
	return p
}

// Draw draws the path with current fill and stroke settings.
func (p *PathBuilder) Draw() *SVGBuilder {
	p.builder.ctx.DrawPath(0, 0, p.path)
	return p.builder
}

// Fill fills the path (no stroke).
func (p *PathBuilder) Fill() *SVGBuilder {
	p.builder.ctx.Push()
	p.builder.ctx.SetStrokeColor(color.Transparent)
	p.builder.ctx.SetStrokeWidth(0)
	p.builder.ctx.DrawPath(0, 0, p.path)
	p.builder.ctx.Pop()
	return p.builder
}

// Stroke strokes the path (no fill).
func (p *PathBuilder) Stroke() *SVGBuilder {
	p.builder.ctx.Push()
	p.builder.ctx.SetFillColor(color.Transparent)
	p.builder.ctx.DrawPath(0, 0, p.path)
	p.builder.ctx.Pop()
	return p.builder
}

// DrawText draws text at the specified position with alignment.
// Font sizes are clamped to MinFontSize() to enforce a legibility floor
// across all chart types. Title text (which is already large) is unaffected.
func (b *SVGBuilder) DrawText(text string, x, y float64, align TextAlign, baseline TextBaseline) *SVGBuilder {
	// Enforce minimum font size floor for legibility.
	// This is a safety net: chart code should use ClampFontSize where possible,
	// but this catch-all prevents any text from rendering below the floor.
	if floor := b.MinFontSize(); b.fontSize > 0 && b.fontSize < floor {
		b.fontSize = floor
	}

	// Determine text color: use explicitly set color, fall back to TextPrimary
	textCol := b.style.Palette.TextPrimary
	if b.textColor != nil {
		textCol = *b.textColor
	}

	// Create font face — fail loud if unavailable
	face, err := b.safeFace(colorToRGBA(textCol))
	if err != nil {
		if b.fontErr == nil {
			b.fontErr = fmt.Errorf("DrawText(%q): %w", text, err)
		}
		return b
	}

	// Determine canvas text alignment
	var canvasAlign canvas.TextAlign
	switch align {
	case TextAlignLeft:
		canvasAlign = canvas.Left
	case TextAlignCenter:
		canvasAlign = canvas.Center
	case TextAlignRight:
		canvasAlign = canvas.Right
	}

	// Create text line. Shaping can panic on adversarial rune sequences; an
	// unshapeable label is skipped rather than crashing the render.
	textLine := safeTextLine(face, text, canvasAlign)
	if textLine == nil {
		return b
	}

	// Convert coordinates (canvas uses bottom-left origin)
	xMM := x * ptToMM
	yMM := (b.height - y) * ptToMM

	// Adjust for baseline
	metrics := face.Metrics()
	switch baseline {
	case TextBaselineTop:
		yMM -= metrics.Ascent
	case TextBaselineMiddle:
		yMM -= (metrics.Ascent - metrics.Descent) / 2
	case TextBaselineBottom:
		yMM += metrics.Descent
	case TextBaselineAlphabetic:
		// Default - no adjustment needed
	}

	b.ctx.DrawText(xMM, yMM, textLine)
	if strings.TrimSpace(text) != "" && (b.minDrawnFontSize == 0 || b.fontSize < b.minDrawnFontSize) {
		b.minDrawnFontSize = b.fontSize
	}
	b.recordDrawnText(text, x, y, align, baseline, face)
	// Record the alignment and baseline so fixSVGTextAlignment can inject the
	// matching text-anchor and dominant-baseline on the corresponding <text>
	// element. We append only after a successful canvas draw (early-returns
	// above skip the canvas call and must skip both appends) so the indexes
	// stay in sync with emitted elements.
	b.textAligns = append(b.textAligns, align)
	b.textBaselines = append(b.textBaselines, baseline)
	b.textFontSizes = append(b.textFontSizes, b.fontSize)
	b.textStrings = append(b.textStrings, text)
	b.noteMissingGlyphs(face, text)
	return b
}

// safeFace returns a font face for the current font family. If the font is
// unavailable, it returns nil and an error describing the failure. The canvas
// library panics when a font family has no loaded fonts; this method recovers
// from that panic and converts it to an error.
func (b *SVGBuilder) safeFace(col color.NRGBA) (face *canvas.FontFace, err error) {
	if b.fontFamily == nil {
		return nil, fmt.Errorf("svggen: font family is nil — no fonts were loaded; text cannot be rendered")
	}
	defer func() {
		if r := recover(); r != nil {
			face = nil
			err = fmt.Errorf("svggen: font face creation panicked (corrupt or incompatible font): %v", r)
		}
	}()
	// Face() expects points and converts to mm internally (size * mmPerPt).
	// Passing fontSize directly (already in pt) avoids double-conversion.
	return b.fontFamily.Face(b.fontSize, col, b.fontStyle, canvas.FontNormal), nil
}

// MeasureText returns the width and height of the text in points.
func (b *SVGBuilder) MeasureText(text string) (width, height float64) {
	face, err := b.safeFace(color.NRGBA{A: 255})
	if err != nil {
		if b.fontErr == nil {
			b.fontErr = fmt.Errorf("MeasureText(%q): %w", text, err)
		}
		return 0, 0
	}

	textLine := safeTextLine(face, text, canvas.Left)
	if textLine == nil {
		// Shaping failed: estimate from an average glyph advance of 0.55em.
		return float64(len([]rune(text))) * 0.55 * b.fontSize, b.fontSize
	}
	bounds := textLine.Bounds()

	// Characters the face cannot render measure as .notdef; estimate their
	// real advance instead (go-slide-creator-s27x0).
	if w, ok := estimateMissingGlyphWidth(face, text, b.fontSize); ok {
		return w, bounds.H() * mmToPt
	}
	return bounds.W() * mmToPt, bounds.H() * mmToPt
}

// ClampFontSize returns the largest font size at which text fits within maxWidth,
// capped at presetSize and floored at minSize. Uses real font metrics via MeasureText.
// The effective floor is the larger of minSize and the builder's MinFontSize() —
// text is never rendered smaller than the readability floor. Callers should use
// TruncateToWidth when the returned size equals the floor and text still overflows.
func (b *SVGBuilder) ClampFontSize(text string, maxWidth, presetSize, minSize float64) float64 {
	presetSize = wholeFontSize(presetSize)
	if text == "" || maxWidth <= 0 {
		return presetSize
	}

	// Enforce the absolute minimum font size floor for readability.
	floor := b.MinFontSize()
	if minSize < floor {
		minSize = floor
	}

	// Save and restore font size
	origSize := b.fontSize
	defer b.SetFontSize(origSize)

	// Check if preset size fits
	b.SetFontSize(presetSize)
	w, _ := b.MeasureText(text)
	if w <= maxWidth {
		return presetSize
	}

	// Binary search between minSize and presetSize
	lo, hi := minSize, presetSize
	for hi-lo > 0.5 { // 0.5pt precision is sufficient
		mid := (lo + hi) / 2
		b.SetFontSize(mid)
		w, _ = b.MeasureText(text)
		if w <= maxWidth {
			lo = mid
		} else {
			hi = mid
		}
	}
	return wholeFontSize(lo)
}

// ClampFontSizeForRect returns the largest font size at which wrapped text fits
// within a bounding box (maxWidth x maxHeight), capped at presetSize and floored
// at minSize. Uses WrapText for multi-line measurement.
// The effective floor is the larger of minSize and the builder's MinFontSize().
func (b *SVGBuilder) ClampFontSizeForRect(text string, maxWidth, maxHeight, presetSize, minSize float64) float64 {
	presetSize = wholeFontSize(presetSize)
	if text == "" || maxWidth <= 0 || maxHeight <= 0 {
		return presetSize
	}

	// Enforce the absolute minimum font size floor for readability.
	floor := b.MinFontSize()
	if minSize < floor {
		minSize = floor
	}

	// Save and restore font size
	origSize := b.fontSize
	defer b.SetFontSize(origSize)

	// Check if preset size fits
	b.SetFontSize(presetSize)
	block := b.WrapText(text, maxWidth)
	if block.TotalHeight <= maxHeight {
		return presetSize
	}

	// Binary search between minSize and presetSize
	lo, hi := minSize, presetSize
	for hi-lo > 0.5 {
		mid := (lo + hi) / 2
		b.SetFontSize(mid)
		block = b.WrapText(text, maxWidth)
		if block.TotalHeight <= maxHeight {
			lo = mid
		} else {
			hi = mid
		}
	}
	return wholeFontSize(lo)
}

// TruncateToWidth truncates text so it fits within maxWidth at the current
// font size, appending "…" if truncation is needed. Uses MeasureText for
// accurate font-metric-based measurement.
func (b *SVGBuilder) TruncateToWidth(text string, maxWidth float64) string {
	if text == "" || maxWidth <= 0 {
		return ""
	}
	w, _ := b.MeasureText(text)
	if w <= maxWidth {
		return text
	}
	// Measure the ellipsis width once
	ellipsis := "…"
	ew, _ := b.MeasureText(ellipsis)
	if ew >= maxWidth {
		return ellipsis
	}
	// Binary search for the longest prefix that fits with ellipsis
	runes := []rune(text)
	lo, hi := 0, len(runes)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		candidate := string(runes[:mid]) + ellipsis
		cw, _ := b.MeasureText(candidate)
		if cw <= maxWidth {
			lo = mid
		} else {
			hi = mid - 1
		}
	}
	if lo == 0 {
		return ellipsis
	}
	return string(runes[:lo]) + ellipsis
}

// Group represents a group of drawing operations.
type Group struct {
	builder *SVGBuilder
}

// BeginGroup starts a new group and saves the current state.
func (b *SVGBuilder) BeginGroup() *Group {
	b.Push()
	return &Group{builder: b}
}

// EndGroup ends the group and restores the previous state.
func (g *Group) End() *SVGBuilder {
	g.builder.Pop()
	return g.builder
}

// Translate translates the coordinate system.
func (b *SVGBuilder) Translate(tx, ty float64) *SVGBuilder {
	// Canvas uses mm and Y flipped, so adjust translation
	b.ctx.Translate(tx*ptToMM, -ty*ptToMM)
	return b
}

// Rotate rotates the coordinate system around the origin by angle degrees.
// The angle is negated to convert from screen coordinates (Y-down, clockwise positive)
// to the canvas library's coordinate system (Y-up, counterclockwise positive).
func (b *SVGBuilder) Rotate(angle float64) *SVGBuilder {
	b.ctx.Rotate(-angle)
	b.textRotation.skip = true // No rotation origin is available for diagnostics.
	return b
}

// RotateAround rotates the coordinate system around the point (cx, cy) by angle degrees.
// Uses the canvas library's RotateAbout directly with coordinate conversion:
// negate angle for Y-flip, convert cx/cy from points to mm, flip cy for Y-up.
func (b *SVGBuilder) RotateAround(angle, cx, cy float64) *SVGBuilder {
	b.ctx.RotateAbout(-angle, cx*ptToMM, (b.height-cy)*ptToMM)
	b.textRotation = textRotation{angle: angle, cx: cx, cy: cy}
	return b
}

// Scale scales the coordinate system.
func (b *SVGBuilder) Scale(sx, sy float64) *SVGBuilder {
	b.ctx.Scale(sx, sy)
	return b
}

// Width returns the canvas width in points.
func (b *SVGBuilder) Width() float64 {
	return b.width
}

// Height returns the canvas height in points.
func (b *SVGBuilder) Height() float64 {
	return b.height
}

// Bounds returns the canvas bounds as a Rect.
func (b *SVGBuilder) Bounds() Rect {
	return Rect{X: 0, Y: 0, W: b.width, H: b.height}
}

// svgRenderOptions are the canvas SVG renderer options. They differ from
// svg.DefaultOptions in one field: SubsetFonts.
//
// The renderer embeds every face it draws with as a base64 @font-face block,
// and unsubsetted that is the whole family — 547 KB for Calibri regular plus
// 552 KB for its bold, re-embedded in every chart. A six-chart deck shipped
// 6.6 MB of media for 5 KB of actual drawing, and a 40-slide deck of charts
// would have been ~45 MB (go-slide-creator-i0ep). Subsetting cuts each block to
// the glyphs the chart actually draws.
// svgEmitMu serialises SVG emission; see Render for why.
var svgEmitMu sync.Mutex

var svgRenderOptions = svg.Options{
	EmbedFonts:    true,
	SubsetFonts:   true,
	SizeUnits:     "mm",
	ImageEncoding: canvas.Lossless,
}

// Render outputs the SVG document. Returns an error if any font-related
// failures occurred during text operations (missing/corrupt font).
func (b *SVGBuilder) Render() (*SVGDocument, error) {
	if b.fontErr != nil {
		return nil, b.fontErr
	}
	var buf bytes.Buffer

	// Create SVG writer with the canvas dimensions
	widthMM := b.width * ptToMM
	heightMM := b.height * ptToMM

	// Emission is serialised across goroutines. The renderer's font subsetting
	// mutates the SHARED cached font: canvas's svg.Close calls SFNT.Subset,
	// which copies the OS/2 table by POINTER into the new font and then writes
	// the subset's unicode ranges through it, so two charts rendering at once
	// (the batch endpoint fans out with an errgroup) race on the one font
	// object the cache hands both of them — caught by CI's -race on the
	// mixed-format batch test (go-slide-creator-i0ep). Only the emission is
	// locked; chart layout, measurement and rasterisation stay parallel.
	svgEmitMu.Lock()
	svgWriter := svg.New(&buf, widthMM, heightMM, &svgRenderOptions)
	b.canvas.RenderTo(svgWriter)
	_ = svgWriter.Close()
	svgEmitMu.Unlock()

	content := buf.Bytes()
	content = normalizeCanvasFontMIME(content)
	var fontErr error
	content, fontErr = normalizeEmittedFontDeterminism(content)
	if fontErr != nil {
		return nil, fmt.Errorf("normalize embedded fonts: %w", fontErr)
	}

	// Fix rotation transforms: convert matrix-form rotations to translate+rotate
	// form BEFORE pixel scaling so translate values get scaled correctly.
	content = fixSVGMatrixRotations(content)

	// Fix text alignment: add explicit text-anchor for center- and right-aligned
	// text. Walks emitted <text> elements in draw order and uses the alignment
	// recorded by DrawText. Must run before pixel scaling so it operates on the
	// same coordinate space the canvas library produced.
	content = b.fixSVGTextAlignment(content)
	content = b.bakeSVGTextBaselines(content)
	content = b.mergeSplitTspans(content)

	// Scale all SVG coordinates from mm to CSS pixels. LibreOffice and PowerPoint
	// misinterpret font-size "px" values when the viewBox uses mm-scale coordinates,
	// causing garbled/oversized text in PDF export. The only reliable fix is to
	// output SVGs where viewBox=viewport (both in CSS pixels) and all coordinates
	// and font sizes are in actual CSS pixels.
	content = scaleSVGToPixelCoordsSafe(content, widthMM, heightMM)

	// Add font-family fallbacks to CSS font shorthand declarations. LibreOffice
	// may fail to load embedded @font-face fonts from SVG; without fallbacks,
	// text renders with an incorrect default font, causing overlay corruption
	// in PDF export. Must run AFTER pixel scaling since both operate on font
	// shorthand patterns.
	content = fixSVGFontFamilyFallbacks(content)

	// Inject the executive-default tabular-nums CSS so numeric tick labels and
	// value labels render with monospaced digits (tokens.ChartTickLabelTabularNums).
	//
	// This runs AFTER the pixel scaling, not before. The scaler splits the
	// document at the LAST <style> / <defs> to avoid rewriting base64 font data,
	// so a <style> injected at the head made the split land at byte ~146 on any
	// diagram the canvas emits without a trailing font block — and the entire
	// drawing was left in millimetre coordinates under a pixel viewBox, rendering
	// at 26.5% of its own canvas in the corner of the placeholder
	// (go-slide-creator-rkq0).
	content = injectTabularNumsStyle(content)

	widthPx := math.Round(widthMM * mmToPxFactor)
	heightPx := math.Round(heightMM * mmToPxFactor)
	viewBox := fmt.Sprintf("0 0 %.0f %.0f", widthPx, heightPx)

	return &SVGDocument{
		Content: content,
		Width:   widthPx,
		Height:  heightPx,
		ViewBox: viewBox,
	}, nil
}

var canvasFontDataURI = regexp.MustCompile(`data:type/opentype;base64,[A-Za-z0-9+/]{8}`)

// normalizeCanvasFontMIME corrects the canvas renderer's unregistered
// "type/opentype" data URI. The subset may contain TrueType or CFF outlines;
// inspect its SFNT signature rather than labelling every face font/otf.
func normalizeCanvasFontMIME(content []byte) []byte {
	const prefix = "data:type/opentype;base64,"
	return canvasFontDataURI.ReplaceAllFunc(content, func(match []byte) []byte {
		var header [6]byte
		n, err := base64.StdEncoding.Decode(header[:], match[len(prefix):])
		if err != nil || n < 4 {
			return match
		}
		mime := "font/sfnt"
		switch {
		case bytes.Equal(header[:4], []byte{0, 1, 0, 0}):
			mime = "font/ttf"
		case bytes.Equal(header[:4], []byte("OTTO")):
			mime = "font/otf"
		}
		out := make([]byte, 0, len(mime)+len(match)-len("type/opentype"))
		out = append(out, "data:"...)
		out = append(out, mime...)
		out = append(out, match[len("data:type/opentype"):]...)
		return out
	})
}

// RenderToBytes renders the SVG and returns the raw bytes.
func (b *SVGBuilder) RenderToBytes() ([]byte, error) {
	doc, err := b.Render()
	if err != nil {
		return nil, err
	}
	return doc.Bytes(), nil
}

// RenderToString renders the SVG and returns it as a string.
func (b *SVGBuilder) RenderToString() (string, error) {
	doc, err := b.Render()
	if err != nil {
		return "", err
	}
	return doc.String(), nil
}

// RenderPNG outputs the document as PNG bytes.
// The scale parameter controls the resolution multiplier (e.g., 2.0 for 2x resolution).
// If scale <= 0, a default of 2.0 is used.
//
// Note: This method acquires raster.Mu to serialize rasterizer calls due to a
// race condition in the tdewolff/canvas library's path intersection algorithm.
func (b *SVGBuilder) RenderPNG(scale float64) (pngBytes []byte, renderErr error) {
	if scale <= 0 {
		scale = 2.0 // Default to 2x resolution
	}

	// Standard screen is 96 DPI, so at 1x scale we use 96 DPI
	// At 2x scale we use 192 DPI, etc.
	dpi := 96.0 * scale

	// Serialize only the rasterizer call — bentleyOttmann in path_intersection.go
	// uses package-level globals (_ps, _qs, _op, _fillRule).
	// png.Encode is thread-safe and runs outside the lock.
	var img image.Image
	func() {
		raster.Mu.Lock()
		defer raster.Mu.Unlock()
		defer func() {
			if r := recover(); r != nil {
				renderErr = fmt.Errorf("svggen: PNG rasterizer panic: %v", r)
			}
		}()
		img = rasterizer.Draw(b.canvas, canvas.DPI(dpi), nil)
	}()
	if renderErr != nil {
		return nil, renderErr
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("svggen: PNG encode failed: %w", err)
	}

	return buf.Bytes(), nil
}

// RenderPDF outputs the document as PDF bytes.
//
// Note: This method acquires raster.Mu to serialize canvas rendering due to a
// race condition in the tdewolff/canvas library's path intersection algorithm.
func (b *SVGBuilder) RenderPDF() (pdfBytes []byte, renderErr error) {
	var buf bytes.Buffer

	pdfWriter := pdf.New(&buf, b.width*ptToMM, b.height*ptToMM, nil)

	// Serialize only RenderTo — it triggers path intersection (bentleyOttmann)
	// which uses package-level globals. pdfWriter.Close() just flushes buffers.
	func() {
		raster.Mu.Lock()
		defer raster.Mu.Unlock()
		defer func() {
			if r := recover(); r != nil {
				renderErr = fmt.Errorf("svggen: PDF renderer panic: %v", r)
			}
		}()
		b.canvas.RenderTo(pdfWriter)
	}()
	if renderErr != nil {
		return nil, renderErr
	}

	if err := pdfWriter.Close(); err != nil {
		return nil, fmt.Errorf("svggen: PDF render failed: %w", err)
	}

	return buf.Bytes(), nil
}

// RenderResult holds the output from multi-format rendering.
type BuilderRenderResult struct {
	// SVG contains the SVG document (always populated).
	SVG *SVGDocument

	// PNG contains the PNG bytes (populated if requested).
	PNG []byte

	// PDF contains the PDF bytes (populated if requested).
	PDF []byte
}

// RenderWithFormats renders the document in multiple formats.
// The formats parameter specifies which formats to include: "svg", "png", "pdf".
// SVG is always included. PNG uses the provided scale (defaults to 2.0 if <= 0).
func (b *SVGBuilder) RenderWithFormats(formats []string, pngScale float64) (*BuilderRenderResult, error) {
	result := &BuilderRenderResult{}

	// SVG is always rendered
	svgDoc, err := b.Render()
	if err != nil {
		return nil, err
	}
	result.SVG = svgDoc

	// Check requested formats
	for _, format := range formats {
		switch format {
		case "png":
			pngBytes, err := b.RenderPNG(pngScale)
			if err != nil {
				return nil, err
			}
			result.PNG = pngBytes
		case "pdf":
			pdfBytes, err := b.RenderPDF()
			if err != nil {
				return nil, err
			}
			result.PDF = pdfBytes
		case "svg":
			// Already rendered
		default:
			return nil, fmt.Errorf("svggen: unsupported format %q", format)
		}
	}

	return result, nil
}
