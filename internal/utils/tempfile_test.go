//go:build !windows

package utils

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A renamed temp file is as readable as os.Create would make it, and replacing
// an existing file keeps that file's mode (go-slide-creator-ujpmv).
func TestCreateTempBesideModes(t *testing.T) {
	old := syscall.Umask(0o022)
	defer syscall.Umask(old)
	dir := t.TempDir()

	f, err := CreateTempBeside(dir, "new.pptx", filepath.Join(dir, "new.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	st, _ := f.Stat()
	if st.Mode().Perm() != 0o644 {
		t.Errorf("fresh temp mode = %v, want 0644", st.Mode().Perm())
	}

	dest := filepath.Join(dir, "keep.pptx")
	if err := os.WriteFile(dest, nil, 0o640); err != nil {
		t.Fatal(err)
	}
	g, err := CreateTempBeside(dir, "keep.pptx", dest)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = g.Close() }()
	st, _ = g.Stat()
	if st.Mode().Perm() != 0o640 {
		t.Errorf("replacement temp mode = %v, want the destination's 0640", st.Mode().Perm())
	}
}
