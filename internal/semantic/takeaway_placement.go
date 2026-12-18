package semantic

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/semantic/slides"
	"github.com/sebahrens/json2pptx/internal/textdist"
)

// Takeaway placement (go-slide-creator-7m8fu).
//
// No kind requires a takeaway, and a takeaway is no longer one device. A
// slide says where its conclusion goes with takeaway_placement: band (the
// line under the content), beside (a callout next to the exhibit, which keeps
// about 72% of the width; on a chart_insight the lead line of the insights
// panel) or annotation (drawn on the chart, anchored by takeaway_anchor).
// Unset, a chart_insight and an exhibit that narrows well (a table of up to 4
// columns, a bridge, a comparison, pillars, a matrix, a heat
// map, an architecture) take beside, and every other kind the band, so a deck
// mixes devices by default (go-slide-creator-gh5tj). band opts out.

func init() {
	// Every kind that reads a takeaway reads its placement. This runs after
	// the consulting kinds have registered their fields (init order follows
	// the file names).
	for kind, fields := range kindPayloadFields {
		if _, ok := fields["takeaway"]; !ok || kind == KindImageHero {
			continue
		}
		placements := []string{slides.PlacementBand, slides.PlacementBeside}
		desc := "beside the exhibit (default for an exhibit it fits) or band."
		if kind == KindChartInsight {
			placements = slides.TakeawayPlacements
			desc = "beside (default: leads the insights), annotation (on a bar/line chart) or band."
			fields["takeaway_anchor"] = payloadField{typ: "object", schema: takeawayAnchorSchema, objectKeys: []string{"category", "series"},
				desc: "annotation target: a category label or {category, series?}. Default: highlighted, else last."}
		}
		fields["takeaway_placement"] = payloadField{typ: "string", enum: placements, desc: desc}
		if shapes, ok := kindFieldShapes[kind]; ok {
			shapes["takeaway_placement"] = shapeString
		}
	}
}

// takeawayAnchorSchema is a takeaway_anchor: a category label, or
// {category, series}.
func takeawayAnchorSchema() map[string]any {
	// Stated as its two shapes only: the validator checks the object's keys
	// (objectKeys), and the embedded tool schema is at its byte budget.
	return map[string]any{"type": []any{"string", "object"}}
}

// TakeawayPlacement resolves where a slide draws its takeaway. reason is set
// when the authored takeaway_placement would not fit and names why; placement
// is then the one the slide takes instead. A slide without a takeaway has
// nothing to place and resolves to band.
func TakeawayPlacement(slide SlideSpec) (placement, reason string) {
	if slide.String("takeaway") == "" {
		return slides.PlacementBand, ""
	}
	if slide.Kind == KindChartInsight {
		return slides.ChartTakeawayPlacement(slide.Body)
	}
	switch slides.RequestedTakeawayPlacement(slide.Body) {
	case slides.PlacementBeside:
		if why := slides.BesideProblem(string(slide.Kind), slide.Body); why != "" {
			return slides.PlacementBand, why
		}
		return slides.PlacementBeside, ""
	case "":
		// Unset: an exhibit that narrows well draws its takeaway beside,
		// any other kind (and an exhibit too wide for the side panel) keeps
		// the band, without comment (go-slide-creator-gh5tj).
		if slides.DefaultBesideProblem(string(slide.Kind), slide.Body) == "" && slides.BesideProblem(string(slide.Kind), slide.Body) == "" {
			return slides.PlacementBeside, ""
		}
	}
	return slides.PlacementBand, ""
}

// applyTakeawayPlacement sets a compiled slide's takeaway beside the exhibit
// when the slide resolves to that placement. A chart_insight places its own
// takeaway (the panel's lead line, or the chart's callout) at compile.
func applyTakeawayPlacement(compiled *deckinput.SlideInput, si *SlideIR, sm *SourceMap, outputIndex int) {
	if compiled.Takeaway == "" || si.Kind == KindChartInsight {
		return
	}
	if placement, _ := TakeawayPlacement(SlideSpec{Kind: si.Kind, Body: si.Body}); placement != slides.PlacementBeside {
		return
	}
	semSlide := si.SourcePath
	if semSlide == "" {
		semSlide = fmt.Sprintf("slides[%d]", si.SourceIndex)
	}
	link := slides.ApplyBesideTakeaway(compiled, fmt.Sprintf("slides[%d]", outputIndex), semSlide)
	registerSourceLink(sm, compiled, link, outputIndex, si.SourceIndex)
}

