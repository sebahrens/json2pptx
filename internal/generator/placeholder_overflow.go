package generator

import (
	"fmt"
	"math"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// overflowThreshold is the measured/allowed height ratio above which
// placeholder overflow is considered significant. Minor overshoot
// (e.g. 10%) is ignored to avoid false-positive spam from measurement
// imprecision across font rendering backends.
const overflowThreshold = 1.15

// PlaceholderOverflowInput describes a placeholder to check for text overflow.
type PlaceholderOverflowInput struct {
	// SlideIndex is the zero-based slide index (for JSON path generation).
	SlideIndex int
	// Path is the JSON path prefix, e.g. "slides[0].content.body".
	Path string
	// Paragraphs is the text content that will populate the placeholder.
	Paragraphs []string
	// WidthEMU is the placeholder width in EMU.
	WidthEMU int64
	// HeightEMU is the placeholder height in EMU.
	HeightEMU int64
	// FontSizeHPt is the font size in hundredths of a point (e.g. 2000 = 20pt).
	FontSizeHPt int
	// FontName is the font family name (e.g. "Arial").
	FontName string
	// AutofitMode is the OOXML autofit mode of the placeholder's bodyPr:
	// "normAutofit", "spAutoFit", "noAutofit", or "" (none configured).
	// When normAutofit or spAutoFit is active, PowerPoint handles overflow
	// by shrinking text, so overflow findings are suppressed.
	AutofitMode string
}

// DetectPlaceholderOverflow checks whether text in a placeholder overflows its
// frame using a three-condition gate. A finding is emitted only when ALL three
// conditions hold simultaneously:
//
//  1. measured_h / frame_h > 1.15 — significant overshoot, not noise.
//  2. placeholder autofit is "noAutofit" or "" — PowerPoint will not auto-shrink.
//  3. textfit.Calculate reports Overflow — even at minimum font scale, it won't fit.
//
// This prevents false-positive findings on templates that rely on normAutofit
// (condition 2) and avoids flagging borderline cases that autofit would save
// if it were enabled (condition 3).
//
// Returns nil when any condition fails.
func DetectPlaceholderOverflow(input PlaceholderOverflowInput) *patterns.FitFinding {
	if len(input.Paragraphs) == 0 || input.WidthEMU <= 0 || input.HeightEMU <= 0 {
		return nil
	}

	params := textfit.Params{
		WidthEMU:    input.WidthEMU,
		HeightEMU:   input.HeightEMU,
		FontSizeHPt: input.FontSizeHPt,
		FontName:    input.FontName,
		Paragraphs:  input.Paragraphs,
	}

	// Condition 1: measured height at 100% scale significantly exceeds frame.
	measuredEMU, err := textfit.MeasureHeight(params)
	if err != nil || measuredEMU <= 0 {
		return nil // cannot measure — skip
	}

	ratio := float64(measuredEMU) / float64(input.HeightEMU)
	if ratio <= overflowThreshold {
		return nil
	}

	// Condition 2: autofit is absent — PowerPoint won't auto-shrink text.
	if autofitPresent(input.AutofitMode) {
		return nil
	}

	// Condition 3: even at minimum autofit font scale, text still overflows.
	// This acts as a safety net: if hypothetically adding normAutofit would
	// fix it, we don't flag — the remediation is to add autofit, not split.
	fitResult, err := textfit.Calculate(params)
	if err != nil || !fitResult.Overflow {
		return nil
	}

	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    input.Path,
			Code:    patterns.ErrCodePlaceholderOverflow,
			Message: fmt.Sprintf(
				"text overflows placeholder by %.0f%% (%.0fpt frame, autofit=%s); overflow persists at minimum font scale",
				(ratio-1)*100,
				float64(input.HeightEMU)/types.EMUPerPoint,
				autofitLabel(input.AutofitMode),
			),
			Fix: &patterns.FixSuggestion{Kind: "reduce_text"},
		},
		Action: "shrink_or_split",
		Measured: &patterns.Extent{
			WidthEMU:  input.WidthEMU,
			HeightEMU: measuredEMU,
		},
		Allowed: &patterns.Extent{
			WidthEMU:  input.WidthEMU,
			HeightEMU: input.HeightEMU,
		},
		OverflowRatio: ratio,
	}
}

