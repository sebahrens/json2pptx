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
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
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
	// SideTitle marks a title standing in a side rail column, where wrapping onto
	// several lines is the layout's norm.
	SideTitle bool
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

	// Legacy marks a title with an authored font_size: it is fitted by shrinking
	// alone (no wrap regime), so a warning reads as before.
	Legacy bool

	// Wrapped: the title overran its box and the wrap regime fitted it (a second
	// line, a little growth, a smaller size to the 20pt floor): TITLE_OVERFLOW as
	// an info, the title is autofixed (go-slide-creator-soiwq).
	Wrapped bool
	// Lines is how many lines the title sets on at the size it is written.
	Lines int

	input  generator.TitleFitInput
	result textfit.FitResult
	fit    generator.ContentTitleFit
	room   int64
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
	return generator.ScaleHPt(startHPt, m.result.FontScale)
}

// Flagged reports whether the title should be shortened.
func (m TitleMeasurement) Flagged() bool { return m.OK && (m.Refuse || m.Overflow) }

// measureContentTitle measures a content-slide title in the wrap regime: it is
// flagged only when it overflows even wrapped at the 20pt floor.
func measureContentTitle(in generator.TitleFitInput, ph *types.PlaceholderInfo, roomEMU int64) TitleMeasurement {
	fit, err := generator.FitContentTitleInput(in, roomEMU)
	if err != nil {
		return TitleMeasurement{}
	}
	m := TitleMeasurement{
		OK:       true,
		Overflow: fit.Fit.Overflow,
		Wrapped:  fit.Wrapped && !fit.Fit.Overflow,
		Lines:    fit.Lines,
		ScalePct: 100,
		FontPt:   float64(ph.FontSize) / 100.0,
		Chars:    len([]rune(in.Title)),
		input:    in,
		result:   fit.Fit,
		fit:      fit,
		room:     roomEMU,
	}
	if fit.Fit.FontScale > 0 {
		m.ScalePct = fit.Fit.FontScale / 1000
	}
	if m.Overflow {
		m.MaxChars = generator.MaxTitleCharsWrapped(in, roomEMU)
	}
	return m
}

// FragmentedRail distinguishes a headline broken into near-single-word lines
// from a short, deliberate stack.
func (m TitleMeasurement) FragmentedRail() bool {
	return m.OK && m.SideTitle && !m.Overflow && m.Lines >= 5 && 2*len(strings.Fields(m.input.Title)) <= 3*m.Lines
}

// AuthoredTitlePlaceholder returns the title style generation will measure:
// an explicit content font_size replaces the inherited template size, while
// every other inherited property and the original template metadata survive.
func AuthoredTitlePlaceholder(ph *types.PlaceholderInfo, content *deckinput.ContentInput) *types.PlaceholderInfo {
	if ph == nil || content == nil || content.FontSize == nil || *content.FontSize <= 0 {
		return ph
	}
	withSize := *ph
	withSize.FontSize = tokens.WholeHPt(int(*content.FontSize * 100))
	withSize.AuthoredSize = true
	return &withSize
}

// MeasureTitleInPlaceholder measures title text against a title placeholder's
// resolved bounds and inherited style (size, caps, line spacing).
func MeasureTitleInPlaceholder(text string, ph *types.PlaceholderInfo, sectionTitle ...bool) TitleMeasurement {
	return MeasureTitleWithRoom(text, ph, generator.DefaultTitleGrowRoomEMU(), len(sectionTitle) > 0 && sectionTitle[0])
}

// MeasureTitleInLayout is MeasureTitleInPlaceholder for a title standing in
// layout l: a title in a side rail grows down its own column, so it is
// measured against that room (generator.SideTitleRoomEMU), as generation fits
// it; every other title keeps the default room (go-slide-creator-40rym).
func MeasureTitleInLayout(text string, ph *types.PlaceholderInfo, l *types.LayoutMetadata, sectionTitle ...bool) TitleMeasurement {
	isSection := len(sectionTitle) > 0 && sectionTitle[0]
	drawn, room := titleBoxInLayout(l, ph, isSection)
	// Generation moves a divider title whose rail box would break a word.
	if isSection {
		if box, moved := generator.RailDividerTitleBox(l, drawn, text); moved {
			out := *drawn
			out.Bounds = box
			drawn = &out
		}
	}
	m := MeasureTitleWithRoom(text, drawn, room, isSection)
	m.SideTitle = generator.IsSideTitle(l)
	return m
}

