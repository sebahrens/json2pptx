package template

import (
	"math"
	"sort"
	"strconv"
	"strings"

	layoutpkg "github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/shapegrid"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Default slide canvas (16:9 widescreen) used when the template does not
// declare <p:sldSz>.
const (
	chromeDefaultSlideWidth  int64 = 12192000
	chromeDefaultSlideHeight int64 = 6858000
)

// Chrome frame basis values: where the horizontal extent of the frame came
// from. Exposed on examine_template so agents can tell a template-derived band
// from a slide-percentage fallback.
const (
	ChromeBasisLayout          = "layout"           // the slide's own body/content placeholders
	ChromeBasisLayoutTitle     = "layout_title"     // a title-only layout: its title column, the span its shape_grid content uses
	ChromeBasisReferenceLayout = "reference_layout" // the template's One Content binding (layout has no body or title)
	ChromeBasisSlideFallback   = "slide_fallback"   // no placeholder geometry at all: slide-percentage margins
)

// ChromeRect is a JSON-friendly EMU rectangle.
type ChromeRect struct {
	X  int64 `json:"x_emu"`
	Y  int64 `json:"y_emu"`
	CX int64 `json:"w_emu"`
	CY int64 `json:"h_emu"`
}

// Rect converts to the pptx rectangle used by shape emission.
func (r ChromeRect) Rect() pptx.RectEmu { return pptx.RectEmu{X: r.X, Y: r.Y, CX: r.CX, CY: r.CY} }

// Bottom returns the rectangle's bottom edge.
func (r ChromeRect) Bottom() int64 { return r.Y + r.CY }

// IsZero reports whether the rectangle is unset.
func (r ChromeRect) IsZero() bool { return r == ChromeRect{} }

// ChromeFrame is the layout-derived contract shared by content reservation
// (shape_grid zones, body placeholder clamping) and late shape emission
// (takeaway band, source note). Every rectangle lies inside the canvas.
//
//   - Left/right edges come from the layout's body/content placeholders (union
//     of their x .. x+cx), so the takeaway aligns with the template's text
//     column instead of a slide-percentage margin.
//   - The band stack sits above the top of the footer chrome (min Y of the
//     dt/ftr/sldNum placeholders) minus a gap, so it never overlaps footers.
//   - Content spans from below the title to above the band stack.
//
// Fits is false when the requested bands would climb into the title, or —
// on layouts with their own content placeholders — would leave less than
// minChromeContentRatio of the slide height for content. Callers must then
// skip the band and surface a finding instead of overlapping chrome.
type ChromeFrame struct {
	Canvas   ChromeRect `json:"canvas"`
	Content  ChromeRect `json:"content"`
	Takeaway ChromeRect `json:"takeaway_band"`
	// TakeawayBeside is true when Takeaway is the side panel of a slide whose
	// takeaway sits beside the exhibit (takeaway_placement "beside"): Content
	// is then the exhibit's narrowed column and no band is reserved under it.
	TakeawayBeside bool       `json:"takeaway_beside,omitempty"`
	Source         ChromeRect `json:"source_band"`
	FooterTop      int64      `json:"footer_top_emu"`
	HasFooter      bool       `json:"has_footer"`
	Basis          string     `json:"basis"`
	Fits           bool       `json:"fits"`
	// SideDecorInset is true when master/layout side artwork (an edge stripe,
	// a tall panel) moved the content column in from the layout's own body
	// span. The title placeholder then shifts with the content so the title
	// and the content keep one left edge (go-slide-creator-oa0ru).
	SideDecorInset bool `json:"-"`
	// BackgroundArtTop is the top edge of footer artwork baked into the
	// layout's background picture (0 when there is none): cover and closing
	// text boxes end above it (go-slide-creator-angf5).
	BackgroundArtTop int64 `json:"-"`
	// ArtFree is true when the layout's art is scattered over the page and
	// Content is the largest rectangle of the frame that art leaves free: the
	// deck-level busy-background finding is then moot.
	ArtFree bool `json:"-"`
	// TitleArt are the small filled marks the layout and its master draw (a
	// logo block, a badge, a corner piece), each under TitleArtMaxPct of the
	// slide. A title frame that runs under one is shortened to end before it
	// (clipTitleBeforeArt in the generator).
	// A fixed array keeps ChromeFrame comparable; an empty slot has CX 0.
	TitleArt [TitleArtSlots]ChromeRect `json:"-"`
}

// TitleArtMaxPct is the largest share of the slide, in percent, a filled shape
// may cover and still count as a logo or badge a title must stay clear of; a
// larger shape is a panel or backdrop the title sits on.
const TitleArtMaxPct = 6

// TitleArtSlots is how many marks a frame records.
const TitleArtSlots = 4

// clearBandOfMarks shortens a band (the source line) from the side of a small
// mark that overlaps it, so a wrapped second line ends before a corner piece
// instead of running into it. A mark that would leave under half the band is
// left to the template's own composition.
func clearBandOfMarks(b ChromeRect, marks [TitleArtSlots]ChromeRect, pad int64) ChromeRect {
	for _, m := range marks {
		if m.CX <= 0 || b.CX <= 0 || m.Y >= b.Y+b.CY || m.Y+m.CY <= b.Y || m.X+m.CX <= b.X || m.X >= b.X+b.CX {
			continue
		}
		if m.X+m.CX/2 <= b.X+b.CX/2 {
			if nx := m.X + m.CX + pad; b.X+b.CX-nx >= b.CX/2 {
				b.CX, b.X = b.X+b.CX-nx, nx
			}
		} else if nr := m.X - pad; nr-b.X >= b.CX/2 {
			b.CX = nr - b.X
		}
	}
	return b
}

// titleArtMarks lists the small filled shapes of the layout and its master.
func titleArtMarks(layout *types.LayoutMetadata, w, h int64) (marks [TitleArtSlots]ChromeRect) {
	if layout == nil {
		return marks
	}
	n := 0
	for _, d := range WithoutTiledBands(layout.DecorRegions, w, h) {
		if d.Width <= 0 || d.Height <= 0 || d.Width*d.Height*100 >= w*h*TitleArtMaxPct {
			continue
		}
		if n < TitleArtSlots {
			marks[n] = ChromeRect{X: d.X, Y: d.Y, CX: d.Width, CY: d.Height}
			n++
		}
	}
	return marks
}

// sourceBandClearance is the minimum gap, in EMU, between the source/footnote
// zone and the band or content above it: 12pt.
const sourceBandClearance int64 = 12 * types.EMUPerPoint

// minChromeContentRatio is the minimum share of the slide height (percent)
// that must remain for content once the takeaway/source bands are reserved.
const minChromeContentRatio = 20

// Takeaway band air, in EMU: 12pt to the source line / footer below and 16pt
// to the content above.
const (
	takeawayGapBelowEMU = int64(patterns.TakeawayGapBelowPt * types.EMUPerPoint)
	takeawayGapAboveEMU = int64(patterns.TakeawayGapAbovePt * types.EMUPerPoint)
)

// takeawayWrapSlack is the share of the band's text width the reservation
// measures a takeaway against. A takeaway within 4% of the line end reserves
// the second line: the renderer's font (a substituted face, a theme_override
// body font) may set it a little wider than the template font measures, and a
// second line with no band under it would run into the source line.
const takeawayWrapSlack = 0.96

// TakeawayTextHeightEMU is the height lines lines of 14pt bold takeaway text
// take with the band's text insets: 23pt for one line, 40pt for two. It is
// what the generator draws inside the reserved band.
func TakeawayTextHeightEMU(lines int) int64 {
	return TakeawayTextHeightEMUAt(lines, 1)
}

// TakeawayTextHeightEMUAt is TakeawayTextHeightEMU for a slide whose frame
// scale (shapegrid.FrameScaleFor) is k: the takeaway text is set k times as
// large on a poster or an oversize canvas (go-slide-creator-8gvch).
func TakeawayTextHeightEMUAt(lines int, k float64) int64 {
	const safetyPt = 2.0
	if k <= 0 || k == 1 {
		return int64(math.Ceil(float64(max(lines, 1))*patterns.TakeawaySizePt*1.2+2*patterns.TakeawayPadPt+safetyPt)) * types.EMUPerPoint
	}
	return int64(math.Ceil((float64(max(lines, 1))*patterns.TakeawaySizePt*1.2+2*patterns.TakeawayPadPt+safetyPt)*k)) * types.EMUPerPoint
}

// takeawayFrameScale is the frame scale of a slide of the given size: 1 within
// the reference size's tolerance.
func takeawayFrameScale(slideWidth, slideHeight int64) float64 {
	if slideWidth <= 0 || slideHeight <= 0 {
		return 1
	}
	return shapegrid.FrameScaleFor(slideWidth, slideHeight, 0)
}

// takeawayLineEMU is the height one more line of takeaway text takes: 14pt
// at 1.2 line spacing, to the whole point.
var takeawayLineEMU = int64(math.Ceil(patterns.TakeawaySizePt*1.2)) * types.EMUPerPoint

// TakeawayBandHeightEMU is the height the frame reserves for a takeaway of
// lines lines on a slide slideHeight tall. Two lines (the band's maximum,
// patterns.TakeawayMaxLines) take 7.5% of the slide height — 40.5pt on a
// 7.5in slide, the band every takeaway had before go-slide-creator-me53q; one
// line takes one line less, 23.5pt.
func TakeawayBandHeightEMU(lines int, slideHeight int64) int64 {
	return takeawayBandHeightEMUAt(lines, slideHeight, 1)
}

// takeawayBandHeightEMUAt is TakeawayBandHeightEMU with the line the one-line
// band gives up set at frame scale k.
func takeawayBandHeightEMUAt(lines int, slideHeight int64, k float64) int64 {
	if slideHeight <= 0 {
		slideHeight = chromeDefaultSlideHeight
	}
	two := max(slideHeight*750/10000, 300000)
	if lines >= patterns.TakeawayMaxLines {
		return two
	}
	if k > 0 && k != 1 {
		return two - int64(math.Ceil(patterns.TakeawaySizePt*1.2*k))*types.EMUPerPoint
	}
	return two - takeawayLineEMU
}

// TakeawayTextWidthEMU is the width the takeaway text wraps at in a band
// bandWidth wide: the whole band.
func TakeawayTextWidthEMU(bandWidth int64) int64 {
	return TakeawayTextWidthEMUAt(bandWidth, 1)
}

// TakeawayTextWidthEMUAt is TakeawayTextWidthEMU at frame scale k. The band
// has no edge decoration, so the text takes its whole width.
func TakeawayTextWidthEMUAt(bandWidth int64, k float64) int64 {
	return bandWidth
}

// TakeawayLines returns how many lines text needs as a 14pt bold takeaway in
// a band bandWidth wide, measured in font (the template's body font; Arial
// when empty). slack scales the text width: 1 measures the band as drawn.
func TakeawayLines(text, font string, bandWidth int64, slack float64) int {
	return TakeawayLinesAt(text, font, bandWidth, slack, 1)
}

// TakeawayLinesAt is TakeawayLines for text set k times as large (the frame
// scale of a poster or an oversize canvas).
func TakeawayLinesAt(text, font string, bandWidth int64, slack, k float64) int {
	if k <= 0 {
		k = 1
	}
	font = strings.TrimSpace(font)
	if font == "" {
		font = "Arial"
	}
	m, err := textfit.MeasureStyledRuns(textfit.StyledMeasureParams{
		Runs:     []textfit.StyledRun{{Text: text, Bold: true}},
		FontName: font,
		FontPt:   patterns.TakeawaySizePt * k,
		WidthEMU: int64(float64(TakeawayTextWidthEMUAt(bandWidth, k)) * slack),
	})
	if err != nil || m.Lines < 1 {
		return 1
	}
	return m.Lines
}

// ResolveChromeFrame derives the chrome frame for a slide on layout. reference
// supplies horizontal geometry when layout has no body/content placeholders
// (title-only, blank, or unknown layouts) — normally the template's One Content
// binding (see ChromeReferenceLayout). Either may be nil.
//
// hasTakeaway reserves a one-line takeaway band. A caller that has the
// takeaway text uses ResolveChromeFrameForTakeaway, which reserves the band
// the text needs.
func ResolveChromeFrame(layout, reference *types.LayoutMetadata, slideWidth, slideHeight int64, hasTakeaway, hasSource bool) ChromeFrame {
	lines := 0
	if hasTakeaway {
		lines = 1
	}
	return ResolveChromeFrameLines(layout, reference, slideWidth, slideHeight, lines, hasSource)
}

// carveArtFree narrows the content frame of a layout with art scattered over
// the page to the largest rectangle the art leaves free
// (go-slide-creator-hnp68).
func carveArtFree(frame *ChromeFrame, layout *types.LayoutMetadata, w, h int64) {
	if layout == nil || !layout.BusyBackground || len(layout.ArtRegions) == 0 {
		return
	}
	free, ok := artFreeContent(frame.Content, layout.ArtRegions, w, h)
	if !ok {
		return
	}
	if free.X != frame.Content.X || free.CX != frame.Content.CX {
		frame.SideDecorInset = true
	}
	frame.Content, frame.ArtFree = free, true
}

// ResolveChromeFrameForTakeaway is ResolveChromeFrame for a slide whose
// takeaway text is known: the band is reserved at the height the text needs
// at the layout's real band width — one line of 14pt bold, or two when it
// wraps (go-slide-creator-me53q; a one-line takeaway must not leave 17pt of
// empty band). An
// empty takeaway reserves no band. Preflight and generation both resolve the
// frame here, so they reserve the same band.
func ResolveChromeFrameForTakeaway(layout, reference *types.LayoutMetadata, slideWidth, slideHeight int64, takeaway string, hasSource bool) ChromeFrame {
	takeaway = patterns.FlattenTakeaway(takeaway)
	if takeaway == "" {
		return ResolveChromeFrameLines(layout, reference, slideWidth, slideHeight, 0, hasSource)
	}
	frame := ResolveChromeFrameLines(layout, reference, slideWidth, slideHeight, 1, hasSource)
	if TakeawayLinesAt(takeaway, FrameBodyFont(layout, reference), frame.Takeaway.CX, takeawayWrapSlack, takeawayFrameScale(slideWidth, slideHeight)) > 1 {
		return ResolveChromeFrameLines(layout, reference, slideWidth, slideHeight, patterns.TakeawayMaxLines, hasSource)
	}
	return frame
}

// ResolveChromeFrameForPlacedTakeaway is ResolveChromeFrameForTakeaway with
// the slide's takeaway_placement. "beside" keeps the exhibit on
// patterns.TakeawayBesideExhibitPct of the content width and hands the rest,
// less a gap, to the takeaway as a side panel in the height of the content
// (the generator sizes it to its text; TakeawayBeside is set, and no band is reserved). The frame is the band's
// when the placement is anything else, and also when the side panel cannot
// hold the text: it would be narrower than patterns.TakeawayBesideMinPanelPt,
// or its laid-out panel (LayoutBesidePanel) would be taller than the content
// area (go-slide-creator-7m8fu).
func ResolveChromeFrameForPlacedTakeaway(layout, reference *types.LayoutMetadata, slideWidth, slideHeight int64, takeaway, placement string, hasSource bool) ChromeFrame {
	if takeaway == "" || !strings.EqualFold(placement, patterns.TakeawayPlacementBeside) {
		return ResolveChromeFrameForTakeaway(layout, reference, slideWidth, slideHeight, takeaway, hasSource)
	}
	frame := ResolveChromeFrameLines(layout, reference, slideWidth, slideHeight, 0, hasSource)
	gap := int64(patterns.TakeawayBesideGapPt * types.EMUPerPoint)
	exhibit := frame.Content.CX * patterns.TakeawayBesideExhibitPct / 100
	panel := frame.Content.CX - exhibit - gap
	fits := frame.Fits && frame.Content.CY > 0 && panel >= int64(patterns.TakeawayBesideMinPanelPt*types.EMUPerPoint)
	if fits {
		k := takeawayFrameScale(slideWidth, slideHeight)
		fits = LayoutBesidePanel(takeaway, FrameBodyFont(layout, reference), panel, k).HeightEMU <= frame.Content.CY
	}
	if !fits {
		return ResolveChromeFrameForTakeaway(layout, reference, slideWidth, slideHeight, takeaway, hasSource)
	}
	frame.Takeaway = ChromeRect{X: frame.Content.X + exhibit + gap, Y: frame.Content.Y, CX: panel, CY: frame.Content.CY}
	frame.Content.CX = exhibit
	frame.TakeawayBeside = true
	return frame
}

// FrameBodyFont is the template body font a slide's takeaway is measured in:
// the layout's, else the reference layout's ("" when neither was parsed from
// a template).
func FrameBodyFont(layout, reference *types.LayoutMetadata) string {
	if layout != nil && layout.BodyFont != "" {
		return layout.BodyFont
	}
	if reference != nil {
		return reference.BodyFont
	}
	return ""
}

// chromeHorizontalSpan returns the left and right edges of the content column
// and the source they came from: the layout's own content area, a title-only
// layout's title column, or the reference layout, else the given fallback.
func chromeHorizontalSpan(layout, reference *types.LayoutMetadata, w, h, left, right int64, basis string) (int64, int64, string) {
	if l, r, ok := contentSpan(layout, w); ok {
		left, right, basis = l, r, ChromeBasisLayout
	} else if l, r, ok := titleColumnSpan(layout, w, h); ok {
		// A title-only layout's grid content spans the title column
		// (titleOnlyContentZone); the takeaway / source bands share that
		// left edge instead of the One Content layout's body edge, which
		// sat 45px right of every pattern on one template (go-slide-creator-svrpx).
		left, right, basis = l, r, ChromeBasisLayoutTitle
	} else if l, r, ok := contentSpan(reference, w); ok {
		left, right, basis = l, r, ChromeBasisReferenceLayout
	}
	return left, right, basis
}

// sideTitleGapEMU is the clearance between a side-column title and the content, 0.2in.
const sideTitleGapEMU int64 = 182880

// reserveSideTitle narrows the column by a side-column title's box. A
// side-column title reserves its column horizontally (the body column never
// overlaps it); a bottom-band title is reserved below the content
// (go-slide-creator-73zsf).
func reserveSideTitle(titleBox types.BoundingBox, titleEdge TitleEdge, gap, left, right int64) (int64, int64) {
	switch titleEdge {
	case TitleEdgeLeft:
		// The column the headline fills is 0.2in from the content: the
		// frame's band gap (0.7% of the height) is for bands, and left a rail
		// template's content 38pt off its headline (go-slide-creator-40rym).
		gap = min(gap, sideTitleGapEMU)
		if l := titleBox.X + titleBox.Width + gap; l > left && l < right {
			left = l
		}
	case TitleEdgeRight:
		if r := titleBox.X - gap; r < right && r > left {
			right = r
		}
	}
	return left, right
}

// ResolveChromeFrameLines is ResolveChromeFrame with the takeaway band given
// as a line count: 0 reserves none, 1 the one-line band, 2 or more the
// two-line band.
func ResolveChromeFrameLines(layout, reference *types.LayoutMetadata, slideWidth, slideHeight int64, takeawayLines int, hasSource bool) ChromeFrame {
	// Where a decorative band splits the page, the takeaway and source stay
	// with the exhibit above it rather than alone under the artwork
	// (go-slide-creator-qcxei); a page too short for that keeps them below.
	if takeawayLines > 0 || hasSource {
		if frame := resolveChromeFrame(layout, reference, slideWidth, slideHeight, takeawayLines, hasSource, true); frame.Fits {
			return frame
		}
	}
	return resolveChromeFrame(layout, reference, slideWidth, slideHeight, takeawayLines, hasSource, false)
}

// resolveChromeFrame is ResolveChromeFrameLines; aboveBands puts the
// takeaway and source above a tiled band in the lower half of the page.
func resolveChromeFrame(layout, reference *types.LayoutMetadata, slideWidth, slideHeight int64, takeawayLines int, hasSource, aboveBands bool) ChromeFrame {
	hasTakeaway := takeawayLines > 0
	w, h := slideWidth, slideHeight
	if w <= 0 {
		w = chromeDefaultSlideWidth
	}
	if h <= 0 {
		h = chromeDefaultSlideHeight
	}
	marginX := w * 375 / 10000
	edgeMargin := h * 290 / 10000
	gap := h * 70 / 10000
	sourceH := max(h*292/10000, 160000)
	takeawayH := takeawayBandHeightEMUAt(takeawayLines, h, takeawayFrameScale(w, h))

	frame := ChromeFrame{Canvas: ChromeRect{CX: w, CY: h}, Basis: ChromeBasisSlideFallback}

	left, right := marginX, w-marginX
	left, right, frame.Basis = chromeHorizontalSpan(layout, reference, w, h, left, right, frame.Basis)

	top := edgeMargin
	if tb, ok := titleBottom(layout, w, h); ok {
		top = tb + gap
	}
	titleBox, titleEdge, hasTitle := LayoutTitle(layout, w, h)
	if hasTitle {
		left, right = reserveSideTitle(titleBox, titleEdge, gap, left, right)
	}

	footerLayout := layout
	if footerLayout == nil || len(footerLayout.FooterRegions) == 0 {
		// Only borrow the reference layout's footers when the slide's layout
		// is unknown; a known layout without footers genuinely has none.
		if layout == nil {
			footerLayout = reference
		}
	}
	var bottom int64
	frame.BackgroundArtTop = backgroundArtTop(footerLayout, h)
	if ft, ok := FooterTop(footerLayout, h); ok {
		frame.FooterTop, frame.HasFooter = ft, true
		bottom = ft - gap
	} else {
		// No footer slot anywhere in the template: deck chrome (date,
		// confidentiality, page number) is still drawn at the generator's
		// default footer position, one text line above the edge margin. The
		// bands stop above it, not on it (go-slide-creator-oxf9v).
		frame.FooterTop = DefaultFooterTop(h)
		bottom = frame.FooterTop
	}

	if hasTitle && titleEdge == TitleEdgeBottom {
		bottom = min(bottom, titleBox.Y-gap)
	}
	top, bottom = reserveDisclosureChromeBand(layout, h, gap, top, bottom)
	if aboveBands {
		decor := layout
		if decor == nil {
			decor = reference
		}
		_, bottom = ClearTiledBands(decor, top, bottom, w, h)
	}
	// The takeaway band keeps at least 12pt to the source line / footer below
	// it and 16pt of air above it (go-slide-creator-7b5o6); the 0.7%-of-height
	// gap left it ~4pt from the footer and touching it on some templates.
	takeawayGapBelow := max(gap, takeawayGapBelowEMU)
	takeawayGapAbove := max(gap, takeawayGapAboveEMU)
	y := bottom
	if hasSource {
		y -= sourceH
		frame.Source = ChromeRect{X: left, Y: y, CX: right - left, CY: sourceH}
		// The source zone is a footnote, not part of the takeaway: keep at
		// least 12pt between the attribution and whatever sits above it (the
		// takeaway band or the content), so the two never read as one block
		// (go-slide-creator-cuszt).
		y -= max(gap, sourceBandClearance)
	}
	if hasTakeaway {
		// bottom already sits one gap above the footer, and a source band
		// is followed by one gap; top that up to the takeaway's 12pt.
		y -= takeawayGapBelow - gap
		y -= takeawayH
		frame.Takeaway = ChromeRect{X: left, Y: y, CX: right - left, CY: takeawayH}
		y -= takeawayGapAbove
	}
	// Tall, filled master/layout artwork at a side of the body column is
	// reserved as chrome. Narrow rules and large background panels do not
	// consume a whole column. The same horizontal reservation applies to the
	// content and to both optional bands.
	decorLayout := layout
	if decorLayout == nil {
		decorLayout = reference
	}
	top, y = ClearTiledBands(decorLayout, top, y, w, h)
	bareLeft, bareRight := left, right
	left, right = excludeSideDecor(decorLayout, left, right, top, y, w, h)
	left, right, top = excludeCornerArtFor(layout, reference, decorLayout, left, right, top, y, w, h)
	top = excludeSheetTop(decorLayout, top, y, w, h)
	frame.SideDecorInset = left != bareLeft || right != bareRight
	// A rail title's column is where the content starts: the template's outer
	// margin does not push it further (go-slide-creator-40rym).
	railTitle := hasTitle && titleEdge == TitleEdgeLeft && !frame.SideDecorInset
	left, right = clampToGridMargin(layout, reference, w, left, right, railTitle)
	if hasTakeaway {
		frame.Takeaway.X, frame.Takeaway.CX = left, right-left
	}
	if hasSource {
		frame.Source.X, frame.Source.CX = left, right-left
	}
	if y < top {
		frame.Content = ChromeRect{X: left, Y: top, CX: right - left, CY: 0}
	} else {
		frame.Content = ChromeRect{X: left, Y: top, CX: right - left, CY: y - top}
	}
	carveArtFree(&frame, decorLayout, w, h)
	frame.TitleArt = titleArtMarks(decorLayout, w, h)
	if hasSource {
		frame.Source = clearBandOfMarks(frame.Source, frame.TitleArt, w*8/1000)
	}
	frame.Fits = true
	if hasTakeaway || hasSource {
		// The band stack must never climb into the title. When the layout
		// carries its own content placeholders, the reservation must also
		// leave a usable content area; title-only / blank layouts have no
		// placeholder content to protect.
		frame.Fits = y >= top
		if frame.Basis == ChromeBasisLayout {
			frame.Fits = frame.Fits && frame.Content.CY*100 >= h*minChromeContentRatio
		}
	}
	return frame
}

// clampToGridMargin applies a template grid's margin_pct (go-slide-creator-5ms8c):
// it narrows the content column — and with it placeholder charts, tables and
// bodies clamped to the frame, and the takeaway / source bands — to the declared
// outer margin. It never widens the column over template artwork, and skips a
// column that starts beside a rail title (skip).
func clampToGridMargin(layout, reference *types.LayoutMetadata, w, left, right int64, skip bool) (int64, int64) {
	grid := frameTemplateGrid(layout, reference)
	if skip || grid == nil || grid.MarginPct <= 0 {
		return left, right
	}
	margin := int64(grid.MarginPct / 100 * float64(w))
	if l, r := max(left, margin), min(right, w-margin); r > l {
		return l, r
	}
	return left, right
}

func reserveDisclosureChromeBand(layout *types.LayoutMetadata, slideHeight, gap, top, bottom int64) (int64, int64) {
	if layout == nil {
		return top, bottom
	}
	for _, ph := range layout.Placeholders {
		if !IsDisclosurePlaceholder(ph) {
			continue
		}
		if ph.Bounds.Y < slideHeight/2 {
			top = max(top, ph.Bounds.Y+ph.Bounds.Height+gap)
		} else {
			bottom = min(bottom, ph.Bounds.Y-gap)
		}
	}
	return top, bottom
}

// minSideFrameWidthPct is the narrowest content column, as a percentage of the
// slide width, that side artwork may leave.
const minSideFrameWidthPct = 35

func excludeSideDecor(layout *types.LayoutMetadata, left, right, top, bottom, slideWidth, slideHeight int64) (int64, int64) {
	if layout == nil || bottom <= top {
		return left, right
	}
	padding := min(slideWidth, slideHeight) * 26 / 1000 // about 0.2 in on 16:9
	origLeft, origRight := left, right
	for _, decor := range layout.DecorRegions {
		if decor.Width <= 0 || decor.Height <= 0 {
			continue // no-fill/invalid
		}
		if decor.Width*5 >= slideWidth*2 && !isSidePanel(layout, decor, slideWidth) {
			continue // broad background panel
		}
		overlap := min(bottom, decor.Y+decor.Height) - max(top, decor.Y)
		if overlap*2 < bottom-top {
			continue // a short title/footer accent is not a side exclusion
		}
		end := decor.X + decor.Width
		// Art that would leave the content column under minSideFrameWidthPct of
		// the slide is a backdrop the layouts draw on, not a side to keep clear
		// (a picture over most of the slide on a Title Only layout whose
		// siblings put their body on it: go-slide-creator-ktwr9).
		minWidth := slideWidth * minSideFrameWidthPct / 100
		if decor.X <= left && end > left && end+padding < right && right-(end+padding) >= minWidth {
			left = end + padding
		} else if decor.X < right && end >= right && decor.X-padding > left && decor.X-padding-left >= minWidth {
			right = decor.X - padding
		}
	}
	if left != origLeft || right != origRight {
		// Art that overlapped the body column already moved it clear.
		return left, right
	}
	return excludeEdgeArt(layout, left, right, top, bottom, slideWidth, padding)
}

// isSidePanel reports whether a decor region at least 40% of the slide wide
// is a panel covering one side of the slide (a half-slide photo, a colour
// block) rather than a background: it is flush with one edge, leaves the other
// side of the slide free, and no title, body, content, picture, chart or table
// placeholder sits a quarter or more on it (the layout was designed to draw on
// it: a card or watermark behind the text) (go-slide-creator-nxv5l).
func isSidePanel(layout *types.LayoutMetadata, decor types.DecorRegion, slideWidth int64) bool {
	if decor.Width*100 >= slideWidth*85 {
		return false
	}
	edge := slideWidth / 20
	flushLeft := decor.X <= edge
	flushRight := decor.X+decor.Width >= slideWidth-edge
	if flushLeft == flushRight {
		return false
	}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		switch ph.Type {
		case types.PlaceholderTitle, types.PlaceholderSubtitle, types.PlaceholderBody, types.PlaceholderContent,
			types.PlaceholderImage, types.PlaceholderChart, types.PlaceholderTable:
		default:
			continue
		}
		b := ph.Bounds
		if b.Width <= 0 || b.Height <= 0 {
			continue
		}
		ox := min(b.X+b.Width, decor.X+decor.Width) - max(b.X, decor.X)
		oy := min(b.Y+b.Height, decor.Y+decor.Height) - max(b.Y, decor.Y)
		if ox > 0 && oy > 0 && ox*oy*4 >= b.Width*b.Height {
			return false
		}
	}
	return true
}

