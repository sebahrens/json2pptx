package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pipeline"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/slidepath"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/visualqa/deterministic"
)

// QualityScore provides an overall quality estimate for the generated deck.
type QualityScore struct {
	Score       float64                   `json:"score"`                  // 0-100 input-heuristic quality estimate
	Basis       string                    `json:"basis"`                  // always scoreBasisInput
	SlideScores []SlideQuality            `json:"slide_scores,omitempty"` // per-slide breakdown
	Issues      []string                  `json:"issues,omitempty"`       // quality concerns
	Scope       string                    `json:"scope"`                  // input_heuristic; never a visual verdict
	Evidence    *pipeline.QualityEvidence `json:"evidence,omitempty"`
	// StructuralScore and QualityGate carry the deterministic verdict on the
	// paths that generate a deck (render_deck_spec). quality_summary alone is an
	// input heuristic that cannot fail, so the recommended path had no gate at
	// all (go-slide-creator-05wn). Score is capped at StructuralScore when both
	// are present: the headline number an agent reads first must not claim more
	// than the structural verdict.
	StructuralScore int                        `json:"structural_score,omitempty"`
	QualityGate     *deterministic.QualityGate `json:"quality_gate,omitempty"`
}

// SlideQuality provides quality metrics for a single slide.
type SlideQuality struct {
	SlideNumber int      `json:"slide_number"`
	Score       float64  `json:"score"` // 0-100
	Issues      []string `json:"issues,omitempty"`
}

