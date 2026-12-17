package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"strings"
	"sync"

	"github.com/mark3labs/mcp-go/mcp"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	"github.com/sebahrens/json2pptx/internal/api"
	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/render"
)

// ---------------------------------------------------------------------------
// Thumbnail contact sheet and changed_only (go-slide-creator-57uj7)
//
// A full-deck review cost 7-10 calls of 8 images (300 KB each): agents that
// ran out of budget never looked at every slide. sheet:true returns ONE image
// with every selected slide in a labelled grid, enough to judge balance,
// whitespace and consistency across the deck; text is read per slide with
// slide_indices and a larger density. changed_only:true skips slides whose
// pixels this server already delivered.
// ---------------------------------------------------------------------------

const (
	argSheet       = "sheet"
	argChangedOnly = "changed_only"

	sheetWidth = 1280
	sheetGap   = 10
	sheetTagH  = 18
)

// contactSheetInfo says how to read the sheet image.
type contactSheetInfo struct {
	ImageContentIndex int    `json:"image_content_index"`
	Columns           int    `json:"columns"`
	Rows              int    `json:"rows"`
	Labels            string `json:"labels"`
	Note              string `json:"note"`
}

var (
	sheetFaceOnce sync.Once
	sheetFace     font.Face
	sheetFaceErr  error
)

func loadSheetFace() (font.Face, error) {
	sheetFaceOnce.Do(func() {
		f, err := opentype.Parse(gobold.TTF)
		if err != nil {
			sheetFaceErr = err
			return
		}
		sheetFace, sheetFaceErr = opentype.NewFace(f, &opentype.FaceOptions{Size: 12, DPI: 72, Hinting: font.HintingFull})
	})
	return sheetFace, sheetFaceErr
}

// sheetColumns picks the grid width for n slides.
func sheetColumns(n int) int {
	switch {
	case n <= 4:
		return 2
	case n <= 9:
		return 3
	default:
		return 4
	}
}

// sheetSlide is one cell: the slide's PNG and the label drawn on it.
type sheetSlide struct {
	Label string
	PNG   []byte
}

// buildContactSheet lays the slides out in a labelled grid and returns it as
// one JPEG image block, with the columns and rows used.
func buildContactSheet(slides []sheetSlide) (api.MCPImage, int, int, error) {
	if len(slides) == 0 {
		return api.MCPImage{}, 0, 0, fmt.Errorf("no slides to put on a sheet")
	}
	face, err := loadSheetFace()
	if err != nil {
		return api.MCPImage{}, 0, 0, fmt.Errorf("load sheet font: %w", err)
	}
	decoded := make([]image.Image, len(slides))
	for i, s := range slides {
		img, _, derr := image.Decode(bytes.NewReader(s.PNG))
		if derr != nil {
			return api.MCPImage{}, 0, 0, fmt.Errorf("decode slide %q: %w", s.Label, derr)
		}
		decoded[i] = img
	}
	cols := sheetColumns(len(slides))
	rows := (len(slides) + cols - 1) / cols
	cellW := (sheetWidth - (cols+1)*sheetGap) / cols
	b := decoded[0].Bounds()
	cellH := cellW * b.Dy() / max(b.Dx(), 1)
	rowH := cellH + sheetTagH
	canvas := image.NewRGBA(image.Rect(0, 0, sheetWidth, sheetGap+rows*(rowH+sheetGap)))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.RGBA{0x2b, 0x2f, 0x36, 0xff}), image.Point{}, draw.Src)
	for i, img := range decoded {
		x := sheetGap + (i%cols)*(cellW+sheetGap)
		y := sheetGap + (i/cols)*(rowH+sheetGap)
		drawSheetLabel(canvas, face, x, y, cellW, slides[i].Label)
		cell := image.Rect(x, y+sheetTagH, x+cellW, y+sheetTagH+cellH)
		draw.Draw(canvas, cell, image.NewUniform(color.White), image.Point{}, draw.Src)
		xdraw.CatmullRom.Scale(canvas, cell, img, img.Bounds(), xdraw.Over, nil)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, canvas, &jpeg.Options{Quality: api.MCPImageJPEGQuality}); err != nil {
		return api.MCPImage{}, 0, 0, fmt.Errorf("encode contact sheet: %w", err)
	}
	return api.MCPImage{MIMEType: "image/jpeg", Data: buf.Bytes()}, cols, rows, nil
}

