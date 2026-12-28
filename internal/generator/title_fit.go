package generator

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// Title measured fit (go-slide-creator-6cjs / go-slide-creator-vjwn).
//
// Generated title placeholders inherit their font size, all-caps and line
// spacing from the slide master's titleStyle. Measuring a title without those
// (a 20pt mixed-case default) concludes that a 104-char title "fits" a 45pt
// all-caps, 80%-line-spaced title band, so no fontScale is written and
// renderers squash the lines together. Both the render-time autofit and the
// preflight / quality checks measure titles through the helpers below,
// against the same resolved style and box.

// baseLineSpacing is textfit's single-spacing line-height multiplier.
const baseLineSpacing = 1.2

// applyInheritedStyleToParams folds an inherited text style (all-caps, line
// spacing) into textfit params. Font size and font name are resolved by the
// caller because they have their own precedence rules.
func applyInheritedStyleToParams(p *textfit.Params, st template.InheritedTextStyle) {
	if st.CapsAll {
		upper := make([]string, len(p.Paragraphs))
		for i, s := range p.Paragraphs {
			upper[i] = strings.ToUpper(s)
		}
		p.Paragraphs = upper
	}
	if st.LineSpacingPct > 0 {
		p.LineSpacing = baseLineSpacing * float64(st.LineSpacingPct) / 100.0
	}
}

// resolveStyleFontName maps a raw inherited typeface to a concrete family:
// theme major tokens (+mj-*) resolve to majorFont, minor tokens (+mn-*) to
// minorFont, explicit names pass through.
func resolveStyleFontName(typeface, majorFont, minorFont string) string {
	switch {
	case strings.HasPrefix(typeface, "+mj"):
		return majorFont
	case strings.HasPrefix(typeface, "+mn"):
		return minorFont
	default:
		return typeface
	}
}

// TitleFitInput describes a title to measure against its resolved placeholder.
type TitleFitInput struct {
	Title     string
	WidthEMU  int64
	HeightEMU int64
	// MinFontHPt is an absolute fitting floor for display titles, when set.
	MinFontHPt int
	// Style is the inherited title text style (size, caps, line spacing).
	Style template.InheritedTextStyle
	// FontName is the concrete font family (theme tokens already resolved).
	FontName string
}

// titleFitParams builds the textfit params for a title measurement.
func titleFitParams(in TitleFitInput) textfit.Params {
	p := textfit.Params{
		WidthEMU:    in.WidthEMU,
		HeightEMU:   in.HeightEMU,
		FontSizeHPt: in.Style.SizeHPt,
		FontName:    in.FontName,
		Paragraphs:  []string{in.Title},
	}
	if in.MinFontHPt > 0 && in.Style.SizeHPt > 0 {
		p.MinFontScalePct = int(math.Ceil(float64(in.MinFontHPt) / float64(in.Style.SizeHPt) * 100))
	}
	applyInheritedStyleToParams(&p, in.Style)
	applyWrappedTitleLeading(&p, in.Style.CapsAll)
	floorTitleHeightToOneLine(&p)
	return p
}

// floorTitleHeightToOneLine raises the measured box to one line of the
// starting size. A template whose title box is a hair shorter than a line of
// its own title size (sc-case009-56: 24pt in a 0.46in box, anchored centre)
// means one line at that size, not a box that shrinks every title to the
// 60% floor: "Team" rendered at 14.4pt and every title was an error
// (go-slide-creator-z4t3s). A title that wraps still overflows the box and
// shrinks, as before.
func floorTitleHeightToOneLine(p *textfit.Params) {
	if p.HeightEMU <= 0 || p.WidthEMU <= 0 || p.FontSizeHPt <= 0 || len(p.Paragraphs) != 1 {
		return
	}
	one := *p
	one.Paragraphs = []string{"X"}
	h, err := textfit.MeasureHeight(one)
	if err != nil || h <= 0 {
		return
	}
	// Only a title that sets on one line at the starting size is lifted; one
	// that wraps keeps the box's real height and shrinks to fit it.
	if full, err := textfit.MeasureHeight(*p); err != nil || full > h+h/50 {
		return
	}
	if need := h + 2*91440; p.HeightEMU < need {
		p.HeightEMU = need
	}
}

