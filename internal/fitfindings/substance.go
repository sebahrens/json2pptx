// fit_findings_substance.go measures what a slide SAYS, not just how it fits
// (go-slide-creator-q7ar).
//
// score_deck was a fit-findings aggregator: 100 minus the weight of whatever
// codes happened to exist. Across a 16-deck calibration set graded blind from
// the renders, it correlated with the human grade at Spearman +0.17 and passed
// 14 of 16 decks — including one whose every slide reads "Lorem ipsum" /
// "Click to add title" / "XX%" (score 99), eight identical KPI slides (100),
// four slides with no title (100) and five slides carrying a single one-word
// bullet (100). Nothing in the formula looked at content substance, title
// presence, or monotony, so an agent optimising the number ships junk.
//
// These detectors add the missing defect classes. They are deliberately
// conservative — each fires on evidence a human would name out loud ("this says
// Lorem ipsum", "this slide has no title", "these eight slides are the same") —
// because a false positive here blocks a deck.
package fitfindings

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/placeholderrole"
	"github.com/sebahrens/json2pptx/internal/policy/textwalk"
	"github.com/sebahrens/json2pptx/internal/rhythm"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

var numericSectionLabelRE = regexp.MustCompile(`^\d+$`)

// CollectSectionNumberSequenceFindings compares authored numeric divider labels
// with the same 1-based sequence convertPresentationSlides auto-injects. Custom
// non-numeric labels remain an explicit authoring choice and are left alone.
func CollectSectionNumberSequenceFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	predicted := PredictSlideLayouts(input, layouts)
	_, ordinals := slideinfer.DeckSectionNumbers(input.Slides, layouts)
	var out []patterns.FitFinding
	for slideIndex, slide := range input.Slides {
		// Unnumbered dividers (section_number: false, Appendix / Q&A …) and
		// authored section_number labels have no automatic number to
		// contradict (go-slide-creator-7ldh9).
		sectionIndex := ordinals[slideIndex]
		if sectionIndex == 0 || (slide.SectionNumber != nil && slide.SectionNumber.Label != "") {
			continue
		}
		var resolved *types.LayoutMetadata
		if slideIndex < len(predicted) {
			resolved = predicted[slideIndex]
		}
		contentIndex, actual, ok := authoredSectionLabel(slide.Content, resolved)
		if !ok || !numericSectionLabelRE.MatchString(actual) {
			continue
		}
		if normalizeDecimalLabel(actual) == fmt.Sprintf("%d", sectionIndex) {
			continue
		}
		expected := fmt.Sprintf("%02d", sectionIndex)
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    fmt.Sprintf("/slides/%d/content/%d/text_value", slideIndex, contentIndex),
				Code:    patterns.ErrCodeSectionNumberSequenceMismatch,
				Message: fmt.Sprintf("slide %d is section %d but its authored numeric label is %q; use %q or remove the label and let json2pptx number sections automatically", slideIndex+1, sectionIndex, actual, expected),
				Fix: &patterns.FixSuggestion{Kind: "provide_value", Params: map[string]any{
					"path":          fmt.Sprintf("/slides/%d/content/%d/text_value", slideIndex, contentIndex),
					"value":         expected,
					"expected":      expected,
					"actual":        actual,
					"section_index": sectionIndex,
					"slide_index":   slideIndex,
					"content_index": contentIndex,
				}},
			},
			Action: "refuse",
		})
	}
	return out
}

func normalizeDecimalLabel(value string) string {
	normalized := strings.TrimLeft(value, "0")
	if normalized == "" {
		return "0"
	}
	return normalized
}

// authoredSectionLabel returns the first value occupying the resolved section
// number slot. Dedicated section-number aliases win; templates without that
// slot use the body placeholder, matching slideinfer.InjectSectionNumber.
func authoredSectionLabel(content []deckinput.ContentInput, layout *types.LayoutMetadata) (int, string, bool) {
	dedicated := layout != nil && slideinfer.LayoutHasSectionNumberPlaceholder(*layout)
	for i := range content {
		item := &content[i]
		isTarget := placeholderrole.IsSectionNumberAlias(item.PlaceholderID)
		if !isTarget {
			id := strings.ToLower(item.PlaceholderID)
			isTarget = strings.Contains(id, "section") && strings.Contains(id, "number")
		}
		if dedicated && !isTarget {
			continue
		}
		if !dedicated && item.PlaceholderID != "body" && !isTarget {
			continue
		}
		value := strings.TrimSpace(contentItemText(item))
		if value != "" {
			return i, value, true
		}
	}
	return 0, "", false
}

