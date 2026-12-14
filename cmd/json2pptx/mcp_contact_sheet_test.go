package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/internal/render"
)

func solidPNG(t *testing.T, c color.Color) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 160, 90))
	draw.Draw(img, img.Bounds(), image.NewUniform(c), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestBuildContactSheetGridAndLabels(t *testing.T) {
	var cells []sheetSlide
	for i := 0; i < 7; i++ {
		cells = append(cells, sheetSlide{Label: string(rune('0' + i)), PNG: solidPNG(t, color.RGBA{uint8(40 * i), 120, 200, 255})})
	}
	img, cols, rows, err := buildContactSheet(cells)
	if err != nil {
		t.Fatal(err)
	}
	if cols != 3 || rows != 3 {
		t.Errorf("7 slides: grid %dx%d, want 3x3", cols, rows)
	}
	decoded, err := jpeg.Decode(bytes.NewReader(img.Data))
	if err != nil {
		t.Fatal(err)
	}
	if decoded.Bounds().Dx() != sheetWidth {
		t.Errorf("sheet width %d, want %d", decoded.Bounds().Dx(), sheetWidth)
	}
	// The label strip above the first cell is not the dark background: the
	// tag text is drawn there.
	lit := 0
	for x := sheetGap; x < sheetGap+60; x++ {
		for y := sheetGap; y < sheetGap+sheetTagH; y++ {
			if r, _, _, _ := decoded.At(x, y).RGBA(); r>>8 > 0x90 {
				lit++
			}
		}
	}
	if lit == 0 {
		t.Errorf("no label pixels drawn above the first cell")
	}
}

func sheetDeck(t *testing.T, n int) *render.DeckResult {
	t.Helper()
	deck := &render.DeckResult{SlideCount: n}
	for i := 0; i < n; i++ {
		data := solidPNG(t, color.RGBA{uint8(30 * i), 90, 160, 255})
		deck.Slides = append(deck.Slides, render.SlideImage{Index: i, PNG64: base64.StdEncoding.EncodeToString(data),
			Width: 160, Height: 90, ContentHash: strings.Repeat(string(rune('a'+i)), 64)})
	}
	return deck
}

func TestThumbnailsSheetReturnsOneImageForTheDeck(t *testing.T) {
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{argSheet: true}
	res := deckThumbnailsMCPResult(context.Background(), req, sheetDeck(t, 6))
	if res.IsError {
		t.Fatalf("sheet render failed: %s", resultText(res))
	}
	images := 0
	for _, c := range res.Content {
		if _, ok := c.(mcp.ImageContent); ok {
			images++
		}
	}
	if images != 1 {
		t.Errorf("sheet carried %d images, want 1", images)
	}
	text := resultText(res)
	for _, want := range []string{`"sheet"`, `"columns":3`, `"content_hash"`, `"path"`} {
		if !strings.Contains(text, want) {
			t.Errorf("response lacks %s: %.500s", want, text)
		}
	}
}

func TestThumbnailsChangedOnlySkipsImagesAlreadyDelivered(t *testing.T) {
	deliveredThumbs.mu.Lock()
	deliveredThumbs.hashes = map[string]bool{}
	deliveredThumbs.mu.Unlock()
	deck := sheetDeck(t, 3)
	req := mcp.CallToolRequest{}
	req.Params.Arguments = map[string]any{argChangedOnly: true}
	count := func(res *mcp.CallToolResult) int {
		n := 0
		for _, c := range res.Content {
			if _, ok := c.(mcp.ImageContent); ok {
				n++
			}
		}
		return n
	}
	if n := count(deckThumbnailsMCPResult(context.Background(), req, deck)); n != 3 {
		t.Fatalf("first pass delivered %d images, want 3", n)
	}
	deck.Slides[1].ContentHash = strings.Repeat("z", 64) // slide 1 changed
	res := deckThumbnailsMCPResult(context.Background(), req, deck)
	if n := count(res); n != 1 {
		t.Errorf("second pass delivered %d images, want only the changed slide", n)
	}
	if !strings.Contains(resultText(res), `"unchanged":true`) {
		t.Errorf("unchanged slides are not marked: %.400s", resultText(res))
	}
}
