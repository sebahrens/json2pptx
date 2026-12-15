package shapegrid

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/sebahrens/json2pptx/internal/pptx"
)

func bodyPeerCell(x int64, size float64, height int64, bold bool) ResolvedCell {
	text, _ := json.Marshal(map[string]any{"content": strings.Repeat("Detailed evidence ", 4), "size": size, "bold": bold})
	return ResolvedCell{Kind: CellKindShape, Bounds: pptx.RectEmu{X: x, CX: 250 * 12700, CY: height}, ShapeSpec: &ShapeSpec{Geometry: "rect", Text: text}}
}
func TestCompactSiblingBodiesShareReadableSize(t *testing.T) {
	first, second := bodyPeerCell(0, 14, 100*12700, false), bodyPeerCell(300*12700, 12, 100*12700, false)
	scope := NewPeerScope(&ResolveResult{Cells: []ResolvedCell{first}}, &ResolveResult{Cells: []ResolvedCell{second}})
	if scope == nil {
		t.Fatal("compact siblings did not share")
	}
	cells := []ResolvedCell{first, second}
	scope.shareBodySizes(cells)
	for _, c := range cells {
		tb, err := ResolveTextInput(c.ShapeSpec.Text)
		if err != nil {
			t.Fatal(err)
		}
		if tb.Paragraphs[0].Runs[0].FontSize != 1200 {
			t.Fatalf("body size not shared: %s", c.ShapeSpec.Text)
		}
	}
	if string(first.ShapeSpec.Text) == string(cells[0].ShapeSpec.Text) {
		t.Fatal("source was mutated")
	}
}
func TestSiblingBodySharingKeepsUnsafeAndDistinctRoles(t *testing.T) {
	first := bodyPeerCell(0, 14, 100*12700, false)
	for _, other := range []ResolvedCell{bodyPeerCell(300*12700, 12, 20*12700, false), bodyPeerCell(300*12700, 12, 100*12700, true)} {
		scope := NewPeerScope(&ResolveResult{Cells: []ResolvedCell{first}}, &ResolveResult{Cells: []ResolvedCell{other}})
		if scope != nil && len(scope.bodySizes) > 0 {
			t.Fatalf("unsafe or bold role changed: %+v", scope.bodySizes)
		}
	}
}

func headingPeerCell(x int64, content string) ResolvedCell {
	text, _ := json.Marshal(map[string]any{"content": content, "size": 14, "bold": true})
	return ResolvedCell{Kind: CellKindShape, Bounds: pptx.RectEmu{X: x, CX: 200 * 12700, CY: 20 * 12700}, ShapeSpec: &ShapeSpec{Geometry: "rect", Text: text}}
}

// go-slide-creator-6u6ht: the regions of one slide read at one body size even
// when one region's text is already under the readable floor: the peers take
// the same stored shrink instead of staying at the sizes they happened to fit.
func TestRegionPeersShareOneSizeBelowTheFloor(t *testing.T) {
	tight, roomy := bodyPeerCell(0, 14, 40*12700, false), bodyPeerCell(300*12700, 14, 100*12700, false)
	siblings := []*ResolveResult{{Cells: []ResolvedCell{tight}}, {Cells: []ResolvedCell{roomy}}}
	if plain := NewPeerScope(siblings...); plain != nil && len(plain.bodySizes) > 0 {
		t.Fatalf("a plain scope shares below the floor: %+v", plain.bodySizes)
	}
	scope := NewRegionPeerScope(siblings...)
	if scope == nil || len(scope.bodySizes) == 0 {
		t.Fatal("region peers did not share a size")
	}
	cells := []ResolvedCell{tight, roomy}
	scope.shareBodySizes(cells)
	holdPeerShrink(cells)
	if cells[0].AutofitScale <= 0 || cells[0].AutofitScale >= 1 {
		t.Fatalf("the tight region is held at scale %.2f, want a shrink", cells[0].AutofitScale)
	}
	if cells[0].AutofitScale != cells[1].AutofitScale {
		t.Errorf("peers hold different shrinks: %.2f and %.2f", cells[0].AutofitScale, cells[1].AutofitScale)
	}
	for _, c := range cells {
		tb, err := ResolveTextInput(c.ShapeSpec.Text)
		if err != nil {
			t.Fatal(err)
		}
		if got := tb.Paragraphs[0].Runs[0].FontSize; got != 1200 {
			t.Errorf("written size %d, want the 12pt floor under a stored shrink", got)
		}
	}
}

// The one-line headings of the regions are a role of their own: they share
// the smallest size any of them needs, and a figure is never scaled with the
// body copy beside it.
func TestRegionPeersShareHeadingSizeButNotFigures(t *testing.T) {
	short := headingPeerCell(0, "Plays")
	long := headingPeerCell(300*12700, strings.Repeat("Strong and inclusive growth ", 2))
	scope := NewRegionPeerScope(&ResolveResult{Cells: []ResolvedCell{short}}, &ResolveResult{Cells: []ResolvedCell{long}})
	if scope == nil || len(scope.bodySizes[short.Bounds]) == 0 {
		t.Fatalf("the short heading was not brought to its peer's size: %+v", scope)
	}
	cells := []ResolvedCell{short, long}
	scope.shareBodySizes(cells)
	holdPeerShrink(cells)
	if cells[0].AutofitScale != cells[1].AutofitScale || cells[0].AutofitScale >= 1 {
		t.Errorf("headings hold %.2f and %.2f, want one shrink", cells[0].AutofitScale, cells[1].AutofitScale)
	}

	figure, _ := json.Marshal(map[string]any{"paragraphs": []any{
		map[string]any{"content": "68%", "size": 62, "bold": true},
		map[string]any{"content": strings.Repeat("of companies with a plan ", 3), "size": 14},
	}})
	stat := ResolvedCell{Kind: CellKindShape, Bounds: pptx.RectEmu{X: 600 * 12700, CX: 150 * 12700, CY: 60 * 12700}, ShapeSpec: &ShapeSpec{Geometry: "rect", Text: figure}}
	body := bodyPeerCell(0, 14, 40*12700, false)
	roomy := bodyPeerCell(300*12700, 14, 100*12700, false)
	scope = NewRegionPeerScope(&ResolveResult{Cells: []ResolvedCell{body}}, &ResolveResult{Cells: []ResolvedCell{roomy, stat}})
	cells = []ResolvedCell{stat}
	scope.shareBodySizes(cells)
	holdPeerShrink(cells)
	if cells[0].AutofitScale != 0 {
		t.Errorf("a figure and its label were scaled with the body copy: %.2f", cells[0].AutofitScale)
	}
}
