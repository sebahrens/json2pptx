package template

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A body placeholder whose layout bodyPr is noAutofit is marked so the
// preflight predicts no shrink for it (go-slide-creator-7kpcz). The shipped
// templates declare it on no layout, so a midnight-blue copy declares it on
// One Content only.
func TestParseLayoutsMarksNoAutofitBodyPlaceholders(t *testing.T) {
	matches := testutil.AllPaths()
	if len(matches) == 0 {
		t.Skip("no shipped templates")
	}
	var marked, unmarked int
	for _, path := range matches {
		reader, err := OpenTemplate(path)
		if err != nil {
			t.Fatal(err)
		}
		layouts, err := ParseLayouts(reader)
		_ = reader.Close()
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range layouts {
			for _, ph := range l.Placeholders {
				if ph.Type != types.PlaceholderBody && ph.Type != types.PlaceholderContent {
					if ph.NoAutofit {
						t.Errorf("%s %s: non-body placeholder %q marked NoAutofit", path, l.ID, ph.ID)
					}
					continue
				}
				if ph.NoAutofit {
					marked++
				} else {
					unmarked++
				}
			}
		}
	}
	if unmarked == 0 {
		t.Errorf("the shipped templates have no autofit body placeholders: marked %d, unmarked %d", marked, unmarked)
	}

	src, err := os.ReadFile("../../templates/midnight-blue.pptx")
	if err != nil {
		t.Fatal(err)
	}
	data := rewriteZipEntry(t, src, "ppt/slideLayouts/slideLayout2.xml", func(xml string) string {
		const body = `<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr/>`
		if strings.Count(xml, body) != 1 {
			t.Fatal("native One Content body changed")
		}
		return strings.Replace(xml, body, `<p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr/><p:txBody><a:bodyPr><a:noAutofit/></a:bodyPr>`, 1)
	})
	path := filepath.Join(t.TempDir(), "noautofit.pptx")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := OpenTemplate(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range layouts {
		for _, ph := range l.Placeholders {
			if ph.Type != types.PlaceholderBody {
				continue
			}
			if want := l.ID == "slideLayout2"; ph.NoAutofit != want {
				t.Errorf("%s %s: NoAutofit = %v, want %v", l.ID, ph.ID, ph.NoAutofit, want)
			}
		}
	}
}
