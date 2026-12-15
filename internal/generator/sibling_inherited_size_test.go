package generator

import "testing"

// A body box that keeps the template's own size (no run size, the size sits in
// its list style) joins its peer when the peer was fitted smaller: the two
// columns of a comparison read at one size (go-slide-creator-lbr7u).
func TestEqualizeSiblingBodySizesPullsInheritedPeerDown(t *testing.T) {
	fitted := siblingBox("body_2", 4038600, 1200, "2000")
	kept := siblingBox("body", 4038600, 1200, "")
	kept.TextBody.Paragraphs[0].Runs[0].RunProperties = nil
	kept.TextBody.ListStyle = &listStyleXML{Inner: `<a:lvl1pPr><a:defRPr sz="2800"></a:defRPr></a:lvl1pPr>`}
	shapes := []shapeXML{kept, fitted}
	var content []ContentItem
	for _, s := range shapes {
		content = append(content, ContentItem{PlaceholderID: s.NonVisualProperties.ConnectionNonVisual.Name, Type: ContentBullets, Value: []string{"text"}})
	}
	slide := &slideXML{}
	slide.CommonSlideData.ShapeTree.Shapes = shapes
	equalizeSiblingBodySizes(slide, content, "")
	got := slide.CommonSlideData.ShapeTree.Shapes[0].TextBody.Paragraphs[0].Runs[0].RunProperties
	if got == nil || got.FontSize != "2000" {
		t.Fatalf("inherited-size peer = %+v, want 2000 like the fitted box", got)
	}
}
