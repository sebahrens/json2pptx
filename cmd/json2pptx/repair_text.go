package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
)

// ellipsis marks truncated text, matching reduce_cell_text's single U+2026.
const ellipsis = "\u2026"

// minBulletWords / minBulletChars are the floors a proportional trim respects: a
// bullet cut below them is a fragment, not a shorter bullet.
const (
	minBulletWords = 4
	minBulletChars = 24
)

// reduceTextBudget is the budget a reduce_text directive asks for. Findings
// express the same limit three ways — BODY_TOO_LONG in words, cell/placeholder
// overflow in chars (max_chars), bullet-count findings in items — and before
// go-slide-creator-9zof only max_items and max_length were honored, so
// BODY_TOO_LONG's own next_tool_call
// (repair_slide{reduce_text, {current_words, max_words}}) applied nothing and
// reported "no text content found to reduce on this slide".
type reduceTextBudget struct {
	maxItems int
	maxWords int
	maxChars int
	confirm  bool
}

func newReduceTextBudget(params map[string]any) reduceTextBudget {
	chars := intParam(params, "max_length")
	if chars <= 0 {
		// Cell and placeholder overflow findings carry max_chars.
		chars = intParam(params, "max_chars")
	}
	return reduceTextBudget{
		maxItems: intParam(params, "max_items"),
		maxWords: intParam(params, "max_words"),
		maxChars: chars,
		confirm:  boolParam(params, "confirm_semantic_change", false),
	}
}

// active reports whether the directive asks for anything at all.
func (b reduceTextBudget) active() bool {
	return b.maxItems > 0 || b.maxWords > 0 || b.maxChars > 0
}

// applyReduceText trims text, bullets, body_and_bullets and bullet_groups on a
// slide to a max_items / max_words / max_chars budget.
// When params["path"] is set (e.g. "/slides/0/content/body"), only the matching
// content item is targeted; otherwise all content on the slide is processed.
func applyReduceText(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	slide := &input.Slides[slideIdx]
	targetPath := stringParam(params, "path", "")
	budget := newReduceTextBudget(params)
	if !budget.active() {
		return appliedFix{Kind: "reduce_text", Applied: false, Message: "no budget given: set max_words, max_chars (alias max_length), or max_items"}
	}

	modified := false
	for i := range slide.Content {
		ci := &slide.Content[i]
		if targetPath != "" && !contentMatchesPath(slideIdx, i, ci.PlaceholderID, targetPath) {
			continue
		}
		changed, refusal := reduceContentItem(ci, budget)
		if refusal != nil {
			return *refusal
		}
		if changed {
			modified = true
		}
	}

	if modified {
		return appliedFix{Kind: "reduce_text", Applied: true}
	}
	return reduceTextNoTarget(slide, slideIdx, targetPath, params)
}

// reduceContentItem applies the budget to one content item, returning whether it
// changed and a refusal when trimming would drop a protected fact.
func reduceContentItem(ci *ContentInput, b reduceTextBudget) (bool, *appliedFix) {
	modified := false

	if ci.BulletsValue != nil {
		trimmed, changed, refusal := reduceBulletList(*ci.BulletsValue, b)
		if refusal != nil {
			return false, refusal
		}
		if changed {
			ci.BulletsValue = &trimmed
			modified = true
		}
	}

	if bab := ci.BodyAndBulletsValue; bab != nil {
		trimmed, changed, refusal := reduceBulletList(bab.Bullets, b)
		if refusal != nil {
			return false, refusal
		}
		if changed {
			bab.Bullets = trimmed
			modified = true
		}
		if body, changed, refusal := reduceParagraph(bab.Body, b); refusal != nil {
			return false, refusal
		} else if changed {
			bab.Body = body
			modified = true
		}
	}

	if bg := ci.BulletGroupsValue; bg != nil {
		if b.maxItems > 0 && len(bg.Groups) > b.maxItems {
			// Dropping a whole group loses its header AND every bullet under it,
			// so it needs the same guard the bullet list has: max_items:3 on four
			// groups silently deleted the only one carrying a number
			// (go-slide-creator-sx53).
			if refusal := guardDroppedGroups(bg.Groups, b); refusal != nil {
				return false, refusal
			}
			bg.Groups = bg.Groups[:b.maxItems]
			modified = true
		}
		// A word/char budget applies across the groups' bullets, not to the
		// group count: dropping a whole group loses a heading and its points.
		for gi := range bg.Groups {
			trimmed, changed, refusal := reduceBulletList(bg.Groups[gi].Bullets, reduceTextBudget{
				maxWords: perGroupBudget(b.maxWords, len(bg.Groups)),
				maxChars: perGroupBudget(b.maxChars, len(bg.Groups)),
				confirm:  b.confirm,
			})
			if refusal != nil {
				return false, refusal
			}
			if changed {
				bg.Groups[gi].Bullets = trimmed
				modified = true
			}
		}
	}

	if ci.TextValue != nil {
		trimmed, changed, refusal := reduceParagraph(*ci.TextValue, b)
		if refusal != nil {
			return false, refusal
		}
		if changed {
			ci.TextValue = &trimmed
			modified = true
		}
	}

	return modified, nil
}

