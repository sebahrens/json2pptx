package utils

import (
	"image"
	"os"

	"github.com/sebahrens/json2pptx/internal/types"
)

// Image placement modes understood by PlaceImage.
const (
	// PlaceCover fills the frame and centre-crops the long axis (a:srcRect).
	PlaceCover = "cover"
	// PlaceContain keeps the whole picture, scaled to fit and centred.
	PlaceContain = "contain"
	// PlaceContainStart keeps the whole picture, scaled to fit and anchored
	// to the frame's top-left corner.
	PlaceContainStart = "contain-start"
	// PlaceStretch fills the frame without preserving the aspect ratio.
	PlaceStretch = "stretch"
)

// ImagePlacement is the transform from a source image onto a slide frame: the
// rectangle the picture occupies on the slide and the a:srcRect crop applied
// to it. Picture insertion and anything pointing INTO a picture (overlay
// callouts targeting a source-image point) derive from the same value, so a
// target stays on its pixel when the frame, fit or template changes.
type ImagePlacement struct {
	Bounds types.BoundingBox // picture frame on the slide, in EMU
	Crop   CropRect          // source share trimmed from each edge
	// PixelW / PixelH are intrinsic dimensions in pixels (fractional for SVG); zero when they could not
	// be read (the picture is then stretched to Bounds).
	PixelW, PixelH float64
}

// ImagePixelSize returns the displayed pixel size of a raster image file: a
// JPEG whose EXIF orientation is 5-8 is shown rotated, so its width and height
// are swapped.
func ImagePixelSize(path string) (int, int, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return 0, 0, err
	}
	if ExifOrientation(path) >= 5 {
		return cfg.Height, cfg.Width, nil
	}
	return cfg.Width, cfg.Height, nil
}

// PlaceImage places an imgW × imgH pixel image in frame with the given fit
// (PlaceCover, PlaceContain, PlaceContainStart or PlaceStretch; any other
// value stretches). An unknown image size stretches.
func PlaceImage(imgW, imgH int, frame types.BoundingBox, fit string, focal ...*types.ImageFocalPoint) ImagePlacement {
	p := ImagePlacement{Bounds: frame, PixelW: float64(imgW), PixelH: float64(imgH)}
	if imgW <= 0 || imgH <= 0 {
		p.PixelW, p.PixelH = 0, 0
		return p
	}
	switch fit {
	case PlaceCover:
		p.Crop = CoverCrop(imgW, imgH, frame.Width, frame.Height)
		if len(focal) > 0 && focal[0] != nil && focal[0].Valid() {
			f := focal[0]
			// Keep the total crop byte-identical to centered cover; only move
			// its window. A focal point near an edge clamps the window there.
			xTrim, yTrim := p.Crop.L+p.Crop.R, p.Crop.T+p.Crop.B
			p.Crop.L = int(clampUnit(f.X-(1-float64(xTrim)/100000)/2)*100000 + 0.5)
			p.Crop.L = min(xTrim, p.Crop.L)
			p.Crop.R = xTrim - p.Crop.L
			p.Crop.T = int(clampUnit(f.Y-(1-float64(yTrim)/100000)/2)*100000 + 0.5)
			p.Crop.T = min(yTrim, p.Crop.T)
			p.Crop.B = yTrim - p.Crop.T
		}
	case PlaceContain, PlaceContainStart:
		p.Bounds = containBounds(imgW, imgH, frame)
		if fit == PlaceContainStart {
			p.Bounds.X, p.Bounds.Y = frame.X, frame.Y
		}
	}
	return p
}

// containBounds scales the image to fit within frame, preserving its aspect
// ratio, and centres it.
func containBounds(imgW, imgH int, frame types.BoundingBox) types.BoundingBox {
	imgWidthEMU := int64(imgW) * EMUsPerPixel
	imgHeightEMU := int64(imgH) * EMUsPerPixel

	scaleX := float64(frame.Width) / float64(imgWidthEMU)
	scaleY := float64(frame.Height) / float64(imgHeightEMU)
	scale := scaleX
	if scaleY < scaleX {
		scale = scaleY
	}

	newWidth := int64(float64(imgWidthEMU) * scale)
	newHeight := int64(float64(imgHeightEMU) * scale)
	return types.BoundingBox{
		X:      frame.X + (frame.Width-newWidth)/2,
		Y:      frame.Y + (frame.Height-newHeight)/2,
		Width:  newWidth,
		Height: newHeight,
	}
}

// VisibleSource returns the part of the source image the placement shows, as
// fractions of its width (x0..x1) and height (y0..y1).
func (p ImagePlacement) VisibleSource() (x0, x1, y0, y1 float64) {
	return float64(p.Crop.L) / 100000, 1 - float64(p.Crop.R)/100000,
		float64(p.Crop.T) / 100000, 1 - float64(p.Crop.B)/100000
}

// visibleSlack absorbs float rounding at the crop edge (1/100 000 of the
// source is the srcRect resolution).
const visibleSlack = 1e-5

// SourceToSlide maps a source-image point, as fractions of the image width
// (u) and height (v), to slide EMU. visible is false when the crop trims the
// point away; x, y are then clamped to the nearest visible picture edge.
func (p ImagePlacement) SourceToSlide(u, v float64) (x, y int64, visible bool) {
	x0, x1, y0, y1 := p.VisibleSource()
	visible = u >= x0-visibleSlack && u <= x1+visibleSlack && v >= y0-visibleSlack && v <= y1+visibleSlack
	fx := clampUnit((u - x0) / (x1 - x0))
	fy := clampUnit((v - y0) / (y1 - y0))
	x = p.Bounds.X + int64(fx*float64(p.Bounds.Width)+0.5)
	y = p.Bounds.Y + int64(fy*float64(p.Bounds.Height)+0.5)
	return x, y, visible
}

func clampUnit(f float64) float64 {
	if f < 0 {
		return 0
	}
	if f > 1 {
		return 1
	}
	return f
}
