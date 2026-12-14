package main

import (
	"image"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/imagepack"
)

// list_assets with aspect orders a pack by how little a cover fit crops each
// image for that picture slot and reports discard_pct (go-slide-creator-h5zc7).
func TestListAssetsAspectOrdersByCoverDiscard(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "photos")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, wh := range map[string][2]int{"square.jpg": {100, 100}, "strip.jpg": {300, 100}, "wide.jpg": {160, 90}} {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := jpeg.Encode(f, image.NewGray(image.Rect(0, 0, wh[0], wh[1])), nil); err != nil {
			t.Fatal(err)
		}
		_ = f.Close()
	}
	manifest := `{"images":[{"name":"square","file":"square.jpg"},{"name":"strip","file":"strip.jpg"},{"name":"wide","file":"wide.jpg"}]}`
	if err := os.WriteFile(filepath.Join(dir, imagepack.ManifestName), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(imagepack.EnvAssets, root)

	resp, err := listAssets("photos", nil, "16:9")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"photos:wide", "photos:strip", "photos:square"}
	for i, img := range resp.Images {
		if img.Ref != want[i] || img.DiscardPct == nil {
			t.Fatalf("image %d = %+v, want %s with discard_pct", i, img, want[i])
		}
	}
	if *resp.Images[0].DiscardPct != 0 || *resp.Images[1].DiscardPct != 41 {
		t.Errorf("discard_pct = %d, %d; want 0, 41", *resp.Images[0].DiscardPct, *resp.Images[1].DiscardPct)
	}

	plain, _ := listAssets("photos", nil, "")
	if plain.Images[0].DiscardPct != nil {
		t.Error("discard_pct must only appear when an aspect is given")
	}
	if _, err := listAssets("photos", nil, "wide"); err == nil {
		t.Error("an unparseable aspect must be an error")
	}
}