// computeQualityScoreWithLayouts is computeQualityScore with the template
// layouts available: titles are then judged by measured fit against their
// resolved title placeholder (go-slide-creator-vjwn) instead of the 60-char
// heuristic, which remains the fallback when a title cannot be measured.
//
// The layout is the one the deck will ACTUALLY use — the author's layout_id
// when set, otherwise the heuristic selector's choice. Measuring only explicit
// layout_ids meant the semantic path, which never sets one, always fell back to
// the character heuristic (go-slide-creator-t64e).
func computeQualityScoreWithLayouts(slides []SlideInput, warnings []string, layouts []types.LayoutMetadata, findings ...patterns.FitFinding) *QualityScore { //nolint:gocognit,gocyclo // one scoring rule per block, kept in rubric order
	if len(slides) == 0 {
		return &QualityScore{
			Score:  0.0,
			Basis:  scoreBasisInput,
			Scope:  "input_heuristic",
			Issues: []string{"no slides in presentation"},
		}
	}

	const (
		maxBullets     = 8
		maxSubtitleLen = 120
		maxContent     = 6
	)

	var slideScores []SlideQuality
	var globalIssues []string
	totalScore := 0.0

	predictedLayouts := predictSlideLayouts(&PresentationInput{Slides: slides}, layouts)

	for i, slide := range slides {
		slideScore := 1.0
		var issues []string
		if slideCarriesArgument(slide, layouts...) && !hasNonTextContent(slide) {
			if words := slideBodyWordCount(slide); words < minSlideWords {
				slideScore -= 0.2
				issues = append(issues, fmt.Sprintf("content slide has %d body words (minimum %d)", words, minSlideWords))
			}
		}

		// Check for empty slide (no content items AND no shape_grid/pattern)
		if len(slide.Content) == 0 && slide.ShapeGrid == nil && slide.Pattern == nil && slide.Compose == nil {
			slideScore -= 0.5
			issues = append(issues, "empty slide with no content")
		}

		// Analyze each content item using ResolveValue for typed + legacy support.
		// Bullets are counted per placeholder: a two-column slide with 5+5
		// bullets is two readable lists, not one list of 10.
		bulletsByPlaceholder := map[string]int{}
		contentCount := len(slide.Content)
		for _, item := range slide.Content {
			resolved, _ := item.ResolveValue()
			switch item.Type {
			case "text":
				// Check title/subtitle length — inspect the placeholder ID to classify
				if isLikelySubtitle(item.PlaceholderID) {
					if text, ok := resolved.(string); ok && len(text) > maxSubtitleLen {
						penalty := float64(len(text)-maxSubtitleLen) / 100.0
						if penalty > 0.3 {
							penalty = 0.3
						}
						slideScore -= penalty
						issues = append(issues, fmt.Sprintf("subtitle too long (%d chars, max %d)", len(text), maxSubtitleLen))
					}
				} else if isLikelyTitle(item.PlaceholderID) {
					// Measured fit is the only title rule. The 60-character
					// fallback that used to sit here fired whenever measurement
					// was unavailable, so one deck reported "title too long
					// (106 chars, max 60)" here, "headline is 13 words; trim to
					// 12" from the content lint, and a max_chars of 29 in the
					// placeholder metadata — three numbers for one question, and
					// it still scored a visibly two-line 54-char title at 100.
					// An unmeasurable title now scores clean rather than against
					// a number nothing renders (go-slide-creator-jcph).
					if text, isText := resolved.(string); isText {
						m := measureTitleInPlaceholder(text, authoredTitlePlaceholder(titlePlaceholderIn(predictedLayouts[i], item.PlaceholderID), &item), isSectionSlideInput(slide, layouts))
						if m.Flagged() {
							penalty := 0.15
							if m.Overflow || m.Refuse {
								penalty = 0.3
							}
							slideScore -= penalty
							issues = append(issues, m.describe())
						}
					}
				}
			case "bullets":
				if bullets, ok := resolved.([]string); ok {
					bulletsByPlaceholder[item.PlaceholderID] += len(bullets)
				}
			case "table":
				if table, ok := resolved.(*TableInput); ok {
					if len(table.Rows) == 0 {
						slideScore -= 0.2
						issues = append(issues, "table has no data rows")
					}
					if len(table.Headers) == 0 {
						slideScore -= 0.1
						issues = append(issues, "table has no headers")
					}
				}
			case "body_and_bullets":
				if bab, ok := resolved.(*BodyAndBulletsInput); ok {
					bulletsByPlaceholder[item.PlaceholderID] += len(bab.Bullets)
				}
			case "bullet_groups":
				if bg, ok := resolved.(*BulletGroupsInput); ok {
					for _, g := range bg.Groups {
						bulletsByPlaceholder[item.PlaceholderID] += len(g.Bullets)
					}
				}
			case "chart":
				chartIssues := scoreDiagramData(item)
				for _, ci := range chartIssues {
					slideScore -= 0.3
					issues = append(issues, ci)
				}
			case "diagram":
				diagIssues := scoreDiagramData(item)
				for _, di := range diagIssues {
					slideScore -= 0.3
					issues = append(issues, di)
				}
			}
		}

		// Section divider body misuse: agents sometimes put long sentences into
		// the body placeholder which is designed for a decorative section number
		// (e.g. "01"). Warn when the body text is >4 chars and non-numeric.
		if inferSlideType(slide) == types.SlideTypeSection {
			for _, item := range slide.Content {
				if item.Type == "text" && strings.EqualFold(item.PlaceholderID, "body") {
					resolved, _ := item.ResolveValue()
					if text, ok := resolved.(string); ok {
						trimmed := strings.TrimSpace(text)
						if len(trimmed) > 4 {
							if _, err := strconv.Atoi(trimmed); err != nil {
								slideScore -= 0.3
								issues = append(issues, fmt.Sprintf("section divider body misused as text (%d chars; use short number like '01')", len(trimmed)))
							}
						}
					}
				}
			}
		}

		// Bullet count penalty — applied to the densest single placeholder.
		bulletCount := 0
		for _, n := range bulletsByPlaceholder {
			if n > bulletCount {
				bulletCount = n
			}
		}
		if bulletCount > maxBullets {
			penalty := float64(bulletCount-maxBullets) * 0.05
			if penalty > 0.4 {
				penalty = 0.4
			}
			slideScore -= penalty
			issues = append(issues, fmt.Sprintf("too many bullets (%d, max %d)", bulletCount, maxBullets))
		}

		// Too many content items = crowded
		if contentCount > maxContent {
			penalty := float64(contentCount-maxContent) * 0.05
			if penalty > 0.3 {
				penalty = 0.3
			}
			slideScore -= penalty
			issues = append(issues, fmt.Sprintf("slide is crowded (%d content items)", contentCount))
		}

		// Clamp slide score to [0, 1]
		if slideScore < 0 {
			slideScore = 0
		}

		slideScores = append(slideScores, SlideQuality{
			SlideNumber: i + 1,
			Score:       toScore100(slideScore),
			Issues:      issues,
		})
		totalScore += slideScore
	}

	// Average slide score
	overallScore := totalScore / float64(len(slides))

	// Penalty for pipeline warnings
	if len(warnings) > 0 {
		warningPenalty := float64(len(warnings)) * 0.02
		if warningPenalty > 0.2 {
			warningPenalty = 0.2
		}
		overallScore -= warningPenalty
		globalIssues = append(globalIssues, fmt.Sprintf("%d pipeline warning(s)", len(warnings)))
	}

	// Refuse-class findings are content loss or an unrenderable slide, not a
	// styling nit. A deck that dropped three rows of financial data must not
	// score 100 (go-slide-creator-oaif), so these carry a hard, uncapped
	// penalty — unlike the generic warning penalty, which caps at 0.2.
	if blocking := blockingFindingCodes(findings); len(blocking) > 0 {
		overallScore -= float64(len(blocking)) * refuseFindingPenalty
		globalIssues = append(globalIssues, fmt.Sprintf(
			"%d blocking finding(s): %s", len(blocking), strings.Join(blocking, ", ")))
	}

	// Clamp overall score
	if overallScore < 0 {
		overallScore = 0
	}
	if overallScore > 1 {
		overallScore = 1
	}

	return &QualityScore{
		Score:       toScore100(overallScore),
		Basis:       scoreBasisInput,
		Scope:       "input_heuristic",
		SlideScores: slideScores,
		Issues:      globalIssues,
	}
}

