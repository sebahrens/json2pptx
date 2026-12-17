package main

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/visualqa"
	"github.com/sebahrens/json2pptx/internal/visualqa/deterministic"
)

// Completion state shared by every render step (go-slide-creator-mn33v,
// go-slide-creator-z3pbp).
//
// generate_presentation does not answer only "was the file written?": both
// render paths carry the same completion block (deterministic_ready /
// publishable / blocking_reasons), record their gate for submit_visual_review
// so a raw deck with P0 content cannot be self-approved, and chain forward
// with next_tool_call: render → render_deck_thumbnails → submit_visual_review.

// rawCompletionStatus derives the render_deck_spec completion block for a raw
// generate_presentation render. fitChecked reports whether the text-fit checks
// ran (strict_fit != off or fit_report=true); structural output validation
// counts only when it ran.
func rawCompletionStatus(fit []patterns.FitFinding, slideCount int, outputFindings []pptx.Finding, outputValidation, contentHash string, fitChecked bool) facadeStatus {
	diags := make([]semanticDiagnostic, 0, len(fit))
	for _, f := range fit {
		if f.Action == "refuse" {
			diags = append(diags, semanticDiagnostic{Code: f.Code, Action: f.Action, RawPath: f.Path})
		}
	}
	reasons := blockingDiagnosticReasons(diags)
	gatePassed := len(reasons) == 0
	gate := deterministic.EvaluateQualityGate(deterministic.ScoreFromFindings(fit, slideCount), fit, deterministic.DefaultQualityGateCriteria())
	// The 0-100 gate is advisory (go-slide-creator-kkjeo): its aggregate
	// criteria (score floor, problem-slide share, composition) are reported in
	// the response and never withhold deterministic_ready; a criterion that
	// traces to a finding (a refusal, a missing takeaway) still does.
	if gate == nil {
		gatePassed = false
		reasons = append(reasons, "quality gate: failed")
	} else if !gate.Passed {
		advisory := map[string]bool{}
		for _, r := range deterministic.AggregateGateReasons(gate) {
			advisory[r] = true
		}
		for _, r := range gate.Reasons {
			if !advisory[r] {
				gatePassed = false
				reasons = append(reasons, "quality gate: "+r)
			}
		}
	}
	structural := outputValidation != "off" && !hasBlockingOutputFinding(outputFindings)
	evidenceComplete := structural && fitChecked && contentHash != ""
	return deriveFacadeStatus(gatePassed, evidenceComplete, structural, false, reasons, contentProvenanceAuthorSupplied)
}

// nextCallRenderThumbnails is the step after a render: look at the slides.
// changed narrows a re-render to the slides a patch touched.
//
// A repeat pass carries known_hashes instead (go-slide-creator-wfhvv): when
// this server already delivered thumbnails for the file — pptxPath itself, or
// an earlier artifact of the same deck — the call names those hashes, so the
// whole deck comes back with an image only for the slides whose pixels
// changed and a hash-only entry for the rest. That is the full-deck pass
// submit_visual_review needs, at the cost of the changed slides alone. The
// density is carried when the hashes were not rendered at the default: a
// content_hash is a pixel hash.
func nextCallRenderThumbnails(ctx context.Context, pptxPath string, changed []int, earlier ...string) *patterns.ToolCallSuggestion {
	args := map[string]any{"pptx_path": pptxPath}
	held, density := heldThumbnailHashes(ctx, append([]string{pptxPath}, earlier...)...)
	switch {
	case len(held) > 0 && len(held) <= maxCarriedKnownHashes:
		args[argKnownHashes] = held
		if density != defaultThumbnailDensity {
			args["density"] = density
		}
	case len(changed) > 0:
		args["slide_indices"] = changed
	}
	return &patterns.ToolCallSuggestion{Tool: "render_deck_thumbnails", ArgsTemplate: args}
}

