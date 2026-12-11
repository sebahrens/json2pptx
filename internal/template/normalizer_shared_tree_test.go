package template

import "testing"

// normalizeParsedLayout must leave the (shared) parsed tree untouched while
// still reporting the renames and type injections.
func TestNormalizeParsedLayout_DoesNotMutateSharedTree(t *testing.T) {
	idx := 1
	layout := slideLayoutXML{}
	layout.CommonSlideData.ShapeTree.Shapes = []shapeXML{{
		NonVisualProperties: nonVisualPropertiesXML{
			ConnectionNonVisual: connectionNonVisualXML{Name: "Content Placeholder 2"},
			Placeholder:         &placeholderXML{Index: &idx},
		},
	}}

	res := normalizeParsedLayout(&layout)
	if !res.HasChanges() || len(res.Renames) != 1 || len(res.TypeFixes) != 1 {
		t.Fatalf("expected one rename and one type fix, got %+v", res)
	}
	sh := layout.CommonSlideData.ShapeTree.Shapes[0]
	if got := sh.NonVisualProperties.ConnectionNonVisual.Name; got != "Content Placeholder 2" {
		t.Errorf("shared tree name mutated to %q", got)
	}
	if got := sh.NonVisualProperties.Placeholder.Type; got != "" {
		t.Errorf("shared tree placeholder type mutated to %q", got)
	}
}
