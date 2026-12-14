package fitfindings

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TitleMeasurement is the single measured verdict for a title against its
// resolved title placeholder, shared by validate, the quality score and the
// fit report (go-slide-creator-vjwn). It replaces the three divergent
// character thresholds (placeholder max_chars, 60 chars, none) with the same
// measured fit the generator applies at render time (go-slide-creator-6cjs).
type TitleMeasurement struct {
	// OK is false when the title could not be measured (no geometry or
	// unknown font size); callers fall back to their legacy heuristic.
	OK bool
	// Overflow: the title cannot fit even at the minimum autofit size.
	Overflow bool
	// Refuse marks a section title that cannot fit at the 28pt floor.
	Refuse bool
	// Shrinks: the title fits only below the comfort scale or with reduced
	// line spacing.
	Shrinks bool
	// ScalePct is the font scale the title needs (100 = starting size).
	ScalePct int
	// FontPt is the effective starting title size in points.
	FontPt float64
	// Chars is the title length in runes; MaxChars the longest prefix of THIS
	// title that fits at the comfort scale (only computed when flagged) — the
	// shorten target. The placeholder's own capacity, which does not depend on
	// the current text, is generator.TitlePlaceholderCapacityChars.
	Chars    int
	MaxChars int
	// BrokenWord is a divider-title word too wide for one line at the 28pt
	// floor (it refuses the title); "" otherwise.
	BrokenWord string

	input  generator.TitleFitInput
	result textfit.FitResult
}

// renderedSizeHPt is the title size generation actually writes: the measured
// autofit scale is baked into the run size (bakeTitleFit), so a 44pt template
// title that fits at 90% renders at 39.5pt. The informational wrap notice must
// measure at that size — measuring at the unscaled template size reported
// one-line titles as wrapping (go-slide-creator-fabz4).
func (m TitleMeasurement) RenderedSizeHPt(startHPt int) int {
	if !m.OK || m.result.Overflow || m.result.FontScale <= 0 || m.result.FontScale >= 100000 {
		return startHPt
	}
	return startHPt * m.result.FontScale / 100000
}

// Flagged reports whether the title should be shortened.
func (m TitleMeasurement) Flagged() bool { return m.OK && (m.Refuse || m.Overflow || m.Shrinks) }

// AuthoredTitlePlaceholder returns the title style generation will measure:
// an explicit content font_size replaces the inherited template size, while
// every other inherited property and the original template metadata survive.
func AuthoredTitlePlaceholder(ph *types.PlaceholderInfo, content *deckinput.ContentInput) *types.PlaceholderInfo {
	if ph == nil || content == nil || content.FontSize == nil || *content.FontSize <= 0 {
		return ph
	}
	withSize := *ph
	withSize.FontSize = int(*content.FontSize * 100)
	return &withSize
}

// MeasureTitleInPlaceholder measures title text against a title placeholder's
// resolved bounds and inherited style (size, caps, line spacing).
func MeasureTitleInPlaceholder(text string, ph *types.PlaceholderInfo, sectionTitle ...bool) TitleMeasurement {
	if ph == nil || text == "" || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 || generator.HiddenTitlePlaceholder(ph) {
		// A title placeholder off the slide is fitted to nothing
		// (go-slide-creator-du959).
		return TitleMeasurement{}
	}
	in := generator.TitleFitInputForPlaceholder(text, ph)
	isSection := len(sectionTitle) > 0 && sectionTitle[0]
	if isSection {
		in.MinFontHPt = generator.SectionTitleMinHPt
		if in.Style.SizeHPt < 3200 {
			in.Style.SizeHPt = 3200 // generation boosts divider titles to at least 32pt
		}
	}
	res, err := generator.MeasureTitleFit(in)
	if err != nil {
		return TitleMeasurement{}
	}
	brokenWord := ""
	if isSection {
		brokenWord = generator.SectionTitleWordBrokenAtFloor(in)
	}
	m := TitleMeasurement{
		OK:         true,
		Overflow:   res.Overflow,
		Refuse:     isSection && (res.Overflow || res.LnSpcReduction > 0 || brokenWord != ""),
		BrokenWord: brokenWord,
		Shrinks:    !isSection && generator.TitleNeedsShortening(res, ph.FontSize),
		ScalePct:   100,
		FontPt:     float64(ph.FontSize) / 100.0,
		Chars:      len([]rune(text)),
		input:      in,
		result:     res,
	}
	if res.FontScale > 0 {
		m.ScalePct = res.FontScale / 1000
	}
	if m.Flagged() {
		if isSection {
			minScalePct := (in.MinFontHPt*100 + in.Style.SizeHPt - 1) / in.Style.SizeHPt
			m.MaxChars = generator.MaxTitleCharsAtScale(in, minScalePct)
		} else {
			m.MaxChars = generator.MaxTitleCharsAtScale(in, generator.TitleComfortScalePct(ph.FontSize))
			// The fit search steps its scale (…80%, 70%), so a title that
			// fits at exactly the comfort scale (73% for 44pt) can report
			// 70%. When the whole title fits at the comfort scale it is
			// comfortable: "shorten to ≤ N chars" with N = its own length
			// is not actionable.
			if m.Shrinks && !m.Overflow && m.result.LnSpcReduction == 0 && m.MaxChars >= m.Chars {
				m.Shrinks = false
				m.MaxChars = 0
			}
		}
	}
	return m
}

