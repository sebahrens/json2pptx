package render

import (
	"os"
	"path/filepath"
	"testing"
)

// go-slide-creator-9cbwe: the render cache lives under the shared cache root
// (<cache>/render), JSON2PPTX_CACHE_DIR moves it, and the explicit render
// override still wins.
func TestRenderCacheLivesUnderTheCacheRoot(t *testing.T) {
	root := t.TempDir()
	t.Setenv("JSON2PPTX_RENDER_CACHE_DIR", "")
	t.Setenv("JSON2PPTX_CACHE_DIR", root)
	if got, want := cacheDir(), filepath.Join(root, "render"); got != want {
		t.Errorf("cacheDir() = %q, want %q", got, want)
	}
	explicit := filepath.Join(root, "explicit")
	t.Setenv("JSON2PPTX_RENDER_CACHE_DIR", explicit)
	if got := cacheDir(); got != explicit {
		t.Errorf("explicit override: cacheDir() = %q, want %q", got, explicit)
	}
	if _, err := os.Stat(filepath.Join(root, "json2pptx-render")); err == nil {
		t.Error("old json2pptx-render folder must not be created under the new root")
	}
}
