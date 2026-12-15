package fitfindings

import (
	"fmt"
	"strings"

	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slideinfer"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/textcapacity"
	"github.com/sebahrens/json2pptx/internal/textfit"
	"github.com/sebahrens/json2pptx/internal/tokens"
	"github.com/sebahrens/json2pptx/internal/types"
)

// TakeawayBandBudget returns the tallest takeaway band a slide on these
// layouts can carry — the two-line band; the frame reserves one line for a
// takeaway that does not wrap (go-slide-creator-me53q) — and the 14pt text
// budget it holds: the text width generation writes into, and the lines and
// characters that fit. It is the one measurement both the takeaway fit
// finding and list_slide_kinds' takeaway budget report
// (go-slide-creator-iubjb).
func TakeawayBandBudget(slide deckinput.SlideInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) (bandHeight, textWidth int64, budget textcapacity.Density) {
	layout := slideinfer.FindLayoutByID(layouts, slide.LayoutID)
	band := template.ResolveChromeFrameLines(layout, template.ChromeReferenceLayout(layouts), slideWidth, slideHeight, patterns.TakeawayMaxLines, slide.Source != "").Takeaway
	// The band carries the uniform shape text margin, clamped on a band
	// too short for it (pptx.EffectiveTextInsets). textcapacity and
	// textfit assume the OOXML 7.2pt / 3.6pt default sides, so hand them
	// the written text rectangle grown by those defaults.
	in := pptx.EffectiveTextInsets(&pptx.TextBody{
		Insets:     pptx.ShapeTextInsets(),
		Paragraphs: []pptx.Paragraph{{Runs: []pptx.Run{{Text: patterns.FlattenTakeaway(slide.Takeaway), FontSize: tokens.TypeScaleSubheadHPt}}}},
	}, pptx.RectEmu{CX: band.CX, CY: band.CY})
	textWidth = band.CX - in[0] - in[2] + 2*91440
	height := band.CY - in[1] - in[3] + 2*45720
	budget = textcapacity.ForPlaceholder(types.PlaceholderInfo{
		Bounds:   types.BoundingBox{Width: textWidth, Height: height},
		FontSize: tokens.TypeScaleSubheadHPt,
	}, patterns.FlattenTakeaway(slide.Takeaway))
	// The frame's two-line band is sized for two lines of 14pt plus the band's
	// own padding; the generic text budget above also takes a template inset
	// off it and rounded a band that holds two lines down to one, refusing a
	// two-line takeaway the band carries (go-slide-creator-8n3ai).
	twoLinesPt := float64(patterns.TakeawayMaxLines)*patterns.TakeawaySizePt*1.2 + 2*patterns.TakeawayPadPt + 2
	if budget.MaxLines < patterns.TakeawayMaxLines && float64(band.CY) >= twoLinesPt*types.EMUPerPoint {
		perLine := budget.MaxChars / max(budget.MaxLines, 1)
		budget.MaxLines, budget.MaxChars = patterns.TakeawayMaxLines, perLine*patterns.TakeawayMaxLines
	}
	return band.CY, textWidth, budget
}

// takeawayBesideNoFit says a slide asked for its takeaway beside the exhibit
// and got the band: the side panel is too narrow on this layout, or its
// laid-out text (the lead and its support points) is taller than the content
// area (go-slide-creator-7m8fu).
func takeawayBesideNoFit(i int) patterns.FitFinding {
	path := slidepath.SlideField(i, "takeaway_placement")
	return patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path: path,
			Code: patterns.ErrCodeTakeawayBesideNoFit,
			Message: fmt.Sprintf("slide %d: the takeaway does not fit beside the exhibit on this layout (its side panel is too narrow or too short for the text), so it is drawn as the band under the content; shorten the takeaway to keep it beside, or set takeaway_placement to \"band\"",
				i+1),
			Fix: &patterns.FixSuggestion{Kind: "use_one_of", Params: map[string]any{
				"path": path, "allowed": []string{patterns.TakeawayPlacementBand}, "requested": patterns.TakeawayPlacementBeside, "used": patterns.TakeawayPlacementBand,
			}},
		},
		Action: "info",
	}
}

// CollectTakeawayFitFindings measures the late-injected 14pt takeaway against
// the same chrome frame generation uses. No other text-fit pass sees this shape.
func CollectTakeawayFitFindings(input *deckinput.PresentationInput, layouts []types.LayoutMetadata, slideWidth, slideHeight int64) []patterns.FitFinding {
	if input == nil {
		return nil
	}
	var findings []patterns.FitFinding
	for i, slide := range input.Slides {
		if slide.Takeaway == "" {
			continue
		}
		if strings.EqualFold(slide.TakeawayPlacement, patterns.TakeawayPlacementBeside) {
			// Beside the exhibit the frame has already measured the text
			// into its side panel; a panel that cannot hold it gives way to
			// the band, which the slide is then measured against below.
			if slideChromeFrame(slide, "", layouts, slideWidth, slideHeight).TakeawayBeside {
				continue
			}
			if len(layouts) > 0 {
				findings = append(findings, takeawayBesideNoFit(i))
			}
		}
		bandHeight, width, budget := TakeawayBandBudget(slide, layouts, slideWidth, slideHeight)
		fontPt := float64(tokens.TypeScaleSubheadHPt) / 100
		measured, err := textfit.MeasureRun(patterns.FlattenTakeaway(slide.Takeaway), "Liberation Sans", fontPt, width, budget.MaxLines)
		if err != nil || measured.Lines <= budget.MaxLines {
			continue
		}
		path := slidepath.SlideField(i, "takeaway")
		findings = append(findings, patterns.FitFinding{
			ValidationError: patterns.ValidationError{
				Path: path,
				Code: patterns.ErrCodeBodyTooLong,
				Message: fmt.Sprintf("slide %d: takeaway needs %d lines at 14pt but its template chrome band holds %d; shorten it to one line (about %d average-width characters)",
					i+1, measured.Lines, budget.MaxLines, budget.MaxChars),
				Fix: &patterns.FixSuggestion{Kind: "rewrite_field", Params: map[string]any{
					"path": path, "max_lines": budget.MaxLines, "max_chars": budget.MaxChars,
				}},
			},
			Action:   "refuse",
			Measured: &patterns.Extent{HeightEMU: measured.RequiredEMU},
			Allowed:  &patterns.Extent{HeightEMU: bandHeight},
		})
	}
	return findings
}