// MeasureTitleWithRoom is MeasureTitleInPlaceholder for a content title whose
// box may grow downward by roomEMU (generator.TitleGrowRoomEMU). A divider
// title is measured against its 28pt floor and never wraps into the gap.
func MeasureTitleWithRoom(text string, ph *types.PlaceholderInfo, roomEMU int64, isSection bool) TitleMeasurement {
	if ph == nil || text == "" || ph.Bounds.Width <= 0 || ph.Bounds.Height <= 0 || ph.FontSize <= 0 || generator.HiddenTitlePlaceholder(ph) {
		// A title placeholder off the slide is fitted to nothing
		// (go-slide-creator-du959).
		return TitleMeasurement{}
	}
	in := generator.TitleFitInputForPlaceholder(text, ph)
	if !isSection && !ph.AuthoredSize {
		return measureContentTitle(in, ph, roomEMU)
	}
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
		Legacy:     !isSection,
		BrokenWord: brokenWord,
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
	if m.Legacy {
		return fmt.Sprintf("title (%d chars) does not fit its title placeholder even at the minimum autofit size (starting %.0fpt); shorten to ≤ %d chars", m.Chars, m.FontPt, m.MaxChars)
	}
	return generator.NewWrappedTitleFinding("", m.input.Title, m.fit, "").Message
}

// FitFinding converts a measurement into a fit-report finding: TITLE_TRUNCATED
// for a divider that fails its 28pt floor, otherwise TITLE_OVERFLOW for a
// content title the wrap regime had to fit (an info) or could not fit even at
// the 20pt floor (a warning). Nothing for a title that sets as the template
// drew it.
func (m TitleMeasurement) FitFinding(path string) *patterns.FitFinding {
	if m.OK && m.Refuse {
		return generator.DetectSectionTitleFloor(path, m.input)
	}
	if !m.OK || (!m.Overflow && !m.Wrapped) {
		return nil
	}
	if m.SideTitle && !m.Overflow {
		return nil
	}
	if m.Legacy {
		f := generator.DetectTitleOverflow(path, m.input)
		if f != nil && f.Fix != nil && m.MaxChars > 0 {
			f.Fix.Params["max_chars"] = m.MaxChars
		}
		return f
	}
	f := generator.NewWrappedTitleFinding(path, m.input.Title, m.fit, "")
	return &f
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

// titleEntry is one measured title awaiting its findings.
type titleEntry struct {
	si, ci      int
	slide       *deckinput.SlideInput
	title, path string
	ph, eff     *types.PlaceholderInfo
	m           TitleMeasurement
	famHPt      int
}

// CollectTitleFitFindings measures every title against its resolved title
// placeholder: section titles use the 28pt floor and TITLE_TRUNCATED refusal;
// ordinary titles use TITLE_OVERFLOW or the comfort-scale title_wraps finding.
//
// The second return value names every title this measurement covered, so the
// word-count content lint stands down for them (go-slide-creator-jcph).
func CollectTitleFitFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata) ([]patterns.FitFinding, MeasuredTitleSet) {
	entries, measured, predicted := measureTitleEntries(input, layouts)
	return titleEntryFindings(entries, layouts, predicted), measured
}

// PredictedTitleSizesHPt is the size, in hundredths of a point, that
// generation writes for each content title that takes part in a layout
// family's shared size, keyed by slide index: the smallest rendered size any
// title of its family needs (go-slide-creator-0amle).
func PredictedTitleSizesHPt(input *deckinput.PresentationInput, layouts []types.LayoutMetadata) map[int]int {
	entries, _, _ := measureTitleEntries(input, layouts)
	family := titleFamilySizes(entries)
	out := map[int]int{}
	for _, e := range entries {
		if e.famHPt > 0 {
			out[e.si] = min(e.famHPt, family[e.eff.FontSize])
		}
	}
	return out
}

