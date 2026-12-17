package main

import (
	"context"
	"fmt"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"github.com/sebahrens/json2pptx/internal/api"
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
	entries map[thumbnailReviewKey]map[int]bool
	order   []thumbnailReviewKey
}{entries: map[thumbnailReviewKey]map[int]bool{}}

func thumbnailSession(ctx context.Context) string {
	if session := server.ClientSessionFromContext(ctx); session != nil {
		return session.SessionID()
	}
	return ""
}

func thumbnailReviewMissing(key thumbnailReviewKey, total int, slides []renderedSlideMeta) []int {
	c := &thumbnailReviewCoverage
	c.mu.Lock()
	defer c.mu.Unlock()
	covered := c.entries[key]
	if covered == nil && len(slides) > 0 {
		if len(c.order) == maxShownImageArtifacts {
			delete(c.entries, c.order[0])
			c.order = c.order[1:]
		}
		covered = map[int]bool{}
		c.entries[key] = covered
		c.order = append(c.order, key)
	}
	for _, slide := range slides {
		// Hash-only entries correspond to images the caller said it holds.
		covered[slide.Index] = true
	}
	var missing []int
	for i := 0; i < total; i++ {
		if !covered[i] {
			missing = append(missing, i)
		}
	}
	return missing
}

func stampThumbnailArtifact(ctx context.Context, request mcp.CallToolRequest, resp *renderedDeckThumbnailsResponse, shown []int, images []api.MCPImage, sheet bool) {
	path := request.GetString("pptx_path", "")
	stampSlideIDs(path, resp.Slides)
	resp.LargerRender = largerRenderFor(path, resp.Slides)
	artifact, err := describeArtifact(path, "pptx")
	if err != nil {
		return
	}
	// Do not bind pixels to a different revision if the path was replaced
	// while the renderer was working.
	if len(resp.SourceHash) == 64 && resp.SourceHash != artifact.SHA256 {
		resp.NextToolCall = &patterns.ToolCallSuggestion{Tool: "render_deck_thumbnails",
			ArgsTemplate: map[string]any{"pptx_path": path}}
		resp.PageNote = "The PPTX changed during rendering. Fetch thumbnails of the current revision."
		return
	}
	for i, idx := range shown {
		recordShownImageHash(artifact.SHA256, idx, images[i].Data)
	}
	slides := resp.Slides
	if sheet {
		// A contact sheet shows structure. The individual images are needed
		// to inspect the text and provide evidence for review.
		slides = nil
	}
	missing := thumbnailReviewMissing(thumbnailReviewKey{thumbnailSession(ctx), artifact.SHA256}, resp.SlideCount, slides)
	setThumbnailReviewNextCall(request, resp, path, artifact.SHA256, missing)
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
