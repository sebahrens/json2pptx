package main

import (
	"archive/zip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pipeline"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/visualqa"
	"github.com/sebahrens/json2pptx/internal/visualqa/deterministic"
)

// submit_visual_review records a host/manual reviewer's all-slide verdict for
// a generated PPTX. It is the completion path for decks inspected without a
// configured vision provider: the verdict is validated with
// visualqa.ReviewRecord.ValidateCompletion (every slide covered, pixel hashes
// present, bound to the current artifact revision), then promoted into
// pipeline.QualityEvidence (inspection_backend = host|manual) and — when the
// deck has a `.authoring.json` manifest for this exact artifact — persisted as
// the manifest's visual_evidence.

const (
	visualReviewCompleteStatus = "visually_reviewed_current_revision"
	visualReviewPreviewStatus  = "visually_reviewed_preview_only"
	visualReviewDraftStatus    = "draft_needs_visual_review"
	// visualReviewUnverifiedStatus is recorded when the review itself is well
	// formed and positive but its images could not be matched against this
	// artifact's own rendered pixels. It is deliberately NOT the completion
	// status (go-slide-creator-jltp).
	visualReviewUnverifiedStatus = "reviewed_unverified_images"
	// visualReviewBlockedStatus is recorded when the visual review approves
	// the deck but the deterministic gate of the render that produced this
	// artifact did not pass (P0 content, gate failures): the deck is not done
	// however it looks (go-slide-creator-csclk.127).
	visualReviewBlockedStatus = "reviewed_deterministic_blockers"
)

// deterministicGates remembers, per artifact sha256, the deterministic
// blocking reasons of the render_deck_spec call that wrote that artifact, so
// submit_visual_review can refuse to call a deck with P0 blockers complete.
//
// It is bounded (go-slide-creator-tcxsq), so a long-lived MCP server does not
// grow it with every render. Entries expire after deterministicGateTTL (the render cache drops an
// artifact after 24h unused, so a review of it cannot arrive later), and at
// maxDeterministicGates passing gates are evicted before blocking ones: losing
// a passing record costs nothing (an unknown gate is simply not applied),
// while a blocking record is what stops a deck with P0 content from being
// called complete.
var deterministicGates = struct {
	mu      sync.Mutex
	entries map[string]deterministicGateEntry
	now     func() time.Time
}{entries: make(map[string]deterministicGateEntry), now: time.Now}

type deterministicGateEntry struct {
	reasons     []string
	chartSlides []int
	// chartNative records that the deck already set meta.chart_output native:
	// its pictures are charts the native writer cannot draw, so telling the
	// author to set it is no advice (go-slide-creator-rcoe1).
	chartNative bool
	expiresAt   time.Time
}

const (
	maxDeterministicGates = 4096
	deterministicGateTTL  = 24 * time.Hour
)

// storeDeterministicGate records the outcome for the generated artifact's hash.
// A nil or empty reasons slice records a passing gate.
func storeDeterministicGate(sha string, reasons []string) {
	storeRenderGate(sha, reasons, nil)
}

func storeRenderGate(sha string, reasons []string, chartSlides []int) {
	storeRenderGateFor(sha, reasons, chartSlides, false)
}

func storeRenderGateFor(sha string, reasons []string, chartSlides []int, chartNative bool) {
	if sha == "" {
		return
	}
	g := &deterministicGates
	g.mu.Lock()
	defer g.mu.Unlock()
	now := g.now()
	if _, exists := g.entries[sha]; !exists && len(g.entries) >= maxDeterministicGates {
		for k, e := range g.entries {
			if now.After(e.expiresAt) {
				delete(g.entries, k)
			}
		}
		// Still full: evict the soonest-expiring passing gate, and a blocking
		// gate only when no passing gate is left.
		for len(g.entries) >= maxDeterministicGates {
			victim, victimPassing := "", false
			var victimExp time.Time
			for k, e := range g.entries {
				passing := len(e.reasons) == 0
				if victim == "" || (passing && !victimPassing) || (passing == victimPassing && e.expiresAt.Before(victimExp)) {
					victim, victimPassing, victimExp = k, passing, e.expiresAt
				}
			}
			delete(g.entries, victim)
		}
	}
	g.entries[sha] = deterministicGateEntry{reasons: slices.Clone(reasons), chartSlides: slices.Clone(chartSlides), chartNative: chartNative, expiresAt: now.Add(deterministicGateTTL)}
}

// lookupDeterministicGate returns the recorded deterministic blocking reasons
// for an artifact and whether the gate outcome is known at all.
func lookupDeterministicGate(sha string) ([]string, bool) {
	entry, ok := lookupRenderGate(sha)
	return entry.reasons, ok
}

func lookupRenderGate(sha string) (deterministicGateEntry, bool) {
	g := &deterministicGates
	g.mu.Lock()
	defer g.mu.Unlock()
	e, ok := g.entries[sha]
	if !ok || g.now().After(e.expiresAt) {
		return deterministicGateEntry{}, false
	}
	return e, true
}