// minWrappedTitleLineSpacingPct is the tightest leading a mixed-case title
// keeps once it wraps to more than one line, in percent of single spacing.
//
// Display layouts often declare 75–80% for their title: the designer set one
// short line at 66–80pt. An authored closing statement wraps to two or three
// lines there, and at 80% (or at the 85% the reduction floor allowed) the
// descenders of one line sit on the ascenders of the next: "Approve" over
// "launch" on the p-style closing slide (go-slide-creator-vxnfu). 90% is the
// leading PowerPoint's own masters give titles and the first value at which a
// serif face's g / p / y clear the b / d / l below. All-caps titles have no
// descenders and keep the template's leading (minTitleLineSpacingPctThousandths
// still floors a reduction).
const minWrappedTitleLineSpacingPct = 90

// WrappedTitleLineSpacing is the line spacing multiplier a title of the given
// case takes once it wraps (textfit.Params.WrappedLineSpacing), or 0 for an
// all-caps title, which keeps the template's leading on every line count.
func WrappedTitleLineSpacing(capsAll bool) float64 {
	if capsAll {
		return 0
	}
	return baseLineSpacing * minWrappedTitleLineSpacingPct / 100.0
}

// applyWrappedTitleLeading gives title fit params the wrapped-title leading
// floor. Generation and every preflight measurement build their params
// through it, so a title is measured at the leading it is written with.
//
// Where the floor is above the template's own leading the title needs more
// height per line, so a large display title may shrink to its comfort size
// (TitleComfortScalePct: 28pt for a 66pt title) instead of stopping at the
// default 60% and spilling out of its box; a caller's own floor (the divider
// 28pt floor) is kept.
func applyWrappedTitleLeading(p *textfit.Params, capsAll bool) {
	p.WrappedLineSpacing = WrappedTitleLineSpacing(capsAll)
	if p.LineSpacing <= 0 || p.WrappedLineSpacing <= p.LineSpacing || p.MinFontScalePct != 0 {
		return
	}
	if comfort := TitleComfortScalePct(p.FontSizeHPt); comfort < textfit.DefaultMinFontScalePct {
		p.MinFontScalePct = comfort
	}
}

// SectionTitleMinHPt is the readable floor for divider titles. The full
// authored title is preserved; content that cannot fit at this size is refused.
const SectionTitleMinHPt = 2800

// DetectSectionTitleFloor reports a divider title that cannot fit at 28pt
// without compressing line spacing. It uses the same title-fit estimator and
// word-prefix capacity calculation as ordinary title overflow findings.
func DetectSectionTitleFloor(path string, in TitleFitInput) *patterns.FitFinding {
	in.MinFontHPt = SectionTitleMinHPt
	p := titleFitParams(in)
	if in.Style.SizeHPt > 0 && in.Style.SizeHPt < SectionTitleMinHPt {
		f := newSectionTitleFloorFinding(path, in.Title, p, "")
		return &f
	}
	res, err := textfit.Calculate(p)
	if err != nil {
		return nil
	}
	word := SectionTitleWordBrokenAtFloor(in)
	if !res.Overflow && res.LnSpcReduction == 0 && word == "" {
		return nil
	}
	f := newSectionTitleFloorFinding(path, in.Title, p, word)
	return &f
}