// CollectSubstanceFindings returns the content-substance findings for a deck:
// placeholder copy, missing titles, near-empty slides and deck monotony.
func CollectSubstanceFindings(input *deckinput.PresentationInput, layouts ...types.LayoutMetadata) []patterns.FitFinding {
	if input == nil || len(input.Slides) == 0 {
		return nil
	}
	var findings []patterns.FitFinding
	weak := collectPlaceholderContentFindings(input)
	if input.AllowPlaceholderText {
		for i := range weak {
			weak[i].Action = "review"
		}
	}
	findings = append(findings, weak...)
	findings = append(findings, CollectSlideSubstanceFindings(input, layouts...)...)
	findings = append(findings, CollectMonotonyFindings(input, layouts...)...)
	findings = append(findings, CollectChartLegibilityFindings(input)...)
	return findings
}

// --- placeholder copy ---

// placeholderPhrases are fragments that only appear in exemplar copy. Matched
// case-insensitively anywhere in a string.
var placeholderPhrases = []string{
	"lorem ipsum",
	"dolor sit amet",
	"consectetur adipiscing",
	"click to add",
	"presentation title",
	"subtitle goes here",
	"title goes here",
	"your text here",
	"body text here",
	"placeholder text",
	"sample text",
}

// placeholderWholeValues are strings that are placeholders when they are the
// WHOLE value — "TBD" inside a sentence is a real statement about a date, but a
// KPI whose value is "TBD" has no number yet.
var placeholderWholeValues = map[string]bool{
	"tbd":        true,
	"tba":        true,
	"todo":       true,
	"n/a":        true,
	"xx":         true,
	"xx%":        true,
	"xxx":        true,
	"x%":         true,
	"$x":         true,
	"$xx":        true,
	"$x.xm":      true,
	"$xxm":       true,
	"###":        true,
	"???":        true,
	"your title": true,
}

// exemplarLabelRE matches a pattern's own exemplar labels — "Card 1",
// "Description 2", "Metric 3" — as a WHOLE value. A real slide's "Option 1:
// direct sales team in Berlin" carries more than the label, so it does not
// match (go-slide-creator-7ucp asked for the exemplar values to be covered).
var exemplarLabelRE = regexp.MustCompile(`^(card|description|item|metric|feature|benefit|point|bullet|column|row|label|heading|title|kpi|value)\s+\d+$`)

// placeholderNumberRE matches masked numbers like "XX%", "$X.XM", "X,XXX" —
// the shape a value takes before anyone has filled it in.
var placeholderNumberRE = regexp.MustCompile(`^[$€£]?[xX#?]+([.,][xX#?]+)*\s?[%kKmMbB]?$`)

// slideWalkPathRE pulls the slide index out of a textwalk accessor path.
var slideWalkPathRE = regexp.MustCompile(`^slides\[(\d+)\]`)

// structuralKeys are JSON keys whose strings identify STRUCTURE, not content:
// a placeholder called "subtitle" or a shape whose geometry is "rect" says
// nothing about what the slide claims. Walking every string without this
// exclusion flagged a legitimate deck because one of its placeholders is
// literally named "subtitle" (go-slide-creator-q7ar).
var structuralKeys = map[string]bool{
	"placeholder_id": true, "type": true, "kind": true, "name": true,
	"slide_type": true, "layout_id": true, "id": true, "ref": true,
	"geometry": true, "fill": true, "color": true, "text_color": true,
	"border_color": true, "accent": true, "style": true, "align": true,
	"anchor": true, "takeaway_placement": true, "transition": true, "transition_speed": true, "build": true,
	"font": true, "font_family": true, "template": true, "icon": true,
	"path": true, "url": true, "image": true, "svg_data": true, "role": true,
	"variant": true, "direction": true, "shape": true, "marker": true,
	"format": true, "unit_position": true, "viewing_mode": true,
	"design_mode": true, "accent_strategy": true, "archetype": true,
	"axis": true, // an annotation's axis: "x" is not exemplar copy (go-slide-creator-a9jid)
}

// isStructuralPath reports whether a walked string is a structural identifier
// rather than authored copy.
func isStructuralPath(path string) bool {
	last := path
	if i := strings.LastIndex(path, "."); i >= 0 {
		last = path[i+1:]
	}
	// Strip an array index so "bullets_value[2]" resolves to "bullets_value".
	if i := strings.IndexByte(last, '['); i >= 0 {
		last = last[:i]
	}
	return structuralKeys[last]
}

// collectPlaceholderContentFindings reports exemplar copy anywhere in the deck —
// titles, bullets, pattern values, grid cells — one finding per slide naming
// the offending strings.
func collectPlaceholderContentFindings(input *deckinput.PresentationInput) []patterns.FitFinding {
	hits := map[int][]string{}
	order := []int{}
	textwalk.Strings(input, func(value, path string) {
		if isStructuralPath(path) || !isPlaceholderCopy(value) || isEmptyCellValue(value, path) {
			return
		}
		idx := slideIndexFromWalkPath(path)
		if idx < 0 {
			return
		}
		if len(hits[idx]) == 0 {
			order = append(order, idx)
		}
		if len(hits[idx]) < 3 && !slices.Contains(hits[idx], value) {
			hits[idx] = append(hits[idx], value)
		}
	})

	var out []patterns.FitFinding
	for _, idx := range order {
		samples := hits[idx]
		quoted := make([]string, len(samples))
		for i, s := range samples {
			quoted[i] = fmt.Sprintf("%q", TruncateForMessage(s, 48))
		}
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: slidepath.Slide(idx),
				Code: patterns.ErrCodeWeakContent,
				Message: fmt.Sprintf("slide %d still carries exemplar copy (%s) — replace it with the deck's real content before shipping",
					idx+1, strings.Join(quoted, ", ")),
				Fix: &patterns.FixSuggestion{
					Kind:   "replace_placeholder",
					Params: map[string]any{"samples": ToAnySlice(samples)},
				},
			},
			Action: "refuse",
		})
	}
	return out
}

