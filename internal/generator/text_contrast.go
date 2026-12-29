package generator

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// ContrastSwap records a single text color replacement made by the contrast
// enforcement pass. The generator converts these into FitFindings for the
// response.
type ContrastSwap struct {
	OriginalColor   string  // e.g. "#FFE8D4"
	ReplacedColor   string  // e.g. "#1A1A1A"
	BackgroundColor string  // e.g. "#FFFFFF"
	RatioBefore     float64 // contrast ratio before fix
	RatioAfter      float64 // contrast ratio after fix

	// Location provenance. The low-level fix functions record only the
	// color/ratio evidence above; the enforcement caller that knows the owning
	// surface stamps these via annotateContrastSwaps so contrast_autofixed
	// findings can be mapped back to the offending slide / cell / text.
	SlideIndex int    // 0-based slide index; -1 when unknown
	Path       string // JSON pointer to the surface, e.g. "/slides/3/shape_grid/shapes/2"
	Source     string // surface label: "shape_grid", "lstStyle", "run"
	// Cells counts the sibling shape-grid cells one decision covered. Zero for
	// a single-shape swap; >1 when the colour was chosen once for a group of
	// cells that share a text role (go-slide-creator-tnx3e).
	Cells int
	// Authored is the authored element behind the one grid shape this swap
	// repaired (AttributeGridSwaps); nil for a group decision and for every
	// surface that is not a shape_grid shape.
	Authored *RawShapeSource
}

// RawShapeSource is the authored element behind one raw grid shape
// (SlideSpec.RawShapeXML): the caller that compiled the grid knows it, the
// contrast pass only knows the shape's index in the list.
type RawShapeSource struct {
	// Path is the element's JSON pointer: a cell's shape/text, composite/text/text,
	// table, diagram, image/text, image/overlay or accent_bar, a row's
	// connector, a links entry, or the grid itself for a row rule.
	Path string
	// Text is the authored text spec of a shape cell, which names the colours
	// the author wrote; empty for every other element.
	Text json.RawMessage
	// SharedAutofitSources names the overflowing peers that caused this
	// shape's shared shrink, worst first. Path remains the affected shape.
	SharedAutofitSources       []string
	SharedAutofitOriginalSizes []int
}

// AttributeGridSwaps links each single-shape grid swap to the authored
// element that produced the shape. The pass names a shape by its index in the
// list ("/slides/N/shape_grid/shapes/i"); sources is that list's authored
// side, index for index. Generation and the validate-time prediction both
// call it, so they name the same element for the same shape
// (go-slide-creator-i1x53). A swap whose index has no source keeps its
// flat-index path.
func AttributeGridSwaps(swaps []ContrastSwap, sources []RawShapeSource, slideIndex int) {
	if len(sources) == 0 {
		return
	}
	prefix := slidepath.ShapeGrid(slideIndex) + "/shapes/"
	for i := range swaps {
		if swaps[i].Cells > 1 || !strings.HasPrefix(swaps[i].Path, prefix) {
			continue
		}
		idx, err := strconv.Atoi(strings.TrimPrefix(swaps[i].Path, prefix))
		if err != nil || idx < 0 || idx >= len(sources) || sources[idx].Path == "" {
			continue
		}
		swaps[i].Authored = &sources[idx]
	}
}

// AuthoredPath is where a contrast finding points: the authored element when
// the swap is attributed to one, else the surface path the pass recorded.
func (s ContrastSwap) AuthoredPath() string {
	if s.Authored != nil {
		return s.Authored.Path
	}
	return s.Path
}

// annotateContrastSwaps stamps slide/path/source provenance onto a batch of
// freshly recorded swaps. Swaps are reslices of the caller's accumulator, so
// mutating them in place updates the originals. Callers that know the owning
// surface invoke this immediately after a fix pass that may have appended swaps.
func annotateContrastSwaps(swaps []ContrastSwap, slideIndex int, path, source string) {
	for i := range swaps {
		swaps[i].SlideIndex = slideIndex
		swaps[i].Path = path
		swaps[i].Source = source
	}
}

// =============================================================================
// Scheme Color Resolution
// =============================================================================

// resolveSchemeColorToHex resolves a scheme color name (e.g., "accent1") to a
// hex color string (e.g., "#FD5108") using the provided theme colors, through
// the identity colour map.
func resolveSchemeColorToHex(schemeName string, themeColors []types.ThemeColor) string {
	hex, _ := types.ThemeColorHex(schemeName, themeColors, nil)
	return hex
}

// =============================================================================
// Text Contrast Enforcement
// =============================================================================

// schemeClrInFillRegexp matches a text solidFill carrying a scheme color,
// including nested OOXML color modifiers such as lumMod and tint. The full
// fill is replaced when adjusted so old modifiers cannot dim the new color.
var schemeClrInFillRegexp = regexp.MustCompile(
	`(?s)<a:solidFill\b[^>]*>\s*<a:schemeClr\s+val="([^"]+)"(?:\s*/>|\s*>.*?</a:schemeClr>)\s*</a:solidFill>`,
)

func enforceTextContrastInSlideExcept(slide *slideXML, bgHex string, themeColors []types.ThemeColor, slideIndex int, override map[string]string, authorBackground bool, excluded map[int]bool, styles *template.InheritedTextStyles) []ContrastSwap {
	if slide == nil {
		return nil
	}

	var swaps []ContrastSwap
	for i := range slide.CommonSlideData.ShapeTree.Shapes {
		if excluded[i] {
			continue
		}
		shape := &slide.CommonSlideData.ShapeTree.Shapes[i]
		effectiveBG := bgHex
		shapeAuthorBackground := authorBackground
		if styles != nil {
			if ownFill := layoutPlaceholderSolidFill(styles, shape.NonVisualProperties.NvPr.Placeholder, themeColors, bgHex, override); ownFill != "" {
				effectiveBG = ownFill
				shapeAuthorBackground = false
			} else if layoutPlaceholderGradientFill(styles, shape.NonVisualProperties.NvPr.Placeholder) {
				continue
			}
		}
		if effectiveBG == "" {
			continue
		}
		bgColor, err := svggen.ParseColor(effectiveBG)
		if err != nil {
			slog.Debug("text contrast: failed to parse background color", slog.String("bg", effectiveBG))
			continue
		}
		swaps = append(swaps, enforceTextContrastInShape(shape, bgColor, effectiveBG, themeColors, slideIndex, override, shapeAuthorBackground)...)
	}
	return swaps
}

// enforceTextContrastInShape checks and fixes text color contrast in a single shape.
// It processes both the lstStyle (inherited styling) and individual run properties.
// Recorded swaps are stamped with slideIndex and the slide-level JSON path; the
// source label distinguishes lstStyle-inherited from run-level replacements.
func enforceTextContrastInShape(shape *shapeXML, bgColor svggen.Color, bgHex string, themeColors []types.ThemeColor, slideIndex int, override map[string]string, authorBackground bool) []ContrastSwap {
	return enforceTextContrastInShapeOver(shape, contrastEnv{bg: bgColor, bgHex: bgHex, theme: themeColors, override: override, authorBackground: authorBackground}, slideIndex)
}

