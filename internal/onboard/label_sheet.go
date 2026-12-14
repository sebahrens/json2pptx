package onboard

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"os"
	"path/filepath"

	xdraw "golang.org/x/image/draw"
)

// LabelCell is one layout on a labelling sheet: its id, the facts measured on
// it and the rendered preview, when there is one.
type LabelCell struct {
	ID string
	// Facts is one line of measured facts (ground, picture, placeholders).
	Facts string
	// Preview is the layout's rendered PNG; empty draws a blank slide.
	Preview string
}

// LabelSheetOptions sizes the sheet. Zero values take defaults: three layouts
// per row, 460 px thumbnails.
type LabelSheetOptions struct {
	Cols  int
	CellW int
	// SlideW and SlideH are the slide size in EMU (0 = 16:9).
	SlideW, SlideH int64
}

// RenderLabelSheet draws the layouts the engine could not name as one PNG at
// path: each thumbnail with its id and measured facts under it, so an agent
// that looks at the sheet can say what each layout is. It needs no external
// renderer; the thumbnails are the previews it is given.
func RenderLabelSheet(path, title string, cells []LabelCell, opts LabelSheetOptions) error {
	fc, err := loadFaces()
	if err != nil {
		return fmt.Errorf("load sheet fonts: %w", err)
	}
	if len(cells) == 0 {
		return fmt.Errorf("no layouts to draw")
	}
	cols, cellW := opts.Cols, opts.CellW
	if cols <= 0 {
		cols = 3
	}
	if cellW <= 0 {
		cellW = 460
	}
	cols = min(cols, len(cells))
	sw, sh := float64(opts.SlideW), float64(opts.SlideH)
	if sw <= 0 || sh <= 0 {
		sw, sh = 12192000, 6858000
	}
	thumbH := max(int(float64(cellW)*sh/sw), 1)
	cellH := thumbH + 2*lineH + 12
	rows := (len(cells) + cols - 1) / cols
	pageW := cols*cellW + (cols+1)*pageGap
	pageH := pageTitleH + rows*(cellH+pageGap)
	img := image.NewRGBA(image.Rect(0, 0, pageW, pageH))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{0xf6, 0xf8, 0xfa, 0xff}), image.Point{}, draw.Src)
	ink := color.RGBA{0x1f, 0x23, 0x28, 0xff}
	grey := color.RGBA{0x65, 0x6d, 0x76, 0xff}
	drawText(img, fc.heading, pageGap, 27, ink, title, pageW-2*pageGap)
	for i, c := range cells {
		x := pageGap + (i%cols)*(cellW+pageGap)
		y := pageTitleH + (i/cols)*(cellH+pageGap)
		thumb := image.Rect(x, y, x+cellW, y+thumbH)
		draw.Draw(img, thumb, image.NewUniform(color.White), image.Point{}, draw.Src)
		if c.Preview != "" {
			if src := loadPNG(c.Preview); src != nil {
				xdraw.CatmullRom.Scale(img, thumb, src, src.Bounds(), xdraw.Src, nil)
			}
		}
		strokeRect(img, thumb.Inset(-1), color.RGBA{0xd0, 0xd7, 0xde, 0xff}, 1)
		drawText(img, fc.bold, x, y+thumbH+lineH, ink, c.ID, cellW)
		drawText(img, fc.caption, x, y+thumbH+2*lineH, grey, c.Facts, cellW)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return writePNG(path, img)
}
