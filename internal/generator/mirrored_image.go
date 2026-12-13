package generator

import (
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"

	"github.com/sebahrens/json2pptx/internal/types"
)

// jpegMirrorQuality is the quality a mirrored JPEG copy is re-encoded at.
const jpegMirrorQuality = 95

// compensateFlippedFrame returns the picture to place in a layout frame whose
// xfrm is flipped (flipH / flipV): the frame's flip is kept on the p:pic so the
// outline (a parallelogram's slant) matches the layout, but the flip also
// mirrors the picture's pixels, so the picture is mirrored the same way first
// and renders upright (go-slide-creator-31pbz). It returns the path to place
// (the original when the frame is not flipped or the format cannot be
// mirrored), the focal point mirrored with it, and a cleanup for the copy.
func compensateFlippedFrame(path string, origin pictureOrigin, focal []*types.ImageFocalPoint) (string, []*types.ImageFocalPoint, func(), error) {
	if !origin.FlipH && !origin.FlipV {
		return path, focal, nil, nil
	}
	mirrored, cleanup, err := mirroredImageCopy(path, origin.FlipH, origin.FlipV)
	if err != nil {
		return path, focal, nil, err
	}
	out := make([]*types.ImageFocalPoint, len(focal))
	for i, f := range focal {
		if f == nil {
			continue
		}
		c := *f
		if origin.FlipH {
			c.X = 1 - c.X
		}
		if origin.FlipV {
			c.Y = 1 - c.Y
		}
		out[i] = &c
	}
	return mirrored, out, cleanup, nil
}

// mirroredImageCopy writes a PNG or JPEG mirrored left-right (flipH) and/or
// top-bottom (flipV) to a temporary file of the same format.
func mirroredImageCopy(path string, flipH, flipV bool) (string, func(), error) {
	f, err := os.Open(path)
	if err != nil {
		return "", nil, err
	}
	src, format, err := image.Decode(f)
	_ = f.Close()
	if err != nil {
		return "", nil, fmt.Errorf("decode image to mirror: %w", err)
	}
	if format != "png" && format != "jpeg" {
		return "", nil, fmt.Errorf("cannot mirror %s image", format)
	}
	b := src.Bounds()
	dst := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Src)
	flipPixels(dst, flipH, flipV)

	ext := ".png"
	if format == "jpeg" {
		ext = ".jpg"
	}
	out, err := os.CreateTemp("", "j2p-mirrored-*"+ext)
	if err != nil {
		return "", nil, err
	}
	name := out.Name()
	if format == "jpeg" {
		err = jpeg.Encode(out, dst, &jpeg.Options{Quality: jpegMirrorQuality})
	} else {
		err = png.Encode(out, dst)
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(name)
		return "", nil, err
	}
	return filepath.Clean(name), func() { _ = os.Remove(name) }, nil
}

// flipPixels mirrors img in place.
func flipPixels(img *image.NRGBA, flipH, flipV bool) {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	if flipH {
		for y := 0; y < h; y++ {
			row := img.Pix[y*img.Stride : y*img.Stride+w*4]
			for l, r := 0, w-1; l < r; l, r = l+1, r-1 {
				for c := 0; c < 4; c++ {
					row[l*4+c], row[r*4+c] = row[r*4+c], row[l*4+c]
				}
			}
		}
	}
	if flipV {
		tmp := make([]byte, w*4)
		for t, bt := 0, h-1; t < bt; t, bt = t+1, bt-1 {
			top := img.Pix[t*img.Stride : t*img.Stride+w*4]
			bot := img.Pix[bt*img.Stride : bt*img.Stride+w*4]
			copy(tmp, top)
			copy(top, bot)
			copy(bot, tmp)
		}
	}
}