// SectionTitleWordBrokenAtFloor returns the first word of a divider title
// that cannot stay whole on one line at the 28pt floor, measured as the
// generator's capScaleForLongestWord measures it (inherited caps, weight and
// letter spacing and the divider's fallback-font inset adjustment), or ""
// when every word fits. Generation
// would split that word mid-word (go-slide-creator-akues).
func SectionTitleWordBrokenAtFloor(in TitleFitInput) string {
	ws := titleWordStyle{caps: in.Style.CapsAll, bold: in.Style.Bold, spcHPt: in.Style.SpcHPt}
	left, right := bodyHorizontalInsetsEMU(nil)
	left, right = dividerTitleInsets(in.Title, SectionTitleMinHPt, in.WidthEMU, left, right, ws)
	return wordBrokenAt(in.Title, SectionTitleMinHPt, in.WidthEMU-left-right, in.FontName, ws)
}

// newSectionTitleFloorFinding refuses a divider title that cannot fit at the
// 28pt floor. brokenWord, when set, is a word that cannot stay whole on one
// line there: the shortening target then stops before it.
func newSectionTitleFloorFinding(path, title string, p textfit.Params, brokenWord string) patterns.FitFinding {
	maxChars := 0
	if p.FontSizeHPt >= SectionTitleMinHPt {
		maxChars = longestFittingPrefix(p, func(r textfit.FitResult) bool {
			return !r.Overflow && r.LnSpcReduction == 0
		})
	}
	msg := fmt.Sprintf("section title (%d chars) cannot fit its divider box at the 28pt floor without losing text or compressing line spacing; shorten to about %d chars", len([]rune(title)), maxChars)
	if brokenWord != "" {
		before, _, _ := strings.Cut(strings.ToUpper(title), strings.ToUpper(brokenWord))
		maxChars = min(maxChars, len([]rune(strings.TrimSpace(before))))
		msg = fmt.Sprintf("section title word %q is too wide for one line of its divider box at the 28pt floor and would break mid-word; use a shorter word (about %d chars fit before it)", brokenWord, maxChars)
	}
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    path,
			Code:    patterns.ErrCodeTitleTruncated,
			Message: msg,
			Fix: &patterns.FixSuggestion{Kind: "shorten_title", Params: map[string]any{
				"current_chars": len([]rune(title)), "max_chars": maxChars, "min_font_pt": 28,
			}},
		},
		// A divider title never blocks (go-slide-creator-4qn3m): it is a
		// warning that still renders in full.
		Action:  "shrink_or_split",
		Allowed: &patterns.Extent{WidthEMU: p.WidthEMU, HeightEMU: p.HeightEMU},
	}
}

// MeasureTitleFit runs the measured autofit calculation for a title in its
// resolved placeholder. The result's Overflow flag is true when the title
// does not fit even at the minimum font scale and line-spacing reduction.
func MeasureTitleFit(in TitleFitInput) (textfit.FitResult, error) {
	if in.Title == "" || in.WidthEMU <= 0 || in.HeightEMU <= 0 {
		return textfit.FitResult{}, nil
	}
	return textfit.Calculate(titleFitParams(in))
}

// estimateFittingChars returns the rune length of the longest word-prefix of
// the (single-paragraph) params text that fits without overflow. Returns 0
// when even the first word overflows or measurement fails.
func estimateFittingChars(p textfit.Params) int {
	return longestFittingPrefix(p, func(r textfit.FitResult) bool { return !r.Overflow })
}

// longestFittingPrefix binary-searches the longest word-prefix of the
// (single-paragraph) params text whose fit result satisfies fits, returning
// its rune length.
func longestFittingPrefix(p textfit.Params, fits func(textfit.FitResult) bool) int {
	if len(p.Paragraphs) == 0 {
		return 0
	}
	words := strings.Fields(p.Paragraphs[0])
	lo, hi := 0, len(words) // invariant: words[:lo] fits (or lo==0)
	for lo < hi {
		mid := (lo + hi + 1) / 2
		trial := p
		trial.Paragraphs = []string{strings.Join(words[:mid], " ")}
		r, err := textfit.Calculate(trial)
		if err != nil {
			return 0
		}
		if !fits(r) {
			hi = mid - 1
		} else {
			lo = mid
		}
	}
	return len([]rune(strings.Join(words[:lo], " ")))
}

