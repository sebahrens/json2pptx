package template

import (
	"image"
	"image/color"
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func bgPicture(fill func(x, y, w, h int) color.Color) image.Image {
	const w, h = 400, 300
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, fill(x, y, w, h))
		}
	}
	return img
}

// A white picture with a colour block along the bottom (Qualis Health's footer
// art) yields a region from the block's top to the bottom edge
// (go-slide-creator-ltp2r).
func TestBottomArtFindsABlockOnAPlainBackground(t *testing.T) {
	img := bgPicture(func(x, y, w, h int) color.Color {
		if y >= h*70/100 {
			return color.RGBA{R: 0, G: 90, B: 180, A: 255}
		}
		return color.White
	})
	region, ok := bottomArt(img)
	if !ok {
		t.Fatal("no art found under a plain white picture")
	}
	if want := int64(bgArtGrid * 70 / 100); region.Y < want-1 || region.Y > want+2 || region.Y+region.Height != bgArtGrid {
		t.Errorf("art region %+v, want it from row ~%d to the bottom", region, want)
	}
	// A small logo in the corner is art too.
	logo := bgPicture(func(x, y, w, h int) color.Color {
		if y >= h*82/100 && y < h*96/100 && x >= w*80/100 && x < w*95/100 {
			return color.Black
		}
		return color.White
	})
	if region, ok = bottomArt(logo); !ok || region.X < bgArtGrid*78/100 {
		t.Errorf("corner logo region = %+v, %v", region, ok)
	}
}

// A picture with no plain middle (a photograph, a gradient) or art that does
// not reach the bottom is not footer art.
func TestBottomArtIgnoresPhotographsAndFloatingArt(t *testing.T) {
	gradient := bgPicture(func(x, y, w, h int) color.Color {
		v := uint8(255 * y / h)
		return color.RGBA{R: v, G: 255 - v, B: v / 2, A: 255}
	})
	if region, ok := bottomArt(gradient); ok {
		t.Errorf("gradient gave art %+v", region)
	}
	floating := bgPicture(func(x, y, w, h int) color.Color {
		if y >= h*60/100 && y < h*75/100 {
			return color.Black
		}
		return color.White
	})
	if region, ok := bottomArt(floating); ok {
		t.Errorf("art that stops at 75%% gave %+v", region)
	}
	if _, ok := bottomArt(bgPicture(func(x, y, w, h int) color.Color { return color.White })); ok {
		t.Error("a plain picture gave art")
	}
}

// A footer block starting above the bottom fifth sets the footer top, unless
// the body is drawn on it.
func TestFooterTopCountsAFooterBlockAbove80Percent(t *testing.T) {
	const h = 6858000
	block := types.DecorRegion{Source: "background", X: 0, Y: 4757737, Width: 9144000, Height: h - 4757737}
	l := &types.LayoutMetadata{DecorRegions: []types.DecorRegion{block}}
	if top, ok := FooterTop(l, h); !ok || top != 4757737 {
		t.Fatalf("FooterTop = %d, %v; want the block's top", top, ok)
	}
	l.Placeholders = []types.PlaceholderInfo{{Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 457200, Y: 4900000, Width: 8229600, Height: 1800000}}}
	if top, ok := FooterTop(l, h); ok {
		t.Errorf("a body drawn on the block still gave footer top %d", top)
	}
	floating := &types.LayoutMetadata{DecorRegions: []types.DecorRegion{{Y: 4000000, Width: 9144000, Height: 1000000}}}
	if top, ok := FooterTop(floating, h); ok {
		t.Errorf("a band that does not reach the bottom gave footer top %d", top)
	}
}

// "Title and Vertical Text" and "Vertical Title and Text" are not content
// layouts for horizontal text (go-slide-creator-ltp2r: poi-themes drew an
// executive summary rotated).
func TestVerticalTextLayoutsAreNotContentLayouts(t *testing.T) {
	for _, kind := range []string{"vertTx", "vertTitleAndTx"} {
		l := &types.LayoutMetadata{
			ID: "slideLayout10", Name: "Title and Vertical Text", SlideLayoutType: kind,
			Placeholders: []types.PlaceholderInfo{
				{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 457200, Y: 274638, Width: 8229600, Height: 1143000}},
				{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 457200, Y: 1600200, Width: 8229600, Height: 4525963}},
			},
		}
		ClassifyLayout(l)
		for _, tag := range l.Tags {
			if tag == "content" {
				t.Errorf("%s layout tagged content: %v", kind, l.Tags)
			}
		}
		if ct, _ := ClassifyLayoutCanonical(l); ct != types.CanonicalLayoutUnknown {
			t.Errorf("%s layout canonical type = %q, want unknown", kind, ct)
		}
	}
	plain := &types.LayoutMetadata{
		ID: "slideLayout2", Name: "Title and Content", SlideLayoutType: "obj",
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 457200, Y: 274638, Width: 8229600, Height: 1143000}},
			{ID: "body", Type: types.PlaceholderBody, Bounds: types.BoundingBox{X: 457200, Y: 1600200, Width: 8229600, Height: 4525963}},
		},
	}
	ClassifyLayout(plain)
	found := false
	for _, tag := range plain.Tags {
		found = found || tag == "content"
	}
	if !found {
		t.Errorf("a plain content layout lost its content tag: %v", plain.Tags)
	}
}
