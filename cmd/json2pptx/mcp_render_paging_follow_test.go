package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/render"
)

// noisyPNG is a PNG whose JPEG thumbnail is large (random pixels do not compress).
func noisyPNG(t *testing.T, w, h int, seed int64) []byte {
	t.Helper()
	r := rand.New(rand.NewSource(seed)) // #nosec G404 -- deterministic test noise
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = uint8(r.Intn(256)), uint8(r.Intn(256)), uint8(r.Intn(256)), 255
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// go-slide-creator-u72z5: an agent that only ever sends next_tool_call gets
// every slide, once each: each page's remaining still names the pages after it.
func TestDeckThumbnailsFollowingNextToolCallDeliversEverySlide(t *testing.T) {
	for _, tc := range []struct {
		name  string
		n     int
		noisy bool
		first map[string]any
	}{
		{"20 slides", 20, false, nil},
		{"50 slides", 50, false, nil},
		{"60 slides cut at the 50-slide default", 60, false, nil},
		{"5 MiB cap with large images", 12, true, nil},
		{"slide_indices longer than 8", 14, false, map[string]any{"slide_indices": []any{13.0, 0.0, 2.0, 3.0, 4.0, 5.0, 6.0, 7.0, 8.0, 9.0, 10.0, 11.0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if testing.Short() && (tc.n >= 50 || tc.noisy) {
				t.Skip("large decks and large images take minutes under -race; the corpus job runs them")
			}
			png1 := func(i int) []byte {
				if tc.noisy {
					return noisyPNG(t, 1600, 900, int64(i))
				}
				return syntheticSlidePNG(t, 667, 375, uint8(i))
			}
			render1 := func(args map[string]any) *render.DeckResult {
				deck := &render.DeckResult{SlideCount: tc.n}
				var want []int
				if raw, ok := args["slide_indices"].([]any); ok {
					for _, v := range raw {
						want = append(want, int(v.(float64)))
					}
					slices.Sort(want)
					deck.Selected = want
				} else {
					for i := 0; i < tc.n && i < 50; i++ {
						want = append(want, i)
					}
					deck.Truncated = tc.n > 50
				}
				for _, i := range want {
					img, err := render.SlideImageFromBytes(i, png1(i), "src")
					if err != nil {
						t.Fatal(err)
					}
					deck.Slides = append(deck.Slides, *img)
				}
				return deck
			}
			args := map[string]any{"pptx_path": "/tmp/none/deck.pptx"}
			for k, v := range tc.first {
				args[k] = v
			}
			asked := map[int]bool{}
			if raw, ok := args["slide_indices"].([]any); ok {
				for _, v := range raw {
					asked[int(v.(float64))] = true
				}
			} else {
				for i := 0; i < tc.n; i++ {
					asked[i] = true
				}
			}
			got := map[int]int{}
			for page := 0; page < 20; page++ {
				res := deckThumbnailsMCPResult(context.Background(), makeRequest(args), render1(args))
				resp := assertImageContentDeck(t, res, countImages(res))
				if len(resp.Slides) > thumbnailPageImages {
					t.Fatalf("page %d holds %d images", page, len(resp.Slides))
				}
				for _, s := range resp.Slides {
					got[s.Index]++
				}
				if len(resp.Remaining) == 0 {
					if resp.NextToolCall != nil && resp.NextToolCall.Tool == "render_deck_thumbnails" {
						t.Fatalf("page %d has no remaining but next_tool_call is a render", page)
					}
					break
				}
				if !strings.Contains(resp.PageNote, "next_tool_call") || !strings.Contains(resp.PageNote, fmt.Sprint(resp.Remaining)) {
					t.Fatalf("page %d: page_note %q does not name the omitted slides %v", page, resp.PageNote, resp.Remaining)
				}
				next := resp.NextToolCall
				if next == nil || next.Tool != "render_deck_thumbnails" {
					t.Fatalf("page %d: remaining %v but next_tool_call = %+v", page, resp.Remaining, next)
				}
				args = map[string]any{}
				for k, v := range next.ArgsTemplate {
					args[k] = v
				}
				// What the agent sends is the JSON of the template.
				args["slide_indices"] = pagedIndices(t, next.ArgsTemplate["slide_indices"])
			}
			for i := range asked {
				if got[i] != 1 {
					t.Errorf("slide %d delivered %d times, want once", i, got[i])
				}
			}
			if len(got) != len(asked) {
				t.Errorf("delivered %d slides, asked for %d", len(got), len(asked))
			}
		})
	}
}

func pagedIndices(t *testing.T, v any) []any {
	t.Helper()
	switch s := v.(type) {
	case []int:
		out := make([]any, len(s))
		for i, x := range s {
			out[i] = float64(x)
		}
		return out
	case []any:
		return s
	}
	t.Fatalf("slide_indices has type %T", v)
	return nil
}
