package template

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sebahrens/json2pptx/internal/layoutmapstore"
)

// The stored never-list (go-slide-creator-bmuwc) excludes layouts from
// automatic selection like a layout_hints entry with selection "never".
func TestAnalyzeAppliesStoredNeverList(t *testing.T) {
	data, err := os.ReadFile("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	tpl := filepath.Join(t.TempDir(), "midnight-blue.pptx")
	if err := os.WriteFile(tpl, data, 0o644); err != nil {
		t.Fatal(err)
	}
	selectable := func(name string) bool {
		a, err := Analyze(tpl, NewMemoryCache(time.Minute), false)
		if err != nil {
			t.Fatal(err)
		}
		for i := range a.Layouts {
			if a.Layouts[i].Name == name {
				return a.Layouts[i].AutoSelectable()
			}
		}
		t.Fatalf("no layout %q", name)
		return false
	}
	if !selectable("Two Content") {
		t.Fatal("Two Content is not auto-selectable before any sidecar")
	}
	if err := layoutmapstore.Write(tpl, &layoutmapstore.File{Never: []string{"two  content"}}); err != nil {
		t.Fatal(err)
	}
	if selectable("Two Content") {
		t.Error("a layout in the stored never list is still auto-selectable")
	}
	if !selectable("One Content") {
		t.Error("a layout outside the never list lost its auto-selection")
	}
	// A template that changed since the sidecar was written ignores it.
	if err := os.WriteFile(tpl, append(data, 0), 0o644); err == nil {
		if a, err := Analyze(tpl, NewMemoryCache(time.Minute), false); err == nil {
			for i := range a.Layouts {
				if a.Layouts[i].Name == "Two Content" && !a.Layouts[i].AutoSelectable() {
					t.Error("a stale sidecar's never list applied")
				}
			}
		}
	}
}
