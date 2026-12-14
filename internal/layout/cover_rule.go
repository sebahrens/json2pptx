package layout

import (
	"math"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The cover rule (go-slide-creator-qoirm, owner decision 2026-12-14).
//
// A cover stays on the template's primary title layout. It moves to another
// title layout only when all three hold:
//
//	(a) the primary title layout is bare: no artwork beyond a logo;
//	(b) the alternative is a title-type layout with the same title and subtitle
//	    placeholders and nothing else to fill;
//	(c) the slide's own title, subtitle and byline are measured to fit inside the
//	    alternative's free area: no overflow at the layout's own sizes, and the
//	    byline clear of the artwork ink.
//
// Section dividers and closings are not bound by artwork at all.

// CoverText is the cover slide's own words, measured at binding time.
type CoverText struct {
	Title    string
	Subtitle string
	Byline   string
}

// nonSolidGroundArt is the artwork credited to a layout whose page is a
// measured gradient or picture that the share of its shapes does not show.
const nonSolidGroundArt = 0.6

// layoutArtwork is how much visible template artwork a layout carries, 0..1:
// the share its pictures and graphic blocks cover, or nonSolidGroundArt for a
// gradient or picture page. It is 0 when the page is unreadable: a non-solid
// ground whose tones could not be measured, with no artwork to judge.
func layoutArtwork(layout types.LayoutMetadata) float64 {
	art := math.Min(layout.ArtShare, 1)
	if layout.BackgroundUnknown && len(layout.BackgroundBands) == 0 && art == 0 {
		return 0
	}
	if len(layout.BackgroundBands) > 0 {
		art = math.Max(art, nonSolidGroundArt)
	}
	return art
}

// CoverLayoutID is the layout a cover binds to: current (the layout the cover
// resolved to) unless current is the template's bare primary title layout and
// an artwork-bearing title layout holds the cover's own text. Any other current
// layout, an explicit choice included, is returned unchanged.
func CoverLayoutID(current string, layouts []types.LayoutMetadata, text CoverText) string {
	primaryID, ok := ResolveCanonicalLayoutID("title", layouts)
	if !ok || primaryID != current {
		return current
	}
	var primary *types.LayoutMetadata
	for i := range layouts {
		if layouts[i].ID == primaryID {
			primary = &layouts[i]
		}
	}
	if primary == nil || !bareCoverLayout(*primary) {
		return current
	}
	for _, alt := range coverAlternatives(*primary, layouts) {
		if coverTextFits(alt, text) {
			return alt.ID
		}
	}
	return current
}

// bareCoverLayout is rule (a): the layout paints nothing beyond a logo and its
// page is a plain colour whose reading is known.
func bareCoverLayout(l types.LayoutMetadata) bool {
	return layoutArtwork(l) == 0 && !l.BackgroundUnknown
}

// coverAlternatives are the title-type layouts rule (b) allows, most artwork
// first, then lowest layout number.
func coverAlternatives(primary types.LayoutMetadata, layouts []types.LayoutMetadata) []types.LayoutMetadata {
	var out []types.LayoutMetadata
	for _, l := range layouts {
		if l.ID != primary.ID && l.AutoSelectable() && isTitleSlideLayout(l) &&
			layoutArtwork(l) > 0 && coverSlots(l) == coverSlots(primary) {
			out = append(out, l)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if ai, aj := layoutArtwork(out[i]), layoutArtwork(out[j]); ai != aj {
			return ai > aj
		}
		return layoutNumberLess(out[i].ID, out[j].ID)
	})
	return out
}

// coverSlots names the placeholders a cover fills: a title, and a subtitle when
// there is one. Date, footer and slide-number placeholders are chrome. A layout
// with any other placeholder (a picture, a body) has something else to fill.
func coverSlots(l types.LayoutMetadata) string {
	var title, sub, other int
	for _, ph := range l.Placeholders {
		switch ph.Type {
		case types.PlaceholderTitle:
			title++
		case types.PlaceholderSubtitle:
			sub++
		case types.PlaceholderOther:
		default:
			other++
		}
	}
	if title != 1 || sub > 1 || other > 0 {
		return "unfit"
	}
	return map[bool]string{true: "title+subtitle", false: "title"}[sub == 1]
}

// coverBylineSizeHPt is the byline's size in hundredths of a point and
// coverBylineGapPt the air between the subtitle's box and the byline.
const (
	coverBylineSizeHPt = 1600
	coverBylineGapPt   = 10.0
	coverInkTolerance  = 12700
)

// coverTextFits is rule (c): see coverMisfit.
func coverTextFits(l types.LayoutMetadata, text CoverText) bool {
	return coverMisfit(l, text) == ""
}

// CoverMisfit says why the slide's own title, subtitle and byline do not fit the
// free area of the layout with the given id, or "" when they do.
func CoverMisfit(layoutID string, layouts []types.LayoutMetadata, text CoverText) string {
	for _, l := range layouts {
		if l.ID == layoutID {
			return coverMisfit(l, text)
		}
	}
	return "no such layout"
}

// coverMisfit measures the title and subtitle against their placeholders at the
// layout's own sizes, and the byline, stacked under the subtitle's box the way
// the generator places it, against the slide's bottom margin and the artwork ink.
func coverMisfit(l types.LayoutMetadata, text CoverText) string {
	if l.SlideWidth <= 0 || l.SlideHeight <= 0 {
		return "slide size unknown"
	}
	var title, sub *types.PlaceholderInfo
	for i := range l.Placeholders {
		switch l.Placeholders[i].Type {
		case types.PlaceholderTitle:
			title = &l.Placeholders[i]
		case types.PlaceholderSubtitle:
			sub = &l.Placeholders[i]
		}
	}
	if title == nil || !titleHoldsText(*title, text.Title) {
		return "title does not fit its box, even after the layout's autofit"
	}
	anchor := title
	if sub != nil {
		if !placeholderHoldsText(*sub, text.Subtitle) {
			return "subtitle does not fit its box at the layout's size"
		}
		anchor = sub
	} else if strings.TrimSpace(text.Subtitle) != "" {
		return "layout has no subtitle placeholder"
	}
	if !coverBylineClear(l, anchor, title, text.Byline) {
		return "byline does not fit below the subtitle clear of the artwork"
	}
	return ""
}

// titleHoldsText reports whether the title fits its box the way the generator
// sets it: at the layout's own size, or shrunk by the template's autofit down to
// the product's floor (textfit.DefaultMinFontScalePct). A title that still
// overflows there does not fit.
func titleHoldsText(ph types.PlaceholderInfo, text string) bool {
	if strings.TrimSpace(text) == "" {
		return true
	}
	if ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 {
		return false
	}
	if placeholderHoldsText(ph, text) {
		return true
	}
	res, err := textfit.Calculate(textfit.Params{
		WidthEMU: ph.Bounds.Width, HeightEMU: ph.Bounds.Height, FontSizeHPt: ph.FontSize,
		FontName: ph.FontFamily, Paragraphs: []string{text},
	})
	return err == nil && !res.Overflow
}

// placeholderHoldsText reports whether text fits the placeholder's box at its
// own font size, with no shrink. A placeholder whose size or box is unknown
// cannot be judged and does not hold it.
func placeholderHoldsText(ph types.PlaceholderInfo, text string) bool {
	if strings.TrimSpace(text) == "" {
		return true
	}
	if ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 {
		return false
	}
	m, err := textfit.MeasureStyledRuns(textfit.StyledMeasureParams{
		Runs: []textfit.StyledRun{{Text: text}}, FontName: ph.FontFamily, FontPt: float64(ph.FontSize) / 100,
		WidthEMU: ph.Bounds.Width, InsetsPt: [4]float64{7.2, 3.6, 7.2, 3.6},
	})
	return err == nil && m.RequiredEMU <= ph.Bounds.Height
}

// coverBylineClear places the byline under the lower of anchor's and the title's
// boxes, in the span of the wider of the two, and reports whether the line fits above
// the slide's bottom margin and touches no artwork ink it is not wholly on.
func coverBylineClear(l types.LayoutMetadata, anchor, title *types.PlaceholderInfo, byline string) bool {
	byline = strings.TrimSpace(byline)
	if byline == "" {
		return true
	}
	x, w := anchor.Bounds.X, anchor.Bounds.Width
	if title.Bounds.Width > w {
		x, w = title.Bounds.X, title.Bounds.Width
	}
	lines := 1
	if m, err := textfit.MeasureRun(byline, l.BodyFont, coverBylineSizeHPt/100, w-2*91440, 0); err == nil && m.Lines > 1 {
		lines = m.Lines
	}
	h := int64(lines)*coverBylineSizeHPt*127*12/10 + 2*45720
	// The line goes under whichever of the two boxes ends lower: a title set
	// below its subtitle is the last text of the cover.
	bottom := max(anchor.Bounds.Y+anchor.Bounds.Height, title.Bounds.Y+title.Bounds.Height)
	y := bottom + int64(coverBylineGapPt*types.EMUPerPoint)
	if y+h > l.SlideHeight-l.SlideHeight/20 {
		return false
	}
	for _, ink := range l.ArtInk {
		ox := min(x+w, ink.X+ink.Width) - max(x, ink.X)
		oy := min(y+h, ink.Y+ink.Height) - max(y, ink.Y)
		if ox <= coverInkTolerance || oy <= coverInkTolerance {
			continue
		}
		wholly := ink.X <= x && ink.Y <= y && ink.X+ink.Width >= x+w && ink.Y+ink.Height >= y+h
		if !wholly {
			return false
		}
	}
	return true
}
