package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/templates"
)

// TestIsShippedTemplateFile pins what gives a shipped template the higher
// SEMANTIC_LAYOUT_BREADTH_NARROW floor: a file is shipped only when it equals the
// embedded template of its name byte for byte.
func TestIsShippedTemplateFile(t *testing.T) {
	data, err := fs.ReadFile(templates.Embedded, "midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	if !isShippedTemplateFile(write("midnight-blue.pptx", data)) {
		t.Error("the embedded template's own bytes under its own name are not seen as shipped")
	}
	if isShippedTemplateFile(write("house-style.pptx", data)) {
		t.Error("a file under a name no shipped template has is seen as shipped")
	}
	edited := append(append([]byte{}, data...), 0)
	if isShippedTemplateFile(write("midnight-blue.pptx", edited)) {
		t.Error("an edited file under a shipped name is seen as shipped")
	}
	if isShippedTemplateFile(filepath.Join(dir, "absent.pptx")) {
		t.Error("a missing file is seen as shipped")
	}
}
