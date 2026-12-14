package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The test process writes the font index under a temp directory, never the
// developer's or CI's real user cache (go-slide-creator-sdotu).
func TestFontIndexCacheStaysOutOfTheUserCache(t *testing.T) {
	dir := fontIndexCacheDir()
	if dir == "" {
		t.Skip("no cache directory resolved")
	}
	rel, err := filepath.Rel(os.TempDir(), dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		t.Fatalf("font index cache %q is outside the temp dir %q", dir, os.TempDir())
	}
}