// emptyCellValues are whole-value cell entries that say "no figure here" or
// mark a cell: legitimate in a table or matrix, where n/a is an answer
// (go-slide-creator-sr5rg). Elsewhere (a KPI value, a bullet) they stay
// placeholders.
var emptyCellValues = map[string]bool{
	"n/a": true, "na": true, "none": true, "-": true, "\u2013": true, "\u2014": true, "x": true,
}

// cellPathMarkers identify a walked path as a table or matrix cell.
var cellPathMarkers = []string{".table.rows[", ".table_value.rows[", ".scores[", ".pattern.values.rows["}

// isEmptyCellValue reports whether value is an n/a-style entry in a table or
// matrix cell.
func isEmptyCellValue(value, path string) bool {
	if !emptyCellValues[strings.ToLower(strings.TrimSpace(value))] {
		return false
	}
	for _, m := range cellPathMarkers {
		if strings.Contains(path, m) {
			return true
		}
	}
	return false
}

// isPlaceholderCopy reports whether a string is exemplar copy rather than
// content.
func isPlaceholderCopy(value string) bool {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return false
	}
	// A lone "#" is the numbering column's header, not a masked number
	// (go-slide-creator-x3w0c).
	if trimmed == "#" {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, phrase := range placeholderPhrases {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	if placeholderWholeValues[lower] {
		return true
	}
	if exemplarLabelRE.MatchString(lower) {
		return true
	}
	// A masked number is only a placeholder as a whole value; "X" inside prose
	// is a variable name, not an unfilled field.
	return len(trimmed) <= 8 && placeholderNumberRE.MatchString(trimmed)
}

// --- per-slide substance ---

// MinSlideWords is the fewest words a content slide can carry and still say
// something. Below it the slide is a heading with nothing under it.
const MinSlideWords = 8

// CollectSlideSubstanceFindings reports content slides with no title and
// content slides that carry almost no text.
func CollectSlideSubstanceFindings(input *deckinput.PresentationInput, layouts ...types.LayoutMetadata) []patterns.FitFinding {
	var out []patterns.FitFinding
	// A deck whose every slide is content-free is not a deck to grade: it is
	// almost always a DeckSpec handed to a deckinput.PresentationInput tool. Say that
	// once, rather than reporting each slide as empty (go-slide-creator-q7ar).
	if allSlidesContentFree(input) {
		return append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: slidepath.Slide(0),
				Code: patterns.ErrCodeSlideNearlyEmpty,
				Message: fmt.Sprintf("none of the %d slides carry content this tool recognises — every slide would render blank; if this JSON is a DeckSpec (kind / points / takeaway), compile it with validate_deck_spec + render_deck_spec, whose findings describe the spec itself",
					len(input.Slides)),
				Fix: &patterns.FixSuggestion{
					Kind:   "provide_value",
					Params: map[string]any{"path": "slides[].content", "value": "<content items, or compile the DeckSpec first>"},
				},
			},
			Action: "review",
		})
	}

	for si, slide := range input.Slides {
		if isContentFreeSlide(slide) && !pageFillsLayout(slide, layouts) {
			// Not "empty by design": an authored blank slide sets slide_type.
			// A slide with nothing the engine recognises renders blank — which
			// is also what a DeckSpec looks like when it is handed to a
			// deckinput.PresentationInput tool by mistake (go-slide-creator-q7ar).
			out = append(out, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: slidepath.Slide(si),
					Code: patterns.ErrCodeSlideNearlyEmpty,
					Message: fmt.Sprintf("slide %d carries no content the engine recognises — it renders blank; if this JSON is a DeckSpec (kind / points / takeaway), compile it with validate_deck_spec + render_deck_spec instead",
						si+1),
					Fix: &patterns.FixSuggestion{
						Kind:   "provide_value",
						Params: map[string]any{"path": "content", "value": "<the slide's content items>"},
					},
				},
				Action: "review",
			})
			continue
		}
		if !SlideCarriesArgument(slide, layouts...) {
			continue
		}
		headlineRenders := strings.TrimSpace(slide.Headline) != "" && slideinfer.IsBlankCanvasLayout(slide.LayoutID, layouts)
		if _, title := slideinfer.ExtractTitleText(slide); title == "" && patternTitleValue(slide) == "" && !headlineRenders && !titleSlotAbsent(slide, layouts) && !pageLayoutHasNoTitle(slide, layouts) {
			fixPath := "title"
			if slideinfer.IsBlankCanvasLayout(slide.LayoutID, layouts) {
				fixPath = "headline"
			}
			out = append(out, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: slidepath.Slide(si),
					Code: patterns.ErrCodeMissingTitle,
					Message: fmt.Sprintf("slide %d has no title — the audience cannot tell what it is about, and the deck has no navigable structure",
						si+1),
					Fix: &patterns.FixSuggestion{
						Kind:   "provide_value",
						Params: map[string]any{"path": fixPath, "value": "<the point this slide makes>"},
					},
				},
				Action: "review",
			})
		}
		if HasNonTextContent(slide) || titleOnlyLayout(slide, layouts) || pageFillsLayout(slide, layouts) {
			continue
		}
		words := SlideBodyWordCount(slide)
		if titleOnlyLayoutOf(slide, layouts) != nil {
			// A title-only layout has nowhere for body copy: its statement is
			// the takeaway line under the heading.
			words += countWords(slide.Takeaway)
		}
		if words < MinSlideWords {
			out = append(out, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path: slidepath.Slide(si),
					Code: patterns.ErrCodeSlideNearlyEmpty,
					Message: fmt.Sprintf("slide %d carries %d word(s) of body content (minimum %d) — it reads as a heading with nothing under it; add the substance or merge it into a neighbouring slide",
						si+1, words, MinSlideWords),
					Fix: &patterns.FixSuggestion{
						Kind:   "add_items",
						Params: map[string]any{"current_words": words, "min_words": MinSlideWords},
					},
				},
				Action: "review",
			})
		}
	}
	return out
}

