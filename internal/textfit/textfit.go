// Package textfit calculates font scaling to fit text within PPTX placeholders.
//
// It uses tdewolff/canvas for font metrics to determine whether text overflows
// a placeholder's bounds, and returns OOXML-compatible fontScale and
// lnSpcReduction values for <a:normAutofit>.
package textfit

import (
	"errors"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen/fontcache"
	"github.com/tdewolff/canvas"
)

// ErrNoFontCache is returned when fontcache.Get returns nil for the requested
// font. This should never happen in production because the process fails fast
// at startup if the font subsystem is broken (fontcache.Verify).
var ErrNoFontCache = errors.New("textfit: font cache returned nil — font subsystem not initialised")

// FitResult contains the OOXML autofit parameters.
type FitResult struct {
	// FontScale is the font scale percentage in thousandths (e.g., 85000 = 85%).
	// 0 means no scaling needed (content fits at original size).
	FontScale int
	// LnSpcReduction is the line spacing reduction in thousandths (e.g., 20000 = 20%).
	// 0 means no reduction needed.
	LnSpcReduction int
	// Overflow is true if text still doesn't fit even at minimum settings.
	Overflow bool
	// LineSpacingRaised is true when a paragraph wraps at the fitted size and
	// Params.WrappedLineSpacing replaced a tighter LineSpacing for it. The
	// caller has to write that spacing; the inherited one is tighter.
	LineSpacingRaised bool
	// Readable is independent of geometric fit. A shape can fit while violating
	// the selected viewing-mode minimum.
	Readable        bool
	EffectiveHPt    int
	PolicyMinHPt    int
	FontSubstituted bool
}

// Params for Calculate.
type Params struct {
	// WidthEMU is the placeholder width in EMUs.
	WidthEMU int64
	// HeightEMU is the placeholder height in EMUs.
	HeightEMU int64
	// FontSizeHPt is the font size in hundredths of a point (e.g., 1800 = 18pt).
	// If 0, defaults to 2000 (20pt, matching typical slide master body level 1).
	FontSizeHPt int
	// FontName is the font family name (e.g., "Arial"). Falls back to "Arial".
	FontName string
	// Paragraphs is the list of text paragraphs to fit.
	Paragraphs []string
	// PlaceholderInsets measures a placeholder as the renderers draw it: the
	// OOXML default top and bottom insets (3.6pt, not 7.2pt) and no
	// space-before on the first paragraph. Left false, the legacy model that
	// title and pattern budgets are calibrated to is kept
	// (go-slide-creator-7hskf).
	PlaceholderInsets bool
	// InsetsEMU, with PlaceholderInsets, are the bodyPr insets the layout
	// declares (left, top, right, bottom; 0 is a real value): a subtitle box
	// drawn with tIns=bIns=0 holds a line the 3.6pt default would refuse
	// (go-slide-creator-29tf7). Nil keeps the OOXML defaults.
	InsetsEMU *[4]int64
	// LineSpacing is the line spacing multiplier (e.g., 1.2). Defaults to tokens.LineHeight (1.2).
	LineSpacing float64
	// ExtraSpacingPt is additional spacing per paragraph in points (e.g., spcBef + spcAft
	// from the slide master bodyStyle). Defaults to 0. Typical values: 8-12pt.
	// Used as uniform spacing when ExtraSpacingsPt is not set.
	ExtraSpacingPt float64
	// ExtraSpacingsPt is per-paragraph extra spacing in points. When set, overrides
	// ExtraSpacingPt for each corresponding paragraph. Paragraphs beyond the slice
	// length fall back to ExtraSpacingPt. This accounts for explicit spcBef on
	// bullet group headers and trailing body paragraphs.
	ExtraSpacingsPt []float64
	// LeftMarginsPt is per-paragraph additional left margin in points. Bullet
	// paragraphs inherit marL from the slide master bodyStyle (e.g., 30pt for
	// level 1 bullets) which reduces the available width for text wrapping.
	// Paragraphs beyond the slice length use 0 (no extra margin).
	LeftMarginsPt []float64
	// WrappedLineSpacing, when above LineSpacing, is the line spacing
	// multiplier a paragraph takes once it wraps to more than one line. A
	// mixed-case title whose layout declares 80% leading reads well on one
	// line, but on two or three the descenders of one line touch the
	// ascenders of the next (go-slide-creator-vxnfu). A one-line paragraph
	// keeps LineSpacing; the autofit line-spacing reduction applies to
	// whichever of the two a paragraph uses. Zero = no wrapped spacing.
	WrappedLineSpacing float64
	// MinFontScalePct overrides the minimum font scale percentage floor.
	// Default (0) uses the package constant (60%). Dense content like 10+ bullet
	// lists can set this lower (e.g., 45) to allow more text to fit before
	// overflow trimming kicks in.
	MinFontScalePct int
	ViewingMode     tokens.ViewingMode
	TextRole        tokens.TextRole
	// Bold measures with the bold face (inherited b="1"). Honoured by
	// MeasureHeight only.
	Bold bool
	// LetterSpacingPt is the inherited letter spacing (OOXML spc / 100) added
	// after every character, spaces included. Honoured by MeasureHeight only.
	LetterSpacingPt float64
}

