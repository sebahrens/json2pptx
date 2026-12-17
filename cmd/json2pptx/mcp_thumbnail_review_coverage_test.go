package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/render"
)

func TestPartialThumbnailsGuideCallerThroughReviewCoverage(t *testing.T) {
	for _, tc := range []struct {
		name      string
		args      map[string]any
		indices   []int
		selected  []int
		truncated bool
	}{
		{"selection", map[string]any{"slide_indices": []any{2.0}}, []int{2}, []int{2}, false},
		{"explicit cap", map[string]any{"max_slides": 1.0}, []int{0}, nil, true},
		{"default paging", nil, []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "slides.pptx")
			if err := os.WriteFile(path, []byte(path), 0o600); err != nil {
				t.Fatal(err)
			}
			sourceHash, err := render.HashFile(path)
			if err != nil {
				t.Fatal(err)
			}
			const count = 10
			all := make([]render.SlideImage, count)
			for i := range all {
				image, err := render.SlideImageFromBytes(i, syntheticSlidePNG(t, 100, 60, uint8(i)), sourceHash)
				if err != nil {
					t.Fatal(err)
				}
				all[i] = *image
			}
			ctx := context.Background()
			args := map[string]any{"pptx_path": path, "density": 100.0, argKnownHashes: []any{all[1].ContentHash}}
			for key, value := range tc.args {
				args[key] = value
			}
			got := map[int]bool{}
			deck := &render.DeckResult{SlideCount: count, Selected: tc.selected, Truncated: tc.truncated}
			for _, i := range tc.indices {
				deck.Slides = append(deck.Slides, all[i])
			}

			for page := 0; page < 3; page++ {
				result := deckThumbnailsMCPResult(ctx, makeRequest(args), deck)
				var resp renderedDeckThumbnailsResponse
				if result.IsError {
					t.Fatal(textContent(result))
				}
				if err := json.Unmarshal([]byte(textContent(result)), &resp); err != nil {
					t.Fatal(err)
				}
				for _, slide := range resp.Slides {
					if slide.Index == 1 && !slide.Unchanged {
						t.Fatal("caller-held hash should avoid redelivering slide 1")
					}
				}
				for _, slide := range resp.Slides {
					if got[slide.Index] {
						t.Fatalf("unexpected duplicate slide %d", slide.Index)
					}
					got[slide.Index] = true
				}
				var missing []int
				for i := range all {
					if !got[i] {
						missing = append(missing, i)
					}
				}
				if !slices.Equal(resp.Remaining, missing) {
					t.Fatalf("remaining=%v, want %v", resp.Remaining, missing)
				}
				if len(missing) == 0 {
					if resp.NextToolCall == nil || resp.NextToolCall.Tool != "submit_visual_review" ||
						resp.NextToolCall.ArgsTemplate["review_ref"] != thumbnailReviewRef(ctx, path, sourceHash) ||
						resp.NextToolCall.ArgsTemplate["approve_all"] != true || resp.PageNote == "" {
						t.Fatalf("missing review guidance for artifact: %+v", resp.NextToolCall)
					}
					break
				}
				if resp.NextToolCall == nil || resp.NextToolCall.Tool != "render_deck_thumbnails" {
					t.Fatalf("missing continuation for %v: %+v", missing, resp.NextToolCall)
				}
				args = resp.NextToolCall.ArgsTemplate
				if args["max_slides"] != nil || args["density"] != 100.0 || args[argKnownHashes].([]any)[0] != all[1].ContentHash {
					t.Fatalf("continuation lost rendering preferences: %+v", args)
				}
				deck = &render.DeckResult{SlideCount: count, Selected: missing}
				for _, i := range missing {
					deck.Slides = append(deck.Slides, all[i])
				}
			}
			if len(got) != count {
				t.Fatalf("delivered %d of %d slides", len(got), count)
			}
			// A later zoom can use the caller's accumulated coverage.
			result := deckThumbnailsMCPResult(ctx, makeRequest(map[string]any{"pptx_path": path}),
				&render.DeckResult{SlideCount: count, Selected: []int{2}, Slides: []render.SlideImage{all[2]}})
			resp := assertImageContentDeck(t, result, 1)
			if resp.NextToolCall == nil || resp.NextToolCall.Tool != "submit_visual_review" {
				t.Fatalf("zoom lost prior coverage: %+v", resp.NextToolCall)
			}
		})
	}
}

func TestThumbnailReviewCoverageIsScopedToSessionAndRevision(t *testing.T) {
	key := thumbnailReviewKey{session: t.TempDir(), hash: strings.Repeat("a", 64)}
	updateThumbnailReviewState(key, map[int]string{0: "red"}, nil)
	if missing := thumbnailReviewMissing(key, 2, nil); !slices.Equal(missing, []int{1}) {
		t.Fatalf("missing=%v, want [1]", missing)
	}
	for _, other := range []thumbnailReviewKey{
		{session: key.session + "-other", hash: key.hash},
		{session: key.session, hash: strings.Repeat("b", 64)},
	} {
		if missing := thumbnailReviewMissing(other, 2, map[int]string{1: "blue"}); !slices.Equal(missing, []int{0}) {
			t.Errorf("coverage leaked across sessions or revisions: missing=%v, want [0]", missing)
		}
	}
	if missing := thumbnailReviewMissing(key, 2, map[int]string{1: "blue"}); len(missing) != 0 {
		t.Fatalf("original revision lost prior session coverage: %v", missing)
	}
}