// pageLayoutOf returns the layout a layout_page slide was bound to, nil for any
// other slide: the author named that layout, so what the layout offers decides
// what the slide can be asked to carry.
func pageLayoutOf(slide deckinput.SlideInput, layouts []types.LayoutMetadata) *types.LayoutMetadata {
	if slide.SemanticKind != "layout_page" || slide.LayoutID == "" {
		return nil
	}
	return slideinfer.FindLayoutByID(layouts, slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts))
}

// pageLayoutHasNoTitle reports a layout_page slide on a layout with no title
// placeholder, whatever the rest of the template offers: the page is the
// layout's design and has nowhere to write a title
// (go-slide-creator-6zkh0). A raw slide on such a layout in a template that
// has titles still lacks one (go-slide-creator-o212b).
func pageLayoutHasNoTitle(slide deckinput.SlideInput, layouts []types.LayoutMetadata) bool {
	l := pageLayoutOf(slide, layouts)
	return l != nil && !layoutHasTitle(l)
}

// pageFillsLayout reports a layout_page slide whose layout cannot hold
// MinSlideWords of text in any box besides the title (a Blank, a title-only or
// a stat page with a 25-character box): filling every box the layout offers is
// as full as the page can be, so a word count says nothing about it
// (go-slide-creator-7hvey). A box whose capacity is unknown counts as able to
// hold the text.
func pageFillsLayout(slide deckinput.SlideInput, layouts []types.LayoutMetadata) bool {
	l := pageLayoutOf(slide, layouts)
	if l == nil {
		return false
	}
	capacity := 0
	for _, ph := range l.Placeholders {
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderSubtitle:
			if ph.MaxChars <= 0 {
				return false
			}
			capacity += ph.MaxChars
		}
	}
	return capacity < MinSlideWords*avgWordChars
}

// avgWordChars is the characters a word takes with its space, for judging
// whether a box can hold MinSlideWords.
const avgWordChars = 6

// layoutHasTitle reports whether l carries a title placeholder.
func layoutHasTitle(l *types.LayoutMetadata) bool {
	for _, ph := range l.Placeholders {
		if ph.Type == types.PlaceholderTitle {
			return true
		}
	}
	return false
}

// titleSlotAbsent reports a slide on an explicit layout that has no title
// placeholder (an artwork page): the template gives it nowhere to put a title,
// so a missing one is the layout's shape, not the author's omission
// (go-slide-creator-pjtvk). The waiver holds only where no layout of the template has a title
// placeholder at all.
func titleSlotAbsent(slide deckinput.SlideInput, layouts []types.LayoutMetadata) bool {
	if slide.LayoutID == "" {
		return false
	}
	l := slideinfer.FindLayoutByID(layouts, slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts))
	if l == nil || layoutHasTitle(l) {
		return false
	}
	// Only a template with no title placeholder anywhere gives its slides no
	// title to miss; on a template that has titles an untitled slide on a
	// titleless layout still lacks one (go-slide-creator-o212b).
	return !slices.ContainsFunc(layouts, func(o types.LayoutMetadata) bool { return !o.Synthesized && layoutHasTitle(&o) })
}