func mcpSubmitVisualReviewTool() mcp.Tool {
	return mcp.NewTool("submit_visual_review",
		mcp.WithDescription(`Record a host/manual visual review verdict for a rendered PPTX — the completion path when you or a human inspected the rendered slides.

After inspecting every image, submit the thumbnail response's review_ref and approve_all=true to approve all slides. Add slides[] entries for individual verdicts or findings. Without approve_all, slides[] must cover EVERY slide exactly once. Partial coverage, a stale pptx_revision or an out-of-enum finding is rejected and nothing is recorded. Each image must be this server's render of that slide of this PPTX (the path / content_hash render_deck_thumbnails returned); any other is rejected. With no server render to compare, status is reviewed_unverified_images.

Verified approval gives visually_reviewed_current_revision. Deterministic blockers give reviewed_deterministic_blockers. Dry-run previews report preview_only and publishable=false; save the deck and review any new artifact hash before delivery.`),
		mcp.WithRawOutputSchema(withErrorEnvelope(outputSchemaSubmitVisualReview)),
		mcp.WithString("pptx_path", mcp.Description("Path to the reviewed PPTX file; may be omitted when review_ref is sent.")),
		mcp.WithString("pptx_revision", mcp.Description("PPTX sha256; default: the file's.")),
		mcp.WithString("review_ref", mcp.Description("Short reference from next_tool_call after this session received the complete deck. Binds the review to the inspected PPTX revision.")),
		mcp.WithArray("slides",
			mcp.Description("Per slide: the image you inspected. index, verdict (approved) inferred."),
			mcp.Items(visualReviewSlideItemSchema())),
		mcp.WithBoolean("approve_all", mcp.Description("Approve all slides omitted from slides. Each needs an individual thumbnail delivered to this session or explicit image evidence.")),
		mcp.WithString("reviewer", mcp.Description(`Who reviewed: "host" (default, the calling agent) or "manual" (a human).`)),
		mcp.WithString("revision", mcp.Description("Optional render_deck_spec revision; must match the deck's authoring manifest.")),
	)
}

// visualReviewSlideItemSchema types one entry of the slides array, so the
// schema itself names every required field (index, role, pixel hash) and an
// agent does not discover them through rejections (go-slide-creator-g2mc).
func visualReviewSlideItemSchema() map[string]any {
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"index": map[string]any{
				"type":        "integer",
				"minimum":     0,
				"description": "0-based slide index.",
			},
			"verdict": map[string]any{
				"type": "string",
				"enum": visualReviewVerdictEnum(),
			},
			"image_path": map[string]any{
				"type":        "string",
				"description": "The PNG you inspected (render_deck_thumbnails slides[].path), or give image_sha256.",
			},
			"image_sha256": map[string]any{
				"type":        "string",
				"description": "Its pixel hash (slides[].content_hash), instead of image_path.",
			},
			"role": map[string]any{
				"type":        "string",
				"description": "Optional role label.",
			},
			"findings": map[string]any{
				"type":        "array",
				"description": "Open defects on this slide.",
				"items":       visualReviewFindingItemSchema(),
			},
		},
	}
}

// visualReviewFindingItemSchema types one finding: the severities and
// categories the review accepts, each with its one-line meaning. The item used
// to be {type: object} under a prose hint, so an agent guessed "whitespace" and
// had it recorded without comment (go-slide-creator-lk37o).
func visualReviewFindingItemSchema() map[string]any {
	vocabulary := func(entries []visualqa.VocabularyEntry, suffix string) map[string]any {
		names := make([]any, 0, len(entries))
		meanings := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name)
			meanings = append(meanings, e.Name+": "+e.Meaning)
		}
		return map[string]any{"type": "string", "enum": names, "description": strings.Join(meanings, "; ") + suffix}
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"severity":    vocabulary(visualqa.SeverityVocabulary(), ". P0/P1 block approval."),
			"category":    vocabulary(visualqa.CategoryVocabulary(), "."),
			"description": map[string]any{"type": "string"},
			"location":    map[string]any{"type": "string"},
		},
		"required": []any{"severity", "category"},
	}
}

// vocabularyNames lists a vocabulary's names for a rejection.
func vocabularyNames(entries []visualqa.VocabularyEntry) []string {
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name)
	}
	return names
}

// checkReviewFinding rejects a finding whose severity or category is outside
// the vocabulary, naming the allowed values.
func checkReviewFinding(slide, idx int, f visualqa.Finding) error {
	if !visualqa.ValidSeverity(f.Severity) {
		allowed := vocabularyNames(visualqa.SeverityVocabulary())
		return rejectReview(fmt.Sprintf("slides[%d].findings[%d].severity", slide, idx), map[string]any{"allowed": allowed},
			"slides[%d].findings[%d].severity %q is not a severity; use one of %s", slide, idx, f.Severity, strings.Join(allowed, ", "))
	}
	if !visualqa.ValidCategory(f.Category) {
		allowed := vocabularyNames(visualqa.CategoryVocabulary())
		details := map[string]any{"allowed": allowed}
		hint := ""
		if sug := suggestArgName(f.Category, allowed); sug != "" {
			details["did_you_mean"] = sug
			hint = fmt.Sprintf("; did you mean %q", sug)
		}
		return rejectReview(fmt.Sprintf("slides[%d].findings[%d].category", slide, idx), details,
			"slides[%d].findings[%d].category %q is not a category%s; use one of %s", slide, idx, f.Category, hint, strings.Join(allowed, ", "))
	}
	return nil
}