const (
	// DefaultMinFontScalePct is the font scale floor Calculate uses when
	// Params.MinFontScalePct is zero.
	DefaultMinFontScalePct = minFontScalePct
	// minFontScalePct is the minimum font scale percentage (OOXML floor).
	// At 60%, a 24pt capped body font floors at ~14pt, keeping dense
	// bullet-group content readable on projected slides. Content that
	// still overflows at this floor is trimmed with "..." by
	// trimOverflowParagraphs rather than shrinking to illegible sizes.
	minFontScalePct = 60
	// AbsMinFontPt is the absolute minimum font size in points. No text
	// should ever render below this size regardless of the percentage-based
	// floor. This prevents illegible 6-8pt text on slides with smaller base
	// fonts or aggressive MinFontScalePct overrides.
	AbsMinFontPt = 10.0
	// maxLnSpcReductionPct is the maximum line spacing reduction percentage.
	maxLnSpcReductionPct = 20
	// fontScaleStep is the decrement step for font scale (percentage points).
	fontScaleStep = 5
	// defaultSideInsetPt and defaultVerticalInsetPt are the OOXML default
	// bodyPr insets (lIns/rIns 91440 EMU, tIns/bIns 45720 EMU) in points.
	defaultSideInsetPt     = 7.2
	defaultVerticalInsetPt = 3.6
	// ptToMM converts points to millimeters. canvas text bounds are reported
	// in millimetres, so available widths are converted with it; font faces
	// take their size in points (see newFace).
	ptToMM = 25.4 / 72.0
)

// shrinkFloorPct is the smallest font scale, in percent, the fit search tries.
func shrinkFloorPct(p Params, fontSizePt float64) int {
	minScale := minFontScalePct
	if p.MinFontScalePct > 0 {
		minScale = p.MinFontScalePct
	}
	// Enforce absolute minimum font size floor (10pt). If the percentage-based
	// floor would produce a font smaller than AbsMinFontPt, raise the floor.
	// The viewing-mode readability policy is deliberately NOT a shrink floor:
	// clamping here would trim or overflow content instead of reporting it.
	// Readability is reported separately via FitResult.Readable (and surfaced
	// as TEXT_BELOW_READABLE_MIN by callers, go-slide-creator-vbic).
	if absMinScalePct := int(math.Ceil(AbsMinFontPt / fontSizePt * 100)); absMinScalePct > minScale {
		minScale = absMinScalePct
	}
	// Clamp to valid range — can't scale above 100%
	return min(minScale, 100)
}

