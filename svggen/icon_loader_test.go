package svggen

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/icons"
)

func TestClassifyIcon(t *testing.T) {
	tests := []struct {
		input string
		want  IconKind
	}{
		{"", IconKindEmpty},
		{"  ", IconKindEmpty},
		{"https://example.com/icon.svg", IconKindURL},
		{"http://example.com/icon.png", IconKindURL},
		{"data:image/svg+xml;base64,PHN2Zz4=", IconKindDataURI},
		{"data:image/png;base64,iVBOR=", IconKindDataURI},
		{`<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"/></svg>`, IconKindInlineSVG},
		{"just-a-string", IconKindEmpty},
		{"abacus", IconKindName},
		{"outline:abacus", IconKindName},
		// Short non-loadable strings (previously routed to the emoji
		// text-fallback path) must now classify as empty.
		{"🚀", IconKindEmpty},
		{"AB", IconKindEmpty},
	}

	for _, tt := range tests {
		t.Run(fmt.Sprintf("%q", tt.input), func(t *testing.T) {
			got := ClassifyIcon(tt.input)
			if got != tt.want {
				t.Errorf("ClassifyIcon(%q) = %d, want %d", tt.input, got, tt.want)
			}
		})
	}
}

func TestDecodeDataURI(t *testing.T) {
	// Create a simple SVG and encode it
	svgContent := `<svg xmlns="http://www.w3.org/2000/svg"><circle r="10"/></svg>`
	encoded := base64.StdEncoding.EncodeToString([]byte(svgContent))
	uri := "data:image/svg+xml;base64," + encoded

	data, err := decodeDataURI(uri)
	if err != nil {
		t.Fatalf("decodeDataURI() error = %v", err)
	}
	if string(data) != svgContent {
		t.Errorf("decodeDataURI() = %q, want %q", string(data), svgContent)
	}
}

func TestDecodeDataURI_Invalid(t *testing.T) {
	_, err := decodeDataURI("data:no-comma-here")
	if err == nil {
		t.Error("Expected error for invalid data URI (no comma)")
	}
}

func TestLoadIcon_Empty(t *testing.T) {
	img := LoadIcon("", 64)
	if img != nil {
		t.Error("Expected nil for empty icon string")
	}
}

func TestLoadIcon_InlineSVG(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><circle cx="50" cy="50" r="40" fill="red"/></svg>`
	img := LoadIcon(svg, 64)
	if img == nil {
		t.Fatal("Expected non-nil image for inline SVG")
	}
	bounds := img.Bounds()
	if bounds.Dx() == 0 || bounds.Dy() == 0 {
		t.Error("Expected non-zero image dimensions")
	}
}

func TestLoadIcon_DataURI_SVG(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><rect width="100" height="100" fill="blue"/></svg>`
	encoded := base64.StdEncoding.EncodeToString([]byte(svg))
	uri := "data:image/svg+xml;base64," + encoded

	img := LoadIcon(uri, 64)
	if img == nil {
		t.Fatal("Expected non-nil image for data URI SVG")
	}
}

func TestLoadIcon_URL(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="100" height="100"><circle cx="50" cy="50" r="40" fill="green"/></svg>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/svg+xml")
		fmt.Fprint(w, svg)
	}))
	defer server.Close()

	// Remote icon URLs are refused (SSRF guard): no request, nil image.
	img := LoadIcon(server.URL+"/icon.svg", 64)
	if img != nil {
		t.Fatal("Expected nil image for URL icon (remote icons are refused)")
	}
}

