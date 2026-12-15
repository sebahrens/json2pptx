package examine

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

var portableNameRe = regexp.MustCompile(`(<p:cNvPr id="\d+" name=")(title|subtitle|body|body_2|image|chart|table)(")`)

// rawNamedTemplate copies a shipped template with every placeholder renamed the
// way a designer's PowerPoint file names them ("Picture Placeholder 2").
func rawNamedTemplate(t *testing.T) string {
	t.Helper()
	zr, err := zip.OpenReader("../../templates/studio-rail.pptx")
	if err != nil {
		t.Skipf("template not available: %v", err)
	}
	defer func() { _ = zr.Close() }()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	n := 1
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(f.Name, "ppt/slideLayouts/slideLayout") && strings.HasSuffix(f.Name, ".xml") {
			labels := map[string]string{"title": "Title Placeholder", "subtitle": "Subtitle Placeholder", "body": "Text Placeholder",
				"body_2": "Text Placeholder", "image": "Picture Placeholder", "chart": "Chart Placeholder", "table": "Table Placeholder"}
			data = portableNameRe.ReplaceAllFunc(data, func(m []byte) []byte {
				sub := portableNameRe.FindSubmatch(m)
				n++
				return []byte(string(sub[1]) + labels[string(sub[2])] + " " + string(rune('0'+n%10)) + string(sub[3]))
			})
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if n == 1 {
		t.Fatal("the fixture renamed no placeholder: the test would pass without the fix")
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "raw-named.pptx")
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// examine_template lists the placeholder ids a slide may use, not the OOXML
// shape names, and each layout carries a content example addressed by them
// (go-slide-creator-b8a68).
func TestExaminePlaceholderIDsAreTheOnesGenerationAccepts(t *testing.T) {
	path := rawNamedTemplate(t)
	reader, err := template.OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	report, err := Examine(reader, Options{TemplatePath: path})
	if err != nil {
		t.Fatal(err)
	}
	sawImage := false
	for _, l := range report.Layouts {
		seen := map[string]bool{}
		for _, ph := range l.Placeholders {
			// Date, footer and slide-number placeholders (type "other") have no
			// portable id, so they legitimately keep their OOXML names.
			if ph.Type != "other" && strings.Contains(ph.ID, "Placeholder") {
				t.Errorf("layout %s lists the OOXML name %q, not the portable id", l.ID, ph.ID)
			}
			if ph.Type == "image" && ph.ID == "image" {
				sawImage = true
			}
			if ph.Type != "other" && seen[ph.ID] {
				t.Errorf("layout %s lists id %q twice", l.ID, ph.ID)
			}
			seen[ph.ID] = true
		}
		for _, item := range l.ContentExample {
			id, _ := item["placeholder_id"].(string)
			if !seen[id] {
				t.Errorf("layout %s content example addresses %q, which the layout does not list", l.ID, id)
			}
			if item["type"] == nil {
				t.Errorf("layout %s content example item %v has no type", l.ID, item)
			}
		}
	}
	if !sawImage {
		t.Fatal("no layout lists the portable id \"image\"")
	}
}
