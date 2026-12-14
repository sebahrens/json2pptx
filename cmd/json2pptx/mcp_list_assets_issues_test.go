package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/imagepack"
)

// list-assets says why a pack lists nothing, and which directories were skipped
// (go-slide-creator-npwjn).
func TestListAssetsExplainsWrongShapeAndSkippedDirectories(t *testing.T) {
	root := t.TempDir()
	write := func(dir, name, body string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(root, dir), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("covers", imagepack.ManifestName, `{"covers":[{"name":"a","file":"a.jpg"}]}`)
	write("my pack", imagepack.ManifestName, `{"images":[]}`)
	t.Setenv(imagepack.EnvAssets, root)

	resp, err := listAssets("covers", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if resp.Count == nil || *resp.Count != 0 || !strings.Contains(resp.Hint, `no "images" array`) {
		t.Errorf("empty pack gives no explanation: count=%v hint=%q", resp.Count, resp.Hint)
	}

	resp, err = listAssets("", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(resp.Hint, `"my pack" skipped`) {
		t.Errorf("skipped directory not reported: %q", resp.Hint)
	}
}