// titleOnlyLayout reports a slide on an explicit layout whose only content
// slot is its title AND whose role is a cover, section divider or closing: used
// as designed such a page carries no body words, and a word count says nothing
// about it (go-slide-creator-giizb). The waiver is by layout role, never by the
// bare fact that the layout has only a title: a content slide with nothing but
// a heading is empty whatever its layout, unless a pattern, grid or picture is
// drawn on it (go-slide-creator-pibr8).
func titleOnlyLayout(slide deckinput.SlideInput, layouts []types.LayoutMetadata) bool {
	l := titleOnlyLayoutOf(slide, layouts)
	return l != nil && layoutRoleHasNoBody(l)
}

// titleOnlyLayoutOf returns the explicit layout of the slide when its only
// content slot is its title, whatever its role.
func titleOnlyLayoutOf(slide deckinput.SlideInput, layouts []types.LayoutMetadata) *types.LayoutMetadata {
	if slide.LayoutID == "" {
		return nil
	}
	l := slideinfer.FindLayoutByID(layouts, slideinfer.CanonicalGridLayoutID(slide.LayoutID, layouts))
	if l == nil || !layoutHasTitle(l) {
		return nil
	}
	for _, ph := range l.Placeholders {
		switch ph.Type {
		case types.PlaceholderBody, types.PlaceholderContent, types.PlaceholderImage,
			types.PlaceholderChart, types.PlaceholderTable, types.PlaceholderSubtitle:
			return nil
		}
	}
	return l
}

// layoutRoleHasNoBody reports a cover, section divider or closing layout.
func layoutRoleHasNoBody(l *types.LayoutMetadata) bool {
	switch template.EffectiveCanonicalType(l) {
	case types.CanonicalLayoutTitleSlide, types.CanonicalLayoutSectionDivider, types.CanonicalLayoutClosing:
		return true
	}
	return false
}

// allSlidesContentFree reports a deck in which no slide carries anything the
// engine can render.
func allSlidesContentFree(input *deckinput.PresentationInput) bool {
	for _, slide := range input.Slides {
		if !isContentFreeSlide(slide) {
			return false
		}
	}
	return len(input.Slides) > 0
}

// isContentFreeSlide reports a slide that carries nothing the engine can
// render: no content items, no pattern, no grid, no compose, and no explicit
// slide_type saying it is deliberately blank.
func isContentFreeSlide(slide deckinput.SlideInput) bool {
	if slide.SlideType != "" || slide.Background != nil {
		return false
	}
	return len(slide.Content) == 0 && slide.Pattern == nil && slide.ShapeGrid == nil && slide.Compose == nil
}

// SlideCarriesArgument reports whether a slide is expected to make a point.
// Title, section and blank slides are chrome, not argument.
func SlideCarriesArgument(slide deckinput.SlideInput, layouts ...types.LayoutMetadata) bool {
	switch types.SlideType(slide.SlideType) {
	case types.SlideTypeTitle, types.SlideTypeSection:
		return false
	case types.SlideTypeBlank:
		return hasArgumentContent(slide)
	}
	if slide.SlideType == "" {
		switch slideinfer.InferSlideType(slide, layouts...) {
		case types.SlideTypeTitle:
			// A pattern, grid or compose tree on a blank canvas has no body
			// text, so it infers as a title slide; it is an argument canvas
			// that needs a headline (go-slide-creator-dychf).
			return slideinfer.IsBlankCanvasLayout(slide.LayoutID, layouts) &&
				(slide.Pattern != nil || slide.ShapeGrid != nil || slide.Compose != nil || slide.Stencil != nil)
		case types.SlideTypeSection:
			return false
		case types.SlideTypeBlank:
			return hasArgumentContent(slide)
		}
	}
	return true
}

func hasArgumentContent(slide deckinput.SlideInput) bool {
	return len(slide.Content) > 0 || slide.ShapeGrid != nil || slide.Pattern != nil ||
		slide.Compose != nil || slide.Stencil != nil || len(slide.Overlays) > 0 || slide.Background != nil
}

// HasNonTextContent reports whether the slide carries a chart, diagram, table,
// image or grid — content a word count says nothing about.
func HasNonTextContent(slide deckinput.SlideInput) bool {
	if slide.ShapeGrid != nil || slide.Pattern != nil || slide.Compose != nil || slide.Stencil != nil {
		return true
	}
	for _, item := range slide.Content {
		switch item.Type {
		case "chart", "diagram", "table", "image":
			return true
		}
	}
	return false
}

// SlideBodyWordCount counts the words in a slide's non-title text content.
func SlideBodyWordCount(slide deckinput.SlideInput) int {
	words := 0
	for i := range slide.Content {
		item := &slide.Content[i]
		if slideinfer.IsHeadlinePlaceholderID(item.PlaceholderID) {
			continue
		}
		words += countWords(contentItemText(item))
	}
	return words
}

