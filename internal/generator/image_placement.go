package generator

import (
	"fmt"
	"math"
	"os"
	"strings"

	"github.com/sebahrens/json2pptx/internal/imagepack"
	"github.com/sebahrens/json2pptx/internal/patterns"
	"github.com/sebahrens/json2pptx/internal/pptx"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// ValidImageFits returns the native picture-placeholder fit vocabulary.
func ValidImageFits() []string { return []string{"cover", "contain"} }

// ValidateImageFit accepts an omitted fit as the existing cover default.
func ValidateImageFit(fit string) error {
	switch strings.ToLower(fit) {
	case "", "cover", "contain":
		return nil
	default:
		return fmt.Errorf("invalid image fit %q: expected cover or contain", fit)
	}
}

// imagePlacement applies the same placement to raster pictures and native SVG
// fallback pairs. Contain retains the whole source and centers its original
// aspect ratio in the native frame; it never stretches or crops evidence.
// The transform itself is utils.PlaceImage, shared with shape_grid pictures
// and the overlay resolver that points callouts at source-image pixels.
func imagePlacement(path string, frame types.BoundingBox, fit string, focal ...*types.ImageFocalPoint) (types.BoundingBox, *pptx.SrcRect, error) {
	if len(focal) > 0 && !focal[0].Valid() {
		return frame, nil, fmt.Errorf("image focal_point x and y must be finite fractions in [0,1]")
	}
	if fit != fitContainStart {
		if err := ValidateImageFit(fit); err != nil {
			return frame, nil, err
		}
	}
	if frame.Width <= 0 || frame.Height <= 0 {
		return frame, nil, fmt.Errorf("image frame must have positive dimensions")
	}
	mode := strings.ToLower(fit)
	if mode == "" {
		mode = utils.PlaceCover
	}
	w, h, err := sourcePixelSize(path)
	if err != nil {
		if mode == utils.PlaceCover {
			return frame, nil, fmt.Errorf("failed to read image dimensions for %s", path)
		}
		return frame, nil, fmt.Errorf("read image dimensions: %w", err)
	}
	p := utils.PlaceImage(w, h, frame, mode, focal...)
	if mode != utils.PlaceCover && (p.Bounds.Width <= 0 || p.Bounds.Height <= 0) {
		return frame, nil, fmt.Errorf("contained image has zero extent")
	}
	return p.Bounds, imageCoverCrop(p.Crop), nil
}

// fitContainStart is the internal placement used when an image with no
// authored fit lands in a body / content placeholder: the whole picture is
// kept and anchored to the placeholder's top-left corner, so it starts on
// the content grid instead of floating centred. Body placeholders are text
// frames (One Content is ~2.85:1); cover-cropping a portrait photo into one
// kept ~23% of it (go-slide-creator-dk5sk). Never accepted from input.
const fitContainStart = "contain-start"

// heavyCropThreshold is the share of either image axis cover may discard
// before IMAGE_HEAVY_CROP is reported.
const heavyCropThreshold = 0.30

// effectiveImageFit resolves an omitted fit by placeholder kind: cover for a
// genuine picture placeholder (its frame was designed for a photo), the
// whole-image contain-start placement for any other placeholder.
func effectiveImageFit(fit string, shape *shapeXML) string {
	if fit != "" {
		return strings.ToLower(fit)
	}
	if shape != nil {
		if ph := shape.NonVisualProperties.NvPr.Placeholder; ph != nil && ph.Type == "pic" {
			return "cover"
		}
	}
	return fitContainStart
}

// coverDiscardFraction returns the larger share of either axis a cover crop
// throws away (0 = nothing, 0.77 = 77% of the height discarded).
func coverDiscardFraction(crop *pptx.SrcRect) float64 {
	if crop == nil {
		return 0
	}
	h := float64(crop.L+crop.R) / 100000
	v := float64(crop.T+crop.B) / 100000
	if v > h {
		return v
	}
	return h
}

// sourcePixelSize returns the pixel size used to place a picture: the decoded
// size of a raster, or for an SVG the proportional integer size derived from
// its width / height / viewBox (only the aspect matters to placement). It
// needs no rasteriser, so a native SVG can be placed with none installed.
func sourcePixelSize(path string) (int, int, error) {
	w, h, err := utils.ImagePixelSize(path)
	if err == nil || !IsSVGFile(path) {
		return w, h, err
	}
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		return 0, 0, readErr
	}
	sw, sh, sizeErr := svgImageDimensions(data)
	if sizeErr != nil {
		return 0, 0, sizeErr
	}
	scale := 1000000 / math.Max(sw, sh)
	return max(1, int(math.Round(sw*scale))), max(1, int(math.Round(sh*scale))), nil
}

// sourceCoverCrop is the cover crop of an image or SVG file for a frame; ok is
// false when its size cannot be read.
func sourceCoverCrop(path string, frame types.BoundingBox) (utils.CropRect, bool) {
	w, h, err := sourcePixelSize(path)
	if err != nil {
		return utils.CropRect{}, false
	}
	return utils.CoverCrop(w, h, frame.Width, frame.Height), true
}

// fullBleedFraction is the share of a slide axis from which a picture frame
// counts as full-bleed.
const fullBleedFraction = 0.90

// imageCropAlternatives bounds how many pack images a heavy-crop finding names.
const imageCropAlternatives = 3

// imageCropContext describes the frame of a heavily cropped picture: whether it
// is full-bleed, and which installed pack images a cover fit would crop less
// (go-slide-creator-h5zc7).
func (ctx *singlePassContext) imageCropContext(frame types.BoundingBox, discard float64) patterns.ImageCropContext {
	out := patterns.ImageCropContext{
		FullBleed: (ctx.slideWidth > 0 && float64(frame.Width) >= fullBleedFraction*float64(ctx.slideWidth)) ||
			(ctx.slideHeight > 0 && float64(frame.Height) >= fullBleedFraction*float64(ctx.slideHeight)),
	}
	if frame.Width <= 0 || frame.Height <= 0 {
		return out
	}
	have := int(discard*100 + 0.5)
	for _, f := range imagepack.BestFor(float64(frame.Width)/float64(frame.Height), imageCropAlternatives, imagepack.Roots()) {
		if f.DiscardPct < have {
			out.Alternatives = append(out.Alternatives, patterns.CropAlternative{Ref: f.Ref(), DiscardPct: f.DiscardPct})
		}
	}
	return out
}
