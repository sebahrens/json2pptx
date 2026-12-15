package template_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/testutil"
	"github.com/sebahrens/json2pptx/internal/types"
)

// A Section Divider that carries a section-number placeholder (typed body in
// the layout XML) is still a divider, never a content layout.
func TestSectionDividerWithNumberIsNotContent(t *testing.T) {
	for _, name := range testutil.AllBuiltinTemplateNames() {
		t.Run(name, func(t *testing.T) {
			reader, err := template.OpenTemplate(filepath.Join("..", "..", "templates", name+".pptx"))
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			layouts, err := template.ParseLayouts(reader)
			if err != nil {
				t.Fatal(err)
			}
			for _, layout := range layouts {
				if layout.Name != "Section Divider" {
					continue
				}
				if !slices.Contains(layout.Tags, "section-header") || slices.Contains(layout.Tags, "content") {
					t.Fatalf("Section Divider tags = %v, want section-header without content", layout.Tags)
				}
				var title, number *types.PlaceholderInfo
				for i := range layout.Placeholders {
					ph := &layout.Placeholders[i]
					switch ph.Role {
					case types.PlaceholderRoleTitle:
						title = ph
					case types.PlaceholderRoleSectionNumber:
						number = ph
					case types.PlaceholderRoleBody:
						t.Errorf("Section Divider placeholder %q is classified as content body", ph.ID)
					}
				}
				if title == nil || number == nil {
					t.Fatalf("Section Divider needs title and section number, got %v", layout.Placeholders)
				}
				return
			}
			t.Fatal("Section Divider layout not found")
		})
	}
}
