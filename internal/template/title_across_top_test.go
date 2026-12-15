package template_test

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/layout"
	"github.com/sebahrens/json2pptx/internal/template"
)

// layout.TitleAcrossTop mirrors template.LayoutTitleEdge (the layout package
// cannot import template); the two must agree on every shipped layout.
func TestTitleAcrossTopMatchesLayoutTitleEdge(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "templates", "*.pptx"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no templates: %v", err)
	}
	for _, path := range paths {
		r, err := template.OpenTemplate(path)
		if err != nil {
			t.Fatal(err)
		}
		p, err := template.BuildProfile(r)
		_ = r.Close()
		if err != nil {
			t.Fatal(err)
		}
		for i := range p.Layouts {
			l := &p.Layouts[i]
			_, edge, ok := template.LayoutTitle(l, 12192000, 6858000)
			want := !ok || edge == template.TitleEdgeTop
			if got := layout.TitleAcrossTop(*l); got != want {
				t.Errorf("%s %s (%s): TitleAcrossTop=%v, LayoutTitleEdge says %v", filepath.Base(path), l.ID, l.Name, got, want)
			}
		}
	}
}