// enforceTextContrastInShapeOver is enforceTextContrastInShape with the
// background environment given whole, so text over a picture can carry the
// region its ink must read across (go-slide-creator-0bjr3).
func enforceTextContrastInShapeOver(shape *shapeXML, env contrastEnv, slideIndex int) []ContrastSwap {
	if shape.TextBody == nil || !shapeHasText(shape) {
		return nil
	}

	var swaps []ContrastSwap
	slidePath := slidepath.Slide(slideIndex)

	// Fix lstStyle inherited text colors, on the levels the shape's text uses.
	if shape.TextBody.ListStyle != nil && shape.TextBody.ListStyle.Inner != "" {
		start := len(swaps)
		used := usedListLevels(shape)
		fix := func(fragment string) string {
			pt, bold := smallestTextPt(fragment)
			threshold := contrastThresholdFor(pt, bold)
			fragment = fixSchemeColorsForContrast(
				fragment, env, &swaps,
				shape.NonVisualProperties.ConnectionNonVisual.Name, "lstStyle", false,
				threshold,
			)
			// A template that declares its text in a literal colour (white sRGB
			// on a white page) is repaired like one that names a scheme slot, so
			// what contrast_predicted announces is what the deck holds
			// (go-slide-creator-zeqce).
			return fixSrgbColorsForContrast(fragment, env.bg, env.bgHex, env.theme, &swaps, false, threshold, env.authorBackground, env.region)
		}
		shape.TextBody.ListStyle.Inner = rewriteUsedListLevels(shape.TextBody.ListStyle.Inner, used, fix)
		annotateContrastSwaps(swaps[start:], slideIndex, slidePath, "lstStyle")
	}

	// Fix run-level text colors
	for pi := range shape.TextBody.Paragraphs {
		para := &shape.TextBody.Paragraphs[pi]
		for ri := range para.Runs {
			run := &para.Runs[ri]
			if run.RunProperties != nil && run.RunProperties.Inner != "" {
				start := len(swaps)
				runPt, runBold := runTextSize(run)
				threshold := contrastThresholdFor(runPt, runBold)
				run.RunProperties.Inner = fixSchemeColorsForContrast(
					run.RunProperties.Inner, env, &swaps,
					shape.NonVisualProperties.ConnectionNonVisual.Name, "run", false,
					threshold,
				)
				run.RunProperties.Inner = fixSrgbColorsForContrast(run.RunProperties.Inner, env.bg, env.bgHex, env.theme, &swaps, false, threshold, env.authorBackground, env.region)
				annotateContrastSwaps(swaps[start:], slideIndex, slidePath, "run")
			}
		}
	}
	return swaps
}

// listLevelRegexp matches one <a:lvlNpPr> element of a list style, capturing
// its 1-based level. Levels never nest, so a lazy match to the next closing
// level tag is the element's own.
var listLevelRegexp = regexp.MustCompile(`(?s)<a:lvl([1-9])pPr\b(?:[^>]*/>|[^>]*>.*?</a:lvl[1-9]pPr>)`)

// usedListLevels reports which list-style levels (1-based, as in lvlNpPr) the
// shape's text renders at. A level is used when a paragraph carrying visible
// run text sits on it: <a:pPr lvl="N"/> selects lvl(N+1)pPr, and a paragraph
// with no pPr or no lvl attribute is level 1.
//
// The contrast pass runs after the engine has written every placeholder's
// text (prepareSlide populates, clears unmapped prompts, then enforces), so
// the paragraphs seen here are the final ones: there is no later writer whose
// level could be missed. A shape with no visible text never reaches this
// function — enforceTextContrastInShape leaves it untouched.
//
// A template may declare colours on levels its text never reaches (a section
// number's lvl2..lvl9). Rewriting those changed nothing a viewer sees but
// recorded swaps the validate-time predictor, which models the text actually
// placed, never announced (go-slide-creator-6s2w4).
func usedListLevels(shape *shapeXML) map[int]bool {
	used := make(map[int]bool)
	if shape == nil || shape.TextBody == nil {
		return used
	}
	for pi := range shape.TextBody.Paragraphs {
		para := &shape.TextBody.Paragraphs[pi]
		visible := false
		for ri := range para.Runs {
			if strings.TrimSpace(para.Runs[ri].Text) != "" {
				visible = true
				break
			}
		}
		if !visible {
			continue
		}
		used[paragraphListLevel(para)] = true
	}
	return used
}

// paragraphListLevel returns the list-style level (1-based, as in lvlNpPr) a
// paragraph renders at: <a:pPr lvl="N"/> selects lvl(N+1)pPr, and a paragraph
// with no pPr or no lvl attribute is level 1.
func paragraphListLevel(para *paragraphXML) int {
	level := 1
	if para != nil && para.Properties != nil && para.Properties.Level != nil {
		level = *para.Properties.Level + 1
	}
	return min(max(level, 1), 9)
}

// ContentListLevels returns the list levels (0-based, as in a:pPr lvl) the
// paragraphs of one content item are written at, in ascending order.
// bulletBaseLevel is the level a top-level bullet takes
// (types.PlaceholderInfo.BulletBaseLevel).
//
// It asks the population code itself, on an empty text body, so the
// validate-time contrast preflight pairs exactly the levels generate goes on to
// use (go-slide-creator-50xzk) instead of restating the nesting rules of every
// content type. An item that carries no text answers nil.
func ContentListLevels(item ContentItem, bulletBaseLevel int) []int {
	shape := &shapeXML{}
	if err := populateShapeText(shape, item, max(bulletBaseLevel, 0), ""); err != nil {
		return nil
	}
	used := usedListLevels(shape)
	levels := make([]int, 0, len(used))
	for level := 1; level <= 9; level++ {
		if used[level] {
			levels = append(levels, level-1)
		}
	}
	return levels
}

// rewriteUsedListLevels applies fix to each used <a:lvlNpPr> element of a list
// style, one level at a time so each is judged at its own text size, and
// leaves the levels no paragraph uses byte for byte as the template wrote
// them. Anything outside the level elements (a:defPPr, a:extLst) applies to
// every level and is always passed to fix.
func rewriteUsedListLevels(lstStyleInner string, used map[int]bool, fix func(string) string) string {
	var out strings.Builder
	last := 0
	for _, loc := range listLevelRegexp.FindAllStringSubmatchIndex(lstStyleInner, -1) {
		if between := lstStyleInner[last:loc[0]]; between != "" {
			out.WriteString(fix(between))
		}
		element := lstStyleInner[loc[0]:loc[1]]
		if level, err := strconv.Atoi(lstStyleInner[loc[2]:loc[3]]); err == nil && used[level] {
			element = fix(element)
		}
		out.WriteString(element)
		last = loc[1]
	}
	if rest := lstStyleInner[last:]; rest != "" {
		out.WriteString(fix(rest))
	}
	return out.String()
}