// info appends a note that never blocks: it says what the compiler did.
func (s *semDiags) info(path, code, msg string, details map[string]any) {
	if s.strict == StrictnessOff {
		return
	}
	s.out = append(s.out, diagnostics.Diagnostic{Code: code, Message: msg, Path: path, Severity: diagnostics.SeverityInfo, Details: details})
}

// validateTakeawayPlacement reports a takeaway_placement the slide cannot
// take: an unknown value or an annotation with no chart to draw it on is an
// error; a placement that would not fit is a note naming the one used.
func validateTakeawayPlacement(path string, slide SlideSpec, s *semDiags) {
	if _, reads := kindPayloadFields[slide.Kind]["takeaway_placement"]; !reads {
		return
	}
	validateTakeawayAnchor(path, slide, s)
	if _, isString := slide.Body["takeaway_placement"].(string); !isString {
		return
	}
	requested := slides.RequestedTakeawayPlacement(slide.Body)
	allowed := []string{slides.PlacementBeside, slides.PlacementBand}
	chart := slide.Kind == KindChartInsight && slides.ChartTakesAnnotation(slide.Body)
	if chart {
		allowed = []string{slides.PlacementBeside, slides.PlacementAnnotation, slides.PlacementBand}
	}
	fix := func(suggest string) *diagnostics.Fix {
		return &diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": path + ".takeaway_placement", "allowed": allowed, "did_you_mean": suggest}}
	}
	switch {
	case !slices.Contains(slides.TakeawayPlacements, requested):
		suggest, _ := textdist.Closest(requested, allowed)
		if suggest == "" {
			suggest = allowed[0]
		}
		s.hard(path+".takeaway_placement", diagnostics.CodeSemanticTakeawayPlacement,
			fmt.Sprintf("takeaway_placement %q is not a placement; use one of %s", requested, strings.Join(allowed, ", ")))
		s.out[len(s.out)-1].Fix = fix(suggest)
		return
	case requested == slides.PlacementAnnotation && !chart:
		why := fmt.Sprintf("a %s slide has no chart to draw the takeaway on", slide.Kind)
		if slide.Kind == KindChartInsight {
			why = "only an upright bar or line chart with data takes a callout annotation"
		}
		s.hard(path+".takeaway_placement", diagnostics.CodeSemanticTakeawayPlacement,
			fmt.Sprintf("takeaway_placement \"annotation\" is not available here: %s; did you mean \"beside\" (a callout next to the exhibit) or \"band\" (the line under it)?", why))
		s.out[len(s.out)-1].Fix = fix(slides.PlacementBeside)
		return
	}
	if used, reason := TakeawayPlacement(slide); reason != "" && used != requested {
		s.info(path+".takeaway_placement", diagnostics.CodeSemanticTakeawayPlacementFallback,
			fmt.Sprintf("takeaway_placement %q does not fit this slide (%s), so the takeaway is drawn as %q", requested, reason, used),
			map[string]any{"requested": requested, "used": used, "reason": reason})
	}
}

// validateTakeawayAnchor reports a takeaway_anchor that names no category or
// series of the chart; the callout then points at the default data point.
func validateTakeawayAnchor(path string, slide SlideSpec, s *semDiags) {
	if slide.Kind != KindChartInsight {
		return
	}
	field, allowed := slides.TakeawayAnchorProblem(slide.Body)
	if field == "" {
		return
	}
	s.advisoryFix(path+".takeaway_anchor", diagnostics.CodeSemanticReferenceUnresolved,
		fmt.Sprintf("takeaway_anchor names a %s the chart does not have, so the callout points at the default data point; the chart has: %s", field, joinOrNone(allowed)),
		&diagnostics.Fix{Kind: "use_one_of", Params: map[string]any{"path": path + ".takeaway_anchor", "allowed": allowed}})
}

// Thresholds of the deck-level takeaway advisory.
const (
	// takeawayRepetitiveMinSlides is the smallest deck the band share is
	// judged on: one takeaway on a three-slide deck is not a habit.
	takeawayRepetitiveMinSlides = 4
	// takeawayRestatesTitleOverlap is the share of words a takeaway and its
	// title have in common from which the takeaway only repeats the title.
	takeawayRestatesTitleOverlap = 0.75
)

