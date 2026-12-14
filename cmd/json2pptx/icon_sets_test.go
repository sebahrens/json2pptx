package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/svggen/icons"
)

// An installed <set>:<name> icon passes shape_grid icon validation, and the
// per-OS roots include JSON2PPTX_ICONS first.
func TestShapeGridIconNameResolvesInstalledSet(t *testing.T) {
	icons.ResetSets()
	t.Cleanup(icons.ResetSets)
	icons.SetRootsFunc(iconSetRoots)
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "acme"), 0o755); err != nil {
		t.Fatal(err)
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><circle cx="12" cy="12" r="10"/></svg>`
	if err := os.WriteFile(filepath.Join(root, "acme", "logo.svg"), []byte(svg), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_ICONS", root)
	if got := iconSetRoots(); len(got) == 0 || got[0] != root {
		t.Fatalf("iconSetRoots = %v, want %s first", got, root)
	}
	if d := resolveIconInputPath(&IconInput{Name: "acme:logo"}, root, 0, "/slides/0/icon"); len(d) != 0 {
		t.Errorf("installed icon rejected: %v", d)
	}
	if d := resolveIconInputPath(&IconInput{Name: "acme:nope"}, root, 0, "/slides/0/icon"); len(d) != 1 {
		t.Errorf("missing icon of installed set should be one finding, got %v", d)
	}
}
