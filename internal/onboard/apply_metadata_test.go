package onboard

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

func TestApplyRejectsNullMetadata(t *testing.T) {
	for _, tc := range []struct{ name, raw string }{
		{"null", "null"},
		{"whitespace", " \nnull\t"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := filepath.Join(t.TempDir(), "design.pptx")
			sidecar := filepath.Join(filepath.Dir(src), "design.metadata.json")
			if err := os.WriteFile(sidecar, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			var archive bytes.Buffer
			zw := zip.NewWriter(&archive)
			if err := writeZipFile(zw, template.MetadataFilePath, []byte(tc.raw)); err != nil {
				t.Fatal(err)
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(src, archive.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := WriteMetadataSidecar(src, sidecar, nil); err == nil || !strings.Contains(err.Error(), "JSON object") {
				t.Errorf("sidecar error = %v, want JSON object", err)
			}
			if err := EmbedHints(src, src, nil); err == nil || !strings.Contains(err.Error(), "JSON object") {
				t.Errorf("embedded error = %v, want JSON object", err)
			}
			if got, err := os.ReadFile(sidecar); err != nil || string(got) != tc.raw {
				t.Errorf("sidecar changed: %q, %v", got, err)
			}
			if got, err := os.ReadFile(src); err != nil || !bytes.Equal(got, archive.Bytes()) {
				t.Errorf("embedded template changed: %v", err)
			}
		})
	}
}
