package main

import (
	"bytes"
	"path/filepath"
	"testing"
)

func TestRegeneratedClosingPreservesReviewedNativeGeometry(t *testing.T) {
	for _, def := range templates {
		t.Run(def.Name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), def.Name+".pptx")
			if err := generateTemplate(def, path); err != nil {
				t.Fatal(err)
			}
			fresh, _, err := readZipParts(path)
			if err != nil {
				t.Fatal(err)
			}
			current, _, err := readZipParts(filepath.Join("..", "..", "templates", def.Name+".pptx"))
			if err != nil {
				t.Fatal(err)
			}
			for _, part := range []string{"ppt/slideLayouts/slideLayout1.xml", "ppt/slideLayouts/slideLayout5.xml"} {
				if !bytes.Equal(current[part], fresh[part]) {
					t.Fatalf("regeneration changes reviewed title/closing part %s", part)
				}
			}
		})
	}
}