// visualReviewVerdicts are the values a slide's verdict takes. The input
// schema, the handler and the next_tool_call template that leads here name
// them from this one list (go-slide-creator-p8i1g).
// visualReviewSlideShape is the one complete slides[] entry every rejection
// and next_tool_call shows, so the shape is never learned by trial
// (go-slide-creator-e0qsy). Indices are 0-based, as in render_deck_thumbnails.
const visualReviewSlideShape = `{"index":0,"verdict":"approved","image_path":"<slides[0].path from render_deck_thumbnails>","findings":[{"severity":"P2","category":"contrast"}]}`

var visualReviewVerdicts = []string{"approved", "changes_requested", "inconclusive"}

func visualReviewVerdictEnum() []any {
	out := make([]any, len(visualReviewVerdicts))
	for i, v := range visualReviewVerdicts {
		out[i] = v
	}
	return out
}

// visualReviewSlideInput is one slide verdict submitted by the reviewer.
type visualReviewSlideInput struct {
	Index       *int               `json:"index"`
	Verdict     string             `json:"verdict"`
	Role        string             `json:"role,omitempty"`
	ImagePath   string             `json:"image_path,omitempty"`
	ImageSHA256 string             `json:"image_sha256,omitempty"`
	Findings    []visualqa.Finding `json:"findings,omitempty"`
}

type submitVisualReviewInput struct {
	PPTXPath     string
	PPTXRevision string
	Revision     string
	Reviewer     string
	Slides       []visualReviewSlideInput
	delivered    map[int]string
}

type deliveryAdvice struct {
	Code         string `json:"code"`
	Message      string `json:"message"`
	SlideIndices []int  `json:"slide_indices,omitempty"`
}

type submitVisualReviewOutput struct {
	OK                bool                      `json:"ok"`
	Status            string                    `json:"status"`
	Verdict           string                    `json:"verdict"`
	Reviewer          string                    `json:"reviewer"`
	PPTXPath          string                    `json:"pptx_path"`
	ArtifactSHA256    string                    `json:"artifact_sha256"`
	Revision          string                    `json:"revision"`
	TotalSlides       int                       `json:"total_slides"`
	Evidence          *pipeline.QualityEvidence `json:"evidence"`
	Review            *visualqa.ReviewRecord    `json:"review"`
	ImageVerification *imageVerification        `json:"image_verification"`
	ManifestPath      string                    `json:"manifest_path,omitempty"`
	ManifestUpdated   bool                      `json:"manifest_updated"`
	// Publishable is present when this server knows the deterministic gate of
	// the render that wrote the artifact: the gate passed AND the review is
	// complete (status visually_reviewed_current_revision).
	Publishable     *bool                        `json:"publishable,omitempty"`
	PreviewOnly     bool                         `json:"preview_only,omitempty"`
	DeliveryAdvice  *deliveryAdvice              `json:"delivery_advice,omitempty"`
	NextToolCall    *patterns.ToolCallSuggestion `json:"next_tool_call,omitempty"`
	BlockingReasons []string                     `json:"blocking_reasons,omitempty"`
	Notes           []string                     `json:"notes,omitempty"`
}

// errVisualReviewRejected marks a review that failed completion validation
// (coverage, staleness, malformed slide entry) as opposed to an I/O failure.
var errVisualReviewRejected = errors.New("visual review rejected")

// visualReviewRejection is a rejection that names the argument at fault (a
// stale pptx_revision is reported at pptx_revision, not at "slides"), so the
// agent does not re-send the same stale hash (go-slide-creator-6p9mm).
// Details carries expected_revision /
// missing_slide_indices so the retry needs no second probe.
type visualReviewRejection struct {
	Path    string
	Message string
	Details map[string]any
}

func (r *visualReviewRejection) Error() string { return r.Message }

func (r *visualReviewRejection) Is(target error) bool { return target == errVisualReviewRejected }

func rejectReview(path string, details map[string]any, format string, args ...any) error {
	return &visualReviewRejection{Path: path, Message: fmt.Sprintf(format, args...), Details: details}
}

func checkReviewRevision(in submitVisualReviewInput, artifactSHA, currentRevision string) error {
	if in.PPTXRevision != artifactSHA {
		return rejectReview("pptx_revision", map[string]any{"expected_revision": artifactSHA},
			"pptx_revision %s is not the current file's sha256 %s: the PPTX changed since it was reviewed (or the hash is not its content_hash); re-render the thumbnails of the current file and resubmit with pptx_revision %s",
			in.PPTXRevision, artifactSHA, artifactSHA)
	}
	if in.Revision != "" && in.Revision != currentRevision {
		return rejectReview("revision", map[string]any{"expected_revision": currentRevision},
			"revision %s is not the deck's current revision %s; omit revision or send %s", in.Revision, currentRevision, currentRevision)
	}
	return nil
}