// perGroupBudget splits a slide-level budget across N bullet groups.
func perGroupBudget(total, groups int) int {
	if total <= 0 || groups <= 0 {
		return 0
	}
	per := total / groups
	if per < 1 {
		per = 1
	}
	return per
}

// guardDroppedGroups refuses a bullet_groups truncation that would remove a
// heading or bullet carrying a fact the kept groups do not already state.
func guardDroppedGroups(groups []BulletGroupInput, b reduceTextBudget) *appliedFix {
	if b.confirm || b.maxItems <= 0 || len(groups) <= b.maxItems {
		return nil
	}
	kept := bulletGroupsText(groups[:b.maxItems])
	dropped := bulletGroupsText(groups[b.maxItems:])
	if !losesProtectedFacts(kept+" "+dropped, kept) {
		return nil
	}
	return &appliedFix{
		Kind:    "reduce_text",
		Applied: false,
		Code:    "semantic_review_required",
		Message: fmt.Sprintf("dropping bullet groups %d-%d would remove a number, unit, negation, or qualifier — rewrite them shorter, move them to a second slide, or pass confirm_semantic_change", b.maxItems+1, len(groups)),
	}
}

// bulletGroupsText joins every heading and bullet in the given groups.
func bulletGroupsText(groups []BulletGroupInput) string {
	var parts []string
	for _, g := range groups {
		for _, text := range []string{g.GroupLabel, g.Header, g.Body} {
			if text != "" {
				parts = append(parts, text)
			}
		}
		parts = append(parts, g.Bullets...)
	}
	return strings.Join(parts, " ")
}

// reduceBulletList trims a bullet list to the budget. max_items cuts the list;
// a word or char budget is distributed across the surviving bullets in
// proportion to their length, so nine long bullets become nine short ones
// instead of two long ones — dropping seven bullets would lose seven points
// (go-slide-creator-9zof).
func reduceBulletList(items []string, b reduceTextBudget) ([]string, bool, *appliedFix) {
	if len(items) == 0 {
		return items, false, nil
	}
	out := append([]string(nil), items...)
	changed := false
	if b.maxItems > 0 && len(out) > b.maxItems {
		dropped := strings.Join(out[b.maxItems:], " ")
		kept := strings.Join(out[:b.maxItems], " ")
		if !b.confirm && losesProtectedFacts(kept+" "+dropped, kept) {
			return items, false, &appliedFix{
				Kind:    "reduce_text",
				Applied: false,
				Code:    "semantic_review_required",
				Message: fmt.Sprintf("dropping bullets %d-%d would remove a number, unit, negation, or qualifier — rewrite them shorter, move them to a second slide, or pass confirm_semantic_change", b.maxItems+1, len(out)),
			}
		}
		out = out[:b.maxItems]
		changed = true
	}

	total := 0
	for _, it := range out {
		total += len(strings.Fields(it))
	}
	if b.maxWords <= 0 || total <= b.maxWords {
		if b.maxChars > 0 {
			trimmed, charChanged, refusal := reduceBulletChars(out, b)
			if refusal != nil {
				return items, false, refusal
			}
			return trimmed, changed || charChanged, nil
		}
		return out, changed, nil
	}

	for i := range out {
		words := strings.Fields(out[i])
		if len(words) == 0 {
			continue
		}
		share := b.maxWords * len(words) / total
		if share < minBulletWords {
			share = minBulletWords
		}
		if share >= len(words) {
			continue
		}
		shortened := strings.Join(words[:share], " ") + ellipsis
		if !b.confirm && losesProtectedFacts(out[i], shortened) {
			return items, false, &appliedFix{
				Kind:    "reduce_text",
				Applied: false,
				Code:    "semantic_review_required",
				Message: fmt.Sprintf("trimming bullet %d from %d to %d words would remove a number, unit, negation, or qualifier — rewrite it shorter, split the slide, or pass confirm_semantic_change", i+1, len(words), share),
			}
		}
		out[i] = shortened
		changed = true
	}
	return out, changed, nil
}