// Title comfort threshold (go-slide-creator-vjwn): a title reads as intended
// while it renders at ≥ 80% of the template size, or at ≥ 28pt for very
// large display titles (a 66pt cover title shrunk to 46pt is still a
// headline; 28pt is also the divider-title floor and where shipped titles
// land after autofit, go-slide-creator-gpsyz). Titles that only fit below that — or only with reduced line
// spacing — are flagged by validate, the quality score and the fit report.
const (
	titleComfortRatio  = 0.80
	titleComfortMaxHPt = 2800
)

// minTitleLineSpacingPctThousandths is the floor on a baked title line pitch,
// in the thousandths-of-a-percent units OOXML's <a:spcPct val> uses. 85000 =
// 85% of single spacing.
//
// Single spacing already includes the font's own leading, so ~85% is about the
// tightest pitch that still clears ascenders and descenders on all-caps titles;
// the reported collisions were at 76% (umlaut touching the next line's
// ascenders, a "Q" descender crossing the line above) and at 64% (lines
// physically overlapping). The reduction is applied to the TEMPLATE's line
// spacing rather than to 100%, so a template shipping tight leading compounds
// it — a template's ~80% times a 20% reduction produced 64%, i.e. 17.3pt
// of pitch for 27pt all-caps text (go-slide-creator-g5h7).
//
// Titles that no longer fit once the pitch is floored fall through to the
// existing measured-overflow path and surface TITLE_OVERFLOW, which is the
// signal an agent needs — crushing the leading silently was not.
const minTitleLineSpacingPctThousandths = 85000

// TitleComfortScalePct returns the smallest comfortable font scale (percent of
// the template title size) for a title of the given size.
func TitleComfortScalePct(sizeHPt int) int {
	if sizeHPt <= 0 {
		return int(titleComfortRatio * 100)
	}
	minHPt := titleComfortRatio * float64(sizeHPt)
	if minHPt > titleComfortMaxHPt {
		minHPt = titleComfortMaxHPt
	}
	return int(math.Ceil(minHPt / float64(sizeHPt) * 100))
}

// TitleNeedsShortening reports whether a measured title fit falls below the
// comfort scale for its template size (or needed line-spacing reduction)
// without overflowing.
func TitleNeedsShortening(res textfit.FitResult, sizeHPt int) bool {
	if res.Overflow {
		return false
	}
	if res.LnSpcReduction > 0 {
		return true
	}
	return res.FontScale > 0 && res.FontScale < TitleComfortScalePct(sizeHPt)*1000
}

// titleCapacityProbe is the filler TitleCapacityChars measures: mixed-width
// English words of roughly average length, repeated well past any real title
// box so the prefix search finds the box's ceiling rather than the probe's end.
var titleCapacityProbe = strings.Repeat("Strategy delivers measured revenue growth across the whole business ", 12)

// TitleCapacityChars gives a conservative writing budget for a title box at
// or above minScalePct of the starting size, independently of what the slide
// currently says. It caps the measured probe at three wide-capital lines;
// an individual title may fit more or less depending on its words.
//
// MaxTitleCharsAtScale answers "how much of THIS title fits", so its answer is
// capped by the title's own length. Reporting that as the placeholder's capacity
// told an agent the box holds exactly what they had already written; reporting
// the geometric estimate instead told them a 10"-wide 44pt title box holds 29
// characters when it comfortably renders 96 (go-slide-creator-jcph).
func TitleCapacityChars(in TitleFitInput, minScalePct int) int {
	if in.WidthEMU <= 0 || in.HeightEMU <= 0 || in.Style.SizeHPt <= 0 {
		return 0
	}
	probe := in
	probe.Title = titleCapacityProbe
	capacity := MaxTitleCharsAtScale(probe, minScalePct)
	// Discovery budgets are writing guidance, not an invitation to fill every
	// vertical inch of a divider with headline text. In a rendered narrow
	// divider, the area-only 126-char budget allowed a 26-char phrase to break
	// mid-word. A conservative three-line ceiling based on a wide capital also
	// accounts for all-caps/tracked headings better than the average-word probe.
	if perLine := TitleCapacityPerLine(in, minScalePct); perLine > 0 {
		capacity = min(capacity, 3*perLine)
	}
	return capacity
}

