package generator

import (
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"strings"

	"github.com/sebahrens/json2pptx/internal/patterns"
)

// imageSniffBytes is how much of an image file is read to recognise it.
const imageSniffBytes = 8192

// imageAssetProblem reports why an authored image file cannot be embedded, or
// "" when it can: the path must pass the image-root policy, exist, be a
// readable regular file and carry a recognised image signature (raster magic
// bytes, or an <svg root for .svg). A file that merely exists is not enough —
// a truncated download or a text file named .png embeds as a broken picture
// (go-slide-creator-b7qqg.2).
func imageAssetProblem(path string, allowedPaths []string) string {
	if err := ValidateImagePathWithConfig(path, allowedPaths); err != nil {
		return fmt.Sprintf("security: image path validation failed: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		return "file not found"
	}
	if info.IsDir() {
		return "path is a directory, not an image file"
	}
	f, err := os.Open(path)
	if err != nil {
		return "file is not readable"
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, imageSniffBytes)
	n, err := io.ReadFull(f, head)
	if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
		return "file is not readable"
	}
	head = head[:n]
	if IsSVGFile(path) {
		if !strings.Contains(strings.ToLower(string(head)), "<svg") {
			return "file is not a valid SVG image (no <svg root)"
		}
		return ""
	}
	if !hasRasterMagic(head) {
		return "file content is not a recognised image format"
	}
	return rasterDecodeProblem(path)
}

// maxImagePixels bounds the declared pixel area of an embedded raster. A 100
// megapixel picture is far above any slide's useful resolution and decodes to
// hundreds of megabytes; a header that claims more (a decompression bomb) is
// refused before any pixel data is read.
const maxImagePixels = 100_000_000

// rasterDecodeProblem proves a raster file really is a picture the engine can
// embed: its format has a registered decoder (PNG, JPEG; a BMP or WebP passes
// the signature check but cannot be sized or placed), its declared size is
// positive and bounded, and its pixel data decodes (a header-only fragment of
// a PNG does not). It returns "" when the file is usable.
func rasterDecodeProblem(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return "file is not readable"
	}
	defer func() { _ = f.Close() }()
	cfg, format, err := image.DecodeConfig(f)
	if err != nil {
		if errors.Is(err, image.ErrFormat) {
			return "image format is not supported (use PNG or JPEG)"
		}
		return fmt.Sprintf("image header is invalid: %v", err)
	}
	if _, ok := imageExtensionContentTypes[strings.Replace(format, "jpeg", "jpg", 1)]; !ok {
		return fmt.Sprintf("image format %q is not supported (use PNG or JPEG)", format)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 {
		return "image has no pixels (declared size is zero)"
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImagePixels {
		return fmt.Sprintf("image is %dx%d pixels, above the %d megapixel limit; downscale it", cfg.Width, cfg.Height, maxImagePixels/1_000_000)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "file is not readable"
	}
	if _, _, err := image.Decode(f); err != nil {
		return fmt.Sprintf("image is truncated or corrupt: %v", err)
	}
	return ""
}

// reportUnavailableImage records an authored picture that could not be
// embedded as a refuse-class IMAGE_ASSET_UNAVAILABLE finding addressed to its
// source field, alongside the legacy free-text warning.
func (ctx *singlePassContext) reportUnavailableImage(kind, imagePath, sourcePath, reason string) {
	ctx.warnings = append(ctx.warnings, fmt.Sprintf("%s: %s: %s", kind, reason, imagePath))
	ctx.emitFitFinding(patterns.FitFinding{
		ValidationError: patterns.ValidationError{
			Path:    sourcePath,
			Code:    patterns.ErrCodeImageAssetUnavailable,
			Message: fmt.Sprintf("%s %q could not be embedded (%s); the frame renders empty", kind, imagePath, reason),
			Fix: &patterns.FixSuggestion{Kind: "provide_value", Params: map[string]any{
				"path": sourcePath,
				"hint": "supply an existing image file (relative paths resolve against base_dir) or a reachable http(s) url, or remove the image field",
			}},
		},
		Action: "refuse",
	})
}
