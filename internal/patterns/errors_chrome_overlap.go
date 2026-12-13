package patterns

import "fmt"

// CONTENT_OVER_CHROME (go-slide-creator-jw11a): the final slide's drawn
// content (shapes, a table, a picture) crosses template chrome — the footer
// band, a logo tab, a header band. The content frame already keeps drawn
// content out of the artwork; this is the geometric check on the result, for
// what a pattern, a raw shape_grid or an explicit frame still pushed over it.
const ErrCodeContentOverChrome = "CONTENT_OVER_CHROME"

func init() {
	patternChoiceCodes[ErrCodeContentOverChrome] = true

	findingMetaRegistry[ErrCodeContentOverChrome] = FindingMeta{
		Code:        ErrCodeContentOverChrome,
		Summary:     "Drawn content (shapes, a table, a picture) crosses the template's footer band, logo or other artwork.",
		Severity:    "review",
		WhenEmitted: "Generation measures the finished slide: every non-placeholder shape, table and picture against the artwork the slide's layout and master draw (a logo tab, an edge stripe, a header or footer band) and the top of the footer chrome. A crossing of more than 0.05in on both axes is reported once per slide, naming the shape, the artwork and the overlap; fix.params.overlap_in, fix.params.chrome and fix.params.max_height_pct (the height cap, in percent of the content area, that clears the artwork) say how far and by how much. A full-bleed picture is CHROME_OVER_IMAGE's business, not this one's. A content slide on a layout whose artwork is spread over the page (picture cut-outs covering a quarter of the slide, a busy background picture) is reported once per deck at /slides, naming the layout, with fix.params.layout. Costs 25 points on its slide; it counts toward the gate's problem-slide share.",
		RemediationSteps: []string{
			"Cap the exhibit's height with set_max_height_pct (fix.params.max_height_pct) so its bottom edge clears the artwork.",
			"Or move the content up, give the slide a layout whose artwork leaves the area free, or drop the element that reaches the chrome.",
		},
		ExampleBefore: `{"kind":"pillars","title":"Three pillars rest on shared enablers"}  // the foundation row sits on the logo tab`,
		ExampleAfter:  `Apply fix.kind set_max_height_pct with fix.params.max_height_pct (88): the foundation row ends above the logo tab.`,
		RelatedCodes:  []string{ErrCodeFooterCollision, ErrCodeChromeCollision, ErrCodeChromeOverImage},
	}
}

// ContentOverBusyBackground builds the deck-level CONTENT_OVER_CHROME review
// finding for a content slide on a layout whose artwork is spread over the page
// (go-slide-creator-vp9ll). It is emitted once per deck, at path, naming the
// layout and the first slide on it.
func ContentOverBusyBackground(path string, slideNum int, layoutName string) FitFinding {
	hint := "use a plainer layout of the same template for content slides (a flat background, artwork at the edges only), or accept that text and exhibits sit on the artwork"
	params := map[string]any{
		"path":   path,
		"layout": layoutName,
		"chrome": "background artwork spread over the page",
		"hint":   hint,
	}
	return FitFinding{
		ValidationError: ValidationError{
			Path: path,
			Code: ErrCodeContentOverChrome,
			Message: fmt.Sprintf("slide %d: layout %q draws artwork over the whole page, so the content frame cannot keep text and exhibits clear of it; %s",
				slideNum, layoutName, hint),
			Fix: &FixSuggestion{Kind: "review", Params: params},
		},
		Action: "review",
	}
}

// ContentOnScrim builds the CONTENT_OVER_CHROME info finding for a content
// slide on a busy layout whose content sits on a scrim panel (the page colour
// at about 88% opacity) over the background artwork, because no rectangle of the
// frame is free of it (go-slide-creator-hnp68). It replaces the review finding
// ContentOverBusyBackground: the text is legible, only the artwork is covered.
func ContentOnScrim(path string, slideNum int, layoutName string) FitFinding {
	hint := "accept the panel, or use a plainer layout of the same template (a flat background, artwork at the edges only)"
	params := map[string]any{
		"path":   path,
		"layout": layoutName,
		"chrome": "background artwork spread over the page",
		"hint":   hint,
	}
	return FitFinding{
		ValidationError: ValidationError{
			Path: path,
			Code: ErrCodeContentOverChrome,
			Message: fmt.Sprintf("slide %d: content sits on a scrim over background artwork (layout %q); %s",
				slideNum, layoutName, hint),
			Fix: &FixSuggestion{Kind: "review", Params: params},
		},
		Action: "info",
	}
}

// ContentOverChrome builds the CONTENT_OVER_CHROME review finding. shape is
// the drawn element ("shape", "table", "picture" with its name), chrome the
// artwork it crosses, overlapIn the larger of the two overlap extents.
// maxHeightPct is the height cap that clears the artwork, 0 when no vertical
// cap does (side artwork): the fix is then advisory.
func ContentOverChrome(path string, slideNum int, shape, chrome string, overlapIn float64, maxHeightPct int) FitFinding {
	params := map[string]any{
		"path":       path,
		"shape":      shape,
		"chrome":     chrome,
		"overlap_in": overlapIn,
	}
	fix := &FixSuggestion{Kind: "review", Params: params}
	hint := "move the content inside the content area (a raw shape_grid: its bounds), or use a layout whose artwork leaves the area free"
	if maxHeightPct > 0 {
		fix.Kind = "set_max_height_pct"
		params["max_height_pct"] = maxHeightPct
		hint = fmt.Sprintf("cap the pattern at max_height_pct %d so it ends above the artwork", maxHeightPct)
	}
	params["hint"] = hint
	return FitFinding{
		ValidationError: ValidationError{
			Path: path,
			Code: ErrCodeContentOverChrome,
			Message: fmt.Sprintf("slide %d: %s crosses the template's %s by %.2fin; %s",
				slideNum, shape, chrome, overlapIn, hint),
			Fix: fix,
		},
		Action: "review",
	}
}