// excludeCornerArtFor applies excludeCornerArt to decorLayout's artwork. A
// slide whose layout is not known yet is framed on the reference layout: its
// corner art is judged against the area under the reference's title, where the
// generated slide's content sits, not against the bare page top.
func excludeCornerArtFor(layout, reference, decorLayout *types.LayoutMetadata, left, right, top, bottom, w, h int64) (int64, int64, int64) {
	cornerTop := top
	if layout == nil && reference != nil {
		if tb, ok := titleBottom(reference, w, h); ok {
			cornerTop = max(top, tb+h*70/10000)
		}
	}
	l, r, t := excludeCornerArt(decorLayout, left, right, cornerTop, bottom, w, h)
	if t == cornerTop {
		t = top
	}
	return l, r, t
}

// excludeCornerArt clears a logo-sized block of artwork (up to a quarter of the
// slide wide and 30% tall) that sits in a corner of the
// content area (a school logo, bottom right): too short to be side art, yet
// drawn text under it is covered. Of the cuts that clear it, it takes the one
// that gives up the least area: a column cut past art in the left or right
// half (full height kept, which a 5.6in page cannot spare), or a top cut under
// art that hangs into the top of the area. The column keeps minSideFrameWidthPct
// of the slide and the area keeps 60% of its height (go-slide-creator-9sqbc).
func excludeCornerArt(layout *types.LayoutMetadata, left, right, top, bottom, slideWidth, slideHeight int64) (int64, int64, int64) {
	if layout == nil || bottom <= top {
		return left, right, top
	}
	gap := min(slideWidth, slideHeight) * 26 / 1000
	minWidth := slideWidth * minSideFrameWidthPct / 100
	_, tiled := tiledBands(layout.DecorRegions, slideWidth, slideHeight)
	for i, d := range layout.DecorRegions {
		// A speck, a rule, a broad panel or a tall side art are other rules';
		// a shape of a tiled band is ClearTiledBands'.
		if tiled[i] || d.Width*50 < slideWidth || d.Height*50 < slideHeight || d.Width*1000*d.Height < slideWidth*slideHeight ||
			d.Width*100 > slideWidth*25 || d.Height*10 > slideHeight*3 {
			continue
		}
		ox := min(right, d.X+d.Width) - max(left, d.X)
		oy := min(bottom, d.Y+d.Height) - max(top, d.Y)
		if ox < slideWidth/50 || oy < slideHeight/50 {
			continue
		}
		area := (right - left) * (bottom - top)
		bestLoss, newLeft, newRight, newTop := area, left, right, top
		mid := left + (right-left)/2
		if d.X >= mid && d.X-gap-left >= minWidth {
			if loss := (right - (d.X - gap)) * (bottom - top); loss < bestLoss {
				bestLoss, newLeft, newRight, newTop = loss, left, d.X-gap, top
			}
		} else if d.X+d.Width <= mid && right-(d.X+d.Width+gap) >= minWidth {
			if loss := (d.X + d.Width + gap - left) * (bottom - top); loss < bestLoss {
				bestLoss, newLeft, newRight, newTop = loss, d.X+d.Width+gap, right, top
			}
		}
		if t := d.Y + d.Height + gap; d.Y+d.Height/2 <= top+(bottom-top)/2 && bottom-t >= (bottom-top)*6/10 {
			if loss := (t - top) * (right - left); loss < bestLoss {
				newLeft, newRight, newTop = left, right, t
			}
		}
		left, right, top = newLeft, newRight, newTop
	}
	return left, right, top
}