// validateTakeawayRepetition is the one-per-deck note for takeaways that
// read as a repeated device: more than half of the content slides end in the
// band, or a takeaway restates its slide's title. The action title carries
// the point; a takeaway is for the "so what" the title does not state.
func validateTakeawayRepetition(sources []sourcedSlide, s *semDiags) {
	content, band := 0, 0
	var restating, banded []string
	for _, source := range sources {
		slide := source.Slide
		switch slide.Kind {
		case KindTitle, KindSection, KindAgenda, KindClosing, KindRawJSON2pptx:
			continue
		}
		content++
		takeaway := slide.String("takeaway")
		if takeaway == "" {
			continue
		}
		restates := wordOverlap(slide.String("title"), takeaway) >= takeawayRestatesTitleOverlap
		if restates {
			restating = append(restating, source.SourcePath+".takeaway")
		}
		if placement, _ := TakeawayPlacement(slide); placement == slides.PlacementBand && !kindConclusionPresent(slide) && !comparisonVerdict(slide.Kind) {
			band++
			if !restates {
				banded = append(banded, source.SourcePath+".takeaway")
			}
		}
	}
	heavy := content >= takeawayRepetitiveMinSlides && band*2 > content
	if !heavy && len(restating) == 0 {
		return
	}
	var parts []string
	details := map[string]any{"content_slides": content, "band_slides": band}
	path := "slides"
	if heavy {
		parts = append(parts, fmt.Sprintf("%d of %d content slides end in the same takeaway band", band, content))
	}
	if len(restating) > 0 {
		parts = append(parts, fmt.Sprintf("%d takeaway(s) repeat their slide's title", len(restating)))
		details["restating"] = restating
		if !heavy {
			path = restating[0]
		}
	}
	// The patch removes every takeaway that repeats its title, then the last
	// band takeaways until at most half of the content slides keep one.
	drop := slices.Clone(restating)
	for left := band - countBandRestating(restating, sources); heavy && left*2 > content && len(banded) > 0; left-- {
		drop = append(drop, banded[len(banded)-1])
		banded = banded[:len(banded)-1]
	}
	var patch []map[string]any
	for _, p := range drop {
		patch = append(patch, map[string]any{"op": "remove", "path": jsonPointer(p)})
	}
	details["patch"] = patch
	n := len(s.out)
	s.info(path, diagnostics.CodeSemanticTakeawayRepetitive,
		strings.Join(parts, " and ")+": apply details.patch to remove the takeaways the titles already state, and vary the rest with takeaway_placement (beside the exhibit, or annotation on a chart)",
		details)
	if len(s.out) > n {
		paths := make([]any, len(drop))
		for i, p := range drop {
			paths[i] = p
		}
		s.out[len(s.out)-1].Fix = &diagnostics.Fix{Kind: "remove_field", Params: map[string]any{"paths": paths}}
	}
}

// comparisonVerdict reports a kind that weighs rows or options against each
// other: its takeaway is the verdict of that comparison, one per exhibit by
// design, so a deck of them is not a repeated device
// (go-slide-creator-jbu6e).
func comparisonVerdict(k SlideKind) bool {
	switch k {
	case KindComparison, KindOptionMatrix, KindPillars, KindMatrix2x2, KindRiskHeatmap, KindFramework:
		return true
	}
	return false
}

// countBandRestating is how many of the restating takeaways are also counted
// as band slides: those are removed by the first part of the patch, so they
// leave the band count too.
func countBandRestating(restating []string, sources []sourcedSlide) int {
	n := 0
	for _, source := range sources {
		if !slices.Contains(restating, source.SourcePath+".takeaway") {
			continue
		}
		if placement, _ := TakeawayPlacement(source.Slide); placement == slides.PlacementBand && !kindConclusionPresent(source.Slide) {
			n++
		}
	}
	return n
}

// jsonPointer turns a source path such as slides[3].takeaway into /slides/3/takeaway.
func jsonPointer(path string) string {
	r := strings.NewReplacer("[", "/", "]", "", ".", "/")
	p := r.Replace(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

// wordOverlap is the share of the longer text's distinct words the two
// texts have in common (0 when either has none).
func wordOverlap(a, b string) float64 {
	words := func(text string) map[string]bool {
		out := map[string]bool{}
		for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) }) {
			if len([]rune(w)) > 1 {
				out[w] = true
			}
		}
		return out
	}
	x, y := words(a), words(b)
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	shared := 0
	for w := range x {
		if y[w] {
			shared++
		}
	}
	return float64(shared) / float64(max(len(x), len(y)))
}
