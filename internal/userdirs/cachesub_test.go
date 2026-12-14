package userdirs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestCacheSubMovesWithTheCacheRoot(t *testing.T) {
	home := filepath.Join(string(filepath.Separator), "home", "u")
	cases := []struct {
		name string
		env  Env
		sub  string
		want string
	}{
		{"linux render", envOf("linux", home, nil), "render", filepath.Join(home, ".cache", "json2pptx", "render")},
		{"darwin previews", envOf("darwin", home, nil), "template-previews", filepath.Join(home, "Library", "Caches", "json2pptx", "template-previews")},
		{"cache dir override", envOf("linux", home, map[string]string{"JSON2PPTX_CACHE_DIR": filepath.Join(home, "c")}), "render", filepath.Join(home, "c", "render")},
		{"home override", envOf("linux", home, map[string]string{"JSON2PPTX_HOME": filepath.Join(home, "h")}), "template-previews", filepath.Join(home, "h", "cache", "template-previews")},
	}
	for _, c := range cases {
		if got := c.env.CacheSub(c.sub); got != c.want {
			t.Errorf("%s: CacheSub(%q) = %q, want %q", c.name, c.sub, got, c.want)
		}
	}
	if got := envOf("linux", "", nil).CacheSub("render"); got != "" {
		t.Errorf("no home: CacheSub = %q, want empty", got)
	}
}

func TestRemoveLegacyRenderCacheTouchesOnlyThatFolder(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, LegacyRenderCacheLeaf)
	keep := []string{filepath.Join(root, "json2pptx", "render"), filepath.Join(root, "json2pptx-render-cache"), filepath.Join(root, "other")}
	for _, d := range append(keep, old) {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	removeLegacyRenderCacheIn(func() (string, error) { return root, nil })
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Errorf("legacy folder still present: %v", err)
	}
	for _, d := range keep {
		if _, err := os.Stat(d); err != nil {
			t.Errorf("%s must survive: %v", d, err)
		}
	}
}