func hasBlockingOutputFinding(findings []pptx.Finding) bool {
	for _, finding := range findings {
		if finding.Severity == pptx.SeverityBlocking {
			return true
		}
	}
	return false
}

// isLikelyTitle returns true if a placeholder ID looks like a title placeholder
// (but not a subtitle).
func isLikelyTitle(placeholderID string) bool {
	lower := strings.ToLower(placeholderID)
	if isLikelySubtitle(placeholderID) {
		return false
	}
	return strings.Contains(lower, "title") || strings.Contains(lower, "heading")
}

// isLikelySubtitle returns true if a placeholder ID looks like a subtitle placeholder.
func isLikelySubtitle(placeholderID string) bool {
	lower := strings.ToLower(placeholderID)
	return strings.Contains(lower, "subtitle") || strings.Contains(lower, "subheading")
}

// droppedPlaceholdersBySlide indexes hard content drops — content targeting a
// placeholder the resolved layout does not declare — by 0-based slide index.
// The result feeds buildSlideResolutions so placeholders_used reports only
// placeholders that actually received content (go-slide-creator-lhq6).
func droppedPlaceholdersBySlide(findings []patterns.FitFinding) map[int]map[string]bool {
	var bySlide map[int]map[string]bool
	for _, f := range findings {
		if !patterns.IsHardContentDrop(f) {
			continue
		}
		phID, _ := f.Fix.Params["placeholder_id"].(string)
		if phID == "" {
			continue
		}
		slideIdx := slidepath.SlideIndex(f.Path)
		if slideIdx < 0 {
			continue
		}
		if bySlide == nil {
			bySlide = make(map[int]map[string]bool)
		}
		if bySlide[slideIdx] == nil {
			bySlide[slideIdx] = make(map[string]bool)
		}
		bySlide[slideIdx][phID] = true
	}
	return bySlide
}

// hasHardContentDrop reports whether the run dropped author-provided content
// because a targeted placeholder does not exist in the resolved layout. Under
// strict output_validation (the default) this fails the render: the artifact is
// missing content the author asked for, so answering success:true would tell
// the agent nothing is wrong (go-slide-creator-lhq6).
func hasHardContentDrop(findings []patterns.FitFinding) bool {
	for _, f := range findings {
		if patterns.IsHardContentDrop(f) {
			return true
		}
	}
	return false
}

// renderSucceeded reports the success flag for a completed render given the
// findings collected and the effective output_validation mode.
func renderSucceeded(findings []patterns.FitFinding, outputValidation string) bool {
	if outputValidation == "" {
		outputValidation = "strict"
	}
	if outputValidation == "strict" && hasHardContentDrop(findings) {
		return false
	}
	return true
}

// refuseFindingPenalty is the score deducted per refuse-class finding. At 0.25
// a single one takes a perfect deck out of the 90s, and three take it below the
// usual gate — which is the point: the deck is missing content.
const refuseFindingPenalty = 0.25

// blockingFindingCodes returns the distinct codes of the refuse-class findings
// in a set, in first-seen order.
func blockingFindingCodes(findings []patterns.FitFinding) []string {
	seen := map[string]bool{}
	var codes []string
	for _, f := range findings {
		if f.Action != "refuse" || seen[f.Code] {
			continue
		}
		seen[f.Code] = true
		codes = append(codes, f.Code)
	}
	return codes
}
