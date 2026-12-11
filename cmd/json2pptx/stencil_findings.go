package main

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"sync/atomic"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/generator"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/stencil"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/svggen"
)

// Stencil slot fit and contrast findings (go-slide-creator-oy79w). A stencil
// slide's text is laid out by the stencil's own shapes, so the checks measure
// each filled slot against ITS text frame: the supplied text at the authored
// size and weight, wrapped inside the shape minus insets, the same metrics as
// TEXT_EXCEEDS_SHAPE. Findings reuse fit_overflow and TEXT_BELOW_READABLE_MIN
// and sit at the stencil value path (/slides/3/stencil/values/steps/2/body).
// Low contrast against the shape's fill is STENCIL_LOW_CONTRAST: cloned
// shapes are never recoloured by the renderer.

// stencilTemplatesDir is the --templates-dir (or MCP templates dir) of the
// entry point that is validating, so the pack beside a named template is
// found the way the template is. Set by fitReportGeometry and the stencil
// MCP tools; empty falls back to the default search path.
var stencilTemplatesDir atomic.Value

func noteStencilTemplatesDir(dir string) { stencilTemplatesDir.Store(dir) }

func currentStencilTemplatesDir() string {
	s, _ := stencilTemplatesDir.Load().(string)
	return s
}

// stencilPackForInput loads the stencil pack beside the deck's template, or
// nil when the template has none (or cannot be resolved: generation reports
// that).
func stencilPackForInput(input *PresentationInput) (pack *stencil.Pack, resolved bool) {
	var path string
	var cleanup = func() {}
	switch {
	case input.TemplatePath != "":
		p, err := resolveDeckTemplatePath(input.TemplatePath, "")
		if err != nil {
			return nil, false
		}
		path = p
	case input.Template != "":
		p, c, err := resolveTemplatePath(input.Template, currentStencilTemplatesDir())
		if err != nil {
			return nil, false
		}
		path, cleanup = p, c
	default:
		return nil, false
	}
	defer cleanup()
	pack, err := stencil.LoadTemplatePack(path)
	if err != nil {
		return nil, false
	}
	return pack, true
}

func hasStencilSlide(input *PresentationInput) bool {
	for i := range input.Slides {
		if input.Slides[i].Stencil != nil {
			return true
		}
	}
	return false
}

var stencilIndexRe = regexp.MustCompile(`\[(\d+)\]`)

// stencilValuePointer is the JSON pointer of slot path "steps[2].body" below
// the slide: /slides/3/stencil/values/steps/2/body.
func stencilValuePointer(slideIdx int, slotPath string) string {
	p := stencilIndexRe.ReplaceAllString(slotPath, ".$1")
	return fmt.Sprintf("/slides/%d/stencil/values/%s", slideIdx, strings.ReplaceAll(p, ".", "/"))
}

// collectStencilFindings measures every filled slot of every stencil slide.
func collectStencilFindings(input *PresentationInput, layouts []types.LayoutMetadata, theme *types.ThemeInfo) []patterns.FitFinding {
	if input == nil || !hasStencilSlide(input) {
		return nil
	}
	pack, resolved := stencilPackForInput(input)
	if !resolved {
		return nil // generation reports an unresolvable template
	}
	// Each slide measures and checks contrast through the theme of its own
	// layout's master (go-slide-creator-m6wue); measurers are built once per
	// distinct theme.
	measurers := map[*types.ThemeInfo]*geomMeasurer{}
	slideThemes, _ := slideLayoutThemes(input, layouts, theme)
	mode := tokens.ParseViewingMode(input.ViewingMode)
	var predicted []*types.LayoutMetadata
	if theme != nil && len(theme.Colors) > 0 {
		predicted = predictSlideLayouts(input, layouts)
	}
	var out []patterns.FitFinding
	for si := range input.Slides {
		slide := &input.Slides[si]
		if slide.Stencil == nil {
			continue
		}
		if bad := stencilSelectionFinding(pack, slide.Stencil, si); bad != nil {
			out = append(out, *bad)
			continue
		}
		colors, m := stencilSlideTheme(measurers, slideThemes, si, theme)
		st, _ := pack.Get(slide.Stencil.ID)
		frames := st.SlotFrames(slide.Stencil.Values)
		contrastOn := colors != nil && (slide.ContrastCheck == nil || *slide.ContrastCheck)
		slideBg := ""
		if contrastOn {
			var inheritedFrom *types.LayoutMetadata
			if si < len(predicted) {
				inheritedFrom = predicted[si]
			}
			slideBg = stencilSlideBackground(slide, inheritedFrom, colors)
		}
		for _, f := range frames {
			if strings.TrimSpace(f.Text) == "" {
				continue
			}
			path := stencilValuePointer(si, f.Path)
			out = append(out, stencilFitFindings(m, mode, f, path)...)
			if contrastOn {
				if c := stencilContrastFinding(f, path, slideBg, colors); c != nil {
					out = append(out, *c)
				}
			}
		}
	}
	return out
}

