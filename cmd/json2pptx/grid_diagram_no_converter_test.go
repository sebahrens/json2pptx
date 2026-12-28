package main

import (
	"archive/zip"
	"bytes"
	"image/png"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/tools"
)

// hideSVGConverters makes rsvg-convert and resvg unfindable: an override that
// names a missing file fails the lookup instead of falling back to PATH.
func hideSVGConverters(t *testing.T) {
	t.Helper()
	missing := filepath.Join(t.TempDir(), "absent")
	t.Setenv("JSON2PPTX_RSVG", missing)
	t.Setenv("JSON2PPTX_RESVG", missing)
	for _, tool := range []tools.Tool{tools.Rsvg, tools.Resvg} {
		if path, err := tools.Find(tool); err == nil {
			t.Fatalf("converter still found at %s", path)
		}
	}
}

// go-slide-creator-x1f6j: the worked example generates without rsvg-convert or
// resvg, and its diagram fallbacks are real pictures.
func TestGridDiagramGeneratesWithoutSVGConverter(t *testing.T) {
	hideSVGConverters(t)
	out := filepath.Join(t.TempDir(), "deck.pptx")
	if _, err := runSemanticArgs(t, "render", "../../examples/semantic/worked_numbers_market_case.yaml",
		"--out", out, "--templates-dir", "../../templates"); err != nil {
		t.Fatalf("render without converters: %v", err)
	}
	archive, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = archive.Close() }()
	svgs, pictures := 0, 0
	for _, f := range archive.File {
		if !strings.HasPrefix(f.Name, "ppt/media/") {
			continue
		}
		if strings.HasSuffix(f.Name, ".svg") {
			svgs++
			continue
		}
		if !strings.HasSuffix(f.Name, ".png") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if cfg, err := png.DecodeConfig(bytes.NewReader(data)); err == nil && cfg.Width > 600 {
			pictures++
		}
	}
	if svgs < 2 || pictures < 2 {
		t.Errorf("got %d SVGs and %d rendered PNG fallbacks, want at least 2 of each", svgs, pictures)
	}
}
