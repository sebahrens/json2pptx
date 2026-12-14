package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFontsDirsKeyIsExpandedRelativeToTheFile(t *testing.T) {
	dir := t.TempDir()
	abs := filepath.Join(dir, "abs-fonts")
	file := filepath.Join(dir, "config.yaml")
	body := "fonts:\n  dirs:\n    - rel-fonts\n    - " + abs + "\n    - $UNSET_NOT_ALLOWED/x\n"
	if err := os.WriteFile(file, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(file)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(dir, "rel-fonts"), abs}
	if len(cfg.Fonts.Dirs) != len(want) || cfg.Fonts.Dirs[0] != want[0] || cfg.Fonts.Dirs[1] != want[1] {
		t.Fatalf("fonts.dirs = %v, want %v (unusable entry skipped)", cfg.Fonts.Dirs, want)
	}
}