// excludeEdgeArt clears decorative edge art that sits wholly inside a side
// margin — midnight-blue's full-height accent bar and stripe at the left edge.
// The body column already starts to the right of such art, so the straddle
// rule above never fires, yet the art eats most of the margin and crowds the
// title and content against it. The fix is geometric, not per template: the
// content keeps, measured from the art's inner edge, the margin the layout
// gives the undecorated side. Art on both sides leaves the column unchanged
// (there is no clean side to mirror), as does a clearance that would leave
// less than half the slide width for content (go-slide-creator-oa0ru).
func excludeEdgeArt(layout *types.LayoutMetadata, left, right, top, bottom, slideWidth, padding int64) (int64, int64) {
	var leftArtEnd, rightArtStart int64 = -1, -1
	for _, decor := range layout.DecorRegions {
		if decor.Width <= 0 || decor.Height <= 0 || decor.Width*5 >= slideWidth*2 {
			continue
		}
		overlap := min(bottom, decor.Y+decor.Height) - max(top, decor.Y)
		if overlap*2 < bottom-top {
			continue
		}
		end := decor.X + decor.Width
		switch {
		case end <= left && decor.X < slideWidth/2:
			leftArtEnd = max(leftArtEnd, end)
		case decor.X >= right && decor.X > slideWidth/2:
			if rightArtStart < 0 || decor.X < rightArtStart {
				rightArtStart = decor.X
			}
		}
	}
	if (leftArtEnd >= 0) == (rightArtStart >= 0) {
		return left, right
	}
	if leftArtEnd >= 0 {
		clearance := max(slideWidth-right, padding)
		if want := leftArtEnd + clearance; want > left && (right-want)*2 >= slideWidth {
			left = want
		}
		return left, right
	}
	clearance := max(left, padding)
	if want := rightArtStart - clearance; want < right && (want-left)*2 >= slideWidth {
		right = want
	}
	return left, right
}