// nextCallSubmitVisualReview is the step after inspecting thumbnails: record
// the all-slide verdict against the exact artifact revision. The template
// names the verdict values: the tool is outside the default tools/list, so its
// schema is a separate call an agent otherwise has to make to learn three
// words (go-slide-creator-p8i1g).
func nextCallSubmitVisualReview(pptxPath, revision string) *patterns.ToolCallSuggestion {
	return &patterns.ToolCallSuggestion{Tool: "submit_visual_review", ArgsTemplate: map[string]any{
		"pptx_path":     pptxPath,
		"pptx_revision": revision,
		"slides": []any{map[string]any{
			"index":      0,
			"verdict":    strings.Join(visualReviewVerdicts, "|"),
			"image_path": "<slides[0].path from render_deck_thumbnails>",
			"findings":   "<optional [{severity: " + strings.Join(vocabularyNames(visualqa.SeverityVocabulary()), "|") + ", category: " + strings.Join(vocabularyNames(visualqa.CategoryVocabulary()), "|") + "}]>",
		}, "<…one entry per slide: index is 0-based; slides[i].path or content_hash as image_sha256 of the image you looked at>"},
	}}
}

// reviewSubmitContract is the whole submit_visual_review argument shape in one
// line, so a first submit can be written from the response that asks for the
// review instead of from a rejection (go-slide-creator-e0qsy).
func reviewSubmitContract() string {
	return "submit_visual_review {pptx_path, pptx_revision: content_hash, slides: [{index: 0-based, verdict: " +
		strings.Join(visualReviewVerdicts, "|") + ", image_path: thumbnails slides[index].path, findings?: [{severity: " +
		strings.Join(vocabularyNames(visualqa.SeverityVocabulary()), "|") + ", category: " +
		strings.Join(vocabularyNames(visualqa.CategoryVocabulary()), "|") + "}]}]}"
}

// renderNextToolCall picks the step after a successful render: the first
// blocking finding's own fix when the deck is not deterministically ready,
// else the thumbnails that feed the visual review.
func renderNextToolCall(ctx context.Context, deterministicReady bool, blockingFix *patterns.ToolCallSuggestion, pptxPath string, changed []int, earlier ...string) *patterns.ToolCallSuggestion {
	if !deterministicReady && blockingFix != nil {
		return blockingFix
	}
	return nextCallRenderThumbnails(ctx, pptxPath, changed, earlier...)
}

// firstBlockingFitCall returns the next_tool_call of the first refuse-class
// fit finding that carries one.
func firstBlockingFitCall(fit []patterns.FitFinding) *patterns.ToolCallSuggestion {
	for _, f := range fit {
		if f.Action == "refuse" && f.NextToolCall != nil {
			return f.NextToolCall
		}
	}
	return nil
}

// firstBlockingSemanticCall is firstBlockingFitCall for render_deck_spec's
// semantic diagnostics.
func firstBlockingSemanticCall(ds []semanticDiagnostic) *patterns.ToolCallSuggestion {
	for _, d := range ds {
		if (d.Severity == "error" || d.Action == "refuse") && d.NextToolCall != nil {
			return d.NextToolCall
		}
	}
	return nil
}

// oneBasedSlidePrefix matches the "slide N" lead-in ("slide N:", "slide N has") raw findings
// use, where N is 1-based.
var oneBasedSlidePrefix = regexp.MustCompile(`^[Ss]lide (\d+)\b`)

// slideNumberMessage rewrites a raw finding's "slide N:" lead-in so N is the
// slide_number the DeckSpec surfaces report for the finding: 1-based, the one
// index meant for a person, and the same number in the message and the field
// (go-slide-creator-6p9mm, go-slide-creator-pilpn). rawIdx is the finding's
// own 0-based raw slide; a prefix naming any other slide is left alone.
// reportIdx is the 0-based deck position the diagnostic reports.
func slideNumberMessage(msg string, rawIdx, reportIdx int) string {
	m := oneBasedSlidePrefix.FindStringSubmatch(msg)
	if m == nil || rawIdx < 0 || reportIdx < 0 {
		return msg
	}
	if n, err := strconv.Atoi(m[1]); err != nil || n != rawIdx+1 {
		return msg
	}
	rest := msg[len(m[0]):]
	// The message may also quote the raw path of the field ("/slides/7/tiers/1"):
	// it moves with the lead-in, so message and path field name one slide
	// (go-slide-creator-x3w0c).
	if rawIdx != reportIdx {
		rawPath := fmt.Sprintf("/slides/%d/", rawIdx)
		rest = strings.ReplaceAll(rest, rawPath, fmt.Sprintf("/slides/%d/", reportIdx))
	}
	return fmt.Sprintf("slide %d%s", reportIdx+1, rest)
}
