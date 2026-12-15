package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A run refused after an earlier attempt of the same run committed a deck
// leaves no deck behind, and keeps a deck that was there before the run
// (go-slide-creator-4ip3c).
func TestOutputGuardLeavesNoDeckOnRefusal(t *testing.T) {
	dir := t.TempDir()
	fresh := filepath.Join(dir, "fresh.pptx")
	g := newOutputGuard(fresh)
	if err := os.WriteFile(fresh, []byte("attempt one"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.written = true
	g.restore()
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Errorf("refused run left %s behind (stat err %v)", fresh, err)
	}

	kept := filepath.Join(dir, "kept.pptx")
	if err := os.WriteFile(kept, []byte("earlier deck"), 0o600); err != nil {
		t.Fatal(err)
	}
	g = newOutputGuard(kept)
	if !g.existed {
		t.Fatal("guard missed the existing deck")
	}
	if err := os.WriteFile(kept, []byte("attempt one"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.written = true
	g.restore()
	if got, _ := os.ReadFile(kept); string(got) != "earlier deck" {
		t.Errorf("refused run did not restore the earlier deck: %q", got)
	}
}

// A run that never committed a deck must not touch the destination.
func TestOutputGuardUntouchedWhenNothingWritten(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.pptx")
	if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	g := newOutputGuard(p)
	_ = os.Remove(p)
	g.restore()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Error("guard restored a file although this run wrote nothing")
	}
}