// contentItemText flattens a content item's authored text.
func contentItemText(item *deckinput.ContentInput) string {
	var b strings.Builder
	if item.TextValue != nil {
		b.WriteString(*item.TextValue)
		b.WriteString(" ")
	}
	if item.BulletsValue != nil {
		b.WriteString(strings.Join(*item.BulletsValue, " "))
		b.WriteString(" ")
	}
	if bab := item.BodyAndBulletsValue; bab != nil {
		b.WriteString(bab.Body + " " + strings.Join(bab.Bullets, " ") + " " + bab.TrailingBody + " ")
	}
	if bl := item.BodyAndLeadValue; bl != nil {
		b.WriteString(bl.Lead + " " + strings.Join(bl.Bullets, " ") + " ")
	}
	if bg := item.BulletGroupsValue; bg != nil {
		b.WriteString(bg.Body + " ")
		for _, g := range bg.Groups {
			b.WriteString(g.Header + " " + g.Body + " " + strings.Join(g.Bullets, " ") + " ")
		}
		b.WriteString(bg.TrailingBody + " ")
	}
	if b.Len() == 0 {
		if resolved, err := item.ResolveValue(); err == nil {
			if s, ok := resolved.(string); ok {
				b.WriteString(s)
			}
		}
	}
	return b.String()
}

// patternTitleValue returns a title carried inside a pattern's values, which is
// how several patterns author their headline.
func patternTitleValue(slide deckinput.SlideInput) string {
	if slide.Pattern == nil {
		return ""
	}
	title := ""
	textwalk.Strings(slide.Pattern, func(value, path string) {
		if title != "" {
			return
		}
		if strings.HasSuffix(path, "values.title") || strings.HasSuffix(path, "values.headline") {
			title = strings.TrimSpace(value)
		}
	})
	return title
}

// --- deck monotony ---

// monotonyRunReview is the run length at which repeating one slide shape reads
// as monotony; monotonyRunRefuse is where the deck is a spreadsheet in slide
// form.
const (
	monotonyRunReview = 4
	monotonyRunRefuse = 6
)

// CollectMonotonyFindings reports runs of consecutive slides built the same way.
// The composition analysis already computed this signal; the score threw it
// away, so eight identical KPI slides scored 100 (go-slide-creator-q7ar).
func CollectMonotonyFindings(input *deckinput.PresentationInput, layouts ...types.LayoutMetadata) []patterns.FitFinding {
	var out []patterns.FitFinding
	runStart, runShape := -1, ""
	// runUnits counts the run's exhibits: the parts of a continued slide
	// ("(1/2)", "(2/2)", "(cont.)") are one, so a table split across two
	// slides as SEMANTIC_DENSITY advises is not two table slides
	// (go-slide-creator-xy51l).
	runUnits, prevTitle := 0, ""
	runVisuals := map[string]bool{}
	flush := func(end int) {
		if runStart < 0 {
			return
		}
		runLen := runUnits
		if runLen < monotonyRunReview || runShape == "" {
			return
		}
		action := "review"
		// A run of chart / diagram slides whose visuals differ (bar, line,
		// pie, funnel…) does not read as one long slide the way six identical
		// bullet lists do; the charts showcase was refused for "6 consecutive
		// chart slides" (go-slide-creator-fabz4). It stays an advisory; only
		// a run of the SAME visual type blocks.
		if runLen >= monotonyRunRefuse && len(runVisuals) <= 1 {
			action = "refuse"
		}
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: slidepath.Slide(runStart),
				Code: patterns.ErrCodeDeckMonotony,
				Message: fmt.Sprintf("slides %d-%d are all %s — %d consecutive slides with the same shape read as one long slide; vary the visual family or merge them",
					runStart+1, end, runShape, runLen),
				Fix: &patterns.FixSuggestion{
					Kind: "swap_pattern",
					Params: map[string]any{
						"run_length":  runLen,
						"slide_range": []any{runStart, end - 1},
						"shape":       runShape,
					},
				},
			},
			Action: action,
		})
	}
	// Appendix back matter is reference material, not the argument: a run of
	// backup tables is not monotony (go-slide-creator-khzni).
	backMatter := slideinfer.DeckBackMatter(input.Slides, layouts)
	classes := resolvedLayoutClasses(input, layouts)
	for i, slide := range input.Slides {
		shape := slideShapeKey(slide, classes[i], layouts)
		if backMatter[i] {
			shape = ""
		}
		_, title := slideinfer.ExtractTitleText(slide)
		if shape != runShape {
			flush(i)
			runStart, runShape = i, shape
			runUnits = 0
			runVisuals = map[string]bool{}
		}
		if runUnits == 0 || !(IsSplitContinuation(slide) || rhythm.Continues(prevTitle, title)) {
			runUnits++
		}
		prevTitle = title
		for _, v := range slideVisualTypes(slide) {
			runVisuals[v] = true
		}
	}
	flush(len(input.Slides))
	return out
}

// slideVisualTypes lists the chart and diagram types a slide's content
// carries ("chart:bar", "diagram:timeline").
func slideVisualTypes(slide deckinput.SlideInput) []string {
	var out []string
	for i := range slide.Content {
		item := &slide.Content[i]
		switch {
		case item.ChartValue != nil && item.ChartValue.Type != "":
			out = append(out, "chart:"+string(item.ChartValue.Type))
		case item.DiagramValue != nil && item.DiagramValue.Type != "":
			out = append(out, "diagram:"+item.DiagramValue.Type)
		}
	}
	return out
}