// TitleCapacityPerLine is a conservative single-line character budget at the
// comfortable title size. It measures wide capital glyphs against the usable
// box width; actual fit still depends on the authored words and font.
func TitleCapacityPerLine(in TitleFitInput, minScalePct int) int {
	const insetEMU = 91440 // OOXML's default 0.1-inch left/right inset.
	// Reserve another 10% for letter spacing declared by some templates (one
	// divider tracks capitals by 1.5pt) and font substitution drift.
	usableWidth := (in.WidthEMU - 2*insetEMU) * 9 / 10
	if usableWidth <= 0 || in.Style.SizeHPt <= 0 || minScalePct <= 0 {
		return 0
	}
	fontPt := float64(in.Style.SizeHPt) * float64(minScalePct) / 10000
	lo, hi := 0, 256
	for lo < hi {
		mid := (lo + hi + 1) / 2
		width, err := textfit.MeasureLineWidth(strings.Repeat("M", mid), in.FontName, fontPt)
		if err != nil {
			return 0
		}
		if width > usableWidth {
			hi = mid - 1
		} else {
			lo = mid
		}
	}
	return lo
}

// HiddenTitlePlaceholder reports a title placeholder that is not on the slide:
// its frame ends at or above the top edge (a Quote or Statement layout parks
// the title there). The text is still written, for the outline and screen
// readers, but nobody sees the frame, so no fit is measured against it
// (go-slide-creator-du959).
func HiddenTitlePlaceholder(ph *types.PlaceholderInfo) bool {
	return ph != nil && ph.Bounds.Height > 0 && ph.Bounds.Y+ph.Bounds.Height <= 0
}

// hiddenTitleShape is HiddenTitlePlaceholder for the shape being written.
func hiddenTitleShape(shape *shapeXML) bool {
	t := shape.ShapeProperties.Transform
	return t != nil && t.Extent.CY > 0 && t.Offset.Y+t.Extent.CY <= 0
}

// TitleFitInputForPlaceholder builds the measured-fit input for title text in a
// resolved title placeholder: its bounds plus the inherited style (size,
// all-caps, line spacing) and resolved font.
func TitleFitInputForPlaceholder(text string, ph *types.PlaceholderInfo) TitleFitInput {
	return TitleFitInput{
		Title:     text,
		WidthEMU:  ph.Bounds.Width,
		HeightEMU: ph.Bounds.Height,
		Style: template.InheritedTextStyle{
			SizeHPt:        ph.FontSize,
			CapsAll:        ph.TextCaps,
			LineSpacingPct: ph.LineSpacingPct,
			Bold:           ph.TextBold,
			SpcHPt:         ph.CharSpacingHPt,
		},
		FontName: ph.FontFamily,
	}
}

// TitlePlaceholderCapacityChars is TitleCapacityChars for a resolved title
// placeholder: conservative writing guidance at the comfort scale, independent
// of what the slide currently says. Returns 0 when the title is not measurable.
func TitlePlaceholderCapacityChars(ph *types.PlaceholderInfo) int {
	if ph == nil || ph.Type != types.PlaceholderTitle || ph.FontSize <= 0 {
		return 0
	}
	if ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
		return 0
	}
	return TitleCapacityChars(TitleFitInputForPlaceholder("", ph), TitleComfortScalePct(ph.FontSize))
}