// backgroundArtTop returns the top edge of the art a layout's background
// picture carries along the bottom of the slide (see backgroundArtRegion), or 0.
func backgroundArtTop(layout *types.LayoutMetadata, slideHeight int64) int64 {
	if layout == nil {
		return 0
	}
	var top int64
	for _, d := range layout.DecorRegions {
		if d.Source != "background" || d.Height <= 0 || d.Y < slideHeight*4/10 {
			continue
		}
		if top == 0 || d.Y < top {
			top = d.Y
		}
	}
	return top
}

// FooterTop returns the top edge of the visible footer chrome on layout: the
// minimum Y of its dt/ftr/sldNum regions that sit in the lower half of the
// slide and fully on the canvas (templates often park a hidden date field
// below the slide edge).
func FooterTop(layout *types.LayoutMetadata, slideHeight int64) (int64, bool) {
	if layout == nil {
		return 0, false
	}
	var top int64
	found := false
	take := func(y int64) {
		if !found || y < top {
			top, found = y, true
		}
	}
	for _, r := range layout.FooterRegions {
		if footerRegionIsBand(layout, r, slideHeight) {
			take(r.Y)
		}
	}
	// Filled artwork in the bottom fifth of the slide (a footer band, a logo
	// tab) is footer chrome as much as the placeholders on it: drawn content
	// stops above it (go-slide-creator-jw11a).
	for _, d := range layout.DecorRegions {
		if d.Width <= 0 || d.Height < slideHeight/50 || d.Y+d.Height > slideHeight+slideHeight/50 {
			continue
		}
		if d.Y < slideHeight*8/10 && !footerBlockArt(layout, d, slideHeight) {
			continue
		}
		// A mark standing in a full-height side rail (a wordmark at the foot of
		// the rail) is the rail's, not a footer under the content beside it
		// (go-slide-creator-40rym).
		if insideSideRail(layout, d, slideHeight) {
			continue
		}
		take(d.Y)
	}
	// A footer rule drawn above the footer placeholders (a hairline over the
	// date / footer / number row) is the footer's top edge: content that ends
	// on the placeholders' top crosses it.
	for _, r := range layout.RuleRegions {
		if r.Y < slideHeight*85/100 || r.Y >= slideHeight || r.Width < slideHeight || r.Height > r.Width/20 {
			continue
		}
		take(r.Y)
	}
	return top, found
}

