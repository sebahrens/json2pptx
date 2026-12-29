package generator

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
	"github.com/sebahrens/json2pptx/internal/utils"
)

// writeUTF16Template copies a shipped template with every XML and .rels part
// re-encoded as UTF-16 with a byte order mark.
func writeUTF16Template(t *testing.T, order binary.AppendByteOrder, ext string) string {
	t.Helper()
	zr, err := zip.OpenReader(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	path := filepath.Join(t.TempDir(), "utf16"+ext)
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	zw := zip.NewWriter(out)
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
		if utils.IsXMLPartName(f.Name) {
			s := strings.Replace(string(data), `encoding="UTF-8"`, `encoding="UTF-16"`, 1)
			if ext == ".potx" {
				s = strings.Replace(s, "presentationml.presentation.main+xml", "presentationml.template.main+xml", 1)
			}
			data = order.AppendUint16(nil, 0xFEFF)
			for _, u := range utf16.Encode([]rune(s)) {
				data = order.AppendUint16(data, u)
			}
		}
		w, err := zw.Create(f.Name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGenerate_UTF16Template(t *testing.T) {
	for name, tc := range map[string]struct {
		order binary.AppendByteOrder
		ext   string
	}{"le pptx": {binary.LittleEndian, ".pptx"}, "be potx": {binary.BigEndian, ".potx"}} {
		t.Run(name, func(t *testing.T) {
			path := writeUTF16Template(t, tc.order, tc.ext)

			reader, err := template.OpenTemplate(path)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = reader.Close() }()
			layouts, err := template.ParseLayouts(reader)
			if err != nil || len(layouts) == 0 {
				t.Fatalf("ParseLayouts: %d layouts, %v", len(layouts), err)
			}
			if theme := template.ParseTheme(reader); theme.Name == "Default" {
				t.Error("theme fell back to the default")
			}

			out := filepath.Join(t.TempDir(), "deck.pptx")
			if _, err := Generate(context.Background(), GenerationRequest{
				TemplatePath: path,
				OutputPath:   out,
				Slides: []SlideSpec{{
					LayoutID: "slideLayout2",
					Content:  []ContentItem{{PlaceholderID: "title", Type: ContentText, Value: "UTF-16 template"}},
				}},
				ThemeOverride: &types.ThemeOverride{Colors: map[string]string{"accent1": "#112233"}},
			}); err != nil {
				t.Fatal(err)
			}
			deck, err := zip.OpenReader(out)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = deck.Close() }()
			for _, f := range deck.File {
				rc, err := f.Open()
				if err != nil {
					t.Fatal(err)
				}
				data, err := io.ReadAll(rc)
				_ = rc.Close()
				if err != nil {
					t.Fatal(err)
				}
				if utils.IsXMLPartName(f.Name) && utils.HasUTF16BOM(data) {
					t.Errorf("%s is UTF-16 in the output", f.Name)
				}
				if f.Name == "[Content_Types].xml" && bytes.Contains(data, []byte("template.main+xml")) {
					t.Error("output declares a template main part")
				}
			}
		})
	}
}

func TestOpenTemplate_CompoundFileNamesEncryption(t *testing.T) {
	path := filepath.Join(t.TempDir(), "locked.pptx")
	if err := os.WriteFile(path, append([]byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}, make([]byte, 504)...), 0o600); err != nil {
		t.Fatal(err)
	}
	_, readerErr := template.OpenTemplate(path)
	_, genErr := openTemplateZip(path)
	for _, err := range []error{readerErr, genErr} {
		if !errors.Is(err, utils.ErrCompoundFile) || !strings.Contains(err.Error(), "password") {
			t.Errorf("got %v", err)
		}
	}
}
