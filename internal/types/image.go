package types

import (
	"math"
	"strings"
)

// ImageFocalPoint is the subject position in source-image fractions. A cover
// crop moves its window toward this point while preserving the frame and ratio.
type ImageFocalPoint struct {
	X float64 `json:"x" yaml:"x"`
	Y float64 `json:"y" yaml:"y"`
}

// Valid rejects nonfinite and out-of-image coordinates. Nil means centered.
func (p *ImageFocalPoint) Valid() bool {
	return p == nil || (!math.IsNaN(p.X) && !math.IsNaN(p.Y) && !math.IsInf(p.X, 0) && !math.IsInf(p.Y, 0) && p.X >= 0 && p.X <= 1 && p.Y >= 0 && p.Y <= 1)
}

// PlaceholderImagePrefix starts the picture value an agent writes where the
// real picture is not available yet ("placeholder:photo"): the engine draws a
// neutral stand-in at the box size and flags it PLACEHOLDER_IMAGE.
const PlaceholderImagePrefix = "placeholder:"

// IsPlaceholderImage reports whether a picture path is a placeholder value.
func IsPlaceholderImage(path string) bool { return strings.HasPrefix(path, PlaceholderImagePrefix) }