// listStyleNamesColorOnUsedLevel reports whether a list style states a text
// fill anywhere the contrast pass would look: on a used level or in the
// fragments every level shares.
func listStyleNamesColorOnUsedLevel(lstStyleInner string, used map[int]bool) bool {
	named := false
	rewriteUsedListLevels(lstStyleInner, used, func(fragment string) string {
		named = named || strings.Contains(fragment, "<a:solidFill>")
		return fragment
	})
	return named
}

// =============================================================================
// White-Text-Safe Allowlist
// =============================================================================

// computeWhiteTextSafeHex derives a set of uppercase hex color strings
// (e.g., "#4472C4") for accents that pass WCAG AA normal-text (4.5:1)
// contrast against white. This conservative allowlist may bypass the contrast
// fixer for any run size; accents that only clear the large-text 3:1 bar must
// go through the run-size-aware ratio check instead.
func computeWhiteTextSafeHex(themeColors []types.ThemeColor) map[string]bool {
	white := svggen.MustParseColor("#FFFFFF")
	accentNames := []string{"accent1", "accent2", "accent3", "accent4", "accent5", "accent6"}
	safe := make(map[string]bool)

	for _, name := range accentNames {
		hex := resolveSchemeColorToHex(name, themeColors)
		if hex == "" {
			continue
		}
		c, err := svggen.ParseColor(hex)
		if err != nil {
			continue
		}
		if c.ContrastWith(white) >= svggen.WCAGAANormal {
			safe[strings.ToUpper(hex)] = true
		}
	}
	return safe
}

// isWhiteOrLt1 returns true if the given color string is white (#FFFFFF) or the
// lt1 scheme name. Used to identify text foregrounds that the white_text_safe
// allowlist should protect from contrast rewriting.
func isWhiteOrLt1(hexOrScheme string) bool {
	upper := strings.ToUpper(strings.TrimSpace(hexOrScheme))
	return upper == "#FFFFFF" || upper == "FFFFFF" || upper == "LT1" || upper == "BG1"
}

// =============================================================================
// Flip-to-extreme helper
// =============================================================================

// themeTextCandidate is a replacement text color considered by
// pickThemeTextColor. Scheme is the theme slot name ("lt1", "dk2", "dk1") when
// the candidate is a theme color; it is empty for derived shades.
type themeTextCandidate struct {
	Scheme string
	Hex    string
	Color  svggen.Color
}

// pickThemeTextColor chooses a template-derived replacement text color for a
// neutral (white/black) foreground that fails contrast against bg.
//
// Candidates are tried in template-fidelity order (go-slide-creator-sis2):
//
//	lt1, dk2, dk1, then a darker/lighter shade of the background hue
//
// The first candidate meeting WCAG AA normal text (4.5:1) wins; if none does,
// the first meeting AA large (3:1) wins; otherwise the highest-contrast
// candidate is returned. Preferring dk2 over dk1 keeps the fix inside the
// template palette — dk1 is literal #000000 in most templates, which reads as
// an off-brand black on accent fills.
func pickThemeTextColor(bg svggen.Color, themeColors []types.ThemeColor, threshold float64) themeTextCandidate {
	if threshold <= 0 {
		threshold = svggen.WCAGAANormal
	}
	var cands []themeTextCandidate
	add := func(scheme, hex string) {
		if hex == "" {
			return
		}
		c, err := svggen.ParseColor(hex)
		if err != nil {
			return
		}
		cands = append(cands, themeTextCandidate{Scheme: scheme, Hex: strings.ToUpper(c.Hex()), Color: c})
	}
	add("lt1", resolveSchemeColorToHex("lt1", themeColors))
	// A template whose dk2 is literal black but whose dk1 is a brand ink (a
	// navy) is fixed to the brand ink, not to black (go-slide-creator-m92x9).
	darks := []string{"dk2", "dk1"}
	if isNeutralExtremeHex(resolveSchemeColorToHex("dk2", themeColors)) && !isNeutralExtremeHex(resolveSchemeColorToHex("dk1", themeColors)) && resolveSchemeColorToHex("dk1", themeColors) != "" {
		darks = []string{"dk1", "dk2"}
	}
	for _, d := range darks {
		add(d, resolveSchemeColorToHex(d, themeColors))
	}
	if len(cands) == 0 {
		// No theme at all: fall back to pure extremes.
		add("", "#FFFFFF")
		add("", "#000000")
	}
	// Tonal shade of the background hue (darker on light fills, lighter on
	// dark fills) — keeps the text inside the fill's color family.
	shade := svggen.EnsureContrast(bg, bg, svggen.WCAGAANormal)
	cands = append(cands, themeTextCandidate{Hex: strings.ToUpper(shade.Hex()), Color: shade})

	// The required threshold first; only then relax, so a candidate that merely
	// clears the large-text bar is never chosen for small text when a stricter
	// one exists.
	for _, t := range []float64{threshold, svggen.WCAGAALarge} {
		for _, c := range cands {
			if c.Color.ContrastWith(bg) >= t {
				return c
			}
		}
	}
	best := cands[0]
	for _, c := range cands[1:] {
		if c.Color.ContrastWith(bg) > best.Color.ContrastWith(bg) {
			best = c
		}
	}
	return best
}

// isNeutralExtremeHex reports whether a 6-hex color value is pure white or
// pure black — the two foregrounds for which a clean flip (rather than a
// lerped gray) is the correct contrast fix.
func isNeutralExtremeHex(hex string) bool {
	upper := strings.ToUpper(strings.TrimPrefix(hex, "#"))
	return upper == "FFFFFF" || upper == "000000"
}

// isNeutralExtremeScheme reports whether a scheme color name refers to one of
// the theme's pure-neutral text colors (lt1/bg1 = white, dk1/tx1 = black) for
// which a clean flip is preferable to a lerped gray.
func isNeutralExtremeScheme(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "lt1", "bg1", "dk1", "tx1":
		return true
	}
	return false
}

// Contrast replacement mode tags. They label which algorithm produced a
// replacement color so preflight findings can explain any difference from the
// render-time swap (today the two always agree because both call
// contrastReplacement).
const (
	contrastModeFlip = "flip" // snapped to a template text color (lt1/dk2/dk1) or fill shade
	contrastModeLerp = "lerp" // lerped toward black/white via EnsureContrast
)

// isNeutralForeground reports whether an authored foreground color — supplied
// either as a hex string ("#RRGGBB" / "RRGGBB") or as a scheme name ("lt1",
// "dk1", …) — is a pure neutral (white or black) for which a clean flip to the
// opposite theme extreme is the correct contrast fix. It mirrors the per-form
// checks the render-time pass applies to sRGB (isNeutralExtremeHex) and scheme
// (isNeutralExtremeScheme) text colors, so both the renderer and the preflight
// predictor classify the same authored value identically.
func isNeutralForeground(value string) bool {
	v := strings.TrimSpace(value)
	if v == "" {
		return false
	}
	if strings.HasPrefix(v, "#") || types.IsHex6(v) {
		return isNeutralExtremeHex(v)
	}
	return isNeutralExtremeScheme(v)
}