// Calculate determines the font scale and line spacing reduction needed to fit
// the given paragraphs within placeholder bounds.
//
// Returns ErrNoFontCache if the font cache cannot resolve any font for the
// requested family. This should never happen when fontcache.Verify passed at
// startup.
func Calculate(p Params) (FitResult, error) {
	if len(p.Paragraphs) == 0 || p.WidthEMU <= 0 || p.HeightEMU <= 0 {
		return FitResult{}, nil
	}

	// Apply defaults
	if p.FontSizeHPt <= 0 {
		p.FontSizeHPt = tokens.BodyDefaultHPt // matches typical slide master body level 1 (20pt)
	}
	if p.FontName == "" {
		p.FontName = "Arial"
	}
	if p.LineSpacing <= 0 {
		p.LineSpacing = tokens.LineHeight
	}

	// Convert placeholder bounds from EMU to points
	widthPt := float64(p.WidthEMU) / types.EMUPerPoint
	heightPt := float64(p.HeightEMU) / types.EMUPerPoint

	// OOXML default insets are 91440 EMU (7.2pt) left and right and 45720 EMU
	// (3.6pt) top and bottom; the legacy model takes 7.2pt on all four sides.
	// PlaceholderInsets uses the real ones, so a one-line box a designer drew
	// just over a line tall holds its line (go-slide-creator-7hskf).
	usableWidthPt := widthPt - 2*defaultSideInsetPt
	usableHeightPt := heightPt - 2*defaultSideInsetPt
	if p.PlaceholderInsets {
		usableHeightPt = heightPt - 2*defaultVerticalInsetPt
		if in := p.InsetsEMU; in != nil {
			usableWidthPt = widthPt - float64(in[0]+in[2])/types.EMUPerPoint
			usableHeightPt = heightPt - float64(in[1]+in[3])/types.EMUPerPoint
		}
	}
	if p.PlaceholderInsets && usableWidthPt > 0 && usableHeightPt <= 0 {
		// A box shorter than its own insets holds no line: it is reported as
		// text that does not fit, not left to the renderer's own shrink,
		// which draws it at about 2pt with no finding (go-slide-creator-wf9da).
		scale := minFontScalePct
		if p.MinFontScalePct > 0 {
			scale = p.MinFontScalePct
		}
		return FitResult{FontScale: scale * 1000, Overflow: true}, nil
	}
	if usableWidthPt <= 0 || usableHeightPt <= 0 {
		return FitResult{}, nil
	}

	fontSizePt := float64(p.FontSizeHPt) / 100.0
	fitSpacings := p.ExtraSpacingsPt
	if p.PlaceholderInsets {
		fitSpacings = spacingsBelowFirst(p)
	}

	ff, _, fontSubstituted := fontcache.Resolve(p.FontName, "Arial")
	if ff == nil {
		return FitResult{}, ErrNoFontCache
	}

	minScale := shrinkFloorPct(p, fontSizePt)

	// Try fitting at 100% scale, then reduce
	for scalePct := 100; scalePct >= minScale; scalePct -= fontScaleStep {
		scale := float64(scalePct) / 100.0
		scaledFontPt := fontSizePt * scale

		totalHeight, raised := estimateTextHeightLeading(ff, p.Paragraphs, scaledFontPt, usableWidthPt, p.LineSpacing, p.WrappedLineSpacing, p.ExtraSpacingPt, fitSpacings, p.LeftMarginsPt, usableHeightPt, p.PlaceholderInsets)

		if totalHeight <= usableHeightPt || oneLineFitsBox(p, totalHeight, scaledFontPt, heightPt) {
			readability := CheckReadability(p.FontSizeHPt, scalePct*1000, p.ViewingMode, p.TextRole)
			if scalePct == 100 {
				return FitResult{LineSpacingRaised: raised, Readable: readability.Readable, EffectiveHPt: readability.EffectiveHPt, PolicyMinHPt: readability.MinimumHPt, FontSubstituted: fontSubstituted}, nil
			}
			return FitResult{
				FontScale: scalePct * 1000, LineSpacingRaised: raised, Readable: readability.Readable, EffectiveHPt: readability.EffectiveHPt, PolicyMinHPt: readability.MinimumHPt, FontSubstituted: fontSubstituted,
			}, nil
		}
	}
	// A caller-provided floor need not align with the 5% search grid. Try that
	// exact size at normal line spacing before reducing leading; otherwise a
	// 28pt floor on a 32pt title (88%) is skipped after 90%, and a title that
	// fits at 88% is incorrectly reported as needing compressed lines.
	if (100-minScale)%fontScaleStep != 0 {
		scaledFontPt := fontSizePt * float64(minScale) / 100.0
		totalHeight, raised := estimateTextHeightLeading(ff, p.Paragraphs, scaledFontPt, usableWidthPt, p.LineSpacing, p.WrappedLineSpacing, p.ExtraSpacingPt, fitSpacings, p.LeftMarginsPt, usableHeightPt, p.PlaceholderInsets)
		if totalHeight <= usableHeightPt {
			readability := CheckReadability(p.FontSizeHPt, minScale*1000, p.ViewingMode, p.TextRole)
			return FitResult{FontScale: minScale * 1000, LineSpacingRaised: raised, Readable: readability.Readable, EffectiveHPt: readability.EffectiveHPt, PolicyMinHPt: readability.MinimumHPt, FontSubstituted: fontSubstituted}, nil
		}
	}

	// At minimum font scale, try reducing line spacing
	minScaleF := float64(minScale) / 100.0
	scaledFontPt := fontSizePt * minScaleF
	for lnReduction := 5; lnReduction <= maxLnSpcReductionPct; lnReduction += 5 {
		keep := 1.0 - float64(lnReduction)/100.0
		totalHeight, raised := estimateTextHeightLeading(ff, p.Paragraphs, scaledFontPt, usableWidthPt, p.LineSpacing*keep, p.WrappedLineSpacing*keep, p.ExtraSpacingPt, fitSpacings, p.LeftMarginsPt, usableHeightPt, p.PlaceholderInsets)

		if totalHeight <= usableHeightPt {
			readability := CheckReadability(p.FontSizeHPt, minScale*1000, p.ViewingMode, p.TextRole)
			return FitResult{
				FontScale:         minScale * 1000,
				LnSpcReduction:    lnReduction * 1000,
				LineSpacingRaised: raised,
				Readable:          readability.Readable, EffectiveHPt: readability.EffectiveHPt, PolicyMinHPt: readability.MinimumHPt, FontSubstituted: fontSubstituted,
			}, nil
		}
	}

	// Still doesn't fit — return maximum reduction values and flag overflow
	readability := CheckReadability(p.FontSizeHPt, minScale*1000, p.ViewingMode, p.TextRole)
	_, raised := estimateTextHeightLeading(ff, p.Paragraphs, scaledFontPt, usableWidthPt, p.LineSpacing, p.WrappedLineSpacing, p.ExtraSpacingPt, fitSpacings, p.LeftMarginsPt, math.Inf(1), p.PlaceholderInsets)
	return FitResult{
		FontScale:         minScale * 1000,
		LnSpcReduction:    maxLnSpcReductionPct * 1000,
		Overflow:          true,
		LineSpacingRaised: raised,
		Readable:          readability.Readable, EffectiveHPt: readability.EffectiveHPt, PolicyMinHPt: readability.MinimumHPt, FontSubstituted: fontSubstituted,
	}, nil
}

