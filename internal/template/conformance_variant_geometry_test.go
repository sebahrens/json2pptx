package template

import (
	"fmt"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// TestTitleGeometryHonoursDeclaredVariantsAndSelection pins
// go-slide-creator-qqi2b: a layout declared variant_of, or selection
// explicit-only / never, is not measured against the reference title box.
func TestTitleGeometryHonoursDeclaredVariantsAndSelection(t *testing.T) {
	r, err := OpenTemplate(analyzerFixture(t, `{"version":"1.0"}`, false))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = r.Close() }()
	box := func(x, y, w, h int64) types.BoundingBox { return types.BoundingBox{X: x, Y: y, Width: w, Height: h} }
	mk := func(id string, ct types.CanonicalLayoutType, title types.BoundingBox) types.LayoutMetadata {
		return types.LayoutMetadata{ID: id, Name: id, CanonicalType: ct, Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: title},
		}}
	}
	ref := box(838200, 365125, 10515600, 1325563)
	off := box(3000000, 2000000, 6000000, 900000)
	layouts := []types.LayoutMetadata{
		mk("slideLayout2", types.CanonicalLayoutOneContent, ref),
		mk("slideLayout5", types.CanonicalLayoutTwoContent, off),
	}
	if got := checkContentTitleGeometry(layouts); got[0].Status != ConformanceStatusWarn {
		t.Fatalf("setup: a drifted title must warn, got %+v", got)
	}

	for name, hint := range map[string]string{
		"variant_of":    `"variant_of":"slideLayout2"`,
		"explicit-only": `"selection":"explicit-only"`,
		"never":         `"selection":"never"`,
	} {
		meta := fmt.Sprintf(`{"version":"1.0","layout_hints":{"slideLayout2":{"family":"f"},"slideLayout5":{"family":"f",%s}}}`, hint)
		r2, err := OpenTemplate(analyzerFixture(t, meta, false))
		if err != nil {
			t.Fatal(err)
		}
		catalog := withoutUnselectedLayouts(r2, withoutDeclaredVariants(r2, layouts))
		got := checkContentTitleGeometry(catalog)
		if len(got) != 1 || got[0].Status != ConformanceStatusPass {
			t.Errorf("%s: want PASS, got %+v", name, got)
		}
		_ = r2.Close()
	}
}