// runSizeRegexp captures the sz attribute (hundredths of a point) of every run
// or paragraph default in a text body.
var runSizeRegexp = regexp.MustCompile(`\bsz="(\d+)"`)

// runBoldRegexp captures an explicit b attribute in run properties or a
// default-run style fragment.
var runBoldRegexp = regexp.MustCompile(`\bb="([01])"`)

// A bold attribute on one run does not make its unmarked siblings bold.
// Restrict the check to actual text runs; list-style fragments have no runs
// and continue to use their declared default-run formatting.
var textRunBlockRegexp = regexp.MustCompile(`(?s)<a:r\b[^>]*>(.*?)</a:r>`)
var textRunPropertiesRegexp = regexp.MustCompile(`<a:rPr\b([^>]*)>`)

// defaultBodyTextPt is assumed when a text body declares no explicit size: the
// inherited body size is the conservative case, and it is below the
// large-text bar either way.
const defaultBodyTextPt = 12.0

// contrastThresholdFor returns the WCAG AA contrast ratio a run of the given
// size must meet: 3:1 only for genuinely large text, 4.5:1 otherwise.
//
// Fixing every foreground to 3:1 on the assumption that "presentation text is
// almost always >= 18pt or >= 14pt bold" is false for the 11pt supporting line
// a card carries: swaps land at exactly ratio 3.0 and the rendered text is
// barely visible grey-on-grey (go-slide-creator-9ux4).
func contrastThresholdFor(textPt float64, bold bool) float64 {
	if textPt <= 0 {
		textPt = defaultBodyTextPt
	}
	// One definition with the pattern ink fix (patterns.ApplyReadableInk):
	// 3:1 only for >=18pt or >=14pt bold.
	return patterns.TextContrastThreshold(textPt, bold)
}

// ContrastThreshold is the WCAG AA ratio the contrast passes hold text of the
// given size and weight to; a size of zero means unknown and is read as body
// text. The validate-time preflight uses it to tell which list levels would be
// judged alike.
func ContrastThreshold(textPt float64, bold bool) float64 {
	return contrastThresholdFor(textPt, bold)
}

// smallestTextPt returns the smallest declared run size in a text-body fragment
// (in points) and whether every text run in it is explicitly bold. A fragment with no
// explicit size reports defaultBodyTextPt.
//
// The contrast pass rewrites a whole text body against one background, so the
// threshold is chosen from its SMALLEST text: fixing the 28pt KPI value to the
// stricter ratio alongside its 11pt label is harmless, while the reverse would
// leave the label illegible.
func smallestTextPt(fragment string) (float64, bool) {
	matches := runSizeRegexp.FindAllStringSubmatch(fragment, -1)
	if len(matches) == 0 {
		return defaultBodyTextPt, allRunsBold(fragment)
	}
	smallest := 0.0
	for _, m := range matches {
		hundredths, err := strconv.Atoi(m[1])
		if err != nil || hundredths <= 0 {
			continue
		}
		pt := float64(hundredths) / 100.0
		if smallest == 0 || pt < smallest {
			smallest = pt
		}
	}
	if smallest == 0 {
		return defaultBodyTextPt, allRunsBold(fragment)
	}
	return smallest, allRunsBold(fragment)
}

// allRunsBold reports whether every text run explicitly declares b="1".
// An omitted b attribute is regular weight, not evidence of boldness.
// For a style fragment with no runs, its default-run b attribute is used.
func allRunsBold(fragment string) bool {
	runs := textRunBlockRegexp.FindAllStringSubmatch(fragment, -1)
	if len(runs) > 0 {
		for _, run := range runs {
			props := textRunPropertiesRegexp.FindStringSubmatch(run[1])
			if len(props) < 2 {
				return false
			}
			bold := runBoldRegexp.FindStringSubmatch(props[1])
			if len(bold) < 2 || bold[1] != "1" {
				return false
			}
		}
		return true
	}
	matches := runBoldRegexp.FindAllStringSubmatch(fragment, -1)
	if len(matches) == 0 {
		return false
	}
	for _, m := range matches {
		if m[1] != "1" {
			return false
		}
	}
	return true
}

// minWorthwhileContrastGain is the least factor a replacement must raise the
// contrast ratio by before it may override a colour that already clears the
// large-text bar. White on midnight-blue's accent2 reads 4.43; swapping it for
// black (4.74) meets 4.5 on paper, changes nothing a viewer can see, and
// paints a brand accent card in off-brand black (go-slide-creator-z668n).
const minWorthwhileContrastGain = 1.2

// contrastSwapWorthwhile reports whether replacing a foreground whose ratio is
// before with one whose ratio is after is worth the loss of the authored
// colour. Text below the large-text bar is always fixed.
func contrastSwapWorthwhile(before, after float64) bool {
	return before < svggen.WCAGAALarge || after >= before*minWorthwhileContrastGain
}

// contrastReplacement computes the high-contrast replacement color for a
// low-contrast foreground, and is the single source of truth shared by the
// render-time contrast pass (fixSrgbColorsForContrast / fixSchemeColorsForContrast)
// and the preflight predictor (DetectContrastPreflight). Sharing it guarantees
// validate-time advice matches generated output.
//
// originalFg is the foreground exactly as authored (a hex string or a scheme
// name); fgColor is its resolved color and bgColor the resolved background.
// Pure-neutral foregrounds (white/black, or scheme lt1/bg1/dk1/tx1) snap to a
// template text color (lt1/dk2/dk1, then a fill shade) via pickThemeTextColor — avoiding the
// muddy mid-gray that EnsureContrast yields when both fg and target sit near one
// extreme (e.g. white on light yellow). Every other foreground is lerped toward
// contrast via EnsureContrast. The returned mode is contrastModeFlip or
// contrastModeLerp.
func contrastReplacement(originalFg string, fgColor, bgColor svggen.Color, themeColors []types.ThemeColor, threshold float64, authorBackground bool) (svggen.Color, string) {
	c, mode, _ := contrastReplacementScheme(originalFg, fgColor, bgColor, themeColors, threshold, authorBackground)
	return c, mode
}

// contrastReplacementScheme is contrastReplacement plus the theme slot name
// ("lt1", "dk2", "dk1") of the chosen color when it came from the template
// palette, or "" for derived colors. Render-time fixes log it so the swap is
// traceable to the template palette.
func contrastReplacementScheme(originalFg string, fgColor, bgColor svggen.Color, themeColors []types.ThemeColor, threshold float64, authorBackground bool) (svggen.Color, string, string) {
	if threshold <= 0 {
		threshold = svggen.WCAGAANormal
	}
	// A background the AUTHOR introduced — background.color, or a scrim over a
	// photo — is not the one the template's text colour was chosen against, so
	// there is no hue intent to preserve and lerping just walks the colour to
	// the WCAG floor: a 60pt section title on midnight-blue came out #4E5A72 at
	// exactly 3.0 against black, where the template's own lt1 would read 21
	// (go-slide-creator-s7wmh). Snap to the palette instead.
	if authorBackground || isNeutralForeground(originalFg) {
		c := pickThemeTextColor(bgColor, themeColors, threshold)
		return c.Color, contrastModeFlip, c.Scheme
	}
	return svggen.EnsureContrast(fgColor, bgColor, threshold), contrastModeLerp, ""
}