// describe renders a one-line human explanation of a flagged measurement.
func (m TitleMeasurement) Describe() string {
	if m.Refuse && m.BrokenWord != "" {
		return fmt.Sprintf("section title word %q is too wide for one line of its divider at the 28pt floor and would break mid-word; use a shorter word", m.BrokenWord)
	}
	if m.Refuse {
		return fmt.Sprintf("section title (%d chars) cannot fit its divider at the 28pt floor; shorten to about %d chars", m.Chars, m.MaxChars)
	}
	if m.Overflow {
		return fmt.Sprintf("title (%d chars) does not fit its title placeholder even at the minimum autofit size (starting %.0fpt); shorten to ≤ %d chars",
			m.Chars, m.FontPt, m.MaxChars)
	}
	return fmt.Sprintf("title (%d chars) only fits its title placeholder at %d%% of the starting %.0fpt size; shorten to ≤ %d chars",
		m.Chars, m.ScalePct, m.FontPt, m.MaxChars)
}

// FitFinding converts a flagged measurement into a fit-report finding:
// TITLE_TRUNCATED for section-floor failure, TITLE_OVERFLOW for ordinary
// overflow, or an escalated title_wraps for uncomfortable ordinary fit.
func (m TitleMeasurement) FitFinding(path string) *patterns.FitFinding {
	if !m.Flagged() {
		return nil
	}
	if m.Refuse {
		return generator.DetectSectionTitleFloor(path, m.input)
	}
	if m.Overflow {
		f := generator.DetectTitleOverflow(path, m.input)
		// One budget for one title: the shorten_title target is the length
		// title_wraps accepts (the comfort scale), not the longest prefix that
		// still fits at the autofit floor, which lands in title_wraps next
		// (go-slide-creator-b6u59).
		if f != nil && f.Fix != nil && m.MaxChars > 0 {
			f.Fix.Params["max_chars"] = m.MaxChars
		}
		return f
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Pattern: "placeholder",
			Path:    path,
			Code:    patterns.ErrCodeTitleWraps,
			Message: m.Describe(),
			Fix: &patterns.FixSuggestion{
				Kind: "shorten_title",
				Params: map[string]any{
					"current_chars": m.Chars,
					"max_chars":     m.MaxChars,
					"fit_scale_pct": m.ScalePct,
				},
			},
		},
		Action: "shrink_or_split",
	}
}

// diagnostic is the validate-time form of the measured verdict: the very same
// finding CollectTitleFitFindings emits, converted to a Diagnostic. It carries
// the identical code, path and message, so the two surfaces collapse to one
// entry in the findings envelope instead of reporting one wrapped title twice
// under two codes (max_length and title_wraps) — go-slide-creator-jcph.
// Returns nil when the title was not measurable or fits comfortably.
func (m TitleMeasurement) Diagnostic(slideIdx, contentIdx int) *diagnostics.Diagnostic {
	f := m.FitFinding(slidepath.ContentIndex(slideIdx, contentIdx))
	if f == nil {
		return nil
	}
	d := diagnostics.FromFitFinding(*f)
	return &d
}

// measuredTitleKey identifies a content item whose title was measured against a
// resolved title placeholder.
type measuredTitleKey struct {
	slide       int
	placeholder string
}

// MeasuredTitleSet is the set of titles the measured check owns. Every
// character- and word-count title heuristic stands down for a title in this
// set, so one over-long headline is reported once, by one code, from every
// surface, instead of three contradictory numbers on one deck (60-char score
// fallback, 12-word HEADLINE_TOO_LONG, a geometric max_chars), all of them
// guesses at what this measurement answers exactly
// (go-slide-creator-jcph).
type MeasuredTitleSet map[measuredTitleKey]bool

// has reports whether the title on this slide's placeholder was measured.
func (s MeasuredTitleSet) has(slide int, placeholder string) bool {
	return s[measuredTitleKey{slide: slide, placeholder: placeholder}]
}