func checkReviewCoverage(in submitVisualReviewInput, total int) error {
	seen := make(map[int]int, len(in.Slides))
	for i, sl := range in.Slides {
		if sl.Index == nil {
			continue // appendReviewSlides names the missing index field
		}
		idx := *sl.Index
		if idx < 0 || idx >= total {
			return rejectReview(fmt.Sprintf("slides[%d].index", i), map[string]any{"slide_count": total},
				"slides[%d].index %d is outside the deck: valid 0-based indices are 0..%d", i, idx, total-1)
		}
		if prev, dup := seen[idx]; dup {
			return rejectReview(fmt.Sprintf("slides[%d].index", i), map[string]any{"duplicate_of": fmt.Sprintf("slides[%d]", prev)},
				"slides[%d].index %d duplicates slides[%d]: every slide must appear exactly once", i, idx, prev)
		}
		seen[idx] = i
	}
	var missing []int
	for idx := 0; idx < total; idx++ {
		if _, ok := seen[idx]; !ok {
			missing = append(missing, idx)
		}
	}
	if len(missing) > 0 {
		return rejectReview("slides", map[string]any{"missing_slide_indices": missing, "slide_count": total},
			"all-slide coverage required: the deck has %d slides (0-based 0..%d) and the review is missing %v", total, total-1, missing)
	}
	return nil
}

var slidePartRE = regexp.MustCompile(`^ppt/slides/slide[0-9]+\.xml$`)

// countPPTXSlides counts the slide parts in a PPTX package.
func countPPTXSlides(path string) (int, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = zr.Close() }()
	n := 0
	for _, f := range zr.File {
		if slidePartRE.MatchString(f.Name) {
			n++
		}
	}
	return n, nil
}

func deckVerdict(slides []visualReviewSlideInput) string {
	verdict := "approved"
	for _, s := range slides {
		switch s.Verdict {
		case "changes_requested":
			return "changes_requested"
		case "inconclusive":
			verdict = "inconclusive"
		}
		for _, f := range s.Findings {
			if f.Severity == visualqa.SeverityP0 || f.Severity == visualqa.SeverityP1 {
				return "changes_requested"
			}
		}
	}
	return verdict
}

// submitVisualReview validates a host/manual review against the current
// artifact and returns the resulting quality evidence. Validation failures
// wrap errVisualReviewRejected.
// currentReviewRevision returns the authoring manifest bound to this exact
// artifact (nil when it describes an earlier one) and the current revision:
// the manifest's revision when bound, else the artifact hash itself.
func currentReviewRevision(manifestPath, artifactSHA string) (*pipeline.AuthoringManifest, string) {
	manifest, _ := pipeline.ReadAuthoringManifest(manifestPath)
	if manifest == nil || manifest.PPTXSHA256 != artifactSHA {
		return nil, artifactSHA
	}
	return manifest, manifest.Revision
}

// applyDeterministicGate keeps a visual verdict from overriding the
// deterministic gate: a deck the render reported publishable:false for P0
// content is not complete however the slides look (go-slide-creator-csclk.127).
func applyDeterministicGate(out *submitVisualReviewOutput, artifactSHA string) {
	gate, known := lookupRenderGate(artifactSHA)
	if !known {
		return
	}
	if len(gate.chartSlides) > 0 {
		out.DeliveryAdvice = &deliveryAdvice{
			Code:         "chart_data_not_editable",
			Message:      "Tell the recipient these charts lack PowerPoint Edit Data. If editable data is required, use meta.chart_output:native with supported chart options, keep unsupported plan annotations in slide text, and review the new deck.",
			SlideIndices: gate.chartSlides,
		}
		if gate.chartNative {
			// The setting is already on: the charts stayed pictures for an
			// option or a type the native writer cannot draw.
			out.DeliveryAdvice.Message = "Tell the recipient these charts lack PowerPoint Edit Data. meta.chart_output is already native, so each stays a picture for an option or type the native writer cannot draw (chart_native_fallback names it per chart; native covers bar, grouped bar, line and pie without a highlight, style colours or axis extras). Drop that option to get an editable chart, or disclose the picture."
		}
	}
	gateReasons := gate.reasons
	// An approved review is the judgement a judgement-call blocker asks for:
	// only what a look cannot overrule keeps the deck blocked
	// (go-slide-creator-gpsyz).
	if out.Status == visualReviewCompleteStatus {
		gateReasons = hardGateReasons(gateReasons)
	}
	if len(gateReasons) > 0 {
		if out.Status == visualReviewCompleteStatus {
			out.Status = visualReviewBlockedStatus
		}
		out.BlockingReasons = gateReasons
	}
	publishable := out.Status == visualReviewCompleteStatus
	out.Publishable = &publishable
}

// hardGateReasons keeps the blocking reasons an approving visual review cannot
// clear: content the engine refused or dropped, exemplar copy, and a quality
// gate that failed on a P0/P1/substantive finding. A reason whose code is a
// review-class advisory (type scale, composition, title shape, a share or
// score floor lost on advisories) is a judgement call the reviewer has made.
func hardGateReasons(reasons []string) []string {
	var hard []string
	for _, r := range reasons {
		if !isJudgementGateReason(r) {
			hard = append(hard, r)
		}
	}
	return hard
}

