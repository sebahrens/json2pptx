package semantic

import (
	"strings"

	"github.com/sebahrens/json2pptx/internal/semantic/slides"
)

// Composed-slide counter: the wave 25 success measure. A slide is composed
// when it puts more than one thing on the page by design, as opposed to one
// exhibit under one title. The count is mechanical and reads only the
// authored spec, so a quality harness can track it per deck.

// Why a slide is composed (the first that applies is reported).
const (
	ComposedRegions       = "regions"          // a kind: regions split
	ComposedChartPanel    = "chart_panel"      // chart_insight with insights or an insight beside the chart
	ComposedBesideCallout = "takeaway_beside"  // the takeaway renders beside the exhibit
	ComposedExhibitText   = "exhibit_and_text" // a drawn exhibit paired with a text panel
)

// ComposedSlide is one composed slide of a deck.
type ComposedSlide struct {
	Index  int       `json:"index"`
	Kind   SlideKind `json:"kind"`
	Reason string    `json:"reason"`
}

// ComposedReport is a deck's composed-slide count.
type ComposedReport struct {
	Slides   int             `json:"slides"`
	Composed int             `json:"composed"`
	Share    float64         `json:"share"`
	Detail   []ComposedSlide `json:"detail,omitempty"`
}

// CountComposed counts the composed slides of a DeckSpec, flat or chaptered.
func CountComposed(spec *DeckSpec) ComposedReport {
	var rep ComposedReport
	if spec == nil {
		return rep
	}
	for _, sl := range deckSlides(spec) {
		if reason := composedReason(sl); reason != "" {
			rep.Detail = append(rep.Detail, ComposedSlide{Index: rep.Slides, Kind: sl.Kind, Reason: reason})
			rep.Composed++
		}
		rep.Slides++
	}
	if rep.Slides > 0 {
		rep.Share = float64(rep.Composed) / float64(rep.Slides)
	}
	return rep
}

// deckSlides lists a deck's slides in order: flat slides, or a structure's
// cover, section slides and closing.
func deckSlides(spec *DeckSpec) []SlideSpec {
	if spec.Structure == nil {
		return spec.Slides
	}
	var out []SlideSpec
	if spec.Structure.Cover != nil {
		out = append(out, *spec.Structure.Cover)
	}
	for _, sec := range spec.Structure.Sections {
		out = append(out, sec.Slides...)
	}
	if spec.Structure.Closing != nil {
		out = append(out, *spec.Structure.Closing)
	}
	return out
}

// pairedPatterns are raw patterns that set a drawn exhibit beside a text
// panel.
var pairedPatterns = map[string]bool{
	"chart-insights-split": true, "image-text-split": true, "text-sidebar": true,
}

// composedReason names why a slide is composed, or "" when it is not.
func composedReason(sl SlideSpec) string {
	switch sl.Kind {
	case KindRegions:
		return ComposedRegions
	case KindChartInsight:
		if hasText(sl.Body["insights"]) || hasText(sl.Body["insight"]) {
			return ComposedChartPanel
		}
	case KindLayoutPage:
		if layoutPagePairs(sl.Body) {
			return ComposedExhibitText
		}
	case KindRawJSON2pptx:
		if rawSlidePairs(sl.Body) {
			return ComposedExhibitText
		}
	}
	if placement, _ := TakeawayPlacement(sl); placement == slides.PlacementBeside {
		return ComposedBesideCallout
	}
	return ""
}

// hasText reports a non-empty string or a list holding one.
func hasText(v any) bool {
	switch t := v.(type) {
	case string:
		return strings.TrimSpace(t) != ""
	case []any:
		for _, e := range t {
			if hasText(e) {
				return true
			}
			if m, ok := e.(map[string]any); ok && len(m) > 0 {
				return true
			}
		}
	}
	return false
}

// layoutPagePairs reports a layout_page whose slots hold a drawn exhibit (a
// chart, diagram or table) and a text slot.
func layoutPagePairs(body map[string]any) bool {
	slots, _ := body["slots"].(map[string]any)
	exhibit, text := false, false
	for _, v := range slots {
		if m, ok := v.(map[string]any); ok {
			for _, key := range []string{"data", "rows", "headers", "diagram"} {
				if _, has := m[key]; has {
					exhibit = true
				}
			}
			continue
		}
		if hasText(v) {
			text = true
		}
	}
	return exhibit && text
}

// rawSlidePairs reports a raw_json2pptx slide that nests patterns (compose)
// or uses a pattern that pairs an exhibit with a text panel.
func rawSlidePairs(body map[string]any) bool {
	raw, _ := body["slide"].(map[string]any)
	if _, nested := raw["compose"]; nested {
		return true
	}
	pat, _ := raw["pattern"].(map[string]any)
	name, _ := pat["name"].(string)
	return pairedPatterns[name]
}