// LayoutForSlideResolved finds a slide's layout by concrete id, falling back
// to canonical layout names ("content", "title", …) the way generation does.
func LayoutForSlideResolved(slide *deckinput.SlideInput, layouts []types.LayoutMetadata) *types.LayoutMetadata {
	if l := FindLayoutForSlide(slide, layouts); l != nil {
		return l
	}
	if slide.LayoutID == "" {
		return nil
	}
	if id, ok := layout.ResolveCanonicalLayoutID(slide.LayoutID, layouts); ok {
		return slideinfer.FindLayoutByID(layouts, id)
	}
	return nil
}

// TitlePlaceholderIn returns the title placeholder with the given id on a
// resolved layout, or nil when the layout is unknown or the id is not a title.
func TitlePlaceholderIn(l *types.LayoutMetadata, placeholderID string) *types.PlaceholderInfo {
	if l == nil {
		return nil
	}
	ph := slideinfer.FindPlaceholderByID(placeholderID, l.Placeholders)
	if ph == nil || ph.Type != types.PlaceholderTitle {
		return nil
	}
	return ph
}

// CollectTitleFitFindings measures every title against its resolved title
// placeholder: section titles use the 28pt floor and TITLE_TRUNCATED refusal;
// ordinary titles use TITLE_OVERFLOW or the comfort-scale title_wraps finding.
//
// The second return value names every title this measurement covered, so the
// word-count content lint stands down for them (go-slide-creator-jcph).
func CollectTitleFitFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata) ([]patterns.FitFinding, MeasuredTitleSet) {
	var findings []patterns.FitFinding
	measured := make(MeasuredTitleSet)
	// A slide without an explicit layout_id still lands on a layout — the one
	// the heuristic selector picks. Measuring against it is the whole point of
	// a measured check: without this the semantic path, which never sets a
	// layout_id, fell back to a 60-character rule of thumb
	// (go-slide-creator-t64e).
	predicted := PredictSlideLayouts(input, layouts)
	for si := range input.Slides {
		slide := &input.Slides[si]
		for ci := range slide.Content {
			content := &slide.Content[ci]
			ph := TitlePlaceholderIn(predicted[si], content.PlaceholderID)
			if ph == nil || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 {
				continue
			}
			title := strings.Join(ExtractContentParagraphs(content), " ")
			if title == "" {
				// Legacy untyped "value" payloads.
				if resolved, _ := content.ResolveValue(); resolved != nil {
					title, _ = resolved.(string)
				}
			}
			if title == "" {
				continue
			}
			path := slidepath.ContentIndex(si, ci)
			effectivePh := AuthoredTitlePlaceholder(ph, content)
			m := MeasureTitleInPlaceholder(title, effectivePh, slideinfer.IsSectionSlideInput(*slide, layouts))
			if m.OK {
				measured[measuredTitleKey{slide: si, placeholder: content.PlaceholderID}] = true
			}
			if f := m.FitFinding(path); f != nil {
				findings = append(findings, *f)
				continue
			}
			if f := titleNoticeFinding(slide, si, path, title, ph, effectivePh, m, layouts); f != nil {
				findings = append(findings, *f)
			}
		}
	}
	return findings, measured
}

// titleNoticeFinding is the advisory verdict for a title the measured check
// found comfortable: TITLE_TOO_LONG for a content-slide headline that runs past
// two lines at the size generation writes (go-slide-creator-d830i), otherwise
// the informational title_wraps notice measured at that same size.
func titleNoticeFinding(slide *deckinput.SlideInput, si int, path, title string, ph, effectivePh *types.PlaceholderInfo, m TitleMeasurement, layouts []types.LayoutMetadata) *patterns.FitFinding {
	if generator.HiddenTitlePlaceholder(ph) {
		return nil
	}
	renderedHPt := m.RenderedSizeHPt(effectivePh.FontSize)
	if m.OK && SlideQualifiesForDuplicateTitleCheck(*slide) && SlideCarriesArgument(*slide, layouts...) {
		if f := TitleTooLongFinding(path, title, ph.FontFamily, effectivePh.TextCaps, renderedHPt, ph.Bounds.Width); f != nil {
			return f
		}
	}
	// Informational wrap notice: emitted once the slide's layout is known
	// concretely, whether the author named it or the selector predicted it.
	// Canonical-id slides (layout_id: "content") still get only the measured
	// verdict, which is more specific.
	if FindLayoutForSlide(slide, layouts) == nil && slide.LayoutID != "" {
		return nil
	}
	return generator.DetectTitleWraps(generator.TitleWrapsInput{
		SlideIndex:  si,
		Path:        path,
		Title:       title,
		WidthEMU:    ph.Bounds.Width,
		HeightEMU:   ph.Bounds.Height,
		FontSizeHPt: renderedHPt,
		FontName:    ph.FontFamily,
	})
}