// reduceBulletChars enforces a character budget across bullets the same way.
func reduceBulletChars(items []string, b reduceTextBudget) ([]string, bool, *appliedFix) {
	total := 0
	for _, it := range items {
		total += len([]rune(it))
	}
	if b.maxChars <= 0 || total <= b.maxChars {
		return items, false, nil
	}
	out := append([]string(nil), items...)
	changed := false
	for i := range out {
		runes := len([]rune(out[i]))
		if runes == 0 {
			continue
		}
		share := b.maxChars * runes / total
		if share < minBulletChars {
			share = minBulletChars
		}
		if share >= runes {
			continue
		}
		shortened := truncateWordsToChars(out[i], share)
		if !b.confirm && losesProtectedFacts(out[i], shortened) {
			return items, false, &appliedFix{
				Kind:    "reduce_text",
				Applied: false,
				Code:    "semantic_review_required",
				Message: fmt.Sprintf("trimming bullet %d to %d characters would remove a number, unit, negation, or qualifier — rewrite it shorter or pass confirm_semantic_change", i+1, share),
			}
		}
		out[i] = shortened
		changed = true
	}
	return out, changed, nil
}

// reduceParagraph trims a single body string to the word / char budget at a word
// boundary.
func reduceParagraph(text string, b reduceTextBudget) (string, bool, *appliedFix) {
	if strings.TrimSpace(text) == "" {
		return text, false, nil
	}
	trimmed, ok := shortenTitleAtWordBoundary(text, b.maxWords, b.maxChars)
	if !ok {
		return text, false, nil
	}
	if !b.confirm && losesProtectedFacts(text, trimmed) {
		return text, false, &appliedFix{
			Kind:    "reduce_text",
			Applied: false,
			Code:    "semantic_review_required",
			Message: "truncation would remove a number, unit, negation, or qualifier; recompose/split or explicitly confirm semantic change",
		}
	}
	return trimmed, true, nil
}

// truncateWordsToChars trims text to at most maxChars runes, cutting at a word
// boundary and appending an ellipsis.
func truncateWordsToChars(text string, maxChars int) string {
	if len([]rune(text)) <= maxChars {
		return text
	}
	words := strings.Fields(text)
	kept := words
	for len(kept) > 1 && len([]rune(strings.Join(kept, " ")))+1 > maxChars {
		kept = kept[:len(kept)-1]
	}
	joined := strings.Join(kept, " ")
	if len([]rune(joined))+1 > maxChars {
		// A single word longer than the budget: fall back to a rune cut.
		return truncateWithEllipsis(joined, maxChars)
	}
	return joined + ellipsis
}

// reduceTextNoTarget explains a reduce_text directive that matched nothing.
// On a shape_grid slide the right kind is reduce_cell_text with a cell_path, and
// fit_overflow findings on grid cells used to suggest reduce_text — so the answer
// names the kind and the cell instead of a bare failure (go-slide-creator-9zof).
func reduceTextNoTarget(slide *SlideInput, slideIdx int, targetPath string, params map[string]any) appliedFix {
	cellPath := gridCellPath(targetPath)
	if cellPath == "" && slide.ShapeGrid != nil && len(slide.Content) == 0 {
		cellPath = fullestGridCellPath(slide, slideIdx)
	}
	if cellPath == "" {
		return appliedFix{Kind: "reduce_text", Applied: false, Message: "no text content found to reduce on this slide"}
	}
	maxChars := intParam(params, "max_chars")
	if maxChars <= 0 {
		maxChars = intParam(params, "max_length")
	}
	fixParams := map[string]any{"cell_path": cellPath}
	if maxChars > 0 {
		fixParams["max_chars"] = maxChars
	}
	return appliedFix{
		Kind:       "reduce_text",
		Applied:    false,
		Code:       "wrong_kind_for_target",
		DidYouMean: "reduce_cell_text",
		Message:    fmt.Sprintf("this slide's text lives in a shape_grid cell, not a content item — reduce_text cannot reach it; apply reduce_cell_text with cell_path %q", cellPath),
		NextToolCall: &patterns.ToolCallSuggestion{
			Tool: "repair_slide",
			ArgsTemplate: map[string]any{
				"slide_index": slideIdx,
				"fixes":       []any{map[string]any{"kind": "reduce_cell_text", "params": fixParams}},
			},
		},
	}
}

