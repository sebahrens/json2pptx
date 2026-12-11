package pptx

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// createTestZIP creates a minimal test ZIP archive in memory.
func createTestZIP(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("failed to create zip entry %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("failed to write zip entry %s: %v", name, err)
		}
	}

	if err := zw.Close(); err != nil {
		t.Fatalf("failed to close zip: %v", err)
	}

	return buf.Bytes()
}

func TestOpenFromBytes(t *testing.T) {
	testFiles := map[string]string{
		"[Content_Types].xml":   `<?xml version="1.0"?><Types/>`,
		"ppt/slides/slide1.xml": "<p:sld/>",
	}
	zipData := createTestZIP(t, testFiles)

	pkg, err := OpenFromBytes(zipData)
	if err != nil {
		t.Fatalf("OpenFromBytes failed: %v", err)
	}

	// Verify entries are accessible
	entries := pkg.Entries()
	if len(entries) != 2 {
		t.Errorf("expected 2 entries, got %d", len(entries))
	}

	// Verify content can be read
	content, err := pkg.ReadEntry("[Content_Types].xml")
	if err != nil {
		t.Fatalf("ReadEntry failed: %v", err)
	}
	if string(content) != testFiles["[Content_Types].xml"] {
		t.Errorf("content mismatch: got %q", string(content))
	}
}

func TestOpen_InvalidZIP(t *testing.T) {
	invalidData := []byte("not a zip file")
	r := bytes.NewReader(invalidData)

	_, err := Open(r, int64(len(invalidData)))
	if err == nil {
		t.Fatal("expected error for invalid ZIP")
	}
}

func TestPackage_Entries(t *testing.T) {
	testFiles := map[string]string{
		"b.xml": "<b/>",
		"a.xml": "<a/>",
		"c.xml": "<c/>",
	}
	zipData := createTestZIP(t, testFiles)

	pkg, err := OpenFromBytes(zipData)
	if err != nil {
		t.Fatalf("OpenFromBytes failed: %v", err)
	}

	entries := pkg.Entries()

	// Entries should be sorted alphabetically
	expected := []string{"a.xml", "b.xml", "c.xml"}
	if len(entries) != len(expected) {
		t.Fatalf("expected %d entries, got %d", len(expected), len(entries))
	}

	for i, name := range expected {
		if entries[i] != name {
			t.Errorf("entry %d: expected %q, got %q", i, name, entries[i])
		}
	}
}

func TestPackage_HasEntry(t *testing.T) {
	testFiles := map[string]string{
		"exists.xml": "<data/>",
	}
	zipData := createTestZIP(t, testFiles)

	pkg, err := OpenFromBytes(zipData)
	if err != nil {
		t.Fatalf("OpenFromBytes failed: %v", err)
	}

	if !pkg.HasEntry("exists.xml") {
		t.Error("expected HasEntry to return true for existing entry")
	}

	if pkg.HasEntry("notexists.xml") {
		t.Error("expected HasEntry to return false for non-existing entry")
	}
}

func TestPackage_ReadEntry_NotFound(t *testing.T) {
	testFiles := map[string]string{
		"exists.xml": "<data/>",
	}
	zipData := createTestZIP(t, testFiles)

	pkg, err := OpenFromBytes(zipData)
	if err != nil {
		t.Fatalf("OpenFromBytes failed: %v", err)
	}

	_, err = pkg.ReadEntry("notexists.xml")
	if err == nil {
		t.Fatal("expected error for non-existing entry")
	}
}

func TestOpenFile(t *testing.T) {
	// Create a temp file with test ZIP
	testFiles := map[string]string{
		"test.xml": "<test/>",
	}
	zipData := createTestZIP(t, testFiles)

	tmpDir := t.TempDir()
	tmpFile := filepath.Join(tmpDir, "test.pptx")
	if err := os.WriteFile(tmpFile, zipData, 0644); err != nil {
		t.Fatalf("failed to write temp file: %v", err)
	}

	pkg, closer, err := OpenFile(tmpFile)
	if err != nil {
		t.Fatalf("OpenFile failed: %v", err)
	}
	defer func() { _ = closer.Close() }()

	if !pkg.HasEntry("test.xml") {
		t.Error("expected entry test.xml")
	}

	content, err := pkg.ReadEntry("test.xml")
	if err != nil {
		t.Fatalf("ReadEntry failed: %v", err)
	}
	if string(content) != "<test/>" {
		t.Errorf("unexpected content: %q", string(content))
	}
}

func TestOpenFile_NotFound(t *testing.T) {
	_, _, err := OpenFile("/nonexistent/path/file.pptx")
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
}