func isJudgementGateReason(reason string) bool {
	if reason == exemplarContentReason {
		return false
	}
	code, _, _ := strings.Cut(reason, " ")
	code = strings.TrimSuffix(code, ":")
	if code == codeQualityGate {
		return qualityGateLostOnJudgementOnly(reason)
	}
	if _, composition := deterministic.CompositionFaultWeight[code]; composition {
		return code != patterns.ErrCodeContrastUnresolved
	}
	return judgementGateCodes[code]
}

var lostOnCodeRE = regexp.MustCompile(`(?:slide \d+ \(index \d+\)|deck) ([A-Z][A-Z_]+) -\d+`)

// qualityGateLostOnJudgementOnly reports a QUALITY_GATE reason whose named
// costliest findings are all judgement calls. A reason that names none (a
// storyline or composition criterion) cannot be traced and stays blocking.
func qualityGateLostOnJudgementOnly(reason string) bool {
	matches := lostOnCodeRE.FindAllStringSubmatch(reason, -1)
	if len(matches) == 0 {
		return false
	}
	for _, m := range matches {
		if !isJudgementGateReason(m[1]) {
			return false
		}
	}
	return true
}

// judgementGateCodes are advisory codes a reviewer who looked at the slide can
// overrule: the look is the measurement they approximate.
var judgementGateCodes = map[string]bool{
	patterns.ErrCodeTypeHierarchyFlat: true,
	patterns.ErrCodeTitleOrphan:       true,
	patterns.ErrCodeTitleWraps:        true,
	patterns.ErrCodeSlideUnderused:    true,
	patterns.ErrCodeSparseFill:        true,
	patterns.ErrCodeSparseLayout:      true,
	patterns.ErrCodeSparsePlaceholder: true,
	patterns.ErrCodeDeckMonotony:      true,
	patterns.ErrCodeTitleNotAction:    true,
	patterns.ErrCodeTitleTooLong:      true,
	patterns.ErrCodeTitleFragmented:   true,
}

func submitVisualReview(in submitVisualReviewInput) (*submitVisualReviewOutput, error) {
	reviewer := in.Reviewer
	if reviewer == "" {
		reviewer = "host"
	}
	if reviewer != "host" && reviewer != "manual" {
		return nil, rejectReview("reviewer", nil, "reviewer must be \"host\" or \"manual\", got %q", reviewer)
	}
	artifact, err := describeArtifact(in.PPTXPath, "pptx")
	if err != nil {
		return nil, err
	}
	total, err := countPPTXSlides(in.PPTXPath)
	if err != nil {
		return nil, fmt.Errorf("read slides from %s: %w", in.PPTXPath, err)
	}

	// The current revision is the authoring manifest's revision when the deck
	// has one for this exact artifact, else the artifact hash itself.
	manifestPath := in.PPTXPath + ".authoring.json"
	manifest, currentRevision := currentReviewRevision(manifestPath, artifact.SHA256)
	if err := checkReviewRevision(in, artifact.SHA256, currentRevision); err != nil {
		return nil, err
	}
	claimedRevision := in.Revision
	if claimedRevision == "" {
		claimedRevision = currentRevision
	}

	record := &visualqa.ReviewRecord{
		ArtifactSHA256: in.PPTXRevision,
		Revision:       claimedRevision,
		Backend:        reviewer,
		Verdict:        deckVerdict(in.Slides),
		Findings:       []visualqa.Finding{},
	}
	if err := appendReviewSlides(record, in.Slides, reviewer); err != nil {
		return nil, err
	}
	if err := checkReviewCoverage(in, total); err != nil {
		return nil, err
	}
	if verr := record.ValidateCompletion(artifact.SHA256, currentRevision, total); verr != nil {
		return nil, fmt.Errorf("%w: %v (current artifact sha256 %s, revision %s, %d slides)", errVisualReviewRejected, verr, artifact.SHA256, currentRevision, total)
	}

	// Bind the review to the artifact's own pixels: a well-formed review of
	// somebody else's images is exactly how the completion status was forged
	// (go-slide-creator-jltp).
	verification, verr := verifyReviewImages(record.Slides, artifact.SHA256, total, in.delivered)
	if verr != nil {
		return nil, verr
	}

	reviewed := make([]string, 0, total)
	for i := 0; i < total; i++ {
		reviewed = append(reviewed, fmt.Sprintf("slide-%d", i+1))
	}
	structuralValid := false
	if report, rerr := pptx.ValidateOutputFile(in.PPTXPath); rerr == nil {
		structuralValid = report.IsValid()
	}
	// The artifact is a json2pptx output identified by its hash; generation
	// always runs schema and fit checks before writing it.
	evidence := &pipeline.QualityEvidence{
		ArtifactSHA256:  artifact.SHA256,
		Revision:        currentRevision,
		SchemaValid:     true,
		Generated:       true,
		FitChecked:      true,
		StructuralValid: structuralValid,
		// PixelsRendered is a claim about THIS artifact: only a render this
		// server produced for it proves the reviewer saw its pixels.
		PixelsRendered:    verification.verified(),
		InspectionBackend: reviewer,
		ReviewedSlideIDs:  reviewed,
		TotalSlides:       total,
		VisualVerdict:     record.Verdict,
	}
	if !structuralValid {
		evidence.Reasons = append(evidence.Reasons, "artifact failed structural output validation")
	}
	if !verification.verified() {
		evidence.Reasons = append(evidence.Reasons, verification.Reasons...)
	}
	evidence.Finalize()

	out := &submitVisualReviewOutput{
		OK:                true,
		Status:            visualReviewDraftStatus,
		Verdict:           record.Verdict,
		Reviewer:          reviewer,
		PPTXPath:          in.PPTXPath,
		ArtifactSHA256:    artifact.SHA256,
		Revision:          currentRevision,
		TotalSlides:       total,
		Evidence:          evidence,
		Review:            record,
		ImageVerification: verification,
	}
	switch {
	case evidence.Approved:
		out.Status = visualReviewCompleteStatus
	case !verification.verified() && record.Verdict == "approved":
		// The review approves the deck but carries no verified evidence: record
		// it, and say so in the status rather than calling the deck done.
		out.Status = visualReviewUnverifiedStatus
		out.Notes = append(out.Notes, howToVerify)
	}

	applyDeterministicGate(out, artifact.SHA256)
	out.Notes = append(out.Notes, emptyFindingNotes(in.Slides)...)

	// An unverified review never becomes durable evidence in the manifest.
	if manifest != nil && !verification.verified() {
		out.Notes = append(out.Notes, "authoring manifest not updated: the submitted images were not verified against this artifact's render")
		manifest = nil
	}
	if manifest != nil {
		manifest.VisualEvidence = &pipeline.VisualEvidence{
			ArtifactSHA256: artifact.SHA256,
			Reviewer:       reviewer,
			ReviewedSlides: reviewed,
			Verdict:        record.Verdict,
		}
		if werr := pipeline.WriteAuthoringManifest(manifestPath, manifest); werr != nil {
			out.Notes = append(out.Notes, fmt.Sprintf("authoring manifest not updated: %v", werr))
		} else {
			out.ManifestPath = manifestPath
			out.ManifestUpdated = true
		}
	}
	return out, nil
}

