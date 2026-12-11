package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/diagnostics"
	"github.com/sebahrens/json2pptx/internal/imagepack"
)

func TestImagePackRefResolvesWithFocalPoint(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"images":[{"name":"office-meeting","file":"m.png","focal_point":{"x":0.25,"y":0.5}}]}`
	if err := os.WriteFile(filepath.Join(dir, imagepack.ManifestName), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "m.png"), []byte("\x89PNG\r\n\x1a\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(imagepack.EnvAssets, root)

	img := &ImageInput{Path: "demo:office-meeting"}
	if d := applyImageAsset(&img.Path, &img.FocalPoint, t.TempDir(), diagnostics.CodeImagePath, "image", 0, "/slides/0/content/0/image_value/path"); len(d) != 0 {
		t.Fatalf("unexpected findings: %v", d)
	}
	if filepath.Base(img.Path) != "m.png" || !filepath.IsAbs(img.Path) {
		t.Errorf("path = %q", img.Path)
	}
	if img.FocalPoint == nil || img.FocalPoint.X != 0.25 {
		t.Errorf("focal = %+v", img.FocalPoint)
	}

	bad := "demo:office-meting"
	d := applyLocalAssetPath(&bad, t.TempDir(), diagnostics.CodeBackgroundImagePath, "background", 0, "/slides/0/background/image")
	if len(d) != 1 || d[0].Details["did_you_mean"] == nil || bad != "demo:office-meting" {
		t.Errorf("unknown name findings = %+v", d)
	}
}