func TestLoadIcon_FilePathRefused(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "icon.svg")
	if err := os.WriteFile(p, []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="10" height="10"><rect width="10" height="10"/></svg>`), 0o600); err != nil {
		t.Fatal(err)
	}
	if img := LoadIcon(p, 64); img != nil {
		t.Fatal("Expected nil image for file-path icon (local paths are refused)")
	}
}

func TestDecodeDataURI_SizeLimit(t *testing.T) {
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString(make([]byte, iconMaxBytes+10))
	if _, err := decodeDataURI(uri); err == nil {
		t.Fatal("Expected error for oversized data URI")
	}
}

func TestRasterizeIconData_RejectsHugeRaster(t *testing.T) {
	var buf bytes.Buffer
	img := image.NewGray(image.Rect(0, 0, 4097, 4097))
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if _, err := rasterizeIconData(buf.Bytes(), 64); err == nil {
		t.Fatal("Expected error for raster above the pixel cap")
	}
}

func TestLoadIcon_URL_404(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	img := LoadIcon(server.URL+"/missing.svg", 64)
	if img != nil {
		t.Error("Expected nil for 404 URL")
	}
}

func TestLoadIcon_BundledName(t *testing.T) {
	img := LoadIcon("abacus", 64)
	if img == nil {
		t.Fatal("Expected non-nil image for bundled icon name")
	}
	bounds := img.Bounds()
	if bounds.Dx() == 0 || bounds.Dy() == 0 {
		t.Error("Expected non-zero image dimensions for bundled icon")
	}
}

func TestLoadIcon_InvalidData(t *testing.T) {
	// Garbage data that isn't SVG or raster
	encoded := base64.StdEncoding.EncodeToString([]byte("not an image"))
	uri := "data:image/png;base64," + encoded

	img := LoadIcon(uri, 64)
	if img != nil {
		t.Error("Expected nil for invalid image data")
	}
}

func TestRasterizeSVGToPNG(t *testing.T) {
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="24" viewBox="0 0 24 24"><rect x="2" y="2" width="20" height="20" fill="#1F3864"/></svg>`)
	out, err := RasterizeSVGToPNG(svg, 64)
	if err != nil {
		t.Fatalf("RasterizeSVGToPNG: %v", err)
	}
	if len(out) < 8 || string(out[1:4]) != "PNG" {
		t.Fatalf("output is not a PNG (len %d)", len(out))
	}
	if _, err := RasterizeSVGToPNG(svg, 0); err != nil {
		t.Errorf("default size: %v", err)
	}
	if _, err := RasterizeSVGToPNG([]byte("not svg"), 64); err == nil {
		t.Error("expected error for non-SVG input")
	}
}

// An empty <svg/> has zero size; rasterizing it used to panic with "raster
// size is zero" and kill the MCP server (go-slide-creator-csclk.117).
func TestLoadIconZeroSizeSVGDoesNotPanic(t *testing.T) {
	empty := "<svg xmlns='http://www.w3.org/2000/svg'/>"
	if img := LoadIcon(empty, 64); img != nil {
		t.Errorf("zero-size SVG should not rasterize, got %v", img.Bounds())
	}
	if _, err := RasterizeSVGToPNG([]byte(empty), 64); err == nil {
		t.Error("RasterizeSVGToPNG: want an error for a zero-size SVG")
	}
}

// An installed extra set ("<set>:<name>") classifies as a name and loads, so
// diagram timeline and panel icons resolve it like shape_grid does.
func TestClassifyAndLoadIconExtraSet(t *testing.T) {
	icons.ResetSets()
	t.Cleanup(icons.ResetSets)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "acme"), 0o755); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10" fill="#000"/></svg>`
	if err := os.WriteFile(filepath.Join(root, "acme", "logo.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ClassifyIcon("acme:logo"); got != IconKindEmpty {
		t.Fatalf("before install: %v", got)
	}
	icons.ResetSets()
	t.Setenv(icons.IconsEnv, root)
	if got := ClassifyIcon("acme:logo"); got != IconKindName {
		t.Fatalf("ClassifyIcon(acme:logo) = %v, want IconKindName", got)
	}
	if img := LoadIcon("acme:logo", 32); img == nil {
		t.Error("LoadIcon returned nil for an installed set icon")
	}
}