// insideSideRail reports whether d lies wholly inside a full-height band of
// artwork at the left edge of the slide (a rail: at least 90% of the slide tall,
// at most half as wide as tall) that is not d itself.
func insideSideRail(layout *types.LayoutMetadata, d types.DecorRegion, slideHeight int64) bool {
	for _, r := range layout.DecorRegions {
		if r == d || r.Width <= 0 || r.X > 0 || r.Height*10 < slideHeight*9 || r.Y > slideHeight/20 || r.Width*2 > r.Height {
			continue
		}
		if d.X >= r.X && d.X+d.Width <= r.X+r.Width && d.Height < r.Height {
			return true
		}
	}
	return false
}

// footerRegionIsBand reports a dt/ftr/sldNum region that is a visible footer
// band: in the lower half, fully on the canvas, not a rotated side strip and
// not parked mid-page.
func footerRegionIsBand(layout *types.LayoutMetadata, r types.ChromeRegion, slideHeight int64) bool {
	if r.Height <= 0 || r.Y < slideHeight/2 || r.Y+r.Height > slideHeight {
		return false
	}
	// A footer rotated into a side strip is not a band under the content.
	if r.Width > 0 && r.Height > 2*r.Width {
		return false
	}
	return !footerParkedMidPage(layout, r, slideHeight)
}