// gridCellPath reduces a finding path that points inside a shape_grid cell to
// the cell path reduce_cell_text expects
// ("/slides/0/shape_grid/rows/1/cells/2"), dropping any trailing field such as
// "/shape/text". Returns "" when the path is not a grid-cell path.
func gridCellPath(path string) string {
	if path == "" {
		return ""
	}
	slideIdx, rowIdx, cellIdx, ok := slidepath.ParseGridCell(path)
	if !ok {
		return ""
	}
	if layer, ok := slidepath.GridCellLayer(path); ok {
		return fmt.Sprintf("%s/layers/%d", slidepath.GridCell(slideIdx, rowIdx, cellIdx), layer)
	}
	return slidepath.GridCell(slideIdx, rowIdx, cellIdx)
}

// gridCellTextShape is the shape whose text a cell path addresses: the layer's
// when the path runs through ".../layers/<i>", else the cell's own. nil when
// the path names nothing that holds text.
func gridCellTextShape(cell *GridCellInput, cellPath string) *ShapeSpecInput {
	if cell == nil {
		return nil
	}
	if i, ok := slidepath.GridCellLayer(cellPath); ok {
		if i >= len(cell.Layers) {
			return nil
		}
		return cell.Layers[i].Shape
	}
	return cell.Shape
}

// fullestGridCellPath returns the path of the grid cell carrying the most text,
// the best guess at what an untargeted reduce_text on a grid-only slide meant.
// Returns "" when the slide has no cell with text.
func fullestGridCellPath(slide *SlideInput, slideIdx int) string {
	if slide.ShapeGrid == nil {
		return ""
	}
	best, bestLen := "", 0
	for r, row := range slide.ShapeGrid.Rows {
		for c, cell := range row.Cells {
			if cell == nil || cell.Shape == nil || len(cell.Shape.Text) == 0 {
				continue
			}
			if n := len(cell.Shape.Text); n > bestLen {
				best, bestLen = slidepath.GridCell(slideIdx, r, c), n
			}
		}
	}
	return best
}

// applyShortenTitle truncates the title placeholder text.
// When params["path"] is set, the specific placeholder is targeted by path.
// minShortenedTitleWords is the fewest words a truncated title may keep. Below
// this a headline is a fragment, not a shorter headline.
const minShortenedTitleWords = 3

// maxShortenedTitleWordLossFrac is the share of a title's words that truncation
// may drop. At or beyond it the remedy is rewriting, not cutting — losing half a
// headline leaves a fragment — so the fix refuses and reports
// semantic_review_required.
const maxShortenedTitleWordLossFrac = 0.5

func applyShortenTitle(input *PresentationInput, slideIdx int, params map[string]any) appliedFix {
	slide := &input.Slides[slideIdx]
	targetPath := stringParam(params, "path", "")

	// The finding that suggests this fix (HEADLINE_TOO_LONG) describes the
	// problem in WORDS, while repair_slide's own description documents
	// max_length in characters. Measured title-fit findings instead emit
	// max_chars, so accept that alias as well; otherwise a replayed 90-character
	// budget silently falls back to 50 and needlessly trips the fragment guard
	// (go-slide-creator-ze9es).
	maxWords := intParam(params, "max_words")
	maxLength := intParam(params, "max_length")
	if maxLength <= 0 {
		maxLength = intParam(params, "max_chars")
	}
	if maxWords <= 0 && maxLength <= 0 {
		return appliedFix{
			Kind:    "shorten_title",
			Applied: false,
			Code:    "missing_title_budget",
			Message: "shorten_title needs max_chars from the measured title-wrap finding (or an explicit max_length); no title text was changed",
		}
	}

	for i := range slide.Content {
		ci := &slide.Content[i]
		if ci.PlaceholderID != "title" {
			continue
		}
		if targetPath != "" && !contentMatchesPath(slideIdx, i, ci.PlaceholderID, targetPath) {
			continue
		}
		if ci.TextValue == nil {
			continue
		}

		original := *ci.TextValue
		truncated, ok := shortenTitleAtWordBoundary(original, maxWords, maxLength)
		if !ok {
			return appliedFix{Kind: "shorten_title", Applied: false, Message: "title already within the requested budget"}
		}

		// A title cut down to a fragment is worse than a long title: it reads as
		// broken and it makes the score look better, which is exactly the
		// wrong trade. Refuse and let the author rewrite (go-slide-creator-28zf).
		origWords := len(strings.Fields(original))
		keptWords := len(strings.Fields(truncated))
		if keptWords < minShortenedTitleWords ||
			(origWords > 0 && float64(origWords-keptWords)/float64(origWords) >= maxShortenedTitleWordLossFrac) {
			return appliedFix{
				Kind:    "shorten_title",
				Applied: false,
				Code:    "semantic_review_required",
				Message: fmt.Sprintf(
					"shortening to the requested budget would cut the title from %d words to %d, leaving a fragment — rewrite the headline instead of truncating it, or move the detail into the body or takeaway",
					origWords, keptWords),
			}
		}
		if !boolParam(params, "confirm_semantic_change", false) && losesProtectedFacts(original, truncated) {
			return appliedFix{Kind: "shorten_title", Applied: false, Code: "semantic_review_required", Message: "truncation would remove a number, unit, negation, or qualifier"}
		}

		ci.TextValue = &truncated
		return appliedFix{Kind: "shorten_title", Applied: true}
	}
	return appliedFix{Kind: "shorten_title", Applied: false, Message: "no title placeholder found on this slide"}
}

