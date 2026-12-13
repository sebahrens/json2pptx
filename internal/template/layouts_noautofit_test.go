package template

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A body placeholder whose layout bodyPr is noAutofit is marked so the
// preflight predicts no shrink for it (go-slide-creator-7kpcz). The shipped
// templates declare it on some layouts and not on others.
func TestParseLayoutsMarksNoAutofitBodyPlaceholders(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("..", "..", "templates", "*.pptx"))
	if err != nil || len(matches) == 0 {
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
	if marked == 0 || unmarked == 0 {
		t.Errorf("the shipped templates mix noAutofit and autofit body placeholders: marked %d, unmarked %d", marked, unmarked)
	}
}