// spacingsBelowFirst is the per-paragraph space-before Calculate fits with:
// the first paragraph of a text box carries none, because PowerPoint does not
// move its text down by it. Counting it shrank a short one-line text in a
// one-line box (go-slide-creator-7hskf). MeasureHeight keeps the full sum: it
// sizes boxes, where the reserve is conservative.
func spacingsBelowFirst(p Params) []float64 {
	out := make([]float64, len(p.Paragraphs))
	for i := range out {
		if i < len(p.ExtraSpacingsPt) {
			out[i] = p.ExtraSpacingsPt[i]
		} else {
			out[i] = p.ExtraSpacingPt
		}
	}
	out[0] = 0
	return out
}

// estimateTextHeightUpTo is estimateTextHeight that stops measuring once the
// running height exceeds limitPt and returns that partial (already too tall)
// height. Calculate only compares the result against the box height, so the
// early exit changes no answer, but an overflowing 2000-paragraph body now
// shapes only the paragraphs that fit plus one per scale step instead of all
// of them (go-slide-creator-8hg02).
//
// wrappedSpacing, when above lineSpacing, is the spacing of a paragraph that
// wraps to more than one line (Params.WrappedLineSpacing); raised reports
// that at least one measured paragraph took it.
func estimateTextHeightUpTo(ff *canvas.FontFamily, paragraphs []string, fontSizePt, widthPt, lineSpacing, wrappedSpacing, extraSpacingPt float64, perParaSpacings, leftMargins []float64, limitPt float64) (height float64, raised bool) {
	return estimateTextHeightLeading(ff, paragraphs, fontSizePt, widthPt, lineSpacing, wrappedSpacing, extraSpacingPt, perParaSpacings, leftMargins, limitPt, false)
}

