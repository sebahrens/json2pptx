package template

import (
	"slices"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func scaleBox(b types.BoundingBox, f float64) types.BoundingBox {
	return types.BoundingBox{X: int64(float64(b.X) * f), Y: int64(float64(b.Y) * f), Width: int64(float64(b.Width) * f), Height: int64(float64(b.Height) * f)}
}

// scaledLayout is layout drawn on a slide scaled by f: every box scales, glyph
// size does not, so text capacity scales with the area.
func scaledLayout(l types.LayoutMetadata, f float64) types.LayoutMetadata {
	out := l
	out.SlideWidth, out.SlideHeight = int64(float64(refSlideWidth)*f), int64(float64(refSlideHeight)*f)
	out.Placeholders = slices.Clone(l.Placeholders)
	for i := range out.Placeholders {
		out.Placeholders[i].Bounds = scaleBox(out.Placeholders[i].Bounds, f)
		out.Placeholders[i].MaxChars = int(float64(out.Placeholders[i].MaxChars) * f * f)
	}
	return out
}

func box(x, y, w, h int64) types.BoundingBox {
	return types.BoundingBox{X: x, Y: y, Width: w, Height: h}
}

// TestClassifyLayout_SlideSizeInvariant: the same design on a slide of another
// size carries the same tags and canonical role (go-slide-creator-lgdqc).
func TestClassifyLayout_SlideSizeInvariant(t *testing.T) {
	ph := func(id string, typ types.PlaceholderType, idx int, b types.BoundingBox, maxChars int) types.PlaceholderInfo {
		return types.PlaceholderInfo{ID: id, Type: typ, Index: idx, Bounds: b, MaxChars: maxChars}
	}
	layouts := []types.LayoutMetadata{
		{ID: "l1", Name: "Title and Content", Placeholders: []types.PlaceholderInfo{
			ph("Title", types.PlaceholderTitle, 0, box(600000, 400000, 11000000, 900000), 80),
			ph("Body", types.PlaceholderBody, 1, box(600000, 1600000, 11000000, 4400000), 240),
		}},
		{ID: "l2", Name: "Four Content", Placeholders: []types.PlaceholderInfo{
			ph("Title", types.PlaceholderTitle, 0, box(600000, 400000, 11000000, 900000), 80),
			ph("B1", types.PlaceholderBody, 1, box(600000, 1600000, 2600000, 4400000), 120),
			ph("B2", types.PlaceholderBody, 2, box(3400000, 1600000, 2600000, 4400000), 120),
			ph("B3", types.PlaceholderBody, 3, box(6200000, 1600000, 2600000, 4400000), 120),
			ph("B4", types.PlaceholderBody, 4, box(9000000, 1600000, 2600000, 4400000), 120),
		}},
		{ID: "l3", Name: "Picture and Text", Placeholders: []types.PlaceholderInfo{
			ph("Title", types.PlaceholderTitle, 0, box(6600000, 400000, 5000000, 900000), 60),
			ph("Body", types.PlaceholderBody, 1, box(6600000, 1600000, 5000000, 4400000), 200),
			ph("Pic", types.PlaceholderImage, 2, box(0, 0, 6000000, 6858000), 0),
		}},
		{ID: "l4", Name: "Quote", Placeholders: []types.PlaceholderInfo{
			ph("Title", types.PlaceholderTitle, 0, box(900000, 4300000, 10000000, 1200000), 60),
			ph("Body", types.PlaceholderBody, 1, box(900000, 1200000, 10000000, 2800000), 200),
		}},
	}
	for _, l := range layouts {
		base := l
		ClassifyLayout(&base)
		baseRole, baseSig, _ := ClassifyCanonicalRole(&base)
		for _, f := range []float64{0.75, 1.3333, 0.6137} {
			sc := scaledLayout(l, f)
			ClassifyLayout(&sc)
			role, sig, _ := ClassifyCanonicalRole(&sc)
			if !slices.Equal(base.Tags, sc.Tags) || role != baseRole || sig != baseSig {
				t.Errorf("%s at x%v: tags %v role %q sig %q; reference tags %v role %q sig %q", l.Name, f, sc.Tags, role, sig, base.Tags, baseRole, baseSig)
			}
		}
	}
}
