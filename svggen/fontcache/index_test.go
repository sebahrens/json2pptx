package fontcache

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/fonts"
)

// resetSearchPath restores the lazy default after a test.
func resetSearchPath(t *testing.T) {
	t.Helper()
	t.Cleanup(func() {
		searchPath.mu.Lock()
		searchPath.dirs, searchPath.cacheDir, searchPath.active = nil, nil, nil
		searchPath.once = sync.Once{}
		searchPath.mu.Unlock()
		Reset()
	})
	searchPath.once = sync.Once{}
	Reset()
}

// A font in a configured directory is found by family name and is not reported
// as substituted; the index is cached under the cache directory.
func TestSearchPathFindsConfiguredDirAndCachesIndex(t *testing.T) {
	resetSearchPath(t)
	fontDir, cacheDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(fontDir, "face.ttf"), fonts.LiberationSansRegular, 0o644); err != nil {
		t.Fatal(err)
	}
	SetSearchPath(func() []string { return []string{fontDir} }, func() string { return cacheDir })

	_, resolved, substituted := Resolve("Liberation Sans", "")
	if substituted || resolved != "Liberation Sans" {
		t.Fatalf("Resolve = %q substituted=%v, want the configured face found", resolved, substituted)
	}
	if got := SearchDirs(); len(got) != 1 || got[0] != fontDir {
		t.Fatalf("SearchDirs = %v", got)
	}
	cached, _ := filepath.Glob(filepath.Join(cacheDir, "fontindex-*.bin"))
	if len(cached) != 1 {
		t.Fatalf("index cache files = %v, want one", cached)
	}
}

// A family that is in no configured directory is substituted, so the search
// path really replaces the library default.
func TestSearchPathOnlyScansConfiguredDirs(t *testing.T) {
	resetSearchPath(t)
	SetSearchPath(func() []string { return []string{t.TempDir()} }, nil)
	if _, _, substituted := Resolve("DejaVu Sans", ""); !substituted {
		// (Liberation Sans is pinned to the embedded face, so it cannot probe the host.)
		t.Fatal("empty search path still found DejaVu Sans on the host")
	}
}

// Adding a directory entry changes the cache file name (invalidation), and the
// stale file is removed.
func TestIndexFileInvalidatesOnDirChange(t *testing.T) {
	fontDir, cacheDir := t.TempDir(), t.TempDir()
	first := indexFile(cacheDir, []string{fontDir})
	if err := os.WriteFile(first, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(fontDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	second := indexFile(cacheDir, []string{fontDir})
	if first == second {
		t.Fatal("cache file name did not change when a font directory was added")
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("stale index %s was not removed", first)
	}
	if indexFile("", []string{fontDir}) != "" {
		t.Fatal("empty cache dir must disable the cache")
	}
}