// stencilSlideTheme is the theme colours and text measurer of slide si, the
// measurer built once per distinct theme.
func stencilSlideTheme(measurers map[*types.ThemeInfo]*geomMeasurer, slideThemes []*types.ThemeInfo, si int, theme *types.ThemeInfo) ([]types.ThemeColor, *geomMeasurer) {
	if si < len(slideThemes) {
		theme = slideThemes[si]
	}
	var colors []types.ThemeColor
	if theme != nil && len(theme.Colors) > 0 {
		colors = theme.Colors
	}
	m := measurers[theme]
	if m == nil {
		m = newGeomMeasurer(theme)
		measurers[theme] = m
	}
	return colors, m
}

// stencilSlideBackground is the canvas a stencil slide's text sits on: the
// authored background, else the predicted layout's, in the slide's theme colours.
func stencilSlideBackground(slide *SlideInput, layout *types.LayoutMetadata, colors []types.ThemeColor) string {
	inherited, unknown := "", false
	if layout != nil {
		unknown = layout.BackgroundUnknown
		inherited = layout.BackgroundHex
		if layout.BackgroundRef != "" {
			inherited = template.ResolveBackgroundRefHexWithMods(layout.BackgroundRef, layout.BackgroundMods, colors)
		}
	}
	return generator.EffectiveGridBackgroundHexKnown(backgroundSpecFor(slide), inherited, unknown, colors)
}

// stencilShrinkFloor is how far normAutofit may shrink a slot's text.
const stencilShrinkFloor = 0.25

func stencilTextFits(m *geomMeasurer, f stencil.SlotFrame, scale float64) (fits bool, blockH float64) {
	size := f.SizePt * scale
	var t geomText
	for _, line := range strings.Split(f.Text, "\n") {
		t.Paragraphs = append(t.Paragraphs, geomParagraph{Text: line, SizePt: size, Bold: f.Bold})
	}
	avail := f.WidthPt
	if f.NoWrap {
		avail = math.MaxFloat64 / 4
	}
	w, h := m.TextBlockPt(t, avail)
	if f.NoWrap {
		w = 0
		for _, p := range t.Paragraphs {
			w = math.Max(w, m.WidthPt(p.Text, p.SizePt, p.Bold))
		}
	}
	return h <= f.HeightPt*textExceedsTolerance && w <= f.WidthPt*textExceedsTolerance, h
}

// stencilFitFindings checks one slot's text against its frame: overflow with
// no shrink available is fit_overflow; a shrink (or the authored size) below
// the viewing-mode floor is TEXT_BELOW_READABLE_MIN.
func stencilFitFindings(m *geomMeasurer, mode tokens.ViewingMode, f stencil.SlotFrame, path string) []patterns.FitFinding {
	if f.WidthPt <= 0 || f.HeightPt <= 0 {
		return nil
	}
	scale := 1.0
	fits, blockH := stencilTextFits(m, f, 1)
	if !fits && f.Autofit == stencil.AutofitGrow {
		return nil // the shape grows with its text
	}
	if !fits && f.Autofit == stencil.AutofitShrink {
		fits = false
		for s := 0.95; s >= stencilShrinkFloor-1e-9; s -= 0.05 {
			if ok, _ := stencilTextFits(m, f, s); ok {
				scale, fits = s, true
				break
			}
		}
		if !fits {
			scale = stencilShrinkFloor
		}
	}
	var out []patterns.FitFinding
	if !fits {
		text := []rune(f.Text)
		maxChars := int(float64(len(text)) * math.Min(1, f.HeightPt/math.Max(blockH, 1)) * 0.9)
		sample := len([]rune(f.Sample))
		msg := fmt.Sprintf("slot %q text needs about %.0fpt of height but the stencil gives it %.0fpt at %.0fpt type", f.Path, blockH, f.HeightPt, f.SizePt)
		if f.Autofit == stencil.AutofitShrink {
			msg += " even shrunk to the autofit floor"
		} else {
			msg += " with no autofit"
		}
		msg += fmt.Sprintf("; shorten it to about %d characters (the stencil's own text has %d)", maxChars, sample)
		out = append(out, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path:    path,
				Code:    patterns.ErrCodeFitOverflow,
				Message: msg,
				Fix: &patterns.FixSuggestion{Kind: "reduce_text", Params: map[string]any{
					"strategy": "shorten", "max_chars": maxChars, "slot": f.Path, "sample_chars": sample,
				}},
			},
			Action:        "shrink_or_split",
			Measured:      &patterns.Extent{HeightEMU: int64(blockH * types.EMUPerPoint)},
			Allowed:       &patterns.Extent{HeightEMU: int64(f.HeightPt * types.EMUPerPoint)},
			OverflowRatio: overflowRatio(blockH, f.HeightPt),
		})
	}
	paras := splitCellParagraphs(f.Text, f.SizePt, f.Bold)
	role := cellTextRole(f.SizePt, f.Bold, f.Text, populatedCellParagraphs(paras))
	effectiveHPt := int(math.Round(f.SizePt * scale * 100))
	ctx := fmt.Sprintf("stencil slot authored %.0fpt", f.SizePt)
	source := "authored"
	if scale < 1 {
		ctx = fmt.Sprintf("slot text overflows; autofit shrinks %.0fpt to ~%.1fpt", f.SizePt, f.SizePt*scale)
		source = "predicted"
	}
	if rf := generator.NewReadabilityFinding(generator.ReadabilityFindingInput{
		Path: path, Mode: mode, Role: role, EffectiveHPt: effectiveHPt,
		Paragraphs: len(paras), Context: ctx, MeasurementSource: source,
	}); rf != nil {
		out = append(out, *rf)
	}
	return out
}

