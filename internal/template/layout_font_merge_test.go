package template

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// go-slide-creator-nazx1: a layout lstStyle that states only a colour must not
// discard the size and family inherited from the master.
func TestColourOnlyLstStyleKeepsInheritedFontSizeAndFamily(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	colourOnly := `<a:lstStyle><a:lvl1pPr><a:defRPr><a:solidFill><a:srgbClr val="FFFFFF"/></a:solidFill></a:defRPr></a:lvl1pPr></a:lstStyle>`
	patched := src
	for i := 1; i <= 40; i++ {
		patched = rewriteZipEntry(t, patched, fmt.Sprintf("ppt/slideLayouts/slideLayout%d.xml", i), func(s string) string {
			return strings.ReplaceAll(s, "<a:lstStyle/>", colourOnly)
		})
	}
	parse := func(data []byte) map[string][3]string {
		path := filepath.Join(t.TempDir(), "t.pptx")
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
		out := map[string][3]string{}
		for _, l := range layouts {
			for _, p := range l.Placeholders {
				out[l.ID+"/"+p.ID] = [3]string{fmt.Sprint(p.MaxChars), fmt.Sprint(p.FontSize), p.FontFamily}
			}
		}
		return out
	}
	base, got := parse(src), parse(patched)
	if len(base) == 0 {
		t.Fatal("no placeholders parsed")
	}
	for k, want := range base {
		if got[k] != want {
			t.Errorf("%s: (max_chars, size, family) = %v after a colour-only lstStyle, want %v", k, got[k], want)
		}
	}
}