// appendReviewSlides converts the submitted slide verdicts into ReviewSlides
// (hashing image_path pixels) and collects their findings onto the record.
func appendReviewSlides(record *visualqa.ReviewRecord, slides []visualReviewSlideInput, reviewer string) error {
	for i, s := range slides {
		if s.Index == nil {
			return rejectReview(fmt.Sprintf("slides[%d].index", i), nil, "slides[%d].index is required: the 0-based slide index (first slide = 0). One entry per slide, e.g. %s", i, visualReviewSlideShape)
		}
		if !slices.Contains(visualReviewVerdicts, s.Verdict) {
			return rejectReview(fmt.Sprintf("slides[%d].verdict", i), nil, "slides[%d].verdict must be %s; got %q. One entry per slide, e.g. %s", i, strings.Join(visualReviewVerdicts, ", "), s.Verdict, visualReviewSlideShape)
		}
		if s.ImagePath == "" && s.ImageSHA256 == "" {
			// The image is the evidence: a verdict with no pixels behind it
			// cannot be verified against the artifact's own render, so it is
			// rejected here rather than three checks later under a message
			// that names a field the caller never had to supply.
			return rejectReview(fmt.Sprintf("slides[%d].image_sha256", i), nil, "slides[%d]: one of image_path or image_sha256 is required — submit the slides[i].path (or its content_hash as image_sha256) that render_deck_thumbnails returned for this slide, e.g. %s", i, visualReviewSlideShape)
		}
		pixelHash := strings.ToLower(s.ImageSHA256)
		if s.ImagePath != "" {
			data, rerr := os.ReadFile(s.ImagePath)
			if rerr != nil {
				return rejectReview(fmt.Sprintf("slides[%d].image_path", i), nil, "slides[%d].image_path: %v", i, rerr)
			}
			pixelHash = visualqa.PixelHash(data)
		}
		role := s.Role
		if role == "" {
			role = "slide"
		}
		record.Slides = append(record.Slides, visualqa.ReviewSlide{Index: *s.Index, Role: role, ImagePath: s.ImagePath, ImageSHA256: pixelHash})
		for j, f := range s.Findings {
			if err := checkReviewFinding(i, j, f); err != nil {
				return err
			}
			f.SlideIndex = *s.Index
			f.Source = reviewer
			record.Findings = append(record.Findings, f)
		}
	}
	return nil
}

// emptyFindingNotes names each submitted finding that carries no description:
// it is stored, but a finding with no text cannot be repaired or read back, so
// the response says which ones to complete instead of accepting them silently.
func emptyFindingNotes(slides []visualReviewSlideInput) []string {
	var notes []string
	for i, s := range slides {
		for j, f := range s.Findings {
			if strings.TrimSpace(f.Description) == "" {
				notes = append(notes, fmt.Sprintf("slides[%d].findings[%d] has no description: it was stored with an empty text; resubmit it with description (what is wrong) and location so the repair can target it", i, j))
			}
		}
	}
	return notes
}