// estimateTextHeightLeading is estimateTextHeightUpTo with capOneLine: a
// paragraph that sets on one line takes no more than the 120% line height, even
// under a template leading of 150% or 180%. Leading above that is air between
// lines; a lone line has none to separate, and the renderers place it inside
// the box without clipping, so counting it shrank a short caption in a box a
// designer drew one line tall (go-slide-creator-7hskf).
func estimateTextHeightLeading(ff *canvas.FontFamily, paragraphs []string, fontSizePt, widthPt, lineSpacing, wrappedSpacing, extraSpacingPt float64, perParaSpacings, leftMargins []float64, limitPt float64, capOneLine bool) (height float64, raised bool) {
	face := newFace(ff, fontSizePt, canvas.FontRegular)

	lineHeightPt := fontSizePt * lineSpacing
	var totalHeight float64

	for i, para := range paragraphs {
		if totalHeight > limitPt {
			return totalHeight, raised
		}
		spacing := extraSpacingPt
		if i < len(perParaSpacings) {
			spacing = perParaSpacings[i]
		}
		if para == "" {
			// Empty paragraph still takes one line
			totalHeight += lineHeightPt + spacing
			continue
		}
		// Use per-paragraph width if bullet margins are specified
		effectiveWidth := widthPt
		if i < len(leftMargins) && leftMargins[i] > 0 {
			effectiveWidth = widthPt - leftMargins[i]
			if effectiveWidth < fontSizePt {
				effectiveWidth = fontSizePt // at least one character width
			}
		}
		lines := wrapText(face, para, effectiveWidth)
		if lines > 1 && wrappedSpacing > lineSpacing {
			raised = true
			totalHeight += float64(lines)*fontSizePt*wrappedSpacing + spacing
			continue
		}
		lineHt := lineHeightPt
		// Only a text that is one line in all: between the lines of a list the
		// leading is the air that separates them.
		if capOneLine && len(paragraphs) == 1 && lines == 1 && lineSpacing > tokens.LineHeight {
			lineHt = fontSizePt * tokens.LineHeight
		}
		totalHeight += float64(lines)*lineHt + spacing
	}

	return totalHeight, raised
}

// oneLineFitsBox reports whether a placeholder's only paragraph, on one line,
// fits a box that is at least one line high but not one line plus its default
// insets. PowerPoint draws such a line at its own size (the box has no autofit
// and the line overlaps the insets), so shrinking it, or refusing it as below
// the readable minimum, contradicts what the box shows. A text that wraps
// never takes this path (go-slide-creator-mbm0x).
func oneLineFitsBox(p Params, totalHeightPt, fontPt, boxHeightPt float64) bool {
	if !p.PlaceholderInsets || len(p.Paragraphs) != 1 {
		return false
	}
	return totalHeightPt <= fontPt*p.LineSpacing+0.01 && totalHeightPt <= boxHeightPt+0.01
}

// MeasureHeight returns the estimated text height in EMU at 100% font scale
// for the given params. This is a pure measurement — no fitting or scaling.
//
// Returns ErrNoFontCache if the font cache cannot resolve any font.
// Returns (0, nil) for empty input or degenerate dimensions.
func MeasureHeight(p Params) (int64, error) {
	if len(p.Paragraphs) == 0 || p.WidthEMU <= 0 || p.HeightEMU <= 0 {
		return 0, nil
	}

	if p.FontSizeHPt <= 0 {
		p.FontSizeHPt = tokens.BodyDefaultHPt
	}
	if p.FontName == "" {
		p.FontName = "Arial"
	}
	if p.LineSpacing <= 0 {
		p.LineSpacing = tokens.LineHeight
	}

	widthPt := float64(p.WidthEMU) / types.EMUPerPoint
	usableWidthPt := widthPt - 2*7.2 // OOXML default margins
	if usableWidthPt <= 0 {
		return 0, nil
	}

	fontSizePt := float64(p.FontSizeHPt) / 100.0

	ff := fontcache.Get(p.FontName, "")
	if ff == nil {
		return 0, ErrNoFontCache
	}

	if p.Bold || p.LetterSpacingPt != 0 {
		style := canvas.FontRegular
		if p.Bold {
			style = canvas.FontBold
		}
		heightPt := estimateStyledTextHeight(newFace(ff, fontSizePt, style), p, fontSizePt, usableWidthPt)
		return int64(math.Ceil(heightPt * types.EMUPerPoint)), nil
	}

	heightPt, _ := estimateTextHeightUpTo(ff, p.Paragraphs, fontSizePt, usableWidthPt, p.LineSpacing, p.WrappedLineSpacing, p.ExtraSpacingPt, p.ExtraSpacingsPt, p.LeftMarginsPt, math.Inf(1))
	return int64(math.Ceil(heightPt * types.EMUPerPoint)), nil
}

