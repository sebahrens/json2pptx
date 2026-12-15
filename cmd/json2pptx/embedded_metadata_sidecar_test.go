package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A shipped template without a sidecar extracts alone. No built-in template
// ships a metadata sidecar now, so the extraction path with one is untested here.
func TestEmbeddedTemplateWithoutSidecarExtractsAlone(t *testing.T) {
	withClearedTemplateEnv(t)
	path, cleanup, err := resolveTemplatePath("midnight-blue", filepath.Join(t.TempDir(), "no-such-dir"))
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(entries) != 1 {
		t.Fatalf("extraction dir holds %d entries (err %v), want only the template", len(entries), err)
	}
}
