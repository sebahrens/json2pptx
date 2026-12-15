package main

import (
	"bytes"
	"encoding/xml"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDesignerTemplatesDeterministic(t *testing.T) {
	for _, d := range designerTemplates() {
		t.Run(d.Base.Name, func(t *testing.T) {
			dir := t.TempDir()
			a, b := filepath.Join(dir, "a.pptx"), filepath.Join(dir, "b.pptx")
			if err := generateDesigner(d, a); err != nil {
				t.Fatal(err)
			}
			if err := generateDesigner(d, b); err != nil {
				t.Fatal(err)
			}
			pa, oa, err := readZipParts(a)
			if err != nil {
				t.Fatal(err)
			}
			pb, ob, err := readZipParts(b)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(oa, ",") != strings.Join(ob, ",") {
				t.Fatal("part order differs between runs")
			}
			for _, n := range oa {
				if !bytes.Equal(pa[n], pb[n]) {
					t.Errorf("part %s differs between two generations", n)
				}
			}
		})
	}
}

// The committed files are the generator's output: editing designer_defs.go
// without regenerating (go run ./cmd/mktemplate -designer -outdir templates) fails.
func TestDesignerTemplatesMatchShippedFiles(t *testing.T) {
	for _, d := range designerTemplates() {
		t.Run(d.Base.Name, func(t *testing.T) {
			fresh := filepath.Join(t.TempDir(), "fresh.pptx")
			if err := generateDesigner(d, fresh); err != nil {
				t.Fatal(err)
			}
			want, _, err := readZipParts(fresh)
			if err != nil {
				t.Fatal(err)
			}
			got, _, err := readZipParts(filepath.Join("..", "..", "templates", d.Base.Name+".pptx"))
			if err != nil {
				t.Fatal(err)
			}
			for n, w := range want {
				if !bytes.Equal(got[n], w) {
					t.Errorf("shipped %s differs from the generator in part %s; regenerate with mktemplate -designer", d.Base.Name, n)
				}
			}
			if len(got) != len(want) {
				t.Errorf("shipped part count %d, generator %d", len(got), len(want))
			}
		})
	}
}

var (
	layoutPartRe = regexp.MustCompile(`^ppt/slideLayouts/slideLayout\d+\.xml$`)
	masterPartRe = regexp.MustCompile(`^ppt/slideMasters/slideMaster\d+\.xml$`)
)

// Every part is well-formed XML and the package carries the mechanisms the
// templates exist for.
func TestDesignerTemplatesMechanisms(t *testing.T) {
	maxLayouts := 0
	for _, d := range designerTemplates() {
		t.Run(d.Base.Name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "t.pptx")
			if err := generateDesigner(d, path); err != nil {
				t.Fatal(err)
			}
			parts, _, err := readZipParts(path)
			if err != nil {
				t.Fatal(err)
			}
			var layouts, masters, pics, darkMasters int
			for name, data := range parts {
				if strings.HasSuffix(name, ".xml") || strings.HasSuffix(name, ".rels") {
					if err := xml.Unmarshal(data, new(struct{ XMLName xml.Name })); err != nil {
						t.Errorf("%s is not well-formed XML: %v", name, err)
					}
				}
				switch {
				case layoutPartRe.MatchString(name):
					layouts++
					pics += strings.Count(string(data), `type="pic"`)
				case masterPartRe.MatchString(name):
					masters++
					if strings.Contains(string(data), `tx1="lt1"`) {
						darkMasters++
					}
				}
			}
			if masters < 2 || darkMasters < 1 {
				t.Errorf("masters = %d (dark %d): want at least 2 masters with a dark one", masters, darkMasters)
			}
			if pics == 0 {
				t.Error("no picture placeholders")
			}
			if d.Base.MinorFont == "Calibri" || d.Base.MajorFont == "Calibri" {
				t.Errorf("theme font %q/%q must not be Calibri", d.Base.MajorFont, d.Base.MinorFont)
			}
			if len(d.Base.DataPalette) == 0 {
				t.Error("no data palette metadata")
			}
			if layouts > maxLayouts {
				maxLayouts = layouts
			}
		})
	}
	if maxLayouts < 40 {
		t.Errorf("largest designer template has %d layouts, want at least 40", maxLayouts)
	}
}
