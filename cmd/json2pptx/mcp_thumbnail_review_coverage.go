package main

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"maps"
	"slices"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/visualqa"
)

// Coverage tracks individual images delivered to one caller for one revision.
// A render cache hit alone says nothing about what that caller has seen.
type thumbnailReviewKey struct {
	session string
	hash    string
}

var thumbnailReviewCoverage = struct {
	mu      sync.Mutex
	entries map[thumbnailReviewKey]*thumbnailReviewState
	order   []thumbnailReviewKey
}{entries: map[thumbnailReviewKey]*thumbnailReviewState{}}

func thumbnailSession(ctx context.Context) string {
	if session := server.ClientSessionFromContext(ctx); session != nil {
		return session.SessionID()
	}
	return ""
}

type thumbnailReviewState struct {
	// Hash-only entries are attested by the caller through known_hashes.
	delivered map[int]string
	approved  bool
}

func updateThumbnailReviewState(key thumbnailReviewKey, delivered map[int]string, approved *bool) {
	if len(key.hash) != 64 || len(delivered) == 0 && approved == nil {
		return
	}
	c := &thumbnailReviewCoverage
	c.mu.Lock()
	defer c.mu.Unlock()
	state := c.entries[key]
	if state == nil {
		if len(c.order) == maxShownImageArtifacts {
			delete(c.entries, c.order[0])
			c.order = c.order[1:]
		}
		state = &thumbnailReviewState{delivered: map[int]string{}}
		c.entries[key] = state
		c.order = append(c.order, key)
	}
	for index, hash := range delivered {
		state.delivered[index] = hash
	}
	if approved != nil {
		state.approved = *approved
	}
}

func thumbnailReviewEvidence(key thumbnailReviewKey) (map[int]string, bool) {
	c := &thumbnailReviewCoverage
	c.mu.Lock()
	defer c.mu.Unlock()
	if state := c.entries[key]; state != nil {
		return maps.Clone(state.delivered), state.approved
	}
	return nil, false
}

func thumbnailReviewMissing(key thumbnailReviewKey, total int, pending map[int]string) []int {
	covered, _ := thumbnailReviewEvidence(key)
	var missing []int
	for i := 0; i < total; i++ {
		if covered[i] == "" && pending[i] == "" {
			missing = append(missing, i)
		}
	}
	return missing
}

func stampThumbnailArtifact(ctx context.Context, request mcp.CallToolRequest, resp *renderedDeckThumbnailsResponse, pending map[int]string) {
	path := request.GetString("pptx_path", "")
	stampSlideIDs(path, resp.Slides)
	resp.LargerRender = largerRenderFor(path, resp.Slides)
	artifact, err := describeArtifact(path, "pptx")
	if err != nil || len(resp.SourceHash) != 64 {
		return
	}
	if resp.SourceHash != artifact.SHA256 {
		resp.NextToolCall = refreshThumbnailsCall(path)
		resp.PageNote = "The PPTX changed during rendering. Fetch thumbnails of the current revision."
		return
	}
	missing := thumbnailReviewMissing(thumbnailReviewKey{thumbnailSession(ctx), resp.SourceHash}, resp.SlideCount, pending)
	setThumbnailReviewNextCall(ctx, request, resp, path, resp.SourceHash, missing)
}

func refreshThumbnailsCall(path string) *patterns.ToolCallSuggestion {
	return &patterns.ToolCallSuggestion{Tool: "render_deck_thumbnails", ArgsTemplate: map[string]any{"pptx_path": path}}
}

// thumbnailReviewRef identifies the exact path, artifact and caller for the
// compact review call. Submission also checks this caller's delivery coverage.
func thumbnailReviewRef(ctx context.Context, path, hash string) string {
	digest := sha256.Sum256(fmt.Appendf(nil, "%q %q %s", thumbnailSession(ctx), path, hash))
	return base64.RawURLEncoding.EncodeToString(digest[:12])
}

// reviewRefPaths remembers which PPTX a review_ref was issued for, so a
// submit_visual_review that sends only review_ref and approve_all needs no
// pptx_path (an agent that sent exactly that was told pptx_path is required;
// go-slide-creator-4u59p). The ref already binds session, path and revision.
var reviewRefPaths = struct {
	mu    sync.Mutex
	paths map[string]string
	order []string
}{paths: map[string]string{}}

func rememberReviewRef(ref, path string) {
	r := &reviewRefPaths
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.paths[ref]; !ok {
		if len(r.order) >= 4*maxShownImageArtifacts {
			delete(r.paths, r.order[0])
			r.order = r.order[1:]
		}
		r.order = append(r.order, ref)
	}
	r.paths[ref] = path
}

func reviewRefPath(ref string) string {
	r := &reviewRefPaths
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.paths[ref]
}

// reviewTemplate is what an agent fills in to report an exception on one
// slide: the entry shape and every allowed value, so none is learned by a
// rejected call.
type reviewTemplate struct {
	Note       string   `json:"note"`
	Slide      any      `json:"slide"`
	Verdicts   []string `json:"verdicts"`
	Severities []string `json:"severities"`
	Categories []string `json:"categories"`
}

func reviewTemplateFor(slideCount int) *reviewTemplate {
	last := max(slideCount-1, 0)
	return &reviewTemplate{
		Note: fmt.Sprintf("Add one slides[] entry per slide that needs a verdict other than approved (index is 0-based, 0..%d; the image is filled in from the thumbnails you received); approve_all approves the rest. A finding takes exactly these keys; any other key is rejected.", last),
		Slide: map[string]any{"index": 0, "verdict": "changes_requested", "findings": []any{map[string]any{
			"severity": "P2", "category": "layout_balance", "description": "<what is wrong>", "location": "<where on the slide>"}}},
		Verdicts:   slices.Clone(visualReviewVerdicts),
		Severities: vocabularyNames(visualqa.SeverityVocabulary()),
		Categories: vocabularyNames(visualqa.CategoryVocabulary()),
	}
}

func setThumbnailReviewNextCall(ctx context.Context, request mcp.CallToolRequest, resp *renderedDeckThumbnailsResponse, path, hash string, missing []int) {
	if len(missing) == 0 {
		resp.Remaining = nil
		ref := thumbnailReviewRef(ctx, path, hash)
		rememberReviewRef(ref, path)
		resp.ReviewTemplate = reviewTemplateFor(resp.SlideCount)
		resp.PageNote = "Inspect every slide of this revision before submitting. Use next_tool_call only if you approve all slides. To report exceptions, add slides with index, verdict (approved, changes_requested, or inconclusive), and optional findings with severity, category, description and location. approve_all covers only omitted slides."
		resp.NextToolCall = &patterns.ToolCallSuggestion{Tool: "submit_visual_review", ArgsTemplate: map[string]any{
			"pptx_path": path, "review_ref": thumbnailReviewRef(ctx, path, hash), "approve_all": true,
		}}
		return
	}
	resp.Remaining = missing
	resp.PageNote = fmt.Sprintf("Individual thumbnails are still needed for slide_indices %v (0-based). Call next_tool_call, then inspect every slide of this revision before submitting a review.", missing)
	args := map[string]any{"pptx_path": path, "slide_indices": missing}
	for _, key := range []string{"density", argKnownHashes, argChangedOnly, "copy_to_output"} {
		if value, ok := request.GetArguments()[key]; ok {
			args[key] = value
		}
	}
	resp.NextToolCall = &patterns.ToolCallSuggestion{Tool: "render_deck_thumbnails", ArgsTemplate: args}
}