// =============================================================================
// Shape Grid Contrast Enforcement
// =============================================================================

// shapeFillSrgbRegexp matches an sRGB solid fill color inside <p:spPr>.
var shapeFillSrgbRegexp = regexp.MustCompile(
	`<a:solidFill[^>]*>\s*<a:srgbClr\s+val="([0-9A-Fa-f]{6})"`,
)

// shapeFillSchemeRegexp matches a scheme color solid fill inside <p:spPr>.
var shapeFillSchemeRegexp = regexp.MustCompile(
	`<a:solidFill[^>]*>\s*<a:schemeClr\s+val="([^"]+)"`,
)

// A shape's line fill follows its area fill in spPr. Exclude the line subtree
// so <a:noFill/> or <a:solidFill> on an outline cannot masquerade as the
// shape's visible background.
var shapeLineStartRegexp = regexp.MustCompile(`<a:ln(?:\s|>)`)

// extractShapeFillHex extracts the fill color from a shape's spPr section as a
// hex string (e.g., "#4472C4"). Returns empty string if no solid fill found.
func extractShapeFillHex(shapeXML []byte, themeColors []types.ThemeColor, canvas slideCanvas) string {
	// Isolate the spPr section to avoid matching text colors
	spPrStart := bytes.Index(shapeXML, []byte("<p:spPr>"))
	spPrEnd := bytes.Index(shapeXML, []byte("</p:spPr>"))
	if spPrStart < 0 || spPrEnd < 0 || spPrEnd <= spPrStart {
		return ""
	}
	spPr := shapeXML[spPrStart:spPrEnd]
	if line := shapeLineStartRegexp.FindIndex(spPr); line != nil {
		spPr = spPr[:line[0]]
	}

	// Check for noFill — transparent shape, no contrast to enforce
	if bytes.Contains(spPr, []byte("<a:noFill/>")) {
		return ""
	}

	// Try sRGB first
	if m := shapeFillSrgbRegexp.FindSubmatch(spPr); len(m) >= 2 {
		return applyShapeFillModifiers("#"+strings.ToUpper(string(m[1])), spPr, themeColors, canvas)
	}

	// Try scheme color
	if m := shapeFillSchemeRegexp.FindSubmatch(spPr); len(m) >= 2 {
		return applyShapeFillModifiers(resolveSchemeColorToHex(string(m[1]), themeColors), spPr, themeColors, canvas)
	}

	return ""
}

// shapeFillBlockRegexp captures the first <a:solidFill>…</a:solidFill> block
// (the shape fill precedes the outline in spPr) so its colour modifiers can
// be read.
var shapeFillBlockRegexp = regexp.MustCompile(`(?s)<a:solidFill[^>]*>(.*?)</a:solidFill>`)

// shapeFillModRegexp matches the colour modifiers emitted by PPTX fills.
var shapeFillModRegexp = regexp.MustCompile(`<a:(lumMod|lumOff|tint|shade|alpha)\s+val="(\d+)"`)

// applyShapeFillModifiers folds lumMod / lumOff / tint / shade / alpha on the
// shape's solid fill into baseHex so contrast is judged against the colour
// the viewer actually sees. Without this, a light accent tint is evaluated
// as the saturated base accent and correct dark text gets "fixed" to white.
func applyShapeFillModifiers(baseHex string, spPr []byte, themeColors []types.ThemeColor, canvas slideCanvas) string {
	if baseHex == "" {
		return ""
	}
	block := shapeFillBlockRegexp.FindSubmatch(spPr)
	if len(block) < 2 {
		return baseHex
	}
	mods := patterns.ColorMods{Alpha: 1}
	found := false
	for _, m := range shapeFillModRegexp.FindAllSubmatch(block[1], -1) {
		v, err := strconv.Atoi(string(m[2]))
		if err != nil {
			continue
		}
		found = true
		switch string(m[1]) {
		case "lumMod":
			mods.LumMod = v
		case "lumOff":
			mods.LumOff = v
		case "tint":
			mods.Tint = v
		case "shade":
			mods.Shade = v
		case "alpha":
			mods.Alpha = float64(v) / 100000
			mods.HasAlpha = true
		}
	}
	if !found {
		return baseHex
	}
	base, err := svggen.ParseColor(baseHex)
	if err != nil {
		return baseHex
	}
	bgHex := resolveSchemeColorToHex("lt1", themeColors)
	if canvas.set {
		bgHex = canvas.hex
	}
	bg := svggen.Color{R: 255, G: 255, B: 255, A: 1}
	if mods.Alpha < 1 && canvas.set && bgHex == "" {
		return "" // A weakly scrimmed photo has no single measurable canvas.
	}
	if bgHex != "" {
		c, perr := svggen.ParseColor(bgHex)
		if perr != nil && mods.Alpha < 1 {
			return ""
		}
		if perr == nil {
			bg = c
		}
	}
	return strings.ToUpper(patterns.EffectiveColorMods(base, mods, bg).Hex())
}

// enforceShapeGridContrast checks text colors within shape_grid raw shape XML
// fragments against each shape's own fill color. It auto-fixes low-contrast
// text (below WCAG AA Large 3:1) regardless of whether the fill uses a
// semantic scheme color or an explicit hex value. Users who want to preserve
// exact color choices can opt out via contrast_check: false on the slide.
//
// whiteTextSafeHex is an optional allowlist of uppercase hex colors (e.g.,
// "#4472C4") that the template metadata certifies as safe for white text.
// When a shape's fill matches one of these colors and the text foreground is
// white/lt1, the auto-fix is skipped.
//
// This is called after the standard enforceTextContrastInSlide pass, which
// handles parsed slide shapes with template-inherited colors.
//
// slideIndex is the 0-based index into the input slides array. Each shape's
// swaps are stamped with a per-shape JSON path
// ("/slides/{slideIndex}/shape_grid/shapes/{i}") so contrast_autofixed findings
// point back to the specific rendered cell. The flat shape index is used because
// the original grid row/cell coordinates are not retained on the raw shape XML
// at render time.
func enforceShapeGridContrast(shapes [][]byte, themeColors []types.ThemeColor, whiteTextSafeHex map[string]bool, slideIndex int, canvas slideCanvas) ([][]byte, []ContrastSwap) {
	// Sibling cells first: a text colour shared by several cells is decided once,
	// against the worst fill in the group, so a tinted stack does not come out in
	// three colours (go-slide-creator-tnx3e). Whatever the group settled is
	// already readable, so the per-shape pass below finds nothing left to do on
	// those cells.
	shapes, allSwaps := enforceGridGroupContrast(shapes, themeColors, whiteTextSafeHex, slideIndex, canvas)
	gridPath := slidepath.ShapeGrid(slideIndex)
	for i, shape := range shapes {
		var swaps []ContrastSwap
		shapes[i], swaps = fixShapeXMLContrast(shape, themeColors, whiteTextSafeHex, canvas)
		annotateContrastSwaps(swaps, slideIndex, slidepath.Join(gridPath, fmt.Sprintf("shapes/%d", i)), "shape_grid")
		allSwaps = append(allSwaps, swaps...)
	}
	return harmonizeTextColorPerFill(shapes, allSwaps, themeColors, slideIndex, canvas)
}