// estimateStyledTextHeight is estimateTextHeight for a pre-built face with
// per-character letter spacing (MeasureHeight's bold / tracked path).
func estimateStyledTextHeight(face *canvas.FontFace, p Params, fontSizePt, widthPt float64) float64 {
	lineHeightPt := fontSizePt * p.LineSpacing
	trackMM := p.LetterSpacingPt * ptToMM
	measure := func(s string) float64 {
		return LineWidthMM(face, s) + trackMM*float64(utf8.RuneCountInString(s))
	}
	var total float64
	for i, para := range p.Paragraphs {
		spacing := p.ExtraSpacingPt
		if i < len(p.ExtraSpacingsPt) {
			spacing = p.ExtraSpacingsPt[i]
		}
		w := widthPt
		if i < len(p.LeftMarginsPt) && p.LeftMarginsPt[i] > 0 {
			w = math.Max(widthPt-p.LeftMarginsPt[i], fontSizePt)
		}
		lines := 0
		for _, line := range strings.Split(para, "\n") {
			lines += wrapLineWith(measure, line, w)
		}
		if lines > 1 && p.WrappedLineSpacing > p.LineSpacing {
			total += float64(lines)*fontSizePt*p.WrappedLineSpacing + spacing
			continue
		}
		total += float64(lines)*lineHeightPt + spacing
	}
	return total
}

// wrapText estimates how many lines a paragraph will need when word-wrapped
// to fit within widthPt points.
func wrapText(face *canvas.FontFace, text string, widthPt float64) int {
	// Explicit line breaks survive OOXML emission. Measure each authored line
	// separately, including empty lines, rather than collapsing them to spaces.
	lines := 0
	for _, paragraph := range strings.Split(text, "\n") {
		lines += wrapTextLine(face, paragraph, widthPt)
	}
	return lines
}

func wrapTextLine(face *canvas.FontFace, text string, widthPt float64) int {
	return wrapLineWith(func(s string) float64 { return LineWidthMM(face, s) }, text, widthPt)
}

// wrapLineWith is wrapTextLine over an arbitrary width function (mm).
func wrapLineWith(measure func(string) float64, text string, widthPt float64) int {
	widthMM := widthPt * ptToMM
	words := strings.Fields(text)
	if len(words) == 0 {
		return 1
	}

	// Measure space width once for this font face, not per word
	spaceWidth := measure(" ")

	lines := 1
	var currentWidth float64

	for i, word := range words {
		wordWidth := measure(word)

		if i > 0 {
			if currentWidth+spaceWidth+wordWidth <= widthMM {
				currentWidth += spaceWidth + wordWidth
				continue
			}
			lines++
		}
		currentWidth = wordWidth
		// A word wider than the available width wraps by character, wherever
		// it sits in the paragraph — a URL after "See" needs as many lines as
		// the bare URL (go-slide-creator-s1uvj.12).
		if wordWidth > widthMM && widthMM > 0 {
			extra := int(math.Ceil(wordWidth/widthMM)) - 1
			lines += extra
			currentWidth = wordWidth - float64(extra)*widthMM
		}
	}

	return lines
}

// newFace builds a canvas font face for measuring text at fontPt points.
//
// canvas.FontFamily.Face takes the font size in POINTS and reports text
// bounds in millimetres. The size is therefore fontPt, not fontPt*ptToMM: faces
// ~2.83x too small under-measure every width, so long titles "fit" boxes they
// overflow and footers "fit" 1in that need 3.5in (go-slide-creator-6cjs / vbic). Widths are compared against
// ptToMM-converted available widths, which stays correct.
func newFace(ff *canvas.FontFamily, fontPt float64, style canvas.FontStyle) *canvas.FontFace {
	return ff.Face(fontPt, color.Black, style, canvas.FontNormal)
}