// measureTitleEntries is pass one of CollectTitleFitFindings.
func measureTitleEntries(input *deckinput.PresentationInput, layouts []types.LayoutMetadata) ([]titleEntry, MeasuredTitleSet, []*types.LayoutMetadata) {
	measured := make(MeasuredTitleSet)
	// A slide without an explicit layout_id still lands on a layout — the one
	// the heuristic selector picks. Measuring against it is the whole point of
	// a measured check: without this the semantic path, which never sets a
	// layout_id, fell back to a 60-character rule of thumb
	// (go-slide-creator-t64e).
	predicted := PredictSlideLayouts(input, layouts)
	// Pass one measures every title; generation then sets the content titles
	// that share a layout title size at one deck-level size (the smallest any
	// of them was fitted to), so pass two reports each at that size
	// (go-slide-creator-0amle).
	var entries []titleEntry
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
			effectivePh := AuthoredTitlePlaceholder(ph, content)
			isSection := slideinfer.IsSectionSlideInput(*slide, layouts)
			drawn, room := titleBoxInLayout(predicted[si], effectivePh, isSection)
			m := MeasureTitleWithRoom(title, drawn, room, isSection)
			m.SideTitle = predicted[si] != nil && generator.IsSideTitle(predicted[si])
			if m.OK {
				measured[measuredTitleKey{slide: si, placeholder: content.PlaceholderID}] = true
			}
			e := titleEntry{si: si, ci: ci, slide: slide, title: title, path: slidepath.ContentIndex(si, ci), ph: ph, eff: effectivePh, m: m}
			if m.OK && !m.Overflow && !m.SideTitle && !isSection && !effectivePh.AuthoredSize &&
				generator.ContentTitleLayoutEligible(template.EffectiveCanonicalType(predicted[si])) {
				e.famHPt = m.RenderedSizeHPt(effectivePh.FontSize)
			}
			entries = append(entries, e)
		}
	}
	return entries, measured, predicted
}

// titleFamilySizes is the smallest rendered size per layout title size.
func titleFamilySizes(entries []titleEntry) map[int]int {
	family := map[int]int{}
	for _, e := range entries {
		if e.famHPt > 0 {
			if cur, ok := family[e.eff.FontSize]; !ok || e.famHPt < cur {
				family[e.eff.FontSize] = e.famHPt
			}
		}
	}
	return family
}

// titleEntryFindings reports each measured title at the size generation
// writes: content titles that share a layout title size take the smallest
// rendered size of their family.
func titleEntryFindings(entries []titleEntry, layouts []types.LayoutMetadata, predicted []*types.LayoutMetadata) []patterns.FitFinding {
	var findings []patterns.FitFinding
	family := titleFamilySizes(entries)
	for _, e := range entries {
		if f := e.m.FitFinding(e.path); f != nil {
			findings = append(findings, *f)
			continue
		}
		shared := 0
		if e.famHPt > 0 {
			shared = family[e.eff.FontSize]
		}
		if f := titleNoticeFinding(e.slide, e.si, e.path, e.title, e.ph, e.eff, e.m, shared, layouts, predicted[e.si]); f != nil {
			findings = append(findings, *f)
		}
	}
	return findings
}

