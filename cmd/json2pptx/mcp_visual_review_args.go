package main

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/visualqa"
)

// ---------------------------------------------------------------------------
// submit_visual_review accepts the obvious shapes (go-slide-creator-57uj7)
//
// The review used to demand one object per slide with index, verdict and image
// before it would say anything useful; eight of fourteen first-time agents
// skipped it and the others lost up to ten calls to it. The obvious shapes are
// understood and each inference is reported in notes:
//
//   - index from a slide-NN image file name, else from the entry's position;
//   - verdict "approved" when the slide has no P0/P1 finding ("approve", "ok",
//     "pass" and the like are spelled out for the agent);
//   - an entry that is just an image path;
//   - approve_all: true, one approval for every slide, with findings only for
//     the slides listed;
//   - omitted image evidence comes from individual thumbnails the caller received;
//   - pptx_revision from the file, a free-text reviewer recorded as host.
//
// On a rejection the call is echoed back corrected, from what was sent.
// ---------------------------------------------------------------------------

var reviewSlideFileRE = regexp.MustCompile(`(?i)slide[-_ ]?0*([0-9]+)\.[a-z]+$`)

var reviewVerdictSynonyms = map[string]string{
	"approve": "approved", "approved": "approved", "ok": "approved", "pass": "approved", "passed": "approved", "accept": "approved", "accepted": "approved", "good": "approved", "lgtm": "approved",
	"changes_requested": "changes_requested", "changes": "changes_requested", "reject": "changes_requested", "rejected": "changes_requested", "fail": "changes_requested", "failed": "changes_requested", "needs_changes": "changes_requested", "request_changes": "changes_requested",
	"inconclusive": "inconclusive", "unsure": "inconclusive", "unknown": "inconclusive",
}

// normalizeVisualReviewArgs returns args in the canonical shape plus one note
// per inference; args itself is not modified.
func normalizeVisualReviewArgs(ctx context.Context, args map[string]any, path string) (map[string]any, []string) {
	out := copyArgs(args)
	var notes []string

	if _, ok := out["slides"]; !ok {
		for _, alias := range []string{"verdicts", "reviews", "slide_reviews", "results"} {
			if v, has := out[alias]; has {
				out["slides"] = v
				delete(out, alias)
				notes = append(notes, fmt.Sprintf("%s was read as slides.", alias))
				break
			}
		}
	}
	if s, ok := out["slides"].(string); ok {
		var decoded []any
		if json.Unmarshal([]byte(s), &decoded) == nil {
			out["slides"] = decoded
			notes = append(notes, "slides was a JSON string; it was decoded into an array.")
		}
	}

	// A revision sent as a bare number (an agent reading "revision 2" off a
	// render) would fail the string typing before it could be compared; it is
	// read as its text so the rejection names the revision to send instead
	// (go-slide-creator-uczkh).
	for _, k := range []string{"revision", "pptx_revision"} {
		switch n := out[k].(type) {
		case float64:
			out[k] = strconv.FormatFloat(n, 'f', -1, 64)
			notes = append(notes, k+" was a number; it was read as the text "+fmt.Sprint(out[k])+".")
		case int:
			out[k] = strconv.Itoa(n)
			notes = append(notes, k+" was a number; it was read as the text "+fmt.Sprint(out[k])+".")
		}
	}

	art, artErr := describeArtifact(path, "pptx")
	if rev, _ := out["pptx_revision"].(string); rev == "" && artErr == nil {
		out["pptx_revision"] = art.SHA256
		notes = append(notes, "pptx_revision was taken from the file: "+art.SHA256+".")
	}
	if rv, _ := out["reviewer"].(string); rv != "" && rv != "host" && rv != "manual" {
		out["reviewer"] = "host"
		notes = append(notes, fmt.Sprintf("reviewer %q is not host or manual; recorded as host.", rv))
	}

	total, _ := countPPTXSlides(path)
	all, _ := out["approve_all"].(bool)
	delete(out, "approve_all")
	items, valid := out["slides"].([]any)
	if (out["slides"] != nil && !valid) || (items == nil && !all) {
		return out, notes
	}
	var known map[int]string
	if artErr == nil {
		known, _ = thumbnailReviewEvidence(thumbnailReviewKey{thumbnailSession(ctx), art.SHA256})
	}
	slides := make([]any, 0, len(items))
	inferred := map[string]bool{}
	for i, it := range items {
		slides = append(slides, normalizeReviewSlide(it, i, known, inferred))
	}
	if all {
		for _, item := range omittedReviewSlides(slides, total) {
			slides = append(slides, normalizeReviewSlide(item, len(slides), known, inferred))
		}
		notes = append(notes, "approve_all: every slide not listed was approved.")
	}
	out["slides"] = slides
	for _, k := range []string{"index", "verdict", "image"} {
		if inferred[k] {
			notes = append(notes, reviewInferenceNote[k])
		}
	}
	return out, notes
}

