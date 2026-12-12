package gridgeom

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/template"
	"github.com/sebahrens/json2pptx/internal/types"
)

// The template's own body size reaches the content zone: from the slide's
// layout when it has a body placeholder, else from the reference one-content
// layout a title-only layout shares its title box with
// (go-slide-creator-jbugk).
func TestLayoutBodyPtFollowsTheTemplateBodyPlaceholder(t *testing.T) {
	ph := func(id string, typ types.PlaceholderType, size int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, FontSize: size, Bounds: types.BoundingBox{X: 400000, Y: 500000, Width: 8000000, Height: 800000}}
	}
	one := types.LayoutMetadata{ID: "slideLayout2", CanonicalType: types.CanonicalLayoutOneContent, Placeholders: []types.PlaceholderInfo{
		ph("title", types.PlaceholderTitle, 4400), ph("body", types.PlaceholderBody, 2000),
	}}
	titleOnly := types.LayoutMetadata{ID: "slideLayout7", Placeholders: []types.PlaceholderInfo{ph("title", types.PlaceholderTitle, 4400)}}
	if got := LayoutBodyPt(&one); got != 20 {
		t.Errorf("one-content layout: body = %gpt, want 20", got)
	}
	if got := LayoutBodyPt(&titleOnly); got != 0 {
		t.Errorf("title-only layout: body = %gpt, want 0 (no body placeholder)", got)
	}
	if got := LayoutBodyPt(nil); got != 0 {
		t.Errorf("nil layout: body = %gpt, want 0", got)
	}
	layouts := []types.LayoutMetadata{one, titleOnly}
	if ref := template.ChromeReferenceLayout(layouts); ref == nil || LayoutBodyPt(ref) != 20 {
		t.Errorf("reference layout body = %v, want 20pt", ref)
	}
}