// footerParkedMidPage reports a dt/ftr/sldNum region that is not a footer
// band: it leaves more than a third of the page under it, or the layout's own
// body, content, chart or table placeholder starts above it and runs a tenth
// of the page or more below it. Google Slides and Canva exports at 20 x 11.25 in keep the master's
// footer slots at their 10 x 7.5 in coordinates, mid-page, while titles and
// bodies use the real page (go-slide-creator-cdieo).
func footerParkedMidPage(layout *types.LayoutMetadata, r types.ChromeRegion, slideHeight int64) bool {
	if r.Y*3 < slideHeight*2 {
		return true
	}
	if r.Width <= 0 || r.Height <= 0 {
		return false
	}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderChart, types.PlaceholderTable:
		default:
			continue
		}
		b := ph.Bounds
		ox := min(b.X+b.Width, r.X+r.Width) - max(b.X, r.X)
		if ox > 0 && b.Y <= r.Y && b.Y+b.Height >= r.Y+r.Height+slideHeight/10 {
			return true
		}
	}
	return false
}

// footerBlockArt reports whether d, which starts above the bottom fifth, is a
// footer block: it starts in the lower 40% of the slide, runs to the bottom
// edge and no title, body, content, picture, chart or table placeholder sits a
// half or more on it (a block the layout draws its content on is a panel,
// not footer chrome). A picture background's baked-in footer art is one
// (go-slide-creator-ltp2r).
func footerBlockArt(layout *types.LayoutMetadata, d types.DecorRegion, slideHeight int64) bool {
	if d.Y < slideHeight*6/10 || d.Y+d.Height < slideHeight*98/100 {
		return false
	}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		switch ph.Type {
		case types.PlaceholderTitle, types.PlaceholderSubtitle, types.PlaceholderBody, types.PlaceholderContent,
			types.PlaceholderImage, types.PlaceholderChart, types.PlaceholderTable:
		default:
			continue
		}
		b := ph.Bounds
		if b.Width <= 0 || b.Height <= 0 {
			continue
		}
		ox := min(b.X+b.Width, d.X+d.Width) - max(b.X, d.X)
		oy := min(b.Y+b.Height, d.Y+d.Height) - max(b.Y, d.Y)
		if ox > 0 && oy > 0 && ox*oy*2 >= b.Width*b.Height {
			return false
		}
	}
	return true
}

// contentSpan returns the horizontal extent (left, right) of the layout's
// content-bearing placeholders: body, generic content, picture, chart, and
// table placeholders (section-number decorations excluded).
func contentSpan(layout *types.LayoutMetadata, slideWidth int64) (int64, int64, bool) {
	if layout == nil {
		return 0, 0, false
	}
	var left, right int64
	found := false
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if IsDisclosurePlaceholder(*ph) || ph.Role == types.PlaceholderRoleSectionNumber || ph.Bounds.Width <= 0 {
			continue
		}
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderImage,
			types.PlaceholderChart, types.PlaceholderTable:
		default:
			continue
		}
		l, r := ph.Bounds.X, ph.Bounds.X+ph.Bounds.Width
		if l < 0 {
			l = 0
		}
		if r > slideWidth {
			r = slideWidth
		}
		if !found || l < left {
			left = l
		}
		if !found || r > right {
			right = r
		}
		found = true
	}
	return left, right, found && right > left
}

// titleColumnSpan returns the horizontal span shape_grid content takes on a
// title-only layout: the title's left edge, and a right edge symmetric to it
// (or the title's own right edge when that is further right) — the same rule
// as the generator's titleOnlyContentZone.
func titleColumnSpan(layout *types.LayoutMetadata, slideWidth, slideHeight int64) (int64, int64, bool) {
	if layout == nil {
		return 0, 0, false
	}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if ph.Type != types.PlaceholderTitle || ph.Bounds.Width <= 0 || LayoutTitleEdge(layout, ph.Bounds, slideWidth, slideHeight) != TitleEdgeTop {
			continue
		}
		left := max(ph.Bounds.X, 0)
		right := LayoutTitleColumnRight(layout, left, ph.Bounds.X+ph.Bounds.Width, slideWidth)
		left, right = WidenTitleSpan(layout, left, right)
		return left, right, right > left
	}
	return 0, 0, false
}

// TitleColumnRight is the right edge drawn content takes under a top title
// column whose left edge is left and whose right edge is titleRight: the
// mirror of the left margin, or the title's own right edge when that is
// further right. A title that runs to within half the left margin of the
// slide edge is the template's own geometry slip (a designer's wide title box
// on a layout whose artwork keeps the margin): drawn rows and panels end at
// the mirrored margin, not at the slide edge (go-slide-creator-7hg4o).
func TitleColumnRight(left, titleRight, slideWidth int64) int64 {
	mirror := slideWidth - left
	right := max(mirror, titleRight)
	if left > 0 && slideWidth-titleRight < left/2 {
		right = mirror
	}
	return min(right, slideWidth)
}