// shortenTitleAtWordBoundary trims a title to a word or character budget,
// always cutting at a word boundary and never mid-rune. It returns the
// truncated title and whether any trimming was needed.
//
// The previous implementation byte-sliced at maxLength, producing
// "Workstream 1: Our comprehensive enterprise-wide di" — a mid-word fragment,
// and on multi-byte text a broken rune (go-slide-creator-28zf).
func shortenTitleAtWordBoundary(title string, maxWords, maxLength int) (string, bool) {
	words := strings.Fields(title)
	if len(words) == 0 {
		return title, false
	}

	kept := words
	trimmed := false
	if maxWords > 0 && len(kept) > maxWords {
		kept = kept[:maxWords]
		trimmed = true
	}

	if maxLength > 0 {
		for len(kept) > 1 && len([]rune(strings.Join(kept, " "))) > maxLength {
			kept = kept[:len(kept)-1]
			trimmed = true
		}
	}

	if !trimmed {
		return title, false
	}

	// A cut that lands on a function word reads as an unfinished sentence
	// ("... despite the"), so drop trailing articles, prepositions and
	// conjunctions before returning.
	for len(kept) > 1 && isTrailingFunctionWord(kept[len(kept)-1]) {
		kept = kept[:len(kept)-1]
	}

	// Drop a trailing colon or dash left dangling by the cut.
	out := strings.TrimRight(strings.Join(kept, " "), " :;,-–—")
	return out, out != title
}

// trailingFunctionWords are words a headline must not end on: cutting there
// leaves the line reading as though it were interrupted.
var trailingFunctionWords = map[string]bool{
	"a": true, "an": true, "the": true, "and": true, "or": true, "but": true,
	"of": true, "in": true, "on": true, "at": true, "to": true, "for": true,
	"with": true, "by": true, "from": true, "as": true, "into": true,
	"than": true, "that": true, "which": true, "via": true, "per": true,
	"despite": true, "across": true, "over": true, "under": true, "between": true,
}

// isTrailingFunctionWord reports whether a word (ignoring trailing punctuation
// and case) is one a headline must not end on.
func isTrailingFunctionWord(word string) bool {
	w := strings.ToLower(strings.Trim(word, " .,;:!?-–—"))
	return trailingFunctionWords[w]
}

// reduceCellTextOnPattern applies a cell-text budget to the pattern VALUE that
// produced the addressed cell. The expansion is deterministic, so expanding the
// pattern, reading the cell's text, and finding that string in pattern.values is
// a reliable provenance map for the common case; an ambiguous or missing match
// refuses with the value path an agent can edit instead of guessing.
func reduceCellTextOnPattern(input *PresentationInput, slideIdx int, cellPath string, maxChars int, params map[string]any) appliedFix {
	const kind = "reduce_cell_text"
	slide := &input.Slides[slideIdx]
	if slide.Pattern == nil {
		return appliedFix{Kind: kind, Applied: false, Message: "slide has no shape_grid"}
	}
	grid := expandSlidePatternGrid(slide, slideIdx, 0, 0, nil)
	if grid == nil {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("pattern %q does not expand, so its cells cannot be edited; fix the pattern values first", slide.Pattern.Name)}
	}
	_, rowIdx, cellIdx, ok := slidepath.ParseGridCell(cellPath)
	if !ok || rowIdx < 0 || rowIdx >= len(grid.Rows) {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("cannot resolve %q in pattern %q", cellPath, slide.Pattern.Name)}
	}
	row := grid.Rows[rowIdx]
	if cellIdx < 0 || cellIdx >= len(row.Cells) {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("cell index %d out of range in pattern %q", cellIdx, slide.Pattern.Name)}
	}
	shape := gridCellTextShape(row.Cells[cellIdx], cellPath)
	if shape == nil || len(shape.Text) == 0 {
		return appliedFix{Kind: kind, Applied: false, Message: "cell has no text content"}
	}
	// A cell is usually composed of several paragraphs ("$21M" over "Revenue"),
	// so match each paragraph against the values rather than the joined text.
	texts := cellTextParts(shape.Text)
	if len(texts) == 0 {
		return appliedFix{Kind: kind, Applied: false, Message: "cell has no text content"}
	}

	var values any
	if err := json.Unmarshal(slide.Pattern.Values, &values); err != nil {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("failed to parse pattern values: %v", err)}
	}
	return reduceCellTextInValue(input, slideIdx, values, texts, maxChars, params)
}