func handleSubmitVisualReview(ctx context.Context, request mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	const tool = "submit_visual_review"
	path := request.GetString("pptx_path", "")
	if path == "" {
		// A review_ref names the PPTX it was issued for.
		path = reviewRefPath(request.GetString("review_ref", ""))
	}
	if path == "" {
		return argRequired(request, tool, "pptx_path", "string", "/tmp/out/deck.pptx", nil), nil
	}
	if err := api.ValidatePptxPath(path); err != nil {
		return argInvalidValue(tool, diagnostics.CodeInvalidPath, "pptx_path", err.Error(), "string", "/tmp/out/deck.pptx", nil), nil
	}
	if _, statErr := os.Stat(path); statErr != nil {
		return mcpFileNotFoundError(tool, "pptx_path", path), nil
	}
	args := request.GetArguments()
	if raw, supplied := args["review_ref"]; supplied {
		ref, _ := raw.(string)
		artifact, err := describeArtifact(path, "pptx")
		if err != nil {
			return api.MCPSimpleError("INTERNAL", err.Error()), nil
		}
		if ref != thumbnailReviewRef(ctx, path, artifact.SHA256) {
			return visualReviewRejectionResult(&visualReviewRejection{Path: "review_ref",
				Message: "review_ref does not match the current PPTX and session; fetch the current thumbnails before reviewing."}, refreshThumbnailsCall(path)), nil
		}
		total, err := countPPTXSlides(path)
		if err != nil {
			return api.MCPSimpleError("INTERNAL", err.Error()), nil
		}
		missing := thumbnailReviewMissing(thumbnailReviewKey{thumbnailSession(ctx), artifact.SHA256}, total, nil)
		if len(missing) > 0 {
			return visualReviewRejectionResult(&visualReviewRejection{Path: "review_ref",
				Message: "Complete individual thumbnail delivery is required for review_ref.",
				Details: map[string]any{"missing_slide_indices": missing}}, refreshThumbnailsCall(path)), nil
		}
		args = copyArgs(args)
		if explicit, supplied := args["pptx_revision"]; supplied && explicit != artifact.SHA256 {
			return visualReviewRejectionResult(&visualReviewRejection{Path: "pptx_revision",
				Message: "pptx_revision does not match the artifact bound to review_ref."}, refreshThumbnailsCall(path)), nil
		}
		args["pptx_revision"] = artifact.SHA256
	}
	normalized, inferenceNotes := normalizeVisualReviewArgs(ctx, args, path)
	request.Params.Arguments = normalized
	rev := request.GetString("pptx_revision", "")
	if rev == "" {
		return argRequired(request, tool, "pptx_revision", "string", "<sha256 content_hash of the reviewed pptx>", nil), nil
	}
	rawSlides, ok := request.GetArguments()["slides"]
	if !ok || rawSlides == nil {
		return argRequired(request, tool, "slides", "array", nil, correctedReviewCall(normalized, path)), nil
	}
	if rej := unknownReviewKeys(rawSlides); rej != nil {
		return rejectedReview(rej, nil, normalized, path), nil
	}
	encoded, err := json.Marshal(aliasReviewSlideIndex(rawSlides))
	if err != nil {
		return argInvalidJSON("slides", err.Error(), "array", nil, replacementReviewSlidesCall(normalized, path)), nil
	}
	var slides []visualReviewSlideInput
	if err := json.Unmarshal(encoded, &slides); err != nil {
		return argInvalidJSON("slides", fmt.Sprintf("slides must be an array with one entry per slide, e.g. [%s]: %v", visualReviewSlideShape, err), "array", nil, replacementReviewSlidesCall(normalized, path)), nil
	}

	delivered, _ := thumbnailReviewEvidence(thumbnailReviewKey{thumbnailSession(ctx), rev})
	out, err := submitVisualReview(submitVisualReviewInput{
		PPTXPath:     path,
		PPTXRevision: rev,
		Revision:     request.GetString("revision", ""),
		Reviewer:     request.GetString("reviewer", ""),
		Slides:       slides,
		delivered:    delivered,
	})
	if err != nil {
		var rejection *visualReviewRejection
		if errors.As(err, &rejection) {
			return rejectedReview(rejection, slides, normalized, path), nil
		}
		if errors.Is(err, errVisualReviewRejected) {
			return argInvalidValue(tool, "INVALID_PARAMETER", "slides", err.Error(), "array", nil, correctedReviewCall(normalized, path)), nil
		}
		return api.MCPSimpleError("INTERNAL", err.Error()), nil
	}
	markPreviewReview(ctx, out)
	out.Notes = append(out.Notes, inferenceNotes...)
	res, err := mcpOK(ctx, out)
	if err == nil && !res.IsError && ctx.Err() == nil && out.ImageVerification.verified() {
		approved := out.Verdict == "approved"
		updateThumbnailReviewState(thumbnailReviewKey{thumbnailSession(ctx), out.ArtifactSHA256}, nil, &approved)
	}
	return res, err
}

