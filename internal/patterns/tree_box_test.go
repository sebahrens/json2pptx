package patterns

import (
	"encoding/json"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// go-slide-creator-mvziq: tree boxes carry the standard side inset, follow
// their text in height and paint the root in the template's primary fill.
func TestTreeBoxesInsetHeightAndPrimaryFill(t *testing.T) {
	// White text fails on this accent1, so the primary fill is accent2.
	ctx := ExpandContext{SlideWidth: 12192000, SlideHeight: 6858000, Theme: types.ThemeInfo{BodyFont: "Calibri", Colors: []types.ThemeColor{
		{Name: "dk1", RGB: "#000000"}, {Name: "lt1", RGB: "#FFFFFF"}, {Name: "accent1", RGB: "#FFCC66"}, {Name: "accent2", RGB: "#1F3A5F"},
	}}}
	for _, name := range []string{"issue-tree", "decision-tree"} {
		p, _ := Default().Get(name)
		values := p.(interface{ NewValues() any }).NewValues()
		data, _ := json.Marshal(map[string]any{"nodes": []any{
			map[string]any{"id": "root", "label": "What drives the gap?"},
			map[string]any{"id": "a", "parent": "root", "label": "Demand"},
			map[string]any{"id": "b", "parent": "root", "label": "Delivery"},
		}})
		if err := json.Unmarshal(data, values); err != nil {
			t.Fatal(err)
		}
		grid, err := p.Expand(ctx, values, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		w, h := contentAreaPt(ctx)
		boxes, roots := 0, 0
		for _, layer := range grid.Rows[0].Cells[0].Layers {
			if len(layer.Shape.Text) == 0 {
				continue
			}
			var text textBox
			if err := json.Unmarshal(layer.Shape.Text, &text); err != nil {
				t.Fatal(err)
			}
			boxes++
			if text.InsetLeft == nil || *text.InsetLeft < defaultShapeInsetLRPt || *text.InsetRight < defaultShapeInsetLRPt {
				t.Errorf("%s: box %q has no standard side inset", name, text.Paragraphs[0].Content)
			}
			// Boxes follow their text: the tallest text of the tree (the
			// root's own, here) plus the box padding.
			need := shapeTextHeightPt("Calibri", layer.Shape.Text, layer.Frame.W*w-2*treeSideInsetPt) + 2*treeInsetPt
			if got := layer.Frame.H * h; got > max(need, treeMinBoxPt)+treeSparseBoxPadPt+1 {
				t.Errorf("%s: box %q is %.0fpt tall for %.0fpt of text", name, text.Paragraphs[0].Content, got, need)
			}
			if string(layer.Shape.Fill) == `"accent2"` {
				roots++
			}
		}
		if boxes != 3 || roots != 1 {
			t.Errorf("%s: %d boxes, %d in the primary fill; want 3 and 1", name, boxes, roots)
		}
	}
}
