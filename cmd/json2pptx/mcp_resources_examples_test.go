package main

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"

	"github.com/sebahrens/json2pptx/svggen/safeyaml"
)

// The worked example decks (go-slide-creator-hmjpp) are what get_started points
// at: they must be served, their sheets must stay small, and the decks must keep
// the shape they teach (7-9 slides, at most one plain list, kinds varied).
func TestWorkedExamplesServedAndShaped(t *testing.T) {
	for _, ex := range workedExamples {
		t.Run(ex.name, func(t *testing.T) {
			ctx := context.Background()
			spec, err := serveExample(ctx, ex.name)
			if err != nil {
				t.Fatal(err)
			}
			text, ok := spec.(mcp.TextResourceContents)
			if !ok || !strings.Contains(text.Text, "slides:") {
				t.Fatalf("spec resource is %T without a slides block", spec)
			}
			var doc struct {
				Slides []map[string]any `yaml:"slides"`
			}
			if err := safeyaml.Unmarshal([]byte(text.Text), &doc); err != nil {
				t.Fatal(err)
			}
			if n := len(doc.Slides); n < 7 || n > 9 {
				t.Errorf("%d slides, want 7-9", n)
			}
			kinds, plain := map[any]bool{}, 0
			for _, s := range doc.Slides {
				kinds[s["kind"]] = true
				if s["kind"] == "plain_list" {
					plain++
				}
			}
			if plain > 1 {
				t.Errorf("%d plain_list slides, want at most 1", plain)
			}
			if len(kinds) < 5 {
				t.Errorf("only %d distinct kinds, want at least 5", len(kinds))
			}

			sheet, err := os.ReadFile(filepath.Join("..", "..", ex.sheet))
			if err != nil {
				t.Fatal(err)
			}
			if len(sheet) > 60*1000 {
				t.Errorf("sheet is %d bytes, want under 60 KB", len(sheet))
			}
			blob, err := serveExampleSheet(ctx, ex.name)
			if err != nil {
				t.Fatal(err)
			}
			b, ok := blob.(mcp.BlobResourceContents)
			if !ok {
				t.Fatalf("sheet resource is %T", blob)
			}
			if got, _ := base64.StdEncoding.DecodeString(b.Blob); len(got) != len(sheet) {
				t.Errorf("served sheet is %d bytes, file is %d", len(got), len(sheet))
			}
		})
	}
}
