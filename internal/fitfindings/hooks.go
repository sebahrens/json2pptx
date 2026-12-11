package fitfindings

import (
	"github.com/sebahrens/json2pptx/internal/deckinput"
	"github.com/sebahrens/json2pptx/internal/jsonschema"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The collectors need a few services that still live in cmd/json2pptx (colour
// resolution and pattern expansion share code with the renderer there). The
// caller passes them in as these function types instead of this package
// importing cmd back.

// ColorResolver resolves a scheme-colour reference ("accent1") or hex colour to
// a hex string using the template theme.
type ColorResolver func(ref string, themeColors []types.ThemeColor, clrMap map[string]string) string

// PatternGridExpander expands a slide's named pattern into the shape grid it
// renders as, or returns nil when the slide carries no pattern.
type PatternGridExpander func(slide *deckinput.SlideInput, slideIdx int) *jsonschema.ShapeGridInput
