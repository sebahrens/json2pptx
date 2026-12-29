package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// roundedTemplate is a copy of midnight-blue whose theme draws new shapes as
// rounded rectangles, or, with layoutShape, whose master carries rounded boxes.
func roundedTemplate(t *testing.T) string {
	t.Helper()
	src, err := zip.OpenReader(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	const box = `<p:sp><p:nvSpPr><p:cNvPr id="90%" name="Card"/><p:cNvSpPr/><p:nvPr userDrawn="1"/></p:nvSpPr><p:spPr><a:xfrm><a:off x="0" y="6700000"/><a:ext cx="1000000" cy="400000"/></a:xfrm><a:prstGeom prst="roundRect"><a:avLst/></a:prstGeom><a:solidFill><a:schemeClr val="accent1"/></a:solidFill></p:spPr></p:sp>`
	for _, f := range src.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if f.Name == "ppt/slideMasters/slideMaster1.xml" {
			boxes := ""
			for _, id := range []string{"1", "2", "3", "4", "5", "6", "7", "8"} {
				boxes += strings.Replace(box, "%", id, 1)
			}
			data = bytes.Replace(data, []byte("</p:spTree>"), []byte(boxes+"</p:spTree>"), 1)
		}
		out, err := w.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "rounded.pptx"), buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestCornerStyleShippedTemplatesAreSharp(t *testing.T) {
	for _, name := range []string{"atlas-multimaster", "harbor-artwork", "midnight-blue", "studio-rail", "warm-coral"} {
		reader, err := template.OpenTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
		if err != nil {
			t.Fatal(err)
		}
		if got := template.ParseTheme(reader).Corners; got.Rounded {
			t.Errorf("%s: corners = %+v, want sharp", name, got)
		}
		_ = reader.Close()
	}
}

func TestCornerStyleGeneratedBoxesFollowTheTemplate(t *testing.T) {
	const deck = `{"template":%q,"slides":[
	 {"slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Expanded pattern"}],
	  "shape_grid":{"source":"pattern:card-grid","columns":2,"rows":[{"cells":[{"shape":{"geometry":"rect","fill":"accent1","text":"A"}},{"shape":{"geometry":"roundRect","fill":"accent2","text":"B"}}]}]}},
	 {"slide_type":"content","content":[{"placeholder_id":"title","type":"text","text_value":"Authored"}],
	  "shape_grid":{"columns":2,"rows":[{"cells":[{"shape":{"geometry":"roundRect","fill":"accent1","text":"A"}},{"shape":{"geometry":"rect","fill":"accent2","text":"B"}}]}]}}]}`
	roundedDir := roundedTemplate(t)
	for _, tc := range []struct {
		template, dir string
		rounded       bool
	}{
		{"midnight-blue", filepath.Join("..", "..", "templates"), false},
		{"rounded", roundedDir, true},
	} {
		t.Run(tc.template, func(t *testing.T) {
			slides := generateCornerDeck(t, strings.Replace(deck, "%q", `"`+tc.template+`"`, 1), tc.dir)
			pattern, authored := slides[0], slides[1]
			if got := strings.Contains(pattern, `prst="roundRect"`) || strings.Contains(pattern, `prst="round2SameRect"`); got != tc.rounded {
				t.Errorf("pattern slide rounded = %v, want %v", got, tc.rounded)
			}
			// Authored geometry stays: the author's roundRect and rect.
			if !strings.Contains(authored, `prst="roundRect"`) || !strings.Contains(authored, `prst="rect"`) {
				t.Error("authored geometry was changed")
			}
			if got := !strings.Contains(authored, `fmla="val 0"`); got != tc.rounded {
				t.Errorf("authored roundRect takes the template radius = %v, want %v", got, tc.rounded)
			}
		})
	}
}

// generateCornerDeck generates the deck and returns its slides' XML.
func generateCornerDeck(t *testing.T, deck, templatesDir string) []string {
	t.Helper()
	dir := t.TempDir()
	input := filepath.Join(dir, "in.json")
	if err := os.WriteFile(input, []byte(deck), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "result.json")
	if _, err := runJSONModeDeck(jsonModeRun{JSONPath: input, JSONOutputPath: out, TemplatesDir: templatesDir, OutputDir: dir, StrictFit: "off", OutputValidation: "off"}); err != nil {
		t.Fatalf("generate: %v", err)
	}
	decks, _ := filepath.Glob(filepath.Join(dir, "*.pptx"))
	if len(decks) != 1 {
		t.Fatalf("decks written: %v", decks)
	}
	r, err := zip.OpenReader(decks[0])
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	slides := make([]string, 2)
	for _, f := range r.File {
		for i := range slides {
			if f.Name != fmt.Sprintf("ppt/slides/slide%d.xml", i+1) {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			data, err := io.ReadAll(rc)
			_ = rc.Close()
			if err != nil {
				t.Fatal(err)
			}
			slides[i] = string(data)
		}
	}
	return slides
}