// TitleEdge is where a layout's title placeholder sits relative to the body:
// a band across the top (the common case), a band along the bottom, or a
// column at the left or right side (go-slide-creator-73zsf).
type TitleEdge int

const (
	TitleEdgeTop TitleEdge = iota
	TitleEdgeBottom
	TitleEdgeLeft
	TitleEdgeRight
)

// ClassifyTitle classifies a title placeholder by its bounds. A title at
// least half the slide tall and at most 60% as wide is a side column (left
// or right of the slide centre); otherwise one starting in the lower half is
// a bottom band, and everything else a top band.
func ClassifyTitle(b types.BoundingBox, slideWidth, slideHeight int64) TitleEdge {
	if b.Height*2 >= slideHeight && b.Width*100 <= slideWidth*60 {
		if b.X+b.Width/2 < slideWidth/2 {
			return TitleEdgeLeft
		}
		return TitleEdgeRight
	}
	if b.Y >= slideHeight/2 {
		return TitleEdgeBottom
	}
	return TitleEdgeTop
}

// LayoutTitleEdge is ClassifyTitle for a placeholder of layout: a title the
// box alone calls a top band is a side title when the layout's body column
// lies beside it (AnnotateTitleBeside).
func LayoutTitleEdge(layout *types.LayoutMetadata, b types.BoundingBox, slideWidth, slideHeight int64) TitleEdge {
	edge := ClassifyTitle(b, slideWidth, slideHeight)
	if edge == TitleEdgeTop && layout != nil {
		switch layout.TitleBeside {
		case -1:
			return TitleEdgeLeft
		case 1:
			return TitleEdgeRight
		}
	}
	return edge
}

// AnnotateTitleBeside records on every layout whose title the box alone calls
// a top band, but which lies wholly left (or right) of the body column with
// vertical overlap, that its title is a side title. The body column is the
// layout's own widest content slot, else the template's One Content layout's.
// A title block at the left with the body beside it is a side title whatever
// its height: the classifier looked at the title box alone and drew content in
// the strip under it (go-slide-creator-95zdz).
func AnnotateTitleBeside(layouts []types.LayoutMetadata, slideWidth, slideHeight int64) {
	if slideWidth <= 0 || slideHeight <= 0 {
		return
	}
	refBody, refOK := contentColumn(ChromeReferenceLayout(layouts), slideWidth, slideHeight)
	for i := range layouts {
		l := &layouts[i]
		l.TitleBeside = 0
		l.TitleColumnCap = 0
		if refOK {
			l.TitleColumnCap = titleColumnCap(l, refBody, slideWidth)
		}
		var title *types.BoundingBox
		for j := range l.Placeholders {
			ph := &l.Placeholders[j]
			if ph.Type == types.PlaceholderTitle && ph.Bounds.Width > 0 && ph.Bounds.Height > 0 {
				title = &ph.Bounds
				break
			}
		}
		if title == nil || ClassifyTitle(*title, slideWidth, slideHeight) != TitleEdgeTop || title.Width*100 > slideWidth*60 {
			continue
		}
		body, ok := contentColumn(l, slideWidth, slideHeight)
		if !ok {
			body, ok = refBody, refOK
		}
		if !ok {
			continue
		}
		overlap := min(title.Y+title.Height, body.Y+body.Height) - max(title.Y, body.Y)
		if overlap*2 < min(title.Height, body.Height) {
			continue
		}
		slack := slideWidth / 100
		switch {
		case title.X+title.Width <= body.X+slack && title.X+title.Width/2 < body.X:
			l.TitleBeside = -1
		case title.X >= body.X+body.Width-slack && title.X+title.Width/2 > body.X+body.Width:
			l.TitleBeside = 1
		}
	}
}

// titleColumnCap returns the title's right edge when the One Content body
// column starts at the title's left edge and ends at its right edge, and the
// mirrored left margin would run past both: the extra width is where the
// template keeps artwork (go-slide-creator-mjyw4). Zero otherwise.
func titleColumnCap(l *types.LayoutMetadata, body types.BoundingBox, slideWidth int64) int64 {
	for j := range l.Placeholders {
		ph := &l.Placeholders[j]
		if ph.Type != types.PlaceholderTitle || ph.Bounds.Width <= 0 {
			continue
		}
		left, right := max(ph.Bounds.X, 0), ph.Bounds.X+ph.Bounds.Width
		slack := slideWidth / 100
		sameEdges := abs64(body.X-left) <= slack && abs64(body.X+body.Width-right) <= slack
		// A margin asymmetry under 5% of the slide is a designer's rounding
		// (seen in a business template), not a column of artwork.
		if !sameEdges || left <= 0 || TitleColumnRight(left, right, slideWidth) <= right+slideWidth*5/100 {
			return 0
		}
		return right
	}
	return 0
}

func abs64(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// LayoutTitleColumnRight is TitleColumnRight for a placeholder of layout: the
// right edge stops at the layout's TitleColumnCap when it has one.
func LayoutTitleColumnRight(layout *types.LayoutMetadata, left, titleRight, slideWidth int64) int64 {
	right := TitleColumnRight(left, titleRight, slideWidth)
	if layout != nil && layout.TitleColumnCap > 0 && layout.TitleColumnCap < right {
		right = layout.TitleColumnCap
	}
	return right
}

// contentColumn returns the bounds of the layout's largest body, content,
// chart or table placeholder that is at least a quarter of the slide wide and
// a third of its height, or false.
func contentColumn(layout *types.LayoutMetadata, slideWidth, slideHeight int64) (types.BoundingBox, bool) {
	if layout == nil {
		return types.BoundingBox{}, false
	}
	var best types.BoundingBox
	found := false
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if IsDisclosurePlaceholder(*ph) || ph.Role == types.PlaceholderRoleSectionNumber {
			continue
		}
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderChart, types.PlaceholderTable:
		default:
			continue
		}
		b := ph.Bounds
		if b.Width*4 < slideWidth || b.Height*3 < slideHeight {
			continue
		}
		if !found || b.Width*b.Height > best.Width*best.Height {
			best, found = b, true
		}
	}
	return best, found
}

// LayoutTitle returns the bounds and edge of the layout's first title
// placeholder with a usable box.
func LayoutTitle(layout *types.LayoutMetadata, slideWidth, slideHeight int64) (types.BoundingBox, TitleEdge, bool) {
	if layout == nil {
		return types.BoundingBox{}, TitleEdgeTop, false
	}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if ph.Type == types.PlaceholderTitle && ph.Bounds.Height > 0 && ph.Bounds.Width > 0 {
			return ph.Bounds, LayoutTitleEdge(layout, ph.Bounds, slideWidth, slideHeight), true
		}
	}
	return types.BoundingBox{}, TitleEdgeTop, false
}

// titleBottom returns the bottom edge of the layout's title placeholder when
// the title is a band across the top of the slide.
func titleBottom(layout *types.LayoutMetadata, slideWidth, slideHeight int64) (int64, bool) {
	if layout == nil {
		return 0, false
	}
	for i := range layout.Placeholders {
		ph := &layout.Placeholders[i]
		if ph.Type == types.PlaceholderTitle && ph.Bounds.Height > 0 && LayoutTitleEdge(layout, ph.Bounds, slideWidth, slideHeight) == TitleEdgeTop {
			return ph.Bounds.Y + ph.Bounds.Height, true
		}
	}
	return 0, false
}

