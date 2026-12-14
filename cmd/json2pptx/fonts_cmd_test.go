package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstallFontsWritesCarlitoIntoTheGivenDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "fonts")
	var out bytes.Buffer
	if err := installFonts(&out, dir, false); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"Carlito-Regular.ttf", "Carlito-Bold.ttf", "Carlito-OFL.txt"} {
		if st, err := os.Stat(filepath.Join(dir, f)); err != nil || st.Size() == 0 {
			t.Errorf("%s not installed: %v", f, err)
		}
	}
	if !strings.Contains(out.String(), dir) {
		t.Errorf("output must name the directory: %q", out.String())
	}
	if err := installFonts(&out, "", false); err == nil {
		t.Error("an empty directory must be reported, not silently skipped")
	}
}

// The directory `fonts --install --dest D` writes is found again once D is on
// JSON2PPTX_FONT_DIRS: the installer and the search path agree.
func TestInstalledCarlitoIsFoundThroughFontDirsEnv(t *testing.T) {
	dir := t.TempDir()
	if err := installFonts(&bytes.Buffer{}, dir, false); err != nil {
		t.Fatal(err)
	}
	t.Setenv("JSON2PPTX_FONT_DIRS", dir)
	found := false
	for _, p := range fontSearchDirs() {
		if p == dir {
			found = true
		}
	}
	if !found {
		t.Fatalf("fontSearchDirs() = %v lacks %s", fontSearchDirs(), dir)
	}
}