// ReportedMaxCharsPerLine gives title authors a conservative width budget in
// addition to the total box budget. Non-title placeholders return zero.
func ReportedMaxCharsPerLine(ph *types.PlaceholderInfo) int {
	if ph == nil || ph.Type != types.PlaceholderTitle || ph.FontSize <= 0 {
		return 0
	}
	return TitleCapacityPerLine(TitleFitInputForPlaceholder("", ph), TitleComfortScalePct(ph.FontSize))
}

// ReportedMaxChars is the writing budget to report on an agent-facing surface:
// conservative measured capacity for a title, the geometric
// estimate (types.PlaceholderInfo.MaxChars) for everything else.
//
// A title's capacity has to be measured, not estimated from the box's area: the
// estimate said 29 characters for a Blank+Title box that comfortably renders
// ~100, so an agent reading it aimed at a target no slide ever used, while the
// measured fit check flagged a different number (go-slide-creator-jcph).
func ReportedMaxChars(ph *types.PlaceholderInfo) int {
	if ph == nil {
		return 0
	}
	if c := TitlePlaceholderCapacityChars(ph); c > 0 {
		return c
	}
	return ph.MaxChars
}

// MaxTitleCharsAtScale estimates the longest word-prefix length of the title
// that fits its placeholder at no less than minScalePct of the template size
// and without line-spacing reduction.
func MaxTitleCharsAtScale(in TitleFitInput, minScalePct int) int {
	p := titleFitParams(in)
	p.MinFontScalePct = minScalePct
	return longestFittingPrefix(p, func(r textfit.FitResult) bool {
		return !r.Overflow && r.LnSpcReduction == 0
	})
}

// newTitleOverflowFinding builds a TITLE_OVERFLOW fit finding for a title that
// overflows at the minimum autofit size. p must be the params the overflow was
// measured with.
func newTitleOverflowFinding(path, title string, p textfit.Params, res textfit.FitResult) patterns.FitFinding {
	fontPt := float64(p.FontSizeHPt) / 100.0
	if fontPt <= 0 {
		fontPt = 20
	}
	minFontPt := fontPt
	if res.FontScale > 0 {
		minFontPt = fontPt * float64(res.FontScale) / 100000.0
	}
	current := len([]rune(title))
	maxChars := estimateFittingChars(p)
	heightEMU, _ := textfit.MeasureHeight(p)
	f := patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    path,
			Code:    patterns.ErrCodeTitleOverflow,
			Message: fmt.Sprintf(
				"title (%d chars) does not fit its %.1f\"x%.1f\" title placeholder even at %.0fpt (template size %.0fpt); lines will collide or spill",
				current, float64(p.WidthEMU)/types.EMUPerInch, float64(p.HeightEMU)/types.EMUPerInch, minFontPt, fontPt),
			Fix: &patterns.FixSuggestion{
				Kind: "shorten_title",
				Params: map[string]any{
					"current_chars": current,
					"max_chars":     maxChars,
					"font_pt":       fontPt,
					"min_font_pt":   minFontPt,
				},
			},
		},
		Action: "shrink_or_split",
		Allowed: &patterns.Extent{
			WidthEMU:  p.WidthEMU,
			HeightEMU: p.HeightEMU,
		},
	}
	if heightEMU > 0 {
		f.Measured = &patterns.Extent{WidthEMU: p.WidthEMU, HeightEMU: heightEMU}
		f.OverflowRatio = float64(heightEMU) / float64(p.HeightEMU)
	}
	return f
}

// DetectTitleOverflow measures a title against its resolved placeholder and
// returns a TITLE_OVERFLOW finding when it cannot fit at the minimum autofit
// size, or nil when it fits (or cannot be measured).
func DetectTitleOverflow(path string, in TitleFitInput) *patterns.FitFinding {
	res, err := MeasureTitleFit(in)
	if err != nil || !res.Overflow {
		return nil
	}
	f := newTitleOverflowFinding(path, in.Title, titleFitParams(in), res)
	return &f
}

