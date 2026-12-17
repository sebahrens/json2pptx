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

// Private theme definitions must get the same native layout pair as the
// bundled themes, without shipping customer assets in the repository.
func TestCustomThemeNativeContentLayouts(t *testing.T) {
	def := templates[0]
	def.Name = "custom-brand"
	def.Accent1 = "A35D12"
	path := filepath.Join(t.TempDir(), def.Name+".pptx")
	if err := generateTemplate(def, path); err != nil {
		t.Fatal(err)
	}
	parts, _, err := readZipParts(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		layout, name string
		bodies       int
	}{
		{"slideLayout3", "Two Content", 2}, {"slideLayout7", "Blank + Title", 0},
	} {
		t.Run(tc.layout, func(t *testing.T) {
			xml := parts["ppt/slideLayouts/"+tc.layout+".xml"]
			if !bytes.Contains(xml, []byte(`name="`+tc.name+`"`)) || bytes.Count(xml, []byte(`<p:ph type="title"`)) != 1 || bytes.Count(xml, []byte(`<p:ph type="body"`)) != tc.bodies {
				t.Fatalf("missing native %s placeholders", tc.name)
			}
			if !bytes.Contains(parts["ppt/slideLayouts/_rels/"+tc.layout+".xml.rels"], []byte("slideMaster1.xml")) || !bytes.Contains(parts["ppt/slideMasters/_rels/slideMaster1.xml.rels"], []byte(tc.layout+".xml")) || !bytes.Contains(parts["ppt/theme/theme1.xml"], []byte(def.Accent1)) {
				t.Fatal("layout is not linked to branded master and theme")
			}
		})
	}
}