// harmonizeTextColorPerFill keeps one text colour per fill on a slide. The
// per-shape pass judges each body by its own smallest text, so on p-style's
// orange a 13pt label flipped to black while larger text on the same fill kept
// white. Once any cell's colour X on fill F was replaced by Y, every other cell
// still showing X on F gets Y too: Y was chosen against the stricter bar on
// that very fill, so it is readable wherever it lands (go-slide-creator-z668n).
func harmonizeTextColorPerFill(shapes [][]byte, swaps []ContrastSwap, themeColors []types.ThemeColor, slideIndex int, canvas slideCanvas) ([][]byte, []ContrastSwap) {
	type key struct{ fill, orig string }
	decided := map[key]ContrastSwap{}
	for _, sw := range swaps {
		if sw.Source != "shape_grid" {
			continue // a group decision spans several fills and is already uniform
		}
		k := key{strings.ToUpper(sw.BackgroundColor), strings.ToUpper(sw.OriginalColor)}
		if _, ok := decided[k]; !ok {
			decided[k] = sw
		}
	}
	if len(decided) == 0 {
		return shapes, swaps
	}
	gridPath := slidepath.ShapeGrid(slideIndex)
	for i, shape := range shapes {
		fillHex := strings.ToUpper(gridContrastFillHex(shape, themeColors, canvas))
		if fillHex == "" {
			continue
		}
		fill, err := svggen.ParseColor(fillHex)
		if err != nil {
			continue
		}
		body := shapeTextBody(shape)
		bodyThreshold := bodyContrastThreshold(body)
		for _, orig := range textColorsIn(body, themeColors) {
			sw, ok := decided[key{fillHex, strings.ToUpper(orig)}]
			if !ok {
				continue
			}
			// Only where the colour misses this run's bar: a large accent
			// value that clears 3:1 keeps it (go-slide-creator-tinsz).
			fixed := replaceFailingTextColor(body, orig, sw.ReplacedColor, fill, bodyThreshold, themeColors)
			if fixed == body {
				continue
			}
			shapes[i] = []byte(strings.Replace(string(shapes[i]), body, fixed, 1))
			body = fixed
			sw.Path = slidepath.Join(gridPath, fmt.Sprintf("shapes/%d", i))
			sw.SlideIndex = slideIndex
			swaps = append(swaps, sw)
		}
	}
	return shapes, swaps
}

// fixShapeXMLContrast fixes low-contrast text in a raw shape XML fragment.
// It resolves the shape's fill color (scheme or sRGB) to hex, then replaces
// text colors in the txBody that have insufficient contrast.
//
// When the fill matches a white-text-safe accent (per whiteTextSafeHex) and the
// text foreground is white/lt1, the fix is skipped — the template metadata
// certifies that pairing as safe.
func fixShapeXMLContrast(shapeXML []byte, themeColors []types.ThemeColor, whiteTextSafeHex map[string]bool, canvas slideCanvas) ([]byte, []ContrastSwap) {
	fillHex := gridContrastFillHex(shapeXML, themeColors, canvas)
	if fillHex == "" {
		return shapeXML, nil
	}

	bgColor, err := svggen.ParseColor(fillHex)
	if err != nil {
		return shapeXML, nil
	}

	// Check if this fill is white-text-safe
	fillSafe := len(whiteTextSafeHex) > 0 && whiteTextSafeHex[strings.ToUpper(fillHex)]

	// Find txBody section
	txStart := bytes.Index(shapeXML, []byte("<p:txBody>"))
	closingTag := []byte("</p:txBody>")
	txEnd := bytes.Index(shapeXML, closingTag)
	if txStart < 0 || txEnd < 0 || txEnd <= txStart {
		return shapeXML, nil
	}
	txEnd += len(closingTag)

	txBody := string(shapeXML[txStart:txEnd])

	var swaps []ContrastSwap
	// Neutral inks are fixed against the body's SMALLEST text: an 11pt
	// supporting line needs 4.5:1 even when it sits beside a 28pt KPI value
	// (go-slide-creator-9ux4), and one cell must not split white / black.
	// A brand-coloured run is judged at its own size, so a 40pt accent value
	// that clears the 3:1 large-text bar keeps the accent
	// (go-slide-creator-tinsz).
	bodyThreshold := bodyContrastThreshold(txBody)

	// A native cell with its own fill and no text styling inherits black in
	// viewers. Reserve this fallback for ordinary generated runs. Richer
	// fragments can inherit their ink from paragraph, list or shape styles.
	black := svggen.Color{A: 1}
	fixDefaultInk := black.ContrastWith(bgColor) < bodyThreshold &&
		!strings.Contains(txBody, "<a:defRPr") &&
		!bytes.Contains(shapeXML, []byte("<p:style")) &&
		extractShapeFillHex(shapeXML, themeColors, canvas) != ""
	fixed := mapTextPropsBlocks(txBody, bodyThreshold, func(block string, threshold float64) string {
		// Shape-grid colors are author-specified on the shape's own fill, not
		// inherited through a layout, so no color map override applies.
		// Grid text that fails snaps to the palette (lt1 / dk2 / dk1, then a
		// fill shade) rather than lerping its own hue: a lerped accent2 label
		// on a dark card came out a pale salmon tint that matched nothing in
		// the template (go-slide-creator-z668n). Large brand-coloured text on
		// a light fill is the exception: the minimal darken of the accent
		// keeps its hue where a snap would paint the hero number dk1.
		snap := gridSnapsToPalette
		if threshold <= svggen.WCAGAALarge && !blockColorIsNeutral(block) && isLightBackground(bgColor) {
			snap = false
		}
		block = fixSchemeColorsForContrast(block, contrastEnv{bg: bgColor, bgHex: fillHex, theme: themeColors, authorBackground: snap}, &swaps, "shape_grid", "shape_grid", fillSafe, threshold)
		if fixDefaultInk && strings.HasPrefix(block, "<a:rPr") && !runHasAuthoredInk.MatchString(block) {
			return fixImplicitGridInk(block, bgColor, fillHex, themeColors, &swaps, threshold)
		}
		return fixSrgbColorsForContrast(block, bgColor, fillHex, themeColors, &swaps, fillSafe, threshold, snap)
	})

	if fixed == txBody {
		return shapeXML, nil // No changes needed
	}

	// Reconstruct the shape XML with the fixed txBody
	result := make([]byte, 0, len(shapeXML))
	result = append(result, shapeXML[:txStart]...)
	result = append(result, []byte(fixed)...)
	result = append(result, shapeXML[txEnd:]...)
	return result, swaps
}

