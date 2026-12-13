package main

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
)

// go-slide-creator-yomm. Overlays rode along in SlideSpec.RawShapeXML, which is
// inserted at the START of the spTree, while media pics go in later. A numbered
// badge placed squarely on the screenshot it annotates was therefore painted
// over by that screenshot and simply invisible — the numbered-callouts slide,
// one of the most requested product/demo slides, could not be built.

// overlayCalloutDeck is a screenshot with two numbered badges (one of them
// squarely on the image) and an arrow whose head lands on the image.
func overlayCalloutDeck(t *testing.T, imagePath string) []byte {
	t.Helper()
	deck := map[string]any{
		"template": "midnight-blue",
		"slides": []any{map[string]any{
			"slide_type": "blank",
			"shape_grid": map[string]any{
				"rows": []any{map[string]any{"cells": []any{
					map[string]any{"image": map[string]any{"path": imagePath}},
				}}},
			},
			"overlays": []any{
				map[string]any{"kind": "badge", "text": "1", "color": "accent2", "width": 6, "height": 9, "from": map[string]any{"x": 28, "y": 28}},
				map[string]any{"kind": "badge", "text": "2", "color": "accent2", "width": 6, "height": 9, "from": map[string]any{"x": 55, "y": 55}},
				map[string]any{"kind": "arrow", "color": "accent2", "width": 3, "from": map[string]any{"x": 75, "y": 35}, "to": map[string]any{"x": 62, "y": 58}},
			},
		}},
	}
	b, err := json.Marshal(deck)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// tinyPNG writes a 2x2 PNG and returns its path. The image is encoded rather
// than hand-written: images are decoded before embedding (15uae), so a corrupt
// fixture is refused and the slide carries no picture.
func tinyPNG(t *testing.T, dir string) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	for i := 0; i < 4; i++ {
		img.Pix[i*4+3] = 0xff
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestOverlaysPaintAboveMedia is the bead's VERIFY, asserted on the slide XML:
// the picture must appear BEFORE the overlay shapes, because later in the
// spTree means higher z-order.
func TestOverlaysPaintAboveMedia(t *testing.T) {
	if testing.Short() {
		t.Skip("generates a deck")
	}
	dir := t.TempDir()
	deckPath := filepath.Join(dir, "deck.json")
	if err := os.WriteFile(deckPath, overlayCalloutDeck(t, tinyPNG(t, dir)), 0o600); err != nil {
		t.Fatal(err)
	}

	templatesDir := filepath.Join("..", "..", "templates")
	resultPath := filepath.Join(dir, "result.json")
	if _, err := runJSONModeDeck(jsonModeRun{JSONPath: deckPath, JSONOutputPath: resultPath, TemplatesDir: templatesDir, OutputDir: dir, StrictFit: "off", OutputValidation: "off"}); err != nil {
		t.Fatalf("runJSONMode: %v", err)
	}

	slideXML := strings.TrimSpace(testutil.ReadZipEntryString(t, filepath.Join(dir, "output.pptx"), "ppt/slides/slide1.xml"))

	picIdx := strings.Index(slideXML, `name="Picture`)
	if picIdx < 0 {
		t.Fatalf("no picture in the slide:\n%s", slideXML)
	}
	for _, overlay := range []string{"Overlay badge 1", "Overlay badge 2", "Overlay arrow 3"} {
		idx := strings.Index(slideXML, `name="`+overlay+`"`)
		if idx < 0 {
			t.Errorf("%s is missing from the slide", overlay)
			continue
		}
		if idx < picIdx {
			t.Errorf("%s is emitted BEFORE the picture, so the picture paints over it", overlay)
		}
	}
}

// TestOverlaysStayAboveGridCells guards the other direction: shape_grid cell
// shapes must still go in first, so overlays land on top of them too.
func TestOverlaysStayAboveGridCells(t *testing.T) {
	if testing.Short() {
		t.Skip("generates a deck")
	}
	dir := t.TempDir()
	deck := map[string]any{
		"template": "midnight-blue",
		"slides": []any{map[string]any{
			"slide_type": "blank",
			"shape_grid": map[string]any{
				"rows": []any{map[string]any{"cells": []any{
					map[string]any{"shape": map[string]any{"geometry": "rect", "fill": "accent1", "text": map[string]any{"content": "Cell"}}},
				}}},
			},
			"overlays": []any{
				map[string]any{"kind": "badge", "text": "1", "color": "accent2", "from": map[string]any{"x": 40, "y": 40}},
			},
		}},
	}
	b, err := json.Marshal(deck)
	if err != nil {
		t.Fatal(err)
	}
	deckPath := filepath.Join(dir, "deck.json")
	if err := os.WriteFile(deckPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	resultPath := filepath.Join(dir, "result.json")
	if _, err := runJSONModeDeck(jsonModeRun{JSONPath: deckPath, JSONOutputPath: resultPath, TemplatesDir: filepath.Join("..", "..", "templates"), OutputDir: dir, StrictFit: "off", OutputValidation: "off"}); err != nil {
		t.Fatalf("runJSONMode: %v", err)
	}

	slideXML := strings.TrimSpace(testutil.ReadZipEntryString(t, filepath.Join(dir, "output.pptx"), "ppt/slides/slide1.xml"))
	badgeIdx := strings.Index(slideXML, `name="Overlay badge 1"`)
	if badgeIdx < 0 {
		t.Fatal("overlay badge missing from the slide")
	}
	// Every shape_grid cell shape must come before the overlay.
	cellIdx := strings.Index(slideXML, "<a:t>Cell</a:t>")
	if cellIdx < 0 {
		t.Fatalf("grid cell missing from the slide:\n%s", slideXML)
	}
	if cellIdx > badgeIdx {
		t.Error("grid cell is emitted after the overlay — overlays must stay on top")
	}
}
