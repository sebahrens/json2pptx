package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"sync"
	"time"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

const (
	maxPreviewReviews     = 128
	maxPreviewReplayBytes = 64 << 10
)

type previewReviewKey struct {
	path string
	sha  string
}

type previewReviewEntry struct {
	session string
	replay  *patterns.ToolCallSuggestion
	created time.Time
}

// Preview identity includes the path: a saved render can contain identical bytes.
var previewReviews = struct {
	sync.Mutex
	entries map[previewReviewKey]previewReviewEntry
}{entries: make(map[previewReviewKey]previewReviewEntry)}

func previewReplay(args map[string]any, src specSource) *patterns.ToolCallSuggestion {
	replay := copyArgs(args)
	replay["dry_run"] = false
	if src.Handle != nil {
		replay["expected_revision"] = src.Handle.Revision
	}
	// Keep the replay bounded and independent of request-owned maps and slices.
	encoded, err := json.Marshal(replay)
	if err != nil || len(encoded) > maxPreviewReplayBytes {
		return nil
	}
	replay = make(map[string]any)
	if err := json.Unmarshal(encoded, &replay); err != nil {
		return nil
	}
	return &patterns.ToolCallSuggestion{Tool: "render_deck_spec", ArgsTemplate: replay}
}

func rememberPreviewReview(ctx context.Context, path, sha string, replay *patterns.ToolCallSuggestion) {
	key := previewReviewKey{filepath.Clean(path), sha}
	g := &previewReviews
	g.Lock()
	defer g.Unlock()
	if len(g.entries) >= maxPreviewReviews {
		var oldest previewReviewKey
		var created time.Time
		for k, entry := range g.entries {
			if created.IsZero() || entry.created.Before(created) {
				oldest, created = k, entry.created
			}
		}
		delete(g.entries, oldest)
	}
	g.entries[key] = previewReviewEntry{thumbnailSession(ctx), replay, time.Now()}
}

func markPreviewReview(ctx context.Context, out *submitVisualReviewOutput) {
	key := previewReviewKey{filepath.Clean(out.PPTXPath), out.ArtifactSHA256}
	g := &previewReviews
	g.Lock()
	entry, ok := g.entries[key]
	g.Unlock()
	if !ok {
		return
	}
	out.PreviewOnly = true
	publishable := false
	out.Publishable = &publishable
	if out.Status == visualReviewCompleteStatus {
		out.Status = visualReviewPreviewStatus
	}
	message := "Do not hand off the dry-run preview. Repeat render_deck_spec with dry_run:false, then review any new artifact hash before delivery."
	if entry.session == thumbnailSession(ctx) && entry.replay != nil {
		message = "Do not hand off the dry-run preview. Save the deck using next_tool_call, then review any new artifact hash before delivery."
	}
	out.DeliveryAdvice = &deliveryAdvice{Code: "save_preview", Message: message}
	if entry.session == thumbnailSession(ctx) {
		out.NextToolCall = entry.replay
	}
}