// TitleWrapsInput describes a title placeholder to check for text wrapping.
type TitleWrapsInput struct {
	// SlideIndex is the zero-based slide index (for JSON path generation).
	SlideIndex int
	// Path is the JSON path prefix, e.g. "slides[0].content.title".
	Path string
	// Title is the title text string.
	Title string
	// WidthEMU is the title placeholder width in EMU.
	WidthEMU int64
	// HeightEMU is the title placeholder height in EMU.
	HeightEMU int64
	// FontSizeHPt is the font size in hundredths of a point (e.g. 3600 = 36pt).
	FontSizeHPt int
	// FontName is the font family name (e.g. "Arial").
	FontName string
	// MaxLines is the line-count threshold for an informational wrap notice
	// (default: maxTitleLines = 3). Titles are never truncated by this check.
	MaxLines int
}

// DetectTitleWraps reports three or more lines, or two lines in a one-line
// title box. Two lines in a box tall enough for them are normal and produce no
// finding. The generator preserves the full title even beyond MaxLines.
//
// Returns nil when the title fits on a single line or when measurement
// is not possible.
func DetectTitleWraps(input TitleWrapsInput) *patterns.FitFinding {
	if input.Title == "" || input.WidthEMU <= 0 || input.HeightEMU <= 0 {
		return nil
	}

	fontSizeHPt := input.FontSizeHPt
	if fontSizeHPt <= 0 {
		fontSizeHPt = 2000
	}

	fontSizePt := float64(fontSizeHPt) / 100.0

	// Use MeasureRun to get the actual line count for MaxLines comparison.
	maxLines := input.MaxLines
	if maxLines <= 0 {
		maxLines = maxTitleLines
	}

	m, mErr := textfit.MeasureRun(input.Title, input.FontName, fontSizePt, input.WidthEMU, 0)

	params := textfit.Params{
		WidthEMU:    input.WidthEMU,
		HeightEMU:   input.HeightEMU,
		FontSizeHPt: fontSizeHPt,
		FontName:    input.FontName,
		Paragraphs:  []string{input.Title},
	}

	measuredEMU, err := textfit.MeasureHeight(params)
	if err != nil || measuredEMU <= 0 {
		return nil
	}

	// A single line height is fontSize * lineSpacing (default 1.2).
	// MeasureHeight uses the same default, so compute the single-line
	// threshold identically: fontPt * 1.2, converted to EMU.
	// Rounded, not truncated: 48pt * 1.2 * 12700 is 731519.99…, and truncating
	// it made an exactly-one-line title (731520) read as wrapping — "Product
	// Launch Strategy" on one line was reported as title_wraps
	// (go-slide-creator-fabz4).
	singleLineEMU := int64(math.Round(fontSizePt * 1.2 * types.EMUPerPoint))

	if measuredEMU <= singleLineEMU {
		return nil
	}
	// A two-line action title in a roomy title box is intentional, not a fit
	// warning. Keep it when MaxLines explicitly limits the title to one line.
	if mErr == nil && m.Lines == 2 && measuredEMU <= 2*singleLineEMU && maxLines >= 2 && input.HeightEMU >= 2*singleLineEMU {
		return nil
	}
	// A substituted font is only a proxy for the font PowerPoint will render.
	// Small width differences at a line boundary must not become a destructive
	// shortening suggestion (Lato -> Liberation Sans is a real example).
	if mErr == nil && borderlineSubstitutedTitle(input, m, fontSizePt) {
		return nil
	}

	// Report wrapping without implying the text will be shortened. The
	// measured title-fit path owns blocking overflow decisions.
	action := "info"
	if input.HeightEMU < measuredEMU {
		action = "review"
	}
	msg := fmt.Sprintf(
		"title wraps to multiple lines (%.0fpt font, %.1f\" wide placeholder)",
		fontSizePt,
		float64(input.WidthEMU)/types.EMUPerInch,
	)
	if mErr == nil && m.Lines > maxLines {
		msg = fmt.Sprintf(
			"title wraps to %d lines at the template font (%.0fpt, %.1f\" wide placeholder); full text is preserved",
			m.Lines,
			fontSizePt,
			float64(input.WidthEMU)/types.EMUPerInch,
		)
	}

	fix := titleWrapFix(input, fontSizePt, singleLineEMU, maxLines, action, mErr)
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    input.Path,
			Code:    patterns.ErrCodeTitleWraps,
			Message: msg,
			Fix:     fix,
		},
		Action: action,
		Measured: &patterns.Extent{
			WidthEMU:  input.WidthEMU,
			HeightEMU: measuredEMU,
		},
		Allowed: &patterns.Extent{
			WidthEMU:  input.WidthEMU,
			HeightEMU: singleLineEMU,
		},
		OverflowRatio: float64(measuredEMU) / float64(singleLineEMU),
	}
}