// cellTextParts returns a cell's paragraphs (or its single content string),
// longest first: the longest paragraph is the one a per-cell budget is about.
func cellTextParts(raw json.RawMessage) []string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		if t := strings.TrimSpace(s); t != "" {
			return []string{t}
		}
		return nil
	}
	var obj struct {
		Content    string `json:"content"`
		Paragraphs []struct {
			Content string `json:"content"`
		} `json:"paragraphs"`
	}
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}
	var out []string
	if t := strings.TrimSpace(obj.Content); t != "" {
		out = append(out, t)
	}
	for _, p := range obj.Paragraphs {
		if t := strings.TrimSpace(p.Content); t != "" {
			out = append(out, t)
		}
	}
	// Markdown emphasis survives into the cell text but not into the authored
	// value, so compare on the plain form too.
	for _, t := range append([]string(nil), out...) {
		if plain := stripInlineMarkup(t); plain != t {
			out = append(out, plain)
		}
	}
	sort.Slice(out, func(i, j int) bool { return len([]rune(out[i])) > len([]rune(out[j])) })
	return out
}

// stripInlineMarkup removes markdown emphasis markers for value matching.
func stripInlineMarkup(s string) string {
	r := strings.NewReplacer("**", "", "*", "", "__", "", "_", "")
	return strings.TrimSpace(r.Replace(s))
}

// reduceCellTextInValue finds the pattern value holding cellText and truncates
// it in place.
func reduceCellTextInValue(input *PresentationInput, slideIdx int, values any, texts []string, maxChars int, params map[string]any) appliedFix {
	const kind = "reduce_cell_text"
	var m valueMatch
	var ambiguous string
	found := false
	for _, text := range texts {
		matches := findValueStrings(values, "", text)
		switch len(matches) {
		case 0:
			continue
		case 1:
			m, found = matches[0], true
		default:
			if ambiguous == "" {
				ambiguous = text
			}
			continue
		}
		break
	}
	if !found {
		if ambiguous != "" {
			return appliedFix{
				Kind:    kind,
				Applied: false,
				Code:    "semantic_review_required",
				Message: fmt.Sprintf("%q appears more than once in the pattern's values, so the cell it belongs to is ambiguous; edit the one you mean with replace_value", truncateForMessage(ambiguous, 40)),
			}
		}
		return appliedFix{
			Kind:       kind,
			Applied:    false,
			Code:       "wrong_kind_for_target",
			DidYouMean: "replace_value",
			Message:    fmt.Sprintf("this cell's text (%q) is composed at expansion and does not appear in the pattern's values; shorten the source value with replace_value", truncateForMessage(texts[0], 40)),
		}
	}
	truncated := truncateWithEllipsis(m.value, maxChars)
	if truncated == m.value {
		return appliedFix{Kind: kind, Applied: false, Message: "text already within max_chars"}
	}
	if !boolParam(params, "confirm_semantic_change", false) && losesProtectedFacts(m.value, truncated) {
		return appliedFix{Kind: kind, Applied: false, Code: "semantic_review_required", Message: "truncation would remove a number, unit, negation, or qualifier; shorten the pattern value yourself or split the slide"}
	}
	if !setValueAtPath(values, m.path, truncated) {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("could not update pattern value at %s", m.path)}
	}
	encoded, err := json.Marshal(values)
	if err != nil {
		return appliedFix{Kind: kind, Applied: false, Message: fmt.Sprintf("failed to marshal pattern values: %v", err)}
	}
	input.Slides[slideIdx].Pattern.Values = encoded
	input.Slides[slideIdx].ShapeGrid = nil
	return appliedFix{Kind: kind, Applied: true, Message: fmt.Sprintf("shortened pattern value %s to %d chars", m.path, maxChars)}
}