var reviewInferenceNote = map[string]string{
	"index":   "slides[].index was inferred from the slide-NN file name or the entry's position.",
	"verdict": "slides[].verdict defaulted to approved where a slide had no P0/P1 finding.",
	"image":   "Missing image hashes were filled from individual thumbnails this session received or confirmed holding.",
}

// omittedReviewSlides returns an empty entry for every slide omitted from items.
func omittedReviewSlides(items []any, total int) []any {
	have := map[int]bool{}
	for _, it := range items {
		if m, ok := it.(map[string]any); ok {
			if n, isNum := reviewIndex(m["index"]); isNum {
				have[n] = true
			}
		}
	}
	var out []any
	for idx := 0; idx < total; idx++ {
		if !have[idx] {
			out = append(out, map[string]any{"index": idx})
		}
	}
	return out
}

func reviewIndex(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), n == float64(int(n))
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	}
	return 0, false
}

// normalizeReviewSlide completes one slides[] entry; position is its place in
// the array.
func normalizeReviewSlide(it any, position int, known map[int]string, inferred map[string]bool) any {
	m, ok := it.(map[string]any)
	if !ok {
		s, isStr := it.(string)
		if !isStr {
			return it
		}
		m = map[string]any{"image_path": s}
	}
	m = copyArgs(m)
	if v, has := m["slide_index"]; has {
		if _, explicit := m["index"]; !explicit {
			m["index"] = v
		}
		delete(m, "slide_index")
	}
	if _, has := m["index"]; !has {
		m["index"] = position
		if p, _ := m["image_path"].(string); p != "" {
			if match := reviewSlideFileRE.FindStringSubmatch(p); match != nil {
				if n, err := strconv.Atoi(match[1]); err == nil && n > 0 {
					m["index"] = n - 1
				}
			}
		}
		inferred["index"] = true
	}
	switch v, _ := m["verdict"].(string); {
	case v == "":
		m["verdict"] = defaultReviewVerdict(m["findings"])
		inferred["verdict"] = true
	default:
		if canon, found := reviewVerdictSynonyms[strings.ToLower(strings.TrimSpace(v))]; found {
			m["verdict"] = canon
		}
	}
	p, _ := m["image_path"].(string)
	h, _ := m["image_sha256"].(string)
	if p == "" && h == "" {
		if idx, isNum := reviewIndex(m["index"]); isNum && known[idx] != "" {
			m["image_sha256"] = known[idx]
			inferred["image"] = true
		}
	}
	return m
}

// defaultReviewVerdict is approved unless a P0/P1 finding blocks the slide.
func defaultReviewVerdict(findings any) string {
	list, _ := findings.([]any)
	for _, f := range list {
		if fm, ok := f.(map[string]any); ok {
			sev, _ := fm["severity"].(string)
			if sev == string(visualqa.SeverityP0) || sev == string(visualqa.SeverityP1) {
				return "changes_requested"
			}
		}
	}
	return "approved"
}

// correctedReviewCall is the call the agent should send instead: what it sent,
// completed, with a placeholder where an image is still missing.
func correctedReviewCall(normalized map[string]any, path string) *patterns.ToolCallSuggestion {
	items, ok := normalized["slides"].([]any)
	if !ok {
		return replacementReviewSlidesCall(normalized, path)
	}
	args := reviewRecoveryBindings(normalized, path)
	slides := make([]any, 0, len(items))
	for _, it := range items {
		m, isMap := it.(map[string]any)
		if !isMap {
			slides = append(slides, it)
			continue
		}
		m = copyArgs(m)
		if p, _ := m["image_path"].(string); p == "" {
			if h, _ := m["image_sha256"].(string); h == "" {
				m["image_path"] = "<slides[i].path from render_deck_thumbnails>"
			}
		}
		slides = append(slides, m)
	}
	args["slides"] = slides
	return &patterns.ToolCallSuggestion{Tool: "submit_visual_review", ArgsTemplate: args}
}

func reviewRecoveryBindings(normalized map[string]any, path string) map[string]any {
	args := map[string]any{"pptx_path": path}
	for _, key := range []string{"pptx_revision", "revision", "reviewer", "review_ref"} {
		if value, ok := normalized[key].(string); ok && value != "" {
			args[key] = value
		}
	}
	return args
}

func replacementReviewSlidesCall(normalized map[string]any, path string) *patterns.ToolCallSuggestion {
	slides := []any{map[string]any{
		"index":      0,
		"image_path": "<path of the inspected thumbnail>",
		"verdict":    "<your verdict after inspection; supply one entry per slide>",
	}}
	return nextCallRetryWith("submit_visual_review", "slides", slides, reviewRecoveryBindings(normalized, path))
}