// Skip fill directives and hyperlink colors the author or template controls.
// A line on the run is also left alone because its fill belongs to the stroke.
var runHasAuthoredInk = regexp.MustCompile(`<a:(?:noFill|solidFill|gradFill|blipFill|pattFill|grpFill|hlinkClick|hlinkMouseOver|ln)\b`)

func fixImplicitGridInk(block string, bg svggen.Color, bgHex string, theme []types.ThemeColor, swaps *[]ContrastSwap, threshold float64) string {
	const defaultInk = `<a:solidFill><a:srgbClr val="000000"/></a:solidFill>`
	end := strings.IndexByte(block, '>')
	start, rest := block[:end], block[end+1:]
	if prefix, selfClosing := strings.CutSuffix(start, "/"); selfClosing {
		start, rest = prefix, "</a:rPr>"
	}
	blockWithInk := start + ">" + defaultInk + rest
	if fixed := fixSrgbColorsForContrast(blockWithInk, bg, bgHex, theme, swaps, false, threshold, gridSnapsToPalette); fixed != blockWithInk {
		return fixed
	}
	return block
}

// gridSnapsToPalette is the palette-snap flag for shape-grid text: a failing
// grid colour is replaced by a template text colour, never a lerped tint of
// itself.
const gridSnapsToPalette = true

// hiddenTextMaxRatio: text on a transparent cell this close to the canvas is
// invisible by construction.
const hiddenTextMaxRatio = 1.1

// gridContrastFillHex is the background a grid cell's text is judged against,
// or "" when the cell must be left alone. On top of
// effectiveGridShapeFillHex it skips deliberately hidden text: a transparent
// cell whose literal text colour is the canvas colour (white "1" spacer
// labels on a white slide). Recolouring it would expose stray text the author
// hid on purpose (go-slide-creator-z668n).
func gridContrastFillHex(shapeXML []byte, themeColors []types.ThemeColor, canvas slideCanvas) string {
	fillHex := effectiveGridShapeFillHex(shapeXML, themeColors, canvas)
	if fillHex == "" || extractShapeFillHex(shapeXML, themeColors, canvas) != "" {
		return fillHex
	}
	ground, err := svggen.ParseColor(fillHex)
	if err != nil {
		return fillHex
	}
	literals := textColorRunRegexp.FindAllStringSubmatch(shapeTextBody(shapeXML), -1)
	if len(literals) == 0 {
		return fillHex
	}
	for _, m := range literals {
		if m[1] != "srgbClr" {
			return fillHex
		}
		c, cerr := svggen.ParseColor("#" + m[2])
		if cerr != nil || c.ContrastWith(ground) >= hiddenTextMaxRatio {
			return fillHex
		}
	}
	return ""
}

// effectiveGridShapeFillHex uses the cell's own solid fill when present, then
// the effective slide canvas for transparent cells. Unknown gradient/picture
// fills are not treated as transparent: their visible color is indeterminate.
func effectiveGridShapeFillHex(shapeXML []byte, themeColors []types.ThemeColor, canvas slideCanvas) string {
	if fill := extractShapeFillHex(shapeXML, themeColors, canvas); fill != "" {
		return fill
	}
	if canvas.hex == "" {
		return ""
	}
	spPrStart := bytes.Index(shapeXML, []byte("<p:spPr>"))
	spPrEnd := bytes.Index(shapeXML, []byte("</p:spPr>"))
	if spPrStart >= 0 && spPrEnd > spPrStart {
		spPr := shapeXML[spPrStart:spPrEnd]
		for _, unsupported := range [][]byte{[]byte("<a:solidFill"), []byte("<a:gradFill"), []byte("<a:blipFill"), []byte("<a:pattFill")} {
			if bytes.Contains(spPr, unsupported) {
				return ""
			}
		}
	}
	return canvas.hex
}

// srgbClrInFillRegexp matches <a:solidFill><a:srgbClr val="RRGGBB"/></a:solidFill>
// in text run properties. Captures the full element and the hex color.
var srgbClrInFillRegexp = regexp.MustCompile(
	`(<a:solidFill\b[^>]*>\s*<a:srgbClr\s+val=")([0-9A-Fa-f]{6})("\s*(?:/>|>[^<]*</a:srgbClr>)\s*</a:solidFill>)`,
)

// fixSrgbColorsForContrast scans an XML fragment for sRGB color references
// inside solidFill elements. For each sRGB color with insufficient contrast
// against bgColor, it is replaced with a high-contrast color.
//
// When fillSafe is true and the foreground color is white (#FFFFFF), the fix
// is skipped — the template metadata certifies that white text on this fill
// is safe.
//
// When the original foreground is a pure neutral (white or black), the fix
// snaps to dk1/lt1 (clean flip) instead of lerping to an intermediate gray.
// This avoids the muddy-gray-on-light-yellow result that the binary-search
// EnsureContrast produces when both fg and target are close to one extreme.
func fixSrgbColorsForContrast(xmlFragment string, bgColor svggen.Color, bgHex string, themeColors []types.ThemeColor, swaps *[]ContrastSwap, fillSafe bool, threshold float64, authorBackground bool, region ...*inkRegion) string {
	var over *inkRegion
	if len(region) > 0 {
		over = region[0]
	}
	return srgbClrInFillRegexp.ReplaceAllStringFunc(xmlFragment, func(match string) string {
		submatches := srgbClrInFillRegexp.FindStringSubmatch(match)
		if len(submatches) < 4 {
			return match
		}
		hexVal := submatches[2]

		// Skip fix for white text on white-text-safe fills
		if fillSafe && isWhiteOrLt1(hexVal) {
			return match
		}

		fgColor, err := svggen.ParseColor("#" + hexVal)
		if err != nil {
			return match
		}

		ratio := fgColor.ContrastWith(bgColor)
		if inkKept(fgColor, ratio, threshold, over) {
			return match // Contrast already meets the ratio this text size needs
		}

		fixedColor, _, fixedScheme := contrastReplacementScheme(hexVal, fgColor, bgColor, themeColors, regionThreshold(threshold, over), authorBackground)
		newRatio := fixedColor.ContrastWith(bgColor)
		if over == nil && !contrastSwapWorthwhile(ratio, newRatio) {
			return match
		}

		slog.Warn("text contrast fix: replacing low-contrast sRGB color",
			slog.String("source", "shape_grid"),
			slog.String("background", bgHex),
			slog.String("before", "#"+strings.ToUpper(hexVal)),
			slog.Float64("ratio_before", ratio),
			slog.String("after", fixedColor.Hex()),
			slog.String("after_scheme", fixedScheme),
			slog.Float64("ratio_after", newRatio),
		)

		*swaps = append(*swaps, ContrastSwap{
			OriginalColor:   "#" + strings.ToUpper(hexVal),
			ReplacedColor:   fixedColor.Hex(),
			BackgroundColor: bgHex,
			RatioBefore:     math.Round(ratio*100) / 100,
			RatioAfter:      math.Round(newRatio*100) / 100,
		})

		newHex := strings.TrimPrefix(fixedColor.Hex(), "#")
		return submatches[1] + newHex + submatches[3]
	})
}

