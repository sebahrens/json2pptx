package types

import "testing"

func canvasTestLayout() LayoutMetadata {
	return LayoutMetadata{
		ID: "slideLayout1", Name: "Title Only",
		SlideWidth: 12192000, SlideHeight: 6858000,
		Placeholders: []PlaceholderInfo{
			{Type: PlaceholderTitle, Bounds: BoundingBox{X: 600000, Y: 400000, Width: 9000000, Height: 900000}},
		},
	}
}

func TestCanvasUnfitness(t *testing.T) {
	logo := DecorRegion{Source: "layout", Name: "Logo", X: 10421571, Y: 335056, Width: 1458013, Height: 984250}
	photo := DecorRegion{Source: "master", Name: "Picture 6", X: 0, Y: 0, Width: 12192000, Height: 6858000}
	sidePanel := DecorRegion{Source: "layout", Name: "Panel", X: 7000000, Y: 1500000, Width: 5000000, Height: 5000000}
	pageColour := DecorRegion{Source: "layout", Name: "Page", X: 0, Y: 0, Width: 12192000, Height: 6858000}

	tests := []struct {
		name string
		edit func(l *LayoutMetadata)
		want int
	}{
		{"plain", func(l *LayoutMetadata) {}, CanvasClean},
		{"corner logo above the content area", func(l *LayoutMetadata) {
			l.PictureRegions = []DecorRegion{logo}
			l.DecorRegions = []DecorRegion{logo}
		}, CanvasClean},
		{"filled page-sized panel is the page colour", func(l *LayoutMetadata) {
			l.DecorRegions = []DecorRegion{pageColour}
		}, CanvasClean},
		{"sample chart frames", func(l *LayoutMetadata) { l.StaticGraphicFrames = 4 }, CanvasUnfit},
		{"a designer's sample table", func(l *LayoutMetadata) { l.StaticGraphicFrames = 1 }, CanvasUnfit},
		{"busy background", func(l *LayoutMetadata) { l.BusyBackground = true }, CanvasUnfit},
		{"full-bleed photograph", func(l *LayoutMetadata) {
			l.PictureRegions = []DecorRegion{photo}
			l.DecorRegions = []DecorRegion{photo}
		}, CanvasUnfit},
		{"large panel across the body", func(l *LayoutMetadata) {
			l.DecorRegions = []DecorRegion{sidePanel}
		}, CanvasArtwork},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := canvasTestLayout()
			tt.edit(&l)
			if got := l.CanvasUnfitness(); got != tt.want {
				t.Errorf("CanvasUnfitness() = %d, want %d", got, tt.want)
			}
		})
	}
	var none *LayoutMetadata
	if none.CanvasUnfitness() != CanvasUnfit {
		t.Error("a nil layout is not a canvas")
	}
}