// applyReduceCellText truncates a shape_grid cell's text to max_chars,
// appending a single ellipsis character (U+2026). If truncation breaks a
// markdown emphasis pair (**bold** or *italic*), the orphaned markers are
// stripped from the truncated output.
//
// Agents should prefer pre-generation budget awareness via expand_pattern over
// post-generation repair.
func applyReduceCellText(input *PresentationInput, slideIdx int, params map[string]any) appliedFix { //nolint:gocyclo // Three compatible text encodings plus semantic safety checks.
	cellPath := stringParam(params, "cell_path", "")
	maxChars := intParam(params, "max_chars")

	if cellPath == "" {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "cell_path parameter is required"}
	}
	if maxChars <= 1 {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "max_chars must be > 1"}
	}

	// A cell_path that names the pattern value the cell shows — what a
	// finding reports — is edited where it is written.
	if result, ok := reducePatternValueText(input, slideIdx, cellPath, maxChars, params); ok {
		return result
	}

	slide := &input.Slides[slideIdx]
	if slide.ShapeGrid == nil {
		// A pattern slide has no shape_grid in the deck JSON, but the finding
		// that produced this directive measured the EXPANDED grid. Map the cell
		// back to the pattern value that produced it and edit that
		// (go-slide-creator-qnrb: the visual-QA hit test produced cell paths
		// whose directives then refused with "slide has no shape_grid").
		return reduceCellTextOnPattern(input, slideIdx, cellPath, maxChars, params)
	}

	pathSlideIdx, rowIdx, cellIdx, ok := slidepath.ParseGridCell(cellPath)
	if !ok {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: fmt.Sprintf("cannot parse cell path %q", cellPath)}
	}
	if pathSlideIdx != slideIdx {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: fmt.Sprintf("cell_path slide index %d does not match slide_index %d", pathSlideIdx, slideIdx)}
	}
	if rowIdx < 0 || rowIdx >= len(slide.ShapeGrid.Rows) {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: fmt.Sprintf("row index %d out of range", rowIdx)}
	}
	row := &slide.ShapeGrid.Rows[rowIdx]
	if cellIdx < 0 || cellIdx >= len(row.Cells) {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: fmt.Sprintf("cell index %d out of range", cellIdx)}
	}
	// cell stands for the shape the path names: the cell's own, or a layer's.
	cell := &struct{ Shape *ShapeSpecInput }{gridCellTextShape(row.Cells[cellIdx], cellPath)}
	if cell.Shape == nil || len(cell.Shape.Text) == 0 {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "cell has no text content"}
	}

	// Extract text content — handle string form, object form (content field),
	// and paragraphs form.
	var s string
	if err := json.Unmarshal(cell.Shape.Text, &s); err == nil {
		// Simple string form.
		truncated := truncateWithEllipsis(s, maxChars)
		if truncated == s {
			return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "text already within max_chars"}
		}
		if !boolParam(params, "confirm_semantic_change", false) && losesProtectedFacts(s, truncated) {
			return appliedFix{Kind: "reduce_cell_text", Applied: false, Code: "semantic_review_required", Message: "truncation would remove a number, unit, negation, or qualifier; reshape or split the grid instead"}
		}
		newText, _ := json.Marshal(truncated)
		cell.Shape.Text = newText
		return appliedFix{Kind: "reduce_cell_text", Applied: true}
	}

	// Object form with "content" or "paragraphs".
	var obj map[string]any
	if err := json.Unmarshal(cell.Shape.Text, &obj); err != nil {
		return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "cannot parse cell text"}
	}

	// Paragraphs form: truncate each paragraph's content, distributing budget.
	if rawParas, ok := obj["paragraphs"]; ok {
		paras, ok := rawParas.([]any)
		if !ok || len(paras) == 0 {
			return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "empty paragraphs array"}
		}
		modified := truncateParagraphs(paras, maxChars)
		if !modified {
			return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "text already within max_chars"}
		}
		obj["paragraphs"] = paras
		newText, _ := json.Marshal(obj)
		cell.Shape.Text = newText
		return appliedFix{Kind: "reduce_cell_text", Applied: true}
	}

	// Object form with "content" string.
	if content, ok := obj["content"].(string); ok {
		truncated := truncateWithEllipsis(content, maxChars)
		if truncated == content {
			return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "text already within max_chars"}
		}
		if !boolParam(params, "confirm_semantic_change", false) && losesProtectedFacts(content, truncated) {
			return appliedFix{Kind: "reduce_cell_text", Applied: false, Code: "semantic_review_required", Message: "truncation would remove a number, unit, negation, or qualifier; reshape or split the grid instead"}
		}
		obj["content"] = truncated
		newText, _ := json.Marshal(obj)
		cell.Shape.Text = newText
		return appliedFix{Kind: "reduce_cell_text", Applied: true}
	}

	return appliedFix{Kind: "reduce_cell_text", Applied: false, Message: "cell text has no recognizable content"}
}