// fixSchemeColorsForContrast scans an XML fragment for scheme color references
// inside solidFill elements. For each scheme color that resolves to a color
// below the caller's text-size threshold, the scheme reference is replaced
// with a high-contrast sRGB color.
//
// The replacement color is computed by the existing EnsureContrast algorithm,
// which darkens or lightens the resolved color just enough to meet the threshold
// while preserving the hue.
//
// When fillSafe is true and the foreground scheme color is lt1/bg1 (white),
// the fix is skipped — the template metadata certifies that white text on
// this fill is safe.
func fixSchemeColorsForContrast(xmlFragment string, env contrastEnv, swaps *[]ContrastSwap, shapeName, source string, fillSafe bool, threshold float64) string {
	bgColor, bgHex, themeColors, override, authorBackground := env.bg, env.bgHex, env.theme, env.override, env.authorBackground
	return schemeClrInFillRegexp.ReplaceAllStringFunc(xmlFragment, func(match string) string {
		// Extract the scheme color name from the match
		submatches := schemeClrInFillRegexp.FindStringSubmatch(match)
		if len(submatches) < 2 {
			return match
		}
		schemeName := submatches[1]

		// Skip fix for white/lt1 text on white-text-safe fills
		if fillSafe && isWhiteOrLt1(schemeName) && !shapeFillModRegexp.MatchString(match) {
			return match
		}

		// Resolve scheme color to hex the way the renderer will: through the
		// layout's color map override. On an inverted layout tx1 means lt1, and
		// reading it literally makes the pass reason about a color the slide will
		// never show (go-slide-creator-hln7).
		hexColor := resolveSchemeColorMapped(schemeName, override, themeColors)
		if hexColor == "" {
			return match // Cannot resolve, leave as-is
		}
		// A scheme's lumMod/lumOff/tint/shade/alpha changes the visible text
		// color. Judge the modified color, not the unmodified theme slot.
		hexColor = applyShapeFillModifiers(hexColor, []byte(match), themeColors, canvasOf(bgHex))
		if hexColor == "" {
			return match
		}

		// Parse the resolved color
		fgColor, err := svggen.ParseColor(hexColor)
		if err != nil {
			return match
		}

		// Use the same size-dependent threshold as the sRGB path. A 12pt
		// lt1 caption at 3.2:1 is not readable just because it uses a scheme.
		ratio := fgColor.ContrastWith(bgColor)
		if inkKept(fgColor, ratio, threshold, env.region) {
			return match
		}

		// Compute a high-contrast replacement color. For pure-neutral scheme
		// foregrounds (lt1/bg1/dk1/tx1) contrastReplacement snaps to the opposite
		// theme extreme rather than lerping into a muddy gray — this fixes the
		// white-on-light-yellow case where EnsureContrast otherwise produces
		// ~#606060.
		fixedColor, _, fixedScheme := contrastReplacementScheme(schemeName, fgColor, bgColor, themeColors, regionThreshold(threshold, env.region), authorBackground)
		newRatio := fixedColor.ContrastWith(bgColor)
		if env.region == nil && !contrastSwapWorthwhile(ratio, newRatio) {
			return match
		}

		slog.Warn("text contrast fix: replacing low-contrast scheme color",
			slog.String("shape", shapeName),
			slog.String("source", source),
			slog.String("background", bgHex),
			slog.String("before", schemeName+" "+hexColor),
			slog.Float64("ratio_before", ratio),
			slog.String("after", fixedColor.Hex()),
			slog.String("after_scheme", fixedScheme),
			slog.Float64("ratio_after", newRatio),
		)

		*swaps = append(*swaps, ContrastSwap{
			OriginalColor:   hexColor,
			ReplacedColor:   fixedColor.Hex(),
			BackgroundColor: bgHex,
			RatioBefore:     math.Round(ratio*100) / 100,
			RatioAfter:      math.Round(newRatio*100) / 100,
		})

		// Replace <a:solidFill><a:schemeClr val="X"/></a:solidFill>
		// with    <a:solidFill><a:srgbClr val="RRGGBB"/></a:solidFill>
		// (RRGGBB is the chosen theme slot's value, e.g. dk2).
		hexVal := strings.TrimPrefix(fixedColor.Hex(), "#")
		return fmt.Sprintf(`<a:solidFill><a:srgbClr val="%s"/></a:solidFill>`, hexVal)
	})
}

// runTextSize returns a run's declared size in points and whether it is bold,
// falling back to the inherited body default when the run declares no size.
func runTextSize(run *runXML) (float64, bool) {
	if run == nil || run.RunProperties == nil {
		return defaultBodyTextPt, false
	}
	pt := defaultBodyTextPt
	if run.RunProperties.FontSize != "" {
		if hundredths, err := strconv.Atoi(run.RunProperties.FontSize); err == nil && hundredths > 0 {
			pt = float64(hundredths) / 100.0
		}
	}
	return pt, run.RunProperties.Bold == "1"
}

// slideCanvas is the colour a transparent grid cell or translucent fill sits
// on. The zero value means the caller names no canvas, which differs from a
// named but empty (unmeasurable) one: translucent fills then resolve against
// the theme lt1 instead of being left unmeasured.
type slideCanvas struct {
	hex string
	set bool
}

// canvasOf names the canvas a slide shows; an empty hex is an unmeasurable one.
func canvasOf(hex string) slideCanvas { return slideCanvas{hex: hex, set: true} }

// contrastEnv is the background and palette one contrast fix is judged in: the
// colour the text sits on (as a parsed colour and hex), the theme and layout
// colour map that resolve scheme names, and whether the background came from
// the author rather than the template.
type contrastEnv struct {
	bg               svggen.Color
	bgHex            string
	theme            []types.ThemeColor
	override         map[string]string
	authorBackground bool
	// region, when set, is what the text over a picture sits on (as seen through
	// any panel under it): an ink is kept only if it reads across all of it, not
	// just against bg, the mean (go-slide-creator-0bjr3).
	region *inkRegion
	// grounded marks bg as the composited ground under the frame
	// (ground_contrast.go): a band behind it is already in bg, and text that
	// inherits no colour at all is drawn in tx1.
	grounded bool
}

// inkKept reports whether a foreground already meets the bar against the
// background and, over a picture region, reads across all of it.
func inkKept(fg svggen.Color, ratio, threshold float64, region *inkRegion) bool {
	if region != nil && region.templateOwn {
		return ratio >= threshold*artInkTolerance
	}
	return ratio >= threshold && (region == nil || region.reads(fg))
}

// regionThreshold is the bar a replacement ink is chosen at: over a picture
// region it is the one the scrim planner picked its ink at, so the ink written
// is the ink that was verified.
func regionThreshold(threshold float64, region *inkRegion) float64 {
	if region != nil {
		return svggen.WCAGAANormal
	}
	return threshold
}
