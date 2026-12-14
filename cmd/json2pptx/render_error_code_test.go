package main

import (
	"errors"
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/tools"
)

// A missing tool keeps its *_UNAVAILABLE code now that the finder reports a
// typed error instead of a "not found on PATH" string.
func TestRenderErrorCodeClassifiesMissingTools(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want string
	}{
		{"soffice", &tools.NotFoundError{Tool: tools.Soffice}, "LIBREOFFICE_UNAVAILABLE"},
		{"wrapped soffice", fmt.Errorf("render: %w", &tools.NotFoundError{Tool: tools.Soffice}), "LIBREOFFICE_UNAVAILABLE"},
		{"magick", &tools.NotFoundError{Tool: tools.Magick}, "IMAGEMAGICK_UNAVAILABLE"},
		{"no rasterizer", fmt.Errorf("%w (details)", tools.ErrNoRasterizer), "IMAGEMAGICK_UNAVAILABLE"},
		{"other", errors.New("boom"), "RENDER_FAILED"},
	}
	for _, c := range cases {
		if got := renderErrorCode(c.err); got != c.want {
			t.Errorf("%s: renderErrorCode = %q, want %q", c.name, got, c.want)
		}
	}
}