// resolveStencilColor resolves a stencil colour (scheme name or literal)
// with its transforms through the deck theme; "" when unresolved.
func resolveStencilColor(c stencil.Color, colors []types.ThemeColor) string {
	return template.ResolveBackgroundRefHexWithMods(c.Ref, c.Mods, colors)
}

// stencilContrastFinding reports a slot whose text colour fails WCAG AA
// against the fill behind it. Gradient or picture backdrops and unresolvable
// colours are skipped: nothing measurable.
func stencilContrastFinding(f stencil.SlotFrame, path, slideBg string, colors []types.ThemeColor) *patterns.FitFinding {
	if !f.TextColorKnown || f.Backdrop.Kind == stencil.PaintOther {
		return nil
	}
	bgHex := slideBg
	where := "the slide background"
	if f.Backdrop.Kind == stencil.PaintSolid {
		bgHex = resolveStencilColor(f.Backdrop.Color, colors)
		where = "the slot's fill"
		if f.BackdropName != "" {
			where = fmt.Sprintf("the fill of %q behind it", f.BackdropName)
		}
	}
	fgHex := resolveStencilColor(f.TextColor, colors)
	if fgHex == "" || bgHex == "" {
		return nil
	}
	fg, err1 := svggen.ParseColor(fgHex)
	bg, err2 := svggen.ParseColor(bgHex)
	if err1 != nil || err2 != nil {
		return nil
	}
	threshold := generator.ContrastThreshold(f.SizePt, f.Bold)
	ratio := fg.ContrastWith(bg)
	if ratio >= threshold {
		return nil
	}
	return &patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path,
			Code: patterns.ErrCodeStencilLowContrast,
			Message: fmt.Sprintf("slot %q text %s on %s (%s) has contrast %.1f:1, below the %.1f:1 WCAG AA minimum; the renderer does not recolour stencil shapes — pick another stencil or restyle the slot in the pack",
				f.Path, strings.ToUpper(fgHex), where, strings.ToUpper(bgHex), math.Round(ratio*10)/10, threshold),
		},
		Action: "review",
	}
}

var stencilValueProblemRe = regexp.MustCompile(`^values\.([A-Za-z0-9_.\[\]]+)`)

// stencilSelectionFinding refuses a slide whose stencil generation cannot
// render: no pack beside the template, an unknown id, an invalid stencil, or
// values that miss or add slots (the first problem, at its value path).
func stencilSelectionFinding(pack *stencil.Pack, in *deckinput.StencilInput, si int) *patterns.FitFinding {
	base := fmt.Sprintf("/slides/%d/stencil", si)
	refuse := func(path, msg string) *patterns.FitFinding {
		return &patterns.FitFinding{
			ValidationError: patterns.ValidationError{Path: path, Code: string(diagnostics.CodeInvalidSlide), Message: msg},
			Action:          "refuse",
		}
	}
	if pack == nil {
		return refuse(base+"/id", fmt.Sprintf("stencil %q: the template has no stencil pack (a %s file beside it)", in.ID, stencil.PackSuffix))
	}
	st, ok := pack.Get(in.ID)
	if !ok {
		return refuse(base+"/id", fmt.Sprintf("stencil %q is not in the template's pack (available: %s); %s", in.ID, strings.Join(pack.IDs(), ", "), stencilListingHint()))
	}
	_, err := st.Render(in.Values)
	var re *stencil.RenderError
	if !errors.As(err, &re) || len(re.Problems) == 0 {
		return nil
	}
	path := base + "/values"
	if m := stencilValueProblemRe.FindStringSubmatch(re.Problems[0]); m != nil {
		path = fmt.Sprintf("/slides/%d/stencil/values/%s", si, strings.ReplaceAll(stencilIndexRe.ReplaceAllString(m[1], ".$1"), ".", "/"))
	}
	msg := re.Problems[0]
	if len(re.Problems) > 1 {
		msg += fmt.Sprintf(" (and %d more)", len(re.Problems)-1)
	}
	return refuse(path, "stencil "+in.ID+": "+msg)
}

// stencilListingHint names the call that lists a template's stencils with
// their slots: show_stencil where the profile lists it, else list_slide_kinds.
func stencilListingHint() string {
	if toolIsAdvertised("show_stencil") {
		return "show_stencil lists them"
	}
	return `list_slide_kinds kinds:["stencil"] with template lists them`
}