// lnSpcElemRegexp matches an existing <a:lnSpc>…</a:lnSpc> element.
var lnSpcElemRegexp = regexp.MustCompile(`<a:lnSpc>.*?</a:lnSpc>`)

// bakeTitleFit writes a computed title fit into explicit run sizes and
// paragraph line spacing instead of relying on <a:normAutofit fontScale>.
// LibreOffice ignores the stored fontScale and re-runs its own shrink, which
// compresses line spacing until title lines collide; PowerPoint honours the
// scale only until the text is edited. Baking the size makes the title render
// identically everywhere. p must be the params the result was measured with.
func bakeTitleFit(shape *shapeXML, p textfit.Params, res textfit.FitResult) {
	if shape.TextBody == nil {
		return
	}
	if res.FontScale > 0 && p.FontSizeHPt > 0 {
		for i := range shape.TextBody.Paragraphs {
			para := &shape.TextBody.Paragraphs[i]
			for j := range para.Runs {
				run := &para.Runs[j]
				if run.RunProperties == nil {
					run.RunProperties = &runPropertiesXML{Lang: "en-US"}
				} else {
					rp := *run.RunProperties // copy: rPr pointers may be shared
					run.RunProperties = &rp
				}
				base := p.FontSizeHPt
				if sz, err := strconv.Atoi(run.RunProperties.FontSize); err == nil && sz > 0 {
					base = sz
				}
				run.RunProperties.FontSize = strconv.Itoa(scaleHPt(base, res.FontScale))
			}
		}
	}
	if res.LnSpcReduction > 0 || res.LineSpacingRaised {
		basePct := 100.0
		if p.LineSpacing > 0 {
			basePct = p.LineSpacing / baseLineSpacing * 100.0
		}
		floor := minTitleLineSpacingPctThousandths
		if p.WrappedLineSpacing > 0 {
			// A mixed-case title: descenders need the wrapped leading.
			floor = minWrappedTitleLineSpacingPct * 1000
		}
		if res.LineSpacingRaised {
			// The title wraps and the template's leading is tighter than the
			// wrapped floor: the fit was measured at the floor, so write it.
			basePct = p.WrappedLineSpacing / baseLineSpacing * 100.0
		}
		val := int(basePct*(1.0-float64(res.LnSpcReduction)/100000.0)*1000.0 + 0.5)
		// Floor the pitch so lines cannot physically overlap. The reduction is
		// applied to the TEMPLATE's own line spacing, so a template that
		// already ships tight leading compounds it: a template's ~80%
		// times a 20% reduction wrote 64% — a 17.3pt line pitch for 27pt
		// all-caps glyphs, which LibreOffice renders with the lines on top of
		// each other (go-slide-creator-g5h7). Titles that still do not fit at
		// the floor are reported as TITLE_OVERFLOW rather than crushed.
		if val < floor {
			val = floor
		}
		lnSpc := fmt.Sprintf(`<a:lnSpc><a:spcPct val="%d"/></a:lnSpc>`, val)
		for i := range shape.TextBody.Paragraphs {
			para := &shape.TextBody.Paragraphs[i]
			props := paragraphPropertiesXML{}
			if para.Properties != nil {
				props = *para.Properties // copy: pPr pointers are shared across paragraphs
			}
			// lnSpc is the first child of CT_TextParagraphProperties.
			props.Inner = lnSpc + lnSpcElemRegexp.ReplaceAllString(props.Inner, "")
			para.Properties = &props
		}
	}
}

// scaleHPt scales a font size (hundredths of a point) by an OOXML fontScale
// (thousandths of a percent), rounding down to a whole point.
func scaleHPt(hpt, fontScale int) int {
	scaled := float64(hpt) * float64(fontScale) / 100000.0
	return tokens.WholeHPt(int(scaled))
}

// ScaleHPt is scaleHPt for callers that predict the size generation writes.
func ScaleHPt(hpt, fontScale int) int { return scaleHPt(hpt, fontScale) }
