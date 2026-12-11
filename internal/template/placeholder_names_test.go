package template

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Authoring tools name every duplicated content placeholder identically
// ("Content Placeholder 9"); PlaceholderShapeNames must still return one
// authored name per placeholder, in ParseLayouts order (go-slide-creator-tl3nq).
func TestPlaceholderShapeNamesKeepsDuplicateAuthoredNames(t *testing.T) {
	base, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	data := rewriteZipEntry(t, base, "ppt/slideLayouts/slideLayout2.xml", func(s string) string {
		s = strings.Replace(s, `name="body"`, `name="Content Placeholder 9"`, 1)
		var extra strings.Builder
		for i := 2; i <= 6; i++ {
			fmt.Fprintf(&extra, `<p:sp><p:nvSpPr><p:cNvPr id="%d" name="Content Placeholder 9"/><p:cNvSpPr><a:spLocks noGrp="1"/></p:cNvSpPr><p:nvPr><p:ph idx="%d"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/><a:lstStyle/><a:p><a:endParaRPr lang="en-US"/></a:p></p:txBody></p:sp>`, 10+i, i)
		}
		return strings.Replace(s, `</p:spTree>`, extra.String()+`</p:spTree>`, 1)
	})
	path := filepath.Join(t.TempDir(), "dup.pptx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	r, err := OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	layouts, err := ParseLayouts(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range layouts {
		if l.ID != "slideLayout2" {
			continue
		}
		names := PlaceholderShapeNames(r, l.ID)
		if len(l.Placeholders) != 7 || len(names) != 7 {
			t.Fatalf("want 7 placeholders and 7 names, got %d and %d", len(l.Placeholders), len(names))
		}
		for _, n := range names[1:] {
			if n != "Content Placeholder 9" {
				t.Fatalf("authored name lost: %v", names)
			}
		}
		return
	}
	t.Fatal("slideLayout2 not found")
}