// SlideShapeKey describes how a slide is built — the pattern name, else the
// content types it carries. Chrome slides return "" so they never form a run.
func SlideShapeKey(slide deckinput.SlideInput, layouts ...types.LayoutMetadata) string {
	class := ""
	if l := LayoutForSlideResolved(&slide, layouts); l != nil {
		class = slideDesignClass(slide, l.ID, rhythm.LayoutClasses(layouts), layouts)
	}
	return slideShapeKey(slide, class, layouts)
}

// slideDesignClass is the design a slide drawn on layout id belongs to: the
// layout's geometry class, except that a slide filling only a title and one
// text body is told apart by its title box alone (go-slide-creator-kpse0).
func slideDesignClass(slide deckinput.SlideInput, id string, classes map[string]string, layouts []types.LayoutMetadata) string {
	var kinds []string
	for i := range slide.Content {
		item := &slide.Content[i]
		if slideinfer.IsHeadlinePlaceholderID(item.PlaceholderID) || item.Type == "" {
			continue
		}
		kinds = append(kinds, item.Type)
	}
	if rhythm.FillsOneTextBody(kinds) {
		return "text-body, title like " + rhythm.TitleClasses(layouts)[id]
	}
	return classes[id]
}

// resolvedLayoutClasses names the design (rhythm.LayoutClasses) of the layout
// each slide lands on, the explicit layout_id or the one the engine selects.
func resolvedLayoutClasses(input *deckinput.PresentationInput, layouts []types.LayoutMetadata) []string {
	out := make([]string, len(input.Slides))
	if len(layouts) == 0 {
		return out
	}
	classes := rhythm.LayoutClasses(layouts)
	for i, l := range PredictSlideLayouts(input, layouts) {
		if l != nil {
			out[i] = slideDesignClass(input.Slides[i], l.ID, classes, layouts)
		}
	}
	return out
}

func slideShapeKey(slide deckinput.SlideInput, layoutClass string, layouts []types.LayoutMetadata) string {
	if !SlideCarriesArgument(slide, layouts...) {
		return ""
	}
	if slide.Pattern != nil && slide.Pattern.Name != "" {
		return "pattern " + slide.Pattern.Name
	}
	if slide.Compose != nil {
		return ""
	}
	types := make([]string, 0, len(slide.Content))
	for i := range slide.Content {
		item := &slide.Content[i]
		if slideinfer.IsHeadlinePlaceholderID(item.PlaceholderID) || item.Type == "" {
			continue
		}
		if !slices.Contains(types, item.Type) {
			types = append(types, item.Type)
		}
	}
	if len(types) == 0 {
		return ""
	}
	// A slide on a template's own layout is a different design from one on
	// another layout: eight picture slides on eight layouts are not one long
	// slide (go-slide-creator-2rlkw). The design is the RESOLVED layout's
	// placeholder geometry, never the layout_id the author did or did not
	// write: identical output gets an identical verdict (go-slide-creator-rp0cu,
	// go-slide-creator-u2xzy).
	if layoutClass != "" {
		return strings.Join(types, "+") + " slides on layout " + layoutClass
	}
	return strings.Join(types, "+") + " slides"
}

// --- helpers ---

func slideIndexFromWalkPath(path string) int {
	m := slideWalkPathRE.FindStringSubmatch(path)
	if m == nil {
		return -1
	}
	idx := 0
	for _, c := range m[1] {
		idx = idx*10 + int(c-'0')
	}
	return idx
}

func ToAnySlice(in []string) []any {
	out := make([]any, len(in))
	for i, s := range in {
		out[i] = s
	}
	return out
}

func TruncateForMessage(s string, max int) string {
	runes := []rune(strings.TrimSpace(s))
	if len(runes) <= max {
		return string(runes)
	}
	return string(runes[:max-1]) + "…"
}

// --- chart legibility ---

// Category ceilings a reader can actually follow. The general ceiling sits
// below svggen's own "label thinning at 15+ categories" behaviour: by the time
// the renderer starts dropping labels, the chart has stopped being readable.
// The long-label ceiling catches the other failure mode — a dozen categories
// whose names are full site or product names, which the renderer rotates and
// truncates into a hedge.
const (
	chartMaxCategories       = 12
	ChartMaxSliceCategories  = 7
	chartLongLabelCategories = 8
	chartLongLabelMeanChars  = 24
)