// visualReviewRejectionResult reports a rejection at the argument it names,
// with its expected values in details.
func visualReviewRejectionResult(r *visualReviewRejection, corrected *patterns.ToolCallSuggestion) *mcp.CallToolResult {
	expected := "array"
	switch {
	case r.Path == "pptx_revision" || r.Path == "revision" || r.Path == "reviewer" || r.Path == "review_ref":
		expected = "string"
	case strings.HasSuffix(r.Path, ".index"):
		expected = "integer"
	case strings.HasPrefix(r.Path, "slides["):
		expected = "string"
	}
	return api.MCPDiagnosticsError([]diagnostics.Diagnostic{{
		Code:         diagnostics.CodeInvalidParameter,
		Path:         r.Path,
		Message:      r.Message,
		Severity:     diagnostics.SeverityError,
		ExpectedType: expected,
		Details:      r.Details,
		NextToolCall: corrected,
	}})
}

// reviewSlideKeys and reviewFindingKeys are the keys a slides[] entry and a
// finding take: the input schema's properties. An unknown key used to be
// dropped by the decode, so a finding sent with note instead of description
// was stored without text and the approval stood (go-slide-creator-4u59p).
var (
	reviewSlideKeys   = []string{"index", "verdict", "image_path", "image_sha256", "role", "findings"}
	reviewFindingKeys = []string{"severity", "category", "description", "location"}
)

// reviewKeyAliases maps a word an agent reaches for to the review key it means.
var reviewKeyAliases = map[string]string{
	"note": "description", "notes": "description", "text": "description", "message": "description",
	"issue": "description", "detail": "description", "details": "description", "comment": "description",
	"summary": "description", "type": "category", "kind": "category", "class": "category",
	"priority": "severity", "level": "severity", "where": "location", "area": "location", "region": "location",
	"status": "verdict", "result": "verdict", "decision": "verdict", "image": "image_path", "png": "image_path",
	"path": "image_path", "file": "image_path", "hash": "image_sha256", "content_hash": "image_sha256",
	"sha256": "image_sha256", "issues": "findings", "defects": "findings", "problems": "findings",
}

// unknownReviewKeys rejects a key that slides[] entries or their findings do
// not take, naming the key it most likely meant and the accepted ones.
func unknownReviewKeys(raw any) *visualReviewRejection {
	items, _ := raw.([]any)
	check := func(path string, m map[string]any, accepted []string) *visualReviewRejection {
		keys := make([]string, 0, len(m))
		for k := range m {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if slices.Contains(accepted, k) || k == "slide_index" {
				continue
			}
			sug := reviewKeyAliases[k]
			if sug == "" || !slices.Contains(accepted, sug) {
				sug = suggestArgName(k, accepted)
			}
			msg := fmt.Sprintf("%s.%s is not a field of this entry and would be dropped. Accepted: %s", path, k, strings.Join(accepted, ", "))
			details := map[string]any{"allowed": accepted}
			if sug != "" {
				msg = fmt.Sprintf("%s.%s is not a field of this entry and would be dropped; did you mean %q? Accepted: %s", path, k, sug, strings.Join(accepted, ", "))
				details["did_you_mean"] = sug
			}
			return &visualReviewRejection{Path: path + "." + k, Message: msg, Details: details}
		}
		return nil
	}
	for i, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		slide := fmt.Sprintf("slides[%d]", i)
		if rej := check(slide, m, reviewSlideKeys); rej != nil {
			return rej
		}
		findings, _ := m["findings"].([]any)
		for j, fi := range findings {
			if fm, ok := fi.(map[string]any); ok {
				if rej := check(fmt.Sprintf("%s.findings[%d]", slide, j), fm, reviewFindingKeys); rej != nil {
					return rej
				}
			}
		}
	}
	return nil
}

// aliasReviewSlideIndex accepts slide_index as the name of a slides[] entry's
// index: every other tool that points at a slide calls it slide_index, and an
// agent that sent it was told only that index was missing
// (go-slide-creator-e0qsy). An explicit index wins.
func aliasReviewSlideIndex(raw any) any {
	items, ok := raw.([]any)
	if !ok {
		return raw
	}
	out := make([]any, len(items))
	for i, it := range items {
		m, isMap := it.(map[string]any)
		if !isMap {
			out[i] = it
			continue
		}
		if v, has := m["slide_index"]; has {
			cp := make(map[string]any, len(m))
			for k, val := range m {
				if k != "slide_index" {
					cp[k] = val
				}
			}
			if _, explicit := cp["index"]; !explicit {
				cp["index"] = v
			}
			m = cp
		}
		out[i] = m
	}
	return out
}

func rejectedReview(rejection *visualReviewRejection, slides []visualReviewSlideInput, normalized map[string]any, path string) *mcp.CallToolResult {
	next := correctedReviewCall(normalized, path)
	switch {
	case rejection.Path == "pptx_revision", rejection.Path == "revision":
		next = refreshThumbnailsCall(path)
	case strings.HasSuffix(rejection.Path, ".image_sha256"):
		next = refreshThumbnailsCall(path)
		indices := make([]int, 0)
		for _, slide := range slides {
			if slide.Index != nil && *slide.Index >= 0 && slide.ImagePath == "" && slide.ImageSHA256 == "" {
				indices = append(indices, *slide.Index)
			}
		}
		if len(indices) > 0 {
			if rejection.Details == nil {
				rejection.Details = map[string]any{}
			}
			rejection.Details["missing_image_indices"] = indices
		}
	}
	return visualReviewRejectionResult(rejection, next)
}