// ChromeReferenceLayout returns the template's One Content layout — the
// reference geometry for chrome on layouts that carry no body placeholder.
// Selection mirrors BuildProfile's role binding: highest canonical confidence,
// ties broken by LayoutBindingLess. Returns nil when the template has none.
func ChromeReferenceLayout(layouts []types.LayoutMetadata) *types.LayoutMetadata {
	var candidates []int
	for i := range layouts {
		if EffectiveCanonicalType(&layouts[i]) == types.CanonicalLayoutOneContent {
			candidates = append(candidates, i)
		}
	}
	if len(candidates) == 0 {
		return nil
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := &layouts[candidates[i]], &layouts[candidates[j]]
		return LayoutBindingLess(a, b)
	})
	return &layouts[candidates[0]]
}

// LayoutBindingLess orders layouts competing for one canonical role: highest
// canonical confidence, then a title above the body slots (a title-at-bottom
// variant would skew the chrome frame), then the fewest content slots (plain
// One Content beats Content Photo 3), then the lowest layout number, so
// slideLayout2 precedes slideLayout10. BuildProfile and ChromeReferenceLayout
// share it so preflight and rendering bind the same layout.
func LayoutBindingLess(a, b *types.LayoutMetadata) bool {
	if a.CanonicalConfidence != b.CanonicalConfidence {
		return a.CanonicalConfidence > b.CanonicalConfidence
	}
	if ta, tb := titleAboveBody(a), titleAboveBody(b); ta != tb {
		return ta
	}
	if sa, sb := contentSlotCount(a), contentSlotCount(b); sa != sb {
		return sa < sb
	}
	na, nb := layoutFileNumber(a.ID), layoutFileNumber(b.ID)
	if na >= 0 && nb >= 0 && na != nb {
		return na < nb
	}
	return a.ID < b.ID
}

// layoutFileNumber returns N of a slideLayoutN ID, or -1.
func layoutFileNumber(id string) int {
	rest, ok := strings.CutPrefix(id, "slideLayout")
	if !ok {
		return -1
	}
	n, err := strconv.Atoi(rest)
	if err != nil {
		return -1
	}
	return n
}

// contentSlotCount counts placeholders beyond the title and footer chrome.
func contentSlotCount(l *types.LayoutMetadata) int {
	n := 0
	for _, ph := range l.Placeholders {
		switch ph.Type {
		case types.PlaceholderTitle, types.PlaceholderOther:
		default:
			n++
		}
	}
	return n
}

// titleAboveBody reports whether no body-like placeholder starts above the
// title. A layout without a title or a body counts as true.
func titleAboveBody(l *types.LayoutMetadata) bool {
	titleY, haveTitle := int64(0), false
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderTitle && ph.Bounds.Height > 0 {
			titleY, haveTitle = ph.Bounds.Y, true
			break
		}
	}
	if !haveTitle {
		return true
	}
	for _, ph := range l.Placeholders {
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent:
			if ph.Bounds.Height > 0 && ph.Bounds.Y < titleY {
				return false
			}
		}
	}
	return true
}

// FindLayout returns the layout with the given ID, or nil.
func FindLayout(layouts []types.LayoutMetadata, id string) *types.LayoutMetadata {
	for i := range layouts {
		if layouts[i].ID == id {
			return &layouts[i]
		}
	}
	return nil
}

// frameTemplateGrid returns the template grid carried by the slide's layout,
// else by the reference layout (ParseLayouts attaches it to every layout).
func frameTemplateGrid(layout, reference *types.LayoutMetadata) *types.TemplateGrid {
	if layout != nil && layout.TemplateGrid != nil {
		return layout.TemplateGrid
	}
	if reference != nil {
		return reference.TemplateGrid
	}
	return nil
}

// defaultFooterTextClearEMU is the height of one line of default-position
// footer chrome (10.5pt text in its box) that the bands keep clear on a
// template with no footer slot.
const defaultFooterTextClearEMU int64 = 228600

// defaultFooterMarginEMU is the gap the generator leaves under its own footer
// chrome on a template with no footer slot: 5.5 mm, absolute (not a share of
// the slide height), as internal/generator/footer.go draws it.
const defaultFooterMarginEMU int64 = 198000

// DefaultFooterTop is the top of the footer text line the generator draws on a
// template with no footer slot anywhere. Content stops above it: measured as a
// share of the slide height, the margin ended 0.05in too low on a 10 x 5.63in
// slide and a last row sat on the page number.
func DefaultFooterTop(slideHeight int64) int64 {
	return slideHeight - defaultFooterMarginEMU - defaultFooterTextClearEMU
}

// AnnotateBodySpan records on every layout the horizontal extent of the
// template's widest text-body column: the widest body or content placeholder
// on a layout with a top title and no image, chart or table slot (a plain
// text layout, not a photo variant or a divider). A title in a side rail does
// not count: its body column starts at the rail, left of where every title-above
// layout of the template sits, and would pull a title-only layout's grid out
// from under its own title (go-slide-creator-40rym). A layout without a body of
// its own reads it through WidenTitleSpan (go-slide-creator-nlm6u).
func AnnotateBodySpan(layouts []types.LayoutMetadata) {
	var left, right int64
	for i := range layouts {
		l := &layouts[i]
		var body, title *types.PlaceholderInfo
		blocked := false
		for j := range l.Placeholders {
			ph := &l.Placeholders[j]
			switch {
			case ph.Type == types.PlaceholderTitle && title == nil:
				title = ph
			case ph.Type == types.PlaceholderImage || ph.Type == types.PlaceholderChart || ph.Type == types.PlaceholderTable:
				blocked = true
			case (ph.Type == types.PlaceholderBody || ph.Type == types.PlaceholderContent) && !IsDisclosurePlaceholder(*ph) && ph.Role != types.PlaceholderRoleSectionNumber:
				if body == nil || ph.Bounds.Width > body.Bounds.Width {
					body = ph
				}
			}
		}
		if blocked || body == nil || title == nil || body.Bounds.Width <= 0 || EffectiveCanonicalType(l) != types.CanonicalLayoutOneContent {
			continue
		}
		if !layoutpkg.TitleAcrossTop(*l) {
			continue
		}
		if w := body.Bounds.Width; w > right-left {
			left, right = body.Bounds.X, body.Bounds.X+w
		}
	}
	for i := range layouts {
		layouts[i].BodySpanLeft, layouts[i].BodySpanRight = left, right
	}
}

// WidenTitleSpan returns the content span of a layout without a body: the
// title column [left, right], widened to the template's body column when the
// title is indented past it by more than a quarter inch (a logo or artwork
// beside the title) and the body column contains the title's right edge.
// Templates whose title and body share their margins are unchanged, and a title
// that starts on the body column but ends before it widens only to its right.
func WidenTitleSpan(layout *types.LayoutMetadata, left, right int64) (int64, int64) {
	const indent = 228600 // 0.25in
	bl, br := layout.BodySpanLeft, layout.BodySpanRight
	if br <= bl || right > br {
		return left, right
	}
	if left < bl+indent {
		// A title that starts on the body column's edge but stops short of
		// its right edge (a disc or logo beside the title's end) leaves the
		// body column's right edge to the content: the gap is the title's
		// room, not the content's (go-slide-creator-40rym).
		if left >= bl && right < br {
			return left, br
		}
		return left, right
	}
	return bl, br
}
