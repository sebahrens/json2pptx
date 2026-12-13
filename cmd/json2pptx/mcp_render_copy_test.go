package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/render"
)

// go-slide-creator-psziw: copy_to_output writes each slide's PNG under the
// server's output directory and names the copy in slides[].output_path.
func TestDeckThumbnailsMCPResult_CopyToOutput(t *testing.T) {
	deck := &render.DeckResult{}
	for i := 0; i < 3; i++ {
		img, err := render.SlideImageFromBytes(i, syntheticSlidePNG(t, 667, 375, uint8(i)), "src")
		if err != nil {
			t.Fatal(err)
		}
		deck.Slides = append(deck.Slides, *img)
	}
	dir := filepath.Join(t.TempDir(), "thumbnails", "deck")
	res := deckThumbnailsMCPResult(context.Background(), makeRequest(map[string]any{}), deck, dir)
	resp := assertImageContentDeck(t, res, 3)
	for i, s := range resp.Slides {
		want := filepath.Join(dir, "slide-0"+string(rune('1'+i))+".png")
		if s.OutputPath != want {
			t.Errorf("slides[%d].output_path = %q, want %q", i, s.OutputPath, want)
		}
		if fi, err := os.Stat(want); err != nil || fi.Size() == 0 {
			t.Errorf("slides[%d]: copy missing or empty: %v", i, err)
		}
	}
	// Without the argument nothing is written or named.
	plain := assertImageContentDeck(t, deckThumbnailsMCPResult(context.Background(), makeRequest(map[string]any{}), deck), 3)
	for i, s := range plain.Slides {
		if s.OutputPath != "" {
			t.Errorf("slides[%d].output_path = %q without copy_to_output", i, s.OutputPath)
		}
	}
}
