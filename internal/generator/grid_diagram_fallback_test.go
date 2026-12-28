package generator

import (
	"bytes"
	"context"
	"errors"
	"testing"
)

// go-slide-creator-x1f6j: without an external rasteriser a grid diagram uses
// its in-process render, and only a native-SVG fallback may degrade to blank.
func TestGridDiagramInProcessRaster(t *testing.T) {
	converter := NewSVGConverter()
	markToolsFound(converter)
	ctx := &singlePassContext{ctx: context.Background()}
	ctx.svgConverter = converter
	rendered := []byte("png")
	icon := IconInsert{Diagram: true, RenderFallback: func(int) ([]byte, error) { return rendered, nil }}

	if !ctx.useInProcessRaster(icon) {
		t.Fatal("no converter: the in-process render must be used")
	}
	for range 2 {
		if got := ctx.inProcessFallbackPNG(icon); !bytes.Equal(got, rendered) {
			t.Fatalf("fallback = %q", got)
		}
	}
	if len(ctx.warnings) != 1 || ctx.warnings[0] != inProcessRasterWarning {
		t.Fatalf("want one missing-tool warning, got %q", ctx.warnings)
	}

	icon.RenderFallback = func(int) ([]byte, error) { return nil, errors.New("boom") }
	if got := ctx.inProcessFallbackPNG(icon); !bytes.Equal(got, transparentPNG1x1) {
		t.Fatal("failed render must degrade to the blank fallback")
	}
	if _, err := ctx.gridDiagramRaster(icon); err == nil {
		t.Fatal("under png/emf the PNG is the picture; a failed render must fail")
	}

	converter.rsvgConvertPath = "/usr/bin/rsvg-convert"
	if ctx.useInProcessRaster(icon) {
		t.Fatal("an installed converter keeps today's path")
	}
}
