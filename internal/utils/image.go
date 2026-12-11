// Package utils provides shared utility functions used across the application.
package utils

import (
	_ "image/jpeg" // Register JPEG decoder
	_ "image/png"  // Register PNG decoder

	"github.com/sebahrens/json2pptx/internal/types"
)

// EMUsPerPixel is the conversion factor from pixels to EMUs (English Metric Units).
// Re-exported from types package for backward compatibility.
// New code should use types.FromPixels() or int64(types.EMUPerPixel) directly.
const EMUsPerPixel = int64(types.EMUPerPixel)
