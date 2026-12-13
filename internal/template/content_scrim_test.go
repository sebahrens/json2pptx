package template

import (
	"testing"

	"github.com/sebahrens/json2pptx/internal/types"
)

func scrimLayout(tags []string, busy bool, art []types.DecorRegion) *types.LayoutMetadata {
	return &types.LayoutMetadata{
		ID: "slideLayout2", Name: "Content", Tags: tags,
		BusyBackground: busy, ArtRegions: art, BackgroundHex: "#F4F1EA",
		Placeholders: []types.PlaceholderInfo{
			{ID: "title", Type: types.PlaceholderTitle, Bounds: types.BoundingBox{X: 600000, Y: 300000, Width: 9000000, Height: 800000}},
		},
	}
}

// art spread over the frame leaves no free rectangle, so content gets a panel.
var spreadArt = []types.DecorRegion{
	{X: 3000000, Y: 1400000, Width: 1200000, Height: 4000000},
	{X: 6500000, Y: 1400000, Width: 1200000, Height: 4000000},
	{X: 9500000, Y: 1400000, Width: 1200000, Height: 4000000},
}

func TestContentScrimOnBusyLayoutWithNoFreeRectangle(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	layout := scrimLayout([]string{"content"}, true, spreadArt)
	frame := ResolveChromeFrame(layout, nil, w, h, false, false)
	if frame.ArtFree {
		t.Fatal("fixture should leave no free rectangle")
	}
	scrim, ok := ResolveContentScrim(layout, frame, w, h)
	if !ok {
		t.Fatal("no scrim on a busy content layout with no free rectangle")
	}
	if scrim.Hex != "#F4F1EA" {
		t.Errorf("panel colour = %q, want the layout page colour", scrim.Hex)
	}
	p := scrim.Panels[0]
	if p.X > frame.Content.X || p.Y > frame.Content.Y || p.X+p.CX < frame.Content.X+frame.Content.CX || p.Bottom() < frame.Content.Bottom() {
		t.Errorf("panel %+v does not cover the content frame %+v", p, frame.Content)
	}
	if len(scrim.Panels) != 1 {
		t.Errorf("panels = %d, want only the content panel (no art under the title)", len(scrim.Panels))
	}
}

func TestContentScrimTitleGetsPanelOnlyOverArt(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	art := append([]types.DecorRegion{{X: 700000, Y: 250000, Width: 3000000, Height: 700000}}, spreadArt...)
	layout := scrimLayout([]string{"content"}, true, art)
	frame := ResolveChromeFrame(layout, nil, w, h, false, false)
	scrim, ok := ResolveContentScrim(layout, frame, w, h)
	if !ok || len(scrim.Panels) != 2 {
		t.Fatalf("scrim = %+v ok=%v, want a content panel and a title panel", scrim, ok)
	}
}

func TestContentScrimAbsentWhereNotNeeded(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	cases := map[string]struct {
		layout *types.LayoutMetadata
		frame  func(*types.LayoutMetadata) ChromeFrame
	}{
		"plain layout": {scrimLayout([]string{"content"}, false, nil), func(l *types.LayoutMetadata) ChromeFrame {
			return ResolveChromeFrame(l, nil, w, h, false, false)
		}},
		"cover": {scrimLayout([]string{"title-slide"}, true, spreadArt), func(l *types.LayoutMetadata) ChromeFrame {
			return ResolveChromeFrame(l, nil, w, h, false, false)
		}},
		"section": {scrimLayout([]string{"section-header"}, true, spreadArt), func(l *types.LayoutMetadata) ChromeFrame {
			return ResolveChromeFrame(l, nil, w, h, false, false)
		}},
		"closing": {scrimLayout([]string{"closing"}, true, spreadArt), func(l *types.LayoutMetadata) ChromeFrame {
			return ResolveChromeFrame(l, nil, w, h, false, false)
		}},
		"carve qualifies": {scrimLayout([]string{"content"}, true, []types.DecorRegion{{X: 9300000, Y: 2800000, Width: 2800000, Height: 3000000}}), func(l *types.LayoutMetadata) ChromeFrame {
			return ResolveChromeFrame(l, nil, w, h, false, false)
		}},
	}
	for name, c := range cases {
		frame := c.frame(c.layout)
		if name == "carve qualifies" && !frame.ArtFree {
			t.Fatalf("%s: fixture should carve", name)
		}
		if scrim, ok := ResolveContentScrim(c.layout, frame, w, h); ok {
			t.Errorf("%s: got scrim %+v, want none", name, scrim)
		}
	}
}

func TestContentScrimFullFrameFallbackDrawsPanel(t *testing.T) {
	const w, h = int64(12192000), int64(6858000)
	layout := scrimLayout([]string{"content"}, true, []types.DecorRegion{{X: 9300000, Y: 2800000, Width: 2800000, Height: 3000000}})
	carved := ResolveChromeFrame(layout, nil, w, h, false, false)
	full := ResolveChromeFrame(WithoutArtCarve(layout), nil, w, h, false, false)
	if !carved.ArtFree || full.ArtFree || full.Content.CX <= carved.Content.CX && full.Content.CY <= carved.Content.CY {
		t.Fatalf("carved %+v / full %+v: the fallback should give the wider frame", carved.Content, full.Content)
	}
	if _, ok := ResolveContentScrim(layout, full, w, h); !ok {
		t.Error("a slide that fell back to the full frame sits on the art and gets the panel")
	}
}

func TestScrimPageHexFallsBackToBandsThenTheme(t *testing.T) {
	bands := &types.LayoutMetadata{BackgroundUnknown: true, BackgroundBands: []types.BackgroundBand{{Light: "#445566", Dark: "#101820"}}}
	if got := ScrimPageHex(bands); got != "#101820" {
		t.Errorf("dark photo page: got %q, want its darkest tone", got)
	}
	light := &types.LayoutMetadata{BackgroundUnknown: true, BackgroundBands: []types.BackgroundBand{{Light: "#FAFAF8", Dark: "#D0D0C8"}}}
	if got := ScrimPageHex(light); got != "#FAFAF8" {
		t.Errorf("light photo page: got %q, want its lightest tone", got)
	}
	themed := &types.LayoutMetadata{BackgroundUnknown: true, Theme: types.ThemeInfo{Colors: []types.ThemeColor{{Name: "lt1", RGB: "FFFFFF"}}}}
	if got := ScrimPageHex(themed); got != "#FFFFFF" {
		t.Errorf("unmeasured page: got %q, want the theme page colour", got)
	}
}