// drawSheetLabel writes the label in the tag strip above a cell.
func drawSheetLabel(dst *image.RGBA, face font.Face, x, y, w int, label string) {
	d := &font.Drawer{Dst: dst, Src: image.NewUniform(color.RGBA{0xf2, 0xf4, 0xf7, 0xff}), Face: face,
		Dot: fixed.P(x+2, y+sheetTagH-5)}
	for _, r := range label {
		if d.Dot.X.Ceil() > x+w-8 {
			break
		}
		d.DrawString(string(r))
	}
}

// contactSheetResult renders the deck as one labelled image. Individual
// slide thumbnails are still needed for visual review.
func contactSheetResult(ctx context.Context, request mcp.CallToolRequest, deck *render.DeckResult) *mcp.CallToolResult {
	if err := ctx.Err(); err != nil {
		return api.MCPSimpleError(diagnostics.CodeCancelled, err.Error())
	}
	resp := renderedDeckThumbnailsResponse{
		Slides: make([]renderedSlideMeta, 0, len(deck.Slides)), Truncated: deck.Truncated,
		Delivery: deliveryImageContent, SlideCount: deck.SlideCount, Selected: deck.Selected,
	}
	cells := make([]sheetSlide, 0, len(deck.Slides))
	for _, s := range deck.Slides {
		data, path := materializeThumbnail(s)
		if len(data) == 0 {
			return api.MCPSimpleError("RENDER_FAILED", fmt.Sprintf("slide index %d: rendered image bytes unavailable", s.Index))
		}
		meta := renderedSlideMeta{Index: s.Index, Path: path, Width: s.Width, Height: s.Height, SizeError: s.SizeErr,
			ContentHash: s.ContentHash, SourceHash: s.SourceHash}
		if path != "" {
			meta.Cleanup = render.ArtifactCleanupPolicy
		}
		resp.hoistSharedMeta(&meta)
		resp.Slides = append(resp.Slides, meta)
		cells = append(cells, sheetSlide{Label: fmt.Sprint(s.Index), PNG: data})
	}
	if request.GetString("pptx_path", "") != "" {
		stampThumbnailArtifact(ctx, request, &resp, nil)
		for i := range cells {
			cells[i].Label = sheetLabel(cells[i].Label, resp.Slides[i].ID)
		}
	}
	img, cols, rows, err := buildContactSheet(cells)
	if err != nil {
		return api.MCPSimpleError("RENDER_FAILED", err.Error())
	}
	resp.ImageMIMEType = img.MIMEType
	resp.Sheet = &contactSheetInfo{ImageContentIndex: 1, Columns: cols, Rows: rows,
		Labels: "each cell is tagged with its 0-based slide index (and slide id)",
		Note:   "one image of the whole selection: judge balance, whitespace and consistency here; read text per slide with slide_indices and a larger density"}
	res, err := api.MCPImageResult(ctx, resp, []api.MCPImage{img})
	if err != nil {
		return api.MCPSimpleError("INTERNAL", fmt.Sprintf("failed to marshal response: %v", err))
	}
	if err := ctx.Err(); err != nil {
		return api.MCPSimpleError(diagnostics.CodeCancelled, err.Error())
	}
	return res
}

func sheetLabel(index, id string) string {
	if id == "" {
		return index
	}
	return index + "  " + id
}

// deliveredThumbs remembers the pixel hashes of images this server delivered
// through render_deck_thumbnails, so changed_only can skip them.
var deliveredThumbs = struct {
	mu     sync.Mutex
	hashes map[string]bool
}{hashes: map[string]bool{}}

const maxDeliveredThumbs = 8192

func rememberDeliveredThumb(ctx context.Context, hash string) {
	if hash == "" {
		return
	}
	d := &deliveredThumbs
	d.mu.Lock()
	defer d.mu.Unlock()
	if len(d.hashes) >= maxDeliveredThumbs {
		d.hashes = map[string]bool{}
	}
	d.hashes[thumbnailSession(ctx)+"\x00"+hash] = true
}

func deliveredThumbHashes(ctx context.Context) map[string]bool {
	d := &deliveredThumbs
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make(map[string]bool, len(d.hashes))
	prefix := thumbnailSession(ctx) + "\x00"
	for h := range d.hashes {
		if hash, ok := strings.CutPrefix(h, prefix); ok {
			out[hash] = true
		}
	}
	return out
}
