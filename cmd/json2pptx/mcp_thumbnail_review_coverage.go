package main

import (
	"context"
	"fmt"
	"maps"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sebahrens/json2pptx/internal/patterns"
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
	setThumbnailReviewNextCall(request, resp, path, resp.SourceHash, missing)
}

func refreshThumbnailsCall(path string) *patterns.ToolCallSuggestion {
	return &patterns.ToolCallSuggestion{Tool: "render_deck_thumbnails", ArgsTemplate: map[string]any{"pptx_path": path}}
}

func setThumbnailReviewNextCall(request mcp.CallToolRequest, resp *renderedDeckThumbnailsResponse, path, hash string, missing []int) {
	if len(missing) == 0 {
		resp.Remaining = nil
		resp.PageNote = "After inspecting every slide of this revision, submit a verdict for each slide."
		resp.NextToolCall = nextCallSubmitVisualReview(path, hash)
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