// titleNoticeFinding is the advisory verdict for a title the measured check
// found comfortable: TITLE_TOO_LONG for a content-slide headline that runs past
// two lines at the size generation writes (go-slide-creator-d830i), otherwise
// the informational title_wraps notice measured at that same size.
func titleNoticeFinding(slide *deckinput.SlideInput, si int, path, title string, ph, effectivePh *types.PlaceholderInfo, m TitleMeasurement, sharedHPt int, layouts []types.LayoutMetadata, layout *types.LayoutMetadata) *patterns.FitFinding {
	if generator.HiddenTitlePlaceholder(ph) {
		return nil
	}
	renderedHPt := m.RenderedSizeHPt(effectivePh.FontSize)
	if sharedHPt > 0 && sharedHPt < renderedHPt {
		renderedHPt = sharedHPt // the deck-level size of this title's family
	}
	// A title in a side rail sets on as many lines as the column holds: the
	// two-line limit is for a band across the slide (go-slide-creator-40rym).
	if m.OK && !generator.IsSideTitle(layout) && SlideQualifiesForDuplicateTitleCheck(*slide) && SlideCarriesArgument(*slide, layouts...) {
		if f := TitleTooLongFinding(path, title, ph.FontFamily, effectivePh.TextCaps, renderedHPt, ph.Bounds.Width); f != nil {
			return f
		}
	}
	if generator.IsSideTitle(layout) {
		if m.FragmentedRail() && SlideQualifiesForDuplicateTitleCheck(*slide) {
			words := len(strings.Fields(title))
			return &patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Pattern: "placeholder", Code: patterns.ErrCodeTitleFragmented, Path: path,
					Message: fmt.Sprintf("The %d-word headline wraps into %d lines in this title rail. Use a wider native layout that holds the same body and source, or shorten this title to its main claim by cutting context already shown on the slide. Check the thumbnail after the edit.", words, m.Lines),
					Fix:     &patterns.FixSuggestion{Kind: "review_layout", Params: map[string]any{"rendered_lines": m.Lines, "words": words, "layout_id": layout.ID}},
				},
				Action: "review",
			}
		}
		return nil
	}
	// Informational wrap notice: emitted once the slide's layout is known
	// concretely, whether the author named it or the selector predicted it.
	// Canonical-id slides (layout_id: "content") still get only the measured
	// verdict, which is more specific.
	if FindLayoutForSlide(slide, layouts) == nil && slide.LayoutID != "" {
		return nil
	}
	finding := generator.DetectTitleWraps(generator.TitleWrapsInput{
		SlideIndex:  si,
		Path:        path,
		Title:       title,
		WidthEMU:    ph.Bounds.Width,
		HeightEMU:   ph.Bounds.Height,
		FontSizeHPt: renderedHPt,
		FontName:    ph.FontFamily,
	})
	if finding != nil && finding.Action == "info" && slideinfer.IsSectionSlideInput(*slide, layouts) {
		finding.Message += ". Keep required wording verbatim when the wrap fits. If the divider needs a short title, put the full text in the section question field or choose a roomier divider layout."
		finding.Fix = &patterns.FixSuggestion{Kind: "review", Params: map[string]any{"preserve_text": true}}
	}
	return finding
}

// titleBoxInLayout is the box and growth room a title of layout l is fitted to:
// the placeholder's, or for a content title the part of it the layout's art
// leaves clear (template.TitleClearBounds), which grows into nothing.
func titleBoxInLayout(l *types.LayoutMetadata, ph *types.PlaceholderInfo, isSection bool) (*types.PlaceholderInfo, int64) {
	if ph == nil || l == nil || isSection || !generator.ContentTitleLayoutEligible(template.EffectiveCanonicalType(l)) {
		return ph, titleGrowRoomInLayout(l, ph)
	}
	if c := template.TitleClearBounds(l, ph.Bounds); c != ph.Bounds {
		drawn := *ph
		drawn.Bounds = c
		return &drawn, 0
	}
	return ph, titleGrowRoomInLayout(l, ph)
}

// titleGrowRoomInLayout is how far the title placeholder ph of layout l may
// grow downward: the same rule generation applies to the slide's shapes
// (generator.TitleGrowRoomEMU) over the layout's content placeholders.
func titleGrowRoomInLayout(l *types.LayoutMetadata, ph *types.PlaceholderInfo) int64 {
	if l == nil || ph == nil {
		return generator.DefaultTitleGrowRoomEMU()
	}
	// A rail title grows down its own column (go-slide-creator-40rym).
	if room, ok := generator.SideTitleRoomEMU(l, ph.Bounds); ok {
		return room
	}
	var tops []int64
	var below []generator.TitleBelow
	for i := range l.Placeholders {
		o := &l.Placeholders[i]
		if o.Type == types.PlaceholderTitle || o.Type == types.PlaceholderOther {
			continue
		}
		b, t := o.Bounds, ph.Bounds
		if b.Y >= t.Y && b.X < t.X+t.Width && b.X+b.Width > t.X {
			tops = append(tops, b.Y)
			below = append(below, generator.TitleBelow{Top: b.Y, Height: b.Height, Body: o.Type == types.PlaceholderBody})
		}
	}
	bottom := ph.Bounds.Y + ph.Bounds.Height
	return generator.TitleRoomWithYield(generator.TitleGrowRoomEMU(bottom, tops), generator.TitleYieldRoomEMU(bottom, below), ph.Bounds.Height, ph.FontSize)
}
