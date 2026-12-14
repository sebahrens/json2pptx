package types

// Canvas unfitness tiers: how poorly a layout hosts content the engine draws
// itself (a pattern, a table, a diagram) on the page below the title. Lower is
// better; the tiers only rank candidates against each other.
const (
	// CanvasClean is a layout with nothing but its own placeholders and small
	// chrome in the content area.
	CanvasClean = 0
	// CanvasArtwork has large artwork (a picture, a logo block, a panel) laid
	// over part of the area below the title.
	CanvasArtwork = 1
	// CanvasUnfit carries a designer's sample chart, table or SmartArt (a
	// non-placeholder graphic frame), a busy background or a full-bleed
	// photograph: whatever is drawn on it shows through the exhibit.
	CanvasUnfit = 2
)

// canvasArtworkShare is the share of the slide (in percent) a picture or panel
// must cover below the title to count as large artwork, and the share a picture
// must cover to count as the page's photograph.
const (
	canvasArtworkSharePct = 5
	canvasPhotoSharePct   = 33
)

// CanvasUnfitness ranks the layout as a base for engine-drawn content: the
// canvas a pattern, table or diagram lands on when the slide names no layout of
// its own. It is CanvasUnfit for a layout that draws sample chart frames, a
// busy background or a full-bleed picture, CanvasArtwork when large artwork
// crosses the area below the title, and CanvasClean otherwise. A template's own
// pictures that stay clear of the body (a corner logo) do not count.
func (l *LayoutMetadata) CanvasUnfitness() int {
	if l == nil {
		return CanvasUnfit
	}
	if l.StaticGraphicFrames > 0 || l.BusyBackground {
		return CanvasUnfit
	}
	sw, sh := l.SlideWidth, l.SlideHeight
	if sw <= 0 || sh <= 0 {
		sw, sh = 12192000, 6858000
	}
	for _, p := range l.PictureRegions {
		if p.Width*p.Height*100 >= sw*sh*canvasPhotoSharePct {
			return CanvasUnfit
		}
	}
	top := l.titleBottom()
	tier := CanvasClean
	seen := make([]DecorRegion, 0, len(l.PictureRegions)+len(l.ArtRegions)+len(l.DecorRegions))
	seen = append(seen, l.PictureRegions...)
	seen = append(seen, l.ArtRegions...)
	for _, d := range l.DecorRegions {
		// A filled panel over a third of the slide is the page's own colour.
		if d.Width*d.Height*100 < sw*sh*canvasPhotoSharePct {
			seen = append(seen, d)
		}
	}
	for _, d := range seen {
		ox := min(d.X+d.Width, sw) - max(d.X, 0)
		oy := min(d.Y+d.Height, sh) - max(d.Y, top)
		if ox > 0 && oy > 0 && ox*oy*100 >= sw*sh*canvasArtworkSharePct {
			tier = CanvasArtwork
		}
	}
	return tier
}

// titleBottom is the lower edge of the layout's lowest visible title box, 0
// when it has none.
func (l *LayoutMetadata) titleBottom() int64 {
	var bottom int64
	for _, ph := range l.Placeholders {
		if ph.Type == PlaceholderTitle && ph.Bounds.Y >= 0 {
			bottom = max(bottom, ph.Bounds.Y+ph.Bounds.Height)
		}
	}
	return bottom
}
