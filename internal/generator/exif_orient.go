package generator

import (
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"

	"github.com/sebahrens/json2pptx/internal/utils"
)

// uprightJPEG returns the path of a JPEG whose pixels are stored upright when
// path is a JPEG with an EXIF orientation other than 1: viewers disagree about
// the tag (PowerPoint rotates, LibreOffice ignores it), so the picture is
// embedded as a rotated copy with no tag, placed and cropped by its displayed
// aspect (go-slide-creator-a7vpd). Any other file is returned unchanged with a
// nil cleanup.
func uprightJPEG(path string) (string, func(), error) {
	o := utils.ExifOrientation(path)
	if o <= 1 {
		return path, nil, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return path, nil, err
	}
	src, _, err := image.Decode(f)
	_ = f.Close()
	if err != nil {
		return path, nil, fmt.Errorf("decode image to apply EXIF orientation: %w", err)
	}
	dst := orientNRGBA(src, o)
	out, err := os.CreateTemp("", "j2p-upright-*.jpg")
	if err != nil {
		return path, nil, err
	}
	name := out.Name()
	err = jpeg.Encode(out, dst, &jpeg.Options{Quality: jpegMirrorQuality})
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(name)
		return path, nil, err
	}
	return filepath.Clean(name), func() { _ = os.Remove(name) }, nil
}

// orientNRGBA applies EXIF orientation o (2-8) to src and returns the upright
// image. Orientations 5-8 swap width and height.
func orientNRGBA(src image.Image, o int) *image.NRGBA {
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	flat := image.NewNRGBA(image.Rect(0, 0, w, h))
	draw.Draw(flat, flat.Bounds(), src, b.Min, draw.Src)
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewNRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			var sx, sy int
			switch o {
			case 2:
				sx, sy = w-1-x, y
			case 3:
				sx, sy = w-1-x, h-1-y
			case 4:
				sx, sy = x, h-1-y
			case 5:
				sx, sy = y, x
			case 6:
				sx, sy = y, h-1-x
			case 7:
				sx, sy = w-1-y, h-1-x
			default: // 8
				sx, sy = w-1-y, x
			}
			so := flat.PixOffset(sx, sy)
			do := dst.PixOffset(x, y)
			copy(dst.Pix[do:do+4], flat.Pix[so:so+4])
		}
	}
	return dst
}
