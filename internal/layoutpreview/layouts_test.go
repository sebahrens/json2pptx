package layoutpreview

import (
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
)

// A designer template names its placeholders "Content Placeholder 2" and the
// like. The preview sample must address the ids the generator resolves
// against (title / body), not the raw names (go-slide-creator-oll2b).
func TestParseLayoutsGivesPortablePlaceholderIDs(t *testing.T) {
	reader, err := template.OpenTemplate("../template/testdata/standard.pptx")
	if err != nil {
		t.Skipf("fixture unavailable: %v", err)
	}
	defer func() { _ = reader.Close() }()
	raw, err := template.ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	rawNamed := false
	for _, l := range raw {
		for _, ph := range l.Placeholders {
			if strings.Contains(ph.ID, "Placeholder") {
				rawNamed = true
			}
		}
	}
	if !rawNamed {
		t.Fatal("fixture no longer carries raw designer placeholder names; pick another")
	}
	layouts, err := ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range layouts {
		for _, it := range SampleContent(l) {
			if strings.Contains(it.PlaceholderID, "Placeholder") {
				t.Errorf("layout %s: sample addresses raw name %q", l.ID, it.PlaceholderID)
			}
		}
	}
}