var protectedFactRE = regexp.MustCompile(`(?i)(?:\b(?:not|no|never|without|only|at least|at most|approximately|about|more than|less than)\b|[-+]?\d+(?:[.,]\d+)?(?:%|x|bps|bp|k|m|bn|ms|s|h|d|gb|mb|usd|eur|chf)?\b)`)

// losesProtectedFacts prevents an automatic density repair from silently
// changing a claim. It compares the protected semantic tokens before and after
// truncation; ordinary prose can still be shortened automatically.
func losesProtectedFacts(before, after string) bool {
	remaining := append([]string(nil), protectedFactRE.FindAllString(strings.ToLower(after), -1)...)
	for _, token := range protectedFactRE.FindAllString(strings.ToLower(before), -1) {
		found := -1
		for i, candidate := range remaining {
			if candidate == token {
				found = i
				break
			}
		}
		if found < 0 {
			return true
		}
		remaining = append(remaining[:found], remaining[found+1:]...)
	}
	return false
}

// truncateWithEllipsis truncates text to maxChars-1 visible characters plus a
// single ellipsis (U+2026). If the truncation point falls inside a markdown
// emphasis span, the orphaned markers are stripped.
func truncateWithEllipsis(text string, maxChars int) string {
	runes := []rune(text)
	if len(runes) <= maxChars {
		return text
	}

	// Truncate to maxChars-1 to leave room for ellipsis.
	cutLen := maxChars - 1
	if cutLen < 0 {
		cutLen = 0
	}
	truncated := string(runes[:cutLen])

	// Fix broken markdown emphasis before appending ellipsis.
	truncated = fixBrokenEmphasis(truncated)

	return truncated + "\u2026"
}

// fixBrokenEmphasis strips orphaned markdown emphasis markers from the end of
// a truncated string. It handles both ** (bold) and * (italic) markers.
//
// The approach: count unmatched opening markers. If the truncated text has an
// odd number of bold or italic delimiters (meaning one was opened but not
// closed), remove the opening marker.
func fixBrokenEmphasis(s string) string {
	// Process bold (**) first, then italic (*).
	s = fixEmphasisPair(s, "**")
	s = fixEmphasisPair(s, "*")
	return s
}

// fixEmphasisPair checks if the delimiter has an odd count (meaning an unclosed
// opening). If so, it removes the last unmatched opening occurrence.
func fixEmphasisPair(s, delim string) string {
	count := countNonOverlapping(s, delim)
	if count%2 == 0 {
		return s // balanced
	}
	// Remove the last occurrence of the delimiter.
	lastIdx := strings.LastIndex(s, delim)
	if lastIdx < 0 {
		return s
	}
	return s[:lastIdx] + s[lastIdx+len(delim):]
}

// countNonOverlapping counts non-overlapping occurrences of substr in s.
// For "**" counting, we need to handle the nesting: count ** first (consuming
// chars), then * on the remainder.
func countNonOverlapping(s, substr string) int {
	if substr == "*" {
		// When counting single *, we must not count those that are part of **.
		// Replace ** with a placeholder, count remaining *, then restore.
		temp := strings.ReplaceAll(s, "**", "\x00\x00")
		return strings.Count(temp, "*")
	}
	return strings.Count(s, substr)
}

// truncateParagraphs truncates a paragraphs array so the total content length
// fits within maxChars. Returns true if any modification was made.
func truncateParagraphs(paras []any, maxChars int) bool {
	// Calculate total length across all paragraphs.
	total := 0
	for _, p := range paras {
		pMap, ok := p.(map[string]any)
		if !ok {
			continue
		}
		if c, ok := pMap["content"].(string); ok {
			total += len([]rune(c))
		}
	}
	if total <= maxChars {
		return false
	}

	// Distribute budget proportionally, truncating from the last paragraph.
	remaining := maxChars
	modified := false
	for i, p := range paras {
		pMap, ok := p.(map[string]any)
		if !ok {
			continue
		}
		content, ok := pMap["content"].(string)
		if !ok {
			continue
		}
		runes := []rune(content)
		if remaining <= 0 {
			// No budget left — remove this paragraph's content.
			pMap["content"] = "\u2026"
			paras[i] = pMap
			modified = true
			remaining -= 1
			continue
		}
		if len(runes) > remaining {
			pMap["content"] = truncateWithEllipsis(content, remaining)
			paras[i] = pMap
			modified = true
			remaining = 0
		} else {
			remaining -= len(runes)
		}
	}
	return modified
}