func borderlineSubstitutedTitle(input TitleWrapsInput, m textfit.RunMeasurement, fontSizePt float64) bool {
	if !m.FontSubstituted || m.Lines != 2 || input.MaxLines > 0 || strings.Contains(input.Title, "\n") {
		return false
	}
	lineWidth, err := textfit.MeasureLineWidth(input.Title, input.FontName, fontSizePt)
	usableWidth := input.WidthEMU - int64(2*7.2*types.EMUPerPoint)
	return err == nil && usableWidth > 0 && float64(lineWidth) <= float64(usableWidth)*1.03
}

func titleWrapFix(input TitleWrapsInput, fontSizePt float64, singleLineEMU int64, maxLines int, action string, measureErr error) *patterns.FixSuggestion {
	if action == "info" || measureErr != nil {
		return nil
	}
	allowedLines := int(input.HeightEMU / singleLineEMU)
	if allowedLines < 1 {
		allowedLines = 1
	}
	if allowedLines > maxLines {
		allowedLines = maxLines
	}
	budget := titleWrapCharBudget(input.Title, input.FontName, fontSizePt, input.WidthEMU, allowedLines)
	if budget <= 0 || budget >= len([]rune(input.Title)) {
		return nil
	}
	return &patterns.FixSuggestion{Kind: "shorten_title", Params: map[string]any{"max_chars": budget}}
}

// titleWrapCharBudget finds the longest complete-word prefix that fits the
// title's measured line budget. The emitted repair budget must be smaller than
// the current title; a fixed 50-character default can be a no-op here.
func titleWrapCharBudget(title, fontName string, fontSizePt float64, widthEMU int64, maxLines int) int {
	words := strings.Fields(title)
	lo, hi := 0, len(words)
	for lo < hi {
		mid := lo + (hi-lo+1)/2
		prefix := strings.Join(words[:mid], " ")
		m, err := textfit.MeasureRun(prefix, fontName, fontSizePt, widthEMU, maxLines)
		if err != nil || m.Lines > maxLines {
			hi = mid - 1
		} else {
			lo = mid
		}
	}
	if lo == 0 {
		return 0
	}
	return len([]rune(strings.Join(words[:lo], " ")))
}

// autofitPresent returns true when the autofit mode indicates PowerPoint will
// automatically shrink text to fit (normAutofit or spAutoFit).
func autofitPresent(mode string) bool {
	return mode == "normAutofit" || mode == "spAutoFit"
}

// autofitLabel returns a human-readable label for an autofit mode.
func autofitLabel(mode string) string {
	if mode == "" {
		return "none"
	}
	return mode
}