// CollectChartLegibilityFindings reports charts with more categories than a
// reader can follow. A 14-site bar chart with 40-character site names renders as
// an unreadable hedge, and nothing in the score saw it (go-slide-creator-q7ar).
func CollectChartLegibilityFindings(input *deckinput.PresentationInput) []patterns.FitFinding {
	var out []patterns.FitFinding
	for si := range input.Slides {
		slide := &input.Slides[si]
		for ci := range slide.Content {
			item := &slide.Content[ci]
			if item.Type != "chart" || item.ChartValue == nil {
				continue
			}
			labels := ChartCategoryLabels(item.ChartValue)
			if len(labels) == 0 {
				continue
			}
			ceiling, why := ChartCategoryCeiling(string(item.ChartValue.Type), labels)
			if len(labels) <= ceiling {
				continue
			}
			msg := fmt.Sprintf("slide %d: %s chart has %d categories (%s) — the labels are thinned or rotated into an unreadable band; keep the top %d and group the rest, or split the chart",
				si+1, item.ChartValue.Type, len(labels), why, ceiling)
			params := map[string]any{
				"current_categories": len(labels),
				"max_categories":     ceiling,
			}
			if isPieChartType(string(item.ChartValue.Type)) {
				msg = fmt.Sprintf("slide %d: %s has %d slices (%s) — a pie reads only up to %d; use a bar chart (type bar; sorted, labelled) for this many categories, or keep the top %d slices and group the rest into \"Other\"",
					si+1, item.ChartValue.Type, len(labels), why, ceiling, ceiling-1)
				params["use_type"] = "bar"
			}
			out = append(out, patterns.FitFinding{
				ValidationError: patterns.ValidationError{
					Path:    slidepath.ContentIndex(si, ci),
					Code:    patterns.ErrCodeChartOverloaded,
					Message: msg,
					Fix: &patterns.FixSuggestion{
						Kind:   "reduce_items",
						Params: params,
					},
				},
				Action: "review",
			})
		}
	}
	return out
}

// ChartCategoryCeiling returns the readable category ceiling for a chart type
// and its labels, plus the reason that ceiling applies.
func ChartCategoryCeiling(chartType string, labels []string) (int, string) {
	// The authored type is the _chart form (pie_chart, donut_chart) that
	// RULES.md mandates; matching only the bare form let an 8-slice pie fall
	// through to the 12-category ceiling (go-slide-creator-ihlsr).
	if isPieChartType(chartType) {
		return ChartMaxSliceCategories, "slices below a few percent cannot be labelled"
	}
	total := 0
	for _, l := range labels {
		total += len([]rune(l))
	}
	if mean := total / len(labels); mean >= chartLongLabelMeanChars && chartLongLabelCategories < chartMaxCategories {
		return chartLongLabelCategories, fmt.Sprintf("labels average %d characters", mean)
	}
	return chartMaxCategories, "beyond what an axis can label"
}

// isPieChartType reports whether a chart type is a pie or donut in any of its
// spellings (pie, pie_chart, donut, donut_chart, doughnut).
func isPieChartType(chartType string) bool {
	switch strings.TrimSuffix(strings.ToLower(strings.TrimSpace(chartType)), "_chart") {
	case "pie", "donut", "doughnut":
		return true
	}
	return false
}

// chartDirectiveKeys are flat-map data keys that steer the chart rather than
// name a category (data.highlight / sort / orientation / data_labels /
// group_small_below_pct / y_min / y_max).
var chartDirectiveKeys = map[string]bool{
	"highlight": true, "sort": true, "orientation": true, "data_labels": true, "group_small_below_pct": true,
	"y_min": true, "y_max": true,
}

// ChartCategoryLabels returns the category labels of a chart in whichever shape
// it was authored.
func ChartCategoryLabels(chart *types.ChartSpec) []string { //nolint:staticcheck // ChartSpec is deprecated but still the authored chart shape
	if chart == nil {
		return nil
	}
	source := chart.Data
	if len(chart.TimeData) > 0 {
		source = chart.TimeData
	}
	// The structured form — {categories: [...], series: [...]} — is the one
	// SKILL.md documents and every data-format hint recommends, and it has to
	// be read BEFORE DataOrder: for that shape the decoder records the map's
	// own key order, so DataOrder is ["categories", "values"] and a 15-slice
	// pie counted as TWO categories. The legibility ceiling was blind to
	// exactly the wide datasets it exists for (go-slide-creator-r87g).
	if cats, ok := chartCategoryList(source["categories"]); ok {
		return cats
	}
	if len(chart.DataOrder) > 0 {
		labels := make([]string, 0, len(chart.DataOrder))
		for _, k := range chart.DataOrder {
			if !chartDirectiveKeys[k] {
				labels = append(labels, k)
			}
		}
		return labels
	}
	labels := make([]string, 0, len(source))
	for k := range source {
		if !chartDirectiveKeys[k] {
			labels = append(labels, k)
		}
	}
	sort.Strings(labels)
	return labels
}

// chartCategoryList reads a structured categories array, reporting false when
// the value is not one.
func chartCategoryList(v any) ([]string, bool) {
	raw, ok := v.([]any)
	if !ok || len(raw) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(raw))
	for _, e := range raw {
		switch t := e.(type) {
		case string:
			out = append(out, t)
		default:
			out = append(out, fmt.Sprintf("%v", t))
		}
	}
	return out, true
}
