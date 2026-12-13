package template

import (
	"path/filepath"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

// A school logo in the bottom-right corner of a 10 x 5.63in layout (usu-text)
// is cleared by a column cut: the content keeps its full height
// (go-slide-creator-9sqbc).
func TestChromeFrameClearsCornerLogo(t *testing.T) {
	const w, h = 9144000, 5143500
	logo := types.DecorRegion{Source: "layout", Name: "Picture 7", X: 7695585, Y: 3832770, Width: 1008856, Height: 781050}
	layout := &types.LayoutMetadata{
		ID: "slideLayout7", Name: "Title Only", DecorRegions: []types.DecorRegion{logo},
		Placeholders: []types.PlaceholderInfo{
			{Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 457200, Y: 228600, Width: 8229600, Height: 700000}},
		},
	}
	frame := ResolveChromeFrame(layout, nil, w, h, false, false)
	if right := frame.Content.X + frame.Content.CX; right > logo.X {
		t.Errorf("content right edge %d runs under the logo at x=%d", right, logo.X)
	}
	if frame.Content.CX*2 < w {
		t.Errorf("content kept only %d of %d EMU of width", frame.Content.CX, w)
	}

	// The same layout without the logo is unchanged: full column.
	layout.DecorRegions = nil
	plain := ResolveChromeFrame(layout, nil, w, h, false, false)
	if plain.Content.CX <= frame.Content.CX {
		t.Errorf("plain width %d not wider than carved %d", plain.Content.CX, frame.Content.CX)
	}

	// Art that only hangs into the top of the area (a crest top-left) is
	// cleared by a top cut, which gives up less than a column.
	crest := types.DecorRegion{Source: "master", Name: "Graphic 6", X: 0, Y: 0, Width: 2200000, Height: 1300000}
	layout.DecorRegions = []types.DecorRegion{crest}
	cut := ResolveChromeFrame(layout, nil, w, h, false, false)
	if cut.Content.Y < crest.Y+crest.Height {
		t.Errorf("content top %d still under the crest (bottom %d)", cut.Content.Y, crest.Y+crest.Height)
	}
	if cut.Content.CX != plain.Content.CX {
		t.Errorf("a top cut narrowed the column: %d vs %d", cut.Content.CX, plain.Content.CX)
	}
}

// The synthesized Blank + Title wears the base layout's artwork, and its
// metadata must say so, or the content frame ignores the logo the file draws
// (go-slide-creator-9sqbc).
func TestSynthesizedBlankTitleInheritsBaseDecor(t *testing.T) {
	reader, err := OpenTemplate(filepath.Join("..", "..", "templates", "midnight-blue.pptx"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reader.Close() }()
	layouts, err := ParseLayouts(reader)
	if err != nil {
		t.Fatal(err)
	}
	var kept []types.LayoutMetadata
	for _, l := range layouts {
		drop := false
		for _, tag := range l.Tags {
			if tag == "two-column" || tag == "blank-title" {
				drop = true
			}
		}
		if !drop {
			kept = append(kept, l)
		}
	}
	marker := types.DecorRegion{Source: "layout", Name: "TEST MARKER", X: 1, Y: 1, Width: 2, Height: 2}
	analysis := &types.TemplateAnalysis{Layouts: kept}
	idx := findBestContentLayoutIndex(analysis.Layouts)
	if idx < 0 {
		t.Skip("no content layout")
	}
	analysis.Layouts[idx].DecorRegions = append(analysis.Layouts[idx].DecorRegions, marker)
	baseID := analysis.Layouts[idx].ID
	_ = SynthesizeIfNeeded(reader, analysis)
	if analysis.Synthesis == nil {
		t.Fatal("nothing synthesized")
	}
	for _, l := range analysis.Layouts {
		if l.Name != "Blank + Title" {
			continue
		}
		xml := analysis.Synthesis.SyntheticFiles["ppt/slideLayouts/"+l.ID+".xml"]
		clone, ok := cloneBlankTitleLayout(readLayoutOrNil(reader, baseID))
		if !ok || string(clone) != string(xml) {
			t.Skip("the synthesized layout is the bare one: it carries no base artwork")
		}
		found := false
		for _, d := range l.DecorRegions {
			if d.Name == marker.Name {
				found = true
			}
		}
		if !found {
			t.Errorf("synthesized Blank + Title lost the base layout's decor regions: %+v", l.DecorRegions)
		}
	}
}

func readLayoutOrNil(r *Reader, id string) []byte {
	b, err := r.ReadFile("ppt/slideLayouts/" + id + ".xml")
	if err != nil {
		return nil
	}
	return b
}
